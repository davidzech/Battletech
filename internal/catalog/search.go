package catalog

import (
	_ "embed"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Searching the unit list to buy from. MekBay's catalog (units_index.json, here) is searched by the site itself: MekBay offers no embeddable search
// or way to hand a chosen unit back, but its data is public, and its search is simple (typed words matched, punctuation ignored, against a unit's
// chassis and model) and easy to match over about ten thousand units. Each campaign can also name a faction and an era (Intro.md
// availability_faction and availability_era); the search then offers only the units MekBay lists as available to that faction in that era,
// unless the player asks for everything. See availability.json, built by gen_units.go from MekBay's faction and era files.

var (
	searchOnce sync.Once
	searchable []searchEntry
)

// searchEntry is a unit with the text it is matched on prepared once.
type searchEntry struct {
	unit  Unit
	key   string   // chassis, model and name, lowercased with everything but letters and digits removed
	words []string // the words of the chassis and model, lowercased, for "starts a word" ranking
}

// collapse lowercases text and drops everything but letters and digits, the way MekBay matches ("Mad Dog" finds "Mad-Dog", "madcat" finds "Mad Cat").
func collapse(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func buildSearch() {
	searchOnce.Do(func() {
		loadUnits()
		for _, u := range unitsByName {
			if !u.Ground() {
				continue
			}
			text := u.Chassis + " " + u.Model
			e := searchEntry{unit: u, key: collapse(text + " " + u.Name)}
			e.words = strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
			searchable = append(searchable, e)
		}
		sort.Slice(searchable, func(i, j int) bool { return searchable[i].unit.Name < searchable[j].unit.Name })
	})
}

const maxSearchResults = 40

// minInnerMatch is the shortest typed word that may be found inside a word rather than at its start: a letter or two is in nearly every name.
const minInnerMatch = 3

// Search finds the mechs whose chassis or model contain every typed word, best matches first: those where each word starts a word of the
// chassis or model come before those where a word is only found inside one, then by name. A typed word of one or two characters has to start a word
// of the chassis or model ("Timber Wolf A" finds the A, not every Timber Wolf for the "a" in "Mad Cat"); a longer one may also be found inside one
// ("madcat" finds "Mad Cat", "as7d" finds "AS7-D"). An empty query finds nothing. available, when not nil, limits the results to those units.
func Search(query string, available map[string]bool) (units []Unit, total int) {
	return search(query, available, func(u Unit) bool { return u.Type == "Mek" })
}

// SearchGround is Search over every ground unit (Ground) rather than mechs only, for BattleTech: Aces forces, which may field vehicles, battle armor,
// infantry and ProtoMeks.
func SearchGround(query string) (units []Unit, total int) {
	return search(query, nil, Unit.Ground)
}

// SearchGroundIn is SearchGround limited to the units named in available (an Aces book's purchase list).
func SearchGroundIn(query string, available map[string]bool) (units []Unit, total int) {
	return search(query, available, Unit.Ground)
}

// SearchCommand is Search over a Hot Spots command's units under 'Mech Commander with the Tanker and Battle Armor company options (Draconis Reach p. 38):
// mechs, combat vehicles and battle armor.
func SearchCommand(query string, available map[string]bool) (units []Unit, total int) {
	return search(query, available, func(u Unit) bool { return u.Type == "Mek" || u.CombatVehicle() || u.BattleArmor() })
}

// CombatVehicle reports whether a unit is a combat vehicle: a tank, hovercraft or VTOL, not a support vehicle.
func (u Unit) CombatVehicle() bool {
	return (u.Type == "Tank" || u.Type == "VTOL") && !strings.Contains(u.Subtype, "Support")
}

// BattleArmor reports whether a unit is battle armor.
func (u Unit) BattleArmor() bool {
	return u.Type == "Infantry" && strings.HasPrefix(u.Subtype, "Battle Armor")
}

// Ground reports whether a unit fights on the ground table: a mech, vehicle (tracked, wheeled, hover or VTOL), battle armor or infantry, or ProtoMek; not an
// aerospace unit, a naval one or a handheld weapon.
func (u Unit) Ground() bool {
	switch u.Type {
	case "Mek", "Tank", "VTOL", "Infantry", "ProtoMek":
		return true
	}
	return false
}

func search(query string, available map[string]bool, keep func(Unit) bool) (units []Unit, total int) {
	buildSearch()
	var tokens []string
	for _, t := range strings.Fields(query) {
		if c := collapse(t); c != "" {
			tokens = append(tokens, c)
		}
	}
	if len(tokens) == 0 {
		return nil, 0
	}
	type hit struct {
		u    Unit
		rank int
	}
	var hits []hit
	for _, e := range searchable {
		if !keep(e.unit) || (available != nil && !available[e.unit.Name]) {
			continue
		}
		rank := 0
		ok := true
		for _, t := range tokens {
			starts := false
			for _, w := range e.words {
				if strings.HasPrefix(w, t) {
					starts = true
					break
				}
			}
			if !starts && (len(t) < minInnerMatch || !strings.Contains(e.key, t)) {
				ok = false
				break
			}
			if !starts {
				rank = 1
			}
		}
		if ok {
			hits = append(hits, hit{e.unit, rank})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		return hits[i].u.Name < hits[j].u.Name
	})
	total = len(hits)
	for i := 0; i < len(hits) && i < maxSearchResults; i++ {
		units = append(units, hits[i].u)
	}
	return units, total
}
