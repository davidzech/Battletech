package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hangar"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// BattleTech: Aces force management (internal/aces): /aces/<campaign>/ lists the account's forces of an Aces campaign and makes new ones, and /aces/<campaign>/<force>/ is a force's roster,
// named pilots, memorial and campaign log, with the sortie log worked out for the player. Every change is a same-origin JSON POST under /api/aces/ from an
// account with a name, and answers with the whole force as the page draws it (acesForceView), so the page simply redraws.

// acesUnitView is a catalog unit as an Aces page shows it: the shared mech row's fields with its Alpha Strike card, and PV in place of BV.
func acesUnitView(u catalog.Unit) hangarUnitView {
	v := catalogUnitView(u)
	v.Card = catalog.CardFor(u)
	v.PV, v.ASSize, v.ASType, v.ENE, v.HalfSize, v.PVOnly = u.PV, u.ASSize, u.ASType, u.ENE, aces.HalfSize(u), true
	v.ASCard = catalog.ASCardFor(u)
	v.MekBayURL = catalog.ASPageURL(u.Name) // MekBay in Alpha Strike, on the unit's card
	return v
}

// acesSwapOptions are an OMNI unit's other configurations as the shared Reconfigure dialog lists them, each with its Aces price.
func acesSwapOptions(cu catalog.Unit) []hangar.SwapOption {
	var out []hangar.SwapOption
	for _, v := range aces.OmniVariants(cu) {
		name, model := catalog.Names(v)
		out = append(out, hangar.SwapOption{Unit: v.Name, Model: model, BV: v.BV, Cost: aces.ReconfigureCost(cu, v), Name: name, Class: v.Class,
			Role: catalog.RoleLabel(v), Tons: v.Tons, Icon: catalog.IconURL(v), MekBayURL: catalog.ASPageURL(v.Name), Card: catalog.CardFor(v), ASCard: catalog.ASCardFor(v), Available: true,
			PV: v.PV, PVOnly: true, ASSize: v.ASSize, ASType: v.ASType})
	}
	return out
}

// acesRosterUnit is one of a force's units on its page.
type acesRosterUnit struct {
	hangarUnitView
	ID   string `json:"id"` // the roster entry's ID (the catalog name is Unit)
	Lost bool   `json:"lost"`
}

// acesSortieView is one line of the campaign log on the page, with its balance worked out.
type acesSortieView struct {
	storage.AcesSortie
	Income   int `json:"income"`
	Expenses int `json:"expenses"`
	Repairs  int `json:"repairs"`
	Balance  int `json:"balance"` // the warchest after this line (and the purchases made after it)
}

// acesForceView is everything the force page draws.
type acesForceView struct {
	// History is the force's history, newest first, with its rollback points, and HistoryFilters its kinds (the History dialog, drawn by aces.js).
	History        []historyView   `json:"history"`
	HistoryFilters []historyFilter `json:"historyFilters"`
	ID             string          `json:"id"`
	// Book is the campaign path the force follows ("" for a free-form force): its sorties are launched from their own pages, not from the force's.
	Book     string          `json:"book"`
	Name     string          `json:"name"`
	Campaign aces.Campaign   `json:"campaign"`
	PVLevel  aces.Difficulty `json:"pvLevel"` // the Player Force PV % difficulty modifier
	SPLevel  aces.Difficulty `json:"spLevel"` // the SP Earned % difficulty modifier, chosen apart
	// PurchaseList says the force's book has a purchase list (aces.Book.Purchases, offered in its settings); BookList that the force buys only from it.
	PurchaseList     bool                  `json:"purchaseList"`
	BookList         bool                  `json:"bookList"`
	StartingWarchest int                   `json:"startingWarchest"`
	OpeningPurchases int                   `json:"openingPurchases"`
	OpeningBalance   int                   `json:"openingBalance"`
	Warchest         int                   `json:"warchest"`
	TotalPV          int                   `json:"totalPV"` // of the units not lost
	Units            []acesRosterUnit      `json:"units"`
	Pilots           []pilot.AcesPilotView `json:"pilots"`
	Sorties          []acesSortieView      `json:"sorties"`
	Operation        *acesOperationView    `json:"operation,omitempty"` // the sortie in progress
	// Service is each named pilot's service record (by pilot ID): the logged sorties they were on the force for, newest first (the More menu's Service record).
	Service map[string][]acesServiceLine `json:"service"`
}

// acesServiceLine is one sortie of a named pilot's service record: the sortie (its number, name, date, whether it was won) and what the pilot took from it.
type acesServiceLine struct {
	Label    string `json:"label"`              // "Sortie 04: Powder Keg"
	Campaign string `json:"campaign,omitempty"` // a sortie in an earlier force (a digital import's): "Scouring Sands · Desert Rats"
	PlayedOn string `json:"playedOn"`
	Win      bool   `json:"win"`
	Played   bool   `json:"played"` // took part (else sat out)
	SP       int    `json:"sp"`     // earned, the MVP's bonus included
	MVP      bool   `json:"mvp"`
	Wounded  bool   `json:"wounded"`
	Killed   bool   `json:"killed"`
}

// acesOperationView is the sortie in progress as the page shows it, and as the sortie log fills itself in from it.
type acesOperationView struct {
	Number  int                      `json:"number"`
	Name    string                   `json:"name"`
	PVLimit int                      `json:"pvLimit"`
	Players []storage.AcesPlayerPlan `json:"players"`
}

