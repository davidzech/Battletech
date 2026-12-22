// Package content reads the campaign folders: each campaign's Intro.md, Keywords.md and Names.md, and its scenarios' Setup.md and
// Outcome.md (front matter checked strictly), their force files, and the outcome engine that turns a mission's report into rewards.
package content

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"gopkg.in/yaml.v3"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/pilot"
)

// Scenario is one Scenario_NNN folder.
type Scenario struct {
	Dir     string // absolute path
	Slug    string // URL segment, e.g. "scenario_000"
	ID      string // always the Slug; a front matter id that differs is a campaign problem
	Number  string // "000"
	Title   string
	Map     string
	Planet  string
	Images  []string
	Readout []ReadoutRow // planet readout overlaid on the first image
	// ReadoutTitle heads the readout (Setup.md readout_title): "Planetary survey" unless the scenario says otherwise, e.g. "Lunar survey" on a moon.
	ReadoutTitle string
	Waypoints    []Waypoint  // from the `## Objectives` section of Setup.md
	Forces       []ForceFile // downloadable .mul files from front matter
	// Allies are .mul files (front matter allies) of units that fight on the players' side without a player: the scenario's own automata, such as Temper
	// Edge's downed Mist Lynx and its repair vehicle. Start battle adds them to the operation for free, as a force after the players' (see allies.go).
	Allies []string
	// AlliedUnits are the units of those files, for the page to name (filled at load; an unreadable file or unknown unit is a campaign problem).
	AlliedUnits []AlliedUnit
	// ProvidedUnits, when set (front matter provided_units: MekBay unit IDs), replace the player's hangar for this scenario: the players pick from this fixed pool
	// instead, for story reasons. The units exist only for this scenario and never touch the hangar (see internal/site/provided.go).
	ProvidedUnits []string
	// ProvidedSwaps (front matter provided_swaps) lets the players reconfigure the provided omnimechs to another variant for free before the battle, in a step of the
	// Deploy wizard: any variant of the chassis the campaign's faction fields in its era. It needs provided_units.
	ProvidedSwaps bool
	// OutcomeInputs and OutcomeRules are the scenario's outcome engine (Outcome.md front matter `inputs` and `outcomes`, see outcome.go); OutcomeError says what is wrong
	// with them, in which case the scenario has no engine.
	OutcomeInputs     []OutcomeInput
	OutcomeObjectives []OutcomeObjective
	// OutcomePilotSP is the flat SP each active pilot gets from the pool (half for a benched one, none for one killed; Outcome.md pilot_sp).
	OutcomePilotSP any
	pilotShare     *Expr
	ranks          []string // the campaign's ranks, lowest first, so a promotion can be compared with another (checkPromotions)
	OutcomeRules   []OutcomeRule
	OutcomeError   string
	// MVPSP is the extra SP the mission's MVP earns (the campaign's mvp_sp, or the scenario's own Outcome.md mvp_sp); 0 means the mission has no MVP.
	MVPSP int
	// Branches are the scenarios (slugs) this one may lead to once it is completed: the Outcome.md front matter `branches` list, or when that is omitted its
	// `default_next`, or else the next scenario number. Only a scenario that is the campaign's first, completed, or a branch of a completed one is available.
	Branches       []string
	branchesListed bool
	// UnitLimit is the most mechs the players may take onto the field in all (front matter unit_limit); 0 means no limit. PilotsRequired (pilots_required) makes
	// every mech taken need a named pilot assigned.
	UnitLimit      int
	PilotsRequired bool
	// ChoosesCommander says the Deploy wizard picks one of the deployed named pilots as the force's commander, marked on their mech in MekBay (Setup.md
	// `commander`, true when omitted; Scenario 000's one-on-one Trial sets it false).
	ChoosesCommander bool
	BVLimit          int           // most battle value the player may deploy (front matter bv_limit); 0 means no limit
	Next             string        // id of the default next scenario
	BriefingHTML     template.HTML // the fluff: a leading blockquote in Setup.md
	SetupHTML        template.HTML
	OutcomeHTML      template.HTML
	// AftermathHTML is the `## Aftermath` section of Outcome.md (what became of the war after the mission, shown once it is completed), taken out of OutcomeHTML;
	// Aftermath are the front matter's `aftermath` transmissions, each shown when its condition held in the recorded report (see aftermath.go).
	AftermathHTML template.HTML
	Aftermath     []AftermathText
	// NextStepsHTML is the `## Next Steps` section of Outcome.md: what the players do next, and the choice when the mission branches, shown with the Next missions.
	NextStepsHTML template.HTML
	// Track marks a Hot Spots track standing in for a scenario (the site's tracks.go makes it from the planned track): its battle is deployed and fought as a
	// scenario's, its OpFor the force the players' link points at rather than .mul files.
	Track bool
	// A track's hot spot brief (brief.go): the units it adds on the players' side (built as allies, unless they are ProvidedUnits) and on the OpFor's
	// (named for the players to put in the OpFor's force), and the track's note.
	TrackAllies []BriefUnit
	TrackOpFor  []BriefUnit
	TrackNote   string
	// TrackHires are the temporary hires the track takes (built into the allies' force, each with their pilot), and HireCap the BV the players' own units
	// must stay under to take them (2,000 a Scale, Hot Spots: Draconis Reach p. 30; 0 when hires were offered in an earlier track of the contract, or none).
	TrackHires []BriefUnit
	HireCap    int
	// SittingOut are the hangar units (IDs) left out of the track's contract when it was signed: none of its tracks may take them.
	SittingOut []string
}

