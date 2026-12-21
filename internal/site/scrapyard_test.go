package site

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// The Scrapyard: a month's wreck is in the market's JSON anywhere, bought once a month at half its BV, joining the hangar destroyed or crippled; a Nearly
// Impossible one is charged now and settled by its 1D6 as the next month begins, with a History line.
func TestHotSpotsScrapyard(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "scrapyardgoblins77"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	start := 3151*12 + 3
	// A month with a wreck that arrives at once, and one with a Nearly Impossible wreck whose recovery saves it.
	var now, nearly int
	for m := start; m < start+400 && (now == 0 || nearly == 0); m++ {
		sc := hotspots.RollScrapyard(hotspots.Seed(pt, "hotspots", "scrapyard", strconv.Itoa(m)))
		switch {
		case sc.Condition != hotspots.ScrapNearlyImpossible && now == 0:
			now = m
		case sc.Condition == hotspots.ScrapNearlyImpossible && nearly == 0:
			if _, saved := hotspots.ScrapRecovery(hotspots.Seed(pt, "hotspots", "scrapyard-recovery", strconv.Itoa(m))); saved {
				nearly = m
			}
		}
	}
	if now == 0 || nearly == 0 {
		t.Fatal("no months to test")
	}
	setMonth := func(m int) {
		t.Helper()
		if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = 20000, month = ?, paid_month = ?`, m, m); err != nil {
			t.Fatal(err)
		}
	}
	buy := func() (int, string) {
		t.Helper()
		res := post(t, srv, "/api/hotspots/scrapyard/buy", url.Values{"campaign": {"hotspots"}}, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	units := func() []mekbay.HangarUnit {
		t.Helper()
		h, err := (&Server{store: store}).loadHangar(ctx, pt, "hotspots")
		if err != nil {
			t.Fatal(err)
		}
		return h.Units
	}

	setMonth(now)
	sc, v := scrapOffer(pt, &content.Campaign{Key: "hotspots"}, now, storageScrap(t, store, pt), nil)
	u, _ := catalog.ByName(sc.Unit)
	if v.Price != u.BV/2 || v.Bought {
		t.Fatalf("the offer: %+v", v)
	}
	before := len(units())
	if code, msg := buy(); code != http.StatusOK {
		t.Fatalf("buy: %d %q", code, msg)
	}
	run, _, _ := store.Run(ctx, pt, "hotspots")
	if run.Warchest != 20000-v.Price {
		t.Errorf("warchest %d", run.Warchest)
	}
	got := units()
	if len(got) != before+1 || got[len(got)-1].Unit != sc.Unit {
		t.Fatalf("the wreck isn't in the hangar: %+v", got)
	}
	cond, _ := mekbay.ConditionOf(got[len(got)-1], u.Tons, u.Engine)
	if want := map[hotspots.ScrapCondition]mekbay.Condition{hotspots.ScrapDestroyed: mekbay.CondDestroyed, hotspots.ScrapCrippled: mekbay.CondCrippled}[sc.Condition]; cond != want {
		t.Errorf("a %s wreck arrives %s", sc.Condition, cond)
	}
	if code, msg := buy(); code != http.StatusConflict || !strings.Contains(msg, "this month already") {
		t.Errorf("twice in a month: %d %q", code, msg)
	}

	setMonth(nearly)
	sc, _ = scrapOffer(pt, &content.Campaign{Key: "hotspots"}, nearly, storageScrap(t, store, pt), nil)
	before = len(units())
	if code, msg := buy(); code != http.StatusOK {
		t.Fatalf("buy the nearly impossible: %d %q", code, msg)
	}
	if len(units()) != before {
		t.Error("a Nearly Impossible wreck waits a month")
	}
	if st := storageScrap(t, store, pt); st.Pending != sc.Unit || st.Since != nearly {
		t.Errorf("pending: %+v", st)
	}
	if r := post(t, srv, "/api/hotspots/month/next", url.Values{"campaign": {"hotspots"}}, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("next month: %d", r.StatusCode)
	}
	if got := units(); len(got) != before+1 || got[len(got)-1].Unit != sc.Unit || !got[len(got)-1].IsDestroyed() {
		t.Errorf("recovered: %+v", got)
	}
	if st := storageScrap(t, store, pt); st.Pending != "" {
		t.Errorf("still pending: %+v", st)
	}
	hist, _ := store.History(ctx, pt, "hotspots")
	found := false
	for _, h := range hist {
		found = found || strings.Contains(h.Text, "was saved")
	}
	if !found {
		t.Error("no History line for the recovery")
	}
}

func storageScrap(t *testing.T, store *storage.Store, pt string) storage.ScrapState {
	t.Helper()
	st, err := store.HotSpots(context.Background(), pt, "hotspots")
	if err != nil {
		t.Fatal(err)
	}
	return st.Scrap
}
