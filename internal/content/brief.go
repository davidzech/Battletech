package content

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/hotspots"
)

// A hot spot's mission brief (HotSpots.md `brief:`), the part of the book's brief the site plays: which tracks are fought in which months and who attacks,
// some decided by earlier tracks or rolled; who wins the contract; the counts the players keep along the way (components looted, defectors lost); and the
// units a side brings besides its own. Only names, numbers and rules in our words: the books' text stays in the books. The two sides are the hot spot's
// contracts, named by the letter their ids end in (A, B); a hot spot of one contract fights an OpFor, the other side.
//
// Conditions and victory rules are expressions (expr.go) over the tracks so far:
//
//	winner[n]       the side that alone completed track n ("A", "B"; "" when neither or both did, or it isn't fought yet)
//	track[n]        track n's type ("Strike"), "" when it isn't fought yet
//	played          how many tracks have been fought
//	won("A")        how many tracks a side completed
//	wonOf("A", "Strike"), playedOf("Strike")   the same for one type of track
//	scale           the Contract Scale
//	<counter>       a counter's total (the brief's `counters`, by id)
//
// Some hot spots are more than a brief: `special` names Go code of the site's for them (piracy, duels; see Special).

// Brief is a hot spot's mission brief.
type Brief struct {
	// Tracks are its tracks by number (n, from 1), each in a month of the contract; alternatives of one number, each with its `when`, are the book's choice
	// by earlier results: the first whose condition holds is fought, and none when none does.
	Tracks []BriefTrack `yaml:"tracks"`
	// Roll makes the tracks by dice instead (Sun Prairie, Dahar, Lucerne).
	Roll     *BriefRoll     `yaml:"roll"`
	Victory  BriefVictory   `yaml:"victory"`
	Counters []BriefCounter `yaml:"counters"`
	Units    []BriefUnits   `yaml:"units"`
	// Special names the site's own rules for the hot spot: "piracy" (Act of Piracy's target system, payment and Reputation) or "duels" (Game Worlds).
	Special string `yaml:"special"`
	// Reputation is what each side's Reputation changes by as the contract ends, whoever wins it, an expression over the tracks (New Ivaarsen: -1 for the
	// side that destroyed more buildings); by side letter, none for a side left out.
	Reputation map[string]string `yaml:"reputation"`
	reputation map[string]*Expr
	// Systems is a hot spot of no one system's table of them (Act of Piracy's Track Table): rolled 1D6 when the contract is signed, the contract's system.
	Systems []BriefSystem `yaml:"systems"`
	// The Game Worlds' duels: the world's Max Reputation (each point of the command's Reputation up to it adds 10% to a duel's pay) and its own bonus (Xhosa
	// VII's Easter Ice Fights, 0.5).
	MaxReputation int     `yaml:"max_reputation"`
	DuelBonus     float64 `yaml:"duel_bonus"`
	// NoGoods is a piracy paid for its components only, with no Piracy Goods roll (Hinterlands').
	NoGoods bool `yaml:"no_goods"`
}

// BriefTrack is one of a brief's tracks, or one alternative of it.
type BriefTrack struct {
	N     int    `yaml:"n"`
	Month int    `yaml:"month"` // of the contract's own months, from 1
	Track string `yaml:"track"` // its type, as the book names it ("Meeting Engagement", "Bio-Gen Raid")
	// Attacker is the side that attacks: "A", "B", "winner:N" or "loser:N" (of track N), or "choice" (the players decide; the book has a roll or a choice).
	Attacker string `yaml:"attacker"`
	When     string `yaml:"when"`
	// Optional is a track the side may decline, which ends the contract's tracks (Alta Vista's Extraction).
	Optional bool `yaml:"optional"`
	// Skip is a track that may be passed over, and the tracks after it still come (Mississauga's Rail Hub and Aeroplex).
	Skip bool `yaml:"skip"`
	// Scale fixes the track Scale (Melcher's Scale 1 halves); 0 leaves it to the players, up to the Contract Scale.
	Scale int `yaml:"scale"`
	// Carry says no repairs or rearming since the track before it: its damage and ammunition carry over (Pascagoula).
	Carry bool   `yaml:"carry"`
	Note  string `yaml:"note"` // a short note in our words: what is different about it
	// Its mapsheets, when the brief says (BriefMaps).
	BriefMaps `yaml:",inline"`
	// Rolls are the faces of a 1D6 that choose this alternative (Alyina's Raid Table): the die is rolled once per track number, seeded by the contract.
	Rolls []int `yaml:"rolls"`
	when  *Expr
}

