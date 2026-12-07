package site

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

func scenario000(t *testing.T) *content.Scenario {
	t.Helper()
	sc, ok := refusalWar(t).Scenario("scenario_000")
	if !ok || !sc.HasOutcome() {
		t.Fatalf("Scenario 000 should have an outcome engine: %+v", sc)
	}
	return sc
}

func entry(id string, took bool, kills int, killed bool) content.OutcomeEntry {
	return content.OutcomeEntry{PilotID: id, TookPart: took, Killed: killed, Values: map[string]any{"kills": float64(kills)}}
}

func TestMissionOutcomeEndToEnd(t *testing.T) {
	srv, store, cookie := startedCompany(t) // Alrek and Katarina, 150 SP each, warchest 5,000
	ctx := context.Background()
	id := playthroughID("wolfpack2026xxxx")
	pilots, _ := store.Pilots(ctx, id, "refusalwar")
	pid := map[string]string{}
	for _, p := range pilots {
		pid[p.Name] = p.ID
	}
	form := func(scenario string, entries ...content.OutcomeEntry) url.Values {
		b, _ := json.Marshal(content.OutcomeInputs{Pilots: entries})
		return url.Values{"campaign": {"refusalwar"}, "scenario": {scenario}, "inputs": {string(b)}}
	}
	preview := func(v url.Values, origin string) *http.Response {
		return post(t, srv, "/api/campaign/scenario-outcome", v, cookie, origin)
	}
	commit := func(v url.Values) int {
		return post(t, srv, "/api/campaign/scenario-outcome/commit", v, cookie, srv.URL).StatusCode
	}
	state := func() (alrek, katarina pilot.NamedPilot, run storage.CampaignRun) {
		ps, _ := store.Pilots(ctx, id, "refusalwar")
		for _, p := range ps {
			if p.Name == "Alrek" {
				alrek = p
			}
			if p.Name == "Katarina" {
				katarina = p
			}
		}
		run, _, _ = store.Run(ctx, id, "refusalwar")
		return
	}
	a0, k0, run0 := state()

	// The mission page offers the completion dialog instead of a plain mark.
	page := body(t, srv, "/classic/refusalwar/1/scenario_000/", cookie)
	if !strings.Contains(page, `id="outcome-open"`) || !strings.Contains(page, `id="outcome-dialog"`) || strings.Contains(page, "mission-log-toggle") || !strings.Contains(page, "/static/outcome.js") || !strings.Contains(page, "Alrek") {
		t.Fatalf("Scenario 000 completes by reporting its outcome: %.500s", page)
	}
	// The plain mark and a scenario without an outcome engine are refused.
	if got := post(t, srv, "/api/campaign/scenario-complete", url.Values{"campaign": {"refusalwar"}, "scenario": {"scenario_000"}, "done": {"1"}}, cookie, srv.URL).StatusCode; got != http.StatusBadRequest {
		t.Errorf("marking an outcome scenario by hand: %d", got)
	}
	if got := preview(form("scenario_001", entry(pid["Alrek"], true, 1, false)), srv.URL).StatusCode; got != http.StatusBadRequest {
		t.Errorf("a scenario with no outcome: %d", got)
	}
	// Bad requests change nothing.
	if got := preview(form("scenario_000", entry(pid["Alrek"], true, 2, false)), "https://evil.example").StatusCode; got != http.StatusForbidden {
		t.Errorf("cross-origin: %d", got)
	}
	for name, v := range map[string]url.Values{
		"too many kills":  form("scenario_000", entry(pid["Alrek"], true, 9, false)),
		"a stranger":      form("scenario_000", entry("nobody", true, 1, false)),
		"unreadable form": {"campaign": {"refusalwar"}, "scenario": {"scenario_000"}, "inputs": {"{nope"}},
	} {
		if got := commit(v); got != http.StatusBadRequest {
			t.Errorf("%s: %d", name, got)
		}
	}

	// The preview works the result out and changes nothing.
	r := preview(form("scenario_000", entry(pid["Alrek"], true, 2, false), entry(pid["Katarina"], true, 0, false)), srv.URL)
	var res content.OutcomeResult
	if r.StatusCode != http.StatusOK || json.NewDecoder(r.Body).Decode(&res) != nil || len(res.Pilots) != 2 || res.Pilots[0].SP != 400 || !res.Pilots[1].KIA || res.FreeRecruits != 1 {
		t.Fatalf("preview: %d %+v", r.StatusCode, res)
	}
	if a, k, run := state(); a.TotalSP != a0.TotalSP || k.Fallen || run.FreeRecruits != 0 {
		t.Fatal("a preview must not change anything")
	}
	if done, _ := store.Completions(ctx, id, "refusalwar"); len(done) != 0 {
		t.Fatalf("nothing is completed yet: %v", done)
	}

	// Alrek is the only pilot who took part and stays, so he is the only possible MVP, and the mission can't be committed without him chosen.
	if strings.Join(res.MVPCandidates, ",") != pid["Alrek"] {
		t.Errorf("the MVP candidates: %v", res.MVPCandidates)
	}
	if got := commit(form("scenario_000", entry(pid["Alrek"], true, 2, false), entry(pid["Katarina"], true, 0, false))); got != http.StatusBadRequest {
		t.Fatalf("a commit without the MVP: %d", got)
	}
	katarinaMVP := entry(pid["Katarina"], true, 0, false)
	katarinaMVP.MVP = true
	if got := commit(form("scenario_000", entry(pid["Alrek"], true, 2, false), katarinaMVP)); got != http.StatusBadRequest {
		t.Fatalf("a commit with an MVP who fails the Trial: %d", got)
	}
	// Committing applies it all: SP for the survivor (and the MVP's 20), the other pilot killed in action, a free recruit, and the mission completed.
	alrekMVP := entry(pid["Alrek"], true, 2, false)
	alrekMVP.MVP = true
	if got := commit(form("scenario_000", alrekMVP, entry(pid["Katarina"], true, 0, false))); got != http.StatusNoContent {
		t.Fatalf("commit: %d", got)
	}
	a1, k1, run1 := state()
	if a1.TotalSP != a0.TotalSP+420 || a1.Fallen || a1.SP != a0.SP {
		t.Errorf("Alrek earns 400 SP and 20 as the MVP, unallocated: %+v", a1)
	}
	if !k1.Fallen || k1.TotalSP != k0.TotalSP {
		t.Errorf("Katarina is killed in action: %+v", k1)
	}
	if run1.FreeRecruits != 1 || run1.Warchest != run0.Warchest {
		t.Errorf("a free recruit and an untouched warchest: %+v", run1)
	}
	if done, _ := store.Completions(ctx, id, "refusalwar"); !done["scenario_000"] {
		t.Fatal("Scenario 000 is completed")
	}
	// It can only happen once, and cannot be undone here.
	if got := commit(form("scenario_000", entry(pid["Alrek"], true, 3, false))); got != http.StatusConflict {
		t.Errorf("committing twice: %d", got)
	}
	if got := preview(form("scenario_000", entry(pid["Alrek"], true, 3, false)), srv.URL).StatusCode; got != http.StatusConflict {
		t.Errorf("previewing a completed mission: %d", got)
	}
	if got := post(t, srv, "/api/campaign/scenario-complete", url.Values{"campaign": {"refusalwar"}, "scenario": {"scenario_000"}, "done": {"0"}}, cookie, srv.URL).StatusCode; got != http.StatusConflict {
		t.Errorf("un-completing a committed outcome: %d", got)
	}
	if a, _, _ := state(); a.TotalSP != a0.TotalSP+420 {
		t.Errorf("the rewards were given once: %d", a.TotalSP)
	}
	// The page now reports what happened, 001 is open, and the Complete button is gone.
	page = body(t, srv, "/classic/refusalwar/1/scenario_000/", cookie)
	for _, want := range []string{`id="outcome-summary"`, "<b>Alrek</b>", `<span class="outcome-mvp-badge">MVP</span>`, "Kills: 2", "&#43;400 SP", "&#43;20 SP (MVP)", "<b>Katarina</b>", "permanently removed", "<span>Completed</span>"} {
		if !strings.Contains(page, want) {
			t.Errorf("the report on the page is missing %q", want)
		}
	}
	if strings.Contains(page, `id="outcome-open"`) || strings.Contains(page, `id="outcome-dialog"`) {
		t.Error("a completed mission has nothing left to report")
	}
	if !strings.Contains(body(t, srv, "/classic/refusalwar/1/", cookie), `class="card available" href="/classic/refusalwar/1/scenario_001/"`) {
		t.Error("Scenario 001 is available now")
	}

	// The replacement pilot is free: the note says so, and recruiting uses the credit instead of the warchest.
	man := body(t, srv, "/classic/refusalwar/1/manage/", cookie)
	if !strings.Contains(man, "A replacement pilot is free: recruiting costs no SP.") || !strings.Contains(man, `data-cost="0"`) || strings.Contains(man, `id="recruit-open" disabled`) {
		t.Errorf("a free replacement: %.300s", man)
	}
	if got := post(t, srv, "/api/pilots", url.Values{"campaign": {"refusalwar"}, "name": {"Newcomer"}, "gunnery": {"90"}, "edge_tokens": {"60"}}, cookie, srv.URL).StatusCode; got != http.StatusNoContent {
		t.Fatalf("recruit the replacement: %d", got)
	}
	if _, _, run := state(); run.FreeRecruits != 0 || run.Warchest != run0.Warchest {
		t.Errorf("the free recruit was used, not the warchest: %+v", run)
	}
	if got := post(t, srv, "/api/pilots", url.Values{"campaign": {"refusalwar"}, "name": {"Another"}}, cookie, srv.URL).StatusCode; got != http.StatusNoContent {
		t.Fatalf("the next recruit: %d", got)
	}
	if _, _, run := state(); run.Warchest != run0.Warchest-300 {
		t.Errorf("the next one costs 300 SP again: %d", run.Warchest)
	}
}

