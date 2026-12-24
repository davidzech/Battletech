package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/aces"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
)

// BattleTech: Aces forces (internal/aces), stored apart from the Classic campaign runs: a force with its campaign and difficulty, its units, its named
// pilots and its campaign log of sorties. The warchest is never stored: it is the starting warchest, less what was spent before the first sortie, plus each
// sortie's earnings less its pilots' SP and the purchases made after it, as the paper campaign log adds it up (AcesForce.Warchest).

// acesSchema are the Aces tables, created with the rest of the schema (Store.init).
func (s *Store) acesSchema() []string {
	return []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS aces_forces (
	id                TEXT PRIMARY KEY,
	playthrough_id    TEXT NOT NULL REFERENCES playthroughs(id) ON DELETE CASCADE,
	name              TEXT NOT NULL,
	campaign          TEXT NOT NULL,
	pv_level          TEXT NOT NULL DEFAULT 'standard',
	sp_level          TEXT NOT NULL DEFAULT 'standard',
	starting_warchest INTEGER NOT NULL,
	opening_purchases INTEGER NOT NULL DEFAULT 0,
	created_at        %s
)`, s.timestampColumn()),
		`CREATE INDEX IF NOT EXISTS aces_forces_by_account ON aces_forces (playthrough_id)`,
		`CREATE TABLE IF NOT EXISTS aces_units (
	id        TEXT PRIMARY KEY,
	force_id  TEXT NOT NULL REFERENCES aces_forces(id) ON DELETE CASCADE,
	unit      TEXT NOT NULL,
	seq       INTEGER NOT NULL,
	lost      INTEGER NOT NULL DEFAULT 0
)`,
		`CREATE INDEX IF NOT EXISTS aces_units_by_force ON aces_units (force_id)`,
		`CREATE TABLE IF NOT EXISTS aces_pilots (
	id                TEXT PRIMARY KEY,
	force_id          TEXT NOT NULL REFERENCES aces_forces(id) ON DELETE CASCADE,
	seq               INTEGER NOT NULL,
	callsign          TEXT NOT NULL,
	type              TEXT NOT NULL,
	portrait          TEXT NOT NULL DEFAULT '',
	sp_total          INTEGER NOT NULL DEFAULT 0 CHECK (sp_total >= 0),
	sp_skill          INTEGER NOT NULL DEFAULT 0 CHECK (sp_skill >= 0),
	sp_edge_tokens    INTEGER NOT NULL DEFAULT 0 CHECK (sp_edge_tokens >= 0),
	sp_edge_abilities INTEGER NOT NULL DEFAULT 0 CHECK (sp_edge_abilities >= 0),
	mvps              INTEGER NOT NULL DEFAULT 0,
	sorties           INTEGER NOT NULL DEFAULT 0,
	wounded           INTEGER NOT NULL DEFAULT 0,
	fallen            INTEGER NOT NULL DEFAULT 0,
	abilities         TEXT NOT NULL DEFAULT ''
)`,
		`CREATE INDEX IF NOT EXISTS aces_pilots_by_force ON aces_pilots (force_id)`,
		// The sortie in progress: launched in MekBay (its operation), not logged yet. One per force at most.
		`CREATE TABLE IF NOT EXISTS aces_operations (
	force_id     TEXT PRIMARY KEY REFERENCES aces_forces(id) ON DELETE CASCADE,
	operation_id TEXT NOT NULL,
	number       INTEGER NOT NULL,
	name         TEXT NOT NULL,
	book_pv      INTEGER NOT NULL,
	pv_limit     INTEGER NOT NULL,
	plan         TEXT NOT NULL,
	started_at   BIGINT NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS aces_sorties (
	force_id   TEXT NOT NULL REFERENCES aces_forces(id) ON DELETE CASCADE,
	seq        INTEGER NOT NULL,
	played_on  TEXT NOT NULL,
	number     INTEGER NOT NULL,
	name       TEXT NOT NULL,
	win        INTEGER NOT NULL,
	log        TEXT NOT NULL,
	earnings   INTEGER NOT NULL,
	pilots_sp  INTEGER NOT NULL,
	purchases  INTEGER NOT NULL DEFAULT 0,
	keywords   TEXT NOT NULL DEFAULT '',
	effects    TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (force_id, seq)
)`,
		acesCritReportsTable,
	}
}

// AcesForce is an Aces force as its pages show it.
type AcesForce struct {
	ID               string
	Name             string
	Campaign         string // an aces.Campaigns ID
	Book             string // the campaign path it follows (aces.BookFor): its campaign's, when it has one; "" for a free-form force
	PVLevel          string // the Player Force PV % difficulty modifier: an aces.Difficulties ID
	SPLevel          string // the SP Earned % difficulty modifier: an aces.Difficulties ID, chosen apart from PVLevel
	BookList         bool   // buys only units on its book's purchase list (aces.Book.Purchases), by the players' choice
	StartingWarchest int
	OpeningPurchases int // SP spent before the first sortie
	Recruits         int // named pilots recruited and not charged on a sortie log yet: the next completed sortie's New pilots line
	Sorties          []AcesSortie
	Operation        *AcesOperation // the sortie in progress, launched in MekBay and not logged yet (nil when none)
}

// Warchest is the force's SP: the campaign log's last balance.
func (f AcesForce) Warchest() int {
	w := f.StartingWarchest - f.OpeningPurchases
	for _, s := range f.Sorties {
		w += s.Earnings - s.PilotsSP - s.Purchases
	}
	return w
}

// AcesUnit is one of a force's units: Unit is its MekBay unit ID (a catalog name). A lost unit (truly destroyed) stays, on the Memorial.
type AcesUnit struct {
	ID   string `json:"id"`
	Unit string `json:"unit"`
	Lost bool   `json:"lost"`
}

// AcesSortie is one line of the campaign log, with the sortie log it came from.
type AcesSortie struct {
	Seq       int               `json:"seq"`
	PlayedOn  string            `json:"playedOn"` // YYYY-MM-DD
	Number    int               `json:"number"`   // the book's sortie number
	Name      string            `json:"name"`
	Win       bool              `json:"win"`
	Log       aces.SortieLog    `json:"log"`
	Earnings  int               `json:"earnings"`
	PilotsSP  int               `json:"pilotsSP"`  // SP the named pilots earned from the sortie's earnings (the MVP's bonus, from nowhere, not counted)
	Purchases int               `json:"purchases"` // SP spent on units after this sortie (until the next)
	Keywords  string            `json:"keywords"`
	Effects   AcesSortieEffects `json:"-"`
}

// AcesPilotAward is what one named pilot took from a sortie.
type AcesPilotAward struct {
	PilotID string `json:"pilot"`
	SP      int    `json:"sp"`      // SP earned (the MVP's bonus included)
	Played  bool   `json:"played"`  // took part (counts as a sortie played)
	MVP     bool   `json:"mvp"`     // the sortie's MVP
	Wounded bool   `json:"wounded"` // came out wounded
	Killed  bool   `json:"killed"`
}

// AcesSortieEffects is everything logging a sortie changed besides the log itself, kept so the latest sortie can be undone exactly.
type AcesSortieEffects struct {
	Awards     []AcesPilotAward `json:"awards"`
	WasWounded map[string]bool  `json:"wasWounded"` // each awarded pilot's Wounded box before the sortie
	Lost       []string         `json:"lost"`       // units truly destroyed (now on the Memorial)
	// Grants are the keywords (a coded campaign's keyword IDs) completing the sortie along its book's path granted: its fixed ones, its objectives met and
	// its outcome. Empty for a sortie logged by hand.
	Grants []string `json:"grants,omitempty"`
	// Added are the units the sortie added to the roster (salvage claimed: Snowblind's Kingfisher D), by roster ID: undoing it removes them.
	Added []string `json:"added,omitempty"`
	// Recruits are the pilots whose recruitment the sortie charged: undoing it leaves them owed again.
	Recruits []string `json:"recruits,omitempty"`
}

// NewAcesSortie is a sortie to log: the campaign log's line and what it did to the pilots and units.
type NewAcesSortie struct {
	PlayedOn string
	Number   int
	Name     string
	Win      bool
	Keywords string
	Log      aces.SortieLog
	Awards   []AcesPilotAward
	Lost     []string // unit IDs
	Grants   []string // keyword IDs, for a sortie completed along a book's path (see AcesSortieEffects)
	Added    []string // units (MekBay names) it adds to the roster: salvage claimed
}

// ErrAcesForceNotFound is returned for a force that doesn't exist or isn't the account's.
var ErrAcesForceNotFound = errors.New("no such Aces force")

// lockAcesForce takes the force's row lock for the transaction (as lockRun does for a campaign run) and says whether the account owns the force.
func (s *Store) lockAcesForce(ctx context.Context, tx *sql.Tx, playthroughID, forceID string) error {
	res, err := tx.ExecContext(ctx, s.q(`UPDATE aces_forces SET name = name WHERE id = ? AND playthrough_id = ?`), forceID, playthroughID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return ErrAcesForceNotFound
	}
	return nil
}

// NewAcesForce is a force to create: its settings, starting units (catalog names) and starting pilots.
type NewAcesForce struct {
	Name, Campaign, PVLevel, SPLevel string
	StartingWarchest                 int
	Units                            []string
	Pilots                           []NewAcesPilot
}

// NewAcesPilot is a named pilot to add.
type NewAcesPilot struct {
	Callsign, Type, Portrait string
	TotalSP                  int          // SP the pilot starts with (a starting pilot's 150); what SP doesn't allocate is unallocated
	SP                       pilot.AcesSP // allocated at the start
	Abilities                []string     // Edge abilities chosen at the start (IDs)
	MVPs, Sorties            int          // an imported pilot's record: times MVP, sorties played
	Record                   string       // a digitally imported pilot's service in earlier forces (pilot.AcesPilot.Record)
	Unpaid                   bool         // an imported pilot recruited and never charged for: still owed
}

// CreateAcesForce makes a force with its starting units and pilots, and returns its ID.
func (s *Store) CreateAcesForce(ctx context.Context, playthroughID string, f NewAcesForce) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id := mekbay.NewID()
	book := ""
	if _, ok := aces.BookFor(f.Campaign); ok {
		book = f.Campaign
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO aces_forces (id, playthrough_id, name, campaign, book, pv_level, sp_level, starting_warchest) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`),
		id, playthroughID, f.Name, f.Campaign, book, f.PVLevel, f.SPLevel, f.StartingWarchest); err != nil {
		return "", err
	}
	for i, u := range f.Units {
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO aces_units (id, force_id, unit, seq) VALUES (?, ?, ?, ?)`), mekbay.NewID(), id, u, i+1); err != nil {
			return "", err
		}
	}
	for i, p := range f.Pilots {
		if _, err := s.insertAcesPilot(ctx, tx, id, i+1, p); err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}

func (s *Store) insertAcesPilot(ctx context.Context, tx *sql.Tx, forceID string, seq int, p NewAcesPilot) (string, error) {
	id := mekbay.NewID()
	_, err := tx.ExecContext(ctx, s.q(`INSERT INTO aces_pilots (id, force_id, seq, callsign, type, portrait, sp_total, sp_skill, sp_edge_tokens, sp_edge_abilities, abilities, mvps, sorties, record, unpaid)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		id, forceID, seq, p.Callsign, p.Type, p.Portrait, max(p.TotalSP, p.SP.Total()), p.SP.Skill, p.SP.EdgeTokens, p.SP.EdgeAbilities, strings.Join(p.Abilities, ","), p.MVPs, p.Sorties, p.Record, boolInt(p.Unpaid))
	return id, err
}

