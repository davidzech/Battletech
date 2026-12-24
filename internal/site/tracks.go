package site

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/forcegen"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/owned"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// A Hot Spots command's tracks (Hot Spots: Draconis Reach, pp. 30-32). The players prepare a track on the contract card (its name and type from the book or the
// month's rolled track, the command's role, the track Scale and the OpFor's MekBay link, read and copied once), and the planned track then stands in for a
// scenario: its page (track-<seq>-<num> under the force) deploys it with the Deploy wizard, Start battle copies the OpFor into the operation, the battle lock and
// Abort work as a scenario's. Completing it pays the combat pay by the outcome, the named pilots' share and the MVP, writes the battle's damage back, pays the
// contract's salvage and support, buys salvage and loses units to the other side's.

// trackScenario is a planned track as the scenario the Deploy wizard and Start battle work on: its limits by the track Scale (3,000 BV a Scale plus the
// Battlefield Support Points' 32 a Scale at 20 BV each; 3 units a Scale), a commander chosen.
func trackScenario(c *content.Campaign, t storage.Track) *content.Scenario {
	id := storage.TrackID(t.Seq, t.Num)
	title := t.Name
	if title == "" {
		title = t.Kind
	}
	return &content.Scenario{Slug: id, ID: id, Number: strconv.Itoa(t.Num), Title: title, BVLimit: c.TrackBV(t.Scale), UnitLimit: hotspots.TrackUnits(t.Scale),
		ChoosesCommander: true, MVPSP: c.MVPSP, Track: true}
}

// scenarioFor is the scenario an endpoint names: one of the campaign's, or for a Hot Spots command a planned track (not completed: a completed track has no
// battle left to deploy, start or abort).
func (s *Server) scenarioFor(ctx context.Context, playthroughID string, c *content.Campaign, id string) (*content.Scenario, bool) {
	if sc, ok := c.Scenario(id); ok {
		return sc, true
	}
	if !c.HotSpots() {
		return nil, false
	}
	if _, _, ok := storage.ParseTrackID(id); !ok {
		return nil, false
	}
	t, ok, err := s.store.TrackByID(ctx, playthroughID, c.Key, id)
	if err != nil {
		log.Printf("load track %s: %v", id, err)
		return nil, false
	}
	if !ok || t.Status != storage.TrackPlanned {
		return nil, false
	}
	sc := trackScenario(c, t)
	st, err := s.store.HotSpots(ctx, playthroughID, c.Key)
	if err != nil {
		log.Printf("load the contracts for %s: %v", id, err)
		return nil, false
	}
	if ct, ok := contractOf(st, t.Seq); ok {
		briefScenario(sc, playthroughID, c, ct, st.Tracks, t.Scale)
		hireScenario(sc, c, ct, t, st.Tracks)
	}
	return sc, true
}

// trackOpFor is a planned track's OpFor, as read from the players' link, for Start battle to copy.
func (s *Server) trackOpFor(ctx context.Context, playthroughID string, c *content.Campaign, id string) (map[string]any, error) {
	t, ok, err := s.store.TrackByID(ctx, playthroughID, c.Key, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, storage.ErrNoTrack
	}
	var force map[string]any
	if err := json.Unmarshal([]byte(t.OpFor), &force); err != nil {
		return nil, err
	}
	return force, nil
}

// contractOf is the command's contract by its number.
func contractOf(st storage.HotSpotsState, seq int) (storage.Contract, bool) {
	for _, ct := range st.Contracts {
		if ct.Seq == seq {
			return ct, true
		}
	}
	return storage.Contract{}, false
}

// activeContract is the contract in force, if there is one.
func activeContract(st storage.HotSpotsState) (storage.Contract, bool) {
	if len(st.Contracts) > 0 && st.Contracts[0].Active() {
		return st.Contracts[0], true
	}
	return storage.Contract{}, false
}

// isCadre says a contract is Cadre Duty: its tracks are training, paid a quarter, and the battles' damage doesn't stay (random contracts' rule).
// A hot spot's (Tigress's Trainers) is not: its brief is the rules of its battles, which are fought in earnest.
func isCadre(ct storage.Contract) bool {
	return strings.EqualFold(ct.Kind, "Cadre Duty") && (ct.Offer == "" || strings.HasPrefix(ct.Offer, "random:"))
}

// trackLabel is a track as History lines name it: "Track 2: Ambush".
func trackLabel(c *content.Campaign, t storage.Track) string {
	return c.MissionName(*trackScenario(c, t))
}

