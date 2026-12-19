package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPApprovalRequestIdempotencyReturnsSameApproval(t *testing.T) {
	s := newServer(t)
	text, isErr := call(t, s, 1, "create_client", map[string]any{
		"name": "MCP Approval Retry Client", "idempotencyKey": "mcp-approval-client-001",
	})
	if isErr {
		t.Fatal(text)
	}
	var client struct{ ID string }
	if err := json.Unmarshal([]byte(text), &client); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 2, "create_draft", map[string]any{
		"type": "invoice", "clientId": client.ID, "reference": "MCP Approval Retry Invoice",
		"idempotencyKey": "mcp-approval-draft-001",
	})
	if isErr {
		t.Fatal(text)
	}
	var draft struct{ ID string }
	if err := json.Unmarshal([]byte(text), &draft); err != nil {
		t.Fatal(err)
	}

	paymentArgs := map[string]any{
		"id": draft.ID, "date": "2026-12-19", "amountCents": 25000,
		"method": "EFT", "reference": "APPROVAL-RETRY-001",
		"idempotencyKey": "mcp-approval-payment-001",
	}
	text, isErr = call(t, s, 3, "add_payment", paymentArgs)
	if isErr {
		t.Fatal(text)
	}
	var first approvalRequestResult
	if err := json.Unmarshal([]byte(text), &first); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 4, "add_payment", paymentArgs)
	if isErr {
		t.Fatal(text)
	}
	var replay approvalRequestResult
	if err := json.Unmarshal([]byte(text), &replay); err != nil || replay.ApprovalID != first.ApprovalID {
		t.Fatalf("approval request retry created a second approval: %s (%v)", text, err)
	}
	changed := map[string]any{
		"id": draft.ID, "date": "2026-12-19", "amountCents": 26000,
		"method": "EFT", "reference": "APPROVAL-RETRY-001",
		"idempotencyKey": "mcp-approval-payment-001",
	}
	if text, isErr = call(t, s, 5, "add_payment", changed); !isErr || !strings.Contains(text, "IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("changed approval payload should conflict: %v %s", isErr, text)
	}
	var approvals, ledger int
	if err := s.Svc.DB.QueryRow("SELECT COUNT(*) FROM action_approvals WHERE action='add_payment' AND target_id=?", draft.ID).Scan(&approvals); err != nil {
		t.Fatal(err)
	}
	if err := s.Svc.DB.QueryRow("SELECT COUNT(*) FROM action_approval_idempotency WHERE action='add_payment' AND idempotency_key='mcp-approval-payment-001'").Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if approvals != 1 || ledger != 1 {
		t.Fatalf("approval retry duplicated rows: approvals=%d ledger=%d", approvals, ledger)
	}
}
