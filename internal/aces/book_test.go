package aces

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
)

// Scouring Sands' opposing forces come to the PV its book prints, at their crews' Skills, with the emplacements the site leaves out. Where they don't, the
// difference is listed: either a unit was entered wrong or the book's own total is off, to be settled from the book's page. Its data wasn't taken from the
// book, so this is the one check of its units there is.
func TestScouringSandsOpForPV(t *testing.T) {
	b, _ := BookFor("scouring_sands")
	const medium, heavy = 10, 15 // an emplacement card's PV
	emplacements := map[string]int{"03": 2 * heavy, "04": 4 * medium, "08": 2 * medium, "09": 2*heavy + 2*medium, "11": 4 * medium, "17": 4 * medium}
	// The book's total less ours. 16, 17 and 18 are each what a Thunderbolt IIC 2 would come to in place of the Thunderbolt IIC, and 09 a Howler 6 in place of
	// the Howler.
	differs := map[string]int{"05": -22, "07": -26, "09": 4, "10": 34, "16": -7, "17": -7, "18": -7, "19": 16}
	pv := func(u OpForUnit) int {
		cu, ok := catalog.ByName(u.Unit)
		if !ok {
			t.Fatalf("no unit %s", u.Unit)
		}
		// Each Skill point better than 4 adds 1 PV, and 1 more for every 5 PV from 8 up.
		step := 1
		if cu.PV > 7 {
			step += (cu.PV - 3) / 5
		}
		return (cu.PV + (4-u.SkillOrDefault())*step) * u.Count
	}
	for _, s := range b.Sorties {
		held := Held{}
		if s.ID == "19" {
			held["sendoff"] = 1 // its printed total leaves out the Thunderbolt that joins without Sendoff; 11's counts the Bane that joins without Hidden Raid
		}
		got := emplacements[s.ID]
		for _, u := range s.OpFor.UnitsFor(held) {
			got += pv(u)
		}
		if s.OpFor.PV-got != differs[s.ID] {
			t.Errorf("%s: the units come to %d PV and the book prints %d, a difference of %d, not %d", s.ID, got, s.OpFor.PV, s.OpFor.PV-got, differs[s.ID])
		}
	}
}

// An objective whose SP we don't have earns what the players enter, and can't also have an SP of its own.
func TestObjectiveSPFromBook(t *testing.T) {
	b, _ := BookFor("scouring_sands")
	s, _ := b.Sortie("14")
	if o := s.Objectives[1]; !o.SPFromBook || o.Earned(600) != 600 || o.Earned(0) != 0 { // 600 is what a paper log of 14 has
		t.Errorf("14's secondary: %+v", o)
	}
	if s, _ := b.Sortie("04"); len(s.Primaries()) != 2 {
		t.Errorf("04's primaries are alternatives: %v", s.Primaries())
	}
	for _, bad := range []string{", sp: 100", ", each: {sp: 5, of: unit}"} {
		if _, err := parseBook([]byte(`{id: x, openings: [{label: a, to: "01"}], sorties: [{id: "01", title: T, force_pv: 100, finale: true, objectives: [{label: O, sp_from_book: true` + bad + `}]}]}`)); err == nil || !strings.Contains(err.Error(), "from the book") {
			t.Errorf("sp_from_book with %s: %v", bad, err)
		}
	}
}

