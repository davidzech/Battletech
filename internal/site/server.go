package site

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/format"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/mekbayproxy"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

//go:embed templates/*.html static/*
var assets embed.FS

// staticETags maps each embedded static file to a hash of its contents. Embedded files have no
// modification time, so without an ETag browsers can't revalidate them and re-download every
// file (fonts included) on each refresh.
var staticETags = func() map[string]string {
	tags := map[string]string{}
	files, _ := assets.ReadDir("static")
	for _, f := range files {
		b, err := assets.ReadFile("static/" + f.Name())
		if err != nil {
			continue
		}
		sum := sha256.Sum256(b)
		tags[f.Name()] = `"` + hex.EncodeToString(sum[:8]) + `"`
	}
	return tags
}()

// Crumb is one breadcrumb link. A crumb with a Menu opens a dropdown of sibling pages
// (the campaign's scenarios) instead of linking straight to URL; Current marks the open page.
type Crumb struct {
	Label, URL string
	Current    bool
	Menu       []Crumb
}

// Page is the data every template receives.
type Page struct {
	Title           string
	Crumbs          []Crumb
	Full            bool         // the page fills the window's width (the star map), without main's column
	StarMap         *starMapPage // the star map page's data
	Campaign        *content.Campaign
	OnManagePage    bool // the Manage force page itself, which has no Manage force button in its header
	Scenario        *content.Scenario
	TrackPage       *trackPageView // on a Hot Spots track's page (tracks.go): the track, its contract and its OpFor
	Cards           []Card
	HasLocked       bool                   // some scenario cards are locked and hidden, so the campaign page offers 'Show all scenarios'
	GraphLanes      int                    // how many lanes the path graph needs (the campaign page's, or a scenario page's Next missions)
	ScenarioState   string                 // on a scenario page: completed, available or locked
	NextScenarios   []Card                 // on a completed scenario's page: the scenarios it leads to, which are now available, as the campaign page's cards
	Outcome         *content.OutcomeResult // on a completed scenario page: the recorded report of its outcome
	Aftermath       template.HTML          // on a completed scenario page: its aftermath, following the recorded report (content.Scenario.AftermathFor)
	NextSteps       template.HTML          // on a completed scenario page: its Next Steps text, while the choice it describes is still open
	Images          []string               // URLs of the scenario's images
	Seed            string                 // the visitor's seed ("" if none chosen yet)
	Accounts        []accountChoice        // the accounts this browser has used (seed.go), for the account menu
	Discord         bool                   // Discord sign-in is offered (discord.go)
	DiscordName     string                 // the Discord user the visitor's seed is linked to, by name ("" if none)
	Play            storage.Playthrough    // the visitor's playthrough (zero value if no seed)
	Run             storage.CampaignRun    // the playthrough's run of this page's campaign (zero value until it is started)
	CollectionState *storage.Collection    // its collection of miniatures setting
	Swaps           *swapper               // this month's replacements for it (collection.go)
	Resting         []string               // on a Hot Spots track's page: the hangar units repaired this month, which miss the track (hangar.RepairRests)
	Contracts       *storage.HotSpotsState // a Hot Spots command's contracts and the month it last paid, on its force page (contracts.go)
	History         []historyView          // a started campaign's history, newest first (the campaign page's History dialog)
	HistoryFilters  []historyFilter        // the kinds the history holds, as the dialog's filter buttons
	Pilots          []pilot.PilotView      // the run's named pilots
	Keywords        []KeywordView          // on the campaign overview: the keywords the campaign has earned, oldest first
	CanRecruit      bool                   // the command has room for another living named pilot, and the warchest can pay for them
	RecruitNote     string                 // the short gray note under Recruit New Pilot: why it is unavailable, or what it costs
	MaxPilots       int                    // most living named pilots a command may have
	// Hangar is the run's hangar (nil until it is started, or if it could not be loaded), which the campaign, scenario and Manage pages embed (see hangarjson.go).
	Hangar         *mekbay.HangarForce
	Ranks          []string        // the campaign's pilot ranks, lowest first (empty when it has none)
	Memorial       bool            // at least one named pilot was killed in action
	Ladders        string          // the pilot improvement ladders as JSON, for the pilot builder's live preview
	Abilities      string          // the Edge ability catalog as JSON, for the ability picker
	Portraits      string          // the portrait list as JSON, for the portrait picker
	InProgress     bool            // the scenario has a battle in progress (an operation that is neither completed nor aborted)
	OperationURL   string          // the table's link to that battle, so the Operation in progress view can show it before anything is read from MekBay
	KeywordChoices []KeywordChoice // every registered keyword, ticked when held (the campaign page's Edit keywords dialog)
	BattleCache    string          // the last status read of that battle as JSON ({forces, updatedAt}), so the view paints it at once while a fresh read is made
	Commit         string          // git commit the server was built from, short form ("dev" if unknown)
	DevReload      bool            // the server runs with -dev-reload, so the layout loads static/devreload.js
	Lock           *BattleLock     // the battle in progress that locks the campaign (nil when none)
	// The Aces pages (aces.go): AcesSetup is the choices and rules as JSON, AcesForce the force a force page draws as JSON, AcesForces the /aces/ list.
	AcesSetup   string
	AcesForce   string
	AcesForces  []acesForceCard
	AcesImports string // the account's forces whose campaign is complete, as JSON: what the New force wizard's Digital import can start from
	AcesCards   []Card // the home page's Aces campaigns, each a row of its own
	// HotSpotsCards are the home page's Hot Spots campaigns (content.KindHotSpots), listed apart from the narrative campaigns in Cards.
	HotSpotsCards []Card
	// AcesCampaign is the Aces campaign whose forces page this is (/aces/<campaign>/): the New force wizard starts forces of it.
	AcesCampaign aces.Campaign
	// MissionsDone is how many missions the run has completed (the Manage page's readout).
	MissionsDone int
	// AcesBook is a coded Aces campaign's force on its overview or a sortie page (acesbook.go).
	AcesBook   *acesBookView
	AcesDeploy *acesDeployPage // a force page's Deploy wizard (acessortie.go)
}