// BriefMaps is what a brief says of a track's mapsheets, where it differs from its hot spot's or the contract's terrain: the terrain whose Mapsheet Table the
// track rolls, sheets it must use (taken first, the rest rolled; with sheets_only they are all of them), and a number of sheets that isn't the Scale's.
type BriefMaps struct {
	Terrain    string   `yaml:"terrain" json:"-"`
	Sheets     []string `yaml:"sheets" json:"-"`
	SheetsOnly bool     `yaml:"sheets_only" json:"-"`
	SheetCount int      `yaml:"sheet_count" json:"-"`
}

// BriefRoll is a brief's tracks rolled: in each of its months, per_month rolls of 1D6 on its rows; with unique a row rolled again gives no track. A row's
// counts is how many tracks it counts as (Lucerne's Pursuit and Assault, 2); max ends the tracks at that many, and last is the track that is always the
// last of max (Lucerne's sixth, Bio-Gen Raid). first is the first track, never rolled (Toland's Objective Raid). mods add to each roll by the tracks
// fought before it (Toland, Wotan: +1 or -1 by who won the last); with them the rows are 8, for results 0 to 7, and a track is known only once the
// tracks before it are fought.
type BriefRoll struct {
	Months   []int          `yaml:"months"`
	PerMonth int            `yaml:"per_month"`
	Unique   bool           `yaml:"unique"`
	Rows     []BriefRollRow `yaml:"rows"`
	Max      int            `yaml:"max"`
	Last     *BriefRollRow  `yaml:"last"`
	First    *BriefRollRow  `yaml:"first"`
	Mods     []BriefMod     `yaml:"mods"`
}

// BriefMod is a modifier to a rolled track's die: add when the condition holds over the tracks fought before it.
type BriefMod struct {
	When string `yaml:"when"`
	Add  int    `yaml:"add"`
	when *Expr
}

// BriefRollRow is one row of a brief's track table: its track, who attacks, and how many tracks it counts as (1 when 0); a row with no track is no track.
type BriefRollRow struct {
	Track    string `yaml:"track"`
	Attacker string `yaml:"attacker"`
	Counts   int    `yaml:"counts"`
	Note     string `yaml:"note"`
}

// BriefVictory is who wins the contract. rule is one of:
//
//	any      completing at least one track
//	all      completing every track fought
//	most     completing more tracks than the other side (tie: both, when tie is "both" and each completed one; else no victor)
//	final    completing the last track fought
//	wins     completing `wins` tracks (`ends`: the tracks stop there)
//	streak   nothing but the streak below (Wotan)
//	expr     each side's condition in `sides`
//
// streak (with most) is the book's "two in a row": a side completing that many tracks in a row wins at once, and the tracks stop.
type BriefVictory struct {
	Rule   string            `yaml:"rule"`
	Wins   int               `yaml:"wins"`
	Ends   bool              `yaml:"ends"`
	Streak int               `yaml:"streak"`
	Tie    string            `yaml:"tie"`
	Sides  map[string]string `yaml:"sides"`
	Note   string            `yaml:"note"`
	// Bonus is SP the victor is paid at End contract, an expression over the tracks (Toland: 100 SP per component beyond 8; Mogyorod: 300 SP for all three).
	Bonus string `yaml:"bonus"`
	sides map[string]*Expr
	bonus *Expr
}

// BriefCounter is a count the players keep over the contract, entered when each track is completed (from track `from` on; every track when 0): its
// total is a name in the brief's expressions, and BriefUnits may take it off.
type BriefCounter struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name"`
	From int    `yaml:"from"`
	Max  int    `yaml:"max"` // its most a track (1 for a yes or no); 0 for no limit
}

