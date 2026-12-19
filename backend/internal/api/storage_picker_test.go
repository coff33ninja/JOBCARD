package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func TestStorageFolderPickerSupportsEverySettingsDestination(t *testing.T) {
	root := t.TempDir()
	svc, err := core.NewService(root+"\\data", root+"\\clients", func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	var gotInitial, gotDescription string
	server := httptest.NewServer((&Server{
		Svc:      svc,
		Loopback: true,
		PickFolder: func(initial, description string) (string, error) {
			gotInitial, gotDescription = initial, description
			return root + "\\selected", nil
		},
	}).Handler())
	defer server.Close()

	cases := []struct {
		kind string
		want string
	}{
		{"data", "Choose JobCard application data folder"},
		{"clients", "Choose JobCard client files folder"},
		{"templates", "Choose JobCard templates folder"},
		{"backups", "Choose JobCard backup folder"},
		{"import", "Choose parent folder for a new imported JobCard profile"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			body := `{"initial":"C:\\existing","kind":"` + tc.kind + `"}`
			req, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/storage/pick-folder", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			response, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d", response.StatusCode)
			}
			var result map[string]string
			if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
				t.Fatal(err)
			}
			if result["path"] != root+"\\selected" {
				t.Fatalf("selected path = %q", result["path"])
			}
			if gotInitial != `C:\existing` || gotDescription != tc.want {
				t.Fatalf("picker args = (%q, %q), want initial C:\\existing and %q", gotInitial, gotDescription, tc.want)
			}
		})
	}
}

func TestStorageFolderPickerRejectsUnknownKindWithoutOpeningDialog(t *testing.T) {
	root := t.TempDir()
	svc, err := core.NewService(root+"\\data", root+"\\clients", func() string { return "2026-12-19" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	called := false
	server := httptest.NewServer((&Server{
		Svc:      svc,
		Loopback: true,
		PickFolder: func(string, string) (string, error) {
			called = true
			return "", nil
		},
	}).Handler())
	defer server.Close()

	response, err := http.Post(server.URL+"/api/v1/storage/pick-folder", "application/json", strings.NewReader(`{"kind":"arbitrary"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.StatusCode)
	}
	if called {
		t.Fatal("native picker was called for an unsupported destination kind")
	}
}
