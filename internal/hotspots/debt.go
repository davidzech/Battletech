package hotspots

// Travel months and Warchest Debt (Hot Spots: Draconis Reach pp. 26, 36).

// TravelPaidMonths is how many of a trip's travel months the transportation term pays Base Pay for: at most a third of the contract's length (rounded
// down), so a 3-month contract covers one.
func TravelPaidMonths(travel, months int) int { return min(travel, months/3) }

// TravelBasePay is a travel month's Base Pay, when the contract covers it: Base Pay at the transportation percentage, rounded down (the book doesn't say).
func (s Steps) TravelBasePay(scale int) int {
	return s.MonthlyBasePay(scale) * s.Percent(Transport) / 100
}

// ContractMonthPay is what the employer pays in a contract's month i (1 for the month it was signed in), with travel months of travel first: Base Pay at the
// transportation percentage in the travel months it covers, nothing in the others, then full Base Pay.
func (s Steps) ContractMonthPay(i, travel, months, scale int) int {
	switch {
	case i > travel:
		return s.MonthlyBasePay(scale)
	case i <= TravelPaidMonths(travel, months):
		return s.TravelBasePay(scale)
	}
	return 0
}

// DebtMonths is how long Warchest Debt may last before it costs Reputation: −1 at 6 months, and −1 more for each 6 months after.
const DebtMonths = 6

// Ledger is a command's warchest and Warchest Debt (p. 36): only maintenance and transport may run into debt; while in debt at least half of all SP gained
// goes to it, and the command can't buy services or equipment or improve its pilots.
type Ledger struct {
	Warchest, Debt int
}

// Charge pays maintenance or transport: from the warchest while it lasts, the rest into debt. It answers whether it went into (more) debt.
func (l *Ledger) Charge(cost int) bool {
	paid := min(cost, max(l.Warchest, 0))
	l.Warchest -= paid
	l.Debt += cost - paid
	return cost > paid
}

// Gain takes in SP: while in debt half of it (rounded up) pays the debt down, the rest goes to the warchest. It answers what went to the debt.
func (l *Ledger) Gain(sp int) int {
	toDebt := min((sp+1)/2, l.Debt)
	l.Debt -= toDebt
	l.Warchest += sp - toDebt
	return toDebt
}

// PayDebt pays the debt from the warchest, as much as it holds; it answers how much.
func (l *Ledger) PayDebt() int {
	paid := min(l.Debt, max(l.Warchest, 0))
	l.Debt -= paid
	l.Warchest -= paid
	return paid
}

// DebtPenalty is the Reputation a command loses moving into month, in debt since since: −1 each time the debt reaches another 6 months.
func DebtPenalty(since, month int) int {
	if d := month - since; d > 0 && d%DebtMonths == 0 {
		return -1
	}
	return 0
}
