package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/davidzech/Battletech/internal/hotspots"
)

// A Hot Spots command's tracks (the site's tracks.go has the rules' side): each battle of a contract, numbered within it. A track is planned first (its Scale,
// what it is, and its OpFor read once from the player's MekBay link), then fought like a Classic mission (its battle is a mekbay_operations row under its
// TrackID), then completed: combat pay, the pilots' pay, salvage and support, all in one transaction with the battle's damage.

// Track statuses.
const (
	TrackPlanned   = "planned"
	TrackCompleted = "completed"
)

// Track is one of a contract's tracks.
type Track struct {
	Seq, Num         int    // the contract's number and the track's within it, from 1
	Month            int    // the campaign month it was planned in
	Name, Kind, Role string // what the players call it (a hot spot's track, as the book names it), its type, and the command's role (Attacker or Defender)
	Scale            int    // its track Scale
	OpFor            string // the OpFor's force as read from the link (its saved data, JSON), copied into the battle
	OpForName        string
	OpForBV          int
	OpForRandom      bool     // the OpFor was rolled by the site (forcegen), so the players' handicap lowers its crews' skills at Start battle (Hot Spots p. 35's rule)
	Status           string   // TrackPlanned or TrackCompleted
	Result           string   // what completing it recorded (JSON, the site's trackResult); '' while planned
	Hires            []string // the hot spot's temporary hires it takes, by id
	// Complications are the Command Complications rolled when it was prepared (JSON, the site's trackComplications); '' when none were rolled.
	Complications string
	// Terrain is the terrain and mapsheets rolled when it was prepared (JSON, hotspots.TrackTerrain); '' when none were rolled.
	Terrain string
}

// TrackID is the ID a track's battle is recorded under in place of a scenario's: "track-<contract>-<num>".
func TrackID(seq, num int) string { return fmt.Sprintf("track-%d-%d", seq, num) }

// ParseTrackID reads a TrackID.
func ParseTrackID(id string) (seq, num int, ok bool) {
	n, err := fmt.Sscanf(id, "track-%d-%d", &seq, &num)
	return seq, num, err == nil && n == 2 && TrackID(seq, num) == id
}

// ErrTrackPlanned is planning a track while another isn't completed.
var ErrTrackPlanned = errors.New("another track is planned")

// ErrNoTrack is a track that isn't there (or isn't planned any more).
var ErrNoTrack = errors.New("no such track")

const trackColumns = `contract_seq, num, month, name, kind, role, scale, opfor, opfor_name, opfor_bv, opfor_random, status, result, hires, complications, terrain`

func scanTrack(r interface{ Scan(...any) error }) (Track, error) {
	var t Track
	var hires string
	if err := r.Scan(&t.Seq, &t.Num, &t.Month, &t.Name, &t.Kind, &t.Role, &t.Scale, &t.OpFor, &t.OpForName, &t.OpForBV, (*intFlag)(&t.OpForRandom), &t.Status, &t.Result, &hires, &t.Complications, &t.Terrain); err != nil {
		return t, err
	}
	if hires != "" {
		if err := json.Unmarshal([]byte(hires), &t.Hires); err != nil {
			return t, err
		}
	}
	return t, nil
}

// Tracks are a command's tracks, newest first.
func (s *Store) Tracks(ctx context.Context, playthroughID, campaign string) ([]Track, error) {
	return s.tracks(ctx, s.db, playthroughID, campaign, true)
}

