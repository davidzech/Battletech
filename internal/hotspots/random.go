package hotspots

import (
	"hash/fnv"
	"math/rand/v2"
)

// Random contracts (Dobless Information Services; Hot Spots: Draconis Reach pp. 143-149, Hot Spots: Hinterlands pp. 131-135): a hiring hall offers one a
// month, rolled in order: the type (and subtype), the employer, the length (by type), each term's step on its 2D6 table moved by the employer's and the type's
// modifiers, then the system (a die for how many jumps away, one for which). The tracks are rolled once it is accepted, which the site doesn't do yet.

// Employers of random contracts.
const (
	EmployerCivilian   = "Civilian organization"
	EmployerPlanetary  = "Planetary government"
	EmployerMercenary  = "Mercenary subcontract"
	EmployerCorporate  = "Corporation"
	EmployerHouse      = "House government"
	EmployerLocalNoble = "Local noble"
)

// RandomContract is a hiring hall's offer for a month.
type RandomContract struct {
	Kind     string // the type as offered: Raid, Expedition, Pirate Hunt, Guerrilla Operation, Garrison, Cadre Duty, Invasion
	Base     string // the type its modifiers are read for: Raid, Expedition, Garrison or Invasion
	Employer string
	Months   int
	Terms    Steps
	Jumps    int    // how far the system is from the hall, as rolled
	System   string // the star map's name
	Terrain  string // the system's primary terrain ("" where the book gives none)
}

// Hall is a hiring hall that offers random contracts: its book's tables.
type Hall struct {
	System string // the star map's name
	Name   string // the books' name, when the map's differs (the map files Almotacen under Stonarboi)
	Region string
	// From is the first campaign month it offers contracts (year×12 + month − 1; 0 from the start).
	From       int
	typeMod    int
	hinterland bool        // Hinterlands' tables: its Steps Table, its lengths, no type modifier
	systems    [6][]string // by the jumps die: the second die's six systems
	jumps      [6]int
}

// Halls are the hiring halls with a random contract table: Tybalt and Proserpina in the Draconis Reach, Almotacen in the Hinterlands (open from January
// 3152).
var Halls = []Hall{
	{System: "Tybalt", Region: "Draconis Reach", typeMod: -1, jumps: [6]int{1, 2, 2, 3, 3, 4}, systems: [6][]string{
		{"Tikonov", "Rio", "Basalt", "Caselton", "Deneb Kaitos", "Addicks"},
		{"Helen", "Small World", "Markab", "Galatia", "Cylene", "Edwards"},
		{"Mara", "Elbar", "Cartago", "Chesterton", "New Hessen", "Ruchbah"},
		{"Skat", "Halstead Station", "Fellanin", "Marlette", "Johnsondale", "Olancha"},
		{"Al Na'ir", "Raman", "David", "Lapida II", "Ancha", "Kentares"},
		{"Klathandu IV", "Proserpina", "Clovis", "Sadalbari", "Exeter", "Shinonoi"},
	}},
	{System: "Proserpina", Region: "Draconis Reach", typeMod: 1, jumps: [6]int{1, 1, 2, 2, 3, 4}, systems: [6][]string{
		{"Sadalbari", "Raman", "Raman", "David", "Fellanin", "Klathandu IV"},
		{"Sadalbari", "Raman", "Raman", "David", "Fellanin", "Klathandu IV"},
		{"Lapida II", "Mara", "Cartago", "Kentares", "Olancha", "Exeter"},
		{"Johnsondale", "Cylene", "Elbar", "Clovis", "Skat", "Galatia"},
		{"Marlette", "Marlette", "Edwards", "Caselton", "Addicks", "Addicks"},
		{"Shinonoi", "Ancha", "Halstead Station", "Al Na'ir", "Helen", "Deneb Kaitos"},
	}},
	{System: "Stonarboi", Name: "Almotacen", Region: "Hinterlands", From: 3152 * 12, hinterland: true, jumps: [6]int{1, 2, 3, 4, 5, 6}, systems: [6][]string{
		{"Zoetermeer", "Baker 3", "Leskovik", "Dompaire", "Devin", "Antares"},
		{"Babaeski", "Morges", "A Place", "Vulcan", "Parakoila", "Matteo"},
		{"Bountiful Harvest", "Colmar", "Koniz", "Twycross", "Waldorff", "Romulus"},
		{"New Exford", "Ballynure", "Zanderij", "Trell", "Deia", "Great X"},
		{"Santana", "Blumenort", "Kookens Pleasure Pit", "Hot Springs", "Derf", "Timkovichi"},
		{"Biuque", "Roadside", "Clermont", "Black Earth", "Golandrinas", "Sargasso"},
	}},
}

