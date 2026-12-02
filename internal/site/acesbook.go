package site

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// A force of a coded Aces campaign (one with an aces.Book: Scouring Sands) is laid out like a Classic campaign's force: its page is the overview (the force at a
// glance, then the campaign's sorties on the path graph: completed, then the ones open now), /manage/ holds its pilots, roster and campaign log (the free-form
// force page), and each sortie has a page of its own (its PV, objectives and where it leads), from which it is launched. A free-form force (Custom, Snowblind)
// keeps its one page.

// acesBookView is what an Aces overview or sortie page shows of the force and its campaign.
type acesBookView struct {
	Force     storage.AcesForce
	Campaign  aces.Campaign
	Book      *aces.Book
	URL       string // the force's overview, /aces/<campaign>/<force>/
	PVPercent int    // the force's Player Force PV %, which scales a sortie's force PV into what it may field
	Warchest  string
	TotalPV   int
	Units     []acesUnitIcon
	Pilots    []pilot.AcesPilotView // living
	Keywords  []string              // the keywords the force holds, by name
	Sortie    *acesBookSortieView   // on a sortie page
	roster    []storage.AcesUnit    // the force's units, as stored
	// PilotsJSON and UnitsJSON are the living pilots and the units as JSON, for their hover cards (roster.js's pilot cards, acesoverview.js's unit cards);
	// AbilitiesJSON is the Edge ability catalog the pilot cards' ability chips explain themselves with.
	PilotsJSON, UnitsJSON, AbilitiesJSON string
}

// acesUnitIcon is one of the force's units in the overview's force summary.
type acesUnitIcon struct{ ID, Icon, Name string }

// acesBookSortieView is a sortie page's sortie.
type acesBookSortieView struct {
	aces.Sortie
	Label      string // "Sortie 04: Tunnel Raid"
	State      string // completed, available or locked
	InProgress bool   // launched in MekBay and not completed yet
	Held       bool   // offered now, but another sortie is in progress: locked until it is completed or aborted
	MayField   int    // its force PV at the force's Player Force PV %
	Grants     []string
	Objective  []acesObjectiveView
	OpFor      *acesOpForView // the opposing force the book sets (nil: none)
	Next       []Card         // where it leads, as the overview's cards (Sub: what a branch needs)
}

// acesObjectiveView is one of a sortie's objectives: its SP and the keywords meeting it grants, by name.
type acesObjectiveView struct {
	Label  string
	SP     string
	Grants []string
}

// bookProgress is a force's progress through its book: the sorties completed (the logged sorties won whose numbers are the book's) and the keywords it holds: what
// completing each granted (its fixed keywords, the objectives met, its outcome), or, for a sortie logged by hand, its fixed keywords.
func bookProgress(b *aces.Book, f storage.AcesForce) (completed, held map[string]bool) {
	completed, held = map[string]bool{}, map[string]bool{}
	for _, so := range f.Sorties {
		id := fmt.Sprintf("%03d", so.Number)
		if s, ok := b.Sortie(id); ok && so.Win { // a failed sortie isn't completed: it must be replayed
			completed[id] = true
			grants := so.Effects.Grants
			if grants == nil {
				grants = s.Grants
			}
			for _, k := range grants {
				held[k] = true
			}
		}
	}
	return completed, held
}

// bookScenarios are a book's sorties as the path graph (graph.go) takes scenarios.
func bookScenarios(b *aces.Book) []content.Scenario {
	out := make([]content.Scenario, 0, len(b.Sorties))
	for _, s := range b.Sorties {
		sc := content.Scenario{Slug: s.ID, Number: s.ID, Title: s.Title}
		for _, br := range s.Branches {
			sc.Branches = append(sc.Branches, br.To)
		}
		out = append(out, sc)
	}
	return out
}

