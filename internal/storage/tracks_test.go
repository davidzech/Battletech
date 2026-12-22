package storage

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/davidzech/Battletech/internal/pilot"
)

// A command plans a track (one at a time), cancels it while it has no battle, plans it again and completes it: its pilots paid, the MVP counted, the wounded
// marked, the money taken in (half to the debt), salvage bought from what is left, Exchange credit kept for the month; a rollback forgets it.
func TestHotSpotsTracks(t *testing.T) {
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	id := testAccount + strconv.FormatInt(time.Now().UnixNano(), 36)
	if _, err := s.EnsurePlaythrough(ctx, id); err != nil {
		t.Fatal(err)
	}
	april := 3151*12 + 3
	if err := s.StartRunWith(ctx, id, "hotspots", RunStart{Hangar: testHangar("Tigers"), Warchest: 1000, Players: 1, Standing: Standing{Scale: 1, Reputation: 1, Month: april, System: "Tybalt"}}); err != nil {
		t.Fatal(err)
	}
	aiko, err := s.AddPilot(ctx, id, "hotspots", "Aiko", "", pilot.SPAllocation{}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddCheckpoint(ctx, id, "hotspots", "Start"); err != nil {
		t.Fatal(err)
	}
	tr, err := s.PlanTrack(ctx, id, "hotspots", Track{Seq: 1, Month: april, Name: "Recon", Kind: "Recon", Role: "Attacker", Scale: 1, OpFor: "{}", OpForName: "Raiders", OpForBV: 3000})
	if err != nil || tr.Num != 1 || TrackID(tr.Seq, tr.Num) != "track-1-1" {
		t.Fatalf("plan: %+v %v", tr, err)
	}
	if _, err := s.PlanTrack(ctx, id, "hotspots", Track{Seq: 1, Scale: 1}); !errors.Is(err, ErrTrackPlanned) {
		t.Errorf("a second planned track: %v", err)
	}
	if err := s.CancelTrack(ctx, id, "hotspots", "track-1-1"); err != nil {
		t.Fatal(err)
	}
	if tr, err = s.PlanTrack(ctx, id, "hotspots", Track{Seq: 1, Month: april, Name: "Recon", Scale: 1, Hires: []string{"avery", "morgan"}}); err != nil || tr.Num != 1 {
		t.Fatalf("plan again: %+v %v", tr, err)
	}
	if got, ok, err := s.TrackByID(ctx, id, "hotspots", "track-1-1"); !ok || err != nil || len(got.Hires) != 2 || got.Hires[1] != "morgan" {
		t.Errorf("its hires: %+v %v", got, err)
	}
	if _, err := s.DB().ExecContext(ctx, s.q(`UPDATE campaign_runs SET debt = 100, debt_since = ? WHERE playthrough_id = ?`), april, id); err != nil {
		t.Fatal(err)
	}
	// A unit repaired this month rests for the month's next track only: not in another month, and not once a track has been fought.
	if err := s.MarkResting(ctx, id, "hotspots", april, "u1"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkResting(ctx, id, "hotspots", april, "u2"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkResting(ctx, id, "hotspots", april, "u1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Resting(ctx, id, "hotspots", april); len(got) != 2 {
		t.Errorf("resting in the month: %v", got)
	}
	if got, _ := s.Resting(ctx, id, "hotspots", april+1); len(got) != 0 {
		t.Errorf("resting in the next month: %v", got)
	}
	// In debt a purchase is refused, and nothing changes.
	if _, err := s.CompleteTrack(ctx, id, "hotspots", TrackDone{ID: "track-1-1", Gain: 100, Spend: 10}); !errors.Is(err, ErrInDebt) {
		t.Errorf("buying in debt: %v", err)
	}
	l, err := s.CompleteTrack(ctx, id, "hotspots", TrackDone{ID: "track-1-1", Result: func() string { return `{"result":"successful"}` }, Gain: 500, Credit: 150,
		Pilots: []TrackPilot{{ID: aiko.ID, SP: 120, MVP: true, Wounded: true}}})
	if err != nil || l.ToDebt != 100 || l.Debt != 0 || l.Warchest != 1400 {
		t.Fatalf("complete: %+v %v", l, err)
	}
	if _, err := s.CompleteTrack(ctx, id, "hotspots", TrackDone{ID: "track-1-1"}); !errors.Is(err, ErrNoTrack) {
		t.Errorf("completed twice: %v", err)
	}
	if got, _ := s.Resting(ctx, id, "hotspots", april); len(got) != 0 {
		t.Errorf("a track fought makes the resting units ready: %v", got)
	}
	ps, _ := s.Pilots(ctx, id, "hotspots")
	if p := ps[0]; p.TotalSP != 120 || p.MVPs != 1 || !p.Wounded {
		t.Errorf("Aiko: %+v", p)
	}
	if c, _ := s.RepairCredit(ctx, id, "hotspots", april); c != 150 {
		t.Errorf("the Exchange credit: %d", c)
	}
	if c, _ := s.RepairCredit(ctx, id, "hotspots", april+1); c != 0 {
		t.Errorf("the credit the next month: %d", c)
	}
	ts, _ := s.Tracks(ctx, id, "hotspots")
	if len(ts) != 1 || ts[0].Status != TrackCompleted || ts[0].Result == "" {
		t.Errorf("tracks: %+v", ts)
	}
	cps, _ := s.Checkpoints(ctx, id, "hotspots")
	if err := s.RestoreCheckpoint(ctx, id, "hotspots", cps[0].Seq); err != nil {
		t.Fatal(err)
	}
	if ts, _ := s.Tracks(ctx, id, "hotspots"); len(ts) != 0 {
		t.Errorf("rolled back: %+v", ts)
	}
}
