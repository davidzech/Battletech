// Package aces holds the rules of BattleTech: Aces force management, the Alpha Strike campaign game played from Catalyst's printable log sheets: which
// campaigns a force can be for, the difficulty levels, what units cost and what a sortie earns. It automates the sheets' arithmetic only; the campaigns'
// sorties themselves (their story, objectives and waypoints) stay in the books.
package aces

import (
	"errors"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/davidzech/Battletech/internal/catalog"
)

// Campaign is one of the Aces campaign boxes a force can play through, with what a new force for it starts with.
type Campaign struct {
	ID               string `json:"id"` // stored with a force; never changes
	Name             string `json:"name"`
	StartingPV       int    `json:"startingPV"`       // the most PV of units a new force may start with, at Skill 4, before the difficulty's PV %
	MinStartingUnits int    `json:"minStartingUnits"` // the fewest units a new force may start with
	StartingWarchest int    `json:"startingWarchest"` // SP
	StartingPilotSP  int    `json:"startingPilotSP"`  // SP each starting named pilot has to allocate
	// A new force starts with MinPilots to MaxStartingPilots named pilots (the player chooses how many).
	MinPilots         int `json:"minPilots"`
	MaxStartingPilots int `json:"maxStartingPilots"`
	// How many players it is for, and the era it is set in (the home page's campaign row).
	MinPlayers int    `json:"minPlayers"`
	MaxPlayers int    `json:"maxPlayers"`
	Era        string `json:"era"`
	Icon       string `json:"icon"`             // its box art, a square file in the site's static/ (the home page's campaign row)
	Banner     string `json:"banner,omitempty"` // a 3:1 crop of its box art's 'Mechs, no text, in static/ (its campaign page's header)
	Color      string `json:"color,omitempty"`  // its theme color (its opponent's colors: Jade Falcon green, Ghost Bear blue), for its chip on a force's page; "" the site's yellow
}

// Campaigns are the Aces campaigns, in the order they came out.
var Campaigns = []Campaign{
	{ID: "scouring_sands", Name: "Scouring Sands", StartingPV: 400, MinStartingUnits: 8, StartingWarchest: 400, StartingPilotSP: 150, MinPilots: 2, MaxStartingPilots: 6, MinPlayers: 1, MaxPlayers: 6, Era: "ilClan", Icon: "aces-scouring-sands.jpg", Banner: "aces-scouring-sands-banner.jpg", Color: "#3fae7a"},
	{ID: "snowblind", Name: "Snowblind", StartingPV: 400, MinStartingUnits: 8, StartingWarchest: 400, StartingPilotSP: 150, MinPilots: 2, MaxStartingPilots: 6, MinPlayers: 1, MaxPlayers: 6, Era: "ilClan", Icon: "aces-snowblind.jpg", Banner: "aces-snowblind-banner.jpg", Color: "#7fb6e6"}, // the same start as Scouring Sands
	// Custom: a force for a campaign the site doesn't code (the players' own, or one not added yet), free-form: its sorties are
	// whatever the players log, at the book's PV they enter.
	{ID: "custom", Name: "Custom", StartingPV: 400, MinStartingUnits: 8, StartingWarchest: 400, StartingPilotSP: 150, MinPilots: 2, MaxStartingPilots: 6, MinPlayers: 1, MaxPlayers: 6},
}

// CampaignByID looks a campaign up.
func CampaignByID(id string) (Campaign, bool) {
	for _, c := range Campaigns {
		if c.ID == id {
			return c, true
		}
	}
	return Campaign{}, false
}

// Difficulty is a difficulty level. The roster sheet has two difficulty modifiers, chosen apart: the Player Force PV % (the share of each PV limit the
// player's force may field) and the SP Earned % (the share of each sortie's income it earns). Each is set to one of these levels.
type Difficulty struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Percent int    `json:"percent"`
}

// Difficulties are the rulebook's Campaign Difficulty Adjustments, easiest first: Rookie fields and earns 20% more, Standard plays the sorties as written,
// and each level after takes 10% more off both (Legendary's "or less" is left to the players).
var Difficulties = []Difficulty{
	{ID: "rookie", Name: "Rookie", Percent: 120},
	{ID: "standard", Name: "Standard", Percent: 100},
	{ID: "veteran", Name: "Veteran", Percent: 90},
	{ID: "elite", Name: "Elite", Percent: 80},
	{ID: "legendary", Name: "Legendary", Percent: 70},
}

