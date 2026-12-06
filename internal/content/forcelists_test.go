package content

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"
	"testing"
)

var listedUnits = regexp.MustCompile(`<div class="listed-units" data-units="([^"]*)">`)

func listedRows(t *testing.T, out string) [][]ForceUnitRow {
	t.Helper()
	var all [][]ForceUnitRow
	for _, m := range listedUnits.FindAllStringSubmatch(out, -1) {
		var rows []ForceUnitRow
		if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &rows); err != nil {
			t.Fatal(err)
		}
		all = append(all, rows)
	}
	return all
}

func TestForceUnitLists(t *testing.T) {
	out := string(forceUnitLists(RenderMarkdown("### OpFor 1\n\n"+
		"- [Summoner E](https://mekbay.com/?gs=cbt&shareUnit=BMThor_E&tab=General) (2/3) Skirmisher: Star Captain Rothgar Mattlov, hex 0414, facing north (force commander)\n"+
		"- [Dire Wolf Widowmaker](https://mekbay.com/?gs=cbt&shareUnit=BMDaishi_Widowmaker&tab=General) (0/0) Juggernaut: Natasha\n"+
		"- [Grizzly](https://mekbay.com/?gs=cbt&shareUnit=BMGrizzly&tab=General)\n\n"+
		"**Emplacements:**\n\n- AC/5 emplacement (4/5): CF 60, hex 1304\n\n"+
		"Mixed:\n\n- [Nova Prime](https://mekbay.com/?gs=cbt&shareUnit=BMBlackHawk_Prime&tab=General) (3/4)\n- a note\n\n"+
		"Unknown:\n\n- [Nothing](https://mekbay.com/?gs=cbt&shareUnit=BMNoSuchMech_X&tab=General) (3/4)\n", false)))

	lists := listedRows(t, out)
	if len(lists) != 1 || len(lists[0]) != 3 {
		t.Fatalf("only the list of known units becomes rows (not the emplacements, a list with another line, or an unknown unit): %v\n%s", lists, out)
	}
	thor, dire, grizzly := lists[0][0], lists[0][1], lists[0][2]
	if thor.Name != "Summoner" || thor.Model != "E" || thor.Unit != "BMThor_E" || thor.BV <= 0 || thor.Icon == "" || thor.Card == nil || thor.MekBayURL == "" {
		t.Errorf("a row is the catalog's unit, by its Clan name: %+v", thor)
	}
	if thor.Gunnery == nil || *thor.Gunnery != 2 || *thor.Piloting != 3 || thor.Card.Gunnery != 2 || thor.Card.SkillBV <= thor.BV {
		t.Errorf("the line's skills are the crew's and its card's: %+v", thor)
	}
	if !thor.Commander || thor.Pilot != "Star Captain Rothgar Mattlov" || thor.Note != "hex 0414, facing north" {
		t.Errorf("after the colon: the pilot, then the note, the force commander marked: %+v", thor)
	}
	if dire.Gunnery == nil || *dire.Gunnery != 0 || *dire.Piloting != 0 || dire.Commander || dire.Pilot != "Natasha" || dire.Note != "" {
		t.Errorf("a 0/0 crew is still a crew: %+v", dire)
	}
	if grizzly.Gunnery != nil || grizzly.Piloting != nil || grizzly.Pilot != "" {
		t.Errorf("a unit without skills has no crew: %+v", grizzly)
	}
	// The list stays inside its box, for a page without scripts; the other lists are untouched.
	if !strings.Contains(out, `<a href="https://mekbay.com/?gs=cbt&amp;shareUnit=BMThor_E`) || !strings.Contains(out, "<li>AC/5 emplacement (4/5): CF 60, hex 1304</li>") ||
		!strings.Contains(out, "<li>a note</li>") {
		t.Errorf("the lists are kept: %s", out)
	}
}

// Refusal War's OpFor lists all become rows.
func TestCampaignForceUnitLists(t *testing.T) {
	c, ok := Library{Root: "../../campaigns"}.Campaign("refusalwar")
	if !ok {
		t.Fatal("no Refusal War")
	}
	sc, _ := c.Scenario("scenario_004")
	lists := listedRows(t, string(sc.SetupHTML))
	if len(lists) != 3 || len(lists[0]) != 2 || len(lists[1]) != 2 || len(lists[2]) != 2 {
		t.Fatalf("the allies, OpFor 1 and OpFor 2 are rows: %v", lists)
	}
	if hesta := lists[1][0]; !hesta.Commander || hesta.Pilot != "Star Commander Hesta" || hesta.Note != "hex 0414, facing north" {
		t.Errorf("OpFor 1's commander: %+v", hesta)
	}
	if savior := lists[0][1]; savior.Pilot != "Savior crew" || savior.Note != "the easternmost road hex" {
		t.Errorf("the Savior: %+v", savior)
	}
}
