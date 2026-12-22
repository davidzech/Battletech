package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/davidzech/Battletech/internal/hotspots"
)

// A Hot Spots command's contracts and months (the site's contracts.go has the rules' side): every contract it signed, in hotspots_contracts, and the last campaign
// month it paid maintenance for, campaign_runs.paid_month. Both are part of the run's checkpoints.

// Contract outcomes; a contract with none is in force.
const (
	ContractVictory   = "victory"   // ended victorious: +1 Reputation
	ContractCompleted = "completed" // ended without a victory
	ContractBroken    = "broken"    // broken: −3 Reputation (−1 under the escape clause)
)

// Contract is one contract a Hot Spots command signed.
type Contract struct {
	Seq                  int // its number within the run, from 1
	Name, Employer, Kind string
	Months, Scale        int            // its length and Contract Scale
	Offered, Terms       hotspots.Steps // the terms as offered and as agreed
	ReputationUsed       int            // the Reputation its negotiation used (not spent; a record)
	SignedMonth          int            // the campaign month it was signed in (content.MonthLabel)
	MonthsPaid           int            // the months of it Base Pay was paid for, the one it was signed in first
	EndedMonth           int            // the month it ended in; 0 while it is in force
	Outcome              string         // "" while in force, else ContractVictory, ContractCompleted or ContractBroken
	// Origin is the star system the command signed it at and Destination the one it took the command to (star map names; "" for a contract from before
	// systems); Jumps the jumps of the trip, under Tracking Jumps (0 without the rule).
	Origin, Destination string
	Jumps               int
	// Offer is the offer it was signed from: a hot spot contract's id ("124704A") or a hall's random offer ("random:Tybalt:37812"); "" before offers. An
	// imported command's hot spots done before the import have ImportedOffer(the hot spot's id).
	Offer string
	// Tracks are its tracks as rolled when it was signed (a random contract's); TracksRolled says they were (a hot spot's are its brief's, in the book).
	Tracks       []hotspots.Track
	TracksRolled bool
	// Travel is how many months the trip to it took before its own months (Tracking Jumps, 4 jumps or more; 0 without): its months paid count them first.
	Travel int
	// Deferred is the maintenance put off until it ends (Act of Piracy, Draconis Reach p. 125): charged at End or Break contract, beyond the warchest into
	// Warchest Debt.
	Deferred int
}

// importedPrefix begins the Offer of a hot spot done before its command was imported.
const importedPrefix = "hotspot:"

// ImportedOffer is the Offer that records a hot spot (by its id) as done before the command was imported. Which side the command took, and when, isn't known.
func ImportedOffer(hotSpot string) string { return importedPrefix + hotSpot }

// Imported reports whether the contract stands for a hot spot done before the command was imported.
func (c Contract) Imported() bool { return strings.HasPrefix(c.Offer, importedPrefix) }

// Active reports whether the contract is in force.
func (c Contract) Active() bool { return c.Outcome == "" }

// MonthsLeft is how many of its months, travel months included, haven't been paid for yet.
func (c Contract) MonthsLeft() int { return max(c.Travel+c.Months-c.MonthsPaid, 0) }

// Travelling reports whether the command is still on its way to the contract (its month paid last is a travel month).
func (c Contract) Travelling() bool { return c.MonthsPaid <= c.Travel }

// HotSpotsState is what a Hot Spots command's contract pages read: its contracts, newest first, and the last month it paid maintenance for.
type HotSpotsState struct {
	Contracts []Contract
	PaidMonth int
	Trip      *Trip                  // the command's journey between contracts, nil when it isn't travelling
	Hall      hotspots.HallAllowance // its reduced maintenance at the hiring halls
	Market    MarketState            // what it bought from its monthly market
	Tracks    []Track                // its tracks, newest first (their OpFor left out: only a track's own page and its battle need it)
	Scrap     ScrapState             // what it bought from the Scrapyard
}

// Trip is a Hot Spots command's journey between contracts (campaign_runs.trip, JSON; ” for none): the trip back to a hiring hall a random contract
// includes, a journey to a hall or a Sea Fox port it pays for, or a Sea Fox passage to the other region. It set out from From in month SetOut (along the
// star map's route then, 4 jumps a month) and arrives at To, in region Region when that changes, after Months months; Done of them are over.
type Trip struct {
	Kind    string `json:"kind"` // TripReturn, TripHall or TripSeaFox
	From    string `json:"from"`
	To      string `json:"to"`
	Region  string `json:"region,omitempty"`
	Service string `json:"service,omitempty"` // a Sea Fox passage's (hotspots.SeaFox)
	SetOut  int    `json:"setOut"`
	Months  int    `json:"months"`
	Done    int    `json:"done"`
}

// The kinds of trip.
const (
	TripReturn = "return"
	TripHall   = "hall"
	TripSeaFox = "seafox"
)

