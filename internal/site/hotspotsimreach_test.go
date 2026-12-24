package site

import (
	"slices"
	"testing"
)

// Hot Spots: Draconis Reach, one test a hot spot (pp. 74-131). A is the hot spot's first contract, B its second.

func TestHotSpotSimAchernar(t *testing.T) {
	const tybalt, guard = "A", "B"
	defectors := func(r hsRun) bool { return r.sum("defectors_lost") < 2*r.scale }
	tybaltWins := func(r hsRun) bool {
		return defectors(r) || r.wins(tybalt, "Strike") > 0 && r.wins(tybalt, "Retreat") > 0
	}
	simulateHotSpot(t, hsSpot{id: "achernar", contracts: []hsContract{
		{id: "181999A", side: tybalt, months: 6, base: 110, support: "Straight/80%", transport: 100, salvage: "40%", command: "Independent"},
		{id: "181999B", side: guard, months: 6, base: 100, support: "Battle/20%", transport: 0, salvage: "50%", command: "Liaison"},
	},
		next: func(r hsRun) *hsTrack {
			first, second := r.won(1) == tybalt, r.won(2) == tybalt
			switch len(r.fought) {
			case 0:
				return &hsTrack{kind: "Meeting Engagement", month: 2, attacker: tybalt}
			case 1:
				if first {
					return &hsTrack{kind: "Pursuit", month: 3, attacker: tybalt}
				}
				return &hsTrack{kind: "Recon", month: 3, attacker: guard}
			case 2:
				switch {
				case first && second:
					return &hsTrack{kind: "Strike", month: 4, attacker: tybalt}
				case first:
					return &hsTrack{kind: "Meeting Engagement", month: 4, attacker: guard}
				case second:
					return &hsTrack{kind: "Breakthrough", month: 4, attacker: tybalt}
				}
				return &hsTrack{kind: "Defend", month: 4, attacker: tybalt}
			case 3:
				return &hsTrack{kind: "Breakthrough", month: 5, attacker: tybalt}
			case 4:
				return &hsTrack{kind: "Retreat", month: 6, attacker: guard}
			}
			return nil
		},
		wins: func(side string, r hsRun) bool {
			if side == tybalt {
				return tybaltWins(r)
			}
			return !tybaltWins(r) || r.sum("support_lost") >= 5
		},
		units: func(side string, r hsRun, _ hsTrack, scale int) ([]string, bool) {
			if side != tybalt || len(r.fought) < 2 {
				return nil, false
			}
			return slices.Repeat([]string{"CVJEdgarLightHoverTank 4/5"}, max(2*scale-r.sum("defectors_lost"), 0)), false
		},
		counts: func(r hsRun, _ hsTrack) []map[string]int {
			left := 2*r.scale - r.sum("defectors_lost")
			switch len(r.fought) {
			case 0, 1:
				return []map[string]int{{"support_lost": 0}}
			case 2, 3:
				return []map[string]int{{"defectors_lost": 0, "support_lost": 0}, {"defectors_lost": left, "support_lost": 0}}
			}
			return []map[string]int{{"defectors_lost": 0, "support_lost": 0}, {"defectors_lost": left, "support_lost": 0}, {"defectors_lost": max(left-1, 0), "support_lost": 5}}
		},
	})
}

func TestHotSpotSimAltaVista(t *testing.T) {
	const escobar, ravens = "A", "B"
	const meeting = "Meeting Engagement"
	simulateHotSpot(t, hsSpot{id: "alta_vista", contracts: []hsContract{
		{id: "565634A", side: escobar, months: 3, base: 100, support: "None", transport: 100, salvage: "50%", command: "Liaison"},
		{id: "565634B", side: ravens, months: 3, base: 100, support: "None", transport: 100, salvage: "100%", command: "Liaison"},
	},
		rolls: hsRolls{only: escobar, flat: true, repeats: true, kinds: []string{meeting}},
		next: func(r hsRun) *hsTrack {
			n := len(r.fought)
			if n > 0 {
				last := r.fought[n-1]
				if last.kind == "Extraction" {
					return nil
				}
				if last.winner == ravens { // revenge for the junk they won, at once, if they like
					return &hsTrack{kind: "Extraction", month: last.month, attacker: ravens, declines: true}
				}
			}
			if n == 3 {
				return nil
			}
			return &hsTrack{kind: meeting, month: []int{2, 2, 3}[n], attacker: ravens}
		},
		wins: func(side string, r hsRun) bool {
			if side == ravens {
				return r.wins(ravens, "Extraction") > 0
			}
			return 2*r.wins(escobar, meeting) >= r.played(meeting)
		},
	})
}

