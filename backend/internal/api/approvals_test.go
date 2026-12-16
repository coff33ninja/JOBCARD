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

func approvalStringPtr(value string) *string { return &value }
