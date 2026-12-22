package hotspots

import "testing"

func TestTrackMoney(t *testing.T) {
	if TrackBV(1, false) != 3640 || TrackBV(2, false) != 7280 || TrackBV(2, true) != 7000 || TrackUnits(3) != 9 {
		t.Errorf("limits: %d %d %d %d", TrackBV(1, false), TrackBV(2, false), TrackBV(2, true), TrackUnits(3))
	}
	if ContractBV(1, true) != 5250 || ContractBV(3, true) != 15750 || ContractBV(1, false) != 4500 || ContractBV(3, false) != 13500 || ContractUnits(2) != 6 {
		t.Errorf("contract limits: %d %d %d %d %d", ContractBV(1, true), ContractBV(3, true), ContractBV(1, false), ContractBV(3, false), ContractUnits(2))
	}
	for _, c := range []struct {
		result  string
		scale   int
		quarter bool
		want    int
	}{{TrackAll, 2, false, 1500}, {TrackSuccessful, 1, false, 500}, {TrackUnsuccessful, 3, false, 750}, {TrackNothing, 2, false, 0}, {TrackUnsuccessful, 1, true, 63}} {
		if got := CombatPay(c.result, c.scale, c.quarter); got != c.want {
			t.Errorf("CombatPay(%s, %d, %v) = %d, want %d", c.result, c.scale, c.quarter, got, c.want)
		}
	}
	// 500 at Scale 1: the pool is 200; two pilots get 100 each, three 66, one 100 (the cap).
	for _, c := range []struct{ pay, scale, n, want int }{{500, 1, 2, 100}, {500, 1, 3, 66}, {500, 1, 1, 100}, {250, 1, 4, 50}, {1500, 2, 4, 100}, {0, 1, 2, 0}, {500, 1, 0, 0}} {
		if got := PilotShare(c.pay, c.scale, c.n); got != c.want {
			t.Errorf("PilotShare(%d, %d, %d) = %d, want %d", c.pay, c.scale, c.n, got, c.want)
		}
	}
	if s := SupportOf(7); s != (SupportRights{Covered: 90}) || s.Covers(105) != 94 {
		t.Errorf("Straight/90%%: %+v", s)
	}
	if s := SupportOf(10); s != (SupportRights{Covered: 100, BattleLoss: 20}) || s.Loss(2000) != 400 {
		t.Errorf("Battle/20%%: %+v", s)
	}
	if s := SupportOf(1); s != (SupportRights{}) {
		t.Errorf("None: %+v", s)
	}
	if s := SalvageOf(3); !s.Exchange || s.CanBuy() || s.Pay(1500) != 375 {
		t.Errorf("Exchange: %+v", s)
	}
	if s := SalvageOf(8); s.Percent != 50 || !s.CanBuy() || s.Pay(SalvageValue(3000)) != 750 {
		t.Errorf("50%%: %+v", s)
	}
	if s := SalvageOf(1); !s.None || s.Pay(1000) != 0 {
		t.Errorf("None: %+v", s)
	}
	if RandomComplications("House").String() != "2D6+1" || RandomComplications("Independent").String() != "1D6" {
		t.Error("random complications")
	}
}
