package aces

import (
	"bytes"
	"embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/catalog"
	"gopkg.in/yaml.v3"
)

// A campaign book's path (books/<campaign>.yaml): what a campaign coded on the site (Scouring Sands) plays through, as Classic campaigns play their scenarios.
// A campaign without a book (Custom) is free-form: its sorties are whatever the players log. So is a force of a coded campaign made before its book
// was (aces_forces.book empty: Snowblind forces from before its book).

// Book is a coded campaign's path.
type Book struct {
	ID               string    `yaml:"id"`
	Theater          string    `yaml:"theater"`
	Opponent         string    `yaml:"opponent"`
	StartingWarchest int       `yaml:"starting_warchest"`
	Keywords         []Keyword `yaml:"keywords"`
	Openings         []Branch  `yaml:"openings"` // how the campaign starts: the sorties a new force may play first
	Sorties          []Sortie  `yaml:"sorties"`  // in the order they are played (increasing IDs)
	// Purchases is the book's Unit Availability list (Snowblind p.24): the units its theater offers for SP, by MekBay name, in the book's order. A force may
	// choose to buy only from it (aces_forces.book_list); the book adds it to the usual force rules, so by default it limits nothing.
	Purchases []string `yaml:"purchases"`
}

// OnList says whether a unit (its MekBay name) is on the book's purchase list.
func (b *Book) OnList(name string) bool { return slices.Contains(b.Purchases, name) }

// Keyword is a story keyword a sortie grants (by ID, lowercase snake_case; players see its name). A counted one (Snowblind's JOINER, DENIER, PIRATE-HUNTER,
// GUARDIAN) is granted with a number, "joiner-2", and the numbers a force gains add up: a branch tests their total, "joiner-5" meaning 5 or more.
type Keyword struct {
	ID      string `yaml:"id"`
	Name    string `yaml:"name"`
	Counted bool   `yaml:"counted"`
}

// KeywordRef splits a keyword as a book names it in a grant or a condition: "joiner-2" is joiner, 2; a plain "safe" is safe, 1.
func KeywordRef(ref string) (id string, n int) {
	if i := strings.LastIndexByte(ref, '-'); i > 0 {
		if v, err := strconv.Atoi(ref[i+1:]); err == nil && v > 0 {
			return ref[:i], v
		}
	}
	return ref, 1
}

// Held is the keywords a force holds, by ID, each with its count: 1 for a plain keyword, the sum of what it gained for a counted one.
type Held map[string]int

// Add records a grant ("safe", "joiner-2").
func (h Held) Add(grant string) {
	id, n := KeywordRef(grant)
	h[id] += n
}

// Has says whether a condition holds: "safe" is held, "joiner-5" is held 5 or more times.
func (h Held) Has(cond string) bool {
	id, n := KeywordRef(cond)
	return h[id] >= n
}

// Sortie is one of a book's sorties.
type Sortie struct {
	ID         string   `yaml:"id"` // its number in the book, two digits as the books print it ("04")
	Title      string   `yaml:"title"`
	ForcePV    int      `yaml:"force_pv"`     // the force the book lets the players field, before their Player Force PV %
	PilotSPCap int      `yaml:"pilot_sp_cap"` // the most SP a named pilot can earn on it
	Finale     bool     `yaml:"finale"`       // it ends the campaign (the epilogue follows)
	Grants     []string `yaml:"grants"`       // keywords completing it grants
	// Outcomes are keywords of which completing it records the one that happened (010: Duel, Escape or Overpower), for branches that test them. They are
	// not objectives and earn nothing.
	Outcomes   []string    `yaml:"outcomes"`
	Objectives []Objective `yaml:"objectives"`
	Branches   []Branch    `yaml:"branches"` // where it can lead
	// OpFor is the opposing force the book sets for it, built in MekBay as the operation's enemy force when the sortie starts (nil: the players run the
	// opposition from the book's cards themselves). OpFor2 is a second opposing force with its own Command deck (Snowblind 05, 18), built into the same enemy
	// force as groups of its own; Allies a force on the players' side that the Aces deck runs (Snowblind 04's convoy), built as a friendly force of its own.
	OpFor  *OpFor `yaml:"opfor"`
	OpFor2 *OpFor `yaml:"opfor2"`
	Allies *OpFor `yaml:"allies"`
	// Recon are the Reconnaissance options its intro offers, chosen when it starts; Results are what its outcome text rewards beyond the objectives (a
	// waypoint's SP, a keyword for a condition), ticked when it is completed.
	Recon   []Recon  `yaml:"recon"`
	Results []Result `yaml:"results"`
	// ReconOne: exactly one Reconnaissance option must be taken (Snowblind 05: "Perform only one").
	ReconOne bool `yaml:"recon_one"`
	// Corrections are where the site departs from the printed book because its own numbers can't work (Snowblind 08), told to the players.
	Corrections []Correction `yaml:"corrections"`
}

