package site

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// A campaign can require its starting hangar to hold at least so many mechs, totalling at most so much BV (Intro.md
// front matter starting_min_mechs and starting_bv). BV is the unit's base BV, which is what a standard 4/5 pilot
// gives it: pilot skill never changes BV in this campaign. The wizard asks for this check as soon as a valid hangar
// link is pasted, and the server runs it again when the campaign is started, since a browser can't be trusted.

// startCheckUnit is one hangar unit as the starting check counts it.
type startCheckUnit struct {
	Name     string  `json:"name"` // the Clan name when the design has one
	Model    string  `json:"model"`
	Role     string  `json:"role"`
	Icon     string  `json:"icon"` // URL
	Tons     float64 `json:"tons"`
	BV       int     `json:"bv"`
	Gunnery  int     `json:"gunnery"`
	Piloting int     `json:"piloting"`
	Mech     bool    `json:"mech"`
	Unknown  bool    `json:"unknown"` // not in the unit catalog, so its BV can't be worked out
	Open     bool    `json:"open"`    // a Veteran Command's unit from outside its faction's units
}

// startCheck is the result of checking a hangar against a campaign's starting conditions.
type startCheck struct {
	Units []startCheckUnit `json:"units"`
	Mechs int              `json:"mechs"`
	// Places is how many of a Hot Spots command's places its units fill under 'Mech Commander (p. 38): a 'Mech or combat vehicle one, battle armor half (1
	// or 2 in place of a 'Mech); the limits count places then.
	Places    int      `json:"places,omitempty"`
	BV        int      `json:"bv"`
	MaxBV     int      `json:"maxBV"`     // 0 if the campaign sets no limit
	MinMechs  int      `json:"minMechs"`  // 0 if the campaign requires none
	MaxMechs  int      `json:"maxMechs"`  // the most units the hangar may hold; 0 if the campaign sets no limit
	OpenUnits int      `json:"openUnits"` // a Veteran Command's units from outside its faction's
	MaxOpen   int      `json:"maxOpen"`   // and how many it may have
	Problems  []string `json:"problems"`
	OK        bool     `json:"ok"`
}

