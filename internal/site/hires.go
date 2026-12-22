package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hangar"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// A hot spot's temporary hires (Hot Spots: Draconis Reach pp. 30, 32, 35; HotSpots.md hires:). Prepare track takes them for the track (a group whole); they
// are built into the allies' force on the players' side, each with their own pilot, their BV taken off the track's limit and each counting as one of its 4
// named pilots; the players' own units must stay under 2,000 BV a Scale to take them, unless they were taken in an earlier track of the contract (the
// hot spots' "from then on"). Complete track pays them and the command pays their repairs and losses; End contract may keep one who saw a successful track.

// hireGroup is the allies' group the hires are built in.
const hireGroup = "Temporary hires"

// HireCapPerScale is the BV a Scale the players' own units must stay under to take temporary hires (p. 30: two-thirds of the track's 3,000).
const HireCapPerScale = 2000

// contractHires are the hires a contract's side may take: its hot spot's for the contract's letter, or either.
func contractHires(c *content.Campaign, ct storage.Contract) []content.Hire {
	h, hc, ok := c.HotSpotContractByID(ct.Offer)
	if !ok {
		return nil
	}
	return h.HiresFor(hc.Letter())
}

// pickHires reads the hires a track takes from their ids, each a contract's: a group's one brings the whole group. ok is false for an id the contract
// doesn't offer.
func pickHires(c *content.Campaign, ct storage.Contract, ids []string) ([]content.Hire, bool) {
	offered := contractHires(c, ct)
	want := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		i := slices.IndexFunc(offered, func(h content.Hire) bool { return h.ID == id })
		if i < 0 {
			return nil, false
		}
		want[id] = true
		if g := offered[i].Group; g != "" {
			for _, o := range offered {
				if o.Group == g {
					want[o.ID] = true
				}
			}
		}
	}
	var out []content.Hire
	for _, o := range offered {
		if want[o.ID] {
			out = append(out, o)
		}
	}
	return out, true
}

// trackHires are a track's hires, as its contract offers them.
func trackHires(c *content.Campaign, ct storage.Contract, t storage.Track) []content.Hire {
	hs, _ := pickHires(c, ct, t.Hires)
	return hs
}

// hireBV is a hire's unit's BV.
func hireBV(h content.Hire) int {
	u, _ := catalog.ByName(h.Unit)
	return u.BV
}

// hireUnitName is a hire's unit as players know it.
func hireUnitName(h content.Hire) string {
	if u, ok := catalog.ByName(h.Unit); ok {
		return catalog.DisplayName(u)
	}
	return h.Unit
}

// hireScenario adds a planned track's hires to its scenario: built into the allies, their BV off its limit, and the cap the players' own units must stay
// under unless hires were taken in an earlier track of the contract.
func hireScenario(sc *content.Scenario, c *content.Campaign, ct storage.Contract, t storage.Track, all []storage.Track) {
	hires := trackHires(c, ct, t)
	if len(hires) == 0 {
		return
	}
	for _, h := range hires {
		sc.TrackHires = append(sc.TrackHires, content.BriefUnit{Group: hireGroup, Unit: h.Unit, Gunnery: h.Gunnery, Piloting: h.Piloting, Pilot: h.Name, Edge: h.EdgeTokens()})
		if sc.BVLimit > 0 {
			sc.BVLimit = max(sc.BVLimit-hireBV(h), 0)
		}
	}
	sc.HireCap = HireCapPerScale * t.Scale
	for _, o := range all {
		if o.Seq == t.Seq && o.Num < t.Num && len(o.Hires) > 0 {
			sc.HireCap = 0
		}
	}
}

// trackPilots is the most named pilots of the command's own a track takes: 4, less its hires (each one of them).
func trackPilots(sc *content.Scenario) int { return max(hotspots.MaxTrackPilots-len(sc.TrackHires), 0) }

