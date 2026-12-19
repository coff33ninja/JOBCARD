package core

import (
	"testing"

	"jobcard/internal/domain"
)

func TestCreateDraftWithClientIdempotencyIsAtomicAndReplaySafe(t *testing.T) {
	s := newTestService(t)
	lines := []domain.Line{{Description: "New client setup", Qty: 1, UnitPriceCents: 18000}}
	draft := DraftInput{
		Type: str("invoice"), Reference: str("MCP composite retry"),
		Lines:          Opt[[]domain.Line]{Set: true, Val: &lines},
		IdempotencyKey: "mcp-draft-client-001",
	}
	client := ClientInput{
		Name:  str("MCP Composite Retry Client"),
		Email: str("mcp-composite@example.test"),
	}

	first, err := s.CreateDraftWithClient(draft, client)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := s.CreateDraftWithClient(draft, client)
	if err != nil {
		t.Fatalf("identical composite retry failed: %v", err)
	}
	if retry.ID != first.ID {
		t.Fatalf("composite retry changed result: first=%+v retry=%+v", first, retry)
	}

	changedClient := client
	changedClient.Email = str("changed@example.test")
	_, err = s.CreateDraftWithClient(draft, changedClient)
	wantStatus(t, err, 409, "IDEMPOTENCY_KEY_REUSED")

	missingKey := draft
	missingKey.IdempotencyKey = ""
	_, err = s.CreateDraftWithClient(missingKey, client)
	wantStatus(t, err, 400, "VALIDATION_FAILED")

	var clients, documents, ledger int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM clients WHERE name='MCP Composite Retry Client'").Scan(&clients); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE reference='MCP composite retry'").Scan(&documents); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM document_creation_idempotency WHERE idempotency_key=?", draft.IdempotencyKey).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if clients != 1 || documents != 1 || ledger != 1 {
		t.Fatalf("composite retry duplicated state: clients=%d documents=%d ledger=%d", clients, documents, ledger)
	}

	if _, err := s.DeleteDraft(first.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateDraftWithClient(draft, client)
	wantStatus(t, err, 409, "IDEMPOTENCY_TARGET_DELETED")
}
