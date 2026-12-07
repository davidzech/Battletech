package site

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"regexp"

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

func setSeedCookie(w http.ResponseWriter, r *http.Request, seed string) {
	http.SetCookie(w, &http.Cookie{
		Name:     seedCookie,
		Value:    seed,
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60,
		HttpOnly: true, // the server renders the seed into the page; scripts never read the cookie
		SameSite: http.SameSiteLaxMode,
		Secure:   mekbayproxy.IsHTTPS(r), // the same check the MekBay proxy uses for wss://
	})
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
