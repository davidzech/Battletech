package site

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// Ransom (Hot Spots: Draconis Reach pp. 31-32): as a contract ends, however it ends, the command may buy back its units the other side salvaged on the
// contract's tracks (trackResult.Lost), each at its salvage price, half its BV, whatever the contract's salvage rights. A unit comes back as it was lost,
// still to be repaired. Pirates (Act of Piracy's) are offered none. It is paid with what the warchest holds once the contract's last payments are in, never
// beyond it into Warchest Debt, and it can't be paid in debt: only maintenance and transport may run into it (p. 36).

// ransomView is a unit the command may ransom, as the contract card's script lists it (its price is its Value).
type ransomView struct {
	trackUnit
	Key string `json:"key"` // names it in the ransom form value: its track's number and its unit ID
	row map[string]any
}

// ransomable are the units the other side salvaged on a contract's tracks that the command may ransom as it ends, in the order they were lost.
func ransomable(c *content.Campaign, ct storage.Contract, all []storage.Track) []ransomView {
	if h, side, ok := contractBrief(c, ct); ok && h.Brief.Special == content.SpecialPiracy && side == "A" {
		return nil
	}
	var out []ransomView
	done, results := contractTracks(ct, all)
	for i, t := range done {
		for _, u := range results[i].Lost {
			if u.Row != nil {
				out = append(out, ransomView{trackUnit: u.trackUnit, Key: fmt.Sprintf("%d:%s", t.Num, u.ID), row: u.Row})
			}
		}
	}
	return out
}

// chosenRansoms are the units a request asks to ransom (its ransom values, each a ransomView's Key) out of those offered; a refusal is a contractProblem.
func chosenRansoms(offered []ransomView, keys []string) ([]ransomView, error) {
	var out []ransomView
	for _, u := range offered {
		if slices.Contains(keys, u.Key) {
			out = append(out, u)
		}
	}
	for _, k := range keys {
		if !slices.ContainsFunc(offered, func(u ransomView) bool { return u.Key == k }) {
			return nil, contractProblem{http.StatusBadRequest, "Only the command's units the other side salvaged on this contract can be ransomed. Reload and try again."}
		}
	}
	return out, nil
}

// payRansom charges the units' ransom to the warchest as it stands and sets the edit to put them back in the hangar, in the same transaction. It answers the
// cost and the history line.
func payRansom(e *storage.HotSpotsEdit, guard storage.BattleGuard, contract string, units []ransomView) (cost int, line string, err error) {
	names := make([]string, len(units))
	for i, u := range units {
		cost += u.Value
		names[i] = strings.TrimSpace(u.Name + " " + u.Model)
	}
	if e.Debt > 0 {
		return 0, "", contractConflict(fmt.Sprintf("The command is in Warchest Debt (%s SP) as the contract ends: it can't pay a ransom.", format.Commas(e.Debt)))
	}
	if cost > e.Warchest {
		return 0, "", contractConflict(fmt.Sprintf("The ransom costs %s SP and the warchest has %s SP as the contract ends.", format.Commas(cost), format.Commas(e.Warchest)))
	}
	e.Warchest -= cost
	e.HangarGuard = guard // a battle in progress locks the hangar as it does for any change to it
	e.Hangar = func(hangar map[string]any) error {
		if err := mekbay.UpgradeHangar(hangar); err != nil {
			return err
		}
		now := time.Now()
		for i, u := range units {
			if _, err := mekbay.AddSalvage(hangar, u.row, now); err != nil {
				return fmt.Errorf("ransom %s: %w", names[i], err)
			}
		}
		return nil
	}
	return cost, fmt.Sprintf("Ransomed after %s for %s SP: %s.", contract, format.Commas(cost), strings.Join(names, ", ")), nil
}
