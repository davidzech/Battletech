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

// Every Draconis Reach hot spot but Mallory's World has a brief, and each schedules its tracks.
func TestBriefsOfDraconisReach(t *testing.T) {
	c, _ := Library{Root: "../../campaigns"}.Campaign("hotspots")
	for _, h := range c.HotSpotsIn("Draconis Reach") {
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

// Lucerne: the tracks rolled count Pursuit and Assault as two, and the sixth is always Bio-Gen Raid.
func TestBriefLucerne(t *testing.T) {
	b := hotSpot(t, "lucerne").Brief
	sawRaid := false
	for seed := uint64(0); seed < 200; seed++ {
		s := b.Schedule("A", nil, 1, seed)
		count := 0
		for i, x := range s {
			count += map[string]int{"Pursuit": 2, "Assault": 2}[x.Track]
			if x.Track != "Pursuit" && x.Track != "Assault" {
				count++
			}
			if x.Track == "Bio-Gen Raid" {
				sawRaid = true
				if i != len(s)-1 || count != 6 {
					t.Errorf("seed %d: %s", seed, tracksOf(s))
				}
			}
		}
		if count > 6 {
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
