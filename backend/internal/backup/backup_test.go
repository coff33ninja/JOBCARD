package backup

import (
	"context"
	"database/sql"
	"jobcard/internal/core"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestCreateAndVerifyBackupIncludesWALDataAndExternalRoots(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	clients := filepath.Join(root, "external-clients")
	templates := filepath.Join(data, "Templates")
	for _, dir := range []string{data, clients, templates} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{
		filepath.Join(data, "attachment.bin"):    "attachment",
		filepath.Join(clients, "client.docx"):    "client-file",
		filepath.Join(templates, "invoice.docx"): "template",
	} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	dbPath := filepath.Join(data, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY, value TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO records(value) VALUES ('committed while WAL is active')"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "backup.zip")
	manifest, err := Create(context.Background(), Options{DB: db, DatabasePath: dbPath, DataDir: data, ClientsDir: clients, TemplatesDir: templates, OutputPath: out})
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Entries) != 4 {
		t.Fatalf("entries = %d, want database + 3 files", len(manifest.Entries))
	}
	verified, err := Verify(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if verified.FormatVersion != FormatVersion {
		t.Fatalf("format version = %d", verified.FormatVersion)
	}
	for _, entry := range verified.Entries {
		if strings.Contains(entry.Path, "jobcard.sqlite-wal") || strings.Contains(entry.Path, "jobcard.sqlite-shm") {
			t.Fatalf("live SQLite sidecar was copied: %s", entry.Path)
		}
	}
}

func TestVerifyRejectsCorruptBackup(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(data, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "backup.zip")
	if _, err := Create(context.Background(), Options{DB: db, DatabasePath: dbPath, DataDir: data, OutputPath: out}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Truncate(out, info.Size()/2); err != nil {
		t.Fatal(err)
	}

	if _, err := Verify(context.Background(), out); err == nil {
		t.Fatal("expected corrupt archive to fail verification")
	}
}

func TestCreateRejectsDatabaseAsOutput(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE records (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(context.Background(), Options{DB: db, DatabasePath: dbPath, DataDir: root, OutputPath: dbPath}); err == nil {
		t.Fatal("expected database overwrite to be rejected")
	}
}

func TestCreateRejectsBackupInsideSourceDirectory(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(data, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(data, "backups", "backup.zip")
	if _, err := Create(context.Background(), Options{DB: db, DatabasePath: dbPath, DataDir: data, OutputPath: out}); err == nil || !strings.Contains(err.Error(), "outside application data") {
		t.Fatalf("Create error = %v, want recursive-backup destination refusal", err)
	}
}

func TestRestoreCreatesVerifiedIndependentTree(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	clients := filepath.Join(root, "clients-original")
	templates := filepath.Join(root, "templates-original")
	for _, dir := range []string{data, clients, templates} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, value := range map[string]string{
		filepath.Join(data, "export.csv"):                                                                                                "export-data",
		filepath.Join(data, "attachments", "contracts", "contract-1", "doc-1.pdf"):                                                       "private-contract-pdf",
		filepath.Join(data, "attachments", "clients", "client-1", "payments", "pay-1", "proof-1.pdf"):                                    "private-payment-proof-pdf",
		filepath.Join(data, "attachments", "suppliers", "supplier-1", "purchases", "purchase-1", "invoices", "invoice-1", "invoice.pdf"): "private-supplier-invoice-pdf",
		filepath.Join(data, "attachments", "suppliers", "supplier-1", "purchases", "purchase-1", "payments", "payment-1", "proof.pdf"):   "private-supplier-payment-proof",
		filepath.Join(clients, "customer.docx"):                                                                                          "client-document",
		filepath.Join(templates, "invoice.docx"):                                                                                         "template-data",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	svc, err := core.NewService(data, clients, func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	db := svc.DB
	dbPath := svc.DBPath
	if _, err := db.Exec("INSERT INTO clients(id,name,created_at) VALUES('restore-client','Restore Client','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "backup.zip")
	if _, err := Create(context.Background(), Options{DB: db, DatabasePath: dbPath, DataDir: data, ClientsDir: clients, TemplatesDir: templates, OutputPath: archive}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	destination := filepath.Join(root, "restored")
	result, err := Restore(context.Background(), archive, destination)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		filepath.Join(result.DataDir, "export.csv"):                                                                                                "export-data",
		filepath.Join(result.DataDir, "attachments", "contracts", "contract-1", "doc-1.pdf"):                                                       "private-contract-pdf",
		filepath.Join(result.DataDir, "attachments", "clients", "client-1", "payments", "pay-1", "proof-1.pdf"):                                    "private-payment-proof-pdf",
		filepath.Join(result.DataDir, "attachments", "suppliers", "supplier-1", "purchases", "purchase-1", "invoices", "invoice-1", "invoice.pdf"): "private-supplier-invoice-pdf",
		filepath.Join(result.DataDir, "attachments", "suppliers", "supplier-1", "purchases", "purchase-1", "payments", "payment-1", "proof.pdf"):   "private-supplier-payment-proof",
		filepath.Join(result.ClientsDir, "customer.docx"):                                                                                          "client-document",
		filepath.Join(result.TemplatesDir, "invoice.docx"):                                                                                         "template-data",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("restored file %s = %q, %v; want %q", path, got, err, want)
		}
	}
	restoredDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(result.DataDir, "jobcard.sqlite"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer restoredDB.Close()
	var value string
	if err := restoredDB.QueryRow("SELECT name FROM clients WHERE id='restore-client'").Scan(&value); err != nil || value != "Restore Client" {
		t.Fatalf("restored database value = %q, %v", value, err)
	}
	if _, err := os.Stat(filepath.Join(destination, "restore-config.json")); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRefusesExistingOrOriginalOverlappingDestination(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(data, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "backup.zip")
	if _, err := Create(context.Background(), Options{DB: db, DatabasePath: dbPath, DataDir: data, OutputPath: archive}); err != nil {
		t.Fatal(err)
	}
	db.Close()

	existing := filepath.Join(root, "existing")
	if err := os.Mkdir(existing, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(existing, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(context.Background(), archive, existing); err == nil {
		t.Fatal("expected existing destination to be rejected")
	}
	if got, err := os.ReadFile(marker); err != nil || string(got) != "keep" {
		t.Fatalf("existing destination changed: %q, %v", got, err)
	}
	if _, err := Restore(context.Background(), archive, filepath.Join(data, "restore-inside-source")); err == nil {
		t.Fatal("expected destination inside original data root to be rejected")
	}
}

func TestRestoreRejectsCorruptArchiveWithoutPublishingDestination(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(data, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "broken.zip")
	if _, err := Create(context.Background(), Options{DB: db, DatabasePath: dbPath, DataDir: data, OutputPath: archive}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	info, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(archive, info.Size()/2); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "must-not-exist")
	if _, err := Restore(context.Background(), archive, destination); err == nil {
		t.Fatal("expected corrupt backup to be rejected")
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("destination unexpectedly published: %v", err)
	}
}
