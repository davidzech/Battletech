package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/davidzech/Battletech/internal/aces"
)

// acesStore checks Aces forces on both databases (run from storeContract): creating one, spending from the warchest the campaign log adds up, logging a
// sortie and undoing it exactly, and that a force is only ever its own account's.
func acesStore(t *testing.T, s *Store, id string) {
	t.Helper()
	ctx := context.Background()
	fid, err := s.CreateAcesForce(ctx, id, NewAcesForce{Name: "Sand Foxes", Campaign: "scouring_sands", PVLevel: "standard", SPLevel: "elite", StartingWarchest: 400,
		Units: []string{"BMMadCat_Prime", "BMKoshi_A"}, Pilots: []NewAcesPilot{{Callsign: "Steve", Type: "BM"}, {Callsign: "Mario", Type: "BM", Portrait: "p01.png"}}})
	if err != nil {
		t.Fatal(err)
	}
	f, units, pilots, err := s.AcesForce(ctx, id, fid)
	if err != nil || f.Name != "Sand Foxes" || f.PVLevel != "standard" || f.SPLevel != "elite" || len(units) != 2 || len(pilots) != 2 || f.Warchest() != 400 {
		t.Fatalf("created: %+v %v %v %v", f, units, pilots, err)
	}
	// Another account can't see or change it.
	if _, _, _, err := s.AcesForce(ctx, otherAccount, fid); !errors.Is(err, ErrAcesForceNotFound) {
		t.Errorf("another account read the force: %v", err)
	}
	if err := s.EditAcesForce(ctx, otherAccount, fid, func(*AcesEdit) error { return nil }); !errors.Is(err, ErrAcesForceNotFound) {
		t.Errorf("another account edited the force: %v", err)
	}
	if list, err := s.AcesForces(ctx, id); err != nil || len(list) != 1 || list[0].Units != 2 || list[0].Pilots != 2 || list[0].Warchest != 400 {
		t.Fatalf("list: %+v %v", list, err)
	}

	// Before the first sortie, a purchase comes off the opening balance; one it can't pay is refused and changes nothing.
	if err := s.EditAcesForce(ctx, id, fid, func(e *AcesEdit) error {
		if err := e.Spend(aces.PurchaseCost(5)); err != nil {
			return err
		}
		return e.AddUnits([]string{"SVSaviorRepairVehicle"})
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EditAcesForce(ctx, id, fid, func(e *AcesEdit) error {
		if err := e.Spend(10_000); err != nil {
			return err
		}
		return e.AddUnits([]string{"BMAtlas_AS7D"})
	}); !errors.Is(err, ErrInsufficientFunds) {
		t.Errorf("overspent: %v", err)
	}
	f, units, _, _ = s.AcesForce(ctx, id, fid)
	if f.Warchest() != 200 || f.OpeningPurchases != 200 || len(units) != 3 {
		t.Fatalf("after buying: warchest %d, units %d", f.Warchest(), len(units))
	}

	// Sortie 1: Steve plays and is MVP (100 + 20), Mario sits out wounded (50); the Fire Moth is lost. Earnings 1090, pilots 150 (the MVP's 20 is free).
	steve, mario := pilots[0], pilots[1]
	log := aces.SortieLog{Primary: 900, Other: 450, SPPercent: 100, Rearm: 3, Armor: 20}
	lost := units[1].ID
	if err := s.EditAcesForce(ctx, id, fid, func(e *AcesEdit) error {
		_, err := e.LogSortie(NewAcesSortie{PlayedOn: "2025-12-22", Number: 1, Name: "Meeting the Locals", Win: true, Keywords: "Early Warning", Log: log,
			Awards: []AcesPilotAward{{PilotID: steve.ID, SP: 120, Played: true, MVP: true}, {PilotID: mario.ID, SP: 50, Wounded: true}}, Lost: []string{lost}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f, units, pilots, _ = s.AcesForce(ctx, id, fid)
	// Steve's 120 includes the MVP's 20, which doesn't come out of the earnings: the pilots take 150 of them.
	if len(f.Sorties) != 1 || f.Sorties[0].Earnings != 1090 || f.Sorties[0].PilotsSP != 150 || f.Warchest() != 200+1090-150 {
		t.Fatalf("sortie: %+v, warchest %d", f.Sorties, f.Warchest())
	}
	if pilots[0].TotalSP != 120 || pilots[0].MVPs != 1 || pilots[0].Sorties != 1 || pilots[1].TotalSP != 50 || !pilots[1].Wounded || pilots[1].Sorties != 0 {
		t.Fatalf("pilots after the sortie: %+v", pilots)
	}
	if !units[1].Lost {
		t.Fatal("the lost unit is on the Memorial")
	}

	// A purchase now lands on that sortie's Purchases column; the latest sortie can't be undone while it has purchases.
	if err := s.EditAcesForce(ctx, id, fid, func(e *AcesEdit) error { return e.Spend(400) }); err != nil {
		t.Fatal(err)
	}
	f, _, _, _ = s.AcesForce(ctx, id, fid)
	if f.Sorties[0].Purchases != 400 || f.Warchest() != 200+1090-150-400 {
		t.Fatalf("purchase after the sortie: %+v", f.Sorties[0])
	}
	if err := s.EditAcesForce(ctx, id, fid, func(e *AcesEdit) error { _, err := e.UndoLatestSortie(); return err }); !errors.Is(err, ErrPurchasesAfterSortie) {
		t.Errorf("undo with purchases after it: %v", err)
	}
	// Without them it undoes exactly, even after SP was allocated: the pilots, the Memorial and the warchest are as before.
	if _, err := s.db.ExecContext(ctx, s.q(`UPDATE aces_sorties SET purchases = 0 WHERE force_id = ?`), fid); err != nil {
		t.Fatal(err)
	}
	if err := s.EditAcesForce(ctx, id, fid, func(e *AcesEdit) error {
		p, _ := e.Pilot(steve.ID)
		p.SP.Skill = 100
		return e.SavePilot(p)
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EditAcesForce(ctx, id, fid, func(e *AcesEdit) error { _, err := e.UndoLatestSortie(); return err }); err != nil {
		t.Fatal(err)
	}
	f, units, pilots, _ = s.AcesForce(ctx, id, fid)
	if len(f.Sorties) != 0 || f.Warchest() != 200 || units[1].Lost {
		t.Fatalf("after undo: %+v, warchest %d, units %+v", f.Sorties, f.Warchest(), units)
	}
	if p := pilots[0]; p.TotalSP != 0 || p.SP.Total() != 0 || p.MVPs != 0 || p.Sorties != 0 || pilots[1].Wounded || pilots[1].TotalSP != 0 {
		t.Fatalf("pilots after undo: %+v", pilots)
	}
	if err := s.EditAcesForce(ctx, id, fid, func(e *AcesEdit) error { _, err := e.UndoLatestSortie(); return err }); !errors.Is(err, ErrNoSortie) {
		t.Errorf("undo with an empty log: %v", err)
	}

	// Deleting it takes everything with it, and only for its own account.
	if err := s.DeleteAcesForce(ctx, otherAccount, fid); !errors.Is(err, ErrAcesForceNotFound) {
		t.Errorf("another account deleted the force: %v", err)
	}
	if err := s.DeleteAcesForce(ctx, id, fid); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.AcesForces(ctx, id); len(list) != 0 {
		t.Errorf("deleted force still listed: %+v", list)
	}
}

// A database from before the two difficulty modifiers were split has one difficulty column: both modifiers take its level, and it goes.
func TestAcesDifficultyMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aces.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.EnsurePlaythrough(ctx, testAccount); err != nil {
		t.Fatal(err)
	}
	fid, err := s.CreateAcesForce(ctx, testAccount, NewAcesForce{Name: "Old", Campaign: "scouring_sands", PVLevel: "standard", SPLevel: "standard", StartingWarchest: 400,
		Pilots: []NewAcesPilot{{Callsign: "Steve", Type: "BM"}}})
	if err != nil {
		t.Fatal(err)
	}
	// The table as it was: one difficulty column, Veteran.
	for _, q := range []string{`ALTER TABLE aces_forces ADD COLUMN difficulty TEXT NOT NULL DEFAULT ''`, `UPDATE aces_forces SET difficulty = 'veteran'`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f, _, _, err := s.AcesForce(ctx, testAccount, fid)
	if err != nil || f.PVLevel != "veteran" || f.SPLevel != "veteran" {
		t.Fatalf("after the migration: %+v %v", f, err)
	}
	if has, _ := s.columnExists("aces_forces", "difficulty"); has {
		t.Error("the old difficulty column is still there")
	}
}

// Forces from before the coded campaign paths were free-form: the first time a database is opened with the book column, its Scouring Sands forces become
// Custom (once: a Scouring Sands force made after that follows the book, and stays).
func TestAcesBookMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aces.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.EnsurePlaythrough(ctx, testAccount); err != nil {
		t.Fatal(err)
	}
	newForce := func(campaign string) string {
		id, err := s.CreateAcesForce(ctx, testAccount, NewAcesForce{Name: "F", Campaign: campaign, PVLevel: "standard", SPLevel: "standard", StartingWarchest: 400,
			Pilots: []NewAcesPilot{{Callsign: "Steve", Type: "BM"}}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	old, snow := newForce("scouring_sands"), newForce("snowblind")
	if _, err := s.db.Exec(`ALTER TABLE aces_forces DROP COLUMN book`); err != nil { // a database from before books
		t.Fatal(err)
	}
	// A checkpoint taken then: its snapshot has no book column.
	if err := s.AddCheckpoint(ctx, testAccount, AcesCampaign(old), "Force created"); err != nil {
		t.Fatal(err)
	}
	reopen := func() {
		s.Close()
		if s, err = OpenSQLite(path); err != nil {
			t.Fatal(err)
		}
	}
	reopen()
	if f, _, _, _ := s.AcesForce(ctx, testAccount, old); f.Campaign != "custom" || f.Book != "" {
		t.Errorf("the old Scouring Sands force: %q %q", f.Campaign, f.Book)
	}
	if f, _, _, _ := s.AcesForce(ctx, testAccount, snow); f.Campaign != "snowblind" {
		t.Errorf("Snowblind isn't moved: %q", f.Campaign)
	}
	// Rolled back to that checkpoint, it stays Custom: not a Scouring Sands force with no book.
	cps, err := s.Checkpoints(ctx, testAccount, AcesCampaign(old))
	if err != nil || len(cps) == 0 {
		t.Fatalf("checkpoints: %v %v", cps, err)
	}
	if err := s.RestoreCheckpoint(ctx, testAccount, AcesCampaign(old), cps[len(cps)-1].Seq); err != nil {
		t.Fatal(err)
	}
	if f, _, _, _ := s.AcesForce(ctx, testAccount, old); f.Campaign != "custom" || f.Book != "" {
		t.Errorf("the old force rolled back to a checkpoint from before books: %q %q", f.Campaign, f.Book)
	}
	fresh := newForce("scouring_sands")
	reopen()
	defer s.Close()
	if f, _, _, _ := s.AcesForce(ctx, testAccount, fresh); f.Campaign != "scouring_sands" || f.Book != "scouring_sands" {
		t.Errorf("a new Scouring Sands force follows the book and stays: %q %q", f.Campaign, f.Book)
	}
}

// A sortie in progress keeps the SP spent on reconnaissance before it; one started before that was kept reads 0.
func TestAcesOperationRecon(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recon.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.EnsurePlaythrough(ctx, testAccount); err != nil {
		t.Fatal(err)
	}
	id, err := s.CreateAcesForce(ctx, testAccount, NewAcesForce{Name: "F", Campaign: "custom", PVLevel: "standard", SPLevel: "standard", StartingWarchest: 400,
		Pilots: []NewAcesPilot{{Callsign: "Steve", Type: "BM"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EditAcesForce(ctx, testAccount, id, func(e *AcesEdit) error {
		return e.StartOperation(AcesOperation{OperationID: "op", Number: 1, Name: "A", BookPV: 100, PVLimit: 100, Recon: 150})
	}); err != nil {
		t.Fatal(err)
	}
	if f, _, _, _ := s.AcesForce(ctx, testAccount, id); f.Operation == nil || f.Operation.Recon != 150 {
		t.Fatalf("the sortie in progress: %+v", f.Operation)
	}
	if _, err := s.db.Exec(`ALTER TABLE aces_operations DROP COLUMN recon`); err != nil { // a database from before
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if f, _, _, _ := s.AcesForce(ctx, testAccount, id); f.Operation == nil || f.Operation.Recon != 0 || f.Operation.OperationID != "op" {
		t.Errorf("after the migration: %+v", f.Operation)
	}
}

// A campaign coded after a force of it was made (Snowblind): reopened, the force follows the book if nothing was played yet; one with a sortie logged by
// hand stays free-form.
func TestAcesUnplayedForcesJoinTheirBook(t *testing.T) {
	path := filepath.Join(t.TempDir(), "books.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.EnsurePlaythrough(ctx, testAccount); err != nil {
		t.Fatal(err)
	}
	newForce := func() string {
		id, err := s.CreateAcesForce(ctx, testAccount, NewAcesForce{Name: "F", Campaign: "snowblind", PVLevel: "standard", SPLevel: "standard", StartingWarchest: 400,
			Pilots: []NewAcesPilot{{Callsign: "Steve", Type: "BM"}}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	unplayed, played := newForce(), newForce()
	if err := s.EditAcesForce(ctx, testAccount, played, func(e *AcesEdit) error {
		_, err := e.LogSortie(NewAcesSortie{PlayedOn: "2026-12-01", Number: 1, Name: "Crashing the Party", Win: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE aces_forces SET book = ''`); err != nil { // made while Snowblind was free-form
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if f, _, _, _ := s.AcesForce(ctx, testAccount, unplayed); f.Book != "snowblind" {
		t.Errorf("the unplayed force: book %q", f.Book)
	}
	if f, _, _, _ := s.AcesForce(ctx, testAccount, played); f.Book != "" {
		t.Errorf("the force with a sortie logged by hand: book %q", f.Book)
	}
}

// A pilot's service in earlier forces (aces_pilots.record, a column added to older databases) is stored as it is given and read back.
func TestAcesPilotRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if _, err := s.EnsurePlaythrough(ctx, testAccount); err != nil {
		t.Fatal(err)
	}
	id, err := s.CreateAcesForce(ctx, testAccount, NewAcesForce{Name: "F", Campaign: "custom", PVLevel: "standard", SPLevel: "standard", StartingWarchest: 400,
		Pilots: []NewAcesPilot{{Callsign: "Steve", Type: "BM", Record: `[{"label":"Sortie 01: Raid"}]`}, {Callsign: "Mario", Type: "CV"}}})
	if err != nil {
		t.Fatal(err)
	}
	_, _, pilots, err := s.AcesForce(ctx, testAccount, id)
	if err != nil || len(pilots) != 2 || pilots[0].Record != `[{"label":"Sortie 01: Raid"}]` || pilots[1].Record != "" {
		t.Errorf("records: %v %+v", err, pilots)
	}
}

// Buying only from the book's purchase list is the force's choice, kept with it; a database from before the column reads every force as buying anything.
func TestAcesBookList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "booklist.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.EnsurePlaythrough(ctx, testAccount); err != nil {
		t.Fatal(err)
	}
	id, err := s.CreateAcesForce(ctx, testAccount, NewAcesForce{Name: "F", Campaign: "snowblind", PVLevel: "standard", SPLevel: "standard", StartingWarchest: 400,
		Pilots: []NewAcesPilot{{Callsign: "Steve", Type: "BM"}}})
	if err != nil {
		t.Fatal(err)
	}
	if f, _, _, _ := s.AcesForce(ctx, testAccount, id); f.BookList {
		t.Fatal("a new force buys from the list")
	}
	if err := s.EditAcesForce(ctx, testAccount, id, func(e *AcesEdit) error { return e.SetBookList(true) }); err != nil {
		t.Fatal(err)
	}
	if f, _, _, _ := s.AcesForce(ctx, testAccount, id); !f.BookList {
		t.Fatal("the choice wasn't kept")
	}
	if _, err := s.db.Exec(`ALTER TABLE aces_forces DROP COLUMN book_list`); err != nil { // a database from before
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if f, _, _, err := s.AcesForce(ctx, testAccount, id); err != nil || f.BookList {
		t.Errorf("after the migration: %+v %v", f, err)
	}
}

// A database from before reports kept a copy of the unit they took out of its battle force gets the column, empty for the reports it has.
func TestAcesCritRemovedMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "critremoved.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`ALTER TABLE aces_crit_reports DROP COLUMN removed`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if ok, err := s.columnExists("aces_crit_reports", "removed"); err != nil || !ok {
		t.Errorf("the column after the migration: %v %v", ok, err)
	}
}

// A recruited pilot is owed for until a sortie log charges them; pilots of a database from before that was kept count as paid.
func TestAcesRecruitsOwed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recruits.db")
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.EnsurePlaythrough(ctx, testAccount); err != nil {
		t.Fatal(err)
	}
	id, err := s.CreateAcesForce(ctx, testAccount, NewAcesForce{Name: "F", Campaign: "custom", PVLevel: "standard", SPLevel: "standard", StartingWarchest: 400,
		Pilots: []NewAcesPilot{{Callsign: "Steve", Type: "BM"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EditAcesForce(ctx, testAccount, id, func(e *AcesEdit) error {
		_, err := e.AddPilot(NewAcesPilot{Callsign: "Newbie", Type: "BM"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if f, _, _, _ := s.AcesForce(ctx, testAccount, id); f.Recruits != 1 { // the starting pilot isn't one
		t.Fatalf("owed for: %d", f.Recruits)
	}
	if _, err := s.db.Exec(`ALTER TABLE aces_pilots DROP COLUMN unpaid`); err != nil { // a database from before
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenSQLite(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if f, _, pilots, err := s.AcesForce(ctx, testAccount, id); err != nil || f.Recruits != 0 || len(pilots) != 2 {
		t.Errorf("after the migration: %d owed for, %d pilots, %v", f.Recruits, len(pilots), err)
	}
}
