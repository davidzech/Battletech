package site

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hangar"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// Repairing and rearming hangar units: the prices and which repairs apply are package hangar (repair.go), the edit to the force package mekbay.

// serviceUnit is POST /api/hangar/service: repair or rearm one unit of the hangar, paid for from the warchest. The server works out the unit's condition and the
// price itself; a repair names the level the page showed, and is refused if the unit has changed since.
func (s *Server) serviceUnit(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.runRequest(w, r)
	if !ok {
		return
	}
	kind := r.PostFormValue("kind")
	if kind != "repair" && kind != "rearm" {
		http.Error(w, "Choose repair or rearm.", http.StatusBadRequest)
		return
	}
	// A Hot Spots command under contract (there, not travelling) has its Support term pay part of repairs and rearming, and Exchange salvage's SP pays repairs
	// in the month it was won (tracks.go).
	var support hotspots.SupportRights
	credit, used := 0, 0
	trackDue := false // a track of the contract can still be fought this month, which a repaired unit misses (hangar.RepairRests)
	if c.HotSpots() {
		st, err := s.store.HotSpots(r.Context(), pt.ID, c.Key)
		if err != nil {
			http.Error(w, "could not read the contracts", http.StatusInternalServerError)
			return
		}
		if ct, ok := activeContract(st); ok && !ct.Travelling() {
			support = hotspots.SupportOf(ct.Terms.Get(hotspots.Support))
			g, guided := guideFor(pt.ID, c, ct, st.Tracks)
			trackDue = !guided || g.Now                                     // a contract that isn't guided can't say, so any track may follow
			if sched, ok := contractSchedule(pt.ID, c, ct, st.Tracks); ok { // a brief's track that carries the last one's damage and ammunition over
				if next, ok := nextScheduled(sched); ok && next.Carry && next.N > 1 {
					http.Error(w, fmt.Sprintf("No repairs or rearming before %s's track %d: the last track's damage and ammunition carry over.", ct.Name, next.N), http.StatusConflict)
					return
				}
			}
		}
		if kind == "repair" {
			if credit, err = s.store.RepairCredit(r.Context(), pt.ID, c.Key, run.Month); err != nil {
				http.Error(w, "could not read the repair credit", http.StatusInternalServerError)
				return
			}
		}
	}
	unitID, level := r.PostFormValue("unit"), r.PostFormValue("level")
	rests := false
	warchest, sp, ok := s.changeHangar(w, r, pt, c, func(force map[string]any, h mekbay.HangarForce) (int, string, error) {
		hu, found := hangarUnit(h, unitID)
		if !found {
			return 0, "", hangarError{http.StatusNotFound, "That unit is no longer in your hangar."}
		}
		cat, known := catalog.ByName(hu.Unit)
		if !known || cat.Type != "Mek" {
			return 0, "", hangarError{http.StatusBadRequest, "Only mechs in the catalog can be serviced here."}
		}
		cond, _ := mekbay.ConditionOf(hu, cat.Tons, cat.Engine)
		cost := 0
		switch kind {
		case "repair":
			if cond == mekbay.CondTruly {
				return 0, "", hangarError{http.StatusConflict, "A truly destroyed unit can't be repaired."}
			}
			options := hangar.RepairOptions(hu, cond, cat.Tons)
			if len(options) == 0 {
				return 0, "", hangarError{http.StatusConflict, "That unit has nothing to repair."}
			}
			offered := false
			for _, o := range options {
				offered = offered || o == level
			}
			if !offered {
				return 0, "", hangarError{http.StatusConflict, "That repair doesn't apply to the unit's damage (it may have changed). Reload and choose again."}
			}
			cost = hangar.RepairCost(level, cat.Tons, cat.TechBase)
		case "rearm":
			if cond == mekbay.CondTruly {
				return 0, "", hangarError{http.StatusConflict, "A truly destroyed unit can only be sold."}
			}
			if hu.AmmoBins == 0 {
				return 0, "", hangarError{http.StatusConflict, "That unit has no spent ammunition."}
			}
			cost = hangar.RearmCost(hu.AmmoBins)
		}
		history := fmt.Sprintf("Rearmed %s (%d ammo bins) for %s SP.", catalog.DisplayName(cat), hu.AmmoBins, format.Commas(cost))
		if kind == "repair" {
			history = fmt.Sprintf("Repaired %s (%s) for %s SP.", catalog.DisplayName(cat), repairLevelText[level], format.Commas(cost))
		}
		if covered := support.Covers(cost); covered > 0 {
			cost -= covered
			history += fmt.Sprintf(" The contract's support paid %s SP of it.", format.Commas(covered))
		}
		if used = min(credit, cost); used > 0 {
			cost -= used
			history += fmt.Sprintf(" Exchange salvage paid %s SP of it.", format.Commas(used))
		}
		crippled := cond == mekbay.CondCrippled || cond == mekbay.CondDestroyed // decides what the structure level restores
		if kind == "repair" && trackDue && hangar.RepairRests(level, cat.Omni == 1) {
			rests = true
			history += " It misses the next track this month."
		}
		if err := mekbay.ServiceUnitState(force, hu.ID, kind, level, cat.Tons, crippled, time.Now()); err != nil {
			return 0, "", refused(err)
		}
		return -cost, history, nil
	})
	if ok {
		if rests {
			if err := s.store.MarkResting(r.Context(), pt.ID, c.Key, run.Month, unitID); err != nil {
				log.Printf("mark the unit resting: %v", err)
			}
		}
		if used > 0 {
			if err := s.store.SpendRepairCredit(r.Context(), pt.ID, c.Key, run.Month, used); err != nil {
				log.Printf("spend the repair credit: %v", err)
			}
		}
		writeCharge(w, -sp, warchest)
	}
}
