package site

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// Prepare track's terrain: the endpoint follows the rolls, the plan checks and stores them, and the track's page and the History show the mapsheets.
func TestPrepareTrackTerrain(t *testing.T) {
	const seed = "escobarswarehouse2"
	fake, srvURL, cookie, send, store, _ := briefCommand(t, seed, 3)
	ctx := context.Background()
	pt := playthroughID(seed)
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET star_system = 'Alta Vista'`); err != nil {
		t.Fatal(err)
	}
	const opforID = "3c7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Ravens", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	if code, msg := send("/api/hotspots/contract/sign", contractForm("565634A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	c, _ := content.Library{Root: "../../campaigns"}.Campaign("hotspots")
	c.Key = "hotspots"
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	if plan := terrainPlanFor(pt, c, st.Contracts[0], st.Tracks, ""); plan.Label != "Light Urban" || plan.Terrain != "Light Industrial" || plan.RollContract {
		t.Fatalf("a hot spot names its terrain: %+v", plan)
	}
	if code, msg := send("/api/hotspots/track/terrain", url.Values{"scale": {"1"}}); code != http.StatusOK || !strings.Contains(msg, `"what":"Mapsheet 1 of 1"`) {
		t.Errorf("the first roll asked for: %d %q", code, msg)
	}
	if code, _ := send("/api/hotspots/track/terrain", url.Values{"scale": {"1"}, "roll": {"9"}}); code != http.StatusBadRequest {
		t.Errorf("a roll off the die: %d", code)
	}
	plan := func(rolls ...string) (int, string) {
		v := url.Values{"scale": {"1"}, "roll_you": {"5"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}
		for _, r := range rolls {
			v.Add("terrain_roll", r)
		}
		return send("/api/hotspots/track/plan", v)
	}
	if code, msg := plan("3", "3"); code != http.StatusBadRequest {
		t.Errorf("a roll too many: %d %q", code, msg)
	}
	if code, msg := plan("3"); code != http.StatusOK {
		t.Fatalf("plan: %d %q", code, msg)
	}
	if page := getText(t, srvURL+"/classic/hotspots/1/track-1-1/", cookie); !strings.Contains(page, `id="track-terrain"`) || !strings.Contains(page, "<b>Central Park</b>") {
		t.Error("the track page lacks the mapsheets")
	}
	if page := getText(t, srvURL+"/classic/hotspots/1/track-1-1/", cookie); !strings.Contains(page, `id="track-rules"`) || !strings.Contains(page, "Make their Acquaintance") {
		t.Error("the track page lacks the book's rules for the track")
	}
	if tr, _, _ := store.TrackByID(ctx, pt, "hotspots", "track-1-1"); !strings.Contains(tr.Terrain, `"sheets":["Central Park (MP: City)"]`) {
		t.Errorf("stored: %q", tr.Terrain)
	}
	hist, _ := store.History(ctx, pt, "hotspots")
	if last := hist[len(hist)-1]; !strings.Contains(last.Text, "Terrain: Light Industrial: Central Park (MP: City).") {
		t.Errorf("the History: %q", last.Text)
	}
}
