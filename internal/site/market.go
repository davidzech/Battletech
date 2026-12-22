package site

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/storage"
)

// The monthly market (content/markets.go, hotspots.RollMarket): a Hot Spots command buys only the 'Mechs for sale where it is this month, each once, at its
// base BV. Waiting at a hiring hall it is the hall's; under a hot spot's contract, on its system, the contract's (its side's, or its hot spot's); travelling,
// on a random contract or anywhere else, nothing is for sale. The month's roll is seeded by the command, the place and the month, so it holds all month and
// through a rollback. Some hot spots sell instead when a contract is signed or once it is completed (Benfled, Toland: Markets.md's when), from a list to
// choose from, so many of it.

// commandMarket is a command's market in a month on a contract or a trip, or just after one: the place's key (what its offers are rolled and recorded by),
// its label, its market and the contract's Scale; ok false with why nothing is for sale, or no why between contracts (the hall's then, marketOffers).
func commandMarket(c *content.Campaign, system string, month int, st storage.HotSpotsState) (place, label string, mk content.Market, scale int, why string, ok bool) {
	if st.Trip != nil {
		return "", "", mk, 0, "The command is travelling: nothing is for sale on the way.", false
	}
	if a := st.Active(); a != nil {
		if mk, found := c.MarketOn(a.Offer, content.MarketSigned); found && month == a.SignedMonth {
			return "signed:" + strconv.Itoa(a.Seq), a.Name + ", on signing", mk, a.Scale, "", true
		}
		if a.Travelling() {
			return "", "", mk, 0, "The command is travelling to " + c.SystemLabel(a.Destination) + ": nothing is for sale on the way.", false
		}
		mk, found := c.MarketOn(a.Offer, "")
		if !found {
			if _, _, hot := c.HotSpotContractByID(a.Offer); hot {
				if _, after := c.MarketOn(a.Offer, content.MarketEnded); after {
					return "", "", mk, 0, "Nothing is for sale during " + a.Name + ": the command may buy once it completes the contract.", false
				}
				return "", "", mk, 0, "Nothing is for sale each month on " + a.Name + ": its 'Mechs are bought after its tracks, if at all.", false
			}
			return "", "", mk, 0, "A random contract has no market of its own in the books: nothing is for sale until the command is back at a hiring hall.", false
		}
		return "contract:" + strconv.Itoa(a.Seq), c.SystemLabel(a.Destination) + ", " + a.Name, mk, a.Scale, "", true
	}
	// Just after a contract completed (not broken), the month it ended in, still on its system.
	if len(st.Contracts) > 0 { // the latest
		if ct := st.Contracts[0]; ct.EndedMonth == month && ct.Outcome != storage.ContractBroken && ct.Destination == system {
			if mk, found := c.MarketOn(ct.Offer, content.MarketEnded); found && marketOpens(c, mk, ct, st.Tracks) {
				return "ended:" + strconv.Itoa(ct.Seq), ct.Name + ", completed", mk, ct.Scale, "", true
			}
		}
	}
	return "", "", mk, 0, "", false
}

// marketView is a command's market this month, as market.js shows it.
type marketView struct {
	Month  string        `json:"month"`
	Place  string        `json:"place,omitempty"` // where it is: "Tybalt hiring hall", "Le Blanc, Operation Sundown"
	Table  string        `json:"table,omitempty"`
	Source string        `json:"source,omitempty"`
	Roll   int           `json:"roll,omitempty"`  // the month's 2D6 roll for how many are for sale (0 for a fixed count)
	Rolls  []int         `json:"rolls,omitempty"` // its thresholds
	Pick   int           `json:"pick,omitempty"`  // how many may be bought from a list (0: each offer once)
	Offers []marketOffer `json:"offers"`
	None   string        `json:"none,omitempty"`  // why nothing is for sale
	Scrap  *scrapView    `json:"scrap,omitempty"` // the Scrapyard's wreck, every month anywhere
	// Tracks are the markets rolled after the contract's tracks, still open (trackMarkets).
	Tracks []trackMarketView `json:"tracks,omitempty"`
}

type marketOffer struct {
	Offer  int            `json:"offer"`
	Unit   hangarUnitView `json:"unit"`
	Price  int            `json:"price"` // what it costs: its BV, less on some markets (Chahar's raiders: two-thirds; Alyina's factory 'Mech: nothing)
	Bought bool           `json:"bought"`
	// Replaces is the unit the table rolled when it isn't in the command's collection of miniatures and this one stands in for it ("" otherwise).
	Replaces string `json:"replaces,omitempty"`
}

// replacedName is how a rolled unit that was replaced is shown.
func replacedName(name string) string {
	if name == "" {
		return ""
	}
	u, ok := catalog.ByName(name)
	if !ok {
		return name
	}
	return strings.TrimSpace(catalog.DisplayName(u) + " " + u.Model)
}

// trackMarketView is a market rolled after a track of the command's contract, still for sale (market.js's After the tracks).
type trackMarketView struct {
	Place  string        `json:"place"` // its key for a purchase, track:<seq>:<num>:<k>
	Label  string        `json:"label"` // "After track 2, Objective Raid"
	Table  string        `json:"table"`
	Source string        `json:"source"`
	Roll   int           `json:"roll,omitempty"`
	Rolls  []int         `json:"rolls,omitempty"`
	Mod    int           `json:"mod,omitempty"`
	Pick   int           `json:"pick,omitempty"`
	Offers []marketOffer `json:"offers"`
	Until  string        `json:"until"` // how long it stays: "until the contract ends", "until the next track"
	units  []string
}

