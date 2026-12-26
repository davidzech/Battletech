package mekbayproxy

import (
	"bytes"
	"container/list"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

const (
	mekbayWebURL = "https://mekbay.com"
	// NextWebURL is MekBay's next release, the web app built from its `next` branch. It speaks to the same server (UpstreamWS) as mekbay.com.
	NextWebURL      = "https://next.mekbay.com"
	UpstreamWS      = "wss://mekbay.com/ws"
	mekbayOriginURL = mekbayWebURL

	// mekbayWSLiteral is the string in MekBay's compiled JavaScript that the proxy replaces.
	mekbayWSLiteral = UpstreamWS

	// proxyCacheEntries and proxyCacheBytes bound the file cache, so arbitrary request paths can neither grow it forever nor keep it: when
	// either is passed, the files used longest ago are dropped.
	proxyCacheEntries = 1000
	proxyCacheBytes   = 128 << 20
	// proxyFileLimit is the largest upstream file the proxy will take.
	proxyFileLimit = 64 << 20
)

// mekbayWorkerStub replaces MekBay's service workers: it unregisters itself and empties the caches, so nothing the proxy rewrote is ever
// pinned in a browser and the worker never controls the page.
const mekbayWorkerStub = `self.addEventListener('install', function () { self.skipWaiting(); });
self.addEventListener('activate', function (e) {
  e.waitUntil((async function () {
    try { var keys = await caches.keys(); await Promise.all(keys.map(function (k) { return caches.delete(k); })); } catch (err) {}
    await self.registration.unregister();
  })());
});
`

// linkStore is where the proxy looks links up (the Store; tests may use another).
type linkStore interface {
	MekBayLink(ctx context.Context, id string, now time.Time) (account string, ok bool, err error)
	MekBayLinkCampaign(ctx context.Context, id string) (campaign string, ok bool, err error)
	RecordAcesCritReport(ctx context.Context, linkID, operationID, unitID, kind string, now time.Time) (storage.AcesCritRecorded, error)
	SetCritRemoved(ctx context.Context, forceID, operationID, unitID, kind, removed string) error
}

// battleUnits takes a unit out of a battle force in MekBay (the site's mekbay.MekBay).
type battleUnits interface {
	RemoveBattleUnit(ctx context.Context, account, instance, unitID string) (json.RawMessage, error)
}

type Proxy struct {
	Web, WS, Origin string
	client          *http.Client
	// streamClient passes MekBay's online assets through as they arrive: no limit on the whole transfer (a 36 MB catalog to a slow tablet takes
	// a while), only on MekBay starting to answer.
	streamClient *http.Client
	links        linkStore
	Now          func() time.Time
	// Battles takes a unit a reported critical hit ends out of its battle force (nil: left to the players).
	Battles battleUnits
	// TurnOrder answers the turn order panel (turnorder.js) for a link's battle: a value sent as JSON, or ErrNoBattle (nil: no panel).
	TurnOrder func(ctx context.Context, linkID, operationID string) (any, error)

	mu         sync.Mutex
	cache      map[string]*list.Element // path → its element in lru
	lru        *list.List               // of *proxiedFile, most recently used first
	cacheBytes int                      // sum of size() over the cache
	maxEntries int
	maxBytes   int

	rewrites atomic.Int64 // JavaScript files served with the WebSocket string replaced
}

type proxiedFile struct {
	path        string
	status      int
	contentType string
	body        []byte
	fetched     time.Time
}

func New(links linkStore) *Proxy {
	return &Proxy{
		Web: mekbayWebURL, WS: UpstreamWS, Origin: mekbayOriginURL,
		client: &http.Client{Timeout: 30 * time.Second},
		streamClient: &http.Client{Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 30 * time.Second, IdleConnTimeout: 90 * time.Second, ForceAttemptHTTP2: true,
		}},
		links: links,
		Now:   time.Now,
		cache: map[string]*list.Element{},
		lru:   list.New(),

		maxEntries: proxyCacheEntries,
		maxBytes:   proxyCacheBytes,
	}
}

