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
	"jobcard/internal/export"
)

func TestMoveDataLocationRequiresSeparateAbsoluteDestinationAndSchedulesRestart(t *testing.T) {
	root := t.TempDir()
	activeData := filepath.Join(root, "active data")
	activeClients := filepath.Join(root, "active clients")
	templates := filepath.Join(root, "templates")
	for _, dir := range []string{activeData, activeClients, templates} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	svc, err := core.NewService(activeData, activeClients, func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	destination := filepath.Join(root, "moved data")
	scheduled := ""
	handler := (&Server{Svc: svc, Templates: export.Templates{Dir: templates}, Loopback: true, MoveData: func(kind, path string) { scheduled = path }}).Handler()
	payload, _ := json.Marshal(map[string]string{"destination": destination})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/data/move", bytes.NewReader(payload))
	request.Host = "127.0.0.1"
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("move status=%d body=%s", response.Code, response.Body.String())
	}
	if scheduled != destination {
		t.Fatalf("scheduled destination=%q want %q", scheduled, destination)
	}
}

func TestMoveDataLocationRejectsOverlapAndNonEmptyDestination(t *testing.T) {
	root := t.TempDir()
	activeData := filepath.Join(root, "active-data")
	activeClients := filepath.Join(root, "active-clients")
	templates := filepath.Join(root, "templates")
	for _, dir := range []string{activeData, activeClients, templates} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	svc, err := core.NewService(activeData, activeClients, func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	nonEmpty := filepath.Join(root, "not-empty")
	if err := os.MkdirAll(nonEmpty, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonEmpty, "keep.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	handler := (&Server{Svc: svc, Templates: export.Templates{Dir: templates}, Loopback: true, MoveData: func(string, string) { t.Fatal("invalid move was scheduled") }}).Handler()
	for _, destination := range []string{filepath.Join(activeData, "nested"), nonEmpty, "relative-folder"} {
		payload, _ := json.Marshal(map[string]string{"destination": destination})
		request := httptest.NewRequest(http.MethodPost, "/api/v1/data/move", bytes.NewReader(payload))
		request.Host = "127.0.0.1"
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("destination %q status=%d body=%s", destination, response.Code, response.Body.String())
		}
	}
}
