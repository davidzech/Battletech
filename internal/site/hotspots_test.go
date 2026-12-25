package site

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/storage"
)

// startCommand is the start wizard's form for a Hot Spots command built on the site: its kind (standard or veteran) and region, the mechs picked, and its
// pilots (two, or a Veteran's four sharing 4,000 SP: 1,000 each, all of it in Gunnery), a Mercenary command (set "faction" to change it).
func startCommand(kind, region string, units ...string) url.Values {
	v := startWithUnits(units, "Aiko", "Damon")
	if kind == content.StartVeteran {
		v = startWithUnits(units)
		for i, n := range []string{"Aiko", "Damon", "Kenji", "Mira"} {
			p := "pilot" + strconv.Itoa(i) + "_"
			v.Set(p+"name", n)
			v.Set(p+"gunnery", "1000")
		}
	}
	v.Set("campaign", "hotspots")
	v.Set("force_name", "Henshin Tigers")
	if kind != "" {
		v.Set("command", kind)
	}
	if region != "" {
		v.Set("region", region)
	}
	v.Set("system", map[string]string{"hinterlands": "Matahari", "draconis reach": "Tybalt"}[strings.ToLower(region)]) // the region's first hiring hall
	v.Set("faction", "Mercenary")
	return v
}

// startWarchest is the warchest of a standard command started with these units: 3,000 SP, plus 1 SP for each of its 3,500 BV they leave unspent.
func startWarchest(units ...string) int {
	sp := 3000 + 3500
	for _, id := range units {
		u, _ := catalog.ByName(id)
		sp -= u.BV
	}
	return sp
}