// hirePayText is a hire's price: "50 SP a track, +50 SP per unit destroyed".
func hirePayText(h content.Hire) string {
	parts := []string{format.Commas(h.Pay) + " SP a track"}
	if h.PerKill > 0 {
		parts = append(parts, fmt.Sprintf("+%s SP per unit destroyed", format.Commas(h.PerKill)))
	} else if h.PerKill < 0 {
		parts = append(parts, fmt.Sprintf("−%s SP per unit destroyed", format.Commas(-h.PerKill)))
	}
	if h.Internal > 0 {
		parts = append(parts, fmt.Sprintf("+%s SP if their unit takes internal damage in more than one location", format.Commas(h.Internal)))
	}
	if h.Success > 0 {
		parts = append(parts, fmt.Sprintf("+%s SP for a successful track", format.Commas(h.Success)))
	}
	if h.Failure > 0 {
		parts = append(parts, fmt.Sprintf("+%s SP for an unsuccessful track", format.Commas(h.Failure)))
	}
	if h.Rearm {
		parts = append(parts, "and their rearming")
	}
	return strings.Join(parts, ", ")
}

// hireView is a hire as the contract card's Prepare track and the track page show them.
type hireView struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Unit      string   `json:"unit"`
	BV        int      `json:"bv"`
	Gunnery   int      `json:"gunnery"`
	Piloting  int      `json:"piloting"`
	Edge      int      `json:"edge"`
	Abilities []string `json:"abilities,omitempty"`
	Pay       string   `json:"pay"`
	Group     string   `json:"group,omitempty"`
	Note      string   `json:"note,omitempty"`
}

func viewHire(h content.Hire) hireView {
	v := hireView{ID: h.ID, Name: h.Name, Unit: hireUnitName(h), BV: hireBV(h), Gunnery: h.Gunnery, Piloting: h.Piloting, Edge: h.EdgeTokens(), Pay: hirePayText(h),
		Group: h.Group, Note: h.Note}
	if h.Group != "" && h.Pay == 0 {
		v.Pay = "hired with the group"
	}
	for _, a := range h.Abilities {
		if ab, ok := pilot.AbilityByID(a); ok {
			v.Abilities = append(v.Abilities, ab.Name)
		}
	}
	return v
}

// hireLine is a hire on the track page: "Nondy Pritchard, Cougar Prime (4/4), 2 Edge: 100 SP a track".
func hireLine(h content.Hire) string {
	return fmt.Sprintf("%s, %s (%d/%d), %d Edge: %s", h.Name, hireUnitName(h), h.Gunnery, h.Piloting, h.EdgeTokens(), hirePayText(h))
}

// trackHireView is a hire as Complete track reports them: how they came out of the battle and what the command owes them. Pay, KillPay, InternalPay,
// SuccessPay and FailurePay are the terms (KillPay per unit destroyed, asked for in the dialog); Repair, Heal and Rearm what their unit and pilot cost.
type trackHireView struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Unit        string `json:"unit"`
	Condition   string `json:"condition"`
	Missing     bool   `json:"missing,omitempty"` // removed from the battle in MekBay: lost
	Killed      bool   `json:"killed,omitempty"`
	Wounds      int    `json:"wounds,omitempty"`
	Internal    bool   `json:"internal,omitempty"` // internal damage in more than one location
	Pay         int    `json:"pay"`
	KillPay     int    `json:"killPay,omitempty"`
	InternalPay int    `json:"internalPay,omitempty"`
	SuccessPay  int    `json:"successPay,omitempty"`
	FailurePay  int    `json:"failurePay,omitempty"`
	Repair      int    `json:"repair"`
	RepairNote  string `json:"repairNote,omitempty"`
	Heal        int    `json:"heal,omitempty"`
	Rearm       int    `json:"rearm,omitempty"`
}

// healPerWound is what healing a MechWarrior costs a wound box (the SP Activity Cost Table, p. 33).
const healPerWound = 30