func TestHotSpotSimDahar(t *testing.T) {
	const garrison, raid = "A", "B"
	simulateHotSpot(t, hsSpot{id: "dahar", contracts: []hsContract{
		{id: "105112A", side: garrison, months: 3, base: 100, support: "Battle/30%", transport: 50, salvage: "20%", command: "Liaison"}, // Salvage printed 25% at 20%'s step
		{id: "105112B", side: raid, months: 3, base: 80, support: "Battle/20%", transport: 100, salvage: "50%", command: "Liaison"},
	},
		rolls: hsRolls{mods: map[string]int{"Liaison": 1, "House": 2, "Integrated": 2}},
		next: func(r hsRun) *hsTrack {
			if r.twoInARow(garrison) || r.twoInARow(raid) {
				return nil
			}
			return hsTable(r, 3, [6]hsRow{{"Recon", raid, 1}, {"Flank", raid, 1}, {"Strike", raid, 1}, {"Meeting Engagement", garrison, 1}, {"Assault", garrison, 1}, {"Retreat", garrison, 1}}, nil)
		},
		wins: hsStreakOrMost,
	})
}

func TestHotSpotSimLeBlanc(t *testing.T) {
	const combine, suns = "A", "B"
	simulateHotSpot(t, hsSpot{id: "le_blanc", contracts: []hsContract{
		{id: "124704A", side: combine, months: 3, base: 100, support: "Battle/10%", transport: 50, salvage: "Exchange", command: "Liaison"},
		{id: "124704B", side: suns, months: 3, base: 100, support: "Straight/100%", transport: 50, salvage: "40%", command: "Integrated"},
	},
		next: func(r hsRun) *hsTrack {
			switch {
			case len(r.fought) == 0:
				return &hsTrack{kind: "Objective Raid", month: 3, attacker: combine}
			case len(r.fought) == 2:
				return nil
			case r.won(1) == combine:
				return &hsTrack{kind: "Strike", month: 3, attacker: combine}
			}
			return &hsTrack{kind: "Retreat", month: 3, attacker: suns}
		},
		wins: hsLast,
	})
}

func TestHotSpotSimLucerne(t *testing.T) {
	const bioGen, eclipse = "A", "B"
	simulateHotSpot(t, hsSpot{id: "lucerne", contracts: []hsContract{
		{id: "906245A", side: bioGen, months: 6, base: 110, support: "Battle/30%", transport: 100, salvage: "20%", command: "Integrated"},
		{id: "906245B", side: eclipse, months: 6, base: 100, support: "None", transport: 0, salvage: "90%", command: "Independent"},
	},
		rolls: hsRolls{not: []string{"Bio-Gen Raid"}},
		next: func(r hsRun) *hsTrack {
			return hsTable(r, 6, [6]hsRow{{"Recon", eclipse, 1}, {"Breakthrough", eclipse, 1}, {"Objective Raid", eclipse, 1}, {"Pushback", bioGen, 1}, {"Pursuit", bioGen, 2}, {"Assault", eclipse, 2}},
				&hsRow{"Bio-Gen Raid", eclipse, 1})
		},
		wins: hsMost,
	})
}

func TestHotSpotSimMelcher(t *testing.T) {
	const earwigs, collies = "A", "B"
	simulateHotSpot(t, hsSpot{id: "melcher", contracts: []hsContract{
		{id: "867530A", side: earwigs, months: 3, base: 120, support: "None", transport: 100, salvage: "None", command: "Independent", scale: 2},
		{id: "867530B", side: collies, months: 3, base: 100, support: "None", transport: 0, salvage: "100%", command: "Liaison", scale: 2},
	},
		next: func(r hsRun) *hsTrack { // both at once, whatever comes of the first
			if n := len(r.fought); n < 2 {
				return &hsTrack{kind: []string{"Oxen Intercept", "Objective Raid"}[n], month: 2, attacker: earwigs, scale: 1}
			}
			return nil
		},
		wins: hsAny,
	})
}

