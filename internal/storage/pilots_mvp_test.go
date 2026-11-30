package storage

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/pilot"
)

// A pilot's MVP count: added by a database from before it (every pilot starts at 0), raised by one for each mission committed with them as MVP, and undone by
// a rollback like the rest of the pilot's row.
func TestPilotMVPs(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnsurePlaythrough(ctx, "pt"); err != nil {
		t.Fatal(err)
	}
	if err := s.StartRun(ctx, "pt", "camp", []byte(`{"name":"h","groups":[]}`)); err != nil {
		t.Fatal(err)
	}
	p, err := s.AddPilot(ctx, "pt", "camp", "Alrek", "", pilot.SPAllocation{}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`ALTER TABLE named_pilots DROP COLUMN mvps`); err != nil { // a database from before the count
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mvps := func() int {
		t.Helper()
		ps, err := s.Pilots(ctx, "pt", "camp")
		if err != nil || len(ps) != 1 {
			t.Fatalf("pilots: %v %v", ps, err)
		}
		return ps[0].MVPs
	}
	if n := mvps(); n != 0 {
		t.Fatalf("an existing pilot starts at 0 MVPs, has %d", n)
	}
	if err := s.AddCheckpoint(ctx, "pt", "camp", "Start"); err != nil {
		t.Fatal(err)
	}
	for _, sc := range []string{"s1", "s2"} {
		res := content.OutcomeResult{Pilots: []content.PilotOutcome{{PilotID: p.ID, Name: "Alrek", Status: "active", MVP: true}}}
		if err := s.CompleteWithOutcome(ctx, "pt", "camp", sc, res, nil); err != nil {
			t.Fatal(err)
		}
	}
	// A mission they were not the MVP of leaves the count.
	if err := s.CompleteWithOutcome(ctx, "pt", "camp", "s3", content.OutcomeResult{Pilots: []content.PilotOutcome{{PilotID: p.ID, Name: "Alrek", Status: "active"}}}, nil); err != nil {
		t.Fatal(err)
	}
	if n := mvps(); n != 2 {
		t.Fatalf("two missions as MVP: %d", n)
	}
	cps, err := s.Checkpoints(ctx, "pt", "camp")
	if err != nil || len(cps) != 1 { // only the start: the site takes the others
		t.Fatalf("checkpoints: %v %v", cps, err)
	}
	if err := s.RestoreCheckpoint(ctx, "pt", "camp", cps[0].Seq); err != nil {
		t.Fatal(err)
	}
	if n := mvps(); n != 0 {
		t.Fatalf("a rollback to the start undoes the MVPs: %d", n)
	}
}

// Wounds: a mission's outcome wounds the pilots whose crews took hits (not one killed); the next mission's completion heals them, since a wounded pilot sat
// it out, and wounds whoever it wounds. A database from before wounds gains the column.
func TestWoundsHealAfterTheNextMission(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "wounds.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnsurePlaythrough(ctx, "pt"); err != nil {
		t.Fatal(err)
	}
	if err := s.StartRun(ctx, "pt", "camp", []byte(`{"name":"h","groups":[]}`)); err != nil {
		t.Fatal(err)
	}
	a, err := s.AddPilot(ctx, "pt", "camp", "Alrek", "", pilot.SPAllocation{}, 4)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.AddPilot(ctx, "pt", "camp", "Katarina", "", pilot.SPAllocation{}, 4)
	if err != nil {
		t.Fatal(err)
	}
	// A database from before wounds: opened again, the column is added and every pilot is healthy.
	if _, err := s.db.Exec(`ALTER TABLE named_pilots DROP COLUMN wounded`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wounded := func() map[string]bool {
		ps, _ := s.Pilots(ctx, "pt", "camp")
		out := map[string]bool{}
		for _, p := range ps {
			out[p.Name] = p.Wounded
		}
		return out
	}
	if w := wounded(); len(w) != 2 || w["Alrek"] || w["Katarina"] {
		t.Fatalf("after the migration: %v", w)
	}
	if err := s.CompleteWithOutcome(ctx, "pt", "camp", "s1", content.OutcomeResult{Pilots: []content.PilotOutcome{{PilotID: a.ID, Name: "Alrek", Wounded: true}, {PilotID: b.ID, Name: "Katarina"}}}, nil); err != nil {
		t.Fatal(err)
	}
	if w := wounded(); !w["Alrek"] || w["Katarina"] {
		t.Fatalf("after s1: %v", w)
	}
	if err := s.CompleteWithOutcome(ctx, "pt", "camp", "s2", content.OutcomeResult{Pilots: []content.PilotOutcome{{PilotID: b.ID, Name: "Katarina", Wounded: true}}}, nil); err != nil {
		t.Fatal(err)
	}
	if w := wounded(); w["Alrek"] || !w["Katarina"] {
		t.Fatalf("after s2 Alrek is healed and Katarina wounded: %v", w)
	}
}
