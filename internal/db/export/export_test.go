package export

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mikeflynn/honeybearhoneypot/internal/db"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
)

func TestExportDatabase(t *testing.T) {
	// Setup temporary directory for DB
	dbDir, err := os.MkdirTemp("", "honeybear_db_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dbDir)

	// Setup temporary directory for Export
	exportDir, err := os.MkdirTemp("", "honeybear_export_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(exportDir)

	// Initialize DB
	db.Initialize(dbDir, entity.EventInitialization(), entity.OptionInitialization(), entity.CTFUserInit)
	defer db.Close()

	// Insert dummy data
	evt := &entity.Event{
		User:   "testuser",
		Host:   "127.0.0.1",
		App:    "ssh",
		Source: entity.EventSourceUser,
		Type:   "login",
		Action: "success",
	}
	if err := evt.Save(); err != nil {
		t.Fatal(err)
	}

	entity.OptionSet("test_opt", "value123")

	ctfUser := &entity.CTFUser{Username: "hacker1"}
	if err := ctfUser.Create(); err != nil {
		t.Fatal(err)
	}
	if err := ctfUser.AddPoints(100); err != nil {
		t.Fatal(err)
	}

	// Test JSON Export
	err = ExportDatabase([]DataType{}, JSON, exportDir)
	if err != nil {
		t.Errorf("JSON Export failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "events.json")); os.IsNotExist(err) {
		t.Error("events.json not created")
	}
	if _, err := os.Stat(filepath.Join(exportDir, "options.json")); os.IsNotExist(err) {
		t.Error("options.json not created")
	}
	if _, err := os.Stat(filepath.Join(exportDir, "ctf.json")); os.IsNotExist(err) {
		t.Error("ctf.json not created")
	}

	// Test CSV Export
	err = ExportDatabase([]DataType{}, CSV, exportDir)
	if err != nil {
		t.Errorf("CSV Export failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "events.csv")); os.IsNotExist(err) {
		t.Error("events.csv not created")
	}
	if _, err := os.Stat(filepath.Join(exportDir, "options.csv")); os.IsNotExist(err) {
		t.Error("options.csv not created")
	}
	if _, err := os.Stat(filepath.Join(exportDir, "ctf.csv")); os.IsNotExist(err) {
		t.Error("ctf.csv not created")
	}

	// Test RAW Export
	err = ExportDatabase(nil, RAW, exportDir)
	if err != nil {
		t.Errorf("RAW Export failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "database.db")); os.IsNotExist(err) {
		t.Error("database.db not created (exported)")
	}
}

// The raw export must be a consistent snapshot that includes the latest
// writes (which in WAL mode may still be in database.db-wal), and must refuse
// to overwrite the live database.
func TestRawExportIncludesRecentWritesAndProtectsLiveDB(t *testing.T) {
	dbDir := t.TempDir()
	exportDir := t.TempDir()
	db.Initialize(dbDir, entity.EventInitialization(), entity.EventIndexes)
	defer db.Close()

	for i := range 25 {
		evt := &entity.Event{User: fmt.Sprintf("u%d", i), Host: "h", App: "ssh", Source: entity.EventSourceUser, Type: "login", Action: "a"}
		if err := evt.Save(); err != nil {
			t.Fatal(err)
		}
	}

	// A previous export at the destination is replaced, as before.
	if err := os.WriteFile(filepath.Join(exportDir, "database.db"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ExportDatabase(nil, RAW, exportDir); err != nil {
		t.Fatalf("RAW export: %v", err)
	}

	snap, err := sql.Open("sqlite3", filepath.Join(exportDir, "database.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	var n int
	if err := snap.QueryRow("SELECT COUNT(*) FROM events").Scan(&n); err != nil {
		t.Fatalf("query snapshot: %v", err)
	}
	if n != 25 {
		t.Fatalf("snapshot has %d events, want 25", n)
	}
	var idx string
	if err := snap.QueryRow("SELECT name FROM sqlite_master WHERE type='index' AND name='idx_events_type_ts'").Scan(&idx); err != nil {
		t.Fatalf("events index missing from snapshot: %v", err)
	}

	// Exporting into the app's own directory must not touch the live DB.
	if err := ExportDatabase(nil, RAW, dbDir); err == nil {
		t.Fatal("RAW export into the live DB directory should fail")
	}
	var live int
	rows, err := db.MakeQuery("SELECT COUNT(*) FROM events")
	if err != nil {
		t.Fatalf("live DB unusable after refused export: %v", err)
	}
	defer rows.Close()
	rows.Next()
	if err := rows.Scan(&live); err != nil || live != 25 {
		t.Fatalf("live DB changed: count=%d err=%v", live, err)
	}
}
