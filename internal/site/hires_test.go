package site

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// A temporary hire (Achernar's Nondy Pritchard, 100 SP a track): Prepare track takes her, the battle builds her into the allies with her pilot, her BV comes
// off the limit and she takes one of the 4 named pilots' places; Complete track charges her pay and repairs; after the contract she can be kept for half her
// Cougar's BV, joining the pilots and the hangar, once.
func TestHotSpotsTemporaryHire(t *testing.T) {
	const seed = "achernarhires2024"
	fake, srv, cookie, send, store, aiko := briefCommand(t, seed, 3)
	ctx := context.Background()
	pt := playthroughID(seed)
	if code, msg := send("/api/hotspots/contract/sign", contractForm("181999A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	const opforID = "2c7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Home Guard", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	plan := url.Values{"kind": {"Meeting Engagement"}, "scale": {"1"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}
	if code, msg := send("/api/hotspots/track/plan", with(plan, "hire", "nobody")); code != http.StatusBadRequest {
		t.Errorf("a hire the contract doesn't offer: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/track/plan", with(plan, "hire", "nondy")); code != http.StatusOK {
		t.Fatalf("plan: %d %q", code, msg)
	}
	tr, _, _ := store.TrackByID(ctx, pt, "hotspots", "track-1-1")
	if len(tr.Hires) != 1 || tr.Hires[0] != "nondy" {
		t.Fatalf("the track's hires: %v", tr.Hires)
	}
	page := getText(t, srv+"/classic/hotspots/1/track-1-1/", cookie)
	if !strings.Contains(page, "Nondy Pritchard, Cougar Prime (4/4), 2 Edge: 100 SP a track") || !strings.Contains(page, `data-max-pilots="3"`) ||
		!strings.Contains(page, `data-limit="2015"`) { // 'Mech Commander's 3,500 less the Cougar's 1,485
		t.Errorf("the track page doesn't show the hire, the 3 pilots left or the limit less her BV")
	}
	start := url.Values{"campaign": {"hotspots"}, "scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"k1"}, "p1_assign_unit": {"k1"}, "p1_assign_pilot": {aiko}}
	res, err := http.DefaultClient.Do(func() *http.Request {
		req, _ := http.NewRequest(http.MethodPost, srv+"/api/battle/start", strings.NewReader(start.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv)
		req.AddCookie(cookie)
		return req
	}())
	if err != nil || res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("start: %v %s", err, b)
	}
	b := fake.battles[len(fake.battles)-1]
	if len(b.Allies.Groups) != 1 || b.Allies.Groups[0].Name != hireGroup || len(b.Allies.Groups[0].Units) != 1 {
		t.Fatalf("the allies: %+v", b.Allies)
	}
	if u := b.Allies.Groups[0].Units[0]; u.Unit != "BMCougar_Prime" || u.Pilot != "Nondy Pritchard" || u.Gunnery != 4 || u.Piloting != 4 || u.Edge != 2 {
		t.Errorf("Nondy's unit: %+v", u)
	}
	op, _, _ := store.MekBayOperation(ctx, pt, "hotspots", "track-1-1")
	ours := mekbay.HangarForce{Name: "Player 1", Units: []mekbay.HangarUnit{{ID: "k1", Unit: "BMKoshi_E", Group: "Player 1", Pilot: aiko, Gunnery: 4, Piloting: 5}}}
	allies := mekbay.HangarForce{Name: "Allies", Units: []mekbay.HangarUnit{{ID: "a1", Unit: "BMCougar_Prime", Group: hireGroup, Pilot: "Nondy Pritchard", Gunnery: 4, Piloting: 4,
		CrewHits: 2, Damaged: true, Locations: map[string]mekbay.LocationLoss{"LA": {Armor: 4}}}}}
	var m map[string]any
	_ = json.Unmarshal(forceOf(ours), &m)
	fake.battleUnits = mekbay.ForceUnits(m, "p1")
	fake.status = mekbay.BattleStatus{Forces: []mekbay.BattleForce{{InstanceID: "p1", Alignment: "friendly", Force: ours}, {InstanceID: op.AlliesInstance, Alignment: "friendly", Force: allies}}}
	code, msg := send("/api/hotspots/track/report", url.Values{"track": {"track-1-1"}})
	var rep trackReport
	if err := json.Unmarshal([]byte(msg), &rep); code != http.StatusOK || err != nil {
		t.Fatalf("report: %d %q", code, msg)
	}
	// Armor only on a 35-ton Clan 'Mech: 35/2 × 1.5 = 27 SP, less the contract's support; two wounds, 60 SP.
	if len(rep.Hires) != 1 || rep.Hires[0].Pay != 100 || rep.Hires[0].Wounds != 2 || rep.Hires[0].Heal != 60 || rep.Hires[0].Repair <= 0 || rep.Hires[0].Repair > 27 {
		t.Fatalf("the hires' report: %+v", rep.Hires)
	}
	owed := 100 + rep.Hires[0].Repair + 60
	run, _, _ := store.Run(ctx, pt, "hotspots")
	form := url.Values{"track": {"track-1-1"}, "result": {hotspots.TrackSuccessful}, "counter_defectors_lost": {"0"}, "counter_support_lost": {"0"}}
	for _, p := range rep.Pilots {
		form.Set("mvp", p.ID)
	}
	if code, msg := send("/api/hotspots/track/complete", form); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
	after, _, _ := store.Run(ctx, pt, "hotspots")
	if paid := run.Warchest + rep.Pay[hotspots.TrackSuccessful] - 100 - after.Warchest; paid != owed { // the pilot's 100 SP share comes out of the pay
		t.Errorf("Nondy cost %d, want %d", paid, owed)
	}
	// Still under contract: nothing to keep yet. Once it ends, Nondy may be kept, for half the Cougar's BV, once.
	if code, _ := send("/api/hotspots/hire/keep", url.Values{"contract": {"1"}, "hire": {"nondy"}}); code != http.StatusConflict {
		t.Errorf("keeping under contract: %d", code)
	}
	if code, msg := send("/api/hotspots/contract/end", url.Values{"outcome": {"completed"}}); code != http.StatusNoContent {
		t.Fatalf("end: %d %q", code, msg)
	}
	run, _, _ = store.Run(ctx, pt, "hotspots")
	if code, msg := send("/api/hotspots/hire/keep", url.Values{"contract": {"1"}, "hire": {"nondy"}}); code != http.StatusNoContent {
		t.Fatalf("keep: %d %q", code, msg)
	}
	after, _, _ = store.Run(ctx, pt, "hotspots")
	if run.Warchest-after.Warchest != 1485/2 {
		t.Errorf("keeping Nondy cost %d", run.Warchest-after.Warchest)
	}
	pilots, _ := store.Pilots(ctx, pt, "hotspots")
	found := false
	for _, p := range pilots {
		if p.Name == "Nondy Pritchard" {
			found = p.Gunnery() == 4 && p.Piloting() == 4 && p.EdgeTokens() == 2
		}
	}
	if !found {
		t.Errorf("Nondy isn't a named pilot at 4/4 with 2 Edge: %+v", pilots)
	}
	data, _ := store.Hangar(ctx, pt, "hotspots")
	if hf, err := mekbay.ParseForce(data); err != nil || !slices.ContainsFunc(hf.Units, func(u mekbay.HangarUnit) bool { return u.Unit == "BMCougar_Prime" }) {
		t.Errorf("the Cougar isn't in the hangar")
	}
	if code, _ := send("/api/hotspots/hire/keep", url.Values{"contract": {"1"}, "hire": {"nondy"}}); code != http.StatusConflict {
		t.Errorf("keeping her twice: %d", code)
	}
}

// getText fetches a page's text.
func getText(t *testing.T, u string, cookie *http.Cookie) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	req.AddCookie(cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

// with is a copy of v with one more value.
func with(v url.Values, k, val string) url.Values {
	out := url.Values{}
	for key, vs := range v {
		out[key] = append([]string(nil), vs...)
	}
	out.Add(k, val)
	return out
}
