package mekbay

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
)

// Hangar is a MekBay hangar link reduced to what the site needs: the force's instance ID. Whatever else a pasted link
// carries (the selected unit, an operation, tracking parameters, enemy forces) is dropped.
type Hangar struct {
	URL      string // the canonical link, https://mekbay.com/?instance=<id>
	Instance string // the hangar force's instance ID
	// Source, on a run's hangar, is the link the player gave. URL and Instance are then the site's own copy of that force (see clone.go), and parseHangar,
	// which reads what the player pasted, leaves it empty.
	Source string
	// Units, for a link MekBay's Share button makes of a force (?units=…&name=…), is the force itself: its groups and units in the URL, no instance to
	// read (ForceFromUnits builds it); Name is its name.
	Units, Name string
}

var UUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// friendlyInstance picks our own force out of a MekBay "instance" value, which lists forces separated by commas, the
// hostile ones prefixed "enemy:" (instance=<mine>,enemy:<theirs>). It is the first entry that isn't hostile, or "" if
// there is none or it isn't a valid ID.
func friendlyInstance(list string) string {
	for _, entry := range strings.Split(list, ",") {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if strings.HasPrefix(entry, "enemy:") {
			continue
		}
		if UUIDPattern.MatchString(entry) {
			return entry
		}
		return ""
	}
	return ""
}

// ParseHangarLink accepts any MekBay link to a hangar and reduces it to https://mekbay.com/?instance=<id>. The link must be
// https, on mekbay.com (or next.mekbay.com, MekBay's next release, which shares its server), with an instance ID. Extra parameters are harmless and are dropped, the unit selection
// (&sel=) among them; a list of forces ("<mine>,enemy:<theirs>") gives its friendly force.
func ParseHangarLink(raw string) (Hangar, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	host := ""
	if err == nil {
		host = strings.ToLower(u.Hostname())
	}
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || (host != "mekbay.com" && host != "www.mekbay.com" && host != "next.mekbay.com") {
		return Hangar{}, errors.New("Paste a MekBay hangar link, like https://mekbay.com/?instance=…")
	}
	q := u.Query()
	instance := friendlyInstance(q.Get("instance"))
	if instance == "" && strings.TrimSpace(q.Get("units")) != "" { // a shared force: the units are in the link
		if gs := q.Get("gs"); gs != "" && gs != SystemCBT {
			return Hangar{}, errors.New("That is an Alpha Strike force. Share it from MekBay in Classic BattleTech.")
		}
		v := url.Values{"gs": {SystemCBT}, "units": {q.Get("units")}}
		if q.Get("name") != "" {
			v.Set("name", q.Get("name"))
		}
		return Hangar{URL: "https://mekbay.com/?" + v.Encode(), Units: q.Get("units"), Name: strings.TrimSpace(q.Get("name"))}, nil
	}
	if instance == "" {
		if q.Get("operation") != "" && q.Get("instance") == "" {
			return Hangar{}, errors.New("That is an operation link. Paste the link to your hangar instead (it has ?instance=…).")
		}
		return Hangar{}, errors.New("That MekBay link names no force: paste its Share link, or a link with ?instance=….")
	}
	return Hangar{URL: "https://mekbay.com/?instance=" + instance, Instance: instance}, nil
}

// ForceFromUnits builds the force a shared link carries (Hangar.Units, MekBay's force-url.util.ts): groups split by "|", each "name;formation~" then its
// units split by ",", each a catalog UUID (or a unit's name) with optional ":gunnery:piloting" (4/5 when left out), and ":c" after them for the commander (this site's own addition). Every unit is pristine, as MekBay makes
// it from the link. An unknown unit is an error naming it.
func ForceFromUnits(units, name string, now time.Time) ([]byte, error) {
	var groups []GroupDraft
	sources := []string{units}
	if strings.ContainsAny(units, "|~") {
		sources = strings.Split(units, "|")
	}
	count := 0
	for _, src := range sources {
		if strings.TrimSpace(src) == "" {
			continue
		}
		prefix, list := "", src
		if i := strings.Index(src, "~"); i >= 0 {
			prefix, list = src[:i], src[i+1:]
		}
		groupName, _, _ := strings.Cut(prefix, ";")
		g := GroupDraft{Name: strings.TrimSpace(groupName)}
		for _, enc := range strings.Split(list, ",") {
			if strings.TrimSpace(enc) == "" {
				continue
			}
			parts := strings.Split(strings.TrimSpace(enc), ":")
			u, ok := catalog.ByUUID(parts[0])
			if !ok {
				u, ok = catalog.ByName(parts[0])
			}
			if !ok {
				return nil, fmt.Errorf("The link names a unit the catalog doesn't have (%s): a custom design can't be shared by link.", parts[0])
			}
			d := UnitDraft{Unit: u.Name, Gunnery: DefaultGunnery, Piloting: DefaultPiloting}
			if len(parts) > 1 {
				if n, err := strconv.Atoi(parts[1]); err == nil && n >= 0 && n <= 8 {
					d.Gunnery = n
				}
			}
			if len(parts) > 2 {
				if n, err := strconv.Atoi(parts[2]); err == nil && n >= 0 && n <= 8 {
					d.Piloting = n
				}
			}
			d.Commander = len(parts) > 3 && parts[3] == "c"        // this site's own mark, for the OpFors it generates: the force's commander
			d.BV = catalog.AdjustedBV(u.BV, d.Gunnery, d.Piloting) // the force's BV as MekBay totals it
			g.Units = append(g.Units, d)
			count++
		}
		if len(g.Units) > 0 {
			groups = append(groups, g)
		}
	}
	if count == 0 {
		return nil, errors.New("That link's force has no units.")
	}
	if count > maxLinkUnits {
		return nil, fmt.Errorf("That link's force has %d units; at most %d are read.", count, maxLinkUnits)
	}
	return NewHangar(ForceDraft{Name: name, Groups: groups}, now)
}

// maxLinkUnits bounds a shared link's force: a URL can name any number of units.
const maxLinkUnits = 100
