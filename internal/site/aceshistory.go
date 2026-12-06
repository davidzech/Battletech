package site

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// An Aces force's history: the same ledger as a Classic campaign's (storage/history.go), kept under storage.AcesCampaign, each line written in the transaction
// of the change it describes (storage.AcesEdit.Log). Checkpoints are taken when the force is created and after each sortie is logged, and the History dialog
// offers to roll back to them, as Classic's does.

// acesCreatedLabel and the sortie labels name the force's checkpoints.
const acesCreatedLabel = "Force created"

// acesUnitName names a unit in the history: "Timber Wolf Prime".
func acesUnitName(u catalog.Unit) string { return catalog.DisplayName(u) }

// acesVariantName names the configuration a unit was reconfigured to: its model ("A"), or its whole name when it has none.
func acesVariantName(u catalog.Unit) string {
	if _, model := catalog.Names(u); model != "" {
		return model
	}
	return acesUnitName(u)
}

// acesUnitList names units bought or taken, counting repeats: "Timber Wolf Prime, 2× Savior Repair Vehicle".
func acesUnitList(names []string) string {
	var order []string
	count := map[string]int{}
	for _, n := range names {
		label := n
		if u, ok := catalog.ByName(n); ok {
			label = acesUnitName(u)
		}
		if count[label] == 0 {
			order = append(order, label)
		}
		count[label]++
	}
	parts := make([]string, len(order))
	for i, l := range order {
		if count[l] > 1 {
			parts[i] = fmt.Sprintf("%d× %s", count[l], l)
		} else {
			parts[i] = l
		}
	}
	return strings.Join(parts, ", ")
}

// acesTypeName is a pilot type's name: "BattleMech".
func acesTypeName(code string) string {
	for _, t := range pilot.AcesTypes {
		if t.Code == code {
			return t.Name
		}
	}
	return code
}

// acesPilotHistory describes a pilot card saved: what changed, as one line, and its kind (a change only the rules make, like SP earned or wounds, is a
// correction). "" when nothing a player would care about changed. A portrait change alone is logged as Classic logs it, and hidden the same way.
func acesPilotHistory(before, after pilot.AcesPilot) (kind, text string) {
	name := before.Callsign
	var normal, corrections []string
	if after.Callsign != before.Callsign {
		normal = append(normal, "renamed to "+after.Callsign)
	}
	var spent []string
	for _, c := range []struct {
		what     string
		from, to int
	}{{"Skill", before.SP.Skill, after.SP.Skill}, {"Edge tokens", before.SP.EdgeTokens, after.SP.EdgeTokens}, {"Edge abilities", before.SP.EdgeAbilities, after.SP.EdgeAbilities}} {
		if d := c.to - c.from; d > 0 {
			spent = append(spent, fmt.Sprintf("%s +%s", c.what, format.Commas(d)))
		} else if d < 0 {
			corrections = append(corrections, fmt.Sprintf("%s −%s SP", c.what, format.Commas(-d)))
		}
	}
	if len(spent) > 0 {
		normal = append(normal, "spent SP: "+strings.Join(spent, ", "))
	}
	var learned []string
	for _, a := range after.Abilities {
		if !slices.Contains(before.Abilities, a) {
			if ab, ok := pilot.AcesAbilityByID(a); ok {
				learned = append(learned, ab.Name)
			}
		}
	}
	if len(learned) > 0 {
		normal = append(normal, "learned "+strings.Join(learned, ", "))
	}
	if after.MVPs != before.MVPs {
		corrections = append(corrections, fmt.Sprintf("MVPs %d → %d", before.MVPs, after.MVPs))
	}
	if after.Sorties != before.Sorties {
		corrections = append(corrections, fmt.Sprintf("sorties %d → %d", before.Sorties, after.Sorties))
	}
	if after.TotalSP != before.TotalSP {
		corrections = append(corrections, fmt.Sprintf("SP earned %s → %s", format.Commas(before.TotalSP), format.Commas(after.TotalSP)))
	}
	if after.Wounded != before.Wounded {
		corrections = append(corrections, map[bool]string{true: "wounded", false: "recovered"}[after.Wounded])
	}
	if after.Fallen != before.Fallen {
		corrections = append(corrections, map[bool]string{true: "killed in action", false: "revived"}[after.Fallen])
	}
	switch {
	case len(corrections) > 0:
		return storage.HistoryCorrections, name + ": " + strings.Join(append(normal, corrections...), "; ") + "."
	case len(normal) > 0:
		return storage.HistoryPilot, name + " " + strings.Join(normal, "; ") + "."
	case after.Portrait != before.Portrait:
		return storage.HistoryPilot, name + portraitHistorySuffix
	}
	return "", ""
}

