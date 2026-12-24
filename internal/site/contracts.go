package site

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/starmap"
	"github.com/davidzech/Battletech/internal/storage"
)

// A Hot Spots command's life cycle (Hot Spots: Draconis Reach pp. 25-29, 36, the monthly loop p. 14): it signs a contract (the terms offered and the terms it
// negotiated, hotspots.Negotiate), paying its share of the transport; every month it pays maintenance (500 SP × Scale, under contract or not, at the last Contract
// Scale between contracts) and, under contract, collects Base Pay; when the contract is over it ends it, victorious (+1 Reputation) or not, or breaks it (−3,
// −1 under the escape clause). The month the contract is signed in is its first: signing pays that month's Base Pay, and its maintenance unless already paid.
// Next month pays only the month it moves into, so a command's first month costs nothing if it passes without a contract.
// A contract is signed from an offer: a hot spot of the books (HotSpots.md) or a hiring hall's random contract of the month (contractoffers.go). Tracks, combat pay, support and salvage come later. The warchest may go below
// zero for maintenance and transport (the book's Warchest Debt, whose rules come later too).

// contractProblem is a contract request refused, with its status and the message the page shows.
type contractProblem struct {
	status int
	msg    string
}

func (p contractProblem) Error() string { return p.msg }

func contractConflict(msg string) error { return contractProblem{http.StatusConflict, msg} }

// editHotSpots runs a contract change for a Hot Spots command (runRequest's checks first) and answers a refusal; ok says it was made.
func (s *Server) editHotSpots(w http.ResponseWriter, r *http.Request, c *content.Campaign, key string, playthroughID string, edit func(e *storage.HotSpotsEdit) error) (storage.HotSpotsEdit, bool) {
	e, err := s.store.EditHotSpots(r.Context(), playthroughID, key, func(e *storage.HotSpotsEdit) error {
		if e.Month == 0 { // a command from before months: it is in the campaign's first
			e.Month = c.StartMonth
		}
		return edit(e)
	})
	var p contractProblem
	var battle storage.BattleInProgressError
	switch {
	case errors.As(err, &p):
		http.Error(w, p.msg, p.status)
		return e, false
	case errors.Is(err, storage.ErrUnderContract):
		http.Error(w, "The command is already under contract.", http.StatusConflict)
		return e, false
	case errors.As(err, &battle):
		http.Error(w, battleRefusal(c, battle), http.StatusConflict)
		return e, false
	case errors.Is(err, storage.ErrNoHangar):
		http.Error(w, noHangarMessage, http.StatusConflict)
		return e, false
	case errors.Is(err, sql.ErrNoRows):
		http.Error(w, "This campaign hasn't been started.", http.StatusNotFound)
		return e, false
	case err != nil:
		log.Printf("edit a Hot Spots command: %v", err)
		http.Error(w, "could not save the contract", http.StatusInternalServerError)
		return e, false
	}
	return e, true
}

// hotSpotsRequest is runRequest for a Hot Spots command's contract endpoints.
func (s *Server) hotSpotsRequest(w http.ResponseWriter, r *http.Request) (storage.Playthrough, *content.Campaign, storage.CampaignRun, bool) {
	pt, c, run, ok := s.runRequest(w, r)
	if ok && !c.HotSpots() {
		http.Error(w, "Only a Hot Spots command takes contracts.", http.StatusBadRequest)
		return pt, c, run, false
	}
	return pt, c, run, ok
}

func formSteps(r *http.Request, prefix string) hotspots.Steps {
	var s hotspots.Steps
	for _, t := range hotspots.Terms {
		n, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue(prefix + t.Key)))
		s = s.Set(t.Key, n)
	}
	return s
}

// termsText lists a contract's terms: "Base Pay 110%, Command House, ...".
func termsText(s hotspots.Steps) string {
	parts := make([]string, 0, len(hotspots.Terms))
	for _, t := range hotspots.Terms {
		parts = append(parts, t.Name+" "+s.Label(t.Key))
	}
	return strings.Join(parts, ", ")
}

// signedSP is an SP amount with its sign, as history lines write it: "+1,100 SP", "−500 SP".
func signedSP(n int) string {
	if n < 0 {
		return "−" + format.Commas(-n) + " SP"
	}
	return "+" + format.Commas(n) + " SP"
}

