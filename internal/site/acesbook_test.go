package site

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// A Scouring Sands force follows the book's path: its page is the overview (the force, then the sorties: the three openings open, the rest locked), /manage/
// is its pilots and roster (without Launch: sorties are launched from their pages), and each sortie has a page (its PV at the force's %, its objectives,
// where it leads, and Launch sortie with the sortie fixed). A Custom force keeps its one page, with no sortie pages.
func TestAcesBookPages(t *testing.T) {
	srv, _ := newTestServer(t)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acesbook2026"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	units := []string{"BMMadCat_Prime"}
	for i := 0; i < 7; i++ {
		units = append(units, "SVSaviorRepairVehicle")
	}
	create := func(campaign string) string {
		t.Helper()
		code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Desert Rats", "campaign": campaign, "pvLevel": "veteran", "spLevel": "standard",
			"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
			"units":  units}, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("create %s: %d %s", campaign, code, text)
		}
		var created struct{ URL string }
		_ = json.Unmarshal([]byte(text), &created)
		return created.URL
	}
	force := create("scouring_sands")
	page := body(t, srv, force, cookie)
	for _, want := range []string{`id="force-overview"`, "<h1 class=\"bt-title\">Scouring Sands</h1>", "On Apolakkia, against the Eighteenth Falcon Regulars", "8 units", "89 PV", `href="` + force + `manage/"`,
		`<a class="card available" href="` + force + `001/">`, `<a class="card available" href="` + force + `003/">`, `<a class="card locked" href="` + force + `004/">`, "Show all Sorties"} {
		if !strings.Contains(page, want) {
			t.Errorf("the overview is missing %q", want)
		}
	}
	// A sortie page: 004 at 90% of 240 PV and its objectives. What it grants, its pilot SP cap and where it leads belong to completing it, so a sortie not
	// completed doesn't show them.
	page = body(t, srv, force+"004/", cookie)
	for _, want := range []string{"Tunnel Raid", "216 PV", "Recover Supplies", "900 SP"} {
		if !strings.Contains(page, want) {
			t.Errorf("sortie 004's page is missing %q", want)
		}
	}
	for _, not := range []string{"Pilot SP cap", "Completing it grants", "Hidden Raid", `id="next-missions"`, "Supply Lines"} {
		if strings.Contains(page, not) {
			t.Errorf("sortie 004's page, not completed, shows %q", not)
		}
	}
	if strings.Contains(page, `id="sortie-launch"`) {
		t.Error("a locked sortie can't be launched")
	}
	page = body(t, srv, force+"001/", cookie)
	if !strings.Contains(page, `id="sortie-launch"`) || !strings.Contains(page, `data-sortie-name="Meeting the Locals"`) || !strings.Contains(page, `data-sortie-pv="180"`) || !strings.Contains(page, `data-sortie-number="001"`) {
		t.Error("an open sortie launches itself")
	}
	if page := body(t, srv, force+"manage/", cookie); !strings.Contains(page, `id="aces-force"`) || !strings.Contains(page, `&#34;book&#34;:&#34;scouring_sands&#34;`) {
		t.Error("the Manage page is the force's own page, which knows it follows a book")
	}
	for _, path := range []string{force + "099/", force + "nope/"} {
		if res := get(t, srv, path, cookie); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	// Completed (logged as sortie 4), 004 shows where it leads, grouped by the branches' keyword conditions: 008 always open, 007 locked without Recovered.
	id := strings.Split(strings.TrimSuffix(force, "/"), "/")[3]
	if code, text := postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": id, "playedOn": "2026-11-30", "number": 4, "name": "Tunnel Raid", "win": true, "primary": 900}, cookie, srv.URL); code != http.StatusOK {
		t.Fatalf("log sortie 4: %d %s", code, text)
	}
	page = body(t, srv, force+"004/", cookie)
	always, locked := strings.Index(page, `<span class="branch-tag always">Always open</span>`), strings.Index(page, `<span class="branch-tag locked">Locked: needs Recovered</span>`)
	if !strings.Contains(page, `id="next-missions"`) || always < 0 || locked < always || !strings.Contains(page, "Attack the reconnaissance post") {
		t.Errorf("a completed 004 leads on, the open branch first: always %d, locked %d", always, locked)
	}
	if page := body(t, srv, force+"010/", cookie); strings.Contains(page, "Outcome:") || strings.Contains(page, "Duel") {
		t.Error("010's outcomes aren't listed as objectives")
	}
	// A Custom force: its one page, and no sortie pages or Manage page.
	custom := create("custom")
	if !strings.HasPrefix(custom, "/aces/custom/") {
		t.Fatalf("a Custom force's URL: %q", custom)
	}
	if page := body(t, srv, custom, cookie); !strings.Contains(page, `id="aces-force"`) || strings.Contains(page, `id="force-overview"`) {
		t.Error("a Custom force's page is its own page")
	}
	for _, path := range []string{custom + "01/", custom + "manage/"} {
		if res := get(t, srv, path, cookie); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	// The home page lists Custom as the third Aces campaign.
	if home := body(t, srv, "/", cookie); !strings.Contains(home, `href="/aces/custom/"`) {
		t.Error("the home page offers Custom")
	}
}
