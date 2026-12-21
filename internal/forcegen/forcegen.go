// Package forcegen builds a random OpFor for a Hot Spots track, in the spirit of MekBay's force generator (mekbay.com/forcegenerator): a random force of
// the faction's units in the era, within a BV range and a unit limit, with crews' skills within a delta. The parameters are the track's, so it takes no
// settings; a command that plays with its own miniatures draws only from its collection.
package forcegen

import (
	"errors"
	"math/rand/v2"
	"slices"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/owned"
)

// Params is what a force is generated for.
type Params struct {
	Faction  string // the faction whose units in Era are drawn from ("" for every unit of the era)
	Era      string
	MaxBV    int // BV with the crews' skills (catalog.AdjustedBV): no more than this in all
	MinBV    int // and no less than this when it can be helped
	MaxUnits int
	// Gunnery and Piloting are the crews' skill ranges (inclusive) and MaxDelta the most they may differ by (a 1/5 pilot has a delta of 4).
	Gunnery, Piloting [2]int
	MaxDelta          int
	// Owned limits the force to a command's own miniatures (nil: no limit).
	Owned *owned.Collection
	Seed  uint64
}

// For is the parameters of a track of a Scale: the track's BV (maxBV, at 3,500 a Scale under 'Mech Commander) and 3 units a Scale, at least 85% of the BV
// and 2/3 of the units, crews 2 to 5 gunnery and 3 to 6 piloting, no more than 2 apart.
func For(maxBV, scale int, faction, era string, own *owned.Collection, seed uint64) Params {
	return Params{Faction: faction, Era: era, MaxBV: maxBV, MinBV: maxBV * 85 / 100, MaxUnits: 3 * max(scale, 1),
		Gunnery: [2]int{2, 4}, Piloting: [2]int{2, 5}, MaxDelta: 2, Owned: own, Seed: seed}
}

// Unit is one unit of a generated force.
type Unit struct {
	Unit      catalog.Unit
	Gunnery   int
	Piloting  int
	Commander bool
}

// Force is a generated OpFor.
type Force struct {
	Units []Unit
	BV    int // BV with the crews' skills, as the limit counts it
}

// Eligible reports whether a unit may be in a generated force: a BattleMech, a combat vehicle (tank or VTOL) or battle armor.
func Eligible(u catalog.Unit) bool {
	if u.BV <= 0 {
		return false
	}
	switch owned.Kind(u) {
	case "BattleMech", "Combat Vehicle":
		return true
	}
	return u.BattleArmor()
}

// skillWeights favour the middle of a range, as a force of regulars: 4 gunnery and 5 piloting most.
func weighted(r *rand.Rand, lo, hi, peak int) int {
	var pool []int
	for v := lo; v <= hi; v++ {
		w := 1
		switch d := v - peak; {
		case d == 0:
			w = 4
		case d == -1 || d == 1:
			w = 2
		}
		for range w {
			pool = append(pool, v)
		}
	}
	return pool[r.IntN(len(pool))]
}

// Skills draws a crew's gunnery and piloting within the ranges and the delta.
func (p Params) skills(r *rand.Rand) (int, int) {
	for range 100 {
		g, pi := weighted(r, p.Gunnery[0], p.Gunnery[1], 4), weighted(r, p.Piloting[0], p.Piloting[1], 5)
		if d := g - pi; d <= p.MaxDelta && -d <= p.MaxDelta {
			return g, pi
		}
	}
	return 4, 5
}

// fields reports whether the faction fields a unit in the era: it has a MegaMek availability weight there (what MekBay's generator draws from), or, for a
// pair MegaMek doesn't weigh, is in the catalog's availability list; with neither list, any unit.
func (p Params) fields() func(catalog.Unit) bool {
	if w := catalog.Weights(p.Faction, p.Era); w != nil {
		return func(u catalog.Unit) bool { return w[u.Name] > 0 }
	}
	avail := catalog.Available(p.Faction, p.Era)
	return func(u catalog.Unit) bool { return avail == nil || avail[u.Name] }
}

