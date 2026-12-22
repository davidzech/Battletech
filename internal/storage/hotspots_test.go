package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/davidzech/Battletech/internal/hotspots"
)

// A Hot Spots command starts with its Scale, Reputation, region, faction, month, handicap rule and Tracking Jumps with its system, which Advanced Management sets and a rollback restores; any other run has neither.
func TestRunStanding(t *testing.T) {
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	id := testAccount
	if _, err := s.EnsurePlaythrough(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := s.StartRunWith(ctx, id, "hotspots", RunStart{Hangar: testHangar("Tigers"), Warchest: 6000, Players: 1, ForceName: "Henshin Tigers", Standing: Standing{Scale: 2, Reputation: 1, Location: "Draconis Reach", Faction: "Mercenary", Month: 3151*12 + 3, Handicap: true, TrackingJumps: true, System: "Tybalt"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.StartRun(ctx, id, "narrative", testHangar("Wolves")); err != nil {
		t.Fatal(err)
	}
	run, ok, err := s.Run(ctx, id, "hotspots")
	if err != nil || !ok || run.Scale != 2 || run.Reputation != 1 || run.Location != "Draconis Reach" || run.Faction != "Mercenary" || run.Month != 3151*12+3 || !run.Handicap || !run.TrackingJumps || run.System != "Tybalt" || run.Warchest != 6000 || run.ForceName != "Henshin Tigers" {
		t.Fatalf("the command as started: %+v %v %v", run, ok, err)
	}
	if other, _, _ := s.Run(ctx, id, "narrative"); other.Scale != 0 || other.Reputation != 0 || other.Standing != (Standing{}) {
		t.Errorf("a narrative run has no Scale or Reputation: %+v", other)
	}
	if err := s.AddCheckpoint(ctx, id, "hotspots", "Start"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStanding(ctx, id, "hotspots", Standing{3, -2, "Hinterlands", "", 3152 * 12, false, false, true, ""}); err != nil {
		t.Fatal(err)
	}
	if runs, err := s.Runs(ctx, id, "hotspots"); err != nil || len(runs) != 1 || runs[0].Scale != 3 || runs[0].Reputation != -2 || runs[0].Location != "Hinterlands" || runs[0].Faction != "" || runs[0].Month != 3152*12 || runs[0].Handicap || runs[0].TrackingJumps || !runs[0].MechCommander || runs[0].System != "" {
		t.Fatalf("after setting the standing: %+v %v", runs, err)
	}
	if err := s.SetStanding(ctx, id, "nothing", Standing{Scale: 1}); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("setting a run that doesn't exist: %v", err)
	}
	cps, err := s.Checkpoints(ctx, id, "hotspots")
	if err != nil || len(cps) != 1 {
		t.Fatal(cps, err)
	}
	if err := s.RestoreCheckpoint(ctx, id, "hotspots", cps[0].Seq); err != nil {
		t.Fatal(err)
	}
	if run, _, _ := s.Run(ctx, id, "hotspots"); run.Scale != 2 || run.Reputation != 1 || run.Standing != (Standing{2, 1, "Draconis Reach", "Mercenary", 3151*12 + 3, true, true, false, "Tybalt"}) {
		t.Errorf("a rollback restores the standing: %+v", run)
	}
}

// A database from before Scale, Reputation, location, faction, month, handicap rule and Tracking Jumps gets the columns, 0 on its runs.
func TestRunStandingMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id := testAccount
	if _, err := s.EnsurePlaythrough(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := s.StartRun(ctx, id, "camp", testHangar("Old")); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`ALTER TABLE campaign_runs DROP COLUMN scale`, `ALTER TABLE campaign_runs DROP COLUMN reputation`, `ALTER TABLE campaign_runs DROP COLUMN location`, `ALTER TABLE campaign_runs DROP COLUMN faction`, `ALTER TABLE campaign_runs DROP COLUMN month`, `ALTER TABLE campaign_runs DROP COLUMN handicap`, `ALTER TABLE campaign_runs DROP COLUMN tracking_jumps`, `ALTER TABLE campaign_runs DROP COLUMN star_system`, `ALTER TABLE campaign_runs DROP COLUMN debt`, `ALTER TABLE campaign_runs DROP COLUMN debt_since`, `ALTER TABLE campaign_runs DROP COLUMN trip`, `ALTER TABLE campaign_runs DROP COLUMN hall_used`, `ALTER TABLE campaign_runs DROP COLUMN hall_standard`, `ALTER TABLE campaign_runs DROP COLUMN market`, `ALTER TABLE campaign_runs DROP COLUMN bsp`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	run, ok, err := s.Run(ctx, id, "camp")
	if err != nil || !ok || run.Standing != (Standing{MechCommander: true}) || // a command from before plays 'Mech Commander
		run.ForceName != "" || run.Debt != 0 || run.DebtSince != 0 {
		t.Fatalf("an old run after the migration: %+v %v %v", run, ok, err)
	}
	if st, err := s.HotSpots(ctx, id, "camp"); err != nil || st.Trip != nil || st.Hall != (hotspots.HallAllowance{}) || st.Market.Month != 0 || len(st.Market.Bought) != 0 {
		t.Fatalf("an old run's trip and hall allowance after the migration: %+v %v", st, err)
	}
}

// Contracts from before trips, offers, tracks and travel months get no origin, destination, jumps, offer, tracks or travel.
func TestContractTripMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id := testAccount
	if _, err := s.EnsurePlaythrough(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := s.StartRun(ctx, id, "hotspots", testHangar("Old")); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`ALTER TABLE hotspots_contracts DROP COLUMN origin`, `ALTER TABLE hotspots_contracts DROP COLUMN destination`, `ALTER TABLE hotspots_contracts DROP COLUMN jumps`, `ALTER TABLE hotspots_contracts DROP COLUMN offer`, `ALTER TABLE hotspots_contracts DROP COLUMN tracks`, `ALTER TABLE hotspots_contracts DROP COLUMN travel_months`, `ALTER TABLE hotspots_contracts DROP COLUMN deferred`, `ALTER TABLE hotspots_contracts DROP COLUMN sitting_out`, `ALTER TABLE hotspots_tracks DROP COLUMN hires`, `ALTER TABLE hotspots_tracks DROP COLUMN complications`, `ALTER TABLE hotspots_tracks DROP COLUMN terrain`,
		`INSERT INTO hotspots_contracts (playthrough_id, campaign, seq, name, months, scale, offered, terms) VALUES ('` + id + `', 'hotspots', 1, 'Old', 3, 1, '{}', '{}')`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	st, err := s.HotSpots(ctx, id, "hotspots")
	if err != nil || len(st.Contracts) != 1 || st.Contracts[0].Name != "Old" || st.Contracts[0].Origin != "" || st.Contracts[0].Destination != "" || st.Contracts[0].Jumps != 0 || st.Contracts[0].Offer != "" || st.Contracts[0].TracksRolled || st.Contracts[0].Travel != 0 || st.Contracts[0].Deferred != 0 || len(st.Contracts[0].SittingOut) != 0 {
		t.Fatalf("an old contract after the migration: %+v %v", st, err)
	}
}

// Commands from before systems are placed at their region's hall, or the fallback; a command with a system, and another campaign's run, keep theirs.
func TestSetMissingSystems(t *testing.T) {
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	start := func(id, key, region, system string) {
		t.Helper()
		if _, err := s.EnsurePlaythrough(ctx, id); err != nil {
			t.Fatal(err)
		}
		if err := s.StartRunWith(ctx, id, key, RunStart{Hangar: testHangar("F"), Players: 1, ForceName: "F", Standing: Standing{Scale: 1, Location: region, System: system}}); err != nil {
			t.Fatal(err)
		}
	}
	start("a", "hotspots", "Draconis Reach", "")
	start("a", "hotspots~2", "Hinterlands", "")
	start("b", "hotspots", "", "")
	start("c", "hotspots", "Draconis Reach", "Le Blanc")
	start("c", "narrative", "", "")
	n, err := s.SetMissingSystems(ctx, "hotspots", map[string]string{"Draconis Reach": "Tybalt", "Hinterlands": "Matahari"}, "Tybalt")
	if err != nil || n != 3 {
		t.Fatalf("placed %d: %v", n, err)
	}
	for _, c := range []struct{ id, key, want string }{{"a", "hotspots", "Tybalt"}, {"a", "hotspots~2", "Matahari"}, {"b", "hotspots", "Tybalt"}, {"c", "hotspots", "Le Blanc"}, {"c", "narrative", ""}} {
		if run, _, _ := s.Run(ctx, c.id, c.key); run.System != c.want {
			t.Errorf("%s %s: at %q, want %q", c.id, c.key, run.System, c.want)
		}
	}
	if n, _ := s.SetMissingSystems(ctx, "hotspots", map[string]string{"Draconis Reach": "Tybalt"}, "Tybalt"); n != 0 {
		t.Errorf("placed %d again", n)
	}
}
