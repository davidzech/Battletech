package content

import "testing"

// Every type of track the hot spots' briefs name, and the ones the book prints as the generic eleven, has its rules.
func TestTrackRules(t *testing.T) {
	c, _ := Library{Root: "../../campaigns"}.Campaign("hotspots")
	for _, name := range []string{"Assault", "Breakthrough", "Defend", "Flank", "Meeting Engagement", "Objective Raid", "Pursuit", "Pushback", "Recon", "Retreat", "Strike",
		"Duel", "Bio-Gen Raid", "Oxen Intercept", "Flashpoint"} {
		rules := c.RulesFor(name)
		if len(rules) == 0 || rules[0].Name != name {
			t.Errorf("%s: %d rules, first %q", name, len(rules), func() string {
				if len(rules) > 0 {
					return rules[0].Name
				}
				return ""
			}())
		}
	}
	if r := c.RulesFor("Recon"); len(r) != 2 || r[1].Name != "Scanning" {
		t.Errorf("Recon scans: %+v", r)
	}
	if r := c.RulesFor("Assault"); len(r) != 1 {
		t.Errorf("Assault doesn't scan: %d rules", len(r))
	}
	if c.RulesFor("Nonesuch") != nil {
		t.Error("rules for a track the book doesn't have")
	}
	for _, p := range c.Problems {
		t.Errorf("problem: %s", p)
	}
}
