package aces

import (
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
)

// Sortie logs from a real Scouring Sands playthrough, filled in by hand, come out the same.
func TestSortieLogMatchesThePaperSheets(t *testing.T) {
	for name, tc := range map[string]struct {
		log                        SortieLog
		income, expenses, earnings int
	}{
		"Sortie 1": {SortieLog{Primary: 900, Other: 450, SPPercent: 100, Rearm: 3, Armor: 2 * 10}, 1350, 260, 1090},
		"Sortie 11": {SortieLog{Primary: 1800, Other: 900, SPPercent: 100, Recon: 320, Rearm: 8, Destroyed: 2 * 1, Structure: 2 * 7, Armor: 2 * 10},
			2700, 1060, 1640},
		"Sortie 14": {SortieLog{Primary: 1400, Other: 600, SPPercent: 100, Recon: 120, Rearm: 5, Crippled: 2 * 2, Armor: 2 * 12}, 2000, 580, 1420},
	} {
		if got := tc.log.Income(); got != tc.income {
			t.Errorf("%s income: %d, want %d", name, got, tc.income)
		}
		if got := tc.log.Expenses(); got != tc.expenses {
			t.Errorf("%s expenses: %d, want %d", name, got, tc.expenses)
		}
		if got := tc.log.Earnings(); got != tc.earnings {
			t.Errorf("%s earnings: %d, want %d", name, got, tc.earnings)
		}
	}
}

func TestSortieLogLines(t *testing.T) {
	// A Veteran force earns 90%; a size 1 vehicle crippled costs half of 60; personnel lines.
	l := SortieLog{Primary: 1000, Other: 350, SPPercent: 90, Crippled: 1, Wounded: 2, NewPilots: 1, Waypoints: 40}
	if l.Income() != 1215 {
		t.Errorf("income: %d", l.Income())
	}
	if l.Repairs() != 30 || l.Expenses() != 30+200+150+40 {
		t.Errorf("repairs %d, expenses %d", l.Repairs(), l.Expenses())
	}
	if l.Earnings() != 1215-420 {
		t.Errorf("earnings: %d", l.Earnings())
	}
	// Earnings may go below zero.
	if (SortieLog{SPPercent: 100, Recon: 50}).Earnings() != -50 {
		t.Error("a sortie can cost more than it earns")
	}
	if (SortieLog{SPPercent: 100, Rearm: -1}).Valid() == nil || (SortieLog{SPPercent: 0}).Valid() == nil || (SortieLog{SPPercent: 100}).Valid() != nil {
		t.Error("validation")
	}
}

