package site

import (
	"crypto/sha256"
	"encoding/binary"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Seed guessing: a seed is an account's only credential, and any request carrying one (the /api/seed form, or a seed cookie set by hand on any page) says
// whether an account has it. seedLimiter bounds how many different seeds one client can try: each seed it hasn't used before costs a token, whether or not an
// account has it (so a right guess and a wrong one are throttled alike), and a seed it has used lately costs nothing (a player's own seed, on every page).
// Out of tokens, every request with a new seed is refused until they refill. Each server keeps its own counts (replicas don't share them), and a restart
// forgets them.
const (
	seedBurst    = 20               // new seeds a client may try at once
	seedRefill   = 30 * time.Second // then one more per this long (120 an hour)
	seedFamiliar = 32               // the seeds a client used lately, which cost nothing: more than a burst, so a guesser sharing a player's address can't push the player's own seed out between two of their page loads
	seedIdle     = time.Hour        // a client not seen this long is forgotten (its tokens are full again by then)
	seedClients  = 50000            // past this many clients the idle ones are swept
)

const seedLimitMessage = "Too many different seeds tried from here. Wait a few minutes and try again."

type seedClient struct {
	tokens   float64
	last     time.Time
	familiar []uint64 // the seeds' hashes (seedKey), most recent first
}

type seedLimiter struct {
	mu      sync.Mutex
	clients map[string]*seedClient
	now     func() time.Time
}

func newSeedLimiter() *seedLimiter {
	return &seedLimiter{clients: map[string]*seedClient{}, now: time.Now}
}

// allow says whether client (its IP) may use seed now, and counts it.
func (l *seedLimiter) allow(client, seed string) bool {
	id := seedKey(seed)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.clients) >= seedClients {
		for k, c := range l.clients {
			if now.Sub(c.last) > seedIdle {
				delete(l.clients, k)
			}
		}
	}
	c := l.clients[client]
	if c == nil {
		c = &seedClient{tokens: seedBurst, last: now}
		l.clients[client] = c
	}
	c.tokens = min(seedBurst, c.tokens+float64(now.Sub(c.last))/float64(seedRefill))
	c.last = now
	for i, f := range c.familiar {
		if f == id {
			copy(c.familiar[1:i+1], c.familiar[:i])
			c.familiar[0] = id
			return true
		}
	}
	if c.tokens < 1 {
		return false
	}
	c.tokens--
	c.familiar = append([]uint64{id}, c.familiar[:min(len(c.familiar), seedFamiliar-1)]...)
	return true
}

// seedKey is a short hash of a seed, for telling a client's seeds apart in memory (not stored, never a credential).
func seedKey(seed string) uint64 {
	sum := sha256.Sum256([]byte("battletech-seed-limit:" + seed))
	return binary.BigEndian.Uint64(sum[:8])
}

// clientIP is who a request comes from, for seedLimiter: the header the hosting proxy puts the visitor's address in (-client-ip-header, e.g.
// DO-Connecting-IP on DigitalOcean App Platform), else the connection's address. A header is only trusted when one is configured: without a proxy that sets
// it, anyone could send any value.
func (s *Server) clientIP(r *http.Request) string {
	if s.clientIPHeader != "" {
		if v := strings.TrimSpace(r.Header.Get(s.clientIPHeader)); v != "" {
			if i := strings.LastIndex(v, ","); i >= 0 { // a list (X-Forwarded-For): the last is the one the proxy added
				v = strings.TrimSpace(v[i+1:])
			}
			return v
		}
	}
	if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return ip
	}
	return r.RemoteAddr
}

// WithClientIPHeader makes the seed limiter take the visitor's address from header, which the proxy in front of the site sets (and overwrites).
func WithClientIPHeader(header string) Option {
	return func(s *Server) { s.clientIPHeader = strings.TrimSpace(header) }
}

// limitSeeds refuses (429) a request whose seed cookie is one more new seed than its client may try (seedLimiter). It reports whether the request may go on.
func (s *Server) limitSeeds(w http.ResponseWriter, r *http.Request, seed string) bool {
	if seed == "" || s.seeds == nil || s.seeds.allow(s.clientIP(r), seed) { // nil: no limit (a test server's, withoutSeedLimit)
		return true
	}
	w.Header().Set("Retry-After", "60")
	http.Error(w, seedLimitMessage, http.StatusTooManyRequests)
	return false
}