// checkStartingHangar counts a hangar's mechs and BV and lists what keeps it from meeting the campaign's starting
// conditions.
func checkStartingHangar(h mekbay.HangarForce, c *content.Campaign) startCheck {
	res := startCheck{Units: []startCheckUnit{}, Problems: []string{}, MaxBV: c.StartingBV, MinMechs: c.StartingMinMechs, MaxMechs: c.StartingMaxMechs}
	var unknown, refused []string
	halves := 0 // places filled, in halves
	for _, hu := range h.Units {
		u, ok := catalog.ByName(hu.Unit)
		if !ok {
			res.Units = append(res.Units, startCheckUnit{Name: hu.Unit, Icon: catalog.DefaultIconURL(""), Gunnery: hu.Gunnery, Piloting: hu.Piloting, Unknown: true})
			unknown = append(unknown, hu.Unit)
			continue
		}
		name, model := catalog.Names(u)
		cu := startCheckUnit{Name: name, Model: model, Role: catalog.RoleLabel(u), Icon: catalog.IconURL(u), Tons: u.Tons, BV: u.BV, Gunnery: hu.Gunnery, Piloting: hu.Piloting, Mech: u.Type == "Mek"}
		res.Units = append(res.Units, cu)
		res.BV += cu.BV
		if cu.Mech {
			res.Mechs++
		}
		// A Hot Spots command starts with 'Mechs; under 'Mech Commander combat vehicles and battle armor too (the Tanker and Battle Armor options).
		switch kind := unitKind(u); {
		case !c.HotSpots():
		case cu.Mech:
			halves += 2
		case c.IsImport && (kind == "vehicle" || kind == "battle armor"): // an imported command has no places to fill
		case c.MechCommander && kind == "vehicle":
			halves += 2
		case c.MechCommander && kind == "battle armor":
			halves++
		default:
			refused = append(refused, strings.TrimSpace(name+" "+model))
		}
	}
	if len(refused) > 0 {
		what := "'Mechs"
		if c.MechCommander || c.IsImport {
			what = "'Mechs, combat vehicles and battle armor"
		}
		res.Problems = append(res.Problems, fmt.Sprintf("A command starts with %s only, not %s.", what, strings.Join(refused, ", ")))
	}
	if c.HotSpots() && c.MechCommander {
		res.Places = (halves + 1) / 2
		if res.MinMechs > 0 && res.Places < res.MinMechs {
			res.Problems = append(res.Problems, fmt.Sprintf("You need at least %d units (you have %d).", res.MinMechs, res.Places))
		}
		if res.MaxMechs > 0 && res.Places > res.MaxMechs {
			res.Problems = append(res.Problems, fmt.Sprintf("Your force may fill at most %d places (it fills %d): a 'Mech or combat vehicle takes one, two battle armor units share one.", res.MaxMechs, res.Places))
		}
	}
	if len(unknown) > 0 {
		res.Problems = append(res.Problems, fmt.Sprintf("%s isn't in the unit catalog, so its BV is unknown.", strings.Join(unknown, ", ")))
	}
	places := c.HotSpots() && c.MechCommander // counted as places above
	if res.MinMechs > 0 && res.Mechs < res.MinMechs && !places {
		res.Problems = append(res.Problems, fmt.Sprintf("You need at least %d mechs in your hangar (you have %d).", res.MinMechs, res.Mechs))
	}
	if res.MaxMechs > 0 && len(res.Units) > res.MaxMechs && !places {
		res.Problems = append(res.Problems, fmt.Sprintf("Your hangar may hold at most %d mechs (you have %d units).", res.MaxMechs, len(res.Units)))
	}
	// A Veteran Command's units: at most so many of one design, and at most so many from outside its faction's units (a Custom command has no faction).
	if c.MostOfADesign > 0 {
		count := map[string]int{}
		var over []string
		for _, hu := range h.Units {
			if count[hu.Unit]++; count[hu.Unit] == c.MostOfADesign+1 {
				name := hu.Unit
				if u, ok := catalog.ByName(hu.Unit); ok {
					name = catalog.DisplayName(u)
				}
				over = append(over, name)
			}
		}
		if len(over) > 0 {
			res.Problems = append(res.Problems, fmt.Sprintf("At most %d of one design: %s.", c.MostOfADesign, strings.Join(over, ", ")))
		}
	}
	if c.IsVeteran && c.AvailabilityFaction != "" {
		if avail := catalog.Available(c.AvailabilityFaction, c.AvailabilityEra); avail != nil {
			open := 0
			for i, hu := range h.Units {
				if !avail[hu.Unit] {
					open++
					res.Units[i].Open = true
				}
			}
			res.OpenUnits, res.MaxOpen = open, c.OpenUnits
			if open > c.OpenUnits {
				res.Problems = append(res.Problems, fmt.Sprintf("Only %d of your units may come from outside the %s units (you have %d).", c.OpenUnits, c.AvailabilityFaction, open))
			}
		}
	}
	if res.MaxBV > 0 && res.BV > res.MaxBV {
		res.Problems = append(res.Problems, fmt.Sprintf("Your hangar totals %s BV, over the %s BV starting limit.", format.Commas(res.BV), format.Commas(res.MaxBV)))
	}
	if c.IsImport && len(res.Units) == 0 {
		res.Problems = append(res.Problems, "The force has no units.")
	}
	res.OK = len(res.Problems) == 0
	return res
}

// hangarCheck reads the hangar behind a pasted link and checks it against a campaign's starting conditions, so the
// start wizard can say what is wrong before the player submits. It reads, never writes.
func (s *Server) hangarCheck(w http.ResponseWriter, r *http.Request) {
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	c, ok := s.lib.Campaign(r.FormValue("campaign"))
	if !ok {
		http.Error(w, "unknown campaign", http.StatusNotFound)
		return
	}
	pt, found, err := s.store.Playthrough(r.Context(), playthroughID(seed))
	if err != nil {
		http.Error(w, "could not load playthrough", http.StatusInternalServerError)
		return
	}
	if !found || !pt.Configured() {
		http.Error(w, "Name your account first.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// A Hot Spots command is checked at the Scale it starts at.
	if c.HotSpots() {
		var st storage.Standing
		if c, err = hotSpotsStart(r, c, &st); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	// Mechs picked on the site are checked as they are; a link is read from MekBay first.
	if units, err := parseStartingUnits(r); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	} else if units != nil {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(checkStartingHangar(mekbay.DraftHangar(units), c))
		return
	}
	link, err := mekbay.ParseHangarLink(r.FormValue("hangar"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h, err := s.readLink(r.Context(), link)
	if err != nil && link.Units != "" {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	} else if err != nil {
		log.Printf("read hangar for the start check: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(checkStartingHangar(h, c))
}