// ReadoutRow is one line of the technical readout drawn over a scenario's image.
type ReadoutRow struct {
	Label string
	Value string
}

// Waypoint is one entry of a scenario's `## Objectives` section: a hidden event or objective that is only
// read when the game calls for it, so the page shows it redacted until the player reveals it.
type Waypoint struct {
	Name string        // e.g. "Objective 1"
	ID   string        // anchor-safe, e.g. "objective-1"
	HTML template.HTML // the rules text, with each text run wrapped for redaction
}

// ForceFile is a .mul force file offered for download on a scenario page.
type ForceFile struct {
	Label string // e.g. "OpFor 1"
	File  string // file name inside the scenario folder
}

// Campaign is a folder containing Scenario_NNN folders.
type Campaign struct {
	Slug string
	// Key and Base place the campaign in one of the player's forces (a run of it): Key is the run's storage key (the slug for a player's first force of
	// the campaign, slug~<id> for another, "" for none: the preview), Base the URL its pages live under (/classic/<slug>/<run id>/, or the preview's
	// /classic/<slug>/preview/). The library loads campaigns as their preview; ForRun scopes one to a run.
	Key  string
	Base string
	Dir  string // absolute path of the campaign's folder
	// Icon is the campaign's emblem on the home page's campaign list (Intro.md front matter icon: a file in the campaign's images/ folder, e.g. images/icon.webp,
	// served at /<campaign>/images/<file>); "" for none.
	Icon string
	// Image is the campaign's 3:1 banner at the top of its page (Intro.md front matter image: a file in its images/ folder, like the icon); "" for none.
	Image     string
	Label     string
	IntroHTML template.HTML // Intro.md's body, all of it the campaign's briefing, rendered like a scenario's
	IntroTag  string        // the body's leading `## ` heading (e.g. "The Enemy Within"), shown as the briefing's tag
	// Keywords are the keywords Keywords.md registers, in its order (the campaign's ledger can hold only these).
	Keywords   []Keyword
	MinPlayers int // fewest players the campaign is built for (Intro.md front matter min_players); 0 if not given
	MaxPlayers int // most players it supports (max_players); 0 if not given
	// StartingNamedPilots is how many named pilots the campaign requires before scenarios can be played
	// (Intro.md front matter starting_named_pilots); 0 means none are required.
	StartingNamedPilots int
	// StartingPilotSP is the SP each of those pilots allocates, all of it, when the campaign is started (Intro.md
	// front matter starting_pilot_sp).
	StartingPilotSP int
	// StartingBV is the BV of the force a campaign starts with (Intro.md front matter starting_bv); 0 if not given.
	StartingBV int
	// StartingMinMechs is how many mechs the starting hangar must hold at least (Intro.md front matter
	// starting_min_mechs); 0 if not given.
	StartingMinMechs int
	// StartingWarchest is the SP the force's warchest starts the campaign with (Intro.md front matter starting_warchest); 0 if not given.
	StartingWarchest int
	// StartingMaxMechs is how many mechs the starting hangar may hold at most (Intro.md starting_max_mechs); 0 means no limit.
	StartingMaxMechs int
	// Kind is what sort of campaign this is (Intro.md kind): "" for a narrative campaign played along its scenarios' path, KindHotSpots for a Hot Spots
	// mercenary command (an open-ended Chaos Campaign, see hotspots.go).
	Kind string
	// MaxScale is the highest Scale a Hot Spots command may have (Intro.md max_scale), the most Advanced Management sets.
	MaxScale int
	// StartingScale is the Scale a Hot Spots command starts at: 1 for the book's standard start, the Veteran Command's (AsVeteran) for one.
	StartingScale int
	// StartingReputation is a Hot Spots command's Reputation when it starts (Intro.md starting_reputation).
	StartingReputation int
	// StartMonth is the campaign month a Hot Spots command starts in (Intro.md start_date, YYYY-MM), as year×12 + month − 1 (see MonthLabel); 0 if none.
	StartMonth int
	// HandicapOption says a Hot Spots command may play with the handicap rule (Intro.md handicap_option; Hot Spots: Draconis Reach p. 35), chosen when it
	// starts: its pilots' handicaps are shown, and a side's average handicap balances a track (each point the other side's average is higher is 20 BV more
	// for this side, the house rule's conversion of the book's BSP).
	HandicapOption bool
	// BSPOption says a Hot Spots command may play with Battlefield Support Points converted to BV (Intro.md bsp_option) in place of the default 'Mech
	// Commander (Draconis Reach p. 38; its starting_bv and veteran bv are 'Mech Commander's, 500 BV a Scale more than with BSP). MechCommander is a command's
	// choice, set on its run's campaign (site runCampaign): its tracks' BV limit (TrackBV).
	BSPOption     bool
	MechCommander bool
	// Veteran is a Hot Spots campaign's Veteran Command start (Intro.md veteran), the book's optional bigger start; nil if the campaign offers none.
	Veteran *VeteranStart
	// IsVeteran says the campaign is seen as a Veteran Command starts (AsVeteran): its starting figures are the Veteran's.
	IsVeteran bool
	// PilotSPPool, when set, replaces StartingPilotSP: the starting pilots share this many SP, each taking from PilotSPMin to PilotSPMax (a Veteran
	// Command's four pilots share 4,000 SP, 500 to 2,000 each).
	PilotSPPool, PilotSPMin, PilotSPMax int
	// OpenUnits and MostOfADesign limit a Veteran Command's starting units: at most OpenUnits from outside its faction's units, and at most MostOfADesign
	// of any one design (0: no limit).
	OpenUnits, MostOfADesign int
	// StartRegions are where a Hot Spots command may start (Intro.md start_regions, e.g. Draconis Reach and Hinterlands, the regions of the Hot Spots
	// books); the start wizard asks for one when there are several.
	StartRegions []string
	// Factions are the factions a Hot Spots command may choose at the start (Intro.md factions: the books' backgrounds), whose units its purchases offer
	// by default; it may also choose Custom (no faction: every unit of the campaign's era). See ForFaction.
	Factions []FactionChoice
	// StartSystems are the star systems a Hot Spots command that tracks jumps (the optional Tracking Jumps rule, Hot Spots: Draconis Reach p. 26) may start
	// at (Intro.md start_systems: each region's hiring halls); a campaign with none doesn't offer the rule. See StartSystem.
	StartSystems []StartSystem
	// SeaFoxPorts are where Clan Sea Fox carries a Hot Spots command between the regions (Intro.md sea_fox_ports; Hot Spots: Draconis Reach p. 40: Tybalt or
	// Hean, and Almotacen), each in its region.
	SeaFoxPorts []StartSystem
	// HotSpotList are the books' hot spots (HotSpots.md), whose contracts a command picks from; see hotspotcontracts.go.
	HotSpotList []HotSpot
	// ComplicationTables are the Command Complications tables (Complications.md; complications.go).
	ComplicationTables []ComplicationTable
	// TrackRules are the books' track rules (Tracks/; trackrules.go).
	TrackRules []TrackRule
	// MarketTables and Markets are the books' purchase tables and where each is rolled each month (Markets.md; markets.go).
	MarketTables map[string]MarketTable
	Markets      []Market
	// RegionBanners are each region's 3:1 banner (Intro.md region_banners, files in images/), shown on a command's pages while it is in that region.
	RegionBanners map[string]string
	// RecruitPilotSP is the SP a pilot recruited after the start has to allocate (Intro.md recruit_pilot_sp; the starting pilots' starting_pilot_sp when not
	// given). Hot Spots' new named pilots begin with none.
	RecruitPilotSP int
	// MaxNamedPilots is the most living named pilots the force may have at once (Intro.md max_named_pilots; Refusal War: 4); 0 means the default of four. RecruitCost is
	// the SP it costs from the warchest to recruit a new named pilot later on (Intro.md recruit_cost; Refusal War: 300); 0 is free. The starting pilots are free.
	MaxNamedPilots int
	RecruitCost    int
	// recruitRank is the rank a pilot recruited after the start joins at (Intro.md recruit_rank; Refusal War: MechWarrior): see RecruitRank.
	recruitRank string
	// AvailabilityFaction and AvailabilityEra, e.g. "Clan Wolf" and "Clan Invasion", pick the units the purchase search offers by default (see
	// availability.go); an era alone offers every unit of that era (a Hot Spots command of no faction), no era means no such filter.
	AvailabilityFaction, AvailabilityEra string
	// Faction is the side the player's force fights for (Intro.md front matter faction), which decides the ranks of its named
	// pilots; see internal/pilot/ranks.go. Empty or unknown turns ranks off.
	Faction string
	// Ranks is the rank ladder of the campaign's named pilots, lowest first: the Intro.md `ranks` list if it has one, else its
	// faction's.
	Ranks []string
	// MissionTerm is what the campaign calls its scenarios, e.g. "Mission" (Intro.md mission_term; "Scenario" by default): see MissionName.
	MissionTerm string
	// MVPSP is the extra SP the most valuable pilot of a mission earns (Intro.md mvp_sp; 0 means the campaign has no MVP). A scenario's Outcome.md can override it.
	MVPSP int
	// Names are the campaign's own example force and pilot names (Names.md), which replace the site's baseline suggestions; see names.go.
	Names NameIdeas
	// Problems lists what is wrong with the campaign's files (front matter that doesn't parse or has unknown keys, outcome rules that don't compile, branches to
	// scenarios that don't exist), so an author sees them on the campaign page rather than a setting silently ignored. TestCampaignFilesAreValid keeps it empty.
	Problems  []string
	Scenarios []Scenario
}

