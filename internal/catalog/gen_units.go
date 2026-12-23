//go:build ignore

// gen_units.go builds units_index.json, the small slice of data/units.json the site needs at runtime
// (the full 27 MB catalog is not shipped in the Docker image), and availability.json, the units each campaign's faction can field in its era
// (Intro.md front matter availability_faction and availability_era, a Hot Spots campaign's factions, and each era's units of every faction, looked up in data/factions.json and data/eras.json, both MekBay's, by Master
// Unit List ID). Run it after refreshing data/units.json, factions.json or eras.json, or after a campaign names a new faction or era:
//
//	go generate ./internal/catalog
package main

import (
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type entry struct {
	Name    string  `json:"name"`
	UUID    string  `json:"uuid"` // MegaMek's own ID for the design, which MekBay's version 2 forces name units by
	Chassis string  `json:"chassis"`
	Model   string  `json:"model"`
	BV      int     `json:"bv"`
	Tons    float64 `json:"tons"`
	Class   string  `json:"weightClass"`
	Role    string  `json:"role"`
	Type    string  `json:"type"`
	Subtype string  `json:"subtype,omitempty"` // e.g. "Battle Armor", "Support Vehicle"; MekBay's version 2 forces need the entity type it implies (mekbay.v2EntityType)
	Tech    string  `json:"techBase"`
	Omni    int     `json:"omni,omitempty"`   // 1 for an omnimech, whose variants can be swapped (see swap.go)
	Engine  string  `json:"engine,omitempty"` // Fusion, XL (Clan), ...; the crippling rule needs to know Fusion from the rest
	Icon    string  `json:"icon,omitempty"`   // in data/units.json: the path inside mm-data; written to the index as iconFile(path)
	// A mech's construction, for the unit card (card.go); left out for anything else to keep the index small.
	Armor         int    `json:"armor,omitempty"`         // armor points in all
	ArmorType     string `json:"armorType,omitempty"`     // e.g. "Ferro-Fibrous"
	Internal      int    `json:"internal,omitempty"`      // internal structure points in all
	StructureType string `json:"structureType,omitempty"` // e.g. "Endo Steel"
	Heat          int    `json:"heat,omitempty"`          // heat generated firing everything
	Dissipation   int    `json:"dissipation,omitempty"`   // heat sunk per turn
	Walk          int    `json:"walk,omitempty"`
	Run           int    `json:"run,omitempty"`
	Jump          int    `json:"jump,omitempty"`
	// Firepower, MaxRange and Range are worked out from the weapons the way MekBay's own stat bars do (unit-search-index.service.ts,
	// unit-range.util.ts): Firepower is the damage of every weapon fired at once, physical attacks left out; MaxRange the longest weapon range in hexes;
	// Range the range weighted by each weapon's damage, rounded to the nearest of the weapons' own ranges.
	Firepower int `json:"firepower,omitempty"`
	MaxRange  int `json:"maxRange,omitempty"`
	Range     int `json:"range,omitempty"`
	// Ballistic, Energy and Missile count the mech's weapons of each type (the components typed B, E and M, by quantity), as MekBay's weapon type bar.
	Ballistic int `json:"ballistic,omitempty"`
	Energy    int `json:"energy,omitempty"`
	Missile   int `json:"missile,omitempty"`
	// CockpitLoc is where a mech's cockpit is when it is not in the head (a torso-mounted cockpit: "CT"); "" for the usual head cockpit, and for anything else.
	CockpitLoc string `json:"cockpitLoc,omitempty"`
	// Comp is read from data/units.json (the unit's components) and never written; the index keeps only the ammo among them, as Ammo.
	Comp []compEntry `json:"comp,omitempty"`
	// Quirks is read from data/units.json and never written; the index keeps one fact of it, Command: the unit has a command quirk (Command 'Mek ...),
	// which the random OpFor's commander is picked by.
	Quirks  []string `json:"quirks,omitempty"`
	Command int      `json:"command,omitempty"`
	// MulID is the unit's Master Unit List ID, read for the availability lookup and never written.
	MulID int         `json:"mul1id,omitempty"`
	Ammo  []ammoEntry `json:"ammo,omitempty"`
	// The unit's Alpha Strike card, for BattleTech: Aces forces (internal/aces): its point value at Skill 4, size, unit type (BM, CV, BA...) and
	// whether it has the ENE special (energy weapons only: no rearming). AS is read from data/units.json and never written.
	PV     int    `json:"pv,omitempty"`
	ASSize int    `json:"asSize,omitempty"`
	ASType string `json:"asType,omitempty"`
	ENE    bool   `json:"ene,omitempty"`
	// The rest of the Alpha Strike card, for an Aces unit's hover card: TMM, movement as the card prints it (10"j), damage at short, medium, long and extreme
	// range (UsesE says the extreme one counts), overheat, armor and structure, and the specials.
	ASTMM      int      `json:"asTMM,omitempty"`
	ASMove     string   `json:"asMV,omitempty"`
	ASDamage   []string `json:"asDmg,omitempty"`
	ASUsesE    bool     `json:"asUsesE,omitempty"`
	ASOV       int      `json:"asOV,omitempty"`
	ASArmor    int      `json:"asArm,omitempty"`
	ASStruct   int      `json:"asStr,omitempty"`
	ASSpecials []string `json:"asSpecials,omitempty"`
	AS         *asEntry `json:"as,omitempty"`
}

// asEntry is the part of a unit's Alpha Strike card in data/units.json the index keeps.
type asEntry struct {
	SZ       int               `json:"SZ"`
	TP       string            `json:"TP"`
	Specials []string          `json:"specials"`
	TMM      int               `json:"TMM"`
	MV       string            `json:"MV"`
	Dmg      map[string]string `json:"dmg"`
	UsesE    bool              `json:"usesE"`
	OV       int               `json:"OV"`
	Arm      int               `json:"Arm"`
	Str      int               `json:"Str"`
}

type compEntry struct {
	ID   string `json:"id"`
	Name string `json:"n"`
	Loc  string `json:"l"`
	Q    int    `json:"q"`  // slots (tons)
	Q2   int    `json:"q2"` // total shots
	Type string `json:"t"`  // P for a physical weapon
	R    string `json:"r"`  // ranges in hexes, e.g. "5/10/15"
	MD   string `json:"md"` // maximum damage, e.g. "7.0"
}

// weaponStats works out a mech's or combat vehicle's Firepower, MaxRange and Range from its components, as MekBay does (see entry).
func weaponStats(comp []compEntry) (firepower, maxRange, weighted int) {
	type part struct {
		damage float64
		known  bool
		qty    int
		rng    int
	}
	var parts []part
	sum := 0.0
	for _, c := range comp {
		qty := c.Q
		if qty == 0 {
			qty = 1
		}
		md, err := strconv.ParseFloat(strings.TrimSpace(c.MD), 64)
		known := err == nil && strings.TrimSpace(c.MD) != ""
		if known && c.Type != "P" {
			sum += md * float64(qty)
		}
		r := 0
		for _, x := range strings.Split(c.R, "/") {
			if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil && n > r {
				r = n
			}
		}
		if r > 0 {
			parts = append(parts, part{md, known, qty, r})
			maxRange = max(maxRange, r)
		}
	}
	firepower = int(math.Round(sum))
	if len(parts) == 0 {
		return firepower, 0, 0
	}
	total, count := 0.0, 0
	for _, p := range parts {
		if p.known {
			total += p.damage * float64(p.qty)
			count += p.qty
		}
	}
	avg := 0.0
	if count > 0 {
		avg = total / float64(count)
	}
	weight, ranged := 0.0, 0.0
	for _, p := range parts {
		d := p.damage
		if !p.known {
			d = avg
		}
		if w := d * float64(p.qty); w > 0 {
			weight += w
			ranged += float64(p.rng) * w
		}
	}
	if weight <= 0 {
		return firepower, maxRange, 0
	}
	exact := math.Round(ranged/weight*100) / 100
	// The nearest of the weapons' own ranges, the longer on a tie.
	best, bestDist := -1, 0.0
	for _, p := range parts {
		d := math.Abs(exact - float64(p.rng))
		if best < 0 || d < bestDist || (d == bestDist && p.rng > best) {
			best, bestDist = p.rng, d
		}
	}
	return firepower, maxRange, best
}

// ammoEntry is one ammo entry of a unit: the bins of one ammo type in one location. Slots are tons, and Shots is the total over all of them.
type ammoEntry struct {
	ID    string `json:"id"`
	Name  string `json:"n"`
	Loc   string `json:"l"`
	Slots int    `json:"q"`
	Shots int    `json:"s"`
}

func main() {
	raw, err := os.ReadFile("../../data/units.json")
	if err != nil {
		log.Fatal(err)
	}
	var doc struct {
		Units []entry `json:"units"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		var list []entry
		if err2 := json.Unmarshal(raw, &list); err2 != nil {
			log.Fatal(err)
		}
		doc.Units = list
	}
	for i := range doc.Units {
		for _, c := range doc.Units[i].Comp {
			if doc.Units[i].Type == "Mek" && strings.Contains(c.Name, "Ammo") && c.Q > 0 {
				doc.Units[i].Ammo = append(doc.Units[i].Ammo, ammoEntry{ID: c.ID, Name: c.Name, Loc: c.Loc, Slots: c.Q, Shots: c.Q2})
			}
		}
		// Mechs and combat vehicles keep their construction figures and weapons for the unit card.
		t := doc.Units[i].Type
		built := t == "Mek" || (t == "Tank" || t == "VTOL") && !strings.Contains(doc.Units[i].Subtype, "Support")
		if built {
			u := &doc.Units[i]
			u.Firepower, u.MaxRange, u.Range = weaponStats(u.Comp)
			for _, c := range u.Comp {
				switch c.Type {
				case "B":
					u.Ballistic += max(c.Q, 1)
				case "E":
					u.Energy += max(c.Q, 1)
				case "M":
					u.Missile += max(c.Q, 1)
				}
				if c.ID == "cockpit" && c.Loc != "" && c.Loc != "HD" {
					u.CockpitLoc = c.Loc
				}
			}
		}
		doc.Units[i].Comp = nil
		if as := doc.Units[i].AS; as != nil {
			doc.Units[i].ASSize, doc.Units[i].ASType = as.SZ, as.TP
			switch doc.Units[i].Type { // ground units only (catalog.Unit.Ground): the rest never join an Aces force
			case "Mek", "Tank", "VTOL", "Infantry", "ProtoMek":
				u := &doc.Units[i]
				u.ASTMM, u.ASMove, u.ASUsesE, u.ASOV, u.ASArmor, u.ASStruct, u.ASSpecials = as.TMM, as.MV, as.UsesE, as.OV, as.Arm, as.Str, as.Specials
				u.ASDamage = []string{as.Dmg["dmgS"], as.Dmg["dmgM"], as.Dmg["dmgL"], as.Dmg["dmgE"]}
			}
			for _, s := range as.Specials {
				doc.Units[i].ENE = doc.Units[i].ENE || s == "ENE"
			}
			doc.Units[i].AS = nil
		}
		if !built {
			u := &doc.Units[i]
			u.Armor, u.ArmorType, u.Internal, u.StructureType, u.Heat, u.Dissipation, u.Walk, u.Run, u.Jump = 0, "", 0, "", 0, 0, 0, 0, 0
		}
		// Mechs, vehicles and battle armor have vendored icons (see gen_icons.go); anything else shows a default one. A mech whose catalog icon is in a folder
		// that isn't vendored (BMHammerhead_2 points at the Hammerhead fighter's) takes the mech icon of the same name, if there is one.
		switch ic := doc.Units[i].Icon; {
		case vendoredIcon(ic):
			doc.Units[i].Icon = iconFile(ic)
		case doc.Units[i].Type == "Mek" && ic != "":
			doc.Units[i].Icon = iconFile("meks/" + ic[strings.LastIndex(ic, "/")+1:])
		default:
			doc.Units[i].Icon = ""
		}
	}
	byMul := map[int]string{}
	for _, u := range doc.Units {
		if u.MulID > 0 {
			byMul[u.MulID] = u.Name
		}
	}
	for i := range doc.Units {
		doc.Units[i].MulID = 0
		for _, q := range doc.Units[i].Quirks {
			if strings.HasPrefix(q, "Command") {
				doc.Units[i].Command = 1
			}
		}
		doc.Units[i].Quirks = nil
	}
	sort.Slice(doc.Units, func(i, j int) bool { return doc.Units[i].Name < doc.Units[j].Name })
	out, err := json.Marshal(doc.Units)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("units_index.json", out, 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote units_index.json: %d units, %d bytes", len(doc.Units), len(out))
	writeAvailability(byMul)
}

// writeAvailability writes availability.json: for each "Faction|Era" pair a campaign names, the sorted names of the units available to that
// faction in that era.
func writeAvailability(byMul map[int]string) {
	var factions struct {
		Factions []struct {
			ID   int              `json:"id"`
			Name string           `json:"name"`
			Eras map[string][]int `json:"eras"`
		} `json:"factions"`
	}
	var eras struct {
		Eras []struct {
			ID    int    `json:"id"`
			Name  string `json:"name"`
			Units []int  `json:"units"`
		} `json:"eras"`
	}
	readJSON("../../data/factions.json", &factions)
	readJSON("../../data/eras.json", &eras)
	eraID := map[string]string{}
	eraUnits := map[string][]int{}
	for _, e := range eras.Eras {
		eraID[e.Name] = strconv.Itoa(e.ID)
		eraUnits[e.Name] = e.Units
	}
	out := map[string][]string{}
	names := func(muls []int) []string {
		list := []string{}
		for _, mul := range muls {
			if n, ok := byMul[mul]; ok {
				list = append(list, n)
			}
		}
		sort.Strings(list)
		return list
	}
	// add writes a faction's units in an era.
	add := func(p, faction, era string) {
		id, ok := eraID[era]
		if !ok {
			log.Fatalf("%s: unknown era %q", p, era)
		}
		for _, f := range factions.Factions {
			if f.Name == faction {
				out[faction+"|"+era] = names(f.Eras[id])
				return
			}
		}
		log.Fatalf("%s: unknown faction %q", p, faction)
	}
	intros, _ := filepath.Glob("../../campaigns/*/Intro.md")
	for _, p := range intros {
		raw, err := os.ReadFile(p)
		if err != nil {
			log.Fatal(err)
		}
		parts := strings.SplitN(string(raw), "---", 3)
		if len(parts) < 3 {
			continue
		}
		var meta struct {
			Faction  string `yaml:"availability_faction"`
			Era      string `yaml:"availability_era"`
			Factions []any  `yaml:"factions"` // a Hot Spots campaign's: a name, or {name, era}
		}
		if err := yaml.Unmarshal([]byte(parts[1]), &meta); err != nil || meta.Era == "" {
			continue
		}
		if meta.Faction != "" {
			add(p, meta.Faction, meta.Era)
		} else if _, ok := eraID[meta.Era]; !ok {
			log.Fatalf("%s: unknown era %q", p, meta.Era)
		} else {
			out["|"+meta.Era] = names(eraUnits[meta.Era]) // a campaign of no faction (a Hot Spots command's Custom): every unit of its era
		}
		for _, f := range meta.Factions {
			switch f := f.(type) {
			case string:
				add(p, f, meta.Era)
			case map[string]any:
				name, _ := f["name"].(string)
				era, _ := f["era"].(string)
				if era == "" {
					era = meta.Era
				}
				add(p, name, era)
			}
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("availability.json", b, 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote availability.json: %d faction and era pairs, %d bytes", len(out), len(b))
	writeAvailabilityWeights(out, func(name string) int {
		for _, f := range factions.Factions {
			if f.Name == name {
				return f.ID
			}
		}
		return 0
	})
}

// eraCodes are MegaMek's codes for the eras of its weighted availability (data/availability_weighted.json, MekBay's
// online-assets/generated/mulized_availability_weighted.json), by era name; an era not here has no weights.
var eraCodes = map[string]string{"ilClan": "IC", "Clan Invasion": "CLAN", "Dark Age": "DA", "Jihad": "JIHAD", "Republic": "REP", "Civil War": "CW"}

// writeAvailabilityWeights writes availability_weights.json: for each "Faction|Era" pair of availability.json that MegaMek weighs, how likely each of its
// units is to be met, as MekBay's force generator rolls it: 5 for each point of its requisition weight and 1 for each of its salvage weight. A unit with no
// weight there is not in the file (the generator gives it 1).
func writeAvailabilityWeights(pairs map[string][]string, factionID func(string) int) {
	var recs []struct {
		Name string                       `json:"n"`
		Eras map[string]map[string][2]int `json:"e"`
	}
	readJSON("../../data/availability_weighted.json", &recs)
	out := map[string]map[string]int{}
	for pair := range pairs {
		faction, era, _ := strings.Cut(pair, "|")
		code, ok := eraCodes[era]
		id := factionID(faction)
		if !ok || id == 0 {
			continue
		}
		w := map[string]int{}
		for _, r := range recs {
			if v, ok := r.Eras[code][strconv.Itoa(id)]; ok && 5*v[0]+v[1] > 0 {
				w[r.Name] = 5*v[0] + v[1]
			}
		}
		out[pair] = w
	}
	b, err := json.Marshal(out)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("availability_weights.json", b, 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote availability_weights.json: %d faction and era pairs, %d bytes", len(out), len(b))
}

func readJSON(path string, into any) {
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		log.Fatalf("%s: %v", path, err)
	}
}
