package aces

import (
	"strings"
	"testing"
)

// Scouring Sands' book loads and checks out: 21 sorties, three openings, every route meeting at 10 and ending at a finale.
func TestScouringSandsBook(t *testing.T) {
	b, ok := BookFor("scouring_sands")
	if !ok {
		t.Fatal("no Scouring Sands book")
	}
	if len(b.Sorties) != 21 || len(b.Openings) != 3 || b.Theater != "Apolakkia" || b.StartingWarchest != 400 {
		t.Fatalf("the book: %d sorties, %d openings, %q, %d SP", len(b.Sorties), len(b.Openings), b.Theater, b.StartingWarchest)
	}
	if s, _ := b.Sortie("004"); s.Title != "Tunnel Raid" || s.ForcePV != 240 || s.PilotSPCap != 80 || len(s.Objectives) != 3 || s.Objectives[0].Grants[0] != "recovered" {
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
		seen10 = seen10 || id == "010"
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
	keys := func(m map[string]bool) string {
		var out []string
		for _, s := range b.Sorties {
			if m[s.ID] {
				out = append(out, s.ID)
			}
		}
		return strings.Join(out, ",")
	}
	if got := keys(b.Available(nil, nil)); got != "001,002,003" {
		t.Errorf("at the start: %s", got)
	}
	done := map[string]bool{"001": true, "004": true}
	if got := keys(b.Available(done, map[string]bool{"hidden_raid": true})); got != "001,004,008" {
		t.Errorf("after 04 without the supplies: %s", got)
	}
	if got := keys(b.Available(done, map[string]bool{"recovered": true})); got != "001,004,007,008" {
		t.Errorf("after 04 with them: %s", got)
	}
	done = map[string]bool{"003": true, "006": true, "007": true, "010": true, "012": true, "015": true}
	if got := keys(b.Available(done, map[string]bool{"artillery": true})); got != "003,006,007,010,012,015,018" {
		t.Errorf("after 15 with artillery: %s", got)
	}
	if got := keys(b.Available(done, nil)); got != "003,006,007,010,012,015,019" {
		t.Errorf("after 15 without: %s", got)
	}
}

// A book that breaks its rules is refused.
func TestParseBookRefusesBrokenBooks(t *testing.T) {
	base := "id: x\nkeywords: [{id: k, name: K}]\nopenings: [{label: Go, to: \"01\"}]\nsorties:\n"
	for name, body := range map[string]string{
		"unknown field":         "  - {id: \"01\", title: A, force_pv: 100, finale: true, colour: red}\n",
		"branch to nowhere":     "  - {id: \"01\", title: A, force_pv: 100, branches: [{label: On, to: \"09\"}]}\n",
		"branch backwards":      "  - {id: \"01\", title: A, force_pv: 100, branches: [{label: On, to: \"02\"}]}\n  - {id: \"02\", title: B, force_pv: 100, branches: [{label: Back, to: \"01\"}]}\n",
		"unregistered keyword":  "  - {id: \"01\", title: A, force_pv: 100, finale: true, grants: [nope]}\n",
		"tested, never granted": "  - {id: \"01\", title: A, force_pv: 100, branches: [{label: On, to: \"02\", requires: k}]}\n  - {id: \"02\", title: B, force_pv: 100, finale: true}\n",
		"leads nowhere":         "  - {id: \"01\", title: A, force_pv: 100}\n",
	} {
		if _, err := parseBook([]byte(base + body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A branch stands for a force by its keyword conditions: always open with none, unlocked when they hold, locked when they don't. 010's outcomes are keywords,
// not objectives.
func TestBranchKind(t *testing.T) {
	b, _ := BookFor("scouring_sands")
	s4, _ := b.Sortie("004")
	if s4.Branches[0].Kind(nil) != BranchLocked || s4.Branches[0].Kind(map[string]bool{"recovered": true}) != BranchUnlocked || s4.Branches[1].Kind(nil) != BranchAlways {
		t.Errorf("004's branches: %v %v %v", s4.Branches[0].Kind(nil), s4.Branches[0].Kind(map[string]bool{"recovered": true}), s4.Branches[1].Kind(nil))
	}
	s15, _ := b.Sortie("015")
	if s15.Branches[1].Kind(nil) != BranchUnlocked || s15.Branches[1].Kind(map[string]bool{"artillery": true}) != BranchLocked {
		t.Error("015's Defend Rhodes is open without Artillery, locked with it")
	}
	s10, _ := b.Sortie("010")
	if len(s10.Outcomes) != 3 || len(s10.Objectives) != 2 {
		t.Errorf("010: %d outcomes, %d objectives", len(s10.Outcomes), len(s10.Objectives))
	}
}

// A sortie's opposing force: units the catalog knows, each line's count (1 by default), Skill (4 by default, 0 to 8) and deployment, the commander, and the units
// a keyword adds (with the command, when the book says so).
func TestBookOpFor(t *testing.T) {
	base := "id: x\nkeywords: [{id: k, name: K}]\nopenings: [{label: Go, to: \"001\"}]\nsorties:\n  - id: \"001\"\n    title: A\n    force_pv: 100\n    finale: true\n    opfor:\n"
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
	if u := o.UnitsFor(map[string]bool{"k": true}); len(u) != 2 || !u[0].Commander {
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
	// Scouring Sands' own: 001's Probe, five units with the Rifleman commanding; 011 adds a Bane when the force lacks Hidden Raid.
	ss, _ := BookFor("scouring_sands")
	s1, _ := ss.Sortie("001")
	if s1.OpFor == nil || s1.OpFor.Name != "Probe" || s1.OpFor.PV != 213 || len(s1.OpFor.UnitsFor(nil)) != 4 || !s1.OpFor.Units[0].Commander {
		t.Errorf("001's OpFor: %+v", s1.OpFor)
	}
	s11, _ := ss.Sortie("011")
	if len(s11.OpFor.UnitsFor(nil)) != len(s11.OpFor.UnitsFor(map[string]bool{"hidden_raid": true}))+1 {
		t.Error("011 adds a Bane without Hidden Raid")
	}
	for _, so := range ss.Sorties {
		if so.OpFor == nil {
			t.Errorf("sortie %s has no OpFor", so.ID)
		}
	}
}
