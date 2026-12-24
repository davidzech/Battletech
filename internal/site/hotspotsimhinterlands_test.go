package site

import (
	"slices"
	"testing"
)

// Hot Spots: Hinterlands, one test a hot spot (pp. 78-128). A is the hot spot's first contract, B its second; a hot spot with one contract has the OpFor on the
// other side.

func TestHotSpotSimAlyina(t *testing.T) {
	const wolves, owls = "A", "B"
	simulateHotSpot(t, hsSpot{id: "alyina", contracts: []hsContract{
		{id: "454987A", side: wolves, months: 3, base: 100, support: "None", transport: 0, salvage: "100%", command: "Liaison"},
		{id: "454987B", side: owls, months: 3, base: 100, support: "None", transport: 100, salvage: "100%", command: "House"},
	},
		rolls: hsRolls{none: true},
		next: func(r hsRun) *hsTrack {
			switch len(r.fought) {
			case 0:
				switch d := r.die(1); {
				case d <= 2:
					return &hsTrack{kind: "Objective Raid", month: 3, attacker: owls}
				case d <= 4:
					return &hsTrack{kind: "Defend", month: 3, attacker: wolves}
				}
				return &hsTrack{kind: "Strike", month: 3, attacker: owls}
			case 1:
				if r.won(1) == owls {
					return &hsTrack{kind: "Breakthrough", month: 3, attacker: owls}
				}
				return &hsTrack{kind: "Objective Raid", month: 3, attacker: owls}
			}
			return nil
		},
		wins: hsAny,
	})
}

func TestHotSpotSimApostica(t *testing.T) {
	const ganshoren, leganes = "A", "B"
	simulateHotSpot(t, hsSpot{id: "apostica", contracts: []hsContract{
		{id: "103490A", side: ganshoren, months: 3, base: 110, support: "Battle/40%", transport: 50, salvage: "20%", command: "House"},
		{id: "103490B", side: leganes, months: 3, base: 80, support: "Battle/30%", transport: 50, salvage: "30%", command: "Liaison"},
	},
		next: func(r hsRun) *hsTrack {
			switch len(r.fought) {
			case 0:
				return &hsTrack{kind: "Recon", month: 1, attacker: ganshoren}
			case 1:
				return &hsTrack{kind: "Meeting Engagement", month: 1, attacker: ganshoren}
			case 2:
				return &hsTrack{kind: "Objective Raid", month: 2, attacker: leganes}
			case 3:
				return &hsTrack{kind: "Pursuit", month: 2, attacker: hsOther(r.won(3))} // whoever lost the third attacks
			case 4:
				return &hsTrack{kind: "Defend", month: 3, attacker: hsOther(r.won(2))} // and whoever lost the second
			}
			return nil
		},
		wins: hsMost,
	})
}

func TestHotSpotSimBenfled(t *testing.T) {
	const horses, tamar = "A", "B"
	const meeting = "Meeting Engagement"
	simulateHotSpot(t, hsSpot{id: "benfled", contracts: []hsContract{
		{id: "204055B", side: tamar, months: 3, base: 90, support: "Battle/10%", transport: 100, salvage: "70%", command: "Liaison"},
	},
		rolls: hsRolls{only: tamar},
		next: func(r hsRun) *hsTrack {
			n := len(r.fought)
			if n == 0 {
				return &hsTrack{kind: meeting, month: 2, attacker: tamar}
			}
			last := r.fought[n-1]
			switch {
			case last.kind == "Pursuit":
				return nil
			case n == 1 && last.winner == tamar:
				return &hsTrack{kind: "Pursuit", month: 2, attacker: horses}
			case n == 1:
				return &hsTrack{kind: "Recon", month: 2, attacker: tamar}
			case last.kind == "Recon" && last.winner == tamar:
				return &hsTrack{kind: meeting, month: 3, attacker: tamar}
			case last.kind == meeting && last.winner == tamar:
				return nil
			}
			return &hsTrack{kind: "Pursuit", month: 3, attacker: horses}
		},
		wins: func(side string, r hsRun) bool {
			if side == tamar {
				return r.wins(tamar, meeting) > 0
			}
			return r.wins(tamar, meeting) == 0 && r.wins(horses, "Pursuit") > 0
		},
		units: func(side string, _ hsRun, t hsTrack, _ int) ([]string, bool) {
			if side == horses && t.kind == meeting {
				return []string{"BMThor_Q 1/3"}, false // Star Captain Vasilii
			}
			return nil, false
		},
	})
}

