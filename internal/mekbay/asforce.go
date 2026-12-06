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
			crits := []any{}
			for k, key := range u.Crits {
				crits = append(crits, map[string]any{"key": key, "timestamp": now.UnixMilli() + int64(k)})
			}
			unit := map[string]any{
				"id": unitID(u), "unit": u.Unit, "updatedTs": now.UnixMilli(), "skill": skillOf(u), "abilities": []any{},
				"state": map[string]any{"modified": u.ArmorLost > 0 || len(u.Crits) > 0, "destroyed": false, "heat": []int{0, 0}, "armor": []int{u.ArmorLost, 0},
					"internal": []int{0, 0}, "crits": crits, "pCrits": []any{}},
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
			unit := map[string]any{"id": packOpaqueID(unitID(u)), "uuid": p, "crew": []any{pilot}}
			// Starting damage, as version 2 stores an Alpha Strike unit's state (force-storage-codec.ts: a armor, r committed criticals as [key, timestamp]).
			if u.ArmorLost > 0 || len(u.Crits) > 0 {
				st := map[string]any{"m": 1}
				if u.ArmorLost > 0 {
					st["a"] = []int{u.ArmorLost, 0}
				}
				var rows []any
				for k, key := range u.Crits {
					rows = append(rows, []any{key, now.UnixMilli() + int64(k)})
				}
				if rows != nil {
					st["r"] = rows
				}
				unit["state"] = st
			}
			units = append(units, unit)
			pv += u.PV
		}
		groups = append(groups, v2Group(g.Name, idx))
	}
	f["units"], f["groups"], f["pv"] = orEmpty(units), orEmpty(groups), pv
	return f, nil
}

// unitID is a unit draft's ID, or a new one.
func unitID(u UnitDraft) string {
	if u.ID != "" {
		return u.ID
	}
	return NewID()
}

// ASDamage is what an Alpha Strike unit took in a battle: armor and structure points lost (committed and pending alike), critical hits in all and by kind
// (engine, crew), and whether it is destroyed.
type ASDamage struct {
	Armor, Structure, Crits int
	EngineHits, CrewHits    int
	Destroyed               bool
}

// BattleASDamage reads an Alpha Strike unit of a battle (ReadBattleUnits' unit, either version): in version 1 its state's armor and internal are
// [committed, pending] pairs of points lost and its critical hits lists of {key, timestamp} (crits committed, pCrits pending: a positive timestamp a hit, a
// negative one a hit healed); version 2 keeps the same under a, i, r and q (rows [key, timestamp]), with destroyed on the unit (as-force-unit-state.model.ts,
// force-storage-codec.ts). It is destroyed as MekBay's card says (as-force-unit.model.ts isDestroyed): flagged so, its structure gone (left to the caller,
// who knows the unit's), two engine hits, or two crew hits (the second kills the crew).
func BattleASDamage(bu map[string]any) ASDamage {
	state, _ := bu["state"].(map[string]any)
	armor, internal, crits, pcrits := "armor", "internal", "crits", "pCrits"
	destroyed := state != nil && state["destroyed"] == true
	if bu[v2Marker] == true {
		armor, internal, crits, pcrits = "a", "i", "r", "q"
		destroyed = destroyed || bu["destroyed"] == true
	}
	if state == nil {
		return ASDamage{Destroyed: destroyed}
	}
	pair := func(k string) int {
		p, _ := state[k].([]any)
		n := 0
		for _, v := range p {
			if f, ok := v.(float64); ok {
				n += int(f)
			}
		}
		return max(n, 0)
	}
	// Critical hits by kind: each committed one, and each pending one (+1 a hit, -1 a heal).
	hits := map[string]int{}
	critOf := func(v any) (string, float64) {
		switch c := v.(type) {
		case map[string]any:
			k, _ := c["key"].(string)
			ts, _ := c["timestamp"].(float64)
			return k, ts
		case []any:
			if len(c) == 2 {
				k, _ := c[0].(string)
				ts, _ := c[1].(float64)
				return k, ts
			}
		}
		return "", 0
	}
	committed, _ := state[crits].([]any)
	for _, v := range committed {
		if k, _ := critOf(v); k != "" {
			hits[k]++
		}
	}
	pending, _ := state[pcrits].([]any)
	for _, v := range pending {
		if k, ts := critOf(v); k != "" {
			if ts >= 0 {
				hits[k]++
			} else {
				hits[k]--
			}
		}
	}
	d := ASDamage{Armor: pair(armor), Structure: pair(internal), EngineHits: max(hits["engine"], 0), CrewHits: max(hits["crew"], 0)}
	for _, n := range hits {
		d.Crits += max(n, 0)
	}
	d.Destroyed = destroyed || d.EngineHits >= 2 || d.CrewHits >= 2
	return d
}

// skillOf is an Alpha Strike unit's pilot Skill, which its draft keeps as Gunnery (0 is the best Skill, so it is always set: DefaultSkill for an unnamed crew).
func skillOf(u UnitDraft) int { return u.Gunnery }
