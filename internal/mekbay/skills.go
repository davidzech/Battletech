package mekbay

import "github.com/davidzech/Battletech/internal/catalog"

// CrewRow is one unit of a saved force with its pilot's skills, whichever version the force is.
type CrewRow struct {
	ID        string
	Unit      catalog.Unit
	Gunnery   int
	Piloting  int
	Commander bool
}

func numOf(v any, def int) int {
	if f, ok := v.(float64); ok {
		return int(f)
	}
	if i, ok := v.(int); ok {
		return i
	}
	return def
}

// forceUnitMaps is a saved force's unit rows in order.
func forceUnitMaps(force map[string]any) []map[string]any {
	if ForceVersion(force) == 2 {
		return v2Units(force)
	}
	var out []map[string]any
	groups, _ := force["groups"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		us, _ := gm["units"].([]any)
		for _, u := range us {
			if um, _ := u.(map[string]any); um != nil {
				out = append(out, um)
			}
		}
	}
	return out
}

// CrewRows lists a saved force's units that are in the catalog, with their pilots' skills (4/5 when none are set) and who is marked commander.
func CrewRows(force map[string]any) []CrewRow {
	var out []CrewRow
	v2 := ForceVersion(force) == 2
	for _, um := range forceUnitMaps(force) {
		row := CrewRow{Gunnery: DefaultGunnery, Piloting: DefaultPiloting}
		var ok bool
		if v2 {
			row.ID = v2UnitID(um)
			row.Unit, ok = catalog.ByUUID(v2Design(um))
			p := v2Pilot(um)
			row.Gunnery, row.Piloting = numOf(p["g"], DefaultGunnery), numOf(p["p"], DefaultPiloting)
			row.Commander, _ = p["commander"].(bool)
		} else {
			row.ID, _ = um["id"].(string)
			name, _ := um["unit"].(string)
			row.Unit, ok = catalog.ByName(name)
			if state, _ := um["state"].(map[string]any); state != nil {
				if members, _ := state["crew"].([]any); len(members) > 0 {
					if first, _ := members[0].(map[string]any); first != nil {
						row.Gunnery, row.Piloting = numOf(first["gunnerySkill"], DefaultGunnery), numOf(first["pilotingSkill"], DefaultPiloting)
					}
				}
			}
			row.Commander, _ = um["commander"].(bool)
		}
		if ok && row.ID != "" {
			out = append(out, row)
		}
	}
	return out
}

// SetSkills gives the pilots of the units named (by ID) the skills [gunnery, piloting], keeping their names and everything else.
func SetSkills(force map[string]any, skills map[string][2]int) {
	v2 := ForceVersion(force) == 2
	for _, um := range forceUnitMaps(force) {
		if v2 {
			s, ok := skills[v2UnitID(um)]
			if !ok {
				continue
			}
			p := v2Pilot(um)
			name, _ := p["name"].(string)
			commander, _ := p["commander"].(bool)
			edge := numOf(p["edge"], 0)
			setPerson(p, name, s[0], s[1], commander)
			setEdge(p, edge)
			continue
		}
		id, _ := um["id"].(string)
		s, ok := skills[id]
		if !ok {
			continue
		}
		state, _ := um["state"].(map[string]any)
		if state == nil {
			state = map[string]any{}
			um["state"] = state
		}
		members, _ := state["crew"].([]any)
		var first map[string]any
		if len(members) > 0 {
			first, _ = members[0].(map[string]any)
		}
		if first == nil {
			first = map[string]any{"id": 0, "hits": 0, "state": 0, "name": ""}
			state["crew"] = append([]any{first}, members...)
		}
		first["gunnerySkill"], first["pilotingSkill"] = s[0], s[1]
	}
}
