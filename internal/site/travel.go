package site

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/storage"
)

// Travel between contracts: a Hot Spots command may journey to its region's hiring halls and Sea Fox ports, take Clan Sea Fox's passage to the other region
// from a port (Hot Spots: Draconis Reach p. 40), and a hall's random contract includes the trip back to the hall. A journey of 4 jumps or more (Tracking
// Jumps) takes months, 4 jumps each, as a contract's travel does; maintenance is paid every month of it (p. 40). The books price no journey within a region
// between contracts: it is priced as a contract's transport, the command paying all of it, at its last Contract Scale.

// isHall reports whether a system is one of the campaign's hiring halls in a month: a hall a command may start at, or one with a random contract table from
// when it opens (Almotacen from January 3152).
func isHall(c *content.Campaign, system string, month int) bool {
	if system == "" {
		return false
	}
	for _, s := range c.StartSystems {
		if s.System == system {
			return true
		}
	}
	_, ok := hotspots.HallAt(system, month)
	return ok
}

func isSeaFoxPort(c *content.Campaign, system string) (content.StartSystem, bool) {
	for _, p := range c.SeaFoxPorts {
		if p.System == system {
			return p, true
		}
	}
	return content.StartSystem{}, false
}

// travelOption is a journey a command between contracts may make, as the Travel dialog lists it.
type travelOption struct {
	Kind        string `json:"kind"` // storage.TripHall (to a hall or port in the region) or storage.TripSeaFox (to the other region)
	To          string `json:"to"`
	ToLabel     string `json:"toLabel"`
	Region      string `json:"region"`
	What        string `json:"what"`              // "Hiring hall", "Sea Fox port", ...
	Service     string `json:"service,omitempty"` // a Sea Fox passage's key
	ServiceName string `json:"serviceName,omitempty"`
	Jumps       *int   `json:"jumps,omitempty"` // within the region, from where the command is
	Months      int    `json:"months"`
	Cost        int    `json:"cost"`
	Scale       int    `json:"scale"` // the Scale the cost is priced at
}

// travelOptions are the journeys a command at a system in a region may make in a month: to each other hall and Sea Fox port of the region (with Tracking
// Jumps at the route's cost and time, else the generic transport and at once), and from a Sea Fox port the passages to the other region's ports, priced by the
// Scale the force fills (bv, its base BV).
func travelOptions(c *content.Campaign, system, region string, month, scale, bv int, tracking bool) []travelOption {
	scale = max(scale, 1)
	what := map[string][]string{}
	var order []string
	add := func(sys, w string) {
		if sys == "" || sys == system {
			return
		}
		if _, ok := what[sys]; !ok {
			order = append(order, sys)
		}
		what[sys] = append(what[sys], w)
	}
	for _, s := range c.StartSystems {
		if s.Region == region {
			add(s.System, "Hiring hall")
		}
	}
	for _, h := range hotspots.Halls {
		if h.Region == region && month >= h.From {
			add(h.System, "Hiring hall")
		}
	}
	for _, p := range c.SeaFoxPorts {
		if p.Region == region {
			add(p.System, "Sea Fox port")
		}
	}
	m, era := eraAt(month)
	var out []travelOption
	for _, sys := range order {
		o := travelOption{Kind: storage.TripHall, To: sys, ToLabel: c.SystemLabel(sys), Region: region, What: strings.Join(dedupe(what[sys]), " · "), Scale: scale}
		if tracking {
			if m == nil || system == "" {
				continue
			}
			rt, ok := m.RouteIn(era, system, sys)
			if !ok {
				continue
			}
			jumps := rt.Jumps
			o.Jumps, o.Months, o.Cost = &jumps, hotspots.TravelMonths(rt.Jumps), hotspots.JumpTransport(rt.Jumps, scale)
		} else {
			o.Cost = hotspots.TransportPerScale * scale
			if m != nil && system != "" {
				if rt, ok := m.RouteIn(era, system, sys); ok {
					jumps := rt.Jumps
					o.Jumps = &jumps
				}
			}
		}
		out = append(out, o)
	}
	sort.SliceStable(out, func(a, b int) bool {
		return out[a].Jumps != nil && (out[b].Jumps == nil || *out[a].Jumps < *out[b].Jumps)
	})
	if _, ok := isSeaFoxPort(c, system); ok {
		filled := hotspots.ScaleFilled(bv)
		for _, p := range c.SeaFoxPorts {
			if p.Region == region {
				continue
			}
			for _, svc := range hotspots.SeaFox {
				out = append(out, travelOption{Kind: storage.TripSeaFox, To: p.System, ToLabel: c.SystemLabel(p.System), Region: p.Region, What: "Sea Fox passage to " + p.Region,
					Service: svc.Key, ServiceName: svc.Name, Months: svc.Months, Cost: svc.PerScale * filled, Scale: filled})
			}
		}
	}
	return out
}

