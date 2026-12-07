package site

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Critical hits reported from MekBay's crit-roll dialog (the proxy's APPLY, POST /__bt/crit on the link's host): refused from another origin, for a unit
// that can't take them or isn't the sortie's, and from a battle that has ended; recorded once; shown in the Operation view; filled in by Complete sortie
// (Unit Destroyed: destroyed, the crew killed, its reason chosen; Crew Stunned: the crew wounded); withdrawn by hand; gone with the sortie. A critical hit that
// ends a unit takes it out of its battle force in MekBay, and withdrawing it puts it back.
func TestAcesCritReports(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acescrits2026xxx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	units := []string{"BMMadCat_Prime"}
	for i := 0; i < 7; i++ {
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
	wolfID, saviorID, benched := setup.Units[0].ID, setup.Units[1].ID, setup.Units[2].ID
	launch := func() battleResponse {
		t.Helper()
		res := post(t, srv, "/api/aces/sortie/start", url.Values{"force": {created.ID}, "sortie_number": {"4"}, "sortie_name": {"Tunnel Raid"}, "book_pv": {"200"},
			"players": {"1"}, "p1_units": {wolfID, saviorID}, "p1_assign_unit": {wolfID, saviorID}, "p1_assign_pilot": {"Steve", "Mario"}, "commander": {"Steve"}}, cookie, srv.URL)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("launch: %d", res.StatusCode)
		}
		var reply battleResponse
		_ = json.NewDecoder(res.Body).Decode(&reply)
		return reply
	}
	reply := launch()
	link, _ := url.Parse(reply.URL)
	report := func(origin, operation, unit, kind string) (int, string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"operation": operation, "unit": unit, "kind": kind})
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/__bt/crit", bytes.NewReader(b))
		req.Host = link.Host
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		return res.StatusCode, buf.String()
	}
	self := "http://" + link.Host
	op := reply.Operation
	for name, c := range map[string]struct {
		origin, op, unit, kind string
		want                   int
	}{
		"from another site":               {srv.URL, op, wolfID, "unit-destroyed", http.StatusForbidden},
		"with no origin":                  {"", op, wolfID, "unit-destroyed", http.StatusForbidden},
		"another battle":                  {self, "other", wolfID, "unit-destroyed", http.StatusConflict},
		"a unit not deployed":             {self, op, benched, "crew-killed", http.StatusBadRequest},
		"a 'Mech's Crew Killed":           {self, op, wolfID, "crew-killed", http.StatusBadRequest},
		"a vehicle's Unit Destroyed":      {self, op, saviorID, "unit-destroyed", http.StatusBadRequest},
		"a ground vehicle's Fuel Hit":     {self, op, saviorID, "fuel", http.StatusBadRequest},
		"a critical hit of no known kind": {self, op, wolfID, "head-shot", http.StatusBadRequest},
	} {
		if code, text := report(c.origin, c.op, c.unit, c.kind); code != c.want {
			t.Errorf("%s: %d %s", name, code, text)
		}
	}
	// The Timber Wolf's Unit Destroyed (twice: once recorded) and the Savior's Crew Stunned.
	for _, c := range [][2]string{{wolfID, "unit-destroyed"}, {wolfID, "unit-destroyed"}, {saviorID, "crew-stunned"}} {
		if code, text := report(self, op, c[0], c[1]); code != http.StatusNoContent {
			t.Fatalf("report %s: %d %s", c[1], code, text)
		}
	}
	// The Unit Destroyed took the Timber Wolf out of its battle force, once; the Crew Stunned took nothing out.
	if len(fake.removals) != 1 || !strings.HasSuffix(fake.removals[0], "/"+wolfID) {
		t.Fatalf("units taken out of the battle: %v", fake.removals)
	}
	// Say both units are still in the MekBay battle, untouched.
	fake.battleUnits = map[string]map[string]any{wolfID: {"id": wolfID}, saviorID: {"id": saviorID}}
	var status battleStatusResponse
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/status?force="+created.ID, cookie).Body).Decode(&status)
	if len(status.Crits) != 2 || status.Crits[0].Label != "Unit Destroyed" || status.Crits[1].Kind != "crew-stunned" || len(status.Missing) != 0 {
		t.Fatalf("the status's critical hits: %+v (missing %v)", status.Crits, status.Missing)
	}
	for _, f := range status.Forces {
		for _, u := range f.Units {
			if u.ID == wolfID && (!u.Destroyed || !strings.Contains(u.ConditionNote, "Unit Destroyed")) {
				t.Errorf("the Timber Wolf in the status: %+v", u)
			}
		}
	}
	var rep acesReport
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie).Body).Decode(&rep)
	for _, u := range rep.Units {
		switch u.ID {
		case wolfID:
			if u.Damage != "destroyed" || u.Reported != "crew-crit" || u.ReportedCrit != "Unit Destroyed" || len(u.Removal) == 0 || u.Missing {
				t.Errorf("the Timber Wolf in the report: %+v", u)
			}
		case saviorID:
			if u.Damage == "destroyed" || u.Reported != "" || u.Crew != "wounded" {
				t.Errorf("the Savior in the report: %+v", u)
			}
		}
	}
	// Withdrawn by hand: the Savior's crew is fine again.
	if res := post(t, srv, "/api/aces/sortie/crit/withdraw", url.Values{"force": {created.ID}, "unit": {saviorID}, "kind": {"crew-stunned"}}, cookie, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("withdraw: %d", res.StatusCode)
	}
	rep = acesReport{}
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie).Body).Decode(&rep)
	for _, u := range rep.Units {
		if u.ID == saviorID && u.Crew != "" {
			t.Errorf("the Savior after the withdrawal: %+v", u)
		}
	}
	// Withdrawing the Unit Destroyed puts the Timber Wolf back in its force; reported again, it is taken out again.
	if res := post(t, srv, "/api/aces/sortie/crit/withdraw", url.Values{"force": {created.ID}, "unit": {wolfID}, "kind": {"unit-destroyed"}}, cookie, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("withdraw the Unit Destroyed: %d", res.StatusCode)
	}
	if len(fake.restores) != 1 || fake.restores[0] != fake.removals[0] {
		t.Fatalf("units put back: %v", fake.restores)
	}
	if code, text := report(self, op, wolfID, "unit-destroyed"); code != http.StatusNoContent || len(fake.removals) != 2 {
		t.Fatalf("reported again: %d %s, taken out %v", code, text, fake.removals)
	}
	// MekBay failing to take the unit out: still recorded, and the players are told to remove the card themselves.
	if res := post(t, srv, "/api/aces/sortie/crit/withdraw", url.Values{"force": {created.ID}, "unit": {wolfID}, "kind": {"unit-destroyed"}}, cookie, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("withdraw again: %d", res.StatusCode)
	}
	fake.removeErr = errors.New("MekBay is down")
	if code, text := report(self, op, wolfID, "unit-destroyed"); code != http.StatusOK || !strings.Contains(text, "remove it by hand") {
		t.Errorf("taking it out failed: %d %s", code, text)
	}
	fake.removeErr = nil
	if res := post(t, srv, "/api/aces/sortie/crit/withdraw", url.Values{"force": {created.ID}, "unit": {wolfID}, "kind": {"unit-destroyed"}}, cookie, srv.URL); res.StatusCode != http.StatusNoContent || len(fake.restores) != 2 {
		t.Errorf("withdrawing a report that took nothing out puts nothing back: %d %v", res.StatusCode, fake.restores)
	}
	// Aborted: a report from the battle's page is refused, and a new sortie starts with none.
	if res := post(t, srv, "/api/aces/sortie/abort", url.Values{"force": {created.ID}}, cookie, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("abort: %d", res.StatusCode)
	}
	if code, text := report(self, op, saviorID, "crew-killed"); code != http.StatusConflict || !strings.Contains(text, "no longer in progress") {
		t.Errorf("a report after the abort: %d %s", code, text)
	}
	again := launch()
	if code, _ := report(self, op, wolfID, "ammo"); code != http.StatusConflict {
		t.Errorf("a report from the aborted battle's page, once another started: %d", code)
	}
	status = battleStatusResponse{}
	fake.battleUnits = map[string]map[string]any{wolfID: {"id": wolfID}, saviorID: {"id": saviorID}}
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/status?force="+created.ID, cookie).Body).Decode(&status)
	if status.Operation != again.Operation || len(status.Crits) != 0 {
		t.Errorf("the new sortie's critical hits: %+v", status.Crits)
	}
}