func TestHotSpotSimChahar(t *testing.T) {
	const chahar, trellshire = "A", "B"
	simulateHotSpot(t, hsSpot{id: "chahar", contracts: []hsContract{
		{id: "105837A", side: chahar, months: 6, base: 70, support: "Battle/10%", transport: 0, salvage: "100%", command: "House"},
		{id: "105837B", side: trellshire, months: 6, base: 100, support: "Battle/30%", transport: 25, salvage: "20%", command: "Liaison"},
	},
		next: func(r hsRun) *hsTrack {
			return hsTable(r, 6, [6]hsRow{{"Recon", trellshire, 1}, {"Breakthrough", trellshire, 1}, {"Objective Raid", trellshire, 2}, {"Pushback", chahar, 2}, {"Pursuit", chahar, 2}, {"Strike", trellshire, 3}},
				&hsRow{"Flashpoint", "", 1})
		},
		wins: hsMost,
	})
}

func TestHotSpotSimEsteros(t *testing.T) {
	const assembly, warlord = "A", "B"
	simulateHotSpot(t, hsSpot{id: "esteros", contracts: []hsContract{
		{id: "104691A", side: assembly, months: 3, base: 100, support: "Battle/30%", transport: 75, salvage: "20%", command: "Liaison"}, // printed 70% and 25%, which are on no row
		{id: "104691B", side: warlord, months: 3, base: 70, support: "Straight/20%", transport: 0, salvage: "70%", command: "Independent"},
	},
		rolls: hsRolls{mods: map[string]int{"Liaison": 1}},
		next: func(r hsRun) *hsTrack {
			if r.twoInARow(assembly) || r.twoInARow(warlord) {
				return nil
			}
			return hsTable(r, 3, [6]hsRow{{"Breakthrough", warlord, 1}, {"Objective Raid", warlord, 1}, {"Strike", warlord, 1}, {"Recon", assembly, 1}, {"Meeting Engagement", assembly, 1}, {"Pushback", assembly, 1}}, nil)
		},
		wins: hsStreakOrMost,
	})
}

func TestHotSpotSimEvciler(t *testing.T) {
	const mercs, horses = "A", "B"
	win := func(r hsRun) bool {
		return r.wins(mercs, "Objective Raid") > 0 && r.wins(mercs, "Pursuit", "Defend") > 0
	}
	simulateHotSpot(t, hsSpot{id: "evciler", contracts: []hsContract{
		{id: "950014A", side: mercs, months: 6, base: 150, support: "None", transport: 25, salvage: "70%", command: "Liaison"},
	},
		next: func(r hsRun) *hsTrack {
			switch {
			case len(r.fought) == 0:
				return &hsTrack{kind: "Objective Raid", month: 2, attacker: mercs}
			case len(r.fought) == 1:
				return &hsTrack{kind: "Pursuit", month: 2, attacker: horses}
			case len(r.fought) == 2 && r.won(2) != mercs:
				return &hsTrack{kind: "Defend", month: 3, attacker: horses}
			}
			return nil
		},
		wins: func(side string, r hsRun) bool { return win(r) == (side == mercs) },
	})
}

