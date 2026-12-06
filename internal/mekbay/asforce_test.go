package mekbay

import (
	"context"
	"encoding/json"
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

// An Alpha Strike unit's battle damage, from either version: armor and structure lost (committed plus pending), critical hits and destroyed; a unit built
// with an ID keeps it.
func TestBattleASDamage(t *testing.T) {
	v1 := map[string]any{"state": map[string]any{"armor": []any{3.0, 1.0}, "internal": []any{1.0, 0.0}, "crits": []any{map[string]any{"key": "engine", "timestamp": 1.0}}, "pCrits": []any{}}}
	if d := BattleASDamage(v1); d != (ASDamage{Armor: 4, Structure: 1, Crits: 1, EngineHits: 1}) {
		t.Errorf("version 1: %+v", d)
	}
	v2 := map[string]any{v2Marker: true, "destroyed": true, "state": map[string]any{"a": []any{5.0, 0.0}, "i": []any{2.0, 1.0}}}
	if d := BattleASDamage(v2); d != (ASDamage{Armor: 5, Structure: 3, Destroyed: true}) {
		t.Errorf("version 2: %+v", d)
	}
	if d := BattleASDamage(map[string]any{"id": "x"}); d != (ASDamage{}) {
		t.Errorf("untouched: %+v", d)
	}
	id := NewID()
	f := buildASForce("i", time.Now(), ForceDraft{Groups: []GroupDraft{{Units: []UnitDraft{{ID: id, Unit: "BMMadCat_Prime"}}}}})
	if u := f["groups"].([]any)[0].(map[string]any)["units"].([]any)[0].(map[string]any); u["id"] != id {
		t.Errorf("the unit's ID: %v", u["id"])
	}
}

// Crew critical hits: one wounds the crew (Crew Stunned, in the Aces rules), the second kills it and destroys the unit; a pending heal takes one back.
func TestBattleASCrewHits(t *testing.T) {
	one := map[string]any{v2Marker: true, "state": map[string]any{"r": []any{[]any{"crew", 5.0}}}}
	if d := BattleASDamage(one); d.CrewHits != 1 || d.Destroyed || d.Crits != 1 {
		t.Errorf("one crew hit: %+v", d)
	}
	two := map[string]any{"state": map[string]any{"crits": []any{map[string]any{"key": "crew", "timestamp": 1.0}}, "pCrits": []any{map[string]any{"key": "crew", "timestamp": 2.0}}}}
	if d := BattleASDamage(two); d.CrewHits != 2 || !d.Destroyed {
		t.Errorf("two crew hits: %+v", d)
	}
	healed := map[string]any{"state": map[string]any{"crits": []any{map[string]any{"key": "crew", "timestamp": 1.0}}, "pCrits": []any{map[string]any{"key": "crew", "timestamp": -2.0}}}}
	if d := BattleASDamage(healed); d.CrewHits != 0 || d.Crits != 0 {
		t.Errorf("a crew hit healed: %+v", d)
	}
	engine := map[string]any{v2Marker: true, "state": map[string]any{"r": []any{[]any{"engine", 1.0}, []any{"engine", 2.0}}}}
	if d := BattleASDamage(engine); !d.Destroyed {
		t.Errorf("two engine hits destroy it: %+v", d)
	}
}

// A unit built with starting damage (Snowblind 18-Y) reads back with it, in either version: armor lost and its critical hits taken.
func TestBuildASStartingDamage(t *testing.T) {
	d := ForceDraft{System: SystemAS, Groups: []GroupDraft{{Units: []UnitDraft{{Unit: "BMNovaCat_Prime", ArmorLost: 2}, {Unit: "BMDasher_G", Crits: []string{"weapons"}}}}}}
	roundTrip := func(u any) map[string]any {
		b, _ := json.Marshal(u)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	v1 := buildASForce("i", time.Now(), d)["groups"].([]any)[0].(map[string]any)["units"].([]any)
	if got := BattleASDamage(roundTrip(v1[0])); got.Armor != 2 || got.Crits != 0 {
		t.Errorf("version 1, the Nova Cat: %+v", got)
	}
	if got := BattleASDamage(roundTrip(v1[1])); got.Armor != 0 || got.Crits != 1 {
		t.Errorf("version 1, the Fire Moth: %+v", got)
	}
	f, err := buildASForceV2("i", time.Now(), d)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range []ASDamage{{Armor: 2}, {Crits: 1}} {
		u := roundTrip(f["units"].([]any)[k])
		u[v2Marker] = true
		if got := BattleASDamage(u); got.Armor != want.Armor || got.Crits != want.Crits {
			t.Errorf("version 2, unit %d: %+v", k, got)
		}
		if st, _ := u["state"].(map[string]any); st["m"] != 1.0 {
			t.Errorf("version 2, unit %d is marked modified: %v", k, st)
		}
	}
}

// A Classic force draft keeps the unit IDs it is given (a provided mech's, so the battle's crews can be read by unit), in either version; a unit without
// one gets a new ID.
func TestBuildForceKeepsUnitIDs(t *testing.T) {
	d := ForceDraft{Name: "P1", Groups: []GroupDraft{{Name: "Deployed", Units: []UnitDraft{{ID: "019f583e-0000-7000-8000-000000000001", Unit: "BMMadCat_Prime"}, {Unit: "BMGrizzly"}}}}}
	v1 := BuildForce("i", time.Now(), d)
	if u := v1.Groups[0].Units; u[0].ID != "019f583e-0000-7000-8000-000000000001" || u[1].ID == "" {
		t.Errorf("version 1: %q %q", u[0].ID, u[1].ID)
	}
	f, err := BuildForceV2("i", time.Now(), d)
	if err != nil {
		t.Fatal(err)
	}
	if got := f["units"].([]any)[0].(map[string]any)["id"]; got != packOpaqueID("019f583e-0000-7000-8000-000000000001") {
		t.Errorf("version 2: %v", got)
	}
}