// BriefUnits are units a side brings to some tracks besides its own: built into the battle on the players' side when the command is that side (or in
// place of its own units, `provided`), else named on the track's page for the OpFor's force.
type BriefUnits struct {
	Name     string `yaml:"name"` // what they are ("Defectors", "Fifth Ghost escorts")
	Side     string `yaml:"side"`
	Tracks   []int  `yaml:"tracks"` // the tracks they are in; every track from `from` when empty
	From     int    `yaml:"from"`
	When     string `yaml:"when"`
	Provided bool   `yaml:"provided"` // they replace the side's own units
	// Units are by track Scale (scale 1, 2, 3 ...; the last for any higher), or per_scale those units for each Scale of the track. A unit whose crew isn't the
	// others' carries its own skills: "BMVindicator_VND7L 4/5".
	ByScale  [][]string `yaml:"by_scale"`
	PerScale []string   `yaml:"per_scale"`
	Gunnery  int        `yaml:"gunnery"`
	Piloting int        `yaml:"piloting"`
	// Less is a counter whose total takes that many of them away (the last first): units lost in earlier tracks.
	Less string `yaml:"less"`
	when *Expr
}

// BriefSystem is one row of a roving hot spot's system table: a star map system, the loot, and the conditions there (our words).
type BriefSystem struct {
	System string `yaml:"system"`
	Planet string `yaml:"planet"` // the world there, when the book names it
	Loot   string `yaml:"loot"`
	OpFor  string `yaml:"opfor"`
	Note   string `yaml:"note"`
	Bonus  int    `yaml:"bonus"` // +1 to the Piracy Components roll there
}

// BriefResult is a track fought, as the schedule and victory read it: the side that took part's results by side letter. Passed is a track passed over
// instead: it keeps its number, with no winner.
type BriefResult struct {
	Track    string
	Passed   bool
	Done     map[string]bool // the sides that completed it
	Counters map[string]int
}

// Scheduled is a track of a contract's schedule, worked out from the brief and the tracks fought so far.
type Scheduled struct {
	N        int       `json:"n"`
	Month    int       `json:"month"`
	Track    string    `json:"track"`              // "" while it is still to be decided
	Role     string    `json:"role"`               // the command's: Attacker, Defender, or "" for the players' choice
	Pending  bool      `json:"pending,omitempty"`  // decided by tracks not fought yet
	Optional bool      `json:"optional,omitempty"` // the command may decline it, ending the tracks
	Skip     bool      `json:"skip,omitempty"`     // it may be passed over
	Passed   bool      `json:"passed,omitempty"`   // and was
	Scale    int       `json:"scale,omitempty"`
	Carry    bool      `json:"carry,omitempty"`
	Note     string    `json:"note,omitempty"`
	Done     bool      `json:"done,omitempty"`
	Maps     BriefMaps `json:"-"`
}

// Other is the other side's letter.
func Other(side string) string {
	if side == "A" {
		return "B"
	}
	return "A"
}

// briefEnv is the expressions' variables for type checking.
func (b *Brief) briefEnv() map[string]any {
	env := map[string]any{
		"winner": []string{}, "track": []string{}, "played": 0, "scale": 0,
		"won": func(string) int { return 0 }, "wonOf": func(string, string) int { return 0 }, "playedOf": func(string) int { return 0 },
	}
	for _, c := range b.Counters {
		env[c.ID] = 0
	}
	return env
}

// vars are the expressions' variables after the tracks fought.
func (b *Brief) vars(results []BriefResult, scale int) map[string]any {
	winner, track := make([]string, len(results)+1), make([]string, len(results)+1)
	counters := map[string]int{}
	for _, c := range b.Counters {
		counters[c.ID] = 0
	}
	for i, r := range results {
		track[i+1] = r.Track
		if r.Done["A"] != r.Done["B"] {
			winner[i+1] = map[bool]string{true: "A", false: "B"}[r.Done["A"]]
		}
		for k, v := range r.Counters {
			if _, ok := counters[k]; ok {
				counters[k] += v
			}
		}
	}
	// The arrays are padded so a condition may name a track not fought yet.
	for len(winner) < 40 {
		winner, track = append(winner, ""), append(track, "")
	}
	wonOf := func(side, kind string) int {
		n := 0
		for _, r := range results {
			if r.Done[side] && (kind == "" || r.Track == kind) {
				n++
			}
		}
		return n
	}
	v := map[string]any{
		"winner": winner, "track": track, "played": len(results), "scale": scale,
		"won": func(side string) int { return wonOf(side, "") }, "wonOf": wonOf,
		"playedOf": func(kind string) int {
			n := 0
			for _, r := range results {
				if r.Track == kind {
					n++
				}
			}
			return n
		},
	}
	for k, n := range counters {
		v[k] = n
	}
	return v
}

