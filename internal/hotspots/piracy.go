package hotspots

import "math/rand/v2"

// Act of Piracy (Draconis Reach pp. 124-126, and p. 25's Reputation): at the end of the contract the pirate is paid for the goods taken from undefended
// raids (1D6, times the Contract Scale, whatever the track's result) and for each component pirated (another 1D6, +1 in some systems), then rolls 2D6
// against 9+ (7+ after a victory) to stay unknown; failing it costs 1 Reputation per 500 SP the piracy earned, rounded up.

// piracyGoods and piracyPerComponent are the Piracy Payment table by 1D6 (the components' column has a 7th row, for the +1).
var (
	piracyGoods        = []int{0, 375, 750, 1250, 1500, 1650}
	piracyPerComponent = []int{250, 300, 400, 500, 550, 600, 650}
)

// Piracy is an Act of Piracy's payment.
type Piracy struct {
	GoodsRoll, Goods                        int
	ComponentRoll, PerComponent, Components int
}

// Total is what the payment comes to.
func (p Piracy) Total() int { return p.Goods + p.Components }

// PiracyPayment rolls a pirate's payment from a seed: at a Contract Scale, for the components pirated, with bonus added to the components' roll.
func PiracyPayment(seed uint64, scale, components, bonus int) Piracy {
	d := dice6{rand.New(rand.NewPCG(seed, seed^0x5be0cd19137e2179))}
	var p Piracy
	p.GoodsRoll = d.d6()
	p.Goods = piracyGoods[p.GoodsRoll-1] * max(scale, 1)
	p.ComponentRoll = min(d.d6()+bonus, len(piracyPerComponent))
	p.PerComponent = piracyPerComponent[p.ComponentRoll-1]
	p.Components = p.PerComponent * max(components, 0)
	return p
}

// PiracyRep is the Reputation roll after an act of piracy.
type PiracyRep struct {
	Roll, Target, Loss int
}

// PiracyReputation rolls whether word of the piracy gets out, from a seed: 2D6 against 9+, 7+ after a victory; a failure costs 1 Reputation per 500 SP
// earned, rounded up.
func PiracyReputation(seed uint64, earned int, victory bool) PiracyRep {
	d := dice6{rand.New(rand.NewPCG(seed, seed^0x1f83d9abfb41bd6b))}
	r := PiracyRep{Roll: d.d6() + d.d6(), Target: 9}
	if victory {
		r.Target -= 2
	}
	if r.Roll < r.Target && earned > 0 {
		r.Loss = (earned + 499) / 500
	}
	return r
}
