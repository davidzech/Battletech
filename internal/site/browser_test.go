package site

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// TestBrowser runs the Playwright suite in browsertests/ (the browser scripts' tests) against this site, served with the fake MekBay. It only runs when
// BROWSER_TESTS is set, and needs Node with the suite's packages and Chromium installed (cd browsertests && npm ci && npx playwright install chromium).
// BROWSER_TESTS_ARGS passes more arguments to "playwright test", e.g. a file name or --headed.
//
// Besides the site, the server answers two test-only endpoints the suite uses to set the scene: POST /__test/hangar (a mekbay.HangarForce as JSON, plus an
// optional Campaign) sets a hangar: with a Campaign, the requesting account's hangar of that started campaign (in the database); without one, the force the fake
// MekBay answers for every hangar link (what starting a campaign from a link imports). POST /__test/battle (a mekbay.BattleStatus as JSON) sets the battle the
// fake reports. The fake is shared by every account, so the suite runs one test at a time.
func TestBrowser(t *testing.T) {
	if os.Getenv("BROWSER_TESTS") == "" {
		t.Skip("set BROWSER_TESTS=1 to run the Playwright suite in browsertests/")
	}
	npx, err := exec.LookPath("npx")
	if err != nil {
		t.Fatal("the browser tests need Node (npx): ", err)
	}
	store, err := storage.OpenSQLite(t.TempDir() + "/browser.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	// Scouring Sands' book lists no opposing forces yet: 002 gets one here, for the suite to see a sortie page with one.
	withBookOpFor(t, "02", &aces.OpFor{Name: "Probe", PV: 213, CommandDeck: "MechWarrior", StartingCard: "A", Units: []aces.OpForUnit{{Unit: "BMMadCat_Prime", Skill: ptr(3), Pilot: "Star Commander Maya", Count: 1, Commander: true, Deck: "Skirmisher[JMPS]"}, {Unit: "SVSaviorRepairVehicle", Count: 2, Deploy: aces.DeployReserve}}})
	fake := &fakeMekBay{hangar: startingHangar()}

	mux := http.NewServeMux()
	discord := fakeDiscord(t, map[string]discordUser{"wolf": {ID: "100", Username: "wolfpack", GlobalName: "Wolf Pack"}}) // Discord sign-in, as the user "wolf"
	site := NewHandler(browserCampaigns(t), store, WithMekBay(fake), withoutSeedLimit, withFakeDiscord(discord.URL))      // every test is a new seed, all from this machine
	mux.Handle("/", site)
	mux.HandleFunc("POST /__test/hangar", func(w http.ResponseWriter, r *http.Request) {
		var h struct {
			mekbay.HangarForce
			Campaign string // the started campaign whose hangar to set; "" sets the hangar link's force
		}
		if err := strictJSON(r, &h); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if h.Campaign == "" {
			fake.setHangar(h.HangarForce, nil)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		seed := currentSeed(r)
		if seed == "" {
			http.Error(w, "no seed", http.StatusBadRequest)
			return
		}
		if err := store.SetHangar(r.Context(), playthroughID(seed), h.Campaign, forceOf(h.HangarForce)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// POST /__test/fought records the seed's latest Hot Spots contract's tracks as fought (JSON {"results": ["successful", ...]}), as foughtTracks does: a
	// contract's markets after tracks and its brief then read them.
	mux.HandleFunc("POST /__test/fought", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Results []string }
		if err := strictJSON(r, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		pt := playthroughID(currentSeed(r))
		st, err := store.HotSpots(r.Context(), pt, "hotspots")
		if err != nil || len(st.Contracts) == 0 {
			http.Error(w, "no contract", http.StatusBadRequest)
			return
		}
		foughtTracks(t, store, pt, st.Contracts[0].Seq, req.Results...)
		w.WriteHeader(http.StatusNoContent)
	})
	// GET /__test/allies answers the allies' force instance of the latest battle that had one (a track's temporary hires), for a fake battle to name.
	mux.HandleFunc("GET /__test/allies", func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		_ = json.NewEncoder(w).Encode(fake.alliesInstance)
	})
	// GET /__test/battle-ids answers the unit IDs the latest battle was started with, by player: a fake battle then names its units as the real one would
	// (a provided mech gets a new ID, which the battle's crews are kept by).
	mux.HandleFunc("GET /__test/battle-ids", func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		out := [][]string{}
		if n := len(fake.battles); n > 0 {
			for _, p := range fake.battles[n-1].Players {
				ids := append([]string{}, p.Units...)
				if fake.battles[n-1].Provided {
					ids = nil
					for _, g := range p.Draft.Groups {
						for _, u := range g.Units {
							ids = append(ids, u.ID)
						}
					}
				}
				out = append(out, ids)
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	// POST /__test/battle-units (the battle's units by ID, as MekBay holds them) sets what reading the battle back answers: an Aces sortie's damage.
	mux.HandleFunc("POST /__test/battle-units", func(w http.ResponseWriter, r *http.Request) {
		var units map[string]map[string]any
		if err := json.NewDecoder(r.Body).Decode(&units); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fake.mu.Lock()
		fake.battleUnits = units
		fake.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /__test/battle", func(w http.ResponseWriter, r *http.Request) {
		var s mekbay.BattleStatus
		if err := strictJSON(r, &s); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fake.mu.Lock()
		fake.status = s
		fake.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	// POST /__test/crit ({url, unit, kind}: the sortie's MekBay link, as its status answers it) reports a critical hit as the link's page does from MekBay's
	// crit-roll dialog (critbridge.js): POST /__bt/crit on the link's host, from its own origin, through the real proxy.
	mux.HandleFunc("POST /__test/crit", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ URL, Unit, Kind string }
		if err := strictJSON(r, &in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		link, err := url.Parse(in.URL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, _ := json.Marshal(map[string]string{"operation": link.Query().Get("operation"), "unit": in.Unit, "kind": in.Kind})
		req := httptest.NewRequest(http.MethodPost, "http://"+link.Host+"/__bt/crit", bytes.NewReader(b))
		req.Header.Set("Origin", "http://"+link.Host)
		site.ServeHTTP(w, req)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	args := append([]string{"playwright", "test"}, strings.Fields(os.Getenv("BROWSER_TESTS_ARGS"))...)
	cmd := exec.Command(npx, args...)
	cmd.Dir = "../../browsertests"
	cmd.Env = append(os.Environ(), "BASE_URL="+srv.URL)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("playwright test: %v", err)
	}
}

// strictJSON decodes a test endpoint's body, refusing fields the type doesn't have, so a test written against a renamed field fails instead of silently
// setting nothing.
func strictJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// browserCampaigns is the real campaigns plus two small ones. Drill's Scenario 000 has no forces and an Aces-style outcome (an objective, pilot SP, a Kills box per pilot and an
// MVP), so its Complete mission dialog opens straight from the page, with the Active and Killed in action boxes, rather than from a battle. Muster's
// Scenario 000 is deployed from the hangar (Refusal War's first missions are the Trial, with its own mechs, and then one that waits for it), with Scenario
// 001's OpFor and BV limit.
func browserCampaigns(t *testing.T) string {
	t.Helper()
	intro, err := os.ReadFile("../../campaigns/RefusalWar/Intro.md")
	if err != nil {
		t.Fatal(err)
	}
	opfor, err := os.ReadFile("../../campaigns/RefusalWar/Scenario_001/OpFor1.mul")
	if err != nil {
		t.Fatal(err)
	}
	return campaignsCopy(t, map[string]string{
		"Muster/Intro.md":                string(intro),
		"Muster/Keywords.md":             "---\nkeywords: []\n---\n",
		"Muster/Scenario_000/OpFor1.mul": string(opfor),
		"Muster/Scenario_000/Setup.md":   "---\nid: scenario_000\ntitle: Muster\nplanet: Colmar\nbv_limit: 7500\nforces:\n  opfor1: OpFor1.mul\n---\n# Scenario 000: Muster\n\n## Briefing\n\nMuster the force.\n",
		"Drill/Intro.md":                 string(intro),
		"Drill/Keywords.md":              "---\nkeywords:\n  - {id: depot_gone, name: Depot Gone, scenario: scenario_000, description: The depot was destroyed.}\n---\n",
		"Drill/Scenario_000/Setup.md":    "---\nid: scenario_000\ntitle: Raid\nplanet: Colmar\n---\n# Scenario 000: Raid\n\n## Briefing\n\nRaid the depot.\n",
		"Drill/Scenario_000/Outcome.md": `---
id: scenario_000
branches: []
pilot_sp: 80
inputs:
  - {id: kills, label: Kills, max: 4}
objectives:
  - id: depot
    label: Destroy the depot
    sp: 400
    grants: [depot_gone]
---
# Scenario 000: Raid - Outcome

## Victory & Rewards

80 SP to each pilot from the objectives' pool.
`,
	})
}
