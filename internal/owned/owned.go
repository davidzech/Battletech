// Package owned is a command's collection of miniatures, and the replacements it makes: the Hot Spots campaign is played with the plastic the players
// own, so a unit a sourcing table rolls that isn't in the collection becomes a faithful stand-in that is.
//
// The collection is a MekBay tag (mekbay.TagList). A tagged chassis stands for any variant of it, as many times as its quantity says; a tagged unit only
// for itself. Chassis are grouped as MekBay groups them: name, Alpha Strike type and whether it is an OmniMech.
package owned

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// Key is a unit's chassis key as MekBay writes it (getUnitVariantGroupKey): the chassis (every Hatamoto one is the Hatamoto), the Alpha Strike type and
// "|O" for an OmniMech.
func Key(u catalog.Unit) string {
	chassis := u.Chassis
	if strings.HasPrefix(chassis, "Hatamoto-") {
		chassis = "Hatamoto"
	}
	k := chassis + "|" + u.ASType
	if u.Omni == 1 {
		k += "|O"
	}
	return k
}

// Kind is what sort of unit a unit is, for replacing one with another: BattleMech (any BattleMech: Omni, Quad, Land-Air), IndustrialMech, Combat Vehicle
// (tanks, hovercraft, VTOLs), Support Vehicle, or its type (Infantry, Aero, ProtoMek ...).
func Kind(u catalog.Unit) string {
	switch {
	case u.Type == "Mek" && strings.Contains(u.Subtype, "Industrial"):
		return "IndustrialMech"
	case u.Type == "Mek":
		return "BattleMech"
	case (u.Type == "Tank" || u.Type == "VTOL") && strings.Contains(u.Subtype, "Support"):
		return "Support Vehicle"
	case u.Type == "Tank" || u.Type == "VTOL":
		return "Combat Vehicle"
	}
	return u.Type
}

// Fights reports whether a unit takes the field in a fight on the table: a BattleMech, an IndustrialMech or a combat vehicle (not a support vehicle, a
// transport, an aerospace craft or infantry).
func Fights(u catalog.Unit) bool {
	k := Kind(u)
	return k == "BattleMech" || k == "IndustrialMech" || k == "Combat Vehicle"
}

// Collection is what a command owns.
type Collection struct {
	Chassis map[string]int // chassis key → miniatures
	Units   map[string]int // unit UUID → miniatures
}

// FromTag is the collection a MekBay tag holds.
func FromTag(t mekbay.TagList) *Collection {
	return &Collection{Chassis: t.Chassis, Units: t.Units}
}

// Empty reports whether nothing is owned (or there is no collection).
func (c *Collection) Empty() bool { return c == nil || len(c.Chassis)+len(c.Units) == 0 }

// Owns reports whether u can be fielded from the collection: its chassis, or that very unit, is in it.
func (c *Collection) Owns(u catalog.Unit) bool {
	if c == nil {
		return false
	}
	return c.Chassis[Key(u)] > 0 || (u.UUID != "" && c.Units[u.UUID] > 0)
}

var (
	allOnce sync.Once
	byKey   map[string][]catalog.Unit
	ground  []catalog.Unit
)

func index() {
	allOnce.Do(func() {
		byKey = map[string][]catalog.Unit{}
		for _, u := range catalog.All() {
			if u.BV <= 0 {
				continue
			}
			byKey[Key(u)] = append(byKey[Key(u)], u)
			ground = append(ground, u)
		}
	})
}

