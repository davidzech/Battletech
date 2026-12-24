package site

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/storage"
)

// postJSON posts body as JSON from the given origin ("" for none) and returns the status and the reply's text.
func postJSON(t *testing.T, srv *httptest.Server, path string, body any, cookie *http.Cookie, origin string) (int, string) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", srv.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(text)
}

// acesAccount is a named account on a fresh server.
func acesAccount(t *testing.T, seed string) (*httptest.Server, *http.Cookie) {
	t.Helper()
	srv, _ := newTestServer(t)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	return srv, cookie
}

func mustUnit(t *testing.T, name string) catalog.Unit {
	t.Helper()
	u, ok := catalog.ByName(name)
	if !ok {
		t.Fatalf("%s is not in the catalog", name)
	}
	return u
}

func TestAcesForce(t *testing.T) {
	srv, cookie := acesAccount(t, "acesforce2026xxx")
	wolf, lynx, savior := mustUnit(t, "BMMadCat_Prime"), mustUnit(t, "BMKoshi_A"), mustUnit(t, "SVSaviorRepairVehicle")
	// Each starting pilot has 150 SP, all allocated: Steve's on Skill, Mario's buying 2 Edge tokens and an Edge ability.
	steveCard := map[string]any{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}
	marioCard := map[string]any{"callsign": "Mario", "type": "BM", "sp": map[string]int{"edge_tokens": 90, "edge_abilities": 60}, "abilities": []string{"nimble"}}
	newForce := map[string]any{"name": "Sand Foxes", "campaign": "custom", "pvLevel": "standard", "spLevel": "veteran",
		"pilots": []map[string]any{steveCard, marioCard}, "units": []string{wolf.Name, lynx.Name, savior.Name, savior.Name, savior.Name, savior.Name, savior.Name, savior.Name}}

	// Guards: another site's page, and an account without a name, can't make a force.
	if code, _ := postJSON(t, srv, "/api/aces/force", newForce, cookie, "https://evil.example"); code != http.StatusForbidden {
		t.Errorf("cross-origin: %d", code)
	}
	other := post(t, srv, "/api/seed", url.Values{"seed": {"unnamedseed1xxxx"}}, nil, "").Cookies()[0]
	if code, _ := postJSON(t, srv, "/api/aces/force", newForce, other, srv.URL); code != http.StatusBadRequest {
		t.Errorf("unnamed account: %d", code)
	}
	pepper := func(sp map[string]int) map[string]any {
		return map[string]any{"callsign": "Pepper", "type": "BM", "sp": sp}
	}
	// Refused: starting units over the PV limit (Elite: 80% of 400), an unknown campaign, a missing modifier, a duplicate callsign, a bad type, too few
	// pilots, starting SP not all allocated, an Edge ability paid for but not chosen, and an aerospace fighter.
	for name, change := range map[string]func(m map[string]any){
		"over the PV limit": func(m map[string]any) {
			m["pvLevel"] = "elite"
			m["units"] = []string{wolf.Name, wolf.Name, wolf.Name, wolf.Name, wolf.Name, wolf.Name}
		},
		"unknown campaign": func(m map[string]any) { m["campaign"] = "nope" },
		"no SP Earned %":   func(m map[string]any) { m["spLevel"] = "" },
		"duplicate callsign": func(m map[string]any) {
			m["pilots"] = []map[string]any{steveCard, {"callsign": "steve", "type": "CV", "sp": map[string]int{"skill": 150}}}
		},
		"bad type": func(m map[string]any) {
			m["pilots"] = []map[string]any{steveCard, {"callsign": "Pepper", "type": "XX", "sp": map[string]int{"skill": 150}}}
		},
		"one pilot": func(m map[string]any) { m["pilots"] = []map[string]any{steveCard} },
		"unallocated SP": func(m map[string]any) {
			m["pilots"] = []map[string]any{steveCard, pepper(map[string]int{"skill": 100})}
		},
		"ability not chosen": func(m map[string]any) {
			m["pilots"] = []map[string]any{steveCard, pepper(map[string]int{"edge_abilities": 150})}
		},
		"aerospace":          func(m map[string]any) { m["units"] = []string{"AFShilone_SL17"} },
		"fewer than 8 units": func(m map[string]any) { m["units"] = []string{wolf.Name, lynx.Name, savior.Name} },
	} {
		m := map[string]any{}
		for k, v := range newForce {
			m[k] = v
		}
		change(m)
		if code, text := postJSON(t, srv, "/api/aces/force", m, cookie, srv.URL); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, text)
		}
	}

	code, text := postJSON(t, srv, "/api/aces/force", newForce, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, text)
	}
	var created struct{ ID, URL string }
	_ = json.Unmarshal([]byte(text), &created)
	if created.URL != "/aces/custom/"+created.ID+"/" {
		t.Fatalf("url: %q", created.URL)
	}
	// The force page is its account's alone; the list shows it.
	if page := body(t, srv, created.URL, cookie); !strings.Contains(page, "aces-force") || !strings.Contains(page, "Sand Foxes") {
		t.Error("the force page")
	}
	if res := get(t, srv, created.URL, other); res.StatusCode != http.StatusNotFound {
		t.Errorf("another account sees the force: %d", res.StatusCode)
	}
	if list := body(t, srv, "/aces/custom/", cookie); !strings.Contains(list, created.URL) || !strings.Contains(list, `data-campaign="custom"`) {
		t.Error("the campaign's forces list, whose New force starts Scouring Sands forces")
	}
	// Another campaign's list doesn't show it; the force isn't found under it; the old URL moves to the new one; /aces/ is the home page's now.
	if list := body(t, srv, "/aces/snowblind/", cookie); strings.Contains(list, created.URL) {
		t.Error("Snowblind's list shows a Scouring Sands force")
	}
	if res := get(t, srv, "/aces/snowblind/"+created.ID+"/", cookie); res.StatusCode != http.StatusNotFound {
		t.Errorf("the force under another campaign: %d", res.StatusCode)
	}
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", srv.URL+"/aces/forces/"+created.ID+"/", nil)
	req.AddCookie(cookie)
	if res, err := noFollow.Do(req); err != nil || res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != created.URL {
		t.Errorf("the old force URL: %v %v", res, err)
	}
	if res, err := noFollow.Get(srv.URL + "/aces/"); err != nil || res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "/" {
		t.Errorf("/aces/: %v %v", res, err)
	}

	force := func(code int, text string) acesForceView {
		t.Helper()
		if code != http.StatusOK {
			t.Fatalf("%d %s", code, text)
		}
		var v acesForceView
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	f := force(postJSON(t, srv, "/api/aces/force/settings", map[string]any{"force": created.ID, "name": "Sand Foxes", "pvLevel": "standard", "spLevel": "standard"}, cookie, srv.URL))
	start := 400 + (400-wolf.PV-lynx.PV-6*savior.PV)*aces.SPPerPV // the unspent starting PV is SP
	if f.Warchest != start || f.TotalPV != wolf.PV+lynx.PV+6*savior.PV || len(f.Units) != 8 || len(f.Pilots) != 2 || f.PVLevel.ID != "standard" || f.SPLevel.ID != "standard" {
		t.Fatalf("the new force: %+v", f)
	}
	if p := f.Pilots[1]; p.Earned != 150 || p.EdgeTokens != 2 || p.EdgeAbilities != 1 || len(p.Learned) != 1 || p.Learned[0].Name != "Nimble" || f.Pilots[0].Skill != 4 {
		t.Fatalf("starting pilots: %+v", f.Pilots)
	}
	steve, mario := f.Pilots[0].ID, f.Pilots[1].ID
	unitID := func(name string) string {
		for _, u := range f.Units {
			if u.Unit == name && !u.Lost {
				return u.ID
			}
		}
		t.Fatalf("no %s in the roster", name)
		return ""
	}

	// Buying costs PV x40; more than the warchest holds is refused.
	if code, _ := postJSON(t, srv, "/api/aces/units/buy", map[string]any{"force": created.ID, "units": slices.Repeat([]string{"BMAtlas_AS7D"}, 10)}, cookie, srv.URL); code != http.StatusConflict {
		t.Errorf("ten Atlases on %d SP: %d", start, code)
	}
	f = force(postJSON(t, srv, "/api/aces/units/buy", map[string]any{"force": created.ID, "units": []string{savior.Name}}, cookie, srv.URL))
	if f.Warchest != start-savior.PV*40 || f.OpeningPurchases != savior.PV*40 {
		t.Fatalf("after buying a Savior: %+v", f)
	}

	// Reconfiguring the Timber Wolf to a cheaper variant costs its size x5.
	var cheaper catalog.Unit
	for _, v := range aces.OmniVariants(wolf) {
		if v.PV <= wolf.PV {
			cheaper = v
			break
		}
	}
	before := f.Warchest
	f = force(postJSON(t, srv, "/api/aces/units/reconfigure", map[string]any{"force": created.ID, "unit": unitID(wolf.Name), "to": cheaper.Name}, cookie, srv.URL))
	if f.Warchest != before-wolf.ASSize*5 {
		t.Fatalf("reconfigure: %d → %d", before, f.Warchest)
	}

	// Selling pays half the purchase price, PV x20, into the warchest (a negative purchase), whatever the unit's condition; the unit leaves the roster.
	before, units := f.Warchest, len(f.Units)
	f = force(postJSON(t, srv, "/api/aces/units/sell", map[string]any{"force": created.ID, "unit": unitID(savior.Name)}, cookie, srv.URL))
	if f.Warchest != before+savior.PV*20 || len(f.Units) != units-1 {
		t.Fatalf("after selling a Savior: warchest %d → %d, %d units → %d", before, f.Warchest, units, len(f.Units))
	}
	if code, _ := postJSON(t, srv, "/api/aces/units/sell", map[string]any{"force": created.ID, "unit": "nope"}, cookie, srv.URL); code != http.StatusBadRequest {
		t.Errorf("selling a unit not on the roster: %d", code)
	}

	// The sortie log: the repairs are worked out from the units' damage (the Mist Lynx's size in full; the Savior, truly destroyed, is gone and not repaired),
	// the MVP gets +20 from nowhere (not out of the warchest).
	sortie := map[string]any{"force": created.ID, "playedOn": "2025-12-22", "number": 1, "name": "Meeting the Locals", "win": true, "keywords": "Early Warning",
		"primary": 900, "other": 450, "rearm": 2,
		"damage": map[string]string{unitID(lynx.Name): "armor", unitID(savior.Name): "destroyed"}, "lost": []string{unitID(savior.Name)},
		"awards": []map[string]any{{"pilot": steve, "sp": 100, "played": true, "mvp": true}, {"pilot": mario, "sp": 50, "played": false, "wounded": true}}}
	bad := map[string]any{}
	for k, v := range sortie {
		bad[k] = v
	}
	bad["lost"] = []string{unitID(lynx.Name)}
	if code, text := postJSON(t, srv, "/api/aces/sorties", bad, cookie, srv.URL); code != http.StatusBadRequest {
		t.Errorf("an armor-damaged unit truly destroyed: %d %s", code, text)
	}
	before = f.Warchest
	f = force(postJSON(t, srv, "/api/aces/sorties", sortie, cookie, srv.URL))
	s := f.Sorties[0]
	wantRepairs := lynx.ASSize * 20
	if s.Repairs != wantRepairs || s.Income != 1350 || s.Expenses != 40+wantRepairs || s.PilotsSP != 150 {
		t.Fatalf("the sortie: %+v (repairs want %d)", s, wantRepairs)
	}
	if f.Warchest != before+s.Earnings-150 || s.Balance != f.Warchest {
		t.Fatalf("warchest: %d, balance %d", f.Warchest, s.Balance)
	}
	if f.Pilots[0].Earned != 150+120 || f.Pilots[0].MVPs != 1 || !f.Pilots[1].Wounded {
		t.Fatalf("pilots: %+v", f.Pilots)
	}
	lostSeen := false
	for _, u := range f.Units {
		lostSeen = lostSeen || (u.Unit == savior.Name && u.Lost)
	}
	if !lostSeen {
		t.Fatal("the truly destroyed Savior is on the Memorial")
	}
	// A wounded pilot may not take part in the next sortie.
	sortie["awards"] = []map[string]any{{"pilot": mario, "sp": 10, "played": true}}
	sortie["damage"], sortie["lost"] = map[string]string{}, []string{}
	if code, text := postJSON(t, srv, "/api/aces/sorties", sortie, cookie, srv.URL); code != http.StatusBadRequest || !strings.Contains(text, "wounded") {
		t.Errorf("a wounded pilot played: %d %s", code, text)
	}

	// Allocating SP: no more than earned, and Edge abilities only as many as earned.
	save := map[string]any{"force": created.ID, "pilot": steve, "callsign": "Steve", "total": 270, "sp": map[string]int{"skill": 210, "edge_tokens": 60}, "mvps": 1, "sorties": 1}
	f = force(postJSON(t, srv, "/api/aces/pilots/save", save, cookie, srv.URL))
	if f.Pilots[0].EdgeTokens != 2 || f.Pilots[0].Unallocated != 0 {
		t.Fatalf("allocated: %+v", f.Pilots[0])
	}
	save["sp"] = map[string]int{"skill": 400}
	if code, _ := postJSON(t, srv, "/api/aces/pilots/save", save, cookie, srv.URL); code != http.StatusBadRequest {
		t.Errorf("allocated more than earned: %d", code)
	}
	save["sp"], save["abilities"] = map[string]int{}, []string{"assassin"}
	if code, _ := postJSON(t, srv, "/api/aces/pilots/save", save, cookie, srv.URL); code != http.StatusBadRequest {
		t.Errorf("an Edge ability not earned: %d", code)
	}

	// Undo takes the sortie back: SP, MVP, the wound, the Memorial and the warchest.
	f = force(postJSON(t, srv, "/api/aces/sorties/undo", map[string]any{"force": created.ID}, cookie, srv.URL))
	if len(f.Sorties) != 0 || f.Warchest != before || f.Pilots[0].Earned != 150 || f.Pilots[1].Wounded {
		t.Fatalf("after undo: %+v", f)
	}

	// Another account can't touch it; its owner can delete it.
	if code, _ := postJSON(t, srv, "/api/aces/force/delete", map[string]any{"force": created.ID}, other, srv.URL); code == http.StatusNoContent {
		t.Error("another account deleted the force")
	}
	if code, _ := postJSON(t, srv, "/api/aces/force/delete", map[string]any{"force": created.ID}, cookie, srv.URL); code != http.StatusNoContent {
		t.Errorf("delete: %d", code)
	}
}