// DefaultDifficulty is the level a new force starts at: the sorties as written.
const DefaultDifficulty = "standard"

// DifficultyByID looks a difficulty level up.
func DifficultyByID(id string) (Difficulty, bool) {
	for _, d := range Difficulties {
		if d.ID == id {
			return d, true
		}
	}
	return Difficulty{}, false
}

// Percent is pct percent of n, rounded to the nearest whole number (halves up, below 0 too, as acescomplete.js works it out).
func Percent(n, pct int) int { return int(math.Floor(float64(n*pct+50) / 100)) }

// StartingPVLimit is the most PV of units a new force of the campaign may start with at this Player Force PV level.
func StartingPVLimit(c Campaign, pv Difficulty) int { return Percent(c.StartingPV, pv.Percent) }

// StartingWarchest is a new force's warchest: the campaign's, plus SPPerPV for each PV its units (unitsPV) leave of its starting limit (Snowblind p.25).
func StartingWarchest(c Campaign, pv Difficulty, unitsPV int) int {
	return c.StartingWarchest + max(0, StartingPVLimit(c, pv)-unitsPV)*SPPerPV
}

const (
	// SPPerPV is what a unit costs to buy: its PV (at Skill 4) times 40 SP.
	SPPerPV = 40
	// OmniSizeRate is what reconfiguring an OMNI unit as a variant of no more PV costs, per point of the unit's size (ReconfigureCost).
	OmniSizeRate = 5
	// MVPBonus is the extra SP the sortie's MVP earns.
	MVPBonus = 20
	// MaxPilots is how many living named pilots a force may have: the roster sheet's six lines.
	MaxPilots = 6
	// MaxUnits is a mistake guard on how many units a force may hold.
	MaxUnits = 60
)

// PurchaseCost is what buying a unit of this PV costs.
func PurchaseCost(pv int) int { return pv * SPPerPV }

// SellPerPV is what a unit sells for: half its purchase price, its PV times 20 SP, whatever its condition (rulebook, Purchase Additional Units).
const SellPerPV = SPPerPV / 2

// SellValue is what a unit of this PV sells for.
func SellValue(pv int) int { return pv * SellPerPV }

// ReconfigureCost is what changing an OMNI unit's configuration costs (rulebook, Player Force A): to a variant of equal or lower PV, the unit's size
// times 5 SP; to one of more PV, the difference in PV times 40 SP.
func ReconfigureCost(from, to catalog.Unit) int {
	if to.PV <= from.PV {
		return from.ASSize * OmniSizeRate
	}
	return (to.PV - from.PV) * SPPerPV
}

var (
	omniOnce     sync.Once
	omniVariants map[[2]string][]catalog.Unit // by type and chassis
)

// OmniVariants are the other configurations an OMNI unit can change to: buyable units of its type and chassis that are OMNI too, lowest PV first. None
// for a unit that isn't OMNI.
func OmniVariants(u catalog.Unit) []catalog.Unit {
	if u.Omni == 0 {
		return nil
	}
	omniOnce.Do(func() {
		omniVariants = map[[2]string][]catalog.Unit{}
		for _, v := range catalog.All() {
			if v.Omni != 0 && Buyable(v) {
				k := [2]string{v.Type, v.Chassis}
				omniVariants[k] = append(omniVariants[k], v)
			}
		}
		for _, list := range omniVariants {
			sort.Slice(list, func(i, j int) bool {
				if list[i].PV != list[j].PV {
					return list[i].PV < list[j].PV
				}
				return list[i].Name < list[j].Name
			})
		}
	})
	var out []catalog.Unit
	for _, v := range omniVariants[[2]string{u.Type, u.Chassis}] {
		if v.Name != u.Name {
			out = append(out, v)
		}
	}
	return out
}

// Buyable reports whether a unit can be part of an Aces force: a ground unit with an Alpha Strike card.
func Buyable(u catalog.Unit) bool { return u.Ground() && u.PV > 0 && u.ASSize > 0 }

