package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib" // pure-Go PostgreSQL driver
	_ "modernc.org/sqlite"             // pure-Go SQLite driver

	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
)

// Store is the database holding playthrough state: a local SQLite file, or PostgreSQL when the site is hosted
// somewhere without a persistent disk. Queries are written with ? placeholders and rebound for PostgreSQL.
type Store struct {
	db       *sql.DB
	postgres bool
}

// Playthrough is one account's tracked progress through the campaigns, identified by its seed.
type Playthrough struct {
	ID          string // hash of the seed, never the seed itself
	AccountName string // the account's name, whatever the player likes to call it ("" until named); stored in the playthroughs.company_name column
}

// Configured reports whether the account has been named, which is what setting a seed up amounts to.
func (p Playthrough) Configured() bool { return p.AccountName != "" }

// CampaignRun is a playthrough's run through one campaign. It exists once the campaign has been started, and has
// its own hangar (see hangar.go; loaded on its own, by Store.Hangar).
type CampaignRun struct {
	// Campaign is the run's key, which every table of a run is keyed by (with the playthrough): the campaign's slug for the player's first force of it (e.g.
	// "refusalwar"), slug~<id> for another (content.SlugOfKey reads the slug back).
	Campaign string
	// RunID is the force's number among the player's forces of the campaign, in its URL (/classic/<slug>/<run id>/): 1 for the first, given when it starts.
	RunID        string
	Warchest     int    // the force's finances in SP; starts at the campaign's starting_warchest
	ForceName    string // the campaign's force name, e.g. "Wolf's Dragoons", chosen when the campaign is started and editable on the Manage page ("" on a run from before it was asked)
	FreeRecruits int    // recruits that cost no SP (a mission outcome can grant them, e.g. a replacement for a pilot who died)
	Players      int    // how many players this campaign is played with: the Deploy wizard's default count (0 on a run from before it was asked)
	Standing            // a Hot Spots command's; zero on any other run
	// Debt is a Hot Spots command's Warchest Debt (hotspots.Ledger): what maintenance and transport cost beyond its warchest, owed since DebtSince (a campaign
	// month); 0 when it owes nothing, and on any other run.
	Debt, DebtSince int
}

// InDebt reports whether the run owes Warchest Debt: it may not buy services or equipment or improve its pilots until it is paid.
func (r CampaignRun) InDebt() bool { return r.Debt > 0 }

// Standing is a Hot Spots command's (content.KindHotSpots): the Scale its contracts and tracks are played at (1 or more), its Reputation, the region it is
// in (one of the campaign's start_regions, e.g. Draconis Reach), the faction whose units its purchases offer ("" for Custom: every unit of the era) and the
// campaign month it is in (year×12 + month − 1, content.MonthLabel; 0 on a command from before months), whether it plays with the handicap rule, and
// whether it tracks jumps (the optional Tracking Jumps rule) with the star system it is at (the star map's name, internal/starmap; "" when it doesn't).
type Standing struct {
	Scale, Reputation int
	Location, Faction string
	Month             int
	Handicap          bool
	TrackingJumps     bool
	// MechCommander: the command plays 'Mech Commander (Draconis Reach p. 38): 3,500 BV a Scale and no free Battlefield Support Points, the default (every
	// command from before too); false plays the 32 BSP a Scale converted to BV, an opt-in (stored so: campaign_runs.bsp).
	MechCommander bool
	System        string
}

// ForceLabel is the force's name, or a plain "Your force" for a run from before forces were named.
func (r CampaignRun) ForceLabel() string {
	if r.ForceName == "" {
		return "Your force"
	}
	return r.ForceName
}

// WarchestText is the warchest with a thousands separator, e.g. "4,500".
func (r CampaignRun) WarchestText() string { return format.Commas(r.Warchest) }

// Started reports whether the campaign has been started (a zero CampaignRun means it hasn't).
func (r CampaignRun) Started() bool { return r.Campaign != "" }

// timestampColumn is the created_at / started_at column type, which differs between the two databases.
func (s *Store) timestampColumn() string {
	if s.postgres {
		return "TIMESTAMPTZ NOT NULL DEFAULT now()"
	}
	return "TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP"
}

func (s *Store) playthroughsDDL(table string, ifNotExists bool) string {
	exists := ""
	if ifNotExists {
		exists = "IF NOT EXISTS "
	}
	return fmt.Sprintf(`CREATE TABLE %s%s (
	id           TEXT PRIMARY KEY,
	created_at   %s,
	company_name TEXT NOT NULL DEFAULT '',
	owner_uid    TEXT NOT NULL DEFAULT ''
)`, exists, table, s.timestampColumn())
}

