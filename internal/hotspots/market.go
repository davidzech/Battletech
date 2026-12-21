package hotspots

import "math/rand/v2"

// The monthly market (Hot Spots: Draconis Reach pp. 31-33; each hiring hall's and hot spot's Purchase Options): where a command is, a 2D6 roll each month sets
// how many 'Mechs are for sale (one at the first threshold, two at the second...), or a fixed number are, and each is rolled on a table. A command buys only
// what is for sale, at its base BV.

// Table dice: how a purchase table is rolled, by its number of rows.
const (
	DiceSubtables = "subtables" // a faction's Purchase Options: 1D6 for subtable A (1-2), B (3-4) or C (5-6), then 1D6; 18 rows, A's six first
	Dice1D6       = "1d6"       // 6 rows
	Dice2D6       = "2d6"       // 11 rows, 2 to 12
	Dice3D6       = "3d6"       // 16 rows, 3 to 18
	// DiceList is a list to choose from, not rolled (Benfled's and Toland's purchase tables): all of it is for sale, a market's count saying how many may be
	// bought. Its rows are as many as it lists (TableRows answers -1).
	DiceList = "list"
)

// TableRows is how many rows a table rolled with dice has; 0 for unknown dice.
func TableRows(dice string) int {
	return map[string]int{DiceSubtables: 18, Dice1D6: 6, Dice2D6: 11, Dice3D6: 16, DiceList: -1}[dice]
}

// RollMarket rolls a month's market from a seed: the 2D6 roll for how many 'Mechs are for sale against rolls (ascending thresholds), or count of them when
// rolls is empty (the roll then 0), and each one's row of the table. It answers the roll and the rows rolled (indexes into the table).
func RollMarket(dice string, rolls []int, count int, seed uint64) (roll int, rows []int) {
	return RollMarketMod(dice, rolls, count, seed, 0)
}

// RollMarketMod is RollMarket with mod added to the 2D6 (New Ivaarsen's buildings). A list's rows aren't rolled: with rolls it answers count of nothing
// (rows empty) when the roll makes its first threshold, which the caller reads from the roll.
func RollMarketMod(dice string, rolls []int, count int, seed uint64, mod int) (roll int, rows []int) {
	d := dice6{rand.New(rand.NewPCG(seed, seed^0x6a09e667f3bcc909))}
	n := count
	if len(rolls) > 0 {
		roll, n = d.d6()+d.d6()+mod, 0
		for _, t := range rolls {
			if roll >= t {
				n++
			}
		}
	}
	for range n {
		switch dice {
		case DiceSubtables:
			sub := (d.d6() - 1) / 2
			rows = append(rows, sub*6+d.d6()-1)
		case Dice1D6:
			rows = append(rows, d.d6()-1)
		case Dice2D6:
			rows = append(rows, d.d6()+d.d6()-2)
		case Dice3D6:
			rows = append(rows, d.d6()+d.d6()+d.d6()-3)
		}
	}
	return roll, rows
}

type dice6 struct{ r *rand.Rand }

func (d dice6) d6() int { return d.r.IntN(6) + 1 }