// What a request's host name says about the proxy.
type mekbayHostKind int

const (
	notMekBayHost mekbayHostKind = iota
	// sandboxHost is the bare mekbay.<site host>, which has no link in it.
	sandboxHost
	// linkHost is mekbay-<something>.<site host>; the something may not be a well-formed id.
	linkHost
)

// parseMekBayHost reads a Host header (with or without a port). For a link host it also returns the link id, or "" when what follows
// "mekbay-" is not shaped like one.
func parseMekBayHost(host string) (id string, kind mekbayHostKind) {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	first, _, _ := strings.Cut(strings.ToLower(host), ".")
	switch {
	case first == "mekbay":
		return "", sandboxHost
	case strings.HasPrefix(first, storage.LinkPrefix):
		if id := strings.TrimPrefix(first, storage.LinkPrefix); storage.ValidLinkID(id) {
			return id, linkHost
		}
		return "", linkHost
	}
	return "", notMekBayHost
}

// IsHost reports whether a request's host is one the proxy answers.
func IsHost(host string) bool {
	_, kind := parseMekBayHost(host)
	return kind != notMekBayHost
}

// SiteHost is the site's own host for a request that came to a proxy host (the host without its mekbay label), or the host itself.
func SiteHost(host string) string {
	if !IsHost(host) {
		return host
	}
	_, rest, _ := strings.Cut(host, ".")
	return rest
}

// IsHTTPS reports whether the request reached the site over HTTPS, directly or behind a proxy that
// sets X-Forwarded-Proto (compared case-insensitively). The seed cookie's Secure flag uses it too.
func IsHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// SandboxAllowed says whether a browser reached through the bare mekbay.<host> may act as the shared sandbox account: only when the proxy is
// reached as *.localhost by a client on the same machine. The Host header alone proves nothing, since a remote client picks its own, so the
// connection must also come from a loopback address and carry no forwarding header (behind the host's proxy it never does).
func SandboxAllowed(r *http.Request) bool {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if !strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return false
	}
	if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-Host") != "" {
		return false
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	addr := net.ParseIP(ip)
	return addr != nil && addr.IsLoopback()
}

