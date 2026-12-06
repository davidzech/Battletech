package pilot

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// BattleTech: Aces named pilots (the Alpha Strike campaign game, internal/aces) follow the pilot card of its log sheets: one Skill instead of Gunnery and
// Piloting, the same Edge tokens and Edge abilities columns as the Classic BattleTech table, a type chosen when the pilot is made, an MVP count and a
// Wounded box. As with the Classic pilots, each earned SP is allocated to one column, and a column's level is how far its SP reaches along its ladder.

// AcesSkillLadder is the pilot card's Skill column: Skill 4 at the start, better as the number falls.
var AcesSkillLadder = ladder{"skill", "Skill", 4, []ladderRow{{3, 400}, {2, 900}, {1, 1900}, {0, 3400}}}

// acesLadders are the pilot card's three columns, in its order.
var acesLadders = []ladder{AcesSkillLadder, edgeTokensLadder, EdgeAbilitiesLadder}

// AcesLaddersJSON is the three Aces ladders as JSON, for the SP allocator (allocator.js), which works levels out exactly as the server does.
var AcesLaddersJSON = func() string {
	var views []ladderView
	for _, l := range acesLadders {
		views = append(views, ladderView{l, boxLabel(l)})
	}
	b, err := json.Marshal(views)
	if err != nil {
		panic(err)
	}
	return string(b)
}()

// AcesType is a kind of unit an Aces pilot is trained for: the pilot card's Type, chosen when the pilot is made and never changed.
type AcesType struct {
	Code string `json:"code"` // as the card is filled in: BM, CV...
	Name string `json:"name"`
}

// AcesTypes are the pilot types, the Alpha Strike unit types an Aces force fields (VTOLs are combat vehicles).
var AcesTypes = []AcesType{
	{"BM", "BattleMech"}, {"CV", "Combat Vehicle"}, {"BA", "Battle Armor"}, // the only named pilot types (Aces rulebook): infantry and ProtoMeks have unnamed crews
}

// AcesTypesJSON is AcesTypes as JSON, for the pages' type pickers.
var AcesTypesJSON = func() string {
	b, err := json.Marshal(AcesTypes)
	if err != nil {
		panic(err)
	}
	return string(b)
}()

// ParseAcesType checks a pilot type code (case is ignored) and returns it as it is listed.
func ParseAcesType(raw string) (string, error) {
	for _, t := range AcesTypes {
		if strings.EqualFold(strings.TrimSpace(raw), t.Code) {
			return t.Code, nil
		}
	}
	return "", errors.New("Choose the pilot's type: BattleMech, Combat Vehicle or Battle Armor.")
}

// ParseCallsign validates an Aces pilot's callsign: 1 to 30 characters, like a Classic pilot's name.
func ParseCallsign(raw string) (string, error) {
	name, err := ParseName(raw, "pilot")
	if err != nil || utf8.RuneCountInString(name) > 30 {
		return "", errors.New("Give your pilot a callsign of 1 to 30 letters, numbers and spaces (apostrophes, hyphens and a few marks are fine).")
	}
	return name, nil
}

// AcesSP is SP spread over an Aces pilot's three columns.
type AcesSP struct {
	Skill         int `json:"skill"`
	EdgeTokens    int `json:"edge_tokens"`
	EdgeAbilities int `json:"edge_abilities"`
}

// Total is all the SP in the allocation.
func (a AcesSP) Total() int { return a.Skill + a.EdgeTokens + a.EdgeAbilities }

// Valid reports whether no column is negative.
func (a AcesSP) Valid() bool { return a.Skill >= 0 && a.EdgeTokens >= 0 && a.EdgeAbilities >= 0 }

// WithinLadders says no column holds more SP than its ladder's top takes (an imported pilot's, which has no starting budget).
func (a AcesSP) WithinLadders() bool {
	return a.Skill <= AcesSkillLadder.top() && a.EdgeTokens <= edgeTokensLadder.top() && a.EdgeAbilities <= EdgeAbilitiesLadder.top()
}

