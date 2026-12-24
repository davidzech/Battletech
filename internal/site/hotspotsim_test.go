package site

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// The Hot Spots simulator plays every hot spot's contracts, one test a hot spot, against rules of its own (hotspotsimrules_test.go). Each test has two parts:
//
//   - branches: every way the contract can go (who completes each track, the counts reported, tracks declined and passed over, each Contract Scale, both sides),
//     on the brief itself. A brief that rolls its tracks is walked at random over many contracts' dice, and every way over a few.
//   - one a contract: whole contracts signed, fought and completed through the site's own endpoints with a fake MekBay, checking what is refused, every sum,
//     the units the brief adds, the complications rolled and a rollback, until every step the contract can take has been taken.
//
// HOTSPOT_SIM=<n> plays n times as many dice and at least n contracts each; HOTSPOT_SIM_SEED repeats the choices of one run.

func hsShare() int {
	n, _ := strconv.Atoi(os.Getenv("HOTSPOT_SIM"))
	return max(n, 0)
}

func simulateHotSpot(t *testing.T, spec hsSpot) {
	t.Parallel()
	c, ok := content.Library{Root: "../../campaigns"}.Campaign("hotspots")
	if !ok {
		t.Fatal("no Hot Spots campaign")
	}
	i := slices.IndexFunc(c.HotSpotList, func(h content.HotSpot) bool { return h.ID == spec.id })
	if i < 0 {
		t.Fatalf("no hot spot %s: %v", spec.id, c.Problems)
	}
	h := c.HotSpotList[i]
	if len(h.Contracts) != len(spec.contracts) {
		t.Errorf("%d contracts, want %d", len(h.Contracts), len(spec.contracts))
	}
	t.Run("branches", func(t *testing.T) {
		t.Parallel()
		(&hsBranches{t: t, spec: spec, h: h}).all()
	})
	for _, ct := range spec.contracts {
		t.Run(ct.id, func(t *testing.T) {
			t.Parallel()
			playContracts(t, spec, h, ct)
		})
	}
}

// Every hot spot of the campaign has its test.
func TestHotSpotSimCoversEveryHotSpot(t *testing.T) {
	c, _ := content.Library{Root: "../../campaigns"}.Campaign("hotspots")
	var src strings.Builder
	for _, f := range []string{"hotspotsimreach_test.go", "hotspotsimhinterlands_test.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
	}
	if len(c.HotSpotList) == 0 {
		t.Fatal("no hot spots")
	}
	for _, h := range c.HotSpotList {
		if !strings.Contains(src.String(), `"`+h.ID+`"`) {
			t.Errorf("%s has no simulation", h.ID)
		}
	}
}

// hsDice are the dice a contract's brief rolls for a seed, the site's own.
func hsDice(seed uint64) ([]int, func(int) int) {
	roll := content.BriefDice(seed)
	dice := make([]int, 24)
	for i := range dice {
		dice[i] = roll()
	}
	return dice, func(n int) int { return content.TrackDie(seed, n) }
}

// hsRole is a side's role in a track.
func hsRole(tr hsTrack, side string) string {
	switch tr.attacker {
	case "":
		return ""
	case side:
		return hotspots.Attacker
	}
	return hotspots.Defender
}

// outcomes are the ways a track can end that the contract tells apart: each side completing it or neither, with each set of counts, and passed over.
func (s hsSpot) outcomes(r hsRun, tr hsTrack) []hsFought {
	counts := []map[string]int{nil}
	if s.counts != nil {
		counts = s.counts(r, tr)
	}
	var out []hsFought
	for _, winner := range []string{"A", "B", ""} {
		for _, n := range counts {
			out = append(out, hsFought{hsTrack: tr, winner: winner, counts: n})
		}
	}
	if tr.skips {
		out = append(out, hsFought{hsTrack: tr, passed: true})
	}
	return out
}

func (s hsSpot) scales() []int {
	if n := s.contracts[0].scale; n > 0 {
		return []int{n}
	}
	return []int{1, 2, 3, 4}
}

// hsBranches checks a brief at every step of every way a contract can go.
type hsBranches struct {
	t      *testing.T
	spec   hsSpot
	h      content.HotSpot
	failed int
	steps  int
	kinds  map[string]bool // the types of track it came to
}

func (b *hsBranches) errorf(r hsRun, format string, a ...any) {
	b.t.Helper()
	if b.failed++; b.failed > 5 {
		b.t.FailNow()
	}
	b.t.Errorf("%s\nafter %s", fmt.Sprintf(format, a...), r)
}

func (b *hsBranches) all() {
	b.kinds = map[string]bool{}
	for _, scale := range b.spec.scales() {
		switch {
		case b.h.Brief.Roll != nil:
			walks, whole := 1500, 2
			if n := hsShare(); n > 0 {
				walks, whole = walks*n, whole*n
			}
			if b.spec.long {
				whole = 0
			}
			rng := rand.New(rand.NewPCG(uint64(scale), 7))
			for i := range walks + whole {
				b.walk(b.run(scale, uint64(i)), uint64(i), i >= walks, rng, nil)
			}
		default:
			for seed := range uint64(24) { // for the one that rolls a die for a track: its six faces
				b.walk(b.run(scale, seed), seed, true, nil, nil)
				if !b.rollsATrack() {
					break
				}
			}
		}
	}
	b.complications()
	b.t.Logf("%d steps checked", b.steps)
}

func (b *hsBranches) rollsATrack() bool {
	return slices.ContainsFunc(b.h.Brief.Tracks, func(t content.BriefTrack) bool { return len(t.Rolls) > 0 })
}

