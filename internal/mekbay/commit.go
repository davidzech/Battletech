package mekbay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/davidzech/Battletech/internal/catalog"
	"slices"
	"strings"
	"time"
)

// Writing a finished battle back into the hangar.
//
// A battle's forces are copies of hangar units made by subsetForce, which keeps each unit's own ID inside the force. That ID is the match: the hangar unit with the
// same ID (and the same design, as a check) is the one the battle's unit came from, so two Orions in the hangar are never confused (they have different IDs, and the
// force each player has holds only the ones that player took). A unit the hangar no longer has (sold, or swapped for another variant, while the battle was on) is
// skipped and reported.

// CommitBattleReport says what CommitState wrote back.
type CommitBattleReport struct {
	Matched int      // units whose record sheet state went back into the hangar
	Skipped []string // battle units with no match in the hangar: "<design> (<unit id>)"
}

// CommitState copies what a battle recorded on its units (the state: damage, critical hits, ammunition, rule checks) onto the hangar's units with the same ID and
// design. The state is settled as MekBay settles it when a phase ends, so damage still pending counts, and the battle's leftovers (heat, the turn, the unit's
// battle conditions, NARC pods) are dropped (settleBattleState, unitstate.go). The crew is not carried back and the unit's crew is cleared: pilots are assigned
// during an operation only, so the hangar never holds a named pilot.
func CommitState(hangar map[string]any, battle map[string]map[string]any) CommitBattleReport {
	// A battle that came back in version 2 makes the hangar version 2: its rows go into the hangar as MekBay saved them.
	if ForceVersion(hangar) == 1 {
		for _, bu := range battle {
			if bu[v2Marker] == true {
				if err := upgradeInPlace(hangar); err != nil {
					var rep CommitBattleReport
					for id := range battle {
						rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s (the hangar could not be converted: %v)", id, err))
					}
					return rep
				}
				break
			}
		}
	}
	if ForceVersion(hangar) == 2 {
		return v2CommitState(hangar, battle)
	}
	var rep CommitBattleReport
	now := time.Now()
	used := map[string]bool{}
	groups, _ := hangar["groups"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		us, _ := gm["units"].([]any)
		for _, u := range us {
			um, _ := u.(map[string]any)
			id, _ := um["id"].(string)
			bu, ok := battle[id]
			if !ok || bu["unit"] != um["unit"] {
				continue
			}
			state, _ := bu["state"].(map[string]any)
			next, err := deepCopy(map[string]any{"s": state})
			if err != nil {
				continue
			}
			ns, _ := next["s"].(map[string]any)
			if ns == nil {
				ns = map[string]any{}
			}
			// Pilots are assigned during an operation only: a unit back in the hangar has the default, unnamed crew. MekBay needs the crew entry to be there, so it is
			// reset rather than removed (the hangar's own entries if it has them, else the battle's).
			if old, _ := um["state"].(map[string]any); old != nil && old["crew"] != nil {
				ns["crew"] = old["crew"]
			}
			settleBattleState(ns, um["unit"], now)
			resetCrew(ns)
			um["state"] = ns
			used[id] = true
			rep.Matched++
		}
	}
	for id, bu := range battle {
		if !used[id] {
			rep.Skipped = append(rep.Skipped, fmt.Sprintf("%v (%s)", bu["unit"], id))
		}
	}
	return rep
}

