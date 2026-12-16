package core

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"jobcard/internal/domain"
)

func approvalTestDoc(t *testing.T, s *Service, typ string) domain.Doc {
	t.Helper()
	c := mustClient(t, s)
	return draft(t, s, typ, c.ID, 12500)
}

func TestActionApprovalLifecycleAndSingleUse(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID, "amountCents": 12500})
	created, err := s.CreateActionApproval("add_payment", doc.ID, "Record R125.00 EFT payment", payload)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != "pending" || len(created.ID) != len("apr-")+48 || !strings.Contains(string(created.Payload), "12500") || !strings.Contains(string(created.TargetSnapshot), "Test Client") {
		t.Fatalf("unexpected approval request: %+v", created)
	}
	pending, err := s.ListPendingActionApprovals()
	if err != nil || len(pending) != 1 || pending[0].ID != created.ID {
		t.Fatalf("pending list: %+v, %v", pending, err)
	}
	approved, err := s.DecideActionApproval(created.ID, true)
	if err != nil || approved.Status != "approved" {
		t.Fatalf("approve: %+v, %v", approved, err)
	}
	if _, err := s.DecideActionApproval(created.ID, false); err == nil {
		t.Fatal("second decision must be rejected")
	}
	claimed, err := s.ClaimActionApproval(created.ID)
	if err != nil || claimed.Status != "executing" || string(claimed.Payload) != string(payload) {
		t.Fatalf("claim: %+v, %v", claimed, err)
	}
	if _, err := s.ClaimActionApproval(created.ID); err == nil {
		t.Fatal("approval must not be claimable twice")
	}
	if err := s.FinishActionApproval(created.ID, true, "payment recorded"); err != nil {
		t.Fatal(err)
	}
	finished, err := s.GetActionApproval(created.ID)
	if err != nil || finished.Status != "executed" {
		t.Fatalf("finished state: %+v, %v", finished, err)
	}
	history, err := s.ListRecentActionApprovals(10)
	if err != nil || len(history) != 1 || history[0].Status != "executed" || len(history[0].TargetSnapshot) == 0 {
		t.Fatalf("recent approval history: %+v, %v", history, err)
	}
}

func TestActionApprovalRejectsUnsupportedAndExpiredRequests(t *testing.T) {
	s := newTestService(t)
	if _, err := s.CreateActionApproval("delete_database", "db", "Delete database", json.RawMessage(`{}`)); err == nil {
		t.Fatal("unsupported action must be rejected")
	}
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	a, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`UPDATE action_approvals SET expires_at='2000-01-01T00:00:00Z' WHERE id=?`, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(a.ID, true); err == nil {
		t.Fatal("expired request must not be approved")
	}
	if _, err := s.ClaimActionApproval(a.ID); err == nil {
		t.Fatal("expired request must not be executed")
	}
	b, _ := json.Marshal(map[string]any{"id": doc.ID})
	approved, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(approved.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`UPDATE action_approvals SET expires_at='2000-01-01T00:00:00Z' WHERE id=?`, approved.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimActionApproval(approved.ID); err == nil {
		t.Fatal("approved request must expire before execution")
	}
	expired, err := s.GetActionApproval(approved.ID)
	if err != nil || expired.Status != "expired" {
		t.Fatalf("approved expiry state: %+v, %v", expired, err)
	}
}

func TestApprovalCannotExecuteIfTargetChangesAfterApproval(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	a, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(a.ID, true); err != nil {
		t.Fatal(err)
	}
	newScope := "Changed after approval"
	if _, err := s.UpdateDraft(doc.ID, DraftInput{Scope: Opt[string]{Set: true, Val: &newScope}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimActionApproval(a.ID); err == nil {
		t.Fatal("changed target must invalidate approval")
	}
	got, err := s.GetActionApproval(a.ID)
	if err != nil || got.Status != "failed" {
		t.Fatalf("stale approval state: %+v, %v", got, err)
	}
}

func TestConcurrentApprovalClaimHasSingleWinner(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "jobcard")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	a, err := s.CreateActionApproval("delete_draft", doc.ID, "Delete draft", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(a.ID, true); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	success := make(chan bool, 2)
	for i := 0; i < 2; i++ {
		go func() { defer wg.Done(); _, err := s.ClaimActionApproval(a.ID); success <- err == nil }()
	}
	wg.Wait()
	close(success)
	winners := 0
	for ok := range success {
		if ok {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("expected exactly one claimant, got %d", winners)
	}
}

func TestApprovalSchemaMigrationAddsSnapshotColumns(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE action_approvals (
		id TEXT PRIMARY KEY, action TEXT NOT NULL, target_id TEXT NOT NULL DEFAULT '',
		summary TEXT NOT NULL, payload TEXT NOT NULL, status TEXT NOT NULL,
		created_at TEXT NOT NULL, expires_at TEXT NOT NULL, decided_at TEXT, executed_at TEXT, result TEXT NOT NULL DEFAULT '')`)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureActionApprovalColumns(db); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`PRAGMA table_info(action_approvals)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var def sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &def, &pk); err != nil {
			t.Fatal(err)
		}
		found[name] = true
	}
	if !found["target_hash"] || !found["target_snapshot"] {
		t.Fatalf("approval migration columns missing: %+v", found)
	}
}
