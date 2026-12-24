package site

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/storage"
)

// A contract in force is guided through its tracks: a hot spot's brief, or a random contract's tracks as rolled at signing, say which track comes next, in
// which month, its type and the command's role. The contract card then offers one step at a time: Travel while under way, Prepare track (only the OpFor's
// MekBay link asked) when a track can be fought this month, Next month only when none can, and Complete contract once the tracks are over (the months left
// paid, the victory the brief's). A contract with neither (a random contract of a type the tables don't cover, or from before) isn't guided: its card keeps
// Next month and End contract.

// guideTrack is the next track of a guided contract.
type guideTrack struct {
	N        int    `json:"n"`     // its number within the contract, from 1
	Month    int    `json:"month"` // the contract month it falls in, from 1 (travel months not counted)
	Type     string `json:"type"`
	Role     string `json:"role"`            // the command's: Attacker, Defender, or "" (its choice, a duel)
	Scale    int    `json:"scale,omitempty"` // a fixed Scale (the brief's, a duel's 1); 0 for any up to the Contract Scale
	Optional bool   `json:"optional,omitempty"`
	Skip     bool   `json:"skip,omitempty"` // it may be passed over (passTrack)
	Note     string `json:"note,omitempty"`
}

// contractGuide is where a guided contract stands.
type contractGuide struct {
	Next *guideTrack `json:"next,omitempty"` // the next track, nil once the tracks are over
	// Now is whether the next track can be fought this month (its month has come); Over whether the contract may be completed (no track left, or only one
	// the command may decline).
	Now  bool `json:"now"`
	Over bool `json:"over"`
	// Victory is whether completing it now is a victory, when the brief says (Known); a random contract's victory isn't the books' to say: the players say.
	Victory bool `json:"victory"`
	Known   bool `json:"known"`
	// MonthsLeft are its months not paid yet, which completing it pays.
	MonthsLeft int `json:"monthsLeft"`
	// Complications are the next track's Command Complications rolls (nil when it has none): the command's own are rolled in the Prepare track wizard, the
	// OpFor's are made here, the same every time for the track.
	Complications *guideComplications `json:"complications,omitempty"`
}

// guideComplications are a track's complications and the OpFor's rolls already made (each the dice's total, before the modifier).
type guideComplications struct {
	content.ComplicationRolls
	// The OpFor's rolls: its dice and modifier come from the Command rights of its terms (the hot spot's other side's, else the standard terms'), each roll
	// the dice's total, before the modifier.
	OpForCommand  string `json:"opforCommand,omitempty"`
	OpForDice     string `json:"opforDice,omitempty"`
	OpForModifier int    `json:"opforModifier,omitempty"`
	OpForRolls    []int  `json:"opforRolls,omitempty"`
	// The table's rows the rolls are looked up in, for each side (distilled, in Complications.md).
	Table      []content.ComplicationRow `json:"table,omitempty"`
	OpForTable []content.ComplicationRow `json:"opforTable,omitempty"`
}

// complicationsFor is a track's complications for a contract: its hot spot's, else the random contracts'.
func complicationsFor(playthroughID string, c *content.Campaign, ct storage.Contract, kind string, num int) (*guideComplications, bool) {
	command := ct.Terms.Label(hotspots.Command)
	// The OpFor rolls under its own Command rights: the other side's terms of the hot spot, else the standard terms' (House).
	g := &guideComplications{OpForCommand: "House"}
	tableID, mySide, theirSide := "random", "", ""
	var op hotspots.Complications
	if h, mine, ok := c.HotSpotContractByID(ct.Offer); ok {
		tableID, mySide = h.ID, mine.Side
		if other, has := h.OtherSide(ct.Offer); has {
			theirSide, g.OpForCommand = other.Side, other.Terms.Label(hotspots.Command)
		}
		var roll hotspots.Complications
		roll, g.You, g.Note = h.Rolls(mine.Letter(), command, kind)
		g.Dice, g.Modifier = roll.Dice, roll.Modifier
		op, g.OpFor, _ = h.Rolls(content.Other(mine.Letter()), g.OpForCommand, kind)
		if h.Complications != nil && h.Complications.Once {
			g.OpFor = 0
		}
		if g.You == 0 && g.OpFor == 0 {
			return nil, false
		}
	} else {
		g.ComplicationRolls, op = content.RandomRolls(command), hotspots.RandomComplications(g.OpForCommand)
	}
	g.Table = c.ComplicationTableFor(tableID, mySide)
	g.OpForTable = c.ComplicationTableFor(tableID, theirSide)
	if g.OpFor == 0 {
		return g, true
	}
	g.OpForDice, g.OpForModifier = op.Dice, op.Modifier
	seed := hotspots.Seed(playthroughID, c.Key, ct.Offer, strconv.Itoa(ct.Seq), strconv.Itoa(num), "opfor-complications")
	d := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	faces := 1
	if op.Dice == "2D6" {
		faces = 2
	}
	for range g.OpFor {
		total := 0
		for range faces {
			total += 1 + d.IntN(6)
		}
		g.OpForRolls = append(g.OpForRolls, total)
	}
	return g, true
}