// signContract is POST /api/hotspots/contract/sign: the contract (a hot spot's contract id, or this month's random offer at the hall the command is at), the
// Contract Scale, and each term's step agreed (agreed_<term>), negotiated from the steps offered within the contract's limits. The command moves to the
// contract's system. Its transport is the generic 300 SP × Scale or, for a command that tracks jumps, the route's (50 SP + 50 SP per jump) × Scale from where
// it is; either way the transportation term covers its share.
func (s *Server) signContract(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	scale, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("scale")))
	if err != nil || scale < 1 || scale > c.MaxScale {
		http.Error(w, fmt.Sprintf("The Contract Scale is 1 to %d.", c.MaxScale), http.StatusBadRequest)
		return
	}
	agreed := formSteps(r, "agreed_")
	state, err := s.store.HotSpots(r.Context(), pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return
	}
	var offer offerFrom
	var name, employer, kind string
	var months int
	var offered hotspots.Steps
	tracking := c.TrackingJumps() && run.TrackingJumps
	var transport, basePay, month, warchestWas int
	var debtNote string
	var neg hotspots.Negotiation
	var trip tripInfo
	e, ok := s.editHotSpots(w, r, c, c.Key, pt.ID, func(e *storage.HotSpotsEdit) error {
		if e.Active != nil {
			return contractConflict("The command is already under contract: " + e.Active.Name + ".")
		}
		if e.Trip != nil {
			return contractConflict("The command is travelling to " + c.SystemLabel(e.Trip.To) + ": it signs once it is there.")
		}
		var err error
		month = e.Month
		at := commandSystem(c, e.System, run.Location)
		if offer, err = findOffer(c, pt.ID, run, at, month, state.Contracts, r.PostFormValue("contract")); err != nil {
			return err
		}
		name, employer, kind, months, offered = offer.Name, offer.Employer, offer.Type, offer.Months, offer.Offered
		if offer.Scale > 0 && scale != offer.Scale {
			return contractProblem{http.StatusBadRequest, fmt.Sprintf("%s must be taken at Contract Scale %d.", name, offer.Scale)}
		}
		if err = offer.Limits.Check(offered, agreed); err != nil {
			return contractProblem{http.StatusBadRequest, negotiationMessage(err)}
		}
		if neg, err = hotspots.Negotiate(offered, agreed, scale, e.Reputation); err != nil {
			return contractProblem{http.StatusBadRequest, negotiationMessage(err)}
		}
		if trip, err = planTrip(c, at, offer.System, month, tracking); err != nil {
			return err
		}
		transport, basePay = agreed.TransportCost(scale), agreed.MonthlyBasePay(scale)
		if tracking {
			transport = agreed.TransportShare(hotspots.JumpTransport(trip.route.Jumps, scale))
		}
		e.Scale = scale
		travel := 0
		if tracking { // 4 jumps or more take months of travel before the contract's own
			travel = hotspots.TravelMonths(trip.route.Jumps)
		}
		e.System = trip.to
		if travel > 0 { // it sets out: each month of travel takes it 4 jumps along the route (Next month), the last into the contract's system
			e.System = trip.from
		}
		basePay = agreed.ContractMonthPay(1, travel, months, scale) // the month it is signed in is its first; its maintenance was paid as it began
		warchestWas = e.Warchest
		debtNote = settle(e, month, transport, basePay)
		e.Sign = &storage.Contract{Name: name, Employer: employer, Kind: kind, Months: months, Scale: scale, Offered: offered, Terms: agreed, ReputationUsed: neg.Reputation,
			SignedMonth: month, MonthsPaid: 1, Travel: travel,
			Origin: trip.from, Destination: trip.to, Jumps: trip.route.Jumps, Offer: offer.Offer}
		if offer.Random { // its tracks, rolled now (a hot spot's are its mission brief's), the same for the same offer
			e.Sign.Tracks, e.Sign.TracksRolled = hotspots.RollTracks(kind, months, hotspots.Seed(pt.ID, c.Key, offer.Offer, "tracks"))
		}
		return nil
	})
	if !ok {
		return
	}
	with := ""
	if employer != "" {
		with = " with " + employer
	}
	line := fmt.Sprintf("Signed %s%s (%s, %s, Scale %d): %s.", name, with, kind, monthsText(months), scale, termsText(agreed))
	if neg.Raised > 0 {
		line += " " + negotiatedText(neg)
	}
	line += " " + trip.text(c, tracking)
	if transport > 0 {
		line += fmt.Sprintf(" Transport %s.", signedSP(-transport))
	}
	if e.Sign.TracksRolled {
		line += " " + tracksText(*e.Sign)
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, e.Warchest-warchestWas, line+debtNote)
	s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, 0, monthText(month, e.Sign, 0, basePay))
	s.recordCheckpoint(r.Context(), pt.ID, c.Key, "Signed "+name)
	w.WriteHeader(http.StatusNoContent)
}

// settle moves a month's or a signing's money (p. 36): what the command gains first, half of it to Warchest Debt while there is one, then the costs
// (maintenance, transport), from the warchest and beyond it into debt. It keeps when the debt began, and answers a note for the history line ("" when there is
// no debt before or after).
func settle(e *storage.HotSpotsEdit, month, cost, gain int) string {
	l := hotspots.Ledger{Warchest: e.Warchest, Debt: e.Debt}
	before := l.Debt
	toDebt := l.Gain(gain)
	l.Charge(cost)
	e.Warchest, e.Debt = l.Warchest, l.Debt
	switch {
	case before == 0 && l.Debt > 0:
		e.DebtSince = month
		return fmt.Sprintf(" The warchest can't cover it: Warchest Debt %s SP.", format.Commas(l.Debt))
	case before > 0 && l.Debt == 0:
		e.DebtSince = 0
		return " Warchest Debt paid off."
	case before > 0:
		note := fmt.Sprintf(" Warchest Debt %s SP", format.Commas(l.Debt))
		if toDebt > 0 {
			note += fmt.Sprintf(" (%s SP of the pay to it)", format.Commas(toDebt))
		}
		return note + "."
	}
	return ""
}

// payDebt is POST /api/hotspots/debt/pay: pays Warchest Debt from the warchest, as much of it as the warchest holds.
func (s *Server) payDebt(w http.ResponseWriter, r *http.Request) {
	pt, c, _, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	var paid int
	var line string
	_, ok = s.editHotSpots(w, r, c, c.Key, pt.ID, func(e *storage.HotSpotsEdit) error {
		if e.Debt == 0 {
			return contractConflict("The command owes no Warchest Debt.")
		}
		l := hotspots.Ledger{Warchest: e.Warchest, Debt: e.Debt}
		if paid = l.PayDebt(); paid == 0 {
			return contractConflict("The warchest is empty.")
		}
		e.Warchest, e.Debt = l.Warchest, l.Debt
		line = fmt.Sprintf("Paid %s SP of Warchest Debt; %s SP left.", format.Commas(paid), format.Commas(l.Debt))
		if l.Debt == 0 {
			e.DebtSince = 0
			line = fmt.Sprintf("Paid off the Warchest Debt (%s SP).", format.Commas(paid))
		}
		return nil
	})
	if !ok {
		return
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, -paid, line)
	s.recordCheckpoint(r.Context(), pt.ID, c.Key, "Paid debt")
	w.WriteHeader(http.StatusNoContent)
}

// inDebtMessage refuses spending while a Hot Spots command owes Warchest Debt (p. 36).
const inDebtMessage = "The command is in Warchest Debt: it can't buy services or equipment or improve its pilots until the debt is paid."

// tracksText is a contract's tracks as rolled, in the Signed history line: "Tracks: none." or "Tracks: Recon as Attacker in May 3151, Strike as
// Attacker in June 3151."
func tracksText(ct storage.Contract) string {
	if len(ct.Tracks) == 0 {
		return "Tracks: none."
	}
	parts := make([]string, len(ct.Tracks))
	for i, t := range ct.Tracks {
		parts[i] = fmt.Sprintf("%s as %s in %s", t.Type, t.Role, content.MonthLabel(ct.SignedMonth+ct.Travel+t.Month-1))
	}
	return "Tracks: " + strings.Join(parts, ", ") + "."
}

