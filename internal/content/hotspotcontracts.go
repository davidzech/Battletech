package content

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/starmap"
)

// The books' hot spots (a Hot Spots campaign's HotSpots.md front matter): each a star system offering ready-made contracts, usually two on opposite sides, with
// their terms as steps on the Contract Steps Table. Only names and numbers: the books' briefs stay in the books.

// HotSpot is one hot spot of the books.
type HotSpot struct {
	ID     string `yaml:"id" json:"id"`
	Name   string `yaml:"name" json:"name"`
	Region string `yaml:"region" json:"region"`
	Pages  string `yaml:"pages" json:"pages"`
	// System is the star map's name of its system; Planet the place the book names when that differs (a numbered planet, a continent).
	System    string            `yaml:"system" json:"system"`
	Planet    string            `yaml:"planet" json:"planet,omitempty"`
	Terrain   string            `yaml:"terrain" json:"terrain"`
	Tracks    string            `yaml:"tracks" json:"tracks"`
	Contracts []HotSpotContract `yaml:"contracts" json:"contracts"`
	// Complications is how each player rolls on its Command Complications table before a track: by default 1D6, +1 with Liaison command, +2 House, +3
	// Integrated, as most of the books' hot spots say; a hot spot that says otherwise sets its own (or none).
	Complications *HotSpotComplications `yaml:"complications" json:"-"`
	// Brief is the part of its mission brief the site plays (brief.go): its tracks, who wins, counts kept and units added; nil leaves them to the book.
	Brief *Brief `yaml:"brief" json:"-"`
	// Repeat lets a command take its contracts again and again (Act of Piracy, the Game Worlds); a hot spot's contracts are otherwise taken once.
	Repeat bool `yaml:"repeat" json:"repeat,omitempty"`
	// Hires are its temporary hires (hires.go).
	Hires []Hire `yaml:"hires" json:"-"`
	// Mapsheets is the brief's own Mapsheet Table (1D6), standing in for the generic one of its terrain; empty when the brief uses the generic tables.
	Mapsheets []MapsheetRow `yaml:"mapsheets" json:"-"`
	// MapsheetDice is its dice when not 1D6 (Chahar's 2D6); MapsheetUnique says a sheet rolled twice is ignored.
	MapsheetDice   string `yaml:"mapsheet_dice" json:"-"`
	MapsheetUnique bool   `yaml:"mapsheet_unique" json:"-"`
}

// MapsheetRow is a line of a hot spot's Mapsheet Table: the rolls it covers ("5", "1-2") and the sheet.
type MapsheetRow struct {
	Roll string `yaml:"roll"`
	Name string `yaml:"name"`
}

// TerrainRows are the hot spot's Mapsheet Table as the rules engine reads it; false for a row that isn't a roll (loading reports it).
func (h HotSpot) TerrainRows() ([]hotspots.TerrainRow, bool) {
	var out []hotspots.TerrainRow
	for _, r := range h.Mapsheets {
		m := complicationRoll.FindStringSubmatch(strings.TrimSpace(r.Roll))
		if m == nil || m[2] != "" || strings.TrimSpace(r.Name) == "" {
			return nil, false
		}
		from, _ := strconv.Atoi(m[1])
		to := from
		if m[3] != "" {
			to, _ = strconv.Atoi(m[3])
		}
		out = append(out, hotspots.TerrainRow{From: from, To: to, Name: r.Name})
	}
	return out, true
}

// MapsheetGap is a roll of the hot spot's Mapsheet Table that no row covers (a gap in its dice range), or 0 when every roll has a sheet or it has no table of its own.
func (h HotSpot) MapsheetGap() int {
	rows, ok := h.TerrainRows()
	if !ok || len(rows) == 0 {
		return 0
	}
	lo, hi := 1, 6
	if h.MapsheetDice == "2D6" {
		lo, hi = 2, 12
	}
	for n := lo; n <= hi; n++ {
		if !slices.ContainsFunc(rows, func(r hotspots.TerrainRow) bool { return n >= r.From && n <= r.To }) {
			return n
		}
	}
	return 0
}

