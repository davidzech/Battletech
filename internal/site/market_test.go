package site

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/owned"
)

// A Hot Spots command buys only what its market has for sale this month: at Tybalt's hiring hall the Sea Fox table (2+ one, so never empty), each 'Mech once,
// by offer, never by unit; the next month's market is new; away from the halls nothing is for sale; on a hot spot's contract, the hot spot's.
func TestHotSpotsMarket(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2032"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = 20000`); err != nil {
		t.Fatal(err)
	}
	send := func(v url.Values) (int, string) {
		t.Helper()
		v.Set("campaign", "hotspots")
		res := post(t, srv, "/api/hangar/purchase", v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	market := func(path string) marketView {
		t.Helper()
		m := regexp.MustCompile(`id="market-data" hidden data-market="([^"]*)"`).FindStringSubmatch(body(t, srv, path, cookie))
		if m == nil {
			t.Fatalf("%s has no market", path)
		}
		var v marketView
		if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := market("/classic/hotspots/1/")
	if v.Place != "Tybalt hiring hall" || v.Table != "Clan Sea Fox Purchase Options" || len(v.Offers) < 1 || v.Roll < 2 || v.Month != "April 3151" {
		t.Fatalf("Tybalt's market: %+v", v)
	}
	if m := market("/classic/hotspots/1/manage/"); len(m.Offers) != len(v.Offers) || m.Offers[0].Unit.Unit != v.Offers[0].Unit.Unit {
		t.Error("Manage's market isn't the force page's")
	}
	// Not by unit; by offer, once.
	if code, _ := send(url.Values{"unit": {"BMAtlas_AS7D"}}); code != http.StatusBadRequest {
		t.Errorf("a unit off the market: %d", code)
	}
	if code, _ := send(url.Values{"offer": {"9"}}); code != http.StatusConflict {
		t.Errorf("an offer not for sale: %d", code)
	}
	unit, _ := catalog.ByName(v.Offers[0].Unit.Unit)
	if code, msg := send(url.Values{"offer": {"0"}}); code != http.StatusOK {
		t.Fatalf("buy: %d %q", code, msg)
	}
	run, _, _ := store.Run(ctx, pt, "hotspots")
	if run.Warchest != 20000-unit.BV {
		t.Errorf("bought %s: %d SP", unit.Name, run.Warchest)
	}
	if code, msg := send(url.Values{"offer": {"0"}}); code != http.StatusConflict || !strings.Contains(msg, "already bought") {
		t.Errorf("bought twice: %d %q", code, msg)
	}
	if !market("/classic/hotspots/1/").Offers[0].Bought {
		t.Error("the offer isn't marked bought")
	}
	// The next month, a new market.
	post(t, srv, "/api/hotspots/month/next", url.Values{"campaign": {"hotspots"}}, cookie, srv.URL)
	if v := market("/classic/hotspots/1/"); v.Month != "May 3151" || v.Offers[0].Bought {
		t.Errorf("May's market: %+v", v)
	}
	// Away from the halls, nothing.
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET star_system = 'Tikonov'`); err != nil {
		t.Fatal(err)
	}
	if v := market("/classic/hotspots/1/"); len(v.Offers) != 0 || !strings.Contains(v.None, "Nothing is for sale at Tikonov") {
		t.Errorf("Tikonov's market: %+v", v)
	}
	if code, _ := send(url.Values{"offer": {"0"}}); code != http.StatusConflict {
		t.Errorf("buying at Tikonov: %d", code)
	}
	// On Le Blanc's contract, its market: the Federated Suns table, 7+ one, 11+ two.
	if res := post(t, srv, "/api/hotspots/contract/sign", contractForm("124704A", "1", nil), cookie, srv.URL); res.StatusCode != http.StatusNoContent {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("sign: %d %s", res.StatusCode, b)
	}
	if v := market("/classic/hotspots/1/"); v.Place != "Le Blanc, Operation Sundown" || v.Table != "Federated Suns Purchase Options" || len(v.Rolls) != 2 {
		t.Errorf("Le Blanc's market: %+v", v)
	}
}

// Toland sells one unit from its list the month its contract is signed and one the month it is completed; Benfled one per Scale once completed, nothing
// during it; neither after the month it ended in, nor after a broken contract.
func TestHotSpotsContractMarkets(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2033"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Hinterlands", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = 50000`); err != nil {
		t.Fatal(err)
	}
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		v.Set("campaign", "hotspots")
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	market := func() marketView {
		t.Helper()
		m := regexp.MustCompile(`id="market-data" hidden data-market="([^"]*)"`).FindStringSubmatch(body(t, srv, "/classic/hotspots/1/", cookie))
		if m == nil {
			t.Fatal("no market")
		}
		var v marketView
		if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("112233321", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign Toland: %d %q", code, msg)
	}
	if v := market(); v.Place != "Toland Raid, on signing" || v.Pick != 1 || len(v.Offers) != 6 || v.Table != "New Oberon Confederation Purchase Table" {
		t.Fatalf("Toland on signing: %+v", v)
	}
	if code, msg := send("/api/hangar/purchase", url.Values{"offer": {"5"}}); code != http.StatusOK {
		t.Fatalf("buy the Archer: %d %q", code, msg)
	}
	if code, msg := send("/api/hangar/purchase", url.Values{"offer": {"0"}}); code != http.StatusConflict || !strings.Contains(msg, "as many as it may") {
		t.Errorf("a second on signing: %d %q", code, msg)
	}
	// The next month (its first track fought), nothing (no monthly market) until it is completed.
	st, _ := store.HotSpots(ctx, playthroughID(seed), "hotspots")
	foughtTracks(t, store, playthroughID(seed), st.Contracts[0].Seq, "successful")
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("Toland's second month: %d %q", code, msg)
	}
	if v := market(); len(v.Offers) != 0 || !strings.Contains(v.None, "once it completes the contract") {
		t.Errorf("Toland's second month: %+v", v)
	}
	completeByTracks(t, send, store, playthroughID(seed), st.Contracts[0].Seq, "successful")
	if v := market(); v.Place != "Toland Raid, completed" || v.Pick != 1 || v.Offers[5].Bought {
		t.Fatalf("Toland completed: %+v", v)
	}
	if code, msg := send("/api/hangar/purchase", url.Values{"offer": {"5"}}); code != http.StatusOK {
		t.Fatalf("buy another Archer: %d %q", code, msg)
	}
	if run, _, _ := store.Run(ctx, playthroughID(seed), "hotspots"); run.Warchest > 50000-2*1477 {
		t.Errorf("two Archers bought: %d SP left", run.Warchest)
	}
	// Benfled at Scale 2: nothing during it, two once completed; broken, nothing.
	if code, msg := send("/api/hotspots/contract/sign", contractForm("204055B", "2", nil)); code != http.StatusNoContent {
		t.Fatalf("sign Benfled: %d %q", code, msg)
	}
	if v := market(); len(v.Offers) != 0 {
		t.Errorf("Benfled during the contract: %+v", v)
	}
	st, _ = store.HotSpots(ctx, playthroughID(seed), "hotspots")
	completeByTracks(t, send, store, playthroughID(seed), st.Contracts[0].Seq, "unsuccessful")
	if v := market(); v.Place != "Eliminate Koniz Falcons, completed" || v.Pick != 2 || len(v.Offers) != 11 {
		t.Fatalf("Benfled completed: %+v", v)
	}
	send("/api/hotspots/month/next", url.Values{})
	if v := market(); len(v.Offers) != 0 {
		t.Errorf("Benfled's market the month after: %+v", v)
	}
}

// Markets after tracks: each completed track of Achernar's contract rolls its recovery table and offers one Harvester, kept for sale in later months until
// the contract ends; Chahar's raiders pay two-thirds and see only the latest track's roll.
func TestHotSpotsTrackMarkets(t *testing.T) {
	const seed = "harvesterbuyers77"
	_, srvURL, cookie, send, store, _ := briefCommand(t, seed, 3)
	ctx := context.Background()
	pt := playthroughID(seed)
	market := func() marketView {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srvURL+"/classic/hotspots/1/", nil)
		req.AddCookie(cookie)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		m := regexp.MustCompile(`id="market-data" hidden data-market="([^"]*)"`).FindStringSubmatch(string(b))
		var v marketView
		if m == nil || json.Unmarshal([]byte(html.UnescapeString(m[1])), &v) != nil {
			t.Fatal("no market on the force page")
		}
		return v
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("181999A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	if v := market(); len(v.Tracks) != 0 {
		t.Errorf("before any track: %+v", v.Tracks)
	}
	foughtTracks(t, store, pt, 1, "successful")
	v := market()
	if len(v.Tracks) != 2 || v.Tracks[1].Pick != 1 || len(v.Tracks[1].Offers) != 1 || v.Tracks[1].Offers[0].Unit.Unit != "IMHarvester_HVR199MAAgroMechMOD" {
		t.Fatalf("after track 1: %+v", v.Tracks)
	}
	if want := (v.Tracks[0].Roll >= 7) == (len(v.Tracks[0].Offers) > 0); !want {
		t.Errorf("the recovery roll %d gave %d offers", v.Tracks[0].Roll, len(v.Tracks[0].Offers))
	}
	place := v.Tracks[1].Place
	before, _, _ := store.Run(ctx, pt, "hotspots")
	if code, msg := send("/api/hangar/purchase", url.Values{"place": {place}, "offer": {"0"}}); code != http.StatusOK {
		t.Fatalf("buy the Harvester: %d %q", code, msg)
	}
	if after, _, _ := store.Run(ctx, pt, "hotspots"); before.Warchest-after.Warchest != v.Tracks[1].Offers[0].Price || v.Tracks[1].Offers[0].Price != 605 {
		t.Errorf("paid %d", before.Warchest-after.Warchest)
	}
	if code, _ := send("/api/hangar/purchase", url.Values{"place": {place}, "offer": {"0"}}); code != http.StatusConflict {
		t.Errorf("a second Harvester from the same track: %d", code)
	}
	if code, _ := send("/api/hangar/purchase", url.Values{"place": {"track:1:9:0"}, "offer": {"0"}}); code != http.StatusConflict {
		t.Errorf("a market never rolled: %d", code)
	}
	// The next month the track's offers stand, the Harvester bought; a second track adds its own.
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	foughtTracks(t, store, pt, 1, "unsuccessful")
	if v := market(); len(v.Tracks) != 4 || !v.Tracks[1].Offers[0].Bought || v.Tracks[3].Offers[0].Bought {
		t.Errorf("two tracks on: %+v", v.Tracks)
	}
	if code, msg := send("/api/hangar/purchase", url.Values{"place": {strings.Replace(place, ":1:1:", ":1:2:", 1)}, "offer": {"0"}}); code != http.StatusOK {
		t.Errorf("track 2's Harvester: %d %q", code, msg)
	}
	completeByTracks(t, send, store, pt, 1, "unsuccessful")
	if v := market(); len(v.Tracks) != 0 {
		t.Errorf("the contract over, its tracks' markets close: %+v", v.Tracks)
	}

	// Chahar: the raiders' price, and only the latest track's roll.
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET location = 'Hinterlands', star_system = 'Chahar'`); err != nil {
		t.Fatal(err)
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("105837B", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign Chahar: %d %q", code, msg)
	}
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	foughtTracks(t, store, pt, st.Contracts[0].Seq, "successful", "successful", "successful")
	v = market()
	if len(v.Tracks) != 1 || !strings.HasPrefix(v.Tracks[0].Label, "After track 3") || v.Tracks[0].Until != "until the next track's roll" {
		t.Fatalf("Chahar: %+v", v.Tracks)
	}
	for _, o := range v.Tracks[0].Offers {
		if o.Price != o.Unit.BV*2/3 {
			t.Errorf("%s at %d, BV %d", o.Unit.Name, o.Price, o.Unit.BV)
		}
	}
}

// Alyina's factory 'Mech: free on completing the contract, but only with a track completed and both fought.
func TestHotSpotsFreeRewardMarket(t *testing.T) {
	for _, tc := range []struct {
		results []string
		open    bool
	}{{[]string{"successful", "unsuccessful"}, true}, {[]string{"unsuccessful", "unsuccessful"}, false}} {
		seed := "factoryzonefour" + strings.Join(tc.results, "")[:4]
		_, srvURL, cookie, send, store, _ := briefCommand(t, seed, 3)
		ctx := context.Background()
		pt := playthroughID(seed)
		if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET location = 'Hinterlands', star_system = 'Alyina'`); err != nil {
			t.Fatal(err)
		}
		if code, msg := send("/api/hotspots/contract/sign", contractForm("454987A", "1", nil)); code != http.StatusNoContent {
			t.Fatalf("sign: %d %q", code, msg)
		}
		foughtTracks(t, store, pt, 1, tc.results...)
		completeByTracks(t, send, store, pt, 1, "unsuccessful")
		req, _ := http.NewRequest(http.MethodGet, srvURL+"/classic/hotspots/1/", nil)
		req.AddCookie(cookie)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		m := regexp.MustCompile(`id="market-data" hidden data-market="([^"]*)"`).FindStringSubmatch(string(b))
		var v marketView
		if m == nil || json.Unmarshal([]byte(html.UnescapeString(m[1])), &v) != nil {
			t.Fatal("no market")
		}
		if open := v.Table == "Alyina Factory Options"; open != tc.open {
			t.Fatalf("%v: the factory's market %+v", tc.results, v)
		}
		if !tc.open {
			continue
		}
		if v.Pick != 1 || len(v.Offers) != 21 || v.Offers[0].Price != 0 {
			t.Errorf("the factory 'Mechs: pick %d, %d offers, %d SP", v.Pick, len(v.Offers), v.Offers[0].Price)
		}
		run, _, _ := store.Run(ctx, pt, "hotspots")
		if code, msg := send("/api/hangar/purchase", url.Values{"offer": {"10"}}); code != http.StatusOK {
			t.Fatalf("take a Jade Phoenix: %d %q", code, msg)
		}
		if after, _, _ := store.Run(ctx, pt, "hotspots"); after.Warchest != run.Warchest {
			t.Errorf("a free 'Mech cost %d", run.Warchest-after.Warchest)
		}
	}
}

