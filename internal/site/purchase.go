package site

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hangar"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// Buying new units for the hangar. The price is the unit's base BV in SP (this campaign counts BV as SP, Hot Spots: Draconis Reach, SP Activity
// Cost Table: Purchase Unit = Battle Value). A purchase adds each unit, undamaged and with a standard 4/5 pilot, to the "Hangar" group of the
// campaign's hangar, and is paid from the warchest.

// purchaseUnits is POST /api/hangar/purchase: buy the units named by repeated `unit` fields (a Hot Spots command: by repeated `offer` fields, from its month's
// market, market.go), paid from the warchest at their base BV, and add them to the hangar, both in one transaction.
func (s *Server) purchaseUnits(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.runRequest(w, r)
	if !ok {
		return
	}
	ids := r.PostForm["unit"]
	var buy *storage.MarketBuy
	var cost int
	if c.HotSpots() { // a Hot Spots command buys only from this month's market, by offer, at the market's prices
		if buy, ids, cost, ok = s.marketPurchase(w, r, pt, c, run); !ok {
			return
		}
	} else {
		var err error
		if cost, err = hangar.PurchaseCost(ids); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if u, ok := catalog.ByName(id); ok {
			names = append(names, catalog.DisplayName(u))
		}
	}
	history := fmt.Sprintf("Bought %s for %s SP.", strings.Join(names, ", "), format.Commas(cost))
	warchest, _, ok := s.changeHangarBuying(w, r, pt, c, buy, func(force map[string]any, _ mekbay.HangarForce) (int, string, error) {
		if err := mekbay.AddUnitsToForce(force, ids, time.Now()); err != nil {
			return 0, "", hangarError{http.StatusBadRequest, err.Error()}
		}
		return -cost, history, nil
	})
	if ok {
		writeCharge(w, cost, warchest)
	}
}

// marketPurchase reads a Hot Spots command's purchase (repeated offer fields: their places in this month's market, or with place, in a market after a track)
// into the units it buys, their price and the record of it; unit fields are refused, as are offers not for sale or bought already.
func (s *Server) marketPurchase(w http.ResponseWriter, r *http.Request, pt storage.Playthrough, c *content.Campaign, run storage.CampaignRun) (*storage.MarketBuy, []string, int, bool) {
	if run.InDebt() {
		http.Error(w, inDebtMessage, http.StatusConflict)
		return nil, nil, 0, false
	}
	if len(r.PostForm["unit"]) > 0 {
		http.Error(w, "A Hot Spots command buys only what is for sale in its market this month.", http.StatusBadRequest)
		return nil, nil, 0, false
	}
	st, err := s.store.HotSpots(r.Context(), pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not read the command", http.StatusInternalServerError)
		return nil, nil, 0, false
	}
	month := run.Month
	if month == 0 {
		month = c.StartMonth
	}
	system := commandSystem(c, run.System, run.Location)
	sw := s.marketSwapper(r.Context(), pt.ID, c, run, month)
	place, v, units := marketOffers(c, pt.ID, system, month, st, sw)
	s.saveSwaps(r.Context(), pt.ID, c, month, sw)
	buy := &storage.MarketBuy{Month: month, Place: place, Limit: v.Pick}
	offers := v.Offers
	if want := r.PostFormValue("place"); want != "" { // a market after a track
		found := false
		for _, tm := range v.Tracks {
			if tm.Place == want {
				buy, offers, units, found = &storage.MarketBuy{Month: month, Place: want, Limit: tm.Pick, Kept: true}, tm.Offers, tm.units, true
			}
		}
		if !found {
			http.Error(w, "That market is closed.", http.StatusConflict)
			return nil, nil, 0, false
		}
	}
	var ids []string
	cost := 0
	for _, f := range r.PostForm["offer"] {
		i, err := strconv.Atoi(f)
		if err != nil || i < 0 || i >= len(units) || slices.Contains(buy.Offers, i) {
			http.Error(w, "That 'Mech isn't for sale here this month.", http.StatusConflict)
			return nil, nil, 0, false
		}
		if offers[i].Bought {
			http.Error(w, "The command has already bought that 'Mech.", http.StatusConflict)
			return nil, nil, 0, false
		}
		buy.Offers = append(buy.Offers, i)
		ids = append(ids, units[i])
		cost += offers[i].Price
	}
	if len(ids) == 0 {
		http.Error(w, "Choose what to buy from the market.", http.StatusBadRequest)
		return nil, nil, 0, false
	}
	return buy, ids, cost, true
}