// hireReports read a track's hires out of its battle: the allies' force, each hire's unit found by its pilot's name. Repairs are the highest level their
// damage needs (half for a vehicle), less the contract's support; a unit truly destroyed or removed from the battle is replaced at its BV (p. 30: "a lost
// unit is replaced with one of the same type"); healing is 30 SP a wound; a hire killed costs nothing more (the book prices no loss of a pilot).
func hireReports(hires []content.Hire, allies *mekbay.HangarForce, support hotspots.SupportRights) []trackHireView {
	out := []trackHireView{}
	for _, h := range hires {
		v := trackHireView{ID: h.ID, Name: h.Name, Unit: hireUnitName(h), Pay: h.Pay, KillPay: h.PerKill, SuccessPay: h.Success, FailurePay: h.Failure}
		cat, _ := catalog.ByName(h.Unit)
		var hu *mekbay.HangarUnit
		if allies != nil {
			for i := range allies.Units {
				if strings.EqualFold(strings.TrimSpace(allies.Units[i].Pilot), h.Name) {
					hu = &allies.Units[i]
					break
				}
			}
		}
		if hu == nil {
			v.Missing, v.Condition = true, string(mekbay.CondTruly)
			v.Repair, v.RepairNote = cat.BV, "lost: replaced at its BV"
			out = append(out, v)
			continue
		}
		cond, _ := mekbay.ConditionOf(*hu, cat.Tons, cat.Engine)
		v.Condition = string(cond)
		v.Killed = hu.PilotKilled() || hu.CrewHits >= 6
		if !v.Killed {
			v.Wounds = min(hu.CrewHits, 5)
			v.Heal = healPerWound * v.Wounds
		}
		hurt := 0
		for _, l := range hu.Locations {
			if l.Internal > 0 {
				hurt++
			}
		}
		if v.Internal = hurt > 1; v.Internal {
			v.InternalPay = h.Internal
		}
		switch opts := hangar.RepairOptions(*hu, cond, cat.Tons); {
		case cond == mekbay.CondTruly:
			v.Repair, v.RepairNote = cat.BV, "truly destroyed: replaced at its BV"
		case len(opts) > 0:
			level := opts[len(opts)-1]
			cost := hangar.RepairCost(level, cat.Tons, cat.TechBase)
			if cat.Type != "Mek" {
				cost = (cost + 1) / 2
			}
			v.Repair = cost - support.Covers(cost)
			v.RepairNote = "repair: " + level
		}
		if h.Rearm && cond != mekbay.CondTruly {
			cost := hangar.RearmCost(hu.AmmoBins)
			v.Rearm = cost - support.Covers(cost)
		}
		out = append(out, v)
	}
	return out
}

// hireOwed is what a hire's track costs the command, by its outcome and the units the hire destroyed (a refund per kill can't take it below nothing).
func hireOwed(v trackHireView, result string, kills int) int {
	pay := v.Pay + v.InternalPay + max(kills, 0)*v.KillPay
	if hotspots.Succeeded(result) {
		pay += v.SuccessPay
	} else {
		pay += v.FailurePay
	}
	return max(pay, 0) + v.Repair + v.Heal + v.Rearm
}