// BattleLock is the battle in progress that locks a campaign: while it runs nothing else may change the campaign (see battleLock), so the pages say so and
// disable their controls. Mission is its name ("Scenario 002: Flame Tongue") and URL its page. An Aces sortie in progress locks its force the same way: Term
// is then "sortie" (Classic's is "mission"), and URL is "" when the sortie is viewed from the page itself (a free-form
// force's page, which has the Launch dialog: the banner's button opens it).
type BattleLock struct {
	Mission, URL, Slug, Term string
}

// acesLock is the banner of an Aces force whose sortie is in progress, for its pages other than that sortie's own (nil when none is): url is the sortie's
// page ("" when the page itself views it).
func acesLock(f storage.AcesForce, url string) *BattleLock {
	op := f.Operation
	if op == nil {
		return nil
	}
	return &BattleLock{Mission: acesSortieLabel(op.Number, op.Name), URL: url, Term: "sortie"}
}

// Term is what the page's campaign calls a scenario, in lower case, for the start, view and complete flows' labels ("scenario" by default; an Aces sortie's
// are "sortie").
func (p Page) Term() string {
	if p.Campaign != nil && p.Campaign.MissionTerm != "" {
		return strings.ToLower(p.Campaign.MissionTerm)
	}
	return "scenario"
}

// OtherBattle says whether the page is locked by a battle in progress somewhere other than this page's own scenario: every page of the campaign except
// that battle's scenario page, which has the battle's own controls.
func (p Page) OtherBattle() bool {
	return p.Lock != nil && (p.Scenario == nil || p.Lock.Slug != p.Scenario.Slug)
}

// Card is one entry in a list of links (campaigns or scenarios).
type Card struct {
	Num, Name, Sub, URL, State string // State: "completed", "available" or "locked" for a scenario card
	// A scenario card's slice of the campaign page's path graph (graph.go), and whether a locked card is shown anyway: a mission the run passed over (offered
	// but not taken, or numbered below the last completed one), which the graph needs on screen.
	Graph  template.HTML
	Passed bool
	// Tag and TagKind: a note on the card and its kind (a coded Aces sortie's Leads to: always, unlocked or locked, by the branch's keyword conditions).
	Tag, TagKind string
	Corrected    bool // the branch is our correction to the book: the tag gets an asterisk, explained at the bottom of the page
	// InProgress marks the mission (or sortie) in progress, and Held a mission offered now that waits on it: it shows as locked until that one is completed
	// or aborted (its node on the path stays as it is).
	InProgress, Held bool
	// A campaign card's emblem and era: Icon is the campaign's icon URL, Era its era's name and EraIcon that era's icon URL ("" for an era with no icon).
	Icon, Era, EraIcon string
	EraYears           string // the era's years, e.g. "3050–3061" ("" for an era the site doesn't know)
}

// eras are the BattleTech eras a campaign can be set in (its Intro.md availability_era), with their years (from MekBay's data/eras.json; to 0 for an era still
// open) and, for some, an icon embedded in static/. An era not listed is shown by name only.
var eras = map[string]struct {
	from, to int
	icon     string
}{
	"Age of War":                        {2005, 2570, ""},
	"Star League":                       {2571, 2780, ""},
	"Early Succession War":              {2781, 2900, ""},
	"Late Succession War - LosTech":     {2901, 3019, ""},
	"Late Succession War - Renaissance": {3020, 3049, ""},
	"Clan Invasion":                     {3050, 3061, "era-clan-invasion.webp"},
	"Civil War":                         {3062, 3067, ""},
	"Jihad":                             {3068, 3080, ""},
	"Early Republic":                    {3081, 3100, ""},
	"Late Republic":                     {3101, 3130, ""},
	"Dark Age":                          {3131, 3150, ""},
	"ilClan":                            {3151, 0, "era-ilclan.png"},
}

// campaignCard is a campaign as the home page lists it: its name, how many players it is for, its emblem and its era.
func campaignCard(c *content.Campaign) Card {
	card := Card{Name: c.Label, Sub: c.PlayersLabel(), URL: c.Home(), Icon: c.IconURL()}
	if card.Icon == "" && c.HotSpots() {
		card.Icon = staticURL("emblem.png") // the site's own emblem: a Hot Spots book's art isn't the site's to show
	}
	return eraCard(card, c.AvailabilityEra)
}

// eraCard is a campaign card with its era: its name, and its icon and years when the site knows them.
func eraCard(card Card, era string) Card {
	card.Era = era
	if e, ok := eras[era]; ok {
		if e.icon != "" {
			card.EraIcon = staticURL(e.icon)
		}
		if e.to == 0 {
			card.EraYears = fmt.Sprintf("%d–", e.from)
		} else {
			card.EraYears = fmt.Sprintf("%d–%d", e.from, e.to)
		}
	}
	return card
}