// A refused recruit gives the free recruit back.
func TestFreeRecruitIsRestoredOnFailure(t *testing.T) {
	srv, store, cookie := startedCompany(t)
	ctx := context.Background()
	id := playthroughID("wolfpack2026xxxx")
	if _, err := store.DB().Exec(`UPDATE campaign_runs SET free_recruits = 1`); err != nil {
		t.Fatal(err)
	}
	if got := post(t, srv, "/api/pilots", url.Values{"campaign": {"refusalwar"}, "name": {"alrek"}}, cookie, srv.URL).StatusCode; got != http.StatusBadRequest {
		t.Fatalf("a taken name: %d", got)
	}
	if run, _, _ := store.Run(ctx, id, "refusalwar"); run.FreeRecruits != 1 || run.Warchest != 5000 {
		t.Errorf("the free recruit and the warchest are untouched: %+v", run)
	}
	if ok, _ := store.ConsumeFreeRecruit(ctx, id, "refusalwar"); !ok {
		t.Error("consume")
	}
	if ok, _ := store.ConsumeFreeRecruit(ctx, id, "refusalwar"); ok {
		t.Error("none left")
	}
}

// The Trial of Position has an MVP like every Refusal War mission: the campaign's mvp_sp (20) on top of the kill reward. A pilot the rules remove (no kills) can't be
// it, any more than one killed in action, and the completion dialog is told the bonus so it can offer the pick.
func TestScenario000MVP(t *testing.T) {
	sc := scenario000(t)
	if sc.MVPSP != 20 {
		t.Fatalf("Scenario 000 takes Refusal War's mvp_sp: %d", sc.MVPSP)
	}
	names := map[string]string{"a": "Alrek", "b": "Katarina"}
	mvp := func(e content.OutcomeEntry) content.OutcomeEntry { e.MVP = true; return e }
	res, err := sc.EvaluateOutcome(content.OutcomeInputs{Pilots: []content.OutcomeEntry{mvp(entry("a", true, 2, false)), entry("b", true, 1, false)}}, names)
	if err != nil || res.Pilots[0].SP != 420 || !res.Pilots[0].MVP || res.Pilots[1].SP != 150 {
		t.Errorf("the MVP earns 400 + 20: %+v %v", res, err)
	}
	// A pilot who fails the Trial leaves the campaign, so they can't be the MVP: the preview drops them as the MVP (and the commit refuses it), and with them gone
	// only Katarina can be it.
	res, err = sc.EvaluateOutcome(content.OutcomeInputs{Pilots: []content.OutcomeEntry{mvp(entry("a", true, 0, false)), entry("b", true, 1, false)}}, names)
	if err != nil || res.MVPRefused != "Alrek" || res.Pilots[0].MVP || res.Pilots[0].SP != 0 || strings.Join(res.MVPCandidates, ",") != "b" || !res.MVPMissing() {
		t.Errorf("a pilot who fails the Trial cannot be the MVP: %+v %v", res, err)
	}
	// Nobody who took part stays (both fail): no MVP can be chosen, and none is needed.
	res, err = sc.EvaluateOutcome(content.OutcomeInputs{Pilots: []content.OutcomeEntry{entry("a", true, 0, false), entry("b", true, 0, true)}}, names)
	if err != nil || len(res.MVPCandidates) != 0 || res.MVPMissing() {
		t.Errorf("no candidates, no MVP needed: %+v %v", res, err)
	}

	srv, _, cookie := startedCompany(t)
	if page := body(t, srv, "/classic/refusalwar/1/scenario_000/", cookie); !strings.Contains(page, `data-mvp-sp="20"`) {
		t.Error("the completion dialog should be told the MVP bonus")
	}
}