// Correction is a fix of ours to a sortie as the book prints it: the keyword it grants (one of its Grants) or the sortie a branch leads to that was
// corrected, which is marked with an asterisk, and the footnote that explains it.
type Correction struct {
	Grant  string `yaml:"grant"`
	Branch string `yaml:"branch"`
	Text   string `yaml:"text"`
}

// Recon is a Reconnaissance option: its SP cost (each time, up to Max times; 1 when not given), the keywords one of which it needs (none: always
// offered), the waypoint it has the players read, and the keywords it grants when the sortie is completed. Cheaper lowers its cost for a force holding a
// keyword (Snowblind 14-Z with SAFE).
type Recon struct {
	Label    string   `yaml:"label"`
	SP       int      `yaml:"sp"`
	Max      int      `yaml:"max"`
	Requires []string `yaml:"requires"`
	Read     string   `yaml:"read"`
	Grants   []string `yaml:"grants"`
	Cheaper  *struct {
		With string `yaml:"with"`
		By   int    `yaml:"by"`
	} `yaml:"cheaper"`
	// Primary is the objective (by label) taking the option makes the primary (Snowblind 05-W..Z): Complete sortie starts with it ticked.
	Primary string `yaml:"primary"`
	// Units are units it gives the players for the sortie, under their control and outside their PV (Snowblind 17-X's Elementals): built with the
	// sortie's allies in MekBay. Removes are opposing units it takes out of the battle (18-W's Manticore): left out of the MekBay OpFor.
	Units   []OpForUnit `yaml:"units"`
	Removes []OpForUnit `yaml:"removes"`
	// With removes more for a force holding a keyword (18-W: the LRM Carrier too with Pirate-Hunter 3 or more).
	With *struct {
		Keyword string      `yaml:"keyword"`
		Removes []OpForUnit `yaml:"removes"`
	} `yaml:"with"`
	// NeedsSpecial is an Alpha Strike special a unit the players deploy must have when the option is taken (Snowblind 12-Z: RCN).
	NeedsSpecial string `yaml:"needs_special"`
	// Damages are opposing units that start the sortie damaged (18-Y: the Fire Moth G's Weapon Hit), each the first line fielding that unit.
	Damages []OpForUnit `yaml:"damages"`
	// SidesWith makes one of the opposing forces ("opfor" or "opfor2") the players' allies (05-W: the Deniers): built on their side in MekBay.
	SidesWith string `yaml:"sides_with"`
	// After is another of the sortie's options (by label, listed before it) this one adds to, and can't be taken without (19-Z's two more cards).
	After string `yaml:"after"`
}

// Offered says whether the option is open to a force holding these keywords.
func (r Recon) Offered(held Held) bool {
	if len(r.Requires) == 0 {
		return true
	}
	return slices.ContainsFunc(r.Requires, held.Has)
}

// Cost is what the option costs a force holding these keywords, each time.
func (r Recon) Cost(held Held) int {
	if r.Cheaper != nil && held.Has(r.Cheaper.With) {
		return max(0, r.SP-r.Cheaper.By)
	}
	return r.SP
}

// Result is something a sortie's outcome text rewards beyond its objectives, ticked by the players when it happened: SP (the sortie log's other objectives
// line) and keywords.
type Result struct {
	Label  string   `yaml:"label"`
	SP     int      `yaml:"sp"`
	Grants []string `yaml:"grants"`
	// Salvage is a unit (its MekBay name) the players may claim (Snowblind 18-S: the Bearslayer's Kingfisher D, if its Check Casualties roll leaves it):
	// it joins the roster, and its repairs as a destroyed unit are paid on the sortie's log.
	Salvage string `yaml:"salvage"`
	// After is the Reconnaissance option (by label) it can only follow from (17-V: only the scouts sent out can be rescued).
	After string `yaml:"after"`
}

// AfterMet says whether what an option or result comes after (its After, "" for nothing) is among the Reconnaissance options taken (index -> times).
func (s Sortie) AfterMet(after string, taken map[int]int) bool {
	return after == "" || taken[s.reconIndex(after)] > 0
}

// reconIndex is the index of the Reconnaissance option with this label, -1 when it has none.
func (s Sortie) reconIndex(label string) int {
	return slices.IndexFunc(s.Recon, func(r Recon) bool { return r.Label == label })
}

// AfterIndex is the index of the option this one comes after, -1 for none.
func (s Sortie) AfterIndex(r Recon) int {
	if r.After == "" {
		return -1
	}
	return s.reconIndex(r.After)
}

// Primaries are the indexes of its primary objectives: those marked primary (alternatives, of which one is met), else the first.
func (s Sortie) Primaries() []int {
	var out []int
	for i, o := range s.Objectives {
		if o.Primary {
			out = append(out, i)
		}
	}
	if out == nil && len(s.Objectives) > 0 {
		out = []int{0}
	}
	return out
}

