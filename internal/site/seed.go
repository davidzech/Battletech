package site

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/davidzech/Battletech/internal/mekbayproxy"
)

// A seed is the player's only credential: whoever knows it can read and change that playthrough.
// It is restricted to lowercase letters and digits so it's easy to type, say aloud and copy.
const (
	seedCookie = "seed"
	seedMin    = 8
	seedMax    = 32
	// newSeedMin is the shortest seed a new account may start with: 16 of 36 characters is over 80 bits, too many to guess by trying seeds against the
	// site. Seeds of accounts made before it (8 or more) keep working.
	newSeedMin = 16
)

var seedPattern = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

func validSeed(s string) bool { return seedPattern.MatchString(s) }

// newSeedProblem is why a seed can't start a new account (too short), or "".
func newSeedProblem(seed string) string {
	if len(seed) < newSeedMin {
		return "A new seed must be at least 16 letters and digits, so it can't be guessed. Press Random for one."
	}
	return ""
}

// playthroughID expands a seed into the opaque ID used as the database key, so the seed itself is
// never stored. The seed is the credential, so pick a long one (newSeedMin); the random generator (seed.js) makes two words and 12 random letters and
// digits (about 85 bits).
func playthroughID(seed string) string {
	sum := sha256.Sum256([]byte("battletech-playthrough-v1:" + seed))
	return hex.EncodeToString(sum[:])
}

// currentSeed returns the seed in the request's cookie, or "" if absent or malformed.
func currentSeed(r *http.Request) string {
	c, err := r.Cookie(seedCookie)
	if err != nil || !validSeed(c.Value) {
		return ""
	}
	return c.Value
}

// The browser keeps the seeds it has used, so the account menu can switch between them. They are in the HttpOnly seeds cookie, joined by dots (seeds
// have no dots): scripts never read it, the page only gets each account's name and an ID (playthroughID). It isn't signed: a seed is the credential
// already, and anyone who can edit the cookie has the seeds in it.
const (
	seedsCookie   = "seeds"
	maxSavedSeeds = 8
)

// savedSeeds are the seeds this browser has used, oldest first, always including the current one.
func savedSeeds(r *http.Request) []string {
	var out []string
	if c, err := r.Cookie(seedsCookie); err == nil {
		for _, s := range strings.Split(c.Value, ".") {
			if validSeed(s) && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	if cur := currentSeed(r); cur != "" && !slices.Contains(out, cur) {
		out = append(out, cur)
	}
	return out
}

// seedByID is the saved seed whose playthroughID is id, if the browser has it.
func seedByID(r *http.Request, id string) (string, bool) {
	for _, s := range savedSeeds(r) {
		if playthroughID(s) == id {
			return s, true
		}
	}
	return "", false
}

func setSeedCookie(w http.ResponseWriter, r *http.Request, seed string) {
	setSeeds(w, r, seed, nil, nil)
}

// setSeeds makes active the seed in use and saves it and the seeds in add, forgetting those in drop (never the active one). When the list is full the
// oldest other seeds go.
func setSeeds(w http.ResponseWriter, r *http.Request, active string, add, drop []string) {
	list := savedSeeds(r)
	for _, s := range append(add, active) {
		if !slices.Contains(list, s) {
			list = append(list, s)
		}
	}
	list = slices.DeleteFunc(list, func(s string) bool { return s != active && slices.Contains(drop, s) })
	for len(list) > maxSavedSeeds {
		i := 0
		if list[0] == active {
			i = 1
		}
		list = slices.Delete(list, i, i+1)
	}
	for _, c := range [][2]string{{seedCookie, active}, {seedsCookie, strings.Join(list, ".")}} { // the seed first
		http.SetCookie(w, &http.Cookie{
			Name:     c[0],
			Value:    c[1],
			Path:     "/",
			MaxAge:   365 * 24 * 60 * 60,
			HttpOnly: true, // the server renders the seed into the page; scripts never read the cookie
			SameSite: http.SameSiteLaxMode,
			Secure:   mekbayproxy.IsHTTPS(r), // the same check the MekBay proxy uses for wss://
		})
	}
}

// accountChoice is one saved account in the account menu: its ID (playthroughID, never the seed) and name.
type accountChoice struct {
	ID      string
	Name    string
	Active  bool
	Discord bool // linked to a Discord user
}

// accountChoices lists the browser's saved accounts for the page.
func (s *Server) accountChoices(r *http.Request) []accountChoice {
	cur := currentSeed(r)
	var out []accountChoice
	for _, seed := range savedSeeds(r) {
		id := playthroughID(seed)
		c := accountChoice{ID: id, Name: "Unnamed account", Active: seed == cur}
		if pt, _, err := s.store.Playthrough(r.Context(), id); err == nil && pt.Configured() {
			c.Name = pt.AccountName
		}
		if s.discord != nil {
			_, c.Discord, _ = s.store.DiscordLinkBySeed(r.Context(), seed)
		}
		out = append(out, c)
	}
	return out
}

// switchAccount is POST /api/seed/switch: the saved account with that ID becomes the one in use.
func (s *Server) switchAccount(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	seed, ok := seedByID(r, r.PostFormValue("id"))
	if !ok {
		http.Error(w, "This browser doesn't have that account any more.", http.StatusNotFound)
		return
	}
	setSeedCookie(w, r, seed)
	w.WriteHeader(http.StatusNoContent)
}

// forgetAccount is POST /api/seed/forget: this browser drops a saved account (not the one in use). The account itself stays, reached by its seed.
func (s *Server) forgetAccount(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	seed, ok := seedByID(r, r.PostFormValue("id"))
	cur := currentSeed(r)
	if !ok || cur == "" {
		http.Error(w, "This browser doesn't have that account any more.", http.StatusNotFound)
		return
	}
	if seed == cur {
		http.Error(w, "Switch to another account before forgetting this one.", http.StatusBadRequest)
		return
	}
	setSeeds(w, r, cur, nil, []string{seed})
	w.WriteHeader(http.StatusNoContent)
}

// sameOrigin rejects cross-site form posts: a request carrying an Origin header must come from this host.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}
