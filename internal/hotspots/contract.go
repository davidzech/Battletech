// Package hotspots holds the Hot Spots mercenary campaign's contract rules (Hot Spots: Draconis Reach, pp. 25-29, 36): the Contract Steps Table, negotiating a
// contract's terms, and the money a contract moves: transport once, then maintenance and Base Pay every month. It is pure: the site stores contracts and charges
// the warchest.
package hotspots

import (
	"errors"
	"fmt"
	"strings"
)

// Steps are a contract's five terms, each a step (row) on the Contract Steps Table.
type Steps struct {
	BasePay   int `json:"base_pay" yaml:"base_pay"`
	Command   int `json:"command" yaml:"command"`
	Salvage   int `json:"salvage" yaml:"salvage"`
	Support   int `json:"support" yaml:"support"`
	Transport int `json:"transport" yaml:"transport"`
}

// Step is one row a term can take: its number, as the table shows it ("110%", "House"), and its percentage where it has one (Base Pay, Salvage, the
// support's share, Transportation; Exchange salvage and the command rights have none).
type Step struct {
	Step    int    `json:"step"`
	Label   string `json:"label"`
	Percent int    `json:"percent"`
}

// Term is one of a contract's terms with the steps it can take (the table's dashes left out: a term moves only between these).
type Term struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Steps []Step `json:"steps"`
}

// The terms' keys, as Steps' JSON and the site's forms name them.
const (
	BasePay   = "base_pay"
	Command   = "command"
	Salvage   = "salvage"
	Support   = "support"
	Transport = "transport"
)

// MaxStep is the table's last row.
const MaxStep = 17

// StandardStep is the table's middle row, a contract's standard terms: Base Pay 100%, House command, Salvage 40%, Support Straight/90%, Transportation 50%.
// A higher step is better for the command, a lower one worse; a dash moves toward it.
const StandardStep = 7

func percentSteps(first, last, from, by int, label func(pct int) string) []Step {
	var out []Step
	for s, pct := first, from; s <= last; s, pct = s+1, pct+by {
		out = append(out, Step{s, label(pct), pct})
	}
	return out
}

func pct(p int) string { return fmt.Sprintf("%d%%", p) }

// Terms is the Contract Steps Table (p. 28), term by term, in the table's order.
var Terms = func() []Term {
	// Step 0, no Base Pay, is no row of the table: the books' contracts without an employer (Act of Piracy, the Game Worlds) pay none.
	basePay := append([]Step{{0, "0%", 0}}, percentSteps(1, 3, 50, 5, pct)...)
	basePay = append(basePay, percentSteps(4, MaxStep, 70, 10, pct)...)
	command := []Step{{3, "Integrated", 0}, {7, "House", 0}, {8, "Liaison", 0}, {11, "Independent", 0}}
	salvage := append([]Step{{1, "None", 0}, {3, "Exchange", 0}}, percentSteps(4, 13, 10, 10, pct)...)
	straight := func(p int) string { return "Straight/" + pct(p) }
	battle := func(p int) string { return "Battle/" + pct(p) }
	support := []Step{{1, "None", 0}, {2, straight(20), 20}}
	support = append(support, percentSteps(3, 4, 40, 20, straight)...)
	support = append(support, percentSteps(5, 8, 70, 10, straight)...)
	support = append(support, percentSteps(9, 13, 10, 10, battle)...)
	support = append(support, Step{14, battle(75), 75}, Step{15, battle(100), 100})
	transport := percentSteps(5, 9, 0, 25, pct)
	return []Term{
		{BasePay, "Base Pay", basePay},
		{Command, "Command", command},
		{Salvage, "Salvage", salvage},
		{Support, "Support", support},
		{Transport, "Transportation", transport},
	}
}()

// TermByKey is a term of the table.
func TermByKey(key string) (Term, bool) {
	for _, t := range Terms {
		if t.Key == key {
			return t, true
		}
	}
	return Term{}, false
}

// At is the term's row at a step; false for a dash (or a step off the table).
func (t Term) At(step int) (Step, bool) {
	for _, s := range t.Steps {
		if s.Step == step {
			return s, true
		}
	}
	return Step{}, false
}

// Get is one term's step.
func (s Steps) Get(key string) int {
	switch key {
	case BasePay:
		return s.BasePay
	case Command:
		return s.Command
	case Salvage:
		return s.Salvage
	case Support:
		return s.Support
	case Transport:
		return s.Transport
	}
	return 0
}