func acesView(f storage.AcesForce, units []storage.AcesUnit, pilots []pilot.AcesPilot) acesForceView {
	camp, _ := aces.CampaignByID(f.Campaign)
	pv, _ := aces.DifficultyByID(f.PVLevel)
	sp, _ := aces.DifficultyByID(f.SPLevel)
	v := acesForceView{ID: f.ID, Book: f.Book, Name: f.Name, Campaign: camp, PVLevel: pv, SPLevel: sp, StartingWarchest: f.StartingWarchest, OpeningPurchases: f.OpeningPurchases,
		OpeningBalance: f.StartingWarchest - f.OpeningPurchases, Warchest: f.Warchest(), PurchaseList: acesPurchaseList(f) != nil, BookList: acesBuysFromList(f),
		Units: []acesRosterUnit{}, Pilots: []pilot.AcesPilotView{}, Sorties: []acesSortieView{}, Service: map[string][]acesServiceLine{}}
	for _, u := range units {
		var uv hangarUnitView
		if cu, ok := catalog.ByName(u.Unit); ok {
			uv = acesUnitView(cu)
			uv.SwapOptions = acesSwapOptions(cu)
		} else {
			uv = hangarUnitView{Name: u.Unit, Unknown: true, PVOnly: true, Unit: u.Unit}
		}
		if !u.Lost {
			v.TotalPV += uv.PV
		}
		v.Units = append(v.Units, acesRosterUnit{hangarUnitView: uv, ID: u.ID, Lost: u.Lost})
	}
	for _, p := range pilots {
		v.Pilots = append(v.Pilots, p.View())
	}
	if op := f.Operation; op != nil {
		v.Operation = &acesOperationView{Number: op.Number, Name: op.Name, PVLimit: op.PVLimit, Players: op.Plan.Players}
	}
	balance := v.OpeningBalance
	// The service records, from what each logged sortie gave its pilots (newest first).
	for k := len(f.Sorties) - 1; k >= 0; k-- {
		so := f.Sorties[k]
		for _, a := range so.Effects.Awards {
			v.Service[a.PilotID] = append(v.Service[a.PilotID], acesServiceLine{Label: acesSortieLabel(so.Number, so.Name), PlayedOn: so.PlayedOn, Win: so.Win,
				Played: a.Played, SP: a.SP, MVP: a.MVP, Wounded: a.Wounded, Killed: a.Killed})
		}
	}
	// Then each pilot's service in earlier forces, which a digital import carried over.
	for _, p := range pilots {
		var earlier []acesServiceLine
		if p.Record != "" && json.Unmarshal([]byte(p.Record), &earlier) == nil {
			v.Service[p.ID] = append(v.Service[p.ID], earlier...)
		}
	}
	for _, so := range f.Sorties {
		balance += so.Earnings - so.PilotsSP - so.Purchases
		v.Sorties = append(v.Sorties, acesSortieView{AcesSortie: so, Income: so.Log.Income(), Expenses: so.Log.Expenses(), Repairs: so.Log.Repairs(), Balance: balance})
	}
	return v
}

// acesSetup is what the Aces pages need besides the force: the choices and rules the scripts work with.
type acesSetup struct {
	Campaigns    []aces.Campaign   `json:"campaigns"`
	Difficulties []aces.Difficulty `json:"difficulties"`
	Types        json.RawMessage   `json:"types"`
	Ladders      json.RawMessage   `json:"ladders"`
	Abilities    json.RawMessage   `json:"abilities"` // every Aces Edge ability, for their cards
	Pickable     []string          `json:"pickable"`  // the ones this campaign's pilots may learn (pilot.AcesAbilities)
	Portraits    json.RawMessage   `json:"portraits"`
	Rules        map[string]int    `json:"rules"`
	Default      string            `json:"defaultDifficulty"`
}

func acesSetupJSON(campaign string) string {
	b, err := json.Marshal(acesSetup{
		Campaigns: aces.Campaigns, Difficulties: aces.Difficulties, Default: aces.DefaultDifficulty, Types: json.RawMessage(pilot.AcesTypesJSON), Ladders: json.RawMessage(pilot.AcesLaddersJSON),
		Abilities: json.RawMessage(pilot.AcesAbilitiesJSON), Pickable: pilot.AcesAbilityIDs(campaign), Portraits: json.RawMessage(pilot.PortraitsJSON()),
		Rules: map[string]int{"spPerPV": aces.SPPerPV, "sellPerPV": aces.SellPerPV, "mvpBonus": aces.MVPBonus, "maxPilots": aces.MaxPilots,
			"maxUnits": aces.MaxUnits, "rearm": aces.RearmRate, "wounded": aces.WoundedRate, "newPilot": aces.NewPilotRate,
			"armor": aces.RepairRate(aces.DamageArmor), "structure": aces.RepairRate(aces.DamageStructure), "crippled": aces.RepairRate(aces.DamageCrippled),
			"destroyed": aces.RepairRate(aces.DamageDestroyed)},
	})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// acesForceCard is one force on the /aces/ list: its name, its difficulty (a tag per modifier, "PV Veteran 90%", shown for Standard too), where it stands (the
// sortie in progress, else the next sorties its path offers, else the last logged), and its numbers as stat boxes, the warchest first.
type acesForceCard struct {
	URL, Name, Campaign string
	Difficulty          []string
	Status              string // "Sortie 04: Tunnel Raid" in progress, "Next: 04 Tunnel Raid or 05 Wells of Plenty", or "Last: Sortie 04: Tunnel Raid"
	InProgress          bool
	Complete            bool // its campaign's path played to the end: the status ("Campaign complete") in green
	Sorties, Units      int
	Pilots              int
	Warchest            string
}

// acesCampaignComplete says a force has played its campaign's path to its end: a coded campaign, sorties completed, and nothing left to play.
func acesCampaignComplete(f storage.AcesForce) bool {
	status, _ := acesForceStatus(f)
	return status == acesCompleteStatus
}

const acesCompleteStatus = "Campaign complete"

// acesImportable says a force can start a force of this campaign by a digital import: into Custom any force at all; into any other campaign, a force of
// another campaign whose path is complete.
func acesImportable(from storage.AcesForce, campaign string) bool {
	if campaign == "custom" { // Custom: the free-form campaign
		return true
	}
	return from.Campaign != campaign && acesCampaignComplete(from)
}

// acesImportCard is a force the New force wizard's Digital import can start from: one of the account's whose campaign is complete.
type acesImportCard struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Campaign string `json:"campaign"`
	Pilots   int    `json:"pilots"`
	Units    int    `json:"units"`
	Warchest int    `json:"warchest"`
}

// acesForceStatus is where a force stands, for its card: the sortie in progress, else (on a coded path) the sorties it can play next, else the last logged.
func acesForceStatus(f storage.AcesForce) (string, bool) {
	if op := f.Operation; op != nil {
		return acesSortieLabel(op.Number, op.Name), true
	}
	if b, ok := aces.BookFor(f.Book); ok {
		completed, held := bookProgress(b, f)
		avail := b.Available(completed, held)
		var next []*aces.Sortie
		for i := range b.Sorties {
			if s := &b.Sorties[i]; avail[s.ID] && !completed[s.ID] {
				next = append(next, s)
			}
		}
		switch {
		case len(next) == 1:
			return "Next: " + next[0].ID + " " + next[0].Title, false
		case len(next) == 2:
			return "Next: " + next[0].ID + " " + next[0].Title + " or " + next[1].ID + " " + next[1].Title, false
		case len(next) > 2: // numbers only, or the line runs long
			ids := make([]string, len(next))
			for i, s := range next {
				ids[i] = s.ID
			}
			return "Next: " + strings.Join(ids[:len(ids)-1], ", ") + " or " + ids[len(ids)-1], false
		}
		if len(completed) > 0 {
			return acesCompleteStatus, false
		}
	}
	if n := len(f.Sorties); n > 0 {
		so := f.Sorties[n-1]
		return "Last: " + acesSortieLabel(so.Number, so.Name), false
	}
	return "", false
}

