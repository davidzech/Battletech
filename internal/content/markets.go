package content

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/starmap"
)

// The monthly markets of a Hot Spots campaign (Markets.md front matter): the books' purchase tables, as MekBay unit IDs, and where each is rolled: at a
// hiring hall between contracts, or on a hot spot's contract (one side's, or both). Only names and numbers, as HotSpots.md.

// MarketTable is a purchase table of the books: its units by row, rolled as its dice say (hotspots.Dice*).
type MarketTable struct {
	ID     string   `yaml:"id"`
	Name   string   `yaml:"name"`
	Source string   `yaml:"source"`
	Dice   string   `yaml:"dice"`
	Units  []string `yaml:"units"`
}

// Market is where a table is rolled each month: at a hiring hall's system between contracts (at, from its month on), on a hot spot's contracts (hot_spot), or
// on one side's contract (contract, before its hot spot's). Rolls are the 2D6 thresholds for one, two, three 'Mechs for sale; count a fixed number instead.
type Market struct {
	// When is when it is open: "" every month; MarketSigned the month a contract is signed, MarketEnded the month it ends (End contract, not Break), the
	// command still on its system.
	When     string `yaml:"when"`
	At       string `yaml:"at"`
	From     string `yaml:"from"`
	HotSpot  string `yaml:"hot_spot"`
	Contract string `yaml:"contract"`
	Table    string `yaml:"table"`
	Rolls    []int  `yaml:"rolls"`
	Count    int    `yaml:"count"`
	// PerScale multiplies count by the contract's Scale (Benfled: one unit per Scale).
	PerScale bool `yaml:"per_scale"`
	// FromMonth is From as a campaign month (0: always).
	FromMonth int `yaml:"-"`
}

// A market's When.
const (
	MarketSigned = "signed"
	MarketEnded  = "ended"
)

type marketsMeta struct {
	Tables  []MarketTable `yaml:"tables"`
	Markets []Market      `yaml:"markets"`
}

// loadMarkets reads dir/Markets.md and checks it: known dice with as many units as their rows, units in the catalog, markets on known tables at systems on the
// map, hot spots and contracts of HotSpots.md, thresholds rising from 2 to 12.
func (c *Campaign) loadMarkets(dir string) {
	var meta marketsMeta
	if _, err := readMarkdown(filepath.Join(dir, "Markets.md"), &meta); err != nil {
		c.Problems = append(c.Problems, "Markets.md: "+err.Error())
		return
	}
	if len(meta.Tables)+len(meta.Markets) == 0 {
		return
	}
	if !c.HotSpots() {
		c.Problems = append(c.Problems, "Markets.md: markets are only for a Hot Spots campaign (kind: "+KindHotSpots+")")
		return
	}
	bad := func(f string, a ...any) { c.Problems = append(c.Problems, "Markets.md: "+fmt.Sprintf(f, a...)) }
	c.MarketTables = map[string]MarketTable{}
	for _, t := range meta.Tables {
		switch rows := hotspots.TableRows(t.Dice); {
		case t.ID == "" || c.MarketTables[t.ID].ID != "":
			bad("table id %q is empty or not unique", t.ID)
			continue
		case rows == 0:
			bad("table %s: dice %q is not %s, %s, %s, %s or %s", t.ID, t.Dice, hotspots.DiceSubtables, hotspots.Dice1D6, hotspots.Dice2D6, hotspots.Dice3D6, hotspots.DiceList)
			continue
		case rows < 0 && len(t.Units) == 0:
			bad("table %s: lists no units", t.ID)
			continue
		case rows > 0 && len(t.Units) != rows:
			bad("table %s: %d units, its dice roll %d rows", t.ID, len(t.Units), rows)
			continue
		}
		ok := true
		for _, u := range t.Units {
			if cu, found := catalog.ByName(u); !found || cu.Type != "Mek" {
				bad("table %s: %q is not a 'Mech in the unit catalog", t.ID, u)
				ok = false
			}
		}
		if ok {
			c.MarketTables[t.ID] = t
		}
	}
	m, _ := starmap.Load()
	for _, mk := range meta.Markets {
		where := mk.At + mk.HotSpot + mk.Contract
		switch {
		case c.MarketTables[mk.Table].ID == "":
			bad("market %s: no table %q", where, mk.Table)
			continue
		case (mk.At != "") == (mk.HotSpot != "" || mk.Contract != "") || (mk.HotSpot != "" && mk.Contract != ""):
			bad("market %s: give one of at, hot_spot or contract", where)
			continue
		case (len(mk.Rolls) > 0) == (mk.Count > 0):
			bad("market %s: give rolls or a count", where)
			continue
		case mk.When != "" && mk.When != MarketSigned && mk.When != MarketEnded:
			bad("market %s: when %q is not %s or %s", where, mk.When, MarketSigned, MarketEnded)
			continue
		case mk.When != "" && mk.At != "":
			bad("market %s: only a contract's market is open when it is %s", where, mk.When)
			continue
		case c.MarketTables[mk.Table].Dice == hotspots.DiceList && len(mk.Rolls) > 0:
			bad("market %s: table %s is a list to choose from: give a count, not rolls", where, mk.Table)
			continue
		case mk.PerScale && mk.At != "":
			bad("market %s: per_scale is for a contract's market", where)
			continue
		case !slices.IsSorted(mk.Rolls) || (len(mk.Rolls) > 0 && (mk.Rolls[0] < 2 || mk.Rolls[len(mk.Rolls)-1] > 12)):
			bad("market %s: rolls %v are not rising thresholds of 2 to 12", where, mk.Rolls)
			continue
		}
		if mk.At != "" {
			name, ok := "", false
			if m != nil {
				name, ok = m.SystemNamed(mk.At)
			}
			if !ok {
				bad("market at %q: not a system on the star map", mk.At)
				continue
			}
			mk.At = name
		}
		if mk.From != "" {
			month, ok := ParseMonth(mk.From)
			if !ok {
				bad("market %s: from %q is not a month (YYYY-MM)", where, mk.From)
				continue
			}
			mk.FromMonth = month
		}
		if mk.HotSpot != "" && !slices.ContainsFunc(c.HotSpotList, func(h HotSpot) bool { return h.ID == mk.HotSpot }) {
			bad("market: no hot spot %q", mk.HotSpot)
			continue
		}
		if _, _, ok := c.HotSpotContractByID(mk.Contract); mk.Contract != "" && !ok {
			bad("market: no hot spot contract %q", mk.Contract)
			continue
		}
		c.Markets = append(c.Markets, mk)
	}
}

// MarketAt is the market of a hiring hall's system in a month, if it has one then.
func (c *Campaign) MarketAt(system string, month int) (Market, bool) {
	for _, mk := range c.Markets {
		if mk.At != "" && mk.At == system && month >= mk.FromMonth {
			return mk, true
		}
	}
	return Market{}, false
}

// MarketOn is the market of a hot spot contract open when (Market.When: "" monthly, MarketSigned, MarketEnded): its own side's, else its hot spot's, if
// either has one.
func (c *Campaign) MarketOn(contractID, when string) (Market, bool) {
	h, _, ok := c.HotSpotContractByID(contractID)
	if !ok {
		return Market{}, false
	}
	for _, want := range []func(Market) bool{func(mk Market) bool { return mk.Contract == contractID }, func(mk Market) bool { return mk.HotSpot == h.ID }} {
		for _, mk := range c.Markets {
			if mk.When == when && want(mk) {
				return mk, true
			}
		}
	}
	return Market{}, false
}
