package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// A campaign run's hangar lives in its row of campaign_runs (column hangar): the force as MekBay saves one (the JSON of a force's `data`), kept as it is, so the
// edits in package mekbay (repairs, sales, swaps, purchases, a battle's write-back) run on it unchanged and a battle's forces are copied out of it. Being a column of
// the run's row, it is part of every checkpoint's snapshot, and a rollback restores it with the rest.

// ErrNoHangar is returned when a campaign run has no hangar stored.
var ErrNoHangar = errors.New("this campaign has no hangar stored")

// Hangar loads a campaign run's hangar (sql.ErrNoRows if the campaign isn't started, ErrNoHangar if it has none).
func (s *Store) Hangar(ctx context.Context, playthroughID, campaign string) ([]byte, error) {
	var data string
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT hangar FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&data); err != nil {
		return nil, err
	}
	if data == "" {
		return nil, ErrNoHangar
	}
	return []byte(data), nil
}

// SetHangar replaces a campaign run's hangar (sql.ErrNoRows if the campaign isn't started). It is for importing one; the site changes a hangar with EditHangar.
func (s *Store) SetHangar(ctx context.Context, playthroughID, campaign string, data []byte) error {
	if !json.Valid(data) {
		return errors.New("the hangar is not valid JSON")
	}
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE campaign_runs SET hangar = ? WHERE playthrough_id = ? AND campaign = ?`), string(data), playthroughID, campaign)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// HangarEdit changes a hangar (decoded from its JSON) in place and returns the SP it moves into the warchest: negative for a charge, positive for a sale's price.
// An error leaves the hangar and the warchest as they were.
type HangarEdit func(hangar map[string]any) (sp int, err error)

// BattleInProgressError is a hangar edit refused because a battle is in progress in the run (see BattleGuard): Scenario is its mission's ID.
type BattleInProgressError struct{ Scenario string }

func (e BattleInProgressError) Error() string { return "a battle is in progress (" + e.Scenario + ")" }

// BattleGuard says which battles a hangar edit may be made during. A battle is in progress while its operation is recorded (mekbay_operations) for a mission
// not completed, or while a start holds its claim (ClaimBattle).
type BattleGuard struct {
	AllowClaim string                     // the scenario whose start claim the edit belongs to (Start battle's own reconfiguration); "" allows none
	Counts     func(scenario string) bool // which scenarios' battles count (the site leaves out a scenario its campaign no longer has); nil counts every one
}

// EditHangar is EditHangarGuarded refusing the edit during any battle.
func (s *Store) EditHangar(ctx context.Context, playthroughID, campaign string, edit HangarEdit) (warchest int, err error) {
	return s.EditHangarGuarded(ctx, playthroughID, campaign, BattleGuard{}, edit)
}

// EditHangarGuarded changes a campaign run's hangar and its warchest together, in one transaction, and returns the warchest it left. The transaction takes the
// run's row lock first (lockRun), so edits made at once, on one server or several sharing the database, take turns and each starts from the hangar the last one
// saved. With the lock held it checks that no battle the guard doesn't allow is in progress (BattleInProgressError): a request checks the battle lock before it
// gets here, and a battle started since must not be built from a hangar changed under it. A charge the warchest can't cover changes nothing and returns
// ErrInsufficientFunds with the warchest as it is, and any charge while the run owes Warchest Debt ErrInDebt; an error from edit changes nothing and is returned as it is. sql.ErrNoRows if the campaign isn't started,
// ErrNoHangar if it has no hangar.
func (s *Store) EditHangarGuarded(ctx context.Context, playthroughID, campaign string, guard BattleGuard, edit HangarEdit) (warchest int, err error) {
	return s.editHangar(ctx, playthroughID, campaign, guard, nil, edit)
}

// MarketBuy is a purchase from a Hot Spots command's monthly market: the month, the place it is rolled at (a market is the place's in the month) and the
// offers bought (their places in the month's list).
type MarketBuy struct {
	Month  int
	Place  string
	Offers []int
	Limit  int // how many of the place's offers may be bought in all (a list to choose from); 0 for each once
	// Kept is an offer that stays for sale beyond its month (a market after a track, kept until the contract ends): its purchases are kept by place in
	// MarketState.Kept, not with the month's.
	Kept bool
	// Scrap makes it the month's Scrapyard wreck instead (Month its month; the others unused): bought once a month, recorded in campaign_runs.scrapyard.
	Scrap *ScrapBuy
}

// MarketState is what a command has bought from its market (campaign_runs.market, JSON; ” for nothing): the offers of a month at a place.
type MarketState struct {
	Month  int    `json:"month"`
	Place  string `json:"place"`
	Bought []int  `json:"bought"`
	// Kept are the offers bought from markets that outlast their month (after a track), by place.
	Kept map[string][]int `json:"kept,omitempty"`
}

// Has reports whether an offer of a month's market at a place was bought.
func (m MarketState) Has(month int, place string, offer int) bool {
	return m.Month == month && m.Place == place && slices.Contains(m.Bought, offer)
}

// HasKept reports whether an offer of a market that outlasts its month was bought.
func (m MarketState) HasKept(place string, offer int) bool {
	return slices.Contains(m.Kept[place], offer)
}

// ErrSold is a purchase from the market refused because an offer was bought already (each is for sale once).
var ErrSold = errors.New("already bought")

// ErrMarketLimit is a purchase from a list to choose from beyond how many may be bought.
var ErrMarketLimit = errors.New("bought as many as may be")

// EditHangarMarket is EditHangarGuarded for a purchase from the monthly market: in the same transaction it refuses offers already bought and records them.
func (s *Store) EditHangarMarket(ctx context.Context, playthroughID, campaign string, guard BattleGuard, buy MarketBuy, edit HangarEdit) (warchest int, err error) {
	return s.editHangar(ctx, playthroughID, campaign, guard, &buy, edit)
}

func (s *Store) editHangar(ctx context.Context, playthroughID, campaign string, guard BattleGuard, buy *MarketBuy, edit HangarEdit) (warchest int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := s.lockRun(ctx, tx, playthroughID, campaign); err != nil {
		return 0, err
	}
	if err := s.checkBattleGuard(ctx, tx, playthroughID, campaign, guard); err != nil {
		return 0, err
	}
	var data string
	var debt int
	if err := tx.QueryRowContext(ctx, s.q(`SELECT hangar, warchest, debt FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&data, &warchest, &debt); err != nil {
		return 0, err
	}
	hangar, err := decodeHangar(data)
	if err != nil {
		return warchest, err
	}
	sp, err := edit(hangar)
	if err != nil {
		return warchest, err
	}
	if sp < 0 && debt > 0 {
		return warchest, ErrInDebt
	}
	if warchest+sp < 0 {
		return warchest, ErrInsufficientFunds
	}
	if buy != nil && buy.Scrap != nil {
		if err := s.buyScrap(ctx, tx, playthroughID, campaign, buy.Month, *buy.Scrap); err != nil {
			return warchest, err
		}
	} else if buy != nil {
		var raw string
		if err := tx.QueryRowContext(ctx, s.q(`SELECT market FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&raw); err != nil {
			return warchest, err
		}
		m := parseMarket(raw)
		bought := &m.Bought
		if buy.Kept {
			if m.Kept == nil {
				m.Kept = map[string][]int{}
			}
			list := m.Kept[buy.Place]
			bought = &list
		} else if m.Month != buy.Month || m.Place != buy.Place {
			m = MarketState{Month: buy.Month, Place: buy.Place, Kept: m.Kept}
			bought = &m.Bought
		}
		for _, o := range buy.Offers {
			if slices.Contains(*bought, o) {
				return warchest, ErrSold
			}
			*bought = append(*bought, o)
		}
		if buy.Limit > 0 && len(*bought) > buy.Limit {
			return warchest, ErrMarketLimit
		}
		if buy.Kept {
			m.Kept[buy.Place] = *bought
		}
		b, _ := json.Marshal(m)
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE campaign_runs SET market = ? WHERE playthrough_id = ? AND campaign = ?`), string(b), playthroughID, campaign); err != nil {
			return warchest, err
		}
	}
	if err := s.saveHangar(ctx, tx, playthroughID, campaign, hangar, sp); err != nil {
		return warchest, err
	}
	return warchest + sp, tx.Commit()
}

