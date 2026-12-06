package site

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// The outcome engine's endpoints: previewing and committing a mission's outcome (see internal/content/outcome.go).

// outcomeRequest checks a scenario-outcome request and evaluates it: a same-origin request from a started campaign, for an available scenario with an outcome engine
// that is not completed yet. It returns what the engine makes of the reported inputs.
func (s *Server) outcomeRequest(w http.ResponseWriter, r *http.Request) (pt storage.Playthrough, c *content.Campaign, sc *content.Scenario, res content.OutcomeResult, ok bool) {
	if pt, c, _, ok = s.openRunRequest(w, r); !ok {
		return
	}
	ok = false
	sc, found := c.Scenario(r.PostFormValue("scenario"))
	if !found {
		http.Error(w, "unknown scenario", http.StatusNotFound)
		return
	}
	if !s.battleLock(w, r, pt, c, sc.ID) { // a battle in progress locks every other mission
		return
	}
	if !sc.HasOutcome() {
		http.Error(w, "This mission has no outcome to report.", http.StatusBadRequest)
		return
	}
	completed, err := s.store.Completions(r.Context(), pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not load the campaign log", http.StatusInternalServerError)
		return
	}
	if completed[sc.Slug] {
		http.Error(w, "This mission is already completed.", http.StatusConflict)
		return
	}
	if !c.Available(completed)[sc.Slug] {
		http.Error(w, "That scenario isn't available: it doesn't follow your last completed mission.", http.StatusConflict)
		return
	}
	var in content.OutcomeInputs
	if err := json.Unmarshal([]byte(r.PostFormValue("inputs")), &in); err != nil {
		http.Error(w, "The outcome form could not be read.", http.StatusBadRequest)
		return
	}
	pilots, err := s.store.Pilots(r.Context(), pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not load your pilots", http.StatusInternalServerError)
		return
	}
	names, ranks := map[string]string{}, map[string]string{}
	for _, p := range pilots {
		if !p.Fallen {
			names[p.ID], ranks[p.ID] = p.Name, p.Rank
		}
	}
	res, err = sc.EvaluateOutcome(in, names)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res.ResolvePromotions(ranks, c.Ranks) // "at least": a pilot already at or above a promotion keeps their rank
	return pt, c, sc, res, true
}

