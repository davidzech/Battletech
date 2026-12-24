package site

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/starmap"
	"github.com/davidzech/Battletech/internal/storage"
)

// contractForm is Sign contract's form: a 3-month Raid at a Scale, offered the book's simple contract (100% Base Pay, Independent, 50% salvage,
// Straight/100% support, 100% transport), on Tikonov, agreed as offered but for the changes given (term → step).
// testOffers are the offered terms of the books' contracts the tests sign (campaigns/HotSpots/HotSpots.md).
var testOffers = map[string]map[string]string{
	"124704A":    {"base_pay": "7", "command": "8", "salvage": "3", "support": "9", "transport": "7"},   // Le Blanc: Operation Sundown
	"124704B":    {"base_pay": "7", "command": "3", "salvage": "7", "support": "8", "transport": "7"},   // Le Blanc Garrison
	"105112A":    {"base_pay": "7", "command": "8", "salvage": "5", "support": "11", "transport": "7"},  // Dahar Garrison: Command not negotiable
	"565634A":    {"base_pay": "7", "command": "8", "salvage": "8", "support": "1", "transport": "9"},   // Holding Down the Fort: Command at least Liaison
	"867530A":    {"base_pay": "9", "command": "11", "salvage": "1", "support": "1", "transport": "9"},  // Cattle Rustling: Scale 2
	"454987A":    {"base_pay": "7", "command": "8", "salvage": "13", "support": "1", "transport": "5"},  // Lone Wolf Retainer (Hinterlands)
	"112233321":  {"base_pay": "1", "command": "11", "salvage": "11", "support": "4", "transport": "7"}, // Toland Raid (Hinterlands)
	"204055B":    {"base_pay": "6", "command": "8", "salvage": "10", "support": "9", "transport": "9"},  // Eliminate Koniz Falcons (Hinterlands, Benfled)
	"145202A":    {"base_pay": "7", "command": "11", "salvage": "13", "support": "1", "transport": "5"}, // Family Jewels (Pascagoula)
	"0000015A":   {"base_pay": "0", "command": "11", "salvage": "13", "support": "1", "transport": "5"}, // Act of Piracy
	"GW-TybaltA": {"base_pay": "0", "command": "11", "salvage": "1", "support": "1", "transport": "5"},  // Duels at Tybalt
	"35559812":   {"base_pay": "5", "command": "8", "salvage": "3", "support": "15", "transport": "9"},  // Mogyorod Escort (Hinterlands)
	"181999A":    {"base_pay": "8", "command": "11", "salvage": "7", "support": "6", "transport": "9"},  // Achernar: Objective Raid
	"105837B":    {"base_pay": "7", "command": "8", "salvage": "5", "support": "11", "transport": "6"},  // Chahar Raid (Hinterlands)
}

// contractForm signs a contract on offer at a Scale, with the terms agreed as offered but for those given.
func contractForm(id, scale string, agreed map[string]string) url.Values {
	v := url.Values{"campaign": {"hotspots"}, "contract": {id}, "scale": {scale}}
	for k, step := range testOffers[id] {
		v.Set("agreed_"+k, step)
	}
	for k, step := range agreed {
		v.Set("agreed_"+k, step)
	}
	return v
}

