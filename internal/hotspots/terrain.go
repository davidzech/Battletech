package hotspots

import (
	"fmt"
	"slices"
	"strings"
)

// Rolling a track's terrain (Hot Spots: Draconis Reach pp. 150-151, Books/Books/DraconisReach/terrain-and-mapsheets.md): the contract's primary terrain (a hot
// spot's, or the system's of a random contract), whether the contract uses it (the Contract Terrain Table; random contracts only, a hot spot's brief names its
// terrain), then one roll on the terrain's Mapsheet Table per mapsheet the track's Scale needs. Only names and numbers.

// The terrains the Mapsheet Tables are for.
const (
	Grasslands      = "Grasslands"
	Hills           = "Hills"
	Mountains       = "Mountains"
	Desert          = "Desert"
	Wetlands        = "Wetlands"
	Wooded          = "Wooded"
	LightIndustrial = "Light Industrial"
	Alien           = "Alien"
	Savannah        = "Savannah"
	Urban           = "Urban"
)

// primaryTerrainTable is the Primary Terrain Table (2D6, index = roll).
var primaryTerrainTable = map[int]string{2: Desert, 3: Wetlands, 4: LightIndustrial, 5: Hills, 6: Wooded, 7: Grasslands, 8: Savannah, 9: Urban, 10: Mountains, 11: Urban, 12: Alien}

// contractTerrainTable is the Contract Terrain Table (1D6): 3-5 use the primary terrain, 6 rolls the Primary Terrain Table again.
var contractTerrainTable = map[int]string{1: LightIndustrial, 2: Urban, 3: "", 4: "", 5: "", 6: "?"}

// mapsheetTables are the Mapsheet Tables (1D6) by terrain: the sheet and where it comes from, as the book prints them.
var mapsheetTables = map[string][6]string{
	Grasslands:      {"Grassland #1 (BB)", "Grassland #2 (AGOAC)", "Grassland #3 (AGOAC)", "Woodland (MP: Grasslands)", "Open Terrain #2 (MP: Grasslands)", "Open Terrain #3 (MP: Grasslands)"},
	Hills:           {"Hilltops #1 (CI)", "Foothills #2 (MP: Grasslands)", "Rolling Hills #1 (MP: Grasslands)", "Rolling Hills #2 (CI)", "Rolling Hills #3 (MP: Grasslands)", "Rolling Hills #4 (MP: Grasslands)"},
	Mountains:       {"Foothills #1 (MP: Grasslands)", "Foothills #2 (MP: Grasslands)", "Washout #1 (MP: Deserts)", "Washout #2 (MP: Deserts)", "Mines #1 (MP: Deserts)", "Mines #2 (MP: Deserts)"},
	Desert:          {"Badlands #1 (MP: Deserts)", "Badlands #2 (MP: Deserts)", "Desert #2 (AGOAC)", "Sand Drifts #1 (MP: Deserts)", "Barren Lands #1 (CI)", "Barren Lands #2 (CI)"},
	Wetlands:        {"Streams (MP: Grasslands)", "Wide River (MP: Savannah)", "Lakes (MP: Grasslands)", "Grassland #2 (AGOAC)", "Lake Area (Mercenaries)", "River Valley Map (Mercenaries)"},
	Wooded:          {"Woodland (Mercenaries)", "Scattered Woods (Mercenaries)", "Grassland #3 (AGOAC)", "Rolling Hills #2 (CI)", "Desert #3 (AGOAC)", "Rolling Hills #1 (MP: Grasslands)"},
	LightIndustrial: {"River CommCenter (MP: Grasslands)", "Park District (MP: City)", "Central Park (MP: City)", "AeroBase #1 (MP: Deserts)", "AeroBase #2 (MP: Deserts)", "Roundabout (MP: City)"},
	Alien:           {"Fungal Crevasse (MP: Alien Worlds)", "Caustic Valley (MP: Alien Worlds)", "Crystalline Canyon (MP: Alien Worlds)", "Lunar Base (MP: Alien Worlds)", "Crystalline Canyon (MP: Alien Worlds)", "Caustic Valley (MP: Alien Worlds)"},
	Savannah:        {"River Delta / Drainage Basin #1 (MP: Savannah)", "River Delta / Drainage Basin #2 (MP: Savannah)", "Large Lakes #1 (MP: Savannah)", "Large Lakes #2 (MP: Savannah)", "BattleTech (MP: Savannah)", "City Ruins (MP: Savannah)"},
	Urban:           {"Corporate Campus (MP: City)", "Family Quarters (MP: City)", "HPG Heliport (MP: City)", "Business District (MP: City)", "Shopping District (MP: City)", "HPG Offices (MP: City)"},
}