// IsMech reports whether a unit counts as a 'Mech on the sortie log, where every other unit counts at half its size.
func IsMech(u catalog.Unit) bool { return u.ASType == "BM" || u.ASType == "IM" }

// HalfSize is a unit's size on the sortie log's Repairs lines, in half points so the halving is exact: a 'Mech's Alpha Strike size counts in full (size 3
// is 6 half points), anything else's at half (size 1 is 1 half point).
func HalfSize(u catalog.Unit) int {
	if IsMech(u) {
		return 2 * u.ASSize
	}
	return u.ASSize
}

// NeedsRearm reports whether a unit that fought pays for rearming: every unit without the ENE special.
func NeedsRearm(u catalog.Unit) bool { return !u.ENE }

// Damage is how badly a unit came out of a sortie, the sortie log's four Repairs lines (worst first) and none.
type Damage string

const (
	DamageNone      Damage = ""
	DamageArmor     Damage = "armor"     // only armor damage
	DamageStructure Damage = "structure" // any structure damage or critical hits
	DamageCrippled  Damage = "crippled"
	DamageDestroyed Damage = "destroyed"
)

// DamageFromBattle is the damage level a battle left a unit at: destroyed when MekBay says so or its structure is gone; crippled with no armor left and half
// its structure or less (Alpha Strike's crippling damage); structure for any structure lost or critical hit; armor for armor alone.
func DamageFromBattle(u catalog.Unit, armorLost, structureLost, crits int, destroyed bool) Damage {
	left := u.ASStruct - structureLost
	switch {
	case destroyed || (u.ASStruct > 0 && left <= 0):
		return DamageDestroyed
	case u.ASStruct > 0 && armorLost >= u.ASArmor && 2*left <= u.ASStruct:
		return DamageCrippled
	case structureLost > 0 || crits > 0:
		return DamageStructure
	case armorLost > 0:
		return DamageArmor
	}
	return DamageNone
}

// ParseDamage checks a damage level.
func ParseDamage(s string) (Damage, error) {
	switch d := Damage(s); d {
	case DamageNone, DamageArmor, DamageStructure, DamageCrippled, DamageDestroyed:
		return d, nil
	}
	return "", errors.New("unknown damage level")
}

// RepairRate is the SP per size point the Repairs line charges for a damage level.
func RepairRate(d Damage) int {
	switch d {
	case DamageArmor:
		return 20
	case DamageStructure:
		return 40
	case DamageCrippled:
		return 60
	case DamageDestroyed:
		return 100
	}
	return 0
}

const (
	RearmRate    = 20  // SP per unit without ENE
	WoundedRate  = 100 // SP per wounded (or killed) crew
	NewPilotRate = 150 // SP per new or replacement named pilot
)

// SortieLog is one sortie's sortie log sheet: its income, its expenses and the counts they come from.
type SortieLog struct {
	Primary   int `json:"primary"`   // SP for the primary objective
	Other     int `json:"other"`     // SP for the other objectives
	SPPercent int `json:"spPercent"` // the difficulty's SP Earned %

	Recon     int `json:"recon"`     // SP spent on reconnaissance before the sortie
	Waypoints int `json:"waypoints"` // SP the waypoints read during the sortie cost
	Rearm     int `json:"rearm"`     // units without ENE
	Wounded   int `json:"wounded"`   // wounded or killed crew
	NewPilots int `json:"newPilots"` // new or replacement named pilots
	// The Repairs lines: total size per damage level, in half points (HalfSize), so a vehicle's half size stays exact.
	Destroyed int `json:"destroyed"`
	Crippled  int `json:"crippled"`
	Structure int `json:"structure"`
	Armor     int `json:"armor"`
}

// Income is the objectives' SP times the difficulty's SP Earned %.
func (l SortieLog) Income() int { return Percent(l.Primary+l.Other, l.SPPercent) }

// Repairs is what the Repairs lines charge in all.
func (l SortieLog) Repairs() int {
	half := l.Destroyed*RepairRate(DamageDestroyed) + l.Crippled*RepairRate(DamageCrippled) + l.Structure*RepairRate(DamageStructure) + l.Armor*RepairRate(DamageArmor)
	return half / 2 // every rate is even, so this is exact
}