// schemaStatements are run one at a time (not as one multi-statement string) so both drivers accept them.
func (s *Store) schemaStatements() []string {
	return []string{
		s.playthroughsDDL("playthroughs", true),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS campaign_runs (
	playthrough_id  TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	campaign        TEXT NOT NULL,
	started_at      %s,
	PRIMARY KEY (playthrough_id, campaign)
)`, s.timestampColumn()),
		// The players' own MekBay user IDs are no longer asked for (every player's account is derived from the seed); forget any that were saved.
		`DROP TABLE IF EXISTS player_accounts`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS scenario_completions (
	playthrough_id TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	campaign       TEXT NOT NULL,
	scenario_id    TEXT NOT NULL,
	completed_at   %s,
	outcome        TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (playthrough_id, campaign, scenario_id)
)`, s.timestampColumn()),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS campaign_keywords (
	playthrough_id TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	campaign       TEXT NOT NULL,
	keyword        TEXT NOT NULL,
	scenario_id    TEXT NOT NULL,
	granted_at     %s,
	PRIMARY KEY (playthrough_id, campaign, keyword)
)`, s.timestampColumn()),
		`CREATE TABLE IF NOT EXISTS mekbay_operations (
	playthrough_id TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	campaign       TEXT NOT NULL,
	scenario_id    TEXT NOT NULL,
	opfor_instance TEXT NOT NULL,
	operation_id   TEXT NOT NULL,
	status_json    TEXT NOT NULL DEFAULT '',
	status_at      INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (playthrough_id, campaign, scenario_id)
)`,
		`CREATE TABLE IF NOT EXISTS campaign_checkpoints (
	playthrough_id TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	campaign       TEXT NOT NULL,
	seq            INTEGER NOT NULL,
	label          TEXT NOT NULL,
	created_at     INTEGER NOT NULL,
	snapshot       TEXT NOT NULL,
	PRIMARY KEY (playthrough_id, campaign, seq)
)`,
		// The campaign history (history.go): append-only, numbered per campaign, never part of a checkpoint.
		`CREATE TABLE IF NOT EXISTS campaign_history (
	playthrough_id TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	campaign       TEXT NOT NULL,
	seq            INTEGER NOT NULL,
	at             INTEGER NOT NULL,
	kind           TEXT NOT NULL,
	text           TEXT NOT NULL,
	sp             INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (playthrough_id, campaign, seq)
)`,
		`CREATE TABLE IF NOT EXISTS mekbay_links (
	id             TEXT PRIMARY KEY,
	playthrough_id TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	campaign       TEXT NOT NULL,
	label          TEXT NOT NULL,
	account        TEXT NOT NULL,
	ttl_seconds    BIGINT NOT NULL,
	expires_at     BIGINT NOT NULL,
	UNIQUE (playthrough_id, campaign, label)
)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS named_pilots (
	id               TEXT PRIMARY KEY,
	playthrough_id   TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	campaign         TEXT NOT NULL,
	name             TEXT NOT NULL,
	portrait         TEXT NOT NULL DEFAULT '',
	rank             TEXT NOT NULL DEFAULT '',
	created_at       %s,
	fallen           INTEGER NOT NULL DEFAULT 0,
	sp_gunnery       INTEGER NOT NULL DEFAULT 0 CHECK (sp_gunnery >= 0),
	sp_piloting      INTEGER NOT NULL DEFAULT 0 CHECK (sp_piloting >= 0),
	sp_edge_tokens   INTEGER NOT NULL DEFAULT 0 CHECK (sp_edge_tokens >= 0),
	sp_edge_abilities INTEGER NOT NULL DEFAULT 0 CHECK (sp_edge_abilities >= 0),
	sp_total         INTEGER NOT NULL DEFAULT 0 CHECK (sp_total >= 0)
)`, s.timestampColumn()),
		`CREATE TABLE IF NOT EXISTS pilot_abilities (
	pilot_id TEXT NOT NULL REFERENCES named_pilots(id) ON DELETE CASCADE,
	ability  TEXT NOT NULL,
	seq      INTEGER NOT NULL,
	PRIMARY KEY (pilot_id, ability)
)`,
		`CREATE INDEX IF NOT EXISTS named_pilots_by_run ON named_pilots (playthrough_id, campaign)`,
		// A Hot Spots command's contracts (hotspots.go), one row each, numbered within the run; the one with no outcome is in force.
		`CREATE TABLE IF NOT EXISTS hotspots_contracts (
	playthrough_id  TEXT NOT NULL,
	campaign        TEXT NOT NULL,
	seq             INTEGER NOT NULL,
	name            TEXT NOT NULL,
	employer        TEXT NOT NULL DEFAULT '',
	kind            TEXT NOT NULL DEFAULT '',
	months          INTEGER NOT NULL,
	scale           INTEGER NOT NULL,
	offered         TEXT NOT NULL,
	terms           TEXT NOT NULL,
	reputation_used INTEGER NOT NULL DEFAULT 0,
	signed_month    INTEGER NOT NULL DEFAULT 0,
	months_paid     INTEGER NOT NULL DEFAULT 0,
	ended_month     INTEGER NOT NULL DEFAULT 0,
	outcome         TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (playthrough_id, campaign, seq)
)`,
		// A Hot Spots command's tracks (tracks.go): one row each, by contract and number, planned (its OpFor read from a link) and then completed.
		`CREATE TABLE IF NOT EXISTS hotspots_tracks (
	playthrough_id TEXT NOT NULL,
	campaign       TEXT NOT NULL,
	contract_seq   INTEGER NOT NULL,
	num            INTEGER NOT NULL,
	month          INTEGER NOT NULL DEFAULT 0,
	name           TEXT NOT NULL DEFAULT '',
	kind           TEXT NOT NULL DEFAULT '',
	role           TEXT NOT NULL DEFAULT '',
	scale          INTEGER NOT NULL DEFAULT 1,
	opfor          TEXT NOT NULL DEFAULT '',
	opfor_name     TEXT NOT NULL DEFAULT '',
	opfor_bv       INTEGER NOT NULL DEFAULT 0,
	status         TEXT NOT NULL DEFAULT 'planned',
	result         TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (playthrough_id, campaign, contract_seq, num)
)`,
		// A Hot Spots command's collection of miniatures (collection.go): the shared MekBay tag its random tables draw from, the month it took effect from,
		// the one before it, and the last list read from MekBay (JSON).
		`CREATE TABLE IF NOT EXISTS hotspots_collection (
	playthrough_id TEXT NOT NULL,
	campaign       TEXT NOT NULL,
	source         TEXT NOT NULL DEFAULT '',
	since_month    INTEGER NOT NULL DEFAULT 0,
	prev_source    TEXT NOT NULL DEFAULT '',
	cache_source   TEXT NOT NULL DEFAULT '',
	cache          TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (playthrough_id, campaign)
)`,
		// What a random table's unit was replaced by (collection.go), kept so a month's market doesn't change when the collection does.
		`CREATE TABLE IF NOT EXISTS hotspots_swaps (
	playthrough_id TEXT NOT NULL,
	campaign       TEXT NOT NULL,
	month          INTEGER NOT NULL,
	place          TEXT NOT NULL,
	offer          INTEGER NOT NULL,
	original       TEXT NOT NULL,
	unit           TEXT NOT NULL,
	PRIMARY KEY (playthrough_id, campaign, month, place, offer, original)
)`,
	}
}

// columnExists reports whether table has the named column (false if the table doesn't exist).
func (s *Store) columnExists(table, column string) (bool, error) {
	var n int
	var err error
	if s.postgres {
		err = s.db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2`, table, column).Scan(&n)
	} else {
		err = s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&n)
	}
	return n > 0, err
}

