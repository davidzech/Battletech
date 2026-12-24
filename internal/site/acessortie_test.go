package site

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// Launching an Aces sortie: the plan is checked against the force (pilot types, wounds, the PV limit, the commander), each player gets an Alpha Strike force in
// MekBay and the operation holds only theirs; the sortie stays in progress until it is logged or aborted.
func TestAcesSortieLaunch(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acessortie2026xx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	wolf, savior := mustUnit(t, "BMMadCat_Prime"), mustUnit(t, "SVSaviorRepairVehicle")
	units := []string{wolf.Name}
	for i := 0; i < 7; i++ {
		units = append(units, savior.Name)
	}
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Sand Foxes", "campaign": "custom", "pvLevel": "veteran", "spLevel": "standard",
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
	if !req.Provided || len(req.OpFor.Draft.Groups) != 0 || len(req.Players) != 2 || !strings.Contains(req.OperationName, "Sortie 04: Tunnel Raid") {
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
	if page := body(t, srv, "/aces/custom/"+created.ID+"/", cookie); !strings.Contains(page, `data-in-progress="1"`) || !strings.Contains(page, "Sortie 04: Tunnel Raid") {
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
	// Launched again, the force is locked: changes are refused (a rename isn't), and a sortie can't be logged by hand.
	if res := launch(url.Values{"commander": {"Mario"}}); res.StatusCode != http.StatusOK {
		t.Fatalf("relaunch: %d", res.StatusCode)
	}
	op := acesForceFrom(t, srv, cookie, created.ID).Operation.Number
	if code, text := postJSON(t, srv, "/api/aces/units/buy", map[string]any{"force": created.ID, "units": []string{"BMMadCat_Prime"}}, cookie, srv.URL); code != http.StatusConflict || !strings.Contains(text, "Sortie 04: Tunnel Raid is in progress") {
		t.Errorf("a purchase during the sortie: %d %s", code, text)
	}
	if code, _ := postJSON(t, srv, "/api/aces/force/settings", map[string]any{"force": created.ID, "name": "Sand Foxes", "pvLevel": "elite", "spLevel": "standard"}, cookie, srv.URL); code != http.StatusConflict {
		t.Errorf("a difficulty change during the sortie: %d", code)
	}
	if code, _ := postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": created.ID, "playedOn": "2026-11-29", "number": 4, "name": "Tunnel Raid", "win": true}, cookie, srv.URL); code != http.StatusConflict {
		t.Errorf("a sortie logged by hand during one: %d", code)
	}
	if page := body(t, srv, "/aces/custom/"+created.ID+"/", cookie); !strings.Contains(page, `id="battle-lock"`) || !strings.Contains(page, "data-open-deploy") {
		t.Error("the force page shows the lock banner, whose button opens the sortie")
	}
	// The report: each unit built with its roster ID, so the battle's damage comes back by it: the Timber Wolf lost armor, one Savior was destroyed.
	fake.battleUnits = map[string]map[string]any{
		wolfID:   {"id": wolfID, "state": map[string]any{"armor": []any{3.0, 1.0}, "internal": []any{0.0, 0.0}}},
		saviorID: {"id": saviorID, "state": map[string]any{"destroyed": true}},
	}
	if u := fake.battles[len(fake.battles)-1].Players[0].Draft.Groups[0].Units[0]; u.ID != wolfID {
		t.Errorf("the Timber Wolf was built as %q, not by its roster ID", u.ID)
	}
	// The Operation view's status, as Classic's: the player's units with their pilots and each one's damage.
	var status battleStatusResponse
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/status?force="+created.ID, cookie).Body).Decode(&status)
	if len(status.Forces) != 1 || len(status.Forces[0].Units) != 2 || !strings.Contains(status.URL, "operation=") {
		t.Fatalf("the status: %+v", status)
	}
	if u := status.Forces[0].Units[0]; u.ID != wolfID || u.Pilot != "Steve" || u.Condition != "armor" || u.ConditionNote != "4 armor lost" || u.PV != wolf.PV {
		t.Errorf("the Timber Wolf in the status: %+v", u)
	}
	if u := status.Forces[0].Units[1]; u.Condition != "destroyed" || !u.Destroyed {
		t.Errorf("the destroyed Savior: %+v", u)
	}
	// A sortie launched before units carried their roster IDs: its units are found by their place in their player's force.
	inProgress := acesForceFrom(t, srv, cookie, created.ID).Operation
	saved := fake.battleUnits
	// The players added a unit to the force there (a Timber Wolf, first): it takes no one's place, each of theirs is found by its place and design.
	fake.battleUnits = map[string]map[string]any{
		"added-in-mekbay":  {"id": "added-in-mekbay", "unit": wolf.Name, "_force": inProgress.Players[0].Instance, "_seq": 0, "state": map[string]any{"destroyed": true}},
		"made-by-mekbay-1": {"id": "made-by-mekbay-1", "unit": wolf.Name, "_force": inProgress.Players[0].Instance, "_seq": 1},
		"made-by-mekbay-2": {"id": "made-by-mekbay-2", "unit": savior.Name, "_force": inProgress.Players[0].Instance, "_seq": 2, "state": map[string]any{"destroyed": true}},
	}
	var old battleStatusResponse
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/status?force="+created.ID, cookie).Body).Decode(&old)
	if u := old.Forces[0].Units; u[0].Condition != "destroyed" || u[1].Condition != "destroyed" || len(old.Missing) != 0 {
		t.Errorf("an older sortie's units, by place and design: %+v / %+v (missing %v)", u[0], u[1], old.Missing)
	}
	// Its Timber Wolf deleted there: the Savior is still found, the Timber Wolf missing.
	fake.battleUnits = map[string]map[string]any{
		"made-by-mekbay-2": {"id": "made-by-mekbay-2", "unit": savior.Name, "_force": inProgress.Players[0].Instance, "_seq": 0},
	}
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/status?force="+created.ID, cookie).Body).Decode(&old)
	if u := old.Forces[0].Units; len(old.Missing) != 1 || u[0].Condition != "destroyed" || u[1].Condition != "" {
		t.Errorf("an older sortie with a unit deleted: %+v / %+v (missing %v)", u[0], u[1], old.Missing)
	}
	// Crew critical hits decide a crew's fate with no roll: two kill the crew (and destroy the unit, as MekBay's card has it), one wounds it.
	fake.battleUnits = map[string]map[string]any{wolfID: {"id": wolfID, "state": map[string]any{"crits": []any{map[string]any{"key": "crew", "timestamp": 1.0}}}},
		saviorID: {"id": saviorID, "state": map[string]any{"crits": []any{map[string]any{"key": "crew", "timestamp": 1.0}, map[string]any{"key": "crew", "timestamp": 2.0}}}}}
	var crewRep acesReport
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie).Body).Decode(&crewRep)
	if u := crewRep.Units; u[0].Crew != "wounded" || u[0].Damage != "structure" || u[1].Crew != "killed" || u[1].Damage != "destroyed" {
		t.Errorf("crew hits: %+v / %+v", u[0], u[1])
	}
	// A unit the players deleted from the battle in MekBay counts as destroyed, with a warning; one they added is ignored.
	fake.battleUnits = map[string]map[string]any{wolfID: saved[wolfID], "added-in-mekbay": {"id": "added-in-mekbay", "state": map[string]any{"armor": []any{9.0, 0.0}}}}
	var gone acesReport
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie).Body).Decode(&gone)
	// Removed there, it is destroyed, and the players are offered why (by its type: a vehicle's Crew Killed, an Ammo hit, another destruction).
	if len(gone.Units) != 2 || !gone.Units[1].Missing || gone.Units[1].Damage != "destroyed" || gone.Units[1].Crew != "" || len(gone.Missing) != 1 || gone.Units[0].Damage != "armor" ||
		len(gone.Units[1].Removal) != 3 || gone.Units[1].Removal[0].Value != "crew-crit" {
		t.Errorf("a unit deleted in MekBay: %+v", gone)
	}
	var goneStatus battleStatusResponse
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/status?force="+created.ID, cookie).Body).Decode(&goneStatus)
	if len(goneStatus.Missing) != 1 || len(goneStatus.Forces[0].Units) != 2 || goneStatus.Forces[0].Units[1].Condition != "destroyed" {
		t.Errorf("the status with a unit deleted: %+v", goneStatus)
	}
	fake.battleUnits = saved
	res = get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie)
	var rep acesReport
	_ = json.NewDecoder(res.Body).Decode(&rep)
	if rep.Number != op || rep.Book || len(rep.Units) != 2 || rep.Units[0].Damage != "armor" || rep.Units[0].Detail != "4 armor lost" || rep.Units[1].Damage != "destroyed" {
		t.Fatalf("the report: %+v", rep)
	}
	steve := ""
	for _, p := range rep.Pilots {
		if p.Callsign == "Steve" {
			steve = p.ID
			if !p.Played {
				t.Error("Steve took part")
			}
		}
	}
	complete := func(body map[string]any) acesForceView {
		t.Helper()
		body["force"], body["playedOn"] = created.ID, "2026-11-30"
		code, text := postJSON(t, srv, "/api/aces/sortie/complete", body, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("complete: %d %s", code, text)
		}
		var v acesForceView
		_ = json.Unmarshal([]byte(text), &v)
		return v
	}
	// A failed sortie (its primary objective not met) records only the loss: nothing else changes, and it must be replayed.
	warchest := acesForceFrom(t, srv, cookie, created.ID).Warchest
	failed := complete(map[string]any{"primaryMet": false, "units": map[string]any{saviorID: map[string]any{"damage": "destroyed", "lost": true, "crew": "killed"}}})
	if so := failed.Sorties[0]; failed.Operation != nil || so.Win || so.Earnings != 0 || so.PilotsSP != 0 || failed.Warchest != warchest {
		t.Errorf("the failed sortie: %+v, warchest %d (was %d)", so, failed.Warchest, warchest)
	}
	for _, u := range failed.Units {
		if u.Lost {
			t.Errorf("a failed sortie loses no unit: %+v", u)
		}
	}
	for _, p := range failed.Pilots {
		if p.Fallen || p.Earned != 150 {
			t.Errorf("a failed sortie leaves the pilots as they were: %+v", p)
		}
	}
	// Replayed and won: the Savior failed its Salvage Check (truly destroyed: not rearmed or repaired) and Mario in it was killed (no SP, and no Personnel
	// cost for a named pilot killed). Steve's Timber Wolf survived with one crew hit: no Crew Check, he is wounded (Personnel 100). Income 1,200; rearming
	// the Timber Wolf 20, its armor 3 x 20 = 60, Personnel 100: earnings 1,020. Steve, who took part, earns the pilots' maximum (80) out of it, and his MVP
	// bonus from nowhere.
	if res := launch(url.Values{"commander": {"Mario"}}); res.StatusCode != http.StatusOK {
		t.Fatalf("replay: %d", res.StatusCode)
	}
	// The Savior was removed in MekBay for an Ammo hit without CASE: truly destroyed with no Salvage Check (whatever was ticked), its crew rolled (killed).
	// A reason its type can't have is refused.
	if code, text := postJSON(t, srv, "/api/aces/sortie/complete", map[string]any{"force": created.ID, "playedOn": "2026-11-30", "primaryMet": true, "mvp": steve,
		"units": map[string]any{saviorID: map[string]any{"damage": "destroyed", "removed": "crash"}}}, cookie, srv.URL); code != http.StatusBadRequest || !strings.Contains(text, "removed") {
		t.Errorf("a Savior that crashed: %d %s", code, text)
	}
	won := complete(map[string]any{"primaryMet": true, "primary": 900, "other": 300, "cap": 80, "mvp": steve, "units": map[string]any{
		wolfID: map[string]any{"damage": "armor", "crew": "wounded"}, saviorID: map[string]any{"damage": "destroyed", "removed": "ammo", "crew": "killed"}}})
	so := won.Sorties[1]
	if won.Operation != nil || !so.Win || so.Log.Primary != 900 || so.Log.Other != 300 || so.Log.Rearm != 1 || so.Log.Wounded != 1 || so.Log.Destroyed != 0 || so.Log.Armor != 6 ||
		so.Earnings != 1020 || so.PilotsSP != 80 {
		t.Errorf("the sortie won: %+v", so)
	}
	for _, p := range won.Pilots {
		if p.Name == "Mario" && !p.Fallen || p.Name == "Steve" && (p.Earned != 150+100 || p.MVPs != 1 || !p.Wounded) {
			t.Errorf("after the sortie: %+v", p)
		}
	}
	if won.Warchest != warchest+1020-80 {
		t.Errorf("the warchest: %d, want %d", won.Warchest, warchest+1020-80)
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
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acesswap2026xxxx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	wolf, savior := mustUnit(t, "BMMadCat_Prime"), mustUnit(t, "SVSaviorRepairVehicle")
	units := []string{wolf.Name}
	for i := 0; i < 7; i++ {
		units = append(units, savior.Name)
	}
	start := 400 + (400-wolf.PV-7*savior.PV)*aces.SPPerPV // the unspent starting PV is SP
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Sand Foxes", "campaign": "custom", "pvLevel": "standard", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
		"units":  units}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, text)
	}
	var created struct{ ID string }
	_ = json.Unmarshal([]byte(text), &created)
	// Spend it down to at most 400 SP, so a configuration can cost more than the warchest holds.
	if n := (start - 400) / (savior.PV * aces.SPPerPV); n > 0 {
		buy := slices.Repeat([]string{savior.Name}, min(n, aces.MaxUnits-8))
		if code, text := postJSON(t, srv, "/api/aces/units/buy", map[string]any{"force": created.ID, "units": buy}, cookie, srv.URL); code != http.StatusOK {
			t.Fatalf("spend the warchest down: %d %s", code, text)
		}
		start -= len(buy) * savior.PV * aces.SPPerPV
	}
	var setup struct {
		Units     []hangarUnitView
		Swaps     bool
		PaidSwaps bool
		Warchest  int
	}
	if err := json.Unmarshal([]byte(body(t, srv, "/api/aces/sortie/setup?force="+created.ID, cookie)), &setup); err != nil {
		t.Fatal(err)
	}
	if !setup.Swaps || !setup.PaidSwaps || setup.Warchest != start || len(setup.Units[0].SwapOptions) == 0 {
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
		if o.Cost > start && dear == nil {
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
	if f := acesForceFrom(t, srv, cookie, created.ID); f.Warchest != start || len(fake.battles) != 0 {
		t.Fatalf("a refused launch changed something: warchest %d, %d battles", f.Warchest, len(fake.battles))
	}
	if res := launch(cheap.name); res.StatusCode != http.StatusOK {
		t.Fatalf("launch: %d", res.StatusCode)
	}
	f := acesForceFrom(t, srv, cookie, created.ID)
	if f.Warchest != start-cheap.cost {
		t.Errorf("warchest %d, want %d", f.Warchest, start-cheap.cost)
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