// The unit search's ground mode (the Aces purchase) finds vehicles and battle armor with their PV, and never aerospace units.
func TestAcesUnitSearch(t *testing.T) {
	srv, _ := newTestServer(t)
	var res searchResult
	if err := json.Unmarshal([]byte(body(t, srv, "/api/units/search?ground=1&q=savior+repair", nil)), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Units) == 0 || res.Units[0].Unit != "SVSaviorRepairVehicle" || res.Units[0].PV == 0 || !res.Units[0].PVOnly || !res.Units[0].ENE {
		t.Fatalf("ground search: %+v", res.Units)
	}
	if err := json.Unmarshal([]byte(body(t, srv, "/api/units/search?q=savior+repair", nil)), &res); err != nil || len(res.Units) != 0 {
		t.Errorf("the Classic search stays mechs only: %+v", res.Units)
	}
}

// A force's card on its campaign's page says where it stands: the sortie in progress, else the sorties its path offers next (numbers only when there are more
// than two), else the last logged sortie (a free-form force).
func TestAcesForceStatus(t *testing.T) {
	won := func(n int, name string) storage.AcesSortie {
		return storage.AcesSortie{Number: n, Name: name, Win: true}
	}
	for _, c := range []struct {
		name string
		f    storage.AcesForce
		want string
		live bool
	}{
		{"new book force", storage.AcesForce{Book: "scouring_sands"}, "Next: 01, 02 or 03", false},
		{"after 01", storage.AcesForce{Book: "scouring_sands", Sorties: []storage.AcesSortie{won(1, "Meeting the Locals")}}, "Next: 04 Tunnel Raid or 05 Not One Step More", false},
		{"in progress", storage.AcesForce{Book: "scouring_sands", Operation: &storage.AcesOperation{Number: 2, Name: "Putting Down Roots"}}, "Sortie 02: Putting Down Roots", true},
		{"free-form", storage.AcesForce{Sorties: []storage.AcesSortie{won(3, "Coming in Hot")}}, "Last: Sortie 03: Coming in Hot", false},
		{"free-form, new", storage.AcesForce{}, "", false},
	} {
		if got, live := acesForceStatus(c.f); got != c.want || live != c.live {
			t.Errorf("%s: %q (live %v), want %q (live %v)", c.name, got, live, c.want, c.live)
		}
	}
}

