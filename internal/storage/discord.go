package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Discord sign-in: a Discord user may be linked to several seeds (a seed to at most one Discord user), so signing in with Discord gives the browser those seeds'
// cookies, and the seed stays the account. The seed is kept as it is (the players' choice: an account reached through Discord needs it), unlike everywhere
// else, where only its hash is.

// discordLinksTable is the Discord users linked to seeds: a user may have several, a seed belongs to one user. (It replaced discord_links, whose primary key
// was the Discord user, so one seed each; init copies the old rows over, see migrateDiscordLinks.)
const discordLinksTable = `CREATE TABLE IF NOT EXISTS discord_seeds (
	discord_id TEXT NOT NULL,
	seed       TEXT NOT NULL UNIQUE,
	name       TEXT NOT NULL,
	linked_at  BIGINT NOT NULL,
	PRIMARY KEY (discord_id, seed)
)`

// migrateDiscordLinks copies the one-seed-per-user table's rows into discord_seeds and drops it.
func (s *Store) migrateDiscordLinks() error {
	if has, err := s.columnExists("discord_links", "discord_id"); err != nil || !has {
		return err
	}
	if _, err := s.db.Exec(`INSERT INTO discord_seeds (discord_id, seed, name, linked_at) SELECT discord_id, seed, name, linked_at FROM discord_links WHERE seed NOT IN (SELECT seed FROM discord_seeds)`); err != nil {
		return err
	}
	_, err := s.db.Exec(`DROP TABLE discord_links`)
	return err
}

// DiscordLink is one of a Discord user's links: a seed and the name Discord shows for the user (as it was when they last signed in).
type DiscordLink struct {
	DiscordID string
	Seed      string
	Name      string
}

// DiscordLinksByID are the links of a Discord user, the one made first first (empty if they have none).
func (s *Store) DiscordLinksByID(ctx context.Context, discordID string) ([]DiscordLink, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT seed, name FROM discord_seeds WHERE discord_id = ? ORDER BY linked_at, seed`), discordID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DiscordLink
	for rows.Next() {
		l := DiscordLink{DiscordID: discordID}
		if err := rows.Scan(&l.Seed, &l.Name); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// DiscordLinkBySeed is the link of a seed, if a Discord user has it.
func (s *Store) DiscordLinkBySeed(ctx context.Context, seed string) (DiscordLink, bool, error) {
	l := DiscordLink{Seed: seed}
	err := s.db.QueryRowContext(ctx, s.q(`SELECT discord_id, name FROM discord_seeds WHERE seed = ?`), seed).Scan(&l.DiscordID, &l.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return DiscordLink{}, false, nil
	}
	return l, err == nil, err
}

// LinkDiscord links a Discord user to a seed, in addition to their others; any other user's link to this seed is replaced.
func (s *Store) LinkDiscord(ctx context.Context, discordID, name, seed string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.q(`DELETE FROM discord_seeds WHERE seed = ?`), seed); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO discord_seeds (discord_id, seed, name, linked_at) VALUES (?, ?, ?, ?)`), discordID, seed, name, now.Unix()); err != nil {
		return err
	}
	// Signing in again keeps the user's other links' names as Discord shows them now.
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE discord_seeds SET name = ? WHERE discord_id = ?`), name, discordID); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveDiscordLink moves the link of the seed from (if a Discord user has it) to the seed to, unless another Discord user already has that one. It reports
// whether it moved.
func (s *Store) MoveDiscordLink(ctx context.Context, from, to string) (bool, error) {
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE discord_seeds SET seed = ? WHERE seed = ? AND NOT EXISTS (SELECT 1 FROM discord_seeds WHERE seed = ?)`), to, from, to)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// UnlinkDiscord forgets the Discord user linked to a seed, if any.
func (s *Store) UnlinkDiscord(ctx context.Context, seed string) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM discord_seeds WHERE seed = ?`), seed)
	return err
}