// acesCampaignURL is an Aces campaign's page, the list of the account's forces of it: /aces/<campaign>/.
func acesCampaignURL(id string) string { return "/aces/" + id + "/" }

// acesForceURL is a force's page: /aces/<campaign>/<force>/.
func acesForceURL(campaign, id string) string { return acesCampaignURL(campaign) + id + "/" }

// acesCampaignPage is GET /aces/<campaign>/: the account's forces of an Aces campaign, and the New force wizard for it (the campaign is not asked).
func (s *Server) acesCampaignPage(w http.ResponseWriter, r *http.Request) {
	c, ok := aces.CampaignByID(r.PathValue("campaign"))
	if !ok {
		s.notFound(w, r)
		return
	}
	p := Page{Title: c.Name + " | Aces", Crumbs: []Crumb{{Label: c.Name, URL: acesCampaignURL(c.ID)}}, AcesSetup: acesSetupJSON(c.ID), AcesCampaign: c}
	if seed := currentSeed(r); seed != "" {
		list, err := s.store.AcesForces(r.Context(), playthroughID(seed))
		if err != nil {
			log.Printf("load Aces forces: %v", err)
		}
		var imports []acesImportCard
		for _, f := range list {
			if acesImportable(f.Force, c.ID) {
				from, _ := aces.CampaignByID(f.Campaign)
				imports = append(imports, acesImportCard{ID: f.ID, Name: f.Name, Campaign: from.Name, Pilots: f.Pilots, Units: f.Units, Warchest: f.Warchest})
			}
			if f.Campaign != c.ID {
				continue
			}
			var diff []string // both modifiers, Standard too
			for _, m := range []struct{ label, id string }{{"PV", f.PVLevel}, {"SP", f.SPLevel}} {
				if d, ok := aces.DifficultyByID(m.id); ok {
					diff = append(diff, fmt.Sprintf("%s %s %d%%", m.label, d.Name, d.Percent))
				}
			}
			status, live := acesForceStatus(f.Force)
			p.AcesForces = append(p.AcesForces, acesForceCard{URL: acesForceURL(f.Campaign, f.ID), Name: f.Name, Campaign: c.Name, Difficulty: diff, Status: status, Complete: status == acesCompleteStatus,
				InProgress: live, Sorties: f.Sorties, Units: f.Units, Pilots: f.Pilots, Warchest: format.Commas(f.Warchest)})
		}
		b, _ := json.Marshal(append([]acesImportCard{}, imports...))
		p.AcesImports = string(b)
	}
	s.render(w, r, http.StatusOK, "aces", p)
}

// acesForceRedirect is GET /aces/forces/<force>/, where a force's page was before forces were listed by campaign: it moves to /aces/<campaign>/<force>/.
func (s *Server) acesForceRedirect(w http.ResponseWriter, r *http.Request) {
	seed := currentSeed(r)
	if seed == "" {
		s.notFound(w, r)
		return
	}
	f, _, _, err := s.store.AcesForce(r.Context(), playthroughID(seed), r.PathValue("force"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	http.Redirect(w, r, acesForceURL(f.Campaign, f.ID), http.StatusMovedPermanently)
}

// acesForcePage is GET /aces/<campaign>/<force>/: a coded campaign's force's overview (acesbook.go), or a free-form force's page.
func (s *Server) acesForcePage(w http.ResponseWriter, r *http.Request) {
	seed := currentSeed(r)
	if seed == "" {
		s.notFound(w, r)
		return
	}
	f, units, pilots, err := s.store.AcesForce(r.Context(), playthroughID(seed), r.PathValue("force"))
	if errors.Is(err, storage.ErrAcesForceNotFound) || (err == nil && f.Campaign != r.PathValue("campaign")) {
		s.notFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "could not load the force", http.StatusInternalServerError)
		log.Printf("load Aces force: %v", err)
		return
	}
	if f.Book != "" {
		s.acesOverview(w, r)
		return
	}
	s.renderAcesForce(w, r, seed, f, units, pilots, false)
}

// acesRequest checks what every Aces change needs (a same-origin POST from a seed whose account is named) and decodes its JSON body into v. It answers the
// request itself and returns false on a problem.
func (s *Server) acesRequest(w http.ResponseWriter, r *http.Request, v any) (storage.Playthrough, bool) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return storage.Playthrough{}, false
	}
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return storage.Playthrough{}, false
	}
	pt, found, err := s.store.Playthrough(r.Context(), playthroughID(seed))
	if err != nil {
		http.Error(w, "could not load your account", http.StatusInternalServerError)
		return pt, false
	}
	if !found || !pt.Configured() {
		http.Error(w, "Name your account first.", http.StatusBadRequest)
		return pt, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return pt, false
	}
	return pt, true
}

// acesProblem is a refusal the player can act on: a 400 with this message, nothing changed.
type acesProblem string

func (p acesProblem) Error() string { return string(p) }

// acesEdit runs edit on one of the account's forces in its transaction and answers with the force as it is after, or with what went wrong.
func (s *Server) acesEdit(w http.ResponseWriter, r *http.Request, pt storage.Playthrough, forceID string, edit func(e *storage.AcesEdit) error) {
	s.acesEditThen(w, r, pt, forceID, edit, nil)
}

// acesEditThen is acesEdit with after, run once the edit is saved and before the answer (a checkpoint taken after a sortie is logged).
//
// While a sortie is in progress the force is locked, as a Classic campaign is by its battle (battleLock): every change is refused with 409 until the sortie
// is completed or aborted. The few edits that may run during one use acesEditThenDuringSortie and check what they allow themselves.
func (s *Server) acesEditThen(w http.ResponseWriter, r *http.Request, pt storage.Playthrough, forceID string, edit func(e *storage.AcesEdit) error, after func()) {
	s.acesEditThenDuringSortie(w, r, pt, forceID, func(e *storage.AcesEdit) error {
		if op := e.Force.Operation; op != nil {
			return acesLocked(acesSortieLockMessage(op))
		}
		return edit(e)
	}, after)
}