// Account says which MekBay account a request acts as: the account of the link in its host name, or, on a developer's machine reached through
// the bare mekbay.localhost, the shared sandbox. status is 0 when there is one, else the HTTP status to refuse with.
func (p *Proxy) Account(r *http.Request) (account string, status int, msg string) {
	id, kind := parseMekBayHost(r.Host)
	switch {
	case kind == linkHost:
		if id == "" {
			return "", http.StatusForbidden, storage.ErrBadLink.Error()
		}
		acct, ok, err := p.links.MekBayLink(r.Context(), id, p.Now())
		if err != nil {
			log.Printf("mekbay proxy: link lookup: %v", err)
			return "", http.StatusInternalServerError, "Could not look the link up."
		}
		if !ok {
			return "", http.StatusForbidden, storage.ErrBadLink.Error()
		}
		return acct, 0, ""
	case kind == sandboxHost && SandboxAllowed(r):
		return storage.SandboxAccount, 0, ""
	}
	return "", http.StatusForbidden, "Open your MekBay link from the site first."
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Referrer-Policy", "no-referrer") // following a link out of MekBay must never reveal this host name
	h.Set("X-Robots-Tag", "noindex")
	h.Set("X-Content-Type-Options", "nosniff")
	switch r.URL.Path {
	case "/ws":
		p.relay(w, r)
		return
	case critPath:
		p.critReport(w, r)
		return
	case turnOrderPath:
		p.turnOrder(w, r)
		return
	case "/ngsw-worker.js", "/safety-worker.js":
		h.Set("Content-Type", "application/javascript")
		h.Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, mekbayWorkerStub)
		return
	case "/ngsw.json":
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// The pages (anything that isn't a file) are only for a valid link; the files themselves are public MekBay files.
	linkPage, acesPage, hotSpotsPage := false, false, false
	if id, kind := parseMekBayHost(r.Host); kind == linkHost && !strings.Contains(path.Base(r.URL.Path), ".") {
		if _, status, msg := p.Account(r); status != 0 {
			h.Set("Cache-Control", "no-store")
			http.Error(w, msg, status)
			return
		}
		linkPage = true
		if campaign, ok, err := p.links.MekBayLinkCampaign(r.Context(), id); err == nil && ok && strings.HasPrefix(campaign, storage.AcesCampaignPrefix) {
			acesPage = true
		} else if ok && isHotSpotsKey(campaign) {
			hotSpotsPage = true
		}
	}
	if strings.HasPrefix(r.URL.Path, onlineAssetsPrefix) {
		p.stream(w, r)
		return
	}
	f, err := p.file(r.Context(), r.URL.Path)
	if err != nil {
		log.Printf("mekbay proxy: %s: %v", r.URL.Path, err)
		http.Error(w, "MekBay is not reachable right now.", http.StatusBadGateway)
		return
	}
	body := f.body
	if isJavaScript(f.contentType) && bytes.Contains(body, []byte(mekbayWSLiteral)) {
		body = bytes.ReplaceAll(body, []byte(mekbayWSLiteral), []byte(relayURL(r)))
		p.rewrites.Add(1)
	}
	if strings.HasPrefix(f.contentType, "text/html") {
		switch {
		case acesPage:
			body = inHead(withOptions(body, acesOptions, "battletech.acesCritTable"), critBridgeScript)
		case hotSpotsPage:
			body = withOptions(body, hotSpotsOptions, "battletech.hotSpotsOptions")
		}
		if linkPage && p.TurnOrder != nil {
			body = inHead(body, turnOrderScript)
		}
	}
	h.Set("Content-Type", f.contentType)
	if strings.HasPrefix(f.contentType, "text/html") {
		h.Set("Cache-Control", "no-store")
	} else {
		h.Set("Cache-Control", "public, max-age=3600")
	}
	if f.status != http.StatusOK {
		w.WriteHeader(f.status)
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
		return
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// onlineAssetsPrefix is where MekBay keeps its catalogs and sprites (assets-manifest.json, units.zip ~36 MB, the availability tables ~9 MB),
// which its app fetches from its own origin, so through the proxy. They are streamed rather than cached: read whole before answering, the
// largest took longer than the host's 30-second limit (a 504) on a device that had no copy of its own yet.
const onlineAssetsPrefix = "/online-assets/"

// The request and response headers stream passes on: compression, revalidation and ranges, so MekBay's answer reaches the browser as it was.
var (
	streamRequestHeaders  = []string{"Accept", "Accept-Encoding", "If-None-Match", "If-Modified-Since", "Range", "If-Range"}
	streamResponseHeaders = []string{"Content-Type", "Content-Length", "Content-Encoding", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified", "Cache-Control", "Vary"}
)

// stream passes one of MekBay's online assets through as it arrives. Nothing in them is rewritten and they are public files, so no link is
// checked. With Accept-Encoding set here, the transport hands the body on still compressed, as Content-Encoding says.
func (p *Proxy) stream(w http.ResponseWriter, r *http.Request) {
	base, err := url.Parse(p.Web)
	if err != nil {
		http.Error(w, "MekBay is not reachable right now.", http.StatusBadGateway)
		return
	}
	u := base.ResolveReference(&url.URL{Path: r.URL.Path, RawQuery: r.URL.RawQuery})
	req, err := http.NewRequestWithContext(r.Context(), r.Method, u.String(), nil)
	if err != nil {
		http.Error(w, "MekBay is not reachable right now.", http.StatusBadGateway)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; BattletechMekBayProxy)")
	for _, k := range streamRequestHeaders {
		if v := r.Header.Get(k); v != "" {
			req.Header.Set(k, v)
		}
	}
	if req.Header.Get("Accept-Encoding") == "" {
		req.Header.Set("Accept-Encoding", "identity") // else the transport asks for gzip and unpacks it, losing Content-Length
	}
	resp, err := p.streamClient.Do(req)
	if err != nil {
		log.Printf("mekbay proxy: %s: %v", r.URL.Path, err)
		http.Error(w, "MekBay is not reachable right now.", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	h := w.Header()
	for _, k := range streamResponseHeaders {
		if v := resp.Header.Get(k); v != "" {
			h.Set(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	// Each piece is flushed as it comes, so the browser (and the host in front) sees the answer start at once rather than when a buffer fills.
	rc := http.NewResponseController(w)
	buf := make([]byte, 32<<10)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return // the browser went away
			}
			_ = rc.Flush()
		}
		if err == io.EOF {
			return
		}
		if err != nil {
			if r.Context().Err() == nil {
				log.Printf("mekbay proxy: %s: %v", r.URL.Path, err)
			}
			return
		}
	}
}

// relayURL is the WebSocket address the page should use: this host's /ws.
func relayURL(r *http.Request) string {
	scheme := "ws"
	if IsHTTPS(r) {
		scheme = "wss"
	}
	return scheme + "://" + r.Host + "/ws"
}

func isJavaScript(contentType string) bool {
	return strings.Contains(contentType, "javascript")
}

// file returns an upstream file, from the cache when it is fresh and from the last copy when MekBay can't be reached or answers with a
// server error.
func (p *Proxy) file(ctx context.Context, path string) (*proxiedFile, error) {
	f := p.cached(path)
	if f != nil && p.Now().Sub(f.fetched) < fileTTL(f) {
		return f, nil
	}
	nf, err := p.download(ctx, path)
	if err != nil {
		if f != nil {
			return f, nil // stale beats nothing
		}
		return nil, err
	}
	if nf.status >= 500 {
		if f != nil {
			return f, nil // and beats MekBay's error page
		}
		return nf, nil
	}
	p.remember(nf)
	return nf, nil
}

// cached is the cache's copy of a path, fresh or not, or nil. Asking counts as a use.
func (p *Proxy) cached(path string) *proxiedFile {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.cache[path]
	if e == nil {
		return nil
	}
	p.lru.MoveToFront(e)
	return e.Value.(*proxiedFile)
}

// remember puts a file in the cache in place of any earlier copy, then drops the files used longest ago until the cache is within its
// limits again. A file too big for the cache on its own is not kept.
func (p *Proxy) remember(f *proxiedFile) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.cache[f.path]; e != nil {
		p.forget(e)
	}
	if f.size() > p.maxBytes {
		return
	}
	p.cache[f.path] = p.lru.PushFront(f)
	p.cacheBytes += f.size()
	for len(p.cache) > p.maxEntries || p.cacheBytes > p.maxBytes {
		p.forget(p.lru.Back())
	}
}

// forget drops one file from the cache; the caller holds mu.
func (p *Proxy) forget(e *list.Element) {
	f := p.lru.Remove(e).(*proxiedFile)
	delete(p.cache, f.path)
	p.cacheBytes -= f.size()
}

// size is what a file counts for against the cache's byte limit. The path counts too: it is the requester's to choose.
func (f *proxiedFile) size() int {
	return len(f.path) + len(f.contentType) + len(f.body)
}

// fileTTL: the page itself changes with each MekBay release, its hashed files never do. An answer that isn't the file (a 404, a redirect)
// is asked for again as soon as the page is, so a path MekBay doesn't have is not held for long.
func fileTTL(f *proxiedFile) time.Duration {
	if f.status != http.StatusOK || strings.HasPrefix(f.contentType, "text/html") {
		return time.Minute
	}
	return time.Hour
}

func (p *Proxy) download(ctx context.Context, path string) (*proxiedFile, error) {
	base, err := url.Parse(p.Web)
	if err != nil {
		return nil, err
	}
	u := base.ResolveReference(&url.URL{Path: path})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; BattletechMekBayProxy)")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, proxyFileLimit+1))
	if err != nil {
		return nil, err
	}
	if len(body) > proxyFileLimit {
		return nil, errors.New("file too large")
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	return &proxiedFile{path: path, status: resp.StatusCode, contentType: ct, body: body, fetched: p.Now()}, nil
}

// relay passes one browser's WebSocket to mekbay.com, speaking as the account of the link the browser was reached through.
func (p *Proxy) relay(w http.ResponseWriter, r *http.Request) {
	account, status, msg := p.Account(r)
	if status != 0 {
		http.Error(w, msg, status) // as the pages answer: 403 for a link that isn't good, 500 when it couldn't be looked up
		return
	}
	// The default origin check (the page's origin must be this host) stops another page from using a link's host through a visitor's browser.
	browser, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept has already answered
	}
	defer browser.CloseNow()
	browser.SetReadLimit(16 << 20)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	up, _, err := websocket.Dial(ctx, p.WS, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {p.Origin}}})
	if err != nil {
		log.Printf("mekbay proxy: could not reach MekBay: %v", err)
		_ = browser.Close(websocket.StatusTryAgainLater, "MekBay is not reachable")
		return
	}
	defer up.CloseNow()
	up.SetReadLimit(16 << 20)

	done := make(chan error, 2)
	go func() { done <- pump(ctx, up, browser, nil) }()
	go func() { done <- pump(ctx, browser, up, func(b []byte) []byte { return swapUUID(b, account) }) }()
	code, reason := closeOf(<-done)
	// The side that ended is closed already; the other is told why, with the close handshake, before the context is cancelled: cancelling it first
	// would drop that side's connection (its pump is still reading with the context) and the browser would see an abnormal close in place of MekBay's.
	_ = browser.Close(code, reason)
	_ = up.Close(code, reason)
}

// closeOf is the close code and reason to pass on to the other side when a pump ends with err: the ones the closing side gave, or "going away"
// when its connection just broke.
func closeOf(err error) (websocket.StatusCode, string) {
	var ce websocket.CloseError
	if errors.As(err, &ce) {
		return ce.Code, ce.Reason
	}
	return websocket.StatusGoingAway, ""
}

// pump copies messages from one WebSocket to the other until either side ends, passing text messages through edit when it is set.
func pump(ctx context.Context, from, to *websocket.Conn, edit func([]byte) []byte) error {
	for {
		typ, b, err := from.Read(ctx)
		if err != nil {
			return err
		}
		if edit != nil && typ == websocket.MessageText {
			b = edit(b)
		}
		if err := to.Write(ctx, typ, b); err != nil {
			return err
		}
	}
}

// swapUUID replaces the top-level "uuid" of a MekBay message with the account. Everything else in the message is passed through exactly
// (nested values are never parsed), and a message without a uuid is returned untouched.
func swapUUID(b []byte, account string) []byte {
	if !bytes.Contains(b, []byte(`"uuid"`)) {
		return b
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return b
	}
	if _, ok := m["uuid"]; !ok {
		return b
	}
	m["uuid"] = json.RawMessage(strconv.Quote(account))
	out, err := json.Marshal(m)
	if err != nil {
		return b
	}
	return out
}

// CheckMekBay runs the proxy's Check against the live MekBay web app at web (mekbay.com when empty; see Check). main runs it once at startup, so a MekBay
// release that breaks the proxy shows in the server's log.
func CheckMekBay(ctx context.Context, web string) error {
	p := New(nil)
	if web != "" {
		p.Web, p.Origin = web, web
	}
	return p.Check(ctx)
}

var scriptAsset = regexp.MustCompile(`^/[A-Za-z0-9._-]+\.js$`)

// Check says whether the proxy can still do its job against the live MekBay: its asset list is readable and at least one of its
// JavaScript files holds the WebSocket string the proxy replaces. A MekBay release that changes how that address is written makes this fail,
// which is the moment to look at the proxy instead of finding out from a player.
func (p *Proxy) Check(ctx context.Context) error {
	m, err := p.download(ctx, "/ngsw.json")
	if err != nil || m.status != http.StatusOK {
		return fmt.Errorf("could not read MekBay's asset list: %v (status %d)", err, statusOf(m))
	}
	var manifest struct {
		AssetGroups []struct {
			URLs []string `json:"urls"`
		} `json:"assetGroups"`
	}
	if err := json.Unmarshal(m.body, &manifest); err != nil {
		return fmt.Errorf("MekBay's asset list changed shape: %w", err)
	}
	var files, hits int
	for _, g := range manifest.AssetGroups {
		for _, u := range g.URLs {
			if !scriptAsset.MatchString(u) {
				continue
			}
			files++
			f, err := p.download(ctx, u)
			if err != nil {
				return fmt.Errorf("could not read %s: %w", u, err)
			}
			if bytes.Contains(f.body, []byte(mekbayWSLiteral)) {
				hits++
			}
		}
	}
	if files == 0 {
		return errors.New("MekBay's asset list has no JavaScript files")
	}
	if hits == 0 {
		return fmt.Errorf("none of MekBay's %d JavaScript files contains %q any more", files, mekbayWSLiteral)
	}
	return nil
}

func statusOf(f *proxiedFile) int {
	if f == nil {
		return 0
	}
	return f.status
}

// An Aces link's MekBay plays BattleTech: Aces, whose vehicles take the Scouring Sands critical hit table: MekBay's Options, Alpha Strike, "Vehicles critical
// hit table". A Hot Spots link's plays Total Warfare with MekBay's phases, initiative die, attack resolution and the automations set to Ask (hotSpotsOptions).
// MekBay keeps its options in the browser only (IndexedDB database "mekbay", store "store", key "options"; db.service.ts, options.service.ts), so
// the account can't carry them; but each link is a host of its own, with storage of its own. withOptions rewrites such a link's page so the app starts only
// once those options are set: its one module script (main-<hash>.js) is held back, and a script set in its place merges the options (a JSON object; an
// object value merges into the stored one) into the stored options (making the store on a first visit, which MekBay's own upgrade keeps, the other options
// taking their defaults), then starts the app. It does so once per link and browser (a localStorage mark), so a player's own choice in Options stands. A page without the expected
// script is served as it is.
var mekbayMainScript = regexp.MustCompile(`<script src="(main-[A-Za-z0-9_-]+\.js)" type="module"></script>`)

const (
	acesOptions     = `{"ASVehiclesCriticalHitTable":"scouringSands"}`
	hotSpotsOptions = `{"trackPhaseAndTurn":true,"realPhases":true,"initiativeOrder":"rules","initiativeDie":true,"attackResolution":true,` +
		`"cbtAutomationOptions":{"pilotSkillCheck":"ask","heatAndDissipationResolution":"ask","heatEffectsCheck":"ask","pilotHitsAndConsciousnessCheck":"ask",` +
		`"internalExplosionsCheck":"ask","criticalHitChanceCheck":"ask","breachAndFloodCheck":"ask","fallingCheck":"ask"}}`
)

// isHotSpotsKey reports whether a link's campaign is a Hot Spots command's run key (the campaign's slug, or slug~n).
func isHotSpotsKey(campaign string) bool {
	slug, _, _ := strings.Cut(campaign, "~")
	return slug == "hotspots"
}

func withOptions(page []byte, options, mark string) []byte {
	m := mekbayMainScript.FindSubmatchIndex(page)
	if m == nil {
		return page
	}
	main := string(page[m[2]:m[3]])
	script := strings.NewReplacer("MAIN_SCRIPT", main, "OPTIONS_JSON", options, "MARK_NAME", mark).Replace(optionsScript)
	out := append([]byte{}, page[:m[0]]...)
	out = append(out, script...)
	return append(out, page[m[1]:]...)
}

const optionsScript = `<script>
(function () {
  var MAIN = 'MAIN_SCRIPT', MARK = 'MARK_NAME', SET = OPTIONS_JSON;
  var started = false;
  function start() {
    if (started) return;
    started = true;
    var s = document.createElement('script');
    s.type = 'module'; s.src = MAIN;
    document.head.appendChild(s);
  }
  try { if (localStorage.getItem(MARK)) { start(); return; } } catch (e) { start(); return; }
  function done() { try { localStorage.setItem(MARK, '1'); } catch (e) {} start(); }
  var req;
  try { req = indexedDB.open('mekbay'); } catch (e) { start(); return; }
  req.onupgradeneeded = function () { if (!req.result.objectStoreNames.contains('store')) req.result.createObjectStore('store'); };
  req.onerror = start;
  req.onblocked = start;
  req.onsuccess = function () {
    var db = req.result;
    if (!db.objectStoreNames.contains('store')) { db.close(); start(); return; }
    var tx = db.transaction('store', 'readwrite'), store = tx.objectStore('store');
    var get = store.get('options');
    get.onsuccess = function () {
      var options = get.result && typeof get.result === 'object' ? get.result : {};
      for (var k in SET) {
        if (SET[k] && typeof SET[k] === 'object') options[k] = Object.assign({}, options[k], SET[k]);
        else options[k] = SET[k];
      }
      store.put(options, 'options');
    };
    tx.oncomplete = function () { db.close(); done(); };
    tx.onerror = tx.onabort = function () { db.close(); start(); };
  };
  setTimeout(start, 3000); // never leave the page without its app
})();
</script>`

// critPath is where an Aces link's injected script (critBridgeScript) reports a critical hit MekBay's Alpha Strike crit-roll dialog rolled but can't mark.
const critPath = "/__bt/crit"

// critReport is POST /__bt/crit on a link's host: {operation, unit, kind} (aces.CritKinds), recorded for the link's force's sortie in progress
// (storage.RecordAcesCritReport). The link id in the host is the credential, as it is for acting as the account; the request must come from the link's own
// page (its Origin this host), so another site can't report for the players. 204 when recorded; otherwise a message the dialog shows.
func (p *Proxy) critReport(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, kind := parseMekBayHost(r.Host)
	if kind != linkHost {
		http.NotFound(w, r)
		return
	}
	if o, err := url.Parse(r.Header.Get("Origin")); err != nil || o.Host != r.Host {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	var req struct {
		Operation string `json:"operation"`
		Unit      string `json:"unit"`
		Kind      string `json:"kind"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || !slices.Contains(aces.CritKinds, req.Kind) || req.Unit == "" {
		http.Error(w, "Report a critical hit of one of the sortie's units.", http.StatusBadRequest)
		return
	}
	rec, err := p.links.RecordAcesCritReport(r.Context(), id, req.Operation, req.Unit, req.Kind, p.Now())
	switch {
	case err == nil:
		if rec.Remove && p.Battles != nil {
			if note := p.removeUnit(r.Context(), rec, req.Operation, req.Unit, req.Kind); note != "" {
				h.Set("Content-Type", "text/plain; charset=utf-8")
				_, _ = io.WriteString(w, note) // 200: recorded, with something for the players to do
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, storage.ErrBadLink):
		http.Error(w, storage.ErrBadLink.Error(), http.StatusForbidden)
	case errors.Is(err, storage.ErrCritNoSortie):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, storage.ErrCritUnit):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		log.Printf("mekbay proxy: record a critical hit: %v", err)
		http.Error(w, "The critical hit could not be recorded. Try again.", http.StatusInternalServerError)
	}
}

// removeUnit takes a unit a reported critical hit ends out of the player's battle force, as MekBay's dialog says to (remove it from play), keeping a copy with
// the report so withdrawing it puts the unit back. MekBay pushes the saved force to the page, so its card goes at once. It answers what the players must do
// instead if it couldn't ("" when done, or when the unit was already gone).
func (p *Proxy) removeUnit(ctx context.Context, rec storage.AcesCritRecorded, operation, unit, kind string) string {
	removed, err := p.Battles.RemoveBattleUnit(ctx, rec.Account, rec.Instance, unit)
	switch {
	case errors.Is(err, mekbay.ErrUnitNotInForce):
		return ""
	case err != nil:
		log.Printf("mekbay proxy: take a unit out of its battle force: %v", err)
		return "Recorded for the sortie, but its card couldn't be taken out of the force: remove it by hand."
	}
	if err := p.links.SetCritRemoved(ctx, rec.ForceID, operation, unit, kind, string(removed)); err != nil {
		log.Printf("mekbay proxy: keep the unit taken out: %v", err)
	}
	return ""
}

// inHead adds a script to a page, at the end of its head (or of the page, when it has none).
func inHead(page []byte, script string) []byte {
	if i := bytes.Index(page, []byte("</head>")); i >= 0 {
		return append(append(append([]byte{}, page[:i]...), script...), page[i:]...)
	}
	return append(append([]byte{}, page...), script...)
}

// critBridgeScript gives MekBay's Alpha Strike crit-roll dialog an APPLY button for the critical hits it rolls but can't mark (no pip on the card): a 'Mech's
// Unit Destroyed, a vehicle's Crew Killed or Crew Stunned, an Ammo hit without CASE, a VTOL's Fuel Hit. MekBay's own dialog offers only DISMISS for them.
// APPLY reports the hit to the site (POST /__bt/crit on this host, critReport), which fills it in when the sortie is completed; then it dismisses the dialog.
//   - The unit: the card the dialog was opened from (its cell's data-unit-id, MekBay's unit id: the sortie's roster id), noted by a click listener when
//     the dialog appears.
//   - The battle: the operation the link opened (?operation=, read when the page loads, before MekBay's router can drop it, and kept for the tab), so a
//     report from a battle that has ended is refused.
//   - MekBay's markup (critical-hit-roll-dialog.component.ts: the "CRITICAL HIT ROLL" title, .result-type, .mitigation-message, [dialog-actions]): if it
//     changes, the button just doesn't appear, and the dialog is MekBay's own.
//
//go:embed critbridge.js
var critBridgeJS string

// critBridgeScript is critbridge.js as the page's inline script.
var critBridgeScript = "<script>\n" + critBridgeJS + "</script>"

// turnOrderPath is where a link's injected turn order panel (turnOrderScript) asks for the battle's sides and units.
const turnOrderPath = "/__bt/turn-order"

// ErrNoBattle is Proxy.TurnOrder's answer for an operation that isn't a battle in progress of the link's campaign.
var ErrNoBattle = errors.New("This battle is no longer in progress (it was aborted or completed).")

// turnOrder is GET /__bt/turn-order?operation= on a link's host. The link id in the host is the credential, as for its pages.
func (p *Proxy) turnOrder(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, kind := parseMekBayHost(r.Host)
	if kind != linkHost || p.TurnOrder == nil {
		http.NotFound(w, r)
		return
	}
	if _, status, msg := p.Account(r); status != 0 {
		http.Error(w, msg, status)
		return
	}
	got, err := p.TurnOrder(r.Context(), id, r.URL.Query().Get("operation"))
	switch {
	case errors.Is(err, ErrNoBattle):
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	case err != nil:
		log.Printf("mekbay proxy: turn order: %v", err)
		http.Error(w, "The battle could not be read from MekBay.", http.StatusBadGateway)
		return
	}
	h.Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(got)
}

// turnOrderScript adds a Turn order tab to a link's MekBay: the sides of the battle the link opened (?operation=), who won Initiative, and how many units each
// side then moves at a time. It draws in a shadow root of its own and touches none of MekBay's markup.
//
//go:embed turnorder.js
var turnOrderJS string

var turnOrderScript = "<script>\n" + turnOrderJS + "</script>"
