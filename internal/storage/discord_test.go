package storage

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestDiscordLinksSQLite(t *testing.T) {
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "discord.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	discordStore(t, s)
}

// TestDiscordLinksPostgres runs only when TEST_DATABASE_URL points at a throwaway PostgreSQL database.
func TestDiscordLinksPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	s, err := OpenPostgres(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	discordStore(t, s)
}

// A Discord user may be linked to several seeds and a seed belongs to one Discord user: another user linking a seed takes it over; a link follows the seed
// when the player changes it, unless the new seed is someone else's; unlinking forgets one seed.
func discordStore(t *testing.T, s *Store) {
	ctx, now := context.Background(), time.Now()
	// IDs and seeds of this run only (a Postgres database may hold an earlier run's).
	run := strconv.FormatInt(now.UnixNano(), 36)
	id := func(s string) string { return s + run }
	if ls, err := s.DiscordLinksByID(ctx, id("d1")); err != nil || len(ls) != 0 {
		t.Fatalf("no link yet: %v %v", ls, err)
	}
	if err := s.LinkDiscord(ctx, id("d1"), "Steve", id("seedaaaaaaaaaaaa"), now); err != nil {
		t.Fatal(err)
	}
	if err := s.LinkDiscord(ctx, id("d1"), "Steve", id("seedbbbbbbbbbbbb"), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	ls, _ := s.DiscordLinksByID(ctx, id("d1"))
	if len(ls) != 2 || ls[0].Seed != id("seedaaaaaaaaaaaa") || ls[1].Seed != id("seedbbbbbbbbbbbb") || ls[0].Name != "Steve" {
		t.Fatalf("by ID: %+v", ls)
	}
	if l, ok, _ := s.DiscordLinkBySeed(ctx, id("seedaaaaaaaaaaaa")); !ok || l.DiscordID != id("d1") {
		t.Fatalf("by seed: %+v", l)
	}
	// Another user linking a seed takes it over; the first keeps the rest.
	if err := s.LinkDiscord(ctx, id("d2"), "Mario", id("seedaaaaaaaaaaaa"), now); err != nil {
		t.Fatal(err)
	}
	if ls, _ := s.DiscordLinksByID(ctx, id("d1")); len(ls) != 1 || ls[0].Seed != id("seedbbbbbbbbbbbb") {
		t.Errorf("after the takeover: %+v", ls)
	}
	// The link follows a change of seed, but never onto a seed another user has.
	if moved, err := s.MoveDiscordLink(ctx, id("seedbbbbbbbbbbbb"), id("seedcccccccccccc")); err != nil || !moved {
		t.Fatalf("move: %v %v", moved, err)
	}
	if moved, _ := s.MoveDiscordLink(ctx, id("seedcccccccccccc"), id("seedaaaaaaaaaaaa")); moved {
		t.Error("moved onto another user's seed")
	}
	if ls, _ := s.DiscordLinksByID(ctx, id("d1")); len(ls) != 1 || ls[0].Seed != id("seedcccccccccccc") {
		t.Errorf("after the refused move: %+v", ls)
	}
	if err := s.UnlinkDiscord(ctx, id("seedcccccccccccc")); err != nil {
		t.Fatal(err)
	}
	if ls, _ := s.DiscordLinksByID(ctx, id("d1")); len(ls) != 0 {
		t.Error("still linked after unlinking")
	}
}

// A database from before a Discord user could have several seeds keeps its links.
func TestMigrateDiscordLinks(t *testing.T) {
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := s.db.Exec(`CREATE TABLE discord_links (discord_id TEXT PRIMARY KEY, seed TEXT NOT NULL UNIQUE, name TEXT NOT NULL, linked_at BIGINT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO discord_links VALUES ('7', 'oldseedoldseedold', 'Old', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := s.init(); err != nil {
		t.Fatal(err)
	}
	if ls, _ := s.DiscordLinksByID(context.Background(), "7"); len(ls) != 1 || ls[0].Seed != "oldseedoldseedold" || ls[0].Name != "Old" {
		t.Fatalf("migrated: %+v", ls)
	}
	if has, _ := s.columnExists("discord_links", "seed"); has {
		t.Error("the old table is still there")
	}
}
