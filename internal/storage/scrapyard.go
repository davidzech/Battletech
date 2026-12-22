package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// A Hot Spots command's Scrapyard (hotspots/scrapyard.go): one wreck a month, bought at most once; a Nearly Impossible one waits for the next month's 1D6.

// ScrapState is what a command bought from the Scrapyard (campaign_runs.scrapyard, JSON; ” for nothing): the month it last bought in, and a Nearly
// Impossible wreck waiting to be recovered (its design and the month it was bought in), if any.
type ScrapState struct {
	Month   int    `json:"month,omitempty"`
	Pending string `json:"pending,omitempty"`
	Since   int    `json:"since,omitempty"`
}

func parseScrap(raw string) ScrapState {
	var s ScrapState
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &s)
	}
	return s
}

// ErrScrapBought refuses a second Scrapyard wreck in a month.
var ErrScrapBought = errors.New("the command bought from the Scrapyard this month already")

// ScrapBuy is a purchase of the month's Scrapyard wreck (MarketBuy.Scrap): Pending names a Nearly Impossible wreck's design, which waits to be recovered next
// month (the purchase's edit then only charges for it); "" for one that joins the hangar at once.
type ScrapBuy struct {
	Pending string
}

// buyScrap records the month's Scrapyard purchase in the run's transaction, refusing a second one in the month.
func (s *Store) buyScrap(ctx context.Context, tx *sql.Tx, playthroughID, campaign string, month int, buy ScrapBuy) error {
	var raw string
	if err := tx.QueryRowContext(ctx, s.q(`SELECT scrapyard FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&raw); err != nil {
		return err
	}
	st := parseScrap(raw)
	if st.Month == month {
		return ErrScrapBought
	}
	st.Month = month
	if buy.Pending != "" {
		st.Pending, st.Since = buy.Pending, month
	}
	b, _ := json.Marshal(st)
	_, err := tx.ExecContext(ctx, s.q(`UPDATE campaign_runs SET scrapyard = ? WHERE playthrough_id = ? AND campaign = ?`), string(b), playthroughID, campaign)
	return err
}

// RecoverScrap settles a waiting Nearly Impossible wreck: edit (nil when it couldn't be saved) adds it to the hangar, and it waits no more. It answers the
// wreck's design, "" when none was waiting.
func (s *Store) RecoverScrap(ctx context.Context, playthroughID, campaign string, edit HangarEdit) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err := s.lockRun(ctx, tx, playthroughID, campaign); err != nil {
		return "", err
	}
	var data, raw string
	if err := tx.QueryRowContext(ctx, s.q(`SELECT hangar, scrapyard FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&data, &raw); err != nil {
		return "", err
	}
	st := parseScrap(raw)
	if st.Pending == "" {
		return "", nil
	}
	design := st.Pending
	if edit != nil && data != "" {
		hangar, err := decodeHangar(data)
		if err != nil {
			return "", err
		}
		if _, err := edit(hangar); err != nil {
			return "", err
		}
		if err := s.saveHangar(ctx, tx, playthroughID, campaign, hangar, 0); err != nil {
			return "", err
		}
	}
	st.Pending, st.Since = "", 0
	b, _ := json.Marshal(st)
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE campaign_runs SET scrapyard = ? WHERE playthrough_id = ? AND campaign = ?`), string(b), playthroughID, campaign); err != nil {
		return "", err
	}
	return design, tx.Commit()
}
