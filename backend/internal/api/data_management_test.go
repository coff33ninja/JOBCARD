package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"jobcard/internal/backup"
	"jobcard/internal/core"
	"jobcard/internal/export"
)

func TestFullProfileExportAndArchiveImportHTTP(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "active data")
	clientsDir := filepath.Join(root, "active clients")
	templatesDir := filepath.Join(root, "active templates")
	for _, dir := range []string{dataDir, clientsDir, templatesDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dataDir, "attachment.pdf"), []byte("private attachment"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clientsDir, "client.docx"), []byte("client file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(templatesDir, "invoice.docx"), []byte("template"), 0600); err != nil {
		t.Fatal(err)
	}
	svc, err := core.NewService(dataDir, clientsDir, func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if _, err := svc.DB.Exec("INSERT INTO clients(id,name,created_at) VALUES('export-client','Export Client','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	handler := (&Server{Svc: svc, Templates: export.Templates{Dir: templatesDir}, Loopback: true}).Handler()

	exportResponse := httptest.NewRecorder()
	exportRequest := httptest.NewRequest(http.MethodGet, "/api/v1/backup/export", nil)
	exportRequest.Host = "127.0.0.1"
	handler.ServeHTTP(exportResponse, exportRequest)
	if exportResponse.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", exportResponse.Code, exportResponse.Body.String())
	}
	if got := exportResponse.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("export content type=%q", got)
	}
	archivePath := filepath.Join(root, "export.zip")
	if err := os.WriteFile(archivePath, exportResponse.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Verify(context.Background(), archivePath); err != nil {
		t.Fatalf("downloaded archive did not verify: %v", err)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("destination", filepath.Join(root, "restored profile")); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", "jobcard-full-backup.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(exportResponse.Body.Bytes()); err != nil {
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
		t.Fatalf("archive import status=%d body=%s", response.Code, response.Body.String())
	}
	var imported struct {
		Kind         string `json:"kind"`
		DataDir      string `json:"dataDir"`
		ClientsDir   string `json:"clientsDir"`
		TemplatesDir string `json:"templatesDir"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &imported); err != nil {
		t.Fatal(err)
	}
	if imported.Kind != "full-profile" {
		t.Fatalf("import kind=%q", imported.Kind)
	}
	for path, want := range map[string]string{
		filepath.Join(imported.DataDir, "attachment.pdf"):    "private attachment",
		filepath.Join(imported.ClientsDir, "client.docx"):    "client file",
		filepath.Join(imported.TemplatesDir, "invoice.docx"): "template",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("imported file %s = %q, %v", path, got, err)
		}
	}
}

func TestDatabaseImportHTTPRejectsCorruptAndPreservesActiveProfile(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "active")
	svc, err := core.NewService(dataDir, filepath.Join(root, "clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	handler := (&Server{Svc: svc, Loopback: true}).Handler()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("destination", filepath.Join(root, "bad import"))
	part, err := writer.CreateFormFile("file", "not-a-database.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("not a sqlite database"))
	_ = writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/data/import", &body)
	request.Host = "127.0.0.1"
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid import status=%d body=%s", response.Code, response.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dataDir, "jobcard.sqlite")); err != nil {
		t.Fatalf("active profile database changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "bad import")); !os.IsNotExist(err) {
		t.Fatalf("failed import published destination: %v", err)
	}
}