// tripInfo is the trip a contract takes a command on: from the system it is at to the contract's, and the jump route between them (a command that tracks
// jumps; else only its ends).
type tripInfo struct {
	from, to string
	route    starmap.Route
}

// planTrip checks a contract's destination (a system on the map in the month's era) and, for a command that tracks jumps, finds the route there from where
// the command is; a refusal is a contractProblem.
func planTrip(c *content.Campaign, from, dest string, month int, tracking bool) (tripInfo, error) {
	m, era := eraAt(month)
	if m == nil {
		return tripInfo{}, errors.New("the star map could not be read")
	}
	to, ok := m.SystemNamed(dest)
	if !ok || !m.Shown(to, era) {
		return tripInfo{}, contractProblem{http.StatusBadRequest, fmt.Sprintf("There is no system called %s on the map in %s.", dest, m.Eras[era].Name)}
	}
	t := tripInfo{from: from, to: to}
	if !tracking {
		return t, nil
	}
	if from == "" {
		return t, contractProblem{http.StatusConflict, "The command is at no star system: set where it is in Advanced Management first."}
	}
	if t.route, ok = m.RouteIn(era, from, to); !ok {
		return t, contractProblem{http.StatusBadRequest, fmt.Sprintf("%s can’t be reached from %s in jumps of %d LY or less.", c.SystemLabel(to), c.SystemLabel(from), starmap.JumpLY)}
	}
	return t, nil
}

// travelPosition is where a contract's trip has taken the command by its month paid last: 4 jumps along the route for each travel month gone by (the route
// as the map plots it in the month it was signed), and its destination once the travel months are over; "" if the route can't be plotted.
func travelPosition(ct storage.Contract) string {
	if ct.MonthsPaid > ct.Travel || ct.Origin == "" {
		return ct.Destination
	}
	m, era := eraAt(ct.SignedMonth)
	if m == nil {
		return ""
	}
	rt, ok := m.RouteIn(era, ct.Origin, ct.Destination)
	if !ok || len(rt.Path) == 0 {
		return ""
	}
	return rt.Path[min(hotspots.JumpsPerMonth*(ct.MonthsPaid-1), len(rt.Path)-1)]
}

// text is the trip in the Signed history line: "To Tikonov from Tybalt: 1 jump, 25.3 LY, under a month." (Tracking Jumps) or "To Tikonov.".
func (t tripInfo) text(c *content.Campaign, tracking bool) string {
	if !tracking || t.from == "" {
		return "To " + c.SystemLabel(t.to) + "."
	}
	if t.route.Jumps == 0 {
		return "At " + c.SystemLabel(t.to) + ", no jumps."
	}
	return fmt.Sprintf("To %s from %s: %s, %.1f LY, %s.", c.SystemLabel(t.to), c.SystemLabel(t.from), jumpsText(t.route.Jumps), t.route.LY, travelText(t.route.Jumps))
}

func jumpsText(n int) string {
	if n == 1 {
		return "1 jump"
	}
	return fmt.Sprintf("%d jumps", n)
}

// travelText is how long a trip of so many jumps takes: "under a month" for 3 or fewer, else its months of travel.
func travelText(jumps int) string {
	if m := hotspots.TravelMonths(jumps); m > 0 {
		return monthsText(m) + " of travel"
	}
	return "under a month"
}

// negotiationMessage is a refused negotiation as the page says it.
func negotiationMessage(err error) string {
	msg := strings.TrimPrefix(err.Error(), hotspots.ErrNotNegotiable.Error()+": ")
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

func negotiatedText(n hotspots.Negotiation) string {
	var parts []string
	if n.Reputation > 0 {
		parts = append(parts, fmt.Sprintf("%d with Reputation", n.Reputation))
	}
	if n.Sacrifices > 0 {
		parts = append(parts, fmt.Sprintf("%d by sacrificing %d", n.Sacrifices, n.Lowered))
	}
	return fmt.Sprintf("Negotiated %d %s up: %s.", n.Raised, map[bool]string{true: "step", false: "steps"}[n.Raised == 1], strings.Join(parts, ", "))
}

func monthsText(n int) string {
	if n == 1 {
		return "1 month"
	}
	return fmt.Sprintf("%d months", n)
}

// monthText is the history line of a month paid: "May 3151: Base Pay +1,100 SP (Sundown, month 2 of 3), maintenance −1,000 SP." A contract given is the one
// whose Base Pay it collected (its MonthsPaid already counting this month).
func monthText(month int, ct *storage.Contract, maintenance, basePay int) string {
	var parts []string
	switch {
	case ct != nil && ct.Travelling():
		parts = append(parts, fmt.Sprintf("travelling to %s (month %d of %d)", ct.Name, ct.MonthsPaid, ct.Travel))
		if basePay > 0 {
			parts = append(parts, "Base Pay "+signedSP(basePay)+" (the transportation term's)")
		}
	case ct != nil:
		parts = append(parts, fmt.Sprintf("Base Pay %s (%s, month %d of %d)", signedSP(basePay), ct.Name, ct.MonthsPaid-ct.Travel, ct.Months))
	}
	if maintenance > 0 {
		parts = append(parts, "maintenance "+signedSP(-maintenance))
	}
	if ct == nil {
		parts = append(parts, "no contract")
	}
	return content.MonthLabel(month) + ": " + strings.Join(parts, ", ") + "."
}

// nextMonth is POST /api/hotspots/month/next: the command's month moves on, paying the new month's maintenance and collecting what the contract pays for it
// (a travel month's Base Pay at the transportation percentage, if covered). One click is one month; the month the command is in is always taken as paid (its
// first, as the command begins). Maintenance runs into Warchest Debt when the warchest can't cover it, and a debt reaching another 6 months costs 1
// Reputation. Refused while a contract in force has no months left: it must be ended first. travel=1 moves through all the trip's travel months at once, to
// the month the command arrives in (Travel).
func (s *Server) nextMonth(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	if msg, err := s.tracksDue(r.Context(), pt.ID, c, run.Month, true); err != nil {
		http.Error(w, "could not read the tracks", http.StatusInternalServerError)
		return
	} else if msg != "" {
		http.Error(w, msg, http.StatusConflict)
		return
	}
	travel := r.PostFormValue("travel") == "1"
	if !travel {
		if msg, err := s.guidedMonth(r.Context(), pt.ID, c); err != nil {
			http.Error(w, "could not read the contracts", http.StatusInternalServerError)
			return
		} else if msg != "" {
			http.Error(w, msg, http.StatusConflict)
			return
		}
	}
	type logged struct {
		line string
		sp   int
	}
	var lines []logged
	e, ok := s.editHotSpots(w, r, c, c.Key, pt.ID, func(e *storage.HotSpotsEdit) error {
		if a := e.Active; a != nil && a.MonthsLeft() == 0 {
			return contractConflict(fmt.Sprintf("%s's %s are over: end the contract first.", a.Name, monthsText(a.Months)))
		}
		n := 1
		if travel { // the whole trip at once: every travel month left, to the one it arrives in
			switch a := e.Active; {
			case e.Trip != nil:
				n = e.Trip.Months - e.Trip.Done
			case a != nil && a.Travelling():
				n = a.Travel - a.MonthsPaid + 1
			default:
				return contractConflict("The command isn't travelling.")
			}
		}
		for range n {
			line, sp := advanceMonth(c, e)
			lines = append(lines, logged{line, sp})
		}
		return nil
	})
	if !ok {
		return
	}
	for _, l := range lines {
		s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, l.sp, l.line)
	}
	if line, err := s.recoverScrap(r, pt, c, e.Month); err != nil {
		log.Printf("recover a scrapyard wreck: %v", err)
	} else if line != "" {
		s.logHistory(r, pt.ID, c.Key, storage.HistoryHangar, 0, line)
	}
	s.recordCheckpoint(r.Context(), pt.ID, c.Key, content.MonthLabel(e.Month))
	w.WriteHeader(http.StatusNoContent)
}

