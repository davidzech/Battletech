package hotspots

import "strconv"

// A track's money (Hot Spots: Draconis Reach pp. 26, 29-33): the track's limits by its Scale, combat pay by how it went, the named pilots' share of it, salvage
// and the contract's support. The site plays tracks in Total Warfare, never with Battlefield Support Points: the BSP the book grants a side become BV at 20 BV
// a point (BSPBV), added to its limit.

// Track limits per Scale (p. 36): 3,000 BV and 3 units, plus the free 32 BSP as BV.
const (
	TrackBVPerScale    = 3000
	TrackUnitsPerScale = 3
	TrackBSPPerScale   = 32
	BSPBV              = 20 // BV a Battlefield Support Point is worth (the house rule's conversion)
	MaxTrackPilots     = 4  // named pilots per track (p. 30)
)

// MechCommanderBVPerScale is a track's BV a Scale under 'Mech Commander (p. 38): more BV in place of the free 32 BSP a Scale; a command's start gets the
// 500 BV a Scale more too.
const MechCommanderBVPerScale = 3500

// MechCommanderStartExtra is the BV a 'Mech Commander start has over the book's (3,000 a Scale with BSP): 500 a Scale.
func MechCommanderStartExtra(scale int) int {
	return (MechCommanderBVPerScale - TrackBVPerScale) * scale
}

// TrackBV is a track's BV limit at a Scale: under 'Mech Commander 3,500 BV a Scale; with Battlefield Support 3,000 BV a Scale and the free 32 BSP a Scale
// as 640 BV (the house rule's conversion).
func TrackBV(scale int, mechCommander bool) int {
	if mechCommander {
		return MechCommanderBVPerScale * scale
	}
	return (TrackBVPerScale + TrackBSPPerScale*BSPBV) * scale
}

// TrackUnits is a track's unit limit at a Scale.
func TrackUnits(scale int) int { return TrackUnitsPerScale * scale }

// ContractBV is a contract's BV limit at its Scale (pp. 18, 36): 1.5 times the track BV, 5,250 BV a Scale under 'Mech Commander and 4,500 with Battlefield
// Support (the BV the free BSP become is a track's alone). It limits the units a command takes to a contract as it signs, never the ones it gains during it.
func ContractBV(scale int, mechCommander bool) int {
	if mechCommander {
		return MechCommanderBVPerScale * scale * 3 / 2
	}
	return TrackBVPerScale * scale * 3 / 2
}

// ContractUnits is a contract's unit limit at its Scale: the same 3 a Scale as a track's.
func ContractUnits(scale int) int { return TrackUnits(scale) }

// How a track went for the command (p. 26), best last: combat pay is the one highest that applies.
const (
	TrackNothing      = "nothing"      // no objective completed and none of its own units crippled or destroyed: no pay
	TrackUnsuccessful = "unsuccessful" // fought and failed: half pay
	TrackSuccessful   = "successful"   // at least one objective and more VP than the other side
	TrackAll          = "all"          // every objective (with one objective: it, and the other side none)
)

// TrackResults are the results in order, worst first.
var TrackResults = []string{TrackNothing, TrackUnsuccessful, TrackSuccessful, TrackAll}

// Succeeded says a result is a success (salvage goes to the command).
func Succeeded(result string) bool { return result == TrackSuccessful || result == TrackAll }

// CombatPay is a track's pay at its Scale: 750 SP per Scale for every objective, 500 for a success, 250 for a failure, nothing for a track with nothing done
// or lost. Cadre Duty quarters it (rounded up, random-contracts p. 35's rule; quarter true).
func CombatPay(result string, scale int, quarter bool) int {
	per := map[string]int{TrackUnsuccessful: 250, TrackSuccessful: 500, TrackAll: 750}[result]
	pay := per * scale
	if quarter {
		pay = (pay + 3) / 4
	}
	return pay
}

// Pilot pay (p. 31): up to 200 SP per Scale of the combat pay goes to the named pilots who took part, the dead too, evenly, at most 100 SP each; the rest stays
// in the warchest.
const (
	PilotPayPerScale = 200
	PilotPayMax      = 100
)

