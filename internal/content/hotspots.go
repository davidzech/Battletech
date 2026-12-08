package content

import (
	"encoding/json"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/davidzech/Battletech/internal/catalog"
)

// Hot Spots (Catalyst's Hot Spots: Hinterlands and Hot Spots: Draconis Reach) is a Chaos Campaign of mercenary commands: open-ended, played as contracts
// of tracks rather than along a path of scenarios, by the rules of Hot Spots: Draconis Reach (which supersede Hinterlands'). A Hot Spots campaign folder is
// a Classic campaign with `kind: hot_spots` in its Intro.md and no scenarios; its force (a command) has a Scale, a Reputation, a region and a faction besides
// the usual warchest, named pilots and hangar.

// KindHotSpots is Intro.md's kind for a Hot Spots mercenary command.
const KindHotSpots = "hot_spots"

// HotSpots says whether the campaign is a Hot Spots mercenary command.
func (c *Campaign) HotSpots() bool { return c != nil && c.Kind == KindHotSpots }

// applyKind takes the campaign's kind and its Hot Spots settings from Intro.md, reporting a kind it doesn't know and Hot Spots settings on a campaign of
// another kind.
func (c *Campaign) applyKind(meta introMeta) {
	switch meta.Kind {
	case "", KindHotSpots:
		c.Kind = meta.Kind
	default:
		c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: kind %q is not a kind of campaign (leave it out for a narrative campaign, or %q)", meta.Kind, KindHotSpots))
	}
	c.MaxScale, c.StartingReputation = meta.MaxScale, meta.StartingReputation
	if !c.HotSpots() {
		if c.MaxScale != 0 || c.StartingReputation != 0 || len(meta.StartRegions) > 0 || len(meta.Factions) > 0 {
			c.Problems = append(c.Problems, "Intro.md: max_scale, starting_reputation, start_regions and factions are only for a Hot Spots campaign (kind: "+KindHotSpots+")")
		}
		c.MaxScale, c.StartingReputation = 0, 0
		return
	}
	if c.MaxScale < 1 {
		c.Problems = append(c.Problems, "Intro.md: a Hot Spots campaign needs max_scale, the highest Scale a command may start at (1 or more)")
		c.MaxScale = 1
	}
	seen := map[string]bool{}
	for _, r := range meta.StartRegions {
		r = strings.TrimSpace(r)
		if r == "" || seen[strings.ToLower(r)] {
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: start_regions lists %q more than once, or a blank one", r))
			continue
		}
		seen[strings.ToLower(r)] = true
		c.StartRegions = append(c.StartRegions, r)
	}
	if len(c.StartRegions) == 0 {
		c.Problems = append(c.Problems, "Intro.md: a Hot Spots campaign needs start_regions, where a command may start")
	}
	c.applyFactions(meta.Factions)
}

// CustomFaction is what a Hot Spots command of no faction is called: its purchases offer every unit of the campaign's era.
const CustomFaction = "Custom"

// FactionChoice is a faction a Hot Spots command may choose: its name and the era its units are taken from (MekBay's names, data/factions.json and
// data/eras.json), the campaign's availability_era unless the faction has no units listed in it (Republic of the Sphere fell in 3151, so its list is the
// Late Republic's), and the regions a command starting there may choose it in (each book's backgrounds; none: every region). In Intro.md a faction is its
// name, or {name, era, regions}.
type FactionChoice struct {
	Name    string   `yaml:"name" json:"name"`
	Era     string   `yaml:"era" json:"era"`
	Regions []string `yaml:"regions" json:"regions,omitempty"`
}

// In says whether a command starting in the region may choose the faction.
func (f FactionChoice) In(region string) bool {
	if len(f.Regions) == 0 {
		return true
	}
	for _, r := range f.Regions {
		if strings.EqualFold(r, region) {
			return true
		}
	}
	return false
}

// UnmarshalYAML reads a faction as its name alone or as {name, era}, no other keys.
func (f *FactionChoice) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		f.Name = n.Value
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a faction is a name or {name, era, regions}", n.Line)
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		switch k.Value {
		case "name":
			f.Name = v.Value
		case "era":
			f.Era = v.Value
		case "regions":
			if err := v.Decode(&f.Regions); err != nil {
				return err
			}
		default:
			return fmt.Errorf("line %d: field %s not found in a faction (name, era, regions)", k.Line, k.Value)
		}
	}
	return nil
}

