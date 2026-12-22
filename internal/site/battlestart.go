package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// battleResponse is what Start battle answers: the one link the whole table opens.
type battleResponse struct {
	URL       string `json:"url"`
	Operation string `json:"operation"`
	// Forces are the players' forces as deployed (baselineForces): the Operation view paints them at once, then applies what MekBay reads back over them.
	Forces []statusForce `json:"forces,omitempty"`
}

// baselineForces are a battle's players' forces as the plan deployed them, each mech as the hangar (or the scenario's provided mechs) had it with its
// crew: how the Operation view starts, before anything has been read back from MekBay (the scenario's allies come with that first read).
func baselineForces(bp *builtPlan) []statusForce {
	out := []statusForce{}
	for i, ids := range bp.units {
		sf := statusForce{Name: fmt.Sprintf("%s - Player %d", bp.run.ForceLabel(), i+1), Alignment: "friendly", Units: []hangarUnitView{}}
		crew := map[string]mekbay.CrewAssignment{}
		for _, a := range bp.crews[i] {
			crew[a.UnitID] = a
		}
		for _, id := range ids {
			v := bp.views[id]
			if a, ok := crew[id]; ok {
				v.Pilot, v.Gunnery, v.Piloting = a.Name, a.Gunnery, a.Piloting
			}
			sf.Units = append(sf.Units, v)
		}
		out = append(out, sf)
	}
	return out
}

// playerDraft is a player's force built from scratch, for a scenario whose mechs are provided and so are not in the hangar: the units they took, with the crews
// they were given.
// Each unit gets a new ID in the battle, recorded in ids (the provided mech's ID → its battle unit's), so its crew is found by unit when it is read back.
func playerDraft(name string, h mekbay.HangarForce, units []string, crews []mekbay.CrewAssignment, views map[string]hangarUnitView, commander string, ids map[string]string) mekbay.ForceDraft {
	byID := map[string]mekbay.HangarUnit{}
	for _, u := range h.Units {
		byID[u.ID] = u
	}
	crew := map[string]mekbay.CrewAssignment{}
	for _, a := range crews {
		crew[a.UnitID] = a
	}
	g := mekbay.GroupDraft{Name: "Deployed"}
	for _, id := range units {
		u := byID[id]
		ud := mekbay.UnitDraft{ID: mekbay.NewID(), Unit: u.Unit, BV: views[id].BV, Pilot: u.Pilot, Gunnery: u.Gunnery, Piloting: u.Piloting, Commander: id == commander}
		if ids != nil {
			ids[id] = ud.ID
		}
		if a, ok := crew[id]; ok {
			ud.Pilot, ud.Gunnery, ud.Piloting, ud.Edge = a.Name, a.Gunnery, a.Piloting, a.Edge
		}
		if ud.Pilot == "" {
			ud.Gunnery, ud.Piloting = mekbay.DefaultGunnery, mekbay.DefaultPiloting
		}
		g.Units = append(g.Units, ud)
	}
	return mekbay.ForceDraft{Name: name, Groups: []mekbay.GroupDraft{g}}
}