// Scouring Sands' book loads and checks out: 21 sorties, three openings, every route meeting at 10 and ending at a finale.
func TestScouringSandsBook(t *testing.T) {
	b, ok := BookFor("scouring_sands")
	if !ok {
		t.Fatal("no Scouring Sands book")
	}
	if len(b.Sorties) != 21 || len(b.Openings) != 3 || b.Theater != "Apolakkia" || b.StartingWarchest != 400 {
		t.Fatalf("the book: %d sorties, %d openings, %q, %d SP", len(b.Sorties), len(b.Openings), b.Theater, b.StartingWarchest)
	}
	if s, _ := b.Sortie("04"); s.Title != "Tunnel Raid" || s.ForcePV != 240 || s.PilotSPCap != 80 || len(s.Objectives) != 3 || s.Objectives[0].Grants[0] != "recovered" {
		t.Errorf("sortie 04: %+v", s)
	}
	// Every route from every opening reaches 10, then a finale.
	var walk func(id string, seen10 bool, path []string)
	paths := 0
	walk = func(id string, seen10 bool, path []string) {
		s, ok := b.Sortie(id)
		if !ok {
			t.Fatalf("no sortie %s on %v", id, path)
		}
		path = append(path, id)
		seen10 = seen10 || id == "10"
		if s.Finale {
			paths++
			if !seen10 {
				t.Errorf("a route skips 10: %v", path)
			}
			return
		}
		for _, br := range s.Branches {
			walk(br.To, seen10, path)
		}
	}
	for _, o := range b.Openings {
		walk(o.To, false, nil)
	}
	if paths == 0 {
		t.Fatal("no route ends")
	}
	if _, ok := BookFor("custom"); ok {
		t.Error("Custom is free-form")
	}
}

// What a force can play: the openings, then the open branches of its last completed sortie, by the keywords it holds.
func TestBookAvailable(t *testing.T) {
	b, _ := BookFor("scouring_sands")
	if got := keys(b.Available(nil, nil)); got != "01,02,03" {
		t.Errorf("at the start: %s", got)
	}
	done := map[string]bool{"01": true, "04": true}
	if got := keys(b.Available(done, Held{"hidden_raid": 1})); got != "01,04,08" {
		t.Errorf("after 04 without the supplies: %s", got)
	}
	if got := keys(b.Available(done, Held{"recovered": 1})); got != "01,04,07,08" {
		t.Errorf("after 04 with them: %s", got)
	}
	done = map[string]bool{"03": true, "06": true, "07": true, "10": true, "12": true, "15": true}
	if got := keys(b.Available(done, Held{"artillery": 1})); got != "03,06,07,10,12,15,18" {
		t.Errorf("after 15 with artillery: %s", got)
	}
	if got := keys(b.Available(done, nil)); got != "03,06,07,10,12,15,19" {
		t.Errorf("after 15 without: %s", got)
	}
}

