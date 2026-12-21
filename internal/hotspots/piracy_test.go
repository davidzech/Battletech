package hotspots

import "testing"

// The payment reads its table, the +1 reaching the components' seventh row; a failed roll costs a point per 500 SP, rounded up.
func TestPiracy(t *testing.T) {
	saw7 := false
	for seed := uint64(0); seed < 300; seed++ {
		p := PiracyPayment(seed, 2, 6, 1)
		if p.Goods != piracyGoods[p.GoodsRoll-1]*2 || p.Components != p.PerComponent*6 || p.ComponentRoll < 2 {
			t.Fatalf("%+v", p)
		}
		saw7 = saw7 || p.ComponentRoll == 7
		r := PiracyReputation(seed, 1250, seed%2 == 0)
		if (r.Roll < r.Target) != (r.Loss == 3) || r.Target != map[bool]int{true: 7, false: 9}[seed%2 == 0] {
			t.Fatalf("%+v", r)
		}
	}
	if !saw7 {
		t.Error("never the seventh row")
	}
}
