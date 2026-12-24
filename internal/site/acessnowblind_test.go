package site

import (
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// A Snowblind force plays its book: a sortie's Reconnaissance options are ticked when it starts (priced by the book, their keywords granted when it is
// completed), an objective that counts earns by the count, 04's two primaries are alternatives (one met), and its allied convoy is built as a friendly force.
func TestAcesSnowblindSorties(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"snowblind2026xxx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Ice Wolves"}}, cookie, srv.URL)
	units := []string{"BMMadCat_Prime"}
	for i := 0; i < 7; i++ {
		units = append(units, "SVSaviorRepairVehicle")
	}
	code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Thule Watch", "campaign": "snowblind", "pvLevel": "standard", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
		"units":  units}, cookie, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, text)
	}
	var created struct{ ID, URL string }
	_ = json.Unmarshal([]byte(text), &created)
	var setup struct{ Units []hangarUnitView }
	_ = json.Unmarshal([]byte(body(t, srv, "/api/aces/sortie/setup?force="+created.ID, cookie)), &setup)
	wolfID := setup.Units[0].ID

	// 01's page lists its reconnaissance, its objectives (Light Touch counting 'Mechs) and its opposing force, and gives the Start dialog the option.
	page := body(t, srv, created.URL+"01/", cookie)
	for _, want := range []string{`id="sortie-recon"`, "Hold Back and Watch", "(read 01-Z)", "Free", "for each enemy &#39;Mech allowed to withdraw", "150 SP each", "Trial of Refusal",
		`data-sortie-recon="[{&#34;i&#34;:0,&#34;label&#34;:&#34;Hold Back and Watch&#34;`} {
		if !strings.Contains(page, want) {
			t.Errorf("01's page lacks %q", want)
		}
	}
	if strings.Contains(page[strings.Index(page, `id="sortie-recon"`):strings.Index(page, `id="sortie-objectives"`)], "Delay") {
		t.Error("01's reconnaissance names the keyword 01-Z grants")
	}
	// A link from before sorties had two digits leads to the same sortie's page.
	if res := get(t, srv, created.URL+"001/", cookie); res.StatusCode != http.StatusOK || res.Request.URL.Path != created.URL+"01/" {
		t.Errorf("the old link: %d at %s", res.StatusCode, res.Request.URL.Path)
	}
	start := func(number string, extra url.Values) {
		t.Helper()
		form := url.Values{"force": {created.ID}, "sortie_number": {number}, "sortie_name": {"x"}, "book_pv": {"1"}, "players": {"1"}, "p1_units": {wolfID},
			"p1_assign_unit": {wolfID}, "p1_assign_pilot": {"Steve"}, "recon": {"999"}}
		for k, v := range extra {
			form[k] = v
		}
		if res := post(t, srv, "/api/aces/sortie/start", form, cookie, srv.URL); res.StatusCode != http.StatusOK {
			t.Fatalf("launch %s: %d", number, res.StatusCode)
		}
	}
	// An option taken twice, or one the force can't take, is refused.
	for _, picks := range [][]string{{"0", "0"}, {"0:2"}, {"5"}} {
		if res := post(t, srv, "/api/aces/sortie/start", url.Values{"force": {created.ID}, "sortie_number": {"1"}, "sortie_name": {"x"}, "book_pv": {"1"}, "players": {"1"},
			"p1_units": {wolfID}, "p1_assign_unit": {wolfID}, "p1_assign_pilot": {"Steve"}, "recon_pick": picks}, cookie, srv.URL); res.StatusCode != http.StatusBadRequest {
			t.Errorf("recon %v: %d", picks, res.StatusCode)
		}
	}
	start("1", url.Values{"recon_pick": {"0"}})
	var rep acesReport
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie).Body).Decode(&rep)
	if rep.Recon != 0 || len(rep.Grants) != 1 || rep.Grants[0] != "Delay" || len(rep.Objectives) != 2 || rep.Objectives[1].EachSP != 150 || !rep.Objectives[0].Primary {
		t.Fatalf("01's report: recon %d, grants %v, objectives %+v", rep.Recon, rep.Grants, rep.Objectives)
	}
	steve := ""
	for _, p := range rep.Pilots {
		if p.Callsign == "Steve" {
			steve = p.ID
		}
	}
	complete := func(req map[string]any) (int, string) {
		req["force"], req["playedOn"], req["mvp"] = created.ID, "2026-12-06", steve
		req["units"] = map[string]any{wolfID: map[string]string{"damage": ""}}
		return postJSON(t, srv, "/api/aces/sortie/complete", req, cookie, srv.URL)
	}
	// End the Trial (1,200) and Light Touch for two 'Mechs (300). Hold Back and Watch grants Delay.
	code, text = complete(map[string]any{"objectives": []int{0, 1}, "counts": map[string]int{"1": 2}})
	if code != http.StatusOK {
		t.Fatalf("complete 01: %d %s", code, text)
	}
	var done acesForceView
	_ = json.Unmarshal([]byte(text), &done)
	so := done.Sorties[len(done.Sorties)-1]
	if so.Log.Primary+so.Log.Other != 1500 || so.Keywords != "Delay" || so.Log.Recon != 0 {
		t.Errorf("01 completed: %+v", so)
	}

	// 04: its convoy is listed as the allied force, its primaries as alternatives; it is built as a friendly force of its own.
	page = body(t, srv, created.URL+"04/", cookie)
	for _, want := range []string{"Allied force", "Joiner Convoy", "Denier Strike Team", "Primary", "Try to contact the Joiner VIP", "60 SP"} {
		if !strings.Contains(page, want) {
			t.Errorf("04's page lacks %q", want)
		}
	}
	// Until it is completed, the page keeps what only its waypoints and outcome reveal: 04-N's objective and the keywords its objectives grant.
	for _, spoiler := range []string{"Capture the Convoy", "Primary – choose one", "Joiner-1", "Safe"} {
		if strings.Contains(page, spoiler) {
			t.Errorf("04's page shows %q before it is completed", spoiler)
		}
	}
	start("4", url.Values{"recon_pick": {"0"}})
	battle := fake.battles[len(fake.battles)-1]
	if a := battle.Allies; a.Name != "Joiner Convoy - Sortie 04: Powder Keg" || len(a.Groups) != 1 || len(a.Groups[0].Units) != 3 || len(battle.OpFor.Draft.Groups) != 2 {
		t.Errorf("04's allies %+v, OpFor %+v", a, battle.OpFor.Draft.Groups)
	}
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie).Body).Decode(&rep)
	if rep.Recon != 60 {
		t.Errorf("04's reconnaissance: %d", rep.Recon)
	}
	if code, text := complete(map[string]any{"objectives": []int{0, 1}}); code != http.StatusBadRequest || !strings.Contains(text, "primary") {
		t.Errorf("both primaries met: %d %s", code, text)
	}
	if code, text := complete(map[string]any{"objectives": []int{0}, "counts": map[string]int{"0": 2}}); code != http.StatusBadRequest {
		t.Errorf("a count for an objective that counts nothing: %d %s", code, text)
	}
	// Capture the Convoy (1,350) and Smooth Ride for one vehicle (150): Denier-1 and Safe.
	code, text = complete(map[string]any{"objectives": []int{1, 2}, "counts": map[string]int{"2": 1}})
	if code != http.StatusOK {
		t.Fatalf("complete 04: %d %s", code, text)
	}
	_ = json.Unmarshal([]byte(text), &done)
	so = done.Sorties[len(done.Sorties)-1]
	if so.Log.Primary+so.Log.Other != 1500 || so.Keywords != "Denier-1, Safe" || so.Log.Recon != 60 {
		t.Errorf("04 completed: %+v", so)
	}
	// Completed, its page shows them.
	page = body(t, srv, created.URL+"04/", cookie)
	for _, want := range []string{"Capture the Convoy (04-N)", "Primary – choose one", "Joiner-1", "Denier-1", "Safe"} {
		if !strings.Contains(page, want) {
			t.Errorf("04's page, completed, lacks %q", want)
		}
	}
	page = body(t, srv, created.URL, cookie)
	for _, want := range []string{"Delay", "Denier-1", "Safe", `href="` + created.URL + `07/"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the overview after 04 lacks %q", want)
		}
	}

	// 08's Denier-1 is our correction to the book: marked and explained in Complete sortie and, once completed, on its page, not before.
	if page = body(t, srv, created.URL+"08/", cookie); strings.Contains(page, "Our correction") || strings.Contains(page, "Denier-1*") {
		t.Error("08's page gives its correction away before it is completed")
	}
	start("8", nil)
	rep = acesReport{}
	_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+created.ID, cookie).Body).Decode(&rep)
	if len(rep.Grants) != 1 || rep.Grants[0] != "Denier-1" || len(rep.Corrections) != 1 || rep.Corrections[0].Grant != "Denier-1" || !strings.Contains(rep.Corrections[0].Text, "p. 77") {
		t.Errorf("08's report: grants %v, corrections %+v", rep.Grants, rep.Corrections)
	}
	if code, text = complete(map[string]any{"objectives": []int{0}}); code != http.StatusOK {
		t.Fatalf("complete 08: %d %s", code, text)
	}
	page = html.UnescapeString(body(t, srv, created.URL+"08/", cookie))
	for _, want := range []string{"Denier-1*", "* Our correction.", "Unlocked by Denier 2+<"} {
		if !strings.Contains(page, want) {
			t.Errorf("08's page, completed, lacks %q", want)
		}
	}
	// 10's way on to 17 is corrected: its branch is the one marked.
	start("10", nil)
	if code, text = complete(map[string]any{"objectives": []int{0}}); code != http.StatusOK {
		t.Fatalf("complete 10: %d %s", code, text)
	}
	page = html.UnescapeString(body(t, srv, created.URL+"10/", cookie))
	if !strings.Contains(page, "Locked: needs Pirate-Hunter 1+*<") || strings.Count(page, "* Our correction.") != 1 || strings.Contains(page, "Denier-2*") {
		t.Error("10's page doesn't mark its corrected branch, and only it")
	}
}

// 18's two opposing forces are built into one enemy force, the second's groups named after it.
func TestAcesSecondOpForGroups(t *testing.T) {
	b, _ := aces.BookFor("snowblind")
	so, _ := b.Sortie("18")
	d := acesOpForDraft(so, "Sortie 18: Dual Tasking", nil, nil)
	if len(d.Groups) != 2 || d.Groups[0].Name != "OpFor" || d.Groups[1].Name != "Joiner Cavalry Star" || len(d.Groups[0].Units) != 6 || len(d.Groups[1].Units) != 5 ||
		!d.Groups[1].Units[0].Commander || !d.Groups[0].Units[0].Commander {
		t.Errorf("18's OpFor: %+v", d.Groups)
	}
	if a := acesAlliesDraft(so, "x", nil, nil); len(a.Groups) != 0 {
		t.Errorf("18 has no allies: %+v", a)
	}
	// 18-Y (DISARM): the Fire Moth G starts with a Weapon Hit, the Nova Cat Prime with 2 armor lost.
	d = acesOpForDraft(so, "x", aces.Held{"disarm": 1}, map[int]int{2: 1})
	damaged := map[string]mekbay.UnitDraft{}
	for _, u := range d.Groups[1].Units {
		if u.ArmorLost > 0 || len(u.Crits) > 0 {
			damaged[u.Unit] = u
		}
	}
	if len(damaged) != 2 || damaged["BMNovaCat_Prime"].ArmorLost != 2 || !damaged["BMNovaCat_Prime"].Commander || len(damaged["BMDasher_G"].Crits) != 1 {
		t.Errorf("18-Y's starting damage: %+v", d.Groups[1].Units)
	}
	// 05-W: the players side with the Deniers, built on their side; the Joiners alone oppose them.
	s05, _ := b.Sortie("05")
	opfor, allies := acesOpForDraft(s05, "x", nil, map[int]int{0: 1}), acesAlliesDraft(s05, "x", nil, map[int]int{0: 1})
	if len(opfor.Groups) != 1 || len(opfor.Groups[0].Units) != 3 || len(allies.Groups) != 1 || allies.Groups[0].Name != "Deniers" || len(allies.Groups[0].Units) != 4 {
		t.Errorf("05-W: OpFor %+v, allies %+v", opfor.Groups, allies.Groups)
	}
	// 05-Y: both oppose them.
	if opfor := acesOpForDraft(s05, "x", nil, map[int]int{2: 1}); len(opfor.Groups) != 2 {
		t.Errorf("05-Y: %+v", opfor.Groups)
	}
}

// A Snowblind pilot may start with one of Snowblind's Edge abilities; a Scouring Sands pilot may not. Each campaign's page offers its own list.
func TestAcesSnowblindAbilities(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"snowabilities26x"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Ice Wolves"}}, cookie, srv.URL)
	units := []string{"BMMadCat_Prime"}
	for i := 0; i < 7; i++ {
		units = append(units, "SVSaviorRepairVehicle")
	}
	create := func(campaign, ability string) (int, string) {
		return postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Thule Watch", "campaign": campaign, "pvLevel": "standard", "spLevel": "standard",
			"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 90, "edge_abilities": 60}, "abilities": []string{ability}},
				{"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
			"units": units}, cookie, srv.URL)
	}
	if code, text := create("scouring_sands", "finisher"); code != http.StatusBadRequest || !strings.Contains(text, "Edge ability") {
		t.Errorf("a Scouring Sands pilot with Finisher: %d %s", code, text)
	}
	// Coolant Flush is for BattleMech pilots only: Mario, a combat vehicle pilot, can't start with it.
	if code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Thule Watch", "campaign": "snowblind", "pvLevel": "standard", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}},
			{"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 90, "edge_abilities": 60}, "abilities": []string{"coolant_flush"}}},
		"units": units}, cookie, srv.URL); code != http.StatusBadRequest || !strings.Contains(text, "BattleMech") {
		t.Errorf("a combat vehicle pilot with Coolant Flush: %d %s", code, text)
	}
	code, text := create("snowblind", "finisher")
	if code != http.StatusOK {
		t.Fatalf("a Snowblind pilot with Finisher: %d %s", code, text)
	}
	var created struct{ URL string }
	_ = json.Unmarshal([]byte(text), &created)
	if page := body(t, srv, created.URL+"manage/", cookie); !strings.Contains(page, "Finisher") {
		t.Error("the force's page doesn't name Steve's Finisher")
	}
	for campaign, want := range map[string]bool{"snowblind": true, "scouring_sands": false} {
		page := body(t, srv, "/aces/"+campaign+"/", cookie)
		m := regexp.MustCompile(`data-setup="([^"]*)"`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("%s's page has no setup", campaign)
		}
		var setup struct{ Pickable []string }
		_ = json.Unmarshal([]byte(html.UnescapeString(m[1])), &setup)
		if got := slices.Contains(setup.Pickable, "finisher"); got != want || !slices.Contains(setup.Pickable, "nimble") {
			t.Errorf("%s's page offers %v", campaign, setup.Pickable)
		}
	}
}