// advanceMonth moves a command on a month: that month's maintenance, what the contract pays for it, the trip's next 4 jumps while it travels (arriving as the
// contract's own months begin), and Warchest Debt's Reputation cost. It answers the month's history line and what it did to the warchest.
func advanceMonth(c *content.Campaign, e *storage.HotSpotsEdit) (string, int) {
	// Waiting at a hiring hall, not under contract nor setting out, the month's maintenance may be the hall's reduced rate.
	atHall := e.Active == nil && e.Trip == nil && isHall(c, e.System, e.Month+1)
	e.Month++
	e.PaidMonth = e.Month
	m, pay := e.Hall.Month(max(e.Scale, 1), atHall), 0
	moved := ""
	if e.Trip != nil && e.Active == nil {
		moved = advanceTrip(c, e)
	}
	if a := e.Active; a != nil {
		a.MonthsPaid++
		pay = a.Terms.ContractMonthPay(a.MonthsPaid, a.Travel, a.Months, a.Scale)
		if a.Travel > 0 && a.MonthsPaid <= a.Travel+1 { // under way: 4 jumps a month, arriving as the contract's own months begin
			if at := travelPosition(*a); at != "" && at != e.System {
				e.System = at
				if at == a.Destination {
					moved = " Arrived at " + c.SystemLabel(at) + "."
				} else {
					moved = " Jumped on to " + c.SystemLabel(at) + "."
				}
			}
		}
	}
	penalty := 0
	if e.Debt > 0 {
		penalty = hotspots.DebtPenalty(e.DebtSince, e.Month)
	}
	was := e.Warchest
	if a := e.Active; a != nil && defersMaintenance(c, *a) { // the pirate's maintenance waits for the contract's end
		a.Deferred += m
		moved += fmt.Sprintf(" Maintenance deferred until the contract ends (%s SP so far).", format.Commas(a.Deferred))
		m = 0
	}
	note := settle(e, e.Month, m, pay)
	if penalty != 0 {
		e.Reputation += penalty
		note += fmt.Sprintf(" %s in Warchest Debt: Reputation %d.", monthsText(e.Month-e.DebtSince), penalty)
	}
	if atHall && m == hotspots.HallMaintenance {
		moved += fmt.Sprintf(" Reduced maintenance at the hiring hall (%d of %d months).", e.Hall.Used, hotspots.HallMaintenanceMonths)
	}
	return monthText(e.Month, e.Active, m, pay) + moved + note, e.Warchest - was
}

// endContract is POST /api/hotspots/contract/end: outcome victory (+1 Reputation), completed (no victory) or broken (−3 Reputation; escape=1 for the escape
// clause, −1). A contract may end before its months are up (its tracks are done). return=1 takes the command back to the hiring hall it signed the contract
// at, free: a contract taken at a hiring hall includes the trip back (p. 26); not a broken one. ransom (repeated) names the units the other side salvaged that
// the command buys back (ransom.go), broken or not.
func (s *Server) endContract(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	if msg, err := s.tracksDue(r.Context(), pt.ID, c, run.Month, false); err != nil {
		http.Error(w, "could not read the tracks", http.StatusInternalServerError)
		return
	} else if msg != "" {
		http.Error(w, msg, http.StatusConflict)
		return
	}
	outcome := r.PostFormValue("outcome")
	escape := r.PostFormValue("escape") == "1"
	switch outcome {
	case storage.ContractVictory, storage.ContractCompleted, storage.ContractBroken:
	default:
		http.Error(w, "Say how the contract ended: a victory, without one, or broken.", http.StatusBadRequest)
		return
	}
	// A guided contract ends by its tracks (Complete contract), or is broken.
	if outcome != storage.ContractBroken {
		if st, err := s.store.HotSpots(r.Context(), pt.ID, c.Key); err != nil {
			http.Error(w, "could not read the contracts", http.StatusInternalServerError)
			return
		} else if ct, ok := activeContract(st); ok {
			if _, guided := guideFor(pt.ID, c, ct, st.Tracks); guided {
				http.Error(w, ct.Name+" is completed by its tracks: complete it from its card once they are over.", http.StatusConflict)
				return
			}
		}
	}
	s.finishContract(w, r, pt, c, run, outcome, escape, r.PostFormValue("return") == "1", false)
}