// planTrack prepares a track of the contract in force: its name, type and role, its Scale, and the OpFor read from the MekBay link the players give (copied
// now: what they change in MekBay afterwards doesn't reach the track). It answers the track page's URL.
func (s *Server) planTrack(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	st, err := s.store.HotSpots(ctx, pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return
	}
	ct, ok := activeContract(st)
	if !ok {
		http.Error(w, "Sign a contract first: tracks are fought under contract.", http.StatusConflict)
		return
	}
	if ct.Travelling() {
		http.Error(w, "The command is still on its way to the contract.", http.StatusConflict)
		return
	}
	name := clip(strings.TrimSpace(r.PostFormValue("name")), 60)
	kind := clip(strings.TrimSpace(r.PostFormValue("kind")), 40)
	role := clip(strings.TrimSpace(r.PostFormValue("role")), 20)
	// The Scale: as asked, else the Contract Scale.
	scale := ct.Scale
	if v := strings.TrimSpace(r.PostFormValue("scale")); v != "" {
		if scale, err = strconv.Atoi(v); err != nil || scale < 1 || scale > ct.Scale {
			http.Error(w, fmt.Sprintf("The track Scale is 1 to the Contract Scale, %d.", ct.Scale), http.StatusBadRequest)
			return
		}
	}
	// A guided contract (a hot spot's brief, or a random contract's rolled tracks) says which track comes next: its type, the command's role and any fixed
	// Scale are the guide's, not the form's, and it is fought only once its month has come.
	if g, guided := guideFor(pt.ID, c, ct, st.Tracks); guided {
		switch {
		case g.Next == nil:
			http.Error(w, ct.Name+"'s tracks are over: complete the contract.", http.StatusConflict)
			return
		case !g.Now:
			http.Error(w, fmt.Sprintf("%s's next track, %s, is in month %d of the contract.", ct.Name, g.Next.Type, g.Next.Month), http.StatusConflict)
			return
		}
		kind = g.Next.Type
		if g.Next.Role != "" {
			role = g.Next.Role
		}
		if g.Next.Scale > 0 {
			scale = g.Next.Scale
		}
	}
	if kind == "" {
		http.Error(w, "Name the track's type.", http.StatusBadRequest)
		return
	}
	link, err := mekbay.ParseHangarLink(r.PostFormValue("opfor"))
	if err != nil {
		http.Error(w, strings.Replace(err.Error(), "hangar link", "force link", 1), http.StatusBadRequest)
		return
	}
	data, h, err := s.readLinkData(ctx, link)
	switch {
	case errors.Is(err, mekbay.ErrNoForce):
		http.Error(w, "MekBay has no force at that link.", http.StatusBadRequest)
		return
	case err != nil && link.Units != "": // a shared link's own units: nothing was read from MekBay
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case err != nil:
		log.Printf("read a track's OpFor: %v", err)
		http.Error(w, "Could not read the OpFor from MekBay: "+err.Error(), http.StatusBadGateway)
		return
	case len(h.Units) == 0:
		http.Error(w, "That force has no units.", http.StatusBadRequest)
		return
	}
	bv := 0
	for _, v := range hangarViews(h) {
		bv += v.BV
	}
	hires, okHires := pickHires(c, ct, r.PostForm["hire"])
	if !okHires {
		http.Error(w, "The contract offers no such temporary hire.", http.StatusBadRequest)
		return
	}
	if len(hires) > hotspots.MaxTrackPilots {
		http.Error(w, fmt.Sprintf("A track takes at most %d named pilots, temporary hires among them.", hotspots.MaxTrackPilots), http.StatusBadRequest)
		return
	}
	hireIDs, hireBVs, hireNames := []string{}, 0, []string{}
	for _, x := range hires {
		hireIDs, hireBVs, hireNames = append(hireIDs, x.ID), hireBVs+hireBV(x), append(hireNames, x.Name)
	}
	if hireBVs >= c.TrackBV(scale) {
		http.Error(w, "The temporary hires alone fill the track's BV.", http.StatusBadRequest)
		return
	}
	complications, msg := planComplications(pt.ID, c, ct, st.Tracks, kind, r.PostForm["roll_you"])
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	terrain, msg := planTerrain(terrainPlanFor(pt.ID, c, ct, st.Tracks, kind), scale, r.PostForm["terrain_roll"])
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	t, err := s.store.PlanTrack(ctx, pt.ID, c.Key, storage.Track{Seq: ct.Seq, Month: run.Month, Name: name, Kind: kind, Role: role, Scale: scale,
		OpFor: string(data), OpForName: h.Name, OpForBV: bv, OpForRandom: r.PostFormValue("random") == "1", Hires: hireIDs, Complications: complications, Terrain: terrain})
	switch {
	case errors.Is(err, storage.ErrTrackPlanned):
		http.Error(w, "Another track is prepared: fight or cancel it first.", http.StatusConflict)
		return
	case err != nil:
		log.Printf("plan a track: %v", err)
		http.Error(w, "could not save the track", http.StatusInternalServerError)
		return
	}
	line := fmt.Sprintf("Prepared %s (%s", trackLabel(c, t), kind)
	if role != "" {
		line += ", " + role
	}
	line += fmt.Sprintf(", Scale %d) of %s against %s, %s BV", scale, ct.Name, h.Name, format.Commas(bv))
	if len(hireNames) > 0 {
		line += ", with " + strings.Join(hireNames, ", ") + " hired for it"
	}
	line += "."
	if tc := readComplications(complications); tc != nil {
		line += " Complications: " + tc.Text() + "."
	}
	if tt := readTerrain(terrain); tt != nil {
		line += " Terrain: " + terrainText(tt) + "."
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, 0, line)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"url": c.Base + storage.TrackID(t.Seq, t.Num) + "/"})
}

// clip cuts a text to at most n runes.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// cancelTrack drops a prepared track whose battle hasn't started.
func (s *Server) cancelTrack(w http.ResponseWriter, r *http.Request) {
	pt, c, _, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	id := r.PostFormValue("track")
	t, found, err := s.store.TrackByID(r.Context(), pt.ID, c.Key, id)
	if err != nil {
		http.Error(w, "could not load the track", http.StatusInternalServerError)
		return
	}
	if !found {
		http.Error(w, "There is no such track.", http.StatusNotFound)
		return
	}
	switch err := s.store.CancelTrack(r.Context(), pt.ID, c.Key, id); {
	case errors.Is(err, storage.ErrNoTrack):
		http.Error(w, "Only a prepared track whose battle hasn't started can be cancelled.", http.StatusConflict)
	case err != nil:
		log.Printf("cancel track %s: %v", id, err)
		http.Error(w, "could not cancel the track", http.StatusInternalServerError)
	default:
		s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, 0, "Cancelled "+trackLabel(c, t)+".")
		w.WriteHeader(http.StatusNoContent)
	}
}

// trackPassed is the result of a track passed over (passTrack), beside the outcomes of one fought (hotspots.TrackResults).
const trackPassed = "passed"

// passTrack is POST /api/hotspots/track/pass: the contract's next track, one its brief lets the attacker leave alone, is passed over, and the track after it
// comes. It keeps its number, with no winner and no pay.
func (s *Server) passTrack(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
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
		http.Error(w, "The command has no contract in force.", http.StatusConflict)
		return
	}
	g, _ := guideFor(pt.ID, c, ct, st.Tracks)
	if !g.Now || !g.Next.Skip {
		http.Error(w, "There is no track to pass over now.", http.StatusConflict)
		return
	}
	b, _ := json.Marshal(trackResult{Result: trackPassed})
	t, err := s.store.PassTrack(r.Context(), pt.ID, c.Key, storage.Track{Seq: ct.Seq, Month: run.Month, Kind: g.Next.Type, Role: g.Next.Role, Scale: ct.Scale, Result: string(b)})
	switch {
	case errors.Is(err, storage.ErrTrackPlanned):
		http.Error(w, "Another track is prepared: fight or cancel it first.", http.StatusConflict)
		return
	case err != nil:
		log.Printf("pass a track over: %v", err)
		http.Error(w, "could not save the track", http.StatusInternalServerError)
		return
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, 0, fmt.Sprintf("Passed over track %d of %s, %s.", t.Num, ct.Name, t.Kind))
	s.recordCheckpoint(r.Context(), pt.ID, c.Key, "Passed over "+trackLabel(c, t))
	w.WriteHeader(http.StatusNoContent)
}

// wasPassed reports whether a track was passed over rather than fought.
func wasPassed(t storage.Track) bool {
	var res trackResult
	return t.Status == storage.TrackCompleted && json.Unmarshal([]byte(t.Result), &res) == nil && res.Result == trackPassed
}

// trackUnit is a unit of a track's battle as Complete track shows it.
type trackUnit struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Model     string `json:"model"`
	Icon      string `json:"icon"`
	BV        int    `json:"bv"`
	Condition string `json:"condition"`
	Note      string `json:"note"`
	Missing   bool   `json:"missing,omitempty"` // deleted from the battle in MekBay: destroyed
	Value     int    `json:"value"`             // its salvage value, half its BV
	// Salvage: destroyed or crippled, not truly destroyed: the winner's salvage (the OpFor's for the command, the command's for the OpFor).
	Salvage bool `json:"salvage"`
	Truly   bool `json:"truly"`
}

