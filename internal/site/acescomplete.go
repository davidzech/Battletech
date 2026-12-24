package site

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// Completing an Aces sortie launched in MekBay, as Classic's Complete mission completes a battle: the Complete sortie dialog (acescomplete.js) reads the
// sortie's report (GET /api/aces/sortie/report: what the sortie offers, who took part, and each unit's damage as MekBay shows it, as a proposed level), the
// players say which objectives they met and adjust what they need to, and POST /api/aces/sortie/complete logs the sortie (the sortie log's arithmetic,
// aces.SortieLog), grants its keywords, ends the sortie and deletes it in MekBay. A sortie of a coded campaign's book is completed by its objectives (their SP,
// the keywords they grant) and, for one that has them, its outcome; a free-form force's by the SP the players read from the book.

// acesAward is what the players report of one named pilot after a sortie.
type acesAward struct {
	Pilot   string `json:"pilot"`
	SP      int    `json:"sp"`
	Played  bool   `json:"played"`
	MVP     bool   `json:"mvp"`
	Wounded bool   `json:"wounded"`
	Killed  bool   `json:"killed"`
}

// acesSortieInput is a sortie to apply: its log line (whose Repairs lines are worked out from damage), each unit's damage, the units truly destroyed, each
// pilot's award and the keywords it grants (a coded campaign's IDs).
type acesSortieInput struct {
	details acesSortieDetails
	log     aces.SortieLog
	damage  map[string]string // unit ID → damage level
	lost    []string
	awards  []acesAward
	grants  []string
	// awardsFor, when set, gives the pilots' awards from the sortie's earnings (the completed sortie's shares, aces.PilotShares) instead of awards.
	awardsFor func(earnings int) ([]acesAward, error)
	// failed: the primary objective wasn't met (rulebook p.32, Failing a Sortie): only the loss is recorded, and the sortie must be replayed.
	failed bool
	// salvage are units (MekBay names) claimed as salvage: they join the roster, their repairs as destroyed units paid on the log.
	salvage []string
}

// applyAcesSortie logs a sortie: the repairs are worked out from each unit's damage (its size counted in full for a 'Mech, half for anything else), each
// pilot's SP comes out of the sortie's earnings (what's left of them goes to the warchest; the MVP's aces.MVPBonus more comes from nowhere, charged to
// neither), and the History says what happened. It returns the sortie's label.
func applyAcesSortie(e *storage.AcesEdit, in acesSortieInput) (string, error) {
	d, _ := aces.DifficultyByID(e.Force.SPLevel)
	l := in.log
	l.SPPercent = d.Percent
	l.Armor, l.Structure, l.Crippled, l.Destroyed = 0, 0, 0, 0
	if !in.failed { // a failed sortie charges nothing: the recruits stay owed
		l.NewPilots = max(l.NewPilots, e.Force.Recruits)
	}
	// Salvage claimed is repaired as a destroyed unit of the force (Snowblind 20-S: "the cost for a size-4 destroyed 'Mech, and no additional cost for a
	// replacement crew").
	for _, name := range in.salvage {
		cu, ok := catalog.ByName(name)
		if !ok {
			return "", acesProblem("Salvage must be a unit of the catalog.")
		}
		l.Destroyed += aces.HalfSize(cu)
	}
	destroyed := map[string]bool{}
	lost := map[string]bool{}
	for _, id := range in.lost {
		lost[id] = true
	}
	for id, raw := range in.damage {
		dmg, err := aces.ParseDamage(raw)
		if err != nil {
			return "", acesProblem("Choose each unit's damage from the list.")
		}
		u, ok := e.Unit(id)
		if !ok || u.Lost {
			return "", acesProblem("A damaged unit is not in your roster.")
		}
		cu, _ := catalog.ByName(u.Unit)
		size := aces.HalfSize(cu)
		if lost[id] {
			size = 0 // truly destroyed: gone, not repaired (rulebook p.33)
		}
		switch dmg {
		case aces.DamageArmor:
			l.Armor += size
		case aces.DamageStructure:
			l.Structure += size
		case aces.DamageCrippled:
			l.Crippled += size
		case aces.DamageDestroyed:
			l.Destroyed += size
			destroyed[id] = true
		}
	}
	if err := l.Valid(); err != nil {
		return "", acesProblem(err.Error())
	}
	for _, id := range in.lost {
		if !destroyed[id] {
			return "", acesProblem("Only a destroyed unit can be truly destroyed.")
		}
	}
	if in.awardsFor != nil {
		got, err := in.awardsFor(l.Earnings())
		if err != nil {
			return "", err
		}
		in.awards = got
	}
	var awards []storage.AcesPilotAward
	seen, mvps := map[string]bool{}, 0
	for _, a := range in.awards {
		p, ok := e.Pilot(a.Pilot)
		if !ok || p.Fallen || seen[a.Pilot] {
			return "", acesProblem("Award SP to each of your living pilots once.")
		}
		if a.Played && p.Wounded {
			return "", acesProblem(p.Callsign + " is wounded and may not take part in a sortie.")
		}
		seen[a.Pilot] = true
		if a.SP < 0 || a.SP > 100_000 {
			return "", acesProblem("A pilot's SP is a whole number from 0 up.")
		}
		sp := a.SP
		if a.MVP {
			mvps++
			sp += aces.MVPBonus
		}
		awards = append(awards, storage.AcesPilotAward{PilotID: a.Pilot, SP: sp, Played: a.Played, MVP: a.MVP, Wounded: a.Wounded && !a.Killed, Killed: a.Killed})
	}
	if mvps > 1 {
		return "", acesProblem("Choose one MVP.")
	}
	so, err := e.LogSortie(storage.NewAcesSortie{PlayedOn: in.details.PlayedOn, Number: in.details.Number, Name: in.details.Name, Win: in.details.Win,
		Keywords: in.details.Keywords, Log: l, Awards: awards, Lost: in.lost, Grants: in.grants, Added: in.salvage})
	if err != nil {
		return "", err
	}
	label := acesSortieLabel(in.details.Number, in.details.Name)
	if in.failed {
		return label, e.Log(storage.HistoryMission, "Failed "+label+": the primary objective wasn't met, so only the loss is recorded. It must be replayed.", 0)
	}
	return label, e.Log(storage.HistoryMission, acesSortieHistory(e, label, so, awards, in.lost), so.Earnings-so.PilotsSP)
}

