package core

import (
	"encoding/json"
	"sync"
	"testing"
)

func TestActionApprovalRequestIdempotencyReplaysOriginalApproval(t *testing.T) {
	s := newTestService(t)
	clientName := "Approval Idempotency Client"
	client, err := s.CreateClient(ClientInput{Name: Opt[string]{Set: true, Val: &clientName}})
	if err != nil {
		t.Fatal(err)
	}
	docType, reference := "invoice", "Approval Idempotency Invoice"
	doc, err := s.CreateDraft(DraftInput{
		Type:      Opt[string]{Set: true, Val: &docType},
		ClientID:  Opt[string]{Set: true, Val: &client.ID},
		Reference: Opt[string]{Set: true, Val: &reference},
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "approval-request-001"
	payload, err := json.Marshal(map[string]any{
		"id": doc.ID, "issueDate": "2026-12-19", "idempotencyKey": key,
	})
	if err != nil {
		t.Fatal(err)
	}

	first, err := s.CreateActionApprovalWithIdempotency("issue_document", doc.ID, "Issue document", payload, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(first.ID, true); err != nil {
		t.Fatal(err)
	}
	replay, err := s.CreateActionApprovalWithIdempotency("issue_document", doc.ID, "Issue document", payload, key)
	if err != nil {
		t.Fatalf("approval request replay failed: %v", err)
	}
	if replay.ID != first.ID || replay.Status != "approved" {
		t.Fatalf("approval replay created or returned the wrong request: first=%+v replay=%+v", first, replay)
	}

	changedPayload, _ := json.Marshal(map[string]any{
		"id": doc.ID, "issueDate": "2026-12-20", "idempotencyKey": key,
	})
	_, err = s.CreateActionApprovalWithIdempotency("issue_document", doc.ID, "Issue document", changedPayload, key)
	wantStatus(t, err, 409, "IDEMPOTENCY_KEY_REUSED")

	_, err = s.CreateActionApprovalWithIdempotency("issue_document", doc.ID, "Issue document", payload, "")
	wantStatus(t, err, 400, "VALIDATION_FAILED")

	var approvals, ledger int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM action_approvals WHERE action='issue_document' AND target_id=?", doc.ID).Scan(&approvals); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM action_approval_idempotency WHERE action='issue_document' AND idempotency_key=?", key).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if approvals != 1 || ledger != 1 {
		t.Fatalf("approval retry duplicated rows: approvals=%d ledger=%d", approvals, ledger)
	}
	if _, err := s.DB.Exec("UPDATE action_approval_idempotency SET request_fingerprint='tampered' WHERE action='issue_document' AND idempotency_key=?", key); err == nil {
		t.Fatal("approval idempotency ledger allowed an update")
	}
	if _, err := s.DB.Exec("DELETE FROM action_approval_idempotency WHERE action='issue_document' AND idempotency_key=?", key); err == nil {
		t.Fatal("approval idempotency ledger allowed a delete")
	}
}

func TestConcurrentActionApprovalRequestReplayCreatesOneApproval(t *testing.T) {
	s := newTestService(t)
	clientName := "Concurrent Approval Client"
	client, err := s.CreateClient(ClientInput{Name: Opt[string]{Set: true, Val: &clientName}})
	if err != nil {
		t.Fatal(err)
	}
	docType, reference := "invoice", "Concurrent Approval Invoice"
	doc, err := s.CreateDraft(DraftInput{
		Type:      Opt[string]{Set: true, Val: &docType},
		ClientID:  Opt[string]{Set: true, Val: &client.ID},
		Reference: Opt[string]{Set: true, Val: &reference},
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "approval-concurrent-001"
	payload, err := json.Marshal(map[string]any{"id": doc.ID, "idempotencyKey": key})
	if err != nil {
		t.Fatal(err)
	}

	const workers = 8
	var wg sync.WaitGroup
	ids := make(chan string, workers)
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			approval, err := s.CreateActionApprovalWithIdempotency("issue_document", doc.ID, "Issue document", payload, key)
			if err != nil {
				errs <- err
				return
			}
			ids <- approval.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	var first string
	for id := range ids {
		if first == "" {
			first = id
		} else if id != first {
			t.Fatalf("concurrent retries returned different approval IDs: %q and %q", first, id)
		}
	}
	var approvals, ledger int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM action_approvals WHERE action='issue_document' AND target_id=?", doc.ID).Scan(&approvals); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM action_approval_idempotency WHERE action='issue_document' AND idempotency_key=?", key).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if approvals != 1 || ledger != 1 {
		t.Fatalf("concurrent retries created duplicate approvals: approvals=%d ledger=%d", approvals, ledger)
	}
}