// startBattle is POST /api/battle/start: the Deploy wizard's last step. It takes the same fields as POST /api/deploy/plan (and checks them the same way). It
// then builds a force for each player and one for the OpFor in MekBay, saves the operation that pits them against each other (see internal/mekbay/battle.go), records the
// scenario as started and answers with the one link the whole table opens. There is one battle at a time: a campaign with a battle in progress refuses a
// start (it is completed or aborted first), and the start claims the campaign while it builds (Store.ClaimBattle), so two starts at once can't both go ahead.
func (s *Server) startBattle(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// One battle at a time, and a battle in progress is finished (completed or aborted) before it can be started again. This is checked first, so a refused
	// start never reads the hangar.
	if pt, c, _, ok := s.openRunRequest(w, r); !ok || !s.battleLock(w, r, pt, c, "") {
		return
	}
	bp, ok := s.checkPlan(w, r)
	if !ok {
		return
	}
	// A locked mission can't be fought: the page disables its Deploy force button, and this refuses a request made without the page.
	if _, available := s.progress(r, bp.c); !bp.sc.Track && !available[bp.sc.Slug] {
		http.Error(w, "That mission isn't available: it doesn't follow your last completed mission.", http.StatusConflict)
		return
	}
	// Claim the campaign while the battle is built, then look again: a start that finished between the check above and the claim has recorded its battle by
	// now (it records before it releases its claim). While the claim holds, every other change to the campaign is refused too (battleLock sees it).
	ctx := context.WithoutCancel(r.Context()) // building the battle is not abandoned if the browser goes away part-way
	if claimed, err := s.store.ClaimBattle(ctx, bp.pt.ID, bp.c.Key, bp.sc.ID); err != nil {
		http.Error(w, "could not claim the campaign", http.StatusInternalServerError)
		return
	} else if !claimed {
		if !s.battleLock(w, r, bp.pt, bp.c, "") {
			return
		}
		http.Error(w, "Another battle is being started. Try again in a moment.", http.StatusConflict)
		return
	}
	defer func() {
		if err := s.store.ReleaseBattleClaim(ctx, bp.pt.ID, bp.c.Key); err != nil {
			log.Printf("release the battle claim: %v", err)
		}
	}()
	if sc, err := s.battleInProgress(ctx, bp.pt.ID, bp.c, false); err != nil {
		http.Error(w, "could not load the battle", http.StatusInternalServerError)
		return
	} else if sc != nil {
		http.Error(w, battleLockMessage(bp.c, sc), http.StatusConflict)
		return
	}
	// The omnimechs the plan reconfigures are paid for and changed in the hangar first, so the battle is built from them. They stay made if the battle then
	// fails to build: they are paid for and in the History, and Start battle can just be tried again.
	if len(bp.swaps) > 0 {
		if msg, status := s.reconfigureForBattle(ctx, r, bp); msg != "" {
			http.Error(w, msg, status)
			return
		}
	}
	// The players' forces are copied from the hangar as it is now (reconfigured), straight from the database.
	var hangarData []byte
	if !bp.sc.Provides() {
		var err error
		if hangarData, err = s.store.Hangar(ctx, bp.pt.ID, bp.c.Key); err != nil {
			hangarLoadFailed(w, err, "for battle "+bp.sc.ID)
			return
		}
	}
	seed := currentSeed(r)
	account := mekbay.AccountUID(seed, mekbay.SlotHangar)
	opfor := mekbay.BattleOpFor{}
	if bp.sc.Track { // a Hot Spots track's OpFor: the force read from the players' link when it was planned, copied as it is
		var err error
		if opfor.Copy, err = s.trackOpFor(ctx, bp.pt.ID, bp.c, bp.sc.ID); err != nil {
			log.Printf("read the OpFor of %s: %v", bp.sc.ID, err)
			http.Error(w, "could not read the track's OpFor", http.StatusInternalServerError)
			return
		}
		if low := s.opforLowering(ctx, bp, opfor.Copy); low != nil { // the handicap rule: the random OpFor's crews are better by it
			mekbay.SetSkills(opfor.Copy, low.Skills)
		}
	} else {
		draft, err := opForDraft(bp.c, bp.sc)
		if err != nil {
			log.Printf("build the OpFor for %s: %v", bp.sc.ID, err)
			http.Error(w, "could not read the scenario's OpFor", http.StatusInternalServerError)
			return
		}
		opfor.Draft = draft
	}
	allies, err := alliesDraft(bp.c, bp.sc)
	if err != nil {
		log.Printf("build the allies for %s: %v", bp.sc.ID, err)
		http.Error(w, "could not read the scenario's allies", http.StatusInternalServerError)
		return
	}
	req := mekbay.BattleRequest{
		Allies:        allies,
		Account:       account,
		Hangar:        hangarData,
		Provided:      bp.sc.Provides(),
		OpFor:         opfor,
		OperationName: operationName(bp.c, bp.sc),
	}
	battleIDs := map[string]string{} // a provided mech's ID → its unit's in the battle (playerDraft)
	for i := range bp.units {
		num := i + 1
		name := fmt.Sprintf("%s - Player %d", bp.run.ForceLabel(), num)
		p := mekbay.BattlePlayer{Number: num, Name: name, Units: bp.units[i], Crew: bp.crews[i]}
		if bp.commander != nil && bp.commander.player == i {
			p.Commander = bp.commander.unit // the record sheet marks the commander's mech
		}
		if req.Provided {
			p.Draft = playerDraft(name, bp.h, bp.units[i], bp.crews[i], bp.views, p.Commander, battleIDs)
		}
		req.Players = append(req.Players, p)
	}
	got, err := s.mekbay.StartBattle(ctx, req)
	if err != nil {
		log.Printf("start battle %s: %v", bp.sc.ID, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	// The hangar's units it took, so one the players delete from the battle in MekBay is noticed (and counts as destroyed); a scenario's own mechs never go
	// back into the hangar, so they aren't kept.
	var deployed []storage.DeployedUnit
	if !bp.sc.Provides() {
		for _, ids := range bp.units {
			for _, id := range ids {
				deployed = append(deployed, storage.DeployedUnit{ID: id, Name: bp.views[id].Name})
			}
		}
	}
	// The named pilots, by the ID their unit has in the battle (the hangar's for its mechs, which keep their IDs; the new one for a provided mech), so who took
	// part and whose crew took hits are read by unit, whatever a pilot's name becomes in MekBay.
	crew := map[string]string{}
	for i := range bp.units {
		for _, a := range bp.crews[i] {
			id := a.UnitID
			if b, ok := battleIDs[id]; ok {
				id = b
			}
			crew[id] = a.Name
		}
	}
	if err := s.store.SaveMekBayOperation(ctx, bp.pt.ID, bp.c.Key, bp.sc.ID, storage.MekBayOperation{OpForInstance: got.OpForInstance, OperationID: got.OperationID, AlliesInstance: got.AlliesInstance, Deployed: deployed, Crew: crew}); err != nil {
		log.Printf("record operation: %v", err)
		s.deleteBattle(ctx, seed, got.OperationID) // nothing remembers the battle just built, so it is deleted in MekBay rather than left behind
		http.Error(w, "The battle could not be recorded, so it was not started. Try again.", http.StatusInternalServerError)
		return
	}
	s.logHistory(r, bp.pt.ID, bp.c.Key, storage.HistoryMission, 0, battleHistory(bp))
	// The forces as deployed are the battle's first status (read at time 0, so the view still says it is checking MekBay): every visit paints them at once.
	baseline := baselineForces(bp)
	if b, err := json.Marshal(baseline); err == nil {
		if err := s.store.SaveBattleStatus(ctx, bp.pt.ID, bp.c.Key, bp.sc.ID, string(b), 0); err != nil {
			log.Printf("keep the battle's first status: %v", err)
		}
	}
	link, err := s.mekbayLink(r, bp.pt.ID, bp.c.Key, tableLabel, account, url.Values{"operation": {got.OperationID}})
	if err != nil {
		log.Printf("link to the operation: %v", err)
		http.Error(w, "could not make the link", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(battleResponse{URL: link, Operation: got.OperationID, Forces: baseline})
}

// statusForce is one force of a battle's status, with its mechs described as the Hangar rows describe them (condition, ammunition and so on).
type statusForce struct {
	Name      string           `json:"name"`
	Alignment string           `json:"alignment"`        // always "friendly": the page shows the players' forces, not the OpFor's
	Allies    bool             `json:"allies,omitempty"` // the scenario's allies (its automata), not a player's force
	Units     []hangarUnitView `json:"units"`
}

// battleStatusResponse is how a battle in progress stands: the link the table opens and every force with its mechs' live condition.
type battleStatusResponse struct {
	URL       string        `json:"url"`
	Operation string        `json:"operation"`
	Forces    []statusForce `json:"forces"`
	UpdatedAt int64         `json:"updatedAt"` // Unix time the status was read from MekBay
	// Missing are the deployed units the players deleted from the battle in MekBay, by name: they count as destroyed when it is completed. Units added
	// there are ignored (shown, but never written back).
	Missing []string `json:"missing,omitempty"`
	// Crits are the critical hits an Aces sortie's players reported from MekBay's crit-roll dialog (the proxy's APPLY), oldest first.
	Crits []statusCrit `json:"crits,omitempty"`
}

// statusCrit is one reported critical hit, as the Operation view lists it (with a button to withdraw it).
type statusCrit struct {
	Unit  string `json:"unit"`  // roster ID
	Name  string `json:"name"`  // the unit's name
	Kind  string `json:"kind"`  // aces.CritKinds
	Label string `json:"label"` // as MekBay's dialog names it
}

// missingUnits are the deployed units not in the battle any more (present says whether a unit ID still is), by name.
func missingUnits(deployed []storage.DeployedUnit, present func(id string) bool) (ids, names []string) {
	for _, d := range deployed {
		if !present(d.ID) {
			ids, names = append(ids, d.ID), append(names, d.Name)
		}
	}
	return ids, names
}

// battleStatus is GET /api/battle/status: read the scenario's operation and its forces from MekBay and say how the battle stands. Damage, ammunition and crews are
// whatever the players have recorded in MekBay, so the page asks again every few seconds.
func (s *Server) battleStatus(w http.ResponseWriter, r *http.Request) {
	pt, _, c, sc, ok := s.mekbayRequest(w, r)
	if !ok {
		return
	}
	op, had, err := s.store.MekBayOperation(r.Context(), pt.ID, c.Key, sc.ID)
	if err != nil {
		http.Error(w, "could not load the battle", http.StatusInternalServerError)
		return
	}
	if !had {
		http.Error(w, "There is no battle in progress.", http.StatusNotFound)
		return
	}
	got, err := s.mekbay.ReadBattle(r.Context(), op.OperationID)
	if err != nil {
		log.Printf("read battle %s: %v", sc.ID, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	link, err := s.mekbayLink(r, pt.ID, c.Key, tableLabel, mekbay.AccountUID(currentSeed(r), mekbay.SlotHangar), url.Values{"operation": {op.OperationID}})
	if err != nil {
		http.Error(w, "could not make the link", http.StatusInternalServerError)
		return
	}
	out := battleStatusResponse{URL: link, Operation: op.OperationID, Forces: []statusForce{}, UpdatedAt: time.Now().Unix()}
	present := map[string]bool{}
	for _, f := range got.Forces {
		sf := statusForce{Name: f.Force.Name, Alignment: f.Alignment, Allies: op.AlliesInstance != "" && f.InstanceID == op.AlliesInstance, Units: battleViews(f.Force)}
		// A players' force names its pilots as the battle deployed them (op.Crew, by unit), not as MekBay now says: a name edited there changes nothing.
		if op.Crew != nil && !sf.Allies && f.InstanceID != op.OpForInstance {
			for i := range sf.Units {
				sf.Units[i].Pilot = op.Crew[sf.Units[i].ID]
			}
		}
		for _, u := range sf.Units {
			present[u.ID] = !sf.Allies
		}
		out.Forces = append(out.Forces, sf)
	}
	_, out.Missing = missingUnits(op.Deployed, func(id string) bool { return present[id] })
	if b, err := json.Marshal(out.Forces); err == nil { // kept so the next visit paints at once (the link is never stored: it is built from the request)
		if err := s.store.SaveBattleStatus(r.Context(), pt.ID, c.Key, sc.ID, string(b), out.UpdatedAt); err != nil {
			log.Printf("keep the battle status: %v", err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// abortBattle is POST /api/battle/abort: give the battle up. The scenario goes back to not started, with no rewards; once the battle is forgotten here, its operation and forces are deleted in MekBay.
func (s *Server) abortBattle(w http.ResponseWriter, r *http.Request) {
	pt, c, _, ok := s.openRunRequest(w, r) // not runRequest: the battle in progress is the very thing this ends
	if !ok {
		return
	}
	sc, found := s.scenarioFor(r.Context(), pt.ID, c, r.PostFormValue("scenario"))
	if !found || (len(sc.Forces) == 0 && !sc.Track) {
		http.Error(w, "unknown scenario, or it has no OpFor to deploy against", http.StatusNotFound)
		return
	}
	op, had, err := s.store.MekBayOperation(r.Context(), pt.ID, c.Key, sc.ID)
	if err != nil {
		http.Error(w, "could not abort the battle", http.StatusInternalServerError)
		return
	} else if !had {
		http.Error(w, "There is no battle in progress.", http.StatusNotFound)
		return
	}
	// Two ways to give a battle up (the `mode` field): "keep" (the default) closes it and cleans up its operation and forces in MekBay, keeping every change made
	// since the last checkpoint (repairs, sales, purchases, pilots); "rollback" also puts the campaign back to that checkpoint (the end of the previous mission),
	// undoing them. A campaign with no checkpoint (started before they existed) can only keep.
	mode := r.PostFormValue("mode")
	if mode != "" && mode != "keep" && mode != "rollback" {
		http.Error(w, "Choose how to abort: keep your changes or roll back.", http.StatusBadRequest)
		return
	}
	line := "Aborted " + c.MissionName(*sc) + ", keeping every change since the last checkpoint."
	if cps, err := s.store.Checkpoints(r.Context(), pt.ID, c.Key); err != nil && mode == "rollback" {
		http.Error(w, "could not load the campaign's checkpoints", http.StatusInternalServerError) // not a silent "keep": the player asked for a rollback
		return
	} else if len(cps) > 0 && mode == "rollback" {
		label, err := s.rollbackTo(r.Context(), pt.ID, c.Key, cps[0].Seq)
		if errors.Is(err, storage.ErrCheckpointNoHangar) {
			http.Error(w, noHangarRollbackMessage+" Abort keeping your changes instead.", http.StatusConflict) // nothing is aborted yet
			return
		}
		if err != nil {
			log.Printf("roll back on abort: %v", err)
			http.Error(w, "Could not roll the campaign back.", http.StatusInternalServerError)
			return
		}
		// The history goes back with the campaign (the deployment's line too); one line, once the battle is forgotten, says it was aborted and rolled back.
		line = "Aborted " + c.MissionName(*sc) + " and rolled back to \u201c" + label + "\u201d."
	}
	if _, err := s.store.DeleteMekBayOperation(r.Context(), pt.ID, c.Key, sc.ID); err != nil {
		http.Error(w, "could not abort the battle", http.StatusInternalServerError)
		return
	}
	// Only once the abort has gone through: a failed abort leaves the battle, which still locks the campaign, intact in MekBay.
	s.deleteBattle(r.Context(), currentSeed(r), op.OperationID)
	s.logHistory(r, pt.ID, c.Key, storage.HistoryMission, 0, line) // only once the battle is gone, so the history never says it ended while it still locks the campaign
	w.WriteHeader(http.StatusNoContent)
}

// deleteBattle deletes a battle the site is done with in MekBay (its operation and every force in it): one aborted, built but never recorded, completed, or
// part of a deleted campaign. It runs to the end even if the request doesn't; a failure only leaves them behind.
func (s *Server) deleteBattle(ctx context.Context, seed, operationID string) {
	if err := s.mekbay.DeleteBattle(context.WithoutCancel(ctx), mekbay.AccountUID(seed, mekbay.SlotHangar), operationID); err != nil {
		log.Printf("delete the battle in MekBay: %v", err)
	}
}
