package site

import (
	"slices"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/mekbay"
)

func TestEveryScenarioForceResolves(t *testing.T) {
	lib := content.Library{Root: "../../campaigns"}
	cs, err := lib.Campaigns()
	if err != nil {
		t.Fatal(err)
	}
	for i := range cs {
		for j := range cs[i].Scenarios {
			sc := &cs[i].Scenarios[j]
			if len(sc.Forces) == 0 {
				continue
			}
			d, err := opForDraft(cs[i], sc)
			if err != nil {
				t.Errorf("%s/%s: %v", cs[i].Slug, sc.Slug, err)
				continue
			}
			if len(d.Groups) != len(sc.Forces) {
				t.Errorf("%s: %d groups for %d force files", sc.Slug, len(d.Groups), len(sc.Forces))
			}
		}
	}
}

// An OpFor's units with no pilot are named Unit 1, Unit 2... across its groups (Snowblind 18's two opposing forces: 6 + 5 units); a unit with a pilot
// from its file keeps that name, and the numbers skip it.
func TestOpForUnitsAreNamed(t *testing.T) {
	b, _ := aces.BookFor("snowblind")
	so, _ := b.Sortie("18")
	var got []string
	for _, g := range acesOpForDraft(so, "x", nil, nil).Groups {
		for _, u := range g.Units {
			got = append(got, u.Pilot)
		}
	}
	if want := []string{"Unit 1", "Unit 2", "Unit 3", "Unit 4", "Unit 5", "Unit 6", "Unit 7", "Unit 8", "Unit 9", "Unit 10", "Unit 11"}; !slices.Equal(got, want) {
		t.Errorf("18's OpFor: %q", got)
	}
	d := mekbay.ForceDraft{Groups: []mekbay.GroupDraft{{Units: []mekbay.UnitDraft{{}, {Pilot: "Star Commander Alrek"}}}, {Units: []mekbay.UnitDraft{{Pilot: " "}}}}}
	nameOpForUnits(&d)
	if p := []string{d.Groups[0].Units[0].Pilot, d.Groups[0].Units[1].Pilot, d.Groups[1].Units[0].Pilot}; !slices.Equal(p, []string{"Unit 1", "Star Commander Alrek", "Unit 2"}) {
		t.Errorf("named and unnamed: %q", p)
	}
}
