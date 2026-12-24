package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// Launching a BattleTech: Aces sortie: the Classic Deploy wizard (mekbay.js, in its Aces mode) divides the force's units and its named pilots among 1 to 4
// players, each pilot only in a unit of their type, picks a commander, and POST /api/aces/sortie/start builds an Alpha Strike force per player in MekBay and one
// operation for them (no OpFor: Aces plays it from its AI cards). The sortie stays in progress (storage.AcesOperation) until it is logged (the sortie log) or
// aborted. Completing it from MekBay's damage is a later step.

// acesLinkCampaign is what a force's MekBay links are kept under (storage.EnsureMekBayLink names a campaign; an Aces force is its own).
func acesLinkCampaign(forceID string) string { return "aces:" + forceID }

// acesSortieOperationName is the operation's name in MekBay: the force and the sortie.
func acesSortieOperationName(f storage.AcesForce, number int, name string) string {
	return fmt.Sprintf("%s - Sortie %02d: %s", f.Name, number, name) // the books number their sorties 01, 02...
}

// acesTypeFlies says which Alpha Strike unit types a pilot of each type may take (VTOLs are combat vehicles; a support vehicle counts as one).
var acesTypeFlies = map[string][]string{"BM": {"BM", "IM"}, "CV": {"CV", "SV"}, "BA": {"BA"}}

func acesCanFly(pilotType, asType string) bool {
	for _, t := range acesTypeFlies[pilotType] {
		if t == asType {
			return true
		}
	}
	return false
}

// acesDeployPilot is a named pilot as the Deploy wizard shows them (pilotcard.js): their card's columns and learned abilities, their type as the line under
// their name, and their Alpha Strike stats in place of Gunnery and Piloting.
type acesDeployPilot struct {
	pilot.AcesPilotView
	Rank  string      `json:"rank"`  // the line under the name in the pilot chips: the pilot's type
	Stats [][3]string `json:"stats"` // the chips' strip (PilotCard.strip): Skill, Edge tokens, Edge abilities
}

var acesDeployStats = [][3]string{{"skill", "SKILL", "Skill"}, {"edgeTokens", "EDGE", "Edge tokens"}, {"abilities", "ABIL", "Edge abilities"}}

// acesDeployPilots are the living pilots, as the Start sortie wizard lists them: a wounded one is shown sitting it out (greyed, not to be assigned; the
// server refuses them too).
func acesDeployPilots(pilots []pilot.AcesPilot) []acesDeployPilot {
	out := []acesDeployPilot{}
	for _, p := range pilots {
		if p.Fallen {
			continue
		}
		v := p.View()
		out = append(out, acesDeployPilot{AcesPilotView: v, Rank: v.TypeName, Stats: acesDeployStats})
	}
	return out
}

// acesDeployUnits are the force's units that can take part in a sortie (not lost), as the Deploy wizard lists them: by roster ID, with their PV and Alpha
// Strike type.
func acesDeployUnits(units []storage.AcesUnit) []hangarUnitView {
	out := []hangarUnitView{}
	for _, u := range units {
		if u.Lost {
			continue
		}
		cu, ok := catalog.ByName(u.Unit)
		if !ok {
			continue
		}
		v := acesUnitView(cu)
		v.ID = u.ID
		v.SwapOptions = acesSwapOptions(cu) // the wizard proposes OMNI reconfigurations, paid when the sortie launches
		out = append(out, v)
	}
	return out
}

