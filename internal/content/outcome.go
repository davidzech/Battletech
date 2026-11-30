package content

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/davidzech/Battletech/internal/pilot"
)

// The outcome engine. A scenario's Outcome.md says, in its front matter, what the players report when the mission is over and what follows from it. Most scenarios
// follow the BattleTech: Aces model:
//
//  1. SP are granted to the force for the objectives that were met: the mission's POOL.
//  2. The mission gives a flat amount of SP to each active pilot (`pilot_sp`); a benched pilot (one who did not take part) gets half, and a pilot killed (reported
//     killed, or removed by a `kia` rule) gets none and is killed in action, as if never deployed. These shares are drawn from the pool.
//  3. What is left of the pool goes to the warchest.
//  4. Objectives met (or missed) grant KEYWORDS, which go into the campaign's ledger (Keywords.md is the registry).
//
// Say the objectives met total 600 SP and the mission gives each pilot 80. Four pilots, two active: (80 + 80) + (40 + 40) = 240 come out of the pool and go to the
// pilots, and the other 360 go to the warchest. If an active pilot was killed instead, they get nothing and do not draw: 80 + 0 + 40 + 40 = 160, and 440 are left.
// (A pool too small to pay every share in full is split between the pilots in proportion to what they were due.)
//
//	pilot_sp: 80                       # the flat share of each active pilot (a number or an expression over the mission inputs)
//	objectives:                        # shorthand for a yes/no mission input, and a rule adding its SP to the pool
//	  - id: depot_destroyed
//	    label: Destroy the depot
//	    sp: 400
//	    grants: [depot_gone]           # keywords granted when it is met
//	    unmet_grants: [depot_standing] # ... and when it is not
//
// A scenario that is not like that, such as the bootstrap mission Scenario 000, can say what it needs with `inputs` and `outcomes` (a list of rules) instead, and
// grant SP straight to a pilot rather than from a pool:
//
//	inputs:
//	  - id: kills            # a number (the default type), asked for each named pilot (the default scope)
//	    label: Kills
//	    max: 4
//	outcomes:
//	  - when: kills == 2 and not killed
//	    sp: 400              # SP the pilot earns, directly: a number or an expression (see expr.go)
//	  - when: kills == 0
//	    kia: true            # the pilot is killed in action
//	    free_recruits: 1     # one free recruit (no SP cost) for the replacement
//
// A pilot rule may also `promote` the pilot to a rank of the campaign, at least: a pilot already at or above it keeps their rank, and of several promotions that
// match, the highest counts. A pilot the mission removes is not promoted.
//
//	  - when: not killed and kills > 0 and kills == most_kills and (most_kills_pilots == 1 or mvp)
//	    promote: Star Commander   # the pilot with the most kills; on a tie, the MVP
//
// Every pilot has two built-in inputs, `Active` (unticked, the pilot is benched) and `killed` (a bool, true if they were killed in action). Pilot rules can also read
// `mvp` (true for the pilot chosen as the mission's MVP) and, for each number input of a pilot such as `kills`, `most_kills` (the most any active pilot who wasn't
// killed reported) and `most_kills_pilots` (how many of them reported that many). An input has a `scope`:
// `pilot` (one value for each active named pilot) or `mission` (one value for the whole mission). A rule is a pilot rule when it gives SP or kills the pilot or reads
// a pilot input (`killed` is one): it is tried for each active pilot. Any other rule is a mission rule and is tried once. `when` is optional (always true). Pilot rules
// may give `sp` (straight to the pilot) and `kia`; mission rules may give `pool` (SP into the pool) and `grants` (keywords); either may give `warchest` (SP added to
// the warchest) and `free_recruits` (recruits that cost no SP), which add up over every rule that matches. A `label` replaces the rule's automatic note in the report.
//
// The players enter what happened in the completion dialog, which previews the result by asking the server (POST /api/campaign/scenario-outcome); committing it
// (POST /api/campaign/scenario-outcome/commit) applies every effect and records the report in one transaction, so a mission can only be completed once.

