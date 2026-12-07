package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
)

// A sortie's critical hit reports: the critical hits MekBay's Alpha Strike crit-roll dialog rolls but can't mark (Unit Destroyed, Crew Killed, Crew Stunned,
// an Ammo hit without CASE, a Fuel Hit), which the players report from the dialog itself (the MekBay proxy's injected APPLY button, POST /__bt/crit on the
// link's host). Each belongs to the battle it was reported in (its MekBay operation): one reported after the sortie was aborted, or from an old battle's
// page once another sortie started, is refused. They go when the sortie ends (EndOperation), and checkpoints never hold them.

// AcesCritReport is one critical hit reported from a sortie's battle: the unit (its roster ID, MekBay's unit ID) and what it took (aces.CritKinds).
type AcesCritReport struct {
	Unit       string `json:"unit"`
	Kind       string `json:"kind"`
	ReportedAt int64  `json:"reportedAt"` // Unix ms
}

var (
	// ErrCritNoSortie: the link's force has no sortie in progress (it was completed or aborted), or the report is from another battle than the one in
	// progress.
	ErrCritNoSortie = errors.New("This sortie is no longer in progress (it was aborted or completed), so nothing was recorded.")
	// ErrCritUnit: the unit isn't one of the sortie's, or can't take that critical hit.
	ErrCritUnit = errors.New("That unit isn't one of this sortie's, or can't take that critical hit.")
)

// acesCritReportsTable is the reports' table, one of the Aces tables (acesSchema).
const acesCritReportsTable = `CREATE TABLE IF NOT EXISTS aces_crit_reports (
	force_id     TEXT NOT NULL REFERENCES aces_forces(id) ON DELETE CASCADE,
	operation_id TEXT NOT NULL,
	unit_id      TEXT NOT NULL,
	kind         TEXT NOT NULL,
	reported_at  BIGINT NOT NULL,
	removed      TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (force_id, operation_id, unit_id, kind)
)`

// AcesCritRecorded is what recording a critical hit report found: the force, its MekBay account (the link's), and the player's battle force the unit is in.
// Remove says the unit should be taken out of that force (the critical hit ends it, and no report of it has a copy of it yet: SetCritRemoved).
type AcesCritRecorded struct {
	ForceID, Account, Instance string
	Remove                     bool
}

// RecordAcesCritReport records a critical hit reported through a MekBay link (by its id, as its host names it): the link must be valid and an Aces force's,
// that force's sortie in progress the battle reported from (operationID), the unit one it deployed, and the critical hit one it can take. Reporting one twice
// changes nothing.
func (s *Store) RecordAcesCritReport(ctx context.Context, linkID, operationID, unitID, kind string, now time.Time) (AcesCritRecorded, error) {
	var rec AcesCritRecorded
	if account, ok, err := s.MekBayLink(ctx, linkID, now); err != nil {
		return rec, err
	} else if !ok {
		return rec, ErrBadLink
	} else {
		rec.Account = account
	}
	var playthroughID, campaign string
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT playthrough_id, campaign FROM mekbay_links WHERE id = ?`), linkID).Scan(&playthroughID, &campaign); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return rec, ErrBadLink
		}
		return rec, err
	}
	forceID, ok := strings.CutPrefix(campaign, AcesCampaignPrefix)
	if !ok {
		return rec, ErrCritNoSortie // a Classic campaign's link: its battles report nothing this way
	}
	var opID, planJSON string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT o.operation_id, o.plan FROM aces_operations o JOIN aces_forces f ON f.id = o.force_id
		WHERE o.force_id = ? AND f.playthrough_id = ?`), forceID, playthroughID).Scan(&opID, &planJSON)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (operationID == "" || opID != operationID)) {
		return rec, ErrCritNoSortie
	}
	if err != nil {
		return rec, err
	}
	var plan AcesPlan
	if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
		return rec, err
	}
	at := slices.IndexFunc(plan.Players, func(p AcesPlayerPlan) bool { return slices.Contains(p.Units, unitID) })
	if at < 0 {
		return rec, ErrCritUnit
	}
	rec.ForceID, rec.Instance = forceID, plan.Players[at].Instance
	var name string
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT unit FROM aces_units WHERE force_id = ? AND id = ?`), forceID, unitID).Scan(&name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return rec, ErrCritUnit
		}
		return rec, err
	}
	if cu, ok := catalog.ByName(name); !ok || !aces.CritFits(cu, kind) {
		return rec, ErrCritUnit
	}
	// Only while that battle is still the sortie in progress: a report racing an abort or a completion leaves nothing behind.
	_, err = s.db.ExecContext(ctx, s.q(`INSERT INTO aces_crit_reports (force_id, operation_id, unit_id, kind, reported_at)
		SELECT ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM aces_operations WHERE force_id = ? AND operation_id = ?)
		ON CONFLICT (force_id, operation_id, unit_id, kind) DO NOTHING`), forceID, operationID, unitID, kind, now.UnixMilli(), forceID, operationID)
	if err != nil || aces.CritRemoval(kind) == "" || rec.Instance == "" {
		return rec, err
	}
	var copies int
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM aces_crit_reports WHERE force_id = ? AND operation_id = ? AND unit_id = ? AND removed <> ''`),
		forceID, operationID, unitID).Scan(&copies); err != nil {
		return rec, err
	}
	rec.Remove = copies == 0
	return rec, nil
}