func TestHotSpotSimNewIvaarsen(t *testing.T) {
	const stephensons, isf = "A", "B"
	simulateHotSpot(t, hsSpot{id: "new_ivaarsen", contracts: []hsContract{
		{id: "421145A", side: stephensons, months: 3, base: 120, support: "Battle/10%", transport: 100, salvage: "Exchange", command: "Liaison"},
		{id: "421145B", side: isf, months: 3, base: 100, support: "Straight/80%", transport: 50, salvage: "100%", command: "House"}, // Salvage printed at step 9, Support as Hinterlands' step
	},
		next: func(r hsRun) *hsTrack {
			if n := len(r.fought); n < 3 {
				return &hsTrack{kind: []string{"Strike", "Meeting Engagement", "Assault"}[n], month: n + 1, attacker: []string{stephensons, stephensons, isf}[n]}
			}
			return nil
		},
		wins: func(side string, r hsRun) bool {
			if side == isf {
				return r.wins(isf) > 0
			}
			return r.sum("siona_survived") > 0 && r.sum("nobles_operational") > 0
		},
		// The side that destroyed more building hexes loses a point of Reputation.
		reputation: func(side string, r hsRun) int {
			if r.sum("buildings_a") > r.sum("buildings_b") && side == stephensons || r.sum("buildings_b") > r.sum("buildings_a") && side == isf {
				return -1
			}
			return 0
		},
		counts: func(r hsRun, _ hsTrack) []map[string]int {
			switch len(r.fought) {
			case 0:
				return []map[string]int{{"buildings_a": 2, "buildings_b": 1}, {"buildings_a": 0, "buildings_b": 3}}
			case 1:
				return []map[string]int{{"buildings_a": 1, "buildings_b": 1}}
			}
			var out []map[string]int
			for i, saved := range [][2]int{{1, 1}, {1, 0}, {0, 1}, {0, 0}} {
				out = append(out, map[string]int{"siona_survived": saved[0], "nobles_operational": saved[1], "buildings_a": i, "buildings_b": 2})
			}
			return out
		},
	})
}

func TestHotSpotSimPascagoula(t *testing.T) {
	const thieves, raiders = "A", "B"
	escorts := func(scale int) []string {
		const chimera, daimyo, jenner = "BMChimera_CMA2K 3/4", "BMDaimyo_DMO5K 3/4", "BMJenner_JR7C2 3/4"
		return hsList(scale, []string{chimera}, []string{chimera, jenner}, []string{chimera, daimyo, jenner})
	}
	simulateHotSpot(t, hsSpot{id: "pascagoula", contracts: []hsContract{
		{id: "145202A", side: thieves, months: 3, base: 100, support: "None", transport: 0, salvage: "100%", command: "Independent"},
		{id: "145202B", side: raiders, months: 3, base: 100, support: "Battle/10%", transport: 25, salvage: "10%", command: "Independent"},
	},
		rolls: hsRolls{flat: true},
		next: func(r hsRun) *hsTrack {
			switch {
			case len(r.fought) == 0:
				return &hsTrack{kind: "Objective Raid", month: 2, attacker: raiders}
			case len(r.fought) == 2:
				return nil
			case r.won(1) == thieves:
				return &hsTrack{kind: "Pursuit", month: 2, attacker: thieves, carry: true}
			}
			return &hsTrack{kind: "Pursuit", month: 2, attacker: raiders, carry: true}
		},
		wins: func(side string, r hsRun) bool { return r.wins(side) == 2 },
		units: func(side string, r hsRun, _ hsTrack, scale int) ([]string, bool) {
			switch {
			case side != thieves:
				return nil, false
			case len(r.fought) == 0:
				return escorts(scale), true
			case r.won(1) == thieves:
				all := escorts(scale)
				return all[:max(len(all)-r.sum("escorts_lost"), 0)], false
			}
			return nil, false
		},
		counts: func(r hsRun, _ hsTrack) []map[string]int {
			return []map[string]int{{"escorts_lost": 0}, {"escorts_lost": 1}}
		},
	})
}

