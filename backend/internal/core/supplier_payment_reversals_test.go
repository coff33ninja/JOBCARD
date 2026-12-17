package core

import (
	"errors"
	"net/http"
	"testing"
)

func TestSupplierPaymentReversalsRestoreInvoiceBalanceAndRemainAppendOnly(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-reversal-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	paid, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{
		Date: "2026-12-17", AmountCents: 46000, Method: "EFT", Reference: "FULL-EFT", IdempotencyKey: "supplier-reversal-payment-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid.Status != "paid" || paid.PaidCents != 46000 || paid.BalanceCents != 0 {
		t.Fatalf("paid invoice=%+v", paid)
	}
	payment := paid.Payments[0]

	partial, err := s.ReverseSupplierPayment(invoice.ID, payment.ID, SupplierPaymentReversalInput{
		Date: "2026-12-18", AmountCents: 6000, Reason: "Supplier refunded freight overcharge", IdempotencyKey: "supplier-reversal-partial-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if partial.Status != "partially_paid" || partial.PaidCents != 40000 || partial.BalanceCents != 6000 {
		t.Fatalf("partial reversal invoice=%+v", partial)
	}
	if len(partial.Payments) != 1 || partial.Payments[0].ReversedCents != 6000 || len(partial.Payments[0].Reversals) != 1 {
		t.Fatalf("payment reversal detail=%+v", partial.Payments)
	}
	if len(partial.Events) == 0 || partial.Events[len(partial.Events)-1].Note != "Payment reversed" {
		t.Fatalf("reversal status event was not recorded accurately: %+v", partial.Events)
	}

	retry, err := s.ReverseSupplierPayment(invoice.ID, payment.ID, SupplierPaymentReversalInput{
		Date: "2026-12-18", AmountCents: 6000, Reason: "Supplier refunded freight overcharge", IdempotencyKey: "supplier-reversal-partial-001",
	})
	if err != nil || retry.PaidCents != 40000 || len(retry.Payments[0].Reversals) != 1 {
		t.Fatalf("reversal retry=%+v err=%v", retry, err)
	}
	changed, err := s.ReverseSupplierPayment(invoice.ID, payment.ID, SupplierPaymentReversalInput{
		Date: "2026-12-18", AmountCents: 5000, Reason: "Different request", IdempotencyKey: "supplier-reversal-partial-001",
	})
	var appErr *AppError
	if err == nil || !errors.As(err, &appErr) || appErr.Code != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("changed reversal key error=%v result=%+v", err, changed)
	}

	over, err := s.ReverseSupplierPayment(invoice.ID, payment.ID, SupplierPaymentReversalInput{
		Date: "2026-12-18", AmountCents: 40001, Reason: "Too much", IdempotencyKey: "supplier-reversal-over-001",
	})
	if err == nil || !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity || appErr.Code != "SUPPLIER_PAYMENT_REVERSAL_EXCEEDS_REMAINDER" {
		t.Fatalf("excess reversal error=%v result=%+v", err, over)
	}

	unpaid, err := s.ReverseSupplierPayment(invoice.ID, payment.ID, SupplierPaymentReversalInput{
		Date: "2026-12-19", AmountCents: 40000, Reason: "Remaining payment refunded", IdempotencyKey: "supplier-reversal-final-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if unpaid.Status != "unpaid" || unpaid.PaidCents != 0 || unpaid.BalanceCents != 46000 || unpaid.Payments[0].ReversedCents != 46000 || len(unpaid.Payments[0].Reversals) != 2 {
		t.Fatalf("fully reversed invoice=%+v", unpaid)
	}
	repaid, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{
		Date: "2026-12-20", AmountCents: 46000, Method: "EFT", Reference: "REPLACEMENT-EFT", IdempotencyKey: "supplier-reversal-replacement-payment-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if repaid.Status != "paid" || repaid.PaidCents != 46000 || repaid.BalanceCents != 0 {
		t.Fatalf("repaid invoice=%+v", repaid)
	}

	if _, err := s.DB.Exec("UPDATE supplier_payment_reversals SET reason='edited' WHERE id=?", unpaid.Payments[0].Reversals[0].ID); err == nil {
		t.Fatal("reversal was mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM supplier_payment_reversals WHERE id=?", unpaid.Payments[0].Reversals[0].ID); err == nil {
		t.Fatal("reversal was deletable")
	}
	var auditCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='supplier_payment_reversed'").Scan(&auditCount); err != nil || auditCount != 2 {
		t.Fatalf("reversal audit count=%d err=%v", auditCount, err)
	}
}

func TestSupplierPaymentReversalAuditFailureRollsBackLedgerAndBalance(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-reversal-audit-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	paid, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{
		Date: "2026-12-17", AmountCents: 10000, Method: "EFT", IdempotencyKey: "supplier-reversal-audit-payment-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("CREATE TRIGGER fail_supplier_reversal_audit BEFORE INSERT ON audit_log WHEN NEW.action='supplier_payment_reversed' BEGIN SELECT RAISE(ABORT,'injected audit failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err = s.ReverseSupplierPayment(invoice.ID, paid.Payments[0].ID, SupplierPaymentReversalInput{
		Date: "2026-12-18", AmountCents: 5000, Reason: "Test rollback", IdempotencyKey: "supplier-reversal-audit-rollback-001",
	})
	if err == nil {
		t.Fatal("expected injected audit failure")
	}
	after, err := getSupplierInvoice(s.DB, invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.PaidCents != 10000 || after.BalanceCents != 36000 || after.Status != "partially_paid" || after.Payments[0].ReversedCents != 0 {
		t.Fatalf("failed reversal changed invoice state: %+v", after)
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM supplier_payment_reversals WHERE supplier_payment_id=?", paid.Payments[0].ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed reversal ledger count=%d err=%v", count, err)
	}
}