// AcesForceSummary is a force as the forces list shows it.
type AcesForceSummary struct {
	ID, Name, Campaign, PVLevel, SPLevel string
	Sorties, Warchest, Units, Pilots     int
	Force                                AcesForce // the force itself: its logged sorties and the sortie in progress, for where it stands
}

// AcesForces lists an account's forces, oldest first.
func (s *Store) AcesForces(ctx context.Context, playthroughID string) ([]AcesForceSummary, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT id FROM aces_forces WHERE playthrough_id = ? ORDER BY created_at, id`), playthroughID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []AcesForceSummary
	for _, id := range ids {
		f, units, pilots, err := s.AcesForce(ctx, playthroughID, id)
		if err != nil {
			return nil, err
		}
		sum := AcesForceSummary{ID: f.ID, Name: f.Name, Campaign: f.Campaign, PVLevel: f.PVLevel, SPLevel: f.SPLevel, Sorties: len(f.Sorties), Warchest: f.Warchest(), Force: f}
		for _, u := range units {
			if !u.Lost {
				sum.Units++
			}
		}
		for _, p := range pilots {
			if !p.Fallen {
				sum.Pilots++
			}
		}
		out = append(out, sum)
	}
	return out, nil
}

// AcesForce loads one of the account's forces with its units and pilots (in the order they joined). ErrAcesForceNotFound if it isn't theirs.
func (s *Store) AcesForce(ctx context.Context, playthroughID, forceID string) (AcesForce, []AcesUnit, []pilot.AcesPilot, error) {
	return s.loadAcesForce(ctx, s.db, playthroughID, forceID)
}

// querier is what both *sql.DB and *sql.Tx offer.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (s *Store) loadAcesForce(ctx context.Context, q querier, playthroughID, forceID string) (f AcesForce, units []AcesUnit, pilots []pilot.AcesPilot, err error) {
	var bookList int
	err = q.QueryRowContext(ctx, s.q(`SELECT id, name, campaign, book, pv_level, sp_level, starting_warchest, opening_purchases, book_list,
		(SELECT COUNT(*) FROM aces_pilots WHERE force_id = aces_forces.id AND unpaid <> 0) FROM aces_forces WHERE id = ? AND playthrough_id = ?`),
		forceID, playthroughID).Scan(&f.ID, &f.Name, &f.Campaign, &f.Book, &f.PVLevel, &f.SPLevel, &f.StartingWarchest, &f.OpeningPurchases, &bookList, &f.Recruits)
	f.BookList = bookList != 0
	if errors.Is(err, sql.ErrNoRows) {
		return f, nil, nil, ErrAcesForceNotFound
	}
	if err != nil {
		return f, nil, nil, err
	}
	var op AcesOperation
	var plan string
	err = q.QueryRowContext(ctx, s.q(`SELECT operation_id, number, name, book_pv, pv_limit, recon, plan, started_at FROM aces_operations WHERE force_id = ?`), forceID).
		Scan(&op.OperationID, &op.Number, &op.Name, &op.BookPV, &op.PVLimit, &op.Recon, &plan, &op.StartedAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return f, nil, nil, err
	default:
		if err := json.Unmarshal([]byte(plan), &op.Plan); err != nil {
			return f, nil, nil, fmt.Errorf("the sortie in progress: %w", err)
		}
		f.Operation = &op
	}
	rows, err := q.QueryContext(ctx, s.q(`SELECT id, unit, lost FROM aces_units WHERE force_id = ? ORDER BY seq`), forceID)
	if err != nil {
		return f, nil, nil, err
	}
	for rows.Next() {
		var u AcesUnit
		var lost int
		if err := rows.Scan(&u.ID, &u.Unit, &lost); err != nil {
			rows.Close()
			return f, nil, nil, err
		}
		u.Lost = lost != 0
		units = append(units, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return f, nil, nil, err
	}
	rows, err = q.QueryContext(ctx, s.q(`SELECT id, callsign, type, portrait, sp_total, sp_skill, sp_edge_tokens, sp_edge_abilities, mvps, sorties, wounded, fallen, abilities, record, unpaid
		FROM aces_pilots WHERE force_id = ? ORDER BY seq`), forceID)
	if err != nil {
		return f, nil, nil, err
	}
	for rows.Next() {
		var p pilot.AcesPilot
		var abilities string
		var wounded, fallen, unpaid int
		if err := rows.Scan(&p.ID, &p.Callsign, &p.Type, &p.Portrait, &p.TotalSP, &p.SP.Skill, &p.SP.EdgeTokens, &p.SP.EdgeAbilities, &p.MVPs, &p.Sorties,
			&wounded, &fallen, &abilities, &p.Record, &unpaid); err != nil {
			rows.Close()
			return f, nil, nil, err
		}
		p.Wounded, p.Fallen, p.Unpaid = wounded != 0, fallen != 0, unpaid != 0
		if abilities != "" {
			p.Abilities = strings.Split(abilities, ",")
		}
		pilots = append(pilots, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return f, nil, nil, err
	}
	rows, err = q.QueryContext(ctx, s.q(`SELECT seq, played_on, number, name, win, log, earnings, pilots_sp, purchases, keywords, effects
		FROM aces_sorties WHERE force_id = ? ORDER BY seq`), forceID)
	if err != nil {
		return f, nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var so AcesSortie
		var logJSON, effects string
		var win int
		if err := rows.Scan(&so.Seq, &so.PlayedOn, &so.Number, &so.Name, &win, &logJSON, &so.Earnings, &so.PilotsSP, &so.Purchases, &so.Keywords, &effects); err != nil {
			return f, nil, nil, err
		}
		so.Win = win != 0
		if err := json.Unmarshal([]byte(logJSON), &so.Log); err != nil {
			return f, nil, nil, fmt.Errorf("sortie %d's log: %w", so.Seq, err)
		}
		if effects != "" {
			if err := json.Unmarshal([]byte(effects), &so.Effects); err != nil {
				return f, nil, nil, fmt.Errorf("sortie %d's effects: %w", so.Seq, err)
			}
		}
		f.Sorties = append(f.Sorties, so)
	}
	return f, units, pilots, rows.Err()
}

// EditAcesForce runs edit on the force inside a transaction holding its lock, with the force as it is then, and commits whatever it did unless it fails.
// ErrAcesForceNotFound when the account has no such force.
func (s *Store) EditAcesForce(ctx context.Context, playthroughID, forceID string, edit func(e *AcesEdit) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockAcesForce(ctx, tx, playthroughID, forceID); err != nil {
		return err
	}
	f, units, pilots, err := s.loadAcesForce(ctx, tx, playthroughID, forceID)
	if err != nil {
		return err
	}
	if err := edit(&AcesEdit{s: s, ctx: ctx, tx: tx, pt: playthroughID, Force: f, Units: units, Pilots: pilots}); err != nil {
		return err
	}
	return tx.Commit()
}

// AcesEdit is a force being changed inside EditAcesForce's transaction: the force as it was when the lock was taken, and the changes that can be made.
type AcesEdit struct {
	s      *Store
	ctx    context.Context
	tx     *sql.Tx
	pt     string
	Force  AcesForce
	Units  []AcesUnit
	Pilots []pilot.AcesPilot
}

func (e *AcesEdit) exec(query string, args ...any) error {
	_, err := e.tx.ExecContext(e.ctx, e.s.q(query), args...)
	return err
}

// Log appends a line to the force's history (campaign_history under AcesCampaign) in the edit's own transaction, so the line is there exactly when the change
// is. sp is the change it made to the warchest, if any. (The force's row lock makes the next number safe to take.)
func (e *AcesEdit) Log(kind, text string, sp int) error {
	key := AcesCampaign(e.Force.ID)
	return e.exec(`INSERT INTO campaign_history (playthrough_id, campaign, seq, at, kind, text, sp)
		SELECT ?, ?, COALESCE(MAX(seq), 0) + 1, ?, ?, ?, ? FROM campaign_history WHERE playthrough_id = ? AND campaign = ?`,
		e.pt, key, time.Now().Unix(), kind, text, sp, e.pt, key)
}

// Pilot finds one of the force's pilots.
func (e *AcesEdit) Pilot(id string) (pilot.AcesPilot, bool) {
	for _, p := range e.Pilots {
		if p.ID == id {
			return p, true
		}
	}
	return pilot.AcesPilot{}, false
}

// Unit finds one of the force's units.
func (e *AcesEdit) Unit(id string) (AcesUnit, bool) {
	for _, u := range e.Units {
		if u.ID == id {
			return u, true
		}
	}
	return AcesUnit{}, false
}

// Spend charges the warchest sp (refusing with ErrInsufficientFunds when it can't pay; a sale, sp below 0, never is), on the campaign log's Purchases column:
// the latest sortie's, or before the first sortie.
func (e *AcesEdit) Spend(sp int) error {
	if sp > 0 && sp > e.Force.Warchest() { // a force in debt still sells
		return ErrInsufficientFunds
	}
	if n := len(e.Force.Sorties); n > 0 {
		last := &e.Force.Sorties[n-1]
		last.Purchases += sp
		return e.exec(`UPDATE aces_sorties SET purchases = purchases + ? WHERE force_id = ? AND seq = ?`, sp, e.Force.ID, last.Seq)
	}
	e.Force.OpeningPurchases += sp
	return e.exec(`UPDATE aces_forces SET opening_purchases = opening_purchases + ? WHERE id = ?`, sp, e.Force.ID)
}

// AddUnits adds units (catalog names) to the roster.
func (e *AcesEdit) AddUnits(names []string) error {
	seq := 0
	if err := e.tx.QueryRowContext(e.ctx, e.s.q(`SELECT COALESCE(MAX(seq), 0) FROM aces_units WHERE force_id = ?`), e.Force.ID).Scan(&seq); err != nil {
		return err
	}
	for _, n := range names {
		seq++
		id := mekbay.NewID()
		if err := e.exec(`INSERT INTO aces_units (id, force_id, unit, seq) VALUES (?, ?, ?, ?)`, id, e.Force.ID, n, seq); err != nil {
			return err
		}
		e.Units = append(e.Units, AcesUnit{ID: id, Unit: n})
	}
	return nil
}

// SetUnit changes what a unit is (an omni reconfigured as another variant).
func (e *AcesEdit) SetUnit(id, name string) error {
	return e.exec(`UPDATE aces_units SET unit = ? WHERE id = ? AND force_id = ?`, name, id, e.Force.ID)
}

// SetUnitLost moves a unit to the Memorial, or back.
func (e *AcesEdit) SetUnitLost(id string, lost bool) error {
	return e.exec(`UPDATE aces_units SET lost = ? WHERE id = ? AND force_id = ?`, boolInt(lost), id, e.Force.ID)
}

// RemoveUnit takes a unit off the roster for good (sold: the seller pays the warchest with Spend).
func (e *AcesEdit) RemoveUnit(id string) error {
	return e.exec(`DELETE FROM aces_units WHERE id = ? AND force_id = ?`, id, e.Force.ID)
}

// AddPilot adds a named pilot, with the SP it is given (TotalSP) to allocate.
//
// What hiring them costs is owed until a sortie is completed (aces.SortieLog's NewPilots line): they are marked unpaid.
func (e *AcesEdit) AddPilot(p NewAcesPilot) (string, error) {
	seq := 0
	if err := e.tx.QueryRowContext(e.ctx, e.s.q(`SELECT COALESCE(MAX(seq), 0) FROM aces_pilots WHERE force_id = ?`), e.Force.ID).Scan(&seq); err != nil {
		return "", err
	}
	id, err := e.s.insertAcesPilot(e.ctx, e.tx, e.Force.ID, seq+1, p)
	if err != nil {
		return "", err
	}
	e.Force.Recruits++
	return id, e.exec(`UPDATE aces_pilots SET unpaid = 1 WHERE id = ? AND force_id = ?`, id, e.Force.ID)
}

// payRecruits marks the pilots owed for as charged on the sortie being logged, and returns their IDs.
func (e *AcesEdit) payRecruits() ([]string, error) {
	rows, err := e.tx.QueryContext(e.ctx, e.s.q(`SELECT id FROM aces_pilots WHERE force_id = ? AND unpaid <> 0 ORDER BY seq`), e.Force.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	e.Force.Recruits = 0
	return ids, e.exec(`UPDATE aces_pilots SET unpaid = 0 WHERE force_id = ?`, e.Force.ID)
}

// SavePilot writes a pilot's card (everything but its ID and type, which never change).
func (e *AcesEdit) SavePilot(p pilot.AcesPilot) error {
	return e.exec(`UPDATE aces_pilots SET callsign = ?, portrait = ?, sp_total = ?, sp_skill = ?, sp_edge_tokens = ?, sp_edge_abilities = ?, mvps = ?, sorties = ?,
		wounded = ?, fallen = ?, abilities = ? WHERE id = ? AND force_id = ?`,
		p.Callsign, p.Portrait, p.TotalSP, p.SP.Skill, p.SP.EdgeTokens, p.SP.EdgeAbilities, p.MVPs, p.Sorties, boolInt(p.Wounded), boolInt(p.Fallen),
		strings.Join(p.Abilities, ","), p.ID, e.Force.ID)
}

// DeletePilot removes a pilot for good (a mistake).
func (e *AcesEdit) DeletePilot(id string) error {
	return e.exec(`DELETE FROM aces_pilots WHERE id = ? AND force_id = ?`, id, e.Force.ID)
}

// AcesOperation is a sortie launched in MekBay and not logged yet: its operation, the book's number and name, the PV the book lists and the limit the force's
// Player Force PV % makes of it, and who took what.
type AcesOperation struct {
	OperationID string
	Number      int
	Name        string
	BookPV      int
	PVLimit     int
	Recon       int // SP spent on reconnaissance before the sortie (the Sortie Log's Reconnaissance line), entered when it starts
	Plan        AcesPlan
	StartedAt   int64 // Unix seconds
}

// AcesPlan is how the players divided the force for a sortie: each player's units (roster IDs) with the named pilot in each (pilot IDs), and the commander.
type AcesPlan struct {
	Players   []AcesPlayerPlan `json:"players"`
	Commander string           `json:"commander,omitempty"` // a pilot ID
	// Recon are the book's Reconnaissance options taken (a coded campaign's sortie): how many times each, by its index in the sortie's options. Its SP is in
	// AcesOperation.Recon; the keywords it grants are given when the sortie is completed.
	Recon map[int]int `json:"recon,omitempty"`
}

// AcesPlayerPlan is one player's share of a sortie.
type AcesPlayerPlan struct {
	Units    []string          `json:"units"`
	Crew     map[string]string `json:"crew,omitempty"` // unit ID → pilot ID
	Instance string            `json:"instance"`       // the player's force in MekBay
}

// ErrSortieInProgress is returned when the force already has a sortie launched and not logged.
var ErrSortieInProgress = errors.New("a sortie is already in progress")

// StartOperation records a sortie launched in MekBay. ErrSortieInProgress if the force has one already.
func (e *AcesEdit) StartOperation(op AcesOperation) error {
	if e.Force.Operation != nil {
		return ErrSortieInProgress
	}
	plan, err := json.Marshal(op.Plan)
	if err != nil {
		return err
	}
	if err := e.exec(`INSERT INTO aces_operations (force_id, operation_id, number, name, book_pv, pv_limit, recon, plan, started_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Force.ID, op.OperationID, op.Number, op.Name, op.BookPV, op.PVLimit, op.Recon, string(plan), op.StartedAt); err != nil {
		return err
	}
	e.Force.Operation = &op
	return nil
}

