package site

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/mekbay"
)

// Launching an Aces sortie: the plan is checked against the force (pilot types, wounds, the PV limit, the commander), each player gets an Alpha Strike force in
// MekBay and the operation holds only theirs; the sortie stays in progress until it is logged or aborted.
func TestAcesSortieLaunch(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acessortie2026"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	wolf, savior := mustUnit(t, "BMMadCat_Prime"), mustUnit(t, "SVSaviorRepairVehicle")
	units := []string{wolf.Name}
	for i := 0; i < 7; i++ {
		units = append(units, savior.Name)
	}
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Sand Foxes", "campaign": "scouring_sands", "pvLevel": "veteran", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"edge_tokens": 150}}},
		"units":  units}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, text)
	}
	var created struct{ ID string }
	_ = json.Unmarshal([]byte(text), &created)
	var setup struct{ Units []hangarUnitView }
	if err := json.Unmarshal([]byte(body(t, srv, "/api/aces/sortie/setup?force="+created.ID, cookie)), &setup); err != nil || len(setup.Units) != 8 {
		t.Fatalf("setup: %+v %v", setup, err)
	}
	wolfID, saviorID, savior2 := setup.Units[0].ID, setup.Units[1].ID, setup.Units[2].ID

	launch := func(extra url.Values) *http.Response {
		form := url.Values{"force": {created.ID}, "sortie_number": {"4"}, "sortie_name": {"Tunnel Raid"}, "book_pv": {"100"}, "players": {"1"},
			"p1_units": {wolfID, saviorID}, "p1_assign_unit": {wolfID, saviorID}, "p1_assign_pilot": {"Steve", "Mario"}, "commander": {"Mario"}}
		for k, v := range extra {
			form[k] = v
		}
		return post(t, srv, "/api/aces/sortie/start", form, cookie, srv.URL)
	}
	for name, extra := range map[string]url.Values{
		"a 'Mech pilot in a vehicle":     {"p1_assign_pilot": {"Mario", "Steve"}},
		"over the PV limit (90% of 60)":  {"book_pv": {"60"}},
		"no commander among two":         {"commander": {""}},
		"no sortie name":                 {"sortie_name": {""}},
		"a unit not on the roster":       {"p1_units": {wolfID, "nope"}, "p1_assign_unit": {wolfID}, "p1_assign_pilot": {"Steve"}},
		"a player with no unit":          {"players": {"2"}},
		"a pilot who isn't on the force": {"p1_assign_pilot": {"Steve", "Pepper"}},
	} {
		if res := launch(extra); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	if len(fake.battles) != 0 {
		t.Fatalf("a refused plan reached MekBay: %d", len(fake.battles))
	}
	// Two players: Steve's Timber Wolf for Player 1, Mario's Savior and another for Player 2; Mario commands.
	res := launch(url.Values{"players": {"2"}, "p1_units": {wolfID}, "p1_assign_unit": {wolfID}, "p1_assign_pilot": {"Steve"},
		"p2_units": {saviorID, savior2}, "p2_assign_unit": {saviorID}, "p2_assign_pilot": {"Mario"}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("launch: %d", res.StatusCode)
	}
	var reply battleResponse
	_ = json.NewDecoder(res.Body).Decode(&reply)
	if reply.Operation == "" || !strings.Contains(reply.URL, "operation="+reply.Operation) {
		t.Fatalf("reply: %+v", reply)
	}
	req := fake.battles[0]
	if !req.Provided || len(req.OpFor.Draft.Groups) != 0 || len(req.Players) != 2 || !strings.Contains(req.OperationName, "Sortie 004: Tunnel Raid") {
		t.Fatalf("the battle: %+v", req)
	}
	p1, p2 := req.Players[0].Draft, req.Players[1].Draft
	if p1.System != mekbay.SystemAS || p1.Name != "Sand Foxes - Player 1" || len(p1.Groups[0].Units) != 1 || len(p2.Groups[0].Units) != 2 {
		t.Fatalf("the players' forces: %+v / %+v", p1, p2)
	}
	if u := p1.Groups[0].Units[0]; u.Unit != wolf.Name || u.Pilot != "Steve" || u.Gunnery != 4 || u.PV != wolf.PV || u.Commander {
		t.Errorf("Steve's Timber Wolf: %+v", u)
	}
	if u := p2.Groups[0].Units[0]; u.Pilot != "Mario" || u.Gunnery != 4 || u.Edge != 3 || !u.Commander {
		t.Errorf("Mario's Savior, commanding: %+v", u)
	}
	if u := p2.Groups[0].Units[1]; u.Pilot != "" || u.Gunnery != mekbay.DefaultSkill {
		t.Errorf("an unnamed Skill 4 crew: %+v", u)
	}
	// It is in progress: on the force, and no second one can be launched.
	f := acesForceFrom(t, srv, cookie, created.ID)
	if f.Operation == nil || f.Operation.Number != 4 || f.Operation.PVLimit != 90 || len(f.Operation.Players) != 2 {
		t.Fatalf("the sortie in progress: %+v", f.Operation)
	}
	if res := launch(nil); res.StatusCode != http.StatusConflict {
		t.Errorf("a second sortie: %d", res.StatusCode)
	}
	if page := body(t, srv, "/aces/forces/"+created.ID+"/", cookie); !strings.Contains(page, `data-in-progress="1"`) || !strings.Contains(page, "Sortie 004: Tunnel Raid") {
		t.Error("the force page opens the sortie in progress")
	}
	// Aborting deletes it in MekBay and forgets it.
	if res := post(t, srv, "/api/aces/sortie/abort", url.Values{"force": {created.ID}}, cookie, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("abort: %d", res.StatusCode)
	}
	if len(fake.battleDeletes) != 1 || fake.battleDeletes[0] != reply.Operation {
		t.Errorf("deleted in MekBay: %v", fake.battleDeletes)
	}
	if f := acesForceFrom(t, srv, cookie, created.ID); f.Operation != nil {
		t.Error("the aborted sortie is still in progress")
	}
	// Launched again and then logged, it is no longer in progress.
	if res := launch(url.Values{"commander": {"Mario"}}); res.StatusCode != http.StatusOK {
		t.Fatalf("relaunch: %d", res.StatusCode)
	}
	code, text = postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": created.ID, "playedOn": "2026-11-29", "number": 4, "name": "Tunnel Raid", "win": true,
		"primary": 900}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("log: %d %s", code, text)
	}
	var logged acesForceView
	_ = json.Unmarshal([]byte(text), &logged)
	if logged.Operation != nil || len(logged.Sorties) != 1 {
		t.Errorf("after logging: %+v, %d sorties", logged.Operation, len(logged.Sorties))
	}
}