// A Hot Spots command's contract life cycle: it signs a negotiated contract (the month it signs in is its first: transport, that month's maintenance and Base
// Pay), moves on month by month (maintenance, Base Pay), can't move past the contract's last month until it ends it, and ends it in victory (+1 Reputation).
// Between contracts it still pays maintenance. Negotiation beyond the rules is refused; each step is in the History with a rollback point.
func TestHotSpotsContractLifeCycle(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2026"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		if v == nil {
			v = url.Values{"campaign": {"hotspots"}}
		}
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	runNow := func() storage.CampaignRun {
		t.Helper()
		run, _, err := store.Run(ctx, pt, "hotspots")
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	if run := runNow(); run.Warchest != startWarchest("BMKoshi_E") || run.Scale != 1 || run.Reputation != 1 {
		t.Fatalf("the command as started: %+v", run)
	}
	// The offers say how far each is, though this command doesn't track jumps: Achernar is a jump from Tybalt.
	if page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie)); !strings.Contains(page, `"terrain":"Wooded","tracks":"5","jumps":1`) {
		t.Error("the offers don't say how far they are")
	}
	page := body(t, srv, "/classic/hotspots/1/", cookie)
	if !strings.Contains(page, `id="hotspots-contract"`) || !strings.Contains(page, "/static/contracts.js") || !strings.Contains(page, `&#34;month&#34;:&#34;April 3151&#34;`) {
		t.Fatalf("the force page's contract section:\n%s", page)
	}

	// Refused: two steps up at Scale 1 (one per Scale), Base Pay 110% and salvage 10% with Reputation 1, a dash, a contract that isn't on offer, one of another
	// region, a random offer gone, the contracts' own limits.
	for _, tc := range []struct {
		name string
		form url.Values
		want string
	}{
		{"over the cap", contractForm("124704A", "1", map[string]string{"base_pay": "9"}), "at most 1 step above its offer"},
		{"Reputation", contractForm("124704A", "1", map[string]string{"base_pay": "8", "salvage": "4"}), "need 2 Reputation"},
		{"a dash", contractForm("124704A", "1", map[string]string{"command": "9"}), "Command has no step 9"},
		{"Scale", contractForm("124704A", "4", nil), "The Contract Scale is 1 to 3."},
		{"not on offer", contractForm("nope", "1", nil), "Choose a contract from the list."},
		{"another region", contractForm("454987A", "1", nil), "is in Hinterlands"},
		{"not negotiable", contractForm("105112A", "1", map[string]string{"command": "11"}), "Command is not negotiable"},
		{"a floor", contractForm("565634A", "1", map[string]string{"command": "7", "base_pay": "8"}), "Command can't go below Liaison"},
		{"its Scale", contractForm("867530A", "1", nil), "must be taken at Contract Scale 2"},
	} {
		if code, msg := send("/api/hotspots/contract/sign", tc.form); code != http.StatusBadRequest || !strings.Contains(msg, tc.want) {
			t.Errorf("%s: %d %q", tc.name, code, msg)
		}
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("random:Tybalt:1", "1", nil)); code != http.StatusConflict || !strings.Contains(msg, "That offer is gone") {
		t.Errorf("an old random offer: %d %q", code, msg)
	}
	// Operation Sundown at Scale 2, Base Pay 110% with Reputation, and a sacrifice: Support down 2 steps (Straight/90%) for Salvage up 1 (10%). Half the
	// transport (300 SP) is paid and April's Base Pay (1,100 SP) collected; April's maintenance was paid as the command began.
	if code, msg := send("/api/hotspots/contract/sign", contractForm("124704A", "2", map[string]string{"base_pay": "8", "support": "7", "salvage": "4"})); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != startWarchest("BMKoshi_E")+800 || run.Scale != 2 || run.System != "Le Blanc" {
		t.Errorf("after signing: %+v", run)
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("124704A", "1", nil)); code != http.StatusConflict || !strings.Contains(msg, "already under contract") {
		t.Errorf("a second contract: %d %q", code, msg)
	}
	// May and June: +100 each.
	for range 2 {
		if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusNoContent {
			t.Fatalf("next month: %d %q", code, msg)
		}
	}
	if run := runNow(); run.Warchest != startWarchest("BMKoshi_E")+1000 || run.Month != 3151*12+5 {
		t.Errorf("in June: %+v", run)
	}
	if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusConflict || !strings.Contains(msg, "Operation Sundown has 2 tracks to fight by this month") {
		t.Errorf("its tracks due: %d %q", code, msg)
	}
	foughtTracks(t, store, pt, 1, "successful", "successful")
	// Its tracks fought, it is completed, not moved on nor ended by hand: its brief gives the victory (the final track won).
	if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusConflict || !strings.Contains(msg, "Operation Sundown's tracks are over: complete the contract") {
		t.Errorf("past the tracks: %d %q", code, msg)
	}
	if code, _ := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"maybe"}}); code != http.StatusBadRequest {
		t.Errorf("an unknown outcome: %d", code)
	}
	if code, msg := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"victory"}}); code != http.StatusConflict || !strings.Contains(msg, "completed by its tracks") {
		t.Errorf("ended by hand: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/contract/complete", url.Values{"campaign": {"hotspots"}}); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
	if run := runNow(); run.Reputation != 2 {
		t.Errorf("a victory: Reputation %d", run.Reputation)
	}
	if code, _ := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"victory"}}); code != http.StatusConflict {
		t.Errorf("ending with no contract: %d", code)
	}
	// Between contracts: July's maintenance at the last Contract Scale (1,000 SP), no Base Pay.
	if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusNoContent {
		t.Fatalf("waiting a month: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != startWarchest("BMKoshi_E") || run.Month != 3151*12+6 {
		t.Errorf("in July: %+v", run)
	}
	// Le Blanc is done: its other side is no longer on offer, and its card is greyed.
	if code, msg := send("/api/hotspots/contract/sign", contractForm("124704B", "1", nil)); code != http.StatusConflict || !strings.Contains(msg, "already taken a contract at Le Blanc") {
		t.Errorf("Le Blanc's other side: %d %q", code, msg)
	}
	if page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie)); !strings.Contains(page, `"done":"Operation Sundown, a victory, June 3151"`) {
		t.Error("Le Blanc's card isn't marked done")
	}
	// A second contract, Dahar Garrison, broken under the escape clause: −1 Reputation.
	if code, msg := send("/api/hotspots/contract/sign", contractForm("105112A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign again: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != startWarchest("BMKoshi_E")+350 || run.Scale != 1 { // half the transport (150 SP) and July's Base Pay (500 SP)
		t.Errorf("signing in a month already paid: %+v", run)
	}
	if code, msg := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"broken"}, "escape": {"1"}}); code != http.StatusNoContent {
		t.Fatalf("break: %d %q", code, msg)
	}
	if run := runNow(); run.Reputation != 1 {
		t.Errorf("broken under the escape clause: Reputation %d", run.Reputation)
	}
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	if len(st.Contracts) != 2 || st.Contracts[0].Outcome != storage.ContractBroken || st.Contracts[1].Outcome != storage.ContractVictory || st.Contracts[1].MonthsPaid != 3 ||
		st.Contracts[1].ReputationUsed != 1 || st.Contracts[1].Terms.Salvage != 4 || st.Contracts[1].Offer != "124704A" || st.Contracts[0].Offer != "105112A" {
		t.Errorf("the contracts: %+v", st.Contracts)
	}

	// The History has a Contract filter and the lines, the first contract's signing a rollback point.
	manage := html.UnescapeString(body(t, srv, "/classic/hotspots/1/manage/", cookie)) // the history is JSON in an attribute, its + escaped
	for _, want := range []string{
		`data-kind="contract"`,
		"Signed Operation Sundown with Draconis Combine Mustered Soldiery (Raid, 3 months, Scale 2): Base Pay 110%, Command Liaison, Salvage 10%, Support Straight/90%, Transportation 50%. Negotiated 2 steps up: 1 with Reputation, 1 by sacrificing 2. To Le Blanc. Transport −300 SP.",
		"April 3151: Base Pay +1,100 SP (Operation Sundown, month 1 of 3).",
		"May 3151: Base Pay +1,100 SP (Operation Sundown, month 2 of 3), maintenance −1,000 SP.",
		"Ended Operation Sundown in victory: Reputation +1 (now 2).",
		"July 3151: maintenance −1,000 SP, no contract.",
		"Broke Dahar Garrison under the escape clause: Reputation −1 (now 1).",
	} {
		if !strings.Contains(manage, want) {
			t.Errorf("the history lacks %q", want)
		}
	}
	if strings.Contains(manage, `data-kind="keywords"`) {
		t.Error("a Hot Spots command has no Keywords filter")
	}
	if rw := body(t, srv, "/classic/refusalwar/", cookie); strings.Contains(rw, "hotspots-contract") {
		t.Error("a narrative campaign has no contracts")
	}
	// Rolling back to the first signing puts it back in force with April paid.
	cps, _ := store.Checkpoints(ctx, pt, "hotspots")
	var signed int
	for _, cp := range cps {
		if cp.Label == "Signed Operation Sundown" && (signed == 0 || cp.Seq < signed) {
			signed = cp.Seq
		}
	}
	if code, msg := send("/api/campaign/rollback", url.Values{"campaign": {"hotspots"}, "checkpoint": {strconv.Itoa(signed)}}); code != http.StatusNoContent {
		t.Fatalf("rollback: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != startWarchest("BMKoshi_E")+800 || run.Reputation != 1 || run.Month != 3151*12+3 {
		t.Errorf("rolled back: %+v", run)
	}
	if st, _ := store.HotSpots(ctx, pt, "hotspots"); len(st.Contracts) != 1 || st.Active() == nil || st.Active().MonthsPaid != 1 {
		t.Errorf("rolled back: %+v", st)
	}
	// A narrative campaign takes no contracts.
	post(t, srv, "/api/campaign/start", startWithUnits([]string{"BMKoshi_E"}, "Aiko", "Damon"), cookie, srv.URL)
	if code, _ := send("/api/hotspots/month/next", url.Values{"campaign": {"refusalwar"}}); code != http.StatusBadRequest {
		t.Errorf("a narrative campaign's month: %d", code)
	}
}

