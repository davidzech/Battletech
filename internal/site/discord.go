package site

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/mekbayproxy"
)

// Discord sign-in (OAuth2, scope identify): another way to the account a seed is. A Discord user is linked to one or more seeds (storage.LinkDiscord); signing in
// gives the browser that seed's cookie, as typing it in the seed dialog does.
//   - Already linked: the linked seeds, all saved in this browser's account menu (the one it is on, else the first).
//   - Not linked, with a seed in this browser: that seed is linked (Account details' Link Discord asks for this whatever the user is linked to).
//   - Not linked, no seed: a new random seed and an account named after the Discord user.
//
// The seed stays the account and the player can still see it, type it on another device, or change it (the link follows: setSeed). Configured by
// DISCORD_CLIENT_ID and DISCORD_CLIENT_SECRET (WithDiscord); without them the site offers no Discord sign-in.

const (
	discordStateCookie = "discord_state"
	discordAuthorize   = "https://discord.com/oauth2/authorize"
	discordAPI         = "https://discord.com/api"
)

// discordConfig is the Discord application the site signs in with, and where Discord is (tests use a fake).
type discordConfig struct {
	clientID, secret string
	authorizeURL     string // the page Discord asks the user on
	api              string // the API: /oauth2/token, /users/@me
	client           *http.Client
}

// WithDiscord turns Discord sign-in on, with the application's client ID and secret (from Discord's developer portal, whose OAuth2 redirects must list
// <site>/auth/discord/callback).
func WithDiscord(clientID, secret string) Option {
	return func(s *Server) {
		if clientID != "" && secret != "" {
			s.discord = &discordConfig{clientID: clientID, secret: secret, authorizeURL: discordAuthorize, api: discordAPI, client: &http.Client{Timeout: 15 * time.Second}}
		}
	}
}

// discordUser is who Discord says signed in.
type discordUser struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
}

// displayName is the name Discord shows for the user: their display name, else their username.
func (u discordUser) displayName() string {
	if strings.TrimSpace(u.GlobalName) != "" {
		return strings.TrimSpace(u.GlobalName)
	}
	return u.Username
}

// discordRedirect is the callback URL Discord sends the user back to, on this site's own host.
func discordRedirect(r *http.Request) string {
	scheme := "http"
	if mekbayproxy.IsHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/auth/discord/callback"
}

// localPath keeps a return address on this site: a path, never another host ("//x" or "/\x" would be one).
func localPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return "/"
	}
	return p
}

// discordStart is GET /auth/discord?return=<path>[&link=1]: off to Discord to sign in, with a fresh state (kept in a short-lived cookie with where to come
// back to) so the callback only answers a sign-in this browser began.
func (s *Server) discordStart(w http.ResponseWriter, r *http.Request) {
	if s.discord == nil {
		http.NotFound(w, r)
		return
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		http.Error(w, "could not start the sign-in", http.StatusInternalServerError)
		return
	}
	state := hex.EncodeToString(b)
	mode := "signin"
	if r.URL.Query().Get("link") == "1" {
		mode = "link"
	}
	http.SetCookie(w, &http.Cookie{Name: discordStateCookie, Value: state + "|" + mode + "|" + url.QueryEscape(localPath(r.URL.Query().Get("return"))), Path: "/auth/discord",
		MaxAge: 600, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: mekbayproxy.IsHTTPS(r)})
	q := url.Values{"client_id": {s.discord.clientID}, "response_type": {"code"}, "scope": {"identify"}, "state": {state}, "redirect_uri": {discordRedirect(r)},
		"prompt": {"none"}}
	http.Redirect(w, r, s.discord.authorizeURL+"?"+q.Encode(), http.StatusFound)
}

