package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hot Spots is one campaign: a command by Hot Spots: Draconis Reach's rules, starting in the region of either book in April 3151. The standard start is the
// book's (Scale 1: 3,000 BV of one or two 'Mechs, 3,000 SP, Reputation 1, two named pilots with 150 SP), the Veteran Command its optional bigger one (Scale 3:
// 12,000 BV of up to nine units, two of them from outside its faction's and no more than two of a design, 6,000 SP, Reputation 5, four pilots sharing 4,000 SP,
// 500 to 2,000 each), and a new named pilot costs 150 SP and begins with none.
func TestHotSpotsCampaign(t *testing.T) {
	lib := Library{Root: "../../campaigns"}
	c, ok := lib.Campaign("hotspots")
	if !ok {
		t.Fatal("Hot Spots should load, with no scenarios")
	}
	if !c.HotSpots() || c.Label != "Hot Spots Mercenaries Campaign" || len(c.Scenarios) != 0 || len(c.Problems) != 0 {
		t.Fatalf("hot spots %v, label %q, %d scenarios, problems %v", c.HotSpots(), c.Label, len(c.Scenarios), c.Problems)
	}
	if c.StartingBV != 3500 || c.StartingMinMechs != 1 || c.StartingMaxMechs != 2 || c.StartingWarchest != 3000 || c.StartingReputation != 1 ||
		c.StartingNamedPilots != 2 || c.StartingPilotSP != 150 || c.PilotLimit() != 4 || c.RecruitCost != 150 || c.RecruitPilotSP != 0 || c.MVPSP != 20 {
		t.Errorf("not the book's start: %+v", c)
	}
	if c.StartingScale != 1 || c.MaxScale != 3 || c.KindLabel() != "Hot Spots" || c.StartMonthLabel() != "April 3151" || !c.HandicapOption {
		t.Errorf("scale %d of %d, kind label %q, start %q", c.StartingScale, c.MaxScale, c.KindLabel(), c.StartMonthLabel())
	}
	if strings.Join(c.StartRegions, "|") != "Hinterlands|Draconis Reach" || c.StartRegionsJSON() != `["Hinterlands","Draconis Reach"]` {
		t.Errorf("start regions %v", c.StartRegions)
	}
	if c.InRegion("Hinterlands").Label != "Hot Spots: Hinterlands" || c.InRegion("").Label != c.Label || c.Label != "Hot Spots Mercenaries Campaign" {
		t.Error("a command's campaign is titled after its region")
	}
	if l := c.InRegion("Hinterlands").TitleLines(); len(l) != 2 || l[0] != "Hot Spots:" || l[1] != "Hinterlands" || len(c.TitleLines()) != 1 {
		t.Errorf("the title's lines: %q", l)
	}
	if !strings.HasPrefix(c.RegionBannerURL("Hinterlands"), "/classic/hotspots/images/hinterlands-banner.jpg?v=") || !strings.HasPrefix(c.RegionBannerURL("Draconis Reach"), "/classic/hotspots/images/draconis-reach-banner.jpg?v=") ||
		c.RegionBannerURL("Periphery") != "" {
		t.Errorf("region banners: %v", c.RegionBanners)
	}
	// The optional Tracking Jumps rule starts a command at one of its region's hiring halls, named as the star map names them.
	if !c.TrackingJumps() || len(c.StartSystems) != 3 {
		t.Errorf("start systems %+v", c.StartSystems)
	}
	if s, ok := c.StartSystem("hinterlands", "matahari"); !ok || s.Label() != "Kandersteg (Matahari)" || s.System != "Matahari" {
		t.Errorf("Kandersteg: %+v %v", s, ok)
	}
	if s, ok := c.StartSystem("Draconis Reach", "Tybalt"); !ok || s.Label() != "Tybalt" {
		t.Errorf("Tybalt: %+v %v", s, ok)
	}
	if _, ok := c.StartSystem("Hinterlands", "Tybalt"); ok {
		t.Error("Tybalt is not a Hinterlands start")
	}
	if c.SystemLabel("Matahari") != "Kandersteg (Matahari)" || c.SystemLabel("Galatea") != "Galatea" {
		t.Error("system labels")
	}
	if r, ok := c.StartRegion(" hinterlands "); !ok || r != "Hinterlands" {
		t.Errorf("a region is found whatever its case: %q %v", r, ok)
	}
	if _, ok := c.StartRegion("Periphery"); ok {
		t.Error("a region the campaign doesn't list is refused")
	}
	var factions []string
	for _, f := range c.Factions {
		factions = append(factions, f.Name+"|"+f.Era)
	}
	if strings.Join(factions, ",") != "Mercenary|ilClan,Lyran Commonwealth|ilClan,Clan Jade Falcon|ilClan,Pirates|ilClan,Draconis Combine|ilClan,Federated Suns|ilClan,Republic of the Sphere|Late Republic" {
		t.Errorf("factions %v", factions)
	}
	region := func(r string) (names []string) {
		for _, f := range c.FactionsIn(r) {
			names = append(names, f.Name)
		}
		return names
	}
	if dr, hl := strings.Join(region("Draconis Reach"), ","), strings.Join(region("Hinterlands"), ","); dr != "Mercenary,Draconis Combine,Federated Suns,Republic of the Sphere" ||
		hl != "Mercenary,Lyran Commonwealth,Clan Jade Falcon,Pirates" {
		t.Errorf("each region's backgrounds: %s; %s", dr, hl)
	}
	if f, ok := c.FactionNamed("pirates"); !ok || f.Name != "Pirates" {
		t.Errorf("a faction is found whatever its case: %+v", f)
	}
	if dc := c.ForFaction("Draconis Combine"); dc.AvailabilityFaction != "Draconis Combine" || dc.AvailabilityEra != "ilClan" || c.AvailabilityFaction != "" {
		t.Errorf("a Draconis Combine command: %q %q", dc.AvailabilityFaction, dc.AvailabilityEra)
	}
	if rots := c.ForFaction("Republic of the Sphere"); rots.AvailabilityEra != "Late Republic" || c.AvailabilityEra != "ilClan" {
		t.Errorf("a Republic of the Sphere command buys from its Late Republic list: %q", rots.AvailabilityEra)
	}
	if custom := c.ForFaction(""); custom.AvailabilityFaction != "" || custom.AvailabilityEra != "ilClan" {
		t.Errorf("a Custom command: %q %q", custom.AvailabilityFaction, custom.AvailabilityEra)
	}
	vet, ok := c.ForStart(StartVeteran)
	if !ok || !vet.IsVeteran || vet.StartingScale != 3 || vet.StartingBV != 13500 || vet.StartingMaxMechs != 9 || vet.StartingMinMechs != 1 || vet.StartingWarchest != 6000 ||
		vet.StartingReputation != 5 || vet.StartingNamedPilots != 4 || vet.PilotSPPool != 4000 || vet.PilotSPMin != 500 || vet.PilotSPMax != 2000 || vet.OpenUnits != 2 || vet.MostOfADesign != 2 {
		t.Errorf("the Veteran Command: %+v", vet)
	}
	if c.IsVeteran || c.StartingBV != 3500 || c.PilotSPPool != 0 {
		t.Error("AsVeteran must not change the campaign it is given")
	}
	// 'Mech Commander is the default; with Battlefield Support Points a command starts with 500 BV a Scale less, and its tracks get 3,640 BV a Scale.
	if !c.BSPOption || c.WithBSP().StartingBV != 3000 || vet.WithBSP().StartingBV != 12000 || c.StartingBV != 3500 {
		t.Errorf("with BSP: %d, a Veteran's %d", c.WithBSP().StartingBV, vet.WithBSP().StartingBV)
	}
	if c.WithMechCommander(true).TrackBV(2) != 7000 || c.WithMechCommander(false).TrackBV(2) != 7280 {
		t.Errorf("track BV: %d %d", c.WithMechCommander(true).TrackBV(2), c.WithMechCommander(false).TrackBV(2))
	}
	if std, ok := c.ForStart(StartStandard); !ok || std != c {
		t.Error("the standard start is the campaign's own figures")
	}
	if _, ok := c.ForStart(""); ok {
		t.Error("a campaign with a Veteran Command needs the kind of start chosen")
	}
	if _, ok := c.ForStart("elite"); ok {
		t.Error("a kind of start the campaign doesn't offer is refused")
	}
	rw, _ := lib.Campaign("refusalwar")
	if same, ok := rw.ForStart(""); rw.HotSpots() || !ok || same != rw || rw.AsVeteran() != rw || rw.KindLabel() != "Classic BattleTech" || rw.RecruitPilotSP != rw.StartingPilotSP || rw.StartRegions != nil {
		t.Errorf("Refusal War is a narrative campaign, its recruits starting with its pilots' SP: %+v", rw)
	}
}

