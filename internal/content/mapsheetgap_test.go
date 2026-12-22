package content

import "testing"

// A hot spot's own Mapsheet Table must give a sheet for every roll of its dice.
func TestMapsheetGap(t *testing.T) {
	h := HotSpot{Mapsheets: []MapsheetRow{{Roll: "1-2", Name: "A"}, {Roll: "3", Name: "B"}, {Roll: "5-6", Name: "C"}}}
	if got := h.MapsheetGap(); got != 4 {
		t.Errorf("gap in a 1D6 table: %d, want 4", got)
	}
	h.Mapsheets[2].Roll = "4-6"
	if got := h.MapsheetGap(); got != 0 {
		t.Errorf("a full 1D6 table: %d", got)
	}
	h.MapsheetDice = "2D6"
	if got := h.MapsheetGap(); got != 7 {
		t.Errorf("the same rows as a 2D6 table leave 7 uncovered, got %d", got)
	}
	if got := (HotSpot{}).MapsheetGap(); got != 0 {
		t.Errorf("no table of its own: %d", got)
	}
}