func TestUnitsOnTheSortieLog(t *testing.T) {
	unit := func(name string) catalog.Unit {
		u, ok := catalog.ByName(name)
		if !ok {
			t.Fatalf("%s is not in the catalog", name)
		}
		return u
	}
	wolf, savior, vtol, elementals := unit("BMMadCat_Prime"), unit("SVSaviorRepairVehicle"), unit("CVAeronStrikeVTOL"), unit("BAElementalBattleArmor_APGaussSqd5")
	// A 'Mech counts its whole size, anything else half (a VTOL is a combat vehicle).
	if HalfSize(wolf) != 2*wolf.ASSize || HalfSize(savior) != savior.ASSize || HalfSize(vtol) != vtol.ASSize || HalfSize(elementals) != elementals.ASSize {
		t.Errorf("half sizes: %d %d %d %d", HalfSize(wolf), HalfSize(savior), HalfSize(vtol), HalfSize(elementals))
	}
	if !IsMech(wolf) || IsMech(vtol) || vtol.ASType != "CV" {
		t.Error("only 'Meks count in full; a VTOL is a combat vehicle")
	}
	// The Savior has ENE (no ammunition), the Timber Wolf doesn't.
	if NeedsRearm(savior) || !NeedsRearm(wolf) {
		t.Error("rearming follows the ENE special")
	}
	if PurchaseCost(wolf.PV) != 40*wolf.PV {
		t.Error("a unit costs its PV times 40")
	}
	// Reconfiguring: to a variant of no more PV, size x5; to one of more, the PV difference x40.
	prime, a := unit("BMMadCat_Prime"), unit("BMMadCat_A")
	cheap, dear := prime, a
	if a.PV < prime.PV {
		cheap, dear = a, prime
	}
	if ReconfigureCost(dear, cheap) != dear.ASSize*5 || ReconfigureCost(cheap, dear) != (dear.PV-cheap.PV)*40 || ReconfigureCost(prime, prime) != prime.ASSize*5 {
		t.Errorf("reconfigure costs: %d, %d", ReconfigureCost(dear, cheap), ReconfigureCost(cheap, dear))
	}
	vs := OmniVariants(prime)
	if len(vs) < 5 || OmniVariants(savior) != nil {
		t.Fatalf("Timber Wolf variants: %d", len(vs))
	}
	for _, v := range vs {
		if v.Chassis != prime.Chassis || v.Name == prime.Name || v.Omni == 0 {
			t.Errorf("not a Timber Wolf configuration: %s", v.Name)
		}
	}
	for _, u := range []catalog.Unit{wolf, savior, vtol, elementals} {
		if !Buyable(u) {
			t.Errorf("%s should be buyable", u.Name)
		}
	}
	if fighter := unit("AFShilone_SL17"); Buyable(fighter) {
		t.Error("an aerospace fighter is not part of an Aces force")
	}
}

func TestCampaignsAndDifficulties(t *testing.T) {
	ss, ok := CampaignByID("scouring_sands")
	if !ok || ss.StartingPV != 400 || ss.StartingWarchest != 400 || ss.MinPilots != 2 || ss.MaxStartingPilots != 6 || ss.MinStartingUnits != 8 {
		t.Fatalf("Scouring Sands: %+v", ss)
	}
	if _, ok := CampaignByID("snowblind"); !ok {
		t.Error("Snowblind")
	}
	if _, ok := CampaignByID("nope"); ok {
		t.Error("unknown campaign")
	}
	for id, limit := range map[string]int{"rookie": 480, "standard": 400, "veteran": 360, "elite": 320, "legendary": 280} {
		d, ok := DifficultyByID(id)
		if !ok || StartingPVLimit(ss, d) != limit || d.Percent*4 != limit {
			t.Errorf("%s: %+v, limit %d", id, d, StartingPVLimit(ss, d))
		}
	}
	if _, err := ParseDamage("blown"); err == nil {
		t.Error("unknown damage")
	}
	if n, err := ParseForceName("  Wolf   Pack "); err != nil || n != "Wolf Pack" {
		t.Errorf("force name: %q %v", n, err)
	}
	if _, err := ParseSortieName(""); err == nil {
		t.Error("empty sortie name")
	}
}