// EndOperation forgets the sortie in progress (it was logged, or given up); nothing if there is none.
func (e *AcesEdit) EndOperation() error {
	e.Force.Operation = nil
	// Its critical hit reports go with it (a later sortie's battle starts with none).
	if err := e.exec(`DELETE FROM aces_crit_reports WHERE force_id = ?`, e.Force.ID); err != nil {
		return err
	}
	return e.exec(`DELETE FROM aces_operations WHERE force_id = ?`, e.Force.ID)
}

// SetForce renames the force and sets its two difficulty modifiers.
func (e *AcesEdit) SetForce(name, pvLevel, spLevel string) error {
	e.Force.Name, e.Force.PVLevel, e.Force.SPLevel = name, pvLevel, spLevel
	return e.exec(`UPDATE aces_forces SET name = ?, pv_level = ?, sp_level = ? WHERE id = ?`, name, pvLevel, spLevel, e.Force.ID)
}

// SetBookList chooses whether the force buys only from its book's purchase list.
func (e *AcesEdit) SetBookList(on bool) error {
	e.Force.BookList = on
	v := 0
	if on {
		v = 1
	}
	return e.exec(`UPDATE aces_forces SET book_list = ? WHERE id = ?`, v, e.Force.ID)
}

// migrateAces upgrades Aces tables made by earlier versions of this code: a force had one commanding officer (the co column; a commander is now chosen for
// each sortie), dropped; and one difficulty column set both modifiers, which becomes both levels and is dropped.
func (s *Store) migrateAces() error {
	if err := s.dropColumn("aces_forces", "co"); err != nil {
		return err
	}
	// A pilot's service in earlier forces, carried over by a digital import (JSON, read by the site; '' for none).
	if err := s.ensureColumn("aces_pilots", "record", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// Whether a pilot's recruitment is still to be charged on a sortie log (1); those recruited before this was kept count as paid.
	if err := s.ensureColumn("aces_pilots", "unpaid", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// The SP a sortie in progress spent on reconnaissance, entered when it starts (0 for one started before).
	if err := s.ensureColumn("aces_operations", "recon", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// The copy of a unit a critical hit report took out of its battle force in MekBay (mekbay.RemovedUnit as JSON; '' for none, as every report from before).
	if err := s.ensureColumn("aces_crit_reports", "removed", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// Whether a force buys only from its book's purchase list (1), a choice the players make in its settings; forces from before buy anything.
	if err := s.ensureColumn("aces_forces", "book_list", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// The coded campaign paths (aces.Book): a force records the book it follows. Forces from before books were free-form, so the first time the column is
	// added, the Scouring Sands forces made then (logged by hand, not along its path) become Custom forces, which work as they always have.
	hasBook, err := s.columnExists("aces_forces", "book")
	if err != nil {
		return err
	}
	if !hasBook {
		// One transaction: the column and the move together, so a failure between them can't leave the column added and the forces unmoved (the move would
		// never be tried again, the column being there).
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`ALTER TABLE aces_forces ADD COLUMN book TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add aces_forces.book: %w", err)
		}
		if _, err := tx.Exec(`UPDATE aces_forces SET campaign = 'custom' WHERE campaign = 'scouring_sands'`); err != nil {
			return fmt.Errorf("move the free-form Scouring Sands forces to Custom: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	// A campaign coded since a force of it was made (Snowblind): the force follows its book from now on if nothing was played yet (no sortie logged or
	// in progress); one with sorties logged by hand stays free-form, its log read as it was written.
	for _, id := range aces.BookIDs() {
		if _, err := s.db.Exec(s.q(`UPDATE aces_forces SET book = ? WHERE campaign = ? AND book = ''
			AND id NOT IN (SELECT force_id FROM aces_sorties) AND id NOT IN (SELECT force_id FROM aces_operations)`), id, id); err != nil {
			return fmt.Errorf("put the unplayed %s forces on its book: %w", id, err)
		}
	}
	old, err := s.columnExists("aces_forces", "difficulty")
	if err != nil || !old {
		return err
	}
	for _, c := range []string{"pv_level", "sp_level"} {
		if err := s.ensureColumn("aces_forces", c, "TEXT NOT NULL DEFAULT 'standard'"); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(`UPDATE aces_forces SET pv_level = difficulty, sp_level = difficulty`); err != nil {
		return fmt.Errorf("split the Aces difficulty: %w", err)
	}
	return s.dropColumn("aces_forces", "difficulty")
}

// LogSortie adds a line to the campaign log and applies it: each awarded pilot earns their SP (paid from the warchest through the line's Named Pilots
// column), a sortie played if they took part, the MVP's mark, and their Wounded box and death as they came out; lost units go to the Memorial.
func (e *AcesEdit) LogSortie(n NewAcesSortie) (AcesSortie, error) {
	eff := AcesSortieEffects{Awards: n.Awards, WasWounded: map[string]bool{}, Lost: n.Lost, Grants: n.Grants}
	if len(n.Added) > 0 {
		before := len(e.Units)
		if err := e.AddUnits(n.Added); err != nil {
			return AcesSortie{}, err
		}
		for _, u := range e.Units[before:] {
			eff.Added = append(eff.Added, u.ID)
		}
	}
	if n.Log.NewPilots > 0 {
		paid, err := e.payRecruits()
		if err != nil {
			return AcesSortie{}, err
		}
		eff.Recruits = paid
	}
	pilotsSP := 0
	for _, a := range n.Awards {
		p, ok := e.Pilot(a.PilotID)
		if !ok || p.Fallen {
			return AcesSortie{}, fmt.Errorf("pilot %s is not one of the force's living pilots", a.PilotID)
		}
		eff.WasWounded[p.ID] = p.Wounded
		p.TotalSP += a.SP
		pilotsSP += a.SP
		if a.MVP {
			pilotsSP -= aces.MVPBonus // the MVP's bonus doesn't come out of the sortie's earnings (rulebook p.35)
		}
		if a.Played {
			p.Sorties++
		}
		if a.MVP {
			p.MVPs++
		}
		p.Wounded, p.Fallen = a.Wounded, a.Killed
		if err := e.SavePilot(p); err != nil {
			return AcesSortie{}, err
		}
	}
	for _, id := range n.Lost {
		if u, ok := e.Unit(id); !ok || u.Lost {
			return AcesSortie{}, fmt.Errorf("unit %s is not one of the force's units", id)
		}
		if err := e.SetUnitLost(id, true); err != nil {
			return AcesSortie{}, err
		}
	}
	seq := 1
	if k := len(e.Force.Sorties); k > 0 {
		seq = e.Force.Sorties[k-1].Seq + 1
	}
	so := AcesSortie{Seq: seq, PlayedOn: n.PlayedOn, Number: n.Number, Name: n.Name, Win: n.Win, Log: n.Log, Earnings: n.Log.Earnings(), PilotsSP: pilotsSP,
		Keywords: n.Keywords, Effects: eff}
	logJSON, err := json.Marshal(so.Log)
	if err != nil {
		return so, err
	}
	effJSON, err := json.Marshal(eff)
	if err != nil {
		return so, err
	}
	if err := e.exec(`INSERT INTO aces_sorties (force_id, seq, played_on, number, name, win, log, earnings, pilots_sp, keywords, effects) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Force.ID, so.Seq, so.PlayedOn, so.Number, so.Name, boolInt(so.Win), string(logJSON), so.Earnings, so.PilotsSP, so.Keywords, string(effJSON)); err != nil {
		return so, err
	}
	e.Force.Sorties = append(e.Force.Sorties, so)
	if e.Force.Operation != nil { // the sortie launched in MekBay is now logged
		if err := e.EndOperation(); err != nil {
			return so, err
		}
	}
	return so, nil
}

// ErrNoSortie is returned when there is no sortie to undo.
var ErrNoSortie = errors.New("the campaign log is empty")

// ErrPurchasesAfterSortie is returned when the latest sortie can't be undone because units were bought or sold after it (a sale is a negative purchase):
// undo would lose what they were paid or paid for.
var ErrPurchasesAfterSortie = errors.New("units were bought or sold after the latest sortie")

// UndoLatestSortie takes the campaign log's last line away and reverses what it did to the pilots and units.
func (e *AcesEdit) UndoLatestSortie() (AcesSortie, error) {
	k := len(e.Force.Sorties)
	if k == 0 {
		return AcesSortie{}, ErrNoSortie
	}
	so := e.Force.Sorties[k-1]
	if so.Purchases != 0 {
		return so, ErrPurchasesAfterSortie
	}
	for _, a := range so.Effects.Awards {
		p, ok := e.Pilot(a.PilotID)
		if !ok {
			continue // deleted since
		}
		p.TotalSP = max(0, p.TotalSP-a.SP)
		if p.SP.Total() > p.TotalSP { // SP allocated since: take it back from the last columns first
			over := p.SP.Total() - p.TotalSP
			for _, c := range []*int{&p.SP.EdgeAbilities, &p.SP.EdgeTokens, &p.SP.Skill} {
				d := min(over, *c)
				*c -= d
				over -= d
			}
		}
		if a.Played {
			p.Sorties = max(0, p.Sorties-1)
		}
		if a.MVP {
			p.MVPs = max(0, p.MVPs-1)
		}
		p.Wounded, p.Fallen = so.Effects.WasWounded[p.ID], false
		if len(p.Abilities) > p.EdgeAbilities() {
			p.Abilities = p.Abilities[:p.EdgeAbilities()]
		}
		if err := e.SavePilot(p); err != nil {
			return so, err
		}
	}
	for _, id := range so.Effects.Recruits {
		if err := e.exec(`UPDATE aces_pilots SET unpaid = 1 WHERE id = ? AND force_id = ?`, id, e.Force.ID); err != nil {
			return so, err
		}
	}
	for _, id := range so.Effects.Lost {
		if err := e.SetUnitLost(id, false); err != nil {
			return so, err
		}
	}
	for _, id := range so.Effects.Added {
		if _, ok := e.Unit(id); ok {
			if err := e.RemoveUnit(id); err != nil {
				return so, err
			}
		}
	}
	if err := e.exec(`DELETE FROM aces_sorties WHERE force_id = ? AND seq = ?`, e.Force.ID, so.Seq); err != nil {
		return so, err
	}
	e.Force.Sorties = e.Force.Sorties[:k-1]
	return so, nil
}

// SetSortieDetails corrects a campaign log line's date, number, name, win and keywords.
func (e *AcesEdit) SetSortieDetails(seq int, playedOn string, number int, name string, win bool, keywords string) error {
	for _, so := range e.Force.Sorties {
		if so.Seq == seq {
			return e.exec(`UPDATE aces_sorties SET played_on = ?, number = ?, name = ?, win = ?, keywords = ? WHERE force_id = ? AND seq = ?`,
				playedOn, number, name, boolInt(win), keywords, e.Force.ID, seq)
		}
	}
	return ErrNoSortie
}

// DeleteAcesForce deletes one of the account's forces with everything in it. ErrAcesForceNotFound if it isn't theirs.
func (s *Store) DeleteAcesForce(ctx context.Context, playthroughID, forceID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockAcesForce(ctx, tx, playthroughID, forceID); err != nil {
		return err
	}
	for _, q := range []string{`DELETE FROM aces_operations WHERE force_id = ?`, `DELETE FROM aces_sorties WHERE force_id = ?`, `DELETE FROM aces_pilots WHERE force_id = ?`, `DELETE FROM aces_units WHERE force_id = ?`,
		`DELETE FROM aces_forces WHERE id = ?`} {
		if _, err := tx.ExecContext(ctx, s.q(q), forceID); err != nil {
			return err
		}
	}
	// Its history and checkpoints go with it.
	for _, q := range []string{`DELETE FROM campaign_history WHERE playthrough_id = ? AND campaign = ?`, `DELETE FROM campaign_checkpoints WHERE playthrough_id = ? AND campaign = ?`} {
		if _, err := tx.ExecContext(ctx, s.q(q), playthroughID, AcesCampaign(forceID)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