// completeContract is POST /api/hotspots/contract/complete: a guided contract whose tracks are over (or whose next track the command declines) ends: the
// months it has left are paid, then it ends in victory or not as its brief says (a random contract's victory, the books' silence, as victory=1 says);
// return=1 and ransom as End contract's.
func (s *Server) completeContract(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	if msg, err := s.tracksDue(r.Context(), pt.ID, c, run.Month, false); err != nil {
		http.Error(w, "could not read the tracks", http.StatusInternalServerError)
		return
	} else if msg != "" {
		http.Error(w, msg, http.StatusConflict)
		return
	}
	st, err := s.store.HotSpots(r.Context(), pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return
	}
	ct, ok := activeContract(st)
	if !ok {
		http.Error(w, "The command has no contract in force.", http.StatusConflict)
		return
	}
	g, guided := guideFor(pt.ID, c, ct, st.Tracks)
	switch {
	case !guided:
		http.Error(w, ct.Name+" isn't guided by its tracks: end it instead.", http.StatusConflict)
		return
	case ct.Travelling():
		http.Error(w, "The command is still on its way to the contract.", http.StatusConflict)
		return
	case !g.Over:
		http.Error(w, fmt.Sprintf("%s has tracks to fight: track %d, %s, is next.", ct.Name, g.Next.N, g.Next.Type), http.StatusConflict)
		return
	}
	outcome := storage.ContractCompleted
	if g.Known && g.Victory || !g.Known && r.PostFormValue("victory") == "1" {
		outcome = storage.ContractVictory
	}
	s.finishContract(w, r, pt, c, run, outcome, false, r.PostFormValue("return") == "1", true)
}

// finishContract ends the command's contract: as End contract says, or (complete) after paying the months it has left, as Complete contract does.
func (s *Server) finishContract(w http.ResponseWriter, r *http.Request, pt storage.Playthrough, c *content.Campaign, run storage.CampaignRun, outcome string, escape,
	goBack, complete bool) {
	delta := 0
	switch outcome {
	case storage.ContractVictory:
		delta = hotspots.ReputationVictory
	case storage.ContractBroken:
		delta = hotspots.ReputationBreak
		if escape {
			delta = hotspots.ReputationBreakEscaped
		}
	}
	type logged struct {
		line string
		sp   int
	}
	var months []logged
	tracking := c.TrackingJumps() && run.TrackingJumps
	state, err := s.store.HotSpots(r.Context(), pt.ID, c.Key)
	if err != nil {
		http.Error(w, "could not read the contracts", http.StatusInternalServerError)
		return
	}
	var ransomCost int
	var ransomLine string
	var special string // Act of Piracy's payment and Reputation roll, or the Game Worlds' trophy, for the history line
	var specialSP, warchestWas int
	var ended storage.Contract
	var returned string
	var homeward *storage.Trip
	e, ok := s.editHotSpots(w, r, c, c.Key, pt.ID, func(e *storage.HotSpotsEdit) error {
		if e.Active == nil {
			return contractConflict("The command has no contract in force.")
		}
		if complete { // the months it has left, each paid as Next month pays it
			for range e.Active.MonthsLeft() {
				line, sp := advanceMonth(c, e)
				months = append(months, logged{line, sp})
			}
		}
		if goBack {
			hall := returnHall(*e.Active, commandSystem(c, e.System, run.Location))
			if hall == "" || outcome == storage.ContractBroken {
				return contractProblem{http.StatusBadRequest, "Only a contract taken at a hiring hall, and not broken, includes the trip back."}
			}
			returned = hall
			// With Tracking Jumps a trip back of 4 jumps or more takes months, as the way out did: the transport is the contract's, the maintenance the
			// command's.
			if from := commandSystem(c, e.System, run.Location); tracking {
				if m, era := eraAt(e.Month); m != nil {
					if rt, ok := m.RouteIn(era, from, hall); ok && hotspots.TravelMonths(rt.Jumps) > 0 {
						homeward = &storage.Trip{Kind: storage.TripReturn, From: from, To: hall, SetOut: e.Month, Months: hotspots.TravelMonths(rt.Jumps)}
						e.Trip = homeward
					}
				}
			}
			if homeward == nil {
				e.System = hall
			}
		}
		e.Active.Outcome, e.Active.EndedMonth = outcome, e.Month
		e.Reputation += delta
		ended = *e.Active
		warchestWas = e.Warchest
		if outcome != storage.ContractBroken {
			if pay, rep, text := piracyEnd(pt.ID, c, ended, state.Tracks, outcome == storage.ContractVictory); text != "" {
				special = text + settle(e, e.Month, 0, pay)
				e.Reputation += rep
			}
		}
		if h, _, ok := contractBrief(c, ended); ok && h.Brief.Special == content.SpecialDuels && outcome == storage.ContractVictory {
			if trophy := duelTrophy(ended, state.Tracks); trophy > 0 {
				special = fmt.Sprintf(" The tournament trophy: %s SP.", format.Commas(trophy)) + settle(e, e.Month, 0, trophy)
			}
		}
		if h, side, ok := contractBrief(c, ended); ok && outcome == storage.ContractVictory {
			if bonus := h.Brief.VictoryBonus(briefResults(side, ended, state.Tracks), ended.Scale); bonus > 0 {
				special += fmt.Sprintf(" The brief's victory bonus: %s SP.", format.Commas(bonus)) + settle(e, e.Month, 0, bonus)
			}
		}
		if h, side, ok := contractBrief(c, ended); ok && outcome != storage.ContractBroken {
			if n := h.Brief.ReputationChange(side, briefResults(side, ended, state.Tracks), ended.Scale); n != 0 {
				e.Reputation += n
				special += fmt.Sprintf(" By its brief: Reputation %+d.", n)
			}
		}
		if ended.Deferred > 0 { // after the payouts, the maintenance put off: beyond the warchest, Warchest Debt
			special += fmt.Sprintf(" Deferred maintenance −%s SP.", format.Commas(ended.Deferred)) + settle(e, e.Month, ended.Deferred, 0)
		}
		specialSP = e.Warchest - warchestWas
		if keys := r.PostForm["ransom"]; len(keys) > 0 { // last, from what the warchest holds once the contract is settled
			units, err := chosenRansoms(ransomable(c, ended, state.Tracks), keys)
			if err != nil {
				return err
			}
			ransomCost, ransomLine, err = payRansom(e, hangarGuard(c, ""), ended.Name, units)
			return err
		}
		return nil
	})
	if !ok {
		return
	}
	for _, m := range months {
		s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, m.sp, m.line)
	}
	if len(months) > 0 {
		if line, err := s.recoverScrap(r, pt, c, e.Month); err != nil {
			log.Printf("recover a scrapyard wreck: %v", err)
		} else if line != "" {
			s.logHistory(r, pt.ID, c.Key, storage.HistoryHangar, 0, line)
		}
	}
	var line string
	switch {
	case outcome == storage.ContractVictory:
		line = fmt.Sprintf("Ended %s in victory: Reputation +%d (now %d).", ended.Name, delta, e.Reputation)
	case outcome == storage.ContractCompleted:
		line = fmt.Sprintf("Ended %s without a victory.", ended.Name)
	case escape:
		line = fmt.Sprintf("Broke %s under the escape clause: Reputation −%d (now %d).", ended.Name, -delta, e.Reputation)
	default:
		line = fmt.Sprintf("Broke %s: Reputation −%d (now %d).", ended.Name, -delta, e.Reputation)
	}
	switch {
	case homeward != nil:
		line += fmt.Sprintf(" Set out back to %s: %s of travel, the transport included.", c.SystemLabel(returned), monthsText(homeward.Months))
	case returned != "":
		line += " Returned to " + c.SystemLabel(returned) + "."
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryContract, specialSP, line+special)
	if ransomLine != "" {
		s.logHistory(r, pt.ID, c.Key, storage.HistoryHangar, -ransomCost, ransomLine)
	}
	s.recordCheckpoint(r.Context(), pt.ID, c.Key, "Ended "+ended.Name)
	w.WriteHeader(http.StatusNoContent)
}

