package hotspots

import (
	"errors"
	"testing"
)

// The table's real steps, term by term, against the book's (p. 28).
func TestStepsTable(t *testing.T) {
	want := map[string]map[int]string{
		BasePay:   {1: "50%", 2: "55%", 3: "60%", 4: "70%", 7: "100%", 8: "110%", 17: "200%"},
		Command:   {3: "Integrated", 7: "House", 8: "Liaison", 11: "Independent"},
		Salvage:   {1: "None", 3: "Exchange", 4: "10%", 8: "50%", 13: "100%"},
		Support:   {1: "None", 2: "Straight/20%", 3: "Straight/40%", 4: "Straight/60%", 5: "Straight/70%", 8: "Straight/100%", 9: "Battle/10%", 13: "Battle/50%", 14: "Battle/75%", 15: "Battle/100%"},
		Transport: {5: "0%", 6: "25%", 7: "50%", 8: "75%", 9: "100%"},
	}
	for key, rows := range want {
		for step, label := range rows {
			if got := (Steps{}).Set(key, step).Label(key); got != label {
				t.Errorf("%s step %d: %q, want %q", key, step, got, label)
			}
		}
	}
	counts := map[string]int{BasePay: 17, Command: 4, Salvage: 12, Support: 15, Transport: 5}
	for _, term := range Terms {
		if len(term.Steps) != counts[term.Key] {
			t.Errorf("%s has %d steps, want %d", term.Name, len(term.Steps), counts[term.Key])
		}
	}
	for _, dash := range []struct {
		key  string
		step int
	}{{Command, 1}, {Command, 9}, {Salvage, 2}, {Salvage, 14}, {Support, 16}, {Transport, 4}, {Transport, 10}} {
		if err := (Steps{BasePay: 7, Command: 7, Salvage: 8, Support: 8, Transport: 9}).Set(dash.key, dash.step).Valid(); err == nil {
			t.Errorf("%s step %d is a dash", dash.key, dash.step)
		}
	}
}

func TestNegotiate(t *testing.T) {
	offer := Steps{BasePay: 7, Command: 7, Salvage: 8, Support: 5, Transport: 7} // 100%, House, 50%, Straight/70%, 50%
	tests := []struct {
		name       string
		agreed     Steps
		scale, rep int
		want       Negotiation
		fails      bool
	}{
		{"as offered", offer, 1, 1, Negotiation{MaxReputation: 1}, false},
		{"Reputation pays a step", offer.Set(BasePay, 8), 1, 1, Negotiation{Raised: 1, Reputation: 1, MaxReputation: 1}, false},
		{"not enough Reputation", offer.Set(BasePay, 8).Set(Salvage, 9), 1, 1, Negotiation{}, true},
		{"a sacrifice pays a step", offer.Set(BasePay, 8).Set(Support, 3), 1, 0, Negotiation{Raised: 1, Lowered: 2, Sacrifices: 1}, false},
		// Two terms each lowered by 1 can't make a sacrifice: one gives up 2 steps of one term.
		{"a sacrifice is 2 steps of one term", offer.Set(BasePay, 8).Set(Support, 4).Set(Salvage, 7), 1, 0, Negotiation{}, true},
		// House (7) to Independent (11) is 4 steps (two of them dashes), over the Scale 3 cap.
		{"dashes count", offer.Set(Command, 11), 3, 5, Negotiation{}, true},
		{"House to Independent at Scale 4", offer.Set(Command, 11), 4, 8, Negotiation{Raised: 4, Reputation: 4, MaxReputation: 8}, false},
		{"one step per Scale", offer.Set(BasePay, 9), 1, 5, Negotiation{}, true},
		// Reputation is capped at 2 × Scale: 5 Reputation at Scale 2 is 4.
		{"Reputation up to 2 × Scale", offer.Set(BasePay, 9).Set(Salvage, 10).Set(Support, 6), 2, 5, Negotiation{}, true},
		{"sacrifices and Reputation", offer.Set(BasePay, 9).Set(Salvage, 10).Set(Support, 6).Set(Transport, 5).Set(Command, 3), 2, 5,
			Negotiation{Raised: 5, Lowered: 6, Sacrifices: 2, Reputation: 3, MaxReputation: 4}, false},
		{"a dash", offer.Set(Command, 9), 3, 5, Negotiation{}, true},
		{"negative Reputation", offer.Set(BasePay, 8), 1, -2, Negotiation{}, true},
	}
	for _, tt := range tests {
		got, err := Negotiate(offer, tt.agreed, tt.scale, tt.rep)
		if tt.fails {
			if !errors.Is(err, ErrNotNegotiable) {
				t.Errorf("%s: %+v %v, want refused", tt.name, got, err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("%s: %+v %v, want %+v", tt.name, got, err, tt.want)
		}
	}
}

func TestMoney(t *testing.T) {
	s := Steps{BasePay: 8, Command: 7, Salvage: 8, Support: 5, Transport: 8} // 110% Base Pay, 75% transport
	if got := s.MonthlyBasePay(2); got != 1100 {
		t.Errorf("110%% Base Pay at Scale 2: %d", got)
	}
	if got := s.TransportCost(2); got != 150 {
		t.Errorf("75%% of 600 SP transport covered: the command pays %d", got)
	}
	if got := s.Set(Transport, 9).TransportCost(3); got != 0 {
		t.Errorf("100%% transport: %d", got)
	}
	if got := s.Set(BasePay, 2).MonthlyBasePay(1); got != 275 {
		t.Errorf("55%% at Scale 1: %d", got)
	}
	if Maintenance(3) != 1500 {
		t.Error("maintenance is 500 SP × Scale")
	}
}

func TestJumpTransport(t *testing.T) {
	if got := JumpTransport(2, 1); got != 150 {
		t.Errorf("2 jumps at Scale 1: %d, want 150", got)
	}
	if got := JumpTransport(6, 2); got != 700 {
		t.Errorf("6 jumps at Scale 2: %d, want 700", got)
	}
	var s Steps
	s = s.Set(Transport, 9) // 100%: the employer pays it all
	if got := s.TransportShare(700); got != 0 {
		t.Errorf("100%% transport: share %d, want 0", got)
	}
	for _, st := range Terms[4].Steps {
		if st.Percent == 75 {
			s = s.Set(Transport, st.Step)
		}
	}
	if got := s.TransportShare(150); got != 38 {
		t.Errorf("75%% transport of 150: share %d, want 38 (37.5 rounded up)", got)
	}
	if TravelMonths(3) != 0 || TravelMonths(4) != 1 || TravelMonths(9) != 2 {
		t.Error("travel months: every 4 jumps, rounded down")
	}
}
