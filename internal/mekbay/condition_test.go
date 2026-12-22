package mekbay

import (
	"testing"
)

func TestConditionPrecedenceAndCrippleRules(t *testing.T) {
	loc := func(m map[string]LocationLoss) HangarUnit { return HangarUnit{Locations: m} }
	cases := []struct {
		name   string
		hu     HangarUnit
		engine string
		want   Condition
	}{
		{"clean", HangarUnit{}, "Fusion", CondOK},
		{"destroyed beats everything", HangarUnit{Destroyed: true, EngineHits: 3}, "Fusion", CondDestroyed},
		{"center torso gone is truly destroyed", HangarUnit{Destroyed: true, Locations: map[string]LocationLoss{"CT": {Internal: 6}}}, "Fusion", CondTruly},
		{"a destroyed head alone is only destroyed", HangarUnit{Destroyed: true, Locations: map[string]LocationLoss{"HD": {Internal: 3}}}, "Fusion", CondDestroyed},
		{"two engine hits", HangarUnit{EngineHits: 2}, "XL (Clan)", CondCrippled},
		{"one engine hit is only structure-level", HangarUnit{EngineHits: 1, Locations: map[string]LocationLoss{"CT": {Internal: 1}}}, "Fusion", CondStructure},
		{"two arms alone are not crippled", loc(map[string]LocationLoss{"LA": {Internal: 3}, "RA": {Internal: 3}}), "Fusion", CondStructure},
		{"arm and leg", loc(map[string]LocationLoss{"RA": {Internal: 3}, "LL": {Internal: 4}}), "Fusion", CondCrippled},
		{"one torso, fusion, check pending", loc(map[string]LocationLoss{"LT": {Internal: 5}}), "Fusion", CondStructure},
		{"one torso, fusion, check failed", HangarUnit{Locations: map[string]LocationLoss{"LT": {Internal: 5}}, TorsoCheckFailed: true, TorsoCheckTrigger: "LT"}, "Fusion", CondCrippled},
		{"one torso, fusion, check failed for the other torso", HangarUnit{Locations: map[string]LocationLoss{"LT": {Internal: 5}}, TorsoCheckFailed: true, TorsoCheckTrigger: "RT"}, "Fusion", CondStructure},
		{"a blown-off leg and a destroyed arm", loc(map[string]LocationLoss{"LL": {Gone: true}, "RA": {Internal: 3}}), "Fusion", CondCrippled},
		{"a flooded center torso is truly destroyed", loc(map[string]LocationLoss{"CT": {Gone: true}}), "Fusion", CondTruly},
		{"a blown-off arm alone is structure-level", loc(map[string]LocationLoss{"LA": {Gone: true}}), "Fusion", CondStructure},
		{"one torso, XL needs no check", loc(map[string]LocationLoss{"LT": {Internal: 5}}), "XL (Clan)", CondCrippled},
		{"two torsos", loc(map[string]LocationLoss{"LT": {Internal: 5}, "RT": {Internal: 5}}), "Fusion", CondCrippled},
		{"a critical hit alone is structure-level", HangarUnit{Crits: []CritDamage{{Loc: "RT"}}}, "Fusion", CondStructure},
		{"an engine hit alone is structure-level", HangarUnit{EngineHits: 1, Crits: []CritDamage{{Loc: "CT", Engine: true}}}, "Fusion", CondStructure},
		{"a critical hit beats armor damage", HangarUnit{Crits: []CritDamage{{Loc: "RT"}}, Locations: map[string]LocationLoss{"CT": {Armor: 4}}}, "Fusion", CondStructure},
		// MekBay counts an engine slot lost with its location: a Clan XL engine has two slots in each side torso, so losing both torsos is four, past the three
		// that destroy the mech, though none of those slots was hit on its own.
		{"both torsos with an XL engine's slots", HangarUnit{Locations: map[string]LocationLoss{"LT": {Internal: 5}, "RT": {Internal: 5}}, EngineSlots: map[string]int{"CT": 6, "LT": 2, "RT": 2}}, "XL (Clan)", CondDestroyed},
		{"one torso of that engine is only crippled", HangarUnit{Locations: map[string]LocationLoss{"LT": {Internal: 5}}, EngineSlots: map[string]int{"CT": 6, "LT": 2, "RT": 2}}, "XL (Clan)", CondCrippled},
		{"an IS XL loses three slots with one torso", HangarUnit{Locations: map[string]LocationLoss{"LT": {Internal: 5}}, EngineSlots: map[string]int{"CT": 6, "LT": 3, "RT": 3}}, "XL (IS)", CondDestroyed},
		{"engine slots of a whole torso are only lost when it is", HangarUnit{Locations: map[string]LocationLoss{"LT": {Internal: 2}}, EngineSlots: map[string]int{"CT": 6, "LT": 3, "RT": 3}}, "XL (IS)", CondStructure},
		// Savage Wolf (Mad Cat Mk IV): a Clan XXL engine has slots in each side torso, so one destroyed torso takes three or more engine slots and the mech is destroyed.
		{"one torso of an XXL engine destroys the mech", HangarUnit{Locations: map[string]LocationLoss{"LT": {Internal: 5}}, EngineSlots: map[string]int{"CT": 6, "LT": 4, "RT": 4}}, "XXL (Clan)", CondDestroyed},
		{"an XXL engine with a torso only damaged", HangarUnit{Locations: map[string]LocationLoss{"LT": {Internal: 2}}, EngineSlots: map[string]int{"CT": 6, "LT": 4, "RT": 4}}, "XXL (Clan)", CondStructure},
		{"armor only", loc(map[string]LocationLoss{"CT": {Armor: 4}}), "Fusion", CondArmor},
	}
	for _, c := range cases {
		if got, why := ConditionOf(c.hu, 20, c.engine); got != c.want {
			t.Errorf("%s: got %s (%s), want %s", c.name, got, why, c.want)
		}
	}
}
