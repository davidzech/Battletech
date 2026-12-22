package content

import (
	"encoding/json"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/starmap"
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
		if c.MaxScale != 0 || c.StartingReputation != 0 || len(meta.StartRegions) > 0 || len(meta.Factions) > 0 || meta.StartDate != "" || meta.Veteran != nil || meta.HandicapOption || meta.BSPOption || len(meta.StartSystems) > 0 || len(meta.SeaFoxPorts) > 0 {
			c.Problems = append(c.Problems, "Intro.md: max_scale, starting_reputation, start_regions, factions, start_date, veteran, handicap_option, bsp_option, start_systems and sea_fox_ports are only for a Hot Spots campaign (kind: "+KindHotSpots+")")
		}
		c.MaxScale, c.StartingReputation = 0, 0
		return
	}
	c.StartingScale, c.HandicapOption, c.BSPOption = 1, meta.HandicapOption, meta.BSPOption
	if c.MaxScale < 1 {
		c.Problems = append(c.Problems, "Intro.md: a Hot Spots campaign needs max_scale, the highest Scale a command may have (1 or more)")
		c.MaxScale = 1
	}
	if meta.StartDate != "" {
		m, ok := ParseMonth(meta.StartDate)
		if !ok {
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: start_date %q is not a month (YYYY-MM)", meta.StartDate))
		}
		c.StartMonth = m
	}
	if v := meta.Veteran; v != nil {
		switch {
		case v.Scale < 1 || v.Scale > c.MaxScale:
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: veteran scale %d is not a Scale from 1 to max_scale", v.Scale))
		case v.BV < 1 || v.MaxUnits < 1 || v.NamedPilots < 1 || v.PilotSPMin < 0 || v.PilotSPMin > v.PilotSPMax ||
			v.PilotSPMin*v.NamedPilots > v.PilotSP || v.PilotSPMax*v.NamedPilots < v.PilotSP || v.OpenUnits < 0 || v.MostOfADesign < 0:
			c.Problems = append(c.Problems, "Intro.md: veteran needs bv, max_units and named_pilots, and pilot_sp that named_pilots can share between pilot_sp_min and pilot_sp_max each")
		default:
			c.Veteran = v
		}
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
	c.StartSystems = c.regionSystems("start_systems", meta.StartSystems)
	c.SeaFoxPorts = c.regionSystems("sea_fox_ports", meta.SeaFoxPorts)
}

// StartSystem is a star system a Hot Spots command that tracks jumps may start at: its name on the star map (the Sarna kit's, internal/starmap), the name
// the books know it by when that differs (the kit files Kandersteg under Matahari), the region it is in, and a note for the start wizard ("Lyran
// hiring hall").
type StartSystem struct {
	System string `yaml:"system" json:"system"`
	Name   string `yaml:"name" json:"name,omitempty"`
	Region string `yaml:"region" json:"region"`
	Note   string `yaml:"note" json:"note,omitempty"`
}

// Label is what players call the system: the books' name, with the star map's after it when the two differ ("Kandersteg (Matahari)").
func (s StartSystem) Label() string {
	if s.Name == "" || s.Name == s.System {
		return s.System
	}
	return s.Name + " (" + s.System + ")"
}

// TrackingJumps says the campaign offers the optional Tracking Jumps rule: it names systems to start at.
func (c *Campaign) TrackingJumps() bool { return c != nil && len(c.StartSystems) > 0 }

// StartSystem finds the start system of a region by its star map name; false when the region has no such start.
func (c *Campaign) StartSystem(region, system string) (StartSystem, bool) {
	for _, s := range c.StartSystems {
		if strings.EqualFold(s.Region, region) && strings.EqualFold(s.System, strings.TrimSpace(system)) {
			return s, true
		}
	}
	return StartSystem{}, false
}

// SystemLabel is how a system a command is at is shown: its start system's label when it is one ("Kandersteg (Matahari)"), else its star map name.
func (c *Campaign) SystemLabel(system string) string {
	for _, s := range append(append([]StartSystem{}, c.StartSystems...), c.SeaFoxPorts...) {
		if s.System == system {
			return s.Label()
		}
	}
	return system
}

