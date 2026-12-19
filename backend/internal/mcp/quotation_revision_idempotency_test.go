package mcp

import (
	"encoding/json"
	"testing"

	"jobcard/internal/core"
)

func TestMCPApprovedQuotationRevisionPreservesIdempotencyKey(t *testing.T) {
	s := newServer(t)
	text, isErr := call(t, s, 1, "create_client", map[string]any{
		"name": "MCP Revision Client", "idempotencyKey": "mcp-revision-client-001",
	})
	if isErr {
		t.Fatal(text)
	}
	var client struct{ ID string }
	if err := json.Unmarshal([]byte(text), &client); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 2, "create_draft", map[string]any{
		"type": "quotation", "clientId": client.ID, "reference": "MCP Revision Original",
		"idempotencyKey": "mcp-revision-draft-001",
		"lines":          []map[string]any{{"description": "Initial labour", "qty": 1, "unitPriceCents": 10000}},
	})
	if isErr {
		t.Fatal(text)
	}
	var draft struct{ ID string }
	if err := json.Unmarshal([]byte(text), &draft); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 3, "issue_document", map[string]any{"id": draft.ID})
	if isErr {
		t.Fatal(text)
	}
	var issue approvalRequestResult
	if err := json.Unmarshal([]byte(text), &issue); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Svc.DecideActionApproval(issue.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	if text, isErr = call(t, s, 4, "execute_approved_action", map[string]any{"approvalId": issue.ApprovalID}); isErr {
		t.Fatal(text)
	}

	revisionKey := "mcp-revision-key-001"
	revisionArgs := map[string]any{
		"id": draft.ID, "idempotencyKey": revisionKey, "reference": "MCP Revision Updated",
		"lines": []map[string]any{{"description": "Updated labour", "qty": 2, "unitPriceCents": 15000}},
	}
	text, isErr = call(t, s, 5, "update_quotation_revision", revisionArgs)
	if isErr {
		t.Fatal(text)
	}
	var approval approvalRequestResult
	if err := json.Unmarshal([]byte(text), &approval); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Svc.DecideActionApproval(approval.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	if text, isErr = call(t, s, 6, "execute_approved_action", map[string]any{"approvalId": approval.ApprovalID}); isErr {
		t.Fatal(text)
	}

	var replayInput core.DraftInput
	revisionJSON, _ := json.Marshal(map[string]any{
		"reference": "MCP Revision Updated",
		"lines":     []map[string]any{{"description": "Updated labour", "qty": 2, "unitPriceCents": 15000}},
	})
	if err := json.Unmarshal(revisionJSON, &replayInput); err != nil {
		t.Fatal(err)
	}
	replayInput.IdempotencyKey = revisionKey
	if _, err := s.Svc.UpdateIssuedQuotation(draft.ID, replayInput, true); err != nil {
		t.Fatalf("approved quotation revision did not replay: %v", err)
	}
	var revisions int
	if err := s.Svc.DB.QueryRow("SELECT COUNT(*) FROM document_revisions WHERE document_id=?", draft.ID).Scan(&revisions); err != nil {
		t.Fatal(err)
	}
	if revisions != 1 {
		t.Fatalf("quotation revision retry created %d history rows, want 1", revisions)
	}
}
