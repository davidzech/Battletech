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

// A Discord user is linked to one seed and a seed to one Discord user: linking again replaces either; a link follows the seed when the player changes it,
// unless the new seed is someone else's; unlinking forgets it.
func discordStore(t *testing.T, s *Store) {
	ctx, now := context.Background(), time.Now()
	// IDs and seeds of this run only (a Postgres database may hold an earlier run's).
	run := strconv.FormatInt(now.UnixNano(), 36)
	id := func(s string) string { return s + run }
	if _, ok, err := s.DiscordLinkByID(ctx, id("d1")); err != nil || ok {
		t.Fatalf("no link yet: %v %v", ok, err)
	}
	if err := s.LinkDiscord(ctx, id("d1"), "Steve", id("seedaaaaaaaaaaaa"), now); err != nil {
		t.Fatal(err)
	}
	if l, ok, _ := s.DiscordLinkByID(ctx, id("d1")); !ok || l.Seed != id("seedaaaaaaaaaaaa") || l.Name != "Steve" {
		t.Fatalf("by ID: %+v", l)
	}
	if l, ok, _ := s.DiscordLinkBySeed(ctx, id("seedaaaaaaaaaaaa")); !ok || l.DiscordID != id("d1") {
		t.Fatalf("by seed: %+v", l)
	}
	// Another user linking the same seed takes it over; the first user's link to another seed replaces theirs.
	if err := s.LinkDiscord(ctx, id("d2"), "Mario", id("seedaaaaaaaaaaaa"), now); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.DiscordLinkByID(ctx, id("d1")); ok {
		t.Error("the seed's old Discord user is still linked")
	}
	if err := s.LinkDiscord(ctx, id("d2"), "Mario", id("seedbbbbbbbbbbbb"), now); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.DiscordLinkBySeed(ctx, id("seedaaaaaaaaaaaa")); ok {
		t.Error("the user's old seed is still linked")
	}
	// The link follows a change of seed, but never onto a seed another user has.
	if moved, err := s.MoveDiscordLink(ctx, id("seedbbbbbbbbbbbb"), id("seedcccccccccccc")); err != nil || !moved {
		t.Fatalf("move: %v %v", moved, err)
	}
	if err := s.LinkDiscord(ctx, id("d3"), "Pepper", id("seeddddddddddddd"), now); err != nil {
		t.Fatal(err)
	}
	if moved, _ := s.MoveDiscordLink(ctx, id("seedcccccccccccc"), id("seeddddddddddddd")); moved {
		t.Error("moved onto another user's seed")
	}
	if l, _, _ := s.DiscordLinkByID(ctx, id("d2")); l.Seed != id("seedcccccccccccc") {
		t.Errorf("after the refused move: %+v", l)
	}
	if err := s.UnlinkDiscord(ctx, id("seedcccccccccccc")); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.DiscordLinkByID(ctx, id("d2")); ok {
		t.Error("still linked after unlinking")
	}
}