// regionSystems checks a list of Intro.md's systems (start_systems, sea_fox_ports): each a system on the star map in one of the campaign's start regions,
// listed once.
func (c *Campaign) regionSystems(field string, list []StartSystem) []StartSystem {
	m, err := starmap.Load()
	if err != nil {
		c.Problems = append(c.Problems, field+": cannot read the star map: "+err.Error())
		return nil
	}
	var out []StartSystem
	seen := map[string]bool{}
	for _, s := range list {
		name, ok := m.SystemNamed(s.System)
		region, inRegion := c.StartRegion(s.Region)
		switch {
		case !ok:
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: %s: %q is not a system on the star map", field, s.System))
		case !inRegion:
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: %s: %s is in %q, which is not one of start_regions", field, s.System, s.Region))
		case seen[strings.ToLower(region+"|"+name)]:
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: %s lists %s more than once", field, s.System))
		default:
			seen[strings.ToLower(region+"|"+name)] = true
			s.System, s.Region = name, region
			out = append(out, s)
		}
	}
	return out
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

// VeteranStart is a Hot Spots campaign's Veteran Command (Intro.md veteran; Hot Spots: Draconis Reach p. 19): a command starting at a higher Scale with
// more units, money, Reputation and seasoned pilots, for players going straight to the bigger contracts.
type VeteranStart struct {
	Scale         int `yaml:"scale" json:"scale"`                    // the Scale it starts at
	BV            int `yaml:"bv" json:"bv"`                          // its units' base BV, at most
	MaxUnits      int `yaml:"max_units" json:"maxUnits"`             // how many units, at most
	OpenUnits     int `yaml:"open_units" json:"openUnits"`           // how many of them may come from outside its faction's units
	MostOfADesign int `yaml:"most_of_a_design" json:"mostOfADesign"` // how many of any one design, at most (0: no limit)
	Warchest      int `yaml:"warchest" json:"warchest"`
	Reputation    int `yaml:"reputation" json:"reputation"`
	NamedPilots   int `yaml:"named_pilots" json:"namedPilots"`
	PilotSP       int `yaml:"pilot_sp" json:"pilotSP"`        // the SP its named pilots share
	PilotSPMin    int `yaml:"pilot_sp_min" json:"pilotSPMin"` // each pilot's share, at least
	PilotSPMax    int `yaml:"pilot_sp_max" json:"pilotSPMax"` // and at most
}

// Commas writes one of its figures with thousands separators, for the campaign page.
func (v VeteranStart) Commas(n int) string { return format.Commas(n) }

// AsVeteran is a Hot Spots campaign as a Veteran Command starts it: its starting Scale, BV, units, warchest, Reputation and named pilots are the Veteran's.
// A campaign without one is returned as it is.
func (c *Campaign) AsVeteran() *Campaign {
	if !c.HotSpots() || c.Veteran == nil {
		return c
	}
	v := c.Veteran
	cp := *c
	cp.IsVeteran = true
	cp.StartingScale, cp.StartingBV, cp.StartingMinMechs, cp.StartingMaxMechs = v.Scale, v.BV, 1, v.MaxUnits
	cp.StartingWarchest, cp.StartingReputation, cp.StartingNamedPilots, cp.StartingPilotSP = v.Warchest, v.Reputation, v.NamedPilots, 0
	cp.PilotSPPool, cp.PilotSPMin, cp.PilotSPMax = v.PilotSP, v.PilotSPMin, v.PilotSPMax
	cp.OpenUnits, cp.MostOfADesign = v.OpenUnits, v.MostOfADesign
	return &cp
}

// WithBSP is a Hot Spots campaign as a command playing with Battlefield Support Points starts it: its starting BV 500 a Scale less than 'Mech Commander's.
func (c *Campaign) WithBSP() *Campaign {
	cp := *c
	cp.MechCommander = false
	if !cp.IsImport { // an imported command has no starting BV
		cp.StartingBV -= hotspots.MechCommanderStartExtra(cp.StartingScale)
	}
	return &cp
}

// WithMechCommander is the campaign as a command plays it, with 'Mech Commander or with Battlefield Support Points.
func (c *Campaign) WithMechCommander(on bool) *Campaign {
	cp := *c
	cp.MechCommander = on
	return &cp
}

// TrackBV is a track's BV limit at a Scale for the command (hotspots.TrackBV).
func (c *Campaign) TrackBV(scale int) int { return hotspots.TrackBV(scale, c.MechCommander) }

// The command kinds a Hot Spots command may start as, posted by the start wizard.
const (
	StartStandard = "standard"
	StartVeteran  = "veteran"
	StartImport   = "import"
)

// AsImport is a Hot Spots campaign as an imported command starts it (one played before, on paper or elsewhere): any number of units and named pilots, with no
// limit on their BV or SP. Its Scale, Reputation, warchest and month are the player's to say.
func (c *Campaign) AsImport() *Campaign {
	cp := *c
	cp.IsImport = true
	cp.StartingBV, cp.StartingMinMechs, cp.StartingMaxMechs = 0, 0, 0
	return &cp
}

// ForStart is a Hot Spots campaign as a command starting as this kind sees it (StartStandard, StartImport, or StartVeteran when the campaign has a Veteran Command);
// false for a kind it doesn't offer. Any other campaign is returned as it is for "".
func (c *Campaign) ForStart(kind string) (*Campaign, bool) {
	switch {
	case !c.HotSpots():
		return c, kind == ""
	case kind == StartStandard || (kind == "" && c.Veteran == nil):
		return c, true
	case kind == StartVeteran && c.Veteran != nil:
		return c.AsVeteran(), true
	case kind == StartImport:
		return c.AsImport(), true
	}
	return c, false
}

var monthNames = [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

// ParseMonth reads a campaign month written YYYY-MM as year×12 + month − 1.
func ParseMonth(s string) (int, bool) {
	var y, m int
	if n, err := fmt.Sscanf(strings.TrimSpace(s), "%4d-%2d", &y, &m); err != nil || n != 2 || y < 1 || m < 1 || m > 12 {
		return 0, false
	}
	return y*12 + m - 1, true
}

// MonthLabel names a campaign month ("April 3151"), or "" for none (0).
func MonthLabel(month int) string {
	if month <= 0 {
		return ""
	}
	return fmt.Sprintf("%s %d", monthNames[month%12], month/12)
}

// MonthValue is a campaign month as YYYY-MM (a month input's value), or "" for none.
func MonthValue(month int) string {
	if month <= 0 {
		return ""
	}
	return fmt.Sprintf("%04d-%02d", month/12, month%12+1)
}

// VeteranJSON is the campaign's Veteran Command as JSON, for the start wizard ("null" when it has none).
func (c *Campaign) VeteranJSON() string {
	b, _ := json.Marshal(c.Veteran)
	return string(b)
}

// StartMonthLabel names the month a Hot Spots command starts in ("April 3151"), or "".
func (c *Campaign) StartMonthLabel() string { return MonthLabel(c.StartMonth) }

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