func TestHotSpotSimKrievci(t *testing.T) {
	const martens, dukes = "A", "B"
	simulateHotSpot(t, hsSpot{id: "krievci", contracts: []hsContract{
		{id: "11001156A", side: martens, months: 6, base: 100, support: "None", transport: 0, salvage: "100%", command: "Liaison"},
		{id: "11001156B", side: dukes, months: 6, base: 100, support: "None", transport: 0, salvage: "100%", command: "Liaison"},
	},
		next: func(r hsRun) *hsTrack {
			switch len(r.fought) {
			case 0:
				return &hsTrack{kind: "Assault", month: 3, attacker: dukes}
			case 1:
				if r.won(1) == martens {
					return &hsTrack{kind: "Assault", month: 3, attacker: dukes}
				}
				return &hsTrack{kind: "Objective Raid", month: 3, attacker: martens}
			case 2: // a side that lost both may withdraw
				return &hsTrack{kind: "Recon", month: 4, attacker: dukes, declines: r.won(1) != "" && r.won(1) == r.won(2)}
			case 3:
				return &hsTrack{kind: "Recon", month: 5, attacker: dukes}
			case 4:
				if r.wins(dukes, "Recon") > 0 {
					return &hsTrack{kind: "Defend", month: 6, attacker: dukes}
				}
				return &hsTrack{kind: "Assault", month: 6, attacker: martens}
			}
			return nil
		},
		wins: func(side string, r hsRun) bool { return r.won(1) == side && r.won(2) == side || r.won(5) == side },
	})
}

func TestHotSpotSimMississauga(t *testing.T) {
	const rattler, guard = "A", "B"
	simulateHotSpot(t, hsSpot{id: "mississauga", contracts: []hsContract{
		{id: "12099834A", side: rattler, months: 6, base: 100, support: "Straight/100%", transport: 75, salvage: "20%", command: "Liaison"},
		{id: "12099834B", side: guard, months: 6, base: 110, support: "Battle/20%", transport: 50, salvage: "40%", command: "Integrated"},
	},
		next: func(r hsRun) *hsTrack {
			railHub := hsTrack{kind: "Objective Raid", month: 4, attacker: rattler, skips: true}
			all := []hsTrack{{kind: "Breakthrough", month: 2, attacker: rattler}, {kind: "Defend", month: 3, attacker: guard}, railHub,
				{kind: "Meeting Engagement", month: 4, attacker: rattler, skips: true}, {kind: "Pushback", month: 5, attacker: rattler}, {kind: "Assault", month: 5, attacker: rattler}}
			if len(r.fought) >= 2 && r.won(2) != rattler { // the Combat Depot opens the way to the Rail Hub
				all = slices.Delete(all, 2, 3)
			}
			if n := len(r.fought); n < len(all) {
				return &all[n]
			}
			return nil
		},
		wins: func(side string, r hsRun) bool { return r.wins(side, "Assault") > 0 },
	})
}

func TestHotSpotSimMkuranga(t *testing.T) {
	const mbeki, jengo = "A", "B"
	simulateHotSpot(t, hsSpot{id: "mkuranga", long: true, contracts: []hsContract{
		{id: "5681123A", side: mbeki, months: 12, base: 50, support: "Battle/40%", transport: 0, salvage: "80%", command: "Independent"},
		{id: "5681123B", side: jengo, months: 12, base: 130, support: "Straight/60%", transport: 25, salvage: "20%", command: "Integrated"},
	},
		next: func(r hsRun) *hsTrack {
			n := len(r.fought)
			if n == 12 || r.wins(mbeki) == 4 || r.wins(jengo) == 4 {
				return nil
			}
			return &hsTrack{kind: []string{"Strike", "Objective Raid", "Objective Raid", "Assault", "Assault", "Defend"}[r.dice[n]-1], month: n + 1}
		},
		wins: func(side string, r hsRun) bool { return r.wins(side) >= 4 },
	})
}

func TestHotSpotSimMogyorod(t *testing.T) {
	const mercs, horses = "A", "B"
	simulateHotSpot(t, hsSpot{id: "mogyorod", contracts: []hsContract{
		{id: "35559812", side: mercs, months: 3, base: 80, support: "Battle/100%", transport: 100, salvage: "Exchange", command: "Liaison"},
	},
		rolls: hsRolls{only: mercs, flat: true},
		next: func(r hsRun) *hsTrack {
			if n := len(r.fought); n < 3 {
				return &hsTrack{kind: []string{"Breakthrough", "Pursuit", "Meeting Engagement"}[n], month: 2, attacker: []string{horses, mercs, mercs}[n]}
			}
			return nil
		},
		wins: func(side string, r hsRun) bool { return r.wins(side) >= 2 },
		bonus: func(r hsRun) int {
			if r.wins(mercs) == 3 {
				return 300
			}
			return 0
		},
	})
}

