package starmap

import (
	"bytes"
	"compress/gzip"
	"io"
	"regexp"
	"strings"
	"testing"
)

func TestMap(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Eras) < 40 || len(m.Factions) < 100 || len(m.Systems) < 3000 {
		t.Fatalf("%d eras, %d factions, %d systems: too few", len(m.Eras), len(m.Factions), len(m.Systems))
	}
	for i, e := range m.Eras {
		if e.Name == "" || (i > 0 && e.Year < m.Eras[i-1].Year) {
			t.Errorf("era %d %+v: no name, or out of order", i, e)
		}
	}
	colour := regexp.MustCompile(`^#[0-9A-F]{6}$`)
	known := map[string]bool{}
	for _, f := range m.Factions {
		if known[f.ID] || !colour.MatchString(f.Color) || f.Name == "" {
			t.Errorf("faction %+v: repeated, unnamed or without a colour", f)
		}
		known[f.ID] = true
	}
	for _, s := range m.Systems {
		if len(s.Owners) == 0 || s.Owners[0].Era != 0 || s.Owners[0].Charted != "" {
			t.Errorf("%s: owners must start with the first era: %v", s.Name, s.Owners)
			continue
		}
		for i, o := range s.Owners {
			if i > 0 && o.Era <= s.Owners[i-1].Era || o.Era >= len(m.Eras) {
				t.Errorf("%s: owners out of order: %v", s.Name, s.Owners)
			}
			for _, id := range strings.Split(o.Faction, "/") {
				if id != "" && !known[id] {
					t.Errorf("%s: owner %q is no faction", s.Name, o.Faction)
				}
			}
		}
	}
}

func TestOwnerAt(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	var sol, galatea *System
	for i := range m.Systems {
		switch m.Systems[i].Name {
		case "Sol":
			sol = &m.Systems[i]
		case "Galatea":
			galatea = &m.Systems[i]
		}
	}
	if sol == nil || galatea == nil {
		t.Fatal("no Sol or Galatea")
	}
	if sol.X != 0 || sol.Y != 0 || !strings.Contains(sol.Alt, "Terra") {
		t.Errorf("Sol: %+v", sol)
	}
	if o := galatea.OwnerAt(m.EraFor(3025)); o.Faction != "LC" {
		t.Errorf("Galatea in 3025: %+v, want the Lyran Commonwealth", o)
	}
	if o := galatea.OwnerAt(m.EraFor(3152)); o.Faction != "IoS" || o.Region != "Region Capital" {
		t.Errorf("Galatea in 3152: %+v, want the Isle of Skye's region capital", o)
	}
	if o := galatea.OwnerAt(m.EraFor(3152)); o.Charted != "" {
		t.Errorf("Galatea in 3152 is charted: %+v", o)
	}
	// The kit has no record of the Clan homeworlds after 3085: their last known owner stands, marked as charted then. Not past a faction's end, though:
	// the Word of Blake's hidden world keeps the Word only until it is gone (3081).
	for _, c := range []struct {
		name string
		year int
		want Owner
	}{
		{"Strana Mechty", 3151, Owner{Faction: "C", Region: "National Capital", Charted: "3085"}},
		{"Strana Mechty", 3025, Owner{Faction: "C", Region: "National Capital"}},
		{"Haddings", 3075, Owner{Faction: "WB", Charted: "3068"}},
		{"Haddings", 3085, Owner{}},
	} {
		var s *System
		for i := range m.Systems {
			if m.Systems[i].Name == c.name {
				s = &m.Systems[i]
			}
		}
		e := m.EraFor(c.year)
		got := s.OwnerAt(e)
		got.Era = 0
		if got != c.want {
			t.Errorf("%s in %d: %+v, want %+v", c.name, c.year, got, c.want)
		}
	}
	if e := m.Eras[m.EraFor(3151)]; e.Key != "3151" {
		t.Errorf("EraFor(3151) = %+v", e)
	}
	if m.EraFor(1900) != 0 {
		t.Error("a year before the map should be its first era")
	}
}

func TestGzip(t *testing.T) {
	r, err := gzip.NewReader(bytes.NewReader(Gzip()))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(b, JSON()) {
		t.Fatal("Gzip doesn't hold starmap.json")
	}
	if len(Hash) != 16 {
		t.Errorf("Hash %q", Hash)
	}
}

func TestRouteIn(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	era := m.EraFor(3151)
	r, ok := m.RouteIn(era, "Tybalt", "Tikonov")
	if !ok || r.Jumps != 1 || len(r.Path) != 2 || r.Path[0] != "Tybalt" || r.Path[1] != "Tikonov" || r.LY <= 0 || r.LY > JumpLY {
		t.Errorf("Tybalt to Tikonov: %+v %v, want one jump", r, ok)
	}
	if r, ok := m.RouteIn(era, "tybalt", "Tybalt"); !ok || r.Jumps != 0 || len(r.Path) != 1 {
		t.Errorf("Tybalt to itself: %+v %v, want no jumps", r, ok)
	}
	r, ok = m.RouteIn(era, "Tybalt", "Proserpina")
	if !ok || r.Jumps < 2 {
		t.Fatalf("Tybalt to Proserpina: %+v %v", r, ok)
	}
	// Every hop is a jump of at most 30 LY between systems on the map then.
	at := map[string]System{}
	for _, s := range m.Systems {
		at[s.Name] = s
	}
	for k := 1; k < len(r.Path); k++ {
		if d := dist(at[r.Path[k-1]], at[r.Path[k]]); d > JumpLY {
			t.Errorf("%s to %s is %.1f LY", r.Path[k-1], r.Path[k], d)
		}
		if !m.Shown(r.Path[k], era) {
			t.Errorf("%s isn't on the map in 3151", r.Path[k])
		}
	}
	if _, ok := m.RouteIn(era, "Tybalt", "Atlantis"); ok {
		t.Error("a system the map doesn't have: no route")
	}
}
