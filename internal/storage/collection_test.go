package storage

import (
	"context"
	"testing"
)

// A collection set during the game is in force from the month given; the one before it stays until then. Replacements are kept once and not overwritten.
func TestCollectionAndSwaps(t *testing.T) {
	s, err := OpenSQLite(t.TempDir() + "/c.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if c, err := s.Collection(ctx, "p", "hotspots"); err != nil || c.For(5) != "" {
		t.Fatalf("none yet: %+v %v", c, err)
	}
	if err := s.SetCollection(ctx, "p", "hotspots", "a:Owned", 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCollection(ctx, "p", "hotspots", "b:Other", 11, 10); err != nil {
		t.Fatal(err)
	}
	c, _ := s.Collection(ctx, "p", "hotspots")
	if c.For(10) != "a:Owned" || c.For(11) != "b:Other" {
		t.Errorf("a change takes effect from its month: %+v", c)
	}
	if err := s.SaveCollectionCache(ctx, "p", "hotspots", "b:Other", `{"name":"x"}`); err != nil {
		t.Fatal(err)
	}
	if c, _ = s.Collection(ctx, "p", "hotspots"); c.CacheSource != "b:Other" {
		t.Errorf("the list read is kept: %+v", c)
	}
	if err := s.SaveSwaps(ctx, "p", "hotspots", 10, []Swap{{"at:Tybalt", 0, "BMAtlas_AS7K", "BMLocust_LCT3M"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSwaps(ctx, "p", "hotspots", 10, []Swap{{"at:Tybalt", 0, "BMAtlas_AS7K", "BMCatapult_CPLTC5"}}); err != nil {
		t.Fatal(err)
	}
	m, _ := s.Swaps(ctx, "p", "hotspots", 10)
	if m[SwapKey("at:Tybalt", 0, "BMAtlas_AS7K")] != "BMLocust_LCT3M" || len(m) != 1 {
		t.Errorf("the first replacement stands: %v", m)
	}
}
