package site

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// A contract takes at most 1.5 times the track BV and 3 units a Contract Scale (Hot Spots: Draconis Reach p. 36), checked as it is signed: a force over either
// limit is refused, the units left out sit the contract out (greyed in its tracks' Deploy wizard, refused by the plan and Start battle), and one gained during
// the contract may fight.
func TestContractForceLimits(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar(), forces: map[string][]byte{}}
	srv, store := newMekBayTestServer(t, fake)
	ctx := context.Background()
	const seed = "contractforce20261222"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Hinterlands", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	id := playthroughID(seed)
	hangarOf := func(units ...string) { // "k1 BMKoshi_E"
		t.Helper()
		h := mekbay.HangarForce{Name: "Henshin Tigers"}
		for _, u := range units {
			uid, unit, _ := strings.Cut(u, " ")
			h.Units = append(h.Units, mekbay.HangarUnit{ID: uid, Unit: unit, Group: "Hangar", Gunnery: 4, Piloting: 5})
		}
		setRunHangar(t, store, seed, "hotspots", h)
	}
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		v.Set("campaign", "hotspots")
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	sign := func(scale string, sitOut ...string) (int, string) {
		t.Helper()
		v := contractForm("112233321", scale, nil)
		v["sit_out"] = sitOut
		return send("/api/hotspots/contract/sign", v)
	}

	// Four light 'Mechs are over the 3 units, three heavy ones over the 5,250 BV: both are refused, and nothing is signed.
	hangarOf("k1 BMKoshi_E", "k2 BMKoshi_E", "k3 BMKoshi_E", "k4 BMKoshi_E")
	if code, msg := sign("1"); code != http.StatusBadRequest || !strings.Contains(msg, "at most 5,250 BV and 3 units") || !strings.Contains(msg, "and 4 units") {
		t.Errorf("a force over the units: %d %q", code, msg)
	}
	hangarOf("h1 BMLoki_Prime", "h2 BMLoki_Prime", "h3 BMLoki_Prime")
	if code, msg := sign("1"); code != http.StatusBadRequest || !strings.Contains(msg, "over the contract's limits") {
		t.Errorf("a force over the BV: %d %q", code, msg)
	}
	if code, msg := sign("1", "h1", "h2", "h3"); code != http.StatusBadRequest || !strings.Contains(msg, "at least one unit") {
		t.Errorf("a contract with nobody: %d %q", code, msg)
	}
	if code, msg := sign("1", "h1", "gone"); code != http.StatusBadRequest || !strings.Contains(msg, "no longer in your hangar") {
		t.Errorf("a unit that isn't there: %d %q", code, msg)
	}
	if st, _ := store.HotSpots(ctx, id, "hotspots"); len(st.Contracts) != 0 {
		t.Fatalf("a refused force signs nothing: %+v", st.Contracts)
	}

	// With one of four left out, it signs, and says who sits it out.
	hangarOf("k1 BMKoshi_E", "k2 BMKoshi_E", "k3 BMKoshi_E", "h1 BMLoki_Prime")
	if code, msg := sign("1", "h1"); code != http.StatusNoContent {
		t.Fatalf("a force within the limits: %d %q", code, msg)
	}
	st, _ := store.HotSpots(ctx, id, "hotspots")
	if a := st.Active(); a == nil || !slices.Equal(a.SittingOut, []string{"h1"}) {
		t.Fatalf("who sits out: %+v", st.Contracts)
	}
	hist, _ := store.History(ctx, id, "hotspots")
	if !slices.ContainsFunc(hist, func(h storage.HistoryEntry) bool {
		return strings.Contains(h.Text, "Sitting it out: Hellbringer Prime.")
	}) {
		t.Errorf("the History names who sits out: %+v", hist)
	}
	if page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie)); !strings.Contains(page, `"sittingOut":["Hellbringer Prime"]`) {
		t.Error("the contract card names who sits out")
	}

	// During the contract: a unit gained since fights, over the contract's units or not; the one left out doesn't.
	hangarOf("k1 BMKoshi_E", "k2 BMKoshi_E", "k3 BMKoshi_E", "h1 BMLoki_Prime", "new BMKoshi_E")
	const opforID = "0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Toland Raiders", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	plan := url.Values{"name": {"Ambush"}, "kind": {"Raid"}, "role": {"Attacker"}, "scale": {"1"}, "roll_you": {"4"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}
	if code, msg := send("/api/hotspots/track/plan", plan); code != http.StatusOK {
		t.Fatalf("plan: %d %q", code, msg)
	}
	if n := strings.Count(html.UnescapeString(body(t, srv, "/classic/hotspots/1/track-1-1/", cookie)), `"sittingOut":true`); n != 1 {
		t.Errorf("the Deploy wizard's hangar marks the one unit sitting out: %d", n)
	}
	for _, path := range []string{"/api/deploy/plan", "/api/battle/start"} {
		if code, msg := send(path, url.Values{"scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"h1"}}); code != http.StatusBadRequest || !strings.Contains(msg, "sits this contract out") {
			t.Errorf("%s takes a unit left out: %d %q", path, code, msg)
		}
	}
	if code, msg := send("/api/battle/start", url.Values{"scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"k1", "new"}}); code != http.StatusOK {
		t.Errorf("the units that went, and one gained since: %d %q", code, msg)
	}
}