// Server serves the campaigns found under the content root.
type Server struct {
	lib    content.Library
	store  *storage.Store
	pages  map[string]*template.Template
	mekbay mekbay.MekBay
	// collections keeps the lists of miniatures read from MekBay for a few minutes (collection.go).
	collections collectionCache

	// The MekBay proxy (mekbayproxy.go), served on the hosts mekbay-<link id>.<site host> (and mekbay.localhost).
	upstream *[3]string // web, WebSocket and Origin of the MekBay to proxy; tests replace it
	proxy    *mekbayproxy.Proxy
	// seeds bounds how many different seeds one client can try (seedlimit.go); clientIPHeader is the header its address is taken from, if any.
	seeds          *seedLimiter
	discord        *discordConfig // Discord sign-in (discord.go), nil when not configured
	clientIPHeader string
	onProxy        func(*mekbayproxy.Proxy) // tests take hold of the proxy here

	bootID string // set by WithDevReload: this process's ID for live reload (devreload.go); empty means off
}

// Option customizes the handler returned by NewHandler.
type Option func(*Server)

// WithMekBay replaces the MekBay client (tests use a fake one).
func WithMekBay(m mekbay.MekBay) Option { return func(s *Server) { s.mekbay = m } }

// WithMekBayWeb makes the MekBay proxy serve the MekBay web app from web (e.g. mekbayproxy.NextWebURL, for development against MekBay's next release)
// instead of mekbay.com. The WebSocket stays mekbay.com's, which every MekBay web app speaks to.
func WithMekBayWeb(web string) Option {
	return func(s *Server) { s.upstream = &[3]string{web, mekbayproxy.UpstreamWS, web} }
}

