package pilot

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// BattleTech: Aces named pilots (the Alpha Strike campaign game, internal/aces) follow the pilot card of its log sheets: one Skill instead of Gunnery and
// Piloting, the same Edge tokens and Edge abilities columns as the Classic BattleTech table, a type chosen when the pilot is made, an MVP count and a
// Wounded box. As with the Classic pilots, each earned SP is allocated to one column, and a column's level is how far its SP reaches along its ladder.

// AcesSkillLadder is the pilot card's Skill column: Skill 4 at the start, better as the number falls.
var AcesSkillLadder = ladder{"skill", "Skill", 4, []ladderRow{{3, 400, 16}, {2, 900, 36}, {1, 1900, 76}, {0, 3400, 136}}}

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
	// Record is the pilot's service in earlier forces, carried over by a digital import: kept as the site wrote it (JSON), shown in their service record.
	Record   string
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
	Unpaid   bool // recruited, and not charged on a sortie log yet
	// Abilities are the IDs of the Edge abilities learned, in order (AcesAbilityCatalog's).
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

// acesAbilityEntry is an Aces Edge Ability card as the pickers and cards list it (abilitycard.js).
type acesAbilityEntry struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Text     string   `json:"text"`
	Only     []string `json:"only,omitempty"` // the pilot types it is limited to
}

// AcesEdgeAbility is one of the Aces boxes' Edge Ability cards: its name, category and rule as the card prints them (its own text: Scouring Sands' cards share
// Hot Spots' names, AbilityCatalog, whose Classic rules differ), the box it comes in, and the pilot types it is limited to (the card's "BM / CV ONLY";
// none: any).
type AcesEdgeAbility struct {
	EdgeAbility
	Box  string   // the campaign whose box has the card
	Only []string // AcesTypes codes
}

// AcesAbilityCatalog is every Aces Edge Ability card: Scouring Sands' twelve (by the IDs its pilots have always stored, Hot Spots' names), then Snowblind's.
// Snowblind prints two categories of its own, filed with the closest of the others: Local Observer's Support under Indirect Fire (it rerolls artillery and
// Battlefield Support), Inspiring's Command under Defense (beside Protector).
var AcesAbilityCatalog = []AcesEdgeAbility{
	{EdgeAbility{"assassin", "Assassin", "Attack", `Before rolling to attack a target in its rear arc: Spend 1 Edge to increase your damage rating by 1 (in addition to the bonus 1 damage for attacking the target in the rear).`}, "scouring_sands", nil},
	{EdgeAbility{"forward_observer", "Forward Observer", "Indirect Fire", `When spotting: Spend 1 Edge to also attack this Combat Phase without incurring the +1 penalty to the Target Number for you or any ally benefitting from your spotting.`}, "scouring_sands", nil},
	{EdgeAbility{"marksman", "Marksman", "Attack", `After rolling for an attack: Spend 1 Edge to cause one attack roll of 11 that hits to also inflict a critical hit.`}, "scouring_sands", nil},
	{EdgeAbility{"jumping_jack", "Jumping Jack", "Attack", `When attacking a target at Short range, if you used jumping movement this turn: Spend 1 Edge to reduce your Target Number penalty for jumping to +1 (not +2).`}, "scouring_sands", []string{"BM", "CV"}},
	{EdgeAbility{"patient", "Patient", "Attack", `After rolling for an attack, if you used standstill movement this turn: Spend 1 Edge to reroll all of your dice.`}, "scouring_sands", nil},
	{EdgeAbility{"cautious", "Cautious", "Defense", `At the start of the Combat Phase: Spend 1 Edge to change your facing to any direction.`}, "scouring_sands", []string{"BM", "CV"}},
	{EdgeAbility{"protector", "Protector", "Defense", `When a friendly unit within 2" takes damage, if it is a smaller size than you: Spend 1 Edge to prevent 1 damage to that unit.`}, "scouring_sands", nil},
	{EdgeAbility{"coolant_flush", "Coolant Flush", "Heat", `During the End Phase: Spend up to 2 Edge to reduce your heat by the same amount.`}, "scouring_sands", []string{"BM"}},
	{EdgeAbility{"bulwark", "Bulwark", "Melee", `When you take damage from a Physical Attack (including self-inflicted damage from a DFA or Charge): Spend 1 Edge to reduce the damage you receive by 1.`}, "scouring_sands", []string{"BM", "CV"}},
	{EdgeAbility{"melee_specialist", "Melee Specialist", "Melee", `After rolling for a Physical or MEL attack: Spend 1 Edge to reroll.`}, "scouring_sands", nil},
	{EdgeAbility{"nimble", "Nimble", "Movement", `When using ground or sprint movement: Spend 1 Edge to gain +1 TMM, and you may move through enemy units this Movement Phase. If your printed TMM is 3 or more, this ability costs 2 Edge.`}, "scouring_sands", nil},
	{EdgeAbility{"speed_demon", "Speed Demon", "Movement", `When using ground (or sprint) movement: Spend 1 Edge to gain +2" (or +4") movement this turn.`}, "scouring_sands", nil},

	{EdgeAbility{"local_observer", "Local Observer", "Indirect Fire", `When a friendly Artillery attack or Battlefield Support card is used against a target within 12" of you and misses: Spend 1 Edge to reroll the attack. If it still misses, you choose the scatter direction.`}, "snowblind", nil},
	{EdgeAbility{"finisher", "Finisher", "Attack", `After rolling to attack a target with no armor: Spend any amount of Edge. Reroll 1 attack for each Edge spent.`}, "snowblind", nil},
	{EdgeAbility{"lone_wolf", "Lone Wolf", "Attack", `Before rolling to attack, if there are no friendly units within 12": Spend 2 Edge to reduce the Target Number by 1.`}, "snowblind", nil},
	{EdgeAbility{"sniper", "Sniper", "Attack", `Before rolling to attack a target at Long range: Spend 2 Edge to reduce the Target Number by 2.`}, "snowblind", nil},
	{EdgeAbility{"inspiring", "Inspiring", "Defense", `Allies within 6" can use your Edge tokens as their own (even if they are not named pilots).`}, "snowblind", nil},
	{EdgeAbility{"ghost", "Ghost", "Defense", `When you are attacked: Spend 1 Edge to subtract 1 pip from an enemy attack roll. If your current TMM is 4 or more, this ability costs 2 Edge.`}, "snowblind", nil},
	{EdgeAbility{"low_profile", "Low-Profile", "Defense", `At the start of the Combat Phase, if you did not Sprint this turn: Spend 1 Edge. For the rest of the Turn, your miniature counts as if it were 1" tall when determining Line of Sight (for both attacking and being attacked).`}, "snowblind", []string{"BM"}},
	{EdgeAbility{"cool_your_heels", "Cool Your Heels", "Heat", `During the End Phase, if you used Standstill movement this turn: Spend 1 Edge to reduce your Heat by 2.`}, "snowblind", []string{"BM"}},
	{EdgeAbility{"saturation_salvo", "Saturation Salvo", "Indirect Fire", `After rolling to attack using your indirect fire (IF) value: Spend 1 Edge to reroll up to 3 attacks that missed.`}, "snowblind", nil},
	{EdgeAbility{"knifefighter", "Knifefighter", "Defense", `When you are attacked from a range of 6" or less, before dice are rolled: Spend up to 4 Edge to increase the attacker's Target Number by the same amount, to a maximum of 12.`}, "snowblind", nil},
	{EdgeAbility{"eager", "Eager", "Movement", `Before the first Movement Phase of the sortie (only): Spend 2 Edge to make a Ground movement up to your MV or 10", whichever is less. This does not count as your movement for the first turn.`}, "snowblind", nil},
	{EdgeAbility{"high_flyer", "High Flyer", "Movement", `When using Jump movement, if you have no Heat: Spend 1 Edge to gain +4" movement this turn.`}, "snowblind", []string{"BM"}},
}