func TestHotSpotSimProtection(t *testing.T) {
	const sands, kanagawa = "A", "B"
	simulateHotSpot(t, hsSpot{id: "protection", contracts: []hsContract{
		{id: "138910A", side: sands, months: 6, base: 110, support: "Straight/20%", transport: 100, salvage: "60%", command: "House"},
		{id: "138910B", side: kanagawa, months: 6, base: 100, support: "Straight/40%", transport: 100, salvage: "40%", command: "Liaison"},
	},
		next: func(r hsRun) *hsTrack {
			switch len(r.fought) {
			case 0:
				return &hsTrack{kind: "Recon", month: 2, attacker: sands}
			case 1:
				return &hsTrack{kind: "Meeting Engagement", month: 3, attacker: r.won(1)}
			case 2:
				switch {
				case r.wins(sands) == 2:
					return &hsTrack{kind: "Assault", month: 4, attacker: sands}
				case r.wins(kanagawa) == 2:
					return &hsTrack{kind: "Pushback", month: 4, attacker: kanagawa}
				}
				return &hsTrack{kind: "Flank", month: 4}
			case 3:
				return &hsTrack{kind: "Pursuit", month: 5, attacker: sands}
			}
			return nil
		},
		wins: hsMost,
	})
}

func TestHotSpotSimSunPrairie(t *testing.T) {
	const garrison, raid = "A", "B"
	simulateHotSpot(t, hsSpot{id: "sun_prairie", contracts: []hsContract{
		{id: "105070A", side: garrison, months: 6, base: 100, support: "Battle/30%", transport: 50, salvage: "20%", command: "Liaison"},
		{id: "105070B", side: raid, months: 3, base: 70, support: "Straight/20%", transport: 0, salvage: "50%", command: "Independent", double: true},
	},
		next: func(r hsRun) *hsTrack {
			if r.twoInARow(garrison) || r.twoInARow(raid) {
				return nil
			}
			return hsTable(r, 3, [6]hsRow{{"Breakthrough", raid, 1}, {"Objective Raid", raid, 1}, {"Strike", raid, 1}, {"Recon", garrison, 1}, {"Meeting Engagement", garrison, 1}, {}}, nil)
		},
		wins: func(side string, r hsRun) bool { // a tie with a track each is both's
			return hsStreakOrMost(side, r) || r.wins(garrison) == r.wins(raid) && r.wins(side) > 0 && !r.twoInARow(garrison) && !r.twoInARow(raid)
		},
	})
}

func TestHotSpotSimTigress(t *testing.T) {
	const trainers, roughriders = "A", "B"
	simulateHotSpot(t, hsSpot{id: "tigress", contracts: []hsContract{
		{id: "312332A", side: trainers, months: 3, base: 110, support: "Straight/100%", transport: 100, salvage: "Exchange", command: "Integrated"},
		{id: "312332B", side: roughriders, months: 3, base: 80, support: "Battle/10%", transport: 50, salvage: "100%", command: "Liaison"},
	},
		rolls: hsRolls{flat: true},
		next: func(r hsRun) *hsTrack {
			switch len(r.fought) {
			case 0:
				return &hsTrack{kind: "Recon", month: 2, attacker: roughriders}
			case 1:
				return &hsTrack{kind: "Meeting Engagement", month: 2}
			}
			return nil
		},
		wins: hsAny,
		units: func(side string, r hsRun, _ hsTrack, scale int) ([]string, bool) {
			const vindicator, cicada = "BMVindicator_VND7L 4/6", "BMCicada_CDA4A 4/6"
			trainees := hsList(scale, []string{vindicator}, []string{vindicator, cicada}, []string{"BMVindicator_VND7L 4/5", cicada, cicada}) // an officer-cadet at Scale 3
			first := len(r.fought) == 0
			switch {
			case first && side == roughriders: // whose player plays them until the Roughriders arrive
				return trainees, false
			case !first && side == trainers:
				return trainees[:max(len(trainees)-r.sum("trainees_lost"), 0)], false
			case !first:
				return []string{"BMCaesar_CES5D 3/3"}, false
			}
			return nil, false
		},
		counts: func(hsRun, hsTrack) []map[string]int {
			return []map[string]int{{"trainees_lost": 0}, {"trainees_lost": 1}}
		},
	})
}

