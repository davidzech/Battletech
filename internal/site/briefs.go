package site

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/storage"
)

// A hot spot contract's mission brief in play (content/brief.go): its schedule after the tracks fought, the victory it proposes at End contract, the units a
// track adds, the counts its tracks record, and the special hot spots' rules: Act of Piracy's rolled system, payment and Reputation roll, and the Game
// Worlds' duels.

// contractBrief is a contract's hot spot, its brief and the command's side in it; false for a random contract, or a hot spot without a brief.
func contractBrief(c *content.Campaign, ct storage.Contract) (content.HotSpot, string, bool) {
	h, hc, ok := c.HotSpotContractByID(ct.Offer)
	if !ok || h.Brief == nil {
		return content.HotSpot{}, "", false
	}
	return h, hc.Letter(), true
}

// contractTracks are a contract's completed tracks, oldest first, with their results.
func contractTracks(ct storage.Contract, all []storage.Track) ([]storage.Track, []trackResult) {
	var done []storage.Track
	for _, t := range all {
		if t.Seq == ct.Seq && t.Status == storage.TrackCompleted {
			done = append(done, t)
		}
	}
	slices.SortFunc(done, func(a, b storage.Track) int { return a.Num - b.Num })
	res := make([]trackResult, len(done))
	for i, t := range done {
		_ = json.Unmarshal([]byte(t.Result), &res[i])
	}
	return done, res
}

// briefResults are a contract's completed tracks as its brief reads them: the command's side completed a track it succeeded in, the other side one whose
// OpFor succeeded.
func briefResults(side string, ct storage.Contract, all []storage.Track) []content.BriefResult {
	done, res := contractTracks(ct, all)
	out := make([]content.BriefResult, len(done))
	for i, t := range done {
		r := res[i]
		out[i] = content.BriefResult{Track: t.Kind, Passed: r.Result == trackPassed, Counters: r.Counters,
			Done: map[string]bool{side: r.Result == hotspots.TrackSuccessful || r.Result == hotspots.TrackAll, content.Other(side): r.OpForWon}}
	}
	return out
}

// briefSeed rolls a contract's tracks when its brief rolls them: the same every time for the contract.
func briefSeed(playthroughID string, c *content.Campaign, ct storage.Contract) uint64 {
	return hotspots.Seed(playthroughID, c.Key, ct.Offer, strconv.Itoa(ct.Seq), "brief")
}

// contractSchedule is a hot spot contract's schedule after its tracks fought; false when it has no brief.
func contractSchedule(playthroughID string, c *content.Campaign, ct storage.Contract, all []storage.Track) ([]content.Scheduled, bool) {
	h, side, ok := contractBrief(c, ct)
	if !ok {
		return nil, false
	}
	return h.Brief.Schedule(side, briefResults(side, ct, all), ct.Scale, briefSeed(playthroughID, c, ct)), true
}

// nextScheduled is the first track of the schedule not fought yet, if any.
func nextScheduled(s []content.Scheduled) (content.Scheduled, bool) {
	for _, t := range s {
		if !t.Done {
			return t, true
		}
	}
	return content.Scheduled{}, false
}

// scheduleViews are a schedule's tracks for the contract card, by the campaign month each falls in.
func scheduleViews(ct storage.Contract, s []content.Scheduled) []trackView {
	now := ct.MonthsPaid - ct.Travel
	next, hasNext := nextScheduled(s)
	out := []trackView{}
	for _, t := range s {
		out = append(out, trackView{Month: content.MonthLabel(ct.SignedMonth + ct.Travel + t.Month - 1), Type: t.Track, Role: t.Role, N: t.N,
			Now: ct.Active() && t.Month == now, Past: t.Month < now, Pending: t.Pending, Optional: t.Optional, Skip: t.Skip, Passed: t.Passed, Note: t.Note, Done: t.Done, Scale: t.Scale,
			Carry: t.Carry, Next: ct.Active() && hasNext && t.N == next.N && t.Month <= now})
	}
	return out
}

// briefDue is how many of a contract's scheduled tracks up to its current month aren't fought (a track the command may decline isn't due).
func briefDue(ct storage.Contract, s []content.Scheduled) int {
	n := 0
	for _, t := range s {
		if !t.Done && !t.Optional && t.Month <= ct.MonthsPaid-ct.Travel {
			n++
		}
	}
	return n
}

