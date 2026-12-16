package backup

import (
	"context"
	"database/sql"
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

func TestCreateBackupInsideDataDirDoesNotArchiveItsOwnTemporaryFile(t *testing.T) {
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
	out := filepath.Join(data, "backup.zip")
	manifest, err := Create(context.Background(), Options{DB: db, DatabasePath: dbPath, DataDir: data, OutputPath: out})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range manifest.Entries {
		if strings.Contains(entry.Path, "backup.zip") {
			t.Fatalf("backup included its own output: %s", entry.Path)
		}
	}
	if _, err := Verify(context.Background(), out); err != nil {
		t.Fatal(err)
	}
}
