package site

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// The Aces simulator plays coded campaigns through the site's own endpoints, with a fake MekBay that gives back whatever damage a sortie needs, and checks
// every answer against sums of its own. TestAcesSimRoutes takes every sortie from every set of keywords a force can reach it with; TestAcesSimCampaigns plays
// whole campaigns at random (damage, deaths, failures, debt, purchases, aborts, undo, rollbacks, imports). By default both run a small share; ACES_SIM=<n>
// plays n campaigns of each book, and ACES_SIM_ROUTES=full every route. ACES_SIM_SEED repeats one campaign, ACES_SIM_DUMP=<file> writes each sortie completed
// (its report, request and result) as JSON lines.

// acesSim is one simulated account.
type acesSim struct {
	t      *testing.T
	h      http.Handler
	store  *storage.Store
	mb     *fakeMekBay
	cookie *http.Cookie
	pt     string
	rng    *rand.Rand
	id     string   // the force being played
	trail  []string // what was done to it, for a failure's message
	dump   *os.File
	lean   bool // spends all it has, so that a bad sortie leaves it in debt
	hired  int  // recruits so far, so that no callsign repeats
}

func newAcesSim(t *testing.T, seed uint64) *acesSim { return newSim(t, seed, "../../campaigns") }

func newSim(t *testing.T, seed uint64, campaigns string) *acesSim {
	t.Helper()
	store, err := storage.OpenSQLite(t.TempDir() + "/sim.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	mb := &fakeMekBay{hangar: startingHangar()}
	s := &acesSim{t: t, h: NewHandler(campaigns, store, WithMekBay(mb), withoutSeedLimit), store: store, mb: mb, rng: rand.New(rand.NewPCG(seed, 1))}
	const account = "acessimulator2026"
	rec := s.do("POST", "/api/seed", "application/x-www-form-urlencoded", url.Values{"seed": {account}}.Encode())
	s.cookie, s.pt = rec.Result().Cookies()[0], playthroughID(account)
	s.form("/api/account", url.Values{"account": {"Simulator"}})
	if path := os.Getenv("ACES_SIM_DUMP"); path != "" {
		if s.dump, err = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.dump.Close() })
	}
	return s
}

