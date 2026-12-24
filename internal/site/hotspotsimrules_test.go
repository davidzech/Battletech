package site

import (
	"fmt"
	"slices"
	"strings"
)

// The Hot Spots simulator's own reading of the books: what each hot spot's contracts pay and how their tracks go on, worked out from the pages and not from
// campaigns/HotSpots/HotSpots.md, so that a mistake in that file shows. hotspotsim_test.go plays them; hotspotsimreach_test.go and
// hotspotsimhinterlands_test.go hold one test and one set of rules a hot spot.

// hsTrack is a track a contract asks for.
type hsTrack struct {
	kind     string
	month    int    // of the contract
	attacker string // "A", "B", or "" when the players decide
	declines bool   // the side may decline it, which ends the contract's tracks
	skips    bool   // the attacker may pass it over and go on to the next
	scale    int    // its fixed track Scale; 0 for any
	carry    bool   // no repairs or rearming before it
}

// hsFought is a track behind the contract: the side that completed it ("" for neither), or passed over.
type hsFought struct {
	hsTrack
	winner string
	passed bool
	counts map[string]int
}

// hsRun is a contract under way: its Scale, the dice its brief rolls, and its tracks so far.
type hsRun struct {
	scale  int
	dice   []int           // the brief's Track Table rolls, in order
	die    func(n int) int // the roll that chooses among track n's alternatives
	fought []hsFought
}

func (r hsRun) with(f hsFought) hsRun {
	r.fought = append(slices.Clone(r.fought), f)
	return r
}

// won is the side that completed track n (from 1); "" for neither, or a track not fought.
func (r hsRun) won(n int) string {
	if n < 1 || n > len(r.fought) {
		return ""
	}
	return r.fought[n-1].winner
}

// wins are the tracks a side completed, of the types given (any when none).
func (r hsRun) wins(side string, kinds ...string) int {
	n := 0
	for _, f := range r.fought {
		if f.winner == side && (len(kinds) == 0 || slices.Contains(kinds, f.kind)) {
			n++
		}
	}
	return n
}

func (r hsRun) played(kind string) int {
	n := 0
	for _, f := range r.fought {
		if f.kind == kind && !f.passed {
			n++
		}
	}
	return n
}

func (r hsRun) sum(count string) int {
	n := 0
	for _, f := range r.fought {
		n += f.counts[count]
	}
	return n
}

// twoInARow is whether a side completed two tracks in a row.
func (r hsRun) twoInARow(side string) bool {
	for i := 1; i < len(r.fought); i++ {
		if r.fought[i-1].winner == side && r.fought[i].winner == side {
			return true
		}
	}
	return false
}

