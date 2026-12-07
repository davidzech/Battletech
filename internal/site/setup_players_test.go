package site

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Starting a campaign asks how many players, within the campaign's range, and needs nothing else from them.
func TestStartNeedsAPlayerCount(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar()}
	srv, store := newMekBayTestServer(t, fake)
	ctx := context.Background()
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"wolfpack2026xxxx"}}, nil, "").Cookies()[0]
	id := playthroughID("wolfpack2026xxxx")
	post(t, srv, "/api/account", url.Values{"account": {"Wolf Pack"}}, cookie, srv.URL)
	start := func(players string) *http.Response {
		v := startForm(goodHangar, "Alrek", "Katarina")
		if players == "" {
			v.Del("players")
		} else {
			v.Set("players", players)
		}
		return post(t, srv, "/api/campaign/start", v, cookie, srv.URL)
	}
	started := func() bool { _, ok, _ := store.Run(ctx, id, "refusalwar"); return ok }
	// Refusal War allows 1 to 2 players: a count is required and must be within range.
	for name, players := range map[string]string{"none sent": "", "zero": "0", "too many": "3", "not a number": "two"} {
		if r := start(players); r.StatusCode != http.StatusBadRequest || started() {
			t.Errorf("%s: %d", name, r.StatusCode)
		}
	}
	if r := start("2"); r.StatusCode != http.StatusNoContent {
		t.Fatalf("two players, with no MekBay user IDs anywhere: %d", r.StatusCode)
	}
	if run, _, _ := store.Run(ctx, id, "refusalwar"); run.Players != 2 {
		t.Errorf("the chosen count is saved as the run's default: %+v", run)
	}
}

func TestOverviewDefaultPlayers(t *testing.T) {
	srv, store, cookie := startedCompany(t) // started with one player
	ctx := context.Background()
	pt, _, _ := store.Playthrough(ctx, playthroughID("wolfpack2026xxxx"))
	set := func(players string) int {
		return post(t, srv, "/api/campaign/players", url.Values{"campaign": {"refusalwar"}, "players": {players}}, cookie, srv.URL).StatusCode
	}
	run := func() int { r, _, _ := store.Run(ctx, pt.ID, "refusalwar"); return r.Players }
	if got := post(t, srv, "/api/campaign/players", url.Values{"campaign": {"refusalwar"}, "players": {"2"}}, cookie, "https://evil.example").StatusCode; got != http.StatusForbidden {
		t.Errorf("cross-origin: %d", got)
	}
	if run() != 1 {
		t.Fatalf("started with one player: %d", run())
	}
	for _, bad := range []string{"", "0", "3", "x"} {
		if got := set(bad); got != http.StatusBadRequest || run() != 1 {
			t.Errorf("players=%q: %d", bad, got)
		}
	}
	if got := set("2"); got != http.StatusNoContent || run() != 2 {
		t.Errorf("two players, with no MekBay user IDs anywhere: %d, saved %d", got, run())
	}
	page := body(t, srv, "/classic/refusalwar/1/manage/", cookie)
	for _, want := range []string{`id="overview"`, `id="force-name"`, `data-players="2"`, "/static/overview.js"} {
		if !strings.Contains(page, want) {
			t.Errorf("the Manage page is missing %q", want)
		}
	}
	if strings.Contains(page, `class="section-title">Warchest<`) || strings.Contains(page, "data-player-ids") {
		t.Error("the section is Overview now, and says nothing of saved IDs")
	}
	// Its readouts, as an Aces force's: the warchest (once called Funds), the hangar's base BV and the missions completed; the default players are in Settings.
	warchest, bv, missions := strings.Index(page, `id="overview-warchest"`), strings.Index(page, `id="overview-bv"`), strings.Index(page, `id="overview-missions"`)
	if warchest < 0 || bv < warchest || missions < bv || strings.Contains(page, ">Funds<") || !strings.Contains(page, `id="settings-dialog"`) || !strings.Contains(page, `id="overview-players-pick"`) {
		t.Error("the Manage page's readouts should be Warchest, Total BV and Scenarios, with the default players in Settings")
	}
}
