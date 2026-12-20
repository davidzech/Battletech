package hotspots

import "testing"

// A random contract's tracks: as many as its type's table allows, in the contract's months, each a track of its type's column with a role; the same seed
// rolls the same; a length the tables don't cover rolls none.
func TestRollTracks(t *testing.T) {
	limits := map[string][2]int{"Raid": {1, 3}, "Expedition": {1, 3}, "Pirate Hunt": {1, 3}, "Garrison": {0, 5}, "Cadre Duty": {0, 5}, "Invasion": {2, 6}}
	for kind, lim := range limits {
		for _, months := range []int{3, 6} {
			if (kind == "Garrison" || kind == "Cadre Duty" || kind == "Invasion") && months == 3 {
				continue
			}
			counts := map[int]bool{}
			for seed := range uint64(500) {
				tracks, ok := RollTracks(kind, months, seed)
				if !ok || len(tracks) < lim[0] || len(tracks) > lim[1] {
					t.Fatalf("%s, %d months, seed %d: %v %v", kind, months, seed, tracks, ok)
				}
				counts[len(tracks)] = true
				last := 0
				for _, tr := range tracks {
					if tr.Month < 1 || tr.Month > months || tr.Month < last || tr.Type == "" || (tr.Role != Attacker && tr.Role != Defender) {
						t.Fatalf("%s seed %d: %+v", kind, seed, tracks)
					}
					last = tr.Month
					if kind == "Pirate Hunt" && (tr.Type == "Recon" || tr.Type == "Strike") != (tr.Role == Attacker) {
						t.Fatalf("an expedition attacks on Recon and Strike only: %+v", tr)
					}
				}
			}
			if len(counts) != lim[1]-lim[0]+1 {
				t.Errorf("%s, %d months: track counts %v", kind, months, counts)
			}
		}
	}
	a, _ := RollTracks("Raid", 3, 7)
	b, _ := RollTracks("Raid", 3, 7)
	if len(a) != len(b) || (len(a) > 0 && a[0] != b[0]) {
		t.Error("the same seed rolls differently")
	}
	if tr, ok := RollTracks("Retainer", 6, 1); ok || tr != nil {
		t.Error("a Retainer has no random tables")
	}
	if _, ok := RollTracks("Raid", 4, 1); ok {
		t.Error("a 4-month contract has no intensity table")
	}
}
