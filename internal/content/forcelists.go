package content

import (
	"encoding/json"
	"html"
	"html/template"
	"regexp"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/catalog"
)

// A Setup.md's lists of units (an OpFor's, the allies', a pool of provided mechs) are written as Markdown, one unit per line, each a link to the unit's
// MekBay page: `[Nova Prime](https://mekbay.com/?...shareUnit=BMBlackHawk_Prime...) (3/4) Skirmisher: Star Commander Alrek, hex 2113 (force commander)`.
// Rendered, such a list becomes a box of unit rows (MechRow, by forcelist.js), as an Aces sortie lists its opposing force: the unit with its crew's skills,
// the force commander marked, and under the row the pilot and where the unit deploys. The list itself stays inside the box, for a page without scripts.

// ForceUnitRow is a unit of a scenario's unit list as its row shows it: the fields MechRow reads (the site's unit view's names), the crew's skills when the
// line gives them, its pilot, whether it commands its force, and the rest of its line (where it deploys, its orders).
type ForceUnitRow struct {
	Name      string            `json:"name"`
	Model     string            `json:"model"`
	Icon      string            `json:"icon"`
	Class     string            `json:"class"`
	Role      string            `json:"role"`
	Tons      float64           `json:"tons"`
	BV        int               `json:"bv"`
	Unit      string            `json:"unit"`
	MekBayURL string            `json:"mekbayUrl"`
	Card      *catalog.UnitCard `json:"card"`
	Gunnery   *int              `json:"gunnery,omitempty"`
	Piloting  *int              `json:"piloting,omitempty"`
	Pilot     string            `json:"pilot,omitempty"`
	Commander bool              `json:"commander,omitempty"`
	Note      string            `json:"note,omitempty"`
}

var (
	// htmlList is a rendered list with no list inside it; listItem one of its items.
	htmlList = regexp.MustCompile(`(?s)<ul>\n((?:<li>.*?</li>\n)+)</ul>\n?`)
	listItem = regexp.MustCompile(`(?s)<li>(.*?)</li>\n`)
	// unitItem is an item that starts with a link to a unit's MekBay page (the renderer's own link, annotated or not), then the rest of the line.
	unitItem = regexp.MustCompile(`(?s)\A(?:<p>)?<a href="(https://(?:www\.)?mekbay\.com/[^"]*)"[^>]*>.*?</a>(.*?)(?:</p>)?\z`)
	// unitRest is the rest of a unit's line: its crew's skills, its role (the catalog's, so not kept), and after a colon its pilot and notes.
	unitRest   = regexp.MustCompile(`(?s)\A\s*(?:\(([0-8])/([0-8])\))?\s*([A-Za-z ]*?)\s*(?::\s*(.*))?\z`)
	anyTag     = regexp.MustCompile(`<[^>]*>`)
	commanderT = regexp.MustCompile(`\s*\(force commander\)`)
)

// forceUnitLists turns every list of the rendered HTML whose items are all lines of known units into a box of unit rows (see above); other lists are
// left as they are.
func forceUnitLists(out template.HTML) template.HTML {
	return template.HTML(htmlList.ReplaceAllStringFunc(string(out), func(list string) string {
		items := listItem.FindAllStringSubmatch(htmlList.FindStringSubmatch(list)[1], -1)
		rows := make([]ForceUnitRow, 0, len(items))
		for _, it := range items {
			r, ok := forceUnitRow(it[1])
			if !ok {
				return list
			}
			rows = append(rows, r)
		}
		data, err := json.Marshal(rows)
		if err != nil || len(rows) == 0 {
			return list
		}
		return `<div class="listed-units" data-units="` + html.EscapeString(string(data)) + `">` + strings.TrimSuffix(list, "\n") + "</div>\n"
	}))
}

// NewForceUnitRow is a unit as a row of a force list, with no crew yet.
func NewForceUnitRow(u catalog.Unit) ForceUnitRow {
	r := ForceUnitRow{Class: u.Class, Role: catalog.RoleLabel(u), Tons: u.Tons, BV: u.BV, Icon: catalog.IconURL(u), Unit: u.Name, MekBayURL: catalog.PageURL(u.Name),
		Card: catalog.CardFor(u)}
	r.Name, r.Model = catalog.Names(u)
	return r
}

// SetSkills gives the row's crew their skills, and its unit card the BV they make.
func (r *ForceUnitRow) SetSkills(g, p int) {
	r.Gunnery, r.Piloting = &g, &p
	r.Card.Gunnery, r.Card.Piloting, r.Card.SkillBV = g, p, catalog.AdjustedBV(r.BV, g, p)
}

// forceUnitRow reads one list item as a unit's line; false when it isn't one (no link to a known unit first, or a rest that isn't skills, role, pilot).
func forceUnitRow(item string) (ForceUnitRow, bool) {
	m := unitItem.FindStringSubmatch(item)
	if m == nil {
		return ForceUnitRow{}, false
	}
	u, ok := catalog.ByName(shareUnitParam(m[1]))
	if !ok {
		return ForceUnitRow{}, false
	}
	rest := unitRest.FindStringSubmatch(html.UnescapeString(anyTag.ReplaceAllString(m[2], "")))
	if rest == nil {
		return ForceUnitRow{}, false
	}
	r := NewForceUnitRow(u)
	if rest[1] != "" {
		g, _ := strconv.Atoi(rest[1])
		p, _ := strconv.Atoi(rest[2])
		r.SetSkills(g, p)
	}
	tail := strings.TrimSpace(rest[4])
	if commanderT.MatchString(tail) {
		r.Commander = true
		tail = strings.TrimSpace(commanderT.ReplaceAllString(tail, ""))
	}
	// The pilot is the tail's first part, the rest says where the unit deploys and what else holds for it.
	pilot, note, _ := strings.Cut(tail, ", ")
	r.Pilot, r.Note = strings.TrimSpace(pilot), strings.TrimSpace(note)
	return r, true
}

// shareUnitParam is the MekBay unit ID a rendered link to mekbay.com opens.
func shareUnitParam(href string) string {
	_, q, _ := strings.Cut(html.UnescapeString(href), "?")
	for kv := range strings.SplitSeq(q, "&") {
		if k, v, _ := strings.Cut(kv, "="); k == "shareUnit" {
			return v
		}
	}
	return ""
}
