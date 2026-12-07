package site

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
)

// A book's purchase list (Snowblind's Unit Availability, p.24): a force of that book may choose in its settings to buy only from it. Then the search offers
// only the list (all of it while nothing is typed), and a unit off it is refused; by default nothing is limited. A force whose book has no list can't choose it.
func TestAcesBookPurchaseList(t *testing.T) {
	b, ok := aces.BookFor("snowblind")
	if !ok || len(b.Purchases) != 21 || !b.OnList("BMCyclops_C") || b.OnList("BMMadCat_Prime") {
		t.Fatalf("Snowblind's purchase list: %v", b.Purchases)
	}
	srv, _ := newMekBayTestServer(t, &fakeMekBay{hangar: startingHangar()})
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"acesbooklist2026"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Sand Foxes"}}, cookie, srv.URL)
	units := []string{"BMMadCat_Prime"}
	for i := 0; i < 7; i++ {
		units = append(units, "SVSaviorRepairVehicle")
	}
	newForce := func(campaign string) string {
		t.Helper()
		code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Ghost Bears", "campaign": campaign, "pvLevel": "standard", "spLevel": "standard",
			"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
			"units":  units}, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("create %s: %d %s", campaign, code, text)
		}
		var created struct{ ID string }
		_ = json.Unmarshal([]byte(text), &created)
		return created.ID
	}
	id := newForce("snowblind")
	f := acesForceFrom(t, srv, cookie, id)
	if !f.PurchaseList || f.BookList {
		t.Fatalf("a new Snowblind force: list %v, buying from it %v", f.PurchaseList, f.BookList)
	}
	// Sortie 01 logged by hand, for SP to buy with.
	if code, text := postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": id, "playedOn": "2026-12-07", "number": 1, "name": "Trial of Refusal", "win": true, "primary": 9000}, cookie, srv.URL); code != http.StatusOK {
		t.Fatalf("log 01: %d %s", code, text)
	}
	buy := func(unit string) (int, string) {
		return postJSON(t, srv, "/api/aces/units/buy", map[string]any{"force": id, "units": []string{unit}}, cookie, srv.URL)
	}
	if code, text := buy("BMMadCat_Prime"); code != http.StatusOK {
		t.Fatalf("off the list, by default: %d %s", code, text)
	}
	settings := func(force string, on bool) (int, string) {
		return postJSON(t, srv, "/api/aces/force/settings", map[string]any{"force": force, "name": "Ghost Bears", "pvLevel": "standard", "spLevel": "standard", "bookList": on}, cookie, srv.URL)
	}
	if code, text := settings(id, true); code != http.StatusOK {
		t.Fatalf("choose the list: %d %s", code, text)
	}
	if f := acesForceFrom(t, srv, cookie, id); !f.BookList || !slices.ContainsFunc(f.History, func(h historyView) bool { return strings.Contains(h.Text, "buys only from the Thule purchase list") }) {
		t.Errorf("the choice and its History line: %v %+v", f.BookList, f.History)
	}
	if code, text := buy("BMMadCat_Prime"); code != http.StatusBadRequest || !strings.Contains(text, "purchase list") {
		t.Errorf("off the list: %d %s", code, text)
	}
	if code, text := buy("BMCyclops_C"); code != http.StatusOK {
		t.Errorf("on the list: %d %s", code, text)
	}
	// The search: the whole list with nothing typed, in the book's order; what is typed, only on the list.
	search := func(q string) []string {
		var res searchResult
		_ = json.Unmarshal([]byte(body(t, srv, "/api/units/search?ground=1&book=snowblind&q="+url.QueryEscape(q), nil)), &res)
		var out []string
		for _, u := range res.Units {
			out = append(out, u.Unit)
		}
		return out
	}
	if all := search(""); len(all) != 21 || all[0] != "BMPanther_PNT10K" || all[20] != "BAKoboldBattleArmorIIC_Sqd4" {
		t.Errorf("the whole list: %v", all)
	}
	if got := search("cyclops"); len(got) != 2 {
		t.Errorf("Cyclops on the list (CP-11-G and C): %v", got)
	}
	if got := search("timber wolf"); len(got) != 0 {
		t.Errorf("a unit off the list: %v", got)
	}
	// A Custom force has no book, so no list to choose.
	custom := newForce("custom")
	if code, _ := settings(custom, true); code != http.StatusBadRequest {
		t.Errorf("a Custom force choosing a list: %d", code)
	}
}
