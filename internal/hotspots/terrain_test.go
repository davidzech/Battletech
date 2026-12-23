package hotspots

import "testing"

func TestContractTerrain(t *testing.T) {
	for label, want := range map[string]string{"Wooded": Wooded, "Woods": Wooded, "Light Urban": LightIndustrial, "Urban (ruins)": Urban, "Badlands": Desert, "Tundra": Savannah,
		"Wetlands (Tainted)": Wetlands, "Savannah/Cities": Savannah, "Alien (Caustic Valley)": Alien, "Fungal": Alien, "Desert (Low Gravity, Tainted)": Desert, "Random": "", "": ""} {
		if got, _ := ContractTerrain(label); got != want {
			t.Errorf("%q is %q, want %q", label, got, want)
		}
	}
	if _, note := ContractTerrain("Wetlands (Tainted)"); note != "Tainted" {
		t.Errorf("the note: %q", note)
	}
	for _, label := range primaryTerrain {
		if got, _ := ContractTerrain(label); got == "" {
			t.Errorf("%q has no terrain", label)
		}
	}
}

func TestSheetsFor(t *testing.T) {
	for scale, want := range map[int]int{1: 1, 2: 2, 3: 2, 4: 4, 6: 4} {
		if got := SheetsFor("Ambush", scale); got != want {
			t.Errorf("Scale %d: %d sheets, want %d", scale, got, want)
		}
	}
}

// A random contract rolls the Contract Terrain Table, then a sheet a Scale needs; the next roll asked for is always named.
func TestRollTerrain(t *testing.T) {
	plan := TerrainPlan{Terrain: Wooded, RollContract: true}
	r, err := RollTerrain(plan, 2, nil)
	if err != nil || r.Next == nil || r.Next.What != "Contract Terrain Table" || r.Next.Dice != "1D6" {
		t.Fatalf("nothing rolled: %+v %v", r, err)
	}
	r, _ = RollTerrain(plan, 2, []int{4}) // uses the primary terrain
	if r.Terrain != Wooded || r.Next == nil || r.Next.What != "Mapsheet 1 of 2" {
		t.Errorf("uses primary: %+v", r)
	}
	r, _ = RollTerrain(plan, 1, []int{2, 5}) // Urban, sheet 5
	if r.Next != nil || r.Terrain != Urban || len(r.Sheets) != 1 || r.Sheets[0] != "Shopping District (MP: City)" {
		t.Errorf("urban: %+v", r)
	}
	r, _ = RollTerrain(plan, 1, []int{6, 7}) // the Primary Terrain Table again: Grasslands
	if r.Terrain != Grasslands || r.Next == nil || r.Next.What != "Mapsheet 1 of 1" || len(r.Steps) != 2 {
		t.Errorf("rolls the primary table: %+v", r)
	}
	// A system without terrain rolls the Primary Terrain Table first.
	r, _ = RollTerrain(TerrainPlan{}, 1, nil)
	if r.Next == nil || r.Next.What != "Primary Terrain Table" || r.Next.Dice != "2D6" {
		t.Errorf("no primary terrain: %+v", r)
	}
	// A hot spot names its terrain (no Contract Terrain Table) and may print its own table.
	custom := TerrainPlan{Terrain: Desert, Custom: []TerrainRow{{1, 3, "Left"}, {4, 6, "Right"}}}
	// Sheets the track must use come first and the rest are rolled; with unique a sheet rolled twice is ignored; sheets_only rolls nothing.
	fixed := TerrainPlan{Terrain: Desert, Custom: custom.Custom, Unique: true, Fixed: []string{"Left"}, Count: 3}
	if r, _ = RollTerrain(fixed, 1, []int{2}); r.Next == nil || r.Next.What != "Mapsheet 2 of 3" || r.Sheets[0] != "Left" {
		t.Errorf("a fixed sheet first: %+v", r)
	}
	if r, _ = RollTerrain(fixed, 1, []int{2, 5}); r.Next == nil || len(r.Sheets) != 2 || r.Steps[0].Skip != true || r.Next.What != "Mapsheet 3 of 3" {
		t.Errorf("a duplicate is ignored: %+v", r)
	}
	if r, _ = RollTerrain(TerrainPlan{Terrain: Alien, Fixed: []string{"Fungal Crevasse"}, FixedOnly: true}, 3, nil); r.Next != nil || len(r.Sheets) != 1 {
		t.Errorf("sheets only: %+v", r)
	}
	two := TerrainPlan{Terrain: Urban, Custom: []TerrainRow{{2, 7, "A"}, {8, 12, "B"}}, CustomDice: "2D6"}
	if r, _ = RollTerrain(two, 1, []int{12}); r.Next != nil || r.Sheets[0] != "B" {
		t.Errorf("a 2D6 table: %+v", r)
	}
	r, err = RollTerrain(custom, 2, []int{2, 6})
	if err != nil || r.Next != nil || r.Sheets[0] != "Left" || r.Sheets[1] != "Right" {
		t.Errorf("custom table: %+v %v", r, err)
	}
	if _, err = RollTerrain(custom, 1, []int{2, 6}); err == nil {
		t.Error("too many rolls")
	}
	if _, err = RollTerrain(custom, 1, []int{7}); err == nil {
		t.Error("a 1D6 roll of 7")
	}
}

// Pursuit and Retreat are played on two sheets even at Scale 1, and four from Scale 3.
func TestSheetsForLongTracks(t *testing.T) {
	for scale, want := range map[int]int{1: 2, 2: 2, 3: 4, 4: 4} {
		for _, kind := range []string{"Pursuit", "Retreat"} {
			if got := SheetsFor(kind, scale); got != want {
				t.Errorf("%s at Scale %d: %d sheets, want %d", kind, scale, got, want)
			}
		}
	}
}
