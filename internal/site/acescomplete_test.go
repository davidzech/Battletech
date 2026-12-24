package site

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// Completing a coded campaign's sortie: while it is in progress the force's other pages show the lock banner leading to it and its own page says In
// progress; it is scored by the objectives met (the first the primary), their keywords and the sortie's own are granted (so the branch they unlock opens),
// and a pilot earns at most the sortie's pilot SP cap.
func TestAcesBookSortieComplete(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acescomplete2026"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	units := []string{"BMMadCat_Prime"}
	for i := 0; i < 7; i++ {
		units = append(units, "SVSaviorRepairVehicle")
	}
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Desert Rats", "campaign": "scouring_sands", "pvLevel": "standard", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
		"units":  units}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, text)
	}
	var created struct{ ID, URL string }
	_ = json.Unmarshal([]byte(text), &created)
	// Sortie 01 logged by hand opens 004.
	if code, text := postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": created.ID, "playedOn": "2026-11-29", "number": 1, "name": "Meeting the Locals", "win": true, "primary": 900}, cookie, srv.URL); code != http.StatusOK {
		t.Fatalf("log 01: %d %s", code, text)
	}
	// The book's opposing force for 04 (the real books don't list theirs yet): it is shown on the sortie's page and built as the operation's enemy force.
	withBookOpFor(t, "04", &aces.OpFor{Name: "Probe", PV: 213, CommandDeck: "MechWarrior", StartingCard: "A", Units: []aces.OpForUnit{{Unit: "BMMadCat_Prime", Skill: ptr(3), Pilot: "Star Commander Maya", Count: 1, Commander: true, Deck: "Skirmisher[JMPS]"}, {Unit: "SVSaviorRepairVehicle", Count: 2, Deploy: aces.DeployReserve}}})
	if page := body(t, srv, created.URL+"04/", cookie); !strings.Contains(page, "Opposing force") || !strings.Contains(page, `id="sortie-opfor"`) || !strings.Contains(page, "In reserve") || !strings.Contains(page, "Star Commander Maya") || !strings.Contains(page, "Probe") {
		t.Error("04's page lists its opposing force and reserve")
	}
	var setup struct{ Units []hangarUnitView }
	_ = json.Unmarshal([]byte(body(t, srv, "/api/aces/sortie/setup?force="+created.ID, cookie)), &setup)
	wolfID := setup.Units[0].ID
	// A sortie the path doesn't offer yet (12) is refused, whatever the form says.
	if res := post(t, srv, "/api/aces/sortie/start", url.Values{"force": {created.ID}, "sortie_number": {"12"}, "sortie_name": {"Golden Spade"}, "book_pv": {"9999"},
		"players": {"1"}, "p1_units": {wolfID}, "p1_assign_unit": {wolfID}, "p1_assign_pilot": {"Steve"}}, cookie, srv.URL); res.StatusCode != http.StatusBadRequest {
		t.Errorf("starting a sortie the path doesn't offer: %d", res.StatusCode)
	}
	// 50 SP spent on reconnaissance before it, entered when it starts. The name and PV posted give way to the book's.
	res := post(t, srv, "/api/aces/sortie/start", url.Values{"force": {created.ID}, "sortie_number": {"4"}, "sortie_name": {"Something Else"}, "book_pv": {"9999"},
		"players": {"1"}, "p1_units": {wolfID}, "p1_assign_unit": {wolfID}, "p1_assign_pilot": {"Steve"}, "recon": {"50"}}, cookie, srv.URL)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("launch 04: %d", res.StatusCode)
	}
	opfor := fake.battles[len(fake.battles)-1].OpFor.Draft
	if len(opfor.Groups) != 2 || opfor.Groups[0].Name != "OpFor" || len(opfor.Groups[0].Units) != 1 || opfor.Groups[1].Name != "Reserve" || len(opfor.Groups[1].Units) != 2 || opfor.System != mekbay.SystemAS ||
		!opfor.Groups[0].Units[0].Commander {
		t.Fatalf("the OpFor built: %+v", opfor)
	}
	if u := opfor.Groups[0].Units[0]; u.Unit != "BMMadCat_Prime" || u.Gunnery != 3 || u.Pilot != "Star Commander Maya" || u.PV == 0 {
		t.Errorf("the OpFor's Timber Wolf: %+v", u)
	}
	// In progress: the overview's banner leads to 04's page, which says so; on the path 04 is the highlighted card (its node filled) and 05, offered too,
	// waits on it.
	if page := body(t, srv, created.URL, cookie); !strings.Contains(page, `id="battle-lock"`) || !strings.Contains(page, `href="`+created.URL+`04/">Go to the sortie</a>`) ||
		!strings.Contains(page, `<a class="card in-progress" href="`+created.URL+`04/">`) || !strings.Contains(page, `<a class="card locked" href="`+created.URL+`05/">`) || !strings.Contains(page, "sg-active") {
		t.Error("the overview's lock banner leads to the sortie, whose card is highlighted")
	}
	if page := body(t, srv, created.URL+"04/", cookie); strings.Contains(page, `id="battle-lock"`) || !strings.Contains(page, ">In progress</dd>") {
		t.Error("04's own page says it is in progress, with no banner")
	}
	if page := body(t, srv, created.URL+"05/", cookie); !strings.Contains(page, `id="battle-lock"`) || !strings.Contains(page, `id="sortie-launch" disabled`) || !strings.Contains(page, `id="sortie-state">Locked</dd>`) {
		t.Error("another sortie's page is locked")
	}
	// 05's Fulcrums join only with Early Warning, which the force lacks: folded away.
	if page := body(t, srv, created.URL+"05/", cookie); !strings.Contains(page, `<details class="fold aces-opfor-cond">`) || !strings.Contains(page, "Not joining") {
		t.Error("05's keyword units, not joining, are folded")
	}
	fake.battleUnits = map[string]map[string]any{wolfID: {"id": wolfID, "state": map[string]any{"armor": []any{2.0, 0.0}}}}
	var rep acesReport
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie).Body).Decode(&rep)
	if b, _ := aces.BookFor("scouring_sands"); rep.Name != "Tunnel Raid" || b == nil {
		t.Errorf("the sortie takes the book's name: %q", rep.Name)
	}
	if !rep.Book || rep.PilotSPCap != 80 || rep.Recon != 50 || len(rep.Grants) != 1 || rep.Grants[0] != "Hidden Raid" || len(rep.Objectives) != 3 || rep.Objectives[0].Grants[0] != "Recovered" || len(rep.Units) != 1 || rep.Units[0].Damage != "armor" {
		t.Fatalf("the report: %+v", rep)
	}
	// The Keywords step offers the book's other keywords: not those 04 grants by its data (Hidden Raid, Recovered), nor one the force holds.
	offered := map[string]bool{}
	for _, k := range rep.Keywords {
		offered[k.ID] = true
	}
	if !offered["early_warning"] || !offered["sendoff"] || offered["hidden_raid"] || offered["recovered"] {
		t.Errorf("the keywords offered: %+v", rep.Keywords)
	}
	steve := ""
	for _, p := range rep.Pilots {
		if p.Callsign == "Steve" {
			steve = p.ID
		}
	}
	keywords := []string{"hidden_raid"} // 04 grants it by its data: not one to tick
	counts := map[int]int{}
	complete := func(objectives []int, mvp string) (int, string) {
		return postJSON(t, srv, "/api/aces/sortie/complete", map[string]any{"force": created.ID, "playedOn": "2026-11-30", "objectives": objectives, "counts": counts,
			"units": map[string]any{wolfID: map[string]string{"damage": "armor"}}, "mvp": mvp, "keywords": keywords}, cookie, srv.URL)
	}
	// Recovering the supplies and destroying them are alternatives. What recovering them pays is the book's (SPFromBook): it must be entered, 0 included.
	if code, text := complete([]int{0, 1}, steve); code != http.StatusBadRequest || !strings.Contains(text, "only the primary") {
		t.Errorf("both of 04's primaries: %d %s", code, text)
	}
	if code, text := complete([]int{0}, steve); code != http.StatusBadRequest || !strings.Contains(text, "Enter the SP your book gives for Recover Supplies") {
		t.Errorf("no SP entered: %d %s", code, text)
	}
	counts[0] = 10000
	if code, text := complete([]int{0}, steve); code != http.StatusBadRequest || !strings.Contains(text, "Enter the SP") {
		t.Errorf("too much SP entered: %d %s", code, text)
	}
	counts[0] = 900
	if code, text := complete([]int{0}, steve); code != http.StatusBadRequest || !strings.Contains(text, "keyword") {
		t.Errorf("a keyword the sortie grants anyway, ticked: %d %s", code, text)
	}
	keywords = []string{"early_warning"} // the book's outcome text grants it, the data doesn't
	if code, text := complete([]int{0}, ""); code != http.StatusBadRequest || !strings.Contains(text, "MVP") {
		t.Errorf("no MVP: %d %s", code, text)
	}
	code, text = complete([]int{0}, steve)
	if code != http.StatusOK {
		t.Fatalf("complete: %d %s", code, text)
	}
	// By the rulebook: income 900; reconnaissance 50 (entered at the start), rearming the Timber Wolf 20 and its armor 3 x 20 = 60; earnings 770. Steve took
	// part (the cap, 80) and Mario sat out (half, 40): 120 out of the earnings, and Steve's MVP bonus (20) from nowhere.
	var done acesForceView
	_ = json.Unmarshal([]byte(text), &done)
	so := done.Sorties[len(done.Sorties)-1]
	if done.Operation != nil || so.Number != 4 || !so.Win || so.Log.Primary != 900 || so.Log.Other != 0 || so.Keywords != "Early Warning, Hidden Raid, Recovered" || so.Log.Armor != 6 ||
		so.Earnings != 770 || so.PilotsSP != 120 || so.Log.Rearm != 1 || so.Log.Recon != 50 {
		t.Errorf("04 completed: %+v", so)
	}
	for _, p := range done.Pilots {
		if want := map[string]int{"Steve": 150 + 100, "Mario": 150 + 40}[p.Name]; p.Earned != want {
			t.Errorf("%s earned %d, want %d", p.Name, p.Earned, want)
		}
	}
	// With Early Warning (ticked from the book), 05's Fulcrums join, shown open.
	if page := body(t, srv, created.URL+"05/", cookie); !strings.Contains(page, `<details class="fold aces-opfor-cond applies" open>`) || !strings.Contains(page, "Joining this force") {
		t.Error("05's keyword units, joining, are open")
	}
	// Recovered opens Supply Lines (07) after it.
	if page := body(t, srv, created.URL, cookie); !strings.Contains(page, `<a class="card available" href="`+created.URL+`07/">`) || strings.Contains(page, `id="battle-lock"`) {
		t.Error("after 04 with Recovered, 07 is open and the force unlocked")
	}
	if page := body(t, srv, created.URL+"04/", cookie); !strings.Contains(page, `<span class="branch-tag unlocked">Unlocked by Recovered</span>`) {
		t.Error("04's Leads to shows Supply Lines unlocked by Recovered")
	}
	if res := post(t, srv, "/api/aces/sortie/complete", nil, cookie, srv.URL); res.StatusCode == http.StatusOK {
		t.Error("completing with no sortie in progress")
	}
}