// acesDeployPage is what an Aces force's page gives its Deploy wizard (acesforce.html): the force, its Player Force PV %, its pilots who can take part, and the
// sortie in progress (its MekBay link and title) when there is one.
type acesDeployPage struct {
	Force   string
	PVLevel string // the Player Force PV % level's name, e.g. "Veteran"
	// MinPlayers and MaxPlayers are how many players the force's campaign is played by (Aces: 1 to 6): the dialog's player choice.
	MinPlayers, MaxPlayers int
	PVPercent              int
	Pilots                 string // acesDeployPilots as JSON
	InProgress             bool
	OperationURL           string
	BattleCache            string // the sortie in progress's forces as deployed ({forces, updatedAt: 0}), as Classic's dialog embeds its last read
	Title                  string // "Sortie 4: Tunnel Raid"
	// FixedNumber, FixedName and FixedPV: the sortie a coded campaign's sortie page launches (the dialog's first page shows them, not to be changed); "" elsewhere.
	FixedNumber, FixedName string
	FixedPV                int
	// FixedRecon are that sortie's Reconnaissance options the force may take, as JSON ([{i, label, cost, max, read}]); "" when the book gives none (the
	// players then type what they spent).
	FixedRecon    string
	FixedReconOne bool // that sortie has the players take exactly one option (05)
}

func (s *Server) acesDeploy(r *http.Request, pt string, f storage.AcesForce, units []storage.AcesUnit, pilots []pilot.AcesPilot) *acesDeployPage {
	level, _ := aces.DifficultyByID(f.PVLevel)
	b, _ := json.Marshal(acesDeployPilots(pilots))
	d := &acesDeployPage{Force: f.ID, PVLevel: level.Name, PVPercent: level.Percent, Pilots: string(b)}
	if c, ok := aces.CampaignByID(f.Campaign); ok {
		d.MinPlayers, d.MaxPlayers = max(1, c.MinPlayers), min(max(1, c.MaxPlayers), mekbay.MaxPlayers)
	}
	if op := f.Operation; op != nil {
		d.InProgress, d.Title = true, fmt.Sprintf("Sortie %02d: %s", op.Number, op.Name)
		link, err := s.mekbayLink(r, pt, acesLinkCampaign(f.ID), tableLabel, mekbay.AccountUID(currentSeed(r), mekbay.SlotHangar), url.Values{"operation": {op.OperationID}})
		if err != nil {
			log.Printf("link to the Aces sortie: %v", err)
		}
		d.OperationURL = link
		// The sortie's forces as deployed, which the Operation view paints at once before MekBay's read is applied over them.
		if b, err := json.Marshal(map[string]any{"forces": acesBaselineForces(f, units, pilots), "updatedAt": 0}); err == nil {
			d.BattleCache = string(b)
		}
	}
	return d
}