func (b *hsBranches) run(scale int, seed uint64) hsRun {
	r := hsRun{scale: scale}
	r.dice, r.die = hsDice(seed)
	return r
}

// walk checks the brief after the tracks behind r and goes on: every way (every), or one at random. promised is the track the schedule said would follow the
// last one whatever came of it, if it did.
func (b *hsBranches) walk(r hsRun, seed uint64, every bool, rng *rand.Rand, promised *content.Scheduled) {
	b.steps++
	results := make([]content.BriefResult, len(r.fought))
	for i, f := range r.fought {
		results[i] = content.BriefResult{Track: f.kind, Passed: f.passed, Counters: f.counts, Done: map[string]bool{"A": f.winner == "A", "B": f.winner == "B"}}
	}
	want := b.spec.next(r)
	var after *content.Scheduled
	for _, side := range []string{"A", "B"} {
		sched := b.h.Brief.Schedule(side, results, r.scale, seed)
		got, has := nextScheduled(sched)
		switch {
		case want == nil && has:
			b.errorf(r, "the tracks are over; the brief goes on to %+v", got)
		case want == nil:
		case !has:
			b.errorf(r, "%s in month %d is next; the brief has no more tracks", want.kind, want.month)
		default:
			w := content.Scheduled{N: len(r.fought) + 1, Month: want.month, Track: want.kind, Role: hsRole(*want, side), Optional: want.declines, Skip: want.skips,
				Scale: want.scale, Carry: want.carry}
			if got.Note, got.Maps = "", (content.BriefMaps{}); b.spec.duels > 0 { // their Scale is the duels' own rule, the site's
				got.Scale = want.scale
			}
			if !reflect.DeepEqual(got, w) {
				b.errorf(r, "side %s's next track\n got %+v\nwant %+v", side, got, w)
			}
			if i := len(r.fought) + 1; i < len(sched) && !sched[i].Pending {
				after = &sched[i]
			}
		}
	}
	if want != nil && promised != nil && (promised.Track != want.kind || promised.Month != want.month) {
		b.errorf(r, "%s in month %d is next; before the last track the brief had %s in month %d", want.kind, want.month, promised.Track, promised.Month)
	}
	if want == nil || want.declines {
		b.over(r, results)
	}
	if want == nil || b.failed > 5 {
		return
	}
	b.kinds[want.kind] = true
	b.additions(r, *want, results)
	ways := b.spec.outcomes(r, *want)
	if !every {
		ways = []hsFought{pick(rng, ways)}
	}
	for _, f := range ways {
		b.walk(r.with(f), seed, every, rng, after)
	}
}

// over checks who wins a contract whose tracks are over, and what it brings them.
func (b *hsBranches) over(r hsRun, results []content.BriefResult) {
	for _, side := range []string{"A", "B"} {
		won := b.spec.wins(side, r)
		if got := b.h.Brief.Victorious(side, results, r.scale); got != won {
			b.errorf(r, "side %s wins the contract: %v, want %v", side, got, won)
		}
		if b.spec.bonus != nil && b.spec.duels == 0 && won && side == b.spec.contracts[0].side {
			if got := b.h.Brief.VictoryBonus(results, r.scale); got != b.spec.bonus(r) {
				b.errorf(r, "the victory bonus is %d, want %d", got, b.spec.bonus(r))
			}
		}
		if b.spec.bonus == nil && b.h.Brief.VictoryBonus(results, r.scale) != 0 {
			b.errorf(r, "a victory bonus the book doesn't give")
		}
		want := 0
		if b.spec.reputation != nil {
			want = b.spec.reputation(side, r)
		}
		if got := b.h.Brief.ReputationChange(side, results, r.scale); got != want {
			b.errorf(r, "side %s's Reputation changes by %+d, want %+d", side, got, want)
		}
	}
}

// additions checks the units a brief adds to the next track, at each track Scale, and the counts it asks for.
func (b *hsBranches) additions(r hsRun, next hsTrack, results []content.BriefResult) {
	n := len(results) + 1
	for _, side := range []string{"A", "B"} {
		for scale := 1; scale <= r.scale; scale++ {
			if next.scale > 0 && scale != next.scale {
				continue
			}
			got, provided := b.h.Brief.Allies(side, n, results, r.scale, scale)
			want, instead := b.spec.added(side, r, next, scale)
			if !slices.Equal(hsUnits(got), want) || (len(want) > 0 && provided != instead) {
				b.errorf(r, "side %s's added units in track %d, %s, at Scale %d (instead of its own: %v):\n got %v\nwant %v (%v)", side, n, next.kind, scale, provided, hsUnits(got), want, instead)
			}
		}
	}
	asked, wanted := []string{}, []string{}
	for _, cn := range b.h.Brief.CountersFor(n) {
		asked = append(asked, cn.ID)
	}
	if b.spec.counts != nil {
		for k := range b.spec.counts(r, next)[0] {
			wanted = append(wanted, k)
		}
	}
	slices.Sort(asked)
	slices.Sort(wanted)
	if !slices.Equal(asked, wanted) {
		b.errorf(r, "track %d, %s, asks for the counts %v, want %v", n, next.kind, asked, wanted)
	}
}

// added are the units a side is given for a track, sorted; and whether they stand in for its own.
func (s hsSpot) added(side string, r hsRun, next hsTrack, scale int) ([]string, bool) {
	if s.units == nil {
		return nil, false
	}
	units, instead := s.units(side, r, next, scale)
	units = slices.Clone(units)
	slices.Sort(units)
	return units, instead
}