// returnHall is the hiring hall a contract can take the command back to when it ends: the hall whose random contract it was (the books' "a contract
// taken at a hiring hall includes the return trip"), if the command isn't there now; "" otherwise. A hot spot's contract has no trip back: the command
// stays where it ended.
func returnHall(ct storage.Contract, at string) string {
	if !strings.HasPrefix(ct.Offer, "random:") || ct.Origin == "" || ct.Origin == at {
		return ""
	}
	return ct.Origin
}

// contractView is a contract as the force page's script shows it.
type contractView struct {
	Seq            int        `json:"seq"`
	Name           string     `json:"name"`
	Employer       string     `json:"employer"`
	Kind           string     `json:"kind"`
	Months         int        `json:"months"`
	MonthsPaid     int        `json:"monthsPaid"`
	Scale          int        `json:"scale"`
	Terms          []termView `json:"terms"`
	ReputationUsed int        `json:"reputationUsed"`
	Signed         string     `json:"signed"` // its first month, "April 3151"
	// ContractMonths names each month of the contract itself ("April 3151"), for the progress bar's segments: its first month follows the travel months (as
	// tracksText counts them).
	ContractMonths []string       `json:"contractMonths"`
	Ended          string         `json:"ended,omitempty"`
	Outcome        string         `json:"outcome,omitempty"`
	BasePay        int            `json:"basePay"` // a month's
	Steps          hotspots.Steps `json:"steps"`
	Origin         string         `json:"origin,omitempty"`      // where it was signed, as players know it
	Destination    string         `json:"destination,omitempty"` // where it took the command
	Jumps          int            `json:"jumps"`
	ReturnTo       string         `json:"returnTo,omitempty"` // the hiring hall ending it can take the command back to
	// Travel is its months of travel before its own (Tracking Jumps, 4+ jumps), TravelPaid how many of them the transportation term pays TravelPay for.
	Travel     int `json:"travel"`
	TravelPaid int `json:"travelPaid"`
	TravelPay  int `json:"travelPay"`
	// Its tracks as rolled (a random contract's), or for a hot spot's the book's mission brief that sets them (Brief, with its intensity, BriefTracks).
	Tracks       []trackView `json:"tracks,omitempty"`
	TracksRolled bool        `json:"tracksRolled"`
	Number       string      `json:"number,omitempty"` // the book's contract number of a hot spot's contract ("565634A")
	Brief        string      `json:"brief,omitempty"`
	BriefTracks  string      `json:"briefTracks,omitempty"`
	// Played are its tracks prepared and fought (tracks.go), oldest first; Complications the roll before each, by its Command rights ("" for none).
	Played        []playedTrack `json:"played"`
	Complications string        `json:"complications,omitempty"`
	// A hot spot with a brief (briefs.go): its tracks are scheduled; whether its side wins so far, and the rule; its special rules; a roving one's system's
	// loot and conditions.
	Scheduled bool `json:"scheduled,omitempty"`
	// Defers is a contract whose maintenance waits for its end (Act of Piracy's pirates), Deferred what it has put off so far.
	Defers   bool `json:"defers,omitempty"`
	Deferred int  `json:"deferred,omitempty"`
	// Hires are the hot spot's temporary hires its side may take (hires.go).
	Hires []hireView `json:"hires,omitempty"`
	// Ransom are the units the other side salvaged on its tracks, which the command may buy back as it ends (ransom.go).
	Ransom []ransomView `json:"ransom,omitempty"`
	// Guide is the contract's next step, when its tracks are known (guide.go): the card then offers only that step.
	Guide *contractGuide `json:"guide,omitempty"`
	// Terrain is what its tracks' terrain rolls start from (terrain.go).
	Terrain      *hotspots.TerrainPlan `json:"terrain,omitempty"`
	Victory      bool                  `json:"victory,omitempty"`
	VictoryNote  string                `json:"victoryNote,omitempty"`
	Special      string                `json:"special,omitempty"`
	Loot         string                `json:"loot,omitempty"`
	LootNote     string                `json:"lootNote,omitempty"`
	OpForFaction string                `json:"opforFaction,omitempty"`
}