// ReadBattleUnits reads the battle's operation and the players' forces in it (every friendly force but those skip names), and answers their units by ID, for
// CommitState to write back into the hangar.
func (c *Client) ReadBattleUnits(ctx context.Context, account, operationID string, skip []string) (map[string]map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	s, err := Dial(ctx, c.url(), account)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	raw, err := s.Call(ctx, operationMessage("getOperation", operationID))
	if err != nil {
		return nil, err
	}
	var op struct {
		Data *struct {
			Forces []struct {
				InstanceID string `json:"instanceId"`
				Alignment  string `json:"alignment"`
			} `json:"forces"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &op); err != nil || op.Data == nil {
		return nil, errors.New("MekBay has no such operation any more")
	}
	battle := map[string]map[string]any{}
	for _, f := range op.Data.Forces {
		if f.Alignment != "friendly" || slices.Contains(skip, f.InstanceID) {
			continue
		}
		force, err := s.getForce(ctx, f.InstanceID, false)
		if err != nil {
			return nil, err
		}
		if force == nil {
			return nil, fmt.Errorf("MekBay has no force %s", f.InstanceID)
		}
		if ForceVersion(force) == 2 {
			for k, um := range v2Units(force) {
				um[v2Marker], um[battleForceKey], um[battleSeqKey] = true, f.InstanceID, k
				battle[v2UnitID(um)] = um
			}
			continue
		}
		groups, _ := force["groups"].([]any)
		k := 0
		for _, g := range groups {
			gm, _ := g.(map[string]any)
			us, _ := gm["units"].([]any)
			for _, u := range us {
				if um, _ := u.(map[string]any); um != nil {
					if id, _ := um["id"].(string); id != "" {
						um[battleForceKey], um[battleSeqKey] = f.InstanceID, k
						battle[id] = um
					}
					k++
				}
			}
		}
	}
	// Every force read and none holding a unit is an answer too: the players deleted all their units in MekBay, and each counts as destroyed.
	return battle, nil
}

// battleForceKey and battleSeqKey are set on each unit ReadBattleUnits returns: the force it is in and its place there (counting through the groups in
// order). They let a unit be found by where it is when its ID isn't known (BattleUnitAt). CommitState copies only a unit's state, so they never reach a
// hangar.
const (
	battleForceKey = "_force"
	battleSeqKey   = "_seq"
)

// BattleUnitDesign is a battle unit's design by its catalog name (ReadBattleUnits' unit, either version: version 1 names it, version 2 gives its design's
// UUID); "" when it can't be told.
func BattleUnitDesign(bu map[string]any) string {
	if bu[v2Marker] == true {
		if u, ok := catalog.ByUUID(v2Design(bu)); ok {
			return u.Name
		}
		return ""
	}
	name, _ := bu["unit"].(string)
	return name
}

// BattleForceUnits are a force's units of a battle (ReadBattleUnits' units) in their order there.
func BattleForceUnits(battle map[string]map[string]any, instance string) []map[string]any {
	var out []map[string]any
	for _, bu := range battle {
		if bu[battleForceKey] == instance {
			out = append(out, bu)
		}
	}
	slices.SortFunc(out, func(a, b map[string]any) int { return a[battleSeqKey].(int) - b[battleSeqKey].(int) })
	return out
}

// BattleForceSize is how many units a force of a battle (ReadBattleUnits' units) has.
func BattleForceSize(battle map[string]map[string]any, instance string) int {
	n := 0
	for _, bu := range battle {
		if bu[battleForceKey] == instance {
			n++
		}
	}
	return n
}

// BattleUnitAt is the unit of a battle (ReadBattleUnits' units) at a place in a force: its index-th unit, counting through the groups in order.
func BattleUnitAt(battle map[string]map[string]any, instance string, index int) (map[string]any, bool) {
	for _, bu := range battle {
		if bu[battleForceKey] == instance && bu[battleSeqKey] == index {
			return bu, true
		}
	}
	return nil, false
}

// resetCrew turns every crew member of a unit's state into the default one: no name, Gunnery 4, Piloting 5, unhurt (a 4/5 pilot is what MekBay gives a new unit).
func resetCrew(state map[string]any) {
	crew, _ := state["crew"].([]any)
	for _, c := range crew {
		if cm, ok := c.(map[string]any); ok {
			cm["name"], cm["gunnerySkill"], cm["pilotingSkill"], cm["hits"], cm["state"] = "", DefaultGunnery, DefaultPiloting, 0, 0
		}
	}
}

// BattleCrewHits reads the hits each named pilot took in a battle (ReadBattleUnits' units, either version), by pilot name as written into the battle's
// forces, lower-cased. A pilot whose unit's crew is dead counts six (see CrewIsDead). Only for a battle started before its crews were kept
// (BattleCrewHitsByUnit): a name edited in MekBay would move or lose the hits.
func BattleCrewHits(battle map[string]map[string]any) map[string]int {
	out := map[string]int{}
	for _, bu := range battle {
		hu, ok := battleUnitView(bu)
		if !ok {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(hu.Pilot))
		if name == "" {
			continue
		}
		if hits := crewHits(hu); hits > out[name] {
			out[name] = hits
		}
	}
	return out
}

// BattleCrewHitsByUnit reads the hits each unit's crew took in a battle (ReadBattleUnits' units, either version), by the unit's ID: whoever its record sheet
// names, so editing the pilot's name in MekBay changes nothing. A dead crew counts six.
func BattleCrewHitsByUnit(battle map[string]map[string]any) map[string]int {
	out := map[string]int{}
	for id, bu := range battle {
		if hu, ok := battleUnitView(bu); ok {
			out[id] = crewHits(hu)
		}
	}
	return out
}

func battleUnitView(bu map[string]any) (HangarUnit, bool) {
	if bu[v2Marker] == true {
		v, err := v2UnitView(bu, "")
		return v, err == nil
	}
	state, _ := bu["state"].(map[string]any)
	return unitView(state, bu["unit"]), true
}

func crewHits(hu HangarUnit) int {
	if hu.CrewDead && hu.CrewHits < 6 {
		return 6
	}
	return hu.CrewHits
}

// MarkDestroyed marks hangar units destroyed, in either version (a unit the players deleted from its battle in MekBay counts as lost there): version 1 sets
// the unit's state.destroyed, version 2 the row's destroyed. It returns how many it found.
func MarkDestroyed(hangar map[string]any, ids []string) int {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	n := 0
	if ForceVersion(hangar) == 2 {
		for _, um := range v2Units(hangar) {
			if want[v2UnitID(um)] {
				um["destroyed"] = true
				n++
			}
		}
		return n
	}
	groups, _ := hangar["groups"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		us, _ := gm["units"].([]any)
		for _, u := range us {
			um, _ := u.(map[string]any)
			if id, _ := um["id"].(string); um == nil || !want[id] {
				continue
			}
			st, _ := um["state"].(map[string]any)
			if st == nil {
				st = map[string]any{}
				um["state"] = st
			}
			st["destroyed"] = true
			n++
		}
	}
	return n
}

// forceUnitIDs are the IDs of a force's units, in either version.
func forceUnitIDs(force map[string]any) map[string]bool {
	ids := map[string]bool{}
	if ForceVersion(force) == 2 {
		for _, um := range v2Units(force) {
			ids[v2UnitID(um)] = true
		}
		return ids
	}
	groups, _ := force["groups"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		us, _ := gm["units"].([]any)
		for _, u := range us {
			if um, _ := u.(map[string]any); um != nil {
				if id, _ := um["id"].(string); id != "" {
					ids[id] = true
				}
			}
		}
	}
	return ids
}

// AddSalvage adds a unit of another force to the hangar as it is: bu is the unit as ForceUnits (or ReadBattleUnits) answers it. A new unit of its design
// joins the Hangar group, then takes the unit's state (its damage and ammunition; the crew is reset, as a battle's write-back resets it). A Hot Spots command's
// salvage bought arrives in its damaged state this way. It answers the new unit's ID.
func AddSalvage(hangar map[string]any, bu map[string]any, now time.Time) (string, error) {
	design := BattleUnitDesign(bu)
	if _, known := catalog.ByName(design); !known {
		return "", errors.New("that unit's design isn't in the catalog")
	}
	before := forceUnitIDs(hangar)
	if err := AddUnitsToForce(hangar, []string{design}, now); err != nil {
		return "", err
	}
	id := ""
	for k := range forceUnitIDs(hangar) {
		if !before[k] {
			id = k
		}
	}
	if id == "" {
		return "", errors.New("the unit could not be added")
	}
	row, err := deepCopy(bu)
	if err != nil {
		return "", err
	}
	if row[v2Marker] == true {
		row["id"] = packInstanceID(id)
	} else {
		row["id"] = id
	}
	if rep := CommitState(hangar, map[string]map[string]any{id: row}); rep.Matched != 1 {
		return "", fmt.Errorf("the unit's state could not be copied: %v", rep.Skipped)
	}
	return id, nil
}

// ForceUnits are a saved force's units by ID, marked as ReadBattleUnits marks a battle's (their version, force and place): a battle's OpFor, read with
// ReadForce, whose destroyed and crippled units are a Hot Spots track's salvage.
func ForceUnits(force map[string]any, instance string) map[string]map[string]any {
	out := map[string]map[string]any{}
	if ForceVersion(force) == 2 {
		for k, um := range v2Units(force) {
			um[v2Marker], um[battleForceKey], um[battleSeqKey] = true, instance, k
			out[v2UnitID(um)] = um
		}
		return out
	}
	groups, _ := force["groups"].([]any)
	k := 0
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		us, _ := gm["units"].([]any)
		for _, u := range us {
			if um, _ := u.(map[string]any); um != nil {
				if id, _ := um["id"].(string); id != "" {
					um[battleForceKey], um[battleSeqKey] = instance, k
					out[id] = um
				}
				k++
			}
		}
	}
	return out
}

// WreckUnit is a wreck of a design as a unit row of another force (version 1), for AddSalvage: both side torsos' internal structure gone, so it is crippled
// (two destroyed torsos), and with destroyed true MekBay's destroyed flag besides. A Hot Spots command's scrapyard 'Mechs arrive so.
func WreckUnit(design string, destroyed bool) (map[string]any, error) {
	u, ok := catalog.ByName(design)
	if !ok {
		return nil, fmt.Errorf("%s isn't in the catalog", design)
	}
	locs := map[string]any{}
	for _, l := range []string{"LT", "RT"} {
		locs[l] = map[string]any{"armor": float64(0), "internal": float64(maxStructure(l, u.Tons))}
	}
	return map[string]any{"id": NewID(), "unit": design, "state": map[string]any{"modified": true, "destroyed": destroyed, "locations": locs}}, nil
}