// A Hot Spots command starts as the book's standard command (Scale 1: up to 3,000 BV of one or two 'Mechs, 3,000 SP, Reputation 1, two pilots with 150 SP)
// or as its Veteran Command (Scale 3: up to 12,000 BV of at most nine units, no more than two of a design and two from outside its faction's units, 6,000
// SP, Reputation 5, four pilots sharing 4,000 SP, 500 to 2,000 each), in a region, in April 3151. The check endpoint applies the same rules, and a start
// that breaks them is refused.
func TestStartHotSpotsCommand(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2026"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	bv := func(ids ...string) (n int) {
		for _, id := range ids {
			u, _ := catalog.ByName(id)
			n += u.BV
		}
		return n
	}
	two := []string{"BMKoshi_E", "BMUller_J"}
	// A Veteran's nine: two Grizzlies and an Alfar from outside the Mercenary units, the rest within them, two of each design at most.
	nine := []string{"BMGrizzly", "BMGrizzly", "BMAlfar_ALA1", "BMKoshi_E", "BMKoshi_E", "BMUller_J", "BMUller_J", "BMLocust_LCT1V", "BMPhoenixHawk_PXH1"}
	if bv(two...) > 3000 || bv(nine...) > 12000 || bv("BMMadCat_Prime", "BMUller_J") <= 3000 {
		t.Fatalf("the fixtures: %d, %d, %d BV", bv(two...), bv(nine...), bv("BMMadCat_Prime", "BMUller_J"))
	}
	check := func(kind string, units ...string) (int, startCheck) {
		q := url.Values{"campaign": {"hotspots"}, "unit": units, "region": {"Hinterlands"}, "faction": {"Mercenary"}}
		if kind != "" {
			q.Set("command", kind)
		}
		res := get(t, srv, "/api/campaign/hangar-check?"+q.Encode(), cookie)
		var out startCheck
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	if code, out := check("standard", two...); code != http.StatusOK || !out.OK || out.MaxBV != 3500 || out.MaxMechs != 2 || out.Places != 2 {
		t.Errorf("two light mechs make a standard command: %d %+v", code, out)
	}
	if code, out := check("standard", nine[3:6]...); code != http.StatusOK || out.OK {
		t.Errorf("three are too many for a standard command: %d %+v", code, out)
	}
	// 'Mech Commander (the default) takes combat vehicles in a 'Mech's place and two battle armor units in one; with Battlefield Support Points only 'Mechs.
	mixed := []string{"BMKoshi_E", "BAElementalBattleArmor_APGaussSqd3", "BAElementalBattleArmor_APGaussSqd4"}
	if code, out := check("standard", mixed...); code != http.StatusOK || !out.OK || out.Places != 2 {
		t.Errorf("a 'Mech and two battle armor units: %d %+v", code, out)
	}
	if code, out := check("standard", append(mixed, "CVAC2Carrier")...); code != http.StatusOK || out.OK || out.Places != 3 {
		t.Errorf("and a tank is a place too many: %d %+v", code, out)
	}
	q := url.Values{"campaign": {"hotspots"}, "unit": {"BMKoshi_E", "CVAC2Carrier"}, "region": {"Hinterlands"}, "faction": {"Mercenary"}, "command": {"standard"}, "bsp": {"1"}}
	var withBSP startCheck
	_ = json.NewDecoder(get(t, srv, "/api/campaign/hangar-check?"+q.Encode(), cookie).Body).Decode(&withBSP)
	if withBSP.OK || withBSP.MaxBV != 3000 {
		t.Errorf("with Battlefield Support Points a tank isn't a starting unit, and the BV is 3,000: %+v", withBSP)
	}
	if code, out := check("veteran", nine[1:]...); code != http.StatusOK || !out.OK || out.MaxBV != 13500 || out.MaxMechs != 9 || out.OpenUnits != 2 || out.MaxOpen != 2 {
		t.Errorf("a Veteran's eight, two from outside: %d %+v", code, out)
	}
	if code, out := check("veteran", nine...); code != http.StatusOK || out.OK || out.OpenUnits != 3 || !out.Units[0].Open || out.Units[3].Open {
		t.Errorf("three from outside the faction's units are too many: %d %+v", code, out)
	}
	if code, out := check("veteran", "BMKoshi_E", "BMKoshi_E", "BMKoshi_E"); code != http.StatusOK || out.OK || !strings.Contains(strings.Join(out.Problems, " "), "At most 2 of one design") {
		t.Errorf("three of a design are too many: %d %+v", code, out)
	}
	if code, _ := check("elite", two...); code != http.StatusBadRequest {
		t.Errorf("a kind of command the campaign doesn't offer: %d", code)
	}

	withVet := func(edit func(url.Values)) url.Values {
		v := startCommand("veteran", "Draconis Reach", nine[1:]...)
		edit(v)
		return v
	}
	refused := map[string]url.Values{
		"no kind":          startCommand("", "Hinterlands", two...),
		"unknown kind":     startCommand("elite", "Hinterlands", two...),
		"no region":        startCommand("standard", "", two...),
		"unknown region":   startCommand("standard", "Periphery", two...),
		"too many":         startCommand("standard", "Hinterlands", "BMLocust_LCT1V", "BMLocust_LCT1V", "BMLocust_LCT1V"),
		"too dear":         startCommand("standard", "Hinterlands", "BMMadCat_Prime", "BMUller_J"),
		"no mechs at all":  startCommand("standard", "Hinterlands"),
		"veteran too open": startCommand("veteran", "Hinterlands", nine...),
		"no faction":       func() url.Values { v := startCommand("standard", "Hinterlands", two...); v.Del("faction"); return v }(),
		"unknown faction": func() url.Values {
			v := startCommand("standard", "Hinterlands", two...)
			v.Set("faction", "Clan Wolf")
			return v
		}(),
		"pilots overspend": func() url.Values {
			v := startCommand("standard", "Hinterlands", two...)
			v.Set("pilot0_piloting", "100")
			return v
		}(),
		"veteran with two pilots": withVet(func(v url.Values) {
			for _, k := range []string{"pilot2_name", "pilot2_gunnery", "pilot3_name", "pilot3_gunnery"} {
				v.Del(k)
			}
		}),
		"veteran pilot under 500": withVet(func(v url.Values) { v.Set("pilot0_gunnery", "400"); v.Set("pilot1_gunnery", "1600") }),
		"veteran pilot over 2,000": withVet(func(v url.Values) {
			v.Set("pilot0_gunnery", "2100")
			v.Set("pilot1_gunnery", "700")
			v.Set("pilot2_gunnery", "600")
			v.Set("pilot3_gunnery", "600")
		}),
		"veteran pool not spent": withVet(func(v url.Values) { v.Set("pilot0_gunnery", "900") }),
	}
	for name, form := range refused {
		if got := post(t, srv, "/api/campaign/start", form, cookie, srv.URL).StatusCode; got != http.StatusBadRequest {
			t.Errorf("%s: %d", name, got)
		}
	}
	if runs, _ := store.Runs(ctx, playthroughID(seed), "hotspots"); len(runs) != 0 {
		t.Fatalf("nothing was started: %+v", runs)
	}

	form := startCommand("standard", "hinterlands", two...)
	form.Set("faction", "clan jade falcon")
	res := post(t, srv, "/api/campaign/start", form, cookie, srv.URL)
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Location") != "/classic/hotspots/1/" {
		t.Fatalf("start: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	run, ok, err := store.Run(ctx, playthroughID(seed), "hotspots")
	if err != nil || !ok || run.Standing != (storage.Standing{Scale: 1, Reputation: 1, Location: "Hinterlands", Faction: "Clan Jade Falcon", Month: 3151*12 + 3, System: "Matahari", MechCommander: true}) || run.Warchest != 3000+3500-bv(two...) || run.ForceName != "Henshin Tigers" {
		t.Fatalf("the command: %+v %v %v", run, ok, err)
	}
	if h := runHangar(t, store, seed, "hotspots"); len(h.Units) != 2 {
		t.Errorf("its hangar: %+v", h)
	}
	hist, err := store.History(ctx, playthroughID(seed), "hotspots")
	if err != nil || len(hist) != 1 || hist[0].Text != "Started the command Henshin Tigers (Clan Jade Falcon) at Kandersteg (Matahari) in the Hinterlands in April 3151, at Scale 1, Reputation 1, with the named pilots Aiko and Damon and a warchest of "+format.Commas(6500-bv(two...))+" SP. The warchest includes "+format.Commas(3500-bv(two...))+" SP for its unspent starting BV." {
		t.Errorf("its history: %+v %v", hist, err)
	}

	vetForm := startCommand("veteran", "Draconis Reach", nine[1:]...)
	vetForm.Set("handicap", "1")
	res = post(t, srv, "/api/campaign/start", vetForm, cookie, srv.URL)
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Location") != "/classic/hotspots/2/" {
		t.Fatalf("a Veteran Command's start: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	runs, err := store.Runs(ctx, playthroughID(seed), "hotspots")
	if err != nil || len(runs) != 2 {
		t.Fatal(runs, err)
	}
	vet := runs[0]
	if vet.RunID != "2" {
		vet = runs[1]
	}
	if vet.Standing != (storage.Standing{Scale: 3, Reputation: 5, Location: "Draconis Reach", Faction: "Mercenary", Month: 3151*12 + 3, Handicap: true, System: "Tybalt", MechCommander: true}) || vet.Warchest != 6000+13500-bv(nine[1:]...) {
		t.Errorf("the Veteran Command: %+v", vet)
	}
	// With Battlefield Support Points the starting BV is 3,000; a force that spends it all adds nothing.
	bspForm := startCommand("standard", "Hinterlands", two...)
	bspForm.Set("bsp", "1")
	if res := post(t, srv, "/api/campaign/start", bspForm, cookie, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("a start with Battlefield Support Points: %d", res.StatusCode)
	}
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots~3"); run.Warchest != 3000+3000-bv(two...) {
		t.Errorf("its warchest: %d", run.Warchest)
	}
	pilots, err := store.Pilots(ctx, playthroughID(seed), vet.Campaign)
	if err != nil || len(pilots) != 4 || pilots[0].SP.Gunnery != 1000 || pilots[0].Gunnery() != 2 {
		t.Errorf("its four pilots, 1,000 SP each: %+v %v", pilots, err)
	}
	if h := runHangar(t, store, seed, vet.Campaign); len(h.Units) != 8 {
		t.Errorf("its hangar: %d units", len(h.Units))
	}
	if hist, _ := store.History(ctx, playthroughID(seed), vet.Campaign); len(hist) != 1 || !strings.HasPrefix(hist[0].Text, "Started the Veteran Command Henshin Tigers (Mercenary) at Tybalt in the Draconis Reach in April 3151, at Scale 3, Reputation 5, with the named pilots Aiko, Damon, Kenji and Mira") ||
		!strings.HasSuffix(hist[0].Text, "It plays with the handicap rule.") {
		t.Errorf("its history: %+v", hist)
	}
	// With the handicap rule, Manage shows each pilot's handicap (Gunnery 2 from 1,000 SP: 28) and their average.
	manage := body(t, srv, "/classic/hotspots/2/manage/", cookie)
	if strings.Count(manage, `<span class="pilot-mvp-label">Handicap</span><span class="pilot-mvp-value">28</span>`) != 4 || !strings.Contains(manage, `<span class="aces-stat-label">Handicap</span><b class="aces-stat-value">28</b>`) {
		t.Errorf("the Manage page shows no handicaps:\n%s", manage)
	}
	if m := body(t, srv, "/classic/hotspots/1/manage/", cookie); strings.Contains(m, "pilot-handicap") || strings.Contains(m, `id="overview-handicap"`) {
		t.Error("a command without the handicap rule shows none")
	}
}

// The home page lists Hot Spots in a section of its own; the campaign has no preview (it has no path to preview), and a command's pages show its standing
// instead of scenarios. Advanced Management sets the standing, within the book's Scales and the campaign's regions, and logs it.
func TestHotSpotsPages(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2026"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)

	home := body(t, srv, "/", cookie)
	narrative, hotSpots, ok := strings.Cut(home, `<h2 class="section-title">Hot Spots</h2>`)
	if !ok || !strings.Contains(hotSpots, `href="/classic/hotspots/"`) || !strings.Contains(hotSpots, "Hot Spots Mercenaries Campaign") || strings.Contains(narrative, "/classic/hotspots/") {
		t.Fatalf("the home page's Hot Spots section:\n%s", home)
	}
	forces := body(t, srv, "/classic/hotspots/", cookie)
	if strings.Contains(forces, "Preview Campaign") || !strings.Contains(forces, `data-veteran="{&#34;scale&#34;:3,&#34;bv&#34;:13500,`) ||
		!strings.Contains(forces, "<li><b>Veteran Command:</b> Scale 3 · 13,500 BV of up to 9 units · 6,000 SP · Reputation 5 · 4 pilots sharing 4,000 SP.</li>") ||
		!strings.Contains(forces, "<li><b>Starts</b> at a hiring hall in Hinterlands or Draconis Reach, April 3151.</li>") || !strings.Contains(forces, "<li><b>Optional rules:</b> Tracking Jumps, Handicap.</li>") || !strings.Contains(forces, `data-regions="[&#34;Hinterlands&#34;,&#34;Draconis Reach&#34;]"`) ||
		!strings.Contains(forces, `<p class="kicker">Hot Spots</p>`) {
		t.Errorf("the forces page:\n%s", forces)
	}
	if rw := body(t, srv, "/classic/refusalwar/", cookie); !strings.Contains(rw, "Preview Campaign") {
		t.Error("a narrative campaign keeps its preview")
	}

	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	// The forces list has no region: it shows the campaign's own banner, faded in like a region's, not the campaign-art figure.
	if list := unversioned(body(t, srv, "/classic/hotspots/", cookie)); !strings.Contains(list, `class="page-banner" src="/classic/hotspots/images/banner.jpg"`) || strings.Contains(list, "campaign-art") {
		t.Error("the forces list shows the campaign's banner")
	}
	if res := get(t, srv, "/classic/hotspots/images/draconis-reach-banner.jpg", nil); res.StatusCode != http.StatusOK {
		t.Errorf("the banner: %d", res.StatusCode)
	}
	page := body(t, srv, "/classic/hotspots/1/", cookie)
	if !strings.Contains(page, `<h1 class="bt-title">Hot Spots:<br>Draconis Reach</h1>`) {
		t.Error("a command's page is titled after its region")
	}
	// The command's pages are headed by its region's banner, Aces-style.
	for _, p := range []string{page, body(t, srv, "/classic/hotspots/1/manage/", cookie)} {
		if !strings.Contains(unversioned(p), `<img class="page-banner" src="/classic/hotspots/images/draconis-reach-banner.jpg" alt="">`) {
			t.Errorf("no Draconis Reach banner:\n%s", p)
		}
	}
	if strings.Contains(page, "<h2>Scenarios</h2>") || strings.Contains(page, `id="force-keywords"`) || !strings.Contains(page, `id="overview-standing">Scale <b>1</b> &middot; Reputation <b>1</b> &middot; <b>April 3151</b>`) {
		t.Errorf("the command's page:\n%s", page)
	}
	if list := body(t, srv, "/classic/hotspots/", cookie); !strings.Contains(list, "Scale 1 · Reputation 1 · April 3151 · 2 named pilots · "+format.Commas(startWarchest("BMKoshi_E"))+" SP") {
		t.Errorf("the command's card:\n%s", list)
	}
	manage := body(t, srv, "/classic/hotspots/1/manage/", cookie)
	for _, want := range []string{`id="overview-scale"`, `id="overview-reputation"`, `id="overview-region"`, `id="standing-form"`, `<b class="aces-stat-value">April 3151</b>`, `name="month" placeholder="YYYY-MM" value="3151-04"`, `<option selected>Draconis Reach</option>`,
		`<option selected>Mercenary</option>`, `<img src="/static/faction-mercenary.png"`, `data-sp="0"`, `data-faction="Mercenary" data-era="ilClan"`, `data-swap-availability="Only variants Mercenary fields in the ilClan era"`} {
		if !strings.Contains(unversioned(manage), want) {
			t.Errorf("the Manage page has no %s", want)
		}
	}
	// Hot Spots has no keywords.
	for _, unwanted := range []string{`id="force-keywords"`, `id="keywords-open"`, `id="keywords-dialog"`} {
		if strings.Contains(manage, unwanted) {
			t.Errorf("the Manage page has %s", unwanted)
		}
	}

	// standing posts the form; extra is the faction (Custom if none) and the month (left as it is if none).
	standing := func(campaign, scale, rep, location string, extra ...string) int {
		v := url.Values{"campaign": {campaign}, "scale": {scale}, "reputation": {rep}, "location": {location}, "faction": {"Custom"}}
		if len(extra) > 0 {
			v.Set("faction", extra[0])
		}
		if len(extra) > 1 {
			v.Set("month", extra[1])
		}
		return post(t, srv, "/api/campaign/standing", v, cookie, srv.URL).StatusCode
	}
	for name, code := range map[string]int{
		"Scale 4":        standing("hotspots", "4", "1", "Hinterlands"),
		"Scale 0":        standing("hotspots", "0", "1", "Hinterlands"),
		"Reputation 101": standing("hotspots", "1", "101", "Hinterlands"),
		"no region":      standing("hotspots", "1", "1", "Periphery"),
		"no faction":     standing("hotspots", "1", "1", "Hinterlands", "Clan Wolf"),
		"no month":       standing("hotspots", "1", "1", "Hinterlands", "Custom", "Spring 3151"),
		"Refusal War":    standing("refusalwar", "1", "1", "Hinterlands"),
	} {
		if code != http.StatusBadRequest && !(name == "Refusal War" && code == http.StatusConflict) {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code := standing("hotspots", "3", "-2", "Hinterlands"); code != http.StatusNoContent {
		t.Fatalf("set the standing: %d", code)
	}
	run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots")
	if run.Standing != (storage.Standing{Scale: 3, Reputation: -2, Location: "Hinterlands", Month: 3151*12 + 3, System: "Tybalt", MechCommander: true}) {
		t.Errorf("the standing: %+v", run)
	}
	if p := body(t, srv, "/classic/hotspots/1/", cookie); !strings.Contains(unversioned(p), `src="/classic/hotspots/images/hinterlands-banner.jpg"`) || strings.Contains(p, "draconis-reach-banner") {
		t.Error("the banner follows the command to the Hinterlands")
	}
	if p := body(t, srv, "/classic/hotspots/1/manage/", cookie); !strings.Contains(p, "Hot Spots: Hinterlands") || strings.Contains(p, "<title>Hot Spots: Draconis Reach") || strings.Contains(p, "| Hot Spots: Draconis Reach") { // the market names its book, Draconis Reach's
		t.Error("the title follows the command to the Hinterlands")
	}
	hist, _ := store.History(ctx, playthroughID(seed), "hotspots")
	if last := hist[len(hist)-1]; last.Kind != storage.HistoryCorrections || last.Text != "Set the Scale to 3, the Reputation to -2, the region to the Hinterlands and the faction to Custom (Advanced Management)." {
		t.Errorf("the line logged: %+v", last)
	}
	if code := standing("hotspots", "3", "-2", "Hinterlands"); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if again, _ := store.History(ctx, playthroughID(seed), "hotspots"); len(again) != len(hist) {
		t.Error("setting the same standing logs nothing")
	}
	if code := post(t, srv, "/api/campaign/standing", url.Values{"campaign": {"hotspots"}, "scale": {"3"}, "reputation": {"-2"}, "location": {"Hinterlands"}, "faction": {"Custom"}, "handicap": {"1"}}, cookie, srv.URL).StatusCode; code != http.StatusNoContent {
		t.Fatal(code)
	}
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); !run.Handicap {
		t.Errorf("the handicap rule turned on: %+v", run)
	}
	if hist, _ := store.History(ctx, playthroughID(seed), "hotspots"); hist[len(hist)-1].Text != "Set the handicap rule on (Advanced Management)." {
		t.Errorf("the line logged: %+v", hist[len(hist)-1])
	}
	if code := standing("hotspots", "3", "-2", "Hinterlands", "Custom", "3152-01"); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); run.Month != 3152*12 {
		t.Errorf("the month set: %+v", run)
	}
	if hist, _ := store.History(ctx, playthroughID(seed), "hotspots"); hist[len(hist)-1].Text != "Set the month to January 3152 and the handicap rule off (Advanced Management)." {
		t.Errorf("the line logged: %+v", hist[len(hist)-1])
	}

	// A Custom command's purchases offer every unit of the ilClan era.
	if manage := body(t, srv, "/classic/hotspots/1/manage/", cookie); !strings.Contains(manage, `data-faction="" data-era="ilClan"`) ||
		!strings.Contains(manage, `data-swap-availability="Only variants fielded in the ilClan era"`) || !strings.Contains(manage, `<option selected>Custom</option>`) {
		t.Error("the Manage page of a Custom command")
	}

	// A recruit costs 150 SP and begins with no SP to allocate.
	if code := post(t, srv, "/api/pilots", url.Values{"campaign": {"hotspots"}, "name": {"Kirby"}, "gunnery": {"10"}}, cookie, srv.URL).StatusCode; code != http.StatusBadRequest {
		t.Errorf("a recruit with SP to allocate: %d", code)
	}
	if code := post(t, srv, "/api/pilots", url.Values{"campaign": {"hotspots"}, "name": {"Kirby"}}, cookie, srv.URL).StatusCode; code != http.StatusNoContent && code != http.StatusOK {
		t.Fatalf("recruit: %d", code)
	}
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); run.Warchest != startWarchest("BMKoshi_E")-150 {
		t.Errorf("the recruit cost: %d", run.Warchest)
	}
}