// check compiles the brief's expressions and checks its fields, returning what is wrong (for the campaign's problems).
func (b *Brief) check(sides []string) []string {
	var bad []string
	env := b.briefEnv()
	side := func(s, what string) {
		if s == "A" || s == "B" || s == "choice" {
			return
		}
		for _, p := range []string{"winner:", "loser:"} {
			if n, err := strconv.Atoi(strings.TrimPrefix(s, p)); strings.HasPrefix(s, p) && err == nil && n > 0 {
				return
			}
		}
		bad = append(bad, fmt.Sprintf("%s: attacker %q is not A, B, winner:N, loser:N or choice", what, s))
	}
	for i := range b.Tracks {
		t := &b.Tracks[i]
		what := fmt.Sprintf("brief track %d", t.N)
		if t.N < 1 || t.Month < 1 || t.Track == "" {
			bad = append(bad, what+": needs n, month and track")
		}
		side(t.Attacker, what)
		for _, f := range t.Rolls {
			if f < 1 || f > 6 {
				bad = append(bad, what+": rolls are faces of a 1D6")
			}
		}
		if t.When != "" {
			e, err := CompileCondition(t.When, env)
			if err != nil {
				bad = append(bad, fmt.Sprintf("%s: when: %v", what, err))
			}
			t.when = e
		}
	}
	if r := b.Roll; r != nil {
		rows := 6
		if len(r.Mods) > 0 {
			rows = 8
		}
		if len(b.Tracks) > 0 || len(r.Rows) != rows || len(r.Months) == 0 || r.PerMonth < 1 {
			bad = append(bad, fmt.Sprintf("brief roll: needs %d rows, months and per_month, and no tracks", rows))
		}
		for i := range r.Mods {
			e, err := CompileCondition(r.Mods[i].When, env)
			if err != nil {
				bad = append(bad, fmt.Sprintf("brief roll mod %d: %v", i+1, err))
			}
			r.Mods[i].when = e
		}
		if r.First != nil {
			side(r.First.Attacker, "brief roll first")
		}
		for i, row := range r.Rows {
			if row.Track != "" {
				side(row.Attacker, fmt.Sprintf("brief roll row %d", i+1))
			}
		}
		if r.Last != nil {
			side(r.Last.Attacker, "brief roll last")
		}
	}
	v := &b.Victory
	switch v.Rule {
	case "any", "all", "most", "final":
	case "streak":
		if v.Streak < 2 {
			bad = append(bad, "brief victory streak: needs streak")
		}
	case "wins":
		if v.Wins < 1 {
			bad = append(bad, "brief victory wins: needs wins")
		}
	case "expr":
		v.sides = map[string]*Expr{}
		for _, s := range []string{"A", "B"} { // the other side's too: a hot spot of one contract still says when the OpFor wins
			src, ok := v.Sides[s]
			if !ok {
				if slices.Contains(sides, s) {
					bad = append(bad, "brief victory: no condition for side "+s)
				}
				continue
			}
			e, err := CompileCondition(src, env)
			if err != nil {
				bad = append(bad, fmt.Sprintf("brief victory %s: %v", s, err))
			}
			v.sides[s] = e
		}
	default:
		bad = append(bad, fmt.Sprintf("brief victory rule %q is not any, all, most, final, wins, streak or expr", v.Rule))
	}
	if v.Bonus != "" {
		e, err := CompileAmount(v.Bonus, env)
		if err != nil {
			bad = append(bad, fmt.Sprintf("brief victory bonus: %v", err))
		}
		v.bonus = e
	}
	b.reputation = map[string]*Expr{}
	for s, src := range b.Reputation {
		e, err := CompileAmount(src, env)
		if err != nil || (s != "A" && s != "B") {
			bad = append(bad, fmt.Sprintf("brief reputation %s: %v", s, err))
		}
		b.reputation[s] = e
	}
	if v.Tie != "" && v.Tie != "both" {
		bad = append(bad, "brief victory tie is only both")
	}
	seen := map[string]bool{}
	for _, c := range b.Counters {
		if !hotSpotID.MatchString(c.ID) || seen[c.ID] || c.Name == "" || env[c.ID] != 0 {
			bad = append(bad, fmt.Sprintf("brief counter %q: needs a unique snake_case id and a name", c.ID))
		}
		seen[c.ID] = true
	}
	for i := range b.Units {
		u := &b.Units[i]
		what := "brief units " + u.Name
		if u.Name == "" || (u.Side != "A" && u.Side != "B") || (len(u.ByScale) == 0) == (len(u.PerScale) == 0) {
			bad = append(bad, what+": needs a name, side A or B, and by_scale or per_scale")
		}
		for _, list := range append(slices.Clone(u.ByScale), u.PerScale) {
			for _, id := range list {
				if _, ok := catalog.ByName(u.unit(id).Unit); !ok {
					bad = append(bad, fmt.Sprintf("%s: %s is not in the catalog", what, id))
				}
			}
		}
		if u.Less != "" && !seen[u.Less] {
			bad = append(bad, what+": less names no counter")
		}
		if u.When != "" {
			e, err := CompileCondition(u.When, env)
			if err != nil {
				bad = append(bad, fmt.Sprintf("%s: when: %v", what, err))
			}
			u.when = e
		}
	}
	switch b.Special {
	case "", SpecialDuels:
	case SpecialPiracy:
		if len(b.Systems) != 6 {
			bad = append(bad, "brief: piracy needs its 6 systems")
		}
	default:
		bad = append(bad, fmt.Sprintf("brief special %q is not piracy or duels", b.Special))
	}
	return bad
}

