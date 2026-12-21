package mekbay

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCrewRowsAndSetSkills(t *testing.T) {
	draft := ForceDraft{Name: "x", Groups: []GroupDraft{{Units: []UnitDraft{{Unit: "BMAtlas_AS7K", Gunnery: 4, Piloting: 5}, {Unit: "BMLocust_LCT3M", Gunnery: 4, Piloting: 5}}}}}
	for _, v2 := range []bool{false, true} {
		var force map[string]any
		var err error
		if v2 {
			force, err = BuildForceV2("f", time.Now(), draft)
		} else {
			var raw []byte
			raw, err = json.Marshal(BuildForce("f", time.Now(), draft))
			if err == nil {
				err = json.Unmarshal(raw, &force)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		rows := CrewRows(force)
		if len(rows) != 2 || rows[0].Gunnery != 4 || rows[0].Piloting != 5 {
			t.Fatalf("v2=%v rows: %+v", v2, rows)
		}
		SetSkills(force, map[string][2]int{rows[1].ID: {2, 3}})
		got := CrewRows(force)
		if got[0].Gunnery != 4 || got[0].Piloting != 5 || got[1].Gunnery != 2 || got[1].Piloting != 3 {
			t.Errorf("v2=%v after: %+v", v2, got)
		}
	}
}