// PlayersLabel describes how many players the campaign is for, e.g. "1-2 players", "1 player", or "" if the
// campaign doesn't say.
func (c *Campaign) PlayersLabel() string {
	lo, hi := c.MinPlayers, c.MaxPlayers
	if hi <= 0 {
		return ""
	}
	if lo <= 0 || lo > hi {
		lo = hi
	}
	switch {
	case lo == hi && hi == 1:
		return "1 player"
	case lo == hi:
		return strconv.Itoa(hi) + " players"
	}
	return strconv.Itoa(lo) + "-" + strconv.Itoa(hi) + " players"
}

// Scenario returns the scenario with the given slug.
func (c *Campaign) Scenario(slug string) (*Scenario, bool) {
	for i := range c.Scenarios {
		if c.Scenarios[i].Slug == slug {
			return &c.Scenarios[i], true
		}
	}
	return nil, false
}

// ScenarioByID returns the scenario with the given ID (the same as its slug).
func (c *Campaign) ScenarioByID(id string) (*Scenario, bool) {
	for i := range c.Scenarios {
		if c.Scenarios[i].ID == id {
			return &c.Scenarios[i], true
		}
	}
	return nil, false
}

// PilotLimit is the most living named pilots the force may have at once.
func (c *Campaign) PilotLimit() int {
	if c.MaxNamedPilots > 0 {
		return c.MaxNamedPilots
	}
	return pilot.MaxNamedPilots
}