// acesBookSortieOf is the book's sortie a sortie in progress plays, for a force of a coded campaign (nil for a free-form force, or a number its book lacks).
func acesBookSortieOf(f storage.AcesForce, number int) (*aces.Book, *aces.Sortie) {
	b, ok := aces.BookFor(f.Book)
	if !ok {
		return nil, nil
	}
	so, ok := b.Sortie(fmt.Sprintf("%02d", number))
	if !ok {
		return b, nil
	}
	return b, so
}

// acesExtraKeywords are the book's keywords a sortie's completion may also grant, ticked by the players from the book's outcome text: those no sortie grants
// by the book's data (its fixed keywords, its objectives', its outcomes) and the force doesn't hold yet. They fill the data's gaps (Early Warning, Sendoff)
// until it knows where they come from.
func acesExtraKeywords(b *aces.Book, f storage.AcesForce) []acesReportOutcome {
	_, held := bookProgress(b, f)
	granted := map[string]bool{}
	mark := func(ks []string) {
		for _, k := range ks {
			id, _ := aces.KeywordRef(k)
			granted[id] = true
		}
	}
	for _, so := range b.Sorties {
		mark(so.Grants)
		mark(so.Outcomes)
		for _, o := range so.Objectives {
			mark(o.Grants)
		}
		for _, r := range so.Results {
			mark(r.Grants)
		}
		for _, r := range so.Recon {
			mark(r.Grants)
		}
	}
	out := []acesReportOutcome{}
	for _, k := range b.Keywords {
		if held[k.ID] == 0 && !granted[k.ID] {
			out = append(out, acesReportOutcome{ID: k.ID, Name: k.Name})
		}
	}
	return out
}

// acesDeployed is the sortie's units (roster IDs, in the players' order) and, for each named pilot who took part, the unit they took.
func acesDeployed(op *storage.AcesOperation) (units []string, crew map[string]string) {
	crew = map[string]string{} // pilot ID → unit ID
	for _, p := range op.Plan.Players {
		units = append(units, p.Units...)
		for unit, pilotID := range p.Crew {
			crew[pilotID] = unit
		}
	}
	return units, crew
}

// acesReport is what the Complete sortie dialog works from.
type acesReport struct {
	Number     int                 `json:"number"`
	Name       string              `json:"name"`
	Label      string              `json:"label"`
	Book       bool                `json:"book"` // a coded campaign's sortie: completed by its objectives
	Objectives []acesReportGoal    `json:"objectives"`
	Outcomes   []acesReportOutcome `json:"outcomes"`
	PilotSPCap int                 `json:"pilotSPCap"` // the most SP a pilot earns on it (before the MVP's bonus); 0: no cap
	Recon      int                 `json:"recon"`      // SP spent on reconnaissance, entered when it started
	NewPilots  int                 `json:"newPilots"`  // named pilots recruited since the last completed sortie, charged on this one
	Grants     []string            `json:"grants"`     // the keywords completing it grants whatever happens (a book's sortie; its reconnaissance's too), by name
	// Corrections are the fixed keywords the printed book leaves out (aces.Correction): marked with an asterisk on the Keywords step, and explained there.
	Corrections []acesReportCorrection `json:"corrections"`
	Results     []acesReportGoal       `json:"results"` // a book's sortie: what its outcome text rewards beyond the objectives, ticked if it happened
	Preset      []int                  `json:"preset"`  // a book's sortie: the primary objective its Reconnaissance chose (05-W..Z), ticked to begin with
	// Keywords are the book's keywords no sortie grants by its data and the force doesn't hold: the players add what the book's outcome text gives that the
	// data doesn't (the Keywords step; acesExtraKeywords).
	Keywords  []acesReportOutcome `json:"keywords"`
	SPPercent int                 `json:"spPercent"`
	SPLevel   string              `json:"spLevel"`
	Warchest  int                 `json:"warchest"`
	Rates     map[string]int      `json:"rates"`
	Units     []acesReportUnit    `json:"units"`
	Pilots    []acesReportPilot   `json:"pilots"`
	MekBay    string              `json:"mekbay,omitempty"` // why the battle couldn't be read ("" when it was)
	// Missing are the units the players deleted from the battle in MekBay, by name: each starts as destroyed, and the dialog warns before committing.
	Missing []string `json:"missing"`
}

type acesReportCorrection struct {
	Grant string `json:"grant"` // the keyword's name
	Text  string `json:"text"`
}

type acesReportGoal struct {
	Label  string   `json:"label"`
	SP     int      `json:"sp"`
	Grants []string `json:"grants"` // keyword names
	// Primary: one of the sortie's primary objectives (several are alternatives: one is met). EachSP and Of: SP for each one of something the players count
	// (an objective that counts; Note says it as its page does); Negative: what it earns can be below 0.
	Primary  bool   `json:"primary,omitempty"`
	EachSP   int    `json:"eachSp,omitempty"`
	Of       string `json:"of,omitempty"`
	Note     string `json:"note,omitempty"`
	Negative bool   `json:"negative,omitempty"`
	// FailsAt: with that many counted, the sortie fails; FailNote says how else it fails. Salvage: a result that adds this unit (its name) to the roster.
	FailsAt  int    `json:"failsAt,omitempty"`
	FailNote string `json:"failNote,omitempty"`
	// NotWith is the index of the objective that removes this one; NeedsCount: it isn't met without at least one counted.
	NotWith    *int `json:"notWith,omitempty"`
	NeedsCount bool `json:"needsCount,omitempty"`
	// MaxCount and Limits (by objective index) are aces.Objective's.
	MaxCount int `json:"maxCount,omitempty"`
	// SPFromBook: the players enter its SP from their book (aces.Objective's), sent as its count.
	SPFromBook bool        `json:"spFromBook,omitempty"`
	Limits     map[int]int `json:"limits,omitempty"`
	Salvage    string      `json:"salvage,omitempty"`
	// SalvageHalf is the salvage's size on the Repairs lines, in half points (its repairs as a destroyed unit).
	SalvageHalf int `json:"salvageHalf,omitempty"`
	// Closed: a result that needs a Reconnaissance option the players didn't take, left off the wizard.
	Closed bool `json:"closed,omitempty"`
}

