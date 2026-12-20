// Package starmap is the map of BattleTech's star systems: each system's coordinates (light years from Terra, y coreward) and who held it in each era,
// with the factions' colours. starmap.json is built by gen_starmap.go from the Sarna Unified Cartography Kit (go generate ./internal/starmap) and served
// whole to the star map page, which draws territories and plots jumps in the browser.
package starmap

//go:generate go run gen_starmap.go
