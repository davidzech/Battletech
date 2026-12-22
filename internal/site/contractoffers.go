package site

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/storage"
)

// The contracts a Hot Spots command can sign: the books' hot spots of the region it is in (HotSpots.md, content.HotSpot), one card each with its contracts on
// opposite sides, and, at a hiring hall with a random contract table, the hall's offer for the month (hotspots.Hall.Roll, seeded by the command, the hall and
// the month, so it stays all month and a new one comes the next). A hot spot the command has taken a contract of, or a random offer it has signed, is done.

// offerContract is a contract an offer card shows: what the employer offers, which the Sign dialog negotiates from.
type offerContract struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Employer string          `json:"employer"`
	Side     string          `json:"side,omitempty"`
	Type     string          `json:"type"`
	Months   int             `json:"months"`
	Offered  hotspots.Steps  `json:"offered"`
	Limits   hotspots.Limits `json:"limits"`
	Scale    int             `json:"scale,omitempty"` // the Contract Scale it must be taken at
	MinBV    int             `json:"minBV,omitempty"`
}

// offerView is one card of the contract list.
type offerView struct {
	Kind        string          `json:"kind"` // "random" or "hotspot"
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Source      string          `json:"source"`
	System      string          `json:"system"`      // the star map's name
	SystemLabel string          `json:"systemLabel"` // as players know it
	Planet      string          `json:"planet,omitempty"`
	Terrain     string          `json:"terrain,omitempty"`
	Tracks      string          `json:"tracks,omitempty"`
	Jumps       *int            `json:"jumps,omitempty"` // from where the command is (or a random offer's as rolled, off the map)
	Done        string          `json:"done,omitempty"`  // the contract the command took of it, and how it went
	Contracts   []offerContract `json:"contracts"`
	Note        string          `json:"note,omitempty"` // Act of Piracy's system as rolled this month: its loot and conditions
}

// offerFrom is a contract of an offer, resolved for signing.
type offerFrom struct {
	offerContract
	System string
	Offer  string // the card's id
	Random bool   // a hall's random contract (its tracks are rolled when it is signed)
}

// randomOfferID names a hall's random offer of a month.
func randomOfferID(hall string, month int) string {
	return "random:" + hall + ":" + strconv.Itoa(month)
}

// randomOffer is the random contract the hall at a system offers a command in a month, if there is such a hall.
func randomOffer(playthroughID, key, system string, month int) (hotspots.Hall, hotspots.RandomContract, bool) {
	hall, ok := hotspots.HallAt(system, month)
	if !ok {
		return hall, hotspots.RandomContract{}, false
	}
	return hall, hall.Roll(hotspots.Seed(playthroughID, key, hall.System, strconv.Itoa(month))), true
}

func randomContractView(id string, rc hotspots.RandomContract) offerContract {
	return offerContract{ID: id, Name: rc.Kind + " on " + rc.System, Employer: rc.Employer, Type: rc.Kind, Months: rc.Months, Offered: rc.Terms}
}

func hotSpotContractView(ct content.HotSpotContract) offerContract {
	return offerContract{ID: ct.ID, Name: ct.Name, Employer: ct.Employer, Side: ct.Side, Type: ct.Type, Months: ct.Months, Offered: ct.Terms, Limits: ct.Limits(),
		Scale: ct.Scale, MinBV: ct.MinBV}
}

// commandRegion is the region a command is in: its run's, else the campaign's first.
func commandRegion(c *content.Campaign, location string) string {
	if location != "" || len(c.StartRegions) == 0 {
		return location
	}
	return c.StartRegions[0]
}

// takenOf finds the contract a command signed from an offer (any of its contract ids), the latest first.
func takenOf(contracts []storage.Contract, ids ...string) *storage.Contract {
	for i := range contracts {
		for _, id := range ids {
			if contracts[i].Offer == id {
				return &contracts[i]
			}
		}
	}
	return nil
}

// offersOf are the offers that mean a command took a hot spot: its contracts' ids, and its own from before an import.
func offersOf(h content.HotSpot) []string {
	ids := []string{storage.ImportedOffer(h.ID)}
	for _, ct := range h.Contracts {
		ids = append(ids, ct.ID)
	}
	return ids
}

func doneText(ct *storage.Contract) string {
	if ct == nil {
		return ""
	}
	if ct.Active() {
		return ct.Name + ", in force"
	}
	if ct.Imported() {
		return "before the command was imported"
	}
	how := map[string]string{storage.ContractVictory: "a victory", storage.ContractCompleted: "completed", storage.ContractBroken: "broken"}[ct.Outcome]
	return fmt.Sprintf("%s, %s, %s", ct.Name, how, content.MonthLabel(ct.EndedMonth))
}