// Snowblind's start rules, played through the API: 05 must take exactly one Reconnaissance option, which ticks its primary to begin with; 18-Z's
// reinforcements are built on the players' side; the Bearslayer's Kingfisher D claimed as salvage joins the roster, its repairs on the log, and leaves it if
// the sortie is undone; 06 fails at 8 destroyed buildings; 12's Scout needs a unit with RCN.
func TestAcesSnowblindStartRules(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"snowrules2026xxx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Ice Wolves"}}, cookie, srv.URL)
	newForce := func() (string, string, string) {
		units := []string{"BMMadCat_Prime"}
		for i := 0; i < 7; i++ {
			units = append(units, "SVSaviorRepairVehicle")
		}
		code, text := postJSON(t, srv, "/api/aces/force", map[string]any{"name": "Thule Watch", "campaign": "snowblind", "pvLevel": "standard", "spLevel": "standard",
			"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
			"units":  units}, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("create: %d %s", code, text)
		}
		var created struct{ ID, URL string }
		_ = json.Unmarshal([]byte(text), &created)
		var setup struct{ Units []hangarUnitView }
		_ = json.Unmarshal([]byte(body(t, srv, "/api/aces/sortie/setup?force="+created.ID, cookie)), &setup)
		return created.ID, created.URL, setup.Units[0].ID
	}
	logByHand := func(id string, number int) {
		t.Helper()
		if code, text := postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": id, "playedOn": "2026-12-06", "number": number, "name": "Sortie", "win": true, "primary": 1000}, cookie, srv.URL); code != http.StatusOK {
			t.Fatalf("log %02d: %d %s", number, code, text)
		}
	}
	start := func(id, wolf, number string, picks ...string) int {
		t.Helper()
		form := url.Values{"force": {id}, "sortie_number": {number}, "sortie_name": {"x"}, "book_pv": {"1"}, "players": {"1"}, "p1_units": {wolf},
			"p1_assign_unit": {wolf}, "p1_assign_pilot": {"Steve"}, "recon_pick": picks}
		return post(t, srv, "/api/aces/sortie/start", form, cookie, srv.URL).StatusCode
	}
	report := func(id string) acesReport {
		var rep acesReport
		_ = json.NewDecoder(get(t, srv, "/api/aces/sortie/report?force="+id, cookie).Body).Decode(&rep)
		return rep
	}
	complete := func(id, wolf string, req map[string]any) (int, acesForceView) {
		t.Helper()
		rep := report(id)
		steve := ""
		for _, p := range rep.Pilots {
			if p.Callsign == "Steve" {
				steve = p.ID
			}
		}
		req["force"], req["playedOn"], req["mvp"] = id, "2026-12-06", steve
		req["units"] = map[string]any{wolf: map[string]string{"damage": ""}}
		code, text := postJSON(t, srv, "/api/aces/sortie/complete", req, cookie, srv.URL)
		var f acesForceView
		_ = json.Unmarshal([]byte(text), &f)
		if code != http.StatusOK {
			t.Logf("complete: %s", text)
		}
		return code, f
	}

	a, aURL, wolf := newForce()
	fake.battleUnits = map[string]map[string]any{wolf: {"id": wolf, "state": map[string]any{"armor": []any{0.0, 0.0}}}}
	logByHand(a, 1)
	if page := body(t, srv, aURL+"05/", cookie); !strings.Contains(page, "Take exactly one of these.") || !strings.Contains(page, `data-sortie-recon-one="1"`) {
		t.Error("05's page and dialog say to take exactly one option")
	}
	if code := start(a, wolf, "5"); code != http.StatusBadRequest {
		t.Errorf("05 with no option: %d", code)
	}
	if code := start(a, wolf, "5", "0", "1"); code != http.StatusBadRequest {
		t.Errorf("05 with two options: %d", code)
	}
	if code := start(a, wolf, "5", "2"); code != http.StatusOK {
		t.Fatalf("05 claiming the depot: %d", code)
	}
	if rep := report(a); len(rep.Preset) != 1 || rep.Objectives[rep.Preset[0]].Label != "Seize the Supplies (05-Y)" {
		t.Errorf("05's preset primary: %v", rep.Preset)
	}
	if code, f := complete(a, wolf, map[string]any{"objectives": []int{2}, "counts": map[string]int{"2": 3}}); code != http.StatusOK || f.Sorties[len(f.Sorties)-1].Keywords != "Stockpile" {
		t.Fatalf("05 completed: %d %+v", code, f.Sorties)
	}
	for _, n := range []int{7, 13, 15} {
		logByHand(a, n)
	}
	// 18 with Request Additional Forces (18-Z): two Elemental Points and a Rime Otter on the players' side.
	if code := start(a, wolf, "18", "3"); code != http.StatusOK {
		t.Fatalf("18: %d", code)
	}
	battle := fake.battles[len(fake.battles)-1]
	if g := battle.Allies.Groups; len(g) != 1 || g[0].Name != "Reinforcements" || len(g[0].Units) != 3 {
		t.Errorf("18's reinforcements: %+v", battle.Allies)
	}
	if g := battle.OpFor.Draft.Groups; len(g) != 2 || g[1].Name != "Joiner Cavalry Star" {
		t.Errorf("18's two opposing forces: %+v", g)
	}
	rep := report(a)
	if len(rep.Results) != 2 || rep.Results[1].Salvage != "Kingfisher D" || rep.Results[1].SalvageHalf != 8 {
		t.Fatalf("18's results: %+v", rep.Results)
	}
	before := len(body(t, srv, "/api/aces/sortie/setup?force="+a, cookie))
	code, f := complete(a, wolf, map[string]any{"objectives": []int{0}, "results": []int{1}})
	if code != http.StatusOK {
		t.Fatalf("18 completed: %d", code)
	}
	if so := f.Sorties[len(f.Sorties)-1]; so.Log.Destroyed != 8 {
		t.Errorf("18's log repairs the Kingfisher as destroyed (size 4): %+v", so.Log)
	}
	kingfishers := func(f acesForceView) int {
		n := 0
		for _, u := range f.Units {
			if u.Unit == "BMKingfisher_D" && !u.Lost {
				n++
			}
		}
		return n
	}
	if kingfishers(f) != 1 {
		t.Errorf("the Kingfisher joins the roster: %d", kingfishers(f))
	}
	if code, text := postJSON(t, srv, "/api/aces/sorties/undo", map[string]any{"force": a}, cookie, srv.URL); code != http.StatusOK {
		t.Fatalf("undo: %d %s", code, text)
	} else {
		_ = json.Unmarshal([]byte(text), &f)
	}
	if kingfishers(f) != 0 || len(body(t, srv, "/api/aces/sortie/setup?force="+a, cookie)) != before {
		t.Errorf("undone, the Kingfisher leaves the roster: %d", kingfishers(f))
	}

	// 19's two more cards (19-Z) can't be taken without the Air Support they add to.
	c, _, wolfC := newForce()
	for _, n := range []int{1, 6, 7, 14, 16} {
		logByHand(c, n)
	}
	if code := start(c, wolfC, "19", "2"); code != http.StatusBadRequest {
		t.Errorf("19's two more cards alone: %d", code)
	}
	if code := start(c, wolfC, "19", "2", "1"); code != http.StatusOK {
		t.Errorf("19's Air Support with two more cards: %d", code)
	}
	if rep := report(c); rep.Recon != 300 {
		t.Errorf("19's reconnaissance: %d SP", rep.Recon)
	}

	// 17's scouts (17-V) can be rescued only when the Scout option sent them.
	for _, scouted := range []bool{false, true} {
		d, _, wolfD := newForce()
		fake.battleUnits = map[string]map[string]any{wolfD: {"id": wolfD, "state": map[string]any{"armor": []any{0.0, 0.0}}}}
		for _, n := range []int{1, 6, 9, 12} {
			logByHand(d, n)
		}
		picks, want, keywords := []string{}, http.StatusBadRequest, ""
		if scouted {
			picks, want, keywords = []string{"3"}, http.StatusOK, "Pirate-Hunter-1, Plans, Scouts"
		}
		if code := start(d, wolfD, "17", picks...); code != http.StatusOK {
			t.Fatalf("17: %d", code)
		}
		if rep := report(d); len(rep.Results) != 1 || rep.Results[0].Closed == scouted {
			t.Errorf("17's results, scouted %v: %+v", scouted, rep.Results)
		}
		if code, f := complete(d, wolfD, map[string]any{"objectives": []int{0}, "results": []int{0}}); code != want || (scouted && f.Sorties[len(f.Sorties)-1].Keywords != keywords) {
			t.Errorf("17's scouts rescued, scouted %v: %d %+v", scouted, code, f.Sorties)
		}
	}

	b, _, wolfB := newForce()
	fake.battleUnits = map[string]map[string]any{wolfB: {"id": wolfB, "state": map[string]any{"armor": []any{0.0, 0.0}}}}
	logByHand(b, 1)
	if code := start(b, wolfB, "6"); code != http.StatusOK {
		t.Fatalf("06: %d", code)
	}
	// 8 destroyed buildings fail the sortie, whatever the box says.
	if code, f := complete(b, wolfB, map[string]any{"objectives": []int{0}, "counts": map[string]int{"0": 8}}); code != http.StatusOK || f.Sorties[len(f.Sorties)-1].Win {
		t.Errorf("06 with 8 buildings destroyed: %d %+v", code, f.Sorties[len(f.Sorties)-1])
	}
	if code := start(b, wolfB, "6"); code != http.StatusOK {
		t.Fatalf("06 replayed: %d", code)
	}
	if code, f := complete(b, wolfB, map[string]any{"objectives": []int{0}, "counts": map[string]int{"0": 2}}); code != http.StatusOK || !f.Sorties[len(f.Sorties)-1].Win {
		t.Fatalf("06 with 2 buildings destroyed: %d", code)
	}
	logByHand(b, 9)
	// 12's Scout needs a unit with RCN: the Timber Wolf has none.
	if code := start(b, wolfB, "12", "0"); code != http.StatusBadRequest {
		t.Errorf("12's Scout without an RCN unit: %d", code)
	}
	if code := start(b, wolfB, "12"); code != http.StatusOK {
		t.Errorf("12 without the Scout: %d", code)
	}
}

