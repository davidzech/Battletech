package site

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/mekbay"
)

// A Hot Spots unit repaired in a month with a track still to fight misses it (Hot Spots: Draconis Reach, Repair details), unless the repair was armor only or an
// Omni unit's structure repair that doesn't cripple it: the repair says so, the Deploy wizard's hangar marks the unit, Start battle refuses it, and the track
// fought makes it ready again.
func TestRepairedUnitMissesTheNextTrack(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar(), forces: map[string][]byte{}}
	srv, store := newMekBayTestServer(t, fake)
	ctx := context.Background()
	const seed = "repairrest20261221"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Hinterlands", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	id := playthroughID(seed)
	hurt := map[string]mekbay.LocationLoss{"LA": {Armor: 3, Internal: 1}}
	setRunHangar(t, store, seed, "hotspots", mekbay.HangarForce{Name: "Henshin Tigers", Units: []mekbay.HangarUnit{
		{ID: "k1", Unit: "BMKoshi_E", Group: "Hangar", Gunnery: 4, Piloting: 5, Locations: hurt},                                                // an Omni unit: structure takes no time
		{ID: "k2", Unit: "BMGrizzly", Group: "Hangar", Gunnery: 4, Piloting: 5, Locations: hurt},                                                // not Omni: structure does
		{ID: "k3", Unit: "BMLoki_Prime", Group: "Hangar", Gunnery: 4, Piloting: 5, Locations: map[string]mekbay.LocationLoss{"LA": {Armor: 3}}}, // armor only
	}})
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = 50000`); err != nil {
		t.Fatal(err)
	}
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		v.Set("campaign", "hotspots")
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	resting := func() []string {
		t.Helper()
		run, _, _ := store.Run(ctx, id, "hotspots")
		list, err := store.Resting(ctx, id, "hotspots", run.Month)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	repair := func(unit, level string) {
		t.Helper()
		if code, msg := send("/api/hangar/service", url.Values{"kind": {"repair"}, "unit": {unit}, "level": {level}}); code != http.StatusOK {
			t.Fatalf("repair %s %s: %d %q", unit, level, code, msg)
		}
	}
	lastHistory := func() string {
		hist, _ := store.History(ctx, id, "hotspots")
		return hist[len(hist)-1].Text
	}

	// Between contracts there is no track to miss.
	repair("k3", "armor")
	if len(resting()) != 0 {
		t.Fatalf("an armor repair rests nobody: %v", resting())
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("112233321", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	repair("k1", "structure") // an Omni unit that isn't crippled
	if len(resting()) != 0 || strings.Contains(lastHistory(), "misses") {
		t.Errorf("an Omni unit's structure repair takes no time: %v %q", resting(), lastHistory())
	}
	repair("k2", "structure")
	if got := resting(); len(got) != 1 || got[0] != "k2" || !strings.HasSuffix(lastHistory(), "It misses the next track this month.") {
		t.Errorf("the Grizzly rests: %v %q", got, lastHistory())
	}

	// The track: prepared, with the Grizzly resting in the Deploy wizard's hangar and refused by Start battle.
	const opforID = "0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Toland Raiders", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	plan := url.Values{"name": {"Ambush"}, "kind": {"Raid"}, "role": {"Attacker"}, "scale": {"1"}, "roll_you": {"4"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}
	if code, msg := send("/api/hotspots/track/plan", plan); code != http.StatusOK {
		t.Fatalf("plan: %d %q", code, msg)
	}
	page := body(t, srv, "/classic/hotspots/1/track-1-1/", cookie)
	if strings.Count(page, `&#34;resting&#34;:true`) != 1 {
		t.Errorf("the track page's hangar marks the one resting unit: %d", strings.Count(page, `&#34;resting&#34;:true`))
	}
	start := url.Values{"scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"k2"}}
	if code, msg := send("/api/battle/start", start); code != http.StatusBadRequest || !strings.Contains(msg, "misses this track") {
		t.Errorf("a resting unit is refused: %d %q", code, msg)
	}
	if code, msg := send("/api/deploy/plan", url.Values{"scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"k2"}}); code != http.StatusBadRequest {
		t.Errorf("a resting unit is refused by the plan too: %d %q", code, msg)
	}
	start.Set("p1_units", "k1")
	if code, msg := send("/api/battle/start", start); code != http.StatusOK {
		t.Errorf("a unit whose repair took no time can go: %d %q", code, msg)
	}
}
