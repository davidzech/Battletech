package content

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The Command Complications tables (Complications.md front matter), distilled to what changes play: a hot spot's id (or `random`) and rows by roll.

// ComplicationRow is one result of a table: the rolls it covers (To 0 means no upper end) and what it does. Side, when set, limits it to that contract side.
type ComplicationRow struct {
	Roll string `yaml:"roll" json:"-"`
	Side string `yaml:"side" json:"-"`
	Text string `yaml:"text" json:"text"`
	From int    `yaml:"-" json:"from"`
	To   int    `yaml:"-" json:"to"`
}

// ComplicationTable is a hot spot's (or the random contracts') table.
type ComplicationTable struct {
	HotSpot string            `yaml:"hot_spot"`
	Rows    []ComplicationRow `yaml:"rows"`
}

var complicationRoll = regexp.MustCompile(`^(\d+)(?:(\+)|-(\d+))?$`)

// ComplicationTableFor is the rows for a contract side (the rows of no side and that side's), for a hot spot id or "random".
func (c *Campaign) ComplicationTableFor(hotSpot, side string) []ComplicationRow {
	var out []ComplicationRow
	for _, t := range c.ComplicationTables {
		if t.HotSpot != hotSpot {
			continue
		}
		for _, r := range t.Rows {
			if r.Side == "" || r.Side == side {
				out = append(out, r)
			}
		}
	}
	return out
}

func (c *Campaign) loadComplications(dir string) {
	var meta struct {
		Tables []ComplicationTable `yaml:"tables"`
	}
	if _, err := readMarkdown(filepath.Join(dir, "Complications.md"), &meta); err != nil {
		c.Problems = append(c.Problems, "Complications.md: "+err.Error())
		return
	}
	if len(meta.Tables) == 0 {
		return
	}
	bad := func(f string, a ...any) { c.Problems = append(c.Problems, "Complications.md: "+fmt.Sprintf(f, a...)) }
	known := map[string]bool{"random": true}
	for _, h := range c.HotSpotList {
		known[h.ID] = true
	}
	seen := map[string]bool{}
	for ti, t := range meta.Tables {
		if !known[t.HotSpot] || seen[t.HotSpot] {
			bad("%q is not a hot spot (or random), or has two tables", t.HotSpot)
			continue
		}
		seen[t.HotSpot] = true
		for i := range t.Rows {
			r := &t.Rows[i]
			m := complicationRoll.FindStringSubmatch(strings.TrimSpace(r.Roll))
			if m == nil || strings.TrimSpace(r.Text) == "" {
				bad("%s: row %q is not a roll like 5, 4-5 or 7+ with a text", t.HotSpot, r.Roll)
				continue
			}
			r.From, _ = strconv.Atoi(m[1])
			switch {
			case m[2] == "+":
				r.To = 0
			case m[3] != "":
				r.To, _ = strconv.Atoi(m[3])
			default:
				r.To = r.From
			}
			if r.To != 0 && r.To < r.From {
				bad("%s: row %q runs backwards", t.HotSpot, r.Roll)
			}
		}
		meta.Tables[ti] = t
	}
	c.ComplicationTables = meta.Tables
}