// withBookOpFor gives a sortie of Scouring Sands' book an opposing force for the test (the book's own lists come later), put back when it ends.
func withBookOpFor(t *testing.T, id string, opfor *aces.OpFor) {
	t.Helper()
	b, _ := aces.BookFor("scouring_sands")
	so, ok := b.Sortie(id)
	if !ok {
		t.Fatalf("no sortie %s", id)
	}
	old := so.OpFor
	so.OpFor = opfor
	t.Cleanup(func() { so.OpFor = old })
}

func ptr[T any](v T) *T { return &v }

// Money the sortie log must follow: a new force's unspent PV is SP, a recruit is charged on the next sortie completed (not a failed one), once, and 08's
// secondary may cost more than it is worth.
func TestAcesSortieMoney(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"snowmoney2026xxx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Ice Wolves"}}, cookie, srv.URL)
	units, pv := []string{"BMMadCat_Prime"}, mustUnit(t, "BMMadCat_Prime").PV
	for i := 0; i < 7; i++ {
		units = append(units, "SVSaviorRepairVehicle")
		pv += mustUnit(t, "SVSaviorRepairVehicle").PV
	}
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Thule Watch", "campaign": "snowblind", "pvLevel": "veteran", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
		"units":  units}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, text)
	}
	var created struct{ ID, URL string }
	_ = json.Unmarshal([]byte(text), &created)
	f := acesForceFrom(t, srv, cookie, created.ID)
	if want := 400 + (360-pv)*40; f.Warchest != want { // Veteran: 90% of 400 PV
		t.Fatalf("the starting warchest: %d, want %d", f.Warchest, want)
	}
	wolf, steve := "", f.Pilots[0].ID
	for _, u := range f.Units {
		if u.Unit == "BMMadCat_Prime" {
			wolf = u.ID
		}
	}
	fake.battleUnits = map[string]map[string]any{wolf: {"id": wolf, "state": map[string]any{"armor": []any{0.0, 0.0}}}}
	do := func(path string, req map[string]any) acesForceView {
		t.Helper()
		req["force"] = created.ID
		code, text := postJSON(t, srv, path, req, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, code, text)
		}
		var v acesForceView
		_ = json.Unmarshal([]byte(text), &v)
		return v
	}
	play := func(number string, req map[string]any) acesForceView {
		t.Helper()
		form := url.Values{"force": {created.ID}, "sortie_number": {number}, "sortie_name": {"x"}, "book_pv": {"1"}, "players": {"1"}, "p1_units": {wolf},
			"p1_assign_unit": {wolf}, "p1_assign_pilot": {"Steve"}}
		if res := post(t, srv, "/api/aces/sortie/start", form, cookie, srv.URL); res.StatusCode != http.StatusOK {
			t.Fatalf("start %s: %d", number, res.StatusCode)
		}
		req["playedOn"], req["mvp"], req["units"] = "2026-12-23", steve, map[string]any{wolf: map[string]string{"damage": ""}}
		return do("/api/aces/sortie/complete", req)
	}
	last := func(f acesForceView) acesSortieView { return f.Sorties[len(f.Sorties)-1] }

	do("/api/aces/pilots/add", map[string]any{"callsign": "Newbie", "type": "BM", "sp": map[string]int{"skill": 150}})
	if so := last(play("1", map[string]any{"objectives": []int{}})); so.Win || so.Earnings != 0 {
		t.Errorf("a failed sortie charges nothing: %+v", so)
	}
	if so := last(play("1", map[string]any{"objectives": []int{0}})); so.Log.NewPilots != 1 || so.Earnings != 1200-20-150 {
		t.Errorf("the recruit is charged on the next completed sortie: %+v", so)
	}
	do("/api/aces/sorties/undo", map[string]any{})
	if so := last(play("1", map[string]any{"objectives": []int{0}})); so.Log.NewPilots != 1 {
		t.Errorf("undone, the recruit is owed again: %+v", so)
	}
	if so := last(play("4", map[string]any{"objectives": []int{0}})); so.Log.NewPilots != 0 {
		t.Errorf("the recruit is charged once: %+v", so)
	}
	// 08: 1,200 for the Speaker, and 600 - 4 x 300 for the mobs killed.
	if so := last(play("8", map[string]any{"objectives": []int{0, 1}, "counts": map[string]int{"1": 4}})); so.Log.Other != -600 || so.Earnings != 1200-600-20 {
		t.Errorf("08 with four mobs killed: %+v", so)
	}
}

