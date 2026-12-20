package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/davidzech/Battletech/internal/hotspots"
)

// A Hot Spots command signs a contract, pays a month and ends it, all with its warchest, Scale, Reputation and month; a second contract can't be signed while one
// is in force; a rollback puts the contracts and the month paid back; deleting the run deletes its contracts.
func TestHotSpotsContracts(t *testing.T) {
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hotSpotsContracts(t, s)
}

// TestHotSpotsContractsPostgres runs only when TEST_DATABASE_URL points at a throwaway PostgreSQL database.
func TestHotSpotsContractsPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	s, err := OpenPostgres(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	hotSpotsContracts(t, s)
}

func hotSpotsContracts(t *testing.T, s *Store) {
	ctx := context.Background()
	id := testAccount + strconv.FormatInt(time.Now().UnixNano(), 36) // this run's own (a Postgres database may hold an earlier run's)
	if _, err := s.EnsurePlaythrough(ctx, id); err != nil {
		t.Fatal(err)
	}
	april := 3151*12 + 3
	if err := s.StartRunWith(ctx, id, "hotspots", RunStart{Hangar: testHangar("Tigers"), Warchest: 3000, Players: 1, Standing: Standing{Scale: 1, Reputation: 1, Month: april, System: "Tybalt"}}); err != nil {
		t.Fatal(err)
	}
	if st, err := s.HotSpots(ctx, id, "hotspots"); err != nil || len(st.Contracts) != 0 || st.PaidMonth != 0 || st.Active() != nil {
		t.Fatalf("a new command: %+v %v", st, err)
	}
	if err := s.AddCheckpoint(ctx, id, "hotspots", "Start"); err != nil {
		t.Fatal(err)
	}
	terms := hotspots.Steps{BasePay: 8, Command: 7, Salvage: 8, Support: 5, Transport: 8}
	got, err := s.EditHotSpots(ctx, id, "hotspots", func(e *HotSpotsEdit) error {
		if e.Warchest != 3000 || e.Month != april || e.Active != nil || e.System != "Tybalt" {
			t.Errorf("read: %+v", e)
		}
		e.Warchest -= 150
		e.System = "Tikonov"
		e.Scale, e.PaidMonth = 2, april
		e.Sign = &Contract{Name: "Sundown", Employer: "Le Blanc", Kind: "Raid", Months: 3, Scale: 2, Offered: terms.Set(hotspots.BasePay, 7), Terms: terms, ReputationUsed: 1, SignedMonth: april, MonthsPaid: 1,
			Origin: "Tybalt", Destination: "Tikonov", Jumps: 1, Tracks: []hotspots.Track{{Month: 2, Type: "Recon", Role: hotspots.Attacker}}, TracksRolled: true}
		return nil
	})
	if err != nil || got.Sign.Seq != 1 {
		t.Fatalf("signing: %+v %v", got, err)
	}
	if _, err := s.EditHotSpots(ctx, id, "hotspots", func(e *HotSpotsEdit) error {
		e.Sign = &Contract{Name: "Another", Months: 1, Scale: 1, Terms: terms, Offered: terms}
		return nil
	}); !errors.Is(err, ErrUnderContract) {
		t.Errorf("a second contract in force: %v", err)
	}
	st, err := s.HotSpots(ctx, id, "hotspots")
	if a := st.Active(); err != nil || a == nil || a.Name != "Sundown" || a.Terms != terms || a.Offered.BasePay != 7 || a.MonthsLeft() != 2 || st.PaidMonth != april ||
		a.Origin != "Tybalt" || a.Destination != "Tikonov" || a.Jumps != 1 || !a.TracksRolled || len(a.Tracks) != 1 || a.Tracks[0].Type != "Recon" {
		t.Fatalf("in force: %+v %v", st, err)
	}
	if run, _, _ := s.Run(ctx, id, "hotspots"); run.Warchest != 2850 || run.Scale != 2 || run.System != "Tikonov" {
		t.Errorf("the run after signing: %+v", run)
	}
	if err := s.AddCheckpoint(ctx, id, "hotspots", "Signed"); err != nil {
		t.Fatal(err)
	}
	// A month, then the contract ends victorious.
	if _, err := s.EditHotSpots(ctx, id, "hotspots", func(e *HotSpotsEdit) error {
		if e.Active == nil || e.Active.Seq != 1 {
			t.Errorf("the contract in force: %+v", e.Active)
		}
		e.Month, e.PaidMonth = april+1, april+1
		e.Active.MonthsPaid++
		e.Active.Outcome, e.Active.EndedMonth = ContractVictory, april+1
		e.Reputation++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st, _ = s.HotSpots(ctx, id, "hotspots")
	if len(st.Contracts) != 1 || st.Active() != nil || st.Contracts[0].Outcome != ContractVictory || st.Contracts[0].MonthsPaid != 2 || st.PaidMonth != april+1 {
		t.Fatalf("ended: %+v", st)
	}
	// Rolling back to the signing puts the contract back in force.
	cps, _ := s.Checkpoints(ctx, id, "hotspots")
	if err := s.RestoreCheckpoint(ctx, id, "hotspots", cps[0].Seq); err != nil {
		t.Fatal(err)
	}
	st, _ = s.HotSpots(ctx, id, "hotspots")
	if a := st.Active(); a == nil || a.MonthsPaid != 1 || st.PaidMonth != april {
		t.Errorf("rolled back to the signing: %+v", st)
	}
	// Back to the start: no contracts.
	if err := s.RestoreCheckpoint(ctx, id, "hotspots", cps[1].Seq); err != nil {
		t.Fatal(err)
	}
	if st, _ = s.HotSpots(ctx, id, "hotspots"); len(st.Contracts) != 0 || st.PaidMonth != 0 {
		t.Errorf("rolled back to the start: %+v", st)
	}
	if run, _, _ := s.Run(ctx, id, "hotspots"); run.Warchest != 3000 || run.Scale != 1 {
		t.Errorf("the run at the start: %+v", run)
	}
	// A failing edit changes nothing.
	if _, err := s.EditHotSpots(ctx, id, "hotspots", func(e *HotSpotsEdit) error { e.Warchest = 0; return errors.New("no") }); err == nil {
		t.Error("the edit's error")
	}
	if run, _, _ := s.Run(ctx, id, "hotspots"); run.Warchest != 3000 {
		t.Errorf("a failed edit: %+v", run)
	}
	if _, err := s.EditHotSpots(ctx, id, "hotspots", func(e *HotSpotsEdit) error {
		e.Sign = &Contract{Name: "Again", Months: 1, Scale: 1, Terms: terms, Offered: terms}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteRun(ctx, id, "hotspots"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.DB().QueryRow(s.Rebind(`SELECT COUNT(*) FROM hotspots_contracts WHERE playthrough_id = ?`), id).Scan(&n); err != nil || n != 0 {
		t.Errorf("contracts left after deleting the run: %d %v", n, err)
	}
}