// OutcomeInput is something the players report when a mission is completed.
type OutcomeInput struct {
	ID    string `yaml:"id" json:"id"`
	Label string `yaml:"label" json:"label"`
	Scope string `yaml:"scope" json:"scope"` // "pilot" (the default) or "mission"
	Type  string `yaml:"type" json:"type"`   // "number" (the default) or "bool"
	Min   int    `yaml:"min" json:"min"`
	Max   int    `yaml:"max" json:"max"` // for a number: 99 when omitted
	Help  string `yaml:"help" json:"help,omitempty"`
	// Required (a yes/no input only): it must be true to complete the mission, so the dialog ticks it and cannot untick it (a primary objective).
	Required bool `yaml:"required" json:"required,omitempty"`
}

// OutcomeObjective is the shorthand for an objective of the mission: a yes/no mission input, and what meeting it (or missing it) grants.
type OutcomeObjective struct {
	ID          string   `yaml:"id"`
	Label       string   `yaml:"label"`
	SP          any      `yaml:"sp"`           // SP added to the pool when the objective is met
	Grants      []string `yaml:"grants"`       // keywords granted when it is met
	UnmetGrants []string `yaml:"unmet_grants"` // keywords granted when it is not
	Required    bool     `yaml:"required"`     // a primary objective: the mission cannot be completed without it
}

// OutcomeRule is one rule of a scenario's outcomes.
type OutcomeRule struct {
	When         string   `yaml:"when"`
	Label        string   `yaml:"label"`
	SP           any      `yaml:"sp"`
	Pool         any      `yaml:"pool"`
	Warchest     any      `yaml:"warchest"`
	KIA          bool     `yaml:"kia"`
	FreeRecruits int      `yaml:"free_recruits"`
	Grants       []string `yaml:"grants"`
	Promote      string   `yaml:"promote"` // a rank of the campaign: the pilot is promoted to at least it (a pilot rule)

	when, sp, pool, warchest *Expr
	pilot                    bool
}

// HasOutcome reports whether the scenario has an outcome engine (something to report and rules to apply).
func (sc *Scenario) HasOutcome() bool {
	return sc != nil && sc.OutcomeError == "" && (len(sc.OutcomeRules) > 0 || sc.pilotShare != nil)
}