// Letter is a contract's side letter in its hot spot's brief: its brief_side, else the letter its id ends in.
func (c HotSpotContract) Letter() string {
	if c.BriefSide != "" {
		return c.BriefSide
	}
	return c.ID[len(c.ID)-1:]
}

// HotSpotComplications is a hot spot's complications roll: its dice and the modifiers its Command rights add, or none at all, and a short note of who rolls
// when that isn't each player (our words, never the book's).
type HotSpotComplications struct {
	None       bool   `yaml:"none"`
	Dice       string `yaml:"dice"`
	Liaison    *int   `yaml:"liaison"`
	House      *int   `yaml:"house"`
	Integrated *int   `yaml:"integrated"`
	Note       string `yaml:"note"`
	// Kinds are the track types that roll (all when empty). Only is the one side that rolls, by its brief's letter ("" for both); Once is one roll for the
	// track, the command's; Repeat that a side rolls once with Liaison command, twice with House and three times with Integrated, rather than once.
	Kinds  []string `yaml:"kinds"`
	Only   string   `yaml:"only"`
	Once   bool     `yaml:"once"`
	Repeat bool     `yaml:"repeat"`
}

// ComplicationRolls is what a track rolls on the Command Complications table: the dice and modifier of a roll, how many rolls the command makes and how many
// the OpFor's side does (the site makes those itself), and the hot spot's note.
type ComplicationRolls struct {
	Dice     string `json:"dice"`
	Modifier int    `json:"modifier"`
	You      int    `json:"you"`
	OpFor    int    `json:"opfor"`
	Note     string `json:"note,omitempty"`
}

// Rolls are the complications one side of the hot spot (its letter in the brief) rolls for a track of this type under its Command rights: a roll's dice and
// modifier, and how many (0 when it rolls none), with the hot spot's note.
func (h HotSpot) Rolls(side, command, kind string) (roll hotspots.Complications, n int, note string) {
	roll, note, ok := h.ComplicationsFor(command)
	if !ok {
		return hotspots.Complications{}, 0, note
	}
	c := h.Complications
	switch {
	case c == nil:
		return roll, 1, note
	case len(c.Kinds) > 0 && !slices.Contains(c.Kinds, kind), c.Only != "" && c.Only != side:
		return roll, 0, note
	case c.Repeat:
		return roll, max(map[string]int{"House": 2, "Integrated": 3}[command], 1), note
	}
	return roll, 1, note
}

// OtherSide is the hot spot's contract opposed to the one with this ID, when it has exactly one other side (the OpFor's: its terms are the OpFor's).
func (h HotSpot) OtherSide(id string) (HotSpotContract, bool) {
	var other []HotSpotContract
	for _, ct := range h.Contracts {
		if ct.ID != id {
			other = append(other, ct)
		}
	}
	if len(other) != 1 {
		return HotSpotContract{}, false
	}
	return other[0], true
}

// RandomRolls are a random contract's complications: each side rolls once, by the Command rights.
func RandomRolls(command string) ComplicationRolls {
	c := hotspots.RandomComplications(command)
	return ComplicationRolls{Dice: c.Dice, Modifier: c.Modifier, You: 1, OpFor: 1}
}

// ComplicationsFor is the hot spot's complications roll for a contract with these Command rights (the step's label), its note, and false when it has none.
func (h HotSpot) ComplicationsFor(command string) (hotspots.Complications, string, bool) {
	c := HotSpotComplications{}
	if h.Complications != nil {
		c = *h.Complications
	}
	if c.None {
		return hotspots.Complications{}, c.Note, false
	}
	mod := func(p *int, def int) int {
		if p != nil {
			return *p
		}
		return def
	}
	out := hotspots.Complications{Dice: "1D6"}
	if c.Dice != "" {
		out.Dice = strings.ToUpper(c.Dice)
	}
	switch command {
	case "Liaison":
		out.Modifier = mod(c.Liaison, 1)
	case "House":
		out.Modifier = mod(c.House, 2)
	case "Integrated":
		out.Modifier = mod(c.Integrated, 3)
	}
	return out, c.Note, true
}