// acesLocked is a refusal because a sortie is in progress: a 409 with this message, nothing changed.
type acesLocked string

func (l acesLocked) Error() string { return string(l) }

// acesSortieLockMessage says why the force is locked: which sortie is in progress, and how to unlock it.
func acesSortieLockMessage(op *storage.AcesOperation) string {
	return acesSortieLabel(op.Number, op.Name) + " is in progress. Complete or abort it before changing the force."
}

// acesEditThenDuringSortie is acesEditThen without the sortie lock.
func (s *Server) acesEditThenDuringSortie(w http.ResponseWriter, r *http.Request, pt storage.Playthrough, forceID string, edit func(e *storage.AcesEdit) error, after func()) {
	err := s.store.EditAcesForce(r.Context(), pt.ID, forceID, edit)
	var problem acesProblem
	var locked acesLocked
	switch {
	case errors.As(err, &problem):
		http.Error(w, string(problem), http.StatusBadRequest)
		return
	case errors.As(err, &locked):
		http.Error(w, string(locked), http.StatusConflict)
		return
	case errors.Is(err, storage.ErrAcesForceNotFound):
		http.Error(w, "That force is not yours, or no longer exists.", http.StatusNotFound)
		return
	case errors.Is(err, storage.ErrInsufficientFunds):
		http.Error(w, "The warchest can't pay for that.", http.StatusConflict)
		return
	case err != nil:
		log.Printf("edit Aces force: %v", err)
		http.Error(w, "could not save the change", http.StatusInternalServerError)
		return
	}
	if after != nil {
		after()
	}
	s.writeAcesForce(w, r, pt, forceID)
}

func (s *Server) writeAcesForce(w http.ResponseWriter, r *http.Request, pt storage.Playthrough, forceID string) {
	f, units, pilots, err := s.store.AcesForce(r.Context(), pt.ID, forceID)
	if err != nil {
		http.Error(w, "could not load the force", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(s.acesViewWithHistory(r, pt.ID, f, units, pilots))
}

// acesNewPilot is a pilot as the requests name one.
type acesNewPilot struct {
	Callsign  string       `json:"callsign"`
	Type      string       `json:"type"`
	Portrait  string       `json:"portrait"`
	SP        pilot.AcesSP `json:"sp"`        // a starting pilot's allocation
	Abilities []string     `json:"abilities"` // a starting pilot's Edge abilities (IDs)
	MVPs      int          `json:"mvps"`      // an external import's: times the pilot was MVP
}

// parse checks a new pilot against the force's living pilots (callsigns and portraits are unique among them).
func (n acesNewPilot) parse(living []pilot.AcesPilot) (storage.NewAcesPilot, error) {
	callsign, err := pilot.ParseCallsign(n.Callsign)
	if err != nil {
		return storage.NewAcesPilot{}, acesProblem(err.Error())
	}
	typ, err := pilot.ParseAcesType(n.Type)
	if err != nil {
		return storage.NewAcesPilot{}, acesProblem(err.Error())
	}
	if n.Portrait != "" && !pilot.ValidPortrait(n.Portrait) {
		return storage.NewAcesPilot{}, acesProblem("Pick a portrait from the list.")
	}
	taken := map[string]bool{}
	for _, p := range living {
		if strings.EqualFold(p.Callsign, callsign) {
			return storage.NewAcesPilot{}, acesProblem(callsign + " is already one of your pilots' callsigns.")
		}
		if n.Portrait != "" && p.Portrait == n.Portrait {
			return storage.NewAcesPilot{}, acesProblem("Another pilot already has that portrait.")
		}
		taken[p.View().Portrait] = true
	}
	portrait := n.Portrait
	if portrait == "" {
		portrait = pilot.RandomPortrait(taken)
	}
	return storage.NewAcesPilot{Callsign: callsign, Type: typ, Portrait: portrait}, nil
}

// withImportedSP gives an imported pilot the SP they bring from paper log sheets: any amount, every point allocated (each column up to its ladder's top), and
// the Edge abilities it buys chosen.
func (n acesNewPilot) withImportedSP(np storage.NewAcesPilot, campaign string) (storage.NewAcesPilot, error) {
	if !n.SP.Valid() || !n.SP.WithinLadders() {
		return np, acesProblem(fmt.Sprintf("%s's SP: each column from 0 up to its ladder's top.", np.Callsign))
	}
	if n.MVPs < 0 || n.MVPs > 999 {
		return np, acesProblem(fmt.Sprintf("%s's MVP count: a whole number from 0.", np.Callsign))
	}
	np.MVPs = n.MVPs
	return n.withAbilities(np, n.SP.Total(), campaign)
}

// withStartingSP gives a new pilot (a starting one, or one recruited) the campaign's starting SP: every point allocated, and the Edge abilities that buys
// chosen.
func (n acesNewPilot) withStartingSP(np storage.NewAcesPilot, c aces.Campaign) (storage.NewAcesPilot, error) {
	if !n.SP.Valid() || n.SP.Total() != c.StartingPilotSP {
		return np, acesProblem(fmt.Sprintf("Allocate all %d starting SP of %s.", c.StartingPilotSP, np.Callsign))
	}
	return n.withAbilities(np, c.StartingPilotSP, c.ID)
}

// withAbilities gives a new pilot their allocation (totalling total SP) and the Edge abilities it buys, each chosen once from the list.
func (n acesNewPilot) withAbilities(np storage.NewAcesPilot, total int, campaign string) (storage.NewAcesPilot, error) {
	card := pilot.AcesPilot{Callsign: np.Callsign, SP: n.SP}
	if len(n.Abilities) != card.EdgeAbilities() {
		return np, acesProblem(fmt.Sprintf("Choose %s's %d Edge abilities.", np.Callsign, card.EdgeAbilities()))
	}
	seen := map[string]bool{}
	for _, a := range n.Abilities {
		if !pilot.ValidAcesAbility(campaign, np.Type, a) || seen[a] {
			return np, acesProblem("Choose each Edge ability once, from the list (some are for BattleMech or combat vehicle pilots only).")
		}
		seen[a] = true
	}
	np.TotalSP, np.SP, np.Abilities = total, n.SP, n.Abilities
	return np, nil
}

func livingAces(pilots []pilot.AcesPilot, except string) []pilot.AcesPilot {
	var out []pilot.AcesPilot
	for _, p := range pilots {
		if !p.Fallen && p.ID != except {
			out = append(out, p)
		}
	}
	return out
}

// createAcesForce is POST /api/aces/force: a new force with its campaign, its two difficulty modifiers, its named pilots (each with the campaign's starting SP
// allocated) and its starting units (free, up to the campaign's starting PV at the Player Force PV %).
//
// An imported force is one played before, its warchest what it held but no less than the campaign's starting warchest:
//   - import "external": kept on paper log sheets. Its pilots bring whatever SP they had (every point allocated, each column up to its ladder's top), and its
//     units are any at all, any number of them, with no PV limit;
//   - import "digital": another of the account's forces (from), its name too: into Custom any of them; into any other campaign, one of another campaign whose path is
//     complete. Its living pilots (their SP, abilities, type and portrait) and the
//     units it still has carry over.
func (s *Server) createAcesForce(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string         `json:"name"`
		Campaign string         `json:"campaign"`
		PVLevel  string         `json:"pvLevel"`
		SPLevel  string         `json:"spLevel"`
		Pilots   []acesNewPilot `json:"pilots"`
		Units    []string       `json:"units"`
		Import   string         `json:"import"`   // "" (a new force), "external" or "digital"
		Warchest int            `json:"warchest"` // an external import's warchest
		From     string         `json:"from"`     // a digital import's force
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	var imported *acesImport
	switch req.Import {
	case "":
	case "external":
		imported = &acesImport{Warchest: req.Warchest}
	case "digital":
		from, err := s.acesDigitalImport(r, pt.ID, req.From, req.Campaign)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		imported = from
		req.Name, req.Pilots, req.Units = from.name, nil, from.units // its name too
	default:
		http.Error(w, "Import a force from paper log sheets (external) or from another force (digital).", http.StatusBadRequest)
		return
	}
	nf, err := parseNewAcesForce(req.Name, req.Campaign, req.PVLevel, req.SPLevel, req.Pilots, req.Units, imported)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id, err := s.store.CreateAcesForce(r.Context(), pt.ID, nf)
	if err != nil {
		log.Printf("create Aces force: %v", err)
		http.Error(w, "could not create the force", http.StatusInternalServerError)
		return
	}
	// Its first history line, then its first rollback point (the line first, so the checkpoint keeps it).
	key := storage.AcesCampaign(id)
	if err := s.store.LogHistory(context.WithoutCancel(r.Context()), pt.ID, key, storage.HistoryCampaign, acesCreatedHistory(nf, imported != nil), 0); err != nil {
		log.Printf("log the Aces force's creation: %v", err)
	}
	s.recordCheckpoint(r.Context(), pt.ID, key, acesCreatedLabel)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"id": id, "url": acesForceURL(nf.Campaign, id)})
}

