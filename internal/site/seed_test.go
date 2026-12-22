package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/storage"
)

const (
	goodInstance = "01a12f9e-188f-7158-ad67-3fc9700ec733"
	goodSel      = "01a12f9d-a79b-717d-8c84-d5da73d2f9a5"
	// goodHangar is a link as a player pastes it, with a unit selection; the site keeps only goodHangarURL.
	goodHangar    = "https://mekbay.com/?instance=" + goodInstance + "&sel=" + goodSel
	goodHangarURL = "https://mekbay.com/?instance=" + goodInstance
)

func TestValidSeed(t *testing.T) {
	for seed, want := range map[string]bool{
		"abcd1234":              true,
		"a1b2c3d4e5f6":          true,
		strings.Repeat("a", 32): true,
		"abc1234":               false, // too short
		strings.Repeat("a", 33): false, // too long
		"ABCD1234":              false, // uppercase
		"abcd-1234":             false, // punctuation
		"abcd 1234":             false, // space
		"":                      false,
		"abcd1234\n":            false,
		"éééééééé":              false,
	} {
		if got := validSeed(seed); got != want {
			t.Errorf("validSeed(%q) = %v, want %v", seed, got, want)
		}
	}
}

func TestPlaythroughIDIsStableAndOpaque(t *testing.T) {
	a, b := playthroughID("abcd1234"), playthroughID("abcd1234")
	if a != b || len(a) != 64 || strings.Contains(a, "abcd1234") {
		t.Fatalf("bad id %q", a)
	}
	if playthroughID("abcd1235") == a {
		t.Fatal("different seeds must give different ids")
	}
}