// For reports whether a pilot of this type may learn the ability (the card's type limit).
func (a AcesEdgeAbility) For(pilotType string) bool {
	return len(a.Only) == 0 || slices.Contains(a.Only, pilotType)
}

var acesAbilityByID = func() map[string]EdgeAbility {
	m := map[string]EdgeAbility{}
	for _, a := range AcesAbilityCatalog {
		m[a.ID] = a.EdgeAbility
	}
	return m
}()

// AcesAbilityByID looks an Aces Edge ability up by its ID.
func AcesAbilityByID(id string) (EdgeAbility, bool) {
	a, ok := acesAbilityByID[id]
	return a, ok
}

// AcesAbilities are the Edge Ability cards a pilot of an Aces campaign may learn: Scouring Sands' pilots its box's twelve; Snowblind's (and a Custom
// force's) those and Snowblind's twelve, its box adding them to the game (a force imported from Scouring Sands keeps what its pilots learned).
func AcesAbilities(campaign string) []AcesEdgeAbility {
	if campaign == "scouring_sands" {
		var out []AcesEdgeAbility
		for _, a := range AcesAbilityCatalog {
			if a.Box == "scouring_sands" {
				out = append(out, a)
			}
		}
		return out
	}
	return AcesAbilityCatalog
}

// ValidAcesAbility reports whether a pilot of this type, in an Aces campaign, may learn an Edge ability.
func ValidAcesAbility(campaign, pilotType, id string) bool {
	for _, a := range AcesAbilities(campaign) {
		if a.ID == id {
			return a.For(pilotType)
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

// AcesAbilitiesJSON is every Aces Edge Ability card (its rule as printed, and the pilot types it is limited to), for the Aces ability cards and pickers
// (each picker offers its campaign's, AcesAbilityIDs, that its pilot's type may learn).
var AcesAbilitiesJSON = func() string {
	var list []acesAbilityEntry
	for _, a := range AcesAbilityCatalog {
		list = append(list, acesAbilityEntry{a.ID, a.Name, a.Category, a.Text, a.Only})
	}
	b, err := json.Marshal(list)
	if err != nil {
		panic(err)
	}
	return string(b)
}()