// Set is the steps with one term's changed.
func (s Steps) Set(key string, step int) Steps {
	switch key {
	case BasePay:
		s.BasePay = step
	case Command:
		s.Command = step
	case Salvage:
		s.Salvage = step
	case Support:
		s.Support = step
	case Transport:
		s.Transport = step
	}
	return s
}

// Label is a term's step as the table shows it ("110%", "House"), or "" for a dash.
func (s Steps) Label(key string) string {
	t, _ := TermByKey(key)
	st, _ := t.At(s.Get(key))
	return st.Label
}

// Percent is a term's percentage at its step (0 for a step without one).
func (s Steps) Percent(key string) int {
	t, _ := TermByKey(key)
	st, _ := t.At(s.Get(key))
	return st.Percent
}

// Valid says every term is on one of its own steps.
func (s Steps) Valid() error {
	for _, t := range Terms {
		if _, ok := t.At(s.Get(t.Key)); !ok {
			return fmt.Errorf("%s has no step %d on the Contract Steps Table", t.Name, s.Get(t.Key))
		}
	}
	return nil
}

// Negotiation is what moving a contract's terms from the steps offered to the steps agreed takes (pp. 27-28): every step up is paid for by a point of
// Reputation or by sacrificing (2 steps given up on one term for 1 step on another, at most twice). Reputation isn't spent: it only says how far the command
// can push.
type Negotiation struct {
	Raised     int `json:"raised"`     // steps up, over every term
	Lowered    int `json:"lowered"`    // steps given up
	Sacrifices int `json:"sacrifices"` // steps up bought by sacrificing (0 to 2)
	Reputation int `json:"reputation"` // steps up bought with Reputation
	// MaxReputation is the most Reputation this contract can use: the command's, up to 2 × the Contract Scale.
	MaxReputation int `json:"maxReputation"`
}

// MaxSacrifices is how many times a negotiation may sacrifice (2 steps for 1).
const MaxSacrifices = 2

// ErrNotNegotiable is Negotiate refusing the terms agreed: the error says why.
var ErrNotNegotiable = errors.New("not negotiable")

// Negotiate checks the terms agreed against the terms offered for a contract at a Scale, by a command with a Reputation. No term may rise more than one step
// per Scale above its offer, by any means; the steps up must be covered by sacrifices first, then Reputation (up to 2 × Scale of it). Steps count rows of
// the table, dashes included: House (7) to Independent (11) is 4 steps.
func Negotiate(offered, agreed Steps, scale, reputation int) (Negotiation, error) {
	if err := offered.Valid(); err != nil {
		return Negotiation{}, fmt.Errorf("%w: the offer: %v", ErrNotNegotiable, err)
	}
	if err := agreed.Valid(); err != nil {
		return Negotiation{}, fmt.Errorf("%w: %v", ErrNotNegotiable, err)
	}
	if scale < 1 {
		return Negotiation{}, fmt.Errorf("%w: the Contract Scale must be 1 or more", ErrNotNegotiable)
	}
	if agreed.Get(BasePay) == 0 && offered.Get(BasePay) != 0 {
		return Negotiation{}, fmt.Errorf("%w: Base Pay can't be given up altogether", ErrNotNegotiable)
	}
	n := Negotiation{MaxReputation: min(max(reputation, 0), 2*scale)}
	sacrificable := 0
	var capped []string
	for _, t := range Terms {
		d := agreed.Get(t.Key) - offered.Get(t.Key)
		switch {
		case d > scale:
			capped = append(capped, t.Name)
			fallthrough
		case d > 0:
			n.Raised += d
		case d < 0:
			n.Lowered -= d
			sacrificable += -d / 2 // a sacrifice gives up 2 steps of one term
		}
	}
	if len(capped) > 0 {
		return n, fmt.Errorf("%w: at Scale %d a term rises at most %d %s above its offer (%s)", ErrNotNegotiable, scale, scale, plural(scale, "step", "steps"),
			strings.Join(capped, ", "))
	}
	n.Sacrifices = min(n.Raised, sacrificable, MaxSacrifices)
	n.Reputation = n.Raised - n.Sacrifices
	if n.Reputation > n.MaxReputation {
		return n, fmt.Errorf("%w: %d %s up need %d Reputation, and this contract can use at most %d (the command's Reputation, up to 2 × Scale)", ErrNotNegotiable,
			n.Raised, plural(n.Raised, "step", "steps"), n.Reputation, n.MaxReputation)
	}
	return n, nil
}

