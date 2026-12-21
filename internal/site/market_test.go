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
	if code, msg := send("/api/hotspots/contract/end", url.Values{"outcome": {"victory"}}); code != http.StatusNoContent {
		t.Fatalf("end: %d %q", code, msg)
	}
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
	if code, msg := send("/api/hotspots/contract/end", url.Values{"outcome": {"completed"}}); code != http.StatusNoContent {
		t.Fatalf("end Benfled: %d %q", code, msg)
	}
	if v := market(); v.Place != "Eliminate Koniz Falcons, completed" || v.Pick != 2 || len(v.Offers) != 11 {
		t.Fatalf("Benfled completed: %+v", v)
	}
	send("/api/hotspots/month/next", url.Values{})
	if v := market(); len(v.Offers) != 0 {
		t.Errorf("Benfled's market the month after: %+v", v)
	}
}
