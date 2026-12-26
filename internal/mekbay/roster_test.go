package mekbay

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// ReadRoster reads every force of a battle, the OpFor's too, with each unit's group and crew.
func TestReadRoster(t *testing.T) {
	f := newFakeForceServer(t)
	cl := &Client{URL: f.wsURL()}
	res, err := cl.StartBattle(context.Background(), BattleRequest{Account: tableAccount, Provided: true, OperationName: "S",
		OpFor: BattleOpFor{Draft: ForceDraft{Name: "OpFor", Groups: []GroupDraft{{Name: "OpFor 1", Units: []UnitDraft{{Unit: "BMMadCat_S"}}},
			{Name: "OpFor 2", Units: []UnitDraft{{Unit: "BMKoshi_C", Pilot: "Vesna", Gunnery: 3, Piloting: 2}}}}}},
		Players: []BattlePlayer{{Number: 1, Name: "P1", Draft: ForceDraft{Name: "P1", Groups: []GroupDraft{{Name: "Deployed", Units: []UnitDraft{{Unit: "BMGrizzly"}}}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := cl.ReadRoster(context.Background(), res.OperationID)
	if err != nil || len(got) != 2 {
		t.Fatalf("both forces are read: %+v %v", got, err)
	}
	if p := got[0]; !p.Friendly || p.Name != "P1" || p.AlphaStrike || len(p.Units) != 1 || p.Units[0].Unit != "BMGrizzly" {
		t.Errorf("the players' force: %+v", p)
	}
	o := got[1]
	if o.Friendly || o.InstanceID != res.OpForInstance || len(o.Units) != 2 || o.Units[1].Group != "OpFor 2" || o.Units[1].Pilot != "Vesna" || o.Units[1].ID == "" || o.Units[1].Destroyed {
		t.Errorf("the OpFor: %+v", o)
	}
	if _, err := cl.ReadRoster(context.Background(), NewID()); err == nil {
		t.Error("an operation MekBay doesn't have is an error")
	}
}

// An Alpha Strike unit in either version: destroyed by its lost structure or MekBay's flag, shut down by committed heat only.
func TestRosterOfAlphaStrike(t *testing.T) {
	d := ForceDraft{Name: "F", System: SystemAS, Groups: []GroupDraft{{Name: "Reserve"}}}
	for range 4 {
		d.Groups[0].Units = append(d.Groups[0].Units, UnitDraft{Unit: "BMMadCat_Prime", Pilot: "Steve"})
	}
	v2, err := buildASForceV2("i", time.Now(), d)
	if err != nil {
		t.Fatal(err)
	}
	for version, c := range map[string]struct {
		force                     any
		heat, internal, destroyed string
	}{"1": {buildASForce("i", time.Now(), d), "heat", "internal", "state"}, "2": {v2, "h", "i", "unit"}} {
		var f map[string]any
		b, _ := json.Marshal(c.force)
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
		units, _ := f["units"].([]any)
		if version == "1" {
			units = f["groups"].([]any)[0].(map[string]any)["units"].([]any)
		}
		state := func(i int) map[string]any {
			u := units[i].(map[string]any)
			if u["state"] == nil {
				u["state"] = map[string]any{}
			}
			return u["state"].(map[string]any)
		}
		state(0)[c.heat] = []any{4.0, 0.0}
		state(1)[c.heat] = []any{2.0, 2.0}
		state(2)[c.internal] = []any{99.0, 0.0}
		if c.destroyed == "unit" {
			units[3].(map[string]any)["destroyed"] = true
		} else {
			state(3)["destroyed"] = true
		}
		rf := RosterOf(f)
		if !rf.AlphaStrike || len(rf.Units) != 4 {
			t.Fatalf("version %s: %+v", version, rf)
		}
		for i, want := range []struct{ shutdown, destroyed bool }{{true, false}, {false, false}, {false, true}, {false, true}} {
			if u := rf.Units[i]; u.Shutdown != want.shutdown || u.Destroyed != want.destroyed || u.Unit != "BMMadCat_Prime" || u.Pilot != "Steve" || u.Group != "Reserve" {
				t.Errorf("version %s, unit %d: %+v", version, i, u)
			}
		}
	}
}
