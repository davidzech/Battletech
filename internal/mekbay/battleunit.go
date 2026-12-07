package mekbay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// A unit taken out of a battle while it is played: BattleTech: Aces' critical hits that end a unit (Unit Destroyed, Crew Killed, an Ammo hit without CASE, a
// Fuel Hit) are reported from MekBay's crit-roll dialog, whose text says to remove the unit from play; the site then takes its card out of the player's battle
// force (RemoveBattleUnit). The copy it keeps (RemovedUnit) puts it back where it was if the report is withdrawn (RestoreBattleUnit). MekBay pushes a saved
// force to every page that has it open (updatedForce), so the card goes, or comes back, on the players' screens at once.

// RemovedUnit is a unit taken out of a battle force, as it was, with where it was.
type RemovedUnit struct {
	Instance string         `json:"instance"` // the battle force
	Version  int            `json:"version"`  // the force's version when it was taken out
	Group    int            `json:"group"`    // its group, by place
	Index    int            `json:"index"`    // its place in the group
	Unit     map[string]any `json:"unit"`     // the unit (version 1) or unit row (version 2), as saved
}

// ErrUnitNotInForce: the battle force has no unit with that ID (the players deleted it already, or it is from a battle launched before units carried their
// roster IDs).
var ErrUnitNotInForce = errors.New("that unit isn't in its battle force")

// TakeUnit takes the unit with this ID out of a saved force (the decoded JSON of its data), keeping it and its place; false if it isn't there.
func TakeUnit(force map[string]any, unitID string) (RemovedUnit, bool) {
	groups, _ := force["groups"].([]any)
	if ForceVersion(force) == 2 {
		i, um := v2Find(force, unitID)
		if i < 0 {
			return RemovedUnit{}, false
		}
		out := RemovedUnit{Version: 2, Group: -1, Unit: um}
		rows, _ := force["units"].([]any)
		force["units"] = append(rows[:i:i], rows[i+1:]...)
		for g, raw := range groups {
			gm, _ := raw.(map[string]any)
			if gm == nil {
				continue
			}
			var idx []int
			for k, n := range ints(gm["unitIndices"]) {
				switch {
				case n == i:
					out.Group, out.Index = g, k
				case n < i:
					idx = append(idx, n)
				default:
					idx = append(idx, n-1)
				}
			}
			gm["unitIndices"] = orInts(idx)
		}
		return out, true
	}
	for g, raw := range groups {
		gm, _ := raw.(map[string]any)
		units, _ := gm["units"].([]any)
		for k, u := range units {
			if um, _ := u.(map[string]any); um != nil && um["id"] == unitID {
				gm["units"] = append(units[:k:k], units[k+1:]...)
				return RemovedUnit{Version: 1, Group: g, Index: k, Unit: um}, true
			}
		}
	}
	return RemovedUnit{}, false
}

// PutUnitBack puts a unit TakeUnit took out back into the force, in its group at its place (the last group, or the end, if those are gone). False if the
// force has the unit already (the players added it back) or is of another version than the one it was taken from.
func PutUnitBack(force map[string]any, r RemovedUnit) bool {
	if r.Unit == nil || ForceVersion(force) != r.Version {
		return false
	}
	groups, _ := force["groups"].([]any)
	if r.Version == 2 {
		id, _ := r.Unit["id"].(string)
		if i, _ := v2Find(force, unpackInstanceID(id)); i >= 0 {
			return false
		}
		rows, _ := force["units"].([]any)
		at := len(rows)
		force["units"] = append(rows, r.Unit)
		if len(groups) == 0 {
			force["groups"] = []any{v2Group("", []int{at})}
			return true
		}
		gm, _ := groups[min(max(r.Group, 0), len(groups)-1)].(map[string]any)
		if gm == nil {
			return false
		}
		idx := ints(gm["unitIndices"])
		gm["unitIndices"] = slices.Insert(idx, min(max(r.Index, 0), len(idx)), at)
		return true
	}
	for _, raw := range groups {
		gm, _ := raw.(map[string]any)
		units, _ := gm["units"].([]any)
		for _, u := range units {
			if um, _ := u.(map[string]any); um != nil && um["id"] == r.Unit["id"] {
				return false
			}
		}
	}
	if len(groups) == 0 {
		force["groups"] = []any{map[string]any{"id": NewID(), "name": "", "color": "", "units": []any{r.Unit}}}
		return true
	}
	gm, _ := groups[min(max(r.Group, 0), len(groups)-1)].(map[string]any)
	if gm == nil {
		return false
	}
	units, _ := gm["units"].([]any)
	gm["units"] = slices.Insert(units, min(max(r.Index, 0), len(units)), any(r.Unit))
	return true
}

// touchForce stamps a force edited by the site with now, or just after its saved time if that is later (a player's clock ahead of the site's): a page that
// has the force open takes a pushed force only if it is newer than its own.
func touchForce(force map[string]any, now time.Time) {
	t := now
	switch ts := force["timestamp"].(type) {
	case string:
		if saved, err := time.Parse(time.RFC3339Nano, ts); err == nil && !saved.Before(t) {
			t = saved.Add(time.Millisecond)
		}
	case float64:
		if saved := time.UnixMilli(int64(ts)); !saved.Before(t) {
			t = saved.Add(time.Millisecond)
		}
	}
	if ForceVersion(force) == 2 {
		force["timestamp"] = t.UnixMilli()
	} else {
		force["timestamp"] = FormatTime(t)
	}
}

// RemoveBattleUnit takes a unit out of a battle force the account owns, saved at once, and returns what RestoreBattleUnit needs to put it back.
func (c *Client) RemoveBattleUnit(ctx context.Context, account, instance, unitID string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	s, err := Dial(ctx, c.url(), account)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	force, err := s.getForce(ctx, instance, true)
	if err != nil {
		return nil, err
	}
	if force == nil {
		return nil, ErrNoForce
	}
	removed, ok := TakeUnit(force, unitID)
	if !ok {
		return nil, ErrUnitNotInForce
	}
	removed.Instance = instance
	touchForce(force, time.Now())
	if err := s.saveData(ctx, force); err != nil {
		return nil, err
	}
	return json.Marshal(removed)
}

// RestoreBattleUnit puts a unit RemoveBattleUnit took out back into its battle force. Nothing if the force has it already.
func (c *Client) RestoreBattleUnit(ctx context.Context, account string, removed json.RawMessage) error {
	var r RemovedUnit
	if err := json.Unmarshal(removed, &r); err != nil || r.Instance == "" {
		return fmt.Errorf("the removed unit can't be read: %v", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	s, err := Dial(ctx, c.url(), account)
	if err != nil {
		return err
	}
	defer s.Close()
	force, err := s.getForce(ctx, r.Instance, true)
	if err != nil {
		return err
	}
	if force == nil {
		return ErrNoForce
	}
	if !PutUnitBack(force, r) {
		return nil
	}
	touchForce(force, time.Now())
	return s.saveData(ctx, force)
}