func hsUnits(units []content.BriefUnit) []string {
	var out []string
	for _, u := range units {
		out = append(out, fmt.Sprintf("%s %d/%d", u.Unit, u.Gunnery, u.Piloting))
	}
	slices.Sort(out)
	return out
}

// complications checks who rolls on the Command Complications table, under every Command rights a side can negotiate.
func (b *hsBranches) complications() {
	for _, side := range []string{"A", "B"} {
		for _, command := range []string{"Independent", "Liaison", "House", "Integrated"} {
			for kind := range b.kinds {
				n, mod := b.spec.rolls.roll(side, kind, command)
				roll, got, _ := b.h.Rolls(side, command, kind)
				if got != n || n > 0 && (roll.Dice != "1D6" || roll.Modifier != mod) {
					b.t.Errorf("side %s with %s command, %s: %d rolls of %s, want %d of 1D6%+d", side, command, kind, got, roll, n, mod)
				}
			}
		}
	}
}

// --- Whole contracts, through the site ---

// hsPlay is an account playing contracts of one kind.
type hsPlay struct {
	*acesSim
	spec     hsSpot
	hot      content.HotSpot
	ct       hsContract
	account  string
	played   int // contracts before this one
	scale    int
	warchest int // what it should hold
	rep      int
	pilots   []string // their names
	run      hsRun
	month    int // of the contract
	deferred int
	hangar   int // units spent
	lost     []string
	covered  map[string]bool // the steps taken, over every contract played

}

// hsStep names a step of a contract for the coverage: a track, and how it came out.
func hsStep(n int, f hsFought) string {
	how := f.winner
	if f.passed {
		how = "passed"
	}
	return fmt.Sprintf("%d %s month %d by %q: %s", n, f.kind, f.month, f.attacker, how)
}

// steps are every step a contract with fixed tracks can take, nil for one that rolls them.
func (s hsSpot) steps(h content.HotSpot, r hsRun) map[string]bool {
	if h.Brief.Roll != nil {
		return nil
	}
	out := map[string]bool{}
	var walk func(r hsRun)
	walk = func(r hsRun) {
		next := s.next(r)
		if next == nil {
			return
		}
		if next.declines {
			out[fmt.Sprintf("%d declined", len(r.fought)+1)] = true
		}
		for _, f := range s.outcomes(r, *next) {
			out[hsStep(len(r.fought)+1, f)] = true
			walk(r.with(f))
		}
	}
	walk(r)
	return out
}

func playContracts(t *testing.T, spec hsSpot, h content.HotSpot, ct hsContract) {
	seed := uint64(1)
	if v, err := strconv.ParseUint(os.Getenv("HOTSPOT_SIM_SEED"), 10, 64); err == nil {
		seed = v
	}
	s := &hsPlay{acesSim: newSim(t, seed, hsCampaigns(t, h.ID)), spec: spec, hot: h, ct: ct, covered: map[string]bool{}}
	least := max(2, hsShare())
	all := map[string]bool{}
	for n := 0; ; n++ {
		if n >= least {
			missing := 0
			for step := range all {
				if !s.covered[step] {
					missing++
				}
			}
			if missing == 0 {
				break
			}
			if n >= least+40 {
				t.Errorf("%d contracts didn't take every step: %d left", n, missing)
				break
			}
		}
		s.contract(n)
		if t.Failed() {
			return
		}
		for k := range spec.steps(h, hsRun{scale: 1, dice: s.run.dice, die: s.run.die}) {
			all[k] = true
		}
	}
	t.Logf("%d steps taken", len(s.covered))
}

