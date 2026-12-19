package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"jobcard/internal/core"
	_ "modernc.org/sqlite"
)

func TestLegacySQLiteImportHTTPUsesForwardMigrationRegistry(t *testing.T) {
	root := t.TempDir()
	legacyDir := filepath.Join(root, "legacy source")
	legacy, err := core.NewService(legacyDir, filepath.Join(legacyDir, "clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.DB.Exec("INSERT INTO clients(id,name,created_at) VALUES('legacy-http-client','Legacy HTTP Client','2024-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	sourcePath := filepath.Join(legacyDir, "jobcard.sqlite")
	sourceDB, err := os.OpenFile(sourcePath, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_ = sourceDB.Close()
	sqlDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(sourcePath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec("DROP TABLE schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	sourceBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}

	active, err := core.NewService(filepath.Join(root, "active"), filepath.Join(root, "active-clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()
	handler := (&Server{Svc: active, Loopback: true}).Handler()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	destination := filepath.Join(root, "imported legacy")
	if err := writer.WriteField("destination", destination); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", "legacy-jobcard.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(sourceBytes); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/data/import", &body)
	request.Host = "127.0.0.1"
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("legacy import status=%d body=%s", response.Code, response.Body.String())
	}
	var result struct {
		SourceVersion int    `json:"sourceVersion"`
		TargetVersion int    `json:"targetVersion"`
		DatabasePath  string `json:"databasePath"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SourceVersion != 0 || result.TargetVersion != 41 {
		t.Fatalf("migration versions = %d -> %d", result.SourceVersion, result.TargetVersion)
	}
	imported, err := sql.Open("sqlite", "file:"+filepath.ToSlash(result.DatabasePath)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer imported.Close()
	var name string
	if err := imported.QueryRow("SELECT name FROM clients WHERE id='legacy-http-client'").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Legacy HTTP Client" {
		t.Fatalf("imported client=%q", name)
	}
}