// The unit search filters a Hot Spots command's purchases by its faction (faction=) in the faction's era, or by the campaign's era alone for Custom.
func TestHotSpotsSearchFilter(t *testing.T) {
	srv, _ := newTestServer(t)
	search := func(q string) searchResult {
		res := get(t, srv, "/api/units/search?"+q, nil)
		var out searchResult
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for q, want := range map[string]searchFilter{
		"campaign=hotspots&q=Locust&faction=Draconis+Combine":       {Faction: "Draconis Combine", Era: "ilClan", Active: true},
		"campaign=hotspots&q=Locust&faction=Republic+of+the+Sphere": {Faction: "Republic of the Sphere", Era: "Late Republic", Active: true},
		"campaign=hotspots&q=Locust":                                {Era: "ilClan", Active: true},
		"campaign=hotspots&q=Locust&faction=Clan+Wolf":              {Era: "ilClan", Active: true},
		"campaign=hotspots&q=Locust&all=1":                          {Era: "ilClan"},
		"campaign=refusalwar&q=Locust&faction=Draconis+Combine":     {Faction: "Clan Wolf", Era: "Clan Invasion", Active: true},
	} {
		if got := search(q); got.Filter != want {
			t.Errorf("%s: %+v", q, got.Filter)
		}
	}
	dc, custom := search("campaign=hotspots&q=Atlas&faction=Draconis+Combine"), search("campaign=hotspots&q=Atlas")
	if dc.Total == 0 || custom.Total <= dc.Total {
		t.Errorf("Custom offers more Atlases than the Draconis Combine: %d, %d", custom.Total, dc.Total)
	}
	for _, u := range custom.Units {
		if !catalog.Available("", "ilClan")[u.Unit] {
			t.Errorf("%s is not of the ilClan era", u.Unit)
		}
	}
}

// Every faction a Hot Spots command may choose has its emblem, and the start wizard gets them.
func TestFactionIcons(t *testing.T) {
	lib := content.Library{Root: "../../campaigns"}
	c, _ := lib.Campaign("hotspots")
	for _, f := range c.Factions {
		if icon := factionIcon(f.Name); icon == staticURL("emblem.png") {
			t.Errorf("%s has no emblem", f.Name)
		}
	}
	if factionIcon("") != staticURL("emblem.png") || factionIcon("Atlantis") != staticURL("emblem.png") {
		t.Error("Custom and an unknown faction take the site's emblem")
	}
	if got := unversioned((Page{Campaign: c}).FactionsJSON()); !strings.Contains(got, `{"name":"Pirates","era":"ilClan","regions":["Hinterlands"],"icon":"/static/faction-pirates.png"}`) {
		t.Errorf("the wizard's factions: %s", got)
	}
}