// acesSortieSetup is GET /api/aces/sortie/setup?force=: the force's units for the Deploy wizard (its pilots are in the page), in the shape the Classic
// hangar answers.
func (s *Server) acesSortieSetup(w http.ResponseWriter, r *http.Request) {
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	f, units, _, err := s.store.AcesForce(r.Context(), playthroughID(seed), r.URL.Query().Get("force"))
	if errors.Is(err, storage.ErrAcesForceNotFound) {
		http.Error(w, "That force is not yours, or no longer exists.", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not load the force", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// swaps and paidSwaps: the wizard's Reconfigure buttons, priced as on the force page, the total staged against the warchest and paid by the launch.
	_ = json.NewEncoder(w).Encode(map[string]any{"units": acesDeployUnits(units), "force": f.Name, "swaps": true, "paidSwaps": true, "warchest": f.Warchest()})
}

// acesSortieStart is POST /api/aces/sortie/start: the Deploy wizard's plan (players, pN_units, pN_assign_unit / pN_assign_pilot, commander) and the sortie's
// number, name and book PV. Everything is checked again here before MekBay is touched.
func (s *Server) acesSortieStart(w http.ResponseWriter, r *http.Request) {
	pt, ok := s.acesFormRequest(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	f, units, pilots, err := s.store.AcesForce(ctx, pt.ID, r.PostFormValue("force"))
	if errors.Is(err, storage.ErrAcesForceNotFound) {
		http.Error(w, "That force is not yours, or no longer exists.", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not load the force", http.StatusInternalServerError)
		return
	}
	if f.Operation != nil {
		http.Error(w, fmt.Sprintf("Sortie %02d: %s is in progress. Abort it first.", f.Operation.Number, f.Operation.Name), http.StatusConflict)
		return
	}
	plan, drafts, op, swaps, err := parseAcesSortie(r.PostForm, f, units, pilots)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The OMNI reconfigurations the wizard proposed are paid for and made on the roster first, in one transaction, as Classic's Start battle does; they stay
	// if MekBay then fails (the units are simply in their new configurations).
	if len(swaps) > 0 {
		err := s.store.EditAcesForce(ctx, pt.ID, f.ID, func(e *storage.AcesEdit) error {
			if e.Force.Operation != nil {
				return storage.ErrSortieInProgress
			}
			for _, sw := range swaps {
				u, ok := e.Unit(sw.unit)
				if !ok || u.Lost || u.Unit != sw.from {
					return acesProblem("A unit you reconfigured changed meanwhile. Reopen the wizard to reload it.")
				}
				if err := e.Spend(sw.cost); err != nil {
					return err
				}
				if err := e.SetUnit(sw.unit, sw.to); err != nil {
					return err
				}
				from, _ := catalog.ByName(sw.from)
				to, _ := catalog.ByName(sw.to)
				if err := e.Log(storage.HistoryHangar, fmt.Sprintf("Reconfigured %s to %s for %s.", acesUnitName(from), acesVariantName(to), acesSortieLabel(op.Number, op.Name)), -sw.cost); err != nil {
					return err
				}
			}
			return nil
		})
		var problem acesProblem
		switch {
		case errors.As(err, &problem):
			http.Error(w, string(problem), http.StatusConflict)
			return
		case errors.Is(err, storage.ErrInsufficientFunds):
			http.Error(w, "The warchest can't pay for the reconfigurations.", http.StatusConflict)
			return
		case errors.Is(err, storage.ErrSortieInProgress):
			http.Error(w, "Another sortie was launched meanwhile.", http.StatusConflict)
			return
		case err != nil:
			log.Printf("Aces sortie reconfigure: %v", err)
			http.Error(w, "could not reconfigure the units", http.StatusInternalServerError)
			return
		}
	}
	account := mekbay.AccountUID(currentSeed(r), mekbay.SlotHangar)
	req := mekbay.BattleRequest{Account: account, Provided: true, OperationName: acesSortieOperationName(f, op.Number, op.Name)}
	// A coded campaign's sortie with an opposing force in its book: built as the operation's enemy force (none otherwise: the players run it from the cards).
	if b, so := acesBookSortieOf(f, op.Number); so != nil && so.OpFor != nil {
		_, held := bookProgress(b, f)
		req.OpFor.Draft = acesOpForDraft(so, acesSortieLabel(op.Number, op.Name), held, plan.Recon)
		req.Allies = acesAlliesDraft(so, acesSortieLabel(op.Number, op.Name), held, plan.Recon)
	}
	for i, d := range drafts {
		req.Players = append(req.Players, mekbay.BattlePlayer{Number: i + 1, Name: d.Name, Draft: d})
	}
	got, err := s.mekbay.StartBattle(ctx, req)
	if err != nil {
		log.Printf("launch Aces sortie: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	for i := range plan.Players {
		if i < len(got.PlayerInstances) {
			plan.Players[i].Instance = got.PlayerInstances[i]
		}
	}
	op.OperationID, op.Plan, op.StartedAt = got.OperationID, plan, time.Now().Unix()
	launched := f
	launched.Operation = &op
	if err := s.store.EditAcesForce(ctx, pt.ID, f.ID, func(e *storage.AcesEdit) error {
		if err := e.StartOperation(op); err != nil {
			return err
		}
		return e.Log(storage.HistoryMission, acesLaunchHistory(acesSortieLabel(op.Number, op.Name), drafts), 0)
	}); err != nil {
		log.Printf("record Aces sortie: %v", err)
		s.deleteBattle(ctx, currentSeed(r), got.OperationID) // nothing remembers the sortie just built, so it is deleted in MekBay rather than left behind
		status, msg := http.StatusInternalServerError, "The sortie could not be recorded, so it was not launched. Try again."
		if errors.Is(err, storage.ErrSortieInProgress) {
			status, msg = http.StatusConflict, "Another sortie was launched meanwhile."
		}
		http.Error(w, msg, status)
		return
	}
	link, err := s.mekbayLink(r, pt.ID, acesLinkCampaign(f.ID), tableLabel, account, url.Values{"operation": {got.OperationID}})
	if err != nil {
		log.Printf("link to the Aces sortie: %v", err)
		http.Error(w, "could not make the link", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(battleResponse{URL: link, Operation: got.OperationID, Forces: acesBaselineForces(launched, units, pilots)})
}

// acesOpForDraft is a book sortie's opposing force as an Alpha Strike force, for a force holding these keywords: a group per deployment, in the book's order
// (on the map, entering, reserve, special), each line's count that many units with the line's Skill and pilot, its commander marked (MekBay's formation
// commander). No groups when the book sets none.
func acesOpForDraft(so *aces.Sortie, label string, held aces.Held, picks map[int]int) mekbay.ForceDraft {
	d := mekbay.ForceDraft{Name: "OpFor - " + label, System: mekbay.SystemAS}
	// What the Reconnaissance options taken remove (18-W's Manticore) is left out, and what they damage (18-Y) starts damaged; a force they make the players'
	// allies (05-W) is built on their side instead (acesAlliesDraft).
	sided := so.Sided(picks)
	if sided != "opfor" {
		d.Groups = acesForceGroups(so.UnitsAfter(so.OpFor, held, picks), "")
	}
	// A second opposing force (its own Command deck) is built into the same enemy force, its groups named after it.
	if so.OpFor2 != nil && sided != "opfor2" {
		d.Groups = append(d.Groups, acesForceGroups(so.UnitsAfter(so.OpFor2, held, picks), so.OpFor2.Name)...)
	}
	nameOpForUnits(&d)
	return d
}

// acesAlliesDraft is the players' side of a sortie beyond their own force, built as a friendly force of its own: the book's allies (the Aces deck's, or units
// the players control, like 08's Speaker's tank), and the units the Reconnaissance options taken give them (17-X's Elementals), as a group of their own
// ("Reinforcements"). No groups when there are none.
func acesAlliesDraft(so *aces.Sortie, label string, held aces.Held, picks map[int]int) mekbay.ForceDraft {
	d := mekbay.ForceDraft{Name: "Allies - " + label, System: mekbay.SystemAS}
	if so.Allies != nil {
		d.Name = so.Allies.Name + " - " + label
		d.Groups = acesForceGroups(so.Allies.UnitsFor(held), "")
	}
	// An opposing force the players side with (05-W), named after it.
	switch so.Sided(picks) {
	case "opfor":
		d.Groups = append(d.Groups, acesForceGroups(so.UnitsAfter(so.OpFor, held, picks), so.OpFor.Name)...)
	case "opfor2":
		d.Groups = append(d.Groups, acesForceGroups(so.UnitsAfter(so.OpFor2, held, picks), so.OpFor2.Name)...)
	}
	if extra := so.ReconUnits(picks); len(extra) > 0 {
		d.Groups = append(d.Groups, acesForceGroups(extra, "Reinforcements")...)
	}
	return d
}

// acesForceGroups are one of a sortie's forces as MekBay groups, one per deployment ("OpFor", "Reserve", ...; prefixed with the force's name when given).
func acesForceGroups(units []aces.OpForUnit, prefix string) []mekbay.GroupDraft {
	var out []mekbay.GroupDraft
	for _, deploy := range aces.OpForDeploys {
		name := aces.OpForGroup(deploy)
		if prefix != "" {
			name = prefix
			if deploy != aces.DeployShown {
				name += ": " + aces.OpForGroup(deploy)
			}
		}
		g := mekbay.GroupDraft{Name: name}
		for _, u := range units {
			if u.DeployOf() != deploy {
				continue
			}
			cu, _ := catalog.ByName(u.Unit) // the book was checked against the catalog when it loaded
			for k := range u.Count {
				g.Units = append(g.Units, mekbay.UnitDraft{Unit: cu.Name, PV: cu.PV, Gunnery: u.SkillOrDefault(), Pilot: u.Pilot, Commander: u.Commander && k == 0,
					ArmorLost: u.ArmorLost, Crits: u.Crits})
			}
		}
		if len(g.Units) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// acesReconPicks reads the Reconnaissance options taken for a book's sortie ("index:count", count 1 when left out) and what they cost a force holding these
// keywords.
func acesReconPicks(so *aces.Sortie, held aces.Held, posted []string) (map[int]int, int, error) {
	picks, sp := map[int]int{}, 0
	for _, p := range posted {
		is, cs, hasCount := strings.Cut(p, ":")
		i, err := strconv.Atoi(is)
		n := 1
		if hasCount {
			n, err = strconv.Atoi(cs)
		}
		if err != nil || i < 0 || i >= len(so.Recon) || n < 1 || picks[i] > 0 {
			return nil, 0, fmt.Errorf("choose each reconnaissance option once")
		}
		r := so.Recon[i]
		if !r.Offered(held) {
			return nil, 0, fmt.Errorf("%s isn't open to your force", r.Label)
		}
		if n > max(1, r.Max) {
			return nil, 0, fmt.Errorf("%s can be taken at most %d times", r.Label, max(1, r.Max))
		}
		picks[i] = n
		sp += r.Cost(held) * n
	}
	for i := range picks {
		if r := so.Recon[i]; !so.AfterMet(r.After, picks) {
			return nil, 0, fmt.Errorf("%s needs %s too", r.Label, r.After)
		}
	}
	if len(picks) == 0 {
		return nil, 0, nil
	}
	return picks, sp, nil
}

// parseAcesSortie checks a sortie's plan against the force: 1 to 4 players, each with units of the force's roster (not lost, each taken once) and named pilots
// (living, not wounded, each in one unit of their type), the force within the sortie's PV limit (the book's PV at the force's Player Force PV %), and the
// commander one of the named pilots deployed. A unit taken may be reconfigured (variant_unit / variant_to pairs) to another of its OMNI configurations; it is
// counted and built as that variant, and the reconfigurations are returned with their prices for the launch to pay for and make. It returns the plan, each
// player's Alpha Strike force, the sortie's details and the reconfigurations.
func parseAcesSortie(form url.Values, f storage.AcesForce, units []storage.AcesUnit, pilots []pilot.AcesPilot) (storage.AcesPlan, []mekbay.ForceDraft, storage.AcesOperation, []acesSwap, error) {
	var plan storage.AcesPlan
	var op storage.AcesOperation
	var swaps []acesSwap
	fail := func(format string, a ...any) (storage.AcesPlan, []mekbay.ForceDraft, storage.AcesOperation, []acesSwap, error) {
		return plan, nil, op, nil, fmt.Errorf(format, a...)
	}
	variants := map[string]string{}
	vu, vt := form["variant_unit"], form["variant_to"]
	if len(vu) != len(vt) {
		return fail("A reconfigured unit needs a variant.")
	}
	for i, id := range vu {
		if _, dup := variants[id]; dup {
			return fail("A unit was reconfigured twice.")
		}
		variants[id] = vt[i]
	}
	name, err := aces.ParseSortieName(form.Get("sortie_name"))
	if err != nil {
		return fail("%s", err.Error())
	}
	number, _ := strconv.Atoi(strings.TrimSpace(form.Get("sortie_number")))
	if number < 0 || number > 999 {
		return fail("The sortie number is the book's, from 0 to 999.")
	}
	book, _ := strconv.Atoi(strings.TrimSpace(form.Get("book_pv")))
	if book < 1 || book > 9999 {
		return fail("Enter the PV the book lists for this sortie.")
	}
	// The SP spent on reconnaissance before the sortie (Sortie Setup step 3): the Sortie Log's Reconnaissance line when it is completed.
	recon := 0
	if v := strings.TrimSpace(form.Get("recon")); v != "" {
		if recon, err = strconv.Atoi(v); err != nil || recon < 0 || recon > 100_000 {
			return fail("Reconnaissance SP is a whole number from 0 up.")
		}
	}
	// A force on a coded campaign path plays the book's sorties: one its path offers and not completed yet, with the book's title and force PV, whatever was
	// posted.
	if b, ok := aces.BookFor(f.Book); ok {
		id := fmt.Sprintf("%02d", number)
		so, ok := b.Sortie(id)
		completed, held := bookProgress(b, f)
		if !ok || !b.Available(completed, held)[id] || completed[id] {
			return fail("Sortie %s isn't one your force can play now.", id)
		}
		name, book = so.Title, so.ForcePV
		// A sortie with Reconnaissance options in the book: the options taken (recon_pick "index:count"), each one the force may take and at most its max
		// times, priced by the book; their SP replaces any typed in.
		if len(so.Recon) > 0 {
			picks, sp, err := acesReconPicks(so, held, form["recon_pick"])
			if err != nil {
				return fail("%s", err.Error())
			}
			if so.ReconOne && (len(picks) != 1 || sumPicks(picks) != 1) {
				return fail("Choose one of this sortie's Reconnaissance options: the book has you take exactly one.")
			}
			plan.Recon, recon = picks, sp
		}
	}
	level, _ := aces.DifficultyByID(f.PVLevel)
	op = storage.AcesOperation{Number: number, Name: name, BookPV: book, PVLimit: aces.Percent(book, level.Percent), Recon: recon}

	players, _ := strconv.Atoi(form.Get("players"))
	camp, _ := aces.CampaignByID(f.Campaign)
	lo, hi := max(1, camp.MinPlayers), min(max(1, camp.MaxPlayers), mekbay.MaxPlayers)
	if players < lo || players > hi {
		return fail("A sortie of %s is played by %d to %d players.", camp.Name, lo, hi)
	}
	roster := map[string]storage.AcesUnit{}
	for _, u := range units {
		if !u.Lost {
			roster[u.ID] = u
		}
	}
	callsigns := map[string]pilot.AcesPilot{}
	for _, p := range pilots {
		if !p.Fallen {
			callsigns[strings.ToLower(p.Callsign)] = p
		}
	}
	takenUnits, takenPilots := map[string]bool{}, map[string]bool{}
	type deployed struct {
		player int
		unit   string
		pilot  pilot.AcesPilot
	}
	var named []deployed
	drafts := make([]mekbay.ForceDraft, players)
	total := 0
	for i := 0; i < players; i++ {
		pre := fmt.Sprintf("p%d_", i+1)
		pp := storage.AcesPlayerPlan{Crew: map[string]string{}}
		crew := map[string]pilot.AcesPilot{}
		ids, pilotNames := form[pre+"assign_unit"], form[pre+"assign_pilot"]
		if len(ids) != len(pilotNames) {
			return fail("bad request")
		}
		for j, id := range ids {
			name := strings.TrimSpace(pilotNames[j])
			if name == "" {
				continue
			}
			p, ok := callsigns[strings.ToLower(name)]
			if !ok {
				return fail("%s is not one of your living named pilots.", name)
			}
			if p.Wounded {
				return fail("%s is wounded and may not take part in a sortie.", p.Callsign)
			}
			if takenPilots[p.ID] {
				return fail("%s was given two units.", p.Callsign)
			}
			takenPilots[p.ID] = true
			crew[id] = p
		}
		draft := mekbay.ForceDraft{Name: f.Name, System: mekbay.SystemAS}
		if players > 1 {
			draft.Name = fmt.Sprintf("%s - Player %d", f.Name, i+1)
		}
		group := mekbay.GroupDraft{Name: "Deployed"}
		for _, id := range form[pre+"units"] {
			u, ok := roster[id]
			if !ok {
				return fail("A unit you took is no longer on your roster. Reopen the wizard to reload it.")
			}
			if takenUnits[id] {
				return fail("A unit was taken twice.")
			}
			takenUnits[id] = true
			cu, ok := catalog.ByName(u.Unit)
			if !ok {
				return fail("%s is not in the unit catalog.", u.Unit)
			}
			if to, ok := variants[id]; ok {
				v, found := catalog.Unit{}, false
				for _, o := range aces.OmniVariants(cu) {
					if o.Name == to {
						v, found = o, true
					}
				}
				if !found {
					return fail("%s can't be reconfigured to that variant.", cu.Chassis)
				}
				swaps = append(swaps, acesSwap{unit: id, from: cu.Name, to: v.Name, cost: aces.ReconfigureCost(cu, v)})
				cu = v // counted and built as the variant it will be
			}
			total += cu.PV
			ud := mekbay.UnitDraft{ID: id, Unit: cu.Name, PV: cu.PV, Gunnery: mekbay.DefaultSkill} // its roster ID, so the battle is read back by it
			if p, ok := crew[id]; ok {
				if !acesCanFly(p.Type, cu.ASType) {
					return fail("%s is a %s pilot and can't pilot a %s.", p.Callsign, p.View().TypeName, cu.Chassis)
				}
				ud.Pilot, ud.Gunnery, ud.Edge = p.Callsign, p.Skill(), p.EdgeTokens()
				pp.Crew[id] = p.ID
				named = append(named, deployed{i, id, p})
			}
			group.Units = append(group.Units, ud)
			pp.Units = append(pp.Units, id)
		}
		for id := range crew {
			if !takenUnits[id] {
				return fail("A named pilot was put in a unit their player didn't take.")
			}
		}
		if len(group.Units) == 0 {
			return fail("Every player takes at least one unit.")
		}
		draft.Groups = []mekbay.GroupDraft{group}
		drafts[i] = draft
		plan.Players = append(plan.Players, pp)
	}
	for id := range variants {
		if !takenUnits[id] {
			return fail("A unit was reconfigured but not taken.")
		}
	}
	cost := 0
	for _, sw := range swaps {
		cost += sw.cost
	}
	if cost > 0 && cost > f.Warchest() { // a force in debt still plays on
		return fail("Reconfiguring costs %d SP; the warchest holds %d SP.", cost, f.Warchest())
	}
	if total > op.PVLimit {
		return fail("The force totals %d PV, over the sortie's %d PV.", total, op.PVLimit)
	}
	// The commander: the one named pilot deployed, or the one chosen among several.
	if len(named) > 0 {
		cmd := named[0]
		if len(named) > 1 {
			want, found := strings.ToLower(strings.TrimSpace(form.Get("commander"))), false
			for _, d := range named {
				if strings.ToLower(d.pilot.Callsign) == want {
					cmd, found = d, true
				}
			}
			if !found {
				return fail("Choose which of your named pilots commands the force.")
			}
		}
		plan.Commander = cmd.pilot.ID
		for j, id := range plan.Players[cmd.player].Units {
			if id == cmd.unit {
				drafts[cmd.player].Groups[0].Units[j].Commander = true
			}
		}
	}
	// An option taken that needs a unit with an Alpha Strike special in the force (12-Z: RCN).
	if b, ok := aces.BookFor(f.Book); ok {
		if so, ok := b.Sortie(fmt.Sprintf("%02d", number)); ok {
			for i, r := range so.Recon {
				if plan.Recon[i] == 0 || r.NeedsSpecial == "" {
					continue
				}
				if !draftsHaveSpecial(drafts, r.NeedsSpecial) {
					return fail("%s needs a unit with the %s special in your force.", r.Label, r.NeedsSpecial)
				}
			}
		}
	}
	return plan, drafts, op, swaps, nil
}

// sumPicks is how many Reconnaissance options were taken, counting each time.
func sumPicks(picks map[int]int) int {
	n := 0
	for _, c := range picks {
		n += c
	}
	return n
}

// draftsHaveSpecial says whether a unit of the players' forces has an Alpha Strike special ("RCN"; one with a value, "IF2", counts by its name).
func draftsHaveSpecial(drafts []mekbay.ForceDraft, special string) bool {
	for _, d := range drafts {
		for _, g := range d.Groups {
			for _, u := range g.Units {
				cu, _ := catalog.ByName(u.Unit)
				for _, sp := range cu.ASSpecials {
					if sp == special || strings.HasPrefix(sp, special) && len(sp) > len(special) && (sp[len(special)] >= '0' && sp[len(special)] <= '9' || sp[len(special)] == '-') {
						return true
					}
				}
			}
		}
	}
	return false
}

// acesSwap is one OMNI reconfiguration a sortie's launch pays for and makes: the roster unit, from and to which variant, at what price.
type acesSwap struct {
	unit, from, to string
	cost           int
}

// acesSortieAbort is POST /api/aces/sortie/abort (form: force): the sortie in progress given up, its forces and operation deleted in MekBay, nothing logged.
func (s *Server) acesSortieAbort(w http.ResponseWriter, r *http.Request) {
	pt, ok := s.acesFormRequest(w, r)
	if !ok {
		return
	}
	// The two ways to give a sortie up, as Classic's battle (abortBattle, the `mode` field): "keep" (the default) closes it and deletes it in MekBay, keeping
	// every change made since the last checkpoint; "rollback" also puts the force back to that checkpoint (the end of the previous sortie, or its creation).
	mode := r.PostFormValue("mode")
	if mode != "" && mode != "keep" && mode != "rollback" {
		http.Error(w, "Choose how to abort: keep your changes or roll back.", http.StatusBadRequest)
		return
	}
	forceID := r.PostFormValue("force")
	key := storage.AcesCampaign(forceID)
	var cps []storage.Checkpoint
	if mode == "rollback" {
		var err error
		if cps, err = s.store.Checkpoints(r.Context(), pt.ID, key); err != nil {
			http.Error(w, "could not load the force's checkpoints", http.StatusInternalServerError) // not a silent "keep": the player asked for a rollback
			return
		}
	}
	var operation, label string
	err := s.store.EditAcesForce(r.Context(), pt.ID, forceID, func(e *storage.AcesEdit) error {
		if e.Force.Operation == nil {
			return errNoAcesSortie
		}
		operation = e.Force.Operation.OperationID
		label = acesSortieLabel(e.Force.Operation.Number, e.Force.Operation.Name)
		return e.EndOperation()
	})
	switch {
	case errors.Is(err, storage.ErrAcesForceNotFound), errors.Is(err, errNoAcesSortie):
		http.Error(w, "There is no sortie in progress.", http.StatusNotFound)
		return
	case err != nil:
		http.Error(w, "could not abort the sortie", http.StatusInternalServerError)
		return
	}
	line := "Aborted " + label + ", keeping every change since the last checkpoint."
	if len(cps) > 0 {
		// The history goes back with the force (the launch's line too); one line, once the sortie is forgotten, says it was aborted and rolled back.
		if err := s.store.RestoreCheckpoint(r.Context(), pt.ID, key, cps[0].Seq); err != nil {
			log.Printf("roll back on the Aces abort: %v", err)
			line = "Aborted " + label + ", keeping every change since the last checkpoint (the rollback failed)."
		} else {
			line = "Aborted " + label + " and rolled back to \u201c" + cps[0].Label + "\u201d."
		}
	}
	if err := s.store.LogHistory(context.WithoutCancel(r.Context()), pt.ID, key, storage.HistoryMission, line, 0); err != nil {
		log.Printf("log the Aces abort: %v", err)
	}
	s.deleteBattle(r.Context(), currentSeed(r), operation)
	w.WriteHeader(http.StatusNoContent)
}

var errNoAcesSortie = errors.New("no sortie in progress")

// acesFormRequest checks what the Deploy wizard's form posts need (same origin, a seed whose account is named) and parses the form. It answers the request
// itself and returns false on a problem.
func (s *Server) acesFormRequest(w http.ResponseWriter, r *http.Request) (storage.Playthrough, bool) {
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
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return pt, false
	}
	return pt, true
}