// trackPilotView is a named pilot who took part in a track's battle, with what MekBay says of their crew.
type trackPilotView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Portrait string `json:"portrait"`
	Unit     string `json:"unit"` // the mech they fought in
	Hits     int    `json:"hits"`
	Wounded  bool   `json:"wounded"`
	KIA      bool   `json:"kia"`
}

// trackReport is what Complete track needs: the track, the combat pay by outcome, who took part, both sides' units, and the contract's salvage and support.
type trackReport struct {
	// Hires are the track's temporary hires as they came out of it (hires.go).
	Hires     []trackHireView        `json:"hires,omitempty"`
	Track     string                 `json:"track"`
	Label     string                 `json:"label"`
	Kind      string                 `json:"kind"`
	Role      string                 `json:"role"`
	Scale     int                    `json:"scale"`
	Cadre     bool                   `json:"cadre"`
	Pay       map[string]int         `json:"pay"`       // combat pay by outcome
	PilotPool int                    `json:"pilotPool"` // the most of it the pilots share, 200 a Scale
	PilotMax  int                    `json:"pilotMax"`  // and the most each, 100
	MVPSP     int                    `json:"mvpSp"`
	Pilots    []trackPilotView       `json:"pilots"`
	Ours      []trackUnit            `json:"ours"`
	OpFor     []trackUnit            `json:"opfor"`
	OpForName string                 `json:"opforName"`
	Salvage   hotspots.SalvageRights `json:"salvage"`
	CanBuy    bool                   `json:"canBuy"`
	Support   hotspots.SupportRights `json:"support"`
	Warchest  int                    `json:"warchest"`
	Debt      int                    `json:"debt"`
	// A hot spot's brief (briefs.go): the counts this track records, and for the Game Worlds' duels the rate its VP are paid at (its pay instead of the
	// outcome's).
	Counters []counterView `json:"counters,omitempty"`
	DuelRate float64       `json:"duelRate,omitempty"`
}

// trackBattle is a planned track's battle as read from MekBay, for its report and its completion.
type trackBattle struct {
	t       storage.Track
	ct      storage.Contract
	op      storage.MekBayOperation
	battle  map[string]map[string]any // the players' units, for the write-back
	opfor   map[string]map[string]any // the OpFor's, for salvage bought
	missing []string                  // the players' units deleted from the battle
	rep     trackReport
	pilots  map[string]pilot.NamedPilot // the living pilots who took part, by ID
}

// readTrackBattle reads a track's battle: the players' units and the OpFor's from MekBay, the crews' hits, the contract's terms. It answers the request
// itself and returns false on a problem.
func (s *Server) readTrackBattle(w http.ResponseWriter, r *http.Request, pt storage.Playthrough, c *content.Campaign, run storage.CampaignRun, id string) (*trackBattle, bool) {
	ctx := r.Context()
	t, found, err := s.store.TrackByID(ctx, pt.ID, c.Key, id)
	if err != nil {
		http.Error(w, "could not load the track", http.StatusInternalServerError)
		return nil, false
	}
	if !found || t.Status != storage.TrackPlanned {
		http.Error(w, "There is no such track to complete.", http.StatusNotFound)
		return nil, false
	}
	st, err := s.store.HotSpots(ctx, pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return nil, false
	}
	ct, _ := contractOf(st, t.Seq)
	op, had, err := s.store.MekBayOperation(ctx, pt.ID, c.Key, id)
	if err != nil {
		http.Error(w, "could not load the battle", http.StatusInternalServerError)
		return nil, false
	}
	if !had {
		http.Error(w, "The track's battle hasn't started.", http.StatusConflict)
		return nil, false
	}
	seed := currentSeed(r)
	battle, err := s.mekbay.ReadBattleUnits(ctx, mekbay.AccountUID(seed, mekbay.SlotHangar), op.OperationID, skipAllies(op.AlliesInstance))
	if err != nil {
		http.Error(w, "Could not read the battle from MekBay: "+err.Error(), http.StatusBadGateway)
		return nil, false
	}
	status, err := s.mekbay.ReadBattle(ctx, op.OperationID)
	if err != nil {
		http.Error(w, "Could not read the battle from MekBay: "+err.Error(), http.StatusBadGateway)
		return nil, false
	}
	rawOpFor, err := s.mekbay.ReadForce(ctx, op.OpForInstance)
	if err != nil {
		http.Error(w, "Could not read the OpFor from MekBay: "+err.Error(), http.StatusBadGateway)
		return nil, false
	}
	var opforForce map[string]any
	opforHF, err := mekbay.ParseForce(rawOpFor)
	if err == nil {
		err = json.Unmarshal(rawOpFor, &opforForce)
	}
	if err != nil {
		http.Error(w, "could not read the OpFor", http.StatusBadGateway)
		return nil, false
	}
	tb := &trackBattle{t: t, ct: ct, op: op, battle: battle, opfor: mekbay.ForceUnits(opforForce, op.OpForInstance), pilots: map[string]pilot.NamedPilot{}}
	salvage, support := hotspots.SalvageOf(ct.Terms.Get(hotspots.Salvage)), hotspots.SupportOf(ct.Terms.Get(hotspots.Support))
	rep := trackReport{Track: id, Label: trackLabel(c, t), Kind: t.Kind, Role: t.Role, Scale: t.Scale, Cadre: isCadre(ct), Pay: map[string]int{},
		PilotPool: hotspots.PilotPayPerScale * t.Scale, PilotMax: hotspots.PilotPayMax, MVPSP: c.MVPSP, Pilots: []trackPilotView{}, Ours: []trackUnit{},
		OpFor: []trackUnit{}, OpForName: t.OpForName, Salvage: salvage, CanBuy: salvage.CanBuy(), Support: support, Warchest: run.Warchest, Debt: run.Debt}
	mult := 1.0
	if h, side, ok := contractBrief(c, ct); ok && h.Brief.Special == content.SpecialPiracy && side == "A" {
		mult = 0 // the pirates have no employer: they are paid by what they take, as the contract ends
	}
	if _, hc, ok := c.HotSpotContractByID(ct.Offer); ok && hc.CombatPay > 0 { // Sun Prairie's Raid pays double
		mult = hc.CombatPay
	}
	for _, res := range hotspots.TrackResults {
		rep.Pay[res] = int(float64(hotspots.CombatPay(res, t.Scale, rep.Cadre)) * mult)
	}
	if h, _, ok := contractBrief(c, ct); ok {
		_, done := contractTracks(ct, st.Tracks)
		for _, cn := range h.Brief.CountersFor(len(done) + 1) {
			rep.Counters = append(rep.Counters, counterView{ID: cn.ID, Name: cn.Name, Max: cn.Max})
		}
		if h.Brief.Special == content.SpecialDuels {
			rep.DuelRate = float64(duelPay(h.Brief, 1000, run.Reputation)) / 1000
		}
	}
	unitOf := func(v hangarUnitView) trackUnit {
		cond := v.Condition
		return trackUnit{ID: v.ID, Name: v.Name, Model: v.Model, Icon: v.Icon, BV: v.BV, Condition: cond, Note: v.ConditionNote, Value: hotspots.SalvageValue(v.BV),
			Salvage: cond == string(mekbay.CondDestroyed) || cond == string(mekbay.CondCrippled), Truly: cond == string(mekbay.CondTruly)}
	}
	for _, v := range battleViews(opforHF) {
		rep.OpFor = append(rep.OpFor, unitOf(v))
	}
	var allies *mekbay.HangarForce
	for i, f := range status.Forces {
		if op.AlliesInstance != "" && f.InstanceID == op.AlliesInstance {
			allies = &status.Forces[i].Force
		}
	}
	if hires := trackHires(c, ct, t); len(hires) > 0 {
		rep.Hires = hireReports(hires, allies, support)
	}
	present := map[string]bool{}
	dead := map[string]bool{}
	for _, f := range status.Forces {
		if f.InstanceID == op.OpForInstance || (op.AlliesInstance != "" && f.InstanceID == op.AlliesInstance) || f.Alignment != "friendly" {
			continue
		}
		for _, v := range battleViews(f.Force) {
			present[v.ID] = true
			dead[v.ID] = v.PilotDead
			rep.Ours = append(rep.Ours, unitOf(v))
		}
	}
	var missingIDs []string
	missingIDs, tb.missing = missingUnits(op.Deployed, func(id string) bool { return present[id] })
	for i, mid := range missingIDs {
		u := trackUnit{ID: mid, Name: tb.missing[i], Condition: string(mekbay.CondDestroyed), Note: "Removed from the battle in MekBay", Missing: true, Salvage: true}
		rep.Ours = append(rep.Ours, u)
	}
	// Who took part: the named pilots the battle deployed (op.Crew, by unit), their crews' hits read by unit.
	pilots, err := s.store.Pilots(ctx, pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not load the pilots", http.StatusInternalServerError)
		return nil, false
	}
	byName := map[string]pilot.NamedPilot{}
	for _, p := range pilots {
		if !p.Fallen {
			byName[strings.ToLower(p.Name)] = p
		}
	}
	hits := mekbay.BattleCrewHitsByUnit(battle)
	units := make([]string, 0, len(op.Crew))
	for u := range op.Crew {
		units = append(units, u)
	}
	slices.Sort(units)
	unitName := map[string]string{}
	for _, u := range rep.Ours {
		unitName[u.ID] = u.Name
	}
	for _, u := range units {
		p, ok := byName[strings.ToLower(strings.TrimSpace(op.Crew[u]))]
		if !ok {
			continue
		}
		h := hits[u]
		pv := trackPilotView{ID: p.ID, Name: p.Name, Portrait: p.View(nil).PortraitURL, Unit: unitName[u], Hits: h, KIA: h >= 6 || dead[u]}
		pv.Wounded = !pv.KIA && h > 0
		rep.Pilots = append(rep.Pilots, pv)
		tb.pilots[p.ID] = p
	}
	tb.rep = rep
	return tb, true
}

