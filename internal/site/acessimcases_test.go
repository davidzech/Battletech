package site

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/storage"
)

// The rest of the simulator's cases, one kind at a time where acessim_test.go's campaigns mix them at random: every different run played from the opening to
// an epilogue, every count and failure of every sortie at every difficulty, and every way a unit can come out of a battle. ACES_SIM_ROUTES=full runs them all,
// a plain go test some of each.

func simFull() bool { return os.Getenv("ACES_SIM_ROUTES") == "full" }

// simRun is one way through a book: its sorties, how each is played and what the force then holds.
type simRun struct {
	order []string
	plays []simPlay
	held  aces.Held
	key   string // the sorties and what was held after each: what makes a run different
}

// simRuns are every run of a book from the opening to an epilogue that differs in its sorties or in the keywords gained along the way, each with one of the
// ways to play it, picked at random. The rest of what the players choose changes only a sortie's SP, which TestAcesSimRoutes covers sortie by sortie.
func simRuns(b *aces.Book) []simRun {
	r := rand.New(rand.NewPCG(1, 2))
	var out []simRun
	at := []simRun{{held: aces.Held{}}}
	for len(at) > 0 {
		var on []simRun
		for _, w := range at {
			done := map[string]bool{}
			for _, id := range w.order {
				done[id] = true
			}
			if n := len(w.order); n > 0 {
				if so, _ := b.Sortie(w.order[n-1]); so.Finale {
					out = append(out, w)
					continue
				}
			}
			open := b.Available(done, w.held)
			for _, so := range b.Sorties {
				if !open[so.ID] || done[so.ID] {
					continue
				}
				ways := map[string][]simPlay{}
				for _, p := range simPlays(b, so, w.held) {
					k := fmt.Sprint(simHeld(b, so, w.held, p))
					ways[k] = append(ways[k], p)
				}
				for _, k := range slices.Sorted(maps.Keys(ways)) {
					p := pick(r, ways[k])
					on = append(on, simRun{append(slices.Clone(w.order), so.ID), append(slices.Clone(w.plays), p), simHeld(b, so, w.held, p), w.key + so.ID + k})
				}
			}
		}
		at = on
	}
	return out
}

// TestAcesSimRuns plays every different run of each book for real, one sortie after the other, from the opening to an epilogue (simRuns).
func TestAcesSimRuns(t *testing.T) {
	for _, id := range aces.BookIDs() {
		b, _ := aces.BookFor(id)
		runs := simRuns(b)
		orders, keys := map[string]bool{}, map[string]bool{}
		for _, w := range runs {
			orders[strings.Join(w.order, " ")], keys[w.key] = true, true
		}
		if len(keys) != len(runs) {
			t.Fatalf("%d runs, %d different", len(runs), len(keys))
		}
		step, shards := 1, 4
		if !simFull() {
			step, shards = max(1, len(runs)/8), 1
		}
		t.Logf("%s: %d orders of sorties, %d different runs, one in %d played", id, len(orders), len(runs), step)
		for shard := range shards {
			t.Run(fmt.Sprintf("%s/%d", id, shard), func(t *testing.T) {
				if shards > 1 {
					t.Parallel()
				}
				s := newAcesSim(t, 1)
				home := s.create(map[string]any{"name": "Runs", "campaign": id, "pvLevel": "standard", "spLevel": "standard", "pilots": simPilots, "units": simUnits})
				scout := s.scout()
				for i := shard * step; i < len(runs); i += step * shards {
					s.run(b, runs[i], home, scout, i%20 == 0)
				}
			})
		}
	}
}

// run plays a run with one unit, and checks that it ends the campaign holding what it should; pages also reads each sortie's page then.
func (s *acesSim) run(b *aces.Book, w simRun, home, unit string, pages bool) {
	s.t.Helper()
	s.put(b, simPlace{})
	s.trail = []string{"the run " + w.key}
	for k, sid := range w.order {
		so, _ := b.Sortie(sid)
		_, held := bookProgress(b, s.load().Force)
		if code, text := s.start(*so, w.plays[k], [][]string{{unit}}, map[string]string{unit: "Ash"}, "Ash", nil); code != http.StatusOK {
			s.fail("start %s: %d %s", sid, code, text)
		}
		s.checkBuilt(*so, held, w.plays[k])
		s.complete(b, *so, w.plays[k], map[string]simEnd{unit: {state: map[string]any{}, crew: "fine"}})
	}
	f := s.load()
	if len(f.next(b)) != 0 || !acesCampaignComplete(f.Force) {
		s.fail("the campaign isn't complete")
	}
	if _, held := bookProgress(b, f.Force); !maps.Equal(held, w.held) {
		s.fail("it ends holding %v, not %v", held, w.held)
	}
	s.page(home)
	if pages {
		for _, sid := range w.order {
			s.page(home + sid + "/")
		}
	}
}