// acesImport is how an imported force starts: its warchest (raised to the campaign's starting one if lower) and, from another force (digital), its pilots
// as they are and its units.
type acesImport struct {
	Warchest int
	digital  bool
	name     string
	pilots   []storage.NewAcesPilot
	units    []string
}

// acesDigitalImport reads the force a digital import starts from: one of the account's, of another campaign, its campaign complete. Its living pilots carry over as they are
// (their SP, unallocated too, abilities, type and portrait), and the units it still has.
func (s *Server) acesDigitalImport(r *http.Request, playthroughID, from, campaign string) (*acesImport, error) {
	f, units, pilots, err := s.store.AcesForce(r.Context(), playthroughID, from)
	if err != nil {
		return nil, errors.New("Choose one of your forces to import.")
	}
	if !acesImportable(f, campaign) {
		if f.Campaign == campaign {
			return nil, errors.New("A force can only be imported into another campaign.")
		}
		return nil, errors.New("Only a force whose campaign is complete can be imported.")
	}
	in := &acesImport{Warchest: f.Warchest(), digital: true, name: f.Name}
	// Each pilot's service record comes along: the force's sorties, marked with its campaign and name, and what they brought into it.
	service := acesView(f, units, pilots).Service
	camp, _ := aces.CampaignByID(f.Campaign)
	for _, p := range pilots {
		if !p.Fallen {
			record := ""
			if lines := service[p.ID]; len(lines) > 0 {
				for i := range lines {
					if lines[i].Campaign == "" {
						lines[i].Campaign = camp.Name + " \u00b7 " + f.Name
					}
				}
				b, _ := json.Marshal(lines)
				record = string(b)
			}
			in.pilots = append(in.pilots, storage.NewAcesPilot{Callsign: p.Callsign, Type: p.Type, Portrait: p.View().Portrait, TotalSP: p.TotalSP, SP: p.SP,
				Abilities: append([]string(nil), p.Abilities...), MVPs: p.MVPs, Sorties: p.Sorties, Record: record, Unpaid: p.Unpaid})
		}
	}
	for _, u := range units {
		if !u.Lost {
			in.units = append(in.units, u.Unit)
		}
	}
	return in, nil
}

func parseNewAcesForce(name, campaign, pvLevel, spLevel string, pilots []acesNewPilot, units []string, imported *acesImport) (storage.NewAcesForce, error) {
	nf := storage.NewAcesForce{}
	var err error
	if nf.Name, err = aces.ParseForceName(name); err != nil {
		return nf, err
	}
	c, ok := aces.CampaignByID(campaign)
	if !ok {
		return nf, errors.New("Choose one of the Aces campaigns.")
	}
	d, ok := aces.DifficultyByID(pvLevel)
	sp, ok2 := aces.DifficultyByID(spLevel)
	if !ok || !ok2 {
		return nf, errors.New("Choose both difficulty modifiers: Player Force PV % and SP Earned %.")
	}
	nf.Campaign, nf.PVLevel, nf.SPLevel = c.ID, d.ID, sp.ID
	if imported != nil {
		nf.StartingWarchest = max(c.StartingWarchest, imported.Warchest) // never less than a new force's
	}
	if imported != nil && imported.digital { // its pilots as they are, none if all were killed
		nf.Pilots = imported.pilots
	} else if err := parsePilots(&nf, c, pilots, imported != nil); err != nil {
		return nf, err
	}
	if len(units) > aces.MaxUnits {
		return nf, fmt.Errorf("A force holds at most %d units.", aces.MaxUnits)
	}
	pv := 0
	for _, n := range units {
		u, ok := catalog.ByName(n)
		if !ok || !aces.Buyable(u) {
			return nf, fmt.Errorf("%s is not a unit an Aces force can field.", n)
		}
		pv += u.PV
		nf.Units = append(nf.Units, u.Name)
	}
	if imported == nil && len(nf.Units) < c.MinStartingUnits { // an import has any number
		return nf, fmt.Errorf("A %s force starts with at least %d units (you have %d).", c.Name, c.MinStartingUnits, len(nf.Units))
	}
	if limit := aces.StartingPVLimit(c, d); imported == nil && pv > limit {
		return nf, fmt.Errorf("The starting units come to %d PV; a %s force at %s starts with at most %d PV.", pv, c.Name, d.Name, limit)
	}
	if imported == nil {
		nf.StartingWarchest = aces.StartingWarchest(c, d, pv) // unspent PV becomes SP
	}
	return nf, nil
}

