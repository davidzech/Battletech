package site

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/storage"
)

// importCommand is the start wizard's form for an imported command: three pilots, one with unallocated SP, and two hot spots done.
func importCommand(units ...string) url.Values {
	v := startWithUnits(units)
	for k, x := range map[string]string{
		"campaign": "hotspots", "force_name": "Henshin Tigers", "command": "import", "region": "Draconis Reach", "system": "Tybalt", "faction": "Mercenary",
		"scale": "2", "reputation": "-3", "warchest": "12345", "month": "3151-09", "pilots": "3",
		"pilot0_name": "Aiko", "pilot0_gunnery": "1000", "pilot0_edge_abilities": "60", "pilot0_ability": "marksman", "pilot0_unallocated": "70",
		"pilot1_name": "Damon", "pilot2_name": "Kenji", "pilot2_piloting": "35",
	} {
		v.Set(k, x)
	}
	v["done"] = []string{"le_blanc", "achernar"}
	return v
}

// An existing force is imported with any number of units and named pilots, whatever their BV and SP, where it stands, and the hot spots it has done, which it
// is not offered again.
func TestImportHotSpotsForce(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2026"
	id := playthroughID(seed)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	// Forty-one units, more than a new force may be built from, far over any starting BV, vehicles and battle armor among them.
	units := []string{"CVAC2Carrier", "BAElementalBattleArmor_APGaussSqd3"}
	for len(units) < 41 {
		units = append(units, "BMMadCat_Prime")
	}

	with := func(k string, x ...string) url.Values { v := importCommand(units...); v[k] = x; return v }
	for name, form := range map[string]url.Values{
		"no units":              importCommand(),
		"no Scale":              with("scale"),
		"Scale too high":        with("scale", "4"),
		"Reputation too low":    with("reputation", "-21"),
		"negative warchest":     with("warchest", "-1"),
		"no month":              with("month", ""),
		"too many pilots":       with("pilots", "21"),
		"a pilot missing":       with("pilots", "4"),
		"past the ladder":       with("pilot2_gunnery", "9999"),
		"negative unallocated":  with("pilot0_unallocated", "-10"),
		"ability not chosen":    with("pilot0_ability"),
		"unknown hot spot":      with("done", "terra"),
		"a repeatable hot spot": with("done", "act_of_piracy"),
	} {
		if got := post(t, srv, "/api/campaign/start", form, cookie, srv.URL).StatusCode; got != http.StatusBadRequest {
			t.Errorf("%s: %d", name, got)
		}
	}
	if runs, _ := store.Runs(ctx, id, "hotspots"); len(runs) != 0 {
		t.Fatalf("nothing was started: %+v", runs)
	}

	// Battlefield Support Points don't keep its vehicles out, nor give it a BV limit.
	form := with("bsp", "1")
	if res := post(t, srv, "/api/campaign/start", form, cookie, srv.URL); res.StatusCode != http.StatusNoContent || res.Header.Get("Location") != "/classic/hotspots/1/" {
		t.Fatalf("import: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	run, ok, err := store.Run(ctx, id, "hotspots")
	if err != nil || !ok || run.Warchest != 12345 || run.Standing != (storage.Standing{Scale: 2, Reputation: -3, Location: "Draconis Reach", Faction: "Mercenary", Month: 3151*12 + 8, System: "Tybalt"}) {
		t.Fatalf("the command: %+v %v %v", run, ok, err)
	}
	if h := runHangar(t, store, seed, "hotspots"); len(h.Units) != 41 {
		t.Errorf("its hangar: %d units", len(h.Units))
	}
	pilots, err := store.Pilots(ctx, id, "hotspots")
	if err != nil || len(pilots) != 3 || pilots[0].TotalSP != 1130 || pilots[0].Unallocated() != 70 || pilots[1].TotalSP != 0 || pilots[2].TotalSP != 35 {
		t.Errorf("its pilots: %+v %v", pilots, err)
	}
	hist, _ := store.History(ctx, id, "hotspots")
	if len(hist) != 1 || !strings.HasPrefix(hist[0].Text, "Imported the command Henshin Tigers (Mercenary) at Tybalt in the Draconis Reach in September 3151, at Scale 2, Reputation -3, with the named pilots Aiko, Damon and Kenji and a warchest of 12,345 SP. Hot spots already done: Achernar and Le Blanc.") {
		t.Errorf("its history: %+v", hist)
	}

	// The hot spots done are among its contracts, and their own contracts are refused.
	st, err := store.HotSpots(ctx, id, "hotspots")
	if err != nil || len(st.Contracts) != 2 || st.Active() != nil {
		t.Fatalf("its contracts: %+v %v", st, err)
	}
	lib := content.Library{Root: "../../campaigns"}
	c, _ := lib.Campaign("hotspots")
	offers := contractOffers(c, id, run, "Tybalt", run.Month, st.Contracts)
	done := map[string]string{}
	for _, o := range offers {
		if o.Done != "" {
			done[o.ID] = o.Done
		}
	}
	if len(done) != 2 || done["achernar"] != "before the command was imported" || done["le_blanc"] == "" {
		t.Errorf("the offers done: %v", done)
	}
	if _, err := findOffer(c, id, run, "Tybalt", run.Month, st.Contracts, "124704A"); err == nil {
		t.Error("a contract of a hot spot done before the import can still be signed")
	}
	if _, err := findOffer(c, id, run, "Tybalt", run.Month, st.Contracts, "105112A"); err != nil {
		t.Errorf("a hot spot not done: %v", err)
	}
	if page := body(t, srv, "/classic/hotspots/1/", cookie); !strings.Contains(page, "&#34;imported&#34;:true") {
		t.Error("the force page doesn't mark the imported hot spots")
	}

	// A command may come without named pilots, or hot spots done.
	bare := importCommand("BMKoshi_E")
	bare.Set("pilots", "0")
	bare.Del("done")
	if res := post(t, srv, "/api/campaign/start", bare, cookie, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("a bare import: %d", res.StatusCode)
	}
	runs, _ := store.Runs(ctx, id, "hotspots")
	for _, r := range runs {
		if r.RunID == "2" {
			if hist, _ := store.History(ctx, id, r.Campaign); len(hist) != 1 || !strings.Contains(hist[0].Text, "Reputation -3, with a warchest of 12,345 SP.") || strings.Contains(hist[0].Text, "already done") {
				t.Errorf("a bare import's history: %+v", hist)
			}
		}
	}

	// The wizard's check of a hangar for an import sets no limits.
	q := url.Values{"campaign": {"hotspots"}, "command": {"import"}, "region": {"Hinterlands"}, "faction": {"Mercenary"}, "bsp": {"1"}, "unit": units}
	var out startCheck
	_ = json.NewDecoder(get(t, srv, "/api/campaign/hangar-check?"+q.Encode(), cookie).Body).Decode(&out)
	if !out.OK || out.MaxBV != 0 || out.MaxMechs != 0 || len(out.Units) != 41 {
		t.Errorf("the check of an import: %+v", out)
	}
}