// acesBookPage loads a coded campaign's force for its overview or one of its sortie pages: the force, and what they show of it. It answers 404 itself for a
// force that isn't the visitor's, isn't of this campaign, or follows no book.
func (s *Server) acesBookPage(w http.ResponseWriter, r *http.Request) (*acesBookView, []pilot.AcesPilot, bool) {
	seed := currentSeed(r)
	if seed == "" {
		s.notFound(w, r)
		return nil, nil, false
	}
	f, units, pilots, err := s.store.AcesForce(r.Context(), playthroughID(seed), r.PathValue("force"))
	if errors.Is(err, storage.ErrAcesForceNotFound) || (err == nil && f.Campaign != r.PathValue("campaign")) {
		s.notFound(w, r)
		return nil, nil, false
	}
	if err != nil {
		http.Error(w, "could not load the force", http.StatusInternalServerError)
		log.Printf("load Aces force: %v", err)
		return nil, nil, false
	}
	b, ok := aces.BookFor(f.Book)
	if !ok {
		s.notFound(w, r)
		return nil, nil, false
	}
	c, _ := aces.CampaignByID(f.Campaign)
	level, _ := aces.DifficultyByID(f.PVLevel)
	v := &acesBookView{Force: f, Campaign: c, Book: b, URL: acesForceURL(f.Campaign, f.ID), PVPercent: level.Percent, Warchest: format.Commas(f.Warchest()), roster: units}
	views := []hangarUnitView{}
	for _, u := range units {
		if u.Lost {
			continue
		}
		if cu, ok := catalog.ByName(u.Unit); ok {
			v.TotalPV += cu.PV
			v.Units = append(v.Units, acesUnitIcon{ID: u.ID, Icon: catalog.IconURL(cu), Name: catalog.DisplayName(cu)})
			views = append(views, acesUnitView(cu))
		}
	}
	for _, p := range pilots {
		if !p.Fallen {
			v.Pilots = append(v.Pilots, p.View())
		}
	}
	pj, _ := json.Marshal(v.Pilots)
	uj, _ := json.Marshal(views)
	v.PilotsJSON, v.UnitsJSON, v.AbilitiesJSON = string(pj), string(uj), pilot.AcesAbilitiesJSON
	_, held := bookProgress(b, f)
	for _, k := range b.Keywords {
		if held[k.ID] {
			v.Keywords = append(v.Keywords, k.Name)
		}
	}
	return v, pilots, true
}

// acesOverview is GET /aces/<campaign>/<force>/ for a coded campaign's force: the force at a glance, then the sorties on the path graph.
func (s *Server) acesOverview(w http.ResponseWriter, r *http.Request) {
	v, pilots, ok := s.acesBookPage(w, r)
	if !ok {
		return
	}
	completed, held := bookProgress(v.Book, v.Force)
	available := v.Book.Available(completed, held)
	scs := bookScenarios(v.Book)
	active := ""
	if op := v.Force.Operation; op != nil {
		active = fmt.Sprintf("%03d", op.Number)
	}
	graph, kinds, lanes := scenarioGraph(scs, completed, available, active)
	p := Page{Title: v.Force.Name + " | Aces", Crumbs: []Crumb{{Label: v.Campaign.Name, URL: acesCampaignURL(v.Campaign.ID)}, {Label: v.Force.Name, URL: v.URL}},
		AcesCampaign: v.Campaign, AcesBook: v, GraphLanes: lanes, AcesDeploy: s.acesDeploy(r, playthroughID(currentSeed(r)), v.Force, v.roster, pilots),
		Lock: acesLock(v.Force, acesOperationURL(v.Force))}
	lastDone := -1
	for i, sc := range scs {
		if completed[sc.Slug] {
			lastDone = i
		}
	}
	for i, sc := range v.Book.Sorties {
		state := scenarioState(sc.ID, completed, available)
		passed := state == "locked" && (kinds[i] == graphPassed || i < lastDone)
		p.HasLocked = p.HasLocked || (state == "locked" && !passed)
		p.Cards = append(p.Cards, Card{Num: sc.ID, Name: sc.Title, Sub: fmt.Sprintf("%d PV", sc.ForcePV), URL: v.URL + sc.ID + "/", State: state, Graph: graph[i], Passed: passed,
			InProgress: active != "" && sc.ID == active, Held: active != "" && sc.ID != active && state == "available"})
	}
	s.render(w, r, http.StatusOK, "acesoverview", p)
}