// Sortie 04's Smooth Ride is the secondary objective its Capture the Convoy removes (Snowblind p.70), and it is only done with a vehicle to count.
func TestAcesConvoyObjectives(t *testing.T) {
	s := newAcesSim(t, 1)
	b, _ := aces.BookFor("snowblind")
	so, _ := b.Sortie("04")
	s.create(map[string]any{"name": "Convoy", "campaign": "snowblind", "pvLevel": "standard", "spLevel": "standard", "pilots": simPilots, "units": simUnits})
	if _, err := s.store.DB().Exec(`INSERT INTO aces_sorties (force_id, seq, played_on, number, name, win, log, earnings, pilots_sp, keywords, effects) VALUES (?, 1, '2026-12-24', 1, 'x', 1, '{}', 0, 0, '', '{}')`, s.id); err != nil {
		t.Fatal(err)
	}
	unit := s.load().Units[3].ID
	if code, text := s.start(*so, simPlay{picks: map[int]int{}}, [][]string{{unit}}, map[string]string{unit: "Ash"}, "Ash", nil); code != http.StatusOK {
		t.Fatalf("start: %d %s", code, text)
	}
	s.mb.mu.Lock()
	s.mb.battleUnits = map[string]map[string]any{unit: {"id": unit, "state": map[string]any{}}}
	s.mb.mu.Unlock()
	mvp := ""
	for _, p := range s.load().Pilots {
		if p.Callsign == "Ash" {
			mvp = p.ID
		}
	}
	complete := func(objectives []int, counts map[int]int) (int, string) {
		return s.json("/api/aces/sortie/complete", map[string]any{"force": s.id, "playedOn": "2026-12-24", "objectives": objectives, "counts": counts, "mvp": mvp,
			"units": map[string]any{unit: map[string]any{"crew": "fine"}}})
	}
	// 0 protects the convoy, 1 captures it, 2 is Smooth Ride.
	if code, text := complete([]int{1, 2}, map[int]int{2: 2}); code == http.StatusOK {
		t.Fatalf("Smooth Ride was completed with Capture the Convoy: %s", text)
	}
	if code, text := complete([]int{0, 2}, map[int]int{2: 0}); code == http.StatusOK {
		t.Fatalf("Smooth Ride was completed with no vehicle counted: %s", text)
	}
	if code, text := complete([]int{0, 2}, map[int]int{2: 1}); code != http.StatusOK {
		t.Fatalf("complete: %d %s", code, text)
	}
	if _, held := simProgress(b, s.load().Force); !held.Has("safe") {
		t.Errorf("held %v, want SAFE", held)
	}
}