// scout is a unit of the force with RCN, for the option that needs one, that a 'Mech pilot can take.
func (s *acesSim) scout() string {
	s.t.Helper()
	for _, u := range s.load().Units {
		if cu, _ := catalog.ByName(u.Unit); cu.ASType == "BM" && slices.Contains(cu.ASSpecials, "RCN") {
			return u.ID
		}
	}
	s.fail("no unit with RCN")
	return ""
}

// TestAcesSimCounts plays each sortie of each book at every SP difficulty with every number of what its objectives count (0 to 12) and of each Reconnaissance
// option, and fails it in every way: no objective, only the others, and the primary past its failing count. A failure leaves the force where it was.
func TestAcesSimCounts(t *testing.T) {
	for _, id := range aces.BookIDs() {
		t.Run(id, func(t *testing.T) {
			b, _ := aces.BookFor(id)
			from := map[string]simPlace{} // a place each sortie can be played from, holding the most keywords found
			queue, seen := []simPlace{{"", aces.Held{}}}, map[string]bool{}
			for len(queue) > 0 {
				at := queue[0]
				queue = queue[1:]
				done := map[string]bool{at.last: at.last != ""}
				open := b.Available(done, at.held)
				for _, so := range b.Sorties {
					if !open[so.ID] || done[so.ID] {
						continue
					}
					if was, ok := from[so.ID]; !ok || len(at.held) > len(was.held) {
						from[so.ID] = at
					}
					for _, p := range simPlays(b, so, at.held) {
						to := simPlace{so.ID, simHeld(b, so, at.held, p)}
						if k := to.last + fmt.Sprint(to.held); !seen[k] {
							seen[k] = true
							queue = append(queue, to)
						}
					}
				}
			}
			levels, played := []string{"standard"}, 0
			if simFull() {
				levels = []string{"rookie", "standard", "veteran", "elite", "legendary"}
			}
			for _, level := range levels {
				s := newAcesSim(t, 1)
				s.create(map[string]any{"name": "Counts", "campaign": id, "pvLevel": "standard", "spLevel": level, "pilots": simPilots, "units": simUnits})
				scout := s.scout()
				for _, so := range b.Sorties {
					at := from[so.ID]
					base := simPlays(b, so, at.held)[0]
					var plays []simPlay
					vary := func(objectives []int, counts map[int]int, picks map[int]int) {
						met := map[int]bool{}
						for _, i := range objectives {
							met[i] = true
						}
						for i, n := range counts {
							if limit := so.CountLimit(i, met); limit > 0 && n > limit {
								return // refused: see TestAcesCountLimits
							}
						}
						won := slices.ContainsFunc(objectives, func(i int) bool { return slices.Contains(so.Primaries(), i) })
						for _, i := range objectives {
							if won && so.Objectives[i].NeedsCount && counts[i] == 0 {
								return // refused: see TestAcesConvoyObjectives
							}
						}
						p := base
						p.objectives, p.counts = objectives, counts
						if picks != nil {
							p.picks = picks
						}
						plays = append(plays, p)
					}
					prim := so.Primaries()
					for i, o := range so.Objectives {
						if o.Each == nil {
							continue
						}
						for n := range 13 {
							if !simFull() && n > 1 && n != 8 {
								continue
							}
							if slices.Contains(prim, i) {
								vary([]int{i}, map[int]int{i: n}, nil)
							} else {
								vary([]int{prim[0], i}, map[int]int{i: n}, nil)
							}
						}
					}
					for i, r := range so.Recon {
						for n := 1; n <= r.Max && r.Offered(at.held); n++ {
							vary(base.objectives, base.counts, map[int]int{i: n})
						}
					}
					var others []int // every objective but the primary ones: a failure all the same
					for i := range so.Objectives {
						if !slices.Contains(prim, i) {
							others = append(others, i)
						}
					}
					vary([]int{}, map[int]int{}, nil)
					vary(others, map[int]int{}, nil)
					for i, r := range so.Results {
						if r.After == "" {
							continue
						}
						// Claimed without the option it follows from: refused, the sortie still in progress.
						s.put(b, at)
						s.trail = []string{fmt.Sprintf("%s claiming %s", so.ID, r.Label)}
						if code, text := s.start(so, simPlay{}, [][]string{{scout}}, map[string]string{scout: "Ash"}, "Ash", nil); code != http.StatusOK {
							s.fail("start %s: %d %s", so.ID, code, text)
						}
						if code, text := s.json("/api/aces/sortie/complete", map[string]any{"force": s.id, "playedOn": "2026-12-24", "objectives": prim[:1], "results": []int{i},
							"units": map[string]any{scout: map[string]any{"crew": "fine"}}, "mvp": s.load().Pilots[0].ID}); code != http.StatusBadRequest || s.load().Force.Operation == nil {
							s.fail("completed: %d %s", code, text)
						}
					}
					for _, p := range plays {
						s.put(b, at)
						s.trail = []string{fmt.Sprintf("%s at %s holding %v", level, at.last, at.held)}
						before := s.load()
						if code, text := s.start(so, p, [][]string{{scout}}, map[string]string{scout: "Ash"}, "Ash", nil); code != http.StatusOK {
							s.fail("start %s: %d %s", so.ID, code, text)
						}
						s.complete(b, so, p, map[string]simEnd{scout: {state: map[string]any{}, crew: "fine"}})
						played++
						after := s.load()
						if so := after.Force.Sorties[len(after.Force.Sorties)-1]; !so.Win && (!slices.EqualFunc(before.next(b), after.next(b), func(x, y aces.Sortie) bool { return x.ID == y.ID }) ||
							after.Force.Warchest() != before.Force.Warchest()) {
							s.fail("a failure changed what the force can play or holds")
						}
					}
				}
			}
			t.Logf("%s: %d sorties played", id, played)
		})
	}
}

