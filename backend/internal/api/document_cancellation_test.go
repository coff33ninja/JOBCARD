package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"jobcard/internal/core"
	"jobcard/internal/domain"
)

func TestDocumentCancellationRequiresReasonAndAuditsTarget(t *testing.T) {
	dir := t.TempDir()
	svc, err := core.NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	ts := httptest.NewServer((&Server{Svc: svc, Loopback: true}).Handler())
	defer ts.Close()
	base := ts.URL + "/api/v1"

	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Cancellation audit test"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client status=%d", clientResponse.StatusCode)
	}
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	docResponse := do(t, http.MethodPost, base+"/documents",
		`{"type":"invoice","clientId":"`+client.ID+`","reference":"CANCEL-AUDIT-001","lines":[{"description":"Test work","qty":1,"unitPriceCents":1000}]}`,
		jsonHdr)
	if docResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create document status=%d", docResponse.StatusCode)
	}
	var doc domain.Doc
	if err := json.NewDecoder(docResponse.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	issue := do(t, http.MethodPost, base+"/documents/"+doc.ID+"/issue", "", nil)
	if issue.StatusCode != http.StatusOK {
		t.Fatalf("issue document status=%d", issue.StatusCode)
	}

	missingReason := do(t, http.MethodPost, base+"/documents/"+doc.ID+"/status", `{"status":"cancelled"}`, jsonHdr)
	if missingReason.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing reason status=%d, want 400", missingReason.StatusCode)
	}
	stillIssued := getInvoiceThroughAPI(t, base, doc.ID)
	if stillIssued.Status != "sent" {
		t.Fatalf("missing reason changed document status to %q", stillIssued.Status)
	}

	reason := "Customer withdrew approval after reviewing the estimate."
	if _, err := svc.DB.Exec("CREATE TRIGGER fail_document_cancel_audit BEFORE INSERT ON audit_log WHEN NEW.action='document_cancelled' BEGIN SELECT RAISE(ABORT,'injected cancellation audit failure'); END"); err != nil {
		t.Fatal(err)
	}
	failedAudit := do(t, http.MethodPost, base+"/documents/"+doc.ID+"/status",
		`{"status":"cancelled","reason":`+mustJSON(t, reason)+`}`,
		jsonHdr)
	if failedAudit.StatusCode != http.StatusInternalServerError {
		t.Fatalf("audit failure status=%d, want 500", failedAudit.StatusCode)
	}
	afterAuditFailure := getInvoiceThroughAPI(t, base, doc.ID)
	if afterAuditFailure.Status != "sent" {
		t.Fatalf("audit failure left document status=%q, want sent", afterAuditFailure.Status)
	}
	if _, err := svc.DB.Exec("DROP TRIGGER fail_document_cancel_audit"); err != nil {
		t.Fatal(err)
	}
	cancel := do(t, http.MethodPost, base+"/documents/"+doc.ID+"/status",
		`{"status":"cancelled","reason":`+mustJSON(t, reason)+`}`,
		jsonHdr)
	if cancel.StatusCode != http.StatusOK {
		t.Fatalf("reasoned cancellation status=%d", cancel.StatusCode)
	}
	cancelled := getInvoiceThroughAPI(t, base, doc.ID)
	if cancelled.Status != "cancelled" {
		t.Fatalf("document status=%q, want cancelled", cancelled.Status)
	}

	var action, target, detail string
	if err := svc.DB.QueryRow("SELECT action,target,detail FROM audit_log WHERE action='document_cancelled' AND target=?", doc.ID).Scan(&action, &target, &detail); err != nil {
		t.Fatalf("read cancellation audit event: %v", err)
	}
	if action != "document_cancelled" || target != doc.ID || !strings.Contains(detail, reason) {
		t.Fatalf("cancellation audit does not retain exact target/reason: action=%q target=%q detail=%q", action, target, detail)
	}
	var auditCount int
	if err := svc.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='document_cancelled' AND target=?", doc.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("cancellation audit rows=%d, want exactly one", auditCount)
	}
}

func mustJSON(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