// Snowblind 05 has eight supplies, and an ally leaves Show of Force one opposing force to count.
func TestAcesCountLimits(t *testing.T) {
	s := newAcesSim(t, 1)
	b, _ := aces.BookFor("snowblind")
	so, _ := b.Sortie("05")
	s.create(map[string]any{"name": "Depot", "campaign": "snowblind", "pvLevel": "standard", "spLevel": "standard", "pilots": simPilots, "units": simUnits})
	if _, err := s.store.DB().Exec(`INSERT INTO aces_sorties (force_id, seq, played_on, number, name, win, log, earnings, pilots_sp, keywords, effects) VALUES (?, 1, '2026-12-24', 1, 'x', 1, '{}', 0, 0, '', '{}')`, s.id); err != nil {
		t.Fatal(err)
	}
	unit := s.load().Units[3].ID
	if code, text := s.start(*so, simPlay{picks: map[int]int{0: 1}}, [][]string{{unit}}, map[string]string{unit: "Ash"}, "Ash", nil); code != http.StatusOK {
		t.Fatalf("start: %d %s", code, text)
	}
	s.mb.mu.Lock()
	s.mb.battleUnits = map[string]map[string]any{unit: {"id": unit, "state": map[string]any{}}}
	s.mb.mu.Unlock()
	mvp := ""
	for _, p := range s.load().Pilots {
		if p.Callsign == "Ash" {
			mvp = p.ID
		}
	}
	complete := func(primary, supplies, forces int) (int, string) {
		return s.json("/api/aces/sortie/complete", map[string]any{"force": s.id, "playedOn": "2026-12-24", "objectives": []int{primary, 4},
			"counts": map[int]int{primary: supplies, 4: forces}, "mvp": mvp, "units": map[string]any{unit: map[string]any{"crew": "fine"}}})
	}
	// 0 and 1 side with the Deniers or the Joiners, 2 takes the supplies for the players; 4 is Show of Force.
	for _, c := range []struct{ primary, supplies, forces int }{{0, 9, 1}, {2, 9, 1}, {0, 1, 2}, {1, 1, 2}, {2, 1, 3}} {
		if code, text := complete(c.primary, c.supplies, c.forces); code != http.StatusBadRequest {
			t.Errorf("completed %+v: %d %s", c, code, text)
		}
	}
	if code, text := complete(2, 8, 2); code != http.StatusOK {
		t.Fatalf("complete: %d %s", code, text)
	}
}