// Forces are its OpFor, second OpFor and allies, those it has.
func (s Sortie) Forces() []*OpFor {
	var out []*OpFor
	for _, o := range []*OpFor{s.OpFor, s.OpFor2, s.Allies} {
		if o != nil {
			out = append(out, o)
		}
	}
	return out
}

// OpFor is a sortie's opposing force as its book entry gives it: its name (e.g. "Probe"), the PV the book prints (at the units' Skills), the Aces Command
// deck and its starting card, its units, and the units that join only if the players hold (or lack) a keyword.
type OpFor struct {
	Name         string        `yaml:"name"`
	PV           int           `yaml:"pv"`
	CommandDeck  string        `yaml:"command_deck"`
	StartingCard string        `yaml:"starting_card"`
	Units        []OpForUnit   `yaml:"units"`
	Keyword      *OpForKeyword `yaml:"keyword"`
}

// OpForKeyword is a sortie's OpFor units that join only if the players have (If "have") or lack (If "lack") a keyword; with TakesCommand, the force's
// commander is among them instead of its own.
type OpForKeyword struct {
	Keyword      string      `yaml:"keyword"`
	If           string      `yaml:"if"`
	TakesCommand bool        `yaml:"takes_command"`
	Units        []OpForUnit `yaml:"units"`
}

// Applies says whether the keyword's units join, for a force holding these keywords.
func (k OpForKeyword) Applies(held Held) bool { return held.Has(k.Keyword) == (k.If == "have") }

// OpForUnit is one line of a sortie's opposing force: a unit by its MekBay catalog name (data/units.json's name, e.g. BMKoshi_E), the Alpha Strike Skill of
// its crew (DefaultOpForSkill when not given; 0 is the best), an optional pilot (a named enemy), how many of it (1 when not given), the Aces AI deck it draws
// from (e.g. "Skirmisher[JMPS]"; none for an emplacement), whether it is the force's commander, and how it comes onto the table (Deploy).
type OpForUnit struct {
	Unit      string `yaml:"unit"`
	Skill     *int   `yaml:"skill"`
	Pilot     string `yaml:"pilot"`
	Count     int    `yaml:"count"`
	Deck      string `yaml:"deck"`
	Commander bool   `yaml:"commander"`
	Deploy    string `yaml:"deploy"`
	// Starting damage (a Reconnaissance option's damages: Snowblind 18-Y): armor points lost and critical hits by MekBay's key (CritKeys), built into the
	// unit in MekBay as already taken.
	ArmorLost int      `yaml:"armor_lost"`
	Crits     []string `yaml:"crits"`
}

// CritKeys are the Alpha Strike critical hits a book may name, by MekBay's keys (its record sheet's rows).
var CritKeys = []string{"engine", "fire-control", "mp", "weapons", "crew"}

// How an OpFor unit comes onto the table (OpForUnit.Deploy): placed as the book's map shows ("" means this), entering later, held in reserve, or by the
// sortie's special rules. Each is a group of its own in MekBay's OpFor force, named by OpForGroup.
const (
	DeployShown   = "shown"
	DeployEnters  = "enters"
	DeployReserve = "reserve"
	DeploySpecial = "special"
)

// OpForDeploys are the deployments in the order the OpFor's groups are built and listed.
var OpForDeploys = []string{DeployShown, DeployEnters, DeployReserve, DeploySpecial}

// OpForGroup names an OpFor deployment's group in MekBay and on the sortie page.
func OpForGroup(deploy string) string {
	switch deploy {
	case DeployEnters:
		return "Entering"
	case DeployReserve:
		return "Reserve"
	case DeploySpecial:
		return "Special"
	}
	return "OpFor"
}

// DeployOf is the unit's deployment ("" read as shown).
func (u OpForUnit) DeployOf() string {
	if u.Deploy == "" {
		return DeployShown
	}
	return u.Deploy
}

// Units are the OpFor's units for a force holding these keywords: its own, plus its keyword's when they apply (who then hold the command if the book says so).
func (o *OpFor) UnitsFor(held Held) []OpForUnit {
	if o == nil {
		return nil
	}
	if o.Keyword == nil || !o.Keyword.Applies(held) {
		return o.Units
	}
	out := slices.Clone(o.Units)
	if o.Keyword.TakesCommand {
		for i := range out {
			out[i].Commander = false
		}
	}
	return append(out, o.Keyword.Units...)
}

// DefaultOpForSkill is an OpFor crew's Skill when the book doesn't give one.
const DefaultOpForSkill = 4

// SkillOrDefault is the unit's crew Skill.
func (u OpForUnit) SkillOrDefault() int {
	if u.Skill == nil {
		return DefaultOpForSkill
	}
	return *u.Skill
}

