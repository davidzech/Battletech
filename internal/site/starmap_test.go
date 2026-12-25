package site

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/starmap"
)

// The star map page opens at the latest era, or the one asked for, and points at its data by the data's hash; it asks no visitor for a seed.
func TestStarMapPage(t *testing.T) {
	srv, _ := newTestServer(t)
	body := func(path string) string {
		t.Helper()
		res := get(t, srv, path, nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", path, res.StatusCode)
		}
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	page := body("/starmap/")
	for _, want := range []string{`id="starmap-canvas"`, `data-src="/starmap/data.json?v=` + starmap.Hash + `"`, `data-era="3152"`, `<option value="3152" selected>3152 · IlClan Era</option>`, `data-quiet="1"`, `/static/delaunator.min.js`, `<main class="full">`} {
		if !strings.Contains(page, want) {
			t.Errorf("/starmap/ lacks %s", want)
		}
	}
	if page := body("/starmap/?era=3025"); !strings.Contains(page, `data-era="3025"`) || !strings.Contains(page, `<option value="3025" selected>`) {
		t.Error("?era=3025 doesn't open at 3025")
	}
	if page := body("/starmap/?era=1066"); !strings.Contains(page, `data-era="3152"`) {
		t.Error("an unknown era should open at the latest")
	}
	if home := body("/"); !strings.Contains(home, `id="starmap-card" href="/starmap/"`) || strings.Contains(home, `data-quiet`) {
		t.Error("the home page should link the star map, and still ask for a seed")
	}
}

// The data: gzipped to a browser that takes it, plain otherwise; kept for a year when asked for by its hash; 304 for a browser that has it.
func TestStarMapData(t *testing.T) {
	srv, _ := newTestServer(t)
	fetch := func(path string, header map[string]string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		for k, v := range header {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultTransport.RoundTrip(req) // no transparent decompression
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	res := fetch("/starmap/data.json?v="+starmap.Hash, map[string]string{"Accept-Encoding": "gzip, br"})
	b, _ := io.ReadAll(res.Body)
	if res.Header.Get("Content-Encoding") != "gzip" || !bytes.Equal(b, starmap.Gzip()) || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("gzip: %v, %d bytes", res.Header, len(b))
	}
	res = fetch("/starmap/data.json", nil)
	b, _ = io.ReadAll(res.Body)
	if res.Header.Get("Content-Encoding") != "" || !bytes.Equal(b, starmap.JSON()) || res.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("plain: %v", res.Header)
	}
	if res := fetch("/starmap/data.json", map[string]string{"If-None-Match": `"` + starmap.Hash + `"`}); res.StatusCode != http.StatusNotModified {
		t.Errorf("If-None-Match: %d", res.StatusCode)
	}
}

// A Hot Spots command's page links the star map at its campaign year (April 3151: the 3151 era).
func TestHotSpotsStarMapLink(t *testing.T) {
	srv, _ := newTestServer(t)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"henshintigers2026"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	b, _ := io.ReadAll(get(t, srv, "/classic/hotspots/1/", cookie).Body)
	// The inline map's system card opens the star map (data-full); its head's button is the market's.
	if !strings.Contains(string(b), `data-full="/starmap/?era=3151&amp;sys=Tybalt"`) || !strings.Contains(string(b), `id="market-open" data-market-open>View market</button>`) {
		t.Error("the command's page should link the star map at 3151, at its hiring hall, and open its market")
	}
}

// TestStarMapEmblems checks that every emblem the star map names is a kit faction's and its file is there.
func TestStarMapEmblems(t *testing.T) {
	m, err := starmap.Load()
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, f := range m.Factions {
		ids[f.ID] = true
	}
	for id, name := range starMapEmblems {
		if !ids[id] {
			t.Errorf("emblem for %s: no such faction in the kit", id)
		}
		if name == "" {
			continue
		}
		if _, err := fs.Stat(assets, "static/faction-"+name+".png"); err != nil {
			t.Errorf("emblem for %s: %v", id, err)
		}
	}
	if got := unversioned((&starMapPage{}).Emblems()); !strings.Contains(got, `"CJF":"/static/faction-clan-jade-falcon.png"`) || strings.Contains(got, `"3SL"`) {
		t.Errorf("Emblems: %s", got)
	}
}

// A Hot Spots command starts at one of its region's hiring halls, and may play with the optional Tracking Jumps rule: its page says where it is and opens
// the star map there; Advanced Management moves it to any system on the map, and turns the rule on or off.
func TestHotSpotsStartSystem(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := t.Context()
	seed := "henshintigers2026"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	start := startCommand("standard", "Hinterlands", "BMKoshi_E")
	for _, sys := range []string{"", "Tybalt", "Atlantis"} { // none, another region's hall, not a system
		start.Set("system", sys)
		if r := post(t, srv, "/api/campaign/start", start, cookie, srv.URL); r.StatusCode != http.StatusBadRequest {
			t.Errorf("starting at %q: %d", sys, r.StatusCode)
		}
	}
	start.Set("system", "matahari")
	start.Set("jumps", "1")
	if r := post(t, srv, "/api/campaign/start", start, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots")
	if !run.TrackingJumps || run.System != "Matahari" {
		t.Fatalf("the command as started: %+v", run)
	}
	if hist, _ := store.History(ctx, playthroughID(seed), "hotspots"); !strings.Contains(hist[0].Text, "at Kandersteg (Matahari) in the Hinterlands") || !strings.HasSuffix(hist[0].Text, "It tracks jumps.") {
		t.Errorf("the start's line: %q", hist[0].Text)
	}
	page := body(t, srv, "/classic/hotspots/1/", cookie)
	// The map's heading says where it is, not the overview's standing too.
	if strings.Contains(page, `id="overview-system"`) || !strings.Contains(page, `data-full="/starmap/?era=3151&amp;sys=Matahari"`) {
		t.Error("the command's page says where it is once, and opens the star map there")
	}
	// Between the force and the contract, a star map centred on it.
	if !strings.Contains(page, `<h2 id="starmap-inline-title">Location: Kandersteg (Matahari)</h2>`) || !strings.Contains(page, `<p class="starmap-date" id="starmap-date"><span>Date</span> <b>April 3151</b></p>`) || !strings.Contains(page, `data-inline="1"`) || !strings.Contains(page, `data-here="Matahari" data-force="Henshin Tigers"`) ||
		strings.Index(page, `id="force-overview"`) > strings.Index(page, `starmap-inline`) || strings.Index(page, `starmap-inline`) > strings.Index(page, `id="hotspots-contract"`) {
		t.Error("the command's page shows the star map at it, between its force and its contract")
	}
	if m := body(t, srv, "/classic/hotspots/1/manage/", cookie); !strings.Contains(m, `id="overview-system"`) || !strings.Contains(m, `id="jumps-input" name="jumps" value="1" checked`) {
		t.Error("Manage shows the system and the rule")
	}
	standing := url.Values{"campaign": {"hotspots"}, "scale": {"1"}, "reputation": {"1"}, "location": {"Hinterlands"}, "faction": {"Mercenary"}, "jumps": {"1"}, "system": {"Atlantis"}}
	if code := post(t, srv, "/api/campaign/standing", standing, cookie, srv.URL).StatusCode; code != http.StatusBadRequest {
		t.Errorf("moving to a system not on the map: %d", code)
	}
	standing.Set("system", " galatea ")
	if code := post(t, srv, "/api/campaign/standing", standing, cookie, srv.URL).StatusCode; code != http.StatusNoContent {
		t.Fatal(code)
	}
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); run.System != "Galatea" {
		t.Errorf("moved: %+v", run)
	}
	if hist, _ := store.History(ctx, playthroughID(seed), "hotspots"); hist[len(hist)-1].Text != "Set the system to Galatea (Advanced Management)." {
		t.Errorf("the line logged: %q", hist[len(hist)-1].Text)
	}
	standing.Del("jumps")
	if code := post(t, srv, "/api/campaign/standing", standing, cookie, srv.URL).StatusCode; code != http.StatusNoContent {
		t.Fatal(code)
	}
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); run.TrackingJumps || run.System != "Galatea" {
		t.Errorf("the rule off, the system kept: %+v", run)
	}
	if hist, _ := store.History(ctx, playthroughID(seed), "hotspots"); hist[len(hist)-1].Text != "Set Tracking Jumps off (Advanced Management)." {
		t.Errorf("the line logged: %q", hist[len(hist)-1].Text)
	}
	// No system named: the command goes to its region's first hiring hall.
	standing.Set("system", "")
	if code := post(t, srv, "/api/campaign/standing", standing, cookie, srv.URL).StatusCode; code != http.StatusNoContent {
		t.Fatal(code)
	}
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); run.System != "Matahari" {
		t.Errorf("no system: at %q", run.System)
	}
	// A command from before systems, when the site starts: placed at its region's first hiring hall, with no note.
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET star_system = ''`); err != nil {
		t.Fatal(err)
	}
	NewHandler(plainScenario001Root(t), store)
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); run.System != "Matahari" {
		t.Errorf("placed at %q", run.System)
	}
}