// Committing Scenario 000 promotes the surviving cadets: the pilot with the most kills to Star Commander, the other to MechWarrior. The preview already says so.
func TestScenario000PromotesOnCommit(t *testing.T) {
	srv, store, cookie := startedCompany(t) // Alrek and Katarina, cadets
	ctx := context.Background()
	id := playthroughID("wolfpack2026xxxx")
	pid := map[string]string{}
	ps, _ := store.Pilots(ctx, id, "refusalwar")
	for _, p := range ps {
		pid[p.Name] = p.ID
	}
	alrek, katarina := entry(pid["Alrek"], true, 1, false), entry(pid["Katarina"], true, 1, false)
	katarina.MVP = true // a tie on kills: the MVP is the Star Commander
	b, _ := json.Marshal(content.OutcomeInputs{Pilots: []content.OutcomeEntry{alrek, katarina}})
	v := url.Values{"campaign": {"refusalwar"}, "scenario": {"scenario_000"}, "inputs": {string(b)}}
	res := post(t, srv, "/api/campaign/scenario-outcome", v, cookie, srv.URL)
	var preview content.OutcomeResult
	if err := json.NewDecoder(res.Body).Decode(&preview); err != nil {
		t.Fatal(err)
	}
	notes := map[string]string{}
	for _, p := range preview.Pilots {
		notes[p.Name] = strings.Join(p.Notes, " ")
	}
	if !strings.Contains(notes["Alrek"], "Promoted to MechWarrior.") || !strings.Contains(notes["Katarina"], "Promoted to Star Commander.") {
		t.Errorf("the preview names the promotions: %v", notes)
	}
	if got := post(t, srv, "/api/campaign/scenario-outcome/commit", v, cookie, srv.URL).StatusCode; got != http.StatusNoContent {
		t.Fatalf("commit: %d", got)
	}
	ranks := map[string]string{}
	ps, _ = store.Pilots(ctx, id, "refusalwar")
	for _, p := range ps {
		ranks[p.Name] = p.Rank
	}
	if ranks["Alrek"] != "MechWarrior" || ranks["Katarina"] != "Star Commander" {
		t.Errorf("ranks after the Trial: %v", ranks)
	}
}