// acesHistoryLabels are the history's kinds as an Aces force's History dialog names them (it has no keywords filter: keywords are written on the log).
var acesHistoryLabels = map[string]string{
	storage.HistoryMission:     "Sortie",
	storage.HistoryPilot:       "Pilot",
	storage.HistoryHangar:      "Units",
	storage.HistoryCampaign:    "Force",
	storage.HistoryCorrections: "Corrections",
}

// acesSortieLabel names a sortie: "Sortie 004: Tunnel Raid".
func acesSortieLabel(number int, name string) string {
	return fmt.Sprintf("Sortie %02d: %s", number, name)
}

// acesSortieHistory describes a logged sortie: its result, earnings, what each pilot earned (the MVP marked), wounds and losses, units truly destroyed.
func acesSortieHistory(e *storage.AcesEdit, label string, so storage.AcesSortie, awards []storage.AcesPilotAward, lost []string) string {
	parts := []string{fmt.Sprintf("%s, %s SP earned", map[bool]string{true: "won", false: "lost"}[so.Win], format.Commas(so.Earnings))}
	var earned, hurt []string
	for _, a := range awards {
		p, _ := e.Pilot(a.PilotID)
		if a.SP > 0 {
			t := fmt.Sprintf("%s +%s SP", p.Callsign, format.Commas(a.SP))
			if a.MVP {
				t += " (MVP)"
			}
			earned = append(earned, t)
		}
		switch {
		case a.Killed:
			hurt = append(hurt, p.Callsign+" killed in action")
		case a.Wounded:
			hurt = append(hurt, p.Callsign+" wounded")
		}
	}
	if len(earned) > 0 {
		parts = append(parts, strings.Join(earned, ", "))
	}
	if len(hurt) > 0 {
		parts = append(parts, strings.Join(hurt, ", "))
	}
	var gone []string
	for _, id := range lost {
		if u, ok := e.Unit(id); ok {
			if cu, ok := catalog.ByName(u.Unit); ok {
				gone = append(gone, acesUnitName(cu))
			}
		}
	}
	if len(gone) > 0 {
		parts = append(parts, "lost "+strings.Join(gone, ", "))
	}
	return "Logged " + label + ": " + strings.Join(parts, "; ") + "."
}

// acesCreatedHistory describes a new force: its campaign and modifiers, its starting units and its pilots.
func acesCreatedHistory(nf storage.NewAcesForce, imported bool) string {
	c, _ := aces.CampaignByID(nf.Campaign)
	pv, _ := aces.DifficultyByID(nf.PVLevel)
	sp, _ := aces.DifficultyByID(nf.SPLevel)
	var pilots []string
	for _, p := range nf.Pilots {
		pilots = append(pilots, fmt.Sprintf("%s (%s)", p.Callsign, acesTypeName(p.Type)))
	}
	verb, warchest := "Created", ""
	if imported {
		verb, warchest = "Imported", fmt.Sprintf("; warchest %s SP", format.Commas(nf.StartingWarchest))
	}
	return fmt.Sprintf("%s %s for %s (Player Force PV %d%%, SP Earned %d%%): %s; pilots %s%s.", verb, nf.Name, c.Name, pv.Percent, sp.Percent,
		acesUnitList(nf.Units), strings.Join(pilots, ", "), warchest)
}

