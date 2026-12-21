package site

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/forcegen"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
)

// The handicap rule's effect on a random OpFor (Hot Spots: Draconis Reach p. 35 and the opposing forces' step 6): the OpFor gets no extra points, but its
// crews' skills are lowered for every 20 of the fielded named pilots' average handicap (forcegen.Lower). It is worked out when the pilots are known, in the
// Deploy wizard's review (the preview) and again by Start battle, which applies it to the copy of the OpFor it makes; the stored OpFor is as it was rolled.

// opforLowering is the skills a plan lowers: the average handicap of the named pilots it fields and the new skills of the OpFor's crews it changes, by unit ID.
type opforLowering struct {
	Handicap int
	Skills   map[string][2]int
}

// opforLowering works it out for a plan against the track's OpFor, or nil when the rule doesn't apply: not a track, no handicap rule, an OpFor that was
// pasted, or a handicap too low to change a crew.
func (s *Server) opforLowering(ctx context.Context, bp *builtPlan, force map[string]any) *opforLowering {
	if !bp.sc.Track || !bp.run.Handicap {
		return nil
	}
	t, ok, err := s.store.TrackByID(ctx, bp.pt.ID, bp.c.Key, bp.sc.ID)
	if err != nil || !ok || !t.OpForRandom {
		return nil
	}
	pilots, err := s.store.Pilots(ctx, bp.pt.ID, bp.c.Key)
	if err != nil {
		return nil
	}
	byName := map[string]pilot.NamedPilot{}
	for _, p := range pilots {
		byName[p.Name] = p
	}
	var hs []int
	for _, d := range deployedPilots(bp.h, pilots, bp.units, bp.crews) {
		hs = append(hs, byName[d.name].Handicap())
	}
	h := pilot.AverageHandicap(hs)
	var crews []forcegen.Crew
	for _, r := range mekbay.CrewRows(force) {
		crews = append(crews, forcegen.Crew{ID: r.ID, Unit: r.Unit, Gunnery: r.Gunnery, Piloting: r.Piloting, Commander: r.Commander})
	}
	skills := forcegen.Lower(crews, h)
	if len(skills) == 0 {
		return nil
	}
	return &opforLowering{Handicap: h, Skills: skills}
}

// previewOpFor is POST /api/battle/opfor: what the plan in the request (the same form as Start battle's) does to the track's OpFor, for the Deploy wizard's
// review: the OpFor as it will be fought, with the handicap behind it. It answers {} when nothing is lowered. Nothing is changed.
func (s *Server) previewOpFor(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	bp, ok := s.checkPlan(w, r)
	if !ok {
		return
	}
	type view struct {
		Handicap int                    `json:"handicap,omitempty"`
		Units    []content.ForceUnitRow `json:"units,omitempty"`
	}
	var v view
	if bp.sc.Track {
		force, err := s.trackOpFor(r.Context(), bp.pt.ID, bp.c, bp.sc.ID)
		if err == nil {
			if low := s.opforLowering(r.Context(), bp, force); low != nil {
				mekbay.SetSkills(force, low.Skills)
				v.Handicap = low.Handicap
				for _, c := range mekbay.CrewRows(force) {
					row := content.NewForceUnitRow(c.Unit)
					row.SetSkills(c.Gunnery, c.Piloting)
					row.Commander = c.Commander
					v.Units = append(v.Units, row)
				}
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