// Expenses is every expense line in all.
func (l SortieLog) Expenses() int {
	return l.Recon + l.Waypoints + l.Rearm*RearmRate + l.Wounded*WoundedRate + l.NewPilots*NewPilotRate + l.Repairs()
}

// Earnings is income minus expenses, what the campaign log records (it may be negative).
func (l SortieLog) Earnings() int { return l.Income() - l.Expenses() }

// Valid reports whether every number is in range. Only Other may be below 0: a secondary can cost SP (Snowblind 08's civilian casualties).
func (l SortieLog) Valid() error {
	for _, n := range []int{l.Primary, max(l.Other, -l.Other), l.Recon, l.Waypoints, l.Rearm, l.Wounded, l.NewPilots, l.Destroyed, l.Crippled, l.Structure, l.Armor} {
		if n < 0 || n > 1_000_000 {
			return errors.New("Every amount on the sortie log must be a whole number from 0 up.")
		}
	}
	if l.SPPercent < 1 || l.SPPercent > 200 {
		return errors.New("The SP Earned % must be from 1 to 200.")
	}
	return nil
}

// ParseForceName validates a force's name: 1 to 40 characters.
func ParseForceName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return "", errors.New("Give your force a name of 1 to 40 characters.")
	}
	return name, nil
}

// ParseSortieName validates a sortie's name (the book's, e.g. "Meeting the Locals"): 1 to 60 characters.
func ParseSortieName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return "", errors.New("Give the sortie its name, 1 to 60 characters.")
	}
	return name, nil
}

// PilotShares is what each Named Pilot earns from a sortie (rulebook p.35, Improving Named Pilots): a pilot who took part earns the sortie's maximum (cap,
// from its outcome), one who sat out half of it, one killed nothing. The shares come out of the sortie's earnings: when the earnings can't pay every pilot
// their maximum, they are divided evenly (a pilot who sat out counting half), and when the earnings are nothing or less, or the warchest balance after them
// is (balance), nobody earns SP. The MVP's bonus comes on top, from nowhere (MVPBonus).
func PilotShares(earnings, balance, capSP, took, satOut int) (full, half int) {
	if earnings <= 0 || balance <= 0 || capSP <= 0 || took+satOut == 0 {
		return 0, 0
	}
	if capSP*took+capSP/2*satOut <= earnings {
		return capSP, capSP / 2
	}
	s := 2 * earnings / (2*took + satOut)
	return s, s / 2
}

// SalvageTarget is the 2D6 roll a destroyed unit needs to pass its Salvage Check (rulebook p.33, Check for Casualties): BattleMech 4+, combat vehicle 6+,
// battle armor 8+, conventional infantry 10+. A unit that fails is truly destroyed. Other types are checked as the nearest of those (an IndustrialMech as a
// 'Mech, a support vehicle as a vehicle).
func SalvageTarget(asType string) int {
	switch asType {
	case "CV", "SV":
		return 6
	case "BA":
		return 8
	case "CI":
		return 10
	}
	return 4
}

// CrewResult is what a destroyed unit's crew roll (2D6) gives: 2-3 killed, 4-6 wounded, 7+ unscathed (rulebook p.33).
func CrewResult(roll int) string {
	switch {
	case roll <= 3:
		return CrewKilled
	case roll <= 6:
		return CrewWounded
	}
	return CrewFine
}

// A destroyed unit's crew after the sortie.
const (
	CrewFine    = "fine"
	CrewWounded = "wounded"
	CrewKilled  = "killed"
)

// Why a unit was removed from its battle in MekBay. MekBay records no pip for the critical hits that destroy a unit outright (a 'Mech's Unit Destroyed, a
// vehicle's Crew Killed on the Aces table, an Ammo hit without CASE): its card just says to remove the unit, so the players remove it from the force, and
// completing the sortie asks which happened (rulebook p.33).
const (
	RemovedCrewCrit = "crew-crit" // Unit Destroyed ('Mech) or Crew Killed (vehicle): the crew is killed; the Salvage Check as usual
	RemovedAmmo     = "ammo"      // an Ammo hit without CASE: truly destroyed (no Salvage Check); the crew rolls as usual
	RemovedCrash    = "crash"     // a VTOL crashed: truly destroyed; the crew rolls as usual
	RemovedOther    = "other"     // destroyed some other way: the Salvage Check and the crew roll as usual
)

