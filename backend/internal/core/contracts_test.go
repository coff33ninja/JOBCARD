package core

import (
	"errors"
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

	for _, status := range []string{"paused", "active", "ended"} {
		updated, err = s.SetContractStatus(contract.ID, status)
		if err != nil {
			t.Fatalf("transition to %s: %v", status, err)
		}
		if updated.Status != status {
			t.Fatalf("status = %q, want %q", updated.Status, status)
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
