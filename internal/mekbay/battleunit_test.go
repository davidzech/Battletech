package mekbay

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// A unit taken out of a battle force mid-battle and put back is where it was, as it was, in either version: by place in its group; not twice; and the force's
// timestamp moves on past the saved one, so an open page takes the change.
func TestTakeAndPutBackUnit(t *testing.T) {
	now := time.Now().UTC()
	draft := ForceDraft{Name: "P1", System: SystemAS, Groups: []GroupDraft{
		{Name: "Command", Units: []UnitDraft{{Unit: "BMMadCat_Prime", ID: "u1", Pilot: "Steve", Commander: true}}},
		{Name: "Battle", Units: []UnitDraft{{Unit: "BMLoki_Prime", ID: "u2"}, {Unit: "BMBlackHawk_Prime", ID: "u3", ArmorLost: 2}, {Unit: "BMLoki_Prime", ID: "u4"}}},
	}}
	for _, v2 := range []bool{false, true} {
		var built any
		var err error
		if v2 {
			built, err = buildASForceV2("force", now, draft)
		} else {
			built = buildASForce("force", now, draft)
		}
		if err != nil {
			t.Fatal(err)
		}
		round := func(v any) map[string]any {
			b, _ := json.Marshal(v)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			return m
		}
		before := round(built)
		force := round(built)
		r, ok := TakeUnit(force, "u3")
		if !ok || r.Group != 1 || r.Index != 1 {
			t.Fatalf("v2 %v: taken %+v %v", v2, r, ok)
		}
		if _, again := TakeUnit(round(force), "u3"); again {
			t.Errorf("v2 %v: the unit is still there", v2)
		}
		units := unitIDs(force)
		if !reflect.DeepEqual(units, []string{"u1", "u2", "u4"}) {
			t.Errorf("v2 %v: left %v", v2, units)
		}
		saved := round(r) // as the site keeps it
		var back RemovedUnit
		b, _ := json.Marshal(saved)
		_ = json.Unmarshal(b, &back)
		if !PutUnitBack(force, back) || PutUnitBack(force, back) {
			t.Errorf("v2 %v: put back once only", v2)
		}
		if got := unitIDs(force); !reflect.DeepEqual(got, []string{"u1", "u2", "u3", "u4"}) {
			t.Errorf("v2 %v: back %v", v2, got)
		}
		if v2 { // a version 2 unit row goes to the end of the rows, its group pointing at it: the same force, read
			hf, err1 := parseV2Force(before)
			hb, err2 := parseV2Force(round(force))
			byID := func(a, b HangarUnit) int { return strings.Compare(a.ID, b.ID) }
			slices.SortFunc(hf.Units, byID)
			slices.SortFunc(hb.Units, byID)
			if err1 != nil || err2 != nil || !reflect.DeepEqual(hf.Units, hb.Units) {
				t.Errorf("v2: the force read back differs: %v %v", err1, err2)
			}
		} else if !reflect.DeepEqual(round(force), before) {
			t.Errorf("v1: the force differs after putting the unit back")
		}
		// The timestamp moves past the saved one, even if that is ahead of the site's clock.
		ahead := now.Add(time.Hour)
		if v2 {
			force["timestamp"] = float64(ahead.UnixMilli())
		} else {
			force["timestamp"] = FormatTime(ahead)
		}
		touchForce(force, now)
		if got := forceTimestamp(round(force)); got != FormatTime(ahead.Add(time.Millisecond)) {
			t.Errorf("v2 %v: timestamp %s", v2, got)
		}
	}
}

// unitIDs are a force's units' IDs in group order.
func unitIDs(force map[string]any) []string {
	var out []string
	groups, _ := force["groups"].([]any)
	if ForceVersion(force) == 2 {
		rows, _ := force["units"].([]any)
		for _, g := range groups {
			for _, i := range ints(g.(map[string]any)["unitIndices"]) {
				out = append(out, v2UnitID(rows[i].(map[string]any)))
			}
		}
		return out
	}
	for _, g := range groups {
		units, _ := g.(map[string]any)["units"].([]any)
		for _, u := range units {
			out = append(out, u.(map[string]any)["id"].(string))
		}
	}
	return out
}
