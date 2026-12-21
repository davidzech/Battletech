package forcegen

import (
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/owned"
)

func TestGenerateFitsTheTrack(t *testing.T) {
	for scale := 1; scale <= 4; scale++ {
		for seed := uint64(1); seed <= 25; seed++ {
			p := For(3500*scale, scale, "Mercenary", "ilClan", nil, seed)
			f, err := Generate(p)
			if err != nil {
				t.Fatalf("scale %d seed %d: %v", scale, seed, err)
			}
			if len(f.Units) < max(1, p.MaxUnits*2/3) {
				t.Errorf("scale %d seed %d: only %d units", scale, seed, len(f.Units))
			}
			if f.BV > p.MaxBV || f.BV < p.MinBV || len(f.Units) > p.MaxUnits || len(f.Units) == 0 {
				t.Errorf("scale %d seed %d: %d BV in %d units (%d to %d, at most %d)", scale, seed, f.BV, len(f.Units), p.MinBV, p.MaxBV, p.MaxUnits)
			}
			cmd, sum := 0, 0
			for _, u := range f.Units {
				sum += catalog.AdjustedBV(u.Unit.BV, u.Gunnery, u.Piloting)
				if !Eligible(u.Unit) {
					t.Errorf("%s may not be in an OpFor", u.Unit.Name)
				}
				if u.Gunnery < 2 || u.Piloting < 2 || u.Gunnery > 4 || u.Piloting > 5 {
					t.Errorf("%d/%d is outside 2/2 to 4/5", u.Gunnery, u.Piloting)
				}
				if d := u.Gunnery - u.Piloting; d > 2 || d < -2 {
					t.Errorf("%d/%d is too far apart", u.Gunnery, u.Piloting)
				}
				if u.Commander {
					cmd++
				}
			}
			if cmd != 1 {
				t.Errorf("%d commanders", cmd)
			}
			if sum != f.BV {
				t.Errorf("the force's BV counts the crews' skills: %d, not %d", f.BV, sum)
			}
		}
	}
}

func TestGenerateIsRepeatable(t *testing.T) {
	a, _ := Generate(For(3500, 1, "Mercenary", "ilClan", nil, 7))
	b, _ := Generate(For(3500, 1, "Mercenary", "ilClan", nil, 7))
	if len(a.Units) != len(b.Units) || a.Units[0].Unit.Name != b.Units[0].Unit.Name {
		t.Error("the same seed gives the same force")
	}
}

// With a collection the force is built from it, no chassis more often than it is owned.
func TestGenerateFromACollection(t *testing.T) {
	c := &owned.Collection{Chassis: map[string]int{}, Units: map[string]int{}}
	for _, n := range []string{"BMAtlas_AS7K", "BMCatapult_CPLTC5", "BMMarauder_MAD5D", "BMHunchback_HBK5N"} {
		u, _ := catalog.ByName(n)
		c.Chassis[owned.Key(u)] = 1
	}
	for seed := uint64(1); seed <= 40; seed++ {
		f, err := Generate(For(3500, 1, "Mercenary", "ilClan", c, seed))
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]int{}
		for _, u := range f.Units {
			if !c.Owns(u.Unit) {
				t.Fatalf("%s isn't owned", u.Unit.Name)
			}
			if seen[owned.Key(u.Unit)]++; seen[owned.Key(u.Unit)] > 1 {
				t.Errorf("%s fielded more than it is owned", u.Unit.Chassis)
			}
		}
	}
}

func TestCommanderPrefersAQuirkThenSkillThenBV(t *testing.T) {
	mk := func(bv, cmd, g, p int) Unit {
		return Unit{Unit: catalog.Unit{BV: bv, Command: cmd}, Gunnery: g, Piloting: p}
	}
	us := []Unit{mk(1000, 0, 3, 4), mk(900, 0, 2, 4), mk(1500, 0, 2, 4)}
	Commander(us)
	if !us[2].Commander || us[0].Commander || us[1].Commander {
		t.Errorf("best skill, then the pricier unit: %+v", us)
	}
	us = append(us, mk(500, 1, 5, 6))
	Commander(us)
	if !us[3].Commander || us[2].Commander {
		t.Error("a command quirk comes first")
	}
}

// A BattleMech commands before a vehicle or battle armor, whatever the crews and BV.
func TestCommanderRidesAMechFirst(t *testing.T) {
	atlas, _ := catalog.ByName("BMAtlas_AS7K")
	var ba catalog.Unit
	for _, u := range catalog.All() {
		if u.BattleArmor() {
			ba = u
			break
		}
	}
	us := []Unit{{Unit: ba, Gunnery: 2, Piloting: 3}, {Unit: atlas, Gunnery: 5, Piloting: 5}}
	Commander(us)
	if us[0].Commander || !us[1].Commander {
		t.Errorf("the mech commands: %+v", us)
	}
}

// The players' handicap lowers the dearest crews' skills, the commander's first, never past 2/2 or 2 apart.
func TestLower(t *testing.T) {
	atlas, _ := catalog.ByName("BMAtlas_AS7K")
	loc, _ := catalog.ByName("BMLocust_LCT3M")
	crews := []Crew{{ID: "a", Unit: loc, Gunnery: 4, Piloting: 5}, {ID: "b", Unit: atlas, Gunnery: 4, Piloting: 5}, {ID: "c", Unit: loc, Gunnery: 3, Piloting: 5, Commander: true}}
	if got := Lower(crews, 15); len(got) != 0 {
		t.Errorf("15 changes nothing: %v", got)
	}
	got := Lower(crews, 26) // one Gunnery and one Piloting, on the commander
	if len(got) != 1 || got["c"] != [2]int{2, 4} {
		t.Errorf("26: %v", got)
	}
	got = Lower(crews, 40) // two Gunnery: the commander can't (2/5 is too far apart), so the dearest two
	if _, ok := got["c"]; ok || got["b"] != [2]int{3, 5} || got["a"] != [2]int{3, 5} {
		t.Errorf("40: %v", got)
	}
	best := []Crew{{ID: "x", Unit: atlas, Gunnery: 2, Piloting: 2}}
	if got := Lower(best, 100); len(got) != 0 {
		t.Errorf("nothing goes below 2/2: %v", got)
	}
}