// trackView is a track of a contract: its month, type, the command's role, and whether it is this month's or one gone by.
type trackView struct {
	Month string `json:"month"`
	Type  string `json:"type"`
	Role  string `json:"role"`
	Now   bool   `json:"now"`
	Past  bool   `json:"past"`
	// A hot spot's tracks, by its brief (briefs.go): their number, whether they wait on earlier tracks, may be declined, are fought, are the next to
	// prepare, their fixed Scale, no repairs since the last, and a note.
	N        int    `json:"n,omitempty"`
	Pending  bool   `json:"pending,omitempty"`
	Optional bool   `json:"optional,omitempty"`
	Skip     bool   `json:"skip,omitempty"`   // it may be passed over
	Passed   bool   `json:"passed,omitempty"` // and was
	Done     bool   `json:"done,omitempty"`
	Next     bool   `json:"next,omitempty"`
	Scale    int    `json:"scale,omitempty"`
	Carry    bool   `json:"carry,omitempty"`
	Note     string `json:"note,omitempty"`
}

type termView struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Offered string `json:"offered"`
	Step    int    `json:"step"` // the agreed step, against the standard one
}

// hotSpotsView is the force page's contract section (contracts.js): the month and what moving on costs, the contract in force and the ones before, and what
// the Sign contract dialog needs (the Steps Table, the types, the most Scale and the command's Reputation).
type hotSpotsView struct {
	Month     string `json:"month"`
	NextMonth string `json:"nextMonth"`
	// Debt is the command's Warchest Debt (0 for none), owed since DebtSince for DebtMonths; at DebtLimit months it costs Reputation.
	// Trip is the rest of the command's travel (a contract's or a journey's between contracts), month by month, to the month it arrives in (Travel, all at
	// once); none when it isn't travelling.
	Trip []tripMonth `json:"trip,omitempty"`
	// Journey is the command's journey between contracts, while it makes one; Destinations the journeys it may make while it waits (travel.go).
	Journey      *journeyView   `json:"journey,omitempty"`
	Destinations []travelOption `json:"destinations,omitempty"`
	// AtHall is whether the command waits at a hiring hall, and HallLeft its months of reduced maintenance left there (hotspots.HallAllowance).
	AtHall      bool            `json:"atHall"`
	HallLeft    int             `json:"hallLeft"`
	TrackBV     int             `json:"trackBV"` // a track's BV limit a Scale: 'Mech Commander's 3,500, or 3,640 with Battlefield Support Points
	Debt        int             `json:"debt"`
	DebtSince   string          `json:"debtSince,omitempty"`
	DebtMonths  int             `json:"debtMonths"`
	DebtLimit   int             `json:"debtLimit"`
	Scale       int             `json:"scale"`
	Reputation  int             `json:"reputation"`
	Warchest    int             `json:"warchest"`
	Maintenance int             `json:"maintenance"` // a month's, at the command's Scale
	Active      *contractView   `json:"active"`
	Past        []contractView  `json:"past"`
	Terms       []hotspots.Term `json:"terms"`
	Standard    int             `json:"standard"` // the Steps Table's standard step: a term above it is better than standard, below worse
	MaxScale    int             `json:"maxScale"`
	Offers      []offerView     `json:"offers"`         // the contracts it can sign (contractoffers.go)
	Keep        []keepView      `json:"keep,omitempty"` // temporary hires it may keep after the contract it ended (hires.go)
	// Where the command is (the star map's name and as players know it), the star map's era for its month, its data (for the destination's suggestions) and
	// whether the command tracks jumps (the transport is then the route's).
	System        string `json:"system"`
	SystemLabel   string `json:"systemLabel"`
	Era           string `json:"era"`
	MapData       string `json:"mapData"`
	TrackingJumps bool   `json:"trackingJumps"`
}

func viewContract(c *content.Campaign, ct storage.Contract, at string) contractView {
	v := contractView{Seq: ct.Seq, Name: ct.Name, Employer: ct.Employer, Kind: ct.Kind, Months: ct.Months, MonthsPaid: ct.MonthsPaid, Scale: ct.Scale,
		ReputationUsed: ct.ReputationUsed, Signed: content.MonthLabel(ct.SignedMonth), ContractMonths: monthLabels(ct.SignedMonth+ct.Travel, ct.Months), Outcome: ct.Outcome, BasePay: ct.Terms.MonthlyBasePay(ct.Scale), Steps: ct.Terms,
		Jumps: ct.Jumps, Travel: ct.Travel, TravelPaid: hotspots.TravelPaidMonths(ct.Travel, ct.Months), TravelPay: ct.Terms.TravelBasePay(ct.Scale)}
	if ct.Origin != "" {
		v.Origin = c.SystemLabel(ct.Origin)
	}
	if ct.Destination != "" {
		v.Destination = c.SystemLabel(ct.Destination)
	}
	if ct.Active() {
		if h := returnHall(ct, at); h != "" {
			v.ReturnTo = c.SystemLabel(h)
		}
	}
	if !ct.Active() {
		v.Ended = content.MonthLabel(ct.EndedMonth)
	}
	v.TracksRolled = ct.TracksRolled
	for _, t := range ct.Tracks {
		v.Tracks = append(v.Tracks, trackView{Month: content.MonthLabel(ct.SignedMonth + ct.Travel + t.Month - 1), Type: t.Type, Role: t.Role,
			Now: ct.Active() && t.Month == ct.MonthsPaid-ct.Travel, Past: t.Month < ct.MonthsPaid-ct.Travel})
	}
	if h, _, ok := c.HotSpotContractByID(ct.Offer); ok {
		v.Brief, v.BriefTracks, v.Number = h.Book()+", pp. "+h.Pages, h.Tracks, ct.Offer
	}
	for _, t := range hotspots.Terms {
		v.Terms = append(v.Terms, termView{Name: t.Name, Label: ct.Terms.Label(t.Key), Offered: ct.Offered.Label(t.Key), Step: ct.Terms.Get(t.Key)})
	}
	return v
}