// previewOutcome is POST /api/campaign/scenario-outcome: what the reported inputs would do, without changing anything.
func (s *Server) previewOutcome(w http.ResponseWriter, r *http.Request) {
	_, c, _, res, ok := s.outcomeRequest(w, r)
	if !ok {
		return
	}
	res.KeywordNames = c.KeywordNames(res.Keywords)
	res.KeywordTexts = make([]string, len(res.Keywords))
	for i, id := range res.Keywords {
		if k, ok := c.Keyword(id); ok {
			res.KeywordTexts[i] = k.Description
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(res)
}

// commitOutcome completes a scenario that has an outcome engine: the same request as the preview, applied.
func (s *Server) commitOutcome(w http.ResponseWriter, r *http.Request) {
	pt, c, sc, res, ok := s.outcomeRequest(w, r)
	if !ok {
		return
	}
	if res.MVPRefused != "" {
		http.Error(w, res.MVPRefused+" leaves the campaign after this mission, so they cannot be the MVP.", http.StatusBadRequest)
		return
	}
	if res.MVPMissing() {
		http.Error(w, "Choose the mission's MVP: every mission has one when a named pilot took part and stays in the campaign.", http.StatusBadRequest)
		return
	}
	writeBack, battle, missing, ok := s.battleWriteBack(w, r, pt, c, sc)
	if !ok {
		return
	}
	// The battle being completed, if there is one: once the mission is, nothing refers to it any more, so it is deleted in MekBay.
	op, hadBattle, err := s.store.MekBayOperation(r.Context(), pt.ID, c.Key, sc.ID)
	if err != nil {
		log.Printf("load the battle to delete after completing %s: %v", sc.Slug, err)
	}
	// Wounds: a named pilot whose crew took 1 to 5 hits in the battle is wounded (6 kill, which the player reports as killed). Their hits are read by the
	// unit the battle deployed them in (op.Crew), whatever their name became in MekBay; a battle started before crews were kept reads them by name.
	if battle != nil {
		hits := map[string]int{}
		if op.Crew != nil {
			byUnit := mekbay.BattleCrewHitsByUnit(battle)
			for unit, name := range op.Crew {
				k := strings.ToLower(strings.TrimSpace(name))
				hits[k] = max(hits[k], byUnit[unit])
			}
		} else {
			hits = mekbay.BattleCrewHits(battle)
		}
		for i, p := range res.Pilots {
			if h := hits[strings.ToLower(strings.TrimSpace(p.Name))]; h > 0 && h < 6 && !p.KIA {
				res.Pilots[i].Wounded = true
			}
		}
	}
	label := "Completed " + c.MissionName(*sc)
	switch err := s.store.CompleteWithOutcome(r.Context(), pt.ID, c.Key, sc.Slug, res, writeBack); {
	case errors.Is(err, storage.ErrAlreadyCompleted):
		http.Error(w, "This mission is already completed.", http.StatusConflict)
	case errors.Is(err, storage.ErrOutcomePilot):
		http.Error(w, "One of the pilots is no longer a living named pilot. Reload and report again.", http.StatusConflict)
	case errors.Is(err, storage.ErrOutcomeFunds):
		http.Error(w, "That outcome would take the warchest below zero.", http.StatusConflict)
	case err != nil:
		log.Printf("complete %s: %v", sc.Slug, err)
		http.Error(w, "could not save the outcome", http.StatusInternalServerError)
	default:
		line := outcomeHistory(c, sc, res)
		if len(missing) > 0 {
			line += " Removed from the battle in MekBay, so destroyed: " + strings.Join(missing, ", ") + "."
		}
		s.logHistory(r, pt.ID, c.Key, storage.HistoryMission, res.Warchest, line) // before the checkpoint, so rolling back to it keeps the line
		s.recordCheckpoint(r.Context(), pt.ID, c.Key, label)
		if hadBattle {
			s.cleanUpInBackground(currentSeed(r), []string{op.OperationID})
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// battleWriteBack, for a mission with a battle in progress, reads the battle's units from MekBay (returned too, for the pilots' wounds) and, when it was fought
// with the player's own force (not a provided one), returns the edit that writes them back into the hangar (see internal/mekbay/commit.go), which completing
// the mission makes in the same transaction: a failure leaves both as they were, and the mission open to try again. It returns a nil edit when there is no
// battle to write back, or no hangar to write it into (a campaign whose hangar couldn't be imported from MekBay: the mission still completes, and that is
// logged). It answers the request itself and returns false when it fails.
//
// A deployed unit the players deleted from the battle in MekBay counts as destroyed: it is marked so in the hangar, and its name is returned (missing) for the
// History. Units they added are ignored (never written back).
func (s *Server) battleWriteBack(w http.ResponseWriter, r *http.Request, pt storage.Playthrough, c *content.Campaign, sc *content.Scenario) (storage.HangarEdit, map[string]map[string]any, []string, bool) {
	op, had, err := s.store.MekBayOperation(r.Context(), pt.ID, c.Key, sc.ID)
	if err != nil {
		http.Error(w, "could not load the battle", http.StatusInternalServerError)
		return nil, nil, nil, false
	}
	if !had {
		return nil, nil, nil, true
	}
	battle, err := s.mekbay.ReadBattleUnits(r.Context(), mekbay.AccountUID(currentSeed(r), mekbay.SlotHangar), op.OperationID, skipAllies(op.AlliesInstance))
	if err != nil {
		http.Error(w, "Could not read the battle's damage from MekBay to write it back into your hangar: "+err.Error(), http.StatusBadGateway)
		return nil, nil, nil, false
	}
	if sc.Provides() {
		return nil, battle, nil, true
	}
	if _, err := s.store.Hangar(r.Context(), pt.ID, c.Key); errors.Is(err, storage.ErrNoHangar) {
		log.Printf("complete %s: the campaign has no hangar, so the battle's damage is not written back", sc.ID)
		return nil, battle, nil, true
	} else if err != nil {
		http.Error(w, "could not load your hangar", http.StatusInternalServerError)
		return nil, nil, nil, false
	}
	missingIDs, missing := missingUnits(op.Deployed, func(id string) bool { _, ok := battle[id]; return ok })
	return func(hangar map[string]any) (int, error) {
		if err := mekbay.UpgradeHangar(hangar); err != nil {
			return 0, err
		}
		if rep := mekbay.CommitState(hangar, battle); len(rep.Skipped) > 0 {
			log.Printf("battle write-back: %d units written, no match in the hangar for %v", rep.Matched, rep.Skipped)
		}
		mekbay.MarkDestroyed(hangar, missingIDs)
		return 0, nil
	}, battle, missing, true
}
