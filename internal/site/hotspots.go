package site

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/starmap"
	"github.com/davidzech/Battletech/internal/storage"
)

// Hot Spots mercenary commands (content.KindHotSpots) are Classic runs with a Scale, a Reputation, a location (the region they are in) and a faction
// besides the warchest, named pilots and hangar. Contracts and months change the Scale, Reputation and month (contracts.go); Advanced Management corrects them.

// The Reputation Advanced Management accepts (the Scale is 1 to the campaign's max_scale, the book's Scale table). Reputation can fall below zero (breaking
// a contract costs at least 3).
const (
	minReputation = -20
	maxReputation = 100
)

// setStanding sets a Hot Spots command's Scale, Reputation, region, faction, month, handicap rule and Tracking Jumps with the system it is at (Advanced
// Management), logging what changed.
func (s *Server) setStanding(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.runRequest(w, r)
	if !ok {
		return
	}
	if !c.HotSpots() {
		http.Error(w, "Only a Hot Spots command has a Scale and a Reputation.", http.StatusBadRequest)
		return
	}
	scale, rep, err := parseScaleReputation(r, c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	location, ok := c.StartRegion(r.PostFormValue("location"))
	if !ok {
		http.Error(w, "The command must be in "+strings.Join(c.StartRegions, " or ")+".", http.StatusBadRequest)
		return
	}
	faction, ok := parseFaction(r.PostFormValue("faction"), c)
	if !ok {
		http.Error(w, "Choose the command's faction, or Custom.", http.StatusBadRequest)
		return
	}
	// The campaign month, YYYY-MM (a month box's value); left empty it stays as it is.
	month := run.Month
	if raw := strings.TrimSpace(r.PostFormValue("month")); raw != "" {
		if month, ok = content.ParseMonth(raw); !ok {
			http.Error(w, "The month must be a year and month (YYYY-MM).", http.StatusBadRequest)
			return
		}
	}
	// Battlefield Support Points in place of 'Mech Commander: a checkbox, on when sent as 1 (only a campaign that offers it).
	mechCommander := r.PostFormValue("bsp") != "1"
	if !mechCommander && !c.BSPOption {
		http.Error(w, "This campaign plays 'Mech Commander only.", http.StatusBadRequest)
		return
	}
	// The handicap rule: a checkbox, on when sent as 1 (only a campaign that offers it may turn it on).
	handicap := r.PostFormValue("handicap") == "1"
	if handicap && !c.HandicapOption {
		http.Error(w, "This campaign has no handicap rule.", http.StatusBadRequest)
		return
	}
	// The star system the command is at (any system on the star map, by its name, case ignored; left out, unchanged; empty, its region's first hiring hall),
	// and the Tracking Jumps rule, which needs one.
	jumps, system := r.PostFormValue("jumps") == "1", run.System
	if _, sent := r.PostForm["system"]; sent { // left out, it stays as it is
		system = ""
	}
	if raw := strings.TrimSpace(r.PostFormValue("system")); raw != "" {
		m, err := starmap.Load()
		if err != nil {
			http.Error(w, "cannot read the star map", http.StatusInternalServerError)
			return
		}
		if system, ok = m.SystemNamed(raw); !ok {
			http.Error(w, "Name the star system the command is at, as the star map names it.", http.StatusBadRequest)
			return
		}
	}
	if system == "" {
		system = commandSystem(c, "", location)
	}
	if jumps && !c.TrackingJumps() {
		http.Error(w, "This campaign doesn't track jumps.", http.StatusBadRequest)
		return
	}
	if jumps && system == "" {
		http.Error(w, "Tracking Jumps needs the star system the command is at.", http.StatusBadRequest)
		return
	}
	switch err := s.store.SetStanding(r.Context(), pt.ID, c.Key, storage.Standing{Scale: scale, Reputation: rep, Location: location, Faction: faction, Month: month, Handicap: handicap, TrackingJumps: jumps, System: system, MechCommander: mechCommander}); {
	case errors.Is(err, sql.ErrNoRows):
		http.Error(w, "This campaign hasn't been started.", http.StatusNotFound)
		return
	case err != nil:
		http.Error(w, "could not save the Scale and Reputation", http.StatusInternalServerError)
		return
	}
	var changes []string
	if scale != run.Scale {
		changes = append(changes, fmt.Sprintf("the Scale to %d", scale))
	}
	if rep != run.Reputation {
		changes = append(changes, fmt.Sprintf("the Reputation to %d", rep))
	}
	if location != run.Location {
		changes = append(changes, "the region to the "+location)
	}
	if faction != run.Faction {
		changes = append(changes, "the faction to "+content.FactionLabel(faction))
	}
	if month != run.Month {
		changes = append(changes, "the month to "+content.MonthLabel(month))
	}
	if mechCommander != run.MechCommander {
		changes = append(changes, map[bool]string{true: "'Mech Commander", false: "Battlefield Support Points"}[mechCommander])
	}
	if handicap != run.Handicap {
		changes = append(changes, map[bool]string{true: "the handicap rule on", false: "the handicap rule off"}[handicap])
	}
	if system != run.System {
		changes = append(changes, map[bool]string{true: "the system to " + c.SystemLabel(system), false: "no system"}[system != ""])
	}
	if jumps != run.TrackingJumps {
		changes = append(changes, map[bool]string{true: "Tracking Jumps on", false: "Tracking Jumps off"}[jumps])
	}
	if len(changes) > 0 {
		s.logHistory(r, pt.ID, c.Key, storage.HistoryCorrections, 0, "Set "+joinNames(changes)+" (Advanced Management).")
	}
	w.WriteHeader(http.StatusNoContent)
}

// parseScaleReputation reads a command's Scale and Reputation as the player sets them (Advanced Management, and an import).
func parseScaleReputation(r *http.Request, c *content.Campaign) (scale, rep int, err error) {
	scale, err = strconv.Atoi(strings.TrimSpace(r.PostFormValue("scale")))
	if err != nil || scale < 1 || scale > c.MaxScale {
		return 0, 0, fmt.Errorf("The Scale must be a whole number from 1 to %d.", c.MaxScale)
	}
	rep, err = strconv.Atoi(strings.TrimSpace(r.PostFormValue("reputation")))
	if err != nil || rep < minReputation || rep > maxReputation {
		return 0, 0, fmt.Errorf("The Reputation must be a whole number from %d to %d.", minReputation, maxReputation)
	}
	return scale, rep, nil
}

// parseFaction reads the faction a Hot Spots command chose: one of the campaign's factions (its own spelling), or "" for Custom; false for anything else.
func parseFaction(raw string, c *content.Campaign) (string, bool) {
	if strings.EqualFold(strings.TrimSpace(raw), content.CustomFaction) {
		return "", true
	}
	f, ok := c.FactionNamed(raw)
	return f.Name, ok
}

// runCampaign is a campaign as one of its runs sees it: a Hot Spots command's purchases offer its faction's units (content.Campaign.ForFaction), and its
// pages are titled after the region it is in (content.Campaign.InRegion: "Hot Spots: Hinterlands").
func runCampaign(c *content.Campaign, run storage.CampaignRun) *content.Campaign {
	c = c.ForRun(run.Campaign, run.RunID)
	if c.HotSpots() {
		c = c.ForFaction(run.Faction).InRegion(run.Location).WithMechCommander(run.MechCommander)
	}
	return c
}

// factionIcon is the URL of a faction's emblem (static/faction-<name>.png, from MekBay's app), or the site's emblem for Custom ("") and a faction with none.
func factionIcon(name string) string {
	if name == "" {
		return "/static/emblem.png"
	}
	file := "static/faction-" + strings.ReplaceAll(strings.ToLower(name), " ", "-") + ".png"
	if _, err := fs.Stat(assets, file); err != nil {
		return "/static/emblem.png"
	}
	return "/" + file
}

// FactionsJSON is the campaign's factions for the start wizard: name, era, regions (none: every region) and emblem.
func (p Page) FactionsJSON() string {
	type faction struct {
		content.FactionChoice
		Icon string `json:"icon"`
	}
	list := []faction{}
	if p.Campaign != nil {
		for _, f := range p.Campaign.Factions {
			list = append(list, faction{f, factionIcon(f.Name)})
		}
	}
	b, _ := json.Marshal(list)
	return string(b)
}

// MonthText names a Hot Spots command's campaign month ("April 3151"), or "" for none; MonthValue is it as a month box's value (YYYY-MM).
func (p Page) MonthText() string { return content.MonthLabel(p.Run.Month) }

// MonthValue: see MonthText.
func (p Page) MonthValue() string { return content.MonthValue(p.Run.Month) }

// AverageHandicap is a Hot Spots command's handicap (p. 35) as its living named pilots stand: the average of theirs, rounded up. A track averages only the
// pilots it fields.
func (p Page) AverageHandicap() int {
	var hs []int
	for _, v := range p.Pilots {
		if !v.Fallen {
			hs = append(hs, v.Handicap)
		}
	}
	return pilot.AverageHandicap(hs)
}

// FactionIcon is the emblem of the run's faction (a Hot Spots command's; the site's emblem for Custom).
func (p Page) FactionIcon() string { return factionIcon(p.Run.Faction) }

// RegionBanner is the banner of the region a Hot Spots command is in, for its pages' head (the crest template): the campaign's own banner (Intro.md image)
// where there is no region to show (the campaign's own page) or none for it; "" for any other page.
func (p Page) RegionBanner() string {
	if !p.Campaign.HotSpots() {
		return ""
	}
	if u := p.Campaign.RegionBannerURL(p.Run.Location); u != "" {
		return u
	}
	return p.Campaign.ImageURL()
}
