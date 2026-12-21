package content

import (
	"fmt"
	"strconv"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/pilot"
)

// Hire is one of a hot spot's temporary hires (HotSpots.md hires:): a local MechWarrior and their unit the command may pay to field in a track (Hot Spots:
// Draconis Reach p. 30), with the hot spot's price. Only names and numbers, never the books' text.
type Hire struct {
	ID        string   `yaml:"id"`
	Name      string   `yaml:"name"`
	Unit      string   `yaml:"unit"` // MekBay unit ID
	Gunnery   int      `yaml:"gunnery"`
	Piloting  int      `yaml:"piloting"`
	Edge      int      `yaml:"edge"`      // Edge tokens (1 when not given)
	Abilities []string `yaml:"abilities"` // Edge abilities, by ID (pilot.AbilityCatalog)
	// Side is the contract's side (its brief letter, A or B) that may hire them; "" either.
	Side string `yaml:"side"`
	// Pay is SP a track they take part in; PerKill SP per unit they destroy (negative: a refund); Internal SP if their unit takes internal damage in more
	// than one location; Success and Failure SP if the track is successful or not.
	Pay      int `yaml:"pay"`
	PerKill  int `yaml:"per_kill"`
	Internal int `yaml:"internal"`
	Success  int `yaml:"success"`
	Failure  int `yaml:"failure"`
	// Group hires them together with the hot spot's others of the same group, for the first one's Pay (the Twins).
	Group string `yaml:"group"`
	// Rearm: the command also pays their rearming (Eir).
	Rearm bool `yaml:"rearm"`
	// Keep is what hiring them permanently after the contract costs: "" half their unit's BV (p. 32), "free", "never", or a number of SP.
	Keep string `yaml:"keep"`
	// UnitOnly is a unit whose pilot only stands in (Toland's FrankenMech and its technician): keeping it keeps the unit, not the pilot.
	UnitOnly bool   `yaml:"unit_only"`
	Note     string `yaml:"note"` // our own short note of their terms
}

// KeepPrice is what keeping a hire after the contract costs, its unit's BV given; ok is false for one who can't be kept.
func (h Hire) KeepPrice(bv int) (int, bool) {
	switch h.Keep {
	case "":
		return bv / 2, true
	case "free":
		return 0, true
	case "never":
		return 0, false
	}
	n, err := strconv.Atoi(h.Keep)
	return n, err == nil
}

// EdgeTokens is the hire's Edge tokens: 1, a new pilot's, when not given.
func (h Hire) EdgeTokens() int { return max(h.Edge, 1) }

// HiresFor are the hires a contract's side may take: the hot spot's for that side or either. A group comes whole.
func (h HotSpot) HiresFor(side string) []Hire {
	var out []Hire
	for _, x := range h.Hires {
		if x.Side == "" || x.Side == side {
			out = append(out, x)
		}
	}
	return out
}

// HireByID finds one of the hot spot's hires.
func (h HotSpot) HireByID(id string) (Hire, bool) {
	for _, x := range h.Hires {
		if x.ID == id {
			return x, true
		}
	}
	return Hire{}, false
}

// checkHires lists the problems of a hot spot's hires.
func (h HotSpot) checkHires() []string {
	var out []string
	seen := map[string]bool{}
	groups := map[string]int{}
	for _, x := range h.Hires {
		bad := func(f string, a ...any) {
			out = append(out, fmt.Sprintf("hot spot %s: hire %s: ", h.ID, x.ID)+fmt.Sprintf(f, a...))
		}
		switch {
		case x.ID == "" || x.Name == "":
			bad("needs an id and a name")
		case seen[x.ID]:
			bad("listed twice")
		}
		seen[x.ID] = true
		if _, ok := catalog.ByName(x.Unit); !ok {
			bad("unknown unit %q", x.Unit)
		}
		if x.Gunnery < 0 || x.Gunnery > 8 || x.Piloting < 0 || x.Piloting > 8 {
			bad("skills are 0 to 8")
		} else if _, ok := pilot.AllocationFor(x.Gunnery, x.Piloting, x.EdgeTokens(), len(x.Abilities)); !ok && !x.UnitOnly {
			bad("skills %d/%d, %d Edge tokens and %d abilities are off the ladders", x.Gunnery, x.Piloting, x.EdgeTokens(), len(x.Abilities))
		}
		for _, a := range x.Abilities {
			if _, ok := pilot.AbilityByID(a); !ok {
				bad("unknown Edge ability %q", a)
			}
		}
		if x.Side != "" && x.Side != "A" && x.Side != "B" {
			bad("side is A, B or empty")
		}
		if x.Pay < 0 || x.Internal < 0 || x.Success < 0 || x.Failure < 0 {
			bad("pay can't be negative (per_kill may be)")
		}
		if x.Keep != "" && x.Keep != "free" && x.Keep != "never" {
			if n, err := strconv.Atoi(x.Keep); err != nil || n < 0 {
				bad("keep is free, never or SP")
			}
		}
		if x.Group != "" {
			groups[x.Group]++
		}
	}
	for g, n := range groups {
		if n < 2 {
			out = append(out, fmt.Sprintf("hot spot %s: hire group %s has one hire", h.ID, g))
		}
	}
	return out
}
