package content

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Hot Spots is one campaign: a command by Hot Spots: Draconis Reach's rules, starting in the region of either book. Scale 1 is the book's start (3,000 BV of
// one or two 'Mechs, 3,000 SP, Reputation 1, two named pilots with 150 SP), a new named pilot costs 150 SP and begins with none, and a higher Scale, up to
// the book's 3, multiplies the start.
func TestHotSpotsCampaign(t *testing.T) {
	lib := Library{Root: "../../campaigns"}
	c, ok := lib.Campaign("hotspots")
	if !ok {
		t.Fatal("Hot Spots should load, with no scenarios")
	}
	if !c.HotSpots() || c.Label != "Hot Spots Mercenaries Campaign" || len(c.Scenarios) != 0 || len(c.Problems) != 0 {
		t.Fatalf("hot spots %v, label %q, %d scenarios, problems %v", c.HotSpots(), c.Label, len(c.Scenarios), c.Problems)
	}
	if c.StartingBV != 3000 || c.StartingMinMechs != 1 || c.StartingMaxMechs != 2 || c.StartingWarchest != 3000 || c.StartingReputation != 1 ||
		c.StartingNamedPilots != 2 || c.StartingPilotSP != 150 || c.PilotLimit() != 4 || c.RecruitCost != 150 || c.RecruitPilotSP != 0 || c.MVPSP != 20 {
		t.Errorf("not the book's start: %+v", c)
	}
	if strings.Join(intStrings(c.Scales()), ",") != "1,2,3" || c.KindLabel() != "Hot Spots" {
		t.Errorf("scales %v, kind label %q", c.Scales(), c.KindLabel())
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
	if c.RegionBannerURL("Hinterlands") != "/classic/hotspots/images/hinterlands-banner.jpg" || c.RegionBannerURL("Draconis Reach") != "/classic/hotspots/images/draconis-reach-banner.jpg" ||
		c.RegionBannerURL("Periphery") != "" {
		t.Errorf("region banners: %v", c.RegionBanners)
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
	s3 := c.AtScale(3)
	if s3.StartingBV != 9000 || s3.StartingMaxMechs != 6 || s3.StartingWarchest != 9000 || s3.StartingMinMechs != 1 || s3.StartingNamedPilots != 2 {
		t.Errorf("at Scale 3: %+v", s3)
	}
	if c.StartingBV != 3000 {
		t.Error("AtScale must not change the campaign it is given")
	}
	if c.AtScale(0) != c || c.AtScale(4) != c {
		t.Error("a Scale out of range leaves the campaign as it is")
	}
	rw, _ := lib.Campaign("refusalwar")
	if rw.HotSpots() || rw.Scales() != nil || rw.AtScale(2) != rw || rw.KindLabel() != "Classic BattleTech" || rw.RecruitPilotSP != rw.StartingPilotSP || rw.StartRegions != nil {
		t.Errorf("Refusal War is a narrative campaign, its recruits starting with its pilots' SP: %+v", rw)
	}
}

func intStrings(ns []int) []string {
	var out []string
	for _, n := range ns {
		out = append(out, strconv.Itoa(n))
	}
	return out
}

// Hot Spots settings are checked: a kind the site doesn't know, Scale settings on a narrative campaign, and a Hot Spots campaign without max_scale are
// problems; a narrative campaign still needs a scenario to be a campaign at all.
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
	mk("empty", "---\nmin_players: 1\n---\n", false)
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
		t.Errorf("a Hot Spots campaign without max_scale starts at Scale 1 only: %+v", c)
	}
	if _, ok := lib.Campaign("empty"); ok {
		t.Error("a narrative campaign with no scenarios is not a campaign")
	}
}
