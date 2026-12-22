package catalog

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed availability.json
var availabilityJSON []byte

var (
	availOnce sync.Once
	availSets map[string]map[string]bool
)

// Available is the set of unit names available to a faction in an era (every unit of the era for faction ""), or nil if the pair isn't known (so no
// filter can apply).
func Available(faction, era string) map[string]bool {
	availOnce.Do(func() {
		var raw map[string][]string
		if err := json.Unmarshal(availabilityJSON, &raw); err != nil {
			panic("availability.json: " + err.Error())
		}
		availSets = make(map[string]map[string]bool, len(raw))
		for k, names := range raw {
			set := make(map[string]bool, len(names))
			for _, n := range names {
				set[n] = true
			}
			availSets[k] = set
		}
	})
	return availSets[faction+"|"+era]
}

//go:embed availability_weights.json
var weightsJSON []byte

var (
	weightsOnce sync.Once
	weightSets  map[string]map[string]int
)

// Weights is how likely each unit of a faction in an era is to be met, as MekBay's force generator weighs it (MegaMek's availability: 5 a point of
// requisition weight and 1 of salvage). A unit not in it, or a pair MegaMek doesn't weigh (nil), counts 1.
func Weights(faction, era string) map[string]int {
	weightsOnce.Do(func() {
		if err := json.Unmarshal(weightsJSON, &weightSets); err != nil {
			panic("availability_weights.json: " + err.Error())
		}
	})
	return weightSets[faction+"|"+era]
}