// SetCritRemoved keeps the copy of the unit a critical hit report took out of its battle force (mekbay.RemovedUnit, as JSON), for putting it back if the
// report is withdrawn. Nothing if the report is gone (the sortie ended meanwhile).
func (s *Store) SetCritRemoved(ctx context.Context, forceID, operationID, unitID, kind, removed string) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE aces_crit_reports SET removed = ? WHERE force_id = ? AND operation_id = ? AND unit_id = ? AND kind = ?`),
		removed, forceID, operationID, unitID, kind)
	return err
}

// AcesCritReports are the critical hits reported from a force's sortie in progress (its battle, operationID), oldest first.
func (s *Store) AcesCritReports(ctx context.Context, forceID, operationID string) ([]AcesCritReport, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT unit_id, kind, reported_at FROM aces_crit_reports WHERE force_id = ? AND operation_id = ? ORDER BY reported_at, unit_id`),
		forceID, operationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AcesCritReport{}
	for rows.Next() {
		var r AcesCritReport
		if err := rows.Scan(&r.Unit, &r.Kind, &r.ReportedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// WithdrawCritReport takes back a critical hit reported from the sortie in progress (one reported by mistake). Nothing if there is none. It returns the copy of
// the unit the report took out of its battle force, to be put back ("" if none, or if another report that ends the unit is still there, which keeps it).
func (e *AcesEdit) WithdrawCritReport(unitID, kind string) (string, error) {
	if e.Force.Operation == nil {
		return "", nil
	}
	op := e.Force.Operation.OperationID
	var removed string
	err := e.tx.QueryRowContext(e.ctx, e.s.q(`SELECT removed FROM aces_crit_reports WHERE force_id = ? AND operation_id = ? AND unit_id = ? AND kind = ?`),
		e.Force.ID, op, unitID, kind).Scan(&removed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if err := e.exec(`DELETE FROM aces_crit_reports WHERE force_id = ? AND operation_id = ? AND unit_id = ? AND kind = ?`, e.Force.ID, op, unitID, kind); err != nil {
		return "", err
	}
	if removed == "" {
		return "", nil
	}
	var others []string
	rows, err := e.tx.QueryContext(e.ctx, e.s.q(`SELECT kind FROM aces_crit_reports WHERE force_id = ? AND operation_id = ? AND unit_id = ?`), e.Force.ID, op, unitID)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return "", err
		}
		if aces.CritRemoval(k) != "" {
			others = append(others, k)
		}
	}
	rows.Close()
	if len(others) > 0 { // still out of play by another report: it keeps the copy
		return "", e.exec(`UPDATE aces_crit_reports SET removed = ? WHERE force_id = ? AND operation_id = ? AND unit_id = ? AND kind = ?`, removed, e.Force.ID, op, unitID, others[0])
	}
	return removed, nil
}
