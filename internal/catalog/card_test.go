package catalog

import (
	"testing"
)

// Firepower and range follow MekBay's stat bars: the Atlas AS7-D's AC/20, LRM 20, SRM 6 and four medium lasers fire 20 + 20 + 12 + 4x5 = 72, the LRM
// reaches 21 hexes, and the damage-weighted range is 9.
func TestFirepowerAndRange(t *testing.T) {
	u, ok := ByName("BMAtlas_AS7D")
	if !ok {
		t.Fatal("no Atlas AS7-D in the catalog")
	}
	if u.Firepower != 72 || u.MaxRange != 21 || u.Range != 9 {
		t.Errorf("Atlas AS7-D: firepower %d, range %d (%d weighted), want 72, 21 (9)", u.Firepower, u.MaxRange, u.Range)
	}
}

// An Aces unit's card is its Alpha Strike card: the Timber Wolf Prime as MekBay's catalog prints it, and a unit without one (an aerospace fighter) has none.
func TestASCardFor(t *testing.T) {
	u, ok := ByName("BMMadCat_Prime")
	if !ok {
		t.Fatal("no Timber Wolf Prime in the catalog")
	}
	c := ASCardFor(u)
	if c == nil {
		t.Fatal("no Alpha Strike card")
	}
	if c.Name != "Timber Wolf" || c.Model != "Prime" || c.PV != 54 || c.Type != "BM" || c.Size != 3 || c.TMM != 2 || c.Move != `10"` || c.OV != 1 ||
		c.Armor != 8 || c.Struct != 4 || c.UsesE || len(c.Damage) != 4 || c.Damage[0] != "5" || c.Damage[1] != "5" || c.Damage[2] != "4" {
		t.Errorf("Timber Wolf Prime card = %+v", c)
	}
	if len(c.Specials) == 0 || c.Specials[len(c.Specials)-1] != "OMNI" {
		t.Errorf("specials = %v, want them ending in OMNI", c.Specials)
	}
	if ASCardFor(Unit{Name: "x"}) != nil {
		t.Error("a unit without an Alpha Strike card got one")
	}
}

// An Aces page links to MekBay in Alpha Strike, on the unit's Card tab.
func TestASPageURL(t *testing.T) {
	if got, want := ASPageURL("BMMadCat_Prime"), "https://mekbay.com/?gs=as&shareUnit=BMMadCat_Prime&tab=Card"; got != want {
		t.Errorf("ASPageURL = %q, want %q", got, want)
	}
	if ASPageURL("") != "" {
		t.Error("ASPageURL of no ID isn't empty")
	}
}