// migrateLegacy upgrades a database from before companies and per-campaign hangars, when each playthrough held a
// single hangar link and player count. That hangar data, and the operations that hung off it, are dropped (players
// re-enter their hangar when they start a campaign); the seed, its creation time and any MekBay owner UID are kept.
func (s *Store) migrateLegacy() error {
	legacy, err := s.columnExists("playthroughs", "hangar_instance")
	if err != nil || !legacy {
		return err
	}
	owner := "''"
	if has, err := s.columnExists("playthroughs", "owner_uid"); err != nil {
		return err
	} else if has {
		owner = "owner_uid"
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS mekbay_operations`,
		s.playthroughsDDL("playthroughs_new", false),
		`INSERT INTO playthroughs_new (id, created_at, owner_uid) SELECT id, created_at, ` + owner + ` FROM playthroughs`,
		`DROP TABLE playthroughs`,
		`ALTER TABLE playthroughs_new RENAME TO playthroughs`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// init migrates an older database if needed, then creates whatever is missing.
func (s *Store) init() error {
	if err := s.migrateLegacy(); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	// The links table once held its accounts sealed under a server key. Links are made again whenever a page asks for them, so an old table is simply dropped.
	if sealed, err := s.columnExists("mekbay_links", "sealed"); err != nil {
		return err
	} else if sealed {
		if _, err := s.db.Exec(`DROP TABLE mekbay_links`); err != nil {
			return fmt.Errorf("drop the old links table: %w", err)
		}
	}
	for _, stmt := range append(append(s.schemaStatements(), s.acesSchema()...), discordLinksTable) {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("apply schema: %w", err)
		}
	}
	if err := s.migrateAces(); err != nil {
		return fmt.Errorf("migrate the Aces tables: %w", err)
	}
	if err := s.migrateDiscordLinks(); err != nil {
		return fmt.Errorf("migrate the Discord links: %w", err)
	}
	// Columns added after a table first shipped. CREATE TABLE IF NOT EXISTS leaves an existing table as it was, so they
	// are added here (neither database has ADD COLUMN IF NOT EXISTS in common).
	if err := s.ensureColumn("mekbay_operations", "status_json", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("mekbay_operations", "allies_instance", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("mekbay_operations", "status_at", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// The hangar units a battle deployed (JSON), so a unit deleted from it in MekBay is noticed ('' for a battle started before it was kept).
	// The named pilots a battle deployed, by their unit's ID in it (JSON; '' for a battle started before).
	if err := s.ensureColumn("mekbay_operations", "crew", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("mekbay_operations", "deployed", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// The last history entry when a checkpoint was taken: rolling back to it deletes every later entry (0 for a checkpoint older than the history).
	if err := s.ensureColumn("campaign_checkpoints", "history_seq", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("campaign_runs", "warchest", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// A run's own ID, in its force's URL; runs from before get one each, then IDs are unique within a playthrough.
	if err := s.ensureColumn("campaign_runs", "run_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.fillRunIDs(); err != nil {
		return err
	}
	// A named pilot wounded in their last mission (1 to 5 crew hits): they sit out the next one and are healed when it is completed.
	if err := s.ensureColumn("named_pilots", "wounded", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("campaign_runs", "players", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("campaign_runs", "force_name", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("campaign_runs", "free_recruits", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// A Hot Spots command's Scale and Reputation (0 on any other run).
	if err := s.ensureColumn("campaign_runs", "scale", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("campaign_runs", "reputation", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("campaign_runs", "location", "TEXT NOT NULL DEFAULT ''"); err != nil { // where a Hot Spots command is
		return err
	}
	if err := s.ensureColumn("campaign_runs", "faction", "TEXT NOT NULL DEFAULT ''"); err != nil { // a Hot Spots command's faction
		return err
	}
	if err := s.ensureColumn("campaign_runs", "month", "INTEGER NOT NULL DEFAULT 0"); err != nil { // a Hot Spots command's campaign month
		return err
	}
	if err := s.ensureColumn("campaign_runs", "handicap", "INTEGER NOT NULL DEFAULT 0"); err != nil { // a Hot Spots command plays with the handicap rule
		return err
	}
	// A Hot Spots command plays with Battlefield Support Points (opted into), else 'Mech Commander: every command from before plays 'Mech Commander. (A
	// mech_commander column, there for a few days, is left unread.)
	if err := s.ensureColumn("campaign_runs", "bsp", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("campaign_runs", "tracking_jumps", "INTEGER NOT NULL DEFAULT 0"); err != nil { // a Hot Spots command tracks jumps
		return err
	}
	if err := s.ensureColumn("campaign_runs", "star_system", "TEXT NOT NULL DEFAULT ''"); err != nil { // the star system a command that tracks jumps is at
		return err
	}
	// Where a Hot Spots contract was signed and where it took the command, and the jumps it took (Tracking Jumps; 0 without, or before systems).
	for _, c := range [][2]string{{"origin", "TEXT NOT NULL DEFAULT ''"}, {"destination", "TEXT NOT NULL DEFAULT ''"}, {"jumps", "INTEGER NOT NULL DEFAULT 0"},
		{"offer", "TEXT NOT NULL DEFAULT ''"},
		{"tracks", "TEXT NOT NULL DEFAULT ''"}} { // and the offer it was signed from (a hot spot's contract id, a random one's), and its tracks as rolled (JSON; '' when not rolled)
		if err := s.ensureColumn("hotspots_contracts", c[0], c[1]); err != nil {
			return err
		}
	}
	if err := s.ensureColumn("campaign_runs", "paid_month", "INTEGER NOT NULL DEFAULT 0"); err != nil { // the last month a Hot Spots command paid maintenance for
		return err
	}
	// A Hot Spots command's Warchest Debt and the month it began; a contract's travel months before its own (Tracking Jumps, 4+ jumps).
	for _, c := range [][3]string{{"campaign_runs", "debt", "INTEGER NOT NULL DEFAULT 0"}, {"campaign_runs", "debt_since", "INTEGER NOT NULL DEFAULT 0"},
		{"hotspots_contracts", "travel_months", "INTEGER NOT NULL DEFAULT 0"},
		{"hotspots_contracts", "deferred", "INTEGER NOT NULL DEFAULT 0"},
		{"hotspots_tracks", "opfor_random", "INTEGER NOT NULL DEFAULT 0"}, // the OpFor was rolled by the site, not pasted
		{"hotspots_tracks", "hires", "TEXT NOT NULL DEFAULT ''"},          // a track's temporary hires (JSON ids, '' for none)
		{"hotspots_tracks", "complications", "TEXT NOT NULL DEFAULT ''"},  // the Command Complications rolled for it (JSON, '' for none)
		{"hotspots_tracks", "terrain", "TEXT NOT NULL DEFAULT ''"},        // the terrain and mapsheets rolled for it (JSON, '' for none)
		// its journey between contracts (JSON, '' for none) and its reduced maintenance at the hiring halls: months used, standard months paid in a row since
		{"campaign_runs", "trip", "TEXT NOT NULL DEFAULT ''"}, {"campaign_runs", "hall_used", "INTEGER NOT NULL DEFAULT 0"},
		{"campaign_runs", "hall_standard", "INTEGER NOT NULL DEFAULT 0"},
		{"campaign_runs", "market", "TEXT NOT NULL DEFAULT ''"},    // what it bought from its monthly market (MarketState, JSON)
		{"campaign_runs", "scrapyard", "TEXT NOT NULL DEFAULT ''"}, // what it bought from the Scrapyard (ScrapState, JSON)
		{"campaign_runs", "rest", "TEXT NOT NULL DEFAULT ''"},      // the units repaired this month, which miss its next track (RestState, JSON)
		// Exchange salvage's SP, to be spent on repairs in the month it was paid in or lost (tracks.go)
		{"campaign_runs", "repair_credit", "INTEGER NOT NULL DEFAULT 0"}, {"campaign_runs", "repair_credit_month", "INTEGER NOT NULL DEFAULT 0"}} {
		if err := s.ensureColumn(c[0], c[1], c[2]); err != nil {
			return err
		}
	}
	if err := s.ensureColumn("named_pilots", "mvps", "INTEGER NOT NULL DEFAULT 0"); err != nil { // missions the pilot was MVP of; from 0 when added
		return err
	}
	if err := s.ensureColumn("campaign_runs", "battle_claim", "BIGINT NOT NULL DEFAULT 0"); err != nil { // see ClaimBattle
		return err
	}
	if err := s.ensureColumn("campaign_runs", "battle_claim_scenario", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// The run's hangar, as MekBay saves a force (hangar.go).
	if err := s.ensureColumn("campaign_runs", "hangar", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// Before hangars lived in the database, a run's hangar was a force in MekBay (hangar_url, hangar_instance, source_url), each checkpoint held a frozen copy
	// of it there (hangar_copy), and pages read a cached copy (hangar_cache). A one-time import brought them all in; what it read is dropped.
	for _, c := range [][2]string{{"campaign_runs", "hangar_url"}, {"campaign_runs", "hangar_instance"}, {"campaign_runs", "source_url"}, {"campaign_checkpoints", "hangar_copy"}} {
		if err := s.dropColumn(c[0], c[1]); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(`DROP TABLE IF EXISTS hangar_cache`); err != nil {
		return fmt.Errorf("drop the hangar cache: %w", err)
	}
	if err := s.ensureColumn("scenario_completions", "outcome", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("named_pilots", "portrait", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	if err := s.ensureColumn("named_pilots", "rank", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	if err := s.ensureColumn("named_pilots", "sp_total", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	// A pilot's total can never be below what they have allocated. Pilots from before the total was tracked had every SP
	// allocated, so this sets their total to that sum (and does nothing to any pilot that is already consistent).
	if _, err := s.db.Exec(`UPDATE named_pilots SET sp_total = sp_gunnery + sp_piloting + sp_edge_tokens + sp_edge_abilities
		WHERE sp_total < sp_gunnery + sp_piloting + sp_edge_tokens + sp_edge_abilities`); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	// A campaign started before the history existed (or whose start line was never written) gets its start line, as line 0, so a rollback never takes it away.
	// Only what the run row knows goes in it: the force's name and when it started.
	epoch := `CAST(strftime('%s', r.started_at) AS INTEGER)`
	if s.postgres {
		epoch = `CAST(EXTRACT(EPOCH FROM r.started_at) AS BIGINT)`
	}
	if _, err := s.db.Exec(`INSERT INTO campaign_history (playthrough_id, campaign, seq, at, kind, text, sp)
		SELECT r.playthrough_id, r.campaign, 0, ` + epoch + `, '` + HistoryCampaign + `',
			'Started the campaign as ' || CASE WHEN r.force_name = '' THEN 'your force' ELSE r.force_name END || '.', 0
		FROM campaign_runs r
		WHERE NOT EXISTS (SELECT 1 FROM campaign_history h WHERE h.playthrough_id = r.playthrough_id AND h.campaign = r.campaign
			AND (h.seq = 0 OR h.text LIKE 'Started the campaign%'))`); err != nil {
		return fmt.Errorf("backfill the campaign history: %w", err)
	}
	// The Funds kind became Corrections, which also takes the Advanced Management lines that were logged as pilot changes (and Mark KIA, which was untagged).
	if _, err := s.db.Exec(`UPDATE campaign_history SET kind = '` + HistoryCorrections + `'
		WHERE kind = 'funds' OR (kind = '` + HistoryPilot + `' AND (text LIKE '%(Advanced Management).' OR text LIKE '% was marked killed in action.'))`); err != nil {
		return fmt.Errorf("migrate the history kinds: %w", err)
	}
	return nil
}

// ensureColumn adds a column to a table that doesn't have it yet.
func (s *Store) ensureColumn(table, column, definition string) error {
	has, err := s.columnExists(table, column)
	if err != nil || has {
		return err
	}
	_, err = s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
	return err
}

// dropColumn drops a column a table no longer has a use for, if it is there.
func (s *Store) dropColumn(table, column string) error {
	has, err := s.columnExists(table, column)
	if err != nil || !has {
		return err
	}
	if _, err := s.db.Exec("ALTER TABLE " + table + " DROP COLUMN " + column); err != nil {
		return fmt.Errorf("drop %s.%s: %w", table, column, err)
	}
	return nil
}

// OpenSQLite opens (creating if needed) the SQLite database at path and applies the schema.
func OpenSQLite(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	// Personal-use scale: a single connection avoids "database is locked" surprises.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.init(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// OpenPostgres connects to the PostgreSQL database at url (postgres://user:pass@host:port/db?sslmode=require)
// and applies the schema.
func OpenPostgres(url string) (*Store, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}
	s := &Store{db: db, postgres: true}
	if err := s.init(); err != nil {
		diag := postgresDiagnostics(db)
		db.Close()
		return nil, fmt.Errorf("%w (%s)", err, diag)
	}
	return s, nil
}

// postgresDiagnostics describes who we are connected as and what that role may do, to explain a failed schema
// setup (managed Postgres 15+ only lets the database owner create tables in the public schema).
func postgresDiagnostics(db *sql.DB) string {
	var user, database, owner, schemas string
	var inPublic, inDatabase bool
	err := db.QueryRow(`
		SELECT current_user, current_database(),
		       (SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname = current_database()),
		       has_schema_privilege('public', 'CREATE'),
		       has_database_privilege(current_database(), 'CREATE'),
		       (SELECT string_agg(nspname || ' owned by ' || pg_get_userbyid(nspowner), ', ') FROM pg_namespace
		         WHERE nspname NOT LIKE 'pg\_%' AND nspname <> 'information_schema')`,
	).Scan(&user, &database, &owner, &inPublic, &inDatabase, &schemas)
	if err != nil {
		return "diagnostics unavailable: " + err.Error()
	}
	return fmt.Sprintf("connected as %q to database %q owned by %q; create in public schema: %v; create schemas: %v; schemas: %s",
		user, database, owner, inPublic, inDatabase, schemas)
}

// q rebinds ? placeholders to $1, $2, ... for PostgreSQL.
func (s *Store) q(query string) string {
	if !s.postgres {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// EnsurePlaythrough records a playthrough ID if it isn't already known and reports whether it was new.
func (s *Store) EnsurePlaythrough(ctx context.Context, id string) (created bool, err error) {
	res, err := s.db.ExecContext(ctx, s.q(`INSERT INTO playthroughs (id) VALUES (?) ON CONFLICT (id) DO NOTHING`), id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Playthrough loads a playthrough; ok is false if the ID is unknown.
func (s *Store) Playthrough(ctx context.Context, id string) (p Playthrough, ok bool, err error) {
	err = s.db.QueryRowContext(ctx,
		s.q(`SELECT id, company_name FROM playthroughs WHERE id = ?`), id,
	).Scan(&p.ID, &p.AccountName)
	if errors.Is(err, sql.ErrNoRows) {
		return Playthrough{}, false, nil
	}
	if err != nil {
		return p, false, err
	}
	return p, true, nil
}

func (s *Store) updatePlaythrough(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, s.q(query), args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SetAccountName stores the account's name.
func (s *Store) SetAccountName(ctx context.Context, id, name string) error {
	return s.updatePlaythrough(ctx, `UPDATE playthroughs SET company_name = ? WHERE id = ?`, name, id)
}

// SetWarchest overrides the force's funds (SP), to correct a mistake or a mismatch. ErrNoRows means the campaign isn't started.
func (s *Store) SetWarchest(ctx context.Context, playthroughID, campaign string, funds int) error {
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE campaign_runs SET warchest = ? WHERE playthrough_id = ? AND campaign = ?`), funds, playthroughID, campaign)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ErrInsufficientFunds is returned when the warchest can't cover a charge.
var ErrInsufficientFunds = errors.New("not enough funds in the warchest")

