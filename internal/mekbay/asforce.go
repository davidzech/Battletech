package mekbay

import "time"

// Alpha Strike forces, for BattleTech: Aces sorties (internal/aces): every unit pristine, its named pilot (or an unnamed Skill 4 crew) on it. MekBay keeps an
// Alpha Strike force as it does a Classic one but for its units: in version 1 (its release before next.mekbay.com) a unit is named by its catalog name, its pilot
// is the unit's alias with a skill, and its state is Alpha Strike's (armor, structure and heat as [committed, pending] pairs, critical hits as lists); in version
// 2 a unit row is its design's UUID and a crew of one, the pilot, whose g is the Skill (as-force-unit.model.ts, force-storage-codec.ts).

// DefaultSkill is an Alpha Strike pilot's Skill when nothing better is known.
const DefaultSkill = 4

// buildASForce is BuildForce for Alpha Strike, in version 1.
func buildASForce(instanceID string, now time.Time, d ForceDraft) map[string]any {
	pv := 0
	var groups []any
	for _, g := range d.Groups {
		var units []any
		for _, u := range g.Units {
			pv += u.PV
			unit := map[string]any{
				"id": NewID(), "unit": u.Unit, "updatedTs": now.UnixMilli(), "skill": skillOf(u), "abilities": []any{},
				"state": map[string]any{"modified": false, "destroyed": false, "heat": []int{0, 0}, "armor": []int{0, 0}, "internal": []int{0, 0},
					"crits": []any{}, "pCrits": []any{}},
			}
			if u.Pilot != "" {
				unit["alias"] = u.Pilot
			}
			if u.Commander {
				unit["commander"] = true
			}
			units = append(units, unit)
		}
		groups = append(groups, map[string]any{"id": NewID(), "name": g.Name, "color": "", "units": orEmpty(units)})
	}
	return map[string]any{"version": 1, "timestamp": FormatTime(now), "instanceId": instanceID, "type": SystemAS, "name": d.Name, "pv": pv, "groups": orEmpty(groups)}
}

// buildASForceV2 is buildASForce in version 2.
func buildASForceV2(instanceID string, now time.Time, d ForceDraft) (map[string]any, error) {
	f := map[string]any{"version": 2, "type": SystemAS, "instanceId": instanceID, "name": d.Name, "timestamp": now.UnixMilli()}
	var units, groups []any
	pv := 0
	for _, g := range d.Groups {
		var idx []int
		for _, u := range g.Units {
			design, err := designUUID(u.Unit)
			if err != nil {
				return nil, err
			}
			p, err := packUUID(design)
			if err != nil {
				return nil, err
			}
			pilot := map[string]any{"id": packOpaqueID(NewID())}
			if u.Pilot != "" {
				pilot["name"] = u.Pilot
				setEdge(pilot, u.Edge)
			}
			if s := skillOf(u); s != DefaultSkill {
				pilot["g"] = s // a person's g is their Skill in Alpha Strike (force-personnel.ts)
			}
			if u.Commander {
				pilot["commander"] = true
			}
			idx = append(idx, len(units))
			units = append(units, map[string]any{"id": packOpaqueID(NewID()), "uuid": p, "crew": []any{pilot}})
			pv += u.PV
		}
		groups = append(groups, v2Group(g.Name, idx))
	}
	f["units"], f["groups"], f["pv"] = orEmpty(units), orEmpty(groups), pv
	return f, nil
}

// skillOf is an Alpha Strike unit's pilot Skill, which its draft keeps as Gunnery (0 is the best Skill, so it is always set: DefaultSkill for an unnamed crew).
func skillOf(u UnitDraft) int { return u.Gunnery }