// RemovalReason is one way a unit can have been removed, offered for it.
type RemovalReason struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// RemovalReasons are the ways a unit of this Alpha Strike type (and movement) can have been removed: a 'Mech's Unit Destroyed or a vehicle's Crew Killed
// critical hit, an Ammo hit without CASE, a VTOL's crash, or another destruction. Battle armor and infantry take no critical hits in Alpha Strike.
func RemovalReasons(u catalog.Unit) []RemovalReason {
	var out []RemovalReason
	switch u.ASType {
	case "BM", "IM", "PM":
		out = append(out, RemovalReason{RemovedCrewCrit, "Unit Destroyed"}, RemovalReason{RemovedAmmo, "Ammo hit w/o CASE"})
	case "CV", "SV":
		out = append(out, RemovalReason{RemovedCrewCrit, "Crew Killed"}, RemovalReason{RemovedAmmo, "Ammo hit w/o CASE"})
		if strings.Contains(u.ASMove, "v") {
			out = append(out, RemovalReason{RemovedCrash, "Crashed"})
		}
	}
	return append(out, RemovalReason{RemovedOther, "Other"})
}

// The critical hits MekBay's Alpha Strike crit-roll dialog rolls but can't mark (no pip on the card), as the players report them from it (the proxy's injected
// APPLY button): the site's own names, not MekBay's text.
const (
	CritUnitDestroyed = "unit-destroyed" // a 'Mech's Unit Destroyed: the "head shot" (the crew killed, the unit salvageable)
	CritCrewKilled    = "crew-killed"    // a vehicle's Crew Killed
	CritCrewStunned   = "crew-stunned"   // a vehicle's Crew Stunned: the unit stays in play, its crew is wounded
	CritAmmo          = "ammo"           // an Ammo hit without CASE (MekBay offers nothing with CASE, and no effect with CASE II or ENE)
	CritFuel          = "fuel"           // a VTOL's Fuel Hit: it crashes
)

// CritKinds are the reported critical hits, in the order a unit's are told apart (Crit).
var CritKinds = []string{CritUnitDestroyed, CritCrewKilled, CritCrewStunned, CritAmmo, CritFuel}

// CritFits says whether a unit can take a reported critical hit: Unit Destroyed a 'Mech, Crew Killed and Crew Stunned a vehicle, an Ammo hit either, a Fuel
// Hit a VTOL. Battle armor and infantry take no critical hits.
func CritFits(u catalog.Unit, kind string) bool {
	mech, vehicle := false, false
	switch u.ASType {
	case "BM", "IM", "PM":
		mech = true
	case "CV", "SV":
		vehicle = true
	}
	switch kind {
	case CritUnitDestroyed:
		return mech
	case CritCrewKilled, CritCrewStunned:
		return vehicle
	case CritAmmo:
		return mech || vehicle
	case CritFuel:
		return vehicle && strings.Contains(u.ASMove, "v")
	}
	return false
}

// CritRemoval is the removal reason a reported critical hit means (RemovalReasons: it destroys the unit), or "" for one that leaves it in play (Crew
// Stunned).
func CritRemoval(kind string) string {
	switch kind {
	case CritUnitDestroyed, CritCrewKilled:
		return RemovedCrewCrit
	case CritAmmo:
		return RemovedAmmo
	case CritFuel:
		return RemovedCrash
	}
	return ""
}

// CritLabel names a reported critical hit as MekBay's dialog does.
func CritLabel(kind string) string {
	switch kind {
	case CritUnitDestroyed:
		return "Unit Destroyed"
	case CritCrewKilled:
		return "Crew Killed"
	case CritCrewStunned:
		return "Crew Stunned"
	case CritAmmo:
		return "Ammo Hit"
	case CritFuel:
		return "Fuel Hit"
	}
	return kind
}