// A campaign month is written YYYY-MM and kept as year×12 + month − 1.
func TestMonths(t *testing.T) {
	for in, want := range map[string]string{"3151-04": "April 3151", "3152-12": "December 3152", " 3152-01 ": "January 3152"} {
		m, ok := ParseMonth(in)
		if !ok || MonthLabel(m) != want || strings.TrimSpace(in) != MonthValue(m) {
			t.Errorf("%q: %d %v %q %q", in, m, ok, MonthLabel(m), MonthValue(m))
		}
	}
	for _, bad := range []string{"", "3151", "3151-13", "3151-00", "April 3151", "0-01"} {
		if _, ok := ParseMonth(bad); ok {
			t.Errorf("%q is not a month", bad)
		}
	}
	if MonthLabel(0) != "" || MonthValue(0) != "" {
		t.Error("no month reads as nothing")
	}
}

// Hot Spots settings are checked: a kind the site doesn't know, Hot Spots settings on a narrative campaign, a Hot Spots campaign without max_scale, a start
// date that isn't a month and a Veteran Command that doesn't add up are problems; a narrative campaign still needs a scenario to be a campaign at all.
func TestHotSpotsSettingsAreChecked(t *testing.T) {
	root := t.TempDir()
	mk := func(slug, intro string, scenario bool) {
		dir := filepath.Join(root, slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if scenario {
			if err := os.MkdirAll(filepath.Join(dir, "Scenario_000"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "Intro.md"), []byte(intro), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("oddkind", "---\nkind: sandbox\n---\n", true)
	mk("scaled", "---\nmax_scale: 2\nstarting_reputation: 1\n---\n", true)
	mk("noscale", "---\nkind: hot_spots\n---\n", false)
	mk("tworegions", "---\nkind: hot_spots\nmax_scale: 1\nstart_regions: [Galatea, galatea, Outworlds]\n---\n", false)
	mk("factions", "---\nkind: hot_spots\nmax_scale: 1\nstart_regions: [Galatea]\navailability_era: ilClan\nfactions: [Mercenary, mercenary, Custom, Atlantis, {name: Clan Wolf, era: Clan Invasion, regions: [galatea, Terra]}]\n---\n", false)
	mk("banners", "---\nkind: hot_spots\nmax_scale: 1\nstart_regions: [Galatea]\nregion_banners: {galatea: images/missing.jpg, Terra: images/terra.jpg}\n---\n", false)
	mk("factionnoera", "---\nkind: hot_spots\nmax_scale: 1\nstart_regions: [Galatea]\nfactions: [Mercenary]\n---\n", false)
	mk("factionkey", "---\nkind: hot_spots\nmax_scale: 1\nstart_regions: [Galatea]\navailability_era: ilClan\nfactions: [{name: Mercenary, year: 3151}]\n---\n", false)
	mk("veteran", "---\nkind: hot_spots\nmax_scale: 3\nstart_regions: [Galatea]\nstart_date: April 3151\nveteran: {scale: 4, bv: 12000, max_units: 9, named_pilots: 4, pilot_sp: 4000, pilot_sp_max: 2000}\n---\n", false)
	mk("vetpool", "---\nkind: hot_spots\nmax_scale: 3\nstart_regions: [Galatea]\nveteran: {scale: 3, bv: 12000, max_units: 9, named_pilots: 4, pilot_sp: 4000, pilot_sp_min: 500, pilot_sp_max: 900}\n---\n", false)
	mk("vetkey", "---\nkind: hot_spots\nmax_scale: 3\nstart_regions: [Galatea]\nveteran: {scale: 3, edge: 2}\n---\n", false)
	mk("narrativevet", "---\nstart_date: 3151-04\n---\n", true)
	mk("empty", "---\nmin_players: 1\n---\n", false)
	mk("systems", "---\nkind: hot_spots\nmax_scale: 1\nstart_regions: [Galatea]\nstart_systems: [{system: Atlantis, region: Galatea}, {system: Tybalt, region: Terra}, {system: galatea, region: galatea}, {system: Galatea, region: Galatea}, {system: Galatea, region: Galatea, hall: B}]\n---\n", false)
	mk("narrativesystems", "---\nstart_systems: [{system: Galatea, region: Galatea}]\n---\n", true)
	lib := Library{Root: root}
	problem := func(slug, want string) {
		t.Helper()
		c, ok := lib.Campaign(slug)
		if !ok || !strings.Contains(strings.Join(c.Problems, "\n"), want) {
			t.Errorf("%s should load with a problem saying %q: %+v", slug, want, c)
		}
	}
	problem("oddkind", `kind "sandbox" is not a kind of campaign`)
	problem("scaled", "only for a Hot Spots campaign")
	problem("noscale", "needs max_scale")
	problem("noscale", "needs start_regions")
	problem("tworegions", `start_regions lists "galatea" more than once`)
	problem("factions", `factions lists "mercenary" more than once`)
	problem("factions", `factions lists "Custom" more than once, or a blank one or Custom`)
	problem("factions", `faction "Atlantis" has no units known in the ilClan era`)
	problem("factions", `faction "Clan Wolf" names the region "Terra", not one of start_regions`)
	problem("factionnoera", "factions need availability_era")
	problem("banners", `region_banners Galatea "images/missing.jpg" is not in the campaign's folder`)
	problem("banners", `region_banners names "Terra", not one of start_regions`)
	problem("factionkey", "field year not found in a faction")
	problem("veteran", `start_date "April 3151" is not a month (YYYY-MM)`)
	problem("veteran", "veteran scale 4 is not a Scale from 1 to max_scale")
	problem("vetpool", "pilot_sp that named_pilots can share")
	problem("vetkey", "field edge not found")
	problem("narrativevet", "only for a Hot Spots campaign")
	problem("systems", `start_systems: "Atlantis" is not a system on the star map`)
	problem("systems", `start_systems: Tybalt is in "Terra", which is not one of start_regions`)
	problem("systems", "start_systems lists Galatea more than once")
	problem("systems", "field hall not found")
	problem("narrativesystems", "only for a Hot Spots campaign")
	for _, slug := range []string{"veteran", "vetpool"} {
		if c, _ := lib.Campaign(slug); c.Veteran != nil {
			t.Errorf("%s: a Veteran Command with a problem isn't offered", slug)
		}
	}
	if c, _ := lib.Campaign("factions"); len(c.Factions) != 2 || c.Factions[1].Era != "Clan Invasion" || strings.Join(c.Factions[1].Regions, ",") != "Galatea" {
		t.Errorf("the factions kept: %+v", c.Factions)
	}
	if c, _ := lib.Campaign("tworegions"); strings.Join(c.StartRegions, "|") != "Galatea|Outworlds" {
		t.Errorf("a region listed twice is kept once: %v", c.StartRegions)
	}
	if c, _ := lib.Campaign("scaled"); c.MaxScale != 0 || c.StartingReputation != 0 {
		t.Errorf("a narrative campaign's Scale settings are ignored: %+v", c)
	}
	if c, _ := lib.Campaign("noscale"); c.MaxScale != 1 {
		t.Errorf("a Hot Spots campaign without max_scale has Scale 1 only: %+v", c)
	}
	if _, ok := lib.Campaign("empty"); ok {
		t.Error("a narrative campaign with no scenarios is not a campaign")
	}
}

// A new command's unspent starting BV is worth 1 SP a BV; a force at or over the limit, or another campaign, gets nothing.
func TestUnspentBVSP(t *testing.T) {
	c := &Campaign{Kind: KindHotSpots, StartingBV: 3500}
	for bv, want := range map[int]int{0: 3500, 2823: 677, 3500: 0, 3600: 0} {
		if got := c.UnspentBVSP(bv); got != want {
			t.Errorf("%d BV: %d SP, want %d", bv, got, want)
		}
	}
	if got := (&Campaign{StartingBV: 3500}).UnspentBVSP(100); got != 0 {
		t.Errorf("a narrative campaign: %d SP", got)
	}
}