// A book that breaks its rules is refused.
func TestParseBookRefusesBrokenBooks(t *testing.T) {
	base := "id: x\nkeywords: [{id: k, name: K}]\nopenings: [{label: Go, to: \"01\"}]\nsorties:\n"
	for name, body := range map[string]string{
		"unknown field":          "  - {id: \"01\", title: A, force_pv: 100, finale: true, colour: red}\n",
		"branch to nowhere":      "  - {id: \"01\", title: A, force_pv: 100, branches: [{label: On, to: \"09\"}]}\n",
		"branch backwards":       "  - {id: \"01\", title: A, force_pv: 100, branches: [{label: On, to: \"02\"}]}\n  - {id: \"02\", title: B, force_pv: 100, branches: [{label: Back, to: \"01\"}]}\n",
		"unregistered keyword":   "  - {id: \"01\", title: A, force_pv: 100, finale: true, grants: [nope]}\n",
		"tested, never granted":  "  - {id: \"01\", title: A, force_pv: 100, branches: [{label: On, to: \"02\", requires: k}]}\n  - {id: \"02\", title: B, force_pv: 100, finale: true}\n",
		"leads nowhere":          "  - {id: \"01\", title: A, force_pv: 100}\n",
		"plain keyword counted":  "  - {id: \"01\", title: A, force_pv: 100, finale: true, grants: [k-2]}\n",
		"each counting nothing":  "  - {id: \"01\", title: A, force_pv: 100, finale: true, objectives: [{label: O, sp: 0, each: {sp: 100}}]}\n",
		"recon with negative SP": "  - {id: \"01\", title: A, force_pv: 100, finale: true, recon: [{label: R, sp: -5}]}\n",
		"recon needs unknown":    "  - {id: \"01\", title: A, force_pv: 100, finale: true, recon: [{label: R, sp: 5, requires: [nope]}]}\n",
		"recon after nothing":    "  - {id: \"01\", title: A, force_pv: 100, finale: true, recon: [{label: R, sp: 5, after: Q}]}\n",
		"result after nothing":   "  - {id: \"01\", title: A, force_pv: 100, finale: true, results: [{label: R, sp: 5, after: Q}]}\n",
		"empty result":           "  - {id: \"01\", title: A, force_pv: 100, finale: true, results: [{label: R}]}\n",
		"corrects no grant":      "  - {id: \"01\", title: A, force_pv: 100, finale: true, corrections: [{grant: k, text: T}]}\n",
		"corrects no branch":     "  - {id: \"01\", title: A, force_pv: 100, finale: true, corrections: [{branch: \"02\", text: T}]}\n",
		"correction of nothing":  "  - {id: \"01\", title: A, force_pv: 100, finale: true, corrections: [{text: T}]}\n",
	} {
		if _, err := parseBook([]byte(base + body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A branch stands for a force by its keyword conditions: always open with none, unlocked when they hold, locked when they don't. 10's outcomes are keywords,
// not objectives.
func TestBranchKind(t *testing.T) {
	b, _ := BookFor("scouring_sands")
	s4, _ := b.Sortie("04")
	if s4.Branches[0].Kind(nil) != BranchLocked || s4.Branches[0].Kind(Held{"recovered": 1}) != BranchUnlocked || s4.Branches[1].Kind(nil) != BranchAlways {
		t.Errorf("04's branches: %v %v %v", s4.Branches[0].Kind(nil), s4.Branches[0].Kind(Held{"recovered": 1}), s4.Branches[1].Kind(nil))
	}
	s15, _ := b.Sortie("15")
	if s15.Branches[1].Kind(nil) != BranchUnlocked || s15.Branches[1].Kind(Held{"artillery": 1}) != BranchLocked {
		t.Error("15's Defend Rhodes is open without Artillery, locked with it")
	}
	s10, _ := b.Sortie("10")
	if len(s10.Outcomes) != 3 || len(s10.Objectives) != 2 {
		t.Errorf("10: %d outcomes, %d objectives", len(s10.Outcomes), len(s10.Objectives))
	}
}

// A sortie's opposing force: units the catalog knows, each line's count (1 by default), Skill (4 by default, 0 to 8) and deployment, the commander, and the units
// a keyword adds (with the command, when the book says so).
func TestBookOpFor(t *testing.T) {
	base := "id: x\nkeywords: [{id: k, name: K}]\nopenings: [{label: Go, to: \"01\"}]\nsorties:\n  - id: \"01\"\n    title: A\n    force_pv: 100\n    finale: true\n    opfor:\n"
	b, err := parseBook([]byte(base + `      name: Probe
      pv: 213
      command_deck: MechWarrior
      starting_card: A
      units:
        - {unit: BMMadCat_Prime, skill: 3, deck: "Skirmisher[JMPS]", commander: true, pilot: Star Commander Maya}
        - {unit: SVSaviorRepairVehicle, count: 2, deploy: reserve}
      keyword:
        keyword: k
        if: lack
        takes_command: true
        units:
          - {unit: BMMadCat_Prime, commander: true, deploy: enters}
`))
	if err != nil {
		t.Fatal(err)
	}
	o := b.Sorties[0].OpFor
	if o.Name != "Probe" || o.PV != 213 || o.CommandDeck != "MechWarrior" || len(o.Units) != 2 || o.Units[0].SkillOrDefault() != 3 || !o.Units[0].Commander ||
		o.Units[1].Count != 2 || o.Units[1].DeployOf() != DeployReserve || o.Units[1].SkillOrDefault() != DefaultOpForSkill || o.Units[0].DeployOf() != DeployShown {
		t.Errorf("the OpFor: %+v", o)
	}
	// Lacking the keyword, its unit joins and takes the command; holding it, the force is its own.
	if u := o.UnitsFor(nil); len(u) != 3 || u[0].Commander || !u[2].Commander {
		t.Errorf("lacking k: %+v", u)
	}
	if u := o.UnitsFor(Held{"k": 1}); len(u) != 2 || !u[0].Commander {
		t.Errorf("holding k: %+v", u)
	}
	for name, units := range map[string]string{
		"an unknown unit":  "{unit: NotAMech}",
		"a Skill of 9":     "{unit: BMMadCat_Prime, skill: 9}",
		"a negative count": "{unit: BMMadCat_Prime, count: -1}",
		"an unknown field": "{unit: BMMadCat_Prime, group: Falcons}",
		"a bad deployment": "{unit: BMMadCat_Prime, deploy: flying}",
	} {
		if _, err := parseBook([]byte(base + "      units:\n        - " + units + "\n")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := parseBook([]byte(base + "      units: [{unit: BMMadCat_Prime}]\n      keyword: {keyword: nope, if: have, units: [{unit: BMMadCat_Prime}]}\n")); err == nil {
		t.Error("an unregistered keyword: accepted")
	}
	// Scouring Sands' own: 01's Probe, five units with the Rifleman commanding; 11 adds a Bane when the force lacks Hidden Raid.
	ss, _ := BookFor("scouring_sands")
	s1, _ := ss.Sortie("01")
	if s1.OpFor == nil || s1.OpFor.Name != "Probe" || s1.OpFor.PV != 213 || len(s1.OpFor.UnitsFor(nil)) != 4 || !s1.OpFor.Units[0].Commander {
		t.Errorf("01's OpFor: %+v", s1.OpFor)
	}
	s11, _ := ss.Sortie("11")
	if len(s11.OpFor.UnitsFor(nil)) != len(s11.OpFor.UnitsFor(Held{"hidden_raid": 1}))+1 {
		t.Error("11 adds a Bane without Hidden Raid")
	}
	for _, so := range ss.Sorties {
		if so.OpFor == nil {
			t.Errorf("sortie %s has no OpFor", so.ID)
		}
	}
}

// Snowblind's book loads and checks out: 20 sorties from three openings, every route ending at 18, 19 or 20; its counted keywords add up, and the branches
// test their totals after the sortie's own grants.
func TestSnowblindBook(t *testing.T) {
	b, ok := BookFor("snowblind")
	if !ok {
		t.Fatal("no Snowblind book")
	}
	if len(b.Sorties) != 20 || len(b.Openings) != 3 || b.Theater != "Thule" || b.StartingWarchest != 400 {
		t.Fatalf("the book: %d sorties, %d openings, %q, %d SP", len(b.Sorties), len(b.Openings), b.Theater, b.StartingWarchest)
	}
	var walk func(id string, path []string)
	ends := map[string]bool{}
	walk = func(id string, path []string) {
		s, ok := b.Sortie(id)
		if !ok {
			t.Fatalf("no sortie %s on %v", id, path)
		}
		if s.Finale {
			ends[id] = true
			return
		}
		for _, br := range s.Branches {
			walk(br.To, append(path, id))
		}
	}
	for _, o := range b.Openings {
		walk(o.To, nil)
	}
	if len(ends) != 3 || !ends["18"] || !ends["19"] || !ends["20"] {
		t.Errorf("the finales reached: %v", ends)
	}

	// Joiner keywords add up: 07's Joiner-1 and 11's Joiner-2 and 16's Joiner-4 make 7, enough for 19; 14's Joiner-2 and 16's alone, 6.
	held := Held{}
	for _, g := range []string{"joiner-1", "safe", "joiner-2"} {
		held.Add(g)
	}
	if held["joiner"] != 3 || !held.Has("joiner-2") || !held.Has("joiner-3") || held.Has("joiner-4") || !held.Has("safe") || held.Has("rescue") {
		t.Errorf("held: %v", held)
	}
	s16, _ := b.Sortie("16")
	held.Add("joiner-4")
	if !s16.Branches[0].Open(held) || s16.Branches[1].Open(held) {
		t.Errorf("16 with Joiner-7: %v", held)
	}
	if few := (Held{"joiner": 4}); s16.Branches[0].Open(few) || !s16.Branches[1].Open(few) {
		t.Error("16 with Joiner-4 goes to 20")
	}
	if b.KeywordName("joiner-2") != "Joiner-2" || b.CondName("joiner-5") != "Joiner 5+" || b.CondName("safe") != "Safe" || b.RequirementText(s16.Branches[1]) != "not with Joiner 5+" {
		t.Errorf("names: %q %q %q", b.KeywordName("joiner-2"), b.CondName("joiner-5"), b.RequirementText(s16.Branches[1]))
	}
	if got := strings.Join(b.HeldNames(Held{"safe": 1, "joiner": 3, "pirate_hunter": 2}), ", "); got != "Safe, Joiner-3, Pirate-Hunter-2" {
		t.Errorf("held names: %q", got)
	}

	// 07 offers 11 only with Joiner-2 and 12 only with Pirate-Hunter-1 or more.
	done := map[string]bool{"01": true, "04": true, "07": true}
	if got := keys(b.Available(done, Held{"joiner": 1})); got != "01,04,07,13,14" {
		t.Errorf("after 07 with Joiner-1: %s", got)
	}
	if got := keys(b.Available(done, Held{"joiner": 2, "pirate_hunter": 1})); got != "01,04,07,11,12,13,14" {
		t.Errorf("after 07 with Joiner-2 and Pirate-Hunter-1: %s", got)
	}

	// Reconnaissance: 14's air support costs 100 less with Safe; 11-X needs Safe, Rescue or Burned; 18's emplacements are bought up to three times.
	s14, _ := b.Sortie("14")
	if air := s14.Recon[1]; air.Cost(nil) != 200 || air.Cost(Held{"safe": 1}) != 100 {
		t.Errorf("14's air support: %d, %d with Safe", air.Cost(nil), air.Cost(Held{"safe": 1}))
	}
	s11, _ := b.Sortie("11")
	if x := s11.Recon[0]; x.Offered(nil) || !x.Offered(Held{"burned": 1}) || !s11.Recon[1].Offered(nil) {
		t.Error("11-X is offered with Safe, Rescue or Burned only")
	}
	s18, _ := b.Sortie("18")
	if e := s18.Recon[1]; e.Max != 3 || e.SP != 120 || e.Offered(nil) || !e.Offered(Held{"stockpile": 1}) {
		t.Errorf("18's emplacements: %+v", e)
	}
	if s18.OpFor2 == nil || s18.OpFor2.Name != "Joiner Cavalry Star" || len(s18.Forces()) != 2 {
		t.Errorf("18 fields two opposing forces: %+v", s18.OpFor2)
	}
	s04, _ := b.Sortie("04")
	if s04.Allies == nil || s04.Allies.StartingCard != "E" || len(s04.Forces()) != 2 {
		t.Errorf("04 has the Joiner convoy as allies: %+v", s04.Allies)
	}

	// Objectives: 04's two primaries are alternatives, its secondary counts vehicles; 08's secondary can go below 0, 06's primary can't.
	if p := s04.Primaries(); len(p) != 2 || p[0] != 0 || p[1] != 1 {
		t.Errorf("04's primaries: %v", p)
	}
	if s := s04.Objectives[2]; s.Earned(0) != 0 || s.Earned(3) != 450 {
		t.Errorf("04's Smooth Ride: %d, %d", s.Earned(0), s.Earned(3))
	}
	s08, _ := b.Sortie("08")
	if s := s08.Objectives[1]; s.Earned(0) != 600 || s.Earned(3) != -300 {
		t.Errorf("08's casualties: %d, %d", s.Earned(0), s.Earned(3))
	}
	s06, _ := b.Sortie("06")
	if d := s06.Objectives[0]; d.Earned(3) != 900 || d.Earned(13) != 0 {
		t.Errorf("06's city: %d, %d", d.Earned(3), d.Earned(13))
	}
	if p := s06.Primaries(); len(p) != 1 || p[0] != 0 {
		t.Errorf("06's primary is its first: %v", p)
	}
}

// Every Snowblind sortie can be played and every branch taken: some route's keywords open it. As printed, 08 to 10, 10 and 11 to 17, and 17 to 19 never
// opened (the sorties' corrections).
func TestSnowblindBranchesOpen(t *testing.T) {
	b, _ := BookFor("snowblind")
	played, taken := map[string]bool{}, map[string]bool{}
	offered := map[string]bool{} // each Reconnaissance option, and what it does more for a force holding a keyword
	var play func(id string, held Held)
	play = func(id string, held Held) {
		played[id] = true
		s, _ := b.Sortie(id)
		for _, r := range s.Recon {
			if r.Offered(held) {
				offered[id+" "+r.Label] = true
			}
			if (r.With != nil && held.Has(r.With.Keyword)) || (r.Cheaper != nil && held.Has(r.Cheaper.With)) {
				offered[id+" "+r.Label+" (more)"] = true
			}
		}
		primaries := s.Primaries()
		for _, p := range primaries { // each way to win it, with everything else it can grant
			after := maps.Clone(held)
			grants := slices.Clone(s.Grants)
			for i, o := range s.Objectives {
				if i == p || !slices.Contains(primaries, i) {
					grants = append(grants, o.Grants...)
				}
			}
			for _, r := range s.Results {
				grants = append(grants, r.Grants...)
			}
			for _, r := range s.Recon {
				grants = append(grants, r.Grants...)
			}
			for _, g := range grants {
				after.Add(g)
			}
			for _, br := range s.Branches {
				if br.Open(after) {
					taken[id+" to "+br.To] = true
					play(br.To, after)
				}
			}
		}
	}
	for _, o := range b.Openings {
		play(o.To, Held{})
	}
	for _, s := range b.Sorties {
		if !played[s.ID] {
			t.Errorf("no route can open sortie %s", s.ID)
		}
		for _, r := range s.Recon {
			if !offered[s.ID+" "+r.Label] {
				t.Errorf("no route can take %s's %s", s.ID, r.Label)
			}
			if (r.With != nil || r.Cheaper != nil) && !offered[s.ID+" "+r.Label+" (more)"] {
				t.Errorf("no route gets all of %s's %s", s.ID, r.Label)
			}
		}
		for _, br := range s.Branches {
			if !taken[s.ID+" to "+br.To] {
				t.Errorf("no route can take %s to %s", s.ID, br.To)
			}
		}
	}
}

// keys lists a set of sortie IDs in order.
func keys(m map[string]bool) string {
	var out []string
	for id, ok := range m {
		if ok {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

// Snowblind's start rules: 05 has the players take exactly one option, each making a primary; 18-W takes a Manticore out of the pirates (and the LRM
// Carrier with Pirate-Hunter 3 or more); 18-Z gives the players two Elemental Points and a Rime Otter; 06 fails at 8 destroyed buildings.
func TestSnowblindStartRules(t *testing.T) {
	b, _ := BookFor("snowblind")
	s05, _ := b.Sortie("05")
	if !s05.ReconOne || s05.Recon[0].Primary != "Deny the Joiners (05-W)" {
		t.Errorf("05's reconnaissance: %+v", s05.Recon[0])
	}
	s18, _ := b.Sortie("18")
	count := func(units []OpForUnit, name string) int {
		n := 0
		for _, u := range units {
			if u.Unit == name {
				n += u.Count
			}
		}
		return n
	}
	pirates := s18.UnitsAfter(s18.OpFor, Held{"pirate_hunter": 2}, map[int]int{0: 1})
	if count(pirates, "CVManticoreHeavyTank") != 1 || count(pirates, "CVLRMCarrier") != 1 {
		t.Errorf("18-W at Pirate-Hunter 2: %+v", pirates)
	}
	pirates = s18.UnitsAfter(s18.OpFor, Held{"pirate_hunter": 3}, map[int]int{0: 1})
	if count(pirates, "CVManticoreHeavyTank") != 1 || count(pirates, "CVLRMCarrier") != 0 {
		t.Errorf("18-W at Pirate-Hunter 3: %+v", pirates)
	}
	if all := s18.UnitsAfter(s18.OpFor, Held{"pirate_hunter": 3}, nil); count(all, "CVManticoreHeavyTank") != 2 {
		t.Errorf("18 without 18-W: %+v", all)
	}
	if units := s18.ReconUnits(map[int]int{3: 1}); count(units, "BAElementalIIIBattleArmor_APGaussSqd5") != 2 || count(units, "BMRimeOtter_Prime") != 1 {
		t.Errorf("18-Z's units: %+v", units)
	}
	if res := s18.Results[1]; res.Salvage != "BMKingfisher_D" {
		t.Errorf("18-S: %+v", res)
	}
	s06, _ := b.Sortie("06")
	if s06.Objectives[0].FailsAt != 8 || s06.Objectives[0].FailNote == "" {
		t.Errorf("06's city: %+v", s06.Objectives[0])
	}
}