// hsCampaigns is a content folder of the Hot Spots campaign with one hot spot, and no markets or complications' texts: the site reads its campaign on every
// request, and reading it all is most of a simulated contract's time.
func hsCampaigns(t *testing.T, id string) string {
	t.Helper()
	const from = "../../campaigns/HotSpots/"
	root := t.TempDir()
	dir := root + "/HotSpots/"
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Intro.md", "Names.md", "HotSpots.md"} {
		b, err := os.ReadFile(from + f)
		if err != nil {
			t.Fatal(err)
		}
		if f == "HotSpots.md" {
			parts := strings.Split(strings.SplitN(string(b), "\n---\n", 2)[0], "\n  - id: ")
			i := slices.IndexFunc(parts, func(p string) bool { return strings.HasPrefix(p, id+"\n") })
			if i < 0 {
				t.Fatalf("HotSpots.md has no %s", id)
			}
			b = []byte(parts[0] + "\n  - id: " + parts[i] + "\n---\n")
		}
		if err := os.WriteFile(dir+f, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const hsUnit, hsFoe = "BMKoshi_E", "BMLoki_Prime"

// contract plays one contract from a fresh command to its end.
func (s *hsPlay) contract(n int) {
	s.trail, s.played = nil, n
	s.start(n)
	s.sign()
	for {
		next := s.spec.next(s.run)
		s.card(next)
		if next == nil || next.month > s.month {
			s.refuse("a track before its time", "/api/hotspots/track/plan", s.plan(1, 1), http.StatusConflict)
			s.refuse("a track passed over before its time", "/api/hotspots/track/pass", url.Values{}, http.StatusConflict)
		}
		if next == nil {
			break
		}
		if next.month > s.month {
			s.refuse("completing the contract before its tracks", "/api/hotspots/contract/complete", url.Values{}, http.StatusConflict)
			s.nextMonth()
			continue
		}
		s.refuse("the next month with a track to fight", "/api/hotspots/month/next", url.Values{}, http.StatusConflict)
		if next.declines {
			step := fmt.Sprintf("%d declined", len(s.run.fought)+1)
			if !s.covered[step] || s.rng.IntN(3) == 0 {
				s.covered[step] = true
				s.note("declined %s", next.kind)
				break
			}
		} else {
			s.refuse("completing the contract with a track to fight", "/api/hotspots/contract/complete", url.Values{}, http.StatusConflict)
		}
		f := s.choose(*next)
		if f.passed {
			s.note("passed over %s", next.kind)
			s.ok("/api/hotspots/track/pass", url.Values{})
			s.run = s.run.with(f)
			s.check("passing a track over")
			continue
		}
		s.refuse("a track passed over that must be fought", "/api/hotspots/track/pass", url.Values{}, http.StatusConflict, !next.skips)
		s.fight(f)
	}
	s.complete()
}

// choose picks how the next track goes: a way not taken yet when there is one.
func (s *hsPlay) choose(next hsTrack) hsFought {
	ways := s.spec.outcomes(s.run, next)
	fresh := slices.DeleteFunc(slices.Clone(ways), func(f hsFought) bool { return s.covered[hsStep(len(s.run.fought)+1, f)] })
	if len(fresh) > 0 {
		ways = fresh
	} else if n := s.toward(next); len(n) > 0 {
		ways = n
	}
	f := pick(s.rng, ways)
	s.covered[hsStep(len(s.run.fought)+1, f)] = true
	return f
}

// toward are the ways the next track can go that lead to a step not taken yet.
func (s *hsPlay) toward(next hsTrack) []hsFought {
	if s.hot.Brief.Roll != nil {
		return nil
	}
	var out []hsFought
	for _, f := range s.spec.outcomes(s.run, next) {
		if s.leads(s.run.with(f)) {
			out = append(out, f)
		}
	}
	return out
}

func (s *hsPlay) leads(r hsRun) bool {
	next := s.spec.next(r)
	if next == nil {
		return false
	}
	n := len(r.fought) + 1
	if next.declines && !s.covered[fmt.Sprintf("%d declined", n)] {
		return true
	}
	ways := s.spec.outcomes(r, *next)
	for _, f := range ways {
		if !s.covered[hsStep(n, f)] {
			return true
		}
	}
	return slices.ContainsFunc(ways, func(f hsFought) bool { return s.leads(r.with(f)) })
}

func (s *hsPlay) send(path string, v url.Values) (int, string) {
	v.Set("campaign", "hotspots")
	return s.form(path, v)
}

func (s *hsPlay) ok(path string, v url.Values) string {
	s.t.Helper()
	code, text := s.send(path, v)
	if code != http.StatusNoContent && code != http.StatusOK {
		s.fail("%s: %d %s", path, code, text)
	}
	return text
}

// refuse posts what the rules don't allow (when, if given, says whether they don't): every one in the first contract, then one in four.
func (s *hsPlay) refuse(what, path string, v url.Values, code int, when ...bool) {
	s.t.Helper()
	if len(when) > 0 && !when[0] || s.played > 0 && s.rng.IntN(4) > 0 {
		return
	}
	if got, text := s.send(path, v); got != code {
		s.fail("%s should be refused: %d %s", what, got, text)
	}
}

// start makes a fresh command of its own account, with units, money and Reputation enough for a contract.
func (s *hsPlay) start(n int) {
	s.account = fmt.Sprintf("hotspotsimulator%03d", n) // its own, so that its briefs roll dice of their own
	s.cookie = nil
	rec := s.do("POST", "/api/seed", "application/x-www-form-urlencoded", url.Values{"seed": {s.account}}.Encode())
	s.cookie, s.pt = rec.Result().Cookies()[0], playthroughID(s.account)
	s.form("/api/account", url.Values{"account": {"Simulator"}})
	if code, text := s.form("/api/campaign/start", startCommand("standard", s.hot.Region, hsUnit)); code != http.StatusNoContent {
		s.fail("start: %d %s", code, text)
	}
	h := mekbay.HangarForce{Name: "Command"}
	for i := range 16 {
		h.Units = append(h.Units, mekbay.HangarUnit{ID: fmt.Sprintf("k%d", i+1), Unit: hsUnit, Group: "Hangar", Gunnery: 4, Piloting: 5})
	}
	setRunHangar(s.t, s.store, s.account, "hotspots", h)
	s.scale, s.warchest, s.rep, s.hangar, s.lost, s.deferred = 1+n%3, 60000+s.rng.IntN(1000), 1+s.rng.IntN(12), 0, nil, 0
	if s.ct.scale > 0 {
		s.scale = s.ct.scale
	}
	if _, err := s.store.DB().Exec(`UPDATE campaign_runs SET warchest = ?, reputation = ? WHERE playthrough_id = ?`, s.warchest, s.rep, s.pt); err != nil {
		s.t.Fatal(err)
	}
	pilots, err := s.store.Pilots(context.Background(), s.pt, "hotspots")
	if err != nil || len(pilots) != 2 {
		s.fail("pilots: %v %v", pilots, err)
	}
	s.pilots = []string{pilots[0].Name, pilots[1].Name}
}

func (s *hsPlay) signForm(scale int) url.Values {
	v := url.Values{"contract": {s.ct.id}, "scale": {strconv.Itoa(scale)}}
	i := slices.IndexFunc(s.hot.Contracts, func(c content.HotSpotContract) bool { return c.ID == s.ct.id })
	if i < 0 {
		s.fail("the hot spot has no contract %s", s.ct.id)
	}
	for _, term := range hotspots.Terms {
		v.Set("agreed_"+term.Key, strconv.Itoa(s.hot.Contracts[i].Terms.Get(term.Key)))
	}
	return v
}

func (s *hsPlay) sign() {
	if s.ct.scale > 0 {
		s.refuse("the contract at another Scale", "/api/hotspots/contract/sign", s.signForm(s.ct.scale+1), http.StatusBadRequest, s.ct.scale < 3 && s.spec.duels == 0)
	}
	s.note("signed %s at Scale %d, Reputation %d", s.ct.id, s.scale, s.rep)
	s.ok("/api/hotspots/contract/sign", s.signForm(s.scale))
	s.warchest += 500*s.scale*s.ct.base/100 - (300*s.scale*(100-s.ct.transport)+99)/100
	s.month = 1
	s.run = hsRun{scale: s.scale}
	s.run.dice, s.run.die = hsDice(hotspots.Seed(s.pt, "hotspots", s.ct.id, "1", "brief"))
	s.note("its dice: %v, %d", s.run.dice, s.run.die(1))
	s.check("signing")
	a := s.view()
	want := []string{fmt.Sprintf("%d%%", s.ct.base), s.ct.support, fmt.Sprintf("%d%%", s.ct.transport), s.ct.salvage, s.ct.command}
	for i, key := range []string{hotspots.BasePay, hotspots.Support, hotspots.Transport, hotspots.Salvage, hotspots.Command} {
		j := slices.IndexFunc(hotspots.Terms, func(t hotspots.Term) bool { return t.Key == key })
		if a.Terms[j].Label != want[i] {
			s.fail("%s: %s, want %s", a.Terms[j].Name, a.Terms[j].Label, want[i])
		}
	}
	if a.Months != s.ct.months || a.Defers != s.ct.defers {
		s.fail("%d months (deferred maintenance %v), want %d (%v)", a.Months, a.Defers, s.ct.months, s.ct.defers)
	}
}

var hsContracts = regexp.MustCompile(`data-contracts="([^"]*)"`)

func (s *hsPlay) contracts() hotSpotsView {
	s.t.Helper()
	m := hsContracts.FindStringSubmatch(s.page("/classic/hotspots/1/"))
	if m == nil {
		s.fail("no contracts on the page")
	}
	var v hotSpotsView
	if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &v); err != nil {
		s.fail("contracts: %v", err)
	}
	return v
}

// view is the contract in force as its card shows it.
func (s *hsPlay) view() contractView {
	s.t.Helper()
	v := s.contracts()
	if v.Active == nil {
		s.fail("no contract in force")
	}
	return *v.Active
}

// otherCommand is the Command rights the OpFor rolls complications under: the other contract's, else the standard terms'.
func (s *hsPlay) otherCommand() string {
	for _, c := range s.spec.contracts {
		if c.id != s.ct.id {
			return c.command
		}
	}
	return "House"
}

// card checks the contract's card before each step: the next track, whether it is due, the complications rolled for it, and the victory once it is over.
func (s *hsPlay) card(next *hsTrack) {
	s.t.Helper()
	a := s.view()
	if a.Guide == nil {
		s.fail("the contract isn't guided")
	}
	g := *a.Guide
	over := next == nil || next.declines && next.month <= s.month
	if g.Over != over || (g.Next == nil) != (next == nil) {
		s.fail("over %v (next %+v), want %v (%+v)", g.Over, g.Next, over, next)
	}
	if over && g.Victory != s.spec.wins(s.ct.side, s.run) {
		s.fail("a victory: %v", g.Victory)
	}
	if next == nil {
		return
	}
	want := guideTrack{N: len(s.run.fought) + 1, Month: next.month, Type: next.kind, Role: hsRole(*next, s.ct.side), Scale: next.scale, Optional: next.declines, Skip: next.skips, Note: g.Next.Note}
	if *g.Next != want || g.Now != (next.month <= s.month) {
		s.fail("the next track is %+v (now %v), want %+v", *g.Next, g.Now, want)
	}
	you, mod := s.spec.rolls.roll(s.ct.side, next.kind, s.ct.command)
	opfor, opforMod := s.spec.rolls.roll(hsOther(s.ct.side), next.kind, s.otherCommand())
	if s.spec.rolls.once {
		opfor = 0
	}
	gc := g.Complications
	if gc == nil {
		gc = &guideComplications{}
	}
	if gc.You != you || you > 0 && (gc.Dice != "1D6" || gc.Modifier != mod) {
		s.fail("%s: the command rolls %d complications of %s%+d, want %d of 1D6%+d", next.kind, gc.You, gc.Dice, gc.Modifier, you, mod)
	}
	if len(gc.OpForRolls) != opfor || opfor > 0 && (gc.OpForDice != "1D6" || gc.OpForModifier != opforMod) {
		s.fail("%s: the OpFor rolls %d complications of %s%+d, want %d of 1D6%+d", next.kind, len(gc.OpForRolls), gc.OpForDice, gc.OpForModifier, opfor, opforMod)
	}
}

// check compares the command's warchest, debt and Reputation with the simulator's.
func (s *hsPlay) check(what string) {
	s.t.Helper()
	run, _, err := s.store.Run(context.Background(), s.pt, "hotspots")
	if err != nil {
		s.fail("%v", err)
	}
	if run.Warchest != s.warchest || run.Debt != 0 || run.Reputation != s.rep {
		s.fail("%s: %d SP, debt %d, Reputation %d; want %d SP, Reputation %d", what, run.Warchest, run.Debt, run.Reputation, s.warchest, s.rep)
	}
}

// aMonth is a month's money: Base Pay, and maintenance unless it is deferred.
func (s *hsPlay) aMonth() {
	s.month++
	s.warchest += 500 * s.scale * s.ct.base / 100
	if s.ct.defers {
		s.deferred += 500 * s.scale
	} else {
		s.warchest -= 500 * s.scale
	}
}

func (s *hsPlay) nextMonth() {
	s.ok("/api/hotspots/month/next", url.Values{})
	s.aMonth()
	s.note("month %d", s.month)
	s.check("the month")
}

const hsOpFor = "3c7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"

// plan is Prepare track's form, with a number of complications rolls.
func (s *hsPlay) plan(scale, rolls int) url.Values {
	v := url.Values{"kind": {"Recon"}, "scale": {strconv.Itoa(scale)}, "opfor": {"https://mekbay.com/?instance=" + hsOpFor}}
	for range rolls {
		v.Add("roll_you", strconv.Itoa(1+s.rng.IntN(6)))
	}
	s.mb.mu.Lock()
	s.mb.forces = map[string][]byte{hsOpFor: forceOf(mekbay.HangarForce{Name: "The Other Side", Units: []mekbay.HangarUnit{
		{ID: "o1", Unit: hsFoe, Group: "OpFor", Gunnery: 4, Piloting: 5, Destroyed: true}, // salvage, if they take it
		{ID: "o2", Unit: hsFoe, Group: "OpFor", Gunnery: 4, Piloting: 5}}})}
	s.mb.mu.Unlock()
	return v
}

// fight prepares the next track, starts its battle, reports it as f says and completes it; now and then it rolls that back and fights it again.
func (s *hsPlay) fight(f hsFought) {
	id := storage.TrackID(1, len(s.run.fought)+1)
	scale := 1 + s.rng.IntN(s.scale)
	if f.scale > 0 {
		scale = f.scale
	}
	rolls, _ := s.spec.rolls.roll(s.ct.side, f.kind, s.ct.command)
	s.refuse("a track with too many complications rolled", "/api/hotspots/track/plan", s.plan(scale, rolls+1), http.StatusBadRequest, !s.spec.rolls.none && rolls > 0)
	s.refuse("a track with too few complications rolled", "/api/hotspots/track/plan", s.plan(scale, rolls-1), http.StatusBadRequest, rolls > 0)
	s.note("track %d, %s at Scale %d: %q %v", len(s.run.fought)+1, f.kind, scale, f.winner, f.counts)
	back, wasWarchest, wasPilots, wasHangar, wasLost := s.latestCheckpoint(), s.warchest, s.pilotSP(), s.hangar, slices.Clone(s.lost)
	s.ok("/api/hotspots/track/plan", s.plan(scale, rolls))
	s.refuse("a second track prepared", "/api/hotspots/track/plan", s.plan(scale, rolls), http.StatusConflict)
	s.battle(id, f, scale)
	s.report(id, f, scale)
	if s.rng.IntN(5) == 0 {
		s.note("rolled back and fought again")
		s.ok("/api/campaign/rollback", url.Values{"checkpoint": {strconv.Itoa(back)}})
		s.warchest, s.hangar, s.lost = wasWarchest, wasHangar, wasLost
		s.check("the rollback")
		if got := s.pilotSP(); !slices.Equal(got, wasPilots) {
			s.fail("the pilots' SP after the rollback: %v, want %v", got, wasPilots)
		}
		s.card(&f.hsTrack)
		s.ok("/api/hotspots/track/plan", s.plan(scale, rolls))
		s.battle(id, f, scale)
		s.report(id, f, scale)
	}
	s.run = s.run.with(f)
}

func (s *hsPlay) latestCheckpoint() int {
	cps, err := s.store.Checkpoints(context.Background(), s.pt, "hotspots")
	if err != nil || len(cps) == 0 {
		s.fail("checkpoints: %v %v", cps, err)
	}
	return cps[0].Seq
}

func (s *hsPlay) pilotSP() []int {
	pilots, err := s.store.Pilots(context.Background(), s.pt, "hotspots")
	if err != nil {
		s.fail("%v", err)
	}
	out := make([]int, len(pilots))
	for i, p := range pilots {
		out[i] = p.TotalSP
	}
	return out
}

// battle starts a track's battle and checks what the brief adds to it.
func (s *hsPlay) battle(id string, f hsFought, scale int) {
	ours, instead := s.spec.added(s.ct.side, s.run, f.hsTrack, scale)
	theirs, _ := s.spec.added(hsOther(s.ct.side), s.run, f.hsTrack, scale)
	page := html.UnescapeString(s.page("/classic/hotspots/1/" + id + "/"))
	for _, u := range slices.Concat(ours, theirs) { // named on its page, whichever side they are on
		unit, skills, _ := strings.Cut(u, " ")
		cu, ok := catalog.ByName(unit)
		if name := catalog.DisplayName(cu); !ok || !strings.Contains(page, name) || !strings.Contains(page, "("+skills+")") {
			s.fail("%s's page doesn't name %s (%s)", id, name, skills)
		}
	}
	v := url.Values{"scenario": {id}, "players": {"1"}}
	field := []string{fmt.Sprintf("k%d", s.hangar+1), fmt.Sprintf("k%d", s.hangar+2)}
	if s.spec.duels > 0 {
		field = field[:1]
	}
	if instead {
		field = nil
		for _, u := range ours {
			unit, _, _ := strings.Cut(u, " ")
			field = append(field, "provided-"+strings.ToLower(unit))
		}
	}
	crews := field[:min(len(field), len(s.pilots))]
	v["p1_units"], v["p1_assign_unit"], v["p1_assign_pilot"] = field, crews, s.pilots[:len(crews)]
	v.Set("commander", s.pilots[0])
	if s.spec.duels > 0 {
		more := url.Values{"scenario": {id}, "players": {"1"}, "p1_units": {"k15", "k16"}, "p1_assign_unit": {"k15"}, "p1_assign_pilot": s.pilots[:1]}
		if code, _ := s.send("/api/battle/start", more); code == http.StatusOK {
			s.fail("a duel with two units")
		}
	}
	if code, text := s.send("/api/battle/start", v); code != http.StatusOK {
		s.fail("start %s: %d %s", id, code, text)
	}
	req := s.mb.battles[len(s.mb.battles)-1]
	if req.Provided != instead {
		s.fail("%s's units provided: %v", id, req.Provided)
	}
	var allies []string
	for _, g := range req.Allies.Groups {
		for _, u := range g.Units {
			allies = append(allies, fmt.Sprintf("%s %d/%d", u.Unit, u.Gunnery, u.Piloting))
		}
	}
	slices.Sort(allies)
	if want := ours; instead && len(allies) > 0 || !instead && !slices.Equal(allies, want) {
		s.fail("%s's allies: %v, want %v", id, allies, want)
	}
}

// report completes a track as f says: its first unit is destroyed for good, or when the other side won, wrecked and salvaged by it; the OpFor loses one.
func (s *hsPlay) report(id string, f hsFought, scale int) {
	won, lost := f.winner == s.ct.side, f.winner == hsOther(s.ct.side)
	ours, instead := s.spec.added(s.ct.side, s.run, f.hsTrack, scale)
	force := mekbay.HangarForce{Name: "Player 1"}
	crews, wreck := 0, ""
	if instead {
		for i, u := range ours {
			unit, _, _ := strings.Cut(u, " ")
			force.Units = append(force.Units, mekbay.HangarUnit{ID: fmt.Sprintf("p%d", i), Unit: unit, Group: "Player 1", Gunnery: 4, Piloting: 5})
		}
		crews = min(len(ours), len(s.pilots))
	} else {
		a, b := fmt.Sprintf("k%d", s.hangar+1), fmt.Sprintf("k%d", s.hangar+2)
		force.Units = []mekbay.HangarUnit{{ID: a, Unit: hsUnit, Group: "Player 1", Gunnery: 4, Piloting: 5}, {ID: b, Unit: hsUnit, Group: "Player 1", Gunnery: 4, Piloting: 5}}
		crews = 2
		if s.spec.duels > 0 {
			force.Units, crews = force.Units[:1], 1
		}
		switch {
		case lost:
			force.Units[0].Destroyed, wreck = true, a
			s.hangar++
		case s.hangar < 12 && s.rng.IntN(2) == 0:
			force.Units[0].Locations = map[string]mekbay.LocationLoss{"CT": {Armor: 99, Internal: 99}}
			s.hangar++
		}
	}
	gone := !instead && len(force.Units[0].Locations) > 0
	var raw map[string]any
	if err := json.Unmarshal(forceOf(force), &raw); err != nil {
		s.t.Fatal(err)
	}
	s.mb.mu.Lock()
	s.mb.battleUnits = mekbay.ForceUnits(raw, "p1")
	s.mb.status = mekbay.BattleStatus{Forces: []mekbay.BattleForce{{InstanceID: "p1", Alignment: "friendly", Force: force}}}
	s.mb.mu.Unlock()

	result := map[bool][]string{true: {hotspots.TrackSuccessful, hotspots.TrackAll}, false: {hotspots.TrackUnsuccessful, hotspots.TrackNothing}}[won][s.rng.IntN(2)]
	var rep trackReport
	if err := json.Unmarshal([]byte(s.ok("/api/hotspots/track/report", url.Values{"track": {id}})), &rep); err != nil || len(rep.Pilots) != crews {
		s.fail("report: %v, %d pilots", err, len(rep.Pilots))
	}
	form := url.Values{"track": {id}, "result": {result}, "mvp": {rep.Pilots[0].ID}}
	if lost {
		form.Set("opfor_won", "1")
	}
	for k, n := range f.counts {
		s.refuse("a track without its count of "+k, "/api/hotspots/track/complete", form, http.StatusBadRequest)
		form.Set("counter_"+k, strconv.Itoa(n))
	}
	if s.spec.duels > 0 { // no class above the world's heaviest
		over := url.Values{}
		for k, v := range form {
			over[k] = v
		}
		_, heaviest := s.classes()
		over.Set("counter_class", strconv.Itoa(heaviest+1))
		s.refuse("a class the world has no duels of", "/api/hotspots/track/complete", over, http.StatusBadRequest)
	}

	// The money, by the book.
	pay := map[string]int{hotspots.TrackUnsuccessful: 250, hotspots.TrackSuccessful: 500, hotspots.TrackAll: 750}[result] * scale
	switch {
	case s.spec.duels > 0:
		pay = f.counts["vp"] * (100 + 10*min(s.rep, s.spec.maxReputation) + s.spec.duelBonus) / 100
	case s.ct.noCombatPay:
		pay = 0
	case s.ct.double:
		pay *= 2
	}
	share := min(min(pay, 200*scale)/crews, 100)
	gain := pay - share*crews
	if pct, ok := strings.CutPrefix(s.ct.support, "Battle/"); ok && gone {
		u, _ := catalog.ByName(hsUnit)
		gain += u.BV * hsPercent(pct) / 100
	}
	if won && s.ct.salvage != "None" && s.ct.salvage != "Exchange" {
		u, _ := catalog.ByName(hsFoe)
		gain += u.BV / 2 * hsPercent(s.ct.salvage) / 100
	}
	sp := s.pilotSP()
	s.note("reported %s, %d SP", result, pay)
	s.ok("/api/hotspots/track/complete", form)
	s.warchest += gain
	s.check(id)
	got := s.pilotSP()
	total := 0
	for i := range got {
		total += got[i] - sp[i]
	}
	if total != share*crews+20 {
		s.fail("%s gave the pilots %d SP, want %d each and the MVP's 20", id, total, share)
	}
	// The hangar: a wreck the other side took is gone, one it didn't stays, and a unit the brief provided never joins it.
	if wreck != "" {
		s.lost = append(s.lost, wreck)
	}
	h := runHangar(s.t, s.store, s.account, "hotspots")
	if len(h.Units) != 16-len(s.lost) {
		s.fail("%d units in the hangar, want %d", len(h.Units), 16-len(s.lost))
	}
	for _, u := range h.Units {
		if slices.Contains(s.lost, u.ID) {
			s.fail("%s was salvaged by the other side", u.ID)
		}
		if gone && u.ID == force.Units[0].ID && !u.Damaged {
			s.fail("%s's damage didn't stay", u.ID)
		}
	}
	if s.ct.salvage == "Exchange" {
		s.exchange(won)
	}
}

// exchange checks the repairs Exchange salvage pays for this month: a quarter of its value, over the month's tracks.
func (s *hsPlay) exchange(won bool) {
	run, _, _ := s.store.Run(context.Background(), s.pt, "hotspots")
	credit, err := s.store.RepairCredit(context.Background(), s.pt, "hotspots", run.Month)
	u, _ := catalog.ByName(hsFoe)
	if one := u.BV / 2 / 4; err != nil || won && (credit == 0 || credit%one != 0) {
		s.fail("Exchange salvage pays %d SP of repairs, want %d a track: %v", credit, one, err)
	}
}

func hsPercent(label string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(label, "%"))
	return n
}