// parsePilots checks a new force's named pilots (the campaign's count of them) and adds them: each with the campaign's starting SP, or an external import's.
func parsePilots(nf *storage.NewAcesForce, c aces.Campaign, pilots []acesNewPilot, imported bool) error {
	if len(pilots) < c.MinPilots || len(pilots) > min(c.MaxStartingPilots, aces.MaxPilots) {
		return fmt.Errorf("A %s force starts with %d to %d named pilots.", c.Name, c.MinPilots, c.MaxStartingPilots)
	}
	var made []pilot.AcesPilot
	for _, p := range pilots {
		np, err := p.parse(made)
		if err != nil {
			return err
		}
		if imported {
			np, err = p.withImportedSP(np, c.ID)
		} else {
			np, err = p.withStartingSP(np, c)
		}
		if err != nil {
			return err
		}
		nf.Pilots = append(nf.Pilots, np)
		made = append(made, pilot.AcesPilot{Callsign: np.Callsign, Portrait: np.Portrait})
	}
	return nil
}

// forceReq is the part every request on an existing force has.
type forceReq struct {
	Force string `json:"force"`
}

// acesSettings is POST /api/aces/force/settings: rename the force, or change either difficulty modifier. (A commander is chosen for each sortie, when it is
// launched.)
func (s *Server) acesSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		Name    string `json:"name"`
		PVLevel string `json:"pvLevel"`
		SPLevel string `json:"spLevel"`
		// BookList, when sent, chooses whether the force buys only from its book's purchase list.
		BookList *bool `json:"bookList"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	// During a sortie the force can still be renamed (as a Classic force can during a battle), but its difficulty can't change under the sortie.
	s.acesEditThenDuringSortie(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		if op := e.Force.Operation; op != nil && (req.PVLevel != e.Force.PVLevel || req.SPLevel != e.Force.SPLevel) {
			return acesLocked(acesSortieLockMessage(op))
		}
		name, err := aces.ParseForceName(req.Name)
		if err != nil {
			return acesProblem(err.Error())
		}
		_, ok1 := aces.DifficultyByID(req.PVLevel)
		_, ok2 := aces.DifficultyByID(req.SPLevel)
		if !ok1 || !ok2 {
			return acesProblem("Choose both difficulty modifiers.")
		}
		f := e.Force
		if err := e.SetForce(name, req.PVLevel, req.SPLevel); err != nil {
			return err
		}
		var changes []string
		if req.BookList != nil && *req.BookList != f.BookList {
			b := acesPurchaseList(f)
			if b == nil {
				return acesProblem("This force's campaign has no purchase list.")
			}
			if err := e.SetBookList(*req.BookList); err != nil {
				return err
			}
			if *req.BookList {
				changes = append(changes, "buys only from the "+b.Theater+" purchase list")
			} else {
				changes = append(changes, "buys from every unit")
			}
		}
		if name != f.Name {
			changes = append(changes, "renamed to "+name)
		}
		for _, c := range []struct{ what, from, to string }{{"Player Force PV", f.PVLevel, req.PVLevel}, {"SP Earned", f.SPLevel, req.SPLevel}} {
			if c.from != c.to {
				d, _ := aces.DifficultyByID(c.to)
				changes = append(changes, fmt.Sprintf("%s %d%% (%s)", c.what, d.Percent, d.Name))
			}
		}
		if len(changes) == 0 {
			return nil
		}
		return e.Log(storage.HistoryCampaign, "Force "+strings.Join(changes, ", ")+".", 0)
	}, nil)
}

// acesDeleteForce is POST /api/aces/force/delete.
func (s *Server) acesDeleteForce(w http.ResponseWriter, r *http.Request) {
	var req forceReq
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	// A sortie in progress goes with the force: its battle is deleted in MekBay once the force is.
	var operation string
	if f, _, _, err := s.store.AcesForce(r.Context(), pt.ID, req.Force); err == nil && f.Operation != nil {
		operation = f.Operation.OperationID
	}
	if err := s.store.DeleteAcesForce(r.Context(), pt.ID, req.Force); errors.Is(err, storage.ErrAcesForceNotFound) {
		http.Error(w, "That force is not yours, or no longer exists.", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "could not delete the force", http.StatusInternalServerError)
		return
	}
	if operation != "" {
		s.cleanUpInBackground(currentSeed(r), []string{operation})
	}
	w.WriteHeader(http.StatusNoContent)
}

// acesBuy is POST /api/aces/units/buy: units bought for PV times 40 SP each.
func (s *Server) acesBuy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		Units []string `json:"units"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		if len(req.Units) == 0 {
			return acesProblem("Choose a unit to buy.")
		}
		held := len(req.Units)
		for _, u := range e.Units {
			if !u.Lost { // the Memorial's take no room
				held++
			}
		}
		if held > aces.MaxUnits {
			return acesProblem(fmt.Sprintf("A force holds at most %d units.", aces.MaxUnits))
		}
		cost := 0
		list := acesPurchaseList(e.Force)
		for _, n := range req.Units {
			u, ok := catalog.ByName(n)
			if !ok || !aces.Buyable(u) {
				return acesProblem(n + " is not a unit an Aces force can field.")
			}
			if acesBuysFromList(e.Force) && !list.OnList(n) {
				return acesProblem(acesUnitName(u) + " is not on the " + list.Theater + " purchase list, which this force buys from (Force settings).")
			}
			cost += aces.PurchaseCost(u.PV)
		}
		if err := e.Spend(cost); err != nil {
			return err
		}
		if err := e.AddUnits(req.Units); err != nil {
			return err
		}
		return e.Log(storage.HistoryHangar, "Bought "+acesUnitList(req.Units)+".", -cost)
	})
}