// A command that plays with its own miniatures: a unit the market rolls that the collection lacks is replaced by one it has (the same kind and class), the
// replacement stays when the collection changes, a change made in the game takes effect the next month, and a bad link is refused.
func TestHotSpotsCollectionReplacesTheMarket(t *testing.T) {
	const id = "e7aadf81-ca10-4108-a8d7-b71118e6558d"
	link := "https://mekbay.com/?filters=_tags%3AOwned+Units&pt=" + id + "%3AOwned+Units&gs=cbt"
	locust, _ := catalog.ByName("BMLocust_LCT3M")
	atlas, _ := catalog.ByName("BMAtlas_AS7K")
	tagOf := func(us ...catalog.Unit) mekbay.TagList {
		l := mekbay.TagList{Name: "Owned Units", Chassis: map[string]int{}, Units: map[string]int{}}
		for _, u := range us {
			l.Chassis[owned.Key(u)]++
		}
		return l
	}
	fake := &fakeMekBay{hangar: startingHangar(), tags: map[string]mekbay.TagList{id + ":Owned Units": tagOf(locust, atlas)}}
	srv, store := newMekBayTestServer(t, fake)
	ctx := context.Background()
	const seed = "henshintigers2032"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	// A link to no tag is refused before anything is made.
	bad := startCommand("standard", "Draconis Reach", "BMKoshi_E")
	bad.Set("collection", "https://mekbay.com/?pt="+id+"%3ANothing")
	if r := post(t, srv, "/api/campaign/start", bad, cookie, srv.URL); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("a tag that doesn't exist: %d", r.StatusCode)
	}
	good := startCommand("standard", "Draconis Reach", "BMKoshi_E")
	good.Set("collection", link)
	if r := post(t, srv, "/api/campaign/start", good, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	market := func() marketView {
		t.Helper()
		m := regexp.MustCompile(`id="market-data" hidden data-market="([^"]*)"`).FindStringSubmatch(body(t, srv, "/classic/hotspots/1/", cookie))
		if m == nil {
			t.Fatal("no market")
		}
		var v marketView
		if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := market()
	if len(v.Offers) == 0 {
		t.Fatal("nothing for sale")
	}
	allowed := map[string]bool{locust.Chassis: true, atlas.Chassis: true}
	for _, o := range v.Offers {
		u, _ := catalog.ByName(o.Unit.Unit)
		if !allowed[u.Chassis] {
			t.Errorf("%s isn't in the collection", u.Name)
		}
	}
	if v.Scrap == nil {
		t.Fatal("no scrapyard")
	}
	if u, _ := catalog.ByName(v.Scrap.Unit.Unit); !allowed[u.Chassis] {
		t.Errorf("the scrapyard's %s isn't in the collection", u.Name)
	}
	if rows, _ := store.Swaps(ctx, pt, "hotspots", 3151*12+3); len(rows) == 0 {
		t.Error("the replacements are kept")
	}
	// The collection shrinks to a lone Locust: this month's market doesn't change, the stored replacements stand.
	fake.mu.Lock()
	fake.tags[id+":Owned Units"] = tagOf(locust)
	fake.mu.Unlock()
	again := market()
	for i, o := range again.Offers {
		if o.Unit.Unit != v.Offers[i].Unit.Unit {
			t.Errorf("offer %d changed with the collection: %s then %s", i, v.Offers[i].Unit.Unit, o.Unit.Unit)
		}
	}
	// A change in the game applies from the next month.
	set := func(link string) int {
		return post(t, srv, "/api/hotspots/collection", url.Values{"campaign": {"hotspots"}, "link": {link}}, cookie, srv.URL).StatusCode
	}
	if set("nonsense") != http.StatusBadRequest {
		t.Error("a link that isn't a tag is refused")
	}
	if set("") != http.StatusNoContent {
		t.Fatal("clearing it")
	}
	if c, _ := store.Collection(ctx, pt, "hotspots"); c.For(3151*12+3) == "" || c.For(3151*12+4) != "" {
		t.Errorf("a change takes effect next month: %+v", c)
	}
}
