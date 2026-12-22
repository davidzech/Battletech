package site

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/storage"
)

// Importing an existing force into Hot Spots: a command played before, on paper or elsewhere, started from where it stands (the start wizard's third kind of
// command, content.StartImport). It brings any number of units and named pilots, whatever their BV and SP, its Scale, Reputation, warchest and month, and the
// hot spots it has done, whose contracts it is then not offered again.

// maxImportedPilots guards against a typo in the number of pilots; the campaign's max_named_pilots only limits recruiting.
const maxImportedPilots = 20

// importStart reads where an imported command stands (after hotSpotsStart): its Scale, Reputation, month and warchest, how many named pilots it brings
// (`pilots`) and the hot spots it has done (repeated `done`, their ids). It answers the campaign as that command starts it.
func importStart(r *http.Request, c *content.Campaign, start *storage.RunStart) (*content.Campaign, error) {
	cp := *c
	var err error
	if start.Scale, start.Reputation, err = parseScaleReputation(r, c); err != nil {
		return nil, err
	}
	month, ok := content.ParseMonth(r.PostFormValue("month"))
	if !ok {
		return nil, errors.New("The month must be a year and month (YYYY-MM).")
	}
	start.Month = month
	if cp.StartingWarchest, err = parseFunds(r.PostFormValue("warchest")); err != nil {
		return nil, err
	}
	if cp.StartingNamedPilots, err = strconv.Atoi(strings.TrimSpace(r.PostFormValue("pilots"))); err != nil || cp.StartingNamedPilots < 0 || cp.StartingNamedPilots > maxImportedPilots {
		return nil, fmt.Errorf("A command may bring from 0 to %d named pilots.", maxImportedPilots)
	}
	picked := map[string]bool{}
	for _, id := range r.PostForm["done"] {
		picked[id] = true
	}
	for _, h := range c.OnceOnly() { // in the books' order, each once
		if picked[h.ID] {
			start.Contracts = append(start.Contracts, storage.Contract{Name: h.Name, Destination: h.System, Outcome: storage.ContractCompleted, Offer: storage.ImportedOffer(h.ID)})
			delete(picked, h.ID)
		}
	}
	if len(picked) > 0 {
		return nil, errors.New("Choose the hot spots already done from the list.")
	}
	return &cp, nil
}

// StartMonthValue is the month the campaign starts in as a month box's value, which an import begins with.
func (p Page) StartMonthValue() string { return content.MonthValue(p.Campaign.StartMonth) }

// HotSpotsDoneJSON is the hot spots an imported command may have done, for the start wizard: [{id, name, region, system}]; "" for any other campaign.
func (p Page) HotSpotsDoneJSON() string {
	if !p.Campaign.HotSpots() {
		return ""
	}
	type spot struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Region string `json:"region"`
		System string `json:"system"`
	}
	list := []spot{}
	for _, h := range p.Campaign.OnceOnly() {
		list = append(list, spot{h.ID, h.Name, h.Region, p.Campaign.SystemLabel(h.System)})
	}
	b, _ := json.Marshal(list)
	return string(b)
}