// SheetsFor is how many mapsheets a track of this type and Scale needs (p. 30's rule: Scale 1 one, Scale 2-3 two, Scale 4+ four). Page 150's table says four
// from Scale 3 and its text one a Scale; the rules chapter is the one we follow. Pursuit and Retreat have their own: two at Scale 1-2, four from Scale 3.
func SheetsFor(kind string, scale int) int {
	if strings.EqualFold(kind, "Pursuit") || strings.EqualFold(kind, "Retreat") {
		if scale >= 3 {
			return 4
		}
		return 2
	}
	switch {
	case scale <= 1:
		return 1
	case scale <= 3:
		return 2
	}
	return 4
}

// ContractTerrain is a terrain as the contract names it, as one the Mapsheet Tables have, with what was left over of the name ("tainted") as a note. "" for
// a contract with no terrain, or whose terrain is random (roll the Primary Terrain Table). Names the tables don't have are read as the book says to by hand:
// Badlands as Desert, Tundra as Savannah.
func ContractTerrain(label string) (terrain, note string) {
	s := strings.ToLower(label)
	if i := strings.Index(s, "("); i >= 0 {
		note = strings.Trim(strings.TrimSpace(label[i:]), "()")
		s = s[:i]
	}
	words := []struct{ key, terrain string }{{"light", LightIndustrial}, {"urban", Urban}, {"cit", Urban}, {"wood", Wooded}, {"jungle", Wooded}, {"grass", Grasslands},
		{"savannah", Savannah}, {"tundra", Savannah}, {"desert", Desert}, {"badland", Desert}, {"mountain", Mountains}, {"wetland", Wetlands}, {"hill", Hills},
		{"alien", Alien}, {"fungal", Alien}, {"lunar", Alien}}
	best, at := "", len(s)+1
	for _, w := range words {
		if i := strings.Index(s, w.key); i >= 0 && i < at {
			best, at = w.terrain, i
		}
	}
	return best, note
}

// TerrainPlan is what a contract gives a track's terrain roll.
type TerrainPlan struct {
	Kind         string       // the track's type: some need more mapsheets (SheetsFor)
	Label        string       `json:"label,omitempty"`   // the terrain as printed ("Wetlands (Tainted)"), "" when the contract has none
	Terrain      string       `json:"terrain,omitempty"` // as the Mapsheet Tables have it; "" to roll the Primary Terrain Table for it
	Note         string       `json:"note,omitempty"`
	RollContract bool         `json:"rollContract,omitempty"` // roll the Contract Terrain Table to see whether the primary terrain is used (random contracts)
	Custom       []TerrainRow `json:"custom,omitempty"`       // the hot spot's own Mapsheet Table, which stands in for the terrain's
	CustomDice   string       `json:"customDice,omitempty"`   // its dice: 1D6 unless it says 2D6
	Unique       bool         `json:"unique,omitempty"`       // a sheet rolled twice is ignored: roll again
	Fixed        []string     `json:"fixed,omitempty"`        // sheets the track must use, taken first; the rest are rolled
	FixedOnly    bool         `json:"fixedOnly,omitempty"`    // the track's sheets are just these: nothing is rolled
	Count        int          `json:"count,omitempty"`        // the number of sheets when the brief sets it, not the Scale
}

// TerrainRow is a line of a hot spot's own Mapsheet Table: the sheet, for the rolls From to To.
type TerrainRow struct {
	From, To int
	Name     string
}

// TerrainStep is a roll the track's terrain needs or has had.
type TerrainStep struct {
	What   string `json:"what"`             // "Contract Terrain Table", "Mapsheet 2 of 4"
	Dice   string `json:"dice"`             // "1D6" or "2D6"
	Roll   int    `json:"roll,omitempty"`   // the dice's total, once rolled
	Result string `json:"result,omitempty"` // what it gave
	Skip   bool   `json:"skip,omitempty"`   // a sheet already on the map, so the roll doesn't count
}

// TrackTerrain is a track's terrain as rolled: what is stored with the track and shown on its page.
type TrackTerrain struct {
	Terrain string        `json:"terrain"`
	Note    string        `json:"note,omitempty"`
	Sheets  []string      `json:"sheets"`
	Steps   []TerrainStep `json:"steps"`
	Next    *TerrainStep  `json:"next,omitempty"` // the roll that comes next; nil when the terrain is settled
}