// The special hot spots' names (Brief.Special).
const (
	SpecialPiracy = "piracy"
	SpecialDuels  = "duels"
)

// role is the command's role in a track that attacker attacks, after the tracks fought.
func role(attacker, side string, results []BriefResult) string {
	who := attacker
	for _, p := range []string{"winner:", "loser:"} {
		if !strings.HasPrefix(attacker, p) {
			continue
		}
		n, _ := strconv.Atoi(strings.TrimPrefix(attacker, p))
		who = ""
		if n <= len(results) {
			r := results[n-1]
			if r.Done["A"] != r.Done["B"] {
				who = map[bool]string{true: "A", false: "B"}[r.Done["A"]]
				if p == "loser:" {
					who = Other(who)
				}
			}
		}
	}
	switch who {
	case "":
		return ""
	case "choice":
		return ""
	case side:
		return hotspots.Attacker
	}
	return hotspots.Defender
}

// Schedule is a contract's tracks for the command's side, after the tracks fought so far (results, in order): those fought, then those to come, a track
// decided by tracks not fought yet pending. seed rolls a rolled brief's tracks (the same for the contract every time). Once the victory is decided early
// (a streak, or wins that end it), no more tracks come.
func (b *Brief) Schedule(side string, results []BriefResult, scale int, seed uint64) []Scheduled {
	var out []Scheduled
	if b.Roll != nil {
		rows, pending := b.rolled(seed, results, scale)
		for i, row := range rows {
			out = append(out, Scheduled{N: i + 1, Month: row.month, Track: row.Track, Role: role(row.Attacker, side, results), Note: row.Note})
		}
		for _, m := range pending {
			out = append(out, Scheduled{Month: m, Pending: true})
		}
	} else {
		ns := []int{}
		for _, t := range b.Tracks {
			if !slices.Contains(ns, t.N) {
				ns = append(ns, t.N)
			}
		}
		slices.Sort(ns)
		vars := b.vars(results, scale)
		for _, n := range ns {
			var alts []BriefTrack
			for _, t := range b.Tracks {
				if t.N == n {
					alts = append(alts, t)
				}
			}
			decided := len(out) <= len(results) // every track before it is fought (or isn't one, none of its alternatives holding)
			if !decided && (len(alts) > 1 && alts[0].Rolls == nil || alts[0].when != nil || strings.Contains(alts[0].Attacker, ":")) {
				out = append(out, Scheduled{N: n, Month: alts[0].Month, Pending: true, Optional: alts[0].Optional})
				continue
			}
			face := TrackDie(seed, n)
			for _, t := range alts {
				if len(t.Rolls) > 0 && !slices.Contains(t.Rolls, face) {
					continue
				}
				if t.when != nil {
					if ok, _ := t.when.Holds(vars); !ok {
						continue
					}
				}
				out = append(out, Scheduled{N: n, Month: t.Month, Track: t.Track, Role: role(t.Attacker, side, results), Optional: t.Optional, Skip: t.Skip, Scale: t.Scale,
					Carry: t.Carry, Note: t.Note, Maps: t.BriefMaps})
				break
			}
		}
	}
	// Renumbered in order, as they are fought (a track no alternative of which holds isn't fought).
	for i := range out {
		out[i].N = i + 1
		out[i].Done = i < len(results)
		if out[i].Done && results[i].Track != "" {
			out[i].Track = results[i].Track
		}
		out[i].Passed = out[i].Done && results[i].Passed
	}
	if b.endedEarly(results) && len(out) > len(results) {
		out = out[:len(results)]
	}
	return out
}

