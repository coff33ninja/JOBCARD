package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"jobcard/internal/backup"
	"jobcard/internal/core"
)

func TestBackupAPIReportsStatusAndRunsVerifiedBackup(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	clientsDir := filepath.Join(root, "clients")
	templatesDir := filepath.Join(root, "templates")
	backupDir := filepath.Join(root, "backups")
	if err := os.MkdirAll(templatesDir, 0700); err != nil {
		t.Fatal(err)
	}
	svc, err := core.NewService(dataDir, clientsDir, func() string { return "2026-12-16" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	manager, err := backup.NewManager(func() (backup.Options, backup.Schedule, error) {
		return backup.Options{DB: svc.DB, DatabasePath: svc.DBPath, DataDir: svc.DataDir, ClientsDir: svc.ClientsDir, TemplatesDir: templatesDir},
			backup.Schedule{Enabled: true, Directory: backupDir, IntervalDays: 1, RetentionCount: 2}, nil
	}, filepath.Join(root, "config", "backup-status.json"))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer((&Server{Svc: svc, Backup: manager, Loopback: true}).Handler())
	defer server.Close()

	statusResponse, err := http.Get(server.URL + "/api/v1/backup/status")
	if err != nil {
		t.Fatal(err)
	}
	var before backup.Status
	if err := json.NewDecoder(statusResponse.Body).Decode(&before); err != nil {
		statusResponse.Body.Close()
		t.Fatal(err)
	}
	statusResponse.Body.Close()
	if statusResponse.StatusCode != http.StatusOK || !before.Enabled {
		t.Fatalf("initial backup status = %d %+v", statusResponse.StatusCode, before)
	}

	response, err := http.Post(server.URL+"/api/v1/backup/run", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("manual backup status = %d", response.StatusCode)
	}
	var result struct {
		Success bool          `json:"success"`
		Entries int           `json:"entries"`
		Status  backup.Status `json:"status"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if !result.Success || result.Entries < 1 || result.Status.LastSuccessAt == nil {
		t.Fatalf("manual backup result = %+v", result)
	}
	if _, err := backup.Verify(context.Background(), filepath.Join(backupDir, result.Status.LastBackup)); err != nil {
		t.Fatalf("API-created backup failed verification: %v", err)
	}
}

func TestBackupAPIWithoutManagerReturnsUnavailableForManualRun(t *testing.T) {
	root := t.TempDir()
	svc, err := core.NewService(filepath.Join(root, "data"), filepath.Join(root, "clients"), func() string { return "2026-12-16" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	server := httptest.NewServer((&Server{Svc: svc, Loopback: true}).Handler())
	defer server.Close()

	response, err := http.Post(server.URL+"/api/v1/backup/run", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("manual backup without manager status = %d, want 503", response.StatusCode)
	}
}