// Limits are what a contract says of its terms beyond the table (the books' hot spots): terms printed as nonnegotiable, which stay as offered, and terms that
// "cannot be decreased" below a step.
type Limits struct {
	Fixed []string       `json:"fixed,omitempty" yaml:"fixed"`
	Floor map[string]int `json:"floor,omitempty" yaml:"floor"`
}

// IsFixed says a term is nonnegotiable.
func (l Limits) IsFixed(key string) bool {
	for _, k := range l.Fixed {
		if k == key {
			return true
		}
	}
	return false
}

// Check refuses terms agreed that break the limits.
func (l Limits) Check(offered, agreed Steps) error {
	for _, t := range Terms {
		if l.IsFixed(t.Key) && agreed.Get(t.Key) != offered.Get(t.Key) {
			return fmt.Errorf("%w: %s is not negotiable", ErrNotNegotiable, t.Name)
		}
		if f, ok := l.Floor[t.Key]; ok && agreed.Get(t.Key) < f {
			st, _ := t.At(t.Nearest(f))
			return fmt.Errorf("%w: %s can't go below %s", ErrNotNegotiable, t.Name, st.Label)
		}
	}
	return nil
}

// Valid says the limits name real terms and steps.
func (l Limits) Valid() error {
	for _, k := range l.Fixed {
		if _, ok := TermByKey(k); !ok {
			return fmt.Errorf("fixed: %q is not a term", k)
		}
	}
	for k, v := range l.Floor {
		if _, ok := TermByKey(k); !ok {
			return fmt.Errorf("floor: %q is not a term", k)
		}
		if v < 1 || v > MaxStep {
			return fmt.Errorf("floor: %s %d is not a step", k, v)
		}
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// The money of a contract (pp. 26-27), in SP. Every amount is whole: the percentages are multiples of 5 and 25.
const (
	MaintenancePerScale = 500 // every month, under contract or not
	BasePayPerScale     = 500 // at 100% Base Pay
	TransportPerScale   = 300 // once per contract
)

// Maintenance is a month's salaries and upkeep at a Scale (the last Contract Scale while between contracts).
func Maintenance(scale int) int { return MaintenancePerScale * scale }

// MonthlyBasePay is what the employer pays each month of the contract.
func (s Steps) MonthlyBasePay(scale int) int {
	return s.Percent(BasePay) * BasePayPerScale * scale / 100
}

// TransportCost is the part of the generic transport (300 SP × Scale) the command pays itself, once, when it signs: the transportation term is the share the
// employer covers.
func (s Steps) TransportCost(scale int) int { return s.TransportShare(TransportPerScale * scale) }

// TransportShare is the command's part of a transport cost: what the transportation term leaves it, rounded up (the book doesn't say; a jump's 50 SP at 75%
// leaves 12.5).
func (s Steps) TransportShare(full int) int {
	return (full*(100-s.Percent(Transport)) + 99) / 100
}

// Tracking Jumps (optional, p. 26): the transport is the route's, not the generic fee.
const (
	JumpTransportBase = 50 // per trip, × Scale
	JumpTransportEach = 50 // per jump, × Scale
	JumpsPerMonth     = 4  // every 4 jumps (rounded down) is a month of travel; 3 or fewer take less than a month
)

// JumpTransport is a trip's full transport cost under Tracking Jumps: (50 SP + 50 SP per jump) × Contract Scale.
func JumpTransport(jumps, scale int) int {
	return (JumpTransportBase + JumpTransportEach*jumps) * scale
}

// TravelMonths is how many months a trip of so many jumps takes: 0 for 3 jumps or fewer (that month is contract time).
func TravelMonths(jumps int) int { return jumps / JumpsPerMonth }

// Reputation changes at the end of a contract (p. 25, p. 36).
const (
	ReputationVictory      = 1  // a victorious contract
	ReputationBreak        = -3 // breaking a contract
	ReputationBreakEscaped = -1 // breaking it under the escape clause: the command can field under two-thirds of its Scale's BV
)
