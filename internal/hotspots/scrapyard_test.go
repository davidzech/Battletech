package hotspots

import (
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
)

// Every wreck on the Scrapyard tables is a 'Mech in the catalog, and rolls give every class and condition, each by its dice.
func TestScrapyard(t *testing.T) {
	for c, row := range ScrapTables {
		for i, id := range row {
			if _, ok := catalog.ByName(id); !ok {
				t.Errorf("%s row %d: %s isn't in the catalog", ScrapClasses[c], i+2, id)
			}
		}
	}
	classes, conditions := map[string]bool{}, map[ScrapCondition]bool{}
	for seed := uint64(0); seed < 500; seed++ {
		s := RollScrapyard(seed)
		classes[s.Class], conditions[s.Condition] = true, true
		if s.ClassRoll < 2 || s.ClassRoll > 12 || s.UnitRoll < 2 || s.UnitRoll > 12 || s.ConditionRoll < 2 || s.ConditionRoll > 12 {
			t.Fatalf("rolls out of range: %+v", s)
		}
		if want := map[bool]ScrapCondition{true: ScrapNearlyImpossible}[s.ConditionRoll <= 4]; want != "" && s.Condition != want {
			t.Errorf("%+v", s)
		}
		if RollScrapyard(seed) != s {
			t.Fatal("a seed rolls the same wreck")
		}
	}
	if len(classes) != 4 || len(conditions) != 3 {
		t.Errorf("every class and condition: %v %v", classes, conditions)
	}
	if roll, saved := ScrapRecovery(7); saved != (roll >= 4) {
		t.Errorf("recovery %d %v", roll, saved)
	}
	if ScrapPrice(2175) != 1087 {
		t.Error("half its BV, rounded down")
	}
}
