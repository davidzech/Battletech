package site

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// A Hot Spots track from start to finish: prepared on the contract in force with the OpFor's MekBay link (read and copied), deployed and started as a
// scenario is (at most 4 named pilots, the track Scale's limits), its OpFor copied into the battle, then completed: the combat pay, the pilots' share and the
// MVP, the wound read from MekBay, the damage written back, the salvage paid and bought into the hangar, a History line and a checkpoint.
func TestHotSpotsTrack(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar(), forces: map[string][]byte{}}
	srv, store := newMekBayTestServer(t, fake)
	ctx := context.Background()
	const seed = "henshintigers2034"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Hinterlands", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	id := playthroughID(seed)
	setRunHangar(t, store, seed, "hotspots", mekbay.HangarForce{Name: "Henshin Tigers", Units: []mekbay.HangarUnit{
		{ID: "k1", Unit: "BMKoshi_E", Group: "Hangar", Gunnery: 4, Piloting: 5},
		{ID: "k2", Unit: "BMLoki_Prime", Group: "Hangar", Gunnery: 4, Piloting: 5},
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
	warchest := func() int {
		t.Helper()
		run, _, err := store.Run(ctx, id, "hotspots")
		if err != nil {
			t.Fatal(err)
		}
		return run.Warchest
	}
	const opforID = "0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Toland Raiders", Units: []mekbay.HangarUnit{
		{ID: "o1", Unit: "BMGrizzly", Group: "OpFor", Gunnery: 4, Piloting: 5, Destroyed: true},
		{ID: "o2", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5},
	}})
	plan := url.Values{"name": {"Ambush"}, "kind": {"Raid"}, "role": {"Attacker"}, "scale": {"1"}, "roll_you": {"4"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}

	// No contract, no track.
	if code, _ := send("/api/hotspots/track/plan", plan); code != http.StatusConflict {
		t.Errorf("no contract: %d", code)
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("112233321", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	bad := url.Values{}
	for k, v := range plan {
		bad[k] = v
	}
	bad.Set("scale", "2")
	if code, msg := send("/api/hotspots/track/plan", bad); code != http.StatusBadRequest || !strings.Contains(msg, "Contract Scale") {
		t.Errorf("a track Scale above the contract's: %d %q", code, msg)
	}
	code, msg := send("/api/hotspots/track/plan", plan)
	if code != http.StatusOK || !strings.Contains(msg, "/classic/hotspots/1/track-1-1/") {
		t.Fatalf("plan: %d %q", code, msg)
	}
	if code, _ := send("/api/hotspots/track/plan", plan); code != http.StatusConflict {
		t.Errorf("a second track while one is prepared: %d", code)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusConflict || !strings.Contains(msg, "prepared") {
		t.Errorf("next month with a track prepared: %d %q", code, msg)
	}
	page := body(t, srv, "/classic/hotspots/1/track-1-1/", cookie)
	for _, want := range []string{"Ambush", `data-limit="3500"`, `data-unit-limit="3"`, `data-max-pilots="4"`, "Toland Raiders", "Command Complications"} {
		if !strings.Contains(page, want) {
			t.Errorf("the track page has no %q", want)
		}
	}
	if !strings.Contains(body(t, srv, "/classic/hotspots/1/", cookie), "track-1-1") {
		t.Error("the force page's contract lists the prepared track")
	}

	// Start the track's battle: the OpFor is copied, not built.
	pilots, _ := store.Pilots(ctx, id, "hotspots")
	aiko := pilots[0]
	start := url.Values{"scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"k1"}, "p1_assign_unit": {"k1"}, "p1_assign_pilot": {aiko.Name}}
	start.Set("campaign", "hotspots")
	readBattle(t, post(t, srv, "/api/battle/start", start, cookie, srv.URL))
	if len(fake.battles) != 1 || fake.battles[0].OpFor.Copy == nil || fake.battles[0].OpFor.Copy["name"] != "Toland Raiders" {
		t.Fatalf("the OpFor is the link's force, copied: %+v", fake.battles)
	}
	if code, _ := send("/api/hotspots/track/cancel", url.Values{"track": {"track-1-1"}}); code != http.StatusConflict {
		t.Errorf("cancel while its battle runs: %d", code)
	}
	// The battle: the Koshi damaged, its pilot wounded (2 hits).
	ours := mekbay.HangarForce{Name: "Player 1", Units: []mekbay.HangarUnit{{ID: "k1", Unit: "BMKoshi_E", Group: "Player 1", Pilot: aiko.Name, Gunnery: 4, Piloting: 5, CrewHits: 2,
		Locations: map[string]mekbay.LocationLoss{"LA": {Armor: 4}}}}}
	var oursMap map[string]any
	if err := json.Unmarshal(forceOf(ours), &oursMap); err != nil {
		t.Fatal(err)
	}
	fake.battleUnits = mekbay.ForceUnits(oursMap, "p1")
	fake.status = mekbay.BattleStatus{Forces: []mekbay.BattleForce{{InstanceID: "p1", Alignment: "friendly", Force: ours}}}

	code, msg = send("/api/hotspots/track/report", url.Values{"track": {"track-1-1"}})
	if code != http.StatusOK {
		t.Fatalf("report: %d %q", code, msg)
	}
	var rep trackReport
	if err := json.Unmarshal([]byte(msg), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Pilots) != 1 || !rep.Pilots[0].Wounded || rep.Pay[hotspots.TrackSuccessful] != 500 || len(rep.OpFor) != 2 || !rep.OpFor[0].Salvage || rep.OpFor[1].Salvage {
		t.Fatalf("report: %+v", rep)
	}
	st, _ := store.HotSpots(ctx, id, "hotspots")
	salvage := hotspots.SalvageOf(st.Contracts[0].Terms.Get(hotspots.Salvage))
	grizzly := rep.OpFor[0].Value

	before := warchest()
	form := url.Values{"track": {"track-1-1"}, "result": {hotspots.TrackSuccessful}, "bonus": {"50"}, "counter_components": {"4"}} // Toland's brief counts them
	if code, msg := send("/api/hotspots/track/complete", form); code != http.StatusBadRequest || !strings.Contains(msg, "MVP") {
		t.Errorf("no MVP: %d %q", code, msg)
	}
	form.Set("mvp", aiko.ID)
	if salvage.CanBuy() {
		form.Add("buy", "o1")
	}
	if code, msg := send("/api/hotspots/track/complete", form); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
	share := hotspots.PilotShare(500, 1, 1)
	want := before + 500 - share + 50 + salvage.Pay(grizzly)
	if salvage.Exchange {
		want -= salvage.Pay(grizzly)
	}
	if salvage.CanBuy() {
		want -= grizzly
	}
	if got := warchest(); got != want {
		t.Errorf("warchest %d, want %d (salvage %+v)", got, want, salvage)
	}
	pilots, _ = store.Pilots(ctx, id, "hotspots")
	if p := pilots[0]; p.TotalSP != aiko.TotalSP+share+20 || !p.Wounded || p.MVPs != aiko.MVPs+1 {
		t.Errorf("Aiko: %+v", p)
	}
	h := runHangar(t, store, seed, "hotspots")
	koshiDamaged, grizzlies := false, 0
	for _, u := range h.Units {
		if u.ID == "k1" {
			koshiDamaged = u.Locations["LA"].Armor == 4
		}
		if u.Unit == "BMGrizzly" {
			grizzlies++
			if !u.Destroyed {
				t.Error("the salvaged Grizzly arrives destroyed, as it was")
			}
		}
	}
	if !koshiDamaged {
		t.Error("the Koshi's damage is written back")
	}
	if salvage.CanBuy() && grizzlies != 1 {
		t.Errorf("the Grizzly bought: %d", grizzlies)
	}
	tr, _, _ := store.TrackByID(ctx, id, "hotspots", "track-1-1")
	if tr.Status != storage.TrackCompleted || !strings.Contains(tr.Result, `"result":"successful"`) {
		t.Errorf("the track's record: %+v", tr)
	}
	hist, _ := store.History(ctx, id, "hotspots")
	if last := hist[len(hist)-1]; !strings.HasPrefix(last.Text, "Completed Track 1: Ambush (Objective Raid, Attacker, Scale 1): Successful.") || !strings.Contains(last.Text, "was the MVP, wounded") {
		t.Errorf("the History's line: %q", last.Text)
	}
	if page := body(t, srv, "/classic/hotspots/1/track-1-1/", cookie); !strings.Contains(page, "Successful") || strings.Contains(page, `id="deploy-dialog"`) {
		t.Error("a completed track's page shows its record, and no Deploy")
	}
	// The track's battle is over: the campaign isn't locked, and the next month can come (Toland's tracks are its brief's: none rolled).
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Errorf("next month: %d %q", code, msg)
	}
}