func TestHotSpotSimSummit(t *testing.T) {
	const thieves, guards = "A", "B"
	simulateHotSpot(t, hsSpot{id: "summit", contracts: []hsContract{
		{id: "404495321A", side: thieves, months: 3, base: 70, support: "Battle/10%", transport: 75, salvage: "70%", command: "Liaison"},
		{id: "404495321B", side: guards, months: 3, base: 100, support: "Straight/100%", transport: 0, salvage: "90%", command: "House"},
	},
		next: func(r hsRun) *hsTrack {
			if n := len(r.fought); n < 2 {
				return &hsTrack{kind: []string{"Objective Raid", "Pursuit"}[n], month: 2, attacker: thieves}
			}
			return nil
		},
		wins: hsAny,
	})
}

func TestHotSpotSimToland(t *testing.T) {
	const mercs, horses = "A", "B"
	simulateHotSpot(t, hsSpot{id: "toland", contracts: []hsContract{
		{id: "112233321", side: mercs, months: 3, base: 50, support: "Straight/60%", transport: 50, salvage: "80%", command: "Independent"},
	},
		next: func(r hsRun) *hsTrack {
			n := len(r.fought)
			switch n {
			case 0:
				return &hsTrack{kind: "Objective Raid", month: 1, attacker: mercs}
			case 3:
				return nil
			}
			roll, last := r.dice[n-1], r.fought[n-1]
			switch {
			case last.kind == "Objective Raid", last.kind == "Pursuit" && last.winner == horses:
				roll++
			case last.kind == "Breakthrough" && last.winner == mercs:
				roll--
			}
			switch {
			case roll <= 3:
				return &hsTrack{kind: "Objective Raid", month: n + 1, attacker: mercs}
			case roll <= 5:
				return &hsTrack{kind: "Pursuit", month: n + 1, attacker: horses}
			}
			return &hsTrack{kind: "Breakthrough", month: n + 1, attacker: mercs}
		},
		wins:  func(side string, r hsRun) bool { return (r.sum("components") >= 8) == (side == mercs) },
		bonus: func(r hsRun) int { return 100 * max(r.sum("components")-8, 0) },
		counts: func(_ hsRun, t hsTrack) []map[string]int {
			if t.kind != "Objective Raid" {
				return []map[string]int{{"components": 0}}
			}
			return []map[string]int{{"components": 0}, {"components": 3}, {"components": 8}}
		},
	})
}

func TestHotSpotSimWotan(t *testing.T) {
	const vesper, oberon = "A", "B"
	simulateHotSpot(t, hsSpot{id: "wotan", contracts: []hsContract{
		{id: "900413N", side: vesper, months: 6, base: 120, support: "Straight/100%", transport: 100, salvage: "Exchange", command: "Liaison"},
		{id: "7176473M", side: oberon, months: 6, base: 70, support: "Straight/100%", transport: 0, salvage: "100%", command: "Independent"},
	},
		next: func(r hsRun) *hsTrack {
			n := len(r.fought)
			if n == 4 || r.twoInARow(vesper) || r.twoInARow(oberon) {
				return nil
			}
			roll := r.dice[n]
			switch r.won(n) {
			case oberon:
				roll--
			case vesper:
				roll++
			}
			row := []hsRow{{"Objective Raid", oberon, 1}, {"Breakthrough", oberon, 1}, {"Pursuit", vesper, 1}, {"Retreat", vesper, 1}}[roll/2]
			return &hsTrack{kind: row.kind, month: n + 1, attacker: row.attacker}
		},
		wins: func(side string, r hsRun) bool { return r.twoInARow(side) },
	})
}

func TestHotSpotSimActOfPiracyHinterlands(t *testing.T) {
	simulateHotSpot(t, hsPiracy("act_of_piracy_hinterlands", "H0000015", "30%", false, "Graceland", "Dell"))
}
