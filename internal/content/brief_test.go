package content

import (
	"strings"
	"testing"
)

func hotSpot(t *testing.T, id string) HotSpot {
	t.Helper()
	c, ok := Library{Root: "../../campaigns"}.Campaign("hotspots")
	if !ok || len(c.Problems) > 0 {
		t.Fatalf("hot spots: %v", c.Problems)
	}
	for _, h := range c.HotSpotList {
		if h.ID == id {
			if h.Brief == nil {
				t.Fatalf("%s has no brief", id)
			}
			return h
		}
	}
	t.Fatalf("no hot spot %s", id)
	return HotSpot{}
}

// res is tracks fought: each "A", "B", "AB" or "" (the sides that completed it), of the types given.
func res(kinds []string, done ...string) []BriefResult {
	var out []BriefResult
	for i, d := range done {
		r := BriefResult{Done: map[string]bool{"A": strings.Contains(d, "A"), "B": strings.Contains(d, "B")}}
		if i < len(kinds) {
			r.Track = kinds[i]
		}
		out = append(out, r)
	}
	return out
}

func tracksOf(s []Scheduled) string {
	var parts []string
	for _, t := range s {
		x := t.Track
		if t.Pending {
			x = "?"
		}
		parts = append(parts, x+"/"+t.Role)
	}
	return strings.Join(parts, ", ")
}

// Every hot spot of both books but Mallory's World has a brief, and each schedules its tracks.
func TestBriefsOfDraconisReach(t *testing.T) {
	c, _ := Library{Root: "../../campaigns"}.Campaign("hotspots")
	for _, h := range append(c.HotSpotsIn("Draconis Reach"), c.HotSpotsIn("Hinterlands")...) {
		if h.Brief == nil {
			t.Errorf("%s has no brief", h.Name)
			continue
		}
		for _, ct := range h.Contracts {
			if s := h.Brief.Schedule(ct.Letter(), nil, 1, 1); len(s) == 0 {
				t.Errorf("%s: no tracks", ct.ID)
			}
		}
	}
}

// Achernar: the second and third tracks are decided by the first two; the defectors join Tybalt from track 3, fewer as they are lost; Tybalt wins while
// one survives.
func TestBriefAchernar(t *testing.T) {
	b := hotSpot(t, "achernar").Brief
	if got := tracksOf(b.Schedule("A", nil, 2, 0)); got != "Meeting Engagement/Attacker, ?/, ?/, Breakthrough/Attacker, Retreat/Defender" {
		t.Errorf("at the start: %s", got)
	}
	kinds := []string{"Meeting Engagement", "Pursuit", "Strike"}
	if got := tracksOf(b.Schedule("B", res(kinds, "A"), 2, 0)); got != "Meeting Engagement/Defender, Pursuit/Defender, ?/, Breakthrough/Defender, Retreat/Attacker" {
		t.Errorf("Tybalt won the first: %s", got)
	}
	if got := tracksOf(b.Schedule("A", res(kinds, "A", "A"), 2, 0)); !strings.HasPrefix(got, "Meeting Engagement/Attacker, Pursuit/Attacker, Strike/Attacker,") {
		t.Errorf("Tybalt won both: %s", got)
	}
	if got := tracksOf(b.Schedule("A", res([]string{"Meeting Engagement", "Recon"}, "B", "A"), 2, 0)); !strings.Contains(got, "Breakthrough/Attacker, Breakthrough") {
		t.Errorf("Home Guard, then Tybalt: %s", got)
	}
	r := res(kinds, "A", "A", "A")
	if u, _ := b.Allies("A", 2, r[:1], 2, 2); len(u) != 0 {
		t.Error("no defectors before track 3")
	}
	if u, _ := b.Allies("A", 3, r[:2], 2, 2); len(u) != 4 || u[0].Unit != "CVJEdgarLightHoverTank" || u[0].Gunnery != 4 {
		t.Errorf("track 3's defectors: %+v", u)
	}
	r[2].Counters = map[string]int{"defectors_lost": 3}
	if u, _ := b.Allies("A", 4, r, 2, 2); len(u) != 1 {
		t.Errorf("one defector left: %+v", u)
	}
	if !b.Victorious("A", r, 2) || b.Victorious("B", r, 2) {
		t.Error("a defector survives: Tybalt's")
	}
	r[2].Counters["defectors_lost"] = 4
	if b.Victorious("A", r, 2) || !b.Victorious("B", r, 2) {
		t.Error("every defector lost, no Strike and Retreat won: the Home Guard's")
	}
}