type acesReportOutcome struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type acesReportUnit struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Model    string `json:"model"`
	Icon     string `json:"icon"`
	HalfSize int    `json:"halfSize"` // its size on the Repairs lines, in half points
	Rearm    bool   `json:"rearm"`    // pays for rearming (no ENE)
	Damage   string `json:"damage"`   // the level MekBay's record sheet shows
	Detail   string `json:"detail"`   // what it took, e.g. "3 armor, 1 structure lost"
	Missing  bool   `json:"missing"`  // removed from the battle in MekBay: destroyed, and the players say why (Removal)
	// Removal are the reasons a removed unit can have been removed for, by its type (aces.RemovalReasons); the players must choose one.
	Removal []aces.RemovalReason `json:"removal,omitempty"`
	// Reported is the removal reason a critical hit reported from MekBay's dialog means (aces.CritRemoval: Unit Destroyed, Crew Killed, an Ammo or Fuel
	// hit), chosen to begin with; ReportedCrit names the hit ("Unit Destroyed"). The unit is destroyed, whether or not it was deleted in MekBay.
	Reported     string `json:"reported,omitempty"`
	ReportedCrit string `json:"reportedCrit,omitempty"`
	ASType       string `json:"asType"`  // its Alpha Strike type, for its Salvage Check (aces.SalvageTarget)
	Salvage      int    `json:"salvage"` // the 2D6 roll its Salvage Check needs
	Pilot        string `json:"pilot"`   // the named pilot in it (a pilot ID), "" for an unnamed crew
	// Crew is its crew's fate as its critical hits decide it, with no roll (rulebook p.33): a second crew hit kills the crew (and destroys the unit), one
	// wounds it (as Crew Stunned); "" when the crits don't decide it.
	Crew string `json:"crew"`
	// View is the unit as its rows show it (MechRow), its pilot on it.
	View hangarUnitView `json:"view"`
}

type acesReportPilot struct {
	ID       string `json:"id"`
	Callsign string `json:"callsign"`
	Portrait string `json:"portrait"`
	TypeName string `json:"typeName"`
	Played   bool   `json:"played"`
	Unit     string `json:"unit"`   // the unit they took, by name
	UnitID   string `json:"unitId"` // and by roster ID ("" when they sat out)
	Wounded  bool   `json:"wounded"`
	// Card is the pilot as the Start wizard's pilot slots show them: their stat strip (Skill, Edge tokens, Edge abilities) and hover card.
	Card acesDeployPilot `json:"card"`
}

