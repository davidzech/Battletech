package site

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// Pascagoula's brief in play, as the Jewel Thieves: no track before month 2; track 1 fields the Fifth Ghost escorts in place of the hangar and asks how many
// were lost; track 2 is then the Thieves' Pursuit, with no repairs before it and the surviving escorts built on their side; winning both proposes victory.
func TestHotSpotsBriefPascagoula(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar(), forces: map[string][]byte{}}
	srv, store := newMekBayTestServer(t, fake)
	ctx := context.Background()
	const seed = "jewelthieves20345"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	id := playthroughID(seed)
	setRunHangar(t, store, seed, "hotspots", mekbay.HangarForce{Name: "Thieves", Units: []mekbay.HangarUnit{
		{ID: "k1", Unit: "BMKoshi_E", Group: "Hangar", Gunnery: 4, Piloting: 5, Locations: map[string]mekbay.LocationLoss{"LA": {Armor: 2}}},
	}})
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = 50000, reputation = 3`); err != nil {
		t.Fatal(err)
	}
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		v.Set("campaign", "hotspots")
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	contract := func() contractView {
		t.Helper()
		m := regexp.MustCompile(`data-contracts="([^"]*)"`).FindStringSubmatch(body(t, srv, "/classic/hotspots/1/", cookie))
		if m == nil {
			t.Fatal("no contracts on the page")
		}
		raw := html.UnescapeString(m[1])
		var v hotSpotsView
		if err := json.Unmarshal([]byte(raw), &v); err != nil || v.Active == nil {
			t.Fatalf("contracts %v: %.300s", err, raw)
		}
		return *v.Active
	}
	const opforID = "1c7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Ranger Raiders", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	plan := url.Values{"kind": {"Objective Raid"}, "role": {"Defender"}, "scale": {"1"}, "roll_you": {"4"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}

	if code, msg := send("/api/hotspots/contract/sign", contractForm("145202A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	if a := contract(); !a.Scheduled || len(a.Tracks) != 2 || a.Tracks[0].Type != "Objective Raid" || a.Tracks[0].Role != "Defender" || !a.Tracks[1].Pending {
		t.Fatalf("the schedule: %+v", a.Tracks)
	}
	if code, msg := send("/api/hotspots/track/plan", plan); code != http.StatusConflict || !strings.Contains(msg, "month 2") {
		t.Errorf("a track in month 1: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusConflict || !strings.Contains(msg, "2 tracks to fight") {
		t.Errorf("month 2's tracks are due: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/track/plan", plan); code != http.StatusOK {
		t.Fatalf("plan: %d %q", code, msg)
	}
	page := body(t, srv, "/classic/hotspots/1/track-1-1/", cookie)
	if !strings.Contains(page, "Fifth Ghost escorts: Chimera CMA-2K (3/4)") || !strings.Contains(page, "instead of your own units") || !strings.Contains(page, "Ryu") {
		t.Errorf("track 1's page doesn't give the escorts: %s", page[strings.Index(page, "track-complications"):][:900])
	}
	pilots, _ := store.Pilots(ctx, id, "hotspots")
	aiko := pilots[0]
	start := url.Values{"scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"provided-bmchimera_cma2k"}, "p1_assign_unit": {"provided-bmchimera_cma2k"},
		"p1_assign_pilot": {aiko.Name}}
	start.Set("campaign", "hotspots")
	readBattle(t, post(t, srv, "/api/battle/start", start, cookie, srv.URL))
	if len(fake.battles) != 1 || !fake.battles[0].Provided {
		t.Fatalf("track 1 is fought with the escorts: %+v", fake.battles)
	}
	ours := mekbay.HangarForce{Name: "Player 1", Units: []mekbay.HangarUnit{{ID: "e1", Unit: "BMChimera_CMA2K", Group: "Player 1", Pilot: aiko.Name, Gunnery: 4, Piloting: 5}}}
	var oursMap map[string]any
	_ = json.Unmarshal(forceOf(ours), &oursMap)
	fake.battleUnits = mekbay.ForceUnits(oursMap, "p1")
	fake.status = mekbay.BattleStatus{Forces: []mekbay.BattleForce{{InstanceID: "p1", Alignment: "friendly", Force: ours}}}
	code, msg := send("/api/hotspots/track/report", url.Values{"track": {"track-1-1"}})
	var rep trackReport
	if code != http.StatusOK || json.Unmarshal([]byte(msg), &rep) != nil || len(rep.Counters) != 1 || rep.Counters[0].ID != "escorts_lost" {
		t.Fatalf("report: %d %.300s", code, msg)
	}
	form := url.Values{"track": {"track-1-1"}, "result": {hotspots.TrackSuccessful}, "mvp": {aiko.ID}}
	if code, msg := send("/api/hotspots/track/complete", form); code != http.StatusBadRequest || !strings.Contains(msg, "escorts destroyed") {
		t.Errorf("no count of escorts lost: %d %q", code, msg)
	}
	form.Set("counter_escorts_lost", "0")
	if code, msg := send("/api/hotspots/track/complete", form); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
	if h := runHangar(t, store, seed, "hotspots"); len(h.Units) != 1 {
		t.Errorf("the escorts never join the hangar: %+v", h.Units)
	}

	// Track 2: the Thieves' Pursuit, no repairs before it.
	a := contract()
	if a.Tracks[1].Type != "Pursuit" || a.Tracks[1].Role != "Attacker" || !a.Tracks[1].Carry || !a.Tracks[1].Next {
		t.Fatalf("track 2: %+v", a.Tracks[1])
	}
	if code, msg := send("/api/hangar/service", url.Values{"kind": {"repair"}, "unit": {"k1"}}); code != http.StatusConflict || !strings.Contains(msg, "No repairs") {
		t.Errorf("a repair before track 2: %d %q", code, msg)
	}
	plan.Set("kind", "Pursuit")
	plan.Set("role", "Attacker")
	if code, msg := send("/api/hotspots/track/plan", plan); code != http.StatusOK {
		t.Fatalf("plan track 2: %d %q", code, msg)
	}
	if page := body(t, srv, "/classic/hotspots/1/track-1-2/", cookie); !strings.Contains(page, "adds these to your side") || !strings.Contains(page, "Chimera") {
		t.Error("track 2's page doesn't add the surviving escorts")
	}
	start = url.Values{"scenario": {"track-1-2"}, "players": {"1"}, "p1_units": {"k1"}, "p1_assign_unit": {"k1"}, "p1_assign_pilot": {aiko.Name}}
	start.Set("campaign", "hotspots")
	readBattle(t, post(t, srv, "/api/battle/start", start, cookie, srv.URL))
	if b := fake.battles[1]; len(b.Allies.Groups) != 1 || b.Allies.Groups[0].Name != "Fifth Ghost escorts" || b.Allies.Groups[0].Units[0].Gunnery != 3 {
		t.Fatalf("the escorts on the Thieves' side: %+v", b.Allies)
	}
	ours = mekbay.HangarForce{Name: "Player 1", Units: []mekbay.HangarUnit{{ID: "k1", Unit: "BMKoshi_E", Group: "Player 1", Pilot: aiko.Name, Gunnery: 4, Piloting: 5}}}
	_ = json.Unmarshal(forceOf(ours), &oursMap)
	fake.battleUnits = mekbay.ForceUnits(oursMap, "p1")
	fake.status = mekbay.BattleStatus{Forces: []mekbay.BattleForce{{InstanceID: "p1", Alignment: "friendly", Force: ours}}}
	if code, msg := send("/api/hotspots/track/complete", url.Values{"track": {"track-1-2"}, "result": {hotspots.TrackSuccessful}, "mvp": {aiko.ID}, "counter_escorts_lost": {"0"}}); code != http.StatusNoContent {
		t.Fatalf("complete track 2: %d %q", code, msg)
	}
	if a := contract(); !a.Victory || len(a.Tracks) != 2 || !a.Tracks[1].Done {
		t.Errorf("both tracks won: %+v", a)
	}
	if code, msg := send("/api/hotspots/track/plan", plan); code != http.StatusConflict || !strings.Contains(msg, "tracks are over") {
		t.Errorf("a third track: %d %q", code, msg)
	}
}

// fightTrack prepares and completes the contract's next track with one Koshi and Aiko, as result, with the brief's counts given.
func fightTrack(t *testing.T, fake *fakeMekBay, send func(string, url.Values) (int, string), srv string, cookie *http.Cookie, aiko string, num int,
	kind, scale, result string, counters map[string]string) {
	t.Helper()
	const opforID = "2c7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Militia", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	if code, msg := send("/api/hotspots/track/plan", url.Values{"kind": {kind}, "scale": {scale}, "roll_you": {"4"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}); code != http.StatusOK {
		t.Fatalf("plan %s: %d %q", kind, code, msg)
	}
	id := "track-1-" + string(rune('0'+num))
	start := url.Values{"campaign": {"hotspots"}, "scenario": {id}, "players": {"1"}, "p1_units": {"k1"}, "p1_assign_unit": {"k1"}, "p1_assign_pilot": {aiko}}
	res, err := http.DefaultClient.Do(func() *http.Request {
		req, _ := http.NewRequest(http.MethodPost, srv+"/api/battle/start", strings.NewReader(start.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv)
		req.AddCookie(cookie)
		return req
	}())
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("start %s: %v %v", id, err, res.Status)
	}
	ours := mekbay.HangarForce{Name: "Player 1", Units: []mekbay.HangarUnit{{ID: "k1", Unit: "BMKoshi_E", Group: "Player 1", Pilot: aiko, Gunnery: 4, Piloting: 5}}}
	var m map[string]any
	_ = json.Unmarshal(forceOf(ours), &m)
	fake.battleUnits = mekbay.ForceUnits(m, "p1")
	fake.status = mekbay.BattleStatus{Forces: []mekbay.BattleForce{{InstanceID: "p1", Alignment: "friendly", Force: ours}}}
	form := url.Values{"track": {id}, "result": {result}}
	for k, v := range counters {
		form.Set("counter_"+k, v)
	}
	code, msg := send("/api/hotspots/track/report", url.Values{"track": {id}})
	var rep trackReport
	_ = json.Unmarshal([]byte(msg), &rep)
	if code != http.StatusOK {
		t.Fatalf("report: %d %q", code, msg)
	}
	for _, p := range rep.Pilots {
		form.Set("mvp", p.ID)
	}
	if code, msg := send("/api/hotspots/track/complete", form); code != http.StatusNoContent {
		t.Fatalf("complete %s: %d %q", id, code, msg)
	}
}

// briefCommand starts a Draconis Reach command at Tybalt with one Koshi, 50,000 SP and a Reputation, answering the send function and Aiko's name.
func briefCommand(t *testing.T, seed string, reputation int) (*fakeMekBay, string, *http.Cookie, func(string, url.Values) (int, string), *storage.Store, string) {
	t.Helper()
	fake := &fakeMekBay{hangar: startingHangar(), forces: map[string][]byte{}}
	srv, store := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	setRunHangar(t, store, seed, "hotspots", mekbay.HangarForce{Name: "Command", Units: []mekbay.HangarUnit{{ID: "k1", Unit: "BMKoshi_E", Group: "Hangar", Gunnery: 4, Piloting: 5}}})
	if _, err := store.DB().ExecContext(context.Background(), `UPDATE campaign_runs SET warchest = 50000, reputation = ?`, reputation); err != nil {
		t.Fatal(err)
	}
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		v.Set("campaign", "hotspots")
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	pilots, _ := store.Pilots(context.Background(), playthroughID(seed), "hotspots")
	return fake, srv.URL, cookie, send, store, pilots[0].Name
}

// Act of Piracy: the target system is the month's roll; a pirate's track counts components, and ending it pays the goods and components and rolls the
// Reputation; it may be taken again.
func TestHotSpotsActOfPiracy(t *testing.T) {
	const seed = "blackflagraiders77"
	fake, srv, cookie, send, store, aiko := briefCommand(t, seed, 3)
	ctx := context.Background()
	pt := playthroughID(seed)
	c, _ := content.Library{Root: "../../campaigns"}.Campaign("hotspots")
	c.Key = "hotspots" // the command's run key, which the rolls are seeded by
	var h = c.HotSpotList[0]
	for _, x := range c.HotSpotList {
		if x.ID == "act_of_piracy" {
			h = x
		}
	}
	_, row := piracySystem(pt, c, h, 3151*12+3)
	if code, msg := send("/api/hotspots/contract/sign", contractForm("0000015A", "2", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	if st.Contracts[0].Destination != row.System {
		t.Errorf("the pirates go to %q, rolled %q", st.Contracts[0].Destination, row.System)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	fightTrack(t, fake, send, srv, cookie, aiko, 1, "Objective Raid", "2", hotspots.TrackSuccessful, map[string]string{"components": "6"})
	// Its one track fought, the tracks are over: no Next month, and Complete contract pays month 3 (deferred too) and ends it in victory.
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusConflict || !strings.Contains(msg, "complete the contract") {
		t.Errorf("next month after the tracks: %d %q", code, msg)
	}
	st, _ = store.HotSpots(ctx, pt, "hotspots")
	ct := st.Contracts[0]
	pseed := hotspots.Seed(pt, "hotspots", ct.Offer, "1", "piracy")
	p := hotspots.PiracyPayment(pseed, 2, 6, row.Bonus)
	rep := hotspots.PiracyReputation(pseed, p.Total(), true)
	run, _, _ := store.Run(ctx, pt, "hotspots")
	if code, msg := send("/api/hotspots/contract/complete", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
	// The pirates' maintenance for months 2 and 3 (1,000 SP each at Scale 2) was deferred, then charged after the payment.
	if st, _ = store.HotSpots(ctx, pt, "hotspots"); st.Contracts[0].Deferred != 2000 || st.Contracts[0].Outcome != storage.ContractVictory {
		t.Errorf("deferred %d, %q", st.Contracts[0].Deferred, st.Contracts[0].Outcome)
	}
	after, _, _ := store.Run(ctx, pt, "hotspots")
	if after.Warchest != run.Warchest+p.Total()-2000 || after.Reputation != run.Reputation+1-rep.Loss {
		t.Errorf("paid %d (want %d less 2,000 deferred), Reputation %d → %d (loss %d)", after.Warchest-run.Warchest, p.Total(), run.Reputation, after.Reputation, rep.Loss)
	}
	// Again, with an empty warchest: the deferred maintenance beyond the payment becomes Warchest Debt, not before.
	if code, msg := send("/api/hotspots/contract/sign", contractForm("0000015A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("piracy again: %d %q", code, msg)
	}
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = 0`); err != nil {
		t.Fatal(err)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("a pirate's month: %d %q", code, msg)
	}
	foughtTracks(t, store, pt, 2, "unsuccessful")
	if run, _, _ := store.Run(ctx, pt, "hotspots"); run.Debt != 0 || run.Warchest != 0 {
		t.Errorf("deferred, no debt yet: %+v", run)
	}
	if code, msg := send("/api/hotspots/contract/complete", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("complete again: %d %q", code, msg)
	}
	st, _ = store.HotSpots(ctx, pt, "hotspots")
	again := hotspots.PiracyPayment(hotspots.Seed(pt, "hotspots", "0000015A", "2", "piracy"), 1, 0, 0)
	if run, _, _ := store.Run(ctx, pt, "hotspots"); run.Debt != max(1000-again.Total(), 0) || st.Contracts[0].Deferred != 1000 {
		t.Errorf("after the end: debt %d, goods %d, deferred %d", run.Debt, again.Total(), st.Contracts[0].Deferred)
	}
}

// The Game Worlds: a duel is one unit with no BV limit at Scale 1, paid its VP with 10% a Reputation point up to the world's most; two duels won make a
// victory, whose trophy is the standard combat pay times the class.
func TestHotSpotsDuels(t *testing.T) {
	const seed = "gladiatorsoftybalt"
	fake, srv, cookie, send, store, aiko := briefCommand(t, seed, 5)
	ctx := context.Background()
	pt := playthroughID(seed)
	if code, msg := send("/api/hotspots/contract/sign", contractForm("GW-TybaltA", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	before, _, _ := store.Run(ctx, pt, "hotspots")
	fightTrack(t, fake, send, srv, cookie, aiko, 1, "Duel", "1", hotspots.TrackSuccessful, map[string]string{"vp": "150", "class": "4"})
	run, _, _ := store.Run(ctx, pt, "hotspots")
	pay := 195 // 150 VP at 130%: Reputation 5, Tybalt's most 3
	if got := run.Warchest - before.Warchest; got != pay-hotspots.PilotShare(pay, 1, 1) {
		t.Errorf("the duel paid %d", got)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	fightTrack(t, fake, send, srv, cookie, aiko, 2, "Duel", "1", hotspots.TrackSuccessful, map[string]string{"vp": "100", "class": "3"})
	// The third month's duel is still to fight: no completing before it.
	if code, msg := send("/api/hotspots/contract/complete", url.Values{}); code != http.StatusConflict || !strings.Contains(msg, "track 3, Duel") {
		t.Errorf("complete before the third duel: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("month 3: %d %q", code, msg)
	}
	fightTrack(t, fake, send, srv, cookie, aiko, 3, "Duel", "1", hotspots.TrackUnsuccessful, map[string]string{"vp": "0", "class": "1"})
	run, _, _ = store.Run(ctx, pt, "hotspots")
	if code, msg := send("/api/hotspots/contract/complete", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
	after, _, _ := store.Run(ctx, pt, "hotspots")
	if after.Warchest-run.Warchest != 500*4 {
		t.Errorf("the trophy: %d", after.Warchest-run.Warchest)
	}
}

// A brief's victory bonus is paid at End contract: Mogyorod's 300 SP for completing all three tracks.
func TestHotSpotsBriefVictoryBonus(t *testing.T) {
	const seed = "demonduckhunters42"
	_, _, _, send, store, _ := briefCommand(t, seed, 3)
	ctx := context.Background()
	pt := playthroughID(seed)
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET location = 'Hinterlands', star_system = 'Mogyorod'`); err != nil {
		t.Fatal(err)
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("35559812", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	foughtTracks(t, store, pt, 1, "successful", "successful", "successful")
	paidUp(t, store, pt, 1)
	run, _, _ := store.Run(ctx, pt, "hotspots")
	if code, msg := send("/api/hotspots/contract/complete", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
	if after, _, _ := store.Run(ctx, pt, "hotspots"); after.Warchest-run.Warchest != 300 {
		t.Errorf("the victory bonus: %d", after.Warchest-run.Warchest)
	}
}

// A random OpFor goes by one company for the whole contract; the books' name and a pirate's House garrison stand in where they apply.
func TestOpForName(t *testing.T) {
	c, _ := content.Library{Root: "../../campaigns"}.Campaign("hotspots")
	ct := storage.Contract{Seq: 1, Offer: "0000015A", Destination: "Tancredi"}
	if got := opforName("p", c, ct, "x"); got != "Draconis Combine Garrison" {
		t.Errorf("a pirate at a House world: %q", got)
	}
	ct.Destination = "Mirach"
	got := opforName("p", c, ct, "x")
	if !slices.Contains(c.Names.OpFor, got) || got != opforName("p", c, ct, "y") {
		t.Errorf("a mercenary company, the same again: %q", got)
	}
	_, trainers, ok := c.HotSpotContractByID("312332A")
	if !ok || opforName("p", c, storage.Contract{Offer: trainers.ID}, "x") != "Hansen's Roughriders" {
		t.Errorf("the books' name: %v %q", ok, trainers.OpForName)
	}
}
