package hotspots

import "testing"

// A contract's months with travel: the covered travel months at the transport percentage, the others nothing, then full Base Pay.
func TestContractMonthPay(t *testing.T) {
	terms := Steps{BasePay: 7, Command: 7, Salvage: 7, Support: 7, Transport: 8} // 100% Base Pay, 75% transport
	// A 3-month contract 2 months away (8 jumps): one travel month paid at 75%, the second unpaid, then 3 months of 500.
	want := []int{375, 0, 500, 500, 500}
	for i, w := range want {
		if got := terms.ContractMonthPay(i+1, 2, 3, 1); got != w {
			t.Errorf("month %d: %d, want %d", i+1, got, w)
		}
	}
	if got := TravelPaidMonths(2, 6); got != 2 {
		t.Errorf("a 6-month contract covers 2 travel months: %d", got)
	}
	if got := (Steps{BasePay: 6, Transport: 8}).TravelBasePay(1); got != 337 {
		t.Errorf("90%% at 75%% rounds down: %d", got)
	}
}

// Warchest Debt: charges run into it once the warchest is empty, half of what comes in pays it down, the rest can be paid by hand.
func TestLedger(t *testing.T) {
	l := Ledger{Warchest: 300}
	if !l.Charge(500) || l != (Ledger{0, 200}) {
		t.Fatalf("into debt: %+v", l)
	}
	if l.Charge(0) {
		t.Error("nothing charged, no more debt")
	}
	if got := l.Gain(375); got != 188 || l != (Ledger{187, 12}) {
		t.Fatalf("half to the debt: %d %+v", got, l)
	}
	if got := l.Gain(100); got != 12 || l != (Ledger{275, 0}) {
		t.Fatalf("the rest of the debt: %d %+v", got, l)
	}
	l = Ledger{Warchest: 50, Debt: 80}
	if got := l.PayDebt(); got != 50 || l != (Ledger{0, 30}) {
		t.Errorf("paid by hand: %d %+v", got, l)
	}
	for m, want := range map[int]int{1: 0, 5: 0, 6: -1, 7: 0, 12: -1, 18: -1} {
		if got := DebtPenalty(100, 100+m); got != want {
			t.Errorf("%d months in debt: %d", m, got)
		}
	}
}