// acesForceSubpage is GET /aces/<campaign>/<force>/<page>/: a coded campaign's force's Manage page (its pilots, roster and log: the free-form force page) or
// one of its sortie pages.
func (s *Server) acesForceSubpage(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("page") == "manage" {
		s.acesManagePage(w, r)
		return
	}
	v, pilots, ok := s.acesBookPage(w, r)
	if !ok {
		return
	}
	so, ok := v.Book.Sortie(r.PathValue("page"))
	if !ok {
		s.notFound(w, r)
		return
	}
	completed, held := bookProgress(v.Book, v.Force)
	available := v.Book.Available(completed, held)
	sv := &acesBookSortieView{Sortie: *so, Label: aces.SortieLabel(*so), State: scenarioState(so.ID, completed, available), MayField: aces.Percent(so.ForcePV, v.PVPercent)}
	for _, k := range so.Grants {
		sv.Grants = append(sv.Grants, v.Book.KeywordName(k))
	}
	for _, o := range so.Objectives {
		ov := acesObjectiveView{Label: o.Label, SP: format.Commas(o.SP) + " SP"}
		for _, k := range o.Grants {
			ov.Grants = append(ov.Grants, v.Book.KeywordName(k))
		}
		sv.Objective = append(sv.Objective, ov)
	}
	sv.OpFor = acesOpForPage(v.Book, so.OpFor, held)
	// Where it leads, grouped by the branches' keyword conditions against the keywords the force holds: always open, unlocked by a keyword, then locked.
	for _, kind := range []string{aces.BranchAlways, aces.BranchUnlocked, aces.BranchLocked} {
		for _, br := range so.Branches {
			if br.Kind(held) != kind {
				continue
			}
			to, _ := v.Book.Sortie(br.To)
			sv.Next = append(sv.Next, Card{Num: to.ID, Name: to.Title, Sub: br.Label, URL: v.URL + to.ID + "/", State: scenarioState(to.ID, completed, available),
				Tag: branchTag(v.Book, br, kind), TagKind: kind})
		}
	}
	// Where it leads, drawn as a completed Classic mission's Next missions (a bracket for a choice), muted until it is completed.
	states := make([]string, len(sv.Next))
	for i, c := range sv.Next {
		states[i] = c.State
	}
	graphs, lanes := nextGraph(states, sv.State != "completed")
	for i := range sv.Next {
		sv.Next[i].Graph = graphs[i]
	}
	v.Sortie = sv
	// The sortie in progress: on its own page, its status; on any other, the banner that leads to it.
	var lock *BattleLock
	if op := v.Force.Operation; op != nil && fmt.Sprintf("%03d", op.Number) == so.ID {
		sv.InProgress = true
	} else {
		lock = acesLock(v.Force, acesOperationURL(v.Force))
		sv.Held = lock != nil && sv.State == "available"
	}
	deploy := s.acesDeploy(r, playthroughID(currentSeed(r)), v.Force, v.roster, pilots)
	number, _ := strconv.Atoi(so.ID)
	deploy.FixedNumber, deploy.FixedName, deploy.FixedPV = fmt.Sprintf("%03d", number), so.Title, so.ForcePV
	s.render(w, r, http.StatusOK, "acesbooksortie", Page{Title: sv.Label + " | " + v.Force.Name, AcesCampaign: v.Campaign, AcesBook: v, AcesDeploy: deploy, GraphLanes: lanes, Lock: lock,
		Crumbs: []Crumb{{Label: v.Campaign.Name, URL: acesCampaignURL(v.Campaign.ID)}, {Label: v.Force.Name, URL: v.URL}, {Label: sv.Label, URL: v.URL + so.ID + "/"}}})
}

// acesOperationURL is the page of a force's sortie in progress: its sortie page for a coded campaign's force, "" for a free-form force (whose page itself
// views it), or when none is in progress.
func acesOperationURL(f storage.AcesForce) string {
	if f.Operation == nil {
		return ""
	}
	if _, so := acesBookSortieOf(f, f.Operation.Number); so != nil {
		return acesForceURL(f.Campaign, f.ID) + so.ID + "/"
	}
	return ""
}

// acesOpForView is a book sortie's opposing force on its page: its name, printed PV, Command deck and starting card, its units by deployment, and the units
// a keyword adds (or not) for this force.
type acesOpForView struct {
	Name, CommandDeck, StartingCard string
	PV                              int
	Groups                          []acesOpForGroupView
	Keyword                         *acesOpForGroupView // the keyword's units, with Title saying when they join and Applies whether they do for this force
}

// acesOpForGroupView is one deployment's units (or the keyword's) as unit rows for the page's script (acessortie.js), as JSON.
type acesOpForGroupView struct {
	Title, Units string
	Applies      bool
	// The units a keyword adds: "If you have" or "If you lack", the keyword's name (shown as a keyword chip) and whether they take the command.
	When, Keyword string
	TakesCommand  bool
}

// acesOpForUnitRow is an OpFor unit as its row shows it: the unit (MechRow's view, with its crew's Skill and pilot), its AI deck and whether it commands.
type acesOpForUnitRow struct {
	hangarUnitView
	Deck      string `json:"deck"`
	Commander bool   `json:"commander"`
}