func TestParseAccountName(t *testing.T) {
	for in, want := range map[string]string{
		"Wolf's Dragoons":         "Wolf's Dragoons",
		"  Kell   Hounds ":        "Kell Hounds",
		"Wolf\nDragoons":          "Wolf Dragoons",
		"Wolf’s Dragoons":         "Wolf’s Dragoons",
		"1st Somerset Strikers":   "1st Somerset Strikers",
		"Gray Death Legion (GDL)": "Gray Death Legion (GDL)",
		"Écureuils d'Or":          "Écureuils d'Or",
	} {
		if got, err := parseAccountName(in); err != nil || got != want {
			t.Errorf("parseAccountName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "-Dragoons", "<script>alert(1)</script>", "Wolf\x00Dragoons", strings.Repeat("a", 41), "Dragoons/../"} {
		if _, err := parseAccountName(bad); err == nil {
			t.Errorf("parseAccountName(%q) should fail", bad)
		}
	}
}

// newTestServer is a site with a fake MekBay whose hangar meets Refusal War's starting conditions, so tests that
// start campaigns never touch the network.
func newTestServer(t *testing.T) (*httptest.Server, *storage.Store) {
	t.Helper()
	return newMekBayTestServer(t, &fakeMekBay{hangar: startingHangar()})
}

func post(t *testing.T, srv *httptest.Server, path string, form url.Values, cookie *http.Cookie, origin string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func body(t *testing.T, srv *httptest.Server, path string, cookie *http.Cookie) string {
	t.Helper()
	req, _ := http.NewRequest("GET", srv.URL+path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := res.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return sb.String()
}

func TestSeedAndCampaignFlow(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()

	// First visit: no seed, so the page asks for one.
	home := body(t, srv, "/", nil)
	if !strings.Contains(home, `id="seed-dialog"`) || !strings.Contains(home, `data-seed=""`) || !strings.Contains(home, "Sign in") {
		t.Fatal("first visit should offer the seed dialog")
	}

	// A bad seed is refused and nothing is stored.
	if res := post(t, srv, "/api/seed", url.Values{"seed": {"Bad Seed!"}}, nil, ""); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad seed: got %d", res.StatusCode)
	}

	// A new seed must be long enough not to be guessed (16 or more): a shorter one is refused, even through a cookie set by hand.
	if res := post(t, srv, "/api/seed", url.Values{"seed": {"wolfpack2026"}}, nil, ""); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("a short new seed: got %d", res.StatusCode)
	}
	short := &http.Cookie{Name: "seed", Value: "wolfpack2026"}
	if res := post(t, srv, "/api/account", url.Values{"account": {"Wolf Pack"}}, short, srv.URL); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("naming an account for a short new seed: got %d", res.StatusCode)
	}
	if _, found, _ := store.Playthrough(ctx, playthroughID("wolfpack2026")); found {
		t.Fatal("a short new seed made an account")
	}
	// An account made before the rule keeps its shorter seed: it signs in, and can be renamed.
	if _, err := store.EnsurePlaythrough(ctx, playthroughID("oldwolves")); err != nil {
		t.Fatal(err)
	}
	if err := store.SetAccountName(ctx, playthroughID("oldwolves"), "Old Wolves"); err != nil {
		t.Fatal(err)
	}
	if res := post(t, srv, "/api/seed", url.Values{"seed": {"oldwolves"}}, nil, ""); res.StatusCode != http.StatusOK {
		t.Fatalf("an existing account's short seed: got %d", res.StatusCode)
	}
	if res := post(t, srv, "/api/account", url.Values{"account": {"Older Wolves"}}, &http.Cookie{Name: "seed", Value: "oldwolves"}, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("renaming an existing account with a short seed: got %d", res.StatusCode)
	}

	// A good seed sets an HttpOnly cookie and reports it as not yet configured.
	res := post(t, srv, "/api/seed", url.Values{"seed": {"wolfpack2026xxxx"}}, nil, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("good seed: got %d", res.StatusCode)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "seed" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != "wolfpack2026xxxx" || !cookie.HttpOnly || cookie.MaxAge <= 0 {
		t.Fatalf("bad seed cookie: %+v", cookie)
	}
	id := playthroughID("wolfpack2026xxxx")

	// With the cookie, the page now asks to finish setup.
	if page := body(t, srv, "/", cookie); !strings.Contains(page, `data-seed="wolfpack2026xxxx"`) || !strings.Contains(page, "Finish setup") {
		t.Fatal("seeded but unconfigured page should say Finish setup")
	} else if strings.Contains(page, `id="hangar-link"`) {
		t.Fatal("no hangar link before setup")
	}
	// Neither choosing a seed nor viewing pages with one records anything: the playthrough's row is made when its account is named, so made-up
	// seed cookies can't fill the table.
	for _, path := range []string{"/classic/refusalwar/1/", "/classic/refusalwar/1/scenario_001/", "/nowhere/"} {
		body(t, srv, path, cookie)
		body(t, srv, path, &http.Cookie{Name: "seed", Value: "madeupseed" + strconv.Itoa(len(path))})
	}
	var rows int
	if err := store.DB().QueryRow(`SELECT COUNT(*) FROM playthroughs WHERE id <> ?`, playthroughID("oldwolves")).Scan(&rows); err != nil || rows != 0 { // but the account made by hand above
		t.Fatalf("a seed with no named account has no row: %d rows (%v)", rows, err)
	}

	// Naming the company needs a seed cookie and a sensible name.
	if r := post(t, srv, "/api/account", url.Values{"account": {"Wolf's Dragoons"}}, nil, ""); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("company without a seed: got %d", r.StatusCode)
	}
	for _, bad := range []string{"", "   ", "<b>", strings.Repeat("a", 41)} {
		if r := post(t, srv, "/api/account", url.Values{"account": {bad}}, cookie, ""); r.StatusCode != http.StatusBadRequest {
			t.Fatalf("bad company %q: got %d", bad, r.StatusCode)
		}
	}
	if r := post(t, srv, "/api/account", url.Values{"account": {"Wolf's Dragoons"}}, cookie, "https://evil.example"); r.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin: got %d", r.StatusCode)
	}
	if pt, _, _ := store.Playthrough(ctx, id); pt.Configured() {
		t.Fatal("rejected requests must not name the company")
	}
	// A campaign can't be started before the company has a name.
	camp := startForm(goodHangar, "Alrek", "Katarina")
	if r := post(t, srv, "/api/campaign/start", camp, cookie, srv.URL); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("start before naming the company: got %d", r.StatusCode)
	}

	// A good name is saved, tidied.
	if r := post(t, srv, "/api/account", url.Values{"account": {"  Wolf's   Dragoons "}}, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("good company: got %d", r.StatusCode)
	}
	if pt, _, _ := store.Playthrough(ctx, id); !pt.Configured() || pt.AccountName != "Wolf's Dragoons" {
		t.Fatalf("company not saved correctly: %+v", pt)
	}
	// The stored key must not be the seed.
	var raw string
	if err := store.DB().QueryRow(`SELECT id FROM playthroughs`).Scan(&raw); err != nil || raw == "" || strings.Contains(raw, "wolfpack") {
		t.Fatalf("seed must not be stored: %q (%v)", raw, err)
	}

	// Entering the same seed again (say, on another device) finds the named company.
	res = post(t, srv, "/api/seed", url.Values{"seed": {"wolfpack2026xxxx"}}, nil, "")
	var out strings.Builder
	buf := make([]byte, 256)
	n, _ := res.Body.Read(buf)
	out.Write(buf[:n])
	if !strings.Contains(out.String(), `"configured":true`) {
		t.Fatalf("existing company should report configured: %q", out.String())
	}
	page := body(t, srv, "/", cookie)
	if !strings.Contains(page, `<span class="account">Wolf&#39;s Dragoons</span></button>`) {
		t.Fatalf("configured page should show the account name on the chip: %.1500s", page)
	}
	if strings.Contains(page, "wolf…") {
		t.Fatal("the header chip should not show the seed")
	}
	if strings.Contains(page, `id="hangar-link"`) {
		t.Fatal("no hangar link before a campaign is started")
	}
	if strings.Contains(page, `id="theme"`) {
		t.Fatal("the theme toggle is gone")
	}

	// The campaign page offers to start it.
	if c := body(t, srv, "/classic/refusalwar/", cookie); !strings.Contains(c, `id="wizard-open"`) || !strings.Contains(c, "Start a new force") || strings.Contains(c, "Campaign started") {
		t.Fatalf("unstarted campaign page: %.1500s", c)
	}

	// Starting needs a seed, the same origin, a known campaign and a valid hangar link.
	for name, c := range map[string]struct {
		form   url.Values
		cookie *http.Cookie
		origin string
		status int
	}{
		"no seed":          {camp, nil, srv.URL, http.StatusBadRequest},
		"cross-origin":     {camp, cookie, "https://evil.example", http.StatusForbidden},
		"unknown campaign": {url.Values{"campaign": {"nope"}, "hangar": {goodHangar}}, cookie, srv.URL, http.StatusNotFound},
		"bad hangar":       {url.Values{"campaign": {"refusalwar"}, "hangar": {"https://evil.example/?instance=" + goodInstance}}, cookie, srv.URL, http.StatusBadRequest},
	} {
		if r := post(t, srv, "/api/campaign/start", c.form, c.cookie, c.origin); r.StatusCode != c.status {
			t.Errorf("start, %s: got %d, want %d", name, r.StatusCode, c.status)
		}
	}
	if _, ok, _ := store.Run(ctx, id, "refusalwar"); ok {
		t.Fatal("rejected starts must not start the campaign")
	}

	// A valid start records the campaign's own hangar.
	if r := post(t, srv, "/api/campaign/start", camp, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("good start: got %d", r.StatusCode)
	}
	run, ok, _ := store.Run(ctx, id, "refusalwar")
	if !ok || !run.Started() || run.Campaign != "refusalwar" {
		t.Fatalf("campaign not started correctly: %+v (started=%v)", run, ok)
	}
	if h := runHangar(t, store, "wolfpack2026xxxx", "refusalwar"); len(h.Units) != 5 {
		t.Fatalf("the campaign's own hangar: %+v", h)
	}
	if _, ok, _ := store.Run(ctx, id, "another-campaign"); ok {
		t.Fatal("starting one campaign must not start another")
	}

	// The site owns the hangar, so no page links to it.
	for _, path := range []string{"/classic/refusalwar/1/", "/classic/refusalwar/1/scenario_000/"} {
		if strings.Contains(body(t, srv, path, cookie), `id="hangar-link"`) {
			t.Errorf("%s should not link to a hangar", path)
		}
	}
	if strings.Contains(body(t, srv, "/", cookie), `id="hangar-link"`) {
		t.Error("the home page isn't in a campaign, so it has no hangar link")
	}
	if c := body(t, srv, "/classic/refusalwar/1/manage/", cookie); strings.Contains(c, "Re-import hangar") || strings.Contains(c, `id="run-dialog"`) {
		t.Errorf("started campaign page has no Re-import hangar: %.1500s", c)
	}

	// Starting again never replaces a started force's hangar: a start makes a new force (this one is refused, with no pilots), and the first keeps its own.
	other := "https://mekbay.com/?instance=01a12f98-8a21-7d12-b43d-52bb70872376"
	before, _ := store.Hangar(ctx, id, "refusalwar")
	if r := post(t, srv, "/api/campaign/start", url.Values{"campaign": {"refusalwar"}, "hangar": {other}}, cookie, srv.URL); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("starting again without pilots: got %d", r.StatusCode)
	}
	var runs int
	_ = store.DB().QueryRow(`SELECT COUNT(*) FROM campaign_runs`).Scan(&runs)
	if now, _ := store.Hangar(ctx, id, "refusalwar"); runs != 1 || string(now) != string(before) {
		t.Fatalf("the one run keeps its hangar: %d runs", runs)
	}
}