// HotSpotContract is one of a hot spot's contracts, as the book offers it.
type HotSpotContract struct {
	ID       string         `yaml:"id" json:"id"`
	Name     string         `yaml:"name" json:"name"`
	Employer string         `yaml:"employer" json:"employer"`
	Side     string         `yaml:"side" json:"side,omitempty"`
	Type     string         `yaml:"type" json:"type"`
	Months   int            `yaml:"months" json:"months"`
	Terms    hotspots.Steps `yaml:"terms" json:"terms"`
	Fixed    []string       `yaml:"fixed" json:"fixed,omitempty"`
	Floor    map[string]int `yaml:"floor" json:"floor,omitempty"`
	Scale    int            `yaml:"scale" json:"scale,omitempty"`  // a Contract Scale it must be taken at
	MinBV    int            `yaml:"min_bv" json:"minBV,omitempty"` // the BV of units the command must start it with
	// CombatPay multiplies its combat pay (Sun Prairie's Raid, 2); 0 is 1.
	CombatPay float64 `yaml:"combat_pay" json:"combatPay,omitempty"`
	// BriefSide is its side in the brief (A or B) when its id doesn't end in that letter (Hinterlands' Toland, Mogyorod, Wotan).
	BriefSide string `yaml:"brief_side" json:"-"`
	// OpForName is what the books call the other side of this contract, when they name it: the random OpFor goes by it.
	OpForName string `yaml:"opfor_name" json:"-"`
}

// Limits are the contract's nonnegotiable terms and floors.
func (c HotSpotContract) Limits() hotspots.Limits {
	return hotspots.Limits{Fixed: c.Fixed, Floor: c.Floor}
}

// Book is the book a region's hot spots are in.
func (h HotSpot) Book() string { return "Hot Spots: " + h.Region }

type hotSpotsMeta struct {
	HotSpots []HotSpot `yaml:"hot_spots"`
}

var hotSpotID = regexp.MustCompile(`^[a-z0-9_]+$`)