// A named pilot's service record: each logged sortie they were on the force for, newest first; a digital import carries it into the new force, its lines
// marked with the force they were in.
func TestAcesServiceRecord(t *testing.T) {
	srv, _ := newMekBayTestServer(t, &fakeMekBay{hangar: startingHangar()})
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"servicerec2026xx"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Ice Wolves"}}, cookie, srv.URL)
	units := []string{"BMMadCat_Prime"}
	for i := 0; i < 7; i++ {
		units = append(units, "SVSaviorRepairVehicle")
	}
	create := func(req map[string]any) acesForceView {
		t.Helper()
		code, text := postJSON(t, srv, "/api/aces/force", req, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("create: %d %s", code, text)
		}
		var created struct{ ID, URL string }
		_ = json.Unmarshal([]byte(text), &created)
		// A Custom force's page embeds its view (data-force).
		m := regexp.MustCompile(`data-force="([^"]*)"`).FindStringSubmatch(body(t, srv, created.URL, cookie))
		if m == nil {
			t.Fatal("the force's page embeds no force")
		}
		var f acesForceView
		_ = json.Unmarshal([]byte(html.UnescapeString(m[1])), &f)
		return f
	}
	first := create(map[string]any{"name": "Desert Rats", "campaign": "custom", "pvLevel": "standard", "spLevel": "standard",
		"pilots": []map[string]any{{"callsign": "Steve", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Mario", "type": "CV", "sp": map[string]int{"skill": 150}}},
		"units":  units})
	steve, mario := first.Pilots[0].ID, first.Pilots[1].ID
	logSortie := func(force string, number int, awards []map[string]any) acesForceView {
		t.Helper()
		code, text := postJSON(t, srv, "/api/aces/sorties", map[string]any{"force": force, "playedOn": "2026-12-06", "number": number, "name": "Raid", "win": true, "primary": 1000, "awards": awards}, cookie, srv.URL)
		if code != http.StatusOK {
			t.Fatalf("log: %d %s", code, text)
		}
		var f acesForceView
		_ = json.Unmarshal([]byte(text), &f)
		return f
	}
	f := logSortie(first.ID, 1, []map[string]any{{"pilot": steve, "sp": 100, "played": true, "mvp": true}, {"pilot": mario, "sp": 50}})
	f = logSortie(first.ID, 2, []map[string]any{{"pilot": steve, "sp": 80, "played": true, "wounded": true}, {"pilot": mario, "sp": 80, "played": true}})
	rec := f.Service[steve]
	if len(rec) != 2 || rec[0].Label != "Sortie 02: Raid" || !rec[0].Wounded || rec[1].SP != 120 || !rec[1].MVP || !rec[1].Played || rec[0].Campaign != "" {
		t.Fatalf("Steve's record: %+v", rec)
	}
	if m := f.Service[mario]; len(m) != 2 || m[1].Played {
		t.Errorf("Mario sat the first one out: %+v", m)
	}
	// Imported into another force, Steve brings his record, marked with the force it was in; a sortie there comes first.
	second := create(map[string]any{"name": "Snow Wolves", "campaign": "custom", "pvLevel": "standard", "spLevel": "standard", "import": "digital", "from": first.ID})
	var steve2 string
	for _, p := range second.Pilots {
		if p.Name == "Steve" {
			steve2 = p.ID
		}
	}
	f = logSortie(second.ID, 1, []map[string]any{{"pilot": steve2, "sp": 60, "played": true}})
	rec = f.Service[steve2]
	if len(rec) != 3 || rec[0].Campaign != "" || rec[1].Campaign != "Custom · Desert Rats" || rec[2].Label != "Sortie 01: Raid" || !rec[2].MVP {
		t.Errorf("Steve's record after the import: %+v", rec)
	}
}