// acesUnitReq names one of the force's units.
type acesUnitReq struct {
	forceReq
	Unit string `json:"unit"`
}

// acesReconfigure is POST /api/aces/units/reconfigure: an OMNI unit changed to another configuration, for aces.ReconfigureCost.
func (s *Server) acesReconfigure(w http.ResponseWriter, r *http.Request) {
	var req struct {
		acesUnitReq
		To string `json:"to"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		u, ok := e.Unit(req.Unit)
		if !ok || u.Lost {
			return acesProblem("That unit is not in your roster.")
		}
		cu, _ := catalog.ByName(u.Unit)
		for _, v := range aces.OmniVariants(cu) {
			if v.Name == req.To {
				cost := aces.ReconfigureCost(cu, v)
				if err := e.Spend(cost); err != nil {
					return err
				}
				if err := e.SetUnit(u.ID, v.Name); err != nil {
					return err
				}
				return e.Log(storage.HistoryHangar, "Reconfigured "+acesUnitName(cu)+" to "+acesVariantName(v)+".", -cost)
			}
		}
		return acesProblem("That is not a variant this unit can be reconfigured as.")
	})
}

// acesUnitLost is POST /api/aces/units/lost: a unit moved to the Memorial (truly destroyed), or back.
func (s *Server) acesUnitLost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		acesUnitReq
		Lost bool `json:"lost"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		u, ok := e.Unit(req.Unit)
		if !ok {
			return acesProblem("That unit is not in your force.")
		}
		if err := e.SetUnitLost(req.Unit, req.Lost); err != nil {
			return err
		}
		cu, _ := catalog.ByName(u.Unit)
		if req.Lost {
			return e.Log(storage.HistoryHangar, acesUnitName(cu)+" was lost (to the Memorial).", 0)
		}
		return e.Log(storage.HistoryCorrections, acesUnitName(cu)+" was restored to the roster.", 0)
	})
}

// acesUnitSell is POST /api/aces/units/sell: a unit on the roster sold for half its purchase price (its PV × 20 SP, whatever its condition), paid into the
// warchest as a negative purchase on the latest line of the campaign log, as the paper log has it.
func (s *Server) acesUnitSell(w http.ResponseWriter, r *http.Request) {
	var req acesUnitReq
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		u, ok := e.Unit(req.Unit)
		if !ok || u.Lost {
			return acesProblem("That unit is not on your roster.")
		}
		cu, ok := catalog.ByName(u.Unit)
		if !ok {
			return acesProblem("That unit is not in the unit list, so it has no price.")
		}
		if err := e.RemoveUnit(req.Unit); err != nil {
			return err
		}
		value := aces.SellValue(cu.PV)
		if err := e.Spend(-value); err != nil {
			return err
		}
		return e.Log(storage.HistoryHangar, "Sold "+acesUnitName(cu)+".", value)
	})
}

// acesAddPilot is POST /api/aces/pilots/add: a new named pilot, with the campaign's starting SP (150) all allocated and the Edge abilities that buys chosen, as
// a starting pilot has; what hiring them costs goes on the next sortie log.
func (s *Server) acesAddPilot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		acesNewPilot
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		living := livingAces(e.Pilots, "")
		if len(living) >= aces.MaxPilots {
			return acesProblem(fmt.Sprintf("A force has at most %d living named pilots.", aces.MaxPilots))
		}
		np, err := req.acesNewPilot.parse(living)
		if err != nil {
			return err
		}
		// The recruit's starting SP, every point allocated (the Recruit dialog's second page), as a starting pilot's.
		c, _ := aces.CampaignByID(e.Force.Campaign)
		if np, err = req.acesNewPilot.withStartingSP(np, c); err != nil {
			return err
		}
		if _, err = e.AddPilot(np); err != nil {
			return err
		}
		return e.Log(storage.HistoryPilot, fmt.Sprintf("Recruited %s (%s): %s.", np.Callsign, acesTypeName(np.Type), acesAllocationText(np.SP)), 0)
	})
}

// acesSavePilot is POST /api/aces/pilots/save: a pilot card as the player filled it in: callsign, portrait, SP earned and its allocation, MVPs, sorties,
// the Wounded box, killed in action, and the Edge abilities learned. The type never changes.
func (s *Server) acesSavePilot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		Pilot     string       `json:"pilot"`
		Callsign  string       `json:"callsign"`
		Portrait  string       `json:"portrait"`
		Total     int          `json:"total"`
		SP        pilot.AcesSP `json:"sp"`
		MVPs      int          `json:"mvps"`
		Sorties   int          `json:"sorties"`
		Wounded   bool         `json:"wounded"`
		Fallen    bool         `json:"fallen"`
		Abilities []string     `json:"abilities"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		p, ok := e.Pilot(req.Pilot)
		if !ok {
			return acesProblem("That pilot is not in your force.")
		}
		callsign, err := pilot.ParseCallsign(req.Callsign)
		if err != nil {
			return acesProblem(err.Error())
		}
		if req.Portrait != "" && !pilot.ValidPortrait(req.Portrait) {
			return acesProblem("Pick a portrait from the list.")
		}
		if !req.Fallen {
			for _, o := range livingAces(e.Pilots, p.ID) {
				if strings.EqualFold(o.Callsign, callsign) {
					return acesProblem(callsign + " is already one of your pilots' callsigns.")
				}
				if req.Portrait != "" && o.View().Portrait == req.Portrait {
					return acesProblem("Another pilot already has that portrait.")
				}
			}
			if p.Fallen && len(livingAces(e.Pilots, "")) >= aces.MaxPilots {
				return acesProblem(fmt.Sprintf("A force has at most %d living named pilots.", aces.MaxPilots))
			}
		}
		if !req.SP.Valid() || req.Total < 0 || req.Total > 1_000_000 || req.SP.Total() > req.Total {
			return acesProblem("A pilot can't allocate more SP than they have earned.")
		}
		if req.MVPs < 0 || req.Sorties < 0 || req.MVPs > 10_000 || req.Sorties > 10_000 {
			return acesProblem("MVPs and sorties are whole numbers from 0 up.")
		}
		p.Callsign, p.Portrait, p.TotalSP, p.SP, p.MVPs, p.Sorties, p.Wounded, p.Fallen = callsign, req.Portrait, req.Total, req.SP, req.MVPs, req.Sorties,
			req.Wounded && !req.Fallen, req.Fallen
		seen := map[string]bool{}
		had := p.Abilities
		p.Abilities = nil
		for _, a := range req.Abilities {
			// A newly learned ability must be one the campaign offers this pilot's type; one already learned stays (learned before a limit applied).
			_, known := pilot.AcesAbilityByID(a)
			if seen[a] || (!slices.Contains(had, a) && !pilot.ValidAcesAbility(e.Force.Campaign, p.Type, a)) || !known {
				return acesProblem("Choose each Edge ability once, from the list (some are for BattleMech or combat vehicle pilots only).")
			}
			seen[a] = true
			p.Abilities = append(p.Abilities, a)
		}
		if len(p.Abilities) > p.EdgeAbilities() {
			return acesProblem(fmt.Sprintf("%s has earned %d Edge abilities.", callsign, p.EdgeAbilities()))
		}
		before, _ := e.Pilot(req.Pilot)
		if err := e.SavePilot(p); err != nil {
			return err
		}
		if kind, text := acesPilotHistory(before, p); text != "" {
			return e.Log(kind, text, 0)
		}
		return nil
	})
}

// acesDeletePilot is POST /api/aces/pilots/delete: a pilot struck off for good (a mistake).
func (s *Server) acesDeletePilot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		Pilot string `json:"pilot"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		p, ok := e.Pilot(req.Pilot)
		if !ok {
			return acesProblem("That pilot is not in your force.")
		}
		if err := e.DeletePilot(req.Pilot); err != nil {
			return err
		}
		return e.Log(storage.HistoryPilot, "Removed "+p.Callsign+" from the force.", 0)
	})
}

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// acesSortieDetails are a campaign log line's own fields.
type acesSortieDetails struct {
	PlayedOn string `json:"playedOn"`
	Number   int    `json:"number"`
	Name     string `json:"name"`
	Win      bool   `json:"win"`
	Keywords string `json:"keywords"`
}

