package site

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/storage"
)

// startCommand is the start wizard's form for a Hot Spots command built on the site: its Scale and region, the mechs picked, and two pilots, a
// Mercenary command (set "faction" to change it).
func startCommand(scale, region string, units ...string) url.Values {
	v := startWithUnits(units, "Aiko", "Damon")
	v.Set("campaign", "hotspots")
	v.Set("force_name", "Henshin Tigers")
	if scale != "" {
		v.Set("scale", scale)
	}
	if region != "" {
		v.Set("region", region)
	}
	v.Set("faction", "Mercenary")
	return v
}

// A Hot Spots command starts at a Scale (1 to 3) and in a region: at Scale 2 it may bring up to 6,000 BV of one to four 'Mechs and has 6,000 SP, and it
// starts with Reputation 1. The check endpoint applies the same Scale, and the start is refused at a Scale or region the campaign doesn't have.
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
	four := []string{"BMKoshi_E", "BMUller_J", "BMLocust_LCT1V", "BMLocust_LCT1V"}
	if bv(four...) > 6000 || bv(four...) <= 3000 || bv("BMMadCat_Prime", "BMUller_J") <= 3000 {
		t.Fatalf("the fixtures: %d BV, %d BV", bv(four...), bv("BMMadCat_Prime", "BMUller_J"))
	}
	check := func(scale string, units ...string) (int, startCheck) {
		q := url.Values{"campaign": {"hotspots"}, "unit": units}
		if scale != "" {
			q.Set("scale", scale)
		}
		res := get(t, srv, "/api/campaign/hangar-check?"+q.Encode(), cookie)
		var out startCheck
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	if code, out := check("2", four...); code != http.StatusOK || !out.OK || out.MaxBV != 6000 || out.MaxMechs != 4 {
		t.Errorf("four light mechs fit Scale 2: %d %+v", code, out)
	}
	if code, out := check("1", four...); code != http.StatusOK || out.OK || len(out.Problems) != 2 {
		t.Errorf("at Scale 1 they are too many and too dear: %d %+v", code, out)
	}
	if code, _ := check("4", four...); code != http.StatusBadRequest {
		t.Errorf("Scale 4 is not one of the book's: %d", code)
	}

	refused := map[string]url.Values{
		"no Scale":        startCommand("", "Hinterlands", four...),
		"Scale 4":         startCommand("4", "Hinterlands", four...),
		"no region":       startCommand("2", "", four...),
		"unknown region":  startCommand("2", "Periphery", four...),
		"too many at 1":   startCommand("1", "Hinterlands", "BMLocust_LCT1V", "BMLocust_LCT1V", "BMLocust_LCT1V"),
		"too dear at 1":   startCommand("1", "Hinterlands", "BMMadCat_Prime", "BMUller_J"),
		"too many at 2":   startCommand("2", "Hinterlands", append(four, "BMLocust_LCT1V")...),
		"no mechs at all": startCommand("2", "Hinterlands"),
		"no faction": func() url.Values {
			v := startCommand("2", "Hinterlands", four...)
			v.Del("faction")
			return v
		}(),
		"unknown faction": func() url.Values {
			v := startCommand("2", "Hinterlands", four...)
			v.Set("faction", "Clan Wolf")
			return v
		}(),
		"pilots overspend": func() url.Values {
			v := startCommand("2", "Hinterlands", four...)
			v.Set("pilot0_piloting", "100")
			return v
		}(),
	}
	for name, form := range refused {
		if got := post(t, srv, "/api/campaign/start", form, cookie, srv.URL).StatusCode; got != http.StatusBadRequest {
			t.Errorf("%s: %d", name, got)
		}
	}
	if runs, _ := store.Runs(ctx, playthroughID(seed), "hotspots"); len(runs) != 0 {
		t.Fatalf("nothing was started: %+v", runs)
	}

	form := startCommand("2", "hinterlands", four...)
	form.Set("faction", "clan jade falcon")
	res := post(t, srv, "/api/campaign/start", form, cookie, srv.URL)
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Location") != "/classic/hotspots/1/" {
		t.Fatalf("start: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	run, ok, err := store.Run(ctx, playthroughID(seed), "hotspots")
	if err != nil || !ok || run.Scale != 2 || run.Reputation != 1 || run.Location != "Hinterlands" || run.Faction != "Clan Jade Falcon" || run.Warchest != 6000 || run.ForceName != "Henshin Tigers" {
		t.Fatalf("the command: %+v %v %v", run, ok, err)
	}
	if h := runHangar(t, store, seed, "hotspots"); len(h.Units) != 4 {
		t.Errorf("its hangar: %+v", h)
	}
	hist, err := store.History(ctx, playthroughID(seed), "hotspots")
	if err != nil || len(hist) != 1 || !strings.Contains(hist[0].Text, "Started the command Henshin Tigers (Clan Jade Falcon) in the Hinterlands at Scale 2, Reputation 1") {
		t.Errorf("its history: %+v %v", hist, err)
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
	if strings.Contains(forces, "Preview Campaign") || !strings.Contains(forces, `data-max-scale="3"`) || !strings.Contains(forces, `data-regions="[&#34;Hinterlands&#34;,&#34;Draconis Reach&#34;]"`) ||
		!strings.Contains(forces, `<p class="kicker">Hot Spots</p>`) ||
		!strings.Contains(forces, "(Hinterlands: Mercenary, Lyran Commonwealth, Clan Jade Falcon, Pirates) (Draconis Reach: Mercenary, Draconis Combine, Federated Suns, Republic of the Sphere)") {
		t.Errorf("the forces page:\n%s", forces)
	}
	if rw := body(t, srv, "/classic/refusalwar/", cookie); !strings.Contains(rw, "Preview Campaign") {
		t.Error("a narrative campaign keeps its preview")
	}

	if r := post(t, srv, "/api/campaign/start", startCommand("1", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	if list := body(t, srv, "/classic/hotspots/", cookie); strings.Contains(list, "page-banner") {
		t.Error("the forces list has no region, so no banner")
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
		if !strings.Contains(p, `<img class="page-banner" src="/classic/hotspots/images/draconis-reach-banner.jpg" alt="">`) {
			t.Errorf("no Draconis Reach banner:\n%s", p)
		}
	}
	if strings.Contains(page, "<h2>Scenarios</h2>") || strings.Contains(page, `id="force-keywords"`) || !strings.Contains(page, `id="overview-standing">Scale <b>1</b> &middot; Reputation <b>1</b>`) {
		t.Errorf("the command's page:\n%s", page)
	}
	if list := body(t, srv, "/classic/hotspots/", cookie); !strings.Contains(list, "Scale 1 · Reputation 1 · 2 named pilots · 3,000 SP") {
		t.Errorf("the command's card:\n%s", list)
	}
	manage := body(t, srv, "/classic/hotspots/1/manage/", cookie)
	for _, want := range []string{`id="overview-scale"`, `id="overview-reputation"`, `id="overview-region"`, `id="standing-form"`, `<option selected>Draconis Reach</option>`,
		`<option selected>Mercenary</option>`, `<img src="/static/faction-mercenary.png"`, `data-sp="0"`, `data-faction="Mercenary" data-era="ilClan"`, `data-swap-availability="Only variants Mercenary fields in the ilClan era"`} {
		if !strings.Contains(manage, want) {
			t.Errorf("the Manage page has no %s", want)
		}
	}
	// Hot Spots has no keywords.
	for _, unwanted := range []string{`id="force-keywords"`, `id="keywords-open"`, `id="keywords-dialog"`} {
		if strings.Contains(manage, unwanted) {
			t.Errorf("the Manage page has %s", unwanted)
		}
	}

	standing := func(campaign, scale, rep, location string, faction ...string) int {
		f := "Custom"
		if len(faction) > 0 {
			f = faction[0]
		}
		return post(t, srv, "/api/campaign/standing", url.Values{"campaign": {campaign}, "scale": {scale}, "reputation": {rep}, "location": {location}, "faction": {f}}, cookie, srv.URL).StatusCode
	}
	for name, code := range map[string]int{
		"Scale 4":        standing("hotspots", "4", "1", "Hinterlands"),
		"Scale 0":        standing("hotspots", "0", "1", "Hinterlands"),
		"Reputation 101": standing("hotspots", "1", "101", "Hinterlands"),
		"no region":      standing("hotspots", "1", "1", "Periphery"),
		"no faction":     standing("hotspots", "1", "1", "Hinterlands", "Clan Wolf"),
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
	if run.Standing != (storage.Standing{Scale: 3, Reputation: -2, Location: "Hinterlands"}) {
		t.Errorf("the standing: %+v", run)
	}
	if p := body(t, srv, "/classic/hotspots/1/", cookie); !strings.Contains(p, `src="/classic/hotspots/images/hinterlands-banner.jpg"`) || strings.Contains(p, "draconis-reach-banner") {
		t.Error("the banner follows the command to the Hinterlands")
	}
	if p := body(t, srv, "/classic/hotspots/1/manage/", cookie); !strings.Contains(p, "Hot Spots: Hinterlands") || strings.Contains(p, "Hot Spots: Draconis Reach") {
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
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); run.Warchest != 3000-150 {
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
		if icon := factionIcon(f.Name); icon == "/static/emblem.png" {
			t.Errorf("%s has no emblem", f.Name)
		}
	}
	if factionIcon("") != "/static/emblem.png" || factionIcon("Atlantis") != "/static/emblem.png" {
		t.Error("Custom and an unknown faction take the site's emblem")
	}
	if got := (Page{Campaign: c}).FactionsJSON(); !strings.Contains(got, `{"name":"Pirates","era":"ilClan","regions":["Hinterlands"],"icon":"/static/faction-pirates.png"}`) {
		t.Errorf("the wizard's factions: %s", got)
	}
}
