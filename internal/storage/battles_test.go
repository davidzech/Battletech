package storage

import (
	"context"
	"path/filepath"
	"testing"
)

// A battle keeps the hangar units it deployed; a database from before they were kept reads none.
func TestBattleDeployedUnits(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "deployed.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnsurePlaythrough(ctx, "pt"); err != nil {
		t.Fatal(err)
	}
	op := MekBayOperation{OpForInstance: "o", OperationID: "op", Deployed: []DeployedUnit{{ID: "u1", Name: "Mad Dog"}, {ID: "u2", Name: "Kit Fox"}}}
	if err := s.SaveMekBayOperation(ctx, "pt", "c", "s", op); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := s.MekBayOperation(ctx, "pt", "c", "s"); err != nil || !ok || len(got.Deployed) != 2 || got.Deployed[1].Name != "Kit Fox" {
		t.Fatalf("the battle: %+v %v %v", got, ok, err)
	}
	// A database from before: no deployed column, then migrated.
	if _, err := s.db.Exec(`ALTER TABLE mekbay_operations DROP COLUMN deployed`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, ok, err := s.MekBayOperation(ctx, "pt", "c", "s"); err != nil || !ok || got.Deployed != nil || got.OperationID != "op" {
		t.Fatalf("the battle after the migration: %+v %v %v", got, ok, err)
	}
}

// A battle keeps its crews (named pilots by unit ID): a map, an empty one (no named pilots) apart from none (a battle from before), and an older database's
// battle, migrated, has none.
func TestBattleCrew(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "crew.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnsurePlaythrough(ctx, "pt"); err != nil {
		t.Fatal(err)
	}
	for scenario, crew := range map[string]map[string]string{"full": {"u1": "Alrek"}, "empty": {}} {
		if err := s.SaveMekBayOperation(ctx, "pt", "c", scenario, MekBayOperation{OperationID: "op", Crew: crew}); err != nil {
			t.Fatal(err)
		}
		got, _, err := s.MekBayOperation(ctx, "pt", "c", scenario)
		if err != nil || got.Crew == nil || len(got.Crew) != len(crew) || got.Crew["u1"] != crew["u1"] {
			t.Errorf("%s: %+v %v", scenario, got.Crew, err)
		}
	}
	if _, err := s.db.Exec(`ALTER TABLE mekbay_operations DROP COLUMN crew`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, _, err := s.MekBayOperation(ctx, "pt", "c", "full"); err != nil || got.Crew != nil {
		t.Errorf("after the migration: %+v %v", got.Crew, err)
	}
}
