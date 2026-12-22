package site

import (
	"fmt"
	"slices"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// A Hot Spots contract's force (Hot Spots: Draconis Reach pp. 18, 36): a command takes at most 1.5 times the track BV and 3 units a Contract Scale to a contract.
// The limits are checked only as it is signed: the players choose the units that go, and the others sit the whole contract out (storage.Contract.SittingOut),
// refused by its tracks (checkPlan). It is the ones left out that are kept, so a unit gained during the contract can fight in it, and a contract signed before
// the limits holds nobody back.

// contractForce checks the units a command leaves out of a contract at a Scale (sitOut, hangar unit IDs): the others must fit the contract's limits. It
// returns the IDs left out and their names, or the problem as a sentence.
func contractForce(c *content.Campaign, h mekbay.HangarForce, scale int, sitOut []string) (ids, names []string, problem string) {
	bv, units := 0, 0
	for _, v := range hangarViews(h) {
		if slices.Contains(sitOut, v.ID) {
			ids, names = append(ids, v.ID), append(names, unitLabel(v))
			continue
		}
		bv += v.BV
		units++
	}
	for _, id := range sitOut {
		if !slices.Contains(ids, id) {
			return nil, nil, "A unit left out of the contract is no longer in your hangar. Reload the page and choose again."
		}
	}
	if units == 0 && len(ids) > 0 {
		return nil, nil, "Take at least one unit to the contract."
	}
	if maxBV, maxUnits := c.ContractBV(scale), hotspots.ContractUnits(scale); bv > maxBV || units > maxUnits {
		return nil, nil, fmt.Sprintf("The force is over the contract's limits: a Scale %d contract takes at most %s BV and %d units, and this is %s BV and %d units. Leave units out of it, or sign at a higher Scale.",
			scale, format.Commas(maxBV), maxUnits, format.Commas(bv), units)
	}
	return ids, names, ""
}

// unitLabel is a hangar unit's name with its model: "Mad Dog Prime".
func unitLabel(v hangarUnitView) string {
	if v.Model == "" {
		return v.Name
	}
	return v.Name + " " + v.Model
}

// sittingOutNames are the units of a hangar left out of a contract, by name.
func sittingOutNames(h mekbay.HangarForce, ids []string) []string {
	var out []string
	if len(ids) == 0 {
		return nil
	}
	for _, v := range hangarViews(h) {
		if slices.Contains(ids, v.ID) {
			out = append(out, unitLabel(v))
		}
	}
	return out
}
