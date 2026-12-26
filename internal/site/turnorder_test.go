package site

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/mekbay"
)

// Sides of a battle: the players' forces together, allies apart, a book's second opposing force by its groups' name, reserves and lost units out.
func TestTurnOrderSides(t *testing.T) {
	wolf := func(id, group string) mekbay.RosterUnit {
		return mekbay.RosterUnit{ID: id, Unit: "BMMadCat_Prime", Group: group}
	}
	dead := wolf("o4", "OpFor")
	dead.Destroyed = true
	got := turnOrderOf([]mekbay.RosterForce{
		{InstanceID: "p1", Name: "One", Friendly: true, AlphaStrike: true, Units: []mekbay.RosterUnit{wolf("a", "Reserve")}}, // a player's own group name means nothing
		{InstanceID: "p2", Name: "Two", Friendly: true, AlphaStrike: true, Units: []mekbay.RosterUnit{wolf("b", "Deployed")}},
		{InstanceID: "al", Name: "Allies", Friendly: true, AlphaStrike: true, Units: []mekbay.RosterUnit{wolf("c", "Reinforcements")}},
		{InstanceID: "op", Name: "OpFor", AlphaStrike: true, Units: []mekbay.RosterUnit{wolf("o1", "OpFor"), wolf("o2", "Reserve"), wolf("o3", "Special"), dead,
			wolf("d1", "Deniers"), wolf("d2", "Deniers: Entering")}},
	}, turnOrderFront, "Deniers", func(i string) bool { return i == "al" })
	var lines []string
	for _, s := range got.Sides {
		for _, g := range s.Groups {
			for _, u := range g.Units {
				lines = append(lines, s.ID+"/"+g.Name+"/"+u.ID+"/"+u.Out)
			}
		}
	}
	want := "players/One/a/ players/Two/b/ allies/Reinforcements/c/ opfor/OpFor/o1/ opfor/OpFor/o4/Destroyed opfor/Reserve/o2/Not on the table yet " +
		"opfor/Special/o3/Special deployment opfor2/Deniers/d1/ opfor2/Deniers: Entering/d2/Not on the table yet"
	if s := strings.Join(lines, " "); s != want {
		t.Errorf("sides:\n%s\nwant\n%s", s, want)
	}
	if n := got.Sides[0].Groups[0].Units[0].Name; n != "Timber Wolf Prime" {
		t.Errorf("the Clan name: %q", n)
	}
}

// GET /__bt/turn-order on a link's host: an Aces sortie's sides by its plan; only for that link's battle in progress.
func TestTurnOrderEndpoint(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"turnorder2026xxx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	units := []string{"BMMadCat_Prime"}
	for range 7 {
		units = append(units, "SVSaviorRepairVehicle")
	}
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Sand Foxes", "campaign": "custom", "pvLevel": "standard", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
		"units":  units}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, text)
	}
	var created struct{ ID string }
	_ = json.Unmarshal([]byte(text), &created)
	var setup struct{ Units []hangarUnitView }
	_ = json.Unmarshal([]byte(body(t, srv, "/api/aces/sortie/setup?force="+created.ID, cookie)), &setup)
	wolf, savior := setup.Units[0].ID, setup.Units[1].ID
	res := post(t, srv, "/api/aces/sortie/start", url.Values{"force": {created.ID}, "sortie_number": {"4"}, "sortie_name": {"Tunnel Raid"}, "book_pv": {"200"},
		"players": {"1"}, "p1_units": {wolf, savior}, "p1_assign_unit": {wolf, savior}, "p1_assign_pilot": {"Steve", "Mario"}, "commander": {"Steve"}}, cookie, srv.URL)
	var reply battleResponse
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		t.Fatalf("launch: %d %v", res.StatusCode, err)
	}
	link, _ := url.Parse(reply.URL)
	ask := func(host, operation string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/__bt/turn-order?operation="+operation, nil)
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	unit := []mekbay.RosterUnit{{ID: "x", Unit: "BMMadCat_Prime"}}
	fake.mu.Lock()
	fake.roster = []mekbay.RosterForce{{InstanceID: "someone-else", Friendly: true, Units: unit}, {InstanceID: "op", Units: unit}}
	fake.mu.Unlock()
	code, text = ask(link.Host, reply.Operation)
	if code != http.StatusOK || !strings.Contains(text, `"rule":"front"`) || !strings.Contains(text, `"id":"allies"`) || !strings.Contains(text, `"id":"opfor"`) || strings.Contains(text, `"id":"players"`) {
		t.Errorf("the battle: %d %s", code, text)
	}
	if code, _ := ask(link.Host, "another"); code != http.StatusNotFound {
		t.Errorf("another operation: %d", code)
	}
	if code, _ := ask("mekbay-"+strings.Repeat("a", 32)+".localhost", reply.Operation); code != http.StatusForbidden {
		t.Errorf("a bad link: %d", code)
	}
	if code, _ := ask("localhost", reply.Operation); code == http.StatusOK {
		t.Errorf("the site's own host: %d", code)
	}
	fake.mu.Lock()
	fake.statusErr = errors.New("down")
	fake.mu.Unlock()
	if code, _ := ask(link.Host, reply.Operation); code != http.StatusBadGateway {
		t.Errorf("MekBay down: %d", code)
	}
}
