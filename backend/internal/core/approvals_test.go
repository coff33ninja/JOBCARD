package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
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

func createExecutingApproval(t *testing.T, s *Service) ActionApproval {
	t.Helper()
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID, "amountCents": 12500})
	a, err := s.CreateActionApproval("add_payment", doc.ID, "Record R125.00 EFT payment", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(a.ID, true); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.ClaimActionApproval(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	return claimed
}

func forceApprovalExpiryForTest(t *testing.T, s *Service, id string) {
	t.Helper()
	if _, err := s.DB.Exec("DROP TRIGGER action_approvals_validate_update"); err != nil {
		t.Fatalf("temporarily remove approval immutability guard: %v", err)
	}
	if _, err := s.DB.Exec("UPDATE action_approvals SET expires_at='2000-01-01T00:00:00Z' WHERE id=?", id); err != nil {
		t.Fatalf("set synthetic expiry: %v", err)
	}
	if err := migrateAppendOnlyRecordGuards(s.DB); err != nil {
		t.Fatalf("restore approval immutability guard: %v", err)
	}
}

func TestReconcileExecutingApprovalBothOutcomes(t *testing.T) {
	for _, outcome := range []string{"confirmed_executed", "confirmed_not_executed"} {
		t.Run(outcome, func(t *testing.T) {
			s := newTestService(t)
			a := createExecutingApproval(t, s)
			reconciled, err := s.ReconcileActionApproval(a.ID, outcome, "Operator inspected the record and audit log.")
			if err != nil {
				t.Fatal(err)
			}
			if reconciled.Status != "executing" {
				t.Fatalf("reconciliation changed executable status: %q", reconciled.Status)
			}
			if reconciled.Reconciliation == nil || reconciled.Reconciliation.Outcome != outcome {
				t.Fatalf("reconciliation missing or wrong: %+v", reconciled.Reconciliation)
			}
			history, err := s.ListRecentActionApprovals(10)
			if err != nil {
				t.Fatal(err)
			}
			if len(history) != 1 || history[0].Reconciliation == nil {
				t.Fatalf("reconciliation not persisted in history: %+v", history)
			}
		})
	}
}

func TestReconcileExecutingApprovalValidationAndConcurrency(t *testing.T) {
	s := newTestService(t)
	a := createExecutingApproval(t, s)
	original, err := s.GetActionApproval(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		outcome string
		note    string
	}{
		{"unknown", "A valid explanation"},
		{"confirmed_executed", ""},
		{"confirmed_executed", strings.Repeat("x", 1001)},
	} {
		if _, err := s.ReconcileActionApproval(a.ID, tc.outcome, tc.note); err == nil {
			t.Fatalf("invalid reconciliation accepted: outcome=%q noteLen=%d", tc.outcome, len(tc.note))
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)
	winners := make(chan bool, 2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			_, err := s.ReconcileActionApproval(a.ID, "confirmed_executed", "Concurrent operator reconciliation.")
			winners <- err == nil
		}()
	}
	wg.Wait()
	close(winners)
	count := 0
	for winner := range winners {
		if winner {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one reconciliation winner, got %d", count)
	}
	got, err := s.GetActionApproval(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != original.Status || string(got.Payload) != string(original.Payload) || string(got.TargetSnapshot) != string(original.TargetSnapshot) || got.DecidedAt == nil {
		t.Fatal("reconciliation changed immutable approval fields")
	}
	if got.Reconciliation == nil || got.Reconciliation.Outcome != "confirmed_executed" {
		t.Fatalf("unexpected reconciliation: %+v", got.Reconciliation)
	}
	if _, err := s.ReconcileActionApproval(a.ID, "confirmed_not_executed", "Second outcome."); err == nil {
		t.Fatal("second reconciliation must be rejected")
	}
}

func TestReconcileRejectsEveryNonExecutingState(t *testing.T) {
	statuses := []string{"pending", "approved", "rejected", "executed", "failed", "expired"}
	for _, status := range statuses {
		t.Run(status, func(t *testing.T) {
			s := newTestService(t)
			doc := approvalTestDoc(t, s, "invoice")
			payload, _ := json.Marshal(map[string]any{"id": doc.ID})
			a, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", payload)
			if err != nil {
				t.Fatal(err)
			}
			switch status {
			case "approved":
				if _, err := s.DecideActionApproval(a.ID, true); err != nil {
					t.Fatal(err)
				}
			case "rejected":
				if _, err := s.DecideActionApproval(a.ID, false); err != nil {
					t.Fatal(err)
				}
			case "executed", "failed":
				if _, err := s.DecideActionApproval(a.ID, true); err != nil {
					t.Fatal(err)
				}
				if _, err := s.ClaimActionApproval(a.ID); err != nil {
					t.Fatal(err)
				}
				if err := s.FinishActionApproval(a.ID, status == "executed", "test outcome"); err != nil {
					t.Fatal(err)
				}
			case "expired":
				forceApprovalExpiryForTest(t, s, a.ID)
				if _, err := s.ListPendingActionApprovals(); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.ReconcileActionApproval(a.ID, "confirmed_executed", "Operator reviewed the outcome."); err == nil {
				t.Fatalf("status %q accepted reconciliation", status)
			}
		})
	}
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
	forceApprovalExpiryForTest(t, s, a.ID)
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
	forceApprovalExpiryForTest(t, s, approved.ID)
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

func TestReconciliationMigrationFreshAndLegacy(t *testing.T) {
	s := newTestService(t)
	var exists int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='action_approval_reconciliations'`).Scan(&exists); err != nil || exists != 1 {
		t.Fatalf("fresh reconciliation table missing: exists=%d err=%v", exists, err)
	}

	dbPath := filepath.Join(t.TempDir(), "legacy-reconciliation.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE action_approvals (
		id TEXT PRIMARY KEY, action TEXT NOT NULL, target_id TEXT NOT NULL DEFAULT '',
		summary TEXT NOT NULL, payload TEXT NOT NULL, status TEXT NOT NULL,
		created_at TEXT NOT NULL, expires_at TEXT NOT NULL, decided_at TEXT,
		executed_at TEXT, result TEXT NOT NULL DEFAULT '')`)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureActionApprovalColumns(db); err != nil {
		t.Fatal(err)
	}
	if err := ensureActionApprovalReconciliationTable(db); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='action_approval_reconciliations'`).Scan(&exists); err != nil || exists != 1 {
		t.Fatalf("legacy reconciliation table missing: exists=%d err=%v", exists, err)
	}
}

func TestReconciliationPreservesApprovalAndAuditIsAtomic(t *testing.T) {
	s := newTestService(t)
	a := createExecutingApproval(t, s)
	var executedAtBefore, resultBefore sql.NullString
	var statusBefore, payloadBefore, snapshotBefore string
	if err := s.DB.QueryRow(`SELECT status,payload,target_snapshot,executed_at,result FROM action_approvals WHERE id=?`, a.ID).
		Scan(&statusBefore, &payloadBefore, &snapshotBefore, &executedAtBefore, &resultBefore); err != nil {
		t.Fatal(err)
	}
	reconciled, err := s.ReconcileActionApproval(a.ID, "confirmed_executed", "Verified from the affected record and audit log.")
	if err != nil {
		t.Fatal(err)
	}
	var statusAfter, payloadAfter, snapshotAfter string
	var executedAtAfter, resultAfter sql.NullString
	if err := s.DB.QueryRow(`SELECT status,payload,target_snapshot,executed_at,result FROM action_approvals WHERE id=?`, a.ID).
		Scan(&statusAfter, &payloadAfter, &snapshotAfter, &executedAtAfter, &resultAfter); err != nil {
		t.Fatal(err)
	}
	if statusAfter != statusBefore || payloadAfter != payloadBefore || snapshotAfter != snapshotBefore ||
		executedAtAfter != executedAtBefore || resultAfter != resultBefore {
		t.Fatal("reconciliation changed immutable approval fields")
	}
	if reconciled.Reconciliation == nil {
		t.Fatal("reconciliation missing")
	}
	var auditCount int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='action_approval_reconciled' AND target=?`, a.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("expected one reconciliation audit row, got %d", auditCount)
	}
	var source, detail string
	if err := s.DB.QueryRow(`SELECT source,detail FROM audit_log WHERE action='action_approval_reconciled' AND target=?`, a.ID).Scan(&source, &detail); err != nil {
		t.Fatal(err)
	}
	if source != "app" || detail != "outcome=confirmed_executed" {
		t.Fatalf("unsafe reconciliation audit metadata: source=%q detail=%q", source, detail)
	}
}

func TestReconciliationDoesNotMutateAffectedRecords(t *testing.T) {
	s := newTestService(t)
	a := createExecutingApproval(t, s)
	var documentCount, paymentCount int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM documents`).Scan(&documentCount); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM payments`).Scan(&paymentCount); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReconcileActionApproval(a.ID, "confirmed_executed", "Inspected the record and audit log."); err != nil {
		t.Fatal(err)
	}
	var documentCountAfter, paymentCountAfter int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM documents`).Scan(&documentCountAfter); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM payments`).Scan(&paymentCountAfter); err != nil {
		t.Fatal(err)
	}
	if documentCountAfter != documentCount || paymentCountAfter != paymentCount {
		t.Fatalf("reconciliation mutated business records: documents %d/%d payments %d/%d", documentCount, documentCountAfter, paymentCount, paymentCountAfter)
	}
}

func TestReconciliationAuditFailureRollsBackDecision(t *testing.T) {
	s := newTestService(t)
	a := createExecutingApproval(t, s)
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_reconciliation_audit
		BEFORE INSERT ON audit_log
		BEGIN
			SELECT RAISE(ABORT, 'forced audit failure');
		END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReconcileActionApproval(a.ID, "confirmed_executed", "Inspected the record and audit log."); err == nil {
		t.Fatal("reconciliation should fail when its audit row cannot be written")
	}
	got, err := s.GetActionApproval(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reconciliation != nil {
		t.Fatalf("failed reconciliation was persisted: %+v", got.Reconciliation)
	}
	var reconciliationCount int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM action_approval_reconciliations WHERE approval_id=?`, a.ID).Scan(&reconciliationCount); err != nil {
		t.Fatal(err)
	}
	if reconciliationCount != 0 {
		t.Fatalf("failed reconciliation left a durable row: %d", reconciliationCount)
	}
}

func TestReconciliationRejectsApprovalDeletion(t *testing.T) {
	s := newTestService(t)
	a := createExecutingApproval(t, s)
	if _, err := s.ReconcileActionApproval(a.ID, "confirmed_not_executed", "The record and audit history showed no commitment."); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`DELETE FROM action_approvals WHERE id=?`, a.ID); err == nil {
		t.Fatal("approval deletion must be rejected while reconciliation evidence exists")
	}
	if _, err := s.GetActionApproval(a.ID); err != nil {
		t.Fatalf("reconciled approval should remain visible: %v", err)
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

// reconciliationBusinessSnapshot captures every persisted business column in the
// document/payment tables so a row-count-only assertion cannot hide mutations.
func reconciliationBusinessSnapshot(t *testing.T, s *Service) string {
	t.Helper()
	snapshot := func(query string) string {
		rows, err := s.DB.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		all := make([][]any, 0)
		for rows.Next() {
			values := make([]any, len(columns))
			dest := make([]any, len(columns))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				t.Fatal(err)
			}
			all = append(all, values)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(all)
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded)
	}
	return snapshot("SELECT * FROM documents ORDER BY id") + "|" + snapshot("SELECT * FROM payments ORDER BY id")
}

func TestReconciliationPreservesAllBusinessColumns(t *testing.T) {
	s := newTestService(t)
	a := createExecutingApproval(t, s)
	before := reconciliationBusinessSnapshot(t, s)
	if _, err := s.ReconcileActionApproval(a.ID, "confirmed_executed", "Inspected document and payment history."); err != nil {
		t.Fatal(err)
	}
	after := reconciliationBusinessSnapshot(t, s)
	if after != before {
		t.Fatalf("reconciliation changed persisted document/payment values: before=%s after=%s", before, after)
	}
}

func TestReconciliationAuditFailurePreservesApprovalAndBusinessRows(t *testing.T) {
	s := newTestService(t)
	a := createExecutingApproval(t, s)

	var approvalSnapshotBefore string
	if err := s.DB.QueryRow(`SELECT json_array(id,action,target_id,summary,payload,target_hash,target_snapshot,status,created_at,expires_at,decided_at,executed_at,result) FROM action_approvals WHERE id=?`, a.ID).Scan(&approvalSnapshotBefore); err != nil {
		t.Fatal(err)
	}
	businessBefore := reconciliationBusinessSnapshot(t, s)
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_reconciliation_audit_snapshot
		BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'forced audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReconcileActionApproval(a.ID, "confirmed_not_executed", "Inspected document and payment history."); err == nil {
		t.Fatal("expected forced audit failure")
	}
	var approvalSnapshotAfter string
	if err := s.DB.QueryRow(`SELECT json_array(id,action,target_id,summary,payload,target_hash,target_snapshot,status,created_at,expires_at,decided_at,executed_at,result) FROM action_approvals WHERE id=?`, a.ID).Scan(&approvalSnapshotAfter); err != nil {
		t.Fatal(err)
	}
	if approvalSnapshotAfter != approvalSnapshotBefore {
		t.Fatalf("audit failure changed approval row: before=%s after=%s", approvalSnapshotBefore, approvalSnapshotAfter)
	}
	if after := reconciliationBusinessSnapshot(t, s); after != businessBefore {
		t.Fatalf("audit failure changed business rows: before=%s after=%s", businessBefore, after)
	}
	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM action_approval_reconciliations WHERE approval_id=?`, a.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("audit failure left reconciliation rows: %d", count)
	}
}

func TestClaimAuditFailureRollsBackApprovalConsumption(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	approval, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_claim_audit
		BEFORE INSERT ON audit_log WHEN NEW.action='action_approval_claimed'
		BEGIN SELECT RAISE(ABORT, 'forced claim audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimActionApproval(approval.ID); err == nil {
		t.Fatal("claim should fail when its audit row cannot be written")
	}
	got, err := s.GetActionApproval(approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "approved" {
		t.Fatalf("failed claim consumed approval: status=%q", got.Status)
	}
	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='action_approval_claimed' AND target=?`, approval.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("failed claim left audit rows: %d", count)
	}
}

func TestClaimExpiryAuditFailureRollsBackExpiry(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	approval, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	forceApprovalExpiryForTest(t, s, approval.ID)
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_expiry_audit
		BEFORE INSERT ON audit_log WHEN NEW.action='action_approval_expired'
		BEGIN SELECT RAISE(ABORT, 'forced expiry audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimActionApproval(approval.ID); err == nil {
		t.Fatal("expiry transition should fail when its audit row cannot be written")
	}
	got, err := s.GetActionApproval(approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "approved" {
		t.Fatalf("failed expiry audit changed approval state: %q", got.Status)
	}
}

func TestClaimStaleTargetAuditFailureRollsBackFailureState(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	approval, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	newScope := "Changed after approval"
	if _, err := s.UpdateDraft(doc.ID, DraftInput{Scope: Opt[string]{Set: true, Val: &newScope}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_stale_approval_audit
		BEFORE INSERT ON audit_log WHEN NEW.action='action_approval_failed'
		BEGIN SELECT RAISE(ABORT, 'forced stale approval audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimActionApproval(approval.ID); err == nil {
		t.Fatal("stale-target transition should fail when its audit row cannot be written")
	}
	got, err := s.GetActionApproval(approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "approved" {
		t.Fatalf("failed stale-target audit changed approval state: %q", got.Status)
	}
}

func TestFinishApprovalAuditFailureRollsBackExecutionResult(t *testing.T) {
	for _, tc := range []struct {
		name        string
		success     bool
		auditAction string
	}{
		{name: "executed", success: true, auditAction: "action_approval_executed"},
		{name: "failed", success: false, auditAction: "action_approval_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestService(t)
			approval := createExecutingApproval(t, s)
			var before string
			if err := s.DB.QueryRow("SELECT json_array(status,executed_at,result) FROM action_approvals WHERE id=?", approval.ID).Scan(&before); err != nil {
				t.Fatal(err)
			}
			trigger := "CREATE TRIGGER fail_finish_audit BEFORE INSERT ON audit_log WHEN NEW.action='" + tc.auditAction + "' BEGIN SELECT RAISE(ABORT, 'forced finish audit failure'); END"
			if _, err := s.DB.Exec(trigger); err != nil {
				t.Fatal(err)
			}
			if err := s.FinishActionApproval(approval.ID, tc.success, "synthetic execution result"); err == nil {
				t.Fatal("finish should fail when its audit row cannot be written")
			}
			var after string
			if err := s.DB.QueryRow("SELECT json_array(status,executed_at,result) FROM action_approvals WHERE id=?", approval.ID).Scan(&after); err != nil {
				t.Fatal(err)
			}
			if after != before {
				t.Fatalf("failed finish changed approval execution fields: before=%s after=%s", before, after)
			}
			var count int
			if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action=? AND target=?", tc.auditAction, approval.ID).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("failed finish left audit rows: %d", count)
			}
		})
	}
}

func TestCreateApprovalAuditFailureRollsBackRequest(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_request_approval_audit
		BEFORE INSERT ON audit_log WHEN NEW.action='request_action_approval'
		BEGIN SELECT RAISE(ABORT, 'forced request audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", payload); err == nil {
		t.Fatal("approval creation should fail when its audit row cannot be written")
	}
	var approvals, auditRows int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM action_approvals WHERE target_id=?", doc.ID).Scan(&approvals); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='request_action_approval' AND target=?", doc.ID).Scan(&auditRows); err != nil {
		t.Fatal(err)
	}
	if approvals != 0 || auditRows != 0 {
		t.Fatalf("failed approval creation left partial state: approvals=%d audit=%d", approvals, auditRows)
	}
}

func TestDecideApprovalAuditFailureRollsBackDecision(t *testing.T) {
	for _, tc := range []struct {
		name        string
		approve     bool
		auditAction string
	}{
		{name: "approve", approve: true, auditAction: "action_approval_approved"},
		{name: "reject", approve: false, auditAction: "action_approval_rejected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestService(t)
			doc := approvalTestDoc(t, s, "invoice")
			payload, _ := json.Marshal(map[string]any{"id": doc.ID})
			approval, err := s.CreateActionApproval("issue_document", doc.ID, "Issue document", payload)
			if err != nil {
				t.Fatal(err)
			}
			trigger := "CREATE TRIGGER fail_decision_audit BEFORE INSERT ON audit_log WHEN NEW.action='" + tc.auditAction + "' BEGIN SELECT RAISE(ABORT, 'forced decision audit failure'); END"
			if _, err := s.DB.Exec(trigger); err != nil {
				t.Fatal(err)
			}
			if _, err := s.DecideActionApproval(approval.ID, tc.approve); err == nil {
				t.Fatal("decision should fail when its audit row cannot be written")
			}
			got, err := s.GetActionApproval(approval.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != "pending" || got.DecidedAt != nil {
				t.Fatalf("failed decision changed approval: status=%q decidedAt=%v", got.Status, got.DecidedAt)
			}
			var count int
			if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action=? AND target=?", tc.auditAction, approval.ID).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("failed decision left audit rows: %d", count)
			}
		})
	}
}

func TestListPendingActionApprovalsExpiryAuditIsAtomic(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	approval, err := s.CreateActionApproval("issue_document", doc.ID, "Issue invoice", payload)
	if err != nil {
		t.Fatal(err)
	}
	forceApprovalExpiryForTest(t, s, approval.ID)
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_pending_expiry_audit
		BEFORE INSERT ON audit_log WHEN NEW.action='action_approval_expired'
		BEGIN SELECT RAISE(ABORT, 'forced pending expiry audit failure'); END`); err != nil {
		t.Fatal(err)
	}

	if _, err := s.ListPendingActionApprovals(); err == nil {
		t.Fatal("expected pending expiry audit failure")
	}
	afterFailure, err := s.GetActionApproval(approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterFailure.Status != "pending" {
		t.Fatalf("audit failure changed pending approval state: %+v", afterFailure)
	}
	var auditCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='action_approval_expired' AND target=?", approval.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 0 {
		t.Fatalf("failed expiry wrote %d audit entries", auditCount)
	}

	if _, err := s.DB.Exec("DROP TRIGGER fail_pending_expiry_audit"); err != nil {
		t.Fatal(err)
	}
	pending, err := s.ListPendingActionApprovals()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("expired approval remained actionable: %+v", pending)
	}
	afterSuccess, err := s.GetActionApproval(approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterSuccess.Status != "expired" {
		t.Fatalf("pending approval was not expired: %+v", afterSuccess)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='action_approval_expired' AND target=?", approval.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("successful expiry wrote %d audit entries, want 1", auditCount)
	}
}

func TestListRecentActionApprovalsExpiryAuditIsAtomic(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	approval, err := s.CreateActionApproval("issue_document", doc.ID, "Issue invoice", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideActionApproval(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	forceApprovalExpiryForTest(t, s, approval.ID)
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_approved_expiry_audit
		BEFORE INSERT ON audit_log WHEN NEW.action='action_approval_expired'
		BEGIN SELECT RAISE(ABORT, 'forced approved expiry audit failure'); END`); err != nil {
		t.Fatal(err)
	}

	if _, err := s.ListRecentActionApprovals(50); err == nil {
		t.Fatal("expected approved expiry audit failure")
	}
	afterFailure, err := s.GetActionApproval(approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterFailure.Status != "approved" {
		t.Fatalf("audit failure changed approved state: %+v", afterFailure)
	}
	var auditCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='action_approval_expired' AND target=?", approval.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 0 {
		t.Fatalf("failed expiry wrote %d audit entries", auditCount)
	}

	if _, err := s.DB.Exec("DROP TRIGGER fail_approved_expiry_audit"); err != nil {
		t.Fatal(err)
	}
	recent, err := s.ListRecentActionApprovals(50)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, item := range recent {
		if item.ID == approval.ID {
			found = true
			if item.Status != "expired" {
				t.Fatalf("recent approval status = %q, want expired", item.Status)
			}
		}
	}
	if !found {
		t.Fatalf("expired approval missing from recent history: %+v", recent)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='action_approval_expired' AND target=?", approval.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("successful expiry wrote %d audit entries, want 1", auditCount)
	}
}

func TestConcurrentPendingApprovalExpiryWritesOneAuditEvent(t *testing.T) {
	s := newTestService(t)
	doc := approvalTestDoc(t, s, "invoice")
	payload, _ := json.Marshal(map[string]any{"id": doc.ID})
	approval, err := s.CreateActionApproval("issue_document", doc.ID, "Issue invoice", payload)
	if err != nil {
		t.Fatal(err)
	}
	forceApprovalExpiryForTest(t, s, approval.ID)

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			pending, err := s.ListPendingActionApprovals()
			if err == nil && len(pending) != 0 {
				err = fmt.Errorf("expired approval remained pending: %+v", pending)
			}
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	var auditCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='action_approval_expired' AND target=?", approval.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("concurrent expiry wrote %d audit entries, want exactly 1", auditCount)
	}
	got, err := s.GetActionApproval(approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "expired" {
		t.Fatalf("concurrent expiry status = %q, want expired", got.Status)
	}
}
