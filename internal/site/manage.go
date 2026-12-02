package site

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/storage"
)

// manage serves /<campaign>/manage/, the page for managing a started campaign's force: hangar link, named pilots and
// deleting the campaign. A campaign that isn't started (or a visitor whose account isn't named) is sent back to the campaign page,
// where it is started.
func (s *Server) manage(w http.ResponseWriter, r *http.Request) {
	c, ok := s.pageCampaign(w, r)
	if !ok {
		return
	}
	back := c.Base
	seed := currentSeed(r)
	if seed == "" {
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	run, _, err := s.store.Run(r.Context(), playthroughID(seed), c.Key)
	if err != nil {
		http.Error(w, "could not load campaign", http.StatusInternalServerError)
		return
	}
	if !run.Started() {
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	p := Page{
		Title:    "Manage force | " + c.Label,
		Crumbs:   []Crumb{{Label: c.Label, URL: back}, {Label: "Manage", URL: back + "manage/"}},
		Campaign: c,
	}
	p.OnManagePage = true
	s.render(w, r, http.StatusOK, "manage", p)
}

// forceJSON describes the units in a started campaign's hangar for the campaign overview and the Manage page (see forceData).
func (s *Server) forceJSON(w http.ResponseWriter, r *http.Request) {
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	c, ok := s.keyCampaign(r, seed, r.FormValue("campaign"))
	if !ok {
		http.Error(w, "unknown campaign", http.StatusNotFound)
		return
	}
	h, err := s.loadHangar(r.Context(), playthroughID(seed), c.Key)
	if err != nil {
		hangarLoadFailed(w, err, "for the overview")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(forceData(h, c))
}

// setPlayers is POST /api/campaign/players: change how many players a started campaign is played with (the Manage page's Overview). The count is only the
// Deploy wizard's default, which can still be changed for each deploy, but it is held to the same rule as at the start: within the campaign's range.
func (s *Server) setPlayers(w http.ResponseWriter, r *http.Request) {
	pt, c, ok := s.pilotRequest(w, r)
	if !ok {
		return
	}
	n, err := parseStartingPlayers(r.PostFormValue("players"), c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.store.SetRunPlayers(r.Context(), pt.ID, c.Key, n); errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Start this campaign first.", http.StatusBadRequest)
		return
	} else if err != nil {
		http.Error(w, "could not save the player count", http.StatusInternalServerError)
		return
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryCampaign, 0, fmt.Sprintf("The default number of players was set to %d.", n))
	w.WriteHeader(http.StatusNoContent)
}

// setForceName is POST /api/campaign/force-name: rename a started campaign's force (the Manage page's Overview).
func (s *Server) setForceName(w http.ResponseWriter, r *http.Request) {
	pt, c, ok := s.pilotRequest(w, r)
	if !ok {
		return
	}
	name, err := content.ParseForceName(r.PostFormValue("name"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.store.SetForceName(r.Context(), pt.ID, c.Key, name); errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Start this campaign first.", http.StatusBadRequest)
		return
	} else if err != nil {
		http.Error(w, "could not save the force name", http.StatusInternalServerError)
		return
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryCampaign, 0, "The force was renamed "+name+".")
	w.WriteHeader(http.StatusNoContent)
}