// AcesPilot is a named pilot of an Aces force: a pilot card.
type AcesPilot struct {
	ID       string
	Callsign string
	Type     string // an AcesTypes code
	Portrait string // a file in portraits/; "" works one out from the ID
	TotalSP  int    // every SP earned; what the columns don't hold is unallocated
	SP       AcesSP
	MVPs     int
	Sorties  int  // sorties played
	Wounded  bool // must sit out the next sortie
	Fallen   bool // killed in action: kept, on the Memorial
	// Abilities are the IDs of the Edge abilities learned, in order (AcesAbilityCatalog's, its effects still to be written up, so the pages show only
	// their names).
	Abilities []string
}

// Skill is the pilot's Skill (lower is better).
func (p AcesPilot) Skill() int { return AcesSkillLadder.At(p.SP.Skill).Level }

// EdgeTokens is how many Edge tokens the pilot starts each sortie with.
func (p AcesPilot) EdgeTokens() int { return edgeTokensLadder.At(p.SP.EdgeTokens).Level }

// EdgeAbilities is how many Edge abilities the pilot has earned.
func (p AcesPilot) EdgeAbilities() int { return EdgeAbilitiesLadder.At(p.SP.EdgeAbilities).Level }

// Unallocated is the earned SP not yet in a column.
func (p AcesPilot) Unallocated() int { return max(0, p.TotalSP-p.SP.Total()) }

// PendingAbilities is how many earned Edge abilities the pilot hasn't chosen yet.
func (p AcesPilot) PendingAbilities() int { return max(0, p.EdgeAbilities()-len(p.Abilities)) }

// AcesColumn is one column of an Aces pilot as the pages show it (pilotcard.js reads these names).
type AcesColumn struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Label   string `json:"label"`
	SP      int    `json:"sp"`
	Level   int    `json:"level"`
	HasNext bool   `json:"hasNext"`
	NextAt  int    `json:"nextAt"`
	NextLvl int    `json:"nextLvl"`
	Percent int    `json:"percent"`
}

// AcesPilotView is an Aces pilot with everything the pages show worked out.
type AcesPilotView struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"` // the callsign, under the name the shared pilot card reads
	Type          string        `json:"type"`
	TypeName      string        `json:"typeName"`
	Portrait      string        `json:"portrait"`
	PortraitURL   string        `json:"portraitUrl"`
	Skill         int           `json:"skill"`
	EdgeTokens    int           `json:"edgeTokens"`
	EdgeAbilities int           `json:"abilities"`
	Earned        int           `json:"earned"`
	Unallocated   int           `json:"unallocated"`
	MVPs          int           `json:"mvps"`
	Sorties       int           `json:"sorties"`
	Wounded       bool          `json:"wounded"`
	Fallen        bool          `json:"fallen"`
	Learned       []AcesAbility `json:"learned"`
	Pending       int           `json:"pending"`
	Columns       []AcesColumn  `json:"columns"`
	SPByColumn    AcesSP        `json:"sp"`
}

// View works out what the pages show of the pilot.
func (p AcesPilot) View() AcesPilotView {
	col := func(l ladder, sp int) AcesColumn {
		at := l.At(sp)
		c := AcesColumn{Key: l.Key, Name: l.Name, Label: boxLabel(l), SP: sp, Level: at.Level, Percent: 100}
		if n, ok := l.next(sp); ok {
			c.HasNext, c.NextAt, c.NextLvl = true, n.SP, n.Level
			c.Percent = stepPercent(sp, at.SP, n.SP)
		}
		return c
	}
	typeName := p.Type
	for _, t := range AcesTypes {
		if t.Code == p.Type {
			typeName = t.Name
		}
	}
	learned := []AcesAbility{}
	for _, id := range p.Abilities {
		if a, ok := AcesAbilityByID(id); ok {
			learned = append(learned, AcesAbility{a.ID, a.Name})
		}
	}
	return AcesPilotView{
		ID: p.ID, Name: p.Callsign, Type: p.Type, TypeName: typeName, Portrait: portraitOf(p.ID, p.Portrait), PortraitURL: portraitURL(portraitOf(p.ID, p.Portrait)),
		Skill: p.Skill(), EdgeTokens: p.EdgeTokens(), EdgeAbilities: p.EdgeAbilities(),
		Earned: p.TotalSP, Unallocated: p.Unallocated(), MVPs: p.MVPs, Sorties: p.Sorties, Wounded: p.Wounded, Fallen: p.Fallen,
		Learned: learned, Pending: p.PendingAbilities(), SPByColumn: p.SP,
		Columns: []AcesColumn{col(AcesSkillLadder, p.SP.Skill), col(edgeTokensLadder, p.SP.EdgeTokens), col(EdgeAbilitiesLadder, p.SP.EdgeAbilities)},
	}
}

