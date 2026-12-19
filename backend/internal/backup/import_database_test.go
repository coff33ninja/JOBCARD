package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jobcard/internal/core"
	_ "modernc.org/sqlite"
)

func TestImportDatabaseMigratesCopyAndPreservesSource(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source profile")
	source, err := core.NewService(sourceDir, filepath.Join(sourceDir, "clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.DB.Exec("INSERT INTO clients(id,name,created_at) VALUES('legacy-client','Legacy Import Client','2024-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	sourcePath := filepath.Join(sourceDir, "jobcard.sqlite")
	legacyDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(sourcePath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacyDB.Exec("DROP TABLE schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if err := legacyDB.Close(); err != nil {
		t.Fatal(err)
	}
	sourceBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	sourceHash := sha256.Sum256(sourceBytes)
	if err != nil {
		t.Fatal(err)
	}
	result, err := ImportDatabase(context.Background(), sourcePath, filepath.Join(root, "Imported Profile"))
	if err != nil {
		t.Fatal(err)
	}
	if result.SourceVersion != 0 || result.TargetVersion != 41 {
		t.Fatalf("versions = %d -> %d", result.SourceVersion, result.TargetVersion)
	}
	if _, err := os.Stat(result.DatabasePath); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(result.DatabasePath)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err := db.QueryRow("SELECT name FROM clients WHERE id='legacy-client'").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Legacy Import Client" {
		t.Fatalf("imported client = %q", name)
	}
	afterBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	afterHash := sha256.Sum256(afterBytes)
	if err != nil {
		t.Fatal(err)
	}
	if sourceHash != afterHash {
		t.Fatal("source database was modified")
	}
}

func TestImportDatabaseRejectsFutureAndTamperedMigrationLedger(t *testing.T) {
	for _, tc := range []struct {
		name          string
		version       int
		migrationName string
		want          string
	}{
		{name: "future", version: 999, migrationName: "future_schema", want: "newer than this application supports"},
		{name: "tampered", version: 1, migrationName: "not_the_registered_migration", want: "name mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "source.sqlite")
			db, err := sql.Open("sqlite", source)
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec("CREATE TABLE clients(id TEXT PRIMARY KEY); CREATE TABLE documents(id TEXT PRIMARY KEY); CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,name TEXT NOT NULL,applied_at TEXT NOT NULL); INSERT INTO schema_migrations(version,name,applied_at) VALUES(?,?, '2026-01-01T00:00:00Z')", tc.version, tc.migrationName)
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			_, err = ImportDatabase(context.Background(), source, filepath.Join(root, "imported"))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("import error = %v, want %q", err, tc.want)
			}
			if _, statErr := os.Stat(filepath.Join(root, "imported")); !os.IsNotExist(statErr) {
				t.Fatalf("failed import left destination behind: %v", statErr)
			}
		})
	}
}

func TestImportDatabaseRejectsUnrelatedSQLiteAndExistingDestination(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "unrelated.sqlite")
	db, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE unrelated(id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if _, err := ImportDatabase(context.Background(), source, filepath.Join(root, "new")); err == nil || !strings.Contains(err.Error(), "expected JobCard") {
		t.Fatalf("unrelated import error = %v", err)
	}
	dest := filepath.Join(root, "exists")
	if err := os.Mkdir(dest, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportDatabase(context.Background(), source, dest); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing destination error = %v", err)
	}
}

func TestImportDatabaseUpgradesPreviousSchemaVersion(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source-v40")
	source, err := core.NewService(sourceDir, filepath.Join(sourceDir, "clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.DB.Exec("INSERT INTO clients(id,name,created_at) VALUES('legacy-v40-client','Version 40 Client','2024-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}

	// Produce a genuine v40 database from the current v41 schema by removing
	// only migration 41's objects and ledger entry. Recreate the append-only
	// delete guard so the imported copy exercises the real forward migration.
	_, err = source.DB.Exec("DROP TABLE IF EXISTS append_operation_idempotency; DROP TRIGGER IF EXISTS schema_migrations_prevent_delete; DELETE FROM schema_migrations WHERE version=41; CREATE TRIGGER schema_migrations_prevent_delete BEFORE DELETE ON schema_migrations BEGIN SELECT RAISE(ABORT, 'schema migration ledger is append-only'); END;")
	if err != nil {
		t.Fatal(err)
	}
	sourcePath := source.DBPath
	if version, err := databaseVersion(context.Background(), sourcePath); err != nil || version != 40 {
		t.Fatalf("source schema version = %d, err = %v; want 40", version, err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	beforeHash := sha256.Sum256(before)

	result, err := ImportDatabase(context.Background(), sourcePath, filepath.Join(root, "imported-v41"))
	if err != nil {
		t.Fatal(err)
	}
	if result.SourceVersion != 40 || result.TargetVersion != 41 {
		t.Fatalf("versions = %d -> %d, want 40 -> 41", result.SourceVersion, result.TargetVersion)
	}
	if version, err := databaseVersion(context.Background(), result.DatabasePath); err != nil || version != 41 {
		t.Fatalf("imported schema version = %d, err = %v; want 41", version, err)
	}

	imported, err := sql.Open("sqlite", "file:"+filepath.ToSlash(result.DatabasePath)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer imported.Close()
	var clientName string
	if err := imported.QueryRow("SELECT name FROM clients WHERE id='legacy-v40-client'").Scan(&clientName); err != nil {
		t.Fatal(err)
	}
	if clientName != "Version 40 Client" {
		t.Fatalf("imported client = %q", clientName)
	}
	var migrationTable int
	if err := imported.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='append_operation_idempotency'").Scan(&migrationTable); err != nil {
		t.Fatal(err)
	}
	if migrationTable != 1 {
		t.Fatal("migration 41 did not create append_operation_idempotency")
	}

	after, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(after) != beforeHash {
		t.Fatal("source v40 database was modified during import")
	}
}

func TestImportDatabaseRejectsUncheckpointedWALSidecar(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	service, err := core.NewService(sourceDir, filepath.Join(sourceDir, "clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	sourcePath := service.DBPath
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath+"-wal", []byte("uncheckpointed test WAL"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = ImportDatabase(context.Background(), sourcePath, filepath.Join(root, "imported"))
	if err == nil || !strings.Contains(err.Error(), "sidecar") {
		t.Fatalf("expected WAL sidecar rejection, got %v", err)
	}
	if _, err := os.Stat(sourcePath); err != nil {
		t.Fatalf("source database was removed: %v", err)
	}
}