type rolledRow struct {
	BriefRollRow
	month int
}

// BriefDice rolls a contract's Track Table dice in order, 1D6 each time it is called, the same for the contract every time.
func BriefDice(seed uint64) func() int {
	d := rand.New(rand.NewPCG(seed, seed^0x9b05688c2b3e6c1f))
	return func() int { return d.IntN(6) + 1 }
}

// TrackDie is the 1D6 that chooses among a fixed track's rolled alternatives, the same for the contract every time.
func TrackDie(seed uint64, n int) int {
	return rand.New(rand.NewPCG(seed^uint64(n)*0x9e3779b97f4a7c15, seed)).IntN(6) + 1
}

// rolled is a rolled brief's tracks for a seed, after the tracks fought; with mods, the tracks after the next one to fight can't be known yet: pending are
// the months of those still to come (one each).
func (b *Brief) rolled(seed uint64, results []BriefResult, scale int) (out []rolledRow, pending []int) {
	r := b.Roll
	roll := BriefDice(seed)
	used := map[int]bool{}
	count := 0
	first := r.First
	for _, m := range r.Months {
		for range r.PerMonth {
			if r.Max > 0 && count >= r.Max {
				return out, pending
			}
			if first != nil {
				out = append(out, rolledRow{*first, m})
				count++
				first = nil
				continue
			}
			die := roll()
			i := die - 1
			if len(r.Mods) > 0 {
				if len(out) > len(results) { // the tracks before it aren't all fought
					pending = append(pending, m)
					count++
					continue
				}
				vars := b.vars(results[:len(out)], scale)
				for _, mod := range r.Mods {
					if ok, _ := mod.when.Holds(vars); ok {
						die += mod.Add
					}
				}
				i = min(max(die, 0), 7)
			}
			if r.Unique && used[i] {
				continue
			}
			used[i] = true
			row := r.Rows[i]
			if row.Track == "" {
				continue
			}
			if r.Last != nil && r.Max > 0 && count+max(row.Counts, 1) >= r.Max { // the track that is always the last
				row = *r.Last
				out = append(out, rolledRow{row, m})
				return out, pending
			}
			count += max(row.Counts, 1)
			out = append(out, rolledRow{row, m})
		}
	}
	return out, pending
}

// endedEarly reports whether a side has won already in a way that stops the tracks: a streak, or wins that end it.
func (b *Brief) endedEarly(results []BriefResult) bool {
	v := b.Victory
	for _, s := range []string{"A", "B"} {
		if v.Streak > 0 && streak(results, s) >= v.Streak {
			return true
		}
		if v.Rule == "wins" && v.Ends && wins(results, s) >= v.Wins {
			return true
		}
	}
	return false
}

func wins(results []BriefResult, side string) int {
	n := 0
	for _, r := range results {
		if r.Done[side] {
			n++
		}
	}
	return n
}