// discordCallback is GET /auth/discord/callback: Discord's answer. It checks the state, asks Discord who signed in, then gives the browser the seed of their
// account (see the top of this file) and goes back where the sign-in began.
func (s *Server) discordCallback(w http.ResponseWriter, r *http.Request) {
	if s.discord == nil {
		http.NotFound(w, r)
		return
	}
	c, err := r.Cookie(discordStateCookie)
	http.SetCookie(w, &http.Cookie{Name: discordStateCookie, Path: "/auth/discord", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: mekbayproxy.IsHTTPS(r)})
	parts := []string{}
	if err == nil {
		parts = strings.SplitN(c.Value, "|", 3)
	}
	if len(parts) != 3 || parts[0] == "" || r.URL.Query().Get("state") != parts[0] {
		http.Error(w, "This Discord sign-in has expired or wasn't started here. Try again.", http.StatusBadRequest)
		return
	}
	mode := parts[1]
	back, _ := url.QueryUnescape(parts[2])
	back = localPath(back)
	if r.URL.Query().Get("error") != "" { // the user said no
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	user, err := s.discordWho(r, r.URL.Query().Get("code"))
	if err != nil {
		log.Printf("discord sign-in: %v", err)
		http.Error(w, "Discord sign-in failed. Try again.", http.StatusBadGateway)
		return
	}
	ctx := r.Context()
	current := currentSeed(r)
	seed := ""
	links, err := s.store.DiscordLinksByID(ctx, user.ID)
	if err != nil {
		http.Error(w, "could not load the Discord link", http.StatusInternalServerError)
		return
	}
	var all []string // every account the Discord user has: this browser gets them all to switch between
	for _, l := range links {
		all = append(all, l.Seed)
	}
	switch {
	case mode == "link" && current != "", len(links) == 0 && current != "":
		seed = current // link the account this browser is on, besides any the user already has
	case len(links) > 0:
		seed = links[0].Seed // the one linked first, unless this browser is already on one of them
		if slices.Contains(all, current) {
			seed = current
		}
	default:
		if seed, err = newRandomSeed(); err != nil {
			http.Error(w, "could not make a seed", http.StatusInternalServerError)
			return
		}
	}
	if err := s.store.LinkDiscord(ctx, user.ID, user.displayName(), seed, time.Now()); err != nil {
		http.Error(w, "could not link Discord", http.StatusInternalServerError)
		return
	}
	// An account with no name yet (a new one, or a seed chosen but never named) takes the Discord user's.
	id := playthroughID(seed)
	if pt, _, err := s.store.Playthrough(ctx, id); err == nil && !pt.Configured() {
		for _, raw := range []string{user.displayName(), user.Username} {
			if name, err := parseAccountName(raw); err == nil {
				if _, err := s.store.EnsurePlaythrough(ctx, id); err == nil {
					_ = s.store.SetAccountName(ctx, id, name)
				}
				break
			}
		}
	}
	setSeeds(w, r, seed, all, nil)
	http.Redirect(w, r, back, http.StatusFound)
}

// discordWho trades the code Discord sent back for a token and asks who it belongs to.
func (s *Server) discordWho(r *http.Request, code string) (discordUser, error) {
	if code == "" {
		return discordUser{}, errors.New("no code")
	}
	form := url.Values{"client_id": {s.discord.clientID}, "client_secret": {s.discord.secret}, "grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {discordRedirect(r)}}
	res, err := s.discord.client.PostForm(s.discord.api+"/oauth2/token", form)
	if err != nil {
		return discordUser{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return discordUser{}, fmt.Errorf("token: %s %s", res.Status, b)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&tok); err != nil || tok.AccessToken == "" {
		return discordUser{}, fmt.Errorf("token: %v", err)
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, s.discord.api+"/users/@me", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	me, err := s.discord.client.Do(req)
	if err != nil {
		return discordUser{}, err
	}
	defer me.Body.Close()
	if me.StatusCode != http.StatusOK {
		return discordUser{}, fmt.Errorf("users/@me: %s", me.Status)
	}
	var u discordUser
	if err := json.NewDecoder(io.LimitReader(me.Body, 1<<16)).Decode(&u); err != nil || u.ID == "" {
		return discordUser{}, fmt.Errorf("users/@me: %v", err)
	}
	return u, nil
}

// discordUnlink is POST /api/discord/unlink: the visitor's seed no longer signs in with Discord.
func (s *Server) discordUnlink(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	if err := s.store.UnlinkDiscord(r.Context(), seed); err != nil {
		http.Error(w, "could not unlink Discord", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// newRandomSeed makes a seed for an account made by signing in with Discord: 20 random letters and digits (over 100 bits).
func newRandomSeed() (string, error) {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)] // 256 isn't a multiple of 36: a slight lean to the first 4, harmless at 20 characters
	}
	return string(b), nil
}
