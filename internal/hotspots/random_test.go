package hotspots

import (
	"testing"

	"github.com/davidzech/Battletech/internal/starmap"
)

// A hall's random contract is the same for the same seed, its terms on the Steps Table, its length by its type, its system one of the hall's table; over many
// seeds every type and every row of systems comes up.
func TestRandomContracts(t *testing.T) {
	m, err := starmap.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range Halls {
		if _, ok := m.SystemNamed(h.System); !ok {
			t.Errorf("hall %s is not on the star map", h.System)
		}
		for _, name := range h.SystemNames() {
			if _, ok := m.SystemNamed(name); !ok {
				t.Errorf("%s's table: %q is not on the star map", h.System, name)
			}
		}
		if a, b := h.Roll(42), h.Roll(42); a != b {
			t.Errorf("%s: the same seed rolls differently", h.System)
		}
		kinds, jumps := map[string]bool{}, map[int]bool{}
		for seed := range uint64(2000) {
			c := h.Roll(seed)
			if err := c.Terms.Valid(); err != nil {
				t.Fatalf("%s seed %d: %v", h.System, seed, err)
			}
			want := 6
			if c.Base == "Raid" || (c.Base == "Expedition" && !h.hinterland) {
				want = 3
			}
			if c.Months != want || c.Employer == "" || c.System == "" || (!h.hinterland && c.Terrain == "" && c.System != "Basalt") {
				t.Fatalf("%s seed %d: %+v", h.System, seed, c)
			}
			kinds[c.Kind] = true
			jumps[c.Jumps] = true
		}
		for _, k := range []string{"Raid", "Expedition", "Pirate Hunt", "Garrison", "Cadre Duty", "Invasion"} { // a Guerrilla Operation is too rare to count on
			if !kinds[k] {
				t.Errorf("%s never offers a %s", h.System, k)
			}
		}
		if len(jumps) < 3 {
			t.Errorf("%s's systems are all at %v jumps", h.System, jumps)
		}
	}
	if _, ok := HallAt("Stonarboi", 3151*12+11); ok {
		t.Error("Almotacen offers contracts before January 3152")
	}
	if _, ok := HallAt("Stonarboi", 3152*12); !ok {
		t.Error("Almotacen offers none from January 3152")
	}
}

// A term's step lands on a real row: a dash moves toward Step 7, off the table to its end.
func TestNearestStep(t *testing.T) {
	transport, _ := TermByKey(Transport)
	command, _ := TermByKey(Command)
	salvage, _ := TermByKey(Salvage)
	for _, tc := range []struct {
		term       Term
		step, want int
	}{{transport, 3, 5}, {transport, 11, 9}, {transport, 7, 7}, {salvage, 2, 3}, {salvage, 15, 13}, {salvage, -2, 1}, {command, 5, 7}, {command, 10, 8}} {
		if got := tc.term.Nearest(tc.step); got != tc.want {
			t.Errorf("%s step %d: %d, want %d", tc.term.Name, tc.step, got, tc.want)
		}
	}
}