// keepView is a temporary hire the command may keep now: the contract just ended saw a successful track with them (p. 32).
type keepView struct {
	Seq      int    `json:"seq"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Unit     string `json:"unit"`
	Price    int    `json:"price"`
	UnitOnly bool   `json:"unitOnly,omitempty"`
	Note     string `json:"note,omitempty"`
}

// hirePlace is where keeping a hire is recorded in the market's kept purchases: once per contract and hire.
func hirePlace(seq int, id string) string { return fmt.Sprintf("hire:%d:%s", seq, id) }

// keepable are the hires a command may keep: between contracts, from the contract it last ended, those with a successful track who weren't killed (a unit
// only, killed or not) and aren't kept yet.
func keepable(c *content.Campaign, st storage.HotSpotsState) []keepView {
	if a := st.Active(); a != nil && a.Active() {
		return nil
	}
	var last *storage.Contract
	for i := range st.Contracts {
		if last == nil || st.Contracts[i].Seq > last.Seq {
			last = &st.Contracts[i]
		}
	}
	if last == nil {
		return nil
	}
	ok := map[string]bool{}
	for _, t := range st.Tracks {
		if t.Seq != last.Seq || t.Status != storage.TrackCompleted {
			continue
		}
		var res trackResult
		if json.Unmarshal([]byte(t.Result), &res) != nil {
			continue
		}
		for _, h := range res.Hires {
			if h.Success {
				ok[h.ID] = ok[h.ID] || !h.Killed // fought a successful track; alive after one of them
			}
		}
	}
	var out []keepView
	for _, h := range contractHires(c, *last) {
		alive, fought := ok[h.ID]
		if !fought || !alive && !h.UnitOnly || st.Market.HasKept(hirePlace(last.Seq, h.ID), 0) {
			continue
		}
		price, can := h.KeepPrice(hireBV(h))
		if !can {
			continue
		}
		out = append(out, keepView{Seq: last.Seq, ID: h.ID, Name: h.Name, Unit: hireUnitName(h), Price: price, UnitOnly: h.UnitOnly, Note: h.Note})
	}
	return out
}

// keepHire is POST /api/hotspots/hire/keep (contract, hire): hires a temporary hire permanently. Their unit joins the hangar and, unless it is a unit only,
// they join the named pilots with the SP their skills, Edge and abilities need (pilot.AllocationFor; p. 35), paid from the warchest at the contract's price
// or half the unit's BV.
func (s *Server) keepHire(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	if run.InDebt() {
		http.Error(w, inDebtMessage, http.StatusConflict)
		return
	}
	ctx := r.Context()
	st, err := s.store.HotSpots(ctx, pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return
	}
	id := r.PostFormValue("hire")
	var kv *keepView
	for _, k := range keepable(c, st) {
		if k.ID == id && strconv.Itoa(k.Seq) == r.PostFormValue("contract") {
			kv = &k
		}
	}
	if kv == nil {
		http.Error(w, "That temporary hire can't be kept: only one who saw a successful track of the contract just ended, once.", http.StatusConflict)
		return
	}
	ct, _ := contractOf(st, kv.Seq)
	var h content.Hire
	for _, x := range contractHires(c, ct) {
		if x.ID == id {
			h = x
		}
	}
	if kv.Price > run.Warchest {
		http.Error(w, fmt.Sprintf("Keeping %s costs %s SP and the warchest has %s SP.", h.Name, format.Commas(kv.Price), format.Commas(run.Warchest)), http.StatusConflict)
		return
	}
	var np pilot.NamedPilot
	if !h.UnitOnly {
		alloc, _ := pilot.AllocationFor(h.Gunnery, h.Piloting, h.EdgeTokens(), len(h.Abilities))
		total := alloc.Gunnery + alloc.Piloting + alloc.EdgeTokens + alloc.EdgeAbilities
		np, err = s.store.AddPilotWithRank(ctx, pt.ID, c.Key, h.Name, "", c.RecruitRank(), alloc, total, c.PilotLimit())
		switch {
		case errors.Is(err, pilot.ErrPilotLimit):
			http.Error(w, fmt.Sprintf("The command has the most named pilots it may have (%d).", c.PilotLimit()), http.StatusConflict)
			return
		case errors.Is(err, storage.ErrNameTaken):
			http.Error(w, "Another pilot already has the name "+h.Name+".", http.StatusConflict)
			return
		case err != nil:
			http.Error(w, "could not add the pilot", http.StatusInternalServerError)
			return
		}
		if len(h.Abilities) > 0 {
			if err := s.store.LearnAbilities(ctx, pt.ID, c.Key, np.ID, h.Abilities); err != nil {
				log.Printf("keep hire %s: learn abilities: %v", h.ID, err)
			}
		}
	}
	buy := &storage.MarketBuy{Month: run.Month, Place: hirePlace(kv.Seq, h.ID), Offers: []int{0}, Kept: true}
	history := fmt.Sprintf("Hired %s permanently after %s, with their %s, for %s SP.", h.Name, ct.Name, kv.Unit, format.Commas(kv.Price))
	if h.UnitOnly {
		history = fmt.Sprintf("Kept the %s after %s for %s SP.", kv.Unit, ct.Name, format.Commas(kv.Price))
	}
	_, _, done := s.changeHangarBuying(w, r, pt, c, buy, func(force map[string]any, _ mekbay.HangarForce) (int, string, error) {
		if err := mekbay.AddUnitsToForce(force, []string{h.Unit}, time.Now()); err != nil {
			return 0, "", hangarError{http.StatusBadRequest, err.Error()}
		}
		return -kv.Price, history, nil
	})
	if !done && np.ID != "" {
		if err := s.store.DeletePilot(context.WithoutCancel(ctx), pt.ID, c.Key, np.ID); err != nil {
			log.Printf("keep hire %s: remove the pilot again: %v", h.ID, err)
		}
		return
	}
	if done {
		w.WriteHeader(http.StatusNoContent)
	}
}
