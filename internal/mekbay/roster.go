package mekbay

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
)

// A battle's whole roster, the OpFor's force included: which units each side has and whether each can still take a turn, for the turn order panel the proxy
// adds to MekBay (mekbayproxy/turnorder.js).

// RosterForce is one force of an operation.
type RosterForce struct {
	InstanceID  string
	Name        string
	Friendly    bool
	AlphaStrike bool
	Units       []RosterUnit
}

// RosterUnit is a unit of a battle: its design's catalog name ("" for one the catalog doesn't know), group and crew name as MekBay has them now.
type RosterUnit struct {
	ID, Unit, Group, Pilot string
	Destroyed              bool
	Shutdown               bool // Alpha Strike only: its heat has shut it down
}

// asShutdownHeat is the heat level an Alpha Strike unit shuts down at (as-force-unit.model.ts shutdownHeatThreshold).
const asShutdownHeat = 4

// ReadRoster reads an operation and every force in it, anonymously.
func (c *Client) ReadRoster(ctx context.Context, operationID string) ([]RosterForce, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	s, err := Dial(ctx, c.url(), NewID())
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
	var out []RosterForce
	for _, f := range op.Data.Forces {
		force, err := s.getForce(ctx, f.InstanceID, false)
		if err != nil {
			return nil, err
		}
		if force == nil {
			continue // deleted from MekBay since
		}
		rf := RosterOf(force)
		rf.InstanceID, rf.Friendly = f.InstanceID, f.Alignment == "friendly"
		out = append(out, rf)
	}
	return out, nil
}

// RosterOf lists a saved force's units (the decoded JSON of its data, either version), in its groups' order.
func RosterOf(force map[string]any) RosterForce {
	rf := RosterForce{AlphaStrike: force["type"] == SystemAS}
	rf.Name, _ = force["name"].(string)
	groups, _ := force["groups"].([]any)
	v2 := ForceVersion(force) == 2
	rows, _ := force["units"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		name, _ := gm["name"].(string)
		var units []any
		if v2 {
			for _, i := range ints(gm["unitIndices"]) {
				if i >= 0 && i < len(rows) {
					units = append(units, rows[i])
				}
			}
		} else {
			units, _ = gm["units"].([]any)
		}
		for _, u := range units {
			if um, _ := u.(map[string]any); um != nil {
				rf.Units = append(rf.Units, rosterUnit(um, name, v2, rf.AlphaStrike))
			}
		}
	}
	return rf
}

func rosterUnit(um map[string]any, group string, v2, as bool) RosterUnit {
	if v2 {
		um[v2Marker] = true
	}
	u := RosterUnit{Unit: BattleUnitDesign(um), Group: group}
	if v2 {
		u.ID = v2UnitID(um)
	} else {
		u.ID, _ = um["id"].(string)
	}
	cu, _ := catalog.ByName(u.Unit)
	if !as {
		if hu, ok := battleUnitView(um); ok {
			u.Pilot, u.Destroyed = hu.Pilot, hu.IsDestroyedAt(cu.Tons)
		}
		return u
	}
	if v2 {
		if crew, _ := um["crew"].([]any); len(crew) > 0 {
			c, _ := crew[0].(map[string]any)
			u.Pilot, _ = c["name"].(string)
		}
	} else {
		u.Pilot, _ = um["alias"].(string)
	}
	d := BattleASDamage(um)
	u.Destroyed = d.Destroyed || (cu.ASStruct > 0 && d.Structure >= cu.ASStruct)
	state, _ := um["state"].(map[string]any)
	key := "heat"
	if v2 {
		key = "h"
	}
	heat := ints(state[key]) // [committed, pending]: only what the last End Phase committed shuts a unit down
	u.Shutdown = len(heat) > 0 && heat[0] >= asShutdownHeat
	return u
}
