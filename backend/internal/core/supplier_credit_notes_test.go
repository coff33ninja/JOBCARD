package core

import (
	"errors"
	"net/http"
	"testing"
)

func TestSupplierCreditNotesReduceOutstandingBalanceAndRemainAppendOnly(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-credit-note-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	paid, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{
		Date: "2026-12-17", AmountCents: 10000, Method: "EFT", Reference: "PARTIAL-EFT", IdempotencyKey: "supplier-credit-note-payment-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid.BalanceCents != 36000 || paid.PaidCents != 10000 || paid.CreditedCents != 0 {
		t.Fatalf("initial partial invoice=%+v", paid)
	}

	firstInput := SupplierCreditNoteInput{
		CreditNoteNumber: "CN-2026-001", CreditDate: "2026-12-18", SubtotalCents: 5000, TaxCents: 750,
		Reason: "Returned defective memory module", IdempotencyKey: "supplier-credit-note-first-001",
	}
	partial, err := s.CreateSupplierCreditNote(invoice.ID, firstInput)
	if err != nil {
		t.Fatal(err)
	}
	if partial.Status != "partially_paid" || partial.PaidCents != 10000 || partial.CreditedCents != 5750 || partial.BalanceCents != 30250 || len(partial.CreditNotes) != 1 {
		t.Fatalf("partial credit note invoice=%+v", partial)
	}
	retry, err := s.CreateSupplierCreditNote(invoice.ID, firstInput)
	if err != nil || len(retry.CreditNotes) != 1 || retry.CreditedCents != 5750 {
		t.Fatalf("credit note retry=%+v err=%v", retry, err)
	}
	changed := firstInput
	changed.TaxCents = 751
	_, err = s.CreateSupplierCreditNote(invoice.ID, changed)
	var appErr *AppError
	if err == nil || !errors.As(err, &appErr) || appErr.Code != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("changed idempotency payload error=%v", err)
	}

	over := SupplierCreditNoteInput{
		CreditNoteNumber: "CN-OVER", CreditDate: "2026-12-18", SubtotalCents: 30000, TaxCents: 1000,
		Reason: "Exceeds balance", IdempotencyKey: "supplier-credit-note-over-001",
	}
	_, err = s.CreateSupplierCreditNote(invoice.ID, over)
	if err == nil || !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity || appErr.Code != "SUPPLIER_CREDIT_NOTE_EXCEEDS_BALANCE" {
		t.Fatalf("over-credit error=%v", err)
	}

	finalInput := SupplierCreditNoteInput{
		CreditNoteNumber: "CN-2026-002", CreditDate: "2026-12-19", SubtotalCents: 27500, TaxCents: 2750,
		Reason: "Final supplier credit", IdempotencyKey: "supplier-credit-note-final-001",
	}
	settled, err := s.CreateSupplierCreditNote(invoice.ID, finalInput)
	if err != nil {
		t.Fatal(err)
	}
	if settled.Status != "paid" || settled.PaidCents != 10000 || settled.CreditedCents != 36000 || settled.BalanceCents != 0 || len(settled.CreditNotes) != 2 {
		t.Fatalf("fully credited invoice=%+v", settled)
	}
	if settled.Events[len(settled.Events)-1].Note != "Supplier credit note recorded" {
		t.Fatalf("credit note event=%+v", settled.Events)
	}

	reversed, err := s.ReverseSupplierPayment(invoice.ID, paid.Payments[0].ID, SupplierPaymentReversalInput{
		Date: "2026-12-20", AmountCents: 1000, Reason: "Payment refunded after supplier credit", IdempotencyKey: "supplier-credit-note-reversal-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if reversed.Status != "partially_paid" || reversed.PaidCents != 9000 || reversed.CreditedCents != 36000 || reversed.BalanceCents != 1000 {
		t.Fatalf("reversal after credit note=%+v", reversed)
	}
	repaid, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{
		Date: "2026-12-21", AmountCents: 1000, Method: "EFT", Reference: "FINAL-EFT", IdempotencyKey: "supplier-credit-note-final-payment-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if repaid.Status != "paid" || repaid.PaidCents != 10000 || repaid.CreditedCents != 36000 || repaid.BalanceCents != 0 {
		t.Fatalf("repaid credited invoice=%+v", repaid)
	}
	_, err = s.CreateSupplierCreditNote(invoice.ID, SupplierCreditNoteInput{
		CreditNoteNumber: "CN-AFTER-SETTLEMENT", CreditDate: "2026-12-22", SubtotalCents: 1,
		Reason: "Must not over-credit a settled invoice", IdempotencyKey: "supplier-credit-note-after-paid-001",
	})
	if err == nil || !errors.As(err, &appErr) || appErr.Code != "SUPPLIER_INVOICE_NOT_CREDITABLE" {
		t.Fatalf("settled invoice accepted a new credit note: %v", err)
	}
	if _, err := s.DB.Exec("UPDATE supplier_credit_notes SET reason='changed' WHERE id=?", repaid.CreditNotes[0].ID); err == nil {
		t.Fatal("credit note was mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM supplier_credit_notes WHERE id=?", repaid.CreditNotes[0].ID); err == nil {
		t.Fatal("credit note was deletable")
	}
	var auditCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='supplier_credit_note_created'").Scan(&auditCount); err != nil || auditCount != 2 {
		t.Fatalf("credit note audit count=%d err=%v", auditCount, err)
	}
}

