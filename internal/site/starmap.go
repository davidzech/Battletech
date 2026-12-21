package site

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/starmap"
	"github.com/davidzech/Battletech/internal/storage"
)

// starMapPage is what the star map page (/starmap/) needs: where its data is (starmap.json, named by its hash so browsers keep it), the eras for its
// picker and the era it opens at (?era=, a key such as 3025; else the latest).
type starMapPage struct {
	DataURL string
	Eras    []starmap.Era
	Era     string
	Version string
}

// starMapEmblems names each kit faction's emblem, static/faction-<name>.png (from MekBay's app, as the Hot Spots factions'), drawn faintly in its
// territory. A faction that is another's realm under a new name takes its emblem (the Wolf Empire Clan Wolf's, the Ghost Bear Dominion Clan Ghost
// Bear's, the Federated Commonwealth's halves the Commonwealth's); a faction with none here has no emblem on the map.
var starMapEmblems = map[string]string{
	"3SL": "", // the Third Star League's is not the first one's
	"AML": "alyina-mercantile-league", "C": "clans", "CBR": "clan-burrock", "CBS": "clan-blood-spirit", "CC": "capellan-confederation",
	"CCC": "clan-cloud-cobra", "CCY": "clan-coyote", "CDP": "calderon-protectorate", "CDS": "clan-diamond-shark", "CF": "circinus-federation",
	"CFM": "clan-fire-mandrill", "CGB": "clan-ghost-bear", "CGS": "clan-goliath-scorpion", "CHH": "clan-hells-horses", "CIH": "clan-ice-hellion",
	"CJF": "clan-jade-falcon", "CMN": "clan-mongoose", "CNC": "clan-nova-cat", "CS": "comstar", "CSA": "clan-star-adder", "CSF": "clan-sea-fox",
	"CSJ": "clan-smoke-jaguar", "CSL": "clan-stone-lion", "CSR": "clan-snow-raven", "CSV": "clan-steel-viper", "CWF": "clan-wolf",
	"CWM": "clan-widowmaker", "CWV": "clan-wolverine", "DA": "duchy-of-andurien", "DC": "draconis-combine", "DTA": "duchy-of-tamarind-abbey",
	"EI": "escorpion-imperio", "FCF": "federated-commonwealth", "FCL": "federated-commonwealth", "FR": "free-rasalhague-republic",
	"FrR": "fronc-reaches", "FS": "federated-suns", "FvC": "filtvelt-coalition", "FWL": "free-worlds-league", "GBD": "clan-ghost-bear",
	"LA": "lyran-alliance", "LC": "lyran-commonwealth", "MH": "marian-hegemony", "MOC": "magistracy-of-canopus",
	"MSC": "marik-stewart-commonwealth", "OA": "outworlds-alliance", "OP": "oriente-protectorate", "RA": "raven-alliance",
	"RCM": "rim-commonality", "RD": "rasalhague-dominion", "RF": "regulan-fiefs", "RS": "republic-of-the-sphere", "RW": "rim-worlds-republic",
	"SE": "scorpion-empire", "SIC": "st-ives-compact", "SL": "star-league", "SLIE": "star-league", "TamP": "tamar-pact", "TC": "taurian-concordat",
	"TH": "terran-hegemony", "VM": "vesper-marches", "WB": "word-of-blake", "WE": "clan-wolf",
}

// Emblems is the factions' emblems by kit ID, as JSON for the page's script.
func (p *starMapPage) Emblems() string {
	urls := map[string]string{}
	for id, name := range starMapEmblems {
		if name != "" {
			urls[id] = "/static/faction-" + name + ".png"
		}
	}
	b, _ := json.Marshal(urls)
	return string(b)
}

// starMap serves the star map: the Inner Sphere's systems and territories in an era, searched and plotted in the browser (static/starmap.js).
func (s *Server) starMap(w http.ResponseWriter, r *http.Request) {
	m, err := starmap.Load()
	if err != nil {
		http.Error(w, "cannot read the star map", http.StatusInternalServerError)
		log.Print(err)
		return
	}
	p := &starMapPage{DataURL: "/starmap/data.json?v=" + starmap.Hash, Eras: m.Eras, Era: m.Eras[len(m.Eras)-1].Key, Version: m.Version}
	if want := r.URL.Query().Get("era"); want != "" {
		for _, e := range m.Eras {
			if e.Key == want {
				p.Era = want
			}
		}
	}
	s.render(w, r, http.StatusOK, "starmap", Page{Title: "Star map | Campaigns", Full: true, StarMap: p, Crumbs: []Crumb{{Label: "Star map", URL: "/starmap/", Current: true}}})
}

// starMapData serves starmap.json, gzipped to a browser that takes it. Its URL carries the data's hash, so it may be kept for a year.
func (s *Server) starMapData(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("ETag", `"`+starmap.Hash+`"`)
	h.Set("Vary", "Accept-Encoding")
	if r.URL.Query().Get("v") == starmap.Hash {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, starmap.Hash) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := starmap.JSON()
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		body = starmap.Gzip()
	}
	w.Write(body)
}