func dedupe(s []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// tripPosition is where a trip has taken the command by its months done: 4 jumps along the route for each (the route as the map plots it in the month it set
// out), its destination once they are over; a Sea Fox passage stays at its port until it arrives.
func tripPosition(t storage.Trip) string {
	if t.Done >= t.Months {
		return t.To
	}
	if t.Kind == storage.TripSeaFox {
		return t.From
	}
	m, era := eraAt(t.SetOut)
	if m == nil {
		return t.From
	}
	rt, ok := m.RouteIn(era, t.From, t.To)
	if !ok || len(rt.Path) == 0 {
		return t.From
	}
	return rt.Path[min(hotspots.JumpsPerMonth*t.Done, len(rt.Path)-1)]
}

// advanceTrip moves a trip on a month: the command jumps along (or arrives, in its new region for a Sea Fox passage, the trip then over). It answers the
// history line's words for it.
func advanceTrip(c *content.Campaign, e *storage.HotSpotsEdit) string {
	t := e.Trip
	t.Done++
	text := fmt.Sprintf(" Travelling to %s (month %d of %d).", c.SystemLabel(t.To), t.Done, t.Months)
	at := tripPosition(*t)
	if t.Done >= t.Months {
		e.System, e.Trip = t.To, nil
		if t.Region != "" {
			e.Location = t.Region
			return fmt.Sprintf(" Arrived at %s, in the %s.", c.SystemLabel(t.To), t.Region)
		}
		return " Arrived at " + c.SystemLabel(t.To) + "."
	}
	if at != e.System {
		e.System = at
		text += " Jumped on to " + c.SystemLabel(at) + "."
	}
	return text
}

// tripText is a journey in its history line: "Set out for Proserpina: 5 jumps, 1 month of travel." or "Travelled to Proserpina.".
func tripText(c *content.Campaign, o travelOption) string {
	switch {
	case o.Kind == storage.TripSeaFox:
		return fmt.Sprintf("Booked Clan Sea Fox's %s passage to %s, in the %s: %s, priced at Scale %d.", strings.ToLower(o.ServiceName), o.ToLabel, o.Region, monthsText(o.Months), o.Scale)
	case o.Months > 0:
		return fmt.Sprintf("Set out for %s: %s, %s.", o.ToLabel, jumpsText(*o.Jumps), monthsText(o.Months)+" of travel")
	case o.Jumps != nil:
		return fmt.Sprintf("Travelled to %s: %s, under a month.", o.ToLabel, jumpsText(*o.Jumps))
	}
	return "Travelled to " + o.ToLabel + "."
}

// travel is POST /api/hotspots/travel: a command between contracts journeys to one of its travelOptions (to: its system; service: a Sea Fox passage's),
// paying the transport (into Warchest Debt beyond the warchest). A journey of months sets out (Travel then takes it there); one of less arrives at once.
func (s *Server) travel(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	to, service := strings.TrimSpace(r.PostFormValue("to")), r.PostFormValue("service")
	bv := s.hangarBV(r.Context(), pt.ID, c)
	tracking := c.TrackingJumps() && run.TrackingJumps
	var opt travelOption
	var line string
	var sp int
	_, ok = s.editHotSpots(w, r, c, c.Key, pt.ID, func(e *storage.HotSpotsEdit) error {
		if e.Active != nil {
			return contractConflict("The command is under contract: it travels with its contracts.")
		}
		if e.Trip != nil {
			return contractConflict("The command is already travelling, to " + c.SystemLabel(e.Trip.To) + ".")
		}
		system := commandSystem(c, e.System, e.Location)
		found := false
		for _, o := range travelOptions(c, system, commandRegion(c, e.Location), e.Month, e.Scale, bv, tracking) {
			if strings.EqualFold(o.To, to) && o.Service == service {
				opt, found = o, true
				break
			}
		}
		if !found {
			return contractProblem{http.StatusBadRequest, "The command can't travel there from " + c.SystemLabel(system) + "."}
		}
		was := e.Warchest
		note := settle(e, e.Month, opt.Cost, 0)
		if opt.Months > 0 {
			e.Trip = &storage.Trip{Kind: opt.Kind, From: system, To: opt.To, Service: opt.Service, SetOut: e.Month, Months: opt.Months}
			if opt.Kind == storage.TripSeaFox {
				e.Trip.Region = opt.Region
			}
		} else {
			e.System = opt.To
		}
		line, sp = tripText(c, opt)+" Transport "+signedSP(-opt.Cost)+"."+note, e.Warchest-was
		return nil
	})
	if !ok {
		return
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, sp, line)
	s.recordCheckpoint(r.Context(), pt.ID, c.Key, "To "+opt.ToLabel)
	w.WriteHeader(http.StatusNoContent)
}

// hangarBV is a run's hangar's base BV (Clan Sea Fox prices its passage by the Scale it fills); 0 without a hangar.
func (s *Server) hangarBV(ctx context.Context, playthroughID string, c *content.Campaign) int {
	h, err := s.loadHangar(ctx, playthroughID, c.Key)
	if err != nil {
		return 0 // a run left without a hangar fills no Scale beyond the first
	}
	bv, _ := forceData(h, c)["bv"].(int)
	return bv
}