// NewHandler returns the site's HTTP handler. Campaign files are re-read on every request,
// so edits show up on refresh.
func NewHandler(contentRoot string, store *storage.Store, opts ...Option) http.Handler {
	s := &Server{lib: content.Library{Root: contentRoot}, store: store, pages: map[string]*template.Template{}, mekbay: &mekbay.Client{}, seeds: newSeedLimiter()}
	for _, o := range opts {
		o(s)
	}
	s.proxy = mekbayproxy.New(store)
	s.proxy.Battles = s.mekbay
	s.proxy.TurnOrder = s.turnOrder
	if s.upstream != nil {
		s.proxy.Web, s.proxy.WS, s.proxy.Origin = s.upstream[0], s.upstream[1], s.upstream[2]
	}
	if s.onProxy != nil {
		s.onProxy(s.proxy)
	}
	s.placeCommands()
	for _, name := range []string{"home", "classic", "campaign", "manage", "scenario", "notfound", "aces", "acesforce", "acesoverview", "acesbooksortie", "starmap", "track"} {
		s.pages[name] = template.Must(template.New("layout.html").Funcs(template.FuncMap{"asset": staticURL}).ParseFS(assets, "templates/layout.html", "templates/"+name+".html"))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /icons/{file}", s.icon)
	mux.HandleFunc("GET /api/units", s.unitsByIDHandler)
	mux.HandleFunc("GET /portraits/{file}", s.portrait)
	mux.HandleFunc("GET /static/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := path.Base(r.PathValue("file"))
		if tag, ok := staticETags[name]; ok {
			w.Header().Set("ETag", tag)
			if hasVersion(r, strings.Trim(tag, `"`)) {
				w.Header().Set("Cache-Control", cacheForGood)
			} else if strings.HasPrefix(name, "weapon-") {
				w.Header().Set("Cache-Control", cacheDay) // unitcard.js names these itself, without their hash
			}
		}
		http.ServeFileFS(w, r, assets, path.Join("static", name))
	})
	// Browsers ask for /favicon.ico on their own (for pages without the layout's icon link, such as an image or a JSON reply): answer with the same PNG.
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", staticETags["favicon.png"])
		http.ServeFileFS(w, r, assets, "static/favicon.png")
	})
	mux.HandleFunc("POST /api/seed", s.setSeed)
	mux.HandleFunc("GET /auth/discord", s.discordStart)
	mux.HandleFunc("GET /auth/discord/callback", s.discordCallback)
	mux.HandleFunc("POST /api/discord/unlink", s.discordUnlink)
	mux.HandleFunc("POST /api/seed/switch", s.switchAccount)
	mux.HandleFunc("POST /api/seed/forget", s.forgetAccount)
	mux.HandleFunc("POST /api/account", s.setAccount)
	mux.HandleFunc("POST /api/campaign/start", s.startCampaign)
	mux.HandleFunc("POST /api/campaign/delete", s.deleteCampaign)
	mux.HandleFunc("GET /api/campaign/hangar-check", s.hangarCheck)
	mux.HandleFunc("GET /api/campaign/force", s.forceJSON)
	mux.HandleFunc("POST /api/pilots", s.addPilot)
	mux.HandleFunc("POST /api/pilots/allocate", s.allocateSP)
	mux.HandleFunc("POST /api/pilots/fallen", s.pilotFallen)
	mux.HandleFunc("POST /api/pilots/revive", s.revivePilot)
	mux.HandleFunc("POST /api/pilots/reset", s.resetPilotSP)
	mux.HandleFunc("POST /api/pilots/rename", s.renamePilot)
	mux.HandleFunc("POST /api/pilots/rank", s.setRank)
	mux.HandleFunc("POST /api/pilots/abilities", s.learnAbilities)
	mux.HandleFunc("POST /api/pilots/abilities/reset", s.resetEdgeAbilities)
	mux.HandleFunc("POST /api/pilots/total", s.setPilotTotal)
	mux.HandleFunc("POST /api/pilots/mvps", s.setPilotMVPs)
	mux.HandleFunc("POST /api/warchest", s.setWarchest)
	mux.HandleFunc("POST /api/campaign/players", s.setPlayers)
	mux.HandleFunc("POST /api/campaign/standing", s.setStanding)
	mux.HandleFunc("POST /api/campaign/rollback", s.rollbackCampaign)
	mux.HandleFunc("POST /api/campaign/keywords", s.setKeywords)
	mux.HandleFunc("POST /api/campaign/force-name", s.setForceName)
	mux.HandleFunc("POST /api/campaign/scenario-complete", s.setScenarioCompleted)
	mux.HandleFunc("POST /api/campaign/scenario-outcome", s.previewOutcome)
	mux.HandleFunc("POST /api/campaign/scenario-outcome/commit", s.commitOutcome)
	mux.HandleFunc("POST /api/hangar/service", s.serviceUnit)
	mux.HandleFunc("POST /api/hangar/purchase", s.purchaseUnits)
	mux.HandleFunc("POST /api/hangar/sell", s.sellUnit)
	mux.HandleFunc("POST /api/hangar/swap", s.swapUnit)
	mux.HandleFunc("POST /api/deploy/plan", s.deployPlan)
	mux.HandleFunc("POST /api/battle/start", s.startBattle)
	mux.HandleFunc("POST /api/battle/opfor", s.previewOpFor)
	mux.HandleFunc("GET /api/battle/status", s.battleStatus)
	mux.HandleFunc("POST /api/battle/abort", s.abortBattle)
	mux.HandleFunc("GET /api/units/search", s.searchUnitsHandler)
	mux.HandleFunc("POST /api/pilots/delete", s.deletePilot)
	mux.HandleFunc("POST /api/pilots/dismiss", s.dismissPilot)
	mux.HandleFunc("POST /api/pilots/portrait", s.setPortrait)
	mux.HandleFunc("GET /api/mekbay/hangar", s.hangarJSON)
	mux.HandleFunc("POST /api/hotspots/contract/sign", s.signContract)
	mux.HandleFunc("POST /api/hotspots/contract/end", s.endContract)
	mux.HandleFunc("POST /api/hotspots/contract/complete", s.completeContract)
	mux.HandleFunc("POST /api/hotspots/month/next", s.nextMonth)
	mux.HandleFunc("POST /api/hotspots/debt/pay", s.payDebt)
	mux.HandleFunc("POST /api/hotspots/travel", s.travel)
	mux.HandleFunc("POST /api/hotspots/scrapyard/buy", s.buyScrap)
	mux.HandleFunc("POST /api/hotspots/collection", s.setCollection)
	mux.HandleFunc("POST /api/hotspots/track/opfor", s.randomOpFor)
	mux.HandleFunc("POST /api/hotspots/track/plan", s.planTrack)
	mux.HandleFunc("POST /api/hotspots/track/terrain", s.trackTerrain)
	mux.HandleFunc("POST /api/hotspots/hire/keep", s.keepHire)
	mux.HandleFunc("POST /api/hotspots/track/cancel", s.cancelTrack)
	mux.HandleFunc("POST /api/hotspots/track/pass", s.passTrack)
	mux.HandleFunc("POST /api/hotspots/track/report", s.trackReportHandler)
	mux.HandleFunc("POST /api/hotspots/track/complete", s.completeTrack)
	mux.HandleFunc("POST /api/aces/force", s.createAcesForce)
	mux.HandleFunc("POST /api/aces/force/settings", s.acesSettings)
	mux.HandleFunc("POST /api/aces/force/delete", s.acesDeleteForce)
	mux.HandleFunc("POST /api/aces/units/buy", s.acesBuy)
	mux.HandleFunc("POST /api/aces/units/reconfigure", s.acesReconfigure)
	mux.HandleFunc("POST /api/aces/units/lost", s.acesUnitLost)
	mux.HandleFunc("POST /api/aces/units/sell", s.acesUnitSell)
	mux.HandleFunc("POST /api/aces/rollback", s.acesRollback)
	mux.HandleFunc("POST /api/aces/pilots/add", s.acesAddPilot)
	mux.HandleFunc("POST /api/aces/pilots/save", s.acesSavePilot)
	mux.HandleFunc("POST /api/aces/pilots/delete", s.acesDeletePilot)
	mux.HandleFunc("POST /api/aces/sorties", s.acesLogSortie)
	mux.HandleFunc("POST /api/aces/sorties/undo", s.acesUndoSortie)
	mux.HandleFunc("POST /api/aces/sorties/edit", s.acesEditSortie)
	mux.HandleFunc("GET /api/aces/sortie/setup", s.acesSortieSetup)
	mux.HandleFunc("POST /api/aces/sortie/start", s.acesSortieStart)
	mux.HandleFunc("POST /api/aces/sortie/abort", s.acesSortieAbort)
	mux.HandleFunc("POST /api/aces/sortie/crit/withdraw", s.acesCritWithdraw)
	mux.HandleFunc("GET /api/aces/sortie/report", s.acesSortieReport)
	mux.HandleFunc("GET /api/aces/sortie/status", s.acesSortieStatus)
	mux.HandleFunc("POST /api/aces/sortie/complete", s.acesSortieComplete)
	mux.HandleFunc("GET /aces/{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusMovedPermanently) })
	mux.HandleFunc("GET /aces/forces/{force}/{$}", s.acesForceRedirect)
	mux.HandleFunc("GET /aces/{campaign}/{$}", s.acesCampaignPage)
	mux.HandleFunc("GET /aces/{campaign}/{force}/{$}", s.acesForcePage)
	mux.HandleFunc("GET /aces/{campaign}/{force}/{page}/{$}", s.acesForceSubpage)
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /starmap/{$}", s.starMap)
	mux.HandleFunc("GET /starmap/data.json", s.starMapData)
	mux.HandleFunc("GET /api/starmap/route", s.starMapRoute)
	// Classic campaigns: /classic/<campaign>/ lists the visitor's forces of it; each force's pages live under /classic/<campaign>/<force>/, and the
	// campaign's preview under /classic/<campaign>/preview/ (pageCampaign). The campaign's files are served under /classic/<campaign>/ too.
	mux.HandleFunc("GET /classic/{campaign}/{$}", s.campaignForces)
	mux.HandleFunc("GET /classic/{campaign}/{force}/{$}", s.campaign)
	mux.HandleFunc("GET /classic/{campaign}/{force}/{page}/{$}", s.forcePage)
	mux.HandleFunc("GET /classic/{campaign}/images/{file}", s.campaignImage)
	mux.HandleFunc("GET /classic/{campaign}/{scenario}/images/{file}", s.image)
	mux.HandleFunc("GET /classic/{campaign}/{scenario}/forces/{file}", s.force)
	if s.bootID != "" {
		mux.HandleFunc("GET /dev/reload", s.devReload)
	}
	mux.HandleFunc("/", s.notFound)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mekbayproxy.IsHost(r.Host) {
			s.proxy.ServeHTTP(w, r)
			return
		}
		// A seed cookie is checked against the seeds its client has tried (a cookie set by hand is a guess like any other).
		if !s.limitSeeds(w, r, currentSeed(r)) {
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name string, p Page) {
	p.Discord = s.discord != nil
	if seed := currentSeed(r); seed != "" {
		p.Seed = seed
		p.Accounts = s.accountChoices(r)
		if p.Discord {
			if l, ok, err := s.store.DiscordLinkBySeed(r.Context(), seed); err == nil && ok {
				p.DiscordName = l.Name
			}
		}
		id := playthroughID(seed)
		// A seed nobody has named an account for has no row yet (setAccount makes it) and reads as the zero playthrough: a page view never writes one, or
		// a client sending made-up seed cookies could fill the table.
		if pt, _, err := s.store.Playthrough(r.Context(), id); err != nil {
			log.Printf("load playthrough: %v", err)
		} else {
			p.Play = pt
			if p.Campaign != nil {
				p.Ladders, p.Portraits, p.Abilities = pilot.LaddersJSON, pilot.PortraitsJSON(), pilot.AbilitiesJSON
				if run, _, err := s.store.Run(r.Context(), id, p.Campaign.Key); err != nil {
					log.Printf("load campaign run: %v", err)
				} else {
					p.Run = run
				}
				if p.Run.Started() {
					if sc, err := s.battleInProgress(r.Context(), id, p.Campaign, true); err != nil {
						log.Printf("load the battle in progress: %v", err)
					} else if sc != nil {
						p.Lock = &BattleLock{Mission: p.Campaign.MissionName(*sc), URL: p.Campaign.Base + sc.Slug + "/", Slug: sc.Slug, Term: p.Term()}
					}
					pilots, err := s.store.Pilots(r.Context(), id, p.Campaign.Key)
					if err != nil {
						log.Printf("load named pilots: %v", err)
					}
					var alive int
					p.Pilots, alive = pilot.Views(pilots, p.Campaign.Ranks)
					p.CanRecruit, p.RecruitNote = recruitStatus(p.Campaign, p.Run, alive)
					limit := p.Campaign.PilotLimit()
					p.Ranks = p.Campaign.Ranks
					if name == "campaign" || name == "scenario" || name == "manage" || name == "track" {
						if h, err := s.loadHangar(r.Context(), id, p.Campaign.Key); err != nil {
							log.Printf("load the hangar: %v", err)
						} else {
							p.Hangar = &h
						}
					}
					for _, v := range p.Pilots {
						p.Memorial = p.Memorial || v.Fallen
					}
					if name == "track" && p.Campaign.HotSpots() {
						if p.Resting, err = s.store.Resting(r.Context(), id, p.Campaign.Key, p.Run.Month); err != nil {
							log.Printf("load the resting units: %v", err)
						}
					}
					if (name == "campaign" || name == "manage") && p.Campaign.HotSpots() { // its contracts, and its market's state
						if st, err := s.store.HotSpots(r.Context(), id, p.Campaign.Key); err != nil {
							log.Printf("load the contracts: %v", err)
						} else {
							p.Contracts = &st
						}
						if row, err := s.store.Collection(r.Context(), id, p.Campaign.Key); err != nil {
							log.Printf("load the collection: %v", err)
						} else {
							p.CollectionState = &row
						}
						month := p.Run.Month
						if month == 0 {
							month = p.Campaign.StartMonth
						}
						sw := s.marketSwapper(r.Context(), id, p.Campaign, p.Run, month)
						if p.Contracts != nil {
							marketOffers(p.Campaign, id, p.CurrentSystem(), month, *p.Contracts, sw) // makes this month's replacements, to keep them
						}
						s.saveSwaps(r.Context(), id, p.Campaign, month, sw)
						p.Swaps = sw
					}
					if name == "campaign" || name == "manage" {
						ledger, ok := s.campaignLedger(r, id, p.Campaign) // read once for the chips and the dialog
						if ok {
							p.Keywords = keywordViews(p.Campaign, ledger)
						}
						if name == "manage" {
							p.KeywordChoices = keywordChoices(p.Campaign, ledger) // the Danger zone's Edit keywords
						}
					}
					if name == "manage" {
						// The Manage page's top (as an Aces force's): History, and the missions completed beside the warchest and the hangar's base BV.
						p.History, p.HistoryFilters = s.historyViews(r, id, p.Campaign)
						if done, err := s.store.Completions(r.Context(), id, p.Campaign.Key); err == nil {
							p.MissionsDone = len(done)
						}
					}
					p.MaxPilots = limit
				}
			}
		}
	}
	p.Commit = shortCommit(buildCommit)
	p.DevReload = s.bootID != ""
	// The page is rendered in full before anything is sent, so a template error is a clean 500 rather than half a page under a 200.
	var buf bytes.Buffer
	if err := s.pages[name].ExecuteTemplate(&buf, "layout", p); err != nil {
		log.Printf("render %s: %v", name, err)
		http.Error(w, "could not render the page", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	// Every page holds the visitor's seed, which is their only credential: no cache keeps the page, nothing else may frame it, and a link out of it
	// (to mekbay.com, or to a MekBay link's host) says nothing of where it came from.
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "frame-ancestors 'none'")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// runOf is the visitor's run the campaign is scoped to (the zero run for the preview, or when it can't be read).
func (s *Server) runOf(r *http.Request, c *content.Campaign) storage.CampaignRun {
	seed := currentSeed(r)
	if seed == "" || c.Preview() {
		return storage.CampaignRun{}
	}
	run, _, err := s.store.Run(r.Context(), playthroughID(seed), c.Key)
	if err != nil {
		log.Printf("load the run: %v", err)
	}
	return run
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusNotFound, "notfound", Page{Title: "Not found | Campaigns"})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	cs, err := s.lib.Campaigns()
	if err != nil {
		http.Error(w, "cannot read campaigns", http.StatusInternalServerError)
		log.Print(err)
		return
	}
	p := Page{Title: "Campaigns"}
	for _, c := range cs {
		if c.HotSpots() {
			p.HotSpotsCards = append(p.HotSpotsCards, campaignCard(c))
		} else {
			p.Cards = append(p.Cards, campaignCard(c))
		}
	}
	for _, c := range aces.Campaigns {
		card := Card{Name: c.Name, Sub: fmt.Sprintf("%d-%d players", c.MinPlayers, c.MaxPlayers), URL: acesCampaignURL(c.ID), Icon: staticURL("emblem.png")}
		if c.Icon != "" {
			card.Icon = staticURL(c.Icon)
		}
		p.AcesCards = append(p.AcesCards, eraCard(card, c.Era))
	}
	s.render(w, r, http.StatusOK, "home", p)
}

// previewID is the force ID of a campaign's preview: /classic/<campaign>/preview/ shows the campaign as it is before any force starts it.
const previewID = "preview"

// pageCampaign is the campaign of a page under /classic/<campaign>/<force>/: its preview when the force is "preview", else scoped to that force (one of the
// visitor's runs of this campaign, by its ID). It answers 404 itself when there is no such campaign or force.
func (s *Server) pageCampaign(w http.ResponseWriter, r *http.Request) (*content.Campaign, bool) {
	c, ok := s.lib.Campaign(r.PathValue("campaign"))
	if !ok {
		s.notFound(w, r)
		return nil, false
	}
	force := r.PathValue("force")
	if force == previewID {
		return c, true
	}
	seed := currentSeed(r)
	if seed == "" {
		s.notFound(w, r)
		return nil, false
	}
	run, found, err := s.store.RunByID(r.Context(), playthroughID(seed), c.Slug, force)
	if err != nil {
		http.Error(w, "could not load the force", http.StatusInternalServerError)
		return nil, false
	}
	if !found {
		s.notFound(w, r)
		return nil, false
	}
	return runCampaign(c, run), true
}

// campaignCrumbs are a campaign page's first breadcrumbs: the campaign (its forces list), then the force (or Preview).
func campaignCrumbs(c *content.Campaign, run storage.CampaignRun) []Crumb {
	label := "Preview"
	if !c.Preview() {
		label = run.ForceLabel()
	}
	return []Crumb{{Label: c.Label, URL: c.Home()}, {Label: label, URL: c.Base}}
}

// forcePage serves /classic/<campaign>/<force>/<page>/: the force's Manage page, or one of its missions.
func (s *Server) forcePage(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("page") == "manage" && r.PathValue("force") != previewID {
		s.manage(w, r)
		return
	}
	r.SetPathValue("scenario", r.PathValue("page"))
	s.scenario(w, r)
}

// campaignForces serves /classic/<campaign>/: the visitor's forces of the campaign (each a run of it), New force (the start wizard) and Preview Campaign.
func (s *Server) campaignForces(w http.ResponseWriter, r *http.Request) {
	c, ok := s.lib.Campaign(r.PathValue("campaign"))
	if !ok {
		s.notFound(w, r)
		return
	}
	p := Page{Title: c.Label + " | Campaigns", Crumbs: []Crumb{{Label: c.Label, URL: c.Home()}}, Campaign: c}
	if seed := currentSeed(r); seed != "" {
		id := playthroughID(seed)
		runs, err := s.store.Runs(r.Context(), id, c.Slug)
		if err != nil {
			log.Printf("load the forces of %s: %v", c.Slug, err)
		}
		for _, run := range runs {
			p.Cards = append(p.Cards, s.forceCard(r, id, c.ForRun(run.Campaign, run.RunID), run))
		}
	}
	s.render(w, r, http.StatusOK, "classic", p)
}

// forceCard is one of the visitor's forces of a campaign as its forces list shows it: its name, then its missions completed, living named pilots and warchest.
func (s *Server) forceCard(r *http.Request, playthroughID string, c *content.Campaign, run storage.CampaignRun) Card {
	done, err := s.store.Completions(r.Context(), playthroughID, c.Key)
	if err != nil {
		log.Printf("load the completions of %s: %v", c.Key, err)
	}
	pilots, err := s.store.Pilots(r.Context(), playthroughID, c.Key)
	if err != nil {
		log.Printf("load the pilots of %s: %v", c.Key, err)
	}
	living := 0
	for _, p := range pilots {
		if !p.Fallen {
			living++
		}
	}
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	term := strings.ToLower(c.MissionTerm)
	sub := plural(len(done), term, term+"s") + " completed · " + plural(living, "named pilot", "named pilots") + " · " + format.Commas(run.Warchest) + " SP"
	if c.HotSpots() { // a command's standing in place of the missions done, which an open-ended campaign doesn't count
		sub = fmt.Sprintf("Scale %d · Reputation %d · ", run.Scale, run.Reputation)
		if m := content.MonthLabel(run.Month); m != "" {
			sub += m + " · "
		}
		sub += plural(living, "named pilot", "named pilots") + " · " + format.Commas(run.Warchest) + " SP"
	}
	return Card{Name: run.ForceLabel(), Sub: sub, URL: c.Base}
}

func (s *Server) campaign(w http.ResponseWriter, r *http.Request) {
	c, ok := s.pageCampaign(w, r)
	if !ok {
		return
	}
	p := Page{
		Title:    c.Label + " | Campaigns",
		Crumbs:   campaignCrumbs(c, s.runOf(r, c)),
		Campaign: c,
	}
	completed, available := s.progress(r, c)
	// The mission in progress, if any: its card is the highlighted one, and the others offered wait on it.
	active := ""
	if seed := currentSeed(r); seed != "" && c.Key != "" {
		if sc, err := s.battleInProgress(r.Context(), playthroughID(seed), c, false); err == nil && sc != nil {
			active = sc.Slug
		}
	}
	graph, kinds, lanes := scenarioGraph(c.Scenarios, nil, completed, available, active)
	p.GraphLanes = lanes
	lastDone := -1
	for i, sc := range c.Scenarios {
		if completed[sc.Slug] {
			lastDone = i
		}
	}
	for i, sc := range c.Scenarios {
		state := scenarioState(sc.Slug, completed, available)
		passed := state == "locked" && (kinds[i] == graphPassed || i < lastDone)
		p.HasLocked = p.HasLocked || (state == "locked" && !passed)
		p.Cards = append(p.Cards, Card{Num: sc.Number, Name: sc.Title, Sub: sc.Planet, URL: c.Base + sc.Slug + "/", State: state, Graph: graph[i], Passed: passed,
			InProgress: active != "" && sc.Slug == active, Held: active != "" && sc.Slug != active && state == "available"})
	}
	s.render(w, r, http.StatusOK, "campaign", p)
}

func (s *Server) scenario(w http.ResponseWriter, r *http.Request) {
	c, ok := s.pageCampaign(w, r)
	if !ok {
		return
	}
	sc, ok := c.Scenario(r.PathValue("scenario"))
	if !ok {
		if _, _, track := storage.ParseTrackID(r.PathValue("scenario")); track && c.HotSpots() && !c.Preview() {
			s.trackPage(w, r, c)
			return
		}
		s.notFound(w, r)
		return
	}
	completed, available := s.progress(r, c)
	var images []string
	for _, img := range sc.Images {
		images = append(images, c.ScenarioImageURL(sc, img))
	}
	inProgress, operationURL, battleCache := false, "", ""
	if seed := currentSeed(r); seed != "" && len(sc.Forces) > 0 && !completed[sc.Slug] {
		if op, ok, err := s.store.MekBayOperation(r.Context(), playthroughID(seed), c.Key, sc.ID); err != nil {
			log.Printf("load mekbay operation: %v", err)
		} else if ok {
			inProgress = true
			if forces, at, err := s.store.BattleStatusCache(r.Context(), playthroughID(seed), c.Key, sc.ID); err != nil {
				log.Printf("load the battle status cache: %v", err)
			} else if forces != "" {
				battleCache = `{"forces":` + forces + `,"updatedAt":` + strconv.FormatInt(at, 10) + `}`
			}
			if link, err := s.mekbayLink(r, playthroughID(seed), c.Key, tableLabel, mekbay.AccountUID(seed, mekbay.SlotHangar), url.Values{"operation": {op.OperationID}}); err != nil {
				log.Printf("link to the operation: %v", err)
			} else {
				operationURL = link
			}
		}
	}
	var next []Card
	var outcome *content.OutcomeResult
	var aftermath, nextSteps template.HTML
	nextLanes := 1
	state := scenarioState(sc.Slug, completed, available)
	if completed[sc.Slug] || state == "locked" {
		// A completed mission lists the branches still open to it (a branch not taken, the other choice once a later mission is done, is not offered); a
		// locked one, previewed, lists everything it leads to.
		for _, b := range sc.Branches {
			if n, ok := c.Scenario(b); ok && (state == "locked" || available[b]) {
				next = append(next, Card{Num: n.Number, Name: n.Title, Sub: n.Planet, URL: c.Base + n.Slug + "/", State: scenarioState(n.Slug, completed, available)})
			}
		}
		var states []string
		for _, n := range next {
			states = append(states, n.State)
		}
		graph, lanes := nextGraph(states, state == "locked")
		for i := range next {
			next[i].Graph = graph[i]
		}
		nextLanes = lanes
	}
	if completed[sc.Slug] {
		outcome = s.recordedOutcome(r, c, sc, completed)
		aftermath = sc.AftermathFor(outcome)
		if len(next) == len(sc.Branches) { // once a branch has been passed over, the text describing the choice no longer fits
			nextSteps = sc.NextStepsHTML
		}
	}
	s.render(w, r, http.StatusOK, "scenario", Page{
		InProgress:    inProgress,
		NextScenarios: next,
		GraphLanes:    nextLanes,
		OperationURL:  operationURL,
		BattleCache:   battleCache,
		Images:        images,
		Title:         sc.Title + " | " + c.Label,
		Crumbs:        append(campaignCrumbs(c, s.runOf(r, c)), scenarioCrumb(c, sc, available)),
		Campaign:      c,
		Scenario:      sc,
		ScenarioState: state,
		Outcome:       outcome,
		Aftermath:     aftermath,
		NextSteps:     nextSteps,
	})
}

// scenarioCrumb is the breadcrumb for a scenario page, "001 – Pyre Light", with a menu of
// every scenario in the campaign.
func scenarioCrumb(c *content.Campaign, sc *content.Scenario, available map[string]bool) Crumb {
	label := func(s *content.Scenario) string { return s.Number + " – " + s.Title }
	cr := Crumb{Label: label(sc), URL: c.Base + sc.Slug + "/"}
	for i := range c.Scenarios {
		o := &c.Scenarios[i]
		if !available[o.Slug] && o.Slug != sc.Slug {
			continue // locked scenarios stay out of the menu
		}
		cr.Menu = append(cr.Menu, Crumb{Label: label(o), URL: c.Base + o.Slug + "/", Current: o.Slug == sc.Slug})
	}
	return cr
}

// image serves files from a scenario's images/ folder. The scenario is looked up by slug and
// only the base name of the file is used, so URLs can't reach outside that folder.
func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	c, ok := s.lib.Campaign(r.PathValue("campaign"))
	if !ok {
		s.notFound(w, r)
		return
	}
	sc, ok := c.Scenario(r.PathValue("scenario"))
	if !ok {
		s.notFound(w, r)
		return
	}
	serveCampaignFile(w, r, filepath.Join(sc.Dir, "images", filepath.Base(r.PathValue("file"))))
}

// serveCampaignFile serves an image from a campaign's folders. Pages link to it with its content's hash (content.ImageVersion), and such a URL is kept for
// good. Without the current hash the browser must check back each time (no-cache): an author replaces a banner under the same name, and without it Safari
// kept the old one for days on a guess from its age. An unchanged file costs only a 304, from its Last-Modified.
func serveCampaignFile(w http.ResponseWriter, r *http.Request, file string) {
	if hasVersion(r, content.ImageVersion(file)) {
		w.Header().Set("Cache-Control", cacheForGood)
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFile(w, r, file)
}

// campaignImage serves files from a campaign's own images/ folder (its icon). Only the base name of the file is used, so URLs can't reach outside that folder.
func (s *Server) campaignImage(w http.ResponseWriter, r *http.Request) {
	c, ok := s.lib.Campaign(r.PathValue("campaign"))
	if !ok {
		s.notFound(w, r)
		return
	}
	serveCampaignFile(w, r, filepath.Join(c.Dir, "images", filepath.Base(r.PathValue("file"))))
}

// force serves a scenario's .mul force file as a download. Only files listed in the scenario's
// front matter `forces` are served.
func (s *Server) force(w http.ResponseWriter, r *http.Request) {
	c, ok := s.lib.Campaign(r.PathValue("campaign"))
	if !ok {
		s.notFound(w, r)
		return
	}
	sc, ok := c.Scenario(r.PathValue("scenario"))
	if !ok {
		s.notFound(w, r)
		return
	}
	name := r.PathValue("file")
	for _, f := range sc.Forces {
		if f.File == name {
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="`+f.File+`"`)
			http.ServeFile(w, r, filepath.Join(sc.Dir, f.File))
			return
		}
	}
	s.notFound(w, r)
}

// placeCommands places every Hot Spots command started before systems were kept at its region's first hiring hall (where every command starts now), or the
// campaign's first hall when its region has none, and turns a warchest left below zero (before Warchest Debt) into debt, once at startup.
func (s *Server) placeCommands() {
	if s.store == nil {
		return
	}
	camps, err := s.lib.Campaigns()
	if err != nil {
		return
	}
	for _, c := range camps {
		if !c.HotSpots() || len(c.StartSystems) == 0 {
			continue
		}
		byRegion := map[string]string{}
		for _, h := range c.StartSystems {
			if _, ok := byRegion[h.Region]; !ok {
				byRegion[h.Region] = h.System
			}
		}
		if n, err := s.store.MoveNegativeWarchests(context.Background(), c.Slug); err != nil {
			log.Printf("moving the %s commands' negative warchests into debt: %v", c.Slug, err)
		} else if n > 0 {
			log.Printf("moved %d %s commands' negative warchests into Warchest Debt", n, c.Slug)
		}
		n, err := s.store.SetMissingSystems(context.Background(), c.Slug, byRegion, c.StartSystems[0].System)
		if err != nil {
			log.Printf("placing the %s commands with no system: %v", c.Slug, err)
		} else if n > 0 {
			log.Printf("placed %d %s commands with no system at their regions' hiring halls", n, c.Slug)
		}
	}
}