func tripJSON(t *Trip) string {
	if t == nil {
		return ""
	}
	b, _ := json.Marshal(t)
	return string(b)
}

func parseTrip(s string) *Trip {
	if s == "" {
		return nil
	}
	var t Trip
	if json.Unmarshal([]byte(s), &t) != nil {
		return nil
	}
	return &t
}

// Active is the contract in force, or nil.
func (h HotSpotsState) Active() *Contract {
	for i := range h.Contracts {
		if h.Contracts[i].Active() {
			return &h.Contracts[i]
		}
	}
	return nil
}

const contractColumns = `seq, name, employer, kind, months, scale, offered, terms, reputation_used, signed_month, months_paid, ended_month, outcome, origin, destination, jumps, offer, tracks, travel_months, deferred`

type rowScanner interface{ Scan(dest ...any) error }

func scanContract(r rowScanner) (Contract, error) {
	var c Contract
	var offered, terms, tracks string
	if err := r.Scan(&c.Seq, &c.Name, &c.Employer, &c.Kind, &c.Months, &c.Scale, &offered, &terms, &c.ReputationUsed, &c.SignedMonth, &c.MonthsPaid, &c.EndedMonth, &c.Outcome, &c.Origin, &c.Destination, &c.Jumps, &c.Offer, &tracks, &c.Travel, &c.Deferred); err != nil {
		return c, err
	}
	if err := json.Unmarshal([]byte(offered), &c.Offered); err != nil {
		return c, err
	}
	if tracks != "" {
		if err := json.Unmarshal([]byte(tracks), &c.Tracks); err != nil {
			return c, err
		}
		c.TracksRolled = true
	}
	return c, json.Unmarshal([]byte(terms), &c.Terms)
}