// Sun Prairie and Dahar roll their tracks, the same for a seed, each type once; two in a row ends them.
func TestBriefRolled(t *testing.T) {
	b := hotSpot(t, "dahar").Brief
	for seed := uint64(0); seed < 50; seed++ {
		s := b.Schedule("A", nil, 1, seed)
		seen := map[string]bool{}
		for _, x := range s {
			if seen[x.Track] || x.Month < 1 || x.Month > 3 {
				t.Fatalf("seed %d: %s", seed, tracksOf(s))
			}
			seen[x.Track] = true
		}
		if tracksOf(b.Schedule("A", nil, 1, seed)) != tracksOf(s) {
			t.Fatal("a seed rolls the same tracks")
		}
		if len(s) >= 3 {
			done := res(nil, "A", "A")
			if got := b.Schedule("A", done, 1, seed); len(got) != 2 || !b.Victorious("A", done, 1) {
				t.Errorf("two in a row: %s", tracksOf(got))
			}
		}
	}
	sp := hotSpot(t, "sun_prairie").Brief
	if !sp.Victorious("A", res(nil, "A", "B"), 1) || !sp.Victorious("B", res(nil, "A", "B"), 1) {
		t.Error("Sun Prairie: a tie with a track each is both's")
	}
}

// Lucerne: the tracks rolled count Pursuit and Assault as two, and the one that makes six is always Bio-Gen Raid.
func TestBriefLucerne(t *testing.T) {
	b := hotSpot(t, "lucerne").Brief
	sawRaid := false
	for seed := uint64(0); seed < 200; seed++ {
		s := b.Schedule("A", nil, 1, seed)
		count, raid := 0, false
		for i, x := range s {
			count += map[string]int{"Pursuit": 2, "Assault": 2}[x.Track]
			if x.Track != "Pursuit" && x.Track != "Assault" {
				count++
			}
			if x.Track == "Bio-Gen Raid" {
				sawRaid, raid = true, true
				if i != len(s)-1 || count < 5 {
					t.Errorf("seed %d: %s", seed, tracksOf(s))
				}
			}
		}
		if count > 6 || count == 6 && !raid {
			t.Errorf("seed %d: %d tracks: %s", seed, count, tracksOf(s))
		}
	}
	if !sawRaid {
		t.Error("never a sixth track")
	}
}

// Alta Vista: the Ravens' win makes the Extraction, which they may decline; Pascagoula's Jewel Thieves field the escorts, then keep the survivors.
func TestBriefAltaVistaAndPascagoula(t *testing.T) {
	av := hotSpot(t, "alta_vista").Brief
	got := av.Schedule("B", res([]string{"Meeting Engagement"}, "B"), 1, 0)
	if len(got) < 2 || got[1].Track != "Extraction" || !got[1].Optional || got[1].Role != "Attacker" {
		t.Errorf("after a Ravens win: %s", tracksOf(got))
	}
	me := []string{"Meeting Engagement", "Meeting Engagement", "Meeting Engagement"}
	if !av.Victorious("A", res(me, "A", "B", "A"), 1) || av.Victorious("B", res(me, "A", "A"), 1) {
		t.Error("Escobar wins half the Meeting Engagements")
	}
	pg := hotSpot(t, "pascagoula").Brief
	u, provided := pg.Allies("A", 1, nil, 1, 3)
	if !provided || len(u) != 3 || u[1].Unit != "BMDaimyo_DMO5K" {
		t.Errorf("track 1's escorts: %+v %v", u, provided)
	}
	if u, p := pg.Allies("B", 1, nil, 1, 3); len(u) != 0 || p {
		t.Error("the Raiders field their own")
	}
	r := res([]string{"Objective Raid"}, "A")
	r[0].Counters = map[string]int{"escorts_lost": 1}
	if u, p := pg.Allies("A", 2, r, 1, 3); len(u) != 2 || p {
		t.Errorf("track 2's surviving escorts: %+v", u)
	}
	if s := pg.Schedule("A", r, 1, 0); len(s) != 2 || s[1].Role != "Attacker" || !s[1].Carry {
		t.Errorf("track 2: %+v", s)
	}
	if pg.Victorious("A", res(nil, "A", "B"), 1) || !pg.Victorious("A", res(nil, "A", "A"), 1) {
		t.Error("both tracks win")
	}
}

// Alyina's first track is the Raid Table's roll, the same every time for a contract; its second follows who completed it.
func TestBriefAlyina(t *testing.T) {
	b := hotSpot(t, "alyina").Brief
	kinds := map[string]bool{}
	for seed := uint64(1); seed < 40; seed++ {
		s := b.Schedule("A", nil, 1, seed)
		if len(s) != 2 || !s[1].Pending || s[0].Month != 3 {
			t.Fatalf("seed %d: %+v", seed, s)
		}
		if again := b.Schedule("A", nil, 1, seed); again[0].Track != s[0].Track {
			t.Fatal("the raid table's roll changes")
		}
		kinds[s[0].Track] = true
	}
	if len(kinds) != 3 {
		t.Errorf("the raid table's rows: %v", kinds)
	}
	for _, tc := range []struct{ done, want string }{{"B", "Breakthrough/Defender"}, {"A", "Objective Raid/Defender"}} {
		s := b.Schedule("A", res([]string{"Strike"}, tc.done), 1, 1)
		if got := tracksOf(s[1:]); got != tc.want {
			t.Errorf("after %q completed track 1: %s", tc.done, got)
		}
	}
}

