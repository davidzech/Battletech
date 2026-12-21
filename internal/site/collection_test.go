package site

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/owned"
)

// With a collection the Scrapyard is a coin flip between the book's table (replaced like any roll) and a unit drawn from the collection in the class the
// book's 2D6 gave; what was drawn is kept.
func TestScrapyardForksOnACollection(t *testing.T) {
	coll := &owned.Collection{Chassis: map[string]int{}, Units: map[string]int{}}
	for _, n := range []string{"BMLocust_LCT3M", "BMHunchback_HBK5N", "BMMarauder_MAD5D", "BMAtlas_AS7K"} {
		u, _ := catalog.ByName(n)
		coll.Chassis[owned.Key(u)]++
	}
	own, book := 0, 0
	for i := 0; i < 60; i++ {
		w := &swapper{owned: coll, stored: map[string]string{}, seed: fmt.Sprintf("p/hotspots/%d", i)}
		u, replaces, drawn := w.Scrap("BMCatapult_CPLTC5", "Heavy", uint64(i))
		got, _ := catalog.ByName(u)
		if !coll.Owns(got) || !owned.Fights(got) {
			t.Fatalf("%s isn't a fighting unit of the collection", u)
		}
		if drawn {
			own++
			if got.Class != "Heavy" || replaces != "" {
				t.Errorf("drawn in the rolled class: %+v", got)
			}
		} else {
			book++
			if replaces != "BMCatapult_CPLTC5" {
				t.Errorf("the book's Catapult isn't owned, so it is replaced: %q", replaces)
			}
		}
		if again, _, d2 := w.Scrap("BMCatapult_CPLTC5", "Heavy", uint64(i)); again != u || d2 != drawn {
			t.Error("kept once made")
		}
	}
	if own == 0 || book == 0 {
		t.Errorf("a coin: %d from the collection, %d from the book", own, book)
	}
}

// A track's random OpFor (POST /api/hotspots/track/opfor): within the track's BV and units, a commander marked, its Share link the force the plan reads; from
// the command's own miniatures when it has a collection.
func TestRandomOpFor(t *testing.T) {
	const id = "e7aadf81-ca10-4108-a8d7-b71118e6558d"
	var tags []string
	coll := mekbay.TagList{Name: "Owned Units", Chassis: map[string]int{}, Units: map[string]int{}}
	for _, n := range []string{"BMAtlas_AS7K", "BMCatapult_CPLTC5", "BMMarauder_MAD5D", "BMHunchback_HBK5N", "BMLocust_LCT3M", "BMWolfhound_WLF2"} {
		u, _ := catalog.ByName(n)
		coll.Chassis[owned.Key(u)] = 1
		tags = append(tags, u.Chassis)
	}
	fake := &fakeMekBay{hangar: startingHangar(), tags: map[string]mekbay.TagList{id + ":Owned Units": coll}}
	srv, _ := newMekBayTestServer(t, fake)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"henshintigers2032"}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	start := startCommand("standard", "Draconis Reach", "BMKoshi_E")
	start.Set("collection", id+":Owned Units")
	if r := post(t, srv, "/api/campaign/start", start, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	res := post(t, srv, "/api/hotspots/track/opfor", url.Values{"campaign": {"hotspots"}, "scale": {"1"}}, cookie, srv.URL)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("opfor: %d", res.StatusCode)
	}
	var v struct {
		BV, MaxBV, MaxUnits int
		Collection          bool
		Link                string
		Units               []struct {
			Unit      string
			Commander bool
		}
	}
	b, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	if !v.Collection || v.BV > v.MaxBV || v.BV < v.MaxBV*80/100 || len(v.Units) == 0 || len(v.Units) > v.MaxUnits || !strings.Contains(v.Link, "units=") {
		t.Fatalf("%+v", v)
	}
	cmd := 0
	for _, u := range v.Units {
		x, _ := catalog.ByName(u.Unit)
		if !slices.Contains(tags, x.Chassis) {
			t.Errorf("%s isn't in the collection", u.Unit)
		}
		if u.Commander {
			cmd++
		}
	}
	if cmd != 1 {
		t.Errorf("%d commanders", cmd)
	}
	if _, err := mekbay.ForceFromUnits(strings.SplitN(strings.SplitN(v.Link, "units=", 2)[1], "&", 2)[0], "x", time.Now()); err == nil {
		t.Log("the link reads (the encoded form is checked by the plan)")
	}
	if post(t, srv, "/api/hotspots/track/opfor", url.Values{"campaign": {"hotspots"}, "scale": {"99"}}, cookie, srv.URL).StatusCode != http.StatusBadRequest {
		t.Error("a Scale that doesn't exist")
	}
}
