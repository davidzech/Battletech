package site

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// The seed limiter: a client tries up to seedBurst new seeds at once, then one more per seedRefill; a seed it used lately costs nothing; clients are
// counted apart.
func TestSeedLimiter(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := newSeedLimiter()
	l.now = func() time.Time { return now }
	for i := 0; i < seedBurst; i++ {
		if !l.allow("1.2.3.4", fmt.Sprintf("guess%011d", i)) {
			t.Fatalf("new seed %d refused", i)
		}
	}
	if l.allow("1.2.3.4", "oneguesstoomany1") {
		t.Fatal("a new seed past the burst was allowed")
	}
	// The latest seeds it used still work; another client is counted apart.
	if !l.allow("1.2.3.4", fmt.Sprintf("guess%011d", seedBurst-1)) {
		t.Error("a seed the client used lately was refused")
	}
	if !l.allow("5.6.7.8", "oneguesstoomany1") {
		t.Error("another client was refused")
	}
	// One more after seedRefill.
	now = now.Add(seedRefill)
	if !l.allow("1.2.3.4", "oneguesstoomany1") || l.allow("1.2.3.4", "oneguesstoomany2") {
		t.Error("one new seed per refill")
	}
	// An idle client is swept once there are many.
	now = now.Add(2 * seedIdle)
	for i := 0; i < seedClients; i++ {
		l.clients[fmt.Sprintf("c%d", i)] = &seedClient{last: now}
	}
	l.allow("9.9.9.9", "anotherseed00001")
	if _, ok := l.clients["1.2.3.4"]; ok {
		t.Error("an idle client was kept")
	}
}

// The client's address: the connection's, unless a header is configured (the hosting proxy's), whose last entry is taken from a list.
func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 7.7.7.7")
	if got := (&Server{}).clientIP(r); got != "10.0.0.1" {
		t.Errorf("no header configured: %q", got)
	}
	if got := (&Server{clientIPHeader: "X-Forwarded-For"}).clientIP(r); got != "7.7.7.7" {
		t.Errorf("the proxy's entry: %q", got)
	}
	if got := (&Server{clientIPHeader: "DO-Connecting-IP"}).clientIP(r); got != "10.0.0.1" {
		t.Errorf("the header missing: %q", got)
	}
}

// Over HTTP: past the burst, a new seed is refused with 429, whether chosen in the dialog or sent as a cookie set by hand, and whether or not an account has
// it; the client's own seed still works.
func TestSeedGuessesLimited(t *testing.T) {
	srv, _ := newTestServer(t)
	own := post(t, srv, "/api/seed", url.Values{"seed": {"ownseed000000001"}}, nil, "").Cookies()[0]
	if res := post(t, srv, "/api/account", url.Values{"account": {"Wolf Pack"}}, own, srv.URL); res.StatusCode != http.StatusNoContent {
		t.Fatalf("account: %d", res.StatusCode)
	}
	for i := 1; i < seedBurst; i++ {
		res := get(t, srv, "/", &http.Cookie{Name: "seed", Value: fmt.Sprintf("guess%011d", i)})
		if res.StatusCode != http.StatusOK {
			t.Fatalf("guess %d: %d", i, res.StatusCode)
		}
	}
	if res := get(t, srv, "/", &http.Cookie{Name: "seed", Value: "guess99999999999"}); res.StatusCode != http.StatusTooManyRequests {
		t.Errorf("a cookie guess past the burst: %d", res.StatusCode)
	}
	if res := post(t, srv, "/api/seed", url.Values{"seed": {"guess99999999999"}}, nil, ""); res.StatusCode != http.StatusTooManyRequests {
		t.Errorf("a dialog guess past the burst: %d", res.StatusCode)
	}
	if res := post(t, srv, "/api/seed", url.Values{"seed": {"ownseed000000001"}}, nil, ""); res.StatusCode != http.StatusOK {
		t.Errorf("the client's own seed, chosen again: %d", res.StatusCode)
	}
	if res := get(t, srv, "/", own); res.StatusCode != http.StatusOK {
		t.Errorf("the client's own seed: %d", res.StatusCode)
	}
}