// RollTerrain follows the rolls (each the dice's total, in order) as far as they go: the terrain settled with its mapsheets when Next is nil, else the roll
// still to make. A roll out of its dice's range is an error.
func RollTerrain(p TerrainPlan, scale int, rolls []int) (TrackTerrain, error) {
	t := TrackTerrain{Terrain: p.Terrain, Note: p.Note, Sheets: []string{}, Steps: []TerrainStep{}}
	if p.FixedOnly {
		t.Sheets = append(t.Sheets, p.Fixed...)
		if len(rolls) > 0 {
			return t, fmt.Errorf("%d rolls too many", len(rolls))
		}
		return t, nil
	}
	i := 0
	// roll is the next roll for a step: false (and Next set) when it hasn't been made.
	roll := func(what, dice string) (int, bool, error) {
		step := TerrainStep{What: what, Dice: dice}
		if i >= len(rolls) {
			t.Next = &step
			return 0, false, nil
		}
		lo, hi := 1, 6
		if dice == "2D6" {
			lo, hi = 2, 12
		}
		n := rolls[i]
		if n < lo || n > hi {
			return 0, false, fmt.Errorf("a %s roll is %d to %d", dice, lo, hi)
		}
		i++
		step.Roll = n
		t.Steps = append(t.Steps, step)
		return n, true, nil
	}
	set := func(result string) { t.Steps[len(t.Steps)-1].Result = result }
	primary := func(what string) (bool, error) {
		n, ok, err := roll(what, "2D6")
		if !ok || err != nil {
			return false, err
		}
		t.Terrain = primaryTerrainTable[n]
		set(t.Terrain)
		return true, nil
	}
	if t.Terrain == "" && len(p.Custom) > 0 {
		t.Terrain = p.Label // the hot spot's own table stands in for the terrain's: no Primary Terrain roll
	}
	if t.Terrain == "" {
		if ok, err := primary("Primary Terrain Table"); !ok || err != nil {
			return t, err
		}
	}
	if p.RollContract {
		n, ok, err := roll("Contract Terrain Table", "1D6")
		if !ok || err != nil {
			return t, err
		}
		switch use := contractTerrainTable[n]; use {
		case "":
			set("Uses " + t.Terrain)
		case "?":
			set("Rolls the Primary Terrain Table")
			if ok, err := primary("Primary Terrain Table"); !ok || err != nil {
				return t, err
			}
		default:
			t.Terrain = use
			set(use)
		}
	}
	table := mapsheetTables[t.Terrain]
	names := table[:]
	dice := "1D6"
	if len(p.Custom) > 0 {
		names, dice = nil, "1D6"
		if p.CustomDice != "" {
			dice = p.CustomDice
		}
	}
	sheets := SheetsFor(p.Kind, scale)
	if p.Count > 0 {
		sheets = p.Count
	}
	t.Sheets = append(t.Sheets, p.Fixed[:min(len(p.Fixed), sheets)]...)
	for len(t.Sheets) < sheets {
		n, ok, err := roll(fmt.Sprintf("Mapsheet %d of %d", len(t.Sheets)+1, sheets), dice)
		if !ok || err != nil {
			return t, err
		}
		name := ""
		if names != nil {
			name = names[n-1]
		}
		for _, r := range p.Custom {
			if n >= r.From && n <= r.To {
				name = r.Name
			}
		}
		if p.Unique && slices.Contains(t.Sheets, name) {
			t.Steps[len(t.Steps)-1].Skip = true
			continue
		}
		set(name)
		t.Sheets = append(t.Sheets, name)
	}
	if i != len(rolls) {
		return t, fmt.Errorf("%d rolls too many", len(rolls)-i)
	}
	return t, nil
}

// TerrainOf is a star system's primary terrain as the Mapsheet Tables have it ("" where the book gives none).
func TerrainOf(system string) (label, terrain, note string) {
	label = primaryTerrain[system]
	terrain, note = ContractTerrain(label)
	return
}

// Sheet is a mapsheet as the page shows it: its name, and the map pack or box it comes from ("" when the book names none).
type Sheet struct{ Name, Pack string }

// SheetList is the track's mapsheets with each one's pack split off its name ("Park District (MP: City)").
func (t TrackTerrain) SheetList() []Sheet {
	var out []Sheet
	for _, s := range t.Sheets {
		sh := Sheet{Name: s}
		if i := strings.LastIndex(s, " ("); i > 0 && strings.HasSuffix(s, ")") {
			sh.Name, sh.Pack = s[:i], s[i+2:len(s)-1]
		}
		out = append(out, sh)
	}
	return out
}
