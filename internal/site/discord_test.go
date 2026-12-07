package site

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/storage"
)

// fakeDiscord answers Discord's OAuth2 token exchange and /users/@me for the users it knows (by the code the test sends back), checking the application's
// secret and the redirect URL. Its /authorize sends a browser straight back as the user "wolf", as Discord does once the user agrees.
func fakeDiscord(t *testing.T, users map[string]discordUser) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/authorize":
			back, _ := url.Parse(r.URL.Query().Get("redirect_uri"))
			back.RawQuery = url.Values{"code": {"wolf"}, "state": {r.URL.Query().Get("state")}}.Encode()
			http.Redirect(w, r, back.String(), http.StatusFound)
		case "/api/oauth2/token":
			_ = r.ParseForm()
			if r.PostForm.Get("client_secret") != "secret" || !strings.HasSuffix(r.PostForm.Get("redirect_uri"), "/auth/discord/callback") {
				http.Error(w, "bad client", http.StatusUnauthorized)
				return
			}
			if _, ok := users[r.PostForm.Get("code")]; !ok {
				http.Error(w, "bad code", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-" + r.PostForm.Get("code")})
		case "/api/users/@me":
			u, ok := users[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer tok-")]
			if !ok {
				http.Error(w, "bad token", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(u)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// withFakeDiscord turns Discord sign-in on against a fake Discord.
func withFakeDiscord(base string) Option {
	return func(s *Server) {
		s.discord = &discordConfig{clientID: "app", secret: "secret", authorizeURL: base + "/authorize", api: base + "/api", client: http.DefaultClient}
	}
}

// discordBrowser is a browser with cookies that stops at redirects, so a test can play Discord's part between them.
func discordBrowser(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// signIn goes through Discord sign-in as the user with that code: to the site's start, to (fake) Discord, back to the callback. It answers the callback.
func signIn(t *testing.T, b *http.Client, site string, code, extra string) *http.Response {
	t.Helper()
	res, err := b.Get(site + "/auth/discord?return=/classic/" + extra)
	if err != nil || res.StatusCode != http.StatusFound {
		t.Fatalf("start: %v %v", res, err)
	}
	to, _ := url.Parse(res.Header.Get("Location"))
	if to.Path != "/authorize" || to.Query().Get("client_id") != "app" || to.Query().Get("scope") != "identify" || !strings.HasSuffix(to.Query().Get("redirect_uri"), "/auth/discord/callback") || to.Query().Has("prompt") {
		t.Fatalf("to Discord: %s", to)
	}
	res, err = b.Get(site + "/auth/discord/callback?code=" + code + "&state=" + to.Query().Get("state"))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func seedIn(b *http.Client, site string) string {
	u, _ := url.Parse(site)
	for _, c := range b.Jar.Cookies(u) {
		if c.Name == seedCookie {
			return c.Value
		}
	}
	return ""
}

// Discord sign-in: a new Discord user gets a new seed and an account named after them; signing in again (another browser) gives the same seed; a browser
// already on a seed links it, keeping its account's name; a display name the site can't take falls back to the username; changing seed takes the link
// along; unlinking forgets it; a callback this browser didn't start is refused.
func TestDiscordSignIn(t *testing.T) {
	discord := fakeDiscord(t, map[string]discordUser{
		"wolf":  {ID: "100", Username: "wolfpack", GlobalName: "Wolf Pack"},
		"old":   {ID: "200", Username: "oldwolf", GlobalName: "Old Wolf"},
		"emoji": {ID: "300", Username: "ghostbear", GlobalName: "🐻🐻"},
	})
	store, err := storage.OpenSQLite(t.TempDir() + "/discord.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	srv := httptest.NewServer(NewHandler(plainScenario001Root(t), store, WithMekBay(&fakeMekBay{hangar: startingHangar()}), withFakeDiscord(discord.URL)))
	t.Cleanup(srv.Close)
	ctx := t.Context()

	if page := body(t, srv, "/", nil); !strings.Contains(page, `id="discord-signin"`) {
		t.Error("the seed dialog offers Discord sign-in")
	}
	// A new Discord user: a new seed, an account named after them, back where they began.
	b := discordBrowser(t)
	res := signIn(t, b, srv.URL, "wolf", "")
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/classic/" {
		t.Fatalf("back: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	seed := seedIn(b, srv.URL)
	if len(seed) != 20 || !validSeed(seed) {
		t.Fatalf("the new seed: %q", seed)
	}
	if pt, ok, _ := store.Playthrough(ctx, playthroughID(seed)); !ok || pt.AccountName != "Wolf Pack" {
		t.Fatalf("the new account: %+v", pt)
	}
	if page := body(t, srv, "/", &http.Cookie{Name: seedCookie, Value: seed}); !strings.Contains(page, "Linked to Discord as <b>Wolf Pack</b>") || !strings.Contains(page, `id="discord-unlink"`) {
		t.Error("the dialog says the account is linked")
	}
	// Another browser: the same seed.
	other := discordBrowser(t)
	signIn(t, other, srv.URL, "wolf", "")
	if got := seedIn(other, srv.URL); got != seed {
		t.Errorf("signing in again: %q, want %q", got, seed)
	}
	// A browser already on a named seed account links that seed, keeping its name.
	oldSeed := "oldwolvesseed0001"
	if _, err := store.EnsurePlaythrough(ctx, playthroughID(oldSeed)); err != nil {
		t.Fatal(err)
	}
	_ = store.SetAccountName(ctx, playthroughID(oldSeed), "Old Wolves")
	b2 := discordBrowser(t)
	u, _ := url.Parse(srv.URL)
	b2.Jar.SetCookies(u, []*http.Cookie{{Name: seedCookie, Value: oldSeed, Path: "/"}})
	signIn(t, b2, srv.URL, "old", "")
	if l, ok, _ := store.DiscordLinkByID(ctx, "200"); !ok || l.Seed != oldSeed {
		t.Errorf("the existing seed linked: %+v", l)
	}
	if pt, _, _ := store.Playthrough(ctx, playthroughID(oldSeed)); pt.AccountName != "Old Wolves" {
		t.Errorf("the account's name kept: %q", pt.AccountName)
	}
	// A display name the site can't take: the username.
	b3 := discordBrowser(t)
	signIn(t, b3, srv.URL, "emoji", "")
	if pt, _, _ := store.Playthrough(ctx, playthroughID(seedIn(b3, srv.URL))); pt.AccountName != "ghostbear" {
		t.Errorf("named after the username: %q", pt.AccountName)
	}
	// Changing seed in the dialog takes the link along.
	newSeed := "wolfpackmoved0001"
	if res := post(t, srv, "/api/seed", url.Values{"seed": {newSeed}}, &http.Cookie{Name: seedCookie, Value: seed}, srv.URL); res.StatusCode != http.StatusOK {
		t.Fatalf("change seed: %d", res.StatusCode)
	}
	b4 := discordBrowser(t)
	signIn(t, b4, srv.URL, "wolf", "")
	if got := seedIn(b4, srv.URL); got != newSeed {
		t.Errorf("after changing seed: %q, want %q", got, newSeed)
	}
	// Unlinked: signing in again makes a new account.
	if res := post(t, srv, "/api/discord/unlink", nil, &http.Cookie{Name: seedCookie, Value: newSeed}, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("unlink: %d", res.StatusCode)
	}
	b5 := discordBrowser(t)
	signIn(t, b5, srv.URL, "wolf", "")
	if got := seedIn(b5, srv.URL); got == newSeed || got == "" {
		t.Errorf("after unlinking: %q", got)
	}
	// A callback this browser didn't start, or with another state, is refused; a return address off the site goes home.
	if res, _ := discordBrowser(t).Get(srv.URL + "/auth/discord/callback?code=wolf&state=abc"); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a stray callback: %d", res.StatusCode)
	}
	b6 := discordBrowser(t)
	res, _ = b6.Get(srv.URL + "/auth/discord?return=//evil.example/")
	to, _ := url.Parse(res.Header.Get("Location"))
	if res, _ := b6.Get(srv.URL + "/auth/discord/callback?code=wolf&state=" + to.Query().Get("state")); res.Header.Get("Location") != "/" {
		t.Errorf("a return address off the site: %s", res.Header.Get("Location"))
	}
}

// Without Discord's client ID and secret, there is no Discord sign-in.
func TestDiscordOff(t *testing.T) {
	srv, _ := newTestServer(t)
	if page := body(t, srv, "/", nil); strings.Contains(page, "discord") {
		t.Error("the page offers Discord sign-in")
	}
	if res := get(t, srv, "/auth/discord", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("/auth/discord: %d", res.StatusCode)
	}
}