// lowerAll lowercases and trims a list of scenario IDs.
func lowerAll(ids []string) []string {
	var out []string
	for _, id := range ids {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// resolveBranches fills in the branches of every scenario that doesn't list its own: its default_next if it has one, else the scenario with the next number (if
// there is one). A scenario that lists none ends that path of the campaign.
func (c *Campaign) resolveBranches() {
	for i := range c.Scenarios {
		sc := &c.Scenarios[i]
		if sc.branchesListed {
			continue
		}
		if next := strings.ToLower(strings.TrimSpace(sc.Next)); next != "" {
			sc.Branches = []string{next}
			continue
		}
		if n, err := strconv.Atoi(sc.Number); err == nil {
			slug := fmt.Sprintf("scenario_%0*d", len(sc.Number), n+1)
			if _, ok := c.Scenario(slug); ok {
				sc.Branches = []string{slug}
			}
		}
	}
}

// Available says which scenarios a run can see (and play): every completed one, and the branches of the **last** completed one only, so a choice of next
// missions closes once one of them is played (after 001 offers 002 or 003, completing 002 offers 002's branches, not 003). Missions are always played in
// increasing order, so the last completed is the highest-numbered; with nothing completed it is the campaign's first. Keys are slugs; completed is the set of
// completed slugs.
func (c *Campaign) Available(completed map[string]bool) map[string]bool {
	out := map[string]bool{}
	var last *Scenario
	for i := range c.Scenarios { // sorted by slug, so in number order
		if sc := &c.Scenarios[i]; completed[sc.Slug] {
			out[sc.Slug] = true
			last = sc
		}
	}
	if last == nil {
		if len(c.Scenarios) > 0 {
			out[c.Scenarios[0].Slug] = true
		}
		return out
	}
	for _, b := range last.Branches {
		if _, ok := c.Scenario(b); ok {
			out[b] = true
		}
	}
	return out
}

// Library reads campaigns from a content root (the campaigns folder).
type Library struct{ Root string }

var (
	scenarioDir  = regexp.MustCompile(`(?i)^scenario_(\d+)$`)
	frontMatter  = regexp.MustCompile(`(?s)\A---\r?\n(.*?)\r?\n---\r?\n?(.*)\z`)
	emptyMatter  = regexp.MustCompile(`\A---\r?\n---(\r?\n|\z)`)
	opensMatter  = regexp.MustCompile(`\A---\r?\n`)
	leadingTitle = regexp.MustCompile(`\A\s*#\s.*\r?\n`)
	opforKey     = regexp.MustCompile(`(?i)^opfor(\d+)$`)
	camelGap     = regexp.MustCompile(`([a-z])([A-Z])`)
	externalLink = regexp.MustCompile(`<a href="(https?://[^"]+)"`)
	md           = goldmark.New(goldmark.WithExtensions(extension.GFM))
)

func humanize(name string) string {
	return strings.ReplaceAll(camelGap.ReplaceAllString(name, "$1 $2"), "_", " ")
}

// Home is the campaign's page: the list of the player's forces of it, /classic/<slug>/ (its images are served under it too).
func (c *Campaign) Home() string { return "/classic/" + c.Slug + "/" }

// ForRun is the campaign scoped to one of the player's forces: its storage key and run ID (the run's URL is Home + runID).
func (c *Campaign) ForRun(key, runID string) *Campaign {
	cp := *c
	cp.Key, cp.Base = key, c.Home()+runID+"/"
	return &cp
}

// Preview says whether the campaign is the preview: no force of the player's.
func (c *Campaign) Preview() bool { return c.Key == "" }

// SlugOfKey is the campaign slug a run's storage key belongs to: the key itself, or what comes before "~" (another force of the same campaign).
func SlugOfKey(key string) string {
	slug, _, _ := strings.Cut(key, "~")
	return slug
}

// ImageURL is where the site serves the campaign's banner (its images/ folder), or "" when it has none.
func (c *Campaign) ImageURL() string {
	if c == nil || c.Image == "" {
		return ""
	}
	return c.Home() + "images/" + c.Image
}

// IconURL is where the site serves the campaign's icon (its images/ folder), or "" when it has none.
func (c *Campaign) IconURL() string {
	if c == nil || c.Icon == "" {
		return ""
	}
	return c.Home() + "images/" + c.Icon
}

// introMeta is a campaign's Intro.md front matter: the campaign-wide settings (see Campaign).
type introMeta struct {
	MinPlayers          int               `yaml:"min_players"`
	MaxPlayers          int               `yaml:"max_players"`
	StartingNamedPilots int               `yaml:"starting_named_pilots"`
	StartingPilotSP     int               `yaml:"starting_pilot_sp"`
	StartingBV          int               `yaml:"starting_bv"`
	StartingMinMechs    int               `yaml:"starting_min_mechs"`
	StartingWarchest    int               `yaml:"starting_warchest"`
	StartingMaxMechs    int               `yaml:"starting_max_mechs"`
	Kind                string            `yaml:"kind"`
	Title               string            `yaml:"title"`
	MaxScale            int               `yaml:"max_scale"`
	StartingReputation  int               `yaml:"starting_reputation"`
	StartDate           string            `yaml:"start_date"`
	HandicapOption      bool              `yaml:"handicap_option"`
	BSPOption           bool              `yaml:"bsp_option"`
	Veteran             *VeteranStart     `yaml:"veteran"`
	StartRegions        []string          `yaml:"start_regions"`
	Factions            []FactionChoice   `yaml:"factions"`
	RegionBanners       map[string]string `yaml:"region_banners"`
	StartSystems        []StartSystem     `yaml:"start_systems"`
	SeaFoxPorts         []StartSystem     `yaml:"sea_fox_ports"`
	RecruitPilotSP      *int              `yaml:"recruit_pilot_sp"`
	MaxNamedPilots      int               `yaml:"max_named_pilots"`
	RecruitCost         int               `yaml:"recruit_cost"`
	AvailabilityFaction string            `yaml:"availability_faction"`
	AvailabilityEra     string            `yaml:"availability_era"`
	Faction             string            `yaml:"faction"`
	Ranks               []string          `yaml:"ranks"`
	RecruitRank         string            `yaml:"recruit_rank"`
	MissionTerm         string            `yaml:"mission_term"`
	MVPSP               int               `yaml:"mvp_sp"`
	Icon                string            `yaml:"icon"`
	Image               string            `yaml:"image"`
}

// setupMeta is a scenario's Setup.md front matter.
type setupMeta struct {
	ID           string              `yaml:"id"`
	Title        string              `yaml:"title"`
	Map          string              `yaml:"map"`
	Planet       string              `yaml:"planet"`
	Images       []string            `yaml:"images"`
	Readout      []map[string]string `yaml:"readout"`
	ReadoutTitle string              `yaml:"readout_title"`
	Forces       map[string]string   `yaml:"forces"`
	BVLimit      int                 `yaml:"bv_limit"`
	Provided     []string            `yaml:"provided_units"`
	Swaps        bool                `yaml:"provided_swaps"`
	UnitLimit    int                 `yaml:"unit_limit"`
	PilotsReq    bool                `yaml:"pilots_required"`
	Commander    *bool               `yaml:"commander"`
	Allies       []string            `yaml:"allies"`
}

// outcomeMeta is a scenario's Outcome.md front matter: where it leads, and its outcome engine (see outcome.go).
type outcomeMeta struct {
	ID          string             `yaml:"id"`
	DefaultNext string             `yaml:"default_next"`
	Branches    []string           `yaml:"branches"`
	Inputs      []OutcomeInput     `yaml:"inputs"`
	Objectives  []OutcomeObjective `yaml:"objectives"`
	PilotSP     any                `yaml:"pilot_sp"`
	Outcomes    []OutcomeRule      `yaml:"outcomes"`
	MVPSP       *int               `yaml:"mvp_sp"` // overrides the campaign's
	Aftermath   []AftermathText    `yaml:"aftermath"`
}

// readMarkdown reads a Markdown file with optional YAML front matter into dst, and returns the body. The front matter is decoded strictly, so a misspelt or
// misplaced key is an error rather than a setting silently ignored; a missing file is not an error (it yields an empty body). Front matter that is opened
// with `---` and never closed is an error too, since its settings would otherwise be ignored and shown as page text; empty front matter is just left out.
func readMarkdown(path string, dst any) (string, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	text := string(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	m := frontMatter.FindStringSubmatch(text)
	if m == nil {
		if loc := emptyMatter.FindStringIndex(text); loc != nil {
			return text[loc[1]:], nil
		}
		if opensMatter.MatchString(text) {
			return text, fmt.Errorf("front matter: opens with --- but has no closing --- line")
		}
		return text, nil
	}
	dec := yaml.NewDecoder(strings.NewReader(m[1]))
	dec.KnownFields(true)
	if err := dec.Decode(dst); err != nil && err != io.EOF {
		return m[2], fmt.Errorf("front matter: %w", err)
	}
	return m[2], nil
}

func RenderMarkdown(src string, stripTitle bool) template.HTML {
	if stripTitle {
		src = leadingTitle.ReplaceAllString(src, "")
	}
	if strings.TrimSpace(src) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return ""
	}
	// External links (MekBay etc.) open in a new tab.
	out := externalLink.ReplaceAllString(buf.String(), `<a href="$1" target="_blank" rel="noopener noreferrer"`)
	return template.HTML(catalog.AnnotateUnitLinks(out)) // a link to a unit's MekBay page carries the unit's details for its hover card (catalog/links.go)
}

// Campaigns lists every campaign, sorted by folder name.
func (l Library) Campaigns() ([]*Campaign, error) {
	entries, err := os.ReadDir(l.Root)
	if err != nil {
		return nil, err
	}
	var out []*Campaign
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if c, ok := l.load(e.Name()); ok {
			out = append(out, c)
		}
	}
	return out, nil
}

// Campaign finds a campaign by its URL slug (lowercased folder name).
func (l Library) Campaign(slug string) (*Campaign, bool) {
	entries, err := os.ReadDir(l.Root)
	if err != nil {
		return nil, false
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && strings.ToLower(e.Name()) == slug {
			return l.load(e.Name()) // only this campaign is read, not every one
		}
	}
	return nil, false
}

func (l Library) load(name string) (*Campaign, bool) {
	dir := filepath.Join(l.Root, name)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	c := &Campaign{Slug: strings.ToLower(name), Label: humanize(name), Dir: dir}
	c.Base = c.Home() + "preview/"
	problem := func(file string, err error) {
		if err != nil {
			c.Problems = append(c.Problems, file+": "+err.Error())
		}
	}
	var meta introMeta
	intro, err := readMarkdown(filepath.Join(dir, "Intro.md"), &meta)
	problem("Intro.md", err)
	c.applyIntro(meta)
	if t := strings.TrimSpace(meta.Title); t != "" { // a name the folder's can't spell, e.g. "Hot Spots: Draconis Reach"
		c.Label = t
	}
	// Only a file directly in images/ is served (see the site's campaign image route), so that is all an icon or a banner may be.
	campaignFile := func(field, value, example string) string {
		if value == "" {
			return ""
		}
		base := filepath.Base(value)
		if filepath.ToSlash(value) != "images/"+base {
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: %s %q must be a file in the campaign's images/ folder, e.g. %s", field, value, example))
			return ""
		}
		if _, err := os.Stat(filepath.Join(dir, "images", base)); err != nil {
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: %s %q is not in the campaign's folder", field, value))
			return ""
		}
		return base
	}
	c.Icon = campaignFile("icon", meta.Icon, "images/icon.webp")
	c.Image = campaignFile("image", meta.Image, "images/banner.png")
	for region, file := range meta.RegionBanners {
		name, ok := c.StartRegion(region)
		if !ok {
			c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: region_banners names %q, not one of start_regions", region))
			continue
		}
		if base := campaignFile("region_banners "+name, file, "images/hinterlands-banner.jpg"); base != "" {
			if c.RegionBanners == nil {
				c.RegionBanners = map[string]string{}
			}
			c.RegionBanners[name] = base
		}
	}
	for _, e := range entries {
		m := scenarioDir.FindStringSubmatch(e.Name())
		if !e.IsDir() || m == nil {
			continue
		}
		sdir := filepath.Join(dir, e.Name())
		var setup setupMeta
		setupBody, err := readMarkdown(filepath.Join(sdir, "Setup.md"), &setup)
		problem(e.Name()+"/Setup.md", err)
		setupBody, briefing := splitSection(leadingTitle.ReplaceAllString(setupBody, ""), "Briefing")
		setupBody, waypoints := splitWaypoints(setupBody)
		var outcome outcomeMeta
		outcomeBody, err := readMarkdown(filepath.Join(sdir, "Outcome.md"), &outcome)
		problem(e.Name()+"/Outcome.md", err)
		outcomeBody, aftermath := splitSection(outcomeBody, "Aftermath")
		outcomeBody, nextSteps := splitSection(outcomeBody, "Next Steps")
		s := Scenario{
			Dir:               sdir,
			Slug:              strings.ToLower(e.Name()),
			ID:                setup.ID,
			Number:            m[1],
			Title:             setup.Title,
			Map:               setup.Map,
			Planet:            setup.Planet,
			Images:            setup.Images,
			Readout:           readoutRows(setup.Readout),
			ReadoutTitle:      setup.ReadoutTitle,
			Waypoints:         waypoints,
			Forces:            forceFiles(setup.Forces),
			Allies:            setup.Allies,
			BVLimit:           setup.BVLimit,
			ProvidedUnits:     setup.Provided,
			ProvidedSwaps:     setup.Swaps,
			UnitLimit:         setup.UnitLimit,
			PilotsRequired:    setup.PilotsReq,
			ChoosesCommander:  setup.Commander == nil || *setup.Commander,
			Next:              outcome.DefaultNext,
			OutcomeInputs:     outcome.Inputs,
			OutcomeObjectives: outcome.Objectives,
			OutcomePilotSP:    outcome.PilotSP,
			OutcomeRules:      outcome.Outcomes,
			MVPSP:             c.MVPSP,
			Branches:          lowerAll(outcome.Branches),
			branchesListed:    outcome.Branches != nil,
			BriefingHTML:      renderBriefing(briefing),
			SetupHTML:         forceUnitLists(RenderMarkdown(setupBody, false)),
			OutcomeHTML:       RenderMarkdown(outcomeBody, true),
			AftermathHTML:     renderBriefing(aftermath),
			Aftermath:         outcome.Aftermath,
			NextStepsHTML:     RenderMarkdown(nextSteps, false),
		}
		if outcome.MVPSP != nil {
			s.MVPSP = *outcome.MVPSP
		}
		// The scenario's ID is its folder name, lowercased, whatever the files say: battles are keyed by ID and everything else by slug, and a Setup.md
		// copied from another scenario with its old id would otherwise be taken for that scenario. An id that disagrees is a campaign problem.
		if setup.ID != "" && setup.ID != s.Slug {
			c.Problems = append(c.Problems, fmt.Sprintf("%s/Setup.md: id %q must be the folder's name in lowercase, %q", s.Slug, setup.ID, s.Slug))
		}
		if outcome.ID != "" && outcome.ID != s.Slug {
			c.Problems = append(c.Problems, fmt.Sprintf("%s/Outcome.md: id %q must be the folder's name in lowercase, %q", s.Slug, outcome.ID, s.Slug))
		}
		s.ID = s.Slug
		if s.ReadoutTitle == "" {
			s.ReadoutTitle = "Planetary survey"
		}
		if s.ProvidedSwaps && len(s.ProvidedUnits) == 0 {
			c.Problems = append(c.Problems, s.Slug+"/Setup.md: provided_swaps needs provided_units (there are no provided mechs to reconfigure)")
		}
		s.CompileOutcomes()
		for _, p := range append(forceProblems(sdir, setup.Forces), s.loadAllies()...) {
			c.Problems = append(c.Problems, s.Slug+"/Setup.md: "+p)
		}
		if err := s.compileAftermath(); err != nil {
			c.Problems = append(c.Problems, s.Slug+"/Outcome.md: "+err.Error())
		}
		if s.Title == "" {
			s.Title = humanize(e.Name())
		}
		c.Scenarios = append(c.Scenarios, s)
	}
	if len(c.Scenarios) == 0 && !c.HotSpots() { // a narrative campaign is its scenarios; a Hot Spots command needs none
		return nil, false
	}
	sort.Slice(c.Scenarios, func(i, j int) bool { return c.Scenarios[i].Slug < c.Scenarios[j].Slug })
	c.resolveBranches()
	c.IntroTag, intro = splitLeadingHeading(intro)
	c.IntroHTML = renderBriefing(intro)
	c.loadKeywords(dir)
	c.loadNames(dir)
	c.loadHotSpots(dir)
	c.loadMarkets(dir)
	c.loadComplications(dir)
	c.loadTrackRules(dir)
	c.checkGrants()
	c.checkPromotions()
	c.checkScenarios()
	return c, true
}

// applyIntro takes the campaign-wide settings from Intro.md.
func (c *Campaign) applyIntro(meta introMeta) {
	c.MinPlayers, c.MaxPlayers = meta.MinPlayers, meta.MaxPlayers
	c.StartingNamedPilots, c.StartingPilotSP, c.StartingBV = meta.StartingNamedPilots, meta.StartingPilotSP, meta.StartingBV
	c.StartingMinMechs = meta.StartingMinMechs
	c.StartingWarchest = meta.StartingWarchest
	c.StartingMaxMechs = meta.StartingMaxMechs
	c.RecruitPilotSP = meta.StartingPilotSP
	if meta.RecruitPilotSP != nil {
		c.RecruitPilotSP = *meta.RecruitPilotSP
	}
	c.MaxNamedPilots, c.RecruitCost = meta.MaxNamedPilots, meta.RecruitCost
	c.AvailabilityFaction, c.AvailabilityEra = meta.AvailabilityFaction, meta.AvailabilityEra
	c.applyKind(meta)
	c.Faction = meta.Faction
	if c.Ranks = meta.Ranks; len(c.Ranks) == 0 {
		c.Ranks = pilot.FactionRanks(meta.Faction)
	}
	if c.recruitRank = strings.TrimSpace(meta.RecruitRank); c.recruitRank != "" && pilot.RankIndex(c.Ranks, c.recruitRank) < 0 {
		c.Problems = append(c.Problems, fmt.Sprintf("Intro.md: recruit_rank %q is not one of the campaign's ranks", c.recruitRank))
		c.recruitRank = ""
	}
	c.MissionTerm = strings.TrimSpace(meta.MissionTerm)
	if c.MissionTerm == "" {
		c.MissionTerm = "Scenario"
	}
	c.MVPSP = meta.MVPSP
}

// checkScenarios reports what is wrong with the scenarios as a whole: an outcome engine that doesn't compile, a link to a MekBay unit the catalog
// doesn't know, and a branch to a scenario that doesn't exist.
func (c *Campaign) checkScenarios() {
	for _, sc := range c.Scenarios {
		if sc.OutcomeError != "" {
			c.Problems = append(c.Problems, sc.Slug+"/Outcome.md: "+sc.OutcomeError)
		}
		for _, id := range catalog.UnknownUnitLinks(string(sc.BriefingHTML) + string(sc.SetupHTML)) {
			c.Problems = append(c.Problems, fmt.Sprintf("%s/Setup.md: links to the MekBay unit %q, which is not in the unit catalog", sc.Slug, id))
		}
		for _, b := range sc.Branches {
			if _, ok := c.Scenario(b); !ok {
				c.Problems = append(c.Problems, fmt.Sprintf("%s/Outcome.md: branches to %q, which is not a scenario of this campaign", sc.Slug, b))
			}
		}
	}
}

// RecruitRank is the rank a pilot recruited after the start joins at: the campaign's recruit_rank, else its lowest rank ("" when it has no ranks).
func (c *Campaign) RecruitRank() string {
	if c.recruitRank != "" {
		return c.recruitRank
	}
	return c.FirstRank()
}

// FirstRank is the rank every named pilot starts at: the lowest of the campaign's ranks ("" when the campaign has none).
func (c *Campaign) FirstRank() string {
	if len(c.Ranks) == 0 {
		return ""
	}
	return c.Ranks[0]
}

// MissionNumber is how the campaign names a scenario by number, e.g. "Scenario 001" (Intro.md mission_term, "Scenario" by default).
func (c *Campaign) MissionNumber(sc Scenario) string { return c.MissionTerm + " " + sc.Number }

// MissionName is a scenario's full name, e.g. "Scenario 001: Pyre Light".
func (c *Campaign) MissionName(sc Scenario) string { return c.MissionNumber(sc) + ": " + sc.Title }

var (
	nonSlug     = regexp.MustCompile(`[^a-z0-9]+`)
	redactables = []*regexp.Regexp{
		regexp.MustCompile(`(?s)(<p>)(.*?)(</p>)`),
		regexp.MustCompile(`(?s)(<li>)(.*?)(</li>)`),
		regexp.MustCompile(`(?s)(<t[dh](?:\s[^>]*)?>)(.*?)(</t[dh]>)`),
	}
)

// splitWaypoints removes the `## Objectives` section from a Setup.md body and returns the rest of the body plus
// one Waypoint per `### ` heading inside that section. Text between the section heading and the first
// waypoint is dropped.
func splitWaypoints(body string) (rest string, wps []Waypoint) {
	var keep, cur []string
	var name string
	inSection := false
	flush := func() {
		if name == "" {
			return
		}
		wps = append(wps, Waypoint{
			Name: name,
			ID:   strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-"),
			HTML: redactable(RenderMarkdown(strings.Join(cur, "\n"), false)),
		})
		name, cur = "", nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		switch {
		case strings.TrimSpace(line) == "## Objectives":
			inSection = true
		case inSection && strings.HasPrefix(line, "## "):
			flush()
			inSection = false
			keep = append(keep, line)
		case inSection && strings.HasPrefix(line, "### "):
			flush()
			name = strings.TrimSpace(strings.TrimPrefix(line, "### "))
		case inSection && name != "":
			cur = append(cur, line)
		case inSection:
			// intro text before the first waypoint is dropped
		default:
			keep = append(keep, line)
		}
	}
	flush()
	return strings.Join(keep, "\n"), wps
}

// redactable wraps the text of each paragraph, list item and table cell in a span the stylesheet can black
// out line by line, like a redacted document.
func redactable(html template.HTML) template.HTML {
	out := string(html)
	for _, re := range redactables {
		out = re.ReplaceAllString(out, `${1}<span class="redact">${2}</span>${3}`)
	}
	return template.HTML(out)
}

// readoutRows turns the front matter `readout` list (each item a single `Label: value` pair) into rows,
// keeping the file's order.
func readoutRows(items []map[string]string) []ReadoutRow {
	var out []ReadoutRow
	for _, item := range items {
		for label, value := range item {
			out = append(out, ReadoutRow{Label: label, Value: value})
		}
	}
	return out
}

// forceFiles turns the front matter `forces` map (opfor1: OpFor1.mul) into an ordered list: the opforN keys by number (opfor2 before opfor10), then any
// other key by name. Only plain file names are kept, so a scenario can't point downloads outside its folder (forceProblems reports the ones left out).
func forceFiles(m map[string]string) []ForceFile {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := opforKey.FindStringSubmatch(keys[i]), opforKey.FindStringSubmatch(keys[j])
		if a == nil || b == nil {
			if (a == nil) != (b == nil) {
				return a != nil
			}
			return keys[i] < keys[j]
		}
		x, _ := strconv.Atoi(a[1])
		y, _ := strconv.Atoi(b[1])
		if x != y {
			return x < y
		}
		return keys[i] < keys[j]
	})
	var out []ForceFile
	for _, k := range keys {
		file := m[k]
		if file == "" || file != filepath.Base(file) {
			continue
		}
		label := k
		if g := opforKey.FindStringSubmatch(k); g != nil {
			label = "OpFor " + g[1]
		}
		out = append(out, ForceFile{Label: label, File: file})
	}
	return out
}