func TestHotSpotSimXhosaVII(t *testing.T) {
	const suns, combine = "A", "B"
	simulateHotSpot(t, hsSpot{id: "xhosa_vii", contracts: []hsContract{
		{id: "200818A", side: suns, months: 3, base: 100, support: "Straight/100%", transport: 50, salvage: "Exchange", command: "House"},
		{id: "200818B", side: combine, months: 3, base: 120, support: "Straight/40%", transport: 0, salvage: "70%", command: "Integrated"},
	},
		next: func(r hsRun) *hsTrack {
			switch len(r.fought) {
			case 0:
				return &hsTrack{kind: "Recon", month: 1, attacker: suns}
			case 1:
				return &hsTrack{kind: "Breakthrough", month: 2, attacker: suns}
			case 2:
				if r.won(2) == suns {
					return &hsTrack{kind: "Assault", month: 3, attacker: suns}
				}
				return &hsTrack{kind: "Strike", month: 3, attacker: combine}
			}
			return nil
		},
		wins: hsLast,
	})
}

func TestHotSpotSimActOfPiracy(t *testing.T) {
	simulateHotSpot(t, hsPiracy("act_of_piracy", "0000015", "60%", true, "Tancredi", "Mirach"))
}

// hsPiracy is Act of Piracy and the Garrison against it: the month 2 raid is all of it, and a pirate is paid by what was taken.
func hsPiracy(id, contract, lawSalvage string, goods bool, bonusAt ...string) hsSpot {
	const pirates, law = "A", "B"
	return hsSpot{id: id, contracts: []hsContract{
		{id: contract + "A", side: pirates, months: 3, base: 0, support: "None", transport: 0, salvage: "100%", command: "Independent", noCombatPay: true, defers: true, repeats: true},
		{id: contract + "B", side: law, months: 3, base: 100, support: "None", transport: 100, salvage: lawSalvage, command: "Independent", repeats: true},
	},
		rolls: hsRolls{flat: true, once: true},
		next: func(r hsRun) *hsTrack {
			if len(r.fought) == 0 {
				return &hsTrack{kind: "Objective Raid", month: 2, attacker: pirates}
			}
			return nil
		},
		wins: hsAny,
		counts: func(hsRun, hsTrack) []map[string]int {
			return []map[string]int{{"components": 0}, {"components": 1}, {"components": 6}}
		},
		piracy: true, goods: goods, bonusAt: bonusAt,
	}
}

func TestHotSpotSimGameWorldCarcassonne(t *testing.T) {
	simulateHotSpot(t, hsDuels("game_world_carcassonne", "GW-CarcassonneA", 3, 5, 0, 2, 3, 4, 5))
}

// Xhosa's Easter Ice Fights are one week of the year, and a duel each: no two victories to make a contract of, but half as much again for the one.
func TestHotSpotSimGameWorldXhosa(t *testing.T) {
	simulateHotSpot(t, hsDuels("game_world_xhosa", "GW-XhosaA", 1, 10, 50, 2, 3, 4, 5, 6))
}

func TestHotSpotSimGameWorldTybalt(t *testing.T) {
	simulateHotSpot(t, hsDuels("game_world_tybalt", "GW-TybaltA", 3, 3, 0, 2, 3, 4, 6))
}

// hsDuels is a Game World: a duel a month, always at Scale 1, paid by its VP; two won are a contract's victory, with a trophy by class.
func hsDuels(id, contract string, duels, maxReputation, bonus int, classes ...int) hsSpot {
	return hsSpot{id: id, contracts: []hsContract{
		{id: contract, side: "A", months: duels, base: 0, support: "None", transport: 0, salvage: "None", command: "Independent", scale: 1, repeats: true},
	},
		rolls: hsRolls{none: true},
		next: func(r hsRun) *hsTrack {
			if n := len(r.fought); n < duels {
				return &hsTrack{kind: "Duel", month: n + 1, scale: 1}
			}
			return nil
		},
		wins: func(side string, r hsRun) bool { return r.wins(side) >= 2 },
		bonus: func(r hsRun) int {
			class := 0
			for _, f := range r.fought {
				if f.winner == "A" {
					class = max(class, f.counts["class"])
				}
			}
			return 500 * class
		},
		counts: func(r hsRun, _ hsTrack) []map[string]int {
			n := len(r.fought)
			return []map[string]int{{"vp": 0, "class": classes[n%len(classes)]}, {"vp": 155 + 7*n, "class": classes[(n+2)%len(classes)]}, {"vp": 210, "class": classes[len(classes)-1]}}
		},
		duels: duels, maxReputation: maxReputation, duelBonus: bonus,
	}
}