// The account settings ask for a name and nothing else: no player ever enters a MekBay user ID, and posting one changes nothing.
func TestAccountSettingsAskForNoMekBayIDs(t *testing.T) {
	srv, store := newTestServer(t)
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {"wolfpack2026xxxx"}}, nil, "").Cookies()[0]
	page := body(t, srv, "/", cookie)
	for _, gone := range []string{"uid_p1", "mekbay-id", "MekBay user ID", "clear_uid"} {
		if strings.Contains(page, gone) {
			t.Errorf("the account form no longer mentions %q", gone)
		}
	}
	if !strings.Contains(page, `name="account"`) {
		t.Error("the account form still asks for the account name")
	}
	if r := post(t, srv, "/api/account", url.Values{"account": {"Wolf's Dragoons"}}, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("a name, with a stray ID field: %d", r.StatusCode)
	}
	var n int
	if err := store.DB().QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'player_accounts'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("there is nowhere to keep a player's own ID: %d %v", n, err)
	}
}

func TestInvalidCookieIsIgnored(t *testing.T) {
	srv, _ := newTestServer(t)
	page := body(t, srv, "/", &http.Cookie{Name: "seed", Value: "NOT VALID"})
	if !strings.Contains(page, `data-seed=""`) {
		t.Fatal("a malformed seed cookie should be treated as no seed")
	}
}

