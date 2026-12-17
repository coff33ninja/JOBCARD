package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAttachmentDiagnosticsEndpointUsesExistingAPIAuthentication(t *testing.T) {
	ts := testServer(t, "diagnostics-token")
	url := ts.URL + "/api/v1/attachments/diagnostics"
	unauthenticated := do(t, http.MethodGet, url, "", nil)
	if unauthenticated.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", unauthenticated.StatusCode)
	}
	authenticated := do(t, http.MethodGet, url, "", map[string]string{"Authorization": "Bearer diagnostics-token"})
	if authenticated.StatusCode != http.StatusOK {
		t.Fatalf("authenticated status = %d", authenticated.StatusCode)
	}
	var report struct {
		CheckedRecords int   `json:"checkedRecords"`
		OrphanFiles    int   `json:"orphanFiles"`
		Findings       []any `json:"findings"`
	}
	if err := json.NewDecoder(authenticated.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	authenticated.Body.Close()
	if report.CheckedRecords != 0 || report.OrphanFiles != 0 || len(report.Findings) != 0 {
		t.Fatalf("unexpected empty-data diagnostics: %+v", report)
	}
}