// acesLaunchHistory describes a sortie as it launches: who took which units, flown by whom, the force's PV and its commander.
func acesLaunchHistory(label string, drafts []mekbay.ForceDraft) string {
	var players []string
	pv, commander := 0, ""
	for i, d := range drafts {
		var units []string
		for _, g := range d.Groups {
			for _, u := range g.Units {
				name := u.Unit
				if cu, ok := catalog.ByName(u.Unit); ok {
					name = acesUnitName(cu)
				}
				if u.Pilot != "" {
					name += " (" + u.Pilot + ")"
				}
				if u.Commander {
					commander = u.Pilot
				}
				pv += u.PV
				units = append(units, name)
			}
		}
		line := strings.Join(units, ", ")
		if len(drafts) > 1 {
			line = fmt.Sprintf("Player %d: %s", i+1, line)
		}
		players = append(players, line)
	}
	text := fmt.Sprintf("Launched %s: %s; %s PV", label, strings.Join(players, "; "), format.Commas(pv))
	if commander != "" {
		text += ", commanded by " + commander
	}
	return text + "."
}

// acesViewWithHistory is acesView with the force's history and rollback points.
func (s *Server) acesViewWithHistory(r *http.Request, playthroughID string, f storage.AcesForce, units []storage.AcesUnit, pilots []pilot.AcesPilot) acesForceView {
	v := acesView(f, units, pilots)
	v.History, v.HistoryFilters = s.historyViewsOf(r, playthroughID, storage.AcesCampaign(f.ID), acesHistoryLabels, acesCreatedLabel)
	if v.History == nil {
		v.History = []historyView{}
	}
	return v
}

// acesRollback is POST /api/aces/rollback: the force put back as it was at one of its checkpoints (its creation, or just after a sortie was logged), and the
// history after it forgotten. Refused while a sortie is in progress.
func (s *Server) acesRollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		Checkpoint int `json:"checkpoint"`
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	key := storage.AcesCampaign(req.Force)
	cp, found, err := s.store.Checkpoint(r.Context(), pt.ID, key, req.Checkpoint)
	if err == nil && !found {
		err = sql.ErrNoRows
	}
	if err == nil {
		err = s.store.RestoreCheckpoint(r.Context(), pt.ID, key, req.Checkpoint)
	}
	switch {
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, storage.ErrAcesForceNotFound):
		http.Error(w, "That checkpoint no longer exists.", http.StatusNotFound)
	case errors.Is(err, storage.ErrSortieInProgress):
		http.Error(w, "A sortie is in progress. Abort it first.", http.StatusConflict)
	case err != nil:
		log.Printf("roll back Aces force: %v", err)
		http.Error(w, "Could not roll the force back.", http.StatusInternalServerError)
	default:
		// The lines after the checkpoint are gone with the rollback; this one says it happened.
		if err := s.store.LogHistory(context.WithoutCancel(r.Context()), pt.ID, key, storage.HistoryCorrections, "Rolled back to “"+cp.Label+"”.", 0); err != nil {
			log.Printf("log the Aces rollback: %v", err)
		}
		s.writeAcesForce(w, r, pt, req.Force)
	}
}

// acesAllocationText describes an Aces pilot's SP allocation: "Skill 100, Edge tokens 50".
func acesAllocationText(sp pilot.AcesSP) string {
	var parts []string
	for _, c := range []struct {
		what string
		n    int
	}{{"Skill", sp.Skill}, {"Edge tokens", sp.EdgeTokens}, {"Edge abilities", sp.EdgeAbilities}} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf("%s %s", c.what, format.Commas(c.n)))
		}
	}
	return strings.Join(parts, ", ")
}
