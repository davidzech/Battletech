package storage

import (
	"context"
	"path/filepath"
	"testing"
)

// A run from before the Scrapyard gets its column, bought nothing; a wreck bought is recorded once a month, and a pending one is settled once.
func TestScrapyard(t *testing.T) {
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
	if _, err := s.db.Exec(`ALTER TABLE campaign_runs DROP COLUMN scrapyard`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	st, err := s.HotSpots(ctx, id, "hotspots")
	if err != nil || st.Scrap != (ScrapState{}) {
		t.Fatalf("an old run: %+v %v", st.Scrap, err)
	}
	if _, err := s.db.Exec(`UPDATE campaign_runs SET warchest = 1000`); err != nil {
		t.Fatal(err)
	}
	charge := func(map[string]any) (int, error) { return -300, nil }
	buy := MarketBuy{Month: 40000, Scrap: &ScrapBuy{Pending: "BMAtlas_AS7K"}}
	if w, err := s.EditHangarMarket(ctx, id, "hotspots", BattleGuard{}, buy, charge); err != nil || w != 700 {
		t.Fatalf("buy: %d %v", w, err)
	}
	if _, err := s.EditHangarMarket(ctx, id, "hotspots", BattleGuard{}, buy, charge); err != ErrScrapBought {
		t.Errorf("twice in a month: %v", err)
	}
	if st, _ := s.HotSpots(ctx, id, "hotspots"); st.Scrap != (ScrapState{Month: 40000, Pending: "BMAtlas_AS7K", Since: 40000}) {
		t.Errorf("recorded: %+v", st.Scrap)
	}
	if d, err := s.RecoverScrap(ctx, id, "hotspots", nil); err != nil || d != "BMAtlas_AS7K" {
		t.Errorf("recover: %q %v", d, err)
	}
	if d, _ := s.RecoverScrap(ctx, id, "hotspots", nil); d != "" {
		t.Error("settled twice")
	}
}