// classes are the lightest and heaviest of a Game World's duels.
func (s *hsPlay) classes() (lightest, heaviest int) {
	lightest = 99
	for n := range 6 {
		r := s.run
		r.fought = make([]hsFought, n)
		for _, c := range s.spec.counts(r, hsTrack{}) {
			lightest, heaviest = min(lightest, c["class"]), max(heaviest, c["class"])
		}
	}
	return lightest, heaviest
}

// complete ends the contract: the months left are paid, then come the victory and what the brief gives.
func (s *hsPlay) complete() {
	won := s.spec.wins(s.ct.side, s.run)
	dest := ""
	if st, err := s.store.HotSpots(context.Background(), s.pt, "hotspots"); err == nil {
		dest = st.Contracts[0].Destination
	}
	s.ok("/api/hotspots/contract/complete", url.Values{})
	for s.month < s.ct.months {
		s.aMonth()
	}
	if won {
		s.rep++
		if s.spec.bonus != nil {
			s.warchest += s.spec.bonus(s.run)
		}
	}
	if s.spec.reputation != nil {
		s.rep += s.spec.reputation(s.ct.side, s.run)
	}
	if s.spec.piracy && s.ct.side == "A" {
		s.piracy(dest, won)
	}
	s.warchest -= s.deferred
	s.note("completed, a victory: %v", won)
	s.check("the end")
	v := s.contracts()
	if v.Active != nil || len(v.Past) != 1 {
		s.fail("the contract isn't over: %+v", v.Active)
	}
	if want := map[bool]string{true: storage.ContractVictory, false: storage.ContractCompleted}[won]; v.Past[0].Outcome != want {
		s.fail("it ended %q, want %q", v.Past[0].Outcome, want)
	}
	s.refuse("a track after the contract", "/api/hotspots/track/plan", s.plan(1, 1), http.StatusConflict)
	code, text := s.send("/api/hotspots/contract/sign", s.signForm(s.scale))
	if s.ct.repeats != (code == http.StatusNoContent) {
		s.fail("signing it again: %d %s", code, text)
	}
}

// piracy is what the pirates are paid as the contract ends, and what it costs their name (Draconis Reach pp. 25, 126), from the site's dice.
func (s *hsPlay) piracy(system string, won bool) {
	components, seed := s.run.sum("components"), hotspots.Seed(s.pt, "hotspots", s.ct.id, "1", "piracy")
	bonus := 0
	if slices.Contains(s.spec.bonusAt, system) {
		bonus = 1
	}
	rolled := hotspots.PiracyPayment(seed, s.scale, components, 0)
	pay := components * []int{250, 300, 400, 500, 550, 600, 650}[rolled.ComponentRoll-1+bonus]
	if s.spec.goods {
		pay += s.scale * []int{0, 375, 750, 1250, 1500, 1650}[rolled.GoodsRoll-1]
	}
	s.warchest += pay
	target := 9
	if won {
		target = 7
	}
	if hotspots.PiracyReputation(seed, pay, won).Roll < target {
		s.rep -= (pay + 499) / 500
	}
	s.note("piracy at %s: %d components, %d SP", system, components, pay)
}