// A unit's damage level from what a battle did to it: Alpha Strike's crippling damage is no armor left and half the structure or less.
func TestDamageFromBattle(t *testing.T) {
	u := catalog.Unit{ASArmor: 6, ASStruct: 4}
	for _, c := range []struct {
		armor, structure, crits int
		destroyed               bool
		want                    Damage
	}{
		{0, 0, 0, false, DamageNone}, {2, 0, 0, false, DamageArmor}, {0, 0, 1, false, DamageStructure}, {6, 1, 0, false, DamageStructure},
		{6, 2, 0, false, DamageCrippled}, {5, 3, 0, false, DamageStructure}, {6, 4, 0, false, DamageDestroyed}, {0, 0, 0, true, DamageDestroyed},
	} {
		if got := DamageFromBattle(u, c.armor, c.structure, c.crits, c.destroyed); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

// The rulebook's examples: 860 SP earned, a cap of 80, three pilots who took part and one who sat out: 80 each and 40 (280 in all). Earnings short of that
// are divided evenly; none, or a warchest at nothing, pay nothing.
func TestPilotShares(t *testing.T) {
	for _, c := range []struct{ earnings, balance, capSP, took, satOut, full, half int }{
		{860, 1260, 80, 3, 1, 80, 40},
		{410, 810, 70, 3, 1, 70, 35},
		{140, 540, 80, 3, 1, 40, 20},
		{0, 400, 80, 3, 1, 0, 0},
		{300, 0, 80, 3, 1, 0, 0},
		{300, 700, 0, 3, 1, 0, 0},
	} {
		if full, half := PilotShares(c.earnings, c.balance, c.capSP, c.took, c.satOut); full != c.full || half != c.half {
			t.Errorf("%+v: %d and %d", c, full, half)
		}
	}
	if SalvageTarget("BM") != 4 || SalvageTarget("CV") != 6 || SalvageTarget("BA") != 8 || SalvageTarget("CI") != 10 {
		t.Error("salvage targets")
	}
	if CrewResult(3) != CrewKilled || CrewResult(4) != CrewWounded || CrewResult(6) != CrewWounded || CrewResult(7) != CrewFine {
		t.Error("crew results")
	}
}

// A unit removed from its battle in MekBay: the reasons its type can have. A 'Mech's Unit Destroyed or a vehicle's Crew Killed, an Ammo hit, a VTOL's crash;
// battle armor takes no critical hits, so only another destruction.
func TestRemovalReasons(t *testing.T) {
	values := func(u catalog.Unit) string {
		var out []string
		for _, r := range RemovalReasons(u) {
			out = append(out, r.Value)
		}
		return strings.Join(out, ",")
	}
	for _, c := range []struct {
		u    catalog.Unit
		want string
	}{
		{catalog.Unit{ASType: "BM", ASMove: "10\""}, "crew-crit,ammo,other"},
		{catalog.Unit{ASType: "CV", ASMove: "10\"h"}, "crew-crit,ammo,other"},
		{catalog.Unit{ASType: "CV", ASMove: "20\"v"}, "crew-crit,ammo,crash,other"},
		{catalog.Unit{ASType: "BA", ASMove: "6\"j"}, "other"},
	} {
		if got := values(c.u); got != c.want {
			t.Errorf("%+v: %s, want %s", c.u, got, c.want)
		}
	}
}

// A total below 0 rounds as the page rounds it, and only the other objectives may be below 0.
func TestNegativeIncome(t *testing.T) {
	if got := Percent(-300, 90); got != -270 {
		t.Errorf("90%% of -300: %d", got)
	}
	if err := (SortieLog{Primary: 1200, Other: -600, SPPercent: 100}).Valid(); err != nil {
		t.Errorf("a secondary that cost SP: %v", err)
	}
	if (SortieLog{Primary: -1, SPPercent: 100}).Valid() == nil {
		t.Error("a primary below 0 is accepted")
	}
}

// Every share-out a sortie of the books can come to: never more than the earnings, never more than the sortie's maximum, half for a pilot who sat out, and
// the maximum whenever the earnings can pay it. (The books' caps, 0 to 12 pilots of each kind, every earning up to 2,000 SP.)
func TestPilotSharesExhaustive(t *testing.T) {
	caps := map[int]bool{}
	for _, id := range BookIDs() {
		b, _ := BookFor(id)
		for _, so := range b.Sorties {
			caps[so.PilotSPCap] = true
		}
	}
	for capSP := range caps {
		for took := 0; took <= 12; took++ {
			for sat := 0; sat <= 12; sat++ {
				for e := -2; e <= 2000; e++ {
					full, half := PilotShares(e, 1, capSP, took, sat)
					all := capSP*took + capSP/2*sat
					if paid := full*took + half*sat; paid > max(e, 0) || full > capSP && took > 0 || half != full/2 || took+sat > 0 && e > 0 && e >= all && full != capSP || e > all && paid > all {
						t.Fatalf("%d SP over %d who took part and %d who sat out, at most %d: %d and %d", e, took, sat, capSP, full, half)
					}
				}
			}
		}
	}
}