// acesForceFrom reads a force as its page draws it (through a no-change settings save, which answers with the force).
func acesForceFrom(t *testing.T, srv *httptest.Server, cookie *http.Cookie, id string) acesForceView {
	t.Helper()
	code, text := postJSON(t, srv, "/api/aces/force/settings", map[string]any{"force": id, "name": "Sand Foxes", "pvLevel": "veteran", "spLevel": "standard"}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("read the force: %d %s", code, text)
	}
	var v acesForceView
	_ = json.Unmarshal([]byte(text), &v)
	return v
}

// A sortie's launch pays for and makes the OMNI reconfigurations the wizard proposed, before MekBay: the roster unit becomes the variant, the warchest pays the
// rulebook's price, and the variant is what is counted against the limit and built. A variant the unit doesn't have, or more than the warchest holds, is refused
// with nothing changed.
func TestAcesSortieReconfigure(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acesswap2026"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	wolf, savior := mustUnit(t, "BMMadCat_Prime"), mustUnit(t, "SVSaviorRepairVehicle")
	units := []string{wolf.Name}
	for i := 0; i < 7; i++ {
		units = append(units, savior.Name)
	}
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Sand Foxes", "campaign": "scouring_sands", "pvLevel": "standard", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
		"units":  units}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, text)
	}
	var created struct{ ID string }
	_ = json.Unmarshal([]byte(text), &created)
	var setup struct {
		Units     []hangarUnitView
		Swaps     bool
		PaidSwaps bool
		Warchest  int
	}
	if err := json.Unmarshal([]byte(body(t, srv, "/api/aces/sortie/setup?force="+created.ID, cookie)), &setup); err != nil {
		t.Fatal(err)
	}
	if !setup.Swaps || !setup.PaidSwaps || setup.Warchest != 400 || len(setup.Units[0].SwapOptions) == 0 {
		t.Fatalf("setup: swaps %v, paid %v, warchest %d, %d options", setup.Swaps, setup.PaidSwaps, setup.Warchest, len(setup.Units[0].SwapOptions))
	}
	// The cheapest other configuration (equal or lower PV costs size x5), and one the warchest can't pay for, if any.
	var cheap, dear *struct {
		name     string
		pv, cost int
	}
	for _, o := range setup.Units[0].SwapOptions {
		o := o
		if o.PV <= wolf.PV && cheap == nil {
			cheap = &struct {
				name     string
				pv, cost int
			}{o.Unit, o.PV, o.Cost}
		}
		if o.Cost > 400 && dear == nil {
			dear = &struct {
				name     string
				pv, cost int
			}{o.Unit, o.PV, o.Cost}
		}
	}
	if cheap == nil || cheap.cost != wolf.ASSize*5 {
		t.Fatalf("no configuration at size x5: %+v", cheap)
	}
	wolfID := setup.Units[0].ID
	launch := func(to string) *http.Response {
		return post(t, srv, "/api/aces/sortie/start", url.Values{"force": {created.ID}, "sortie_number": {"1"}, "sortie_name": {"Meeting the Locals"}, "book_pv": {"300"},
			"players": {"1"}, "p1_units": {wolfID}, "p1_assign_unit": {wolfID}, "p1_assign_pilot": {"Steve"}, "variant_unit": {wolfID}, "variant_to": {to}}, cookie, srv.URL)
	}
	if res := launch("BMAtlas_AS7D"); res.StatusCode != http.StatusBadRequest {
		t.Errorf("another chassis: %d", res.StatusCode)
	}
	if dear != nil {
		if res := launch(dear.name); res.StatusCode != http.StatusBadRequest {
			t.Errorf("more than the warchest holds: %d", res.StatusCode)
		}
	}
	if f := acesForceFrom(t, srv, cookie, created.ID); f.Warchest != 400 || len(fake.battles) != 0 {
		t.Fatalf("a refused launch changed something: warchest %d, %d battles", f.Warchest, len(fake.battles))
	}
	if res := launch(cheap.name); res.StatusCode != http.StatusOK {
		t.Fatalf("launch: %d", res.StatusCode)
	}
	f := acesForceFrom(t, srv, cookie, created.ID)
	if f.Warchest != 400-cheap.cost {
		t.Errorf("warchest %d, want %d", f.Warchest, 400-cheap.cost)
	}
	for _, u := range f.Units {
		if u.ID == wolfID && u.Unit != cheap.name {
			t.Errorf("the roster's Timber Wolf is %s, want %s", u.Unit, cheap.name)
		}
	}
	if u := fake.battles[0].Players[0].Draft.Groups[0].Units[0]; u.Unit != cheap.name || u.PV != cheap.pv || u.Pilot != "Steve" {
		t.Errorf("built as %+v, want %s at %d PV", u, cheap.name, cheap.pv)
	}
}