// trackReportHandler answers Complete track's report (POST campaign, track).
func (s *Server) trackReportHandler(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.openRunRequest(w, r)
	if !ok {
		return
	}
	if !c.HotSpots() {
		http.Error(w, "Only a Hot Spots command fights tracks.", http.StatusBadRequest)
		return
	}
	tb, ok := s.readTrackBattle(w, r, pt, c, run, r.PostFormValue("track"))
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(tb.rep)
}

// trackResult is what completing a track recorded (hotspots_tracks.result), for the contract card and History.
type trackResult struct {
	Result     string             `json:"result"`
	OpForWon   bool               `json:"opforWon,omitempty"`
	Pay        int                `json:"pay"`
	PilotShare int                `json:"pilotShare"`
	Pilots     []trackPilotResult `json:"pilots"`
	Salvage    int                `json:"salvage"` // salvage pay (Exchange: repair credit)
	Exchange   bool               `json:"exchange,omitempty"`
	Bought     []trackUnit        `json:"bought"`         // salvage bought, at its value
	Lost       []trackLostUnit    `json:"lost,omitempty"` // the command's units the other side salvaged
	Support    int                `json:"support"`        // Battle/X% for units truly destroyed
	Bonus      int                `json:"bonus"`
	Warchest   int                `json:"warchest"` // what the command took in, all told
	// Hires are what the track's temporary hires were owed (hires.go), all of it charged.
	Hires []trackHireResult `json:"hires,omitempty"`
	// Counters are the hot spot brief's counts the track recorded (components pirated, defectors lost, a duel's VP and class), by id.
	Counters map[string]int `json:"counters,omitempty"`
}

type trackPilotResult struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	SP      int    `json:"sp"`
	MVP     bool   `json:"mvp,omitempty"`
	Wounded bool   `json:"wounded,omitempty"`
	KIA     bool   `json:"kia,omitempty"`
}

// trackHireResult is a temporary hire's part in a completed track: the units they destroyed, what the command paid them and for them, and whether the
// track was successful with them (End contract may then keep them).
type trackHireResult struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kills   int    `json:"kills,omitempty"`
	Owed    int    `json:"owed"`
	Killed  bool   `json:"killed,omitempty"`
	Lost    bool   `json:"lost,omitempty"` // their unit truly destroyed or removed
	Success bool   `json:"success,omitempty"`
}

// trackLostUnit is a unit of the command the other side salvaged: gone from the hangar, its saved row kept for its ransom.
type trackLostUnit struct {
	trackUnit
	Row map[string]any `json:"row,omitempty"`
}