// An imported force. External (from paper log sheets): its pilots bring any SP, all allocated (each column up to its ladder's top), its units are any, any
// number of them, and its warchest is what it held, raised to the campaign's starting one if lower. Digital: another of the account's forces, from another
// campaign whose path is complete, its living pilots and units carried over.
func TestAcesImportForce(t *testing.T) {
	srv, _ := newTestServer(t)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acesimport2026xx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	var units []string
	for i := 0; i < 8; i++ {
		units = append(units, "BMMadCat_Prime") // 8 Timber Wolves, 432 PV: over a new force's 400
	}
	req := func(warchest int, sp map[string]int, abilities []string) map[string]any {
		return map[string]any{"name": "Wolf's Dragoons", "campaign": "scouring_sands", "pvLevel": "standard", "spLevel": "standard", "import": "external", "warchest": warchest,
			"pilots": []map[string]any{{"callsign": "Natasha", "type": "BM", "sp": sp, "abilities": abilities, "mvps": 3}, {"callsign": "Jaime", "type": "CV", "sp": map[string]int{"skill": 400}}},
			"units":  units}
	}
	force := func(id string) acesForceView {
		t.Helper()
		_, text := postJSON(t, srv, "/api/aces/force/settings", map[string]any{"force": id, "name": "Renamed", "pvLevel": "standard", "spLevel": "standard"}, cookie, srv.URL)
		var f acesForceView
		if err := json.Unmarshal([]byte(text), &f); err != nil {
			t.Fatalf("the force: %v %s", err, text)
		}
		return f
	}
	create := func(body map[string]any) (string, acesForceView) {
		t.Helper()
		code, text := postJSON(t, srv, "/api/aces/force", body, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("create: %d %s", code, text)
		}
		var created struct{ ID, URL string }
		_ = json.Unmarshal([]byte(text), &created)
		return created.ID, force(created.ID)
	}
	if code, text := postJSON(t, srv, "/api/aces/force", req(1200, map[string]int{"skill": 4000}, nil), cookie, srv.URL); code != http.StatusBadRequest {
		t.Errorf("Skill SP past its ladder's top: %d %s", code, text)
	}
	if code, text := postJSON(t, srv, "/api/aces/force", req(1200, map[string]int{"skill": 900, "edge_abilities": 180}, []string{"assassin"}), cookie, srv.URL); code != http.StatusBadRequest || !strings.Contains(text, "Edge abilities") {
		t.Errorf("one ability where 180 SP buys two: %d %s", code, text)
	}
	// A warchest under the campaign's is raised to it.
	if _, f := create(req(300, map[string]int{"skill": 900}, nil)); f.Warchest != 400 {
		t.Errorf("a 300 SP warchest imported: %d, want 400", f.Warchest)
	}
	id, f := create(req(1200, map[string]int{"skill": 900, "edge_tokens": 60}, nil))
	if f.Warchest != 1200 || len(f.Units) != 8 || f.Pilots[0].Earned != 960 || f.Pilots[0].Unallocated != 0 || f.Pilots[0].MVPs != 3 || f.Pilots[1].Earned != 400 {
		t.Errorf("the imported force: warchest %d, %d units, pilots %+v", f.Warchest, len(f.Units), f.Pilots)
	}
	if h := f.History[len(f.History)-1].Text; !strings.Contains(h, "Imported Wolf's Dragoons") || !strings.Contains(h, "warchest 1,200 SP") {
		t.Errorf("the history says the force was imported: %s", h)
	}
	// Any number of units: one will do.
	few := req(500, map[string]int{"skill": 900}, nil)
	few["units"] = []string{"BMMadCat_Prime"}
	if _, f := create(few); len(f.Units) != 1 {
		t.Errorf("an import with one unit: %d units", len(f.Units))
	}
	// Not imported, the eight Timber Wolves are over the starting PV.
	plain := req(0, nil, nil)
	plain["import"] = ""
	plain["pilots"] = []map[string]any{{"callsign": "Natasha", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Jaime", "type": "CV", "sp": map[string]int{"skill": 150}}}
	if code, text := postJSON(t, srv, "/api/aces/force", plain, cookie, srv.URL); code != http.StatusBadRequest || !strings.Contains(text, "PV") {
		t.Errorf("a new force over the starting PV: %d %s", code, text)
	}

	// Digital: into another campaign, the external force can't be imported while its own path isn't complete (Snowblind's is free-form: never complete);
	// into Custom, any force can.
	digital := map[string]any{"name": "Snow Wolves", "campaign": "snowblind", "pvLevel": "standard", "spLevel": "standard", "import": "digital", "from": id}
	if code, text := postJSON(t, srv, "/api/aces/force", digital, cookie, srv.URL); code != http.StatusBadRequest || !strings.Contains(text, "complete") {
		t.Errorf("a force whose campaign isn't complete: %d %s", code, text)
	}
	if page := body(t, srv, "/aces/snowblind/", cookie); strings.Contains(page, `data-imports="[{`) {
		t.Error("an incomplete force isn't offered on Snowblind's page")
	}
	anyForce := map[string]any{}
	for k, v := range digital {
		anyForce[k] = v
	}
	anyForce["campaign"] = "custom"
	customID, custom := create(anyForce)
	if len(custom.Pilots) != 2 {
		t.Errorf("into Custom, a force mid-campaign: %+v", custom.Pilots)
	}
	anyForce["from"] = customID // and from Custom into Custom
	anyForce["name"] = "Snow Wolves II"
	if _, again := create(anyForce); len(again.Units) != len(custom.Units) {
		t.Errorf("Custom into Custom: %d units, want %d", len(again.Units), len(custom.Units))
	}
	// Played to the end of Scouring Sands' path, logged by hand (each sortie the first the path offers), it is offered on another campaign's page, and imports.
	b, _ := aces.BookFor("scouring_sands")
	for n := 0; ; n++ {
		f := force(id)
		completed, held := map[string]bool{}, aces.Held{}
		for _, so := range f.Sorties {
			completed[fmt.Sprintf("%02d", so.Number)] = true
		}
		for k := range completed {
			if s, ok := b.Sortie(k); ok {
				for _, g := range s.Grants {
					held.Add(g)
				}
			}
		}
		next := ""
		for _, s := range b.Sorties {
			if b.Available(completed, held)[s.ID] && !completed[s.ID] {
				next = s.ID
				break
			}
		}
		if next == "" {
			break
		}
		if n > 30 {
			t.Fatal("the path never ends")
		}
		var num int
		fmt.Sscanf(next, "%d", &num)
		if code, text := postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": id, "playedOn": "2026-12-01", "number": num, "name": "Sortie", "win": true, "primary": 100}, cookie, srv.URL); code != http.StatusOK {
			t.Fatalf("log %s: %d %s", next, code, text)
		}
	}
	if page := body(t, srv, "/aces/snowblind/", cookie); !strings.Contains(page, "Renamed") {
		t.Error("the complete force is offered on another campaign's page")
	}
	if page := body(t, srv, "/aces/scouring_sands/", cookie); strings.Contains(page, `data-imports="[{`) {
		t.Error("a campaign's own forces aren't offered for import into it")
	} else if !strings.Contains(page, `<span class="aces-card-status complete">Campaign complete</span>`) {
		t.Error("the complete force's card says so, in green")
	}
	same := map[string]any{}
	for k, v := range digital {
		same[k] = v
	}
	same["campaign"] = "scouring_sands"
	if code, text := postJSON(t, srv, "/api/aces/force", same, cookie, srv.URL); code != http.StatusBadRequest || !strings.Contains(text, "another campaign") {
		t.Errorf("an import into its own campaign: %d %s", code, text)
	}
	src := force(id)
	_, got := create(digital)
	if h := got.History[len(got.History)-1].Text; !strings.Contains(h, "Imported "+src.Name+" for Snowblind") {
		t.Errorf("a digital import keeps its force's name: %s", h)
	}
	if got.Warchest != max(400, src.Warchest) || len(got.Units) != len(src.Units) || len(got.Pilots) != 2 || got.Pilots[0].Name != "Natasha" || got.Pilots[0].Earned != src.Pilots[0].Earned ||
		got.Pilots[0].MVPs != src.Pilots[0].MVPs || got.Pilots[0].Sorties != src.Pilots[0].Sorties {
		t.Errorf("the digital import: warchest %d (from %d), %d units, pilots %+v", got.Warchest, src.Warchest, len(got.Units), got.Pilots)
	}
}

// A force in debt plays on: it still starts a sortie and sells its units, and buys nothing. (Found by the simulator, acessim_test.go: comparing a cost of 0,
// or a sale, with a warchest below 0 refused both.)
func TestAcesForceInDebt(t *testing.T) {
	srv, cookie := acesAccount(t, "acesindebt2026xx")
	units := []string{"BMMadCat_Prime"}
	for range 7 {
		units = append(units, "SVSaviorRepairVehicle")
	}
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Sand Foxes", "campaign": "custom", "pvLevel": "veteran", "spLevel": "standard", "units": units,
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}}}, cookie, srv.URL)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(text), &created); err != nil || created.ID == "" {
		t.Fatalf("create: %d %s", code, text)
	}
	held := acesForceFrom(t, srv, cookie, created.ID).Warchest
	if code, text := postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": created.ID, "playedOn": "2026-12-24", "number": 1, "name": "A bad day", "win": true, "waypoints": held + 5000},
		cookie, srv.URL); code != http.StatusOK {
		t.Fatalf("log: %d %s", code, text)
	}
	f := acesForceFrom(t, srv, cookie, created.ID)
	if f.Warchest != -5000 {
		t.Fatalf("the warchest holds %d", f.Warchest)
	}
	if code, _ := postJSON(t, srv, "/api/aces/units/buy", map[string]any{"force": created.ID, "units": []string{"BMOstscout_OTT9S"}}, cookie, srv.URL); code != http.StatusConflict {
		t.Errorf("bought in debt: %d", code)
	}
	sold := f.Units[len(f.Units)-1]
	if code, text := postJSON(t, srv, "/api/aces/units/sell", map[string]any{"force": created.ID, "unit": sold.ID}, cookie, srv.URL); code != http.StatusOK {
		t.Errorf("sell in debt: %d %s", code, text)
	}
	if now := acesForceFrom(t, srv, cookie, created.ID); now.Warchest <= f.Warchest || now.Warchest >= 0 {
		t.Errorf("the warchest after the sale: %d", now.Warchest)
	}
	form := url.Values{"force": {created.ID}, "sortie_number": {"2"}, "sortie_name": {"Next"}, "book_pv": {"300"}, "players": {"1"}, "p1_units": {f.Units[0].ID}, "commander": {"Steve"},
		"p1_assign_unit": {f.Units[0].ID}, "p1_assign_pilot": {"Steve"}}
	if res := post(t, srv, "/api/aces/sortie/start", form, cookie, srv.URL); res.StatusCode != http.StatusOK {
		t.Errorf("start a sortie in debt: %d", res.StatusCode)
	}
}