// Objective is one of a sortie's objectives: the SP meeting it earns, and the keywords it grants. Primary marks a primary objective (see
// Sortie.Primaries). Each adds SP for every one of something the players count ("150 SP for each convoy vehicle with no structure damage", or a negative
// SP for "minus 100 SP for each destroyed building"); what it earns is never below 0 unless Negative (Snowblind 08's secondary).
type Objective struct {
	Label    string   `yaml:"label"`
	SP       int      `yaml:"sp"`
	Grants   []string `yaml:"grants"`
	Primary  bool     `yaml:"primary"`
	Negative bool     `yaml:"negative"`
	// Hidden: an objective only a waypoint reveals (Snowblind 04-N's Capture the Convoy), left off the sortie's page until it is completed.
	Hidden bool `yaml:"hidden"`
	// NotWith is another of the sortie's objectives (by label) that removes this one: the two can't both be met (Snowblind 04-N removes Smooth Ride).
	NotWith string `yaml:"not_with"`
	// NeedsCount: it is only met with at least one of what it counts (Snowblind 04's Smooth Ride, whose keyword takes a vehicle brought through).
	NeedsCount bool `yaml:"needs_count"`
	// MaxCount is the most of what it counts there can be (Snowblind 05's eight supplies; none when 0). Limits lowers other objectives' while this one is met,
	// by label (05: supporting one side leaves one opposing force for Show of Force). See Sortie.CountLimit.
	MaxCount int            `yaml:"max_count"`
	Limits   map[string]int `yaml:"limits"`
	// FailsAt: with that many of what it counts, the sortie fails (Snowblind 06: 8 destroyed buildings). FailNote says how else it fails, for the players
	// (15: "The sortie is a failure if the Viking IIC escapes").
	FailsAt  int    `yaml:"fails_at"`
	FailNote string `yaml:"fail_note"`
	Each     *struct {
		SP int    `yaml:"sp"`
		Of string `yaml:"of"`
	} `yaml:"each"`
	// SPFromBook: we don't have what it pays (Scouring Sands' data came without it), so the players enter the SP their book gives when they complete the
	// sortie. The SP entered takes the place of a count (Earned).
	SPFromBook bool `yaml:"sp_from_book"`
}

// Earned is the SP the objective earns when met, with count of what it counts (or, SPFromBook, the SP the players entered).
func (o Objective) Earned(count int) int {
	if o.SPFromBook {
		return count
	}
	sp := o.SP
	if o.Each != nil {
		sp += o.Each.SP * count
	}
	if sp < 0 && !o.Negative {
		return 0
	}
	return sp
}

// CountLimit is the most an objective (by index) can count with these objectives met; 0 when there is no limit.
func (s Sortie) CountLimit(i int, met map[int]bool) int {
	limit := s.Objectives[i].MaxCount
	for j, on := range met {
		if !on {
			continue
		}
		if n, ok := s.Objectives[j].Limits[s.Objectives[i].Label]; ok && (limit == 0 || n < limit) {
			limit = n
		}
	}
	return limit
}

// Branch is a way on: an opening, or what a sortie leads to. It is open only while the force holds Requires (when set) and doesn't hold Forbids (when set).
type Branch struct {
	Label    string `yaml:"label"`
	To       string `yaml:"to"`
	Requires string `yaml:"requires"`
	Forbids  string `yaml:"forbids"`
}

// Open says whether a branch is open to a force holding these keywords.
func (b Branch) Open(held Held) bool {
	return (b.Requires == "" || held.Has(b.Requires)) && (b.Forbids == "" || !held.Has(b.Forbids))
}

//go:embed books/*.yaml
var bookFiles embed.FS

// books are the coded campaigns' paths, by campaign ID, read (and checked) once.
var books = func() map[string]*Book {
	out := map[string]*Book{}
	entries, err := bookFiles.ReadDir("books")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		data, err := bookFiles.ReadFile("books/" + e.Name())
		if err != nil {
			panic(err)
		}
		b, err := parseBook(data)
		if err != nil {
			panic(fmt.Sprintf("books/%s: %v", e.Name(), err))
		}
		out[b.ID] = b
	}
	return out
}()