func (s *acesSim) do(method, path, kind, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://example.com"+path, strings.NewReader(body))
	req.Header.Set("Origin", "http://example.com")
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	if s.cookie != nil {
		req.AddCookie(s.cookie)
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	return rec
}

func (s *acesSim) form(path string, v url.Values) (int, string) {
	rec := s.do("POST", path, "application/x-www-form-urlencoded", v.Encode())
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func (s *acesSim) json(path string, v any) (int, string) {
	b, err := json.Marshal(v)
	if err != nil {
		s.t.Fatal(err)
	}
	rec := s.do("POST", path, "application/json", string(b))
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func (s *acesSim) note(format string, a ...any) { s.trail = append(s.trail, fmt.Sprintf(format, a...)) }

func (s *acesSim) fail(format string, a ...any) {
	s.t.Helper()
	s.t.Fatalf("%s\nafter:\n  %s", fmt.Sprintf(format, a...), strings.Join(s.trail, "\n  "))
}

// must posts a change the rules allow: anything but 200 is a bug.
func (s *acesSim) must(what, path string, v map[string]any) {
	s.t.Helper()
	s.note("%s", what)
	v["force"] = s.id
	if code, text := s.json(path, v); code != http.StatusOK {
		s.fail("%s: %d %s", what, code, text)
	}
}

func (s *acesSim) page(path string) string {
	s.t.Helper()
	rec := s.do("GET", path, "", "")
	if rec.Code != http.StatusOK {
		s.fail("GET %s: %d %s", path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// simForce is a force as stored, what the simulator reads between its steps.
type simForce struct {
	Force  storage.AcesForce
	Units  []storage.AcesUnit
	Pilots []pilot.AcesPilot
}

func (s *acesSim) load() simForce {
	s.t.Helper()
	f, u, p, err := s.store.AcesForce(context.Background(), s.pt, s.id)
	if err != nil {
		s.fail("load the force: %v", err)
	}
	return simForce{f, u, p}
}

func (f simForce) alive() []storage.AcesUnit {
	return slices.DeleteFunc(slices.Clone(f.Units), func(u storage.AcesUnit) bool { return u.Lost })
}

func (f simForce) living() []pilot.AcesPilot {
	return slices.DeleteFunc(slices.Clone(f.Pilots), func(p pilot.AcesPilot) bool { return p.Fallen })
}

// next are the sorties the force's path offers now.
func (f simForce) next(b *aces.Book) []aces.Sortie {
	if b == nil { // free-form: whatever the players say, for eight sorties
		n := len(f.Force.Sorties) + 1
		if n > 8 {
			return nil
		}
		return []aces.Sortie{{ID: fmt.Sprintf("%02d", n), Title: "Ours", ForcePV: 150 + 20*n, PilotSPCap: 75 + n,
			Objectives: []aces.Objective{{Label: "Primary", SP: 100 * n}, {Label: "Other", SP: 333}}}}
	}
	completed, held := simProgress(b, f.Force)
	open := b.Available(completed, held)
	var out []aces.Sortie
	for _, so := range b.Sorties {
		if open[so.ID] && !completed[so.ID] {
			out = append(out, so)
		}
	}
	return out
}

// simProgress is bookProgress, for a free-form force too (b nil: nothing completed, nothing held).
func simProgress(b *aces.Book, f storage.AcesForce) (map[string]bool, aces.Held) {
	if b == nil {
		return map[string]bool{}, aces.Held{}
	}
	return bookProgress(b, f)
}

func simPercent(n, pct int) int { // rounded to the nearest, halves up, below 0 too
	n = n*pct + 50
	if n < 0 {
		return -((-n + 99) / 100)
	}
	return n / 100
}

func pick[T any](r *rand.Rand, list []T) T { return list[r.IntN(len(list))] }

// simPlay is what the players do on a sortie: the plan they start it with and what they report.
type simPlay struct {
	picks      map[int]int // Reconnaissance options taken, by index
	objectives []int
	counts     map[int]int
	results    []int
	outcome    string
	extra      []string // keywords added on the Keywords step
	waypoints  int
}

func (p simPlay) String() string {
	return fmt.Sprintf("recon %v, objectives %v %v, results %v, outcome %q, extra %v, waypoints %d", p.picks, p.objectives, p.counts, p.results, p.outcome, p.extra, p.waypoints)
}

// simEnd is what became of a unit: its state in MekBay (nil: deleted there), its Salvage and Crew Checks, and why it was removed.
type simEnd struct {
	state   map[string]any
	damage  string
	lost    bool
	crew    string
	removed string
}

// start launches a sortie with these units (each with the pilot given, if any), and returns what MekBay was asked to build.
func (s *acesSim) start(so aces.Sortie, p simPlay, players [][]string, crew map[string]string, commander string, variants map[string]string) (int, string) {
	n, _ := strconv.Atoi(so.ID)
	v := url.Values{"force": {s.id}, "sortie_number": {strconv.Itoa(n)}, "sortie_name": {so.Title}, "book_pv": {strconv.Itoa(so.ForcePV)}, "players": {strconv.Itoa(len(players))}, "commander": {commander}}
	for i, units := range players {
		pre := fmt.Sprintf("p%d_", i+1)
		for _, u := range units {
			v.Add(pre+"units", u)
			if c := crew[u]; c != "" {
				v.Add(pre+"assign_unit", u)
				v.Add(pre+"assign_pilot", c)
			}
		}
	}
	for _, i := range slices.Sorted(maps.Keys(p.picks)) {
		v.Add("recon_pick", fmt.Sprintf("%d:%d", i, p.picks[i]))
	}
	for _, u := range slices.Sorted(maps.Keys(variants)) {
		v.Add("variant_unit", u)
		v.Add("variant_to", variants[u])
	}
	return s.form("/api/aces/sortie/start", v)
}

// expected is what completing a sortie should come to, worked out from the rules apart from the site's code.
type simExpected struct {
	win                          bool
	earnings, pilotsSP, warchest int
	keywords                     aces.Held
	sp                           map[string]int // pilot ID -> SP earned
}

func (s *acesSim) expect(b *aces.Book, so aces.Sortie, before simForce, p simPlay, ends map[string]simEnd, mvp string) simExpected {
	_, held := simProgress(b, before.Force)
	e := simExpected{keywords: maps.Clone(held), sp: map[string]int{}, warchest: before.Force.Warchest()}
	gain, prim, salvage := 0, so.Primaries(), 0
	var grants []string
	for _, i := range p.objectives {
		o := so.Objectives[i]
		if o.FailsAt > 0 && p.counts[i] >= o.FailsAt {
			continue
		}
		sp := o.SP
		if o.Each != nil {
			sp += o.Each.SP * p.counts[i]
		}
		if o.SPFromBook {
			sp = p.counts[i] // what the players entered
		}
		if sp < 0 && !o.Negative {
			sp = 0
		}
		gain += sp
		grants = append(grants, o.Grants...)
		e.win = e.win || slices.Contains(prim, i)
	}
	if !e.win {
		return e
	}
	grants = append(grants, so.Grants...)
	grants = append(grants, p.extra...)
	if p.outcome != "" {
		grants = append(grants, p.outcome)
	}
	cost := p.waypoints
	for i, n := range p.picks {
		grants = append(grants, so.Recon[i].Grants...)
		cost += so.Recon[i].Cost(held) * n
	}
	for _, i := range p.results {
		gain += so.Results[i].SP
		grants = append(grants, so.Results[i].Grants...)
		if so.Results[i].Salvage != "" {
			cu, _ := catalog.ByName(so.Results[i].Salvage)
			salvage += 100 * cu.ASSize
		}
	}
	for _, g := range grants {
		if id, n := aces.KeywordRef(g); b.Counted(g) {
			e.keywords[id] += n
		} else {
			e.keywords[id] = 1
		}
	}
	level, _ := aces.DifficultyByID(before.Force.SPLevel)
	rate := map[string]int{"": 0, "armor": 20, "structure": 40, "crippled": 60, "destroyed": 100}
	cost += salvage
	pilotIn := map[string]string{}
	for _, pp := range before.Force.Operation.Plan.Players {
		for u, id := range pp.Crew {
			pilotIn[u] = id
		}
	}
	killed := map[string]bool{}
	halves := 0
	cost += 150 * before.Force.Recruits
	for id, end := range ends {
		u := before.Units[slices.IndexFunc(before.Units, func(u storage.AcesUnit) bool { return u.ID == id })]
		cu, _ := catalog.ByName(u.Unit)
		if !end.lost {
			if !cu.ENE {
				cost += 20
			}
			size := cu.ASSize
			if cu.ASType == "BM" || cu.ASType == "IM" {
				size *= 2
			}
			halves += size * rate[end.damage]
		}
		switch pid := pilotIn[id]; {
		case end.crew == "wounded", end.crew == "killed" && pid == "":
			cost += 100
		case end.crew == "killed":
			killed[pid] = true
		}
	}
	e.earnings = simPercent(gain, level.Percent) - cost - halves/2
	took, sat := 0, 0
	for _, pl := range before.living() {
		if slices.Contains(slices.Collect(maps.Values(pilotIn)), pl.ID) {
			if !killed[pl.ID] {
				took++
			}
		} else {
			sat++
		}
	}
	full, half := 0, 0
	if e.earnings > 0 && e.warchest+e.earnings > 0 && took+sat > 0 {
		full, half = so.PilotSPCap, so.PilotSPCap/2
		if full*took+half*sat > e.earnings {
			full = 2 * e.earnings / (2*took + sat)
			half = full / 2
		}
	}
	e.pilotsSP = full*took + half*sat
	e.warchest += e.earnings - e.pilotsSP
	for _, pl := range before.living() {
		switch {
		case killed[pl.ID]:
			e.sp[pl.ID] = 0
		case slices.Contains(slices.Collect(maps.Values(pilotIn)), pl.ID):
			e.sp[pl.ID] = full
			if pl.ID == mvp {
				e.sp[pl.ID] += 20
			}
		default:
			e.sp[pl.ID] = half
		}
	}
	return e
}

// complete reports a sortie as the wizard would and checks everything it changed.
func (s *acesSim) complete(b *aces.Book, so aces.Sortie, p simPlay, ends map[string]simEnd) {
	s.t.Helper()
	battle := map[string]map[string]any{}
	units := map[string]any{}
	for id, e := range ends {
		if e.state != nil {
			battle[id] = map[string]any{"id": id, "state": e.state}
		}
		units[id] = map[string]any{"damage": e.damage, "lost": e.lost, "crew": e.crew, "removed": e.removed}
	}
	s.mb.mu.Lock()
	s.mb.battleUnits = battle
	s.mb.mu.Unlock()
	before := s.load()
	reportText := s.page("/api/aces/sortie/report?force=" + s.id)
	var rep acesReport
	if err := json.Unmarshal([]byte(reportText), &rep); err != nil {
		s.fail("report: %v", err)
	}
	if len(rep.Units) != len(ends) {
		s.fail("sortie %s's report lists %d of %d units", so.ID, len(rep.Units), len(ends))
	}
	for _, u := range rep.Units {
		if want := ends[u.ID]; u.Damage != want.damage || u.Missing != (want.state == nil) {
			s.fail("%s in the report: damage %q, missing %v; want %q (%+v)", u.Name, u.Damage, u.Missing, want.damage, want.state)
		}
	}
	s.page("/api/aces/sortie/status?force=" + s.id)
	mvp := ""
	for _, rp := range rep.Pilots { // the first who took part and survived
		if rp.Played && ends[rp.UnitID].crew != "killed" && mvp == "" {
			mvp = rp.ID
		}
	}
	want := s.expect(b, so, before, p, ends, mvp)
	req := map[string]any{"force": s.id, "playedOn": "2026-12-24", "objectives": append([]int{}, p.objectives...), "counts": p.counts, "results": append([]int{}, p.results...), "outcome": p.outcome,
		"keywords": append([]string{}, p.extra...), "waypoints": p.waypoints, "units": units, "mvp": mvp}
	if b == nil {
		other := 0
		if slices.Contains(p.objectives, 1) {
			other = so.Objectives[1].SP
		}
		req["primaryMet"], req["primary"], req["other"], req["cap"] = slices.Contains(p.objectives, 0), so.Objectives[0].SP, other, so.PilotSPCap
	}
	s.note("complete %s: %s", so.ID, p)
	code, text := s.json("/api/aces/sortie/complete", req)
	if code != http.StatusOK {
		s.fail("complete %s: %d %s", so.ID, code, text)
	}
	after := s.load()
	got := after.Force.Sorties[len(after.Force.Sorties)-1]
	if after.Force.Operation != nil {
		s.fail("the sortie is still in progress")
	}
	_, held := simProgress(b, after.Force)
	if got.Win != want.win || got.Earnings != want.earnings || got.PilotsSP != want.pilotsSP || after.Force.Warchest() != want.warchest || !maps.Equal(held, want.keywords) {
		s.fail("%s logged win %v, earnings %d, pilots %d, warchest %d, keywords %v; want %+v\nends %+v", so.ID, got.Win, got.Earnings, got.PilotsSP, after.Force.Warchest(), held, want, ends)
	}
	for _, was := range before.Pilots {
		i := slices.IndexFunc(after.Pilots, func(x pilot.AcesPilot) bool { return x.ID == was.ID })
		now := after.Pilots[i]
		if now.TotalSP != was.TotalSP+want.sp[was.ID] {
			s.fail("%s has %d SP after %d, want +%d", now.Callsign, now.TotalSP, was.TotalSP, want.sp[was.ID])
		}
		unit := ""
		for _, pp := range before.Force.Operation.Plan.Players {
			for u, pid := range pp.Crew {
				if pid == was.ID {
					unit = u
				}
			}
		}
		if want.win && !was.Fallen && (now.Wounded != (ends[unit].crew == "wounded") || now.Fallen != (ends[unit].crew == "killed")) {
			s.fail("%s is wounded %v, fallen %v after %+v", now.Callsign, now.Wounded, now.Fallen, ends[unit])
		}
	}
	for _, was := range before.Units {
		i := slices.IndexFunc(after.Units, func(x storage.AcesUnit) bool { return x.ID == was.ID })
		if now := after.Units[i]; now.Lost != (was.Lost || want.win && ends[was.ID].lost) {
			s.fail("%s lost: %v after %+v", now.Unit, now.Lost, ends[was.ID])
		}
	}
	if s.dump != nil {
		line, _ := json.Marshal(map[string]any{"report": json.RawMessage(reportText), "request": req, "win": got.Win, "earnings": got.Earnings, "pilotsSP": got.PilotsSP, "warchest": after.Force.Warchest(),
			"grants": got.Keywords})
		_, _ = s.dump.Write(append(line, '\n'))
	}
}

// create makes a force and returns its URL; its ID is the one played from then on.
func (s *acesSim) create(v map[string]any) string {
	s.t.Helper()
	s.trail = nil
	s.note("create %v", v)
	code, text := s.json("/api/aces/force", v)
	if code != http.StatusOK {
		s.fail("create: %d %s", code, text)
	}
	var made struct{ ID, URL string }
	_ = json.Unmarshal([]byte(text), &made)
	s.id = made.ID
	return made.URL
}

var simPilots = []map[string]any{{"callsign": "Ash", "type": "BM", "sp": map[string]int{"skill": 150}}, {"callsign": "Birch", "type": "CV", "sp": map[string]int{"skill": 150}},
	{"callsign": "Cedar", "type": "BA", "sp": map[string]int{"skill": 90, "edge_abilities": 60}, "abilities": []string{"assassin"}},
	{"callsign": "Doum", "type": "BM", "sp": map[string]int{"edge_tokens": 150}}}

// simUnits is a starting force with every kind of unit: OMNI 'Mechs, vehicles, a VTOL, battle armor and infantry, some with ENE.
var simUnits = []string{"BMMadCat_Prime", "BMKoshi_E", "BMDasher_Prime", "BMOstscout_OTT9S", "CVScorpionLightTank_Ultra", "CVManticoreHeavyTank", "BAKoboldBattleArmorIIC_Sqd4",
	"CIPirate_LadyDeathsPacificationSquads", "SVSaviorRepairVehicle"}

// TestAcesSimRoutes plays every sortie of each book from every set of keywords a force can come to it with, each Reconnaissance option, objective, result and
// outcome taken and left. The full run (ACES_SIM_ROUTES=full) takes every combination that changes what the force holds; the short one each new sight of one.
func TestAcesSimRoutes(t *testing.T) {
	full := simFull()
	for _, id := range aces.BookIDs() {
		t.Run(id, func(t *testing.T) {
			s := newAcesSim(t, 1)
			b, _ := aces.BookFor(id)
			home := s.create(map[string]any{"name": "Routes", "campaign": id, "pvLevel": "standard", "spLevel": "standard", "pilots": simPilots, "units": simUnits})
			scout := s.scout()
			key := func(p simPlace) string { return p.last + fmt.Sprint(p.held) }
			put := func(p simPlace) { s.put(b, p) }
			queue, seen, done, played := []simPlace{{"", aces.Held{}}}, map[string]bool{}, map[string]bool{}, 0
			reached := map[string]bool{}
			for len(queue) > 0 {
				at := queue[0]
				queue = queue[1:]
				put(at)
				f := s.load()
				offers := f.next(b)
				last, _ := b.Sortie(at.last)
				if len(offers) == 0 && !last.Finale {
					t.Errorf("a force that completed %s holding %v can't go on", at.last, at.held)
				}
				gate := at.last // what the place refuses, by all it depends on
				for _, so := range offers {
					gate += " " + so.ID + simReads(so, at.held)
				}
				if full || !done[gate] {
					done[gate] = true
					s.refused(b, at, offers, scout)
				}
				for _, so := range offers {
					reached[at.last+" to "+so.ID] = true
					for _, p := range simPlays(b, so, at.held) {
						to := simPlace{so.ID, simHeld(b, so, at.held, p)}
						// What this play is a first of: every option by itself, and (full) every place it leads from and to.
						news := []string{so.ID + p.String()}
						if full {
							news = append(news, key(at)+" to "+key(to), so.ID+p.String()+simReads(so, at.held))
						}
						fresh := slices.ContainsFunc(news, func(k string) bool { return !done[k] })
						if !seen[key(to)] {
							seen[key(to)] = true
							queue = append(queue, to)
							fresh = fresh || full
						}
						if !fresh {
							continue
						}
						for _, k := range news {
							done[k] = true
						}
						played++
						s.trail = []string{fmt.Sprintf("at %s holding %v", at.last, at.held)}
						put(at)
						s.note("start %s: %s", so.ID, p)
						if code, text := s.start(so, p, [][]string{{scout}}, map[string]string{scout: "Ash"}, "Ash", nil); code != http.StatusOK {
							s.fail("start %s: %d %s", so.ID, code, text)
						}
						s.checkBuilt(so, at.held, p)
						s.complete(b, so, p, map[string]simEnd{scout: {state: map[string]any{}, crew: "fine"}})
						if played%20 == 0 {
							s.page(home)
							s.page(home + so.ID + "/")
						}
					}
				}
			}
			t.Logf("%s: %d places, %d sorties played", id, len(seen), played)
			for _, so := range b.Sorties {
				for _, br := range so.Branches {
					if !reached[so.ID+" to "+br.To] {
						t.Errorf("no route ever opens %s to %s (needs %s)", so.ID, br.To, br.Requires)
					}
				}
			}
		})
	}
}

// simPlace is where a route has taken a force: the last sortie it completed and the keywords it holds, all that the book's path reads.
type simPlace struct {
	last string
	held aces.Held
}

// put stands the force at a place, as it was created but for that.
func (s *acesSim) put(b *aces.Book, p simPlace) {
	s.t.Helper()
	db := s.store.DB()
	for _, q := range []string{`DELETE FROM aces_sorties WHERE force_id = ?`, `DELETE FROM aces_operations WHERE force_id = ?`, `UPDATE aces_pilots SET sp_total = 150, wounded = 0, fallen = 0 WHERE force_id = ?`,
		`UPDATE aces_units SET lost = 0 WHERE force_id = ?`, `DELETE FROM aces_crit_reports WHERE force_id = ?`} {
		if _, err := db.Exec(q, s.id); err != nil {
			s.t.Fatal(err)
		}
	}
	for _, q := range []string{`DELETE FROM campaign_history WHERE campaign = ?`, `DELETE FROM campaign_checkpoints WHERE campaign = ?`} {
		if _, err := db.Exec(q, storage.AcesCampaign(s.id)); err != nil {
			s.t.Fatal(err)
		}
	}
	if p.last == "" {
		return
	}
	grants := []string{}
	for k, n := range p.held {
		if b.Counted(k) {
			k += "-" + strconv.Itoa(n)
		}
		grants = append(grants, k)
	}
	effects, _ := json.Marshal(storage.AcesSortieEffects{Grants: grants})
	n, _ := strconv.Atoi(p.last)
	if _, err := db.Exec(`INSERT INTO aces_sorties (force_id, seq, played_on, number, name, win, log, earnings, pilots_sp, keywords, effects) VALUES (?, 1, '2026-12-24', ?, 'x', 1, '{}', 0, 0, '', ?)`, s.id, n, string(effects)); err != nil {
		s.t.Fatal(err)
	}
}

// simReads is what of the keywords held a sortie itself depends on: the options open and their prices, and the forces built.
func simReads(so aces.Sortie, held aces.Held) string {
	var out []string
	has := func(k string) { out = append(out, fmt.Sprint(k, held.Has(k))) }
	for _, r := range so.Recon {
		for _, k := range r.Requires {
			has(k)
		}
		if r.Cheaper != nil {
			has(r.Cheaper.With)
		}
		if r.With != nil {
			has(r.With.Keyword)
		}
	}
	for _, o := range so.Forces() {
		if o.Keyword != nil {
			has(o.Keyword.Keyword)
		}
	}
	return strings.Join(out, " ")
}

// refused checks that a place takes no sortie but those it offers, and no Reconnaissance option but those open to it.
func (s *acesSim) refused(b *aces.Book, at simPlace, offers []aces.Sortie, unit string) {
	s.t.Helper()
	s.put(b, at)
	s.trail = []string{fmt.Sprintf("at %s holding %v", at.last, at.held)}
	try := func(so aces.Sortie, p simPlay) {
		if code, _ := s.start(so, p, [][]string{{unit}}, map[string]string{unit: "Ash"}, "Ash", nil); code != http.StatusBadRequest {
			s.fail("started %s with %s: %d", so.ID, p, code)
		}
	}
	for _, so := range b.Sorties {
		if !slices.ContainsFunc(offers, func(x aces.Sortie) bool { return x.ID == so.ID }) {
			try(so, simPlay{})
			continue
		}
		for i, r := range so.Recon {
			if !r.Offered(at.held) {
				try(so, simPlay{picks: map[int]int{i: 1}})
			}
			try(so, simPlay{picks: map[int]int{i: max(1, r.Max) + 1}})
			if r.After != "" { // without the option it adds to
				try(so, simPlay{picks: map[int]int{i: 1}})
			}
			if r.NeedsSpecial != "" { // taken with no unit that has it
				had := unit
				unit = s.load().Units[0].ID
				try(so, simPlay{picks: map[int]int{i: 1}})
				unit = had
			}
		}
		if so.ReconOne {
			try(so, simPlay{})
			try(so, simPlay{picks: map[int]int{0: 1, 1: 1}})
		}
	}
}

// simHeld is what a force holds after a play.
func simHeld(b *aces.Book, so aces.Sortie, held aces.Held, p simPlay) aces.Held {
	grants := append(slices.Clone(so.Grants), p.extra...)
	if p.outcome != "" {
		grants = append(grants, p.outcome)
	}
	for _, i := range p.objectives {
		grants = append(grants, so.Objectives[i].Grants...)
	}
	for _, i := range p.results {
		grants = append(grants, so.Results[i].Grants...)
	}
	for i := range p.picks {
		grants = append(grants, so.Recon[i].Grants...)
	}
	out := maps.Clone(held)
	for _, g := range grants {
		if id, n := aces.KeywordRef(g); b.Counted(g) {
			out[id] += n
		} else {
			out[id] = 1
		}
	}
	return out
}

// subsets are every subset of a list.
func subsets(list []int) [][]int {
	out := [][]int{{}}
	for _, x := range list {
		for _, have := range slices.Clone(out) {
			out = append(out, append(slices.Clone(have), x))
		}
	}
	return out
}

// simRemoved says whether the list has an objective along with the one that removes it.
func simRemoved(so aces.Sortie, objectives []int) bool {
	return slices.ContainsFunc(objectives, func(i int) bool {
		return slices.ContainsFunc(objectives, func(j int) bool { return so.Objectives[j].Label == so.Objectives[i].NotWith })
	})
}

// simPlays are the ways to win a sortie: every set of Reconnaissance options open to the force, each primary objective, every set of the others and of the
// results, each outcome, and the keywords the book leaves to the players.
func simPlays(b *aces.Book, so aces.Sortie, held aces.Held) []simPlay {
	var open, others, results []int
	for i, r := range so.Recon {
		if r.Offered(held) {
			open = append(open, i)
		}
	}
	prim := so.Primaries()
	for i := range so.Objectives {
		if !slices.Contains(prim, i) {
			others = append(others, i)
		}
	}
	for i := range so.Results {
		results = append(results, i)
	}
	outcomes := so.Outcomes
	if len(outcomes) == 0 {
		outcomes = []string{""}
	}
	var out []simPlay
	for _, recon := range subsets(open) {
		if so.ReconOne && len(recon) != 1 {
			continue
		}
		taken := map[int]int{}
		for _, i := range recon {
			taken[i] = 1
		}
		if slices.ContainsFunc(recon, func(i int) bool { return !so.AfterMet(so.Recon[i].After, taken) }) {
			continue // an option can't be taken without the one it adds to
		}
		for _, one := range prim {
			for _, more := range subsets(others) {
				for _, res := range subsets(results) {
					if simRemoved(so, append([]int{one}, more...)) || slices.ContainsFunc(res, func(i int) bool { return !so.AfterMet(so.Results[i].After, taken) }) {
						continue
					}
					for k, outcome := range outcomes {
						p := simPlay{picks: map[int]int{}, objectives: append([]int{one}, more...), counts: map[int]int{}, results: res, outcome: outcome}
						for _, i := range recon {
							p.picks[i] = max(1, so.Recon[i].Max)
						}
						for _, i := range p.objectives {
							if so.Objectives[i].SPFromBook {
								p.counts[i] = 150 * (len(more) + k)
							}
							if so.Objectives[i].Each != nil {
								p.counts[i] = len(more) + k // some of them
								if so.Objectives[i].NeedsCount {
									p.counts[i] = max(1, p.counts[i])
								}
							}
						}
						met := map[int]bool{}
						for _, i := range p.objectives {
							met[i] = true
						}
						for i, n := range p.counts {
							if limit := so.CountLimit(i, met); limit > 0 {
								p.counts[i] = min(n, limit)
							}
						}
						out = append(out, p)
					}
				}
			}
		}
	}
	return out
}

// checkBuilt checks the forces MekBay was asked for: every unit of the book's, on one side or the other, less what the Reconnaissance removed.
func (s *acesSim) checkBuilt(so aces.Sortie, held aces.Held, p simPlay) {
	s.t.Helper()
	s.mb.mu.Lock()
	req := s.mb.battles[len(s.mb.battles)-1]
	s.mb.battles = s.mb.battles[:0]
	s.mb.mu.Unlock()
	// Each unit as "side unit skill damage", so a unit on the wrong side, or with the wrong crew or starting damage, shows.
	want := map[string]int{}
	line := func(side, unit string, skill, armor int, crits []string) string {
		return fmt.Sprintf("%s %s %d %d%v", side, unit, skill, armor, crits)
	}
	sided := ""
	for i := range p.picks {
		if x := so.Recon[i].SidesWith; x != "" {
			sided = x
		}
	}
	add := func(side string, list []aces.OpForUnit) {
		for _, u := range list {
			skill := aces.DefaultOpForSkill
			if u.Skill != nil {
				skill = *u.Skill
			}
			want[line(side, u.Unit, skill, 0, nil)] += max(1, u.Count)
		}
	}
	for side, o := range map[string]*aces.OpFor{"opfor": so.OpFor, "opfor2": so.OpFor2, "allies": so.Allies} {
		if o == nil {
			continue
		}
		if side == sided {
			side = "allies"
		} else if side == "opfor2" {
			side = "opfor"
		}
		add(side, o.Units)
		if k := o.Keyword; k != nil && held.Has(k.Keyword) == (k.If == "have") {
			add(side, k.Units)
		}
	}
	// find is the opposing line of a unit not damaged yet.
	find := func(unit string) string {
		for k, n := range want {
			if n > 0 && strings.HasPrefix(k, "opfor "+unit+" ") && strings.HasSuffix(k, " 0[]") {
				return k
			}
		}
		s.fail("sortie %s has no %s to change", so.ID, unit)
		return ""
	}
	remove := func(list []aces.OpForUnit) {
		for _, u := range list {
			want[find(u.Unit)] -= max(1, u.Count)
		}
	}
	for i := range p.picks {
		r := so.Recon[i]
		add("allies", r.Units)
		remove(r.Removes)
		if r.With != nil && held.Has(r.With.Keyword) {
			remove(r.With.Removes)
		}
		for _, d := range r.Damages {
			k := find(d.Unit)
			want[k]--
			want[strings.TrimSuffix(k, " 0[]")+fmt.Sprintf(" %d%v", d.ArmorLost, d.Crits)]++
		}
	}
	commanders := 0
	for side, groups := range map[string][]mekbay.GroupDraft{"opfor": req.OpFor.Draft.Groups, "allies": req.Allies.Groups} {
		for _, g := range groups {
			for _, u := range g.Units {
				want[line(side, u.Unit, u.Gunnery, u.ArmorLost, u.Crits)]--
				if u.Commander && side == "opfor" {
					commanders++
				}
			}
		}
	}
	for u, n := range want {
		if n != 0 {
			s.fail("sortie %s's forces: %d too few of %s", so.ID, n, u)
		}
	}
	if commanders > 2 || len(req.OpFor.Draft.Groups) == 0 {
		s.fail("sortie %s's OpFor has %d commanders in %d groups", so.ID, commanders, len(req.OpFor.Draft.Groups))
	}
}

// TestAcesSimCampaigns plays whole campaigns at random.
func TestAcesSimCampaigns(t *testing.T) {
	runs := 3
	if n, err := strconv.Atoi(os.Getenv("ACES_SIM")); err == nil {
		runs = n
	}
	from := uint64(1)
	if n, err := strconv.ParseUint(os.Getenv("ACES_SIM_SEED"), 10, 64); err == nil {
		from, runs = n, 1
	}
	for _, id := range append(aces.BookIDs(), "custom") {
		for k := range uint64(runs) {
			t.Run(fmt.Sprintf("%s/%d", id, from+k), func(t *testing.T) { newAcesSim(t, from+k).campaign(id) })
		}
	}
}

// ledger checks that the history's SP adds up to the warchest, and that the force's pages show.
func (s *acesSim) ledger(home string) {
	s.t.Helper()
	f := s.load()
	var sum int
	if err := s.store.DB().QueryRow(`SELECT COALESCE(SUM(sp), 0) FROM campaign_history WHERE playthrough_id = ? AND campaign = ?`, s.pt, storage.AcesCampaign(s.id)).Scan(&sum); err != nil {
		s.fail("history: %v", err)
	}
	if want := f.Force.StartingWarchest + sum; f.Force.Warchest() != want {
		s.fail("the warchest holds %d SP, its history adds up to %d", f.Force.Warchest(), want)
	}
	for _, p := range f.Pilots {
		if p.SP.Total() > p.TotalSP || len(p.Abilities) > p.EdgeAbilities() || (p.Wounded && p.Fallen) {
			s.fail("%s: %+v", p.Callsign, p)
		}
	}
	s.page(home)
	if f.Force.Book != "" {
		s.page(home + "manage/")
	}
}

// state is the force without what a rollback or undo doesn't put back.
func (s *acesSim) state() simForce { return s.load() }

func (s *acesSim) same(what string, want simForce) {
	s.t.Helper()
	if got := s.state(); !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(want)
		b, _ := json.Marshal(got)
		s.fail("%s:\nwas %s\nnow %s", what, a, b)
	}
}

func (s *acesSim) campaign(book string) {
	r, b := s.rng, func() *aces.Book { b, _ := aces.BookFor(book); return b }()
	levels := []string{"rookie", "standard", "veteran", "elite", "legendary"}
	home := s.create(map[string]any{"name": "Simulated", "campaign": book, "pvLevel": pick(r, []string{"rookie", "standard"}), "spLevel": pick(r, levels), "pilots": simPilots[:2+r.IntN(3)], "units": simUnits})
	harsh := r.Float64() // how badly the campaign goes
	s.lean = r.IntN(3) == 0
	marks := map[int]simForce{}
	s.mark(marks)
	for range 60 {
		s.ledger(home)
		f := s.load()
		offers := f.next(b)
		if len(offers) == 0 {
			break
		}
		s.between(marks)
		f = s.load()
		if len(f.alive()) == 0 {
			s.note("no units left")
			break // nothing to fight with, and (having tried) no SP to buy any
		}
		offers = f.next(b)
		if len(offers) == 0 {
			break
		}
		s.sortie(b, pick(r, offers), harsh, marks)
	}
	s.ledger(home)
	s.page("/aces/" + book + "/")
	f := s.load()
	if !acesCampaignComplete(f.Force) {
		return
	}
	if len(f.living()) < aces.MaxPilots && r.IntN(2) == 0 { // recruited after the last sortie: owed in the campaign they go to
		s.must("recruit at the end", "/api/aces/pilots/add", map[string]any{"callsign": "Late", "type": "BM", "sp": map[string]int{"skill": 150}})
		f = s.load()
	}
	// Carried over into another campaign, the force keeps its living pilots and units, and what it owes for recruits.
	owed := 0
	for _, p := range f.living() {
		if p.Unpaid {
			owed++
		}
	}
	for _, to := range []string{"custom", "scouring_sands", "snowblind"} {
		if to == book {
			continue
		}
		s.id = f.Force.ID
		url := s.create(map[string]any{"campaign": to, "pvLevel": "standard", "spLevel": "standard", "import": "digital", "from": f.Force.ID})
		now := s.load()
		if len(now.Units) != len(f.alive()) || len(now.Pilots) != len(f.living()) || now.Force.Warchest() != max(400, f.Force.Warchest()) || now.Force.Recruits != owed {
			s.fail("imported %d units, %d pilots, %d SP of %d, %d, %d", len(now.Units), len(now.Pilots), now.Force.Warchest(), len(f.alive()), len(f.living()), f.Force.Warchest())
		}
		s.page(url)
	}
}

// mark remembers the force at its latest checkpoint.
func (s *acesSim) mark(marks map[int]simForce) {
	s.t.Helper()
	cps, err := s.store.Checkpoints(context.Background(), s.pt, storage.AcesCampaign(s.id))
	if err != nil || len(cps) == 0 {
		s.fail("checkpoints: %v (%d)", err, len(cps))
	}
	marks[cps[0].Seq] = s.state()
}

// spend buys the dearest units the warchest can pay for, as long as there is room.
func (s *acesSim) spend() {
	s.t.Helper()
	f := s.load()
	cash, held := f.Force.Warchest(), len(f.alive())
	for held < aces.MaxUnits {
		best, cost := "", 0
		for _, n := range simUnits {
			if cu, _ := catalog.ByName(n); cu.PV*aces.SPPerPV <= cash && cu.PV*aces.SPPerPV > cost {
				best, cost = n, cu.PV*aces.SPPerPV
			}
		}
		if best == "" {
			return
		}
		s.must("spend on "+best, "/api/aces/units/buy", map[string]any{"units": []string{best}})
		cash, held = cash-cost, held+1
	}
}

// between is what players do between sorties.
func (s *acesSim) between(marks map[int]simForce) {
	s.t.Helper()
	r := s.rng
	if s.lean {
		s.spend()
	}
	for range r.IntN(4) {
		f := s.load()
		cash := f.Force.Warchest()
		alive, living := f.alive(), f.living()
		switch r.IntN(11) {
		case 0, 1: // buy what can be paid for
			if u := pick(r, simUnits); len(alive) < aces.MaxUnits {
				if cu, _ := catalog.ByName(u); cu.PV*aces.SPPerPV <= cash {
					s.must("buy "+u, "/api/aces/units/buy", map[string]any{"units": []string{u}})
				}
			}
		case 2: // sell, in debt or not
			if len(alive) > 3 {
				u := pick(r, alive)
				cu, _ := catalog.ByName(u.Unit)
				s.must(fmt.Sprintf("sell %s with %d SP", u.Unit, cash), "/api/aces/units/sell", map[string]any{"unit": u.ID})
				if got := s.load().Force.Warchest(); got != cash+cu.PV*aces.SellPerPV {
					s.fail("sold for %d", got-cash)
				}
			}
		case 3: // reconfigure an OMNI unit
			for _, u := range alive {
				cu, _ := catalog.ByName(u.Unit)
				if to := aces.OmniVariants(cu); len(to) > 0 {
					if v := pick(r, to); aces.ReconfigureCost(cu, v) <= cash {
						s.must("reconfigure to "+v.Name, "/api/aces/units/reconfigure", map[string]any{"unit": u.ID, "to": v.Name})
					}
					break
				}
			}
		case 4: // recruit
			if len(living) < aces.MaxPilots {
				s.hired++
				name := fmt.Sprintf("Recruit %d", s.hired)
				s.must("recruit "+name, "/api/aces/pilots/add", map[string]any{"callsign": name, "type": pick(r, []string{"BM", "CV", "BA"}), "sp": map[string]int{"skill": 150}})
			}
		case 5: // spend a pilot's SP
			if len(living) > 0 {
				p := pick(r, living)
				sp := p.SP
				sp.Skill += r.IntN(p.Unallocated() + 1)
				s.must("allocate "+p.Callsign, "/api/aces/pilots/save", map[string]any{"pilot": p.ID, "callsign": p.Callsign, "portrait": p.Portrait, "total": p.TotalSP, "sp": sp, "mvps": p.MVPs,
					"sorties": p.Sorties, "wounded": p.Wounded, "abilities": p.Abilities})
			}
		case 6: // roll back, sometimes far
			if r.IntN(3) > 0 {
				break
			}
			cps, _ := s.store.Checkpoints(context.Background(), s.pt, storage.AcesCampaign(s.id))
			cp := pick(r, cps[:min(3, len(cps))])
			s.must("roll back to "+cp.Label, "/api/aces/rollback", map[string]any{"checkpoint": cp.Seq})
			s.same("rolled back", marks[cp.Seq])
		case 7: // difficulty
			s.must("settings", "/api/aces/force/settings", map[string]any{"name": f.Force.Name, "pvLevel": pick(r, []string{"rookie", "standard", "veteran", "legendary"}), "spLevel": f.Force.SPLevel})
		case 9: // strike a pilot off
			if len(living) > 2 && r.IntN(3) == 0 {
				p := pick(r, living)
				s.must("delete "+p.Callsign, "/api/aces/pilots/delete", map[string]any{"pilot": p.ID})
			}
		case 10: // correct a line of the log: the date alone
			if n := len(f.Force.Sorties); n > 0 {
				so := pick(r, f.Force.Sorties)
				s.must("edit a sortie", "/api/aces/sorties/edit", map[string]any{"seq": so.Seq, "playedOn": "2026-12-25", "number": so.Number, "name": so.Name, "win": so.Win, "keywords": so.Keywords})
			}
		case 8: // a unit to the Memorial and back
			if len(alive) > 0 {
				u := pick(r, alive).ID
				s.must("lose a unit", "/api/aces/units/lost", map[string]any{"unit": u, "lost": true})
				s.must("restore it", "/api/aces/units/lost", map[string]any{"unit": u, "lost": false})
				s.same("lost and restored", f)
			}
		}
	}
}

// sortie plays one: a legal plan, started, sometimes aborted, then completed or failed, sometimes undone.
func (s *acesSim) sortie(b *aces.Book, so aces.Sortie, harsh float64, marks map[int]simForce) {
	s.t.Helper()
	r, f := s.rng, s.load()
	_, held := simProgress(b, f.Force)
	level, _ := aces.DifficultyByID(f.Force.PVLevel)
	limit, total, special := simPercent(so.ForcePV, level.Percent), 0, false
	var units []string
	crew, variants, cash := map[string]string{}, map[string]string{}, f.Force.Warchest()
	pilots := slices.DeleteFunc(f.living(), func(p pilot.AcesPilot) bool { return p.Wounded })
	r.Shuffle(len(pilots), func(i, j int) { pilots[i], pilots[j] = pilots[j], pilots[i] })
	alive := f.alive()
	r.Shuffle(len(alive), func(i, j int) { alive[i], alive[j] = alive[j], alive[i] })
	want := 1 + r.IntN(8)
	commander := ""
	for _, u := range alive {
		cu, _ := catalog.ByName(u.Unit)
		if total+cu.PV > limit || len(units) == want {
			continue
		}
		if to := aces.OmniVariants(cu); len(to) > 0 && r.IntN(4) == 0 {
			if v := pick(r, to); aces.ReconfigureCost(cu, v) <= cash && total+v.PV <= limit {
				cash -= aces.ReconfigureCost(cu, v)
				variants[u.ID], cu = v.Name, v
			}
		}
		total += cu.PV
		units = append(units, u.ID)
		special = special || slices.Contains(cu.ASSpecials, "RCN")
		if i := slices.IndexFunc(pilots, func(p pilot.AcesPilot) bool { return acesCanFly(p.Type, cu.ASType) }); i >= 0 {
			crew[u.ID], commander = pilots[i].Callsign, pilots[i].Callsign
			pilots = slices.Delete(pilots, i, i+1)
		}
	}
	if len(units) == 0 {
		// Every unit is dearer than the sortie allows: sell the dearest (they always can).
		s.must("sell a unit too dear to field", "/api/aces/units/sell", map[string]any{"unit": alive[0].ID})
		return
	}
	camp, _ := aces.CampaignByID(f.Force.Campaign)
	players := make([][]string, 1+r.IntN(min(camp.MaxPlayers, len(units))))
	for i, u := range units {
		players[i%len(players)] = append(players[i%len(players)], u)
	}
	p := simPlay{picks: map[int]int{}, counts: map[int]int{}, waypoints: 25 * r.IntN(9)}
	for i, k := range so.Recon {
		if k.Offered(held) && !so.ReconOne && r.IntN(2) == 0 && (k.NeedsSpecial == "" || special) {
			p.picks[i] = 1 + r.IntN(max(1, k.Max))
			if !so.AfterMet(k.After, p.picks) { // it adds to an option not taken
				delete(p.picks, i)
			}
		}
	}
	if so.ReconOne {
		p.picks[r.IntN(len(so.Recon))] = 1
	}
	s.note("start %s with %d of %d PV, %d SP, crew %v, variants %v, %d players", so.ID, total, limit, f.Force.Warchest(), crew, variants, len(players))
	if code, text := s.start(so, p, players, crew, commander, variants); code != http.StatusOK {
		s.fail("start %s: %d %s", so.ID, code, text)
	}
	if b != nil {
		s.checkBuilt(so, held, p)
	}
	if r.IntN(3) == 0 { // locked meanwhile
		if code, _ := s.json("/api/aces/units/sell", map[string]any{"force": s.id, "unit": units[0]}); code != http.StatusConflict {
			s.fail("sold a unit during a sortie: %d", code)
		}
		if b != nil {
			s.page("/aces/" + b.ID + "/" + s.id + "/" + so.ID + "/")
		}
	}
	if r.IntN(8) == 0 {
		mode := pick(r, []string{"keep", "rollback"})
		s.note("abort, %s", mode)
		was := s.state()
		was.Force.Operation = nil
		if code, text := s.form("/api/aces/sortie/abort", url.Values{"force": {s.id}, "mode": {mode}}); code != http.StatusNoContent {
			s.fail("abort: %d %s", code, text)
		}
		if mode == "rollback" {
			cps, _ := s.store.Checkpoints(context.Background(), s.pt, storage.AcesCampaign(s.id))
			was = marks[cps[0].Seq]
		}
		s.same("aborted", was)
		return
	}
	// How the battle went.
	ends := map[string]simEnd{}
	during := s.load()
	for _, id := range units {
		u := during.Units[slices.IndexFunc(during.Units, func(u storage.AcesUnit) bool { return u.ID == id })]
		cu, _ := catalog.ByName(u.Unit)
		end := simBattle(r, cu, harsh)
		if kinds := slices.DeleteFunc(slices.Clone(aces.CritKinds), func(k string) bool { return !aces.CritFits(cu, k) }); len(kinds) > 0 && r.Float64() < harsh/4 {
			end = s.crit(id, cu, end, pick(r, kinds))
		}
		ends[id] = end
	}
	// What the players did.
	failed := r.IntN(7) == 0
	prim := so.Primaries()
	if !failed {
		p.objectives = append(p.objectives, pick(r, prim))
	}
	for i := range so.Objectives {
		if !slices.Contains(prim, i) && r.IntN(3) > 0 {
			p.objectives = append(p.objectives, i)
		}
	}
	p.objectives = slices.DeleteFunc(p.objectives, func(i int) bool {
		return slices.ContainsFunc(p.objectives, func(j int) bool { return so.Objectives[j].Label == so.Objectives[i].NotWith })
	})
	for _, i := range p.objectives {
		if so.Objectives[i].SPFromBook {
			p.counts[i] = 50 * r.IntN(40)
		}
		if so.Objectives[i].Each != nil {
			p.counts[i] = r.IntN(10)
			if so.Objectives[i].NeedsCount {
				p.counts[i]++
			}
			met := map[int]bool{}
			for _, j := range p.objectives {
				met[j] = true
			}
			if limit := so.CountLimit(i, met); limit > 0 {
				p.counts[i] = min(p.counts[i], limit)
			}
		}
	}
	if !failed {
		for i := range so.Results {
			if r.IntN(2) == 0 && so.AfterMet(so.Results[i].After, p.picks) {
				p.results = append(p.results, i)
			}
		}
		if len(so.Outcomes) > 0 {
			p.outcome = pick(r, so.Outcomes)
		}
		if b != nil {
			for _, k := range acesExtraKeywords(b, f.Force) {
				if r.IntN(8) == 0 {
					p.extra = append(p.extra, k.ID)
				}
			}
		}
	}
	was := s.state()
	was.Force.Operation = nil
	s.complete(b, so, p, ends)
	s.mark(marks)
	if r.IntN(8) == 0 {
		s.must("undo "+so.ID, "/api/aces/sorties/undo", map[string]any{})
		s.same("undone", was)
	}
}

// crit reports a critical hit from MekBay's dialog, as the APPLY button does, and sometimes takes it back; it returns what then became of the unit.
func (s *acesSim) crit(id string, cu catalog.Unit, e simEnd, kind string) simEnd {
	s.t.Helper()
	ctx := context.Background()
	var link string
	if err := s.store.DB().QueryRow(`SELECT id FROM mekbay_links WHERE playthrough_id = ? AND campaign = ? ORDER BY expires_at DESC`, s.pt, acesLinkCampaign(s.id)).Scan(&link); err != nil {
		s.fail("the sortie's link: %v", err)
	}
	op := s.load().Force.Operation.OperationID
	s.note("report %s on %s", kind, cu.Name)
	if _, err := s.store.RecordAcesCritReport(ctx, link, op, id, kind, time.Now()); err != nil {
		s.fail("report %s on %s: %v", kind, cu.Name, err)
	}
	if s.rng.IntN(3) == 0 {
		s.note("withdraw it")
		if code, text := s.form("/api/aces/sortie/crit/withdraw", url.Values{"force": {s.id}, "unit": {id}, "kind": {kind}}); code != http.StatusNoContent {
			s.fail("withdraw: %d %s", code, text)
		}
		return e
	}
	switch kind {
	case aces.CritCrewStunned: // wounds the crew of a unit still in play
		if e.damage != "destroyed" {
			e.crew = "wounded"
		}
		return e
	case aces.CritUnitDestroyed, aces.CritCrewKilled:
		e.removed, e.crew = aces.RemovedCrewCrit, "killed"
	case aces.CritAmmo:
		e.removed, e.lost = aces.RemovedAmmo, true
	case aces.CritFuel:
		e.removed, e.lost = aces.RemovedCrash, true
	}
	e.damage = "destroyed"
	return e
}

// simBattle is what a battle does to a unit, and the checks it then needs.
func simBattle(r *rand.Rand, cu catalog.Unit, harsh float64) simEnd {
	hit := func() bool { return r.Float64() < harsh }
	armor, internal := 0, 0
	crits := []any{}
	if hit() {
		armor = 1 + r.IntN(max(1, cu.ASArmor))
	}
	if r.Float64() < harsh*harsh {
		armor, internal = cu.ASArmor, r.IntN(cu.ASStruct+1)
	}
	crewHits, engineHits := 0, 0
	if mech := cu.ASType == "BM"; (mech || cu.ASType == "CV") && hit() {
		for range r.IntN(3) {
			k := pick(r, []string{"engine", "fire-control", "weapons", "crew"})
			crits = append(crits, map[string]any{"key": k, "timestamp": 1.0})
			if k == "crew" {
				crewHits++
			}
			if k == "engine" {
				engineHits++
			}
		}
	}
	e := simEnd{crew: "fine", state: map[string]any{"armor": []any{float64(armor), 0.0}, "internal": []any{float64(internal), 0.0}, "crits": crits}}
	left := cu.ASStruct - internal
	switch {
	case left <= 0 || crewHits >= 2 || engineHits >= 2:
		e.damage = "destroyed"
	case armor >= cu.ASArmor && 2*left <= cu.ASStruct:
		e.damage = "crippled"
	case internal > 0 || len(crits) > 0:
		e.damage = "structure"
	case armor > 0:
		e.damage = "armor"
	}
	if r.Float64() < harsh*harsh*harsh { // taken off the table for a critical hit MekBay doesn't mark
		e.state, e.damage, crewHits = nil, "destroyed", 0
		e.removed = pick(r, aces.RemovalReasons(cu)).Value
	}
	if e.damage != "destroyed" {
		if crewHits == 1 {
			e.crew = "wounded"
		}
		return e
	}
	roll := func() int { return 2 + r.IntN(6) + r.IntN(6) }
	need := map[string]int{"BM": 4, "CV": 6, "SV": 6, "BA": 8, "CI": 10}[cu.ASType]
	e.lost = roll() < need || e.removed == "ammo" || e.removed == "crash"
	switch n := roll(); {
	case crewHits == 1: // its critical hit decides the crew's fate, without a roll
		e.crew = "wounded"
	case e.removed == "crew-crit" || crewHits >= 2 || n <= 3:
		e.crew = "killed"
	case n <= 6:
		e.crew = "wounded"
	}
	return e
}