// completeTrack completes a track (POST track, result, opfor_won, mvp, buy (repeated), bonus): see the file's comment.
func (s *Server) completeTrack(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.openRunRequest(w, r)
	if !ok {
		return
	}
	if !c.HotSpots() {
		http.Error(w, "Only a Hot Spots command fights tracks.", http.StatusBadRequest)
		return
	}
	id := r.PostFormValue("track")
	tb, ok := s.readTrackBattle(w, r, pt, c, run, id)
	if !ok {
		return
	}
	rep := tb.rep
	result := r.PostFormValue("result")
	if !slices.Contains(hotspots.TrackResults, result) {
		http.Error(w, "Choose the track's outcome.", http.StatusBadRequest)
		return
	}
	won := hotspots.Succeeded(result)
	opforWon := !won && r.PostFormValue("opfor_won") == "1"
	bonus, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue("bonus")))
	if bonus < 0 || bonus > 100000 {
		http.Error(w, "Bonus pay is 0 SP or more.", http.StatusBadRequest)
		return
	}
	res := trackResult{Result: result, OpForWon: opforWon, Pay: rep.Pay[result], Bonus: bonus, Pilots: []trackPilotResult{}, Bought: []trackUnit{}}
	for _, cn := range rep.Counters { // the brief's counts, each a whole number from 0 (to its most)
		v, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("counter_" + cn.ID)))
		if err != nil || v < 0 || (cn.Max > 0 && v > cn.Max) || v > 10000 {
			http.Error(w, fmt.Sprintf("%s: a whole number from 0%s.", cn.Name, map[bool]string{true: fmt.Sprintf(" to %d", cn.Max), false: ""}[cn.Max > 0]), http.StatusBadRequest)
			return
		}
		if res.Counters == nil {
			res.Counters = map[string]int{}
		}
		res.Counters[cn.ID] = v
	}
	if rep.DuelRate > 0 { // a duel pays its VP, at the world's rate
		h, _, _ := contractBrief(c, tb.ct)
		res.Pay = duelPay(h.Brief, res.Counters["vp"], run.Reputation)
	}
	// The pilots: the combat pay's pilot pool shared by those who took part, the MVP's bonus to one who survived.
	mvp := r.PostFormValue("mvp")
	eligible := false
	for _, p := range rep.Pilots {
		eligible = eligible || !p.KIA
	}
	if mvp != "" {
		if i := slices.IndexFunc(rep.Pilots, func(p trackPilotView) bool { return p.ID == mvp }); i < 0 || rep.Pilots[i].KIA {
			http.Error(w, "The MVP is a named pilot who took part and survived.", http.StatusBadRequest)
			return
		}
	} else if eligible && c.MVPSP > 0 {
		http.Error(w, "Choose the track's MVP.", http.StatusBadRequest)
		return
	}
	res.PilotShare = hotspots.PilotShare(res.Pay, rep.Scale, len(rep.Pilots))
	var donePilots []storage.TrackPilot
	for _, p := range rep.Pilots {
		sp := res.PilotShare
		if p.ID == mvp {
			sp += c.MVPSP
		}
		res.Pilots = append(res.Pilots, trackPilotResult{ID: p.ID, Name: p.Name, SP: sp, MVP: p.ID == mvp, Wounded: p.Wounded, KIA: p.KIA})
		donePilots = append(donePilots, storage.TrackPilot{ID: p.ID, SP: sp, MVP: p.ID == mvp, Wounded: p.Wounded, KIA: p.KIA})
	}
	gain := res.Pay - res.PilotShare*len(rep.Pilots) + bonus
	// Support: Battle/X% pays back part of each unit truly destroyed.
	for _, u := range rep.Ours {
		if u.Truly {
			res.Support += rep.Support.Loss(u.BV)
		}
	}
	gain += res.Support
	// Salvage: the winner's. The command's, when it succeeded: paid its share of the value, Exchange as repair credit; any of it bought at its value.
	credit, spend := 0, 0
	buy := map[string]bool{}
	for _, b := range r.PostForm["buy"] {
		buy[b] = true
	}
	if won && !rep.Salvage.None {
		value := 0
		for _, u := range rep.OpFor {
			if !u.Salvage {
				continue
			}
			value += u.Value
			if buy[u.ID] {
				if !rep.CanBuy {
					http.Error(w, "The contract's salvage rights don't let the command buy salvage.", http.StatusBadRequest)
					return
				}
				res.Bought = append(res.Bought, u)
				spend += u.Value
				delete(buy, u.ID)
			}
		}
		res.Salvage, res.Exchange = rep.Salvage.Pay(value), rep.Salvage.Exchange
		if rep.Salvage.Exchange {
			credit = res.Salvage
		} else {
			gain += res.Salvage
		}
	}
	if len(buy) > 0 {
		http.Error(w, "Only the OpFor's destroyed and crippled units are salvage, and only after a successful track.", http.StatusBadRequest)
		return
	}
	// The OpFor's salvage, when it succeeded: the command's destroyed and crippled units, gone from the hangar.
	var lostIDs []string
	if opforWon {
		for _, u := range rep.Ours {
			if u.Salvage && !u.Missing {
				res.Lost = append(res.Lost, trackLostUnit{trackUnit: u})
				lostIDs = append(lostIDs, u.ID)
			}
		}
	}
	res.Warchest = gain
	owe := 0
	for _, hv := range rep.Hires {
		kills, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue("hire_kills_" + hv.ID)))
		if kills < 0 || kills > 99 {
			http.Error(w, "A hire's units destroyed are 0 or more.", http.StatusBadRequest)
			return
		}
		if hv.KillPay == 0 {
			kills = 0
		}
		o := hireOwed(hv, result, kills)
		owe += o
		res.Hires = append(res.Hires, trackHireResult{ID: hv.ID, Name: hv.Name, Kills: kills, Owed: o, Killed: hv.Killed,
			Lost: hv.Missing || hv.Condition == string(mekbay.CondTruly), Success: won})
	}
	missingIDs, _ := missingUnits(tb.op.Deployed, func(id string) bool {
		return !slices.ContainsFunc(rep.Ours, func(u trackUnit) bool { return u.ID == id && u.Missing })
	})
	now := time.Now()
	writeBack := func(hangar map[string]any) (int, error) {
		if err := mekbay.UpgradeHangar(hangar); err != nil {
			return 0, err
		}
		if !rep.Cadre { // Cadre Duty's battles are training: the damage doesn't stay
			if r := mekbay.CommitState(hangar, tb.battle); len(r.Skipped) > 0 {
				log.Printf("track write-back: %d units written, no match in the hangar for %v", r.Matched, r.Skipped)
			}
			mekbay.MarkDestroyed(hangar, missingIDs)
		}
		var lost []trackLostUnit // only the hangar's: a unit a hot spot's brief provided for the track was never the command's
		for i, lid := range lostIDs {
			if row := unitRow(hangar, lid); row != nil {
				res.Lost[i].Row = row
				lost = append(lost, res.Lost[i])
				mekbay.RemoveUnitFromForce(hangar, lid)
			}
		}
		res.Lost = lost
		for _, u := range res.Bought {
			if _, err := mekbay.AddSalvage(hangar, tb.opfor[u.ID], now); err != nil {
				return 0, fmt.Errorf("salvage %s: %w", u.Name, err)
			}
		}
		return 0, nil
	}
	// The result is read after the write-back has run, so the lost units' rows are in it.
	done := storage.TrackDone{ID: id, Pilots: donePilots, Gain: gain, Spend: spend, Credit: credit, Owe: owe, WriteBack: writeBack, Result: func() string {
		b, _ := json.Marshal(res)
		return string(b)
	}}
	ledger, err := s.store.CompleteTrack(r.Context(), pt.ID, c.Key, done)
	switch {
	case errors.Is(err, storage.ErrNoTrack):
		http.Error(w, "This track is already completed.", http.StatusConflict)
		return
	case errors.Is(err, storage.ErrOutcomePilot):
		http.Error(w, "One of the pilots is no longer a living named pilot. Reload and report again.", http.StatusConflict)
		return
	case errors.Is(err, storage.ErrInDebt):
		http.Error(w, inDebtMessage, http.StatusConflict)
		return
	case errors.Is(err, storage.ErrOutcomeFunds):
		http.Error(w, "The warchest can't pay for that salvage.", http.StatusConflict)
		return
	case err != nil:
		log.Printf("complete %s: %v", id, err)
		http.Error(w, "could not save the track", http.StatusInternalServerError)
		return
	}
	line := trackHistory(c, tb, res, ledger)
	s.logHistory(r, pt.ID, c.Key, storage.HistoryMission, gain-spend, line) // before the checkpoint, so rolling back to it keeps the line
	s.recordCheckpoint(r.Context(), pt.ID, c.Key, "Completed "+trackLabel(c, tb.t))
	s.cleanUpInBackground(currentSeed(r), []string{tb.op.OperationID})
	w.WriteHeader(http.StatusNoContent)
}