// A campaign whose hangar couldn't be imported from MekBay still completes a mission fought with a battle: there is no hangar to write the damage into, so the
// battle's units aren't even read, and the outcome is applied.
func TestCompletingWithoutAHangarSkipsTheWriteBack(t *testing.T) {
	root := t.TempDir()
	camp := filepath.Join(root, "RefusalWar")
	write := func(path, text string) {
		p := filepath.Join(camp, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	intro, err := os.ReadFile("../../campaigns/RefusalWar/Intro.md")
	if err != nil {
		t.Fatal(err)
	}
	write("Intro.md", string(intro))
	write("Keywords.md", "---\nkeywords: []\n---\n")
	write("Scenario_000/Setup.md", "---\nid: scenario_000\ntitle: Raid\nplanet: Colmar\nforces: {}\n---\n# Raid\n")
	write("Scenario_000/Outcome.md", "---\nid: scenario_000\nmvp_sp: 0\npilot_sp: 10\nobjectives:\n  - id: win\n    label: Win\n    sp: 100\n---\n# Raid - Outcome\n")
	fake := &fakeMekBay{hangar: startingHangar()}
	store, err := storage.OpenSQLite(t.TempDir() + "/nohangar.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB().Close() })
	srv := newTestServerAt(t, root, store, fake)
	ctx := context.Background()
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"wolfpack2026xxxx"}}, nil, "").Cookies()[0]
	id := playthroughID("wolfpack2026xxxx")
	post(t, srv, "/api/account", url.Values{"account": {"Wolf Pack"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startForm(goodHangar, "Alrek", "Katarina"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	if err := store.SaveMekBayOperation(ctx, id, "refusalwar", "scenario_000", storage.MekBayOperation{OpForInstance: "opfor", OperationID: "op-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().Exec(`UPDATE campaign_runs SET hangar = ''`); err != nil {
		t.Fatal(err)
	}
	before, _, _ := store.Run(ctx, id, "refusalwar")
	b, _ := json.Marshal(content.OutcomeInputs{Mission: map[string]any{"win": true}})
	res := post(t, srv, "/api/campaign/scenario-outcome/commit", url.Values{"campaign": {"refusalwar"}, "scenario": {"scenario_000"}, "inputs": {string(b)}}, cookie, srv.URL)
	if res.StatusCode != http.StatusNoContent {
		msg, _ := io.ReadAll(res.Body)
		t.Fatalf("commit: %d %s", res.StatusCode, msg)
	}
	if done, _ := store.Completions(ctx, id, "refusalwar"); !done["scenario_000"] {
		t.Errorf("the mission is completed: %v", done)
	}
	if after, _, _ := store.Run(ctx, id, "refusalwar"); after.Warchest != before.Warchest+100 {
		t.Errorf("the outcome is applied: %d, was %d", after.Warchest, before.Warchest)
	}
	// The battle is still read (its crews' hits wound the pilots), but nothing is written back: the campaign has no hangar to write it into.
	if _, err := store.Hangar(ctx, id, "refusalwar"); !errors.Is(err, storage.ErrNoHangar) {
		t.Errorf("a hangar was written: %v", err)
	}
}
