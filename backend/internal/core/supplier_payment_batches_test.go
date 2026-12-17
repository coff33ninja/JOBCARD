package core

import (
	"errors"
	"net/http"
	"testing"
)

func createBatchTestInvoices(t *testing.T, s *Service) (Purchase, SupplierInvoice, SupplierInvoice) {
	t.Helper()
	purchase, input := supplierInvoiceFixture(t, s)
	input.InvoiceNumber = "BATCH-INV-001"
	first, err := s.CreateSupplierInvoice(purchase.ID, input, "batch-test-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	input.InvoiceNumber = "BATCH-INV-002"
	second, err := s.CreateSupplierInvoice(purchase.ID, input, "batch-test-invoice-002")
	if err != nil {
		t.Fatal(err)
	}
	return purchase, first, second
}

func TestSupplierPaymentBatchAllocatesAcrossInvoicesAndSupportsReversal(t *testing.T) {
	s := newTestService(t)
	_, first, second := createBatchTestInvoices(t, s)
	input := SupplierPaymentBatchInput{
		Date: "2026-12-18", Method: "EFT", Reference: "BANK-REM-001", Notes: "One bank transfer for two invoices",
		Allocations: []SupplierPaymentBatchAllocationInput{
			{SupplierInvoiceID: first.ID, AmountCents: 15000},
			{SupplierInvoiceID: second.ID, AmountCents: 31000},
		},
		IdempotencyKey: "supplier-batch-create-001",
	}
	batch, err := s.CreateSupplierPaymentBatch(first.SupplierID, input)
	if err != nil {
		t.Fatal(err)
	}
	if batch.Status != "posted" || batch.TotalAmountCents != 46000 || len(batch.Allocations) != 2 {
		t.Fatalf("supplier payment batch=%+v", batch)
	}
	if batch.Allocations[0].InvoiceNumber != "BATCH-INV-001" || batch.Allocations[1].InvoiceNumber != "BATCH-INV-002" {
		t.Fatalf("batch allocations=%+v", batch.Allocations)
	}
	updatedFirst, err := getSupplierInvoice(s.DB, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	updatedSecond, err := getSupplierInvoice(s.DB, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updatedFirst.PaidCents != 15000 || updatedFirst.BalanceCents != 31000 || updatedFirst.Status != "partially_paid" ||
		updatedSecond.PaidCents != 31000 || updatedSecond.BalanceCents != 15000 || updatedSecond.Status != "partially_paid" {
		t.Fatalf("invoice balances after allocation: first=%+v second=%+v", updatedFirst, updatedSecond)
	}
	payment := updatedFirst.Payments[0]
	if payment.PaymentBatchID != batch.ID || payment.PaymentBatchReference != "BANK-REM-001" {
		t.Fatalf("payment batch metadata=%+v", payment)
	}
	retry, err := s.CreateSupplierPaymentBatch(first.SupplierID, input)
	if err != nil || retry.ID != batch.ID {
		t.Fatalf("batch retry=%+v err=%v", retry, err)
	}
	changed := input
	changed.Allocations = append([]SupplierPaymentBatchAllocationInput(nil), input.Allocations...)
	changed.Allocations[0].AmountCents++
	if _, err := s.CreateSupplierPaymentBatch(first.SupplierID, changed); err == nil {
		t.Fatal("changed batch payload reused idempotency key")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("changed batch error=%v", err)
		}
	}
	listed, err := s.ListSupplierPaymentBatches(first.SupplierID)
	if err != nil || len(listed) != 1 || listed[0].ID != batch.ID {
		t.Fatalf("batch list=%+v err=%v", listed, err)
	}

	_, err = s.ReverseSupplierPayment(first.ID, payment.ID, SupplierPaymentReversalInput{
		Date: "2026-12-19", AmountCents: 5000, Reason: "Partial bank allocation reversal", IdempotencyKey: "batch-reversal-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	reversed, err := getSupplierInvoice(s.DB, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reversed.PaidCents != 10000 || reversed.BalanceCents != 36000 || reversed.Status != "partially_paid" {
		t.Fatalf("reversed allocated invoice=%+v", reversed)
	}
	postedBatch, err := getSupplierPaymentBatch(s.DB, batch.ID)
	if err != nil || postedBatch.Status != "posted" || postedBatch.TotalAmountCents != 46000 {
		t.Fatalf("original payment batch changed after child reversal: %+v err=%v", postedBatch, err)
	}
	if _, err := s.DB.Exec("UPDATE supplier_payment_batches SET reference='tampered' WHERE id=?", batch.ID); err == nil {
		t.Fatal("payment batch was mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM supplier_payment_batches WHERE id=?", batch.ID); err == nil {
		t.Fatal("payment batch could be deleted")
	}
	if _, err := s.DB.Exec("UPDATE supplier_payment_allocations SET amount_cents=1 WHERE payment_batch_id=?", batch.ID); err == nil {
		t.Fatal("payment allocations were mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM supplier_payment_allocations WHERE payment_batch_id=?", batch.ID); err == nil {
		t.Fatal("payment allocations could be deleted")
	}
}

func TestSupplierPaymentBatchRejectsInvalidAllocations(t *testing.T) {
	s := newTestService(t)
	_, first, second := createBatchTestInvoices(t, s)
	base := SupplierPaymentBatchInput{Date: "2026-12-18", Method: "EFT", Allocations: []SupplierPaymentBatchAllocationInput{
		{SupplierInvoiceID: first.ID, AmountCents: 10000}, {SupplierInvoiceID: second.ID, AmountCents: 10000},
	}, IdempotencyKey: "supplier-batch-invalid-001"}
	duplicate := base
	duplicate.Allocations = []SupplierPaymentBatchAllocationInput{{SupplierInvoiceID: first.ID, AmountCents: 10000}, {SupplierInvoiceID: first.ID, AmountCents: 10000}}
	if _, err := s.CreateSupplierPaymentBatch(first.SupplierID, duplicate); err == nil {
		t.Fatal("duplicate invoice allocation accepted")
	}
	over := base
	over.Allocations = []SupplierPaymentBatchAllocationInput{{SupplierInvoiceID: first.ID, AmountCents: 47000}, {SupplierInvoiceID: second.ID, AmountCents: 10000}}
	if _, err := s.CreateSupplierPaymentBatch(first.SupplierID, over); err == nil {
		t.Fatal("allocation above invoice balance accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != http.StatusUnprocessableEntity || ae.Code != "SUPPLIER_OVERPAYMENT_REJECTED" {
			t.Fatalf("over-allocation error=%v", err)
		}
	}
	if _, err := s.CreateSupplierPaymentBatch("unknown-supplier", base); err == nil {
		t.Fatal("unknown supplier accepted")
	}
	otherSupplier, err := s.CreateSupplier(SupplierInput{Name: "Different Batch Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	otherPurchase, err := s.CreatePurchase(PurchaseInput{SupplierID: otherSupplier.ID, OrderDate: "2026-12-18", Lines: []PurchaseLineInput{{Description: "Other item", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10}}}, "other-batch-purchase")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SetPurchaseStatus(otherPurchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}
	otherInput := SupplierInvoiceInput{InvoiceNumber: "OTHER-BATCH-001", InvoiceDate: "2026-12-18", DueDate: "2027-01-17", SubtotalCents: 10000, TaxCents: 1500}
	other, err := s.CreateSupplierInvoice(otherPurchase.ID, otherInput, "other-batch-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	mismatch := base
	mismatch.Allocations = []SupplierPaymentBatchAllocationInput{{SupplierInvoiceID: first.ID, AmountCents: 10000}, {SupplierInvoiceID: other.ID, AmountCents: 10000}}
	if _, err := s.CreateSupplierPaymentBatch(first.SupplierID, mismatch); err == nil {
		t.Fatal("cross-supplier invoice allocation accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Code != "SUPPLIER_PAYMENT_INVOICE_MISMATCH" {
			t.Fatalf("supplier mismatch error=%v", err)
		}
	}
	var batches, payments, allocations int
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM supplier_payment_batches").Scan(&batches)
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM supplier_payments").Scan(&payments)
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM supplier_payment_allocations").Scan(&allocations)
	if batches != 0 || payments != 0 || allocations != 0 {
		t.Fatalf("failed allocations persisted: batches=%d payments=%d allocations=%d", batches, payments, allocations)
	}
}

func TestSupplierPaymentBatchAuditFailureRollsBackAllInvoices(t *testing.T) {
	s := newTestService(t)
	_, first, second := createBatchTestInvoices(t, s)
	if _, err := s.DB.Exec("CREATE TRIGGER fail_supplier_payment_batch_audit BEFORE INSERT ON audit_log WHEN NEW.action='supplier_payment_batch_recorded' BEGIN SELECT RAISE(ABORT,'injected batch audit failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreateSupplierPaymentBatch(first.SupplierID, SupplierPaymentBatchInput{
		Date: "2026-12-18", Method: "EFT", Allocations: []SupplierPaymentBatchAllocationInput{
			{SupplierInvoiceID: first.ID, AmountCents: 10000}, {SupplierInvoiceID: second.ID, AmountCents: 20000},
		}, IdempotencyKey: "supplier-batch-audit-fail-001",
	})
	if err == nil {
		t.Fatal("expected batch audit failure")
	}
	var batches, payments, allocations int
	for query, dest := range map[string]*int{
		"SELECT COUNT(*) FROM supplier_payment_batches":     &batches,
		"SELECT COUNT(*) FROM supplier_payments":            &payments,
		"SELECT COUNT(*) FROM supplier_payment_allocations": &allocations,
	} {
		if err := s.DB.QueryRow(query).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	if batches != 0 || payments != 0 || allocations != 0 {
		t.Fatalf("partial batch survived audit rollback: batches=%d payments=%d allocations=%d", batches, payments, allocations)
	}
	for _, id := range []string{first.ID, second.ID} {
		value, err := getSupplierInvoice(s.DB, id)
		if err != nil {
			t.Fatal(err)
		}
		if value.PaidCents != 0 || value.BalanceCents != value.TotalCents || value.Status != "unpaid" || len(value.Payments) != 0 {
			t.Fatalf("invoice %s partially paid after rollback: %+v", id, value)
		}
	}
}