func (d acesSortieDetails) parse() (acesSortieDetails, error) {
	if !datePattern.MatchString(d.PlayedOn) {
		return d, acesProblem("Give the date the sortie was played.")
	}
	if d.Number < 0 || d.Number > 999 {
		return d, acesProblem("The sortie number is the book's, from 0 to 999.")
	}
	name, err := aces.ParseSortieName(d.Name)
	if err != nil {
		return d, acesProblem(err.Error())
	}
	d.Name = name
	d.Keywords = strings.Join(strings.Fields(d.Keywords), " ")
	if utf8.RuneCountInString(d.Keywords) > 200 {
		return d, acesProblem("Keep the keywords gained under 200 characters.")
	}
	return d, nil
}

// acesLogSortie is POST /api/aces/sorties: a sortie log filled in by hand, applied (see applyAcesSortie). A sortie launched in MekBay is completed instead
// (acesSortieComplete).
func (s *Server) acesLogSortie(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		acesSortieDetails
		Primary   int               `json:"primary"`
		Other     int               `json:"other"`
		Recon     int               `json:"recon"`
		Waypoints int               `json:"waypoints"`
		Rearm     int               `json:"rearm"`
		Wounded   int               `json:"wounded"`
		NewPilots int               `json:"newPilots"`
		Damage    map[string]string `json:"damage"` // unit ID → damage level
		Lost      []string          `json:"lost"`   // destroyed units that were truly destroyed
		Awards    []acesAward       `json:"awards"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	var label string
	s.acesEditThen(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		details, err := req.acesSortieDetails.parse()
		if err != nil {
			return err
		}
		if req.Other < 0 {
			return acesProblem("Every amount on the sortie log must be a whole number from 0 up.")
		}
		label, err = applyAcesSortie(e, acesSortieInput{details: details, log: aces.SortieLog{Primary: req.Primary, Other: req.Other, Recon: req.Recon,
			Waypoints: req.Waypoints, Rearm: req.Rearm, Wounded: req.Wounded, NewPilots: req.NewPilots}, damage: req.Damage, lost: req.Lost, awards: req.Awards})
		return err
	}, func() {
		// The force's rollback point: just after this sortie (its line logged first, so the checkpoint keeps it).
		s.recordCheckpoint(r.Context(), pt.ID, storage.AcesCampaign(req.Force), label)
	})
}

// acesUndoSortie is POST /api/aces/sorties/undo: the campaign log's last line taken back, with what it did to the pilots and units.
func (s *Server) acesUndoSortie(w http.ResponseWriter, r *http.Request) {
	var req forceReq
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		so, err := e.UndoLatestSortie()
		switch {
		case errors.Is(err, storage.ErrNoSortie):
			return acesProblem("There is no sortie to undo.")
		case errors.Is(err, storage.ErrPurchasesAfterSortie):
			return acesProblem("Units were bought or sold after the latest sortie, so it can't be undone.")
		case err != nil:
			return err
		}
		return e.Log(storage.HistoryCorrections, "Undid "+acesSortieLabel(so.Number, so.Name)+" in the campaign log.", -(so.Earnings - so.PilotsSP))
	})
}

// acesEditSortie is POST /api/aces/sorties/edit: a campaign log line's date, number, name, win and keywords corrected.
func (s *Server) acesEditSortie(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		acesSortieDetails
		Seq int `json:"seq"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	s.acesEdit(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		d, err := req.acesSortieDetails.parse()
		if err != nil {
			return err
		}
		if err := e.SetSortieDetails(req.Seq, d.PlayedOn, d.Number, d.Name, d.Win, d.Keywords); errors.Is(err, storage.ErrNoSortie) {
			return acesProblem("That sortie is not in the campaign log.")
		} else if err != nil {
			return err
		}
		return e.Log(storage.HistoryCorrections, "Edited "+acesSortieLabel(d.Number, d.Name)+" in the campaign log.", 0)
	})
}

// acesPurchaseList is the force's book when that book has a purchase list (aces.Book.Purchases), else nil.
func acesPurchaseList(f storage.AcesForce) *aces.Book {
	if b, ok := aces.BookFor(f.Book); ok && len(b.Purchases) > 0 {
		return b
	}
	return nil
}

// acesBuysFromList says the force buys only from its book's purchase list: its choice, and a list to buy from.
func acesBuysFromList(f storage.AcesForce) bool { return f.BookList && acesPurchaseList(f) != nil }