// keywordID is a keyword's ID: lowercase snake_case.
var keywordID = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// CompileOutcomes turns the objectives into inputs and rules, fills in the input defaults and compiles every expression; a mistake in the front matter is kept in
// OutcomeError (and the scenario then has no engine).
func (sc *Scenario) CompileOutcomes() {
	fail := func(format string, args ...any) { sc.OutcomeError = fmt.Sprintf(format, args...) }
	for _, o := range sc.OutcomeObjectives {
		if o.ID == "" {
			fail("an objective has no id")
			return
		}
		in := OutcomeInput{ID: o.ID, Label: o.Label, Scope: "mission", Type: "bool", Required: o.Required}
		if o.Label == "" {
			in.Label = o.ID
		}
		if n, ok := o.SP.(int); ok {
			in.Help = fmt.Sprintf("%d SP", n)
		}
		sc.OutcomeInputs = append(sc.OutcomeInputs, in)
		sc.OutcomeRules = append(sc.OutcomeRules, OutcomeRule{When: o.ID, Pool: o.SP, Grants: o.Grants})
		if len(o.UnmetGrants) > 0 {
			sc.OutcomeRules = append(sc.OutcomeRules, OutcomeRule{When: "not " + o.ID, Grants: o.UnmetGrants})
		}
	}
	sc.OutcomeObjectives = nil // expanded
	scope := map[string]string{"killed": "pilot", "mvp": "pilot"}
	for i := range sc.OutcomeInputs {
		in := &sc.OutcomeInputs[i]
		if in.ID == "" {
			fail("an input has no id")
			return
		}
		if _, dup := scope[in.ID]; dup {
			fail("input %q is listed twice (or is a built-in)", in.ID)
			return
		}
		if in.Scope == "" {
			in.Scope = "pilot"
		}
		if in.Type == "" {
			in.Type = "number"
		}
		if in.Label == "" {
			in.Label = in.ID
		}
		switch {
		case in.Scope != "pilot" && in.Scope != "mission":
			fail("input %q: scope must be pilot or mission", in.ID)
			return
		case in.Type != "number" && in.Type != "bool":
			fail("input %q: type must be number or bool", in.ID)
			return
		}
		if in.Type == "bool" {
			in.Min, in.Max = 0, 1
		} else if in.Max == 0 {
			in.Max = 99
		}
		if in.Min > in.Max {
			fail("input %q: min is above max", in.ID)
			return
		}
		scope[in.ID] = in.Scope
	}
	// Each number input of a pilot also gives most_<id> and most_<id>_pilots (see EvaluateOutcome), which compare the pilots with each other.
	for _, in := range sc.OutcomeInputs {
		if in.Scope != "pilot" || in.Type != "number" {
			continue
		}
		for _, name := range []string{"most_" + in.ID, "most_" + in.ID + "_pilots"} {
			if _, dup := scope[name]; dup {
				fail("input %q clashes with the built-in %q", name, name)
				return
			}
			scope[name] = "pilot"
		}
	}
	// Expressions are type-checked against the inputs: a number input is an int, a bool input a bool.
	env := map[string]any{"killed": false, "mvp": false}
	for _, in := range sc.OutcomeInputs {
		if in.Type == "bool" {
			env[in.ID] = false
		} else {
			env[in.ID] = 0
			if in.Scope == "pilot" {
				env["most_"+in.ID], env["most_"+in.ID+"_pilots"] = 0, 0
			}
		}
	}
	if sc.OutcomePilotSP != nil {
		e, err := CompileAmount(fmt.Sprint(sc.OutcomePilotSP), env)
		if err != nil {
			fail("pilot_sp: %v", err)
			return
		}
		for _, name := range e.Names() {
			if scope[name] != "mission" {
				fail("pilot_sp uses %q, which is not a mission input", name)
				return
			}
		}
		sc.pilotShare = e
	}
	for i := range sc.OutcomeRules {
		r := &sc.OutcomeRules[i]
		var err error
		if strings.TrimSpace(r.When) != "" {
			if r.when, err = CompileCondition(r.When, env); err != nil {
				fail("outcome %d: when %q: %v", i+1, r.When, err)
				return
			}
		}
		for _, amount := range []struct {
			name string
			src  any
			dst  **Expr
		}{{"sp", r.SP, &r.sp}, {"pool", r.Pool, &r.pool}, {"warchest", r.Warchest, &r.warchest}} {
			if amount.src == nil {
				continue
			}
			if *amount.dst, err = CompileAmount(fmt.Sprint(amount.src), env); err != nil {
				fail("outcome %d: %s: %v", i+1, amount.name, err)
				return
			}
		}
		for _, g := range r.Grants {
			if !keywordID.MatchString(g) {
				fail("outcome %d: %q is not a keyword ID (lowercase snake_case)", i+1, g)
				return
			}
		}
		r.Promote = strings.TrimSpace(r.Promote)
		r.pilot = r.sp != nil || r.KIA || r.Promote != ""
		for _, e := range []*Expr{r.when, r.sp, r.pool, r.warchest} {
			if e == nil {
				continue
			}
			for _, name := range e.Names() {
				s, ok := scope[name]
				if !ok {
					fail("outcome %d uses %q, which is not an input", i+1, name)
					return
				}
				r.pilot = r.pilot || s == "pilot"
			}
		}
		if r.pilot && (r.pool != nil || len(r.Grants) > 0) {
			fail("outcome %d: pool and grants belong to the mission as a whole, but this rule is tried for each pilot (it gives SP, kills a pilot or reads a pilot input)", i+1)
			return
		}
	}
}

