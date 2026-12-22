package content

import (
	"html/template"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// The rules of the tracks (a Hot Spots campaign's Tracks/ folder): the book's text for each type of track and the hot spots' own tracks, copied as the book
// prints them (Catalyst Game Labs publishes the track rules). The rules every track follows (Commander, Forced Withdrawal, Crippling Damage) are left out:
// players know them. A file's front matter names the track; its body is the text.

// TrackRule is one file of Tracks/: the rules of a track (Name), or a rule the tracks listed in With use (Scanning).
type TrackRule struct {
	Name string `yaml:"name"`
	// HotSpot is the hot spot whose own track it is (a note; tracks are found by name).
	HotSpot string   `yaml:"hot_spot"`
	With    []string `yaml:"with"`
	// Source is where the book prints it, as a note under the text.
	Source string        `yaml:"source"`
	HTML   template.HTML `yaml:"-"`
}

func (c *Campaign) loadTrackRules(dir string) {
	entries, err := os.ReadDir(filepath.Join(dir, "Tracks"))
	if err != nil {
		return // a campaign without track rules
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		var r TrackRule
		body, err := readMarkdown(filepath.Join(dir, "Tracks", e.Name()), &r)
		if err != nil || strings.TrimSpace(r.Name) == "" || strings.TrimSpace(body) == "" {
			c.Problems = append(c.Problems, "Tracks/"+e.Name()+": needs a name in its front matter and a text")
			if err != nil {
				c.Problems[len(c.Problems)-1] += " (" + err.Error() + ")"
			}
			continue
		}
		r.HTML = RenderMarkdown(body, false)
		c.TrackRules = append(c.TrackRules, r)
	}
	sort.SliceStable(c.TrackRules, func(i, j int) bool { return c.TrackRules[i].Name < c.TrackRules[j].Name })
}

// RulesFor are the rules to show for a track of this type: its own, then Scanning when it uses it. Empty for a track the
// campaign has no text for.
func (c *Campaign) RulesFor(track string) []TrackRule {
	var own, with []TrackRule
	for _, r := range c.TrackRules {
		switch {
		case slices.ContainsFunc(r.With, func(w string) bool { return strings.EqualFold(w, track) }):
			with = append(with, r)
		case strings.EqualFold(r.Name, track):
			own = append(own, r)
		}
	}
	if len(own) == 0 {
		return nil
	}
	return append(own, with...)
}
