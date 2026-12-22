package site

import (
	"encoding/json"
	"net/http"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/storage"
)

// The Deploy popup's endpoints: what every MekBay endpoint needs first, and the hangar as the popup lists it.

// mekbayRequest is what both MekBay endpoints need first: the seed's playthrough, the campaign and scenario named by
// the request, and the playthrough's run of that campaign (which holds its hangar). It writes the error response
// itself and reports ok=false.
func (s *Server) mekbayRequest(w http.ResponseWriter, r *http.Request) (pt storage.Playthrough, run storage.CampaignRun, c *content.Campaign, sc *content.Scenario, ok bool) {
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	c, found := s.keyCampaign(r, seed, r.FormValue("campaign"))
	if !found {
		http.Error(w, "unknown campaign", http.StatusNotFound)
		return
	}
	if pt, run, ok = s.startedRun(w, r, seed, c); !ok {
		return
	}
	sc, found = s.scenarioFor(r.Context(), pt.ID, c, r.FormValue("scenario"))
	if !found || (len(sc.Forces) == 0 && !sc.Track) {
		http.Error(w, "unknown scenario, or it has no OpFor to deploy against", http.StatusNotFound)
		return pt, run, c, nil, false
	}
	return pt, run, c, sc, true
}

// hangarJSON lists the player's hangar for the deploy popup, with the scenario's BV limit.
func (s *Server) hangarJSON(w http.ResponseWriter, r *http.Request) {
	pt, run, c, sc, ok := s.mekbayRequest(w, r)
	if !ok {
		return
	}
	h, err := s.scenarioHangar(r.Context(), pt.ID, c, sc)
	if err != nil {
		hangarLoadFailed(w, err, "for "+sc.ID)
		return
	}
	var resting []string
	if sc.Track && !sc.Provides() {
		if resting, err = s.store.Resting(r.Context(), pt.ID, c.Key, run.Month); err != nil {
			http.Error(w, "could not read which units are resting", http.StatusInternalServerError)
			return
		}
	}
	out := deployData(h, c, sc, run, resting)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}