// HallAt is the hiring hall at a star system offering random contracts in a month, if there is one.
func HallAt(system string, month int) (Hall, bool) {
	for _, h := range Halls {
		if h.System == system && month >= h.From {
			return h, true
		}
	}
	return Hall{}, false
}

// Label is the hall as players know it.
func (h Hall) Label() string {
	if h.Name != "" {
		return h.Name
	}
	return h.System
}

// SystemNames are every system a hall's table can roll, for checking them against the star map.
func (h Hall) SystemNames() []string {
	var out []string
	for _, row := range h.systems {
		out = append(out, row...)
	}
	return out
}

// Draconis Reach's systems' primary terrain (p. 148), by the star map's names (Fellanin II is Fellanin, Kentares IV Kentares). Basalt has none in the book.
var primaryTerrain = map[string]string{
	"Tikonov": "Urban", "Rio": "Badlands", "Caselton": "Mountains", "Deneb Kaitos": "Tundra", "Addicks": "Wetlands", "Helen": "Wetlands",
	"Small World": "Savannah (cold)", "Markab": "Desert (tainted)", "Galatia": "Wooded", "Cylene": "Desert (high gravity)",
	"Edwards": "Alien (lunar, vacuum, low gravity)", "Mara": "Grasslands", "Elbar": "Savannah", "Cartago": "Wetlands (hot)", "Chesterton": "Savannah",
	"New Hessen": "Hills", "Ruchbah": "Grasslands", "Skat": "Wetlands (tainted)", "Halstead Station": "Desert (toxic)", "Fellanin": "Mountains",
	"Marlette": "Wetlands", "Johnsondale": "Grasslands", "Olancha": "Alien (crystalline canyon)", "Al Na'ir": "Desert (low gravity, tainted)",
	"Raman": "Savannah", "David": "Grasslands (tainted)", "Lapida II": "Desert (cold, tainted)", "Ancha": "Wetlands (tainted)", "Kentares": "Urban (ruins)",
	"Klathandu IV": "Alien (caustic valley)", "Proserpina": "Wetlands (tainted)", "Clovis": "Hills", "Sadalbari": "Wooded",
	"Exeter": "Wetlands (high pressure)", "Shinonoi": "Grasslands",
}

// Seed makes a random contract's seed from what makes it unique (the command, the hall, the month), so the same offer comes back all month and a new one the
// next.
func Seed(parts ...string) uint64 {
	h := fnv.New64a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

type dice struct{ r *rand.Rand }

func (d dice) d6() int   { return d.r.IntN(6) + 1 }
func (d dice) d2d6() int { return d.d6() + d.d6() }

// byRoll reads a table of (highest roll, result) rows.
func byRoll(roll int, rows [][2]int) int {
	for _, r := range rows {
		if roll <= r[0] {
			return r[1]
		}
	}
	return rows[len(rows)-1][1]
}

// Hinterlands' Steps Table differs from Draconis Reach's in Base Pay and Support: its steps, by their value, on Draconis Reach's (175% Base Pay, on no row
// of it, is taken as 170%).
var (
	hinterlandsBasePay = [14]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 14, 17}
	hinterlandsSupport = [14]int{0, 1, 2, 3, 4, 6, 8, 9, 10, 11, 12, 13, 14, 15}
)