// ErrInDebt is returned for a charge while a Hot Spots command owes Warchest Debt: it may not buy services or equipment or improve its pilots (p. 36).
var ErrInDebt = errors.New("the command is in Warchest Debt")

// SpendWarchest takes funds out of the warchest in one statement, so two charges can't overspend it, and returns the warchest the charge left. When the
// warchest can't cover it nothing is taken, and it returns ErrInsufficientFunds with the warchest as it is (0 for a campaign not started), so a reply can say
// what there is even when another request changed it since this one loaded the run.
func (s *Store) SpendWarchest(ctx context.Context, playthroughID, campaign string, amount int) (left int, err error) {
	err = s.db.QueryRowContext(ctx, s.q(`UPDATE campaign_runs SET warchest = warchest - ? WHERE playthrough_id = ? AND campaign = ? AND warchest >= ? AND debt = 0 RETURNING warchest`),
		amount, playthroughID, campaign, amount).Scan(&left)
	if !errors.Is(err, sql.ErrNoRows) {
		return left, err
	}
	var debt int
	err = s.db.QueryRowContext(ctx, s.q(`SELECT warchest, debt FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign).Scan(&left, &debt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if debt > 0 {
		return left, ErrInDebt
	}
	return left, ErrInsufficientFunds
}

// RefundWarchest puts funds in (back, when a charge's work failed, or a sale's price) and returns the warchest it made. sql.ErrNoRows if the campaign hasn't
// been started.
func (s *Store) RefundWarchest(ctx context.Context, playthroughID, campaign string, amount int) (warchest int, err error) {
	err = s.db.QueryRowContext(ctx, s.q(`UPDATE campaign_runs SET warchest = warchest + ? WHERE playthrough_id = ? AND campaign = ? RETURNING warchest`),
		amount, playthroughID, campaign).Scan(&warchest)
	return warchest, err
}

// Run loads a playthrough's run through a campaign; ok is false if the campaign hasn't been started.
func (s *Store) Run(ctx context.Context, playthroughID, campaign string) (r CampaignRun, ok bool, err error) {
	err = s.db.QueryRowContext(ctx,
		s.q(`SELECT `+runColumns+` FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`),
		playthroughID, campaign,
	).Scan(&r.Campaign, &r.RunID, &r.Warchest, &r.Players, &r.ForceName, &r.FreeRecruits, &r.Scale, &r.Reputation, &r.Location, &r.Faction, &r.Month, (*intFlag)(&r.Handicap), (*intFlag)(&r.TrackingJumps), (*notFlag)(&r.MechCommander), &r.System, &r.Debt, &r.DebtSince)
	if errors.Is(err, sql.ErrNoRows) {
		return CampaignRun{}, false, nil
	}
	return r, err == nil, err
}

// slugOfKey is the campaign slug of a run's key (content.SlugOfKey).
func slugOfKey(key string) string {
	slug, _, _ := strings.Cut(key, "~")
	return slug
}

const runColumns = `campaign, run_id, warchest, players, force_name, free_recruits, scale, reputation, location, faction, month, handicap, tracking_jumps, bsp, star_system, debt, debt_since`

// runsOf is the SQL condition matching a campaign's runs by their keys: its slug itself (its first force) or slug~<n>, by an exact prefix (substr, in
// SQLite and Postgres alike), not LIKE, whose _ and % in a slug would match other campaigns' keys. Its arguments: runsOfArgs.
const runsOf = `(campaign = ? OR substr(campaign, 1, ?) = ?)`

func runsOfArgs(slug string) []any { return []any{slug, len(slug) + 1, slug + "~"} }

// RunByID finds one of the playthrough's runs of a campaign (by its slug) by its ID (its URL's number).
func (s *Store) RunByID(ctx context.Context, playthroughID, slug, runID string) (r CampaignRun, ok bool, err error) {
	if runID == "" {
		return CampaignRun{}, false, nil
	}
	err = s.db.QueryRowContext(ctx, s.q(`SELECT `+runColumns+` FROM campaign_runs WHERE playthrough_id = ? AND `+runsOf+` AND run_id = ?`),
		append(append([]any{playthroughID}, runsOfArgs(slug)...), runID)...).
		Scan(&r.Campaign, &r.RunID, &r.Warchest, &r.Players, &r.ForceName, &r.FreeRecruits, &r.Scale, &r.Reputation, &r.Location, &r.Faction, &r.Month, (*intFlag)(&r.Handicap), (*intFlag)(&r.TrackingJumps), (*notFlag)(&r.MechCommander), &r.System, &r.Debt, &r.DebtSince)
	if errors.Is(err, sql.ErrNoRows) {
		return CampaignRun{}, false, nil
	}
	return r, err == nil, err
}

// Runs lists the playthrough's runs (forces) of one campaign, by its slug, oldest first.
func (s *Store) Runs(ctx context.Context, playthroughID, slug string) ([]CampaignRun, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT `+runColumns+` FROM campaign_runs WHERE playthrough_id = ? AND `+runsOf+` ORDER BY started_at, campaign`),
		append([]any{playthroughID}, runsOfArgs(slug)...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CampaignRun
	for rows.Next() {
		var r CampaignRun
		if err := rows.Scan(&r.Campaign, &r.RunID, &r.Warchest, &r.Players, &r.ForceName, &r.FreeRecruits, &r.Scale, &r.Reputation, &r.Location, &r.Faction, &r.Month, (*intFlag)(&r.Handicap), (*intFlag)(&r.TrackingJumps), (*notFlag)(&r.MechCommander), &r.System, &r.Debt, &r.DebtSince); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// NewRunKey is the key a new force of the campaign (by its slug) takes: the slug itself while the player has no run under it (their first force, as every run
// was before a campaign could have several), else slug~<the number it will take>.
func (s *Store) NewRunKey(ctx context.Context, playthroughID, slug string) (string, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, slug).Scan(&n); err != nil {
		return "", err
	}
	if n == 0 {
		return slug, nil
	}
	next, err := s.nextRunID(ctx, s.db, playthroughID, slug)
	if err != nil {
		return "", err
	}
	return slug + "~" + next, nil
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// nextRunID is the number the playthrough's next force of a campaign takes: one more than the highest so far (1 for the first).
func (s *Store) nextRunID(ctx context.Context, q queryRower, playthroughID, slug string) (string, error) {
	var max int
	err := q.QueryRowContext(ctx, s.q(`SELECT COALESCE(MAX(CAST(run_id AS INTEGER)), 0) FROM campaign_runs WHERE playthrough_id = ? AND `+runsOf+` AND run_id <> ''`),
		append([]any{playthroughID}, runsOfArgs(slug)...)...).Scan(&max)
	return strconv.Itoa(max + 1), err
}

// fillRunIDs numbers every run without an ID (from before runs had them): a player had one run per campaign then, so each becomes force 1 of its campaign.
func (s *Store) fillRunIDs() error {
	_, err := s.db.Exec(`UPDATE campaign_runs SET run_id = '1' WHERE run_id = ''`)
	return err
}

// SetForceName renames a started campaign's force. sql.ErrNoRows if the campaign hasn't been started.
func (s *Store) SetForceName(ctx context.Context, playthroughID, campaign, name string) error {
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE campaign_runs SET force_name = ? WHERE playthrough_id = ? AND campaign = ?`), name, playthroughID, campaign)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SetStanding sets a Hot Spots command's Scale, Reputation, region, faction, month, handicap rule and Tracking Jumps with its system. sql.ErrNoRows if the
// campaign hasn't been started.
func (s *Store) SetStanding(ctx context.Context, playthroughID, campaign string, st Standing) error {
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE campaign_runs SET scale = ?, reputation = ?, location = ?, faction = ?, month = ?, handicap = ?, tracking_jumps = ?, bsp = ?, star_system = ? WHERE playthrough_id = ? AND campaign = ?`),
		st.Scale, st.Reputation, st.Location, st.Faction, st.Month, boolInt(st.Handicap), boolInt(st.TrackingJumps), boolInt(!st.MechCommander), st.System, playthroughID, campaign)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SetMissingSystems places every run of a campaign (its slug's, and slug~n) that has no star system, a Hot Spots command started before systems were kept,
// at its region's system (byRegion), or with a region not in it at fallback. It answers how many runs it placed.
func (s *Store) SetMissingSystems(ctx context.Context, slug string, byRegion map[string]string, fallback string) (int64, error) {
	var placed int64
	set := func(system, where string, args ...any) error {
		res, err := s.db.ExecContext(ctx, s.q(`UPDATE campaign_runs SET star_system = ? WHERE star_system = '' AND `+runsOf+where),
			append(append([]any{system}, runsOfArgs(slug)...), args...)...)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		placed += n
		return nil
	}
	for region, system := range byRegion {
		if err := set(system, ` AND location = ?`, region); err != nil {
			return placed, err
		}
	}
	if fallback != "" {
		if err := set(fallback, ""); err != nil {
			return placed, err
		}
	}
	return placed, nil
}

// MoveNegativeWarchests turns every run of a campaign (slug, slug~n) whose warchest went below zero, before Warchest Debt was kept, into a warchest of 0 owing
// that much, in debt since its current month. It answers how many it moved.
func (s *Store) MoveNegativeWarchests(ctx context.Context, slug string) (int64, error) {
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE campaign_runs SET debt = debt - warchest, debt_since = month, warchest = 0 WHERE warchest < 0 AND `+runsOf), runsOfArgs(slug)...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetRunPlayers changes how many players a started campaign is played with, which is the count the Deploy wizard starts at.
// sql.ErrNoRows if the campaign hasn't been started.
func (s *Store) SetRunPlayers(ctx context.Context, playthroughID, campaign string, players int) error {
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE campaign_runs SET players = ? WHERE playthrough_id = ? AND campaign = ?`), players, playthroughID, campaign)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ErrAlreadyStarted is returned when pilots are given to start a campaign that has already been started.
var ErrAlreadyStarted = errors.New("this campaign has already been started")

// StartRunWithPilots starts a campaign with its hangar (a force's saved data, see hangar.go) and creates its starting named pilots, all or nothing. It refuses
// (ErrAlreadyStarted) if the campaign was already started, so submitting the wizard twice can't make duplicate pilots.
func (s *Store) StartRunWithPilots(ctx context.Context, playthroughID, campaign string, hangar []byte, pilots []pilot.NewPilot, warchest, players int, forceName string) error {
	return s.StartRunWith(ctx, playthroughID, campaign, RunStart{Hangar: hangar, Pilots: pilots, Warchest: warchest, Players: players, ForceName: forceName})
}

// RunStart is what a run starts with (StartRunWith).
type RunStart struct {
	Hangar            []byte
	Pilots            []pilot.NewPilot
	Warchest, Players int
	ForceName         string
	Standing          // a Hot Spots command's; zero for any other run
	// Contracts are an imported Hot Spots command's hot spots done before (Contract.Imported), in the order given.
	Contracts []Contract
}

// StartRunWith is StartRunWithPilots with everything a run can start with, a Hot Spots command's standing too.
func (s *Store) StartRunWith(ctx context.Context, playthroughID, campaign string, start RunStart) error {
	hangar, pilots, warchest, players, forceName := start.Hangar, start.Pilots, start.Warchest, start.Players, start.ForceName
	if !json.Valid(hangar) {
		return errors.New("the hangar is not valid JSON")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The run is inserted unless it is there: of two starts at once the second waits for the first, then finds its row and inserts nothing.
	runID, err := s.nextRunID(ctx, tx, playthroughID, slugOfKey(campaign))
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx,
		s.q(`INSERT INTO campaign_runs (playthrough_id, campaign, run_id, hangar, warchest, players, force_name, scale, reputation, location, faction, month, handicap, tracking_jumps, bsp, star_system) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		     ON CONFLICT (playthrough_id, campaign) DO NOTHING`),
		playthroughID, campaign, runID, string(hangar), warchest, players, forceName, start.Scale, start.Reputation, start.Location, start.Faction, start.Month, boolInt(start.Handicap), boolInt(start.TrackingJumps), boolInt(!start.MechCommander), start.System)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrAlreadyStarted
	}
	for _, p := range pilots {
		id := mekbay.NewID()
		if _, err := tx.ExecContext(ctx,
			s.q(`INSERT INTO named_pilots (id, playthrough_id, campaign, name, portrait, sp_gunnery, sp_piloting, sp_edge_tokens, sp_edge_abilities, sp_total) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			id, playthroughID, campaign, p.Name, p.Portrait, p.SP.Gunnery, p.SP.Piloting, p.SP.EdgeTokens, p.SP.EdgeAbilities, p.SP.Total()+p.Unallocated); err != nil {
			return err
		}
		for i, a := range p.Abilities {
			if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO pilot_abilities (pilot_id, ability, seq) VALUES (?, ?, ?)`), id, a, i+1); err != nil {
				return err
			}
		}
	}
	for i := range start.Contracts {
		if err := s.insertContract(ctx, tx, playthroughID, campaign, &start.Contracts[i]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteRun removes a started campaign from a playthrough: its named pilots, its hangar, its saved MekBay operation IDs and the run
// itself, in one transaction. The account and its other campaigns are left alone, and so is MekBay: the caller deletes the battles
// the campaign saved there (the site's deleteCampaign does, once this has succeeded). It reports whether there was a run to delete.
func (s *Store) DeleteRun(ctx context.Context, playthroughID, campaign string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err := s.lockRun(ctx, tx, playthroughID, campaign); err != nil { // before the pilots' rows, as everywhere
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		s.q(`DELETE FROM pilot_abilities WHERE pilot_id IN (SELECT id FROM named_pilots WHERE playthrough_id = ? AND campaign = ?)`),
		playthroughID, campaign); err != nil {
		return false, err
	}
	for _, table := range []string{"named_pilots", "mekbay_operations", "mekbay_links", "scenario_completions", "campaign_keywords", "hotspots_contracts", "hotspots_tracks", "hotspots_collection", "hotspots_swaps", "campaign_checkpoints", "campaign_history"} {
		if _, err := tx.ExecContext(ctx, s.q("DELETE FROM "+table+" WHERE playthrough_id = ? AND campaign = ?"), playthroughID, campaign); err != nil {
			return false, err
		}
	}
	res, err := tx.ExecContext(ctx, s.q(`DELETE FROM campaign_runs WHERE playthrough_id = ? AND campaign = ?`), playthroughID, campaign)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, tx.Commit()
}

// DB is the database underneath, for tests and one-off tools that need raw SQL; the site itself goes through the Store's methods.
func (s *Store) DB() *sql.DB { return s.db }

// Rebind rewrites a query written with ? placeholders for the database in use (Postgres numbers them), as every Store method does.
func (s *Store) Rebind(query string) string { return s.q(query) }

// intFlag scans a 0/1 INTEGER column (both databases keep flags as integers) into a bool.
type intFlag bool

// notFlag is a bool stored as its opposite (an opt-in column: 'Mech Commander is bsp = 0).
type notFlag bool

// Scan reads the column's number: 0 is true.
func (f *notFlag) Scan(v any) error {
	var b intFlag
	if err := b.Scan(v); err != nil {
		return err
	}
	*f = notFlag(!b)
	return nil
}

// Scan reads the column's number: anything but 0 is true.
func (f *intFlag) Scan(v any) error {
	var n sql.NullInt64
	if err := n.Scan(v); err != nil {
		return err
	}
	*f = intFlag(n.Int64 != 0)
	return nil
}