// applyFactions takes a Hot Spots campaign's factions, each with units known in its era (catalog availability, from go generate ./internal/catalog).
func (c *Campaign) applyFactions(list []FactionChoice) {
	if len(list) > 0 && c.AvailabilityEra == "" {
		c.Problems = append(c.Problems, "Intro.md: factions need availability_era, the era their units are taken from")
		return
	}
	seen := map[string]bool{}
	for _, f := range list {
		f.Name, f.Era = strings.TrimSpace(f.Name), strings.TrimSpace(f.Era)
		if f.Era == "" {
			f.Era = c.AvailabilityEra
		}
		switch {
		case f.Name == "" || strings.EqualFold(f.Name, CustomFaction) || seen[strings.ToLower(f.Name)]:
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: factions lists %q more than once, or a blank one or Custom (always offered)", f.Name))
			continue
		case len(catalog.Available(f.Name, f.Era)) == 0:
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: faction %q has no units known in the %s era (run go generate ./internal/catalog)", f.Name, f.Era))
			continue
		}
		var regions []string
		for _, r := range f.Regions {
			if region, ok := c.StartRegion(r); ok {
				regions = append(regions, region)
			} else {
				c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: faction %q names the region %q, not one of start_regions", f.Name, r))
			}
		}
		f.Regions = regions
		seen[strings.ToLower(f.Name)] = true
		c.Factions = append(c.Factions, f)
	}
}

// FactionNamed is the faction a command chose by the name the start wizard posted (case aside), or false when it isn't one of the campaign's.
func (c *Campaign) FactionNamed(name string) (FactionChoice, bool) {
	name = strings.TrimSpace(name)
	for _, f := range c.Factions {
		if strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	return FactionChoice{}, false
}

// ForFaction is a Hot Spots campaign as a command of this faction sees it: its purchases offer the faction's units in the faction's era, or every unit of
// the campaign's era when the faction is "" (Custom) or not one of the campaign's. Any other campaign is returned as it is.
func (c *Campaign) ForFaction(name string) *Campaign {
	if !c.HotSpots() {
		return c
	}
	cp := *c
	cp.AvailabilityFaction = ""
	if f, ok := c.FactionNamed(name); ok {
		cp.AvailabilityFaction, cp.AvailabilityEra = f.Name, f.Era
	}
	return &cp
}

// FactionsIn are the factions a command starting in the region may choose.
func (c *Campaign) FactionsIn(region string) []FactionChoice {
	var out []FactionChoice
	for _, f := range c.Factions {
		if f.In(region) {
			out = append(out, f)
		}
	}
	return out
}

// FactionLabel names a command's faction for its pages: the faction, or Custom.
func FactionLabel(name string) string {
	if name == "" {
		return CustomFaction
	}
	return name
}

// StartRegion is the region a command starts in by the name the start wizard posted (case aside): the campaign's own spelling, or false when it isn't one
// of its start_regions.
func (c *Campaign) StartRegion(name string) (string, bool) {
	name = strings.TrimSpace(name)
	for _, r := range c.StartRegions {
		if strings.EqualFold(r, name) {
			return r, true
		}
	}
	return "", false
}

// AtScale is a Hot Spots campaign as a command starting at this Scale sees it: the starting BV, warchest and most mechs are its Scale 1 figures times the
// Scale. Any other campaign, or a Scale out of range, is returned as it is.
func (c *Campaign) AtScale(scale int) *Campaign {
	if !c.HotSpots() || scale < 1 || scale > c.MaxScale {
		return c
	}
	cp := *c
	cp.StartingBV *= scale
	cp.StartingWarchest *= scale
	cp.StartingMaxMechs *= scale
	return &cp
}

// Scales are the Scales a Hot Spots command may start at, 1 to MaxScale (none for another campaign).
func (c *Campaign) Scales() []int {
	var out []int
	for n := 1; c.HotSpots() && n <= c.MaxScale; n++ {
		out = append(out, n)
	}
	return out
}

// KindLabel names the kind of campaign, for its pages' kicker: "Classic BattleTech" for a narrative campaign, or the home page's Hot Spots section.
func (c *Campaign) KindLabel() string {
	if c.HotSpots() {
		return "Hot Spots"
	}
	return "Classic BattleTech"
}

// StartRegionsJSON is StartRegions as JSON, for the start wizard.
func (c *Campaign) StartRegionsJSON() string {
	b, _ := json.Marshal(c.StartRegions)
	return string(b)
}

// RegionBannerURL is where the site serves the banner of a region (the command's current one), or "" when it has none.
func (c *Campaign) RegionBannerURL(region string) string {
	if c == nil || c.RegionBanners[region] == "" {
		return ""
	}
	return c.Home() + "images/" + c.RegionBanners[region]
}

// InRegion is a Hot Spots campaign as a command in that region sees it: titled after the region's book ("Hot Spots: Hinterlands"). Any other campaign, or
// no region, is returned as it is.
func (c *Campaign) InRegion(region string) *Campaign {
	if !c.HotSpots() || region == "" {
		return c
	}
	cp := *c
	cp.Label = "Hot Spots: " + region
	return &cp
}

// TitleLines are the lines of the campaign's page title: a Hot Spots command's "Hot Spots:" and its region apart, any other title whole.
func (c *Campaign) TitleLines() []string {
	if head, region, ok := strings.Cut(c.Label, ": "); ok && c.HotSpots() {
		return []string{head + ":", region}
	}
	return []string{c.Label}
}
