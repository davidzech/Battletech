package site

import (
	"context"
	"slices"
	"strings"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/mekbayproxy"
	"github.com/davidzech/Battletech/internal/storage"
)

// The turn order panel in MekBay (mekbayproxy/turnorder.js) shows how many units each side moves at a time. The site tells it the sides of the battle in
// progress and which of their units can move; who won Initiative, and the arithmetic, are the page's.

// Which end of the phase a side with more units moves its extra ones at.
const (
	turnOrderFront = "front" // BattleTech: Aces (Alpha Strike): in the first moves, evening the counts as early as it can
	turnOrderBack  = "back"  // Total Warfare: k units at once only while it has at least k times as many left, so in the last moves
)

// The sides' IDs, which the panel colors them by.
const (
	sidePlayers = "players"
	sideAllies  = "allies"
	sideOpFor   = "opfor"
	sideOpFor2  = "opfor2"
)

type turnOrder struct {
	Rule  string          `json:"rule"`
	Sides []turnOrderSide `json:"sides"`
}

type turnOrderSide struct {
	ID     string           `json:"id"`
	Name   string           `json:"name"`
	Groups []turnOrderGroup `json:"groups"`
}

type turnOrderGroup struct {
	Name  string          `json:"name"`
	Units []turnOrderUnit `json:"units"`
}

// turnOrderUnit is one unit. Out is why it doesn't move as things stand ("" when it does); the players can say otherwise, unless it is Destroyed.
type turnOrderUnit struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Pilot     string `json:"pilot,omitempty"`
	Out       string `json:"out,omitempty"`
	Destroyed bool   `json:"destroyed,omitempty"`
}

// turnOrder answers the panel for a link's battle in progress (mekbayproxy.Proxy.TurnOrder).
func (s *Server) turnOrder(ctx context.Context, linkID, operationID string) (any, error) {
	b, ok, err := s.store.MekBayLinkBattle(ctx, linkID, operationID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, mekbayproxy.ErrNoBattle
	}
	rule, second := turnOrderBack, ""
	allied := func(instance string) bool { return b.AlliesInstance != "" && instance == b.AlliesInstance }
	if forceID, isAces := strings.CutPrefix(b.Campaign, storage.AcesCampaignPrefix); isAces {
		f, _, _, err := s.store.AcesForce(ctx, b.PlaythroughID, forceID)
		if err != nil {
			return nil, err
		}
		if f.Operation == nil {
			return nil, mekbayproxy.ErrNoBattle
		}
		rule = turnOrderFront
		players := f.Operation.Plan.Players
		allied = func(instance string) bool {
			return !slices.ContainsFunc(players, func(p storage.AcesPlayerPlan) bool { return p.Instance == instance })
		}
		if _, so := acesBookSortieOf(f, f.Operation.Number); so != nil && so.OpFor2 != nil && so.Sided(f.Operation.Plan.Recon) == "" {
			second = so.OpFor2.Name
		}
	}
	forces, err := s.mekbay.ReadRoster(ctx, operationID)
	if err != nil {
		return nil, err
	}
	return turnOrderOf(forces, rule, second, allied), nil
}

// turnOrderOf sorts a battle's forces into sides: the players' forces together, their allies', the OpFor, and the second opposing force a book sets (second
// is its name, which its groups carry: acesOpForDraft). A side with no units is left out.
func turnOrderOf(forces []mekbay.RosterForce, rule, second string, allied func(instance string) bool) turnOrder {
	sides := []turnOrderSide{{ID: sidePlayers, Name: "Players"}, {ID: sideAllies, Name: "Allies"}, {ID: sideOpFor, Name: "OpFor"}, {ID: sideOpFor2, Name: second}}
	for _, f := range forces {
		for _, u := range f.Units {
			side, group := 2, u.Group
			switch {
			case f.Friendly && allied(f.InstanceID):
				side = 1
			case f.Friendly:
				side, group = 0, f.Name // a player's force moves as one, whatever its groups
			case second != "" && (group == second || strings.HasPrefix(group, second+": ")):
				side = 3
			}
			gs := &sides[side].Groups
			i := slices.IndexFunc(*gs, func(g turnOrderGroup) bool { return g.Name == group })
			if i < 0 {
				i = len(*gs)
				*gs = append(*gs, turnOrderGroup{Name: group})
			}
			(*gs)[i].Units = append((*gs)[i].Units, turnOrderUnitOf(u, f.AlphaStrike && !(f.Friendly && !allied(f.InstanceID))))
		}
	}
	return turnOrder{Rule: rule, Sides: slices.DeleteFunc(sides, func(s turnOrderSide) bool { return len(s.Groups) == 0 })}
}

// turnOrderUnitOf is one unit's line; book says its group may be one of a book's deployments that aren't on the table when the sortie starts.
func turnOrderUnitOf(u mekbay.RosterUnit, book bool) turnOrderUnit {
	out := turnOrderUnit{ID: u.ID, Name: "Unknown unit", Pilot: u.Pilot, Destroyed: u.Destroyed}
	if cu, ok := catalog.ByName(u.Unit); ok {
		out.Name = catalog.DisplayName(cu)
	}
	deployed := func(deploy string) bool {
		g := aces.OpForGroup(deploy)
		return book && (u.Group == g || strings.HasSuffix(u.Group, ": "+g))
	}
	switch {
	case u.Destroyed:
		out.Out = "Destroyed"
	case u.Shutdown:
		out.Out = "Shut down"
	case deployed(aces.DeployEnters), deployed(aces.DeployReserve):
		out.Out = "Not on the table yet"
	case deployed(aces.DeploySpecial):
		out.Out = "Special deployment"
	}
	return out
}
