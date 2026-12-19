package core

import (
	"errors"
	"net/http"
	"testing"
)

func TestContractLifecycleAndAudit(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	end := "2027-08-31"
	day := 1
	contract, err := s.CreateContract(ContractInput{
		ClientID:     client.ID,
		Title:        "Monthly computer support",
		Status:       "active",
		StartDate:    "2026-09-01",
		EndDate:      &end,
		BillingCycle: "monthly",
		BillingDay:   &day,
		AmountCents:  20000,
		Description:  "Ongoing support",
	})
	if err != nil {
		t.Fatal(err)
	}
	if contract.Status != "active" || contract.AmountCents != 20000 || contract.ClientName != client.Name {
		t.Fatalf("unexpected created contract: %+v", contract)
	}

	contracts, err := s.ListContracts(ContractFilter{Status: "active", ClientID: client.ID})
	if err != nil || len(contracts) != 1 || contracts[0].ID != contract.ID {
		t.Fatalf("filtered contract list = %+v, err=%v", contracts, err)
	}

	contract.AmountCents = 25000
	updated, err := s.UpdateContract(contract.ID, ContractInput{
		ClientID:     client.ID,
		Title:        contract.Title,
		Status:       contract.Status,
		StartDate:    contract.StartDate,
		EndDate:      contract.EndDate,
		BillingCycle: contract.BillingCycle,
		BillingDay:   contract.BillingDay,
		AmountCents:  contract.AmountCents,
		Description:  contract.Description,
		Notes:        contract.Notes,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.AmountCents != 25000 {
		t.Fatalf("contract amount was not updated: %d", updated.AmountCents)
	}
	updatedRetry, err := s.UpdateContract(contract.ID, ContractInput{
		ClientID: client.ID, Title: contract.Title, Status: contract.Status, StartDate: contract.StartDate,
		EndDate: contract.EndDate, BillingCycle: contract.BillingCycle, BillingDay: contract.BillingDay,
		AmountCents: contract.AmountCents, Description: contract.Description, Notes: contract.Notes,
	})
	if err != nil || updatedRetry.UpdatedAt != updated.UpdatedAt {
		t.Fatalf("identical contract update changed timestamp: first=%+v retry=%+v err=%v", updated, updatedRetry, err)
	}

	for _, status := range []string{"paused", "active", "ended"} {
		updated, err = s.SetContractStatus(contract.ID, status)
		if err != nil {
			t.Fatalf("transition to %s: %v", status, err)
		}
		if updated.Status != status {
			t.Fatalf("status = %q, want %q", updated.Status, status)
		}
		replayed, replayErr := s.SetContractStatus(contract.ID, status)
		if replayErr != nil || replayed.Status != status {
			t.Fatalf("same-status contract retry = %+v, %v", replayed, replayErr)
		}
	}
	if _, err := s.SetContractStatus(contract.ID, "active"); err == nil {
		t.Fatal("terminal contract was reactivated")
	} else {
		var appErrValue *AppError
		if !errors.As(err, &appErrValue) || appErrValue.Code != "INVALID_CONTRACT_TRANSITION" {
			t.Fatalf("terminal transition error = %v", err)
		}
	}
	if _, err := s.UpdateContract(contract.ID, ContractInput{
		ClientID: client.ID, Title: contract.Title, StartDate: contract.StartDate,
		BillingCycle: contract.BillingCycle, AmountCents: contract.AmountCents,
	}); err == nil {
		t.Fatal("terminal contract was editable")
	}

	var auditCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE target=? AND action IN ('contract_created','contract_updated','contract_status_changed')", contract.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 5 {
		t.Fatalf("contract audit event count = %d, want 5", auditCount)
	}
}

func TestContractValidationAndClientOwnership(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	badEnd := "2026-08-31"
	if _, err := s.CreateContract(ContractInput{
		ClientID: client.ID, Title: "Bad dates", StartDate: "2026-09-01",
		EndDate: &badEnd, BillingCycle: "monthly", AmountCents: 1000,
	}); err == nil {
		t.Fatal("contract with end date before start date was accepted")
	}
	if _, err := s.CreateContract(ContractInput{
		ClientID: client.ID, Title: "Once-off with billing day", StartDate: "2026-09-01",
		BillingCycle: "once_off", BillingDay: func() *int { v := 1; return &v }(), AmountCents: 1000,
	}); err == nil {
		t.Fatal("once-off contract with billing day was accepted")
	}
	if _, err := s.CreateContract(ContractInput{
		ClientID: "missing-client", Title: "Missing client", StartDate: "2026-09-01",
		BillingCycle: "monthly", AmountCents: 1000,
	}); err == nil {
		t.Fatal("contract with missing client was accepted")
	}
	if _, err := s.ArchiveClient(client.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateContract(ContractInput{
		ClientID: client.ID, Title: "Archived client", StartDate: "2026-09-01",
		BillingCycle: "monthly", AmountCents: 1000,
	}); err == nil {
		t.Fatal("contract for archived client was accepted")
	}
}

func TestContractCreationIdempotencyReplayConflictDeletionAndRollback(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	day := 1
	in := ContractInput{IdempotencyKey: "contract-create-retry-001", ClientID: client.ID, Title: "Idempotent support", Status: "draft", StartDate: "2026-12-01", BillingCycle: "monthly", BillingDay: &day, AmountCents: 25000, Description: "Remote support", Notes: "Retry test"}
	first, err := s.CreateContract(in)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := s.CreateContract(in)
	if err != nil {
		t.Fatal(err)
	}
	if retry.ID != first.ID {
		t.Fatalf("retry ID=%s want %s", retry.ID, first.ID)
	}
	var count, audits int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM contracts WHERE title='Idempotent support'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE target=? AND action='contract_created'", first.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if count != 1 || audits != 1 {
		t.Fatalf("replay duplicates: contracts=%d audits=%d", count, audits)
	}
	changed := in
	changed.AmountCents++
	if _, err := s.CreateContract(changed); err == nil {
		t.Fatal("changed payload accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != http.StatusConflict || ae.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("changed payload error=%v", err)
		}
	}
	bad := in
	bad.IdempotencyKey = "short"
	if _, err := s.CreateContract(bad); err == nil {
		t.Fatal("invalid key accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != http.StatusBadRequest {
			t.Fatalf("invalid key error=%v", err)
		}
	}
	if _, err := s.DB.Exec("DELETE FROM contracts WHERE id=?", first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateContract(in); err == nil {
		t.Fatal("deleted target recreated")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != http.StatusConflict || ae.Code != "IDEMPOTENCY_TARGET_DELETED" {
			t.Fatalf("deleted target error=%v", err)
		}
	}
	if _, err := s.DB.Exec("UPDATE contract_creation_idempotency SET request_fingerprint='tampered' WHERE idempotency_key=?", in.IdempotencyKey); err == nil {
		t.Fatal("idempotency ledger update was allowed")
	}
	if _, err := s.DB.Exec("DELETE FROM contract_creation_idempotency WHERE idempotency_key=?", in.IdempotencyKey); err == nil {
		t.Fatal("idempotency ledger delete was allowed")
	}
	if _, err := s.DB.Exec("INSERT INTO contract_creation_idempotency(idempotency_key,request_fingerprint,contract_id,created_at) VALUES('','','','')"); err == nil {
		t.Fatal("blank idempotency ledger record was allowed")
	}
	var tombstones int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM contract_creation_idempotency WHERE idempotency_key=?", in.IdempotencyKey).Scan(&tombstones); err != nil {
		t.Fatal(err)
	}
	if tombstones != 1 {
		t.Fatalf("immutable tombstone count=%d, want 1", tombstones)
	}
}
func TestContractCreationIdempotencyLedgerFailureRollsBack(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	if _, err := s.DB.Exec("CREATE TRIGGER fail_contract_creation_ledger BEFORE INSERT ON contract_creation_idempotency BEGIN SELECT RAISE(ABORT,'forced contract ledger failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreateContract(ContractInput{IdempotencyKey: "contract-rollback-key-001", ClientID: client.ID, Title: "Rollback contract", StartDate: "2026-12-01", BillingCycle: "monthly", AmountCents: 10000})
	if err == nil {
		t.Fatal("expected ledger failure")
	}
	var contracts, keys, audits int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM contracts WHERE title='Rollback contract'").Scan(&contracts); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM contract_creation_idempotency WHERE idempotency_key='contract-rollback-key-001'").Scan(&keys); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='contract_created'").Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if contracts != 0 || keys != 0 || audits != 0 {
		t.Fatalf("rollback left rows: contracts=%d keys=%d audits=%d", contracts, keys, audits)
	}
}