// simVTOL is a VTOL, whose Fuel Hit crashes it.
func simVTOL(t *testing.T) string {
	t.Helper()
	for _, n := range []string{"CVWarriorAttackHelicopter_H7", "CVYellowJacketGunship", "CVWarriorAttackHelicopter_H7C"} {
		if cu, ok := catalog.ByName(n); ok && strings.Contains(cu.ASMove, "v") {
			return n
		}
	}
	t.Fatal("no VTOL in the catalog")
	return ""
}

// TestAcesSimDamage reads every amount of damage each kind of unit can hold in MekBay with every pair of critical hits, then completes a sortie for every way a
// unit can come out of a battle: each damage level, Salvage Check, Crew Check, reason for being out of play and critical hit reported, its crew named or not.
func TestAcesSimDamage(t *testing.T) {
	s := newAcesSim(t, 1)
	units := append(slices.Clone(simUnits), simVTOL(t))
	pilots := []map[string]any{{"callsign": "Ash", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Birch", "type": "CV", "sp": map[string]int{"skill": 150}},
		{"callsign": "Cedar", "type": "BA", "sp": map[string]int{"skill": 150}}, {"callsign": "Doum", "type": "BM", "sp": map[string]int{"skill": 150}}}
	s.create(map[string]any{"name": "Damage", "campaign": "custom", "pvLevel": "rookie", "spLevel": "standard", "pilots": pilots, "units": units})
	f := s.load()
	so := aces.Sortie{ID: "01", Title: "Ours", ForcePV: 900, PilotSPCap: 75, Objectives: []aces.Objective{{Label: "Primary", SP: 1500}}}
	win := simPlay{objectives: []int{0}}
	wolf := f.Units[0].ID
	state := func(armor, internal int, crits ...string) map[string]any {
		list := []any{}
		for _, k := range crits {
			list = append(list, map[string]any{"key": k, "timestamp": 1.0})
		}
		return map[string]any{"armor": []any{float64(armor), 0.0}, "internal": []any{float64(internal), 0.0}, "crits": list}
	}
	level := func(cu catalog.Unit, armor, internal int, crits ...string) string { // rulebook: the repair table's levels
		twice := func(k string) bool { return len(crits) == 2 && crits[0] == k && crits[1] == k }
		switch left := cu.ASStruct - internal; {
		case left <= 0, twice("engine"), twice("crew"):
			return "destroyed"
		case armor == cu.ASArmor && 2*left <= cu.ASStruct:
			return "crippled"
		case internal > 0 || len(crits) > 0:
			return "structure"
		case armor > 0:
			return "armor"
		}
		return ""
	}

	// Every reading of the card, all the units at once.
	all := []string{}
	for _, u := range f.Units {
		all = append(all, u.ID)
	}
	if code, text := s.start(so, win, [][]string{all}, map[string]string{wolf: "Ash"}, "Ash", nil); code != http.StatusOK {
		s.fail("start: %d %s", code, text)
	}
	critSets := [][]string{{}}
	for i, a := range aces.CritKeys {
		critSets = append(critSets, []string{a})
		for _, c := range aces.CritKeys[i:] {
			critSets = append(critSets, []string{a, c})
		}
	}
	type reading struct {
		armor, internal int
		crits           []string
	}
	read := map[string][]reading{}
	most := 0
	for _, u := range f.Units {
		cu, _ := catalog.ByName(u.Unit)
		for a := range cu.ASArmor + 1 {
			for i := range cu.ASStruct + 1 {
				for _, c := range critSets {
					if len(c) == 0 || cu.ASType != "BA" && cu.ASType != "CI" { // they take no critical hits
						read[u.ID] = append(read[u.ID], reading{a, i, c})
					}
				}
			}
		}
		most = max(most, len(read[u.ID]))
	}
	step := 1
	if !simFull() {
		step = 17
	}
	readings := 0
	for n := 0; n < most; n += step {
		battle := map[string]map[string]any{}
		for id, list := range read {
			x := list[n%len(list)]
			battle[id] = map[string]any{"id": id, "state": state(x.armor, x.internal, x.crits...)}
		}
		s.mb.mu.Lock()
		s.mb.battleUnits = battle
		s.mb.mu.Unlock()
		var rep acesReport
		if err := json.Unmarshal([]byte(s.page("/api/aces/sortie/report?force="+s.id)), &rep); err != nil {
			t.Fatal(err)
		}
		for _, u := range rep.Units {
			x := read[u.ID][n%len(read[u.ID])]
			cu, _ := catalog.ByName(f.Units[slices.IndexFunc(f.Units, func(y storage.AcesUnit) bool { return y.ID == u.ID })].Unit)
			crew := []string{"", "wounded", "killed"}[len(slices.DeleteFunc(slices.Clone(x.crits), func(k string) bool { return k != "crew" }))]
			if want := level(cu, x.armor, x.internal, x.crits...); u.Damage != want || u.Crew != crew {
				t.Errorf("%s (A%d S%d) at %+v: %q, crew %q; want %q, crew %q", cu.Name, cu.ASArmor, cu.ASStruct, x, u.Damage, u.Crew, want, crew)
			}
			readings++
		}
	}

	// Every way out of a battle.
	played := 0
	for _, u := range f.Units {
		cu, _ := catalog.ByName(u.Unit)
		var ends []simEnd
		crits := cu.ASType != "BA" && cu.ASType != "CI"
		add := func(st map[string]any, damage, removed string, lost []bool, crews ...string) {
			for _, l := range lost {
				for _, c := range crews {
					ends = append(ends, simEnd{state: st, damage: damage, removed: removed, lost: l, crew: c})
				}
			}
		}
		no, either := []bool{false}, []bool{false, true}
		add(state(0, 0), "", "", no, "fine")
		add(state(1, 0), level(cu, 1, 0), "", no, "fine")
		for i := range cu.ASStruct {
			add(state(cu.ASArmor, i), level(cu, cu.ASArmor, i), "", no, "fine")
		}
		add(state(cu.ASArmor, cu.ASStruct), "destroyed", "", either, "fine", "wounded", "killed")
		if crits {
			add(state(0, 0, "crew"), level(cu, 0, 0, "crew"), "", no, "wounded")
			add(state(cu.ASArmor, cu.ASStruct, "crew"), "destroyed", "", either, "wounded")
			add(state(0, 0, "crew", "crew"), "destroyed", "", either, "killed")
			add(state(0, 0, "engine", "engine"), "destroyed", "", either, "fine", "wounded", "killed")
		}
		for _, why := range aces.RemovalReasons(cu) {
			switch why.Value {
			case aces.RemovedCrewCrit:
				add(nil, "destroyed", why.Value, either, "killed")
			case aces.RemovedAmmo, aces.RemovedCrash:
				add(nil, "destroyed", why.Value, []bool{true}, "fine", "wounded", "killed")
			default:
				add(nil, "destroyed", why.Value, either, "fine", "wounded", "killed")
			}
		}
		flyer := ""
		for _, p := range pilots {
			if acesCanFly(p["type"].(string), cu.ASType) && (flyer == "" || u.ID != wolf) {
				flyer = p["callsign"].(string)
			}
		}
		for _, named := range either {
			for k, e := range ends {
				if !simFull() && (k+played)%9 != 0 || named && flyer == "" {
					played++
					continue
				}
				// Another unit with a pilot stays unhurt beside it: every sortie has a commander.
				beside, crew, leader := wolf, map[string]string{}, "Ash"
				if u.ID == wolf {
					beside, leader = f.Units[1].ID, "Doum"
				}
				if flyer == leader {
					leader = "Doum"
				}
				crew[beside] = leader
				if named {
					crew[u.ID] = flyer
				}
				s.put(nil, simPlace{})
				s.trail = []string{fmt.Sprintf("%s, named %v: %+v", cu.Name, named, e)}
				if code, text := s.start(so, win, [][]string{{u.ID, beside}}, crew, leader, nil); code != http.StatusOK {
					s.fail("start: %d %s", code, text)
				}
				s.complete(nil, so, win, map[string]simEnd{u.ID: e, beside: {state: state(0, 0), crew: "fine"}})
				played++
			}
		}
	}
	t.Logf("%d readings, %d ways out of a battle", readings, played)
}