// unitRow is a copy of a hangar unit's saved row (either version), nil when the hangar has none by that ID.
func unitRow(hangar map[string]any, id string) map[string]any {
	units := mekbay.ForceUnits(hangar, "")
	if u, ok := units[id]; ok {
		cp, err := json.Marshal(u)
		if err == nil {
			var out map[string]any
			if json.Unmarshal(cp, &out) == nil {
				return out
			}
		}
	}
	return nil
}

// trackResultLabels name a track's outcomes.
var trackResultLabels = map[string]string{hotspots.TrackNothing: "Nothing done", hotspots.TrackUnsuccessful: "Unsuccessful",
	hotspots.TrackSuccessful: "Successful", hotspots.TrackAll: "Every objective"}

// trackHistory is the History line of a completed track.
func trackHistory(c *content.Campaign, tb *trackBattle, res trackResult, l storage.TrackLedger) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Completed %s (%s", trackLabel(c, tb.t), tb.t.Kind)
	if tb.t.Role != "" {
		b.WriteString(", " + tb.t.Role)
	}
	fmt.Fprintf(&b, ", Scale %d): %s. Combat pay %s SP", tb.t.Scale, trackResultLabels[res.Result], format.Commas(res.Pay))
	if res.PilotShare > 0 {
		fmt.Fprintf(&b, ", %s SP to each pilot", format.Commas(res.PilotShare))
	}
	b.WriteString(".")
	for _, p := range res.Pilots {
		switch {
		case p.KIA:
			fmt.Fprintf(&b, " %s was killed.", p.Name)
		case p.MVP && p.Wounded:
			fmt.Fprintf(&b, " %s was the MVP, wounded.", p.Name)
		case p.MVP:
			fmt.Fprintf(&b, " %s was the MVP.", p.Name)
		case p.Wounded:
			fmt.Fprintf(&b, " %s was wounded.", p.Name)
		}
	}
	if res.Salvage > 0 {
		if res.Exchange {
			fmt.Fprintf(&b, " Exchange salvage: %s SP for repairs this month.", format.Commas(res.Salvage))
		} else {
			fmt.Fprintf(&b, " Salvage: %s SP.", format.Commas(res.Salvage))
		}
	}
	if len(res.Bought) > 0 {
		names := make([]string, len(res.Bought))
		cost := 0
		for i, u := range res.Bought {
			names[i] = strings.TrimSpace(u.Name + " " + u.Model)
			cost += u.Value
		}
		fmt.Fprintf(&b, " Bought as salvage for %s SP: %s.", format.Commas(cost), strings.Join(names, ", "))
	}
	if len(res.Lost) > 0 {
		names := make([]string, len(res.Lost))
		for i, u := range res.Lost {
			names[i] = strings.TrimSpace(u.Name + " " + u.Model)
		}
		fmt.Fprintf(&b, " Salvaged by the other side: %s.", strings.Join(names, ", "))
	}
	if res.Support > 0 {
		fmt.Fprintf(&b, " Support for units truly destroyed: %s SP.", format.Commas(res.Support))
	}
	if res.Bonus > 0 {
		fmt.Fprintf(&b, " Bonus pay: %s SP.", format.Commas(res.Bonus))
	}
	for _, h := range res.Hires {
		fmt.Fprintf(&b, " Temporary hire %s: −%s SP", h.Name, format.Commas(h.Owed))
		switch {
		case h.Killed:
			b.WriteString(", killed")
		case h.Lost:
			b.WriteString(", their unit lost and replaced")
		}
		b.WriteString(".")
	}
	if len(tb.missing) > 0 {
		fmt.Fprintf(&b, " Removed from the battle in MekBay, so destroyed: %s.", strings.Join(tb.missing, ", "))
	}
	if l.ToDebt > 0 {
		fmt.Fprintf(&b, " %s SP went to the Warchest Debt.", format.Commas(l.ToDebt))
	}
	return b.String()
}

// trackPageView is a track's page: the track and its contract, its limits, the complications roll to remember, its OpFor, and once completed its record.
type trackPageView struct {
	Track             storage.Track
	Contract          storage.Contract
	BVLimit           int
	BVNote            string // how the limit is made: 'Mech Commander's, or Battlefield Support Points converted
	UnitLimit         int
	MaxPilots         int
	Complications     string // the roll, "2D6+1"; "" when the contract has none
	ComplicationsNote string
	// Results are the Command Complications rolled in the Prepare track wizard with their effects; empty when none were rolled.
	Results     []complicationResult
	Rules       []content.TrackRule    // the book's rules for this type of track, shown above the complications
	Terrain     *hotspots.TrackTerrain // the terrain and mapsheets rolled in the wizard; nil when none were
	Command     string                 // the contract's Command rights
	OpForJSON   string                 // the OpFor's units as rows (hangarUnitView)
	Result      *trackResult
	ResultLabel string
	Cadre       bool
	// A hot spot's brief: the track's note, and the units it adds on the command's side (Provided: in place of the hangar) and on the OpFor's.
	Note         string
	Provided     bool
	Ours, Theirs []string
	// Hires are its temporary hires, and HireCap the BV the command's own units must stay under to field them (0 for none).
	Hires   []string
	HireCap int
}