// tracksJSON is a contract's tracks as stored: "" when not rolled, else JSON (an empty list for none).
func tracksJSON(c *Contract) string {
	if !c.TracksRolled {
		return ""
	}
	if c.Tracks == nil {
		return "[]"
	}
	b, _ := json.Marshal(c.Tracks)
	return string(b)
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) hotSpotsState(ctx context.Context, q queryer, playthroughID, campaign string) (HotSpotsState, error) {
	var st HotSpotsState
	var trip, market, scrap string
	if err := q.QueryRowContext(ctx, s.q(`SELECT paid_month, trip, hall_used, hall_standard, market, scrapyard FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).
		Scan(&st.PaidMonth, &trip, &st.Hall.Used, &st.Hall.Standard, &market, &scrap); err != nil {
		return st, err
	}
	st.Scrap = parseScrap(scrap)
	st.Market = parseMarket(market)
	st.Trip = parseTrip(trip)
	rows, err := q.QueryContext(ctx, s.q(`SELECT `+contractColumns+` FROM hotspots_contracts WHERE playthrough_id = ? AND campaign = ? ORDER BY seq DESC`), playthroughID, campaign)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanContract(rows)
		if err != nil {
			return st, err
		}
		st.Contracts = append(st.Contracts, c)
	}
	if err := rows.Err(); err != nil {
		return st, err
	}
	rows.Close()
	st.Tracks, err = s.tracks(ctx, q, playthroughID, campaign, false)
	return st, err
}

// HotSpots reads a Hot Spots command's contracts and the last month it paid for. sql.ErrNoRows if the run doesn't exist.
func (s *Store) HotSpots(ctx context.Context, playthroughID, campaign string) (HotSpotsState, error) {
	return s.hotSpotsState(ctx, s.db, playthroughID, campaign)
}

// HotSpotsEdit is one change to a Hot Spots command's month, money and contracts, made in EditHotSpots' transaction: the function sets the fields it changes.
type HotSpotsEdit struct {
	Warchest, Scale, Reputation, Month, PaidMonth int
	Debt, DebtSince                               int    // its Warchest Debt and the month it began (hotspots.Ledger)
	System                                        string // the star system the command is at (campaign_runs.star_system)
	Location                                      string // the region it is in
	Trip                                          *Trip  // its journey between contracts, nil for none
	Hall                                          hotspots.HallAllowance
	// Active is the contract in force (nil for none): the function may change its months paid and end it (setting its outcome and ended month). Sign puts a
	// new contract in force (its Seq is given on saving); only when Active is nil.
	Active *Contract
	Sign   *Contract
	// Hangar, when set, edits the command's hangar in the same transaction, once the function is done (ErrNoHangar if it has none): the units ransomed as a
	// contract ends. Their price is the function's to take from Warchest.
	Hangar func(hangar map[string]any) error
	// HangarGuard is the battle lock for that edit, as any other change to the hangar has it: a battle in progress refuses the edit (BattleInProgressError).
	HangarGuard BattleGuard
}

// ErrUnderContract is EditHotSpots refusing to sign a contract while another is in force.
var ErrUnderContract = errors.New("the command is already under contract")

// EditHotSpots reads a Hot Spots command's warchest, Scale, Reputation, month and contract in force under its run lock, lets edit change them, and saves what it
// set, all in one transaction (edit's error rolls everything back and is returned as it is). sql.ErrNoRows if the run doesn't exist.
func (s *Store) EditHotSpots(ctx context.Context, playthroughID, campaign string, edit func(e *HotSpotsEdit) error) (HotSpotsEdit, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return HotSpotsEdit{}, err
	}
	defer tx.Rollback()
	if err := s.lockRun(ctx, tx, playthroughID, campaign); err != nil {
		return HotSpotsEdit{}, err
	}
	var e HotSpotsEdit
	var trip string
	if err := tx.QueryRowContext(ctx, s.q(`SELECT warchest, scale, reputation, month, paid_month, star_system, debt, debt_since, location, trip, hall_used, hall_standard FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).
		Scan(&e.Warchest, &e.Scale, &e.Reputation, &e.Month, &e.PaidMonth, &e.System, &e.Debt, &e.DebtSince, &e.Location, &trip, &e.Hall.Used, &e.Hall.Standard); err != nil {
		return HotSpotsEdit{}, err
	}
	e.Trip = parseTrip(trip)
	c, err := scanContract(tx.QueryRowContext(ctx, s.q(`SELECT `+contractColumns+` FROM hotspots_contracts WHERE playthrough_id = ? AND campaign = ? AND outcome = '' ORDER BY seq DESC LIMIT 1`),
		playthroughID, campaign))
	switch {
	case err == nil:
		e.Active = &c
	case !errors.Is(err, sql.ErrNoRows):
		return HotSpotsEdit{}, err
	}
	if err := edit(&e); err != nil {
		return HotSpotsEdit{}, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE campaign_runs SET warchest = ?, scale = ?, reputation = ?, month = ?, paid_month = ?, star_system = ?, debt = ?, debt_since = ?, location = ?, trip = ?, hall_used = ?, hall_standard = ? WHERE playthrough_id = ? AND campaign = ?`),
		e.Warchest, e.Scale, e.Reputation, e.Month, e.PaidMonth, e.System, e.Debt, e.DebtSince, e.Location, tripJSON(e.Trip), e.Hall.Used, e.Hall.Standard, playthroughID, campaign); err != nil {
		return HotSpotsEdit{}, err
	}
	if e.Hangar != nil {
		if err := s.checkBattleGuard(ctx, tx, playthroughID, campaign, e.HangarGuard); err != nil {
			return HotSpotsEdit{}, err
		}
		var data string
		if err := tx.QueryRowContext(ctx, s.q(`SELECT hangar FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&data); err != nil {
			return HotSpotsEdit{}, err
		}
		hangar, err := decodeHangar(data)
		if err != nil {
			return HotSpotsEdit{}, err
		}
		if err := e.Hangar(hangar); err != nil {
			return HotSpotsEdit{}, err
		}
		if err := s.saveHangar(ctx, tx, playthroughID, campaign, hangar, 0); err != nil {
			return HotSpotsEdit{}, err
		}
	}
	if e.Active != nil {
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE hotspots_contracts SET months_paid = ?, ended_month = ?, outcome = ?, deferred = ? WHERE playthrough_id = ? AND campaign = ? AND seq = ?`),
			e.Active.MonthsPaid, e.Active.EndedMonth, e.Active.Outcome, e.Active.Deferred, playthroughID, campaign, e.Active.Seq); err != nil {
			return HotSpotsEdit{}, err
		}
	}
	if n := e.Sign; n != nil {
		if e.Active != nil && e.Active.Active() {
			return HotSpotsEdit{}, ErrUnderContract
		}
		if err := s.insertContract(ctx, tx, playthroughID, campaign, n); err != nil {
			return HotSpotsEdit{}, err
		}
	}
	return e, tx.Commit()
}

// insertContract adds a contract to a run under its next number (set in n.Seq).
func (s *Store) insertContract(ctx context.Context, tx *sql.Tx, playthroughID, campaign string, n *Contract) error {
	if err := tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(MAX(seq), 0) + 1 FROM hotspots_contracts WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&n.Seq); err != nil {
		return err
	}
	offered, _ := json.Marshal(n.Offered)
	terms, _ := json.Marshal(n.Terms)
	_, err := tx.ExecContext(ctx, s.q(`INSERT INTO hotspots_contracts (playthrough_id, campaign, `+contractColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		playthroughID, campaign, n.Seq, n.Name, n.Employer, n.Kind, n.Months, n.Scale, string(offered), string(terms), n.ReputationUsed, n.SignedMonth, n.MonthsPaid, n.EndedMonth, n.Outcome,
		n.Origin, n.Destination, n.Jumps, n.Offer, tracksJSON(n), n.Travel, n.Deferred)
	return err
}