// BookIDs are the coded campaigns, sorted.
func BookIDs() []string {
	out := make([]string, 0, len(books))
	for id := range books {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// BookFor is a campaign's book; ok is false for a free-form campaign.
func BookFor(campaign string) (*Book, bool) {
	b, ok := books[campaign]
	return b, ok
}

// parseBook reads a book strictly (an unknown field is an error) and checks it: sorties numbered in increasing order, every branch to a later sortie that
// exists, every keyword granted or tested registered, and every keyword a branch tests granted somewhere.
func parseBook(data []byte) (*Book, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var b Book
	if err := dec.Decode(&b); err != nil {
		return nil, err
	}
	if b.ID == "" || len(b.Sorties) == 0 || len(b.Openings) == 0 {
		return nil, fmt.Errorf("a book needs an id, openings and sorties")
	}
	seen := map[string]bool{}
	for _, name := range b.Purchases {
		u, ok := catalog.ByName(name)
		if !ok || !Buyable(u) || seen[name] {
			return nil, fmt.Errorf("purchase list: %q is not a unit an Aces force can buy (use its MekBay name, once)", name)
		}
		seen[name] = true
	}
	known := map[string]Keyword{}
	for _, k := range b.Keywords {
		if _, dup := known[k.ID]; k.ID == "" || k.Name == "" || dup || strings.Contains(k.ID, "-") {
			return nil, fmt.Errorf("keyword %q: each needs a unique id (no hyphen) and a name", k.ID)
		}
		known[k.ID] = k
	}
	// ref checks a grant or condition: a registered keyword, with a number if and only if it is counted ("joiner-2", "safe").
	ref := func(where, verb, r string) error {
		id, _ := KeywordRef(r)
		k, ok := known[id]
		if !ok {
			return fmt.Errorf("%s %s %q, which isn't a registered keyword", where, verb, r)
		}
		if k.Counted == (id == r) {
			return fmt.Errorf("%s %s %q: a counted keyword takes a number (%s-2), any other none", where, verb, r, id)
		}
		return nil
	}
	index := map[string]int{}
	for i, s := range b.Sorties {
		if s.ID == "" || s.Title == "" || s.ForcePV <= 0 {
			return nil, fmt.Errorf("sortie %d: needs an id, a title and a force PV", i+1)
		}
		if i > 0 && s.ID <= b.Sorties[i-1].ID {
			return nil, fmt.Errorf("sortie %s: sorties go in increasing order", s.ID)
		}
		index[s.ID] = i
	}
	granted := map[string]bool{}
	grant := func(where string, ks []string) error {
		for _, k := range ks {
			if err := ref(where, "grants", k); err != nil {
				return err
			}
			id, _ := KeywordRef(k)
			granted[id] = true
		}
		return nil
	}
	tested := map[string]string{}
	test := func(where string, ks ...string) error {
		for _, k := range ks {
			if k == "" {
				continue
			}
			if err := ref(where, "tests", k); err != nil {
				return err
			}
			id, _ := KeywordRef(k)
			tested[id] = where
		}
		return nil
	}
	branches := func(where string, after int, bs []Branch) error {
		for _, br := range bs {
			j, ok := index[br.To]
			if !ok || j <= after {
				return fmt.Errorf("%s leads to %q, which isn't a later sortie", where, br.To)
			}
			if err := test(where, br.Requires, br.Forbids); err != nil {
				return err
			}
		}
		return nil
	}
	if err := branches("the openings", -1, b.Openings); err != nil {
		return nil, err
	}
	for i := range b.Sorties {
		s := &b.Sorties[i]
		where := "sortie " + s.ID
		if err := grant(where, s.Grants); err != nil {
			return nil, err
		}
		if err := grant(where+" (outcomes)", s.Outcomes); err != nil {
			return nil, err
		}
		for _, o := range s.Objectives {
			if err := grant(where+" ("+o.Label+")", o.Grants); err != nil {
				return nil, err
			}
			if o.Label == "" || (o.Each != nil && (o.Each.Of == "" || o.Each.SP == 0)) {
				return nil, fmt.Errorf("%s: an objective needs a label, and its each an SP and what it counts", where)
			}
			if o.SPFromBook && (o.SP != 0 || o.Each != nil || o.FailsAt != 0) {
				return nil, fmt.Errorf("%s: %s takes its SP from the book, so it can't have an SP, an each or a failing count", where, o.Label)
			}
		}
		for _, o := range s.Objectives {
			if o.FailsAt < 0 || (o.FailsAt > 0 && o.Each == nil) {
				return nil, fmt.Errorf("%s: %s fails at a count, so it needs each", where, o.Label)
			}
			if o.NeedsCount && o.Each == nil {
				return nil, fmt.Errorf("%s: %s needs a count, so it needs each", where, o.Label)
			}
			if o.MaxCount < 0 || (o.MaxCount > 0 && o.Each == nil) {
				return nil, fmt.Errorf("%s: %s has a highest count, so it needs each", where, o.Label)
			}
			for label, n := range o.Limits {
				if n < 1 || label == o.Label || !slices.ContainsFunc(s.Objectives, func(x Objective) bool { return x.Label == label && x.Each != nil }) {
					return nil, fmt.Errorf("%s: %s limits %q to %d, which needs another objective that counts and at least 1", where, o.Label, label, n)
				}
			}
			if o.NotWith != "" && (o.NotWith == o.Label || !slices.ContainsFunc(s.Objectives, func(x Objective) bool { return x.Label == o.NotWith })) {
				return nil, fmt.Errorf("%s: %s is not with %q, which isn't another of its objectives", where, o.Label, o.NotWith)
			}
		}
		for _, r := range s.Results {
			if r.Salvage != "" {
				if _, ok := catalog.ByName(r.Salvage); !ok {
					return nil, fmt.Errorf("%s: salvage %q is not in the unit catalog", where, r.Salvage)
				}
			}
			if r.Label == "" || (r.SP == 0 && len(r.Grants) == 0 && r.Salvage == "") {
				return nil, fmt.Errorf("%s: a result needs a label and SP or keywords", where)
			}
			if r.After != "" && s.reconIndex(r.After) < 0 {
				return nil, fmt.Errorf("%s: %s comes after %q, which isn't one of its reconnaissance options", where, r.Label, r.After)
			}
			if err := grant(where+" ("+r.Label+")", r.Grants); err != nil {
				return nil, err
			}
		}
		for _, c := range s.Corrections {
			if c.Text == "" || (c.Grant == "") == (c.Branch == "") {
				return nil, fmt.Errorf("%s: a correction needs a text and the grant or the branch it corrects", where)
			}
			if c.Grant != "" && !slices.Contains(s.Grants, c.Grant) {
				return nil, fmt.Errorf("%s: a correction names %q, which it doesn't grant", where, c.Grant)
			}
			if c.Branch != "" && !slices.ContainsFunc(s.Branches, func(b Branch) bool { return b.To == c.Branch }) {
				return nil, fmt.Errorf("%s: a correction names sortie %q, which it doesn't lead to", where, c.Branch)
			}
		}
		for i, r := range s.Recon {
			if j := s.reconIndex(r.After); r.After != "" && (j < 0 || j >= i) {
				return nil, fmt.Errorf("%s: %s comes after %q, which isn't a reconnaissance option listed before it", where, r.Label, r.After)
			}
			if r.Label == "" || r.SP < 0 || r.Max < 0 || (r.Cheaper != nil && r.Cheaper.By <= 0) {
				return nil, fmt.Errorf("%s: a reconnaissance option needs a label, and its SP and max can't be negative", where)
			}
			if err := grant(where+" ("+r.Label+")", r.Grants); err != nil {
				return nil, err
			}
			if err := test(where+" ("+r.Label+")", r.Requires...); err != nil {
				return nil, err
			}
			if r.Cheaper != nil {
				if err := test(where+" ("+r.Label+")", r.Cheaper.With); err != nil {
					return nil, err
				}
			}
			if r.Primary != "" && !slices.ContainsFunc(s.Objectives, func(o Objective) bool { return o.Label == r.Primary && o.Primary }) {
				return nil, fmt.Errorf("%s: %s makes %q the primary, which isn't one of its primary objectives", where, r.Label, r.Primary)
			}
			if len(r.Units) > 0 {
				// The units' counts are filled in place: the slice is the book's.
				if err := checkOpFor(where+" ("+r.Label+")", &OpFor{Units: r.Units}, nil); err != nil {
					return nil, err
				}
			}
			removes := r.Removes
			if r.With != nil {
				if err := test(where+" ("+r.Label+")", r.With.Keyword); err != nil {
					return nil, err
				}
				removes = append(slices.Clone(removes), r.With.Removes...)
			}
			for _, u := range removes {
				have := 0
				for _, o := range []*OpFor{s.OpFor, s.OpFor2} {
					if o == nil {
						continue
					}
					for _, ou := range o.Units {
						if ou.Unit == u.Unit {
							have += max(1, ou.Count)
						}
					}
				}
				if have < max(1, u.Count) {
					return nil, fmt.Errorf("%s: %s removes %s, which the OpFor doesn't field that many of", where, r.Label, u.Unit)
				}
			}
		}
		for _, r := range s.Recon {
			if r.SidesWith != "" && !((r.SidesWith == "opfor" && s.OpFor != nil) || (r.SidesWith == "opfor2" && s.OpFor2 != nil)) {
				return nil, fmt.Errorf("%s: %s sides with %q, which isn't one of its opposing forces (opfor, opfor2)", where, r.Label, r.SidesWith)
			}
			for _, dm := range r.Damages {
				fielded := false
				for _, o := range []*OpFor{s.OpFor, s.OpFor2} {
					if o != nil && slices.ContainsFunc(o.Units, func(u OpForUnit) bool { return u.Unit == dm.Unit }) {
						fielded = true
					}
				}
				if !fielded || dm.ArmorLost < 0 || (dm.ArmorLost == 0 && len(dm.Crits) == 0) {
					return nil, fmt.Errorf("%s: %s damages %s, which its OpFor doesn't field, or by nothing", where, r.Label, dm.Unit)
				}
				for _, c := range dm.Crits {
					if !slices.Contains(CritKeys, c) {
						return nil, fmt.Errorf("%s: %s gives %s a %q critical hit (one of %v)", where, r.Label, dm.Unit, c, CritKeys)
					}
				}
			}
		}
		if s.ReconOne && len(s.Recon) < 2 {
			return nil, fmt.Errorf("%s: recon_one needs options to choose from", where)
		}
		if err := branches(where, i, s.Branches); err != nil {
			return nil, err
		}
		// An OpFor's keyword must be registered, but need not be granted anywhere yet (Scouring Sands' Early Warning and Sendoff).
		registered := func(where string, ks ...string) error { return ref(where, "tests", ks[0]) }
		for _, o := range s.Forces() {
			if err := checkOpFor(where, o, registered); err != nil {
				return nil, err
			}
		}
		if !s.Finale && len(s.Branches) == 0 {
			return nil, fmt.Errorf("%s leads nowhere and isn't a finale", where)
		}
	}
	for k, where := range tested {
		if !granted[k] {
			return nil, fmt.Errorf("%s tests %q, which no sortie or objective grants", where, k)
		}
	}
	return &b, nil
}

// checkOpFor checks one of a sortie's forces: units the catalog knows (so they can be built in MekBay and shown with their cards), a Skill from 0 to 8, at
// least one of each, a known deployment; its keyword registered, and "have" or "lack". It fills in each line's count.
func checkOpFor(where string, o *OpFor, test func(string, ...string) error) error {
	lines := []*OpForUnit{}
	for k := range o.Units {
		lines = append(lines, &o.Units[k])
	}
	if kw := o.Keyword; kw != nil {
		if (kw.If != "have" && kw.If != "lack") || len(kw.Units) == 0 {
			return fmt.Errorf("%s: the OpFor's keyword units need a keyword, if have or lack, and units", where)
		}
		if err := test(where+" (OpFor)", kw.Keyword); err != nil {
			return err
		}
		for k := range kw.Units {
			lines = append(lines, &kw.Units[k])
		}
	}
	if len(lines) == 0 {
		return fmt.Errorf("%s: an OpFor needs units", where)
	}
	for _, u := range lines {
		if _, ok := catalog.ByName(u.Unit); !ok {
			return fmt.Errorf("%s: OpFor unit %q is not in the unit catalog (use its MekBay name)", where, u.Unit)
		}
		if sk := u.SkillOrDefault(); sk < 0 || sk > 8 {
			return fmt.Errorf("%s: OpFor unit %s has Skill %d (0 to 8)", where, u.Unit, sk)
		}
		if u.Count < 0 || u.Count > 24 {
			return fmt.Errorf("%s: OpFor unit %s has count %d", where, u.Unit, u.Count)
		}
		if u.Count == 0 {
			u.Count = 1
		}
		if !slices.Contains(OpForDeploys, u.DeployOf()) {
			return fmt.Errorf("%s: OpFor unit %s deploys %q (shown, enters, reserve or special)", where, u.Unit, u.Deploy)
		}
	}
	return nil
}

// Sortie finds one of the book's sorties by its ID.
func (b *Book) Sortie(id string) (*Sortie, bool) {
	for i := range b.Sorties {
		if b.Sorties[i].ID == id {
			return &b.Sorties[i], true
		}
	}
	return nil, false
}

// KeywordName is a keyword's name as a grant or a condition names it ("Safe"; a counted one with its number, "Joiner-2"), or the reference itself for one
// the book doesn't register.
func (b *Book) KeywordName(ref string) string {
	if k, ok := b.keyword(ref); ok {
		if k.Counted {
			_, n := KeywordRef(ref)
			return k.Name + "-" + strconv.Itoa(n)
		}
		return k.Name
	}
	return ref
}

// keyword is the registered keyword a grant or condition names.
func (b *Book) keyword(ref string) (Keyword, bool) {
	id, _ := KeywordRef(ref)
	for _, k := range b.Keywords {
		if k.ID == id {
			return k, true
		}
	}
	return Keyword{}, false
}

// Counted says whether a grant or condition names a counted keyword.
func (b *Book) Counted(ref string) bool {
	k, ok := b.keyword(ref)
	return ok && k.Counted
}

// HeldNames are the keywords a force holds as players see them, in the book's order: "Safe", a counted one by its total, "Joiner-3".
func (b *Book) HeldNames(held Held) []string {
	var out []string
	for _, k := range b.Keywords {
		if n := held[k.ID]; n > 0 {
			if k.Counted {
				out = append(out, k.Name+"-"+strconv.Itoa(n))
			} else {
				out = append(out, k.Name)
			}
		}
	}
	return out
}

// Available says which sorties a force can see and play, as Classic campaigns do (content.Campaign.Available): every completed one, and the open branches of
// the last completed one only (the highest-numbered: sorties are played in increasing order), or the openings before any is completed. A branch is open by its
// keyword conditions on the keywords the force holds.
func (b *Book) Available(completed map[string]bool, held Held) map[string]bool {
	out := map[string]bool{}
	var last *Sortie
	for i := range b.Sorties {
		if s := &b.Sorties[i]; completed[s.ID] {
			out[s.ID] = true
			last = s
		}
	}
	ways := b.Openings
	if last != nil {
		ways = last.Branches
	}
	for _, br := range ways {
		if br.Open(held) {
			out[br.To] = true
		}
	}
	return out
}

// Offers lists the sorties a sortie (or, for "", the opening) leads to, in order, each with whether it is open to a force holding these keywords.
func (b *Book) Offers(from string) []Branch {
	if from == "" {
		return b.Openings
	}
	if s, ok := b.Sortie(from); ok {
		return s.Branches
	}
	return nil
}

// SortieLabel names a sortie as the site shows it: "Sortie 04: Tunnel Raid".
func SortieLabel(s Sortie) string { return "Sortie " + s.ID + ": " + s.Title }

// Branch kinds, by their keyword conditions against the keywords a force holds: open to every force, opened by what it holds, or closed by it.
const (
	BranchAlways   = "always"
	BranchUnlocked = "unlocked"
	BranchLocked   = "locked"
)

// Kind says how a branch stands for a force holding these keywords: BranchAlways (no condition), BranchUnlocked (its conditions hold) or BranchLocked.
func (b Branch) Kind(held Held) string {
	switch {
	case b.Requires == "" && b.Forbids == "":
		return BranchAlways
	case b.Open(held):
		return BranchUnlocked
	}
	return BranchLocked
}

// RequirementText describes a branch's keyword conditions for players: "needs Recovered", "not with Artillery", or "".
func (b *Book) RequirementText(br Branch) string {
	var parts []string
	if br.Requires != "" {
		parts = append(parts, "needs "+b.CondName(br.Requires))
	}
	if br.Forbids != "" {
		parts = append(parts, "not with "+b.CondName(br.Forbids))
	}
	return strings.Join(parts, ", ")
}

// CondName names a keyword condition for players: "Recovered", or a counted one's threshold, "Joiner 5+".
func (b *Book) CondName(ref string) string {
	if k, ok := b.keyword(ref); ok && k.Counted {
		_, n := KeywordRef(ref)
		return k.Name + " " + strconv.Itoa(n) + "+"
	}
	return b.KeywordName(ref)
}

// UnitsAfter are an opposing force's units with what the Reconnaissance options taken (picks: option index → times) remove, each removal taking that many of
// the unit from the first lines that field it.
func (s Sortie) UnitsAfter(o *OpFor, held Held, picks map[int]int) []OpForUnit {
	units := slices.Clone(o.UnitsFor(held))
	for i, r := range s.Recon {
		if picks[i] == 0 {
			continue
		}
		removes := r.Removes
		if r.With != nil && held.Has(r.With.Keyword) {
			removes = append(slices.Clone(removes), r.With.Removes...)
		}
		for _, rm := range removes {
			left := max(1, rm.Count)
			for k := range units {
				if units[k].Unit != rm.Unit || left == 0 {
					continue
				}
				take := min(left, units[k].Count)
				units[k].Count -= take
				left -= take
			}
		}
	}
	units = slices.DeleteFunc(units, func(u OpForUnit) bool { return u.Count <= 0 })
	for i, r := range s.Recon {
		if picks[i] == 0 {
			continue
		}
		for _, dm := range r.Damages {
			for k := range units {
				if units[k].Unit != dm.Unit || units[k].ArmorLost > 0 || len(units[k].Crits) > 0 {
					continue
				}
				// One of the line's units starts damaged: split it off.
				hit := units[k]
				hit.Count, hit.ArmorLost, hit.Crits = 1, dm.ArmorLost, dm.Crits
				hit.Commander = units[k].Commander
				rest := units[k]
				rest.Count--
				rest.Commander = false
				units = slices.Insert(slices.Delete(units, k, k+1), k, hit)
				if rest.Count > 0 {
					units = slices.Insert(units, k+1, rest)
				}
				break
			}
		}
	}
	return units
}

// Sided says which opposing force ("opfor", "opfor2") the Reconnaissance options taken make the players' allies, "" for none.
func (s Sortie) Sided(picks map[int]int) string {
	for i, r := range s.Recon {
		if picks[i] > 0 && r.SidesWith != "" {
			return r.SidesWith
		}
	}
	return ""
}

// ReconUnits are the units the Reconnaissance options taken give the players (picks: option index → times).
func (s Sortie) ReconUnits(picks map[int]int) []OpForUnit {
	var out []OpForUnit
	for i, r := range s.Recon {
		if picks[i] > 0 {
			out = append(out, r.Units...)
		}
	}
	return out
}
