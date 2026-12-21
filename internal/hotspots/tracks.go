package hotspots

import "math/rand/v2"

// A random contract's tracks, rolled once it is signed (Hot Spots: Draconis Reach pp. 147-149, the Mission Briefing Details): how many (2D6 by type), which
// months they fall in (1D6 on the intensity table for a 3- or 6-month contract), then each one's track (1D6 on the Contract Track Table) and whether the
// command attacks or defends (1D6 by the contract's category). A hot spot's tracks are its mission brief's, in the book.

// Track is one track of a contract: the contract month it is played in (1 for the month it was signed in), the track type and the command's role.
type Track struct {
	Month int    `json:"month"`
	Type  string `json:"type"`
	Role  string `json:"role"` // Attacker or Defender
}

// The command's roles in a track.
const (
	Attacker = "Attacker"
	Defender = "Defender"
)

// BaseType is the contract type a random contract's tables are read for: a subtype's own (Pirate Hunt and Guerrilla Operation are Expeditions, Cadre Duty a
// Garrison).
func BaseType(kind string) string {
	switch kind {
	case "Pirate Hunt", "Guerrilla Operation":
		return "Expedition"
	case "Cadre Duty":
		return "Garrison"
	}
	return kind
}

// trackTable is the Contract Track Table's columns, by 1D6.
var trackTable = map[string][6]string{
	"Raid":       {"Pushback", "Breakthrough", "Recon", "Strike", "Objective Raid", "Objective Raid"},
	"Expedition": {"Recon", "Recon", "Pursuit", "Flank", "Strike", "Retreat"},
	"Garrison":   {"Pursuit", "Meeting Engagement", "Recon", "Pushback", "Strike", "Pursuit"},
	"Invasion":   {"Assault", "Breakthrough", "Flank", "Meeting Engagement", "Meeting Engagement", "Pushback"},
}

// The intensity tables: by 1D6 (row) and the number of tracks (column), each month's tracks.
var (
	intensity3 = [6][3]string{
		{"010", "011", "012"}, {"010", "011", "111"}, {"010", "011", "111"},
		{"001", "101", "021"}, {"001", "002", "201"}, {"100", "020", "210"},
	}
	intensity6 = [6][6]string{
		{"001000", "010100", "010101", "010111", "011111", "111111"},
		{"000010", "001010", "010110", "011110", "011102", "021111"},
		{"010000", "001001", "011100", "001111", "020201", "002112"},
		{"100000", "011000", "000111", "020101", "021011", "011211"},
		{"000001", "000110", "020100", "002011", "022100", "011202"},
		{"000100", "002000", "000210", "021010", "000221", "012210"},
	}
)

// trackCount is how many tracks a contract of a base type has, by 2D6. The Garrison table skips 11; it is taken as 10's, 4.
func trackCount(base string, roll int) int {
	switch base {
	case "Garrison":
		return byRoll(roll, [][2]int{{4, 0}, {6, 1}, {8, 2}, {9, 3}, {11, 4}, {12, 5}})
	case "Invasion":
		return byRoll(roll, [][2]int{{5, 2}, {7, 3}, {9, 4}, {11, 5}, {12, 6}})
	}
	return byRoll(roll, [][2]int{{8, 1}, {11, 2}, {12, 3}})
}

// role is the command's role in a track, by 1D6 and the contract's category (the book's Raid, Defense, Covert and Assault, read as Raid, Garrison,
// Expedition and Invasion): a Raid attacks on 2-6, a Garrison defends on 2-6, an Invasion attacks on 3-6, an Expedition attacks on Recon and Strike tracks
// and defends on the others.
func role(base, track string, roll int) string {
	switch base {
	case "Garrison":
		if roll == 1 {
			return Attacker
		}
		return Defender
	case "Invasion":
		if roll >= 3 {
			return Attacker
		}
		return Defender
	case "Expedition":
		if track == "Recon" || track == "Strike" {
			return Attacker
		}
		return Defender
	}
	if roll == 1 {
		return Defender
	}
	return Attacker
}

// RollTracks rolls a random contract's tracks from a seed: none for a type or length the tables don't cover (they have 3- and 6-month contracts). ok says
// the tables covered it.
func RollTracks(kind string, months int, seed uint64) ([]Track, bool) {
	base := BaseType(kind)
	if _, known := trackTable[base]; !known || (months != 3 && months != 6) {
		return nil, false
	}
	d := dice{rand.New(rand.NewPCG(seed, seed^0x2545f4914f6cdd1d))}
	n := trackCount(base, d.d2d6())
	tracks := []Track{}
	if n == 0 {
		return tracks, true
	}
	row := d.d6() - 1
	var plan string
	if months == 3 {
		plan = intensity3[row][min(n, 3)-1]
	} else {
		plan = intensity6[row][n-1]
	}
	for m, c := range plan {
		for range int(c - '0') {
			t := trackTable[base][d.d6()-1]
			tracks = append(tracks, Track{Month: m + 1, Type: t, Role: role(base, t, d.d6())})
		}
	}
	return tracks, true
}