// ContractsJSON is the force page's contract section as JSON (hotSpotsView), or "" off a Hot Spots command's page.
func (p Page) ContractsJSON() string {
	if p.Contracts == nil || !p.Campaign.HotSpots() {
		return ""
	}
	month := p.Run.Month
	if month == 0 {
		month = p.Campaign.StartMonth
	}
	v := hotSpotsView{TrackBV: p.Campaign.TrackBV(1), Month: content.MonthLabel(month), NextMonth: content.MonthLabel(month + 1), Scale: p.Run.Scale, Debt: p.Run.Debt, DebtLimit: hotspots.DebtMonths,
		Reputation: p.Run.Reputation, Warchest: p.Run.Warchest, Maintenance: hotspots.Maintenance(max(p.Run.Scale, 1)), Past: []contractView{}, Terms: hotspots.Terms, Standard: hotspots.StandardStep,
		MaxScale: p.Campaign.MaxScale,
		System:   p.CurrentSystem(), SystemLabel: p.SystemLabel(), MapData: "/starmap/data.json?v=" + starmap.Hash, TrackingJumps: p.Campaign.TrackingJumps() && p.Run.TrackingJumps}
	if p.Run.InDebt() {
		v.DebtSince, v.DebtMonths = content.MonthLabel(p.Run.DebtSince), month-p.Run.DebtSince
	}
	if m, era := eraAt(month); m != nil {
		v.Era = m.Eras[era].Key
	}
	for _, ct := range p.Contracts.Contracts {
		if ct.Active() {
			cv := viewContract(p.Campaign, ct, v.System)
			cv.Played, cv.Complications = playedTracks(p.Campaign, ct, p.Contracts.Tracks), contractComplications(p.Campaign, ct)
			plan := terrainPlanFor(p.Play.ID, p.Campaign, ct, p.Contracts.Tracks, "")
			cv.Terrain = &plan
			briefView(&cv, p.Play.ID, p.Campaign, ct, p.Contracts.Tracks)
			cv.Defers, cv.Deferred = defersMaintenance(p.Campaign, ct), ct.Deferred
			for _, h := range contractHires(p.Campaign, ct) {
				cv.Hires = append(cv.Hires, viewHire(h))
			}
			cv.Ransom = ransomable(p.Campaign, ct, p.Contracts.Tracks)
			if g, ok := guideFor(p.Play.ID, p.Campaign, ct, p.Contracts.Tracks); ok {
				cv.Guide = &g
			}
			v.Active = &cv
		} else {
			pv := viewContract(p.Campaign, ct, v.System)
			pv.Played = playedTracks(p.Campaign, ct, p.Contracts.Tracks)
			briefView(&pv, p.Play.ID, p.Campaign, ct, p.Contracts.Tracks)
			v.Past = append(v.Past, pv)
		}
	}
	scale := max(p.Run.Scale, 1)
	v.HallLeft = p.Contracts.Hall.Left()
	switch t := p.Contracts.Trip; {
	case t != nil && v.Active == nil:
		v.Journey = &journeyView{Kind: t.Kind, To: t.To, ToLabel: p.Campaign.SystemLabel(t.To), Region: t.Region, Months: t.Months, Done: t.Done}
		if svc, ok := hotspots.SeaFoxByKey(t.Service); ok && t.Kind == storage.TripSeaFox {
			v.Journey.Service = svc.Name
		}
		for i := t.Done + 1; i <= t.Months; i++ {
			at := *t
			at.Done = i
			v.Trip = append(v.Trip, tripMonth{Month: content.MonthLabel(month + i - t.Done), At: p.Campaign.SystemLabel(tripPosition(at)), Maintenance: hotspots.Maintenance(scale)})
		}
	case v.Active != nil:
		if a := p.Contracts.Active(); a != nil && a.Travelling() {
			v.Trip = tripMonths(p.Campaign, *a, month)
		}
	default:
		v.Offers = contractOffers(p.Campaign, p.Play.ID, p.Run, v.System, month, p.Contracts.Contracts)
		v.Keep = keepable(p.Campaign, *p.Contracts)
		v.AtHall = isHall(p.Campaign, v.System, month+1)
		v.Maintenance = p.Contracts.Hall.Peek(scale, v.AtHall)
		bv := 0
		if p.Hangar != nil {
			bv, _ = forceData(*p.Hangar, p.Campaign)["bv"].(int)
		}
		v.Destinations = travelOptions(p.Campaign, v.System, commandRegion(p.Campaign, p.Run.Location), month, p.Run.Scale, bv, v.TrackingJumps)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// tripMonth is a month of a contract's travel, as the Travel dialog lists it: its label and where it takes the command.
type tripMonth struct {
	Month       string `json:"month"`
	At          string `json:"at"`
	Pay         int    `json:"pay"`
	Maintenance int    `json:"maintenance"`
}

// journeyView is a command's journey between contracts, as the force page's script shows it.
type journeyView struct {
	Kind    string `json:"kind"`
	To      string `json:"to"`
	ToLabel string `json:"toLabel"`
	Region  string `json:"region,omitempty"` // a Sea Fox passage's
	Service string `json:"service,omitempty"`
	Months  int    `json:"months"`
	Done    int    `json:"done"`
}

// tripMonths are the months left of a contract's travel, the month the command is in being paid: each with where 4 more jumps take it, the last arriving.
func tripMonths(c *content.Campaign, ct storage.Contract, month int) []tripMonth {
	var out []tripMonth
	for i := ct.MonthsPaid + 1; i <= ct.Travel+1; i++ {
		ct.MonthsPaid = i
		at := travelPosition(ct)
		out = append(out, tripMonth{Month: content.MonthLabel(month + len(out) + 1), At: c.SystemLabel(at), Pay: ct.Terms.ContractMonthPay(i, ct.Travel, ct.Months, ct.Scale),
			Maintenance: hotspots.Maintenance(max(ct.Scale, 1))})
	}
	return out
}

// monthLabels names n consecutive months from the month index first ("April 3151", "May 3151" ...).
func monthLabels(first, n int) []string {
	out := make([]string, 0, max(n, 0))
	for i := 0; i < n; i++ {
		out = append(out, content.MonthLabel(first+i))
	}
	return out
}