// Benfled: Tamar (B) wins by a Meeting Engagement; after a failed one and a completed Recon, the Meeting Engagement again, Vasilii with it.
func TestBriefBenfled(t *testing.T) {
	b := hotSpot(t, "benfled").Brief
	if got := tracksOf(b.Schedule("B", res([]string{"Meeting Engagement"}, "B"), 1, 1)); got != "Meeting Engagement/Attacker, Pursuit/Defender, ?/, ?/" { // tracks 3 and 4 hang on track 2
		t.Errorf("after winning track 1: %s", got)
	}
	r := res([]string{"Meeting Engagement", "Recon"}, "A", "B")
	if got := tracksOf(b.Schedule("B", r, 1, 1)); got != "Meeting Engagement/Attacker, Recon/Attacker, Meeting Engagement/Attacker, ?/" {
		t.Errorf("after a completed Recon: %s", got)
	}
	if units, _ := b.Allies("A", 3, r, 1, 1); len(units) != 1 || units[0].Unit != "BMThor_Q" || units[0].Gunnery != 1 {
		t.Errorf("Vasilii in track 3: %+v", units)
	}
	r = append(r, res([]string{"Meeting Engagement"}, "")...)
	if got := tracksOf(b.Schedule("B", r, 1, 1)); !strings.HasSuffix(got, "Pursuit/Defender") {
		t.Errorf("after the second Meeting Engagement failed: %s", got)
	}
	if b.Victorious("B", r, 1) {
		t.Error("Tamar won no Meeting Engagement")
	}
	if !b.Victorious("A", append(r, res([]string{"Pursuit"}, "A")...), 1) {
		t.Error("the Hell's Horses completed the Pursuit")
	}
}

// Toland: track 1 is an Objective Raid; each later track is rolled with the modifiers of the one before, so it is known only once that one is fought.
// 8 components win, with 100 SP for each beyond.
func TestBriefToland(t *testing.T) {
	b := hotSpot(t, "toland").Brief
	s := b.Schedule("A", nil, 1, 7)
	if got := tracksOf(s); got != "Objective Raid/Attacker, ?/, ?/" {
		t.Fatalf("before any track: %s", got)
	}
	r := res([]string{"Objective Raid"}, "A")
	r[0].Counters = map[string]int{"components": 6}
	s = b.Schedule("A", r, 1, 7)
	if len(s) != 3 || s[1].Pending || s[1].Track == "" || !s[2].Pending {
		t.Fatalf("after track 1: %+v", s)
	}
	r2 := append(r, BriefResult{Track: "Breakthrough", Done: map[string]bool{"A": true}, Counters: map[string]int{"components": 3}})
	if !b.Victorious("A", r2, 1) || b.VictoryBonus(r2, 1) != 100 {
		t.Errorf("9 components: victory %v, bonus %d", b.Victorious("A", r2, 1), b.VictoryBonus(r2, 1))
	}
	if b.Victorious("B", r2, 1) {
		t.Error("the Hell's Horses win only once the tracks are over")
	}
}

// Wotan's rolls move with who won the last track, and two in a row end it.
func TestBriefWotan(t *testing.T) {
	b := hotSpot(t, "wotan").Brief
	for seed := uint64(1); seed < 30; seed++ {
		if s := b.Schedule("A", nil, 1, seed); len(s) != 4 || s[0].Pending || !s[1].Pending {
			t.Fatalf("seed %d: %s", seed, tracksOf(s))
		}
	}
	r := res([]string{"Pursuit", "Retreat"}, "A", "A")
	if s := b.Schedule("A", r, 1, 1); len(s) != 2 || !b.Victorious("A", r, 1) {
		t.Errorf("two in a row: %s", tracksOf(s))
	}
}

// Mogyorod: two tracks win, and all three pay 300 SP more.
func TestBriefMogyorod(t *testing.T) {
	b := hotSpot(t, "mogyorod").Brief
	two := res([]string{"Breakthrough", "Pursuit", "Meeting Engagement"}, "A", "A", "B")
	three := res([]string{"Breakthrough", "Pursuit", "Meeting Engagement"}, "A", "A", "A")
	if !b.Victorious("A", two, 1) || b.VictoryBonus(two, 1) != 0 || b.VictoryBonus(three, 1) != 300 {
		t.Errorf("bonus %d, %d", b.VictoryBonus(two, 1), b.VictoryBonus(three, 1))
	}
}

// A brief's word on a track's mapsheets reaches its schedule, and a hot spot's own Mapsheet Table loads.
func TestBriefMapsheets(t *testing.T) {
	s := hotSpot(t, "pascagoula").Brief.Schedule("A", nil, 1, 0)
	if len(s) == 0 || len(s[0].Maps.Sheets) != 2 || s[0].Maps.Sheets[0] != "Mines #1 (MP: Deserts)" {
		t.Errorf("Pascagoula's first track must use the Mines: %+v", s)
	}
	if h := hotSpot(t, "chahar"); h.MapsheetDice != "2D6" || !h.MapsheetUnique {
		t.Errorf("Chahar rolls 2D6 and ignores duplicates: %+v", h)
	} else if rows, ok := h.TerrainRows(); !ok || len(rows) != 9 {
		t.Errorf("Chahar's table: %d rows, %v", len(rows), ok)
	}
}