// tracks reads a command's tracks, newest first, with their OpFor's force or without it.
func (s *Store) tracks(ctx context.Context, q queryer, playthroughID, campaign string, opfor bool) ([]Track, error) {
	cols := trackColumns
	if !opfor {
		cols = strings.Replace(cols, "opfor,", "'' AS opfor,", 1)
	}
	rows, err := q.QueryContext(ctx, s.q(`SELECT `+cols+` FROM hotspots_tracks WHERE playthrough_id = ? AND campaign = ? ORDER BY contract_seq DESC, num DESC`), playthroughID, campaign)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Track
	for rows.Next() {
		t, err := scanTrack(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TrackByID is one track by its TrackID.
func (s *Store) TrackByID(ctx context.Context, playthroughID, campaign, id string) (Track, bool, error) {
	seq, num, ok := ParseTrackID(id)
	if !ok {
		return Track{}, false, nil
	}
	t, err := scanTrack(s.db.QueryRowContext(ctx, s.q(`SELECT `+trackColumns+` FROM hotspots_tracks WHERE playthrough_id = ? AND campaign = ? AND contract_seq = ? AND num = ?`), playthroughID, campaign, seq, num))
	if errors.Is(err, sql.ErrNoRows) {
		return Track{}, false, nil
	}
	return t, err == nil, err
}

// PlanTrack records a planned track, numbered next in its contract; refused while another track isn't completed. It answers the track with its number.
func (s *Store) PlanTrack(ctx context.Context, playthroughID, campaign string, t Track) (Track, error) {
	t.Status, t.Result = TrackPlanned, ""
	return s.addTrack(ctx, playthroughID, campaign, t)
}

// PassTrack records a track passed over: one over without a battle, with its Result, numbered as PlanTrack numbers it and refused as it refuses.
func (s *Store) PassTrack(ctx context.Context, playthroughID, campaign string, t Track) (Track, error) {
	t.Status = TrackCompleted
	return s.addTrack(ctx, playthroughID, campaign, t)
}

func (s *Store) addTrack(ctx context.Context, playthroughID, campaign string, t Track) (Track, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return t, err
	}
	defer tx.Rollback()
	if err := s.lockRun(ctx, tx, playthroughID, campaign); err != nil {
		return t, err
	}
	var open int
	if err := tx.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM hotspots_tracks WHERE playthrough_id = ? AND campaign = ? AND status <> ?`), playthroughID, campaign, TrackCompleted).Scan(&open); err != nil {
		return t, err
	}
	if open > 0 {
		return t, ErrTrackPlanned
	}
	if err := tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(MAX(num), 0) + 1 FROM hotspots_tracks WHERE playthrough_id = ? AND campaign = ? AND contract_seq = ?`), playthroughID, campaign, t.Seq).Scan(&t.Num); err != nil {
		return t, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO hotspots_tracks (playthrough_id, campaign, `+trackColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		playthroughID, campaign, t.Seq, t.Num, t.Month, t.Name, t.Kind, t.Role, t.Scale, t.OpFor, t.OpForName, t.OpForBV, boolInt(t.OpForRandom), t.Status, t.Result, hiresJSON(t.Hires), t.Complications, t.Terrain); err != nil {
		return t, err
	}
	return t, tx.Commit()
}

// hiresJSON is a track's hires as stored: ” for none.
func hiresJSON(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	b, _ := json.Marshal(ids)
	return string(b)
}

// CancelTrack forgets a planned track that has no battle; ErrNoTrack when there is none.
func (s *Store) CancelTrack(ctx context.Context, playthroughID, campaign, id string) error {
	seq, num, ok := ParseTrackID(id)
	if !ok {
		return ErrNoTrack
	}
	res, err := s.db.ExecContext(ctx, s.q(`DELETE FROM hotspots_tracks WHERE playthrough_id = ? AND campaign = ? AND contract_seq = ? AND num = ? AND status = ?
		AND NOT EXISTS (SELECT 1 FROM mekbay_operations WHERE playthrough_id = ? AND campaign = ? AND scenario_id = ?)`),
		playthroughID, campaign, seq, num, TrackPlanned, playthroughID, campaign, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoTrack
	}
	return nil
}

// TrackPilot is what completing a track does to one named pilot.
type TrackPilot struct {
	ID      string
	SP      int // pay and MVP bonus, added to their SP earned
	MVP     bool
	Wounded bool
	KIA     bool
}

// TrackDone is completing a track: its record, its pilots, and its money. Gain is what the command is paid (the combat pay it keeps, salvage, battle-loss
// support, bonus pay), taken in as a Hot Spots command takes SP (half to any Warchest Debt first); Spend what it pays (salvage bought, after the gain: refused
// in debt or beyond the warchest); Credit Exchange salvage's SP for repairs this month. WriteBack edits the hangar in the same transaction: the battle's damage,
// salvage bought, units the other side salvaged.
type TrackDone struct {
	ID     string
	Result func() string // the record, read once the write-back has run (it may note what the write-back did)
	Pilots []TrackPilot
	Gain   int
	Spend  int
	Credit int
	// Owe is what the command owes its temporary hires (their pay, repairs and losses), charged after the gain and before any purchase: from the warchest,
	// the rest into Warchest Debt, as maintenance is (our reading: the book says only that the player pays).
	Owe       int
	WriteBack HangarEdit
}

// TrackLedger is the warchest and debt after completing a track.
type TrackLedger struct {
	Warchest, Debt, ToDebt int
}

// CompleteTrack completes a planned track (ErrNoTrack if it isn't), all in one transaction: its pilots (the wounded who sat it out healed, as a Classic mission
// heals them; the battle's wounded and dead), the hangar, the money, the record, and the end of its battle.
func (s *Store) CompleteTrack(ctx context.Context, playthroughID, campaign string, d TrackDone) (TrackLedger, error) {
	seq, num, ok := ParseTrackID(d.ID)
	if !ok {
		return TrackLedger{}, ErrNoTrack
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TrackLedger{}, err
	}
	defer tx.Rollback()
	if err := s.lockRun(ctx, tx, playthroughID, campaign); err != nil {
		return TrackLedger{}, err
	}
	res, err := tx.ExecContext(ctx, s.q(`UPDATE hotspots_tracks SET status = ? WHERE playthrough_id = ? AND campaign = ? AND contract_seq = ? AND num = ? AND status = ?`),
		TrackCompleted, playthroughID, campaign, seq, num, TrackPlanned)
	if err != nil {
		return TrackLedger{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return TrackLedger{}, ErrNoTrack
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE named_pilots SET wounded = 0 WHERE playthrough_id = ? AND campaign = ? AND wounded <> 0`), playthroughID, campaign); err != nil {
		return TrackLedger{}, err
	}
	for _, p := range d.Pilots {
		mvp, wounded, fallen := 0, 0, 0
		if p.MVP && !p.KIA {
			mvp = 1
		}
		if p.Wounded && !p.KIA {
			wounded = 1
		}
		if p.KIA {
			fallen = 1
		}
		r, err := tx.ExecContext(ctx, s.q(`UPDATE named_pilots SET sp_total = sp_total + ?, mvps = mvps + ?, wounded = ?, fallen = ? WHERE id = ? AND playthrough_id = ? AND campaign = ? AND fallen = 0`),
			p.SP, mvp, wounded, fallen, p.ID, playthroughID, campaign)
		if err != nil {
			return TrackLedger{}, err
		}
		if c, _ := r.RowsAffected(); c == 0 {
			return TrackLedger{}, ErrOutcomePilot
		}
	}
	if d.WriteBack != nil {
		var data string
		if err := tx.QueryRowContext(ctx, s.q(`SELECT hangar FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&data); err != nil {
			return TrackLedger{}, err
		}
		if data != "" {
			hangar, err := decodeHangar(data)
			if err != nil {
				return TrackLedger{}, err
			}
			if _, err := d.WriteBack(hangar); err != nil {
				return TrackLedger{}, err
			}
			if err := s.saveHangar(ctx, tx, playthroughID, campaign, hangar, 0); err != nil {
				return TrackLedger{}, err
			}
		}
	}
	if d.Result != nil {
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE hotspots_tracks SET result = ? WHERE playthrough_id = ? AND campaign = ? AND contract_seq = ? AND num = ?`),
			d.Result(), playthroughID, campaign, seq, num); err != nil {
			return TrackLedger{}, err
		}
	}
	var l hotspots.Ledger
	var since, month int
	if err := tx.QueryRowContext(ctx, s.q(`SELECT warchest, debt, debt_since, month FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).
		Scan(&l.Warchest, &l.Debt, &since, &month); err != nil {
		return TrackLedger{}, err
	}
	toDebt := l.Gain(d.Gain)
	if d.Owe > 0 && l.Charge(d.Owe) && since == 0 {
		since = month
	}
	if d.Spend > 0 {
		if l.Debt > 0 {
			return TrackLedger{}, ErrInDebt
		}
		if l.Warchest < d.Spend {
			return TrackLedger{}, ErrOutcomeFunds
		}
		l.Warchest -= d.Spend
	}
	if l.Debt == 0 {
		since = 0
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE campaign_runs SET warchest = ?, debt = ?, debt_since = ?, rest = '' WHERE playthrough_id = ? AND campaign = ?`), l.Warchest, l.Debt, since, playthroughID, campaign); err != nil {
		return TrackLedger{}, err
	}
	if d.Credit > 0 { // Exchange salvage: for repairs this month, added to any already paid in it
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE campaign_runs SET repair_credit = CASE WHEN repair_credit_month = ? THEN repair_credit + ? ELSE ? END, repair_credit_month = ? WHERE playthrough_id = ? AND campaign = ?`),
			month, d.Credit, d.Credit, month, playthroughID, campaign); err != nil {
			return TrackLedger{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, s.q(`DELETE FROM mekbay_operations WHERE playthrough_id = ? AND campaign = ? AND scenario_id = ?`), playthroughID, campaign, d.ID); err != nil {
		return TrackLedger{}, err
	}
	return TrackLedger{Warchest: l.Warchest, Debt: l.Debt, ToDebt: toDebt}, tx.Commit()
}

// RepairCredit is a command's Exchange salvage SP left for repairs in a month (0 once the month is over).
func (s *Store) RepairCredit(ctx context.Context, playthroughID, campaign string, month int) (int, error) {
	var credit, m int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT repair_credit, repair_credit_month FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&credit, &m)
	if err != nil || m != month {
		return 0, err
	}
	return credit, nil
}

// SpendRepairCredit takes SP from a command's Exchange salvage credit for repairs in a month (never below zero).
func (s *Store) SpendRepairCredit(ctx context.Context, playthroughID, campaign string, month, sp int) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE campaign_runs SET repair_credit = CASE WHEN repair_credit > ? THEN repair_credit - ? ELSE 0 END WHERE playthrough_id = ? AND campaign = ? AND repair_credit_month = ?`),
		sp, sp, playthroughID, campaign, month)
	return err
}