func acesOpForRows(units []aces.OpForUnit, deploy string) string {
	var rows []acesOpForUnitRow
	for _, u := range units {
		if deploy != "" && u.DeployOf() != deploy {
			continue
		}
		cu, _ := catalog.ByName(u.Unit)
		for k := range u.Count {
			v := acesUnitView(cu)
			v.Gunnery, v.Pilot = u.SkillOrDefault(), u.Pilot
			rows = append(rows, acesOpForUnitRow{hangarUnitView: v, Deck: u.Deck, Commander: u.Commander && k == 0})
		}
	}
	if len(rows) == 0 {
		return ""
	}
	b, _ := json.Marshal(rows)
	return string(b)
}

// acesOpForPage is a book sortie's opposing force for its page, for a force holding these keywords (nil when the book sets none).
func acesOpForPage(b *aces.Book, o *aces.OpFor, held map[string]bool) *acesOpForView {
	if o == nil {
		return nil
	}
	v := &acesOpForView{Name: o.Name, CommandDeck: o.CommandDeck, StartingCard: o.StartingCard, PV: o.PV}
	titles := map[string]string{aces.DeployShown: "On the map", aces.DeployEnters: "Entering", aces.DeployReserve: "In reserve", aces.DeploySpecial: "Special"}
	for _, d := range aces.OpForDeploys {
		if rows := acesOpForRows(o.Units, d); rows != "" {
			v.Groups = append(v.Groups, acesOpForGroupView{Title: titles[d], Units: rows})
		}
	}
	if k := o.Keyword; k != nil {
		when := "If you have"
		if k.If == "lack" {
			when = "If you lack"
		}
		v.Keyword = &acesOpForGroupView{When: when, Keyword: b.KeywordName(k.Keyword), TakesCommand: k.TakesCommand, Units: acesOpForRows(k.Units, ""), Applies: k.Applies(held)}
	}
	return v
}

// branchTag names how a branch stands for the force: "Always open", "Unlocked by Recovered" (or "Unlocked: not with Artillery"), "Locked: needs Recovered" or
// "Locked by Artillery".
func branchTag(b *aces.Book, br aces.Branch, kind string) string {
	switch kind {
	case aces.BranchAlways:
		return "Always open"
	case aces.BranchUnlocked:
		if br.Requires != "" {
			return "Unlocked by " + b.KeywordName(br.Requires)
		}
		return "Unlocked: not with " + b.KeywordName(br.Forbids)
	}
	if br.Requires != "" {
		return "Locked: needs " + b.KeywordName(br.Requires)
	}
	return "Locked by " + b.KeywordName(br.Forbids)
}

// acesManagePage is GET /aces/<campaign>/<force>/manage/: a coded campaign's force's pilots, roster and campaign log, the page a free-form force has as its own.
func (s *Server) acesManagePage(w http.ResponseWriter, r *http.Request) {
	seed := currentSeed(r)
	if seed == "" {
		s.notFound(w, r)
		return
	}
	f, units, pilots, err := s.store.AcesForce(r.Context(), playthroughID(seed), r.PathValue("force"))
	if err != nil || f.Campaign != r.PathValue("campaign") || f.Book == "" {
		s.notFound(w, r)
		return
	}
	s.renderAcesForce(w, r, seed, f, units, pilots, true)
}

// renderAcesForce draws a force's own page (aces.js): a free-form force's page, or a coded campaign's force's Manage page.
func (s *Server) renderAcesForce(w http.ResponseWriter, r *http.Request, seed string, f storage.AcesForce, units []storage.AcesUnit, pilots []pilot.AcesPilot, manage bool) {
	b, err := json.Marshal(s.acesViewWithHistory(r, playthroughID(seed), f, units, pilots))
	if err != nil {
		http.Error(w, "could not show the force", http.StatusInternalServerError)
		return
	}
	campaign, _ := aces.CampaignByID(f.Campaign)
	crumbs := []Crumb{{Label: campaign.Name, URL: acesCampaignURL(f.Campaign)}, {Label: f.Name, URL: acesForceURL(f.Campaign, f.ID)}}
	if manage {
		crumbs = append(crumbs, Crumb{Label: "Manage", URL: acesForceURL(f.Campaign, f.ID) + "manage/"})
	}
	s.render(w, r, http.StatusOK, "acesforce", Page{AcesCampaign: campaign, Title: f.Name + " | Aces", Crumbs: crumbs, Lock: acesLock(f, acesOperationURL(f)),
		AcesSetup: acesSetupJSON(), AcesForce: string(b), AcesDeploy: s.acesDeploy(r, playthroughID(seed), f, units, pilots)})
}