// acesSortieReport is GET /api/aces/sortie/report?force=<id>: the sortie in progress, its units' damage as MekBay shows it, and who took part.
func (s *Server) acesSortieReport(w http.ResponseWriter, r *http.Request) {
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	f, units, pilots, err := s.store.AcesForce(r.Context(), playthroughID(seed), r.URL.Query().Get("force"))
	if errors.Is(err, storage.ErrAcesForceNotFound) {
		http.Error(w, "That force is not yours, or no longer exists.", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not load the force", http.StatusInternalServerError)
		return
	}
	op := f.Operation
	if op == nil {
		http.Error(w, "There is no sortie in progress.", http.StatusNotFound)
		return
	}
	sp, _ := aces.DifficultyByID(f.SPLevel)
	rep := acesReport{Number: op.Number, Name: op.Name, Label: acesSortieLabel(op.Number, op.Name), SPPercent: sp.Percent, SPLevel: sp.Name, Recon: op.Recon, NewPilots: f.Recruits, Grants: []string{}, Corrections: []acesReportCorrection{},
		Warchest: f.Warchest(), Missing: []string{}, Objectives: []acesReportGoal{}, Results: []acesReportGoal{}, Preset: []int{}, Outcomes: []acesReportOutcome{}, Units: []acesReportUnit{}, Pilots: []acesReportPilot{}, Keywords: []acesReportOutcome{},
		Rates: map[string]int{"rearm": aces.RearmRate, "wounded": aces.WoundedRate, "newPilot": aces.NewPilotRate, "mvp": aces.MVPBonus, "armor": aces.RepairRate(aces.DamageArmor),
			"structure": aces.RepairRate(aces.DamageStructure), "crippled": aces.RepairRate(aces.DamageCrippled), "destroyed": aces.RepairRate(aces.DamageDestroyed)}}
	if b, so := acesBookSortieOf(f, op.Number); so != nil {
		rep.Book, rep.PilotSPCap = true, so.PilotSPCap
		for _, k := range so.Grants {
			rep.Grants = append(rep.Grants, b.KeywordName(k))
		}
		for _, c := range so.Corrections {
			if c.Grant != "" {
				rep.Corrections = append(rep.Corrections, acesReportCorrection{Grant: b.KeywordName(c.Grant), Text: c.Text})
			}
		}
		for i, k := range so.Recon {
			if op.Plan.Recon[i] > 0 {
				for _, g := range k.Grants {
					rep.Grants = append(rep.Grants, b.KeywordName(g))
				}
			}
		}
		primaries := so.Primaries()
		for i, o := range so.Objectives {
			g := acesReportGoal{Label: o.Label, SP: o.SP, Grants: []string{}, Primary: slices.Contains(primaries, i), Negative: o.Negative, FailsAt: o.FailsAt, FailNote: o.FailNote, NeedsCount: o.NeedsCount, MaxCount: o.MaxCount, SPFromBook: o.SPFromBook}
			for j, x := range so.Objectives {
				if n, ok := o.Limits[x.Label]; ok {
					if g.Limits == nil {
						g.Limits = map[int]int{}
					}
					g.Limits[j] = n
				}
			}
			if j := slices.IndexFunc(so.Objectives, func(x aces.Objective) bool { return x.Label == o.NotWith }); o.NotWith != "" && j >= 0 {
				g.NotWith = &j
			}
			for k, r := range so.Recon {
				if op.Plan.Recon[k] > 0 && r.Primary == o.Label {
					rep.Preset = append(rep.Preset, i)
				}
			}
			if o.Each != nil {
				g.EachSP, g.Of = o.Each.SP, o.Each.Of
				_, g.Note = acesObjectiveText(o)
			}
			for _, k := range o.Grants {
				g.Grants = append(g.Grants, b.KeywordName(k))
			}
			rep.Objectives = append(rep.Objectives, g)
		}
		for _, r := range so.Results {
			g := acesReportGoal{Label: r.Label, SP: r.SP, Grants: []string{}, Salvage: r.Salvage, Closed: !so.AfterMet(r.After, op.Plan.Recon)}
			if cu, ok := catalog.ByName(r.Salvage); ok {
				g.Salvage, g.SalvageHalf = catalog.DisplayName(cu), aces.HalfSize(cu)
			}
			for _, k := range r.Grants {
				g.Grants = append(g.Grants, b.KeywordName(k))
			}
			rep.Results = append(rep.Results, g)
		}
		for _, k := range so.Outcomes {
			rep.Outcomes = append(rep.Outcomes, acesReportOutcome{ID: k, Name: b.KeywordName(k)})
		}
		rep.Keywords = acesExtraKeywords(b, f)
	}
	// The battle's units, by roster ID (the sortie built them with their roster IDs). A battle MekBay can't give back leaves every unit undamaged.
	var battle map[string]map[string]any
	read := true // MekBay answered (an empty battle too: every unit deleted there)
	if battle, err = s.mekbay.ReadBattleUnits(r.Context(), mekbay.AccountUID(seed, mekbay.SlotHangar), op.OperationID, nil); err != nil {
		log.Printf("read the Aces sortie's battle: %v", err)
		rep.MekBay = "MekBay couldn't be read, so your units' damage is missing here and each one shows as undamaged. Close this and try again later."
		read = false
	}
	deployed, crew := acesDeployed(op)
	pilotIn := map[string]string{} // unit ID → pilot ID
	for pid, uid := range crew {
		pilotIn[uid] = pid
	}
	byUnit := map[string]storage.AcesUnit{}
	for _, u := range units {
		byUnit[u.ID] = u
	}
	unitNames := map[string]string{}
	matched := acesMatchBattle(battle, op, func(id string) string { return byUnit[id].Unit })
	// The critical hits the players reported from MekBay's crit-roll dialog during this battle.
	reports, err := s.store.AcesCritReports(r.Context(), f.ID, op.OperationID)
	if err != nil {
		log.Printf("Aces sortie report: the critical hits reported: %v", err)
		reports = nil // the players say why, as for a unit deleted in MekBay
	}
	for _, id := range deployed {
		u, ok := byUnit[id]
		if !ok || u.Lost {
			continue
		}
		cu, _ := catalog.ByName(u.Unit)
		ru := acesReportUnit{ID: id, Name: catalog.DisplayName(cu), Model: cu.Model, Icon: catalog.IconURL(cu), HalfSize: aces.HalfSize(cu), Rearm: aces.NeedsRearm(cu),
			View: acesUnitView(cu), ASType: cu.ASType, Salvage: aces.SalvageTarget(cu.ASType), Pilot: pilotIn[id]}
		ru.View.Gunnery = mekbay.DefaultSkill // its crew's Skill on the row: an unnamed crew's, or its named pilot's
		for _, p := range pilots {
			if p.ID == ru.Pilot {
				ru.View.Gunnery, ru.View.Pilot = p.Skill(), p.Callsign
			}
		}
		if bu, ok := matched[id]; ok {
			d := mekbay.BattleASDamage(bu)
			ru.Damage = string(aces.DamageFromBattle(cu, d.Armor, d.Structure, d.Crits, d.Destroyed))
			ru.Detail = asDamageNote(d)
			switch {
			case d.CrewHits >= 2:
				ru.Crew = aces.CrewKilled
			case d.CrewHits == 1:
				ru.Crew = aces.CrewWounded
			}
		} else if read { // read, and not in it: removed there, for a critical hit MekBay doesn't record (the players say which)
			ru.Damage, ru.Detail, ru.Missing, ru.Removal = string(aces.DamageDestroyed), acesMissingNote, true, aces.RemovalReasons(cu)
			rep.Missing = append(rep.Missing, ru.Name)
		}
		// The critical hits reported from MekBay's dialog: the first that takes the unit out of play destroys it, its reason chosen; a Crew Stunned wounds
		// the crew of a unit that stays in play (two crew hits, or a destroyed unit's Crew Check, decide otherwise).
		stunned := false
		for _, cr := range reports {
			if cr.Unit != id {
				continue
			}
			if why := aces.CritRemoval(cr.Kind); why != "" && ru.Reported == "" {
				ru.Reported, ru.ReportedCrit, ru.Damage, ru.Removal = why, aces.CritLabel(cr.Kind), string(aces.DamageDestroyed), aces.RemovalReasons(cu)
				ru.Detail = aces.CritLabel(cr.Kind) + ", reported from MekBay"
			} else if cr.Kind == aces.CritCrewStunned {
				stunned = true
			}
		}
		if stunned && ru.Damage != string(aces.DamageDestroyed) && ru.Crew == "" {
			ru.Crew = aces.CrewWounded
			ru.Detail = strings.TrimPrefix(ru.Detail+"; Crew Stunned, reported from MekBay", "; ")
		}
		unitNames[id] = ru.Name
		rep.Units = append(rep.Units, ru)
	}
	for _, p := range pilots {
		if p.Fallen {
			continue
		}
		v := p.View()
		unit, played := crew[p.ID]
		rep.Pilots = append(rep.Pilots, acesReportPilot{ID: p.ID, Callsign: p.Callsign, Portrait: v.PortraitURL, TypeName: v.TypeName, Played: played,
			Unit: unitNames[unit], UnitID: unit, Wounded: p.Wounded, Card: acesDeployPilot{AcesPilotView: v, Rank: v.TypeName, Stats: acesDeployStats}})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(rep)
}

// plural is "s" unless n is 1.
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// acesSortieComplete is POST /api/aces/sortie/complete: the sortie in progress completed and logged, by the rulebook's After-Sortie Steps (pp.32-35):
//   - a sortie whose primary objective wasn't met (a book's first objective; a free-form force's "primary met") failed: only the loss is recorded (no income,
//     expenses, keywords or pilot SP, every unit as before), and it must be replayed;
//   - otherwise each destroyed unit's Salvage Check (truly destroyed: gone, not rearmed or repaired) and crew roll (fine, wounded or killed) are given;
//     income is the objectives' SP at the SP Earned %; expenses are reconnaissance and waypoints as entered, rearming every unit without ENE that took part and
//     wasn't truly destroyed, personnel (100 for each unnamed crew wounded or killed and each named pilot wounded, 150 for each named pilot recruited since), and repairs by damage level and size;
//   - the named pilots' shares come out of the earnings (aces.PilotShares: the sortie's cap, half for a pilot who sat out, none for one killed), and the MVP,
//     who took part and survived, earns 20 more from nowhere.
//
// The sortie number and name are the launch's, and who took part its plan; a book's sortie grants its keywords, its objectives' and its outcome's.
func (s *Server) acesSortieComplete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		forceReq
		PlayedOn   string      `json:"playedOn"`
		Objectives []int       `json:"objectives"` // a book's sortie: the objectives met, by index (one of its primaries, aces.Sortie.Primaries)
		Counts     map[int]int `json:"counts"`     // and, for an objective that counts, how many (by index); for one whose SP is the book's (SPFromBook), that SP
		Results    []int       `json:"results"`    // and what of its results happened (by index)
		Outcome    string      `json:"outcome"`    // a book's sortie with outcomes: the one that happened (a keyword ID)
		Keywords   []string    `json:"keywords"`   // a book's sortie: other keywords its outcome text grants (IDs from acesExtraKeywords)
		PrimaryMet bool        `json:"primaryMet"` // a free-form force's sortie: its primary objective met, its SP, the other objectives', and the outcome's SP cap
		Primary    int         `json:"primary"`
		Other      int         `json:"other"`
		Cap        int         `json:"cap"`
		Waypoints  int         `json:"waypoints"`
		Units      map[string]struct {
			Damage  string `json:"damage"`
			Lost    bool   `json:"lost"`    // failed its Salvage Check: truly destroyed
			Crew    string `json:"crew"`    // a destroyed unit's crew: fine, wounded or killed
			Removed string `json:"removed"` // removed from the battle in MekBay: why (aces.RemovalReasons)
		} `json:"units"`
		MVP string `json:"mvp"` // a pilot ID
	}
	pt, ok := s.acesRequest(w, r, &req)
	if !ok {
		return
	}
	var label, operation string
	s.acesEditThenDuringSortie(w, r, pt, req.Force, func(e *storage.AcesEdit) error {
		op := e.Force.Operation
		if op == nil {
			return acesProblem("There is no sortie in progress.")
		}
		operation = op.OperationID
		details := acesSortieDetails{PlayedOn: req.PlayedOn, Number: op.Number, Name: op.Name}
		in := acesSortieInput{log: aces.SortieLog{Recon: op.Recon, Waypoints: req.Waypoints}} // reconnaissance as entered when it started
		b, so := acesBookSortieOf(e.Force, op.Number)
		capSP := req.Cap
		if so != nil {
			capSP = so.PilotSPCap
			met := map[int]bool{}
			for _, i := range req.Objectives {
				if i < 0 || i >= len(so.Objectives) || met[i] {
					return acesProblem("Tick each objective you met once.")
				}
				met[i] = true
			}
			// An objective met but past its failing count (06: 8 destroyed buildings) isn't met: the sortie fails.
			for i := range met {
				if f := so.Objectives[i].FailsAt; f > 0 && req.Counts[i] >= f {
					delete(met, i)
				}
			}
			primaries := so.Primaries()
			primaryMet := 0
			for _, i := range primaries {
				if met[i] {
					primaryMet++
				}
			}
			if primaryMet > 1 {
				return acesProblem("Tick only the primary objective you met.")
			}
			details.Win = primaryMet == 1
			grants := slices.Clone(so.Grants)
			for i, r := range so.Recon {
				if op.Plan.Recon[i] > 0 {
					grants = append(grants, r.Grants...)
				}
			}
			for i, o := range so.Objectives {
				if !met[i] {
					continue
				}
				n, entered := req.Counts[i]
				if o.SPFromBook {
					if n < 0 || n > 9999 || (details.Win && !entered) {
						return acesProblem("Enter the SP your book gives for " + o.Label + ", a whole number from 0 to 9,999.")
					}
				} else if n < 0 || n > 999 || (o.Each == nil && n != 0) {
					return acesProblem("Count what an objective counts as a whole number from 0 up.")
				}
				if j := slices.IndexFunc(so.Objectives, func(x aces.Objective) bool { return x.Label == o.NotWith }); o.NotWith != "" && met[j] {
					return acesProblem(o.Label + " can't be met with " + o.NotWith + ".")
				}
				if limit := so.CountLimit(i, met); limit > 0 && n > limit {
					return acesProblem(fmt.Sprintf("Count at most %d for %s.", limit, o.Label))
				}
				// A failed sortie records no objectives, so what they count doesn't matter.
				if details.Win && o.NeedsCount && n == 0 {
					return acesProblem("Count at least one for " + o.Label + ", or untick it.")
				}
				if slices.Contains(primaries, i) {
					in.log.Primary += o.Earned(n)
				} else {
					in.log.Other += o.Earned(n)
				}
				grants = append(grants, o.Grants...)
			}
			done := map[int]bool{}
			for _, i := range req.Results {
				if i < 0 || i >= len(so.Results) || done[i] {
					return acesProblem("Tick each result once.")
				}
				if r := so.Results[i]; !so.AfterMet(r.After, op.Plan.Recon) {
					return acesProblem(fmt.Sprintf("%s needs the Reconnaissance option %s, which wasn't taken.", r.Label, r.After))
				}
				done[i] = true
				in.log.Other += so.Results[i].SP
				grants = append(grants, so.Results[i].Grants...)
				if so.Results[i].Salvage != "" {
					in.salvage = append(in.salvage, so.Results[i].Salvage)
				}
			}
			if details.Win && len(so.Outcomes) > 0 {
				if !slices.Contains(so.Outcomes, req.Outcome) {
					return acesProblem("Choose how the sortie ended.")
				}
				grants = append(grants, req.Outcome)
			}
			extra := acesExtraKeywords(b, e.Force)
			for _, k := range req.Keywords {
				if !slices.ContainsFunc(extra, func(x acesReportOutcome) bool { return x.ID == k }) {
					return acesProblem("A keyword ticked isn't one this sortie can grant.")
				}
				grants = append(grants, k)
			}
			// A plain keyword granted twice is held once; a counted one's grants all count.
			slices.Sort(grants)
			in.grants = slices.CompactFunc(grants, func(a, c string) bool { return a == c && !b.Counted(a) })
			names := make([]string, 0, len(in.grants))
			for _, k := range in.grants {
				names = append(names, b.KeywordName(k))
			}
			details.Keywords = strings.Join(names, ", ")
		} else {
			if req.Primary < 0 || req.Other < 0 || req.Cap < 0 {
				return acesProblem("The objectives' SP and the pilots' maximum are whole numbers from 0 up.")
			}
			details.Win, in.log.Primary, in.log.Other = req.PrimaryMet, req.Primary, req.Other
		}
		details, err := details.parse()
		if err != nil {
			return err
		}
		in.details = details
		// Failed: only the loss is recorded, as if the sortie never happened.
		if !details.Win {
			in.failed, in.log, in.grants, in.details.Keywords, in.salvage = true, aces.SortieLog{}, nil, "", nil
			label, err = applyAcesSortie(e, in)
			return err
		}
		// The units that took part: their damage, Salvage Checks and crews.
		deployed, crew := acesDeployed(op)
		pilotIn := map[string]string{}
		for pid, uid := range crew {
			pilotIn[uid] = pid
		}
		in.damage = map[string]string{}
		hurt := map[string]string{} // pilot ID → wounded or killed
		for id, u := range req.Units {
			if !slices.Contains(deployed, id) {
				return acesProblem("Only a unit that took part in the sortie can be reported on.")
			}
			dmg, err := aces.ParseDamage(u.Damage)
			if err != nil {
				return acesProblem("Choose each unit's damage from the list.")
			}
			if dmg != aces.DamageNone {
				in.damage[id] = u.Damage
			}
			crewResult := u.Crew
			// A unit removed in MekBay: its reason decides what its rolls can't (rulebook p.33). A crew-killing critical hit kills the crew; an Ammo hit
			// without CASE or a crash destroys it truly.
			if u.Removed != "" {
				ru, _ := e.Unit(id)
				cu, _ := catalog.ByName(ru.Unit)
				if dmg != aces.DamageDestroyed || !slices.ContainsFunc(aces.RemovalReasons(cu), func(r aces.RemovalReason) bool { return r.Value == u.Removed }) {
					return acesProblem("Choose why each removed unit was removed from the list.")
				}
				switch u.Removed {
				case aces.RemovedCrewCrit:
					crewResult = aces.CrewKilled
				case aces.RemovedAmmo, aces.RemovedCrash:
					u.Lost = true
				}
			}
			if dmg != aces.DamageDestroyed {
				if u.Lost {
					return acesProblem("Only a destroyed unit can be truly destroyed.")
				}
				// A unit that survived takes no Crew Check: its crew is as its critical hits left it, wounded by one crew hit (two would have destroyed it).
				if crewResult != aces.CrewWounded {
					crewResult = aces.CrewFine
				}
			}
			switch crewResult {
			case "", aces.CrewFine:
			case aces.CrewWounded, aces.CrewKilled:
				// An unnamed crew wounded or killed is replaced, a named pilot wounded is treated: 100 SP each. A named pilot killed costs nothing here.
				pid, named := pilotIn[id]
				if !named || crewResult == aces.CrewWounded {
					in.log.Wounded++
				}
				if named {
					hurt[pid] = crewResult
				}
			default:
				return acesProblem("Choose each destroyed unit's crew result from the list.")
			}
			if u.Lost {
				in.lost = append(in.lost, id)
			}
		}
		for _, id := range deployed {
			if u, ok := e.Unit(id); ok && !u.Lost && !slices.Contains(in.lost, id) {
				if cu, ok := catalog.ByName(u.Unit); ok && aces.NeedsRearm(cu) {
					in.log.Rearm++
				}
			}
		}
		// The pilots' shares, from the earnings, and the MVP.
		warchest := e.Force.Warchest()
		in.awardsFor = func(earnings int) ([]acesAward, error) {
			took, satOut, mvpOK := 0, 0, false
			for _, p := range e.Pilots {
				if p.Fallen {
					continue
				}
				_, played := crew[p.ID]
				switch {
				case played && hurt[p.ID] == aces.CrewKilled:
				case played:
					took++
					mvpOK = mvpOK || p.ID == req.MVP
				default:
					satOut++
				}
			}
			if took > 0 && !mvpOK {
				return nil, acesProblem("Choose the sortie's MVP: a named pilot who took part and survived.")
			}
			full, half := aces.PilotShares(earnings, warchest+earnings, capSP, took, satOut)
			var out []acesAward
			for _, p := range e.Pilots {
				if p.Fallen {
					continue
				}
				_, played := crew[p.ID]
				a := acesAward{Pilot: p.ID, Played: played, Wounded: hurt[p.ID] == aces.CrewWounded, Killed: hurt[p.ID] == aces.CrewKilled}
				switch {
				case a.Killed:
				case played:
					a.SP, a.MVP = full, p.ID == req.MVP
				default:
					a.SP = half
				}
				out = append(out, a)
			}
			return out, nil
		}
		label, err = applyAcesSortie(e, in)
		return err
	}, func() {
		s.recordCheckpoint(r.Context(), pt.ID, storage.AcesCampaign(req.Force), label)
		// Once the sortie is logged nothing refers to its battle any more, so it is deleted in MekBay, as a completed Classic battle is.
		s.cleanUpInBackground(currentSeed(r), []string{operation})
	})
}