func (r hsRun) String() string {
	parts := []string{fmt.Sprintf("Scale %d, dice %v", r.scale, r.dice)}
	for i, f := range r.fought {
		how := "neither"
		if f.winner != "" {
			how = f.winner
		}
		if f.passed {
			how = "passed over"
		}
		p := fmt.Sprintf("%d %s: %s", i+1, f.kind, how)
		if len(f.counts) > 0 {
			p += fmt.Sprint(" ", f.counts)
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, "; ")
}

func hsOther(side string) string { return map[string]string{"A": "B", "B": "A"}[side] }

// hsContract is a contract as the book offers it: its terms by what they say, not by their step.
type hsContract struct {
	id, side            string
	months              int
	base                int // Base Pay, percent
	support             string
	transport           int
	salvage, command    string
	scale               int  // the Contract Scale it must be taken at; 0 for any
	double              bool // combat pay doubled
	noCombatPay, defers bool // Act of Piracy's pirates
	repeats             bool // may be taken again
}

// hsRolls is who rolls on the Command Complications table.
type hsRolls struct {
	none    bool           // no table
	flat    bool           // no Command modifiers
	mods    map[string]int // other modifiers than +1 Liaison, +2 House, +3 Integrated
	only    string         // only this side rolls
	once    bool           // one roll for the track
	repeats bool           // once with Liaison, twice with House, three times with Integrated
	not     []string       // no roll on these tracks
	kinds   []string       // only on these, when given
}

// roll is how many rolls a side makes on a track under its Command rights, and the modifier.
func (h hsRolls) roll(side, kind, command string) (n, mod int) {
	if h.none || h.only != "" && h.only != side || slices.Contains(h.not, kind) || len(h.kinds) > 0 && !slices.Contains(h.kinds, kind) {
		return 0, 0
	}
	n, mod = 1, map[string]int{"Liaison": 1, "House": 2, "Integrated": 3}[command]
	if h.flat {
		mod = 0
	}
	if h.mods != nil {
		mod = h.mods[command]
	}
	if h.repeats {
		n = map[string]int{"House": 2, "Integrated": 3}[command]
		n = max(n, 1)
	}
	return n, mod
}

// hsSpot is a hot spot by the book.
type hsSpot struct {
	id        string
	contracts []hsContract
	rolls     hsRolls
	// next is the track the contract asks for now, nil when its tracks are over.
	next func(r hsRun) *hsTrack
	// wins is whether a side wins the contract once its tracks are over.
	wins func(side string, r hsRun) bool
	// bonus is the SP the winner gets beside the contract's pay, reputation what a side's Reputation changes by whoever wins; nil for none.
	bonus      func(r hsRun) int
	reputation func(side string, r hsRun) int
	// units are what the book adds to a side in the next track at a track Scale ("BMCaesar_CES5D 3/3"), and whether they stand in for its own.
	units func(side string, r hsRun, t hsTrack, scale int) (units []string, instead bool)
	// counts are the counts the players may report of the next track that make a difference; nil for none.
	counts func(r hsRun, t hsTrack) []map[string]int
	// The Game Worlds' duels: the world's Max Reputation and its bonus, percent.
	duels, maxReputation, duelBonus int
	piracy                          bool
	goods                           bool     // a pirate is paid for goods as well as components
	bonusAt                         []string // the systems with +1 to the components' roll
	long                            bool     // too many ways to play them all
}

// hsMost is the side with more tracks completed.
func hsMost(side string, r hsRun) bool { return r.wins(side) > r.wins(hsOther(side)) }

// hsAny is a side that completed a track at all.
func hsAny(side string, r hsRun) bool { return r.wins(side) > 0 }

// hsLast is the side that completed the last track.
func hsLast(side string, r hsRun) bool { return len(r.fought) > 0 && r.won(len(r.fought)) == side }

// hsStreakOrMost is two tracks in a row, else the most.
func hsStreakOrMost(side string, r hsRun) bool {
	if r.twoInARow("A") || r.twoInARow("B") {
		return r.twoInARow(side)
	}
	return hsMost(side, r)
}

// hsRow is a row of a brief's Track Table: its track, who attacks, and how many tracks it counts as (0 for 1).
type hsRow struct {
	kind, attacker string
	counts         int
}

// hsTable plays a brief's Track Table: two 1D6 a month, a result rolled again no track, and the sixth track always the one given (nil for no such rule).
func hsTable(r hsRun, months int, rows [6]hsRow, sixth *hsRow) *hsTrack {
	seen := map[int]bool{}
	n, count, k := 0, 0, 0
	for month := 1; month <= months; month++ {
		for range 2 {
			d := r.dice[k]
			k++
			row := rows[d-1]
			if row.kind == "" || seen[d] {
				continue
			}
			seen[d] = true
			count += max(row.counts, 1)
			last := sixth != nil && count >= 6
			if last {
				row = *sixth
			}
			if n == len(r.fought) {
				return &hsTrack{kind: row.kind, month: month, attacker: row.attacker}
			}
			if n++; last {
				return nil
			}
		}
	}
	return nil
}

// hsList is a unit list as the book gives it by track Scale, a Scale beyond the last as the last.
func hsList(scale int, byScale ...[]string) []string { return byScale[min(scale, len(byScale))-1] }
