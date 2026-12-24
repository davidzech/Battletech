package site

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// An Aces force's history: every change is a line (with its warchest change), the force's creation and each logged sortie are rollback points, and rolling
// back puts the force as it was then, forgetting the lines after (but one saying it happened). No rollback while a sortie is in progress.
func TestAcesHistoryAndRollback(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"aceshistory2026x"}}, nil, "").Cookies()[0]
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
	do := func(path string, body map[string]any) acesForceView {
		t.Helper()
		body["force"] = created.ID
		code, text := postJSON(t, srv, path, body, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, code, text)
		}
		var v acesForceView
		_ = json.Unmarshal([]byte(text), &v)
		return v
	}
	read := func() acesForceView { // a settings save that changes nothing, which answers with the force
		return do("/api/aces/force/settings", map[string]any{"name": "Sand Foxes", "pvLevel": "standard", "spLevel": "standard"})
	}
	f := read()
	if len(f.History) != 1 || !strings.HasPrefix(f.History[0].Text, "Created Sand Foxes for Custom") || f.History[0].CheckpointLabel != "Force created" {
		t.Fatalf("after creation: %+v", f.History)
	}
	// A purchase: a Units line with its cost.
	f = do("/api/aces/units/buy", map[string]any{"units": []string{"SVSaviorRepairVehicle", "SVSaviorRepairVehicle"}})
	if h := f.History[0]; h.Kind != "hangar" || h.Text != "Bought 2× Savior Repair Vehicle." || h.SP != "−400 SP" || h.Checkpoint != 0 {
		t.Fatalf("the purchase's line: %+v", h)
	}
	// A recruit starts with the campaign's 150 SP, every point allocated, as a starting pilot.
	if code, _ := postJSON(t, srv, "/api/aces/pilots/add", map[string]any{"force": created.ID, "callsign": "Pepper", "type": "BA", "sp": map[string]int{"skill": 100}}, cookie, srv.URL); code != http.StatusBadRequest {
		t.Errorf("a recruit with 50 SP left: %d", code)
	}
	f = do("/api/aces/pilots/add", map[string]any{"callsign": "Pepper", "type": "BA", "sp": map[string]int{"skill": 100, "edge_tokens": 50}})
	for _, p := range f.Pilots {
		if p.Name == "Pepper" && (p.Earned != 150 || p.Unallocated != 0 || p.EdgeTokens != 1) {
			t.Errorf("a recruit: %d earned, %d unallocated, %d Edge tokens", p.Earned, p.Unallocated, p.EdgeTokens)
		}
	}
	if h := f.History[0]; h.Text != "Recruited Pepper (Battle Armor): Skill 100, Edge tokens 50." {
		t.Errorf("the recruit's line: %q", h.Text)
	}
	// A logged sortie: its line, then its rollback point.
	f = do("/api/aces/sorties", map[string]any{"playedOn": "2026-11-30", "number": 1, "name": "Meeting the Locals", "win": true, "primary": 900})
	if h := f.History[0]; h.Kind != "mission" || !strings.HasPrefix(h.Text, "Logged Sortie 01: Meeting the Locals: won") || h.CheckpointLabel != "Sortie 01: Meeting the Locals" {
		t.Fatalf("the sortie's line: %+v", h)
	}
	afterSortie := f.Warchest
	cp := f.History[0].Checkpoint
	// Then more is bought, and rolled back.
	f = do("/api/aces/units/buy", map[string]any{"units": []string{"SVSaviorRepairVehicle"}})
	if f.Warchest >= afterSortie {
		t.Fatalf("the Savior cost nothing: %d → %d", afterSortie, f.Warchest)
	}
	f = do("/api/aces/rollback", map[string]any{"checkpoint": cp})
	if f.Warchest != afterSortie || len(f.Units) != 10 || len(f.Sorties) != 1 {
		t.Fatalf("after the rollback: warchest %d (want %d), %d units, %d sorties", f.Warchest, afterSortie, len(f.Units), len(f.Sorties))
	}
	if h := f.History; h[0].Text != "Rolled back to “Sortie 01: Meeting the Locals”." || !strings.HasPrefix(h[1].Text, "Logged Sortie 01") {
		t.Fatalf("the history after the rollback: %+v", h[:2])
	}
	// Back to the start: the recruit and the sortie are gone too.
	f = do("/api/aces/rollback", map[string]any{"checkpoint": f.History[len(f.History)-1].Checkpoint})
	if f.Warchest != f.StartingWarchest || f.OpeningPurchases != 0 || len(f.Units) != 8 || len(f.Pilots) != 2 || len(f.Sorties) != 0 {
		t.Fatalf("back at the start: warchest %d, %d units, %d pilots, %d sorties", f.Warchest, len(f.Units), len(f.Pilots), len(f.Sorties))
	}
	// While a sortie is in progress, no rollback.
	wolf := f.Units[0].ID
	if res := post(t, srv, "/api/aces/sortie/start", url.Values{"force": {created.ID}, "sortie_number": {"1"}, "sortie_name": {"Meeting the Locals"}, "book_pv": {"300"},
		"players": {"1"}, "p1_units": {wolf}, "p1_assign_unit": {wolf}, "p1_assign_pilot": {"Steve"}}, cookie, srv.URL); res.StatusCode != http.StatusOK {
		t.Fatalf("launch: %d", res.StatusCode)
	}
	f = read()
	if !strings.HasPrefix(f.History[0].Text, "Launched Sortie 01: Meeting the Locals: Timber Wolf Prime (Steve)") {
		t.Errorf("the launch's line: %q", f.History[0].Text)
	}
	if code, _ := postJSON(t, srv, "/api/aces/rollback", map[string]any{"force": created.ID, "checkpoint": f.History[len(f.History)-1].Checkpoint}, cookie, srv.URL); code != http.StatusConflict {
		t.Errorf("a rollback during a sortie: %d", code)
	}
}