// briefVictory is whether the command's side wins its contract by the brief, after the tracks fought; ok false without a brief.
func briefVictory(c *content.Campaign, ct storage.Contract, all []storage.Track) (won bool, note string, ok bool) {
	h, side, ok := contractBrief(c, ct)
	if !ok {
		return false, "", false
	}
	return h.Brief.Victorious(side, briefResults(side, ct, all), ct.Scale), h.Brief.Victory.Note, true
}

// briefUnits are the units a contract's next track adds on the command's side (built into the battle, or provided in place of its hangar) and on the other
// (named on the page for the OpFor's force), at the track's Scale.
func briefUnits(c *content.Campaign, ct storage.Contract, all []storage.Track, trackScale int) (ours []content.BriefUnit, provided bool, theirs []content.BriefUnit) {
	h, side, ok := contractBrief(c, ct)
	if !ok {
		return nil, false, nil
	}
	results := briefResults(side, ct, all)
	n := len(results) + 1
	ours, provided = h.Brief.Allies(side, n, results, ct.Scale, trackScale)
	theirs, _ = h.Brief.Allies(content.Other(side), n, results, ct.Scale, trackScale)
	return ours, provided, theirs
}

// --- Act of Piracy ---

// piracySystem is a roving hot spot's system for an offer in a month: the 1D6 rolled and its row (Act of Piracy rolls it as the contract is taken; the site
// rolls it with the month, so the card shows where it goes).
func piracySystem(playthroughID string, c *content.Campaign, h content.HotSpot, month int) (int, content.BriefSystem) {
	return h.Brief.SystemRoll(hotspots.Seed(playthroughID, c.Key, h.ID, "system", strconv.Itoa(month)))
}

// systemRow is a roving hot spot's row for the system a contract went to.
func systemRow(h content.HotSpot, system string) (content.BriefSystem, bool) {
	for _, s := range h.Brief.Systems {
		if s.System == system {
			return s, true
		}
	}
	return content.BriefSystem{}, false
}

// piracyEnd is a pirate's payment and Reputation roll at the end of an Act of Piracy (hotspots.PiracyPayment, PiracyReputation), and its history text.
func piracyEnd(playthroughID string, c *content.Campaign, ct storage.Contract, all []storage.Track, victory bool) (pay, reputation int, text string) {
	h, side, ok := contractBrief(c, ct)
	if !ok || h.Brief.Special != content.SpecialPiracy || side != "A" {
		return 0, 0, ""
	}
	components := 0
	for _, r := range briefResults(side, ct, all) {
		components += r.Counters["components"]
	}
	row, _ := systemRow(h, ct.Destination)
	seed := hotspots.Seed(playthroughID, c.Key, ct.Offer, strconv.Itoa(ct.Seq), "piracy")
	p := hotspots.PiracyPayment(seed, ct.Scale, components, row.Bonus)
	if h.Brief.NoGoods { // Hinterlands' piracy: the components only
		p.GoodsRoll, p.Goods = 0, 0
	}
	rep := hotspots.PiracyReputation(seed, p.Total(), victory)
	text = fmt.Sprintf(" Piracy payment: goods rolled %d, %s SP; %d components at %s SP (rolled %d), %s SP.", p.GoodsRoll, format.Commas(p.Goods), components,
		format.Commas(p.PerComponent), p.ComponentRoll, format.Commas(p.Components))
	if h.Brief.NoGoods {
		text = fmt.Sprintf(" Piracy payment: %d components at %s SP (rolled %d), %s SP.", components, format.Commas(p.PerComponent), p.ComponentRoll,
			format.Commas(p.Components))
	}
	if rep.Loss > 0 {
		text += fmt.Sprintf(" Word got out (rolled %d against %d+): Reputation −%d.", rep.Roll, rep.Target, rep.Loss)
	} else {
		text += fmt.Sprintf(" The piracy stayed unknown (rolled %d against %d+).", rep.Roll, rep.Target)
	}
	return p.Total(), -rep.Loss, text
}

// defersMaintenance reports whether a contract's maintenance waits for its end: Act of Piracy's pirates (Draconis Reach p. 125; Hinterlands' too, Draconis
// Reach superseding it).
func defersMaintenance(c *content.Campaign, ct storage.Contract) bool {
	h, side, ok := contractBrief(c, ct)
	return ok && h.Brief.Special == content.SpecialPiracy && side == "A"
}