// marketOpens reports whether a contract's market is open after its tracks (Market.If, over the hot spot's brief).
func marketOpens(c *content.Campaign, mk content.Market, ct storage.Contract, all []storage.Track) bool {
	h, side, ok := contractBrief(c, ct)
	if !ok {
		return mk.Opens(nil, nil, ct.Scale)
	}
	return mk.Opens(h.Brief, briefResults(side, ct, all), ct.Scale)
}

// trackMarkets are the markets rolled after each completed track of the command's contract, while it is on the contract's system: one 2D6 per track,
// shared by the track's markets, seeded by the command, contract and track; each kept until the contract ends, or until the next track's (until: next).
func trackMarkets(c *content.Campaign, playthroughID, system string, st storage.HotSpotsState, sw *swapper) []trackMarketView {
	a := st.Active()
	if a == nil || a.Travelling() || a.Destination != system {
		return nil
	}
	mks := c.MarketsAfterTrack(a.Offer)
	if len(mks) == 0 {
		return nil
	}
	done, _ := contractTracks(*a, st.Tracks)
	var b *content.Brief
	var results []content.BriefResult
	if h, side, ok := contractBrief(c, *a); ok {
		b, results = h.Brief, briefResults(side, *a, st.Tracks)
	}
	var out []trackMarketView
	for i, t := range done {
		seed := hotspots.Seed(playthroughID, c.Key, "track-market", strconv.Itoa(a.Seq), strconv.Itoa(t.Num))
		for k, mk := range mks {
			if mk.Until == content.MarketUntilNext && i != len(done)-1 {
				continue
			}
			var before []content.BriefResult
			if b != nil {
				before = results[:min(i+1, len(results))]
			}
			tbl := c.MarketTables[mk.Table]
			v := trackMarketView{Place: fmt.Sprintf("track:%d:%d:%d", a.Seq, t.Num, k), Table: tbl.Name, Source: tbl.Source, Rolls: mk.Rolls,
				Label: fmt.Sprintf("After track %d", i+1), Until: "until the contract ends", Offers: []marketOffer{}}
			if t.Kind != "" {
				v.Label += ", " + t.Kind
			}
			if mk.Until == content.MarketUntilNext {
				v.Until = "until the next track's roll"
			}
			mod := mk.RollMod(b, before, a.Scale)
			roll, rows := hotspots.RollMarketMod(tbl.Dice, mk.Rolls, mk.Count, seed, mod)
			v.Roll, v.Mod = roll, mod
			if tbl.Dice == hotspots.DiceList {
				rows = nil
				if len(mk.Rolls) == 0 || roll >= mk.Rolls[0] {
					for r := range tbl.Units {
						rows = append(rows, r)
					}
					v.Pick = max(mk.Count, 1)
				}
			}
			for j, row := range rows {
				id, was := sw.Swap(v.Place, j, tbl.Units[row])
				u, _ := catalog.ByName(id)
				v.units = append(v.units, id)
				v.Offers = append(v.Offers, marketOffer{Offer: j, Unit: catalogUnitView(u), Price: mk.UnitPrice(u.BV), Bought: st.Market.HasKept(v.Place, j), Replaces: replacedName(was)})
			}
			out = append(out, v)
		}
	}
	return out
}

// marketOffers rolls a command's market for a month: its place's key, its view and the units for sale by offer.
func marketOffers(c *content.Campaign, playthroughID, system string, month int, st storage.HotSpotsState, sw *swapper) (string, marketView, []string) {
	v := marketView{Month: content.MonthLabel(month), Offers: []marketOffer{}}
	_, sv := scrapOffer(playthroughID, c, month, st.Scrap, sw)
	v.Scrap = &sv
	v.Tracks = trackMarkets(c, playthroughID, system, st, sw)
	place, label, mk, scale, why, ok := commandMarket(c, system, month, st)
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
	var roll int
	var rows []int
	if t.Dice == hotspots.DiceList { // all of it, so many to choose
		for i := range t.Units {
			rows = append(rows, i)
		}
		v.Pick = mk.Count
		if mk.PerScale {
			v.Pick *= max(scale, 1)
		}
	} else {
		roll, rows = hotspots.RollMarket(t.Dice, mk.Rolls, mk.Count, hotspots.Seed(playthroughID, c.Key, "market", place, strconv.Itoa(month)))
	}
	v.Roll = roll
	var units []string
	for i, row := range rows {
		id, was := sw.Swap(place, i, t.Units[row])
		units = append(units, id)
		u, _ := catalog.ByName(id)
		v.Offers = append(v.Offers, marketOffer{Offer: i, Unit: catalogUnitView(u), Price: mk.UnitPrice(u.BV), Bought: st.Market.Has(month, place, i), Replaces: replacedName(was)})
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
	_, v, _ := marketOffers(p.Campaign, p.Play.ID, p.CurrentSystem(), month, *p.Contracts, p.Swaps)
	b, _ := json.Marshal(v)
	return string(b)
}