// Next month pays one month, the one it moves into: a new command that lets its first month pass without a contract pays only the next one's maintenance.
func TestNextMonthPaysOneMonth(t *testing.T) {
	srv, store := newTestServer(t)
	const seed = "henshintigers2027"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	for i, want := range []int{startWarchest("BMKoshi_E") - 100, startWarchest("BMKoshi_E") - 200} { // waiting at Tybalt's hiring hall: its reduced 100 SP
		if r := post(t, srv, "/api/hotspots/month/next", url.Values{"campaign": {"hotspots"}}, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
			t.Fatalf("next month: %d", r.StatusCode)
		}
		run, _, _ := store.Run(context.Background(), playthroughID(seed), "hotspots")
		if run.Warchest != want || run.Month != 3151*12+4+i {
			t.Errorf("month %d: %+v, want %d SP", i+1, run, want)
		}
	}
	if h := html.UnescapeString(body(t, srv, "/classic/hotspots/1/manage/", cookie)); strings.Contains(h, "April 3151: maintenance") || !strings.Contains(h, "May 3151: maintenance −100 SP, no contract. Reduced maintenance at the hiring hall (1 of 6 months).") {
		t.Error("only May's maintenance is paid")
	}
}

// A command that tracks jumps pays the route's transport to the contract's system, (50 SP + 50 SP per jump) × Scale less what the transportation term covers,
// and moves there; ending the contract can take it back to the hiring hall it signed at, free, which breaking it can't.
func TestHotSpotsContractJumps(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2028"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	start := startCommand("standard", "Draconis Reach", "BMKoshi_E")
	start.Set("jumps", "1")
	if r := post(t, srv, "/api/campaign/start", start, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	m, _ := starmap.Load()
	route, ok := m.RouteIn(m.EraFor(3151), "Tybalt", "Le Blanc")
	if !ok || route.Jumps < 2 {
		t.Fatalf("Tybalt to Le Blanc: %+v", route)
	}
	// Operation Sundown, Transportation 50%: the command pays half the trip, rounded up.
	if code, msg := send("/api/hotspots/contract/sign", contractForm("124704A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	// The trip takes a month of travel (4+ jumps): April pays Base Pay at the transportation term's 50% (250 SP), a third of the 3 months covered.
	share := ((50+50*route.Jumps)*50 + 99) / 100
	travel := route.Jumps / 4
	first := 500
	if travel > 0 {
		first = 250
	}
	if travel == 0 {
		t.Fatalf("Tybalt to Le Blanc is %d jumps: under a month", route.Jumps)
	}
	// Signing sets out: the command is still at Tybalt, en route; each Travel (Next month) takes it 4 jumps on, the last into Le Blanc.
	run, _, _ := store.Run(ctx, pt, "hotspots")
	if run.System != "Tybalt" || run.Warchest != startWarchest("BMKoshi_E")-share+first {
		t.Errorf("after signing: at %q with %d SP, want Tybalt and %d SP", run.System, run.Warchest, startWarchest("BMKoshi_E")-share+first)
	}
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	if a := st.Active(); a == nil || a.Origin != "Tybalt" || a.Destination != "Le Blanc" || a.Jumps != route.Jumps || a.Travel != travel {
		t.Errorf("the contract's trip: %+v", st.Active())
	}
	if page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie)); !strings.Contains(page, `<h2 id="starmap-inline-title">En route to Le Blanc</h2>`) || !strings.Contains(page, `data-here="Tybalt"`) || !strings.Contains(page, `data-to="Le Blanc"`) {
		t.Error("the force page's map doesn't show the command under way")
	}
	if !strings.Contains(html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie)), `"trip":[{"month":"May 3151","at":"Le Blanc","pay":500,"maintenance":500}]`) {
		t.Error("the contract section lacks the trip's months")
	}
	if code, _ := send("/api/hotspots/month/next", url.Values{"campaign": {"hotspots"}, "travel": {"1"}}); code != http.StatusNoContent {
		t.Fatalf("travel: %d", code)
	}
	if run, _, _ := store.Run(ctx, pt, "hotspots"); run.System != "Le Blanc" || run.Month != 3151*12+4 {
		t.Errorf("after travelling: at %q in %d, want Le Blanc in May 3151", run.System, run.Month)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{"campaign": {"hotspots"}, "travel": {"1"}}); code != http.StatusConflict || msg != "The command isn't travelling." {
		t.Errorf("travelling when arrived: %d %q", code, msg)
	}
	run, _, _ = store.Run(ctx, pt, "hotspots")
	held := run.Warchest // the contract's first own month: Base Pay 100% and maintenance cancel out
	page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie))
	if !strings.Contains(page, `<h2 id="starmap-inline-title">Location: Le Blanc</h2>`) {
		t.Error("arrived, the map isn't at Le Blanc")
	}
	if !strings.Contains(page, `"type":"Objective Raid","role":"Attacker"`) || !strings.Contains(page, `"pending":true`) || !strings.Contains(page, `"scheduled":true`) {
		t.Error("a hot spot's tracks aren't its brief's schedule")
	}
	if !strings.Contains(page, `"trackingJumps":true`) || strings.Contains(page, `"returnTo"`) || !strings.Contains(page, `"destination":"Le Blanc"`) {
		t.Errorf("the contract section's data lacks the trip")
	}
	// A hot spot's contract has no trip back (only a hall's random contract has): the command stays where it ended.
	// (Broken here: a hot spot's contract ends by its tracks, which aren't fought.)
	if code, _ := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"broken"}, "return": {"1"}}); code != http.StatusBadRequest {
		t.Errorf("a hot spot's trip back: %d", code)
	}
	if code, msg := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"broken"}}); code != http.StatusNoContent {
		t.Fatalf("end: %d %q", code, msg)
	}
	if run, _, _ := store.Run(ctx, pt, "hotspots"); run.System != "Le Blanc" || run.Warchest != held {
		t.Errorf("ended: at %q with %d SP", run.System, run.Warchest)
	}
	manage := html.UnescapeString(body(t, srv, "/classic/hotspots/1/manage/", cookie))
	for _, want := range []string{
		fmt.Sprintf("To Le Blanc from Tybalt: %d jumps, %.1f LY, ", route.Jumps, route.LY),
		fmt.Sprintf("Transport −%d SP.", share),
		"Arrived at Le Blanc.",
		"Broke Operation Sundown: Reputation −3 (now -2).",
	} {
		if !strings.Contains(manage, want) {
			t.Errorf("the history lacks %q", want)
		}
	}
	// The route the dialog shows.
	res, err := http.Get(srv.URL + "/api/starmap/route?era=3151&from=Tybalt&to=Le+Blanc")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(b), fmt.Sprintf(`"jumps":%d`, route.Jumps)) {
		t.Errorf("the route: %d %s", res.StatusCode, b)
	}
	if res, _ := http.Get(srv.URL + "/api/starmap/route?era=3151&from=Tybalt&to=Atlantis"); res.StatusCode != http.StatusNotFound {
		t.Errorf("a route to nowhere: %d", res.StatusCode)
	}
}