// contractOffers are a command's cards: the hall's random offer first, then the region's hot spots in the books' order, each with how many jumps it is from
// where the command is (whether or not it tracks jumps: without the rule the distance only informs).
func contractOffers(c *content.Campaign, playthroughID string, run storage.CampaignRun, system string, month int, contracts []storage.Contract) []offerView {
	m, era := eraAt(month)
	jumpsTo := func(to string) *int {
		if m == nil || system == "" {
			return nil
		}
		if r, ok := m.RouteIn(era, system, to); ok {
			return &r.Jumps
		}
		return nil
	}
	out := []offerView{}
	if hall, rc, ok := randomOffer(playthroughID, c.Key, system, month); ok {
		id := randomOfferID(hall.System, month)
		jumps := rc.Jumps
		if j := jumpsTo(rc.System); j != nil {
			jumps = *j
		}
		out = append(out, offerView{Kind: "random", ID: id, Name: "This month’s offer", Source: "Dobless Information Services, " + hall.Label() + " hiring hall",
			System: rc.System, SystemLabel: c.SystemLabel(rc.System), Terrain: rc.Terrain, Jumps: &jumps, Done: doneText(takenOf(contracts, id)),
			Contracts: []offerContract{randomContractView(id, rc)}})
	}
	for _, h := range c.HotSpotsIn(commandRegion(c, run.Location)) {
		v := offerView{Kind: "hotspot", ID: h.ID, Name: h.Name, Source: h.Book() + ", pp. " + h.Pages, System: h.System, SystemLabel: c.SystemLabel(h.System),
			Planet: h.Planet, Terrain: h.Terrain, Tracks: h.Tracks, Jumps: jumpsTo(h.System)}
		if h.System == "" { // a roving hot spot: this month's system, rolled
			roll, row := piracySystem(playthroughID, c, h, month)
			v.System, v.SystemLabel, v.Jumps = row.System, c.SystemLabel(row.System), jumpsTo(row.System)
			v.Note = fmt.Sprintf("Rolled %d: %s, %s defending; the loot is %s.", roll, c.SystemLabel(row.System), row.OpFor, strings.ToLower(row.Loot))
			if row.Note != "" {
				v.Note += " " + row.Note
			}
		}
		for _, ct := range h.Contracts {
			v.Contracts = append(v.Contracts, hotSpotContractView(ct))
		}
		if !h.Repeat {
			v.Done = doneText(takenOf(contracts, offersOf(h)...))
		}
		out = append(out, v)
	}
	return out
}

// findOffer resolves the contract a command asks to sign: a hot spot's of its region not yet taken, or the random offer of the hall it is at this month; a
// refusal is a contractProblem.
func findOffer(c *content.Campaign, playthroughID string, run storage.CampaignRun, system string, month int, contracts []storage.Contract, id string) (offerFrom, error) {
	id = strings.TrimSpace(id)
	if strings.HasPrefix(id, "random:") {
		hall, rc, ok := randomOffer(playthroughID, c.Key, system, month)
		if !ok || id != randomOfferID(hall.System, month) {
			return offerFrom{}, contractProblem{http.StatusConflict, "That offer is gone: a hiring hall’s random contract is offered only in its month, to a command at the hall."}
		}
		if takenOf(contracts, id) != nil {
			return offerFrom{}, contractConflict("The command has already taken this month’s offer.")
		}
		return offerFrom{offerContract: randomContractView(id, rc), System: rc.System, Offer: id, Random: true}, nil
	}
	h, ct, ok := c.HotSpotContractByID(id)
	if !ok {
		return offerFrom{}, contractProblem{http.StatusBadRequest, "Choose a contract from the list."}
	}
	if !strings.EqualFold(h.Region, commandRegion(c, run.Location)) {
		return offerFrom{}, contractProblem{http.StatusBadRequest, h.Name + " is in " + h.Region + ", not the command’s region."}
	}
	if !h.Repeat && takenOf(contracts, offersOf(h)...) != nil {
		return offerFrom{}, contractConflict("The command has already taken a contract at " + h.Name + ".")
	}
	to := h.System
	if to == "" { // a roving hot spot goes where its roll sends it
		_, row := piracySystem(playthroughID, c, h, month)
		to = row.System
	}
	return offerFrom{offerContract: hotSpotContractView(ct), System: to, Offer: ct.ID}, nil
}
