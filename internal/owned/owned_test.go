package owned

import (
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
)

func unit(t *testing.T, name string) catalog.Unit {
	t.Helper()
	u, ok := catalog.ByName(name)
	if !ok {
		t.Fatalf("no unit %s", name)
	}
	return u
}

func chassisOf(t *testing.T, names ...string) *Collection {
	c := &Collection{Chassis: map[string]int{}, Units: map[string]int{}}
	for _, n := range names {
		c.Chassis[Key(unit(t, n))]++
	}
	return c
}

func TestOwnedChassisStandsForAnyVariant(t *testing.T) {
	c := chassisOf(t, "BMAtlas_AS7K")
	for _, v := range []string{"BMAtlas_AS7K", "BMAtlas_AS7D"} {
		if u, ok := catalog.ByName(v); ok && !c.Owns(u) {
			t.Errorf("%s: any variant of an owned chassis is owned", v)
		}
	}
	if c.Owns(unit(t, "BMCatapult_CPLTC5")) {
		t.Error("another chassis isn't owned")
	}
	m, ok := c.Replace(unit(t, "BMAtlas_AS7K"), Preference{}, 1)
	if !ok || m.Unit.Name != "BMAtlas_AS7K" {
		t.Errorf("an owned unit stands for itself: %+v", m)
	}
}

func TestReplaceKeepsKindClassAndIsStable(t *testing.T) {
	// A collection of one light, one medium, one heavy and one assault mech: a rolled heavy becomes the heavy.
	c := chassisOf(t, "BMLocust_LCT3M", "BMHunchback_HBK5N", "BMCatapult_CPLTC5", "BMAtlas_AS7K")
	orig := unit(t, "BMMarauder_MAD5D")
	m, ok := c.Replace(orig, Preference{}, 7)
	if !ok || !m.Kind || !m.Class || m.Unit.Class != orig.Class {
		t.Fatalf("a heavy for a heavy: %+v", m)
	}
	again, _ := c.Replace(orig, Preference{}, 7)
	if again.Unit.Name != m.Unit.Name {
		t.Error("the same seed gives the same replacement")
	}
}

func TestReplaceNarrowsToTheNearestWeightWhenTheClassIsMissing(t *testing.T) {
	c := chassisOf(t, "BMLocust_LCT3M", "BMAtlas_AS7K")              // no medium or heavy
	m, _ := c.Replace(unit(t, "BMCatapult_CPLTC5"), Preference{}, 1) // 65 t: the Atlas (35 t away) is nearer than the Locust (45)
	if m.Class || !m.Kind || m.Unit.Chassis != "Atlas" {
		t.Errorf("the nearest weight wins: %+v", m)
	}
}

func TestReplaceFallsBackAcrossKinds(t *testing.T) {
	c := chassisOf(t, "BMAtlas_AS7K")
	vehicle := ""
	for _, u := range catalog.All() {
		if u.Subtype == "Combat Vehicle" && u.BV > 800 && u.BV < 1200 {
			vehicle = u.Name
			break
		}
	}
	if vehicle == "" {
		t.Skip("no combat vehicle in the catalog")
	}
	m, ok := c.Replace(unit(t, vehicle), Preference{}, 3)
	if !ok || m.Kind || m.Unit.Chassis != "Atlas" {
		t.Errorf("with no vehicle in the collection, anything will do: %+v", m)
	}
}

func TestReplaceOnAnEmptyCollection(t *testing.T) {
	if _, ok := (&Collection{}).Replace(unit(t, "BMAtlas_AS7K"), Preference{}, 1); ok {
		t.Error("nothing to replace with")
	}
}

func TestDrawOnlyFightingUnitsOfTheClass(t *testing.T) {
	c := chassisOf(t, "BMLocust_LCT3M", "BMAtlas_AS7K", "BMCatapult_CPLTC5")
	for seed := uint64(0); seed < 30; seed++ {
		u, ok := c.Draw("Heavy", Preference{}, seed)
		if !ok || u.Chassis != "Catapult" || !Fights(u) {
			t.Fatalf("the heavy in the collection: %+v", u)
		}
	}
	if u, _ := c.Draw("Medium", Preference{}, 1); u.Class != "Light" && u.Class != "Heavy" { // none: the nearest class
		t.Errorf("a medium with none owned draws from beside it: %s", u.Class)
	}
	vehicles := 0
	for _, u := range catalog.All() {
		if Kind(u) == "Support Vehicle" && Fights(u) {
			vehicles++
		}
	}
	if vehicles != 0 {
		t.Error("a support vehicle doesn't fight")
	}
}
