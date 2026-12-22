package storage

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// A Hot Spots command's collection of miniatures: the MekBay tag its random tables are drawn from (see internal/owned). A change made during the game takes
// effect from the next month, so the row holds the tag in force from a month and the one before it; what was last read from MekBay is kept, to fall back on.

// Collection is a command's collection setting.
type Collection struct {
	Source      string // the tag, "publicId:name"; "" for none
	Since       int    // the campaign month Source is in force from
	Prev        string // the tag before it
	CacheSource string // the tag Cache was read for
	Cache       string // the list read from MekBay (JSON)
}

// For is the tag in force in a campaign month.
func (c Collection) For(month int) string {
	if month >= c.Since {
		return c.Source
	}
	return c.Prev
}

// Collection reads a command's collection setting (the zero value when it has none).
func (s *Store) Collection(ctx context.Context, playthroughID, campaign string) (Collection, error) {
	var c Collection
	err := s.db.QueryRowContext(ctx, s.q(`SELECT source, since_month, prev_source, cache_source, cache FROM hotspots_collection WHERE playthrough_id = ? AND campaign = ?`),
		playthroughID, campaign).Scan(&c.Source, &c.Since, &c.Prev, &c.CacheSource, &c.Cache)
	if errors.Is(err, sql.ErrNoRows) {
		return Collection{}, nil
	}
	return c, err
}

// SetCollection sets the tag from a campaign month on (the first month of a new command, the one after the current for a change); the tag in force
// until then is kept.
func (s *Store) SetCollection(ctx context.Context, playthroughID, campaign, source string, from, currentMonth int) error {
	old, err := s.Collection(ctx, playthroughID, campaign)
	if err != nil {
		return err
	}
	prev := old.For(currentMonth)
	if _, err := s.db.ExecContext(ctx, s.q(`DELETE FROM hotspots_collection WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.q(`INSERT INTO hotspots_collection (playthrough_id, campaign, source, since_month, prev_source, cache_source, cache) VALUES (?, ?, ?, ?, ?, ?, ?)`),
		playthroughID, campaign, source, from, prev, old.CacheSource, old.Cache)
	return err
}

// SaveCollectionCache keeps the list last read from MekBay for a tag.
func (s *Store) SaveCollectionCache(ctx context.Context, playthroughID, campaign, source, cache string) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE hotspots_collection SET cache_source = ?, cache = ? WHERE playthrough_id = ? AND campaign = ?`), source, cache, playthroughID, campaign)
	return err
}

// Swaps are a month's replacements, by place|offer|original → the unit that stands in.
func (s *Store) Swaps(ctx context.Context, playthroughID, campaign string, month int) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT place, offer, original, unit FROM hotspots_swaps WHERE playthrough_id = ? AND campaign = ? AND month = ?`), playthroughID, campaign, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var place, original, unit string
		var offer int
		if err := rows.Scan(&place, &offer, &original, &unit); err != nil {
			return nil, err
		}
		out[SwapKey(place, offer, original)] = unit
	}
	return out, rows.Err()
}

// SwapKey names one replacement within a month.
func SwapKey(place string, offer int, original string) string {
	return place + "|" + strconv.Itoa(offer) + "|" + original
}

// SaveSwaps records replacements made for a month; ones already there are left as they are.
func (s *Store) SaveSwaps(ctx context.Context, playthroughID, campaign string, month int, swaps []Swap) error {
	for _, w := range swaps {
		var n int
		if err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM hotspots_swaps WHERE playthrough_id = ? AND campaign = ? AND month = ? AND place = ? AND offer = ? AND original = ?`),
			playthroughID, campaign, month, w.Place, w.Offer, w.Original).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := s.db.ExecContext(ctx, s.q(`INSERT INTO hotspots_swaps (playthrough_id, campaign, month, place, offer, original, unit) VALUES (?, ?, ?, ?, ?, ?, ?)`),
			playthroughID, campaign, month, w.Place, w.Offer, w.Original, w.Unit); err != nil {
			return err
		}
	}
	return nil
}

// Swap is one replacement: the unit a table rolled and the one that stands in.
type Swap struct {
	Place    string
	Offer    int
	Original string
	Unit     string
}
