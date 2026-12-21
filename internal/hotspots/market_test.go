package hotspots

import "testing"

// A market's 'Mechs: as many as the roll reaches thresholds (or the fixed count), each a row of the table; the same seed rolls the same market.
func TestRollMarket(t *testing.T) {
	counts := map[int]int{}
	for seed := range uint64(2000) {
		roll, rows := RollMarket(DiceSubtables, []int{2, 7, 10}, 0, seed)
		want := 1
		if roll >= 7 {
			want++
		}
		if roll >= 10 {
			want++
		}
		if roll < 2 || roll > 12 || len(rows) != want {
			t.Fatalf("seed %d: roll %d, %d rows", seed, roll, len(rows))
		}
		for _, r := range rows {
			if r < 0 || r >= 18 {
				t.Fatalf("seed %d: row %d", seed, r)
			}
		}
		counts[len(rows)]++
		if r2, rows2 := RollMarket(DiceSubtables, []int{2, 7, 10}, 0, seed); r2 != roll || len(rows2) != len(rows) || (len(rows) > 0 && rows2[0] != rows[0]) {
			t.Fatalf("seed %d rolls differently", seed)
		}
	}
	if counts[1] == 0 || counts[2] == 0 || counts[3] == 0 {
		t.Errorf("counts %v", counts)
	}
	for _, dice := range []string{Dice1D6, Dice2D6, Dice3D6} {
		for seed := range uint64(500) {
			roll, rows := RollMarket(dice, nil, 1, seed)
			if roll != 0 || len(rows) != 1 || rows[0] < 0 || rows[0] >= TableRows(dice) {
				t.Fatalf("%s seed %d: %d %v", dice, seed, roll, rows)
			}
		}
	}
	// 7+ one, 11+ two: a roll under 7, nothing for sale.
	none := false
	for seed := range uint64(200) {
		if roll, rows := RollMarket(Dice1D6, []int{7, 11}, 0, seed); roll < 7 && len(rows) == 0 {
			none = true
		}
	}
	if !none {
		t.Error("no month with nothing for sale")
	}
}
