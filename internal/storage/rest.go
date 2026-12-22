package storage

import (
	"context"
	"encoding/json"
	"slices"
)

// RestState is the units a Hot Spots command repaired in a month, which miss the next track fought in it (Hot Spots: Draconis Reach, Repair details). It is
// stored in campaign_runs.rest as JSON (” for none): a track fought clears it, and so does the month passing (it only counts in its own month).
type RestState struct {
	Month int      `json:"month"`
	Units []string `json:"units"` // hangar unit IDs
}

func parseRest(raw string) RestState {
	var r RestState
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &r)
	}
	return r
}

// Resting lists the hangar units that miss the next track this month.
func (s *Store) Resting(ctx context.Context, playthroughID, campaign string, month int) ([]string, error) {
	var raw string
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT rest FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&raw); err != nil {
		return nil, err
	}
	if r := parseRest(raw); r.Month == month {
		return r.Units, nil
	}
	return nil, nil
}

// MarkResting makes a unit miss the next track fought in the month.
func (s *Store) MarkResting(ctx context.Context, playthroughID, campaign string, month int, unitID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockRun(ctx, tx, playthroughID, campaign); err != nil {
		return err
	}
	var raw string
	if err := tx.QueryRowContext(ctx, s.q(`SELECT rest FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&raw); err != nil {
		return err
	}
	r := parseRest(raw)
	if r.Month != month {
		r = RestState{Month: month}
	}
	if !slices.Contains(r.Units, unitID) {
		r.Units = append(r.Units, unitID)
	}
	b, _ := json.Marshal(r)
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE campaign_runs SET rest = ? WHERE playthrough_id = ? AND campaign = ?`), string(b), playthroughID, campaign); err != nil {
		return err
	}
	return tx.Commit()
}
