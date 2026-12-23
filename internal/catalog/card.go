package catalog

import (
	"strings"
)

// UnitCard is what a unit's hover card shows (static/unitcard.js), on a scenario's unit links and on the overview's unit icons (hangarUnitView.Card).
type UnitCard struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`  // the Clan name when the design has one
	Model  string  `json:"model"` // e.g. "Prime"
	Icon   string  `json:"icon"`
	Class  string  `json:"class"`
	Role   string  `json:"role"`
	Tons   float64 `json:"tons"`
	Tech   string  `json:"tech"`
	BV     int     `json:"bv"` // base BV
	Engine string  `json:"engine,omitempty"`
	Omni   bool    `json:"omni,omitempty"`
	// The mech's construction, the card's second column: armor and internal structure points and their types, heat generated and dissipated, and
	// Walk/Run/Jump movement points.
	Armor         int           `json:"armor,omitempty"`
	ArmorType     string        `json:"armorType,omitempty"`
	Structure     int           `json:"structure,omitempty"`
	StructureType string        `json:"structureType,omitempty"`
	Heat          int           `json:"heat,omitempty"`
	Dissipation   int           `json:"dissipation,omitempty"`
	Walk          int           `json:"walk,omitempty"`
	Run           int           `json:"run,omitempty"`
	Jump          int           `json:"jump"`
	Firepower     int           `json:"firepower,omitempty"` // every weapon fired at once
	MaxRange      int           `json:"maxRange,omitempty"`  // the longest weapon range, in hexes
	Range         int           `json:"range,omitempty"`     // the range weighted by each weapon's damage
	Weapons       *WeaponCounts `json:"weapons,omitempty"`   // how many ballistic, energy and missile weapons it mounts (mechs and combat vehicles)
	Vehicle       bool          `json:"vehicle,omitempty"`   // a combat vehicle: it cruises and flanks
	Gunnery       int           `json:"gunnery,omitempty"`   // from "(3/4)" after the link; 0 when none was written
	Piloting      int           `json:"piloting,omitempty"`
	SkillBV       int           `json:"skillBV,omitempty"` // the BV at those skills
}

// WeaponCounts is how many weapons of each type a mech or combat vehicle mounts, for the card's weapon type bar.
type WeaponCounts struct {
	Ballistic int `json:"ballistic"`
	Energy    int `json:"energy"`
	Missile   int `json:"missile"`
}

// CardFor is the card of a catalog unit, without any pilot's skills.
func CardFor(u Unit) *UnitCard {
	name, model := Names(u)
	card := &UnitCard{ID: u.Name, Name: name, Model: model, Icon: IconURL(u), Class: u.Class, Role: u.Role, Tons: u.Tons, Tech: u.TechBase,
		BV: u.BV, Engine: u.Engine, Omni: u.Omni == 1,
		Armor: u.Armor, ArmorType: strings.TrimSuffix(u.ArmorType, " Armor"), Structure: u.Internal, StructureType: u.StructureType,
		Heat: u.Heat, Dissipation: u.Dissipation, Walk: u.Walk, Run: u.Run, Jump: u.Jump,
		Firepower: u.Firepower, MaxRange: u.MaxRange, Range: u.Range}
	card.Vehicle = u.CombatVehicle()
	if u.Type == "Mek" || card.Vehicle {
		card.Weapons = &WeaponCounts{u.Ballistic, u.Energy, u.Missile}
	}
	return card
}

// ASCard is a ground unit's Alpha Strike card, as an Aces page's hover card shows it (unitcard.js buildAS): what the printed card says, but its Critical Hits
// box (the same on every card).
type ASCard struct {
	Name     string   `json:"name"`
	Model    string   `json:"model"`
	Icon     string   `json:"icon"`
	PV       int      `json:"pv"`
	Type     string   `json:"tp"`
	Size     int      `json:"sz"`
	TMM      int      `json:"tmm"`
	Move     string   `json:"mv"`
	Role     string   `json:"role"`
	Damage   []string `json:"dmg"`   // short, medium, long, extreme
	UsesE    bool     `json:"usesE"` // the extreme range counts (aerospace-capable cards print it)
	OV       int      `json:"ov"`
	Armor    int      `json:"armor"`
	Struct   int      `json:"structure"`
	Specials []string `json:"specials"`
}

// ASCardFor is a unit's Alpha Strike card; nil for a unit with none (not a ground unit).
func ASCardFor(u Unit) *ASCard {
	if u.ASType == "" || len(u.ASDamage) != 4 {
		return nil
	}
	name, model := Names(u)
	return &ASCard{Name: name, Model: model, Icon: IconURL(u), PV: u.PV, Type: u.ASType, Size: u.ASSize, TMM: u.ASTMM, Move: u.ASMove, Role: RoleLabel(u),
		Damage: u.ASDamage, UsesE: u.ASUsesE, OV: u.ASOV, Armor: u.ASArmor, Struct: u.ASStruct, Specials: u.ASSpecials}
}