// A command at a hiring hall gets the hall's random contract of the month, the first card: the same all month, signed like any other, taking the command to
// its system; once taken, it is done until next month brings another. Away from a hall there is none.
func TestHotSpotsRandomOffer(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2029"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	month := 3151*12 + 3
	hall, _ := hotspots.HallAt("Tybalt", month)
	rc := hall.Roll(hotspots.Seed(pt, "hotspots", "Tybalt", strconv.Itoa(month)))
	id := fmt.Sprintf("random:Tybalt:%d", month)
	page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie))
	if !strings.Contains(page, `"offers":[{"kind":"random","id":"`+id+`"`) || !strings.Contains(page, `"name":"`+rc.Kind+` on `+rc.System+`"`) || !strings.Contains(page, `"kind":"hotspot","id":"le_blanc"`) {
		t.Fatalf("the offers lack the random contract first:\n%s", page)
	}
	v := url.Values{"campaign": {"hotspots"}, "contract": {id}, "scale": {"1"}}
	for _, term := range hotspots.Terms {
		v.Set("agreed_"+term.Key, strconv.Itoa(rc.Terms.Get(term.Key)))
	}
	res := post(t, srv, "/api/hotspots/contract/sign", v, cookie, srv.URL)
	if b, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusNoContent {
		t.Fatalf("sign the random offer: %d %s", res.StatusCode, b)
	}
	run, _, _ := store.Run(ctx, pt, "hotspots")
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	if a := st.Active(); run.System != rc.System || a == nil || a.Offer != id || a.Kind != rc.Kind || a.Months != rc.Months || a.Employer != rc.Employer || a.Offered != rc.Terms {
		t.Errorf("the random contract signed: at %q, %+v", run.System, st.Active())
	}
	// Its tracks, rolled as it was signed: the same as the tables give for the offer, in the history and on the card.
	want, _ := hotspots.RollTracks(rc.Kind, rc.Months, hotspots.Seed(pt, "hotspots", id, "tracks"))
	if a := st.Active(); a == nil || !a.TracksRolled || len(a.Tracks) != len(want) || (len(want) > 0 && a.Tracks[0] != want[0]) {
		t.Errorf("the tracks: %+v, want %+v", st.Active(), want)
	}
	manage := html.UnescapeString(body(t, srv, "/classic/hotspots/1/manage/", cookie))
	if a := st.Active(); a != nil && !strings.Contains(manage, tracksText(*a)) {
		t.Errorf("the history lacks %q", tracksText(*a))
	}
	page = html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie))
	if !strings.Contains(page, `"tracksRolled":true`) {
		t.Error("the card lacks the tracks")
	}
	if rc.System == "Tybalt" {
		t.Fatal("the offer is at the hall itself: no trip back to test")
	}
	// Taken at the hiring hall, it includes the trip back; ended without it, the command stays, away from the hall: no random offer.
	if !strings.Contains(page, `"returnTo":"Tybalt"`) {
		t.Error("the random contract lacks its trip back")
	}
	post(t, srv, "/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"completed"}}, cookie, srv.URL)
	if page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie)); strings.Contains(page, `"kind":"random"`) {
		t.Error("a random offer away from a hiring hall")
	}
}

