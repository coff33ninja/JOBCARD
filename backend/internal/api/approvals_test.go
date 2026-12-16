package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"jobcard/internal/core"
)

func TestApprovalQueueRequiresAppDecision(t *testing.T) {
	svcDir := t.TempDir()
	svc, err := core.NewService(svcDir, svcDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	clientName := "Approval Test Client"
	client, err := svc.CreateClient(core.ClientInput{Name: core.Opt[string]{Set: true, Val: &clientName}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := svc.CreateDraft(core.DraftInput{Type: core.Opt[string]{Set: true, Val: approvalStringPtr("invoice")}, ClientID: core.Opt[string]{Set: true, Val: &client.ID}, Reference: core.Opt[string]{Set: true, Val: approvalStringPtr("Approval test")}})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer((&Server{Svc: svc, Loopback: true}).Handler())
	defer httpServer.Close()
	payload, _ := json.Marshal(map[string]any{"id": doc.ID, "amountCents": 25000})
	a, err := svc.CreateActionApproval("add_payment", doc.ID, "Record R250.00 payment", payload)
	if err != nil {
		t.Fatal(err)
	}
	base := httpServer.URL + "/api/v1/approvals"
	missingDecision := do(t, http.MethodPost, base+"/"+a.ID+"/decision", `{}`, jsonHdr)
	if missingDecision.StatusCode != http.StatusBadRequest {
		t.Fatalf("decision without approve field must be rejected: %d", missingDecision.StatusCode)
	}
	list := do(t, http.MethodGet, base, "", nil)
	if list.StatusCode != http.StatusOK {
		t.Fatalf("list pending: %d", list.StatusCode)
	}
	var pending []core.ActionApproval
	if err := json.NewDecoder(list.Body).Decode(&pending); err != nil || len(pending) != 1 || pending[0].ID != a.ID {
		t.Fatalf("pending response: %+v, %v", pending, err)
	}
	decision := do(t, http.MethodPost, base+"/"+a.ID+"/decision", `{"approve":true}`, jsonHdr)
	if decision.StatusCode != http.StatusOK {
		t.Fatalf("approve: %d", decision.StatusCode)
	}
	got, err := svc.GetActionApproval(a.ID)
	if err != nil || got.Status != "approved" {
		t.Fatalf("decision not persisted: %+v, %v", got, err)
	}
	replay := do(t, http.MethodPost, base+"/"+a.ID+"/decision", `{"approve":true}`, jsonHdr)
	if replay.StatusCode != http.StatusConflict {
		t.Fatalf("approval replay must conflict: %d", replay.StatusCode)
	}
	history := do(t, http.MethodGet, httpServer.URL+"/api/v1/approvals/history?limit=10", "", nil)
	if history.StatusCode != http.StatusOK {
		t.Fatalf("approval history: %d", history.StatusCode)
	}
	var recent []core.ActionApproval
	if err := json.NewDecoder(history.Body).Decode(&recent); err != nil || len(recent) != 1 || recent[0].Status != "approved" {
		t.Fatalf("recent approval history: %+v, %v", recent, err)
	}
}

func TestReconciliationRouteRequiresTokenAndLocalOrigin(t *testing.T) {
	svc, err := core.NewService(t.TempDir(), t.TempDir(), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	httpServer := httptest.NewServer((&Server{Svc: svc, Loopback: true, Token: "reconciliation-secret"}).Handler())
	defer httpServer.Close()
	base := httpServer.URL + "/api/v1/approvals/apr-synthetic/reconciliation"

	missingToken := do(t, http.MethodPost, base, `{"outcome":"confirmed_executed","explanation":"Inspected."}`, map[string]string{"Content-Type": "application/json", "Origin": "http://localhost:3000"})
	if missingToken.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", missingToken.StatusCode)
	}
	validTokenEvilOrigin := do(t, http.MethodPost, base, `{"outcome":"confirmed_executed","explanation":"Inspected."}`, map[string]string{"Content-Type": "application/json", "Authorization": "Bearer reconciliation-secret", "Origin": "https://evil.example"})
	if validTokenEvilOrigin.StatusCode != http.StatusForbidden {
		t.Fatalf("evil origin status = %d", validTokenEvilOrigin.StatusCode)
	}
	validTokenLocalOrigin := do(t, http.MethodPost, base, `{"outcome":"confirmed_executed","explanation":"Inspected."}`, map[string]string{"Content-Type": "application/json", "Authorization": "Bearer reconciliation-secret", "Origin": "http://localhost:3000"})
	if validTokenLocalOrigin.StatusCode == http.StatusUnauthorized || validTokenLocalOrigin.StatusCode == http.StatusForbidden {
		t.Fatalf("valid local reconciliation request was blocked: %d", validTokenLocalOrigin.StatusCode)
	}
}

func TestApprovalReconciliationRequiresExecutingState(t *testing.T) {
	svcDir := t.TempDir()
	svc, err := core.NewService(svcDir, svcDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	clientName := "Reconciliation Test Client"
	client, err := svc.CreateClient(core.ClientInput{Name: core.Opt[string]{Set: true, Val: &clientName}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := svc.CreateDraft(core.DraftInput{Type: core.Opt[string]{Set: true, Val: approvalStringPtr("invoice")}, ClientID: core.Opt[string]{Set: true, Val: &client.ID}, Reference: core.Opt[string]{Set: true, Val: approvalStringPtr("Reconciliation test")}})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"id": doc.ID, "amountCents": 25000})
	a, err := svc.CreateActionApproval("add_payment", doc.ID, "Record R250.00 payment", payload)
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer((&Server{Svc: svc, Loopback: true}).Handler())
	defer httpServer.Close()
	base := httpServer.URL + "/api/v1/approvals"

	pending := do(t, http.MethodPost, base+"/"+a.ID+"/reconciliation", `{"outcome":"confirmed_executed","explanation":"Inspected the record."}`, jsonHdr)
	if pending.StatusCode != http.StatusConflict {
		t.Fatalf("pending request must not reconcile: %d", pending.StatusCode)
	}
	if _, err := svc.DecideActionApproval(a.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ClaimActionApproval(a.ID); err != nil {
		t.Fatal(err)
	}
	missingExplanation := do(t, http.MethodPost, base+"/"+a.ID+"/reconciliation", `{"outcome":"confirmed_executed","explanation":"   "}`, jsonHdr)
	if missingExplanation.StatusCode != http.StatusBadRequest {
		t.Fatalf("blank reconciliation explanation must be rejected: %d", missingExplanation.StatusCode)
	}
	invalidOutcome := do(t, http.MethodPost, base+"/"+a.ID+"/reconciliation", `{"outcome":"unknown","explanation":"Inspected the record."}`, jsonHdr)
	if invalidOutcome.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid reconciliation outcome must be rejected: %d", invalidOutcome.StatusCode)
	}
	valid := do(t, http.MethodPost, base+"/"+a.ID+"/reconciliation", `{"outcome":"confirmed_executed","explanation":"Inspected document and audit history."}`, jsonHdr)
	if valid.StatusCode != http.StatusOK {
		t.Fatalf("executing request reconciliation failed: %d", valid.StatusCode)
	}
	replay := do(t, http.MethodPost, base+"/"+a.ID+"/reconciliation", `{"outcome":"confirmed_not_executed","explanation":"Second outcome."}`, jsonHdr)
	if replay.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate reconciliation must conflict: %d", replay.StatusCode)
	}
	history := do(t, http.MethodGet, base+"/history?limit=10", "", nil)
	if history.StatusCode != http.StatusOK {
		t.Fatalf("history: %d", history.StatusCode)
	}
	var recent []core.ActionApproval
	if err := json.NewDecoder(history.Body).Decode(&recent); err != nil || len(recent) != 1 || recent[0].Reconciliation == nil {
		t.Fatalf("reconciled history: %+v, %v", recent, err)
	}
}

func approvalStringPtr(value string) *string { return &value }

func TestReconciliationRouteTokenAndOriginWithExecutingApproval(t *testing.T) {
	svcDir := t.TempDir()
	svc, err := core.NewService(svcDir, svcDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	clientName := "Authenticated Reconciliation Test Client"
	client, err := svc.CreateClient(core.ClientInput{Name: core.Opt[string]{Set: true, Val: &clientName}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := svc.CreateDraft(core.DraftInput{
		Type:      core.Opt[string]{Set: true, Val: approvalStringPtr("invoice")},
		ClientID:  core.Opt[string]{Set: true, Val: &client.ID},
		Reference: core.Opt[string]{Set: true, Val: approvalStringPtr("Authenticated reconciliation test")},
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"id": doc.ID, "amountCents": 25000})
	approval, err := svc.CreateActionApproval("add_payment", doc.ID, "Record synthetic payment", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DecideActionApproval(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ClaimActionApproval(approval.ID); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer((&Server{Svc: svc, Loopback: true, Token: "reconciliation-secret"}).Handler())
	defer server.Close()
	endpoint := server.URL + "/api/v1/approvals/" + approval.ID + "/reconciliation"
	body := `{"outcome":"confirmed_executed","explanation":"Verified synthetic document and audit history."}`
	missingToken := do(t, http.MethodPost, endpoint, body, map[string]string{"Content-Type": "application/json", "Origin": "http://localhost:3000"})
	if missingToken.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", missingToken.StatusCode)
	}
	invalidToken := do(t, http.MethodPost, endpoint, body, map[string]string{"Content-Type": "application/json", "Authorization": "Bearer wrong", "Origin": "http://localhost:3000"})
	if invalidToken.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d", invalidToken.StatusCode)
	}
	disallowedOrigin := do(t, http.MethodPost, endpoint, body, map[string]string{"Content-Type": "application/json", "Authorization": "Bearer reconciliation-secret", "Origin": "https://evil.example"})
	if disallowedOrigin.StatusCode != http.StatusForbidden {
		t.Fatalf("disallowed origin status = %d", disallowedOrigin.StatusCode)
	}
	valid := do(t, http.MethodPost, endpoint, body, map[string]string{"Content-Type": "application/json", "Authorization": "Bearer reconciliation-secret", "Origin": "http://localhost:3000"})
	if valid.StatusCode != http.StatusOK {
		t.Fatalf("valid authenticated reconciliation status = %d", valid.StatusCode)
	}
	got, err := svc.GetActionApproval(approval.ID)
	if err != nil || got.Reconciliation == nil || got.Reconciliation.Outcome != "confirmed_executed" {
		t.Fatalf("authenticated reconciliation not persisted: %+v, %v", got, err)
	}
}