func TestSupplierCreditNotePreventsVoidingAnUnpaidInvoice(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-credit-void-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	credited, err := s.CreateSupplierCreditNote(invoice.ID, SupplierCreditNoteInput{
		CreditNoteNumber: "CN-VOID-001", CreditDate: "2026-12-18", SubtotalCents: 1000, TaxCents: 150,
		Reason: "Supplier credit", IdempotencyKey: "supplier-credit-void-credit-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if credited.Status != "unpaid" || credited.CreditedCents != 1150 {
		t.Fatalf("partial credit invoice=%+v", credited)
	}
	secondInput := input
	secondInput.InvoiceNumber = "SUP-INV-SECOND"
	secondInvoice, err := s.CreateSupplierInvoice(purchase.ID, secondInput, "supplier-credit-void-invoice-002")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateSupplierCreditNote(secondInvoice.ID, SupplierCreditNoteInput{
		CreditNoteNumber: "cn-void-001", CreditDate: "2026-12-18", SubtotalCents: 1000, TaxCents: 150,
		Reason: "Duplicate case-insensitive supplier reference", IdempotencyKey: "supplier-credit-void-credit-002",
	})
	var duplicateErr *AppError
	if err == nil || !errors.As(err, &duplicateErr) || duplicateErr.Code != "SUPPLIER_CREDIT_NOTE_NUMBER_EXISTS" {
		t.Fatalf("case-insensitive duplicate credit-note number accepted: %v", err)
	}
	_, err = s.VoidSupplierInvoice(invoice.ID, "Attempt to void credited invoice")
	var appErr *AppError
	if err == nil || !errors.As(err, &appErr) || appErr.Code != "SUPPLIER_INVOICE_NOT_VOIDABLE" {
		t.Fatalf("credited invoice was voided: %v", err)
	}
}

func TestSupplierCreditNoteAuditFailureRollsBackCreditAndInvoiceBalance(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-credit-audit-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("CREATE TRIGGER fail_supplier_credit_audit BEFORE INSERT ON audit_log WHEN NEW.action='supplier_credit_note_created' BEGIN SELECT RAISE(ABORT,'injected credit audit failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateSupplierCreditNote(invoice.ID, SupplierCreditNoteInput{
		CreditNoteNumber: "CN-ROLLBACK", CreditDate: "2026-12-18", SubtotalCents: 1000, TaxCents: 150,
		Reason: "Rollback test", IdempotencyKey: "supplier-credit-audit-rollback-001",
	})
	if err == nil {
		t.Fatal("expected injected audit failure")
	}
	after, err := getSupplierInvoice(s.DB, invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.CreditedCents != 0 || after.BalanceCents != 46000 || after.Status != "unpaid" || len(after.CreditNotes) != 0 {
		t.Fatalf("failed credit note changed invoice: %+v", after)
	}
}