// The tracks in the history line: none, or each with its role and month.
func TestTracksText(t *testing.T) {
	ct := storage.Contract{SignedMonth: 3151*12 + 3, TracksRolled: true}
	if got := tracksText(ct); got != "Tracks: none." {
		t.Errorf("none: %q", got)
	}
	ct.Tracks = []hotspots.Track{{Month: 2, Type: "Recon", Role: hotspots.Attacker}, {Month: 3, Type: "Pursuit", Role: hotspots.Defender}}
	if got := tracksText(ct); got != "Tracks: Recon as Attacker in May 3151, Pursuit as Defender in June 3151." {
		t.Errorf("two: %q", got)
	}
}

// Warchest Debt (p. 36): maintenance the warchest can't cover runs into debt; in debt the command can't buy, recruit or improve its pilots; half of what it
// gains pays the debt down, the rest can be paid by hand; 6 months in debt cost 1 Reputation. A warchest left below zero from before is moved into debt at
// startup.
func TestHotSpotsWarchestDebt(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2026"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		if v == nil {
			v = url.Values{"campaign": {"hotspots"}}
		}
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	runNow := func() storage.CampaignRun {
		t.Helper()
		run, _, _ := store.Run(ctx, pt, "hotspots")
		return run
	}
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = 100, star_system = 'Tikonov'`); err != nil {
		t.Fatal(err)
	}
	// May's maintenance (500 SP: away from the hiring hall) with 100 in the warchest: 400 in debt, since May.
	if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != 0 || run.Debt != 400 || run.DebtSince != 3151*12+4 {
		t.Fatalf("into debt: %+v", run)
	}
	pilots, _ := store.Pilots(ctx, pt, "hotspots")
	for path, v := range map[string]url.Values{
		"/api/hangar/purchase": {"campaign": {"hotspots"}, "unit": {"BMKoshi_E"}},
		"/api/pilots":          {"campaign": {"hotspots"}, "name": {"Kirby"}},
		"/api/pilots/allocate": {"campaign": {"hotspots"}, "pilot": {pilots[0].ID}, "gunnery": {"10"}, "earned": {"10"}},
	} {
		if code, msg := send(path, v); code != http.StatusConflict || !strings.Contains(msg, "Warchest Debt") {
			t.Errorf("%s in debt: %d %q", path, code, msg)
		}
	}
	page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie))
	if !strings.Contains(page, `"debt":400,"debtSince":"May 3151","debtMonths":0,"debtLimit":6`) {
		t.Error("the contract section lacks the debt")
	}
	// Signing Dahar Garrison in May (Scale 1): its Base Pay (500 SP) half to the debt (250), the rest to the warchest, which then pays half the transport (150).
	if code, msg := send("/api/hotspots/contract/sign", contractForm("105112A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != 100 || run.Debt != 150 {
		t.Errorf("signed in debt: %+v", run)
	}
	foughtTracks(t, store, pt, 1, "unsuccessful", "unsuccessful", "unsuccessful", "unsuccessful", "unsuccessful", "unsuccessful") // whatever Dahar rolled
	if code, msg := send("/api/hotspots/debt/pay", nil); code != http.StatusNoContent {
		t.Fatalf("pay: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != 0 || run.Debt != 50 || run.DebtSince != 3151*12+4 {
		t.Errorf("paid down: %+v", run)
	}
	if code, msg := send("/api/hotspots/debt/pay", nil); code != http.StatusConflict || msg != "The warchest is empty." {
		t.Errorf("paying from an empty warchest: %d %q", code, msg)
	}
	manage := html.UnescapeString(body(t, srv, "/classic/hotspots/1/manage/", cookie))
	for _, want := range []string{"May 3151: maintenance −500 SP, no contract. The warchest can't cover it: Warchest Debt 400 SP.", "Warchest Debt 150 SP (250 SP of the pay to it).", "Paid 100 SP of Warchest Debt; 50 SP left."} {
		if !strings.Contains(manage, want) {
			t.Errorf("the history lacks %q", want)
		}
	}
	// Six months in debt cost 1 Reputation (the contract completed first, its months paid: no victory, nothing gained).
	paidUp(t, store, pt, 1)
	if code, msg := send("/api/hotspots/contract/complete", nil); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = 0, debt = 50, debt_since = month - 5`); err != nil {
		t.Fatal(err)
	}
	if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	if run := runNow(); run.Reputation != 0 {
		t.Errorf("6 months in debt: Reputation %d", run.Reputation)
	}
	// A warchest below zero from before debt was kept: moved into debt when the site starts.
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = -400, debt = 0, debt_since = 0`); err != nil {
		t.Fatal(err)
	}
	NewHandler(plainScenario001Root(t), store)
	if run := runNow(); run.Warchest != 0 || run.Debt != 400 || run.DebtSince != run.Month {
		t.Errorf("moved into debt: %+v", run)
	}
}
