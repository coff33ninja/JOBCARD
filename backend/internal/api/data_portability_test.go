package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jobcard/internal/backup"
	"jobcard/internal/core"
	"jobcard/internal/export"
)

const dataPortabilityToken = "data-portability-test-token"

func newDataPortabilityProfile(t *testing.T, root string) (*core.Service, string, string) {
	t.Helper()
	dataDir := filepath.Join(root, "data")
	clientsDir := filepath.Join(root, "clients")
	templatesDir := filepath.Join(root, "templates")
	for _, dir := range []string{dataDir, clientsDir, templatesDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	svc, err := core.NewService(dataDir, clientsDir, func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc, clientsDir, templatesDir
}

func addDataPortabilityClient(t *testing.T, svc *core.Service, id, name string) {
	t.Helper()
	if _, err := svc.DB.Exec("INSERT INTO clients(id,name,created_at) VALUES(?,?,?)", id, name, "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
}

func newDataPortabilityHandler(svc *core.Service, templatesDir string) http.Handler {
	return (&Server{
		Svc:       svc,
		Templates: export.Templates{Dir: templatesDir},
		Loopback:  true,
		Token:     dataPortabilityToken,
	}).Handler()
}

func requestProfileExport(handler http.Handler, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/v1/backup/export", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func requestProfileImport(t *testing.T, handler http.Handler, token, filename string, content []byte, destination string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("destination", destination); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/v1/data/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func responseJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response JSON: %v; body=%s", err, rec.Body.String())
	}
	return payload
}

func clientCount(t *testing.T, svc *core.Service) int {
	t.Helper()
	var count int
	if err := svc.DB.QueryRow("SELECT COUNT(*) FROM clients").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func hasAuditAction(t *testing.T, svc *core.Service, action string) bool {
	t.Helper()
	entries, err := svc.ListAudit(50)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Action == action {
			return true
		}
	}
	return false
}

func TestBackupExportAndFullProfileImportAPI(t *testing.T) {
	root := t.TempDir()
	svc, clientsDir, templatesDir := newDataPortabilityProfile(t, filepath.Join(root, "active"))
	addDataPortabilityClient(t, svc, "profile-client", "Portable Profile Client")
	clientFile := filepath.Join(clientsDir, "profile-note.txt")
	templateFile := filepath.Join(templatesDir, "custom-template.txt")
	if err := os.WriteFile(clientFile, []byte("client attachment payload"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(templateFile, []byte("custom template payload"), 0600); err != nil {
		t.Fatal(err)
	}
	handler := newDataPortabilityHandler(svc, templatesDir)

	if unauthenticated := requestProfileExport(handler, ""); unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated export status = %d, want 401", unauthenticated.Code)
	}

	exported := requestProfileExport(handler, dataPortabilityToken)
	if exported.Code != http.StatusOK {
		t.Fatalf("export status = %d, body=%s", exported.Code, exported.Body.String())
	}
	if !strings.HasPrefix(exported.Header().Get("Content-Type"), "application/zip") {
		t.Fatalf("export Content-Type = %q", exported.Header().Get("Content-Type"))
	}
	if !strings.Contains(exported.Header().Get("Content-Disposition"), "jobcard-full-backup-") {
		t.Fatalf("export Content-Disposition = %q", exported.Header().Get("Content-Disposition"))
	}
	if !strings.Contains(exported.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("export Cache-Control = %q", exported.Header().Get("Cache-Control"))
	}
	if exported.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("export X-Content-Type-Options = %q", exported.Header().Get("X-Content-Type-Options"))
	}

	archivePath := filepath.Join(root, "profile-export.zip")
	if err := os.WriteFile(archivePath, exported.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	verified, err := backup.Restore(context.Background(), archivePath, filepath.Join(root, "verified-restore"))
	if err != nil {
		t.Fatalf("verify exported profile by restoring it: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(verified.ClientsDir, "profile-note.txt")); err != nil || string(got) != "client attachment payload" {
		t.Fatalf("restored client file = %q, err=%v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(verified.TemplatesDir, "custom-template.txt")); err != nil || string(got) != "custom template payload" {
		t.Fatalf("restored template file = %q, err=%v", got, err)
	}

	importDestination := filepath.Join(root, "api-imported-profile")
	imported := requestProfileImport(t, handler, dataPortabilityToken, "profile-export.zip", exported.Body.Bytes(), importDestination)
	if imported.Code != http.StatusOK {
		t.Fatalf("full-profile import status = %d, body=%s", imported.Code, imported.Body.String())
	}
	payload := responseJSON(t, imported)
	if payload["kind"] != "full-profile" || payload["destination"] != importDestination {
		t.Fatalf("full-profile import response = %+v", payload)
	}
	if !strings.Contains(payload["message"].(string), "active audit log") {
		t.Fatalf("full-profile import message omits audit behavior: %+v", payload)
	}
	if got, err := os.ReadFile(filepath.Join(importDestination, "clients", "profile-note.txt")); err != nil || string(got) != "client attachment payload" {
		t.Fatalf("API-imported client file = %q, err=%v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(importDestination, "templates", "custom-template.txt")); err != nil || string(got) != "custom template payload" {
		t.Fatalf("API-imported template file = %q, err=%v", got, err)
	}
	importedDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(importDestination, "data", "jobcard.sqlite"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	var importedClient string
	if err := importedDB.QueryRow("SELECT name FROM clients WHERE id='profile-client'").Scan(&importedClient); err != nil {
		t.Fatal(err)
	}
	_ = importedDB.Close()
	if importedClient != "Portable Profile Client" {
		t.Fatalf("imported client = %q", importedClient)
	}
	if clientCount(t, svc) != 1 {
		t.Fatal("full-profile import changed active business records")
	}
	if !hasAuditAction(t, svc, "GET /api/v1/backup/export") || !hasAuditAction(t, svc, "POST /api/v1/data/import") {
		t.Fatal("profile export/import activity was not recorded in the active audit log")
	}

	nestedDestination := filepath.Join(svc.DataDir, "must-not-be-created")
	overlap := requestProfileImport(t, handler, dataPortabilityToken, "profile-export.zip", exported.Body.Bytes(), nestedDestination)
	if overlap.Code != http.StatusBadRequest {
		t.Fatalf("active-profile-overlap import status = %d, body=%s", overlap.Code, overlap.Body.String())
	}
	if _, err := os.Stat(nestedDestination); !os.IsNotExist(err) {
		t.Fatalf("active-profile overlap created a destination: %v", err)
	}
}

func TestSQLiteDatabaseImportAPIReportsMissingFileLimitations(t *testing.T) {
	root := t.TempDir()
	source, sourceClients, sourceTemplates := newDataPortabilityProfile(t, filepath.Join(root, "source"))
	addDataPortabilityClient(t, source, "source-only-client", "Imported Database Client")
	if err := os.WriteFile(filepath.Join(sourceClients, "not-in-db.txt"), []byte("not included in SQLite-only import"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceTemplates, "not-in-db-template.txt"), []byte("not included in SQLite-only import"), 0600); err != nil {
		t.Fatal(err)
	}
	sourcePath := source.DBPath
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	sourceBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	sourceHash := sha256.Sum256(sourceBytes)

	active, _, activeTemplates := newDataPortabilityProfile(t, filepath.Join(root, "active"))
	addDataPortabilityClient(t, active, "active-only-client", "Active Profile Client")
	handler := newDataPortabilityHandler(active, activeTemplates)
	destination := filepath.Join(root, "database-only-import")
	response := requestProfileImport(t, handler, dataPortabilityToken, "jobcard.sqlite", sourceBytes, destination)
	if response.Code != http.StatusOK {
		t.Fatalf("SQLite import status = %d, body=%s", response.Code, response.Body.String())
	}
	payload := responseJSON(t, response)
	if payload["kind"] != "database" || payload["sourceVersion"] != float64(41) || payload["targetVersion"] != float64(41) {
		t.Fatalf("SQLite import response = %+v", payload)
	}
	limitations, ok := payload["limitations"].([]any)
	if !ok || len(limitations) < 3 {
		t.Fatalf("SQLite import limitations missing: %+v", payload)
	}
	limitationText := strings.ToLower(strings.Join([]string{
		limitations[0].(string), limitations[1].(string), limitations[2].(string),
	}, " "))
	if !strings.Contains(limitationText, "attachments") || !strings.Contains(limitationText, "templates") {
		t.Fatalf("SQLite import limitations are incomplete: %+v", limitations)
	}
	if !strings.Contains(payload["message"].(string), "active audit log") {
		t.Fatalf("SQLite import message omits audit behavior: %+v", payload)
	}

	importedDBPath := filepath.Join(destination, "data", "jobcard.sqlite")
	importedDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(importedDBPath)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	var importedName string
	if err := importedDB.QueryRow("SELECT name FROM clients WHERE id='source-only-client'").Scan(&importedName); err != nil {
		t.Fatal(err)
	}
	var activeClientCount int
	if err := importedDB.QueryRow("SELECT COUNT(*) FROM clients WHERE id='active-only-client'").Scan(&activeClientCount); err != nil {
		t.Fatal(err)
	}
	_ = importedDB.Close()
	if importedName != "Imported Database Client" || activeClientCount != 0 {
		t.Fatalf("SQLite import mixed active/source records: imported=%q activeCount=%d", importedName, activeClientCount)
	}
	if clientCount(t, active) != 1 {
		t.Fatal("SQLite import changed active business records")
	}
	for _, dir := range []string{filepath.Join(destination, "clients"), filepath.Join(destination, "templates")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("database-only import unexpectedly copied files into %s: %+v", dir, entries)
		}
	}
	afterBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(afterBytes) != sourceHash {
		t.Fatal("SQLite import modified the source database")
	}
	if !hasAuditAction(t, active, "POST /api/v1/data/import") {
		t.Fatal("SQLite import was not recorded in the active audit log")
	}
}

func TestDataImportRejectsInvalidRelativeAndExistingDestinations(t *testing.T) {
	root := t.TempDir()
	svc, _, templatesDir := newDataPortabilityProfile(t, filepath.Join(root, "active"))
	addDataPortabilityClient(t, svc, "valid-source", "Valid Source Client")
	handler := newDataPortabilityHandler(svc, templatesDir)
	dbBytes, err := os.ReadFile(svc.DBPath)
	if err != nil {
		t.Fatal(err)
	}

	unauthenticated := requestProfileImport(t, handler, "", "jobcard.sqlite", dbBytes, filepath.Join(root, "unauthorized"))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated import status = %d, body=%s", unauthenticated.Code, unauthenticated.Body.String())
	}

	invalidDestination := filepath.Join(root, "invalid-file")
	invalid := requestProfileImport(t, handler, dataPortabilityToken, "not-a-backup.txt", []byte("not a backup"), invalidDestination)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid file status = %d, body=%s", invalid.Code, invalid.Body.String())
	}
	if _, err := os.Stat(invalidDestination); !os.IsNotExist(err) {
		t.Fatalf("invalid import created destination: %v", err)
	}

	relative := requestProfileImport(t, handler, dataPortabilityToken, "jobcard.sqlite", dbBytes, "relative-import")
	if relative.Code != http.StatusBadRequest {
		t.Fatalf("relative destination status = %d, body=%s", relative.Code, relative.Body.String())
	}

	existing := filepath.Join(root, "already-exists")
	if err := os.MkdirAll(existing, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(existing, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("preserve me"), 0600); err != nil {
		t.Fatal(err)
	}
	existingResponse := requestProfileImport(t, handler, dataPortabilityToken, "jobcard.sqlite", dbBytes, existing)
	if existingResponse.Code != http.StatusBadRequest {
		t.Fatalf("existing destination status = %d, body=%s", existingResponse.Code, existingResponse.Body.String())
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "preserve me" {
		t.Fatalf("existing destination sentinel = %q, err=%v", got, err)
	}
}

func TestDataImportCleansMultipartTemporaryFiles(t *testing.T) {
	root := t.TempDir()
	tempDir := filepath.Join(root, "system-temp")
	if err := os.MkdirAll(tempDir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMP", tempDir)
	t.Setenv("TEMP", tempDir)
	t.Setenv("TMPDIR", tempDir)

	svc, _, templatesDir := newDataPortabilityProfile(t, filepath.Join(root, "active"))
	handler := newDataPortabilityHandler(svc, templatesDir)
	largeInvalidFile := bytes.Repeat([]byte("x"), 33<<20)
	response := requestProfileImport(t, handler, dataPortabilityToken, "large-invalid.bin", largeInvalidFile, filepath.Join(root, "unused-import"))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("large invalid upload status = %d, body=%s", response.Code, response.Body.String())
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("multipart import left temporary files behind: %+v", entries)
	}
}
