package site

import (
	"encoding/json"
	"strconv"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/storage"
)

// The monthly market (content/markets.go, hotspots.RollMarket): a Hot Spots command buys only the 'Mechs for sale where it is this month, each once, at its
// base BV. Waiting at a hiring hall it is the hall's; under a hot spot's contract, on its system, the contract's (its side's, or its hot spot's); travelling,
// on a random contract or anywhere else, nothing is for sale. The month's roll is seeded by the command, the place and the month, so it holds all month and
// through a rollback.

// commandMarket is a command's market on a contract or a trip: the place's key (what its offers are rolled and recorded by), its label and its market; ok
// false with why nothing is for sale, or no why between contracts (the hall's then, marketOffers).
func commandMarket(c *content.Campaign, st storage.HotSpotsState) (place, label string, mk content.Market, why string, ok bool) {
	if st.Trip != nil {
		return "", "", mk, "The command is travelling: nothing is for sale on the way.", false
	}
	if a := st.Active(); a != nil {
		if a.Travelling() {
			return "", "", mk, "The command is travelling to " + a.Destination + ": nothing is for sale on the way.", false
		}
		mk, found := c.MarketOn(a.Offer)
		if !found {
			if _, _, hot := c.HotSpotContractByID(a.Offer); hot {
				return "", "", mk, "Nothing is for sale each month on " + a.Name + ": its 'Mechs are bought after its tracks, if at all.", false
			}
			return "", "", mk, "A random contract has no market of its own in the books: nothing is for sale until the command is back at a hiring hall.", false
		}
		return "contract:" + strconv.Itoa(a.Seq), c.SystemLabel(a.Destination) + ", " + a.Name, mk, "", true
	}
	return "", "", mk, "", false
}

// marketView is a command's market this month, as market.js shows it.
type marketView struct {
	Month  string        `json:"month"`
	Place  string        `json:"place,omitempty"` // where it is: "Tybalt hiring hall", "Le Blanc, Operation Sundown"
	Table  string        `json:"table,omitempty"`
	Source string        `json:"source,omitempty"`
	Roll   int           `json:"roll,omitempty"`  // the month's 2D6 roll for how many are for sale (0 for a fixed count)
	Rolls  []int         `json:"rolls,omitempty"` // its thresholds
	Offers []marketOffer `json:"offers"`
	None   string        `json:"none,omitempty"` // why nothing is for sale
}

type marketOffer struct {
	Offer  int            `json:"offer"`
	Unit   hangarUnitView `json:"unit"`
	Bought bool           `json:"bought"`
}

// marketOffers rolls a command's market for a month: its place's key, its view and the units for sale by offer.
func marketOffers(c *content.Campaign, playthroughID, system string, month int, st storage.HotSpotsState) (string, marketView, []string) {
	v := marketView{Month: content.MonthLabel(month), Offers: []marketOffer{}}
	place, label, mk, why, ok := commandMarket(c, st)
	if !ok && why == "" { // between contracts: the hall's, if it is at one with a market then
		if mk, ok = c.MarketAt(system, month); ok {
			place, label = "at:"+system, c.SystemLabel(system)+" hiring hall"
		} else {
			why = "Nothing is for sale at " + c.SystemLabel(system) + ": only the hiring halls and some hot spots have a market."
		}
	}
	if !ok {
		v.None = why
		return "", v, nil
	}
	t := c.MarketTables[mk.Table]
	v.Place, v.Table, v.Source, v.Rolls = label, t.Name, t.Source, mk.Rolls
	roll, rows := hotspots.RollMarket(t.Dice, mk.Rolls, mk.Count, hotspots.Seed(playthroughID, c.Key, "market", place, strconv.Itoa(month)))
	v.Roll = roll
	var units []string
	for i, row := range rows {
		id := t.Units[row]
		units = append(units, id)
		u, _ := catalog.ByName(id)
		v.Offers = append(v.Offers, marketOffer{Offer: i, Unit: catalogUnitView(u), Bought: st.Market.Has(month, place, i)})
	}
	if len(rows) == 0 {
		v.None = "Nothing is for sale this month."
	}
	return place, v, units
}

// MarketJSON is a Hot Spots command's market this month for its pages' script; "" on any other page.
func (p Page) MarketJSON() string {
	if p.Campaign == nil || !p.Campaign.HotSpots() || p.Contracts == nil || p.Play.ID == "" {
		return ""
	}
	month := p.Run.Month
	if month == 0 {
		month = p.Campaign.StartMonth
	}
	_, v, _ := marketOffers(p.Campaign, p.Play.ID, p.CurrentSystem(), month, *p.Contracts)
	b, _ := json.Marshal(v)
	return string(b)
}