// Candidates are every unit the collection can field: each variant of a chassis it holds, and each unit it holds by itself.
func (c *Collection) Candidates() []catalog.Unit {
	index()
	var out []catalog.Unit
	seen := map[string]bool{}
	add := func(u catalog.Unit) {
		if !seen[u.Name] && Fights(u) {
			seen[u.Name] = true
			out = append(out, u)
		}
	}
	for k := range c.Chassis {
		for _, u := range byKey[k] {
			add(u)
		}
	}
	for _, u := range ground {
		if c.Units[u.UUID] > 0 {
			add(u)
		}
	}
	slices.SortFunc(out, func(a, b catalog.Unit) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Matching are the units the collection can field (every variant of an owned chassis, and each owned unit) that satisfy keep, whatever their kind.
func (c *Collection) Matching(keep func(catalog.Unit) bool) []catalog.Unit {
	index()
	var out []catalog.Unit
	seen := map[string]bool{}
	add := func(u catalog.Unit) {
		if !seen[u.Name] && keep(u) {
			seen[u.Name] = true
			out = append(out, u)
		}
	}
	for k := range c.Chassis {
		for _, u := range byKey[k] {
			add(u)
		}
	}
	for _, u := range ground {
		if c.Units[u.UUID] > 0 {
			add(u)
		}
	}
	slices.SortFunc(out, func(a, b catalog.Unit) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Preference is what a replacement should match beyond the unit's kind and weight: the units the faction fields in the era (nil when no filter applies).
type Preference struct {
	Available map[string]bool
}

// Match is a replacement and what it keeps of the original.
type Match struct {
	Unit catalog.Unit
	// What the replacement shares with the unit it stands in for.
	Kind, Class, Faction, TechBase, Role bool
}

// Replace picks the unit of the collection that best stands in for orig, the same every time for the same seed. A unit the collection owns stands for
// itself. Otherwise, in order of what matters:
//
//  1. the same kind (BattleMech, IndustrialMech, Combat Vehicle; see Kind): the pool narrows to it when the collection has any;
//  2. the same weight class (Light, Medium, Heavy, Assault): the pool narrows to it when it has any, else to the nearest tonnage;
//  3. then each remaining unit is scored, a point for a percent of BV off, and bonuses for what it keeps of the original: a unit the faction fields in the
//     era (40), the same tech base (25), the same role (15), omni-ness (10) and jump capability (5). The best score wins, and units within 3 points of it
//     are chosen between by the seed, so a collection of many similar mechs doesn't always give the same one;
//  4. with nothing of the same kind in the collection, the whole collection is scored the same way (kind is then no pool, and counts against a unit).
func (c *Collection) Replace(orig catalog.Unit, pref Preference, seed uint64) (Match, bool) {
	if c.Owns(orig) {
		return Match{Unit: orig, Kind: true, Class: true, Faction: true, TechBase: true, Role: true}, true
	}
	pool := c.Candidates()
	if len(pool) == 0 {
		return Match{}, false
	}
	kindPool := filter(pool, func(u catalog.Unit) bool { return Kind(u) == Kind(orig) })
	m := Match{Kind: len(kindPool) > 0}
	if m.Kind {
		pool = kindPool
		if same := filter(pool, func(u catalog.Unit) bool { return u.Class == orig.Class }); len(same) > 0 {
			pool, m.Class = same, true
		} else {
			pool = nearestTons(pool, orig.Tons)
		}
	}
	type scored struct {
		u catalog.Unit
		s float64
	}
	var all []scored
	for _, u := range pool {
		s := -math.Abs(float64(u.BV-orig.BV)) / float64(max(orig.BV, 1)) * 100
		if pref.Available == nil || pref.Available[u.Name] {
			s += 40
		}
		if u.TechBase == orig.TechBase {
			s += 25
		}
		if u.Role == orig.Role {
			s += 15
		}
		if u.Omni == orig.Omni {
			s += 10
		}
		if (u.Jump > 0) == (orig.Jump > 0) {
			s += 5
		}
		if !m.Kind && Kind(u) == Kind(orig) {
			s += 20
		}
		all = append(all, scored{u, s})
	}
	best := slices.MaxFunc(all, func(a, b scored) int {
		switch {
		case a.s > b.s:
			return 1
		case a.s < b.s:
			return -1
		}
		return 0
	}).s
	var top []catalog.Unit
	for _, x := range all {
		if x.s >= best-3 {
			top = append(top, x.u)
		}
	}
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	m.Unit = top[r.IntN(len(top))]
	m.Faction = pref.Available == nil || pref.Available[m.Unit.Name]
	m.TechBase = m.Unit.TechBase == orig.TechBase
	m.Role = m.Unit.Role == orig.Role
	if !m.Kind {
		m.Class = m.Unit.Class == orig.Class
	}
	return m, true
}

func filter(us []catalog.Unit, keep func(catalog.Unit) bool) []catalog.Unit {
	var out []catalog.Unit
	for _, u := range us {
		if keep(u) {
			out = append(out, u)
		}
	}
	return out
}

// nearestTons keeps the units whose weight is the closest to tons.
func nearestTons(us []catalog.Unit, tons float64) []catalog.Unit {
	best := math.MaxFloat64
	for _, u := range us {
		best = math.Min(best, math.Abs(u.Tons-tons))
	}
	return filter(us, func(u catalog.Unit) bool { return math.Abs(u.Tons-tons) == best })
}

// Draw picks a unit of a weight class from the collection at random, for the home-brewed half of the Scrapyard: only units that fight (see Fights), one
// chassis chosen of those the collection holds in the class, then a variant of it, one the faction fields in the era when there is one. With no unit of the
// class it draws from the nearest class in weight (Light, Medium, Heavy, Assault in order).
func (c *Collection) Draw(class string, pref Preference, seed uint64) (catalog.Unit, bool) {
	pool := c.Candidates()
	if len(pool) == 0 {
		return catalog.Unit{}, false
	}
	order := []string{"Light", "Medium", "Heavy", "Assault"}
	at := slices.Index(order, class)
	var inClass []catalog.Unit
	for d := 0; d < len(order) && len(inClass) == 0; d++ {
		for _, i := range []int{at - d, at + d} {
			if i >= 0 && i < len(order) {
				inClass = append(inClass, filter(pool, func(u catalog.Unit) bool { return u.Class == order[i] })...)
			}
		}
		if at < 0 {
			break
		}
	}
	if len(inClass) == 0 {
		inClass = pool
	}
	var chassis []string
	byChassis := map[string][]catalog.Unit{}
	for _, u := range inClass {
		k := Key(u)
		if _, ok := byChassis[k]; !ok {
			chassis = append(chassis, k)
		}
		byChassis[k] = append(byChassis[k], u)
	}
	slices.Sort(chassis)
	r := rand.New(rand.NewPCG(seed, seed^0x2545f4914f6cdd1d))
	variants := byChassis[chassis[r.IntN(len(chassis))]]
	if fielded := filter(variants, func(u catalog.Unit) bool { return pref.Available == nil || pref.Available[u.Name] }); len(fielded) > 0 {
		variants = fielded
	}
	return variants[r.IntN(len(variants))], true
}