// guideFor is a contract's guide; false when it isn't guided. all are the command's tracks.
func guideFor(playthroughID string, c *content.Campaign, ct storage.Contract, all []storage.Track) (contractGuide, bool) {
	g := contractGuide{MonthsLeft: ct.MonthsLeft()}
	now := ct.MonthsPaid - ct.Travel
	if sched, ok := contractSchedule(playthroughID, c, ct, all); ok {
		if next, has := nextScheduled(sched); has && !next.Pending {
			g.Next = &guideTrack{N: next.N, Month: next.Month, Type: next.Track, Role: next.Role, Scale: next.Scale, Optional: next.Optional, Skip: next.Skip, Note: next.Note}
			if h, _, _ := contractBrief(c, ct); h.Brief.Special == content.SpecialDuels {
				g.Next.Scale = 1
			}
		}
		g.Victory, _, g.Known = briefVictory(c, ct, all)
	} else if ct.TracksRolled {
		rolled := slices.Clone(ct.Tracks)
		slices.SortStableFunc(rolled, func(a, b hotspots.Track) int { return cmp.Compare(a.Month, b.Month) })
		fought := 0
		for _, t := range all {
			if t.Seq == ct.Seq && t.Status == storage.TrackCompleted {
				fought++
			}
		}
		if fought < len(rolled) {
			t := rolled[fought]
			g.Next = &guideTrack{N: fought + 1, Month: t.Month, Type: t.Type, Role: t.Role}
		}
	} else {
		return contractGuide{}, false
	}
	if g.Next != nil {
		num := 1
		for _, t := range all {
			if t.Seq == ct.Seq {
				num++
			}
		}
		g.Complications, _ = complicationsFor(playthroughID, c, ct, g.Next.Type, num)
	}
	g.Now = g.Next != nil && !ct.Travelling() && g.Next.Month <= now
	g.Over = g.Next == nil || g.Next.Optional && g.Next.Month <= now
	return g, true
}

// guideRefusal says why a guided contract may not move on a month now ("" when it may): a track can be fought this month, or the tracks are over and the
// contract is to be completed.
func guideRefusal(g contractGuide, ct storage.Contract) string {
	switch {
	case ct.Travelling():
		return ""
	case g.Now && g.Next.Skip:
		return fmt.Sprintf("Track %d, %s, may be fought this month: prepare it or pass it over first.", g.Next.N, g.Next.Type)
	case g.Now && !g.Next.Optional:
		return fmt.Sprintf("Track %d, %s, is to be fought this month: prepare it first.", g.Next.N, g.Next.Type)
	case g.Over:
		return ct.Name + "'s tracks are over: complete the contract."
	}
	return ""
}

// guidedMonth says why the command's guided contract may not move on a month by itself now ("" when it may, or isn't under a guided contract).
func (s *Server) guidedMonth(ctx context.Context, playthroughID string, c *content.Campaign) (string, error) {
	st, err := s.store.HotSpots(ctx, playthroughID, c.Key)
	if err != nil {
		return "", err
	}
	ct, ok := activeContract(st)
	if !ok {
		return "", nil
	}
	g, ok := guideFor(playthroughID, c, ct, st.Tracks)
	if !ok {
		return "", nil
	}
	return guideRefusal(g, ct), nil
}

// trackComplications are the Command Complications rolled for a prepared track, as stored (JSON in the track's complications column): the dice of a roll
// and its modifier, each roll the command made and each the OpFor's (the dice's totals, before the modifier).
type trackComplications struct {
	Dice     string `json:"dice"`
	Modifier int    `json:"modifier"`
	You      []int  `json:"you"`
	// The OpFor's own dice and modifier (its Command rights are the other side's), and its rolls.
	OpForDice     string `json:"opforDice,omitempty"`
	OpForModifier int    `json:"opforModifier,omitempty"`
	OpFor         []int  `json:"opfor,omitempty"`
}

