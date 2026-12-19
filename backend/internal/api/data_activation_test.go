package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"jobcard/internal/core"
)

func TestActivateImportedProfileRequiresVerifiedSeparateProfile(t *testing.T) {
	root := t.TempDir()
	active, err := core.NewService(filepath.Join(root, "active-data"), filepath.Join(root, "active-clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()
	destination := filepath.Join(root, "imported profile")
	for _, dir := range []string{filepath.Join(destination, "clients"), filepath.Join(destination, "templates")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	imported, err := core.NewService(filepath.Join(destination, "data"), filepath.Join(destination, "clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	if err := imported.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "restore-config.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	activated := ""
	handler := (&Server{Svc: active, Loopback: true, ActivateProfile: func(path string) { activated = path }}).Handler()
	payload, _ := json.Marshal(map[string]string{"destination": destination})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/data/activate", bytes.NewReader(payload))
	request.Host = "127.0.0.1"
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("activation status=%d body=%s", response.Code, response.Body.String())
	}
	if activated != destination {
		t.Fatalf("activated path=%q want %q", activated, destination)
	}
}

func TestActivateImportedProfileRejectsActiveProfileOverlap(t *testing.T) {
	root := t.TempDir()
	activeData := filepath.Join(root, "active-data")
	active, err := core.NewService(activeData, filepath.Join(root, "active-clients"), func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()
	called := false
	handler := (&Server{Svc: active, Loopback: true, ActivateProfile: func(string) { called = true }}).Handler()
	payload, _ := json.Marshal(map[string]string{"destination": filepath.Join(activeData, "nested-profile")})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/data/activate", bytes.NewReader(payload))
	request.Host = "127.0.0.1"
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("overlap activation status=%d body=%s", response.Code, response.Body.String())
	}
	if called {
		t.Fatal("overlapping active profile was activated")
	}
}