// loadHotSpots reads dir/HotSpots.md (a Hot Spots campaign's) and checks it: unique ids, regions the campaign starts in, systems on the star map, terms on the
// Steps Table, known limits.
func (c *Campaign) loadHotSpots(dir string) {
	var meta hotSpotsMeta
	if _, err := readMarkdown(filepath.Join(dir, "HotSpots.md"), &meta); err != nil {
		c.Problems = append(c.Problems, "HotSpots.md: "+err.Error())
		return
	}
	if len(meta.HotSpots) > 0 && !c.HotSpots() {
		c.Problems = append(c.Problems, "HotSpots.md: hot spots are only for a Hot Spots campaign (kind: "+KindHotSpots+")")
		return
	}
	m, err := starmap.Load()
	if err != nil {
		c.Problems = append(c.Problems, "HotSpots.md: cannot read the star map: "+err.Error())
		return
	}
	seen := map[string]bool{}
	for _, h := range meta.HotSpots {
		bad := func(f string, a ...any) {
			c.Problems = append(c.Problems, "HotSpots.md: "+h.Name+": "+fmt.Sprintf(f, a...))
		}
		if !hotSpotID.MatchString(h.ID) || seen["h:"+h.ID] {
			bad("id %q is not lowercase snake_case, or not unique", h.ID)
			continue
		}
		seen["h:"+h.ID] = true
		if _, ok := h.TerrainRows(); !ok {
			bad("mapsheets has a row that isn't a roll like 5 or 1-2 with a sheet")
			continue
		}
		if h.MapsheetDice != "" && h.MapsheetDice != "1D6" && h.MapsheetDice != "2D6" {
			bad("mapsheet_dice is 1D6 or 2D6")
			continue
		}
		if n := h.MapsheetGap(); n > 0 {
			bad("mapsheets has no row for a roll of %d", n)
			continue
		}
		if hc := h.Complications; hc != nil && hc.Only != "" && hc.Only != "A" && hc.Only != "B" {
			bad("complications: only is A or B")
			continue
		}
		if h.Brief != nil {
			for _, t := range h.Brief.Tracks {
				if t.Terrain != "" {
					if got, _ := hotspots.ContractTerrain(t.Terrain); got == "" {
						bad("track %d: terrain %q is not one the Mapsheet Tables have", t.N, t.Terrain)
					}
				}
			}
		}
		region, ok := c.StartRegion(h.Region)
		if !ok {
			bad("region %q is not one of start_regions", h.Region)
			continue
		}
		h.Region = region
		name, ok := m.SystemNamed(h.System)
		if h.System == "" && h.Brief != nil && len(h.Brief.Systems) > 0 { // a roving hot spot: its system is rolled
			ok = true
			for i, s := range h.Brief.Systems {
				if n, found := m.SystemNamed(s.System); found {
					h.Brief.Systems[i].System = n
				} else {
					bad("%q is not a system on the star map", s.System)
					ok = false
				}
			}
		}
		if !ok {
			bad("%q is not a system on the star map", h.System)
			continue
		}
		h.System = name
		if len(h.Contracts) == 0 {
			bad("no contracts")
			continue
		}
		ok = true
		for _, ct := range h.Contracts {
			switch {
			case ct.ID == "" || seen["c:"+ct.ID]:
				bad("contract id %q is empty or not unique", ct.ID)
			case strings.TrimSpace(ct.Name) == "" || strings.TrimSpace(ct.Type) == "":
				bad("contract %s needs a name and a type", ct.ID)
			case ct.Months < 1:
				bad("contract %s needs its months", ct.ID)
			case ct.Scale < 0 || ct.Scale > c.MaxScale:
				bad("contract %s: scale %d is not 1 to max_scale", ct.ID, ct.Scale)
			default:
				if err := ct.Terms.Valid(); err != nil {
					bad("contract %s: %v", ct.ID, err)
				} else if err := ct.Limits().Valid(); err != nil {
					bad("contract %s: %v", ct.ID, err)
				} else {
					seen["c:"+ct.ID] = true
					continue
				}
			}
			ok = false
		}
		if ok && h.Brief != nil {
			var sides []string
			for _, ct := range h.Contracts {
				if s := ct.Letter(); s != "A" && s != "B" {
					bad("contract %s: a hot spot with a brief names its sides by ids ending in A or B, or brief_side", ct.ID)
					ok = false
				} else {
					sides = append(sides, s)
				}
			}
			for _, p := range h.Brief.check(sides) {
				bad("%s", p)
				ok = false
			}
		}
		for _, p := range h.checkHires() {
			bad("%s", p)
			ok = false
		}
		if ok {
			c.HotSpotList = append(c.HotSpotList, h)
		}
	}
}

// HotSpotsIn are the hot spots of a region, in the books' order.
func (c *Campaign) HotSpotsIn(region string) []HotSpot {
	var out []HotSpot
	for _, h := range c.HotSpotList {
		if strings.EqualFold(h.Region, region) {
			out = append(out, h)
		}
	}
	return out
}

// HotSpotContractByID finds a hot spot's contract by its id.
func (c *Campaign) HotSpotContractByID(id string) (HotSpot, HotSpotContract, bool) {
	for _, h := range c.HotSpotList {
		for _, ct := range h.Contracts {
			if ct.ID == id {
				return h, ct, true
			}
		}
	}
	return HotSpot{}, HotSpotContract{}, false
}
