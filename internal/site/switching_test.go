package site

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/storage"
)

// accountPage is the home page as the browser sees it.
func accountPage(t *testing.T, b *http.Client, srv *httptest.Server) string {
	t.Helper()
	res, err := b.Get(srv.URL + "/")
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

func postForm(t *testing.T, b *http.Client, srv *httptest.Server, path string, v url.Values) int {
	t.Helper()
	res, err := b.PostForm(srv.URL+path, v)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// A browser keeps the accounts it has used: adding one keeps the other, switching and forgetting go by the account's ID (never the seed), and the page
// never carries a saved seed but the one in use.
func TestAccountSwitching(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := t.Context()
	b := discordBrowser(t)
	a, c := "alphaaccount00001", "charlieaccount0001"
	for seed, name := range map[string]string{a: "Alpha", c: "Charlie"} {
		if _, err := store.EnsurePlaythrough(ctx, playthroughID(seed)); err != nil {
			t.Fatal(err)
		}
		if err := store.SetAccountName(ctx, playthroughID(seed), name); err != nil {
			t.Fatal(err)
		}
	}
	if code := postForm(t, b, srv, "/api/seed", url.Values{"seed": {a}}); code != http.StatusOK {
		t.Fatalf("first seed: %d", code)
	}
	if code := postForm(t, b, srv, "/api/seed", url.Values{"seed": {c}, "add": {"1"}}); code != http.StatusOK {
		t.Fatalf("add: %d", code)
	}
	if got := seedIn(b, srv.URL); got != c {
		t.Fatalf("after adding: %q", got)
	}
	page := accountPage(t, b, srv)
	if !strings.Contains(page, "<b>Alpha</b>") || !strings.Contains(page, "<b>Charlie</b>") || strings.Contains(page, a) {
		t.Errorf("the menu lists both accounts and no other seed:\n%s", page)
	}
	if code := postForm(t, b, srv, "/api/seed/switch", url.Values{"id": {playthroughID(a)}}); code != http.StatusNoContent {
		t.Fatalf("switch: %d", code)
	}
	if got := seedIn(b, srv.URL); got != a {
		t.Errorf("after switching: %q", got)
	}
	if code := postForm(t, b, srv, "/api/seed/switch", url.Values{"id": {playthroughID("strangerseed00001")}}); code != http.StatusNotFound {
		t.Errorf("switching to an account the browser lacks: %d", code)
	}
	if code := postForm(t, b, srv, "/api/seed/forget", url.Values{"id": {playthroughID(a)}}); code != http.StatusBadRequest {
		t.Errorf("forgetting the account in use: %d", code)
	}
	if code := postForm(t, b, srv, "/api/seed/forget", url.Values{"id": {playthroughID(c)}}); code != http.StatusNoContent {
		t.Fatalf("forget: %d", code)
	}
	if code := postForm(t, b, srv, "/api/seed/switch", url.Values{"id": {playthroughID(c)}}); code != http.StatusNotFound {
		t.Errorf("switching to a forgotten account: %d", code)
	}
	// Changing the seed (without add) replaces the one in use instead of adding.
	d := "deltaaccount00001"
	postForm(t, b, srv, "/api/seed", url.Values{"seed": {d}})
	if got := savedFor(t, b, srv); len(got) != 1 || got[0] != d {
		t.Errorf("after changing the seed: %v", got)
	}
}

// savedFor reads the seeds cookie from the jar (a test may; page scripts can't).
func savedFor(t *testing.T, b *http.Client, srv *httptest.Server) []string {
	t.Helper()
	u, _ := url.Parse(srv.URL)
	for _, c := range b.Jar.Cookies(u) {
		if c.Name == seedsCookie {
			return strings.Split(c.Value, ".")
		}
	}
	return nil
}

// A Discord user with several linked seeds gets all of them in a new browser, on the one linked first; linking another account adds to them.
func TestDiscordSeveralAccounts(t *testing.T) {
	discord := fakeDiscord(t, map[string]discordUser{"wolf": {ID: "100", Username: "wolfpack", GlobalName: "Wolf Pack"}})
	store, err := storage.OpenSQLite(t.TempDir() + "/accounts.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	srv := httptest.NewServer(NewHandler(plainScenario001Root(t), store, WithMekBay(&fakeMekBay{hangar: startingHangar()}), withFakeDiscord(discord.URL)))
	t.Cleanup(srv.Close)

	b := discordBrowser(t)
	signIn(t, b, srv.URL, "wolf", "") // a new account
	first := seedIn(b, srv.URL)
	second := "secondwolfaccount1"
	if code := postForm(t, b, srv, "/api/seed", url.Values{"seed": {second}, "add": {"1"}}); code != http.StatusOK {
		t.Fatalf("add: %d", code)
	}
	signIn(t, b, srv.URL, "wolf", "&link=1") // links the one in use besides the first
	other := discordBrowser(t)
	signIn(t, other, srv.URL, "wolf", "")
	if got := seedIn(other, srv.URL); got != first && got != second { // linked in the same second, so either may be first
		t.Errorf("a new browser opens one of the accounts: %q, want %q or %q", got, first, second)
	}
	if got := savedFor(t, other, srv); len(got) != 2 {
		t.Errorf("a new browser has both accounts: %v", got)
	}
}