// PilotShare is each of n pilots' share of a track's combat pay at its Scale: the pool (the pay, at most 200 per Scale) split evenly, rounded down, at most 100.
func PilotShare(pay, scale, n int) int {
	if n <= 0 {
		return 0
	}
	return min(min(pay, PilotPayPerScale*scale)/n, PilotPayMax)
}

// SupportRights (p. 27): a contract's Support term covers repair, heal and rearm costs during it, Straight/X% that share and any Battle/X% all of them; Battle/X% also
// pays X% of the base purchase cost of each unit truly destroyed.
type SupportRights struct {
	Covered    int // percent of repair, heal and rearm costs the employer pays
	BattleLoss int // percent of a truly destroyed unit's BV paid back (Battle terms only)
}

// SupportOf reads a contract's Support step.
func SupportOf(step int) SupportRights {
	t, _ := TermByKey(Support)
	s, ok := t.At(step)
	switch {
	case !ok || s.Label == "None":
		return SupportRights{}
	case step >= 9: // Battle/X%
		return SupportRights{Covered: 100, BattleLoss: s.Percent}
	}
	return SupportRights{Covered: s.Percent}
}

// Covers is the share of a cost the support pays, rounded down (the command pays the rest, rounded up).
func (s SupportRights) Covers(cost int) int { return cost * s.Covered / 100 }

// Loss is what the support pays back for a unit of this BV truly destroyed.
func (s SupportRights) Loss(bv int) int { return bv * s.BattleLoss / 100 }

// SalvageRights (pp. 27, 31-32): the salvage claimed is valued at its selling price (BV/2); the command is paid its salvage percentage of that and may buy any of
// it at its selling price. Exchange pays a quarter, buys nothing, and that SP must go on repairs that month.
type SalvageRights struct {
	Percent  int  // share of the value paid
	Exchange bool // Exchange rights
	None     bool // no salvage rights
}

// SalvageOf reads a contract's Salvage step.
func SalvageOf(step int) SalvageRights {
	t, _ := TermByKey(Salvage)
	s, ok := t.At(step)
	switch {
	case !ok || s.Label == "None":
		return SalvageRights{None: true}
	case s.Label == "Exchange":
		return SalvageRights{Percent: 25, Exchange: true}
	}
	return SalvageRights{Percent: s.Percent}
}

// SalvageValue is a unit's salvage (selling) price: half its BV, rounded down.
func SalvageValue(bv int) int { return bv / 2 }

// Pay is what the command is paid for salvage of this total value.
func (s SalvageRights) Pay(value int) int {
	if s.None {
		return 0
	}
	return value * s.Percent / 100
}

// CanBuy says the command may buy the salvage (not under Exchange or no rights).
func (s SalvageRights) CanBuy() bool { return !s.None && !s.Exchange }

// Complications is the roll each player makes on a contract's Command Complications table before a track, by its Command rights: Dice ("1D6", "2D6") and the
// modifier to add. A hot spot's table and modifiers are its own (content.HotSpot.Complications); a random contract's are the random contract rules'
// Independent 1D6, Liaison 1D6+2, House 2D6+1, Integrated 2D6+3).
type Complications struct {
	Dice     string `json:"dice"`
	Modifier int    `json:"modifier"`
}

// String is the roll as the page shows it: "1D6", "1D6+2".
func (c Complications) String() string {
	if c.Modifier == 0 {
		return c.Dice
	}
	if c.Modifier < 0 {
		return c.Dice + strconv.Itoa(c.Modifier)
	}
	return c.Dice + "+" + strconv.Itoa(c.Modifier)
}

// RandomComplications is a random contract's complications roll by its Command rights (the step's label).
func RandomComplications(command string) Complications {
	switch command {
	case "Liaison":
		return Complications{"1D6", 2}
	case "House":
		return Complications{"2D6", 1}
	case "Integrated":
		return Complications{"2D6", 3}
	}
	return Complications{"1D6", 0}
}