// GrantedKeywords lists every keyword the scenario's outcome can grant.
func (sc *Scenario) GrantedKeywords() []string {
	var out []string
	for _, r := range sc.OutcomeRules {
		out = append(out, r.Grants...)
	}
	return out
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// OutcomeEntry is what the players reported for one named pilot.
type OutcomeEntry struct {
	PilotID  string         `json:"id"`
	TookPart bool           `json:"tookPart"` // active; false means benched
	Killed   bool           `json:"killed"`   // killed in action (only an active pilot can be)
	MVP      bool           `json:"mvp"`      // the mission's most valuable pilot: the mission's extra MVP SP (at most one, and one who took part and lives)
	Values   map[string]any `json:"values"`   // numbers, or true/false for a bool input
}

// OutcomeInputs is everything the players reported.
type OutcomeInputs struct {
	Pilots  []OutcomeEntry `json:"pilots"`
	Mission map[string]any `json:"mission"`
}

// PilotOutcome is what a mission's outcome does to one named pilot.
type PilotOutcome struct {
	PilotID string   `json:"id"`
	Name    string   `json:"name"`
	Status  string   `json:"status"`  // active, benched or killed
	Entered []string `json:"entered"` // what was reported, as text ("Kills: 2")
	SP      int      `json:"sp"`      // SP the pilot earns in all
	KIA     bool     `json:"kia"`     // killed in action: removed from the campaign
	MVP     bool     `json:"mvp"`     // chosen as the mission's MVP
	Notes   []string `json:"notes"`
	// Promote is the highest rank a matching rule promotes the pilot to; Rank is the rank they actually take, once ResolvePromotions has compared it with the
	// rank they hold ("" when they already hold it or a higher one). The commit sets Rank.
	Promote string `json:"promote,omitempty"`
	Rank    string `json:"rank,omitempty"`
	// Wounded: the pilot's crew took 1 to 5 hits in the battle (6 kill). A wounded pilot sits out the next mission and is healed when it is completed. Set
	// from the battle by the commit, never by the outcome rules.
	Wounded bool `json:"wounded,omitempty"`
}

// OutcomeResult is the full outcome of a mission: what it does to each pilot and to the force.
type OutcomeResult struct {
	Pilots       []PilotOutcome `json:"pilots"`
	Pool         int            `json:"pool"`                   // SP granted for the objectives met, before the pilots take their shares
	Paid         int            `json:"paid"`                   // SP of the pool the pilots took as their shares (the rest of the pool went to the warchest)
	Warchest     int            `json:"warchest"`               // SP added to the warchest: what is left of the pool, and any direct grants
	FreeRecruits int            `json:"freeRecruits"`           // recruits that cost no SP
	Keywords     []string       `json:"keywords"`               // keywords added to the campaign ledger
	KeywordNames []string       `json:"keywordNames,omitempty"` // the same keywords as players see them (Campaign.KeywordName); filled by the site for the preview
	KeywordTexts []string       `json:"keywordTexts,omitempty"` // and their descriptions from Keywords.md ("" when none), for the preview's keyword chips
	Notes        []string       `json:"notes"`                  // notes about the mission as a whole
	// Mission is what was reported for the mission as a whole (its objectives and mission inputs), kept in the recorded report so the aftermath can follow it.
	Mission map[string]any `json:"mission,omitempty"`
	// MVPCandidates are the pilots who can be the mission's MVP (IDs, in report order): every pilot who took part and stays in the campaign. When there are any, one
	// of them must be chosen before the mission can be committed (MVPMissing); the MVP's SP is free, not drawn from the pool.
	MVPCandidates []string `json:"mvpCandidates"`
	// MVPRefused names a pilot reported as the MVP whom the rules remove from the campaign (Scenario 000's pilot with no kills): the preview simply drops them as
	// the MVP, so the dialog can offer the candidates again, but a commit with one is refused.
	MVPRefused string `json:"-"`
}

// MVPMissing says whether the mission still needs its MVP chosen: it has candidates and none of the pilots is the MVP.
func (res OutcomeResult) MVPMissing() bool {
	if len(res.MVPCandidates) == 0 {
		return false
	}
	for _, p := range res.Pilots {
		if p.MVP {
			return false
		}
	}
	return true
}

// outcomeValue turns a reported value into a number within the input's range: a number must be whole, a bool is true or false.
func outcomeValue(in OutcomeInput, v any) (float64, error) {
	var f float64
	switch x := v.(type) {
	case nil:
		f = 0
	case bool:
		f = b2f(x)
	case float64:
		f = x
	default:
		return 0, fmt.Errorf("%s: not a number", in.Label)
	}
	if f != math.Trunc(f) {
		return 0, fmt.Errorf("%s must be a whole number", in.Label)
	}
	if in.Type == "bool" && f != 0 && f != 1 {
		return 0, fmt.Errorf("%s is yes or no", in.Label)
	}
	if int(f) < in.Min || int(f) > in.Max {
		return 0, fmt.Errorf("%s must be from %d to %d", in.Label, in.Min, in.Max)
	}
	return f, nil
}

func (sc *Scenario) inputValues(scope string, raw map[string]any) (map[string]any, error) {
	known := map[string]bool{}
	out := map[string]any{}
	for _, in := range sc.OutcomeInputs {
		if in.Scope != scope {
			continue
		}
		known[in.ID] = true
		f, err := outcomeValue(in, raw[in.ID])
		if err != nil {
			return nil, err
		}
		if in.Type == "bool" {
			out[in.ID] = f != 0
			if in.Required && f == 0 {
				return nil, fmt.Errorf("%q is required to complete the mission", in.Label)
			}
		} else {
			out[in.ID] = int(f)
		}
	}
	for k := range raw {
		if !known[k] {
			return nil, fmt.Errorf("unknown input %q", k)
		}
	}
	return out, nil
}

func (sc *Scenario) entered(values map[string]any, scope string) []string {
	var out []string
	for _, in := range sc.OutcomeInputs {
		if in.Scope != scope {
			continue
		}
		if in.Type == "bool" {
			out = append(out, in.Label+": "+map[bool]string{true: "yes", false: "no"}[values[in.ID] == true])
		} else {
			out = append(out, fmt.Sprintf("%s: %d", in.Label, values[in.ID]))
		}
	}
	return out
}

// EvaluateOutcome applies the scenario's rules to what the players reported. names maps a living named pilot's ID to their name; an entry for any other pilot is
// refused. Every pilot listed is in the result: active ones go through the rules, benched ones get their half share of the pilot SP, killed ones nothing.
func (sc *Scenario) EvaluateOutcome(in OutcomeInputs, names map[string]string) (OutcomeResult, error) {
	res := OutcomeResult{Pilots: []PilotOutcome{}, Keywords: []string{}, Notes: []string{}, MVPCandidates: []string{}}
	mission, err := sc.inputValues("mission", in.Mission)
	if err != nil {
		return res, err
	}
	res.Mission = mission
	seen := map[string]bool{}
	mvps := 0
	type taken struct {
		out  *PilotOutcome
		vars map[string]any
	}
	var active []taken
	for _, e := range in.Pilots {
		name, ok := names[e.PilotID]
		if !ok {
			return res, errors.New("one of the pilots is not a living named pilot of this campaign")
		}
		if seen[e.PilotID] {
			return res, fmt.Errorf("%s is listed twice", name)
		}
		seen[e.PilotID] = true
		po := PilotOutcome{PilotID: e.PilotID, Name: name, Status: "benched", Entered: []string{}, Notes: []string{}}
		if e.Killed && !e.TookPart {
			return res, fmt.Errorf("%s was benched, so they cannot have been killed", name)
		}
		if e.MVP {
			mvps++
			if !e.TookPart || e.Killed {
				return res, fmt.Errorf("%s cannot be the MVP: only a pilot who took part and lives can be", name)
			}
			if mvps > 1 {
				return res, errors.New("only one pilot can be the MVP")
			}
			if sc.MVPSP <= 0 {
				return res, errors.New("this mission has no MVP")
			}
		}
		if e.TookPart {
			vals, err := sc.inputValues("pilot", e.Values)
			if err != nil {
				return res, fmt.Errorf("%s: %v", name, err)
			}
			po.Status = "active"
			if e.Killed {
				po.Status = "killed"
			}
			po.Entered = sc.entered(vals, "pilot")
			vars := map[string]any{"killed": e.Killed, "mvp": e.MVP}
			for k, v := range mission {
				vars[k] = v
			}
			for k, v := range vals {
				vars[k] = v
			}
			po.MVP = e.MVP
			res.Pilots = append(res.Pilots, po)
			active = append(active, taken{vars: vars})
			continue
		}
		res.Pilots = append(res.Pilots, po)
	}
	// res.Pilots may have been reallocated while appending, so the pointers are taken now.
	idx := 0
	for i := range res.Pilots {
		if res.Pilots[i].Status != "benched" {
			active[idx].out = &res.Pilots[i]
			idx++
		}
	}
	// most_<input> and most_<input>_pilots: the most any active pilot who wasn't killed reported for each number input of a pilot, and how many reported it.
	for _, in := range sc.OutcomeInputs {
		if in.Scope != "pilot" || in.Type != "number" {
			continue
		}
		most, count := 0, 0
		for _, t := range active {
			if t.vars["killed"] == true {
				continue
			}
			switch v := t.vars[in.ID].(int); {
			case count == 0 || v > most:
				most, count = v, 1
			case v == most:
				count++
			}
		}
		for _, t := range active {
			t.vars["most_"+in.ID], t.vars["most_"+in.ID+"_pilots"] = most, count
		}
	}
	granted := map[string]bool{}
	add := func(r *OutcomeRule, vars map[string]any, p *PilotOutcome) error {
		if r.when != nil {
			ok, err := r.when.Holds(vars)
			if err != nil || !ok {
				return err
			}
		}
		var notes []string
		if r.sp != nil {
			v, err := r.sp.Number(vars)
			if err != nil {
				return err
			}
			if n := max(0, roundInt(v)); n > 0 {
				p.SP += n
				notes = append(notes, fmt.Sprintf("+%d SP", n))
			}
		}
		if r.KIA {
			p.KIA = true
			notes = append(notes, "Killed in Action.")
		}
		if r.Promote != "" && p != nil && pilot.RankIndex(sc.ranks, r.Promote) > pilot.RankIndex(sc.ranks, p.Promote) {
			p.Promote = r.Promote
		}
		if r.pool != nil {
			v, err := r.pool.Number(vars)
			if err != nil {
				return err
			}
			if n := max(0, roundInt(v)); n > 0 {
				res.Pool += n
				notes = append(notes, fmt.Sprintf("+%d SP to the pool", n))
			}
		}
		if r.warchest != nil {
			v, err := r.warchest.Number(vars)
			if err != nil {
				return err
			}
			res.Warchest += roundInt(v)
			notes = append(notes, fmt.Sprintf("%+d SP to the warchest", roundInt(v)))
		}
		if r.FreeRecruits > 0 {
			res.FreeRecruits += r.FreeRecruits
			notes = append(notes, fmt.Sprintf("%d free recruit(s)", r.FreeRecruits))
		}
		for _, g := range r.Grants {
			if !granted[g] {
				granted[g] = true
				res.Keywords = append(res.Keywords, g)
			}
			notes = append(notes, "Keyword: "+g)
		}
		if r.Label != "" {
			notes = []string{r.Label}
		} else if p == nil {
			notes = nil // a mission rule's effects show in the totals (pool, warchest, keywords); only a label of its own is a note
		}
		if p != nil {
			p.Notes = append(p.Notes, notes...)
		} else {
			res.Notes = append(res.Notes, notes...)
		}
		return nil
	}
	// Mission rules first (they settle the pool), then each active pilot's own rules.
	for i := range sc.OutcomeRules {
		if r := &sc.OutcomeRules[i]; !r.pilot {
			if err := add(r, mission, nil); err != nil {
				return res, fmt.Errorf("outcome %d: %v", i+1, err)
			}
		}
	}
	for i := range sc.OutcomeRules {
		if r := &sc.OutcomeRules[i]; r.pilot {
			for _, t := range active {
				if err := add(r, t.vars, t.out); err != nil {
					return res, fmt.Errorf("outcome %d: %v", i+1, err)
				}
			}
		}
	}
	for i := range res.Pilots {
		p := &res.Pilots[i]
		if p.Status == "killed" && !p.KIA {
			p.KIA = true
			p.Notes = append(p.Notes, "Killed in Action.")
		}
		// A rule can remove a pilot who lived (Scenario 000 removes one with no kills): they leave the campaign, so they can't be its MVP either.
		if p.MVP && p.KIA {
			p.MVP = false
			res.MVPRefused = p.Name
		}
		if sc.MVPSP > 0 && p.Status == "active" && !p.KIA {
			res.MVPCandidates = append(res.MVPCandidates, p.PilotID)
		}
	}
	// The pilots' shares come out of the pool: the pilot SP to each active pilot, half to each benched one, nothing to a pilot who was killed or removed by a kia
	// rule (they don't draw, as if never deployed). What is left goes to the warchest. A pool that can't pay every share in full is split in proportion to the shares.
	if sc.pilotShare != nil {
		v, err := sc.pilotShare.Number(mission)
		if err != nil {
			return res, fmt.Errorf("pilot_sp: %v", err)
		}
		share := max(0, roundInt(v))
		due := make([]int, len(res.Pilots))
		total := 0
		for i, p := range res.Pilots {
			switch p.Status {
			case "active":
				if !p.KIA {
					due[i] = share
				}
			case "benched":
				due[i] = share / 2
			}
			total += due[i]
		}
		for i := range res.Pilots {
			p := &res.Pilots[i]
			pay := due[i]
			if total > res.Pool && total > 0 {
				pay = due[i] * res.Pool / total
			}
			if pay > 0 {
				p.SP += pay
				if p.Status == "benched" {
					p.Notes = append(p.Notes, fmt.Sprintf("+%d SP (benched: half)", pay))
				} else {
					p.Notes = append(p.Notes, fmt.Sprintf("+%d SP", pay))
				}
			}
			due[i] = pay
		}
		paid := 0
		for _, d := range due {
			paid += d
		}
		res.Warchest += res.Pool - paid
		res.Paid = paid
	} else if res.Pool > 0 {
		res.Warchest += res.Pool
	}
	// The MVP earns the mission's extra MVP SP, on top of their share and not drawn from the pool.
	for i := range res.Pilots {
		if p := &res.Pilots[i]; p.MVP {
			p.SP += sc.MVPSP
			p.Notes = append(p.Notes, fmt.Sprintf("+%d SP (MVP)", sc.MVPSP))
		}
	}
	for i := range res.Pilots {
		if p := &res.Pilots[i]; len(p.Notes) == 0 {
			if p.Status == "benched" {
				p.Notes = append(p.Notes, "Benched: no rewards, no losses.")
			} else {
				p.Notes = append(p.Notes, "No effect.")
			}
		}
	}
	return res, nil
}

// checkPromotions holds every scenario's promotions to the campaign's ranks: a rank it doesn't have is a mistake, reported like any other in the outcome, and the
// scenario learns the ladder so it can tell which of two promotions is higher.
func (c *Campaign) checkPromotions() {
	for i := range c.Scenarios {
		sc := &c.Scenarios[i]
		sc.ranks = c.Ranks
		if sc.OutcomeError != "" {
			continue
		}
		for j, r := range sc.OutcomeRules {
			if r.Promote != "" && pilot.RankIndex(c.Ranks, r.Promote) < 0 {
				sc.OutcomeError = fmt.Sprintf("outcome %d promotes to %q, which is not one of the campaign's ranks", j+1, r.Promote)
				break
			}
		}
	}
}

// ResolvePromotions settles each promotion against the rank the pilot holds now (current maps a pilot's ID to their stored rank; ranks is the campaign's
// ladder): a pilot below the rank they are promoted to takes it (Rank) and the report says so, one already at or above it keeps theirs. A pilot the mission
// removes is not promoted.
func (res *OutcomeResult) ResolvePromotions(current map[string]string, ranks []string) {
	for i := range res.Pilots {
		p := &res.Pilots[i]
		p.Rank = ""
		if p.Promote == "" || p.KIA {
			continue
		}
		if pilot.RankIndex(ranks, p.Promote) > pilot.RankIndex(ranks, pilot.RankFor(ranks, current[p.PilotID])) {
			p.Rank = p.Promote
			if len(p.Notes) == 1 && p.Notes[0] == "No effect." {
				p.Notes = nil
			}
			p.Notes = append(p.Notes, "Promoted to "+p.Promote+".")
		}
	}
}