// AcesAbility is an Edge ability as an Aces pilot card lists it: its name only, since its Aces effect isn't written up yet.
type AcesAbility struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// acesAbilityEntry is an Edge ability as the Aces pickers list it (abilitycard.js): the shared name and category, and in place of the Hot Spots rule a note
// that its Alpha Strike effect is still to be written up.
type acesAbilityEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Text     string `json:"text"`
}

// AcesEffectTBD is what an Aces Edge ability's card says until its Alpha Strike effect is written up.
const AcesEffectTBD = "Its effect in Alpha Strike (BattleTech Aces) is still to be written up here."

// The Aces boxes' Edge Ability cards. Scouring Sands' twelve are Hot Spots: Draconis Reach's (which took them from it), so they are AbilityCatalog's;
// Snowblind adds twelve cards of its own. Their effects aren't written up yet: the pages show names only.
var snowblindAbilities = []EdgeAbility{
	{ID: "local_observer", Name: "Local Observer"},
	{ID: "finisher", Name: "Finisher"},
	{ID: "lone_wolf", Name: "Lone Wolf"},
	{ID: "sniper", Name: "Sniper"},
	{ID: "inspiring", Name: "Inspiring"},
	{ID: "ghost", Name: "Ghost"},
	{ID: "low_profile", Name: "Low-Profile"},
	{ID: "cool_your_heels", Name: "Cool Your Heels"},
	{ID: "saturation_salvo", Name: "Saturation Salvo"},
	{ID: "knifefighter", Name: "Knifefighter"},
	{ID: "eager", Name: "Eager"},
	{ID: "high_flyer", Name: "High Flyer"},
}

// AcesAbilityCatalog is every Aces Edge ability: Scouring Sands', then Snowblind's.
var AcesAbilityCatalog = append(append([]EdgeAbility{}, AbilityCatalog...), snowblindAbilities...)

var acesAbilityByID = func() map[string]EdgeAbility {
	m := map[string]EdgeAbility{}
	for _, a := range AcesAbilityCatalog {
		m[a.ID] = a
	}
	return m
}()

// AcesAbilityByID looks an Aces Edge ability up by its ID.
func AcesAbilityByID(id string) (EdgeAbility, bool) {
	a, ok := acesAbilityByID[id]
	return a, ok
}

// AcesAbilities are the Edge abilities a pilot of an Aces campaign may learn: Scouring Sands' pilots its box's twelve; Snowblind's (and a Custom force's)
// those and Snowblind's twelve, its box adding them to the game (a force imported from Scouring Sands keeps what its pilots learned).
func AcesAbilities(campaign string) []EdgeAbility {
	if campaign == "scouring_sands" {
		return AbilityCatalog
	}
	return AcesAbilityCatalog
}

// ValidAcesAbility reports whether a pilot of an Aces campaign may learn an Edge ability.
func ValidAcesAbility(campaign, id string) bool {
	for _, a := range AcesAbilities(campaign) {
		if a.ID == id {
			return true
		}
	}
	return false
}

// AcesAbilityIDs are the IDs of AcesAbilities(campaign), for the pickers.
func AcesAbilityIDs(campaign string) []string {
	var out []string
	for _, a := range AcesAbilities(campaign) {
		out = append(out, a.ID)
	}
	return out
}

// AcesAbilitiesJSON is every Aces Edge ability's ID and name, for the Aces ability cards and pickers (each picker offers its campaign's, AcesAbilityIDs).
var AcesAbilitiesJSON = func() string {
	var list []acesAbilityEntry
	for _, a := range AcesAbilityCatalog {
		list = append(list, acesAbilityEntry{a.ID, a.Name, a.Category, AcesEffectTBD})
	}
	b, err := json.Marshal(list)
	if err != nil {
		panic(err)
	}
	return string(b)
}()