// StarMapURL is the star map at a Hot Spots command's month (its era: the latest at or before the campaign's year).
func (p Page) StarMapURL() string {
	month := p.Run.Month
	if month == 0 && p.Campaign != nil {
		month = p.Campaign.StartMonth
	}
	m, err := starmap.Load()
	if err != nil {
		return "/starmap/"
	}
	q := url.Values{}
	if month != 0 {
		q.Set("era", m.Eras[m.EraFor(month/12)].Key)
	}
	if sys := p.CurrentSystem(); sys != "" {
		q.Set("sys", sys) // the system the command is at, selected
	}
	if len(q) == 0 {
		return "/starmap/"
	}
	return "/starmap/?" + q.Encode()
}

// CurrentSystem is the star system a Hot Spots command is at (the star map's name): its own, or with none (a checkpoint from before systems, rolled back
// to; startup places every command, placeCommands) its region's first hiring hall, where every command starts now; "" on any other run.
func (p Page) CurrentSystem() string { return commandSystem(p.Campaign, p.Run.System, p.Run.Location) }

// commandSystem is where a Hot Spots command is: the system it was set to, or with none (a command from before systems) its region's first hiring hall; ""
// off Hot Spots.
func commandSystem(c *content.Campaign, system, region string) string {
	if system != "" || c == nil || !c.HotSpots() {
		return system
	}
	for _, s := range c.StartSystems {
		if s.Region == region {
			return s.System
		}
	}
	return ""
}

// eraAt is the star map's era for a campaign month (its year's), and the map; nil if the map can't be read.
func eraAt(month int) (*starmap.Map, int) {
	m, err := starmap.Load()
	if err != nil {
		return nil, 0
	}
	return m, m.EraFor(month / 12)
}

// starMapRoute is GET /api/starmap/route?era=&from=&to=: the jump route between two systems in an era (starmap.Route, plus the months of travel it takes), or
// 404 with why not. The Sign contract dialog shows it; the server prices the trip again when the contract is signed.
func (s *Server) starMapRoute(w http.ResponseWriter, r *http.Request) {
	m, err := starmap.Load()
	if err != nil {
		http.Error(w, "the star map could not be read", http.StatusInternalServerError)
		return
	}
	era := len(m.Eras) - 1
	for i, e := range m.Eras {
		if e.Key == r.URL.Query().Get("era") {
			era = i
		}
	}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	for _, n := range []string{from, to} {
		if !m.Shown(n, era) {
			http.Error(w, fmt.Sprintf("There is no system called %s on the map in %s.", strings.TrimSpace(n), m.Eras[era].Name), http.StatusNotFound)
			return
		}
	}
	rt, ok := m.RouteIn(era, from, to)
	if !ok {
		http.Error(w, fmt.Sprintf("%s can’t be reached from %s in jumps of %d LY or less.", to, from, starmap.JumpLY), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		starmap.Route
		TravelMonths int `json:"travelMonths"`
	}{rt, hotspots.TravelMonths(rt.Jumps)})
}

// SystemLabel is the star system a Hot Spots command is at, as players know it ("Kandersteg (Matahari)"); "" when it has none.
func (p Page) SystemLabel() string {
	sys := p.CurrentSystem()
	if sys == "" {
		return ""
	}
	return p.Campaign.SystemLabel(sys)
}

// StartSystemsJSON is the systems (hiring halls) a Hot Spots command may start at, for the start wizard: [{system, name, region, note}].
func (p Page) StartSystemsJSON() string {
	if p.Campaign == nil || !p.Campaign.TrackingJumps() {
		return ""
	}
	b, _ := json.Marshal(p.Campaign.StartSystems)
	return string(b)
}

// inlineStarMap is the small star map on a Hot Spots command's page: the era of its month, the system it is at (marked, with a tag of the force's name)
// and the full map's URL there.
type inlineStarMap struct {
	DataURL, Era, Here, HereLabel, Force, Full string
	Date                                       string // the campaign month, over the map's bottom right corner
	Emblems                                    string
	// To is where the command is travelling to (a contract's system, while its travel months last; the map then draws the route there), ToLabel as players
	// know it; "" when it isn't under way.
	To, ToLabel string
}

// InlineStarMap is the star map a Hot Spots command's page shows between its force and its contract; nil on any other page, or when the command is nowhere
// on the map.
func (p Page) InlineStarMap() *inlineStarMap {
	if !p.Campaign.HotSpots() || !p.Run.Started() || p.CurrentSystem() == "" {
		return nil
	}
	m, err := starmap.Load()
	if err != nil {
		return nil
	}
	im := &inlineStarMap{DataURL: "/starmap/data.json?v=" + starmap.Hash, Full: p.StarMapURL(), Emblems: (&starMapPage{}).Emblems(),
		Here: p.CurrentSystem(), HereLabel: p.SystemLabel(), Force: p.Run.ForceLabel()}
	if p.Contracts != nil {
		switch a, t := p.Contracts.Active(), p.Contracts.Trip; {
		case a != nil && a.Travelling() && a.Destination != "" && a.Destination != im.Here:
			im.To, im.ToLabel = a.Destination, p.Campaign.SystemLabel(a.Destination)
		case a == nil && t != nil:
			im.ToLabel = p.Campaign.SystemLabel(t.To)
			if t.Kind != storage.TripSeaFox { // a Sea Fox passage crosses to the other region: no jump route to draw
				im.To = t.To
			}
		}
	}
	month := p.Run.Month
	if month == 0 {
		month = p.Campaign.StartMonth
	}
	im.Date = content.MonthLabel(month)
	im.Era = m.Eras[len(m.Eras)-1].Key
	if month != 0 {
		im.Era = m.Eras[m.EraFor(month/12)].Key
	}
	return im
}