// trackPage serves a track's page (/classic/<campaign>/<force>/track-<seq>-<num>/).
func (s *Server) trackPage(w http.ResponseWriter, r *http.Request, c *content.Campaign) {
	seed := currentSeed(r)
	id := r.PathValue("scenario")
	ctx := r.Context()
	t, found, err := s.store.TrackByID(ctx, playthroughID(seed), c.Key, id)
	if err != nil {
		http.Error(w, "could not load the track", http.StatusInternalServerError)
		return
	}
	if !found || wasPassed(t) {
		s.notFound(w, r)
		return
	}
	st, err := s.store.HotSpots(ctx, playthroughID(seed), c.Key)
	if err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return
	}
	ct, _ := contractOf(st, t.Seq)
	sc := trackScenario(c, t)
	if t.Status == storage.TrackPlanned {
		briefScenario(sc, playthroughID(seed), c, ct, st.Tracks, t.Scale)
		hireScenario(sc, c, ct, t, st.Tracks)
	}
	v := &trackPageView{Track: t, Contract: ct, BVLimit: sc.BVLimit, UnitLimit: sc.UnitLimit, MaxPilots: trackPilots(sc), HireCap: sc.HireCap, Cadre: isCadre(ct),
		BVNote:  "3,500 BV a Scale ('Mech Commander: no Battlefield Support Points)",
		Command: ct.Terms.Label(hotspots.Command), Note: sc.TrackNote, Provided: sc.Provides(), Ours: briefUnitLines(sc.TrackAllies), Theirs: briefUnitLines(sc.TrackOpFor)}
	if !c.MechCommander {
		v.BVNote = "3,000 BV a Scale, plus the 32 Battlefield Support Points a Scale at 20 BV each"
	}
	if sc.Provides() && t.Status == storage.TrackPlanned { // the provided units are named by the brief, not the allies
		ours, _, _ := briefUnits(c, ct, st.Tracks, t.Scale)
		v.Ours = briefUnitLines(ours)
	}
	for _, h := range trackHires(c, ct, t) {
		v.Hires = append(v.Hires, hireLine(h))
	}
	if tc := readComplications(t.Complications); tc != nil {
		v.Results = complicationResults(c, ct, tc)
	}
	v.Terrain = readTerrain(t.Terrain)
	v.Rules = c.RulesFor(t.Kind)
	if h, mine, ok := c.HotSpotContractByID(ct.Offer); ok {
		roll, _, note := h.Rolls(mine.Letter(), v.Command, t.Kind)
		v.ComplicationsNote = note
		if g, has := complicationsFor(playthroughID(seed), c, ct, t.Kind, t.Num); has && g.You > 0 {
			v.Complications = roll.String()
		}
	} else {
		v.Complications = hotspots.RandomComplications(v.Command).String()
	}
	if hf, err := mekbay.ParseForce([]byte(t.OpFor)); err == nil {
		// The OpFor's BV counts its crews' skills, as its budget did (forcegen): the rows, their cards and the total.
		units, total := hangarViews(hf), 0
		for i := range units {
			if u := &units[i]; u.Card != nil {
				u.Card.Gunnery, u.Card.Piloting, u.Card.SkillBV = u.Gunnery, u.Piloting, catalog.AdjustedBV(u.BV, u.Gunnery, u.Piloting)
				u.BV = u.Card.SkillBV
			}
			total += units[i].BV
		}
		v.Track.OpForBV = total
		b, _ := json.Marshal(units)
		v.OpForJSON = string(b)
	}
	state := "available"
	if t.Status == storage.TrackCompleted {
		state = "completed"
		var res trackResult
		if json.Unmarshal([]byte(t.Result), &res) == nil {
			for i := range res.Lost {
				res.Lost[i].Row = nil
			}
			v.Result, v.ResultLabel = &res, trackResultLabels[res.Result]
		}
	}
	inProgress, operationURL, battleCache := false, "", ""
	if state != "completed" {
		if op, ok, err := s.store.MekBayOperation(ctx, playthroughID(seed), c.Key, id); err != nil {
			log.Printf("load mekbay operation: %v", err)
		} else if ok {
			inProgress = true
			if forces, at, err := s.store.BattleStatusCache(ctx, playthroughID(seed), c.Key, id); err == nil && forces != "" {
				battleCache = `{"forces":` + forces + `,"updatedAt":` + strconv.FormatInt(at, 10) + `}`
			}
			if link, err := s.mekbayLink(r, playthroughID(seed), c.Key, tableLabel, mekbay.AccountUID(seed, mekbay.SlotHangar), url.Values{"operation": {op.OperationID}}); err == nil {
				operationURL = link
			}
		}
	}
	crumbs := append(campaignCrumbs(c, s.runOf(r, c)), Crumb{Label: c.MissionName(*sc), URL: c.Base + id + "/"})
	s.render(w, r, http.StatusOK, "track", Page{
		InProgress:    inProgress,
		OperationURL:  operationURL,
		BattleCache:   battleCache,
		Title:         c.MissionName(*sc) + " | " + c.Label,
		Crumbs:        crumbs,
		Campaign:      c,
		Scenario:      sc,
		ScenarioState: state,
		TrackPage:     v,
	})
}

// Commas writes a number with thousands separators, for templates.
func (Page) Commas(n int) string { return format.Commas(n) }