// --- The Game Worlds' duels ---

// duelPay is a duel's combat pay: its VP as SP, plus 10% for each point of the command's Reputation up to the world's Max Reputation, plus the world's own
// bonus (Xhosa VII's 50%), rounded down.
func duelPay(b *content.Brief, vp, reputation int) int {
	f := 1 + 0.1*float64(min(max(reputation, 0), b.MaxReputation)) + b.DuelBonus
	return int(math.Floor(float64(vp) * f))
}

// duelTrophy is the Game Worlds' tournament trophy for a victory of the three months: the standard combat pay times the class of the duels won (the highest).
func duelTrophy(ct storage.Contract, all []storage.Track) int {
	_, res := contractTracks(ct, all)
	class := 0
	for _, r := range res {
		if r.Result == hotspots.TrackSuccessful || r.Result == hotspots.TrackAll {
			class = max(class, r.Counters["class"])
		}
	}
	return hotspots.CombatPay(hotspots.TrackSuccessful, 1, false) * class
}

// briefView puts a hot spot contract's schedule, and the victory its brief gives so far, on its card.
func briefView(v *contractView, playthroughID string, c *content.Campaign, ct storage.Contract, all []storage.Track) {
	sched, ok := contractSchedule(playthroughID, c, ct, all)
	if !ok {
		return
	}
	v.Tracks, v.TracksRolled, v.Scheduled = scheduleViews(ct, sched), true, true
	won, note, _ := briefVictory(c, ct, all)
	v.Victory, v.VictoryNote = won, note
	h, _, _ := contractBrief(c, ct)
	v.Special = h.Brief.Special
	if row, ok := systemRow(h, ct.Destination); ok {
		v.Loot, v.LootNote, v.OpForFaction = row.Loot, row.Note, row.OpFor
	}
}

type counterView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Max  int    `json:"max,omitempty"`
}

// briefScenario fits a planned track's scenario to its hot spot's brief: the units the brief adds (on the players' side as allies, or provided in place of
// their hangar; the OpFor's named), the track's note, and a duel's limits (one unit, no BV limit).
func briefScenario(sc *content.Scenario, playthroughID string, c *content.Campaign, ct storage.Contract, all []storage.Track, trackScale int) {
	h, _, ok := contractBrief(c, ct)
	if !ok {
		return
	}
	ours, provided, theirs := briefUnits(c, ct, all, trackScale)
	sc.TrackOpFor = theirs
	if provided {
		for _, u := range ours {
			sc.ProvidedUnits = append(sc.ProvidedUnits, u.Unit)
		}
	} else {
		sc.TrackAllies = ours
	}
	if sched, ok := contractSchedule(playthroughID, c, ct, all); ok {
		if next, ok := nextScheduled(sched); ok {
			sc.TrackNote = next.Note
		}
	}
	if h.Brief.Special == content.SpecialDuels {
		sc.UnitLimit, sc.BVLimit = 1, 0
	}
}

// briefUnitLines name a brief's units for a track's page, grouped: "Defectors: J. Edgar Light Hover Tank ×2 (4/5)", or each with its own skills where the
// group's differ.
func briefUnitLines(units []content.BriefUnit) []string {
	type kind struct{ name, skills string }
	var out []string
	for i := 0; i < len(units); {
		g := units[i].Group
		counts, order, one := map[kind]int{}, []kind{}, true
		for ; i < len(units) && units[i].Group == g; i++ {
			k := kind{units[i].Unit, fmt.Sprintf("%d/%d", units[i].Gunnery, units[i].Piloting)}
			if u, ok := catalog.ByName(k.name); ok {
				k.name = catalog.DisplayName(u)
			}
			if counts[k] == 0 {
				order = append(order, k)
			}
			counts[k]++
			one = one && k.skills == order[0].skills
		}
		var parts []string
		for _, k := range order {
			p := k.name
			if counts[k] > 1 {
				p = fmt.Sprintf("%s ×%d", p, counts[k])
			}
			if !one {
				p += " (" + k.skills + ")"
			}
			parts = append(parts, p)
		}
		line := g + ": " + strings.Join(parts, ", ")
		if one {
			line += " (" + order[0].skills + ")"
		}
		out = append(out, line)
	}
	return out
}