// acesSortieStatus is GET /api/aces/sortie/status?force=<id>: how the sortie in progress stands, as Classic's battle status (GET /api/battle/status) says it,
// so the Operation view draws it the same way: the table's link and each player's units, their named pilots in them and each unit's damage as MekBay shows
// it (armor, structure, crippled or destroyed, by the sortie log's levels).
func (s *Server) acesSortieStatus(w http.ResponseWriter, r *http.Request) {
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	pt := playthroughID(seed)
	f, units, pilots, err := s.store.AcesForce(r.Context(), pt, r.URL.Query().Get("force"))
	if errors.Is(err, storage.ErrAcesForceNotFound) {
		http.Error(w, "That force is not yours, or no longer exists.", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not load the force", http.StatusInternalServerError)
		return
	}
	op := f.Operation
	if op == nil {
		http.Error(w, "There is no sortie in progress.", http.StatusNotFound)
		return
	}
	account := mekbay.AccountUID(seed, mekbay.SlotHangar)
	battle, err := s.mekbay.ReadBattleUnits(r.Context(), account, op.OperationID, nil)
	if err != nil {
		log.Printf("read the Aces sortie's status: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	link, err := s.mekbayLink(r, pt, acesLinkCampaign(f.ID), tableLabel, account, url.Values{"operation": {op.OperationID}})
	if err != nil {
		http.Error(w, "could not make the link", http.StatusInternalServerError)
		return
	}
	out := battleStatusResponse{URL: link, Operation: op.OperationID, Forces: acesBaselineForces(f, units, pilots), UpdatedAt: time.Now().Unix()}
	design := map[string]string{}
	for _, u := range units {
		design[u.ID] = u.Unit
	}
	matched := acesMatchBattle(battle, op, func(id string) string { return design[id] })
	reports, err := s.store.AcesCritReports(r.Context(), f.ID, op.OperationID)
	if err != nil {
		log.Printf("Aces sortie status: the critical hits reported: %v", err)
	}
	outBy := map[string]string{} // unit → the reported critical hit that took it out of play
	for _, cr := range reports {
		if aces.CritRemoval(cr.Kind) != "" && outBy[cr.Unit] == "" {
			outBy[cr.Unit] = aces.CritLabel(cr.Kind)
		}
	}
	for _, sf := range out.Forces {
		for k, v := range sf.Units {
			if crit := outBy[v.ID]; crit != "" {
				// Out of play by a reported critical hit, whether or not it was deleted in MekBay: destroyed, the reason already known.
				v.Condition, v.Damaged, v.Destroyed, v.ConditionNote = string(aces.DamageDestroyed), true, true, crit+": reported from MekBay"
				sf.Units[k] = v
				continue
			}
			bu, ok := matched[v.ID]
			if !ok {
				// Deleted from the battle in MekBay: it counts as destroyed. (Units added there are left out: only the sortie's own are shown.)
				v.Condition, v.Damaged, v.Destroyed, v.ConditionNote = string(aces.DamageDestroyed), true, true, acesMissingNote
				sf.Units[k] = v
				out.Missing = append(out.Missing, v.Name)
				continue
			}
			cu, _ := catalog.ByName(v.Unit)
			d := mekbay.BattleASDamage(bu)
			level := aces.DamageFromBattle(cu, d.Armor, d.Structure, d.Crits, d.Destroyed)
			v.Condition, v.Damaged, v.Destroyed, v.ConditionNote = string(level), level != aces.DamageNone, level == aces.DamageDestroyed, asDamageNote(d)
			sf.Units[k] = v
		}
	}
	for _, cr := range reports {
		out.Crits = append(out.Crits, statusCrit{Unit: cr.Unit, Name: acesUnitNameOf(design[cr.Unit]), Kind: cr.Kind, Label: aces.CritLabel(cr.Kind)})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// acesCritWithdraw is POST /api/aces/sortie/crit/withdraw (form: force, unit, kind): a critical hit reported from MekBay's dialog by mistake taken back,
// from the sortie in progress.
func (s *Server) acesCritWithdraw(w http.ResponseWriter, r *http.Request) {
	pt, ok := s.acesFormRequest(w, r)
	if !ok {
		return
	}
	unit, kind := r.PostFormValue("unit"), r.PostFormValue("kind")
	var name, removed string
	err := s.store.EditAcesForce(r.Context(), pt.ID, r.PostFormValue("force"), func(e *storage.AcesEdit) error {
		if e.Force.Operation == nil {
			return errNoAcesSortie
		}
		if u, ok := e.Unit(unit); ok {
			name = acesUnitNameOf(u.Unit)
		}
		var err error
		if removed, err = e.WithdrawCritReport(unit, kind); err != nil {
			return err
		}
		return e.Log(storage.HistoryMission, "Withdrew the "+aces.CritLabel(kind)+" reported from MekBay for "+name+".", 0)
	})
	switch {
	case errors.Is(err, storage.ErrAcesForceNotFound):
		http.Error(w, "That force is not yours, or no longer exists.", http.StatusNotFound)
	case errors.Is(err, errNoAcesSortie):
		http.Error(w, "There is no sortie in progress.", http.StatusConflict)
	case err != nil:
		log.Printf("withdraw a reported critical hit: %v", err)
		http.Error(w, "could not withdraw the critical hit", http.StatusInternalServerError)
	case removed != "":
		// The report had taken the unit out of its battle force in MekBay: it goes back (the open page shows it again).
		if err := s.mekbay.RestoreBattleUnit(r.Context(), mekbay.AccountUID(currentSeed(r), mekbay.SlotHangar), json.RawMessage(removed)); err != nil {
			log.Printf("withdraw a reported critical hit: put the unit back in MekBay: %v", err)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "Withdrawn, but "+name+" couldn't be put back in its force in MekBay: add it again there.")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// acesMatchBattle pairs a sortie's units (roster IDs) with their units in its battle (ReadBattleUnits' units): by roster ID, which every unit is launched
// with. A sortie launched before units carried their roster IDs (none of its units' IDs is in the battle) is matched by place instead, in each player's force
// in the order the plan built it, checked by design: the unit at a unit's place if it is the same design, else the first of that design not yet taken. A
// unit the players added there takes no one's place, and one they deleted is left unmatched: it was deleted (acesMissingNote). design gives a roster unit's
// design (its catalog name).
func acesMatchBattle(battle map[string]map[string]any, op *storage.AcesOperation, design func(id string) string) map[string]map[string]any {
	out := map[string]map[string]any{}
	legacy := true
	for _, p := range op.Plan.Players {
		for _, id := range p.Units {
			if bu, ok := battle[id]; ok {
				out[id], legacy = bu, false
			}
		}
	}
	if !legacy {
		return out
	}
	for _, p := range op.Plan.Players {
		if p.Instance == "" {
			continue
		}
		force := mekbay.BattleForceUnits(battle, p.Instance)
		taken := make([]bool, len(force))
		for k, id := range p.Units {
			want := design(id)
			at := -1
			if k < len(force) && !taken[k] && mekbay.BattleUnitDesign(force[k]) == want {
				at = k
			} else {
				for n, bu := range force {
					if !taken[n] && mekbay.BattleUnitDesign(bu) == want {
						at = n
						break
					}
				}
			}
			if at >= 0 {
				taken[at], out[id] = true, force[at]
			}
		}
	}
	return out
}

// acesMissingNote is what a unit the players removed from the sortie's battle in MekBay shows. The critical hits that destroy a unit outright record nothing
// on MekBay's card (a 'Mech's Unit Destroyed, a vehicle's Crew Killed, an Ammo hit without CASE): it says to remove the unit, so the players remove it from
// the force, and completing the sortie asks which happened (aces.RemovalReasons).
const acesMissingNote = "Removed from the battle in MekBay: destroyed; say why when completing the sortie"

// acesBaselineForces are a sortie's players' forces as its plan deployed them, from the roster: each unit with its named pilot, undamaged. The Operation
// view paints them at once (the page embeds them) and applies MekBay's reads over them; the status endpoint is the same with each unit's damage.
func acesBaselineForces(f storage.AcesForce, units []storage.AcesUnit, pilots []pilot.AcesPilot) []statusForce {
	out := []statusForce{}
	op := f.Operation
	if op == nil {
		return out
	}
	byUnit := map[string]storage.AcesUnit{}
	for _, u := range units {
		byUnit[u.ID] = u
	}
	callsign, skill := map[string]string{}, map[string]int{}
	for _, p := range pilots {
		callsign[p.ID], skill[p.ID] = p.Callsign, p.Skill()
	}
	for i, p := range op.Plan.Players {
		name := f.Name
		if len(op.Plan.Players) > 1 {
			name = fmt.Sprintf("%s - Player %d", f.Name, i+1)
		}
		sf := statusForce{Name: name, Alignment: "friendly", Units: []hangarUnitView{}}
		for _, id := range p.Units {
			u, ok := byUnit[id]
			if !ok {
				continue
			}
			cu, _ := catalog.ByName(u.Unit)
			v := acesUnitView(cu)
			v.ID, v.Pilot, v.Gunnery = id, callsign[p.Crew[id]], mekbay.DefaultSkill // a Skill 4 crew, as MekBay built it; a named pilot shows on their card
			if pid, ok := p.Crew[id]; ok {
				v.Gunnery = skill[pid]
			}
			sf.Units = append(sf.Units, v)
		}
		out = append(out, sf)
	}
	return out
}

// asDamageNote says what an Alpha Strike unit took, e.g. "3 armor, 1 structure lost, 1 critical hit" ("" for nothing).
func asDamageNote(d mekbay.ASDamage) string {
	var took []string
	if d.Armor > 0 {
		took = append(took, fmt.Sprintf("%d armor", d.Armor))
	}
	if d.Structure > 0 {
		took = append(took, fmt.Sprintf("%d structure", d.Structure))
	}
	note := ""
	if len(took) > 0 {
		note = strings.Join(took, ", ") + " lost"
	}
	if d.Crits > 0 {
		note = strings.TrimPrefix(note+fmt.Sprintf(", %d critical hit%s", d.Crits, plural(d.Crits)), ", ")
	}
	if d.CrewHits > 0 {
		note += fmt.Sprintf(" (%d to the crew)", d.CrewHits)
	}
	return note
}

// acesUnitNameOf names a roster unit by its MekBay name (its design, or the name itself when the catalog has no such unit).
func acesUnitNameOf(name string) string {
	if cu, ok := catalog.ByName(name); ok {
		return acesUnitName(cu)
	}
	return name
}
