package site

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// A Hot Spots command's Scrapyard (hotspots/scrapyard.go): the month's wreck, shown in the market dialog beside the place's market, bought once a month at
// half its BV; a Destroyed or Crippled one joins the hangar so, a Nearly Impossible one is recovered (or lost) as the next month begins.

// scrapView is the month's wreck for the market dialog.
type scrapView struct {
	Rolls     [3]int         `json:"rolls"` // the 2D6 rolls: class, 'Mech, condition
	Class     string         `json:"class"`
	Unit      hangarUnitView `json:"unit"`
	Condition string         `json:"condition"` // nearly, destroyed, crippled
	Price     int            `json:"price"`
	Bought    bool           `json:"bought"`            // this month's bought already
	Pending   string         `json:"pending,omitempty"` // a Nearly Impossible wreck bought last month, waiting for its roll as the next month begins
	Source    string         `json:"source"`
	Own       bool           `json:"own,omitempty"`      // drawn from the command's collection, in the class the book rolled, instead of from the book's table
	Replaces  string         `json:"replaces,omitempty"` // the wreck the table rolled, when it isn't in the collection of miniatures and this stands in for it
}

// scrapSeed is the seed of a command's wreck in a month.
func scrapSeed(playthroughID string, c *content.Campaign, month int) uint64 {
	return hotspots.Seed(playthroughID, c.Key, "scrapyard", strconv.Itoa(month))
}

// scrapOffer is a command's wreck in a month.
func scrapOffer(playthroughID string, c *content.Campaign, month int, st storage.ScrapState, sw *swapper) (hotspots.Scrap, scrapView) {
	sc := hotspots.RollScrapyard(scrapSeed(playthroughID, c, month))
	was, own := "", false
	sc.Unit, was, own = sw.Scrap(sc.Unit, sc.Class, scrapSeed(playthroughID, c, month))
	u, _ := catalog.ByName(sc.Unit)
	v := scrapView{Rolls: [3]int{sc.ClassRoll, sc.UnitRoll, sc.ConditionRoll}, Class: sc.Class, Unit: catalogUnitView(u), Condition: string(sc.Condition),
		Price: hotspots.ScrapPrice(u.BV), Bought: st.Month == month, Source: hotspots.ScrapSource, Replaces: replacedName(was), Own: own}
	if st.Pending != "" {
		if p, ok := catalog.ByName(st.Pending); ok {
			v.Pending = catalog.DisplayName(p)
		}
	}
	return sc, v
}

// buyScrap is POST /api/hotspots/scrapyard/buy: the command buys this month's wreck at half its BV.
func (s *Server) buyScrap(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	if run.InDebt() {
		http.Error(w, inDebtMessage, http.StatusConflict)
		return
	}
	month := run.Month
	if month == 0 {
		month = c.StartMonth
	}
	sw := s.marketSwapper(r.Context(), pt.ID, c, run, month)
	sc, v := scrapOffer(pt.ID, c, month, storage.ScrapState{}, sw)
	s.saveSwaps(r.Context(), pt.ID, c, month, sw)
	name := v.Unit.Name
	if v.Unit.Model != "" {
		name += " " + v.Unit.Model
	}
	buy := &storage.MarketBuy{Month: month, Scrap: &storage.ScrapBuy{}}
	nearly := sc.Condition == hotspots.ScrapNearlyImpossible
	if nearly {
		buy.Scrap.Pending = sc.Unit
	}
	warchest, _, ok := s.changeHangarBuying(w, r, pt, c, buy, func(force map[string]any, _ mekbay.HangarForce) (int, string, error) {
		if nearly {
			return -v.Price, fmt.Sprintf("Bought the wreck of a %s from the Scrapyard for %s SP: nearly beyond repair, its fate is known next month.", name, format.Commas(v.Price)), nil
		}
		row, err := mekbay.WreckUnit(sc.Unit, sc.Condition == hotspots.ScrapDestroyed)
		if err == nil {
			_, err = mekbay.AddSalvage(force, row, time.Now())
		}
		if err != nil {
			return 0, "", err
		}
		return -v.Price, fmt.Sprintf("Bought a %s from the Scrapyard for %s SP, %s.", name, format.Commas(v.Price), map[bool]string{true: "destroyed", false: "crippled"}[sc.Condition == hotspots.ScrapDestroyed]), nil
	})
	if ok {
		writeCharge(w, v.Price, warchest)
	}
}

// recoverScrap settles a Nearly Impossible wreck bought before month as the command moves into it: its 1D6 saves it (it joins the hangar destroyed) or not
// (the money is lost). It answers the history line, "" when none was waiting.
func (s *Server) recoverScrap(r *http.Request, pt storage.Playthrough, c *content.Campaign, month int) (string, error) {
	st, err := s.store.HotSpots(r.Context(), pt.ID, c.Key)
	if err != nil || st.Scrap.Pending == "" || st.Scrap.Since >= month {
		return "", err
	}
	roll, saved := hotspots.ScrapRecovery(hotspots.Seed(pt.ID, c.Key, "scrapyard-recovery", strconv.Itoa(st.Scrap.Since)))
	var edit storage.HangarEdit
	if saved {
		edit = func(force map[string]any) (int, error) {
			if err := mekbay.UpgradeHangar(force); err != nil {
				return 0, err
			}
			row, err := mekbay.WreckUnit(st.Scrap.Pending, true)
			if err == nil {
				_, err = mekbay.AddSalvage(force, row, time.Now())
			}
			return 0, err
		}
	}
	design, err := s.store.RecoverScrap(r.Context(), pt.ID, c.Key, edit)
	if err != nil || design == "" {
		return "", err
	}
	name := design
	if u, ok := catalog.ByName(design); ok {
		name = catalog.DisplayName(u)
	}
	if saved {
		return fmt.Sprintf("The Scrapyard's %s was saved (rolled %d): it joins the hangar, destroyed.", name, roll), nil
	}
	return fmt.Sprintf("The Scrapyard's %s was beyond saving (rolled %d): the money is lost.", name, roll), nil
}
