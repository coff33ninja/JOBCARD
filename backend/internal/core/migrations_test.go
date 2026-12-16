package core

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateDatabaseCreatesOrderedLedgerAndIsIdempotent(t *testing.T) {
	db := openMigrationTestDB(t)
	if err := migrateDatabase(db); err != nil {
		t.Fatalf("first migration: %v", err)
	}

	var version int
	var name string
	if err := db.QueryRow("SELECT version,name FROM schema_migrations").Scan(&version, &name); err != nil {
		t.Fatal(err)
	}
	if version != 1 || name != "baseline_schema_and_legacy_upgrades" {
		t.Fatalf("migration ledger = version %d name %q", version, name)
	}

	if _, err := db.Exec("INSERT INTO clients(id,name,created_at) VALUES('migration-client','Preserved Client','2026-12-16T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if err := migrateDatabase(db); err != nil {
		t.Fatalf("second migration should be a no-op: %v", err)
	}

	var ledgerRows, clients int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&ledgerRows); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM clients WHERE id='migration-client' AND name='Preserved Client'").Scan(&clients); err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 1 || clients != 1 {
		t.Fatalf("idempotent migration changed ledger/data: ledger=%d clients=%d", ledgerRows, clients)
	}
}

func TestMigrateDatabaseRollsBackSchemaWhenLedgerWriteFails(t *testing.T) {
	db := openMigrationTestDB(t)
	_, err := db.Exec(`
CREATE TABLE schema_migrations(
	version INTEGER PRIMARY KEY CHECK(version > 0),
	name TEXT NOT NULL,
	applied_at TEXT NOT NULL
);
CREATE TRIGGER reject_schema_migration
BEFORE INSERT ON schema_migrations
BEGIN
	SELECT RAISE(ABORT, 'injected migration ledger failure');
END;
`)
	if err != nil {
		t.Fatal(err)
	}

	err = migrateDatabase(db)
	if err == nil || !strings.Contains(err.Error(), "record schema migration") {
		t.Fatalf("migration error = %v, want injected ledger failure", err)
	}

	for _, table := range []string{"clients", "documents", "payments", "settings", "stock_items", "services"} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Errorf("table %s survived failed migration transaction", table)
		}
	}
	var ledgerRows int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&ledgerRows); err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 0 {
		t.Fatalf("failed migration wrote %d ledger rows", ledgerRows)
	}
}

func TestMigrateDatabaseRejectsNonContiguousOrFutureLedger(t *testing.T) {
	tests := []struct {
		name, rows, wantError string
	}{
		{name: "non-contiguous", rows: "(2,'unknown','2026-12-16T00:00:00Z')", wantError: "not contiguous"},
		{name: "future-version", rows: "(1,'baseline','2026-12-16T00:00:00Z'),(2,'future','2026-12-16T00:00:00Z')", wantError: "newer than this application supports"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openMigrationTestDB(t)
			query := `
CREATE TABLE schema_migrations(
	version INTEGER PRIMARY KEY CHECK(version > 0),
	name TEXT NOT NULL,
	applied_at TEXT NOT NULL
);
INSERT INTO schema_migrations(version,name,applied_at) VALUES ` + tt.rows
			if _, err := db.Exec(query); err != nil {
				t.Fatal(err)
			}

			err := migrateDatabase(db)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("migration ledger error = %v, want %q", err, tt.wantError)
			}
			var clientsTable int
			if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='clients'").Scan(&clientsTable); err != nil {
				t.Fatal(err)
			}
			if clientsTable != 0 {
				t.Fatal("application schema was created despite invalid migration ledger")
			}
		})
	}
}

func openMigrationTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "migrations.sqlite")
	dsn := "file:" + filepath.ToSlash(path) + "?_txlock=immediate&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}
