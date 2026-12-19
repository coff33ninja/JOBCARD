package backup

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func createInitialReleaseLegacyDatabase(t *testing.T, root string) (*sql.DB, string, string, string, string) {
	t.Helper()
	dataDir := filepath.Join(root, "legacy data")
	clientsDir := filepath.Join(root, "legacy clients")
	templatesDir := filepath.Join(root, "legacy templates")
	for _, dir := range []string{dataDir, clientsDir, templatesDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	dbPath := filepath.Join(dataDir, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(1)&_pragma=journal_mode(DELETE)")
	if err != nil {
		t.Fatal(err)
	}
	legacySchema := "CREATE TABLE clients(id TEXT PRIMARY KEY,name TEXT NOT NULL,contact TEXT NOT NULL DEFAULT '',phone TEXT NOT NULL DEFAULT '',email TEXT NOT NULL DEFAULT '',address TEXT NOT NULL DEFAULT '',notes TEXT NOT NULL DEFAULT '',created_at TEXT NOT NULL);" +
		"CREATE TABLE documents(id TEXT PRIMARY KEY,type TEXT NOT NULL,number TEXT UNIQUE,client_id TEXT NOT NULL REFERENCES clients(id),job_card_id TEXT,quotation_id TEXT,issue_date TEXT,due_date TEXT,valid_until TEXT,reference TEXT NOT NULL,scope TEXT NOT NULL DEFAULT '',work_items TEXT NOT NULL DEFAULT '[]',lines TEXT NOT NULL DEFAULT '[]',tax_cents INTEGER NOT NULL DEFAULT 0,subtotal_cents INTEGER NOT NULL DEFAULT 0,total_cents INTEGER NOT NULL DEFAULT 0,deposit_cents INTEGER,status TEXT NOT NULL,terms TEXT NOT NULL DEFAULT '',exclusions TEXT NOT NULL DEFAULT '',turnaround TEXT NOT NULL DEFAULT '',notes TEXT NOT NULL DEFAULT '',created_at TEXT NOT NULL,updated_at TEXT NOT NULL);" +
		"CREATE INDEX idx_documents_client ON documents(client_id);CREATE INDEX idx_documents_type ON documents(type);" +
		"CREATE TABLE payments(id TEXT PRIMARY KEY,document_id TEXT NOT NULL REFERENCES documents(id),date TEXT NOT NULL,amount_cents INTEGER NOT NULL,method TEXT NOT NULL,reference TEXT NOT NULL DEFAULT '');CREATE INDEX idx_payments_doc ON payments(document_id);" +
		"CREATE TABLE settings(id INTEGER PRIMARY KEY CHECK(id=1),json TEXT NOT NULL);" +
		"INSERT INTO clients(id,name,contact,phone,email,address,notes,created_at) VALUES('legacy-client-001','Legacy Test Client','Sam Example','0820000000','legacy@example.test','1 Test Road','Keep this note','2026-11-08T09:00:00Z');" +
		"INSERT INTO documents(id,type,number,client_id,issue_date,due_date,reference,work_items,lines,tax_cents,subtotal_cents,total_cents,status,terms,exclusions,turnaround,notes,created_at,updated_at) VALUES('legacy-invoice-001','invoice','INV-2026-001','legacy-client-001','2026-11-08','2026-11-15','LEGACY-REF-001','[]','[]',0,10000,10000,'partially_paid','','','','Legacy invoice note','2026-11-08T09:00:00Z','2026-11-08T09:00:00Z');" +
		"INSERT INTO payments(id,document_id,date,amount_cents,method,reference) VALUES('legacy-payment-001','legacy-invoice-001','2026-11-09',2500,'EFT','LEGACY-PAY-001');" +
		"INSERT INTO payments(id,document_id,date,amount_cents,method,reference) VALUES('legacy-payment-zero','legacy-invoice-001','2026-11-10',0,'EFT','LEGACY-ZERO-ROW');" +
		"INSERT INTO settings(id,json) VALUES(1,'{\"defaultTermsDays\":7,\"quoteValidityDays\":14}');"
	if _, err := db.Exec(legacySchema); err != nil {
		_ = db.Close()
		t.Fatalf("create initial release legacy schema: %v", err)
	}
	return db, dbPath, dataDir, clientsDir, templatesDir
}

func assertInitialReleaseDataPreserved(t *testing.T, databasePath string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(databasePath)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name, phone, number, status string
	var total, payments int
	if err := db.QueryRow("SELECT name,phone FROM clients WHERE id='legacy-client-001'").Scan(&name, &phone); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT number,status,total_cents FROM documents WHERE id='legacy-invoice-001'").Scan(&number, &status, &total); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM payments WHERE document_id='legacy-invoice-001'").Scan(&payments); err != nil {
		t.Fatal(err)
	}
	if name != "Legacy Test Client" || phone != "0820000000" || number != "INV-2026-001" || status != "partially_paid" || total != 10000 || payments != 2 {
		t.Fatalf("legacy data changed: client=%q/%q invoice=%q/%q/%d payments=%d", name, phone, number, status, total, payments)
	}
	var version int
	if err := db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 41 {
		t.Fatalf("migrated schema version=%d want 41", version)
	}
}

func TestImportDatabaseUpgradesInitialReleaseSchemaAndPreservesFinancialHistory(t *testing.T) {
	root := t.TempDir()
	sourceDB, sourcePath, _, _, _ := createInitialReleaseLegacyDatabase(t, root)
	if err := sourceDB.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := ImportDatabase(context.Background(), sourcePath, filepath.Join(root, "legacy imported profile"))
	if err != nil {
		t.Fatal(err)
	}
	if result.SourceVersion != 0 || result.TargetVersion != 41 {
		t.Fatalf("schema versions=%d -> %d", result.SourceVersion, result.TargetVersion)
	}
	assertInitialReleaseDataPreserved(t, result.DatabasePath)
	source, err := sql.Open("sqlite", "file:"+filepath.ToSlash(sourcePath)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	var ledger int
	if err := source.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'").Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if ledger != 0 {
		t.Fatal("source legacy database was modified")
	}
}

func TestRestoreUpgradesInitialReleaseFullProfileArchive(t *testing.T) {
	root := t.TempDir()
	sourceDB, sourcePath, dataDir, clientsDir, templatesDir := createInitialReleaseLegacyDatabase(t, root)
	archivePath := filepath.Join(root, "legacy-full-profile.zip")
	if _, err := Create(context.Background(), Options{DB: sourceDB, DatabasePath: sourcePath, DataDir: dataDir, ClientsDir: clientsDir, TemplatesDir: templatesDir, OutputPath: archivePath}); err != nil {
		t.Fatal(err)
	}
	if err := sourceDB.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := Restore(context.Background(), archivePath, filepath.Join(root, "restored legacy profile"))
	if err != nil {
		t.Fatal(err)
	}
	assertInitialReleaseDataPreserved(t, filepath.Join(result.DataDir, "jobcard.sqlite"))
}
