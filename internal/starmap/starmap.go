package starmap

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed starmap.json
var raw []byte

// Map is starmap.json: the kit's version, its eras in order, the factions and the systems.
type Map struct {
	Version  string    `json:"version"`
	Eras     []Era     `json:"eras"`
	Factions []Faction `json:"factions"`
	Systems  []System  `json:"systems"`
}

// Era is one of the kit's snapshots of the map: its key ("3025", or "3050a" for a year with several), year and name.
type Era struct {
	Key  string `json:"key"`
	Year int    `json:"year"`
	Name string `json:"name"`
}

// Faction is a faction of the kit: its ID (as systems' owners name it), name, map colour (#RRGGBB) and Sarna article (the part after /wiki/).
type Faction struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Link  string `json:"link,omitempty"`
}

// System is a star system: its name, other names (name changes, notable worlds), coordinates in light years, Sarna article, size for a cluster ([width,
// height, rotation], from centre to edge) and owners, one for each era where it changes.
type System struct {
	Name   string    `json:"n"`
	Alt    string    `json:"a,omitempty"`
	X      float64   `json:"x"`
	Y      float64   `json:"y"`
	Link   string    `json:"l,omitempty"`
	Size   []float64 `json:"s,omitempty"`
	Owners []Owner   `json:"o"`
}

// Owner is who held a system from an era on: a faction's ID, two joined by "/" while disputed, or "" when the map leaves the system out (no data, or
// undiscovered, uninhabited or apocryphal then); the region within the faction ("Skye March|Alcor Operational Area"); and, for an owner the kit has no
// later record of (the Clan homeworlds after 3085), the key of the era it was last charted in: the last known owner stands until a record says otherwise.
type Owner struct {
	Era     int
	Faction string
	Region  string
	Charted string
}

// UnmarshalJSON reads an owner as starmap.json stores it, [era, faction, region] or [era, faction, region, last charted].
func (o *Owner) UnmarshalJSON(b []byte) error {
	var a []json.RawMessage
	if err := json.Unmarshal(b, &a); err != nil || len(a) < 3 || len(a) > 4 {
		return fmt.Errorf("owner %s: want [era, faction, region] or [era, faction, region, last charted]", b)
	}
	if len(a) == 4 {
		if err := json.Unmarshal(a[3], &o.Charted); err != nil {
			return err
		}
	}
	if err := json.Unmarshal(a[0], &o.Era); err != nil {
		return err
	}
	if err := json.Unmarshal(a[1], &o.Faction); err != nil {
		return err
	}
	return json.Unmarshal(a[2], &o.Region)
}

// OwnerAt is who held the system in an era (by its index).
func (s System) OwnerAt(era int) Owner {
	o := Owner{Era: era}
	for _, c := range s.Owners {
		if c.Era > era {
			break
		}
		o = c
	}
	return o
}

var load = sync.OnceValues(func() (*Map, error) {
	var m Map
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("starmap.json: %w", err)
	}
	return &m, nil
})

// Load returns the embedded map, read once.
func Load() (*Map, error) { return load() }

// EraFor is the index of the latest era at or before a year (the first era before the map begins).
func (m *Map) EraFor(year int) int {
	at := 0
	for i, e := range m.Eras {
		if e.Year <= year {
			at = i
		}
	}
	return at
}

// JSON is starmap.json as embedded, for the star map page.
func JSON() []byte { return raw }

var gz = sync.OnceValue(func() []byte {
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	w.Write(raw)
	w.Close()
	return b.Bytes()
})

// Gzip is starmap.json gzipped (compressed once, on first use).
func Gzip() []byte { return gz() }

// Hash names this build's data: for its URL and ETag, so browsers may keep it.
var Hash = func() string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:8])
}()

// SystemNamed finds a system by its name, case ignored, answering the map's spelling; false if the map has no such system.
func (m *Map) SystemNamed(name string) (string, bool) {
	name = strings.TrimSpace(name)
	for _, s := range m.Systems {
		if strings.EqualFold(s.Name, name) {
			return s.Name, true
		}
	}
	return "", false
}
