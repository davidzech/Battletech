package mekbay

import (
	"context"
	"testing"
	"time"
)

var asDraft = ForceDraft{Name: "Sand Foxes", System: SystemAS, Groups: []GroupDraft{{Name: "Deployed", Units: []UnitDraft{
	{Unit: "BMMadCat_Prime", PV: 54, Pilot: "Steve", Gunnery: 3, Edge: 2, Commander: true},
	{Unit: "SVSaviorRepairVehicle", PV: 5, Gunnery: DefaultSkill},
}}}}

// An Aces sortie's force in version 1: units by catalog name, the pilot as the unit's alias with their Skill, a pristine Alpha Strike state.
func TestBuildASForceV1(t *testing.T) {
	f := buildASForce("sortie-1", time.Now(), asDraft)
	if f["type"] != SystemAS || f["version"] != 1 || f["pv"] != 59 || f["name"] != "Sand Foxes" {
		t.Fatalf("force: %v", f)
	}
	units := f["groups"].([]any)[0].(map[string]any)["units"].([]any)
	wolf, savior := units[0].(map[string]any), units[1].(map[string]any)
	if wolf["unit"] != "BMMadCat_Prime" || wolf["alias"] != "Steve" || wolf["skill"] != 3 || wolf["commander"] != true {
		t.Errorf("the Timber Wolf: %v", wolf)
	}
	if _, named := savior["alias"]; named || savior["skill"] != DefaultSkill || savior["commander"] != nil {
		t.Errorf("an unnamed Skill 4 crew: %v", savior)
	}
	st := wolf["state"].(map[string]any)
	if st["destroyed"] != false || len(st["armor"].([]int)) != 2 || len(st["crits"].([]any)) != 0 {
		t.Errorf("a pristine Alpha Strike state: %v", st)
	}
}

// In version 2: rows by design UUID, the pilot a person whose g is their Skill (left out at 4), with their Edge and the commander's mark.
func TestBuildASForceV2(t *testing.T) {
	f, err := buildASForceV2("sortie-1", time.Now(), asDraft)
	if err != nil {
		t.Fatal(err)
	}
	if f["type"] != SystemAS || f["version"] != 2 || f["pv"] != 59 {
		t.Fatalf("force: %v", f)
	}
	units := f["units"].([]any)
	wolf, savior := units[0].(map[string]any), units[1].(map[string]any)
	if wolf["uuid"] != mustPack(t, "BMMadCat_Prime") || wolf["state"] != nil {
		t.Errorf("the Timber Wolf's row: %v", wolf)
	}
	p := wolf["crew"].([]any)[0].(map[string]any)
	if p["name"] != "Steve" || p["g"] != 3 || p["edge"] != 2 || p["commander"] != true || p["p"] != nil {
		t.Errorf("the Timber Wolf's pilot: %v", p)
	}
	if q := savior["crew"].([]any)[0].(map[string]any); q["name"] != nil || q["g"] != nil {
		t.Errorf("an unnamed Skill 4 crew: %v", q)
	}
	if _, err := buildASForceV2("x", time.Now(), ForceDraft{System: SystemAS, Groups: []GroupDraft{{Units: []UnitDraft{{Unit: "NoSuchUnit"}}}}}); err == nil {
		t.Error("built a unit the catalog doesn't have")
	}
}

// An Aces sortie has no OpFor on the table: the operation holds only the players' forces, built as Alpha Strike forces.
func TestStartBattleWithoutAnOpFor(t *testing.T) {
	f := newFakeForceServer(t)
	cl := &Client{URL: f.wsURL()}
	res, err := cl.StartBattle(context.Background(), BattleRequest{Account: tableAccount, Provided: true, OperationName: "Aces",
		Players: []BattlePlayer{{Number: 1, Name: "P1", Draft: asDraft}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.OpForInstance != "" || len(res.PlayerInstances) != 1 {
		t.Fatalf("result: %+v", res)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if got := f.forces[res.PlayerInstances[0]]; got["type"] != SystemAS {
		t.Errorf("the player's force is an Alpha Strike one: %v", got["type"])
	}
}