// readComplications reads a track's stored complications; nil when it has none.
func readComplications(stored string) *trackComplications {
	if stored == "" {
		return nil
	}
	var tc trackComplications
	if json.Unmarshal([]byte(stored), &tc) != nil {
		return nil
	}
	return &tc
}

// Text is the rolls as a line for the page and the History: "You 4 (6 with +2), OpFor 3 (5)".
func (tc trackComplications) Text() string {
	with := func(rolls []int, mod int) string {
		var parts []string
		for _, n := range rolls {
			p := strconv.Itoa(n)
			if mod != 0 {
				p += fmt.Sprintf(" (%d with %+d)", n+mod, mod)
			}
			parts = append(parts, p)
		}
		return strings.Join(parts, ", ")
	}
	switch {
	case len(tc.OpFor) == 0:
		return "you rolled " + with(tc.You, tc.Modifier)
	case len(tc.You) == 0:
		return "the OpFor rolled " + with(tc.OpFor, tc.OpForModifier)
	}
	return "you rolled " + with(tc.You, tc.Modifier) + "; the OpFor " + with(tc.OpFor, tc.OpForModifier)
}

// planComplications checks the command's rolls a guided contract's next track asks for (the form's roll_you values, each the dice's total) and answers the
// track's complications to store with the OpFor's made for it; "" with a message when the rolls are wrong, and "" with none when the track rolls none.
func planComplications(playthroughID string, c *content.Campaign, ct storage.Contract, all []storage.Track, kind string, you []string) (string, string) {
	g, guided := guideFor(playthroughID, c, ct, all)
	if !guided || g.Complications == nil {
		return "", ""
	}
	want := g.Complications
	if len(you) != want.You {
		return "", fmt.Sprintf("Roll the Command Complications first: %d roll%s.", want.You, map[bool]string{true: "", false: "s"}[want.You == 1])
	}
	lo, hi := 1, 6
	if want.Dice == "2D6" {
		lo, hi = 2, 12
	}
	tc := trackComplications{Dice: want.Dice, Modifier: want.Modifier, OpForDice: want.OpForDice, OpForModifier: want.OpForModifier, OpFor: want.OpForRolls}
	for _, v := range you {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < lo || n > hi {
			return "", fmt.Sprintf("A %s roll is %d to %d.", want.Dice, lo, hi)
		}
		tc.You = append(tc.You, n)
	}
	b, _ := json.Marshal(tc)
	return string(b), ""
}

// complicationResult is one Command Complications roll with its effect, for the track page.
type complicationResult struct {
	Who   string
	Total int // the roll with the modifier
	Text  string
	None  bool
}

// complicationResults looks each stored roll up in the contract's distilled table.
func complicationResults(c *content.Campaign, ct storage.Contract, tc *trackComplications) []complicationResult {
	tableID, mySide, theirSide := "random", "", ""
	if h, mine, ok := c.HotSpotContractByID(ct.Offer); ok {
		tableID, mySide = h.ID, mine.Side
		if other, has := h.OtherSide(ct.Offer); has {
			theirSide = other.Side
		}
	}
	look := func(rows []content.ComplicationRow, total int) string {
		var found *content.ComplicationRow
		for i, r := range rows {
			if total >= r.From && (r.To == 0 || total <= r.To) {
				found = &rows[i]
			}
		}
		if found == nil && len(rows) > 0 {
			found = &rows[len(rows)-1]
			if total < rows[0].From {
				found = &rows[0]
			}
		}
		if found == nil {
			return ""
		}
		return found.Text
	}
	var out []complicationResult
	add := func(who string, rolls []int, mod int, rows []content.ComplicationRow) {
		for _, n := range rolls {
			text := look(rows, n+mod)
			out = append(out, complicationResult{Who: who, Total: n + mod, Text: text, None: strings.HasPrefix(text, "No complication")})
		}
	}
	add("You", tc.You, tc.Modifier, c.ComplicationTableFor(tableID, mySide))
	add("OpFor", tc.OpFor, tc.OpForModifier, c.ComplicationTableFor(tableID, theirSide))
	return out
}