func TestStaticFilesRevalidate(t *testing.T) {
	srv, _ := newTestServer(t)
	res, err := http.Get(srv.URL + "/static/bt_oldstyle.ttf")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	tag := res.Header.Get("ETag")
	if tag == "" {
		t.Fatal("static file served without an ETag")
	}
	req, _ := http.NewRequest("GET", srv.URL+"/static/bt_oldstyle.ttf", nil)
	req.Header.Set("If-None-Match", tag)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotModified {
		t.Fatalf("revalidating with the ETag gave %d, want 304", res.StatusCode)
	}
}

func TestShortCommit(t *testing.T) {
	for in, want := range map[string]string{
		"dev":     "dev",
		"e42dcb5": "e42dcb5",
		"e42dcb519e167135fb40db03d94a087dbc10261b":       "e42dcb5",
		"e42dcb519e167135fb40db03d94a087dbc10261b-dirty": "e42dcb5", // the "-dirty" mark is dropped
	} {
		if got := shortCommit(in); got != want {
			t.Errorf("shortCommit(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSeedCookieSecure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		proto string
		want  bool
	}{
		{"plain HTTP", "", false},
		{"proxy https", "https", true},
		{"proxy HTTPS upper case", "HTTPS", true},
		{"proxy http", "http", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.proto != "" {
				r.Header.Set("X-Forwarded-Proto", tc.proto)
			}
			w := httptest.NewRecorder()
			setSeedCookie(w, r, "abcd1234")
			cookies := w.Result().Cookies()
			if len(cookies) != 2 || cookies[0].Secure != tc.want || cookies[1].Secure != tc.want { // the seed and the saved seeds
				t.Fatalf("cookies %+v, want two with Secure=%v", cookies, tc.want)
			}
		})
	}
}
