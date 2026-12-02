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