// playedTrack is a track of a contract as its card lists it.
type playedTrack struct {
	ID       string `json:"id"`
	Num      int    `json:"num"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Role     string `json:"role"`
	Scale    int    `json:"scale"`
	Month    string `json:"month"`
	URL      string `json:"url"`
	Done     bool   `json:"done"`
	Result   string `json:"result,omitempty"` // its outcome's label once done
	Warchest int    `json:"warchest"`         // what it brought in
}

// playedTracks are a contract's tracks, oldest first.
func playedTracks(c *content.Campaign, ct storage.Contract, all []storage.Track) []playedTrack {
	out := []playedTrack{}
	for i := len(all) - 1; i >= 0; i-- {
		t := all[i]
		if t.Seq != ct.Seq || wasPassed(t) {
			continue
		}
		id := storage.TrackID(t.Seq, t.Num)
		pt := playedTrack{ID: id, Num: t.Num, Name: trackScenario(c, t).Title, Kind: t.Kind, Role: t.Role, Scale: t.Scale, Month: content.MonthLabel(t.Month),
			URL: c.Base + id + "/", Done: t.Status == storage.TrackCompleted}
		if pt.Done {
			var res trackResult
			if json.Unmarshal([]byte(t.Result), &res) == nil {
				pt.Result, pt.Warchest = trackResultLabels[res.Result], res.Warchest
			}
		}
		out = append(out, pt)
	}
	return out
}

// contractComplications is the Command Complications roll before each of a contract's tracks: its hot spot's, or a random contract's by its Command rights.
func contractComplications(c *content.Campaign, ct storage.Contract) string {
	command := ct.Terms.Label(hotspots.Command)
	if h, mine, ok := c.HotSpotContractByID(ct.Offer); ok {
		if roll, _, has := h.ComplicationsFor(command); has && (h.Complications == nil || h.Complications.Only == "" || h.Complications.Only == mine.Letter()) {
			return roll.String()
		}
		return ""
	}
	return hotspots.RandomComplications(command).String()
}

// tracksDue says why the command can't move on yet ("" when it can): a track prepared and not fought, or with monthEnd true, a random contract's tracks rolled
// for this month not all fought yet (the books play a month's tracks before the next).
func (s *Server) tracksDue(ctx context.Context, playthroughID string, c *content.Campaign, month int, monthEnd bool) (string, error) {
	st, err := s.store.HotSpots(ctx, playthroughID, c.Key)
	if err != nil {
		return "", err
	}
	for _, t := range st.Tracks {
		if t.Status == storage.TrackPlanned {
			return fmt.Sprintf("%s is prepared: fight or cancel it first.", trackLabel(c, t)), nil
		}
	}
	ct, ok := activeContract(st)
	if !monthEnd || !ok || ct.Travelling() {
		return "", nil
	}
	if sched, ok := contractSchedule(playthroughID, c, ct, st.Tracks); ok {
		if due := briefDue(ct, sched); due > 0 {
			return fmt.Sprintf("%s has %d track%s to fight by this month: fight %s first.", ct.Name, due, map[bool]string{true: "", false: "s"}[due == 1],
				map[bool]string{true: "it", false: "them"}[due == 1]), nil
		}
		return "", nil
	}
	if !ct.TracksRolled {
		return "", nil
	}
	due := 0
	for _, t := range ct.Tracks {
		if t.Month == ct.MonthsPaid-ct.Travel {
			due++
		}
	}
	fought := 0
	for _, t := range st.Tracks {
		if t.Seq == ct.Seq && t.Month == month && t.Status == storage.TrackCompleted {
			fought++
		}
	}
	if fought < due {
		return fmt.Sprintf("This month has %d of %s's tracks to fight, and %d fought: fight them first.", due, ct.Name, fought), nil
	}
	return "", nil
}

// opforEra and opforFaction are what a track's random OpFor is drawn from: Hot Spots is set in the ilClan era, and the other side is usually mercenaries.
const (
	opforEra     = "ilClan"
	opforFaction = "Mercenary"
)

// opforName is what a contract's random OpFor goes by: the books' name where they give one; the system's garrison against a pirate whose target is a House
// or Clan world; else one of the campaign's mercenary companies (Names.md), the same for every track and reroll of the contract. Else fallback.
func opforName(playthroughID string, c *content.Campaign, ct storage.Contract, fallback string) string {
	if h, hc, ok := c.HotSpotContractByID(ct.Offer); ok {
		if hc.OpForName != "" {
			return hc.OpForName
		}
		if h.Brief != nil && h.Brief.Special == content.SpecialPiracy && hc.Letter() == "A" {
			if row, ok := systemRow(h, ct.Destination); ok && row.OpFor != opforFaction {
				return row.OpFor + " Garrison"
			}
		}
	}
	if n := len(c.Names.OpFor); n > 0 {
		return c.Names.OpFor[hotspots.Seed(playthroughID, c.Key, strconv.Itoa(ct.Seq), "opfor-name")%uint64(n)]
	}
	return fallback
}

// randomOpFor is POST /api/hotspots/track/opfor: a random OpFor for a track of a Scale (forcegen), shown in Prepare track's OpFor step and taken as the
// track's OpFor by its Share link, which the plan reads like any pasted one. It builds from the command's collection when it has one. Every call is a new
// roll (the step's Reroll). Nothing is stored.
func (s *Server) randomOpFor(w http.ResponseWriter, r *http.Request) {
	pt, c, _, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	scale, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("scale")))
	if err != nil || scale < 1 || scale > max(c.MaxScale, 1) {
		http.Error(w, "Choose the track's Scale.", http.StatusBadRequest)
		return
	}
	var own *owned.Collection
	// The collection as last set, not as in force this month: nothing here has to stay as it was (unlike a market's offers), so a change counts at once.
	if row, err := s.store.Collection(r.Context(), pt.ID, c.Key); err != nil {
		log.Printf("read the collection setting: %v", err)
	} else if row.Source != "" {
		if list, ok := s.readCollection(r.Context(), pt.ID, c.Key, row, row.Source); ok {
			if o := owned.FromTag(list); !o.Empty() {
				own = o
			}
		}
	}
	faction := opforFaction
	if catalog.Available(faction, opforEra) == nil {
		faction = ""
	}
	var seedBytes [8]byte
	if _, err := cryptorand.Read(seedBytes[:]); err != nil {
		http.Error(w, "could not roll", http.StatusInternalServerError)
		return
	}
	f, err := forcegen.Generate(forcegen.For(c.TrackBV(scale), scale, faction, opforEra, own, binary.LittleEndian.Uint64(seedBytes[:])))
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	forcegen.Sort(f.Units)
	type view struct {
		Name      string                 `json:"name"`
		Faction   string                 `json:"faction"`
		BV        int                    `json:"bv"`
		MaxBV     int                    `json:"maxBV"`
		MaxUnits  int                    `json:"maxUnits"`
		Collected bool                   `json:"collection"`
		Link      string                 `json:"link"`
		Units     []content.ForceUnitRow `json:"units"`
	}
	name := "Random OpFor"
	if faction != "" {
		name = faction + " OpFor"
	}
	if st, err := s.store.HotSpots(r.Context(), pt.ID, c.Key); err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return
	} else if ct, ok := activeContract(st); ok {
		name = opforName(pt.ID, c, ct, name)
	}
	v := view{Name: name, Faction: faction, BV: f.BV, MaxBV: c.TrackBV(scale), MaxUnits: 3 * scale, Collected: own != nil, Units: []content.ForceUnitRow{}}
	var parts []string
	for _, u := range f.Units {
		row := content.NewForceUnitRow(u.Unit)
		row.SetSkills(u.Gunnery, u.Piloting)
		row.BV = row.Card.SkillBV // an OpFor's rows count its crews' skills, as its total does
		row.Commander = u.Commander
		v.Units = append(v.Units, row)
		enc := fmt.Sprintf("%s:%d:%d", u.Unit.UUID, u.Gunnery, u.Piloting)
		if u.Commander {
			enc += ":c"
		}
		parts = append(parts, enc)
	}
	v.Link = "https://mekbay.com/?" + url.Values{"name": {v.Name}, "units": {strings.Join(parts, ",")}}.Encode()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
