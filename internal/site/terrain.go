package site

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/storage"
)

// A track's terrain is rolled in Prepare track's Terrain step (after the Complications), by the rules in hotspots/terrain.go: the contract gives the plan
// (terrainPlanFor), the players roll the dice, and the server follows the rolls (POST /api/hotspots/track/terrain) saying what each gave and which roll
// comes next, so the rules live only here. The settled terrain is stored with the track and shown on its page.

// terrainPlanFor is what a contract gives a track's terrain roll: a hot spot's named terrain (and its own Mapsheet Table where its brief prints one), else the
// primary terrain of a random contract's system, whose use the Contract Terrain Table decides.
// kind is the track type asked for; a guided contract's next track has its own.
func terrainPlanFor(playthroughID string, c *content.Campaign, ct storage.Contract, all []storage.Track, kind string) hotspots.TerrainPlan {
	if g, guided := guideFor(playthroughID, c, ct, all); guided && g.Next != nil {
		kind = g.Next.Type
	}
	if h, _, ok := c.HotSpotContractByID(ct.Offer); ok {
		p := hotspots.TerrainPlan{Label: h.Terrain, Kind: kind}
		p.Terrain, p.Note = hotspots.ContractTerrain(h.Terrain)
		p.Custom, _ = h.TerrainRows()
		p.CustomDice, p.Unique = h.MapsheetDice, h.MapsheetUnique
		// The brief's own word on the next track's sheets: a terrain of its own (its generic table, not the hot spot's), sheets it must use, how many.
		if sched, ok := contractSchedule(playthroughID, c, ct, all); ok {
			if next, ok := nextScheduled(sched); ok {
				m := next.Maps
				if m.Terrain != "" {
					p.Label = m.Terrain
					p.Terrain, p.Note = hotspots.ContractTerrain(m.Terrain)
					p.Custom, p.CustomDice = nil, ""
				}
				p.Fixed, p.FixedOnly, p.Count = m.Sheets, m.SheetsOnly, m.SheetCount
			}
		}
		return p
	}
	label, terrain, note := hotspots.TerrainOf(ct.Destination)
	return hotspots.TerrainPlan{Label: label, Terrain: terrain, Note: note, Kind: kind, RollContract: true}
}

// parseRolls reads a form's repeated roll values; false when one isn't a number.
func parseRolls(values []string) ([]int, bool) {
	out := make([]int, 0, len(values))
	for _, v := range values {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// planTerrain follows a plan's rolls for the track being prepared: the terrain stored with it ("" when no roll was made), or a message when the rolls are
// wrong or unfinished.
func planTerrain(plan hotspots.TerrainPlan, scale int, values []string) (string, string) {
	rolls, ok := parseRolls(values)
	if !ok {
		return "", "A terrain roll is a number."
	}
	t, err := hotspots.RollTerrain(plan, scale, rolls)
	switch {
	case err != nil:
		return "", "The terrain rolls don't fit: " + err.Error() + "."
	case t.Next != nil && len(rolls) == 0: // not rolled at all (a caller that doesn't roll terrain)
		return "", ""
	case t.Next != nil:
		return "", "Roll the track's terrain: the " + t.Next.What + " is still to roll."
	}
	b, _ := json.Marshal(t)
	return string(b), ""
}

// readTerrain reads a track's stored terrain; nil when it has none.
func readTerrain(stored string) *hotspots.TrackTerrain {
	if stored == "" {
		return nil
	}
	var t hotspots.TrackTerrain
	if json.Unmarshal([]byte(stored), &t) != nil {
		return nil
	}
	return &t
}

// terrainText is the terrain as a History line has it: "Wooded: Woodland (Mercenaries), Rolling Hills #2 (CI)".
func terrainText(t *hotspots.TrackTerrain) string {
	return t.Terrain + ": " + strings.Join(t.Sheets, ", ")
}

// trackTerrain is POST /api/hotspots/track/terrain: the terrain rolls made so far (`roll`, in order) for a track of a Scale, followed by the rules: what each
// gave, and the roll still to make. Nothing is stored.
func (s *Server) trackTerrain(w http.ResponseWriter, r *http.Request) {
	pt, c, _, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	st, err := s.store.HotSpots(r.Context(), pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return
	}
	ct, ok := activeContract(st)
	if !ok {
		http.Error(w, "Sign a contract first: tracks are fought under contract.", http.StatusConflict)
		return
	}
	scale, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("scale")))
	if err != nil || scale < 1 || scale > ct.Scale {
		http.Error(w, "Choose the track's Scale.", http.StatusBadRequest)
		return
	}
	rolls, ok := parseRolls(r.PostForm["roll"])
	if !ok {
		http.Error(w, "A terrain roll is a number.", http.StatusBadRequest)
		return
	}
	t, err := hotspots.RollTerrain(terrainPlanFor(pt.ID, c, ct, st.Tracks, strings.TrimSpace(r.PostFormValue("kind"))), scale, rolls)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(t)
}
