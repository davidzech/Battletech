package aces

import (
	"bytes"
	"embed"
	"fmt"
	"slices"
	"strings"

	"github.com/davidzech/Battletech/internal/catalog"
	"gopkg.in/yaml.v3"
)

// A campaign book's path (books/<campaign>.yaml): what a campaign coded on the site (Scouring Sands) plays through, as Classic campaigns play their scenarios.
// A campaign without a book (Custom, and Snowblind until it is coded) is free-form: its sorties are whatever the players log.

// Book is a coded campaign's path.
type Book struct {
	ID               string    `yaml:"id"`
	Theater          string    `yaml:"theater"`
	Opponent         string    `yaml:"opponent"`
	StartingWarchest int       `yaml:"starting_warchest"`
	Keywords         []Keyword `yaml:"keywords"`
	Openings         []Branch  `yaml:"openings"` // how the campaign starts: the sorties a new force may play first
	Sorties          []Sortie  `yaml:"sorties"`  // in the order they are played (increasing IDs)
}

// Keyword is a story keyword a sortie grants (by ID, lowercase snake_case; players see its name).
type Keyword struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name"`
}

// Sortie is one of a book's sorties.
type Sortie struct {
	ID         string   `yaml:"id"` // its number in the book, three digits as the site writes every sortie's ("004")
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
	// opposition from the book's cards themselves).
	OpFor *OpFor `yaml:"opfor"`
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
func (k OpForKeyword) Applies(held map[string]bool) bool { return held[k.Keyword] == (k.If == "have") }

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
}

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
func (o *OpFor) UnitsFor(held map[string]bool) []OpForUnit {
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

// Objective is one of a sortie's objectives: the SP meeting it earns, and the keywords it grants.
type Objective struct {
	Label  string   `yaml:"label"`
	SP     int      `yaml:"sp"`
	Grants []string `yaml:"grants"`
}

// Branch is a way on: an opening, or what a sortie leads to. It is open only while the force holds Requires (when set) and doesn't hold Forbids (when set).
type Branch struct {
	Label    string `yaml:"label"`
	To       string `yaml:"to"`
	Requires string `yaml:"requires"`
	Forbids  string `yaml:"forbids"`
}

// Open says whether a branch is open to a force holding these keywords.
func (b Branch) Open(held map[string]bool) bool {
	return (b.Requires == "" || held[b.Requires]) && (b.Forbids == "" || !held[b.Forbids])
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
	known := map[string]bool{}
	for _, k := range b.Keywords {
		if k.ID == "" || k.Name == "" || known[k.ID] {
			return nil, fmt.Errorf("keyword %q: each needs a unique id and a name", k.ID)
		}
		known[k.ID] = true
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
			if !known[k] {
				return fmt.Errorf("%s grants %q, which isn't a registered keyword", where, k)
			}
			granted[k] = true
		}
		return nil
	}
	tested := map[string]string{}
	branches := func(where string, after int, bs []Branch) error {
		for _, br := range bs {
			j, ok := index[br.To]
			if !ok || j <= after {
				return fmt.Errorf("%s leads to %q, which isn't a later sortie", where, br.To)
			}
			for _, k := range []string{br.Requires, br.Forbids} {
				if k == "" {
					continue
				}
				if !known[k] {
					return fmt.Errorf("%s tests %q, which isn't a registered keyword", where, k)
				}
				tested[k] = where
			}
		}
		return nil
	}
	if err := branches("the openings", -1, b.Openings); err != nil {
		return nil, err
	}
	for i, s := range b.Sorties {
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
		}
		if err := branches(where, i, s.Branches); err != nil {
			return nil, err
		}
		// The OpFor: units the catalog knows (so they can be built in MekBay and shown with their cards), a Skill from 0 to 8, at least one of each, a known
		// deployment; its keyword registered, and "have" or "lack".
		if o := b.Sorties[i].OpFor; o != nil {
			lines := []*OpForUnit{}
			for k := range o.Units {
				lines = append(lines, &o.Units[k])
			}
			if kw := o.Keyword; kw != nil {
				if !known[kw.Keyword] || (kw.If != "have" && kw.If != "lack") || len(kw.Units) == 0 {
					return nil, fmt.Errorf("%s: the OpFor's keyword units need a registered keyword, if have or lack, and units", where)
				}
				for k := range kw.Units {
					lines = append(lines, &kw.Units[k])
				}
			}
			if len(lines) == 0 {
				return nil, fmt.Errorf("%s: an OpFor needs units", where)
			}
			for _, u := range lines {
				if _, ok := catalog.ByName(u.Unit); !ok {
					return nil, fmt.Errorf("%s: OpFor unit %q is not in the unit catalog (use its MekBay name)", where, u.Unit)
				}
				if sk := u.SkillOrDefault(); sk < 0 || sk > 8 {
					return nil, fmt.Errorf("%s: OpFor unit %s has Skill %d (0 to 8)", where, u.Unit, sk)
				}
				if u.Count < 0 || u.Count > 24 {
					return nil, fmt.Errorf("%s: OpFor unit %s has count %d", where, u.Unit, u.Count)
				}
				if u.Count == 0 {
					u.Count = 1
				}
				if !slices.Contains(OpForDeploys, u.DeployOf()) {
					return nil, fmt.Errorf("%s: OpFor unit %s deploys %q (shown, enters, reserve or special)", where, u.Unit, u.Deploy)
				}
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

// Sortie finds one of the book's sorties by its ID.
func (b *Book) Sortie(id string) (*Sortie, bool) {
	for i := range b.Sorties {
		if b.Sorties[i].ID == id {
			return &b.Sorties[i], true
		}
	}
	return nil, false
}

// KeywordName is a keyword's name, or its ID for one the book doesn't register.
func (b *Book) KeywordName(id string) string {
	for _, k := range b.Keywords {
		if k.ID == id {
			return k.Name
		}
	}
	return id
}

// Available says which sorties a force can see and play, as Classic campaigns do (content.Campaign.Available): every completed one, and the open branches of
// the last completed one only (the highest-numbered: sorties are played in increasing order), or the openings before any is completed. A branch is open by its
// keyword conditions on the keywords the force holds.
func (b *Book) Available(completed, held map[string]bool) map[string]bool {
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

// SortieLabel names a sortie as the site shows it: "Sortie 004: Tunnel Raid".
func SortieLabel(s Sortie) string { return "Sortie " + s.ID + ": " + s.Title }

// Branch kinds, by their keyword conditions against the keywords a force holds: open to every force, opened by what it holds, or closed by it.
const (
	BranchAlways   = "always"
	BranchUnlocked = "unlocked"
	BranchLocked   = "locked"
)

// Kind says how a branch stands for a force holding these keywords: BranchAlways (no condition), BranchUnlocked (its conditions hold) or BranchLocked.
func (b Branch) Kind(held map[string]bool) string {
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
		parts = append(parts, "needs "+b.KeywordName(br.Requires))
	}
	if br.Forbids != "" {
		parts = append(parts, "not with "+b.KeywordName(br.Forbids))
	}
	return strings.Join(parts, ", ")
}