// pool is every unit that may be drawn: the faction's units in the era that are eligible and, with a collection, owned. A collection is the limit; the
// faction only prefers within it, unless that leaves too few.
func (p Params) pool() []catalog.Unit {
	fielded := p.fields()
	var all, mine []catalog.Unit
	if p.Owned.Empty() {
		for _, u := range catalog.All() {
			if Eligible(u) && fielded(u) {
				all = append(all, u)
			}
		}
		return all
	}
	all = p.Owned.Matching(Eligible)
	for _, u := range all {
		if fielded(u) {
			mine = append(mine, u)
		}
	}
	if len(mine) >= 6 {
		return mine
	}
	return all
}

// cap is how many of a unit may be in the force, and the key those copies are counted under. As MekBay's generator does with "Limit to tagged quantities" on,
// a command's collection caps a chassis at the quantity it holds (a unit tagged by itself at its own quantity); without one, a chassis appears at most twice.
func (p Params) cap(u catalog.Unit) (string, int) {
	if !p.Owned.Empty() {
		if n := p.Owned.Chassis[owned.Key(u)]; n > 0 {
			return owned.Key(u), n
		}
		if n := p.Owned.Units[u.UUID]; n > 0 {
			return "unit:" + u.Name, n
		}
	}
	return owned.Key(u), 2
}

// Generate rolls a force. It draws units at random, by the chance MegaMek's availability gives each for the faction in the era, (never more of a chassis than cap allows) until the BV reaches the minimum and the
// units the minimum count, keeping each pick able to reach the minimum within the units left; tries again from scratch when a draw fails, and lowers the
// minimum a step at a time if no draw ever works. Skills are drawn within the ranges and the delta, and the commander is chosen (see Commander).
func Generate(p Params) (Force, error) {
	pool := p.pool()
	if len(pool) == 0 {
		return Force{}, errors.New("There are no units to build an OpFor from.")
	}
	r := rand.New(rand.NewPCG(p.Seed, p.Seed^0x9e3779b97f4a7c15))
	minUnits := max(1, p.MaxUnits*2/3)
	for minBV := p.MinBV; minBV >= p.MaxBV/2; minBV -= p.MaxBV / 20 {
		for range 300 {
			if picked, ok := p.draw(r, catalog.Weights(p.Faction, p.Era), pool, minBV, minUnits); ok {
				f := Force{Units: picked}
				for _, u := range picked {
					f.BV += u.BV()
				}
				Commander(f.Units)
				return f, nil
			}
		}
	}
	return Force{}, errors.New("No force of those units fits the track's BV. Paste an OpFor's MekBay link instead.")
}

// draw picks units one at a time, each with its crew rolled first so that its BV is the crew's (catalog.AdjustedBV): a unit fits when that BV keeps the force
// within the maximum and leaves the minimum reachable in the units left.
func (p Params) draw(r *rand.Rand, weights map[string]int, pool []catalog.Unit, minBV, minUnits int) ([]Unit, bool) {
	var picked []Unit
	chassis := map[string]int{}
	total := 0
	for len(picked) < p.MaxUnits {
		if total >= minBV && len(picked) >= minUnits && (len(picked) == p.MaxUnits || r.IntN(3) == 0) {
			break
		}
		left := p.MaxUnits - len(picked)
		lo := 0
		if need := minBV - total; need > 0 {
			lo = (need + left - 1) / left // each unit left must average this to reach the minimum
		}
		g, pi := p.skills(r)
		var fits []catalog.Unit
		for _, u := range pool {
			bv := catalog.AdjustedBV(u.BV, g, pi)
			if key, n := p.cap(u); bv >= lo && total+bv <= p.MaxBV && chassis[key] < n {
				fits = append(fits, u)
			}
		}
		if len(fits) == 0 {
			break
		}
		u := pickWeighted(r, fits, weights)
		picked = append(picked, Unit{Unit: u, Gunnery: g, Piloting: pi})
		key, _ := p.cap(u)
		chassis[key]++
		total += catalog.AdjustedBV(u.BV, g, pi)
	}
	return picked, total >= minBV && len(picked) >= minUnits
}

// rank orders what a commander rides in: a BattleMech, then a combat vehicle, then battle armor.
func rank(u catalog.Unit) int {
	switch owned.Kind(u) {
	case "BattleMech":
		return 0
	case "Combat Vehicle":
		return 1
	}
	return 2
}