// checkBattleGuard answers BattleInProgressError when the run has a battle in progress that the guard doesn't allow, read inside the transaction that holds the
// run's lock: ClaimBattle updates the run's row, so a claim made after the lock waits for this edit, and a start records its operation while its claim holds.
func (s *Store) checkBattleGuard(ctx context.Context, tx *sql.Tx, playthroughID, campaign string, guard BattleGuard) error {
	counts := func(id string) bool { return guard.Counts == nil || guard.Counts(id) }
	rows, err := tx.QueryContext(ctx, s.q(`SELECT o.scenario_id FROM mekbay_operations o
		WHERE o.playthrough_id = ? AND o.campaign = ? AND NOT EXISTS (SELECT 1 FROM scenario_completions c
			WHERE c.playthrough_id = o.playthrough_id AND c.campaign = o.campaign AND c.scenario_id = o.scenario_id)
		ORDER BY o.scenario_id`), playthroughID, campaign)
	if err != nil {
		return err
	}
	var battles []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		battles = append(battles, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range battles {
		if counts(id) {
			return BattleInProgressError{id}
		}
	}
	var at int64
	var claimed string
	if err := tx.QueryRowContext(ctx, s.q(`SELECT battle_claim, battle_claim_scenario FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`),
		playthroughID, campaign).Scan(&at, &claimed); err != nil {
		return err
	}
	if at >= time.Now().Add(-BattleClaimTTL).Unix() && claimed != guard.AllowClaim && counts(claimed) {
		return BattleInProgressError{claimed}
	}
	return nil
}

// decodeHangar reads a stored hangar into the form the edits in package mekbay take.
func decodeHangar(data string) (map[string]any, error) {
	if data == "" {
		return nil, ErrNoHangar
	}
	var hangar map[string]any
	if err := json.Unmarshal([]byte(data), &hangar); err != nil || hangar == nil {
		return nil, fmt.Errorf("the stored hangar could not be read: %v", err)
	}
	return hangar, nil
}

// saveHangar writes an edited hangar, and moves sp into the warchest, inside a transaction that holds the run's lock.
func (s *Store) saveHangar(ctx context.Context, tx *sql.Tx, playthroughID, campaign string, hangar map[string]any, sp int) error {
	b, err := json.Marshal(hangar)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, s.q(`UPDATE campaign_runs SET hangar = ?, warchest = warchest + ? WHERE playthrough_id = ? AND campaign = ?`), string(b), sp, playthroughID, campaign)
	return err
}

func parseMarket(raw string) MarketState {
	var m MarketState
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	return m
}