// streak is the most tracks in a row a side completed.
func streak(results []BriefResult, side string) int {
	best, run := 0, 0
	for _, r := range results {
		if r.Done[side] {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}

// Victorious reports whether a side wins the contract after the tracks fought (and the rule's note, for the dialog).
func (b *Brief) Victorious(side string, results []BriefResult, scale int) bool {
	v, other := b.Victory, Other(side)
	if v.Streak > 0 {
		if streak(results, side) >= v.Streak {
			return true
		}
		if streak(results, other) >= v.Streak {
			return false
		}
	}
	us, them := wins(results, side), wins(results, other)
	switch v.Rule {
	case "any":
		return us > 0
	case "all":
		return len(results) > 0 && us == len(results)
	case "most":
		return us > them || (v.Tie == "both" && us == them && us > 0)
	case "final":
		return len(results) > 0 && results[len(results)-1].Done[side]
	case "wins":
		return us >= v.Wins
	case "expr":
		if e := v.sides[side]; e != nil {
			ok, _ := e.Holds(b.vars(results, scale))
			return ok
		}
	}
	return false
}

// VictoryBonus is the SP the brief pays the victor at End contract, after the tracks fought (0 when it pays none).
func (b *Brief) VictoryBonus(results []BriefResult, scale int) int {
	if b.Victory.bonus == nil {
		return 0
	}
	n, err := b.Victory.bonus.Number(b.vars(results, scale))
	if err != nil {
		return 0
	}
	return max(roundInt(n), 0)
}

// ReputationChange is what a side's Reputation changes by as the contract ends, whoever wins it (0 for most briefs).
func (b *Brief) ReputationChange(side string, results []BriefResult, scale int) int {
	e := b.reputation[side]
	if e == nil {
		return 0
	}
	n, err := e.Number(b.vars(results, scale))
	if err != nil {
		return 0
	}
	return roundInt(n)
}

// Allies are the units a side brings to track n (counted from 1) besides its own, after the tracks fought before it, at a track Scale; provided reports
// that they replace the side's own units.
func (b *Brief) Allies(side string, n int, results []BriefResult, scale, trackScale int) (units []BriefUnit, provided bool) {
	vars := b.vars(results, scale)
	for _, u := range b.Units {
		if u.Side != side {
			continue
		}
		if len(u.Tracks) > 0 && !slices.Contains(u.Tracks, n) || len(u.Tracks) == 0 && n < u.From {
			continue
		}
		if u.when != nil {
			if ok, _ := u.when.Holds(vars); !ok {
				continue
			}
		}
		var list []string
		if len(u.ByScale) > 0 {
			list = u.ByScale[min(max(trackScale, 1), len(u.ByScale))-1]
		} else {
			for range max(trackScale, 1) {
				list = append(list, u.PerScale...)
			}
		}
		if u.Less != "" {
			lost, _ := vars[u.Less].(int)
			list = list[:max(len(list)-lost, 0)]
		}
		for _, id := range list {
			units = append(units, u.unit(id))
		}
		provided = provided || u.Provided
	}
	return units, provided
}

// unit is one of the brief's units as listed: its catalog name, with skills of its own when it has them ("BMVindicator_VND7L 4/5").
func (u BriefUnits) unit(listed string) BriefUnit {
	out := BriefUnit{Group: u.Name, Unit: listed, Gunnery: u.Gunnery, Piloting: u.Piloting}
	if name, skills, ok := strings.Cut(listed, " "); ok {
		if _, err := fmt.Sscanf(skills, "%d/%d", &out.Gunnery, &out.Piloting); err == nil {
			out.Unit = name
		}
	}
	return out
}

// BriefUnit is one unit a brief adds to a track.
type BriefUnit struct {
	Group             string
	Unit              string
	Gunnery, Piloting int
	Pilot             string // a temporary hire's name ("" for a brief's units)
	Edge              int
}

// CountersFor are the counters asked when track n (from 1) is completed.
func (b *Brief) CountersFor(n int) []BriefCounter {
	var out []BriefCounter
	for _, c := range b.Counters {
		if n >= c.From {
			out = append(out, c)
		}
	}
	return out
}

// SystemRoll is a roving hot spot's system for a contract, from a seed: its row (from 0) and the 1D6 rolled.
func (b *Brief) SystemRoll(seed uint64) (int, BriefSystem) {
	if len(b.Systems) == 0 {
		return 0, BriefSystem{}
	}
	d := rand.New(rand.NewPCG(seed, seed^0x1f83d9abfb41bd6b))
	i := d.IntN(len(b.Systems))
	return i + 1, b.Systems[i]
}