// Roll rolls a hall's random contract from a seed.
func (h Hall) Roll(seed uint64) RandomContract {
	d := dice{rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
	var c RandomContract
	// 1. Type, and subtype.
	switch t := d.d2d6() + h.typeMod; {
	case t <= 4:
		c.Base, c.Kind = "Expedition", "Expedition"
		switch s := d.d2d6(); {
		case s >= 12:
			c.Kind = "Guerrilla Operation"
		case s >= 9:
			c.Kind = "Pirate Hunt"
		}
	case t <= 6:
		c.Base, c.Kind = "Garrison", "Garrison"
		if d.d2d6() <= 5 {
			c.Kind = "Cadre Duty"
		}
	case t <= 9:
		c.Base, c.Kind = "Raid", "Raid"
	default:
		c.Base, c.Kind = "Invasion", "Invasion"
	}
	// 2. Employer.
	c.Employer = []string{EmployerCivilian, EmployerPlanetary, EmployerMercenary, EmployerCorporate, EmployerHouse, EmployerHouse, EmployerLocalNoble,
		EmployerCorporate, EmployerPlanetary, EmployerHouse, EmployerMercenary}[d.d2d6()-2]
	// 3. Length.
	c.Months = 6
	if c.Base == "Raid" || (c.Base == "Expedition" && !h.hinterland) {
		c.Months = 3
	}
	// 4-8. The terms: a 2D6 table each, then the modifiers.
	mod := func(byEmployer map[string]int, byType map[string]int) int {
		return byEmployer[c.Employer] + byType[c.Base]
	}
	last := MaxStep
	if h.hinterland {
		last = 13
	}
	term := func(rows [][2]int, m int) int { return min(max(byRoll(d.d2d6(), rows)+m, 1), last) }
	basePay := term([][2]int{{3, 3}, {5, 4}, {7, 5}, {9, 6}, {11, 7}, {12, 8}},
		mod(map[string]int{EmployerCivilian: -2, EmployerMercenary: -1, EmployerHouse: 1, EmployerCorporate: 2}, map[string]int{"Garrison": 1, "Invasion": -1}))
	supportRows := [][2]int{{5, 3}, {7, 4}, {9, 5}, {11, 6}, {12, 7}}
	support := term(supportRows,
		mod(map[string]int{EmployerCivilian: -2, EmployerCorporate: -2, EmployerPlanetary: 1, EmployerHouse: 2}, map[string]int{"Expedition": 1, "Invasion": 2}))
	transport := term([][2]int{{5, 5}, {7, 6}, {9, 7}, {11, 8}, {12, 9}},
		mod(map[string]int{EmployerCivilian: -1, EmployerCorporate: 1, EmployerHouse: 1}, map[string]int{"Garrison": 1, "Invasion": -1}))
	salvage := term([][2]int{{5, 3}, {7, 4}, {9, 5}, {11, 6}, {12, 7}},
		mod(map[string]int{EmployerCivilian: 4, EmployerCorporate: 2, EmployerPlanetary: 1, EmployerHouse: -2}, map[string]int{"Raid": -1, "Garrison": -2, "Invasion": 1}))
	command := term([][2]int{{5, 3}, {7, 7}, {9, 8}, {12, 11}},
		mod(map[string]int{EmployerCivilian: 4, EmployerMercenary: 3, EmployerHouse: -3}, map[string]int{"Invasion": -2, "Expedition": 2}))
	if h.hinterland {
		basePay, support = hinterlandsBasePay[basePay], hinterlandsSupport[support]
	}
	switch { // Command Rights by the final step, whatever the dashes
	case command <= 3:
		command = 3
	case command <= 7:
		command = 7
	case command <= 10:
		command = 8
	default:
		command = 11
	}
	c.Terms = Steps{BasePay: basePay, Support: support, Transport: transport, Salvage: salvage, Command: command}
	for _, t := range Terms {
		c.Terms = c.Terms.Set(t.Key, t.Nearest(c.Terms.Get(t.Key)))
	}
	// 9. The system.
	row := d.d6() - 1
	c.Jumps, c.System = h.jumps[row], h.systems[row][d.d6()-1]
	c.Terrain = primaryTerrain[c.System]
	if h.hinterland {
		c.Terrain = ""
	}
	return c
}

// Nearest is the step a term lands on from any step: a dash moves to the next step closer to Step 7 (p. 28's rule), and off the table to its end.
func (t Term) Nearest(step int) int {
	step = min(max(step, 1), MaxStep)
	for {
		if _, ok := t.At(step); ok {
			return step
		}
		switch {
		case step < StandardStep:
			step++
		case step > StandardStep:
			step--
		default: // a term with no Step 7 (none has): the nearest real one
			return t.Steps[0].Step
		}
	}
}