// splitSection takes the `## <heading>` section (up to the next `#` or `##` heading) out of a body and returns the rest and the section's text without its
// heading: Setup.md's `## Briefing` (the in-world fluff), Outcome.md's `## Aftermath` and `## Next Steps`. A body with no such section is returned whole, with
// an empty section.
func splitSection(body, heading string) (rest, section string) {
	var keep, lines []string
	in, found := false, false
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		switch {
		case !found && strings.EqualFold(strings.TrimSpace(line), "## "+heading):
			in, found = true, true
		case in && (strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ")):
			in = false
			keep = append(keep, line)
		case in:
			lines = append(lines, line)
		default:
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n"), strings.TrimSpace(strings.Join(lines, "\n"))
}

// leadingHeading matches a body's first line when it is a `## ` heading.
var leadingHeading = regexp.MustCompile(`\A\s*##\s+(.*?)\s*\r?\n`)

// splitLeadingHeading takes a leading `## ` heading off a body and returns its text and the rest.
func splitLeadingHeading(body string) (heading, rest string) {
	m := leadingHeading.FindStringSubmatchIndex(body)
	if m == nil {
		return "", body
	}
	return body[m[2]:m[3]], body[m[1]:]
}

// briefingQuote matches a blockquote in rendered briefing HTML (goldmark puts each tag on its own line).
var briefingQuote = regexp.MustCompile(`(?s)<blockquote>.*?</blockquote>`)

// renderBriefing renders the fluff. A blockquote in it is a pull quote (the stylesheet adds the quotation
// marks), and a paragraph inside the quote that opens with an em dash, or with "--" (easier to type; it
// becomes an em dash), is its attribution.
func renderBriefing(src string) template.HTML {
	html := briefingQuote.ReplaceAllStringFunc(string(RenderMarkdown(src, false)), func(q string) string {
		q = strings.ReplaceAll(q, "<p>-- ", "<p>— ")
		return strings.ReplaceAll(q, "<p>—", `<p class="cite">—`)
	})
	return template.HTML(html)
}

// StartingWarchestText is the starting warchest with a thousands separator, e.g. "4,500".
func (c *Campaign) StartingWarchestText() string { return format.Commas(c.StartingWarchest) }

// StartingBVText is the starting BV with a thousands separator, e.g. "6,000".
func (c *Campaign) StartingBVText() string { return format.Commas(c.StartingBV) }