// Commander marks the force's commander: a unit with a command quirk if there is one, else of the kind a commander rides in (a BattleMech over a combat
// vehicle over battle armor), then the best crew (lowest gunnery plus piloting), the most valuable unit (highest BV) breaking a tie. It clears any other mark.
func Commander(us []Unit) {
	if len(us) == 0 {
		return
	}
	best := 0
	better := func(a, b Unit) bool { // a over b
		if a.Unit.Command != b.Unit.Command {
			return a.Unit.Command > b.Unit.Command
		}
		if ra, rb := rank(a.Unit), rank(b.Unit); ra != rb {
			return ra < rb
		}
		if sa, sb := a.Gunnery+a.Piloting, b.Gunnery+b.Piloting; sa != sb {
			return sa < sb
		}
		return a.Unit.BV > b.Unit.BV
	}
	for i := range us {
		us[i].Commander = false
		if better(us[i], us[best]) {
			best = i
		}
	}
	us[best].Commander = true
}

// Sort puts the commander first, then the heaviest units, for showing a force.
func Sort(us []Unit) {
	slices.SortStableFunc(us, func(a, b Unit) int {
		switch {
		case a.Commander != b.Commander:
			if a.Commander {
				return -1
			}
			return 1
		case a.Unit.BV != b.Unit.BV:
			return b.Unit.BV - a.Unit.BV
		}
		return 0
	})
}

// pickWeighted draws a unit with the chance MegaMek's availability gives it for the faction and era, as MekBay's generator does (a unit it doesn't weigh
// counts 1), so common units come up more than rare ones.
func pickWeighted(r *rand.Rand, us []catalog.Unit, weights map[string]int) catalog.Unit {
	total := 0
	for _, u := range us {
		total += max(weights[u.Name], 1)
	}
	n := r.IntN(total)
	for _, u := range us {
		if n -= max(weights[u.Name], 1); n < 0 {
			return u
		}
	}
	return us[len(us)-1]
}

// Crew is one unit's crew for Lower.
type Crew struct {
	ID        string
	Unit      catalog.Unit
	Gunnery   int
	Piloting  int
	Commander bool
}

// Lower applies the book's rule for the players' named pilots' handicap (Hot Spots: Draconis Reach, the opposing forces' step 6): the OpFor gets no extra
// points, but for every full 20 of the handicap one crew's Gunnery is lowered by 1, and when the remainder is 5 or more one Piloting too. The improvements
// go to the commander first, then the dearest units, a gunnery and a piloting together on one unit; no crew goes below 2/2 or past 2 apart, and a unit that
// can't improve passes its turn to the next. It answers the new skills of the crews it changed, by ID.
func Lower(crews []Crew, handicap int) map[string][2]int {
	gun, pil := handicap/20, 0
	if gun > 0 && handicap%20 >= 5 { // the remainder counts only past a full 20: handicap 15 changes nothing
		pil = 1
	}
	order := slices.Clone(crews)
	slices.SortStableFunc(order, func(a, b Crew) int {
		if a.Commander != b.Commander {
			if a.Commander {
				return -1
			}
			return 1
		}
		return b.Unit.BV - a.Unit.BV
	})
	out := map[string][2]int{}
	for _, c := range order {
		if gun == 0 && pil == 0 {
			break
		}
		ok := func(g, p int) bool { return g >= 2 && p >= 2 && g-p <= 2 && p-g <= 2 }
		for _, try := range [][2]int{{min(gun, 1), min(pil, 1)}, {min(gun, 1), 0}, {0, min(pil, 1)}} {
			if try == [2]int{} || !ok(c.Gunnery-try[0], c.Piloting-try[1]) {
				continue
			}
			out[c.ID] = [2]int{c.Gunnery - try[0], c.Piloting - try[1]}
			gun, pil = gun-try[0], pil-try[1]
			break
		}
	}
	return out
}

// BV is the unit's BV with its crew's skills (catalog.AdjustedBV), which the track's limit counts for an OpFor.
func (u Unit) BV() int { return catalog.AdjustedBV(u.Unit.BV, u.Gunnery, u.Piloting) }
