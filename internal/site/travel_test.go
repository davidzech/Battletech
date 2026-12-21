package site

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/starmap"
	"github.com/davidzech/Battletech/internal/storage"
)

// Between contracts a command waits at a hiring hall on reduced maintenance, journeys to the region's other halls and Sea Fox ports (with Tracking Jumps at the
// route's cost and months), and from a port takes Clan Sea Fox's passage to the other region; a hall's random contract takes it back to the hall, in months.
func TestHotSpotsTravel(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2031"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	start := startCommand("standard", "Draconis Reach", "BMKoshi_E")
	start.Set("jumps", "1")
	if r := post(t, srv, "/api/campaign/start", start, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		v.Set("campaign", "hotspots")
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	runNow := func() storage.CampaignRun {
		t.Helper()
		run, _, _ := store.Run(ctx, pt, "hotspots")
		return run
	}
	m, _ := starmap.Load()
	era := m.EraFor(3151)
	toProserpina, _ := m.RouteIn(era, "Tybalt", "Proserpina")
	toHean, _ := m.RouteIn(era, "Tybalt", "Hean")

	// At Tybalt: Proserpina's hall and Hean's port within the region, and the Sea Fox passages to Almotacen.
	page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie))
	for _, want := range []string{
		fmt.Sprintf(`{"kind":"hall","to":"Proserpina","toLabel":"Proserpina","region":"Draconis Reach","what":"Hiring hall","jumps":%d,"months":%d,"cost":%d,"scale":1}`,
			toProserpina.Jumps, toProserpina.Jumps/4, 50+50*toProserpina.Jumps),
		fmt.Sprintf(`{"kind":"hall","to":"Hean","toLabel":"Hean","region":"Draconis Reach","what":"Sea Fox port","jumps":%d,"months":0,"cost":%d,"scale":1}`, toHean.Jumps, 50+50*toHean.Jumps),
		`{"kind":"seafox","to":"Stonarboi","toLabel":"Almotacen (Stonarboi)","region":"Hinterlands","what":"Sea Fox passage to Hinterlands","service":"express","serviceName":"Express","months":3,"cost":2500,"scale":1}`,
		`"atHall":true,"hallLeft":6`, `"maintenance":100,`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the contract section lacks %s", want)
		}
	}
	// Waiting at the hall: 100 SP, not 500.
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != 2900 {
		t.Errorf("a month at the hall: %d SP", run.Warchest)
	}
	// To Proserpina: the route's transport, and its months of travel.
	if code, msg := send("/api/hotspots/travel", url.Values{"to": {"Proserpina"}}); code != http.StatusNoContent {
		t.Fatalf("travel: %d %q", code, msg)
	}
	cost := 50 + 50*toProserpina.Jumps
	if toProserpina.Jumps/4 > 0 {
		st, _ := store.HotSpots(ctx, pt, "hotspots")
		if run := runNow(); run.System != "Tybalt" || st.Trip == nil || st.Trip.To != "Proserpina" {
			t.Fatalf("set out: at %q, %+v", run.System, st.Trip)
		}
		if code, msg := send("/api/hotspots/contract/sign", contractForm("105112A", "1", nil)); code != http.StatusConflict || !strings.Contains(msg, "travelling to Proserpina") {
			t.Errorf("signing on the way: %d %q", code, msg)
		}
		if code, msg := send("/api/hotspots/month/next", url.Values{"travel": {"1"}}); code != http.StatusNoContent {
			t.Fatalf("travel on: %d %q", code, msg)
		}
		cost += 500 * (toProserpina.Jumps / 4) // the travel months' maintenance, at the standard rate
	}
	if run := runNow(); run.System != "Proserpina" || run.Warchest != 2900-cost {
		t.Errorf("at Proserpina: at %q with %d SP, want %d", run.System, run.Warchest, 2900-cost)
	}
	// From Proserpina, no port: no Sea Fox passage.
	if code, _ := send("/api/hotspots/travel", url.Values{"to": {"Stonarboi"}, "service": {"express"}}); code != http.StatusBadRequest {
		t.Errorf("a Sea Fox passage from Proserpina: %d", code)
	}
	// From Tybalt, the express passage to Almotacen: 3 months, 2,500 SP at Scale 1, arriving in the Hinterlands.
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET star_system = 'Tybalt', warchest = 5000`); err != nil {
		t.Fatal(err)
	}
	if code, msg := send("/api/hotspots/travel", url.Values{"to": {"Stonarboi"}, "service": {"express"}}); code != http.StatusNoContent {
		t.Fatalf("Sea Fox: %d %q", code, msg)
	}
	month := runNow().Month
	if page := html.UnescapeString(body(t, srv, "/classic/hotspots/1/", cookie)); !strings.Contains(page, `<h2 id="starmap-inline-title">En route to Almotacen (Stonarboi)</h2>`) ||
		!strings.Contains(page, `"journey":{"kind":"seafox","to":"Stonarboi","toLabel":"Almotacen (Stonarboi)","region":"Hinterlands","service":"Express","months":3,"done":0}`) {
		t.Error("the force page doesn't show the passage")
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{"travel": {"1"}}); code != http.StatusNoContent {
		t.Fatalf("the passage: %d %q", code, msg)
	}
	if run := runNow(); run.System != "Stonarboi" || run.Location != "Hinterlands" || run.Month != month+3 || run.Warchest != 5000-2500-1500 {
		t.Errorf("after the passage: %+v", run)
	}
	manage := html.UnescapeString(body(t, srv, "/classic/hotspots/1/manage/", cookie))
	for _, want := range []string{"Reduced maintenance at the hiring hall (1 of 6 months).", "Booked Clan Sea Fox's express passage to Almotacen (Stonarboi), in the Hinterlands: 3 months, priced at Scale 1. Transport −2,500 SP.",
		"Arrived at Almotacen (Stonarboi), in the Hinterlands."} {
		if !strings.Contains(manage, want) {
			t.Errorf("the history lacks %q", want)
		}
	}

	// A hall's random contract ended far from the hall: the trip back takes months, free, its maintenance paid.
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET star_system = 'Le Blanc', location = 'Draconis Reach', warchest = 5000`); err != nil {
		t.Fatal(err)
	}
	back, _ := m.RouteIn(era, "Le Blanc", "Tybalt")
	if _, err := store.EditHotSpots(ctx, pt, "hotspots", func(e *storage.HotSpotsEdit) error {
		e.Sign = &storage.Contract{Name: "Raid on Le Blanc", Kind: "Raid", Months: 3, Scale: 1, SignedMonth: e.Month, MonthsPaid: 3, Offer: "random:Tybalt:1", Origin: "Tybalt", Destination: "Le Blanc"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, msg := send("/api/hotspots/contract/end", url.Values{"outcome": {"completed"}, "return": {"1"}}); code != http.StatusNoContent {
		t.Fatalf("end and return: %d %q", code, msg)
	}
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	if months := hotspots.TravelMonths(back.Jumps); months > 0 {
		if st.Trip == nil || st.Trip.Kind != storage.TripReturn || st.Trip.Months != months || runNow().System != "Le Blanc" {
			t.Fatalf("the trip back: %+v", st.Trip)
		}
		if code, msg := send("/api/hotspots/month/next", url.Values{"travel": {"1"}}); code != http.StatusNoContent {
			t.Fatalf("travel back: %d %q", code, msg)
		}
		if run := runNow(); run.System != "Tybalt" || run.Warchest != 5000-500*months {
			t.Errorf("back at Tybalt: at %q with %d SP", run.System, run.Warchest)
		}
	} else {
		t.Fatalf("Le Blanc to Tybalt is %d jumps: no months", back.Jumps)
	}
}
