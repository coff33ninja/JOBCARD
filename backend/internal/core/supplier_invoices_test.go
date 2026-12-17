package core

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func supplierInvoiceFixture(t *testing.T, s *Service) (Purchase, SupplierInvoiceInput) {
	t.Helper()
	purchase, _, _ := shipmentFixture(t, s)
	return purchase, SupplierInvoiceInput{
		InvoiceNumber: "SUP-INV-1001",
		InvoiceDate:   "2026-12-17",
		DueDate:       "2027-01-16",
		SubtotalCents: 40000,
		TaxCents:      6000,
		Notes:         "Supplier invoice",
	}
}

func TestSupplierInvoicePaymentLifecycleAndImmutability(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-invoice-create-001")
	if err != nil {
		t.Fatal(err)
	}
	if invoice.Status != "unpaid" || invoice.TotalCents != 46000 || invoice.BalanceCents != 46000 || len(invoice.Events) != 1 {
		t.Fatalf("created supplier invoice=%+v", invoice)
	}
	retry, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-invoice-create-001")
	if err != nil || retry.ID != invoice.ID {
		t.Fatalf("idempotent invoice retry=%+v err=%v", retry, err)
	}

	duplicate := input
	duplicate.InvoiceNumber = strings.ToLower(input.InvoiceNumber)
	if _, err := s.CreateSupplierInvoice(purchase.ID, duplicate, "supplier-invoice-create-002"); err == nil {
		t.Fatal("duplicate supplier invoice number accepted")
	} else {
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Code != "SUPPLIER_INVOICE_NUMBER_EXISTS" {
			t.Fatalf("duplicate invoice error=%v", err)
		}
	}

	payment := SupplierPaymentInput{Date: "2026-12-17", AmountCents: 10000, Method: "EFT", Reference: "EFT-001", Notes: "First payment", IdempotencyKey: "supplier-payment-partial-001"}
	partial, err := s.AddSupplierPayment(invoice.ID, payment)
	if err != nil {
		t.Fatal(err)
	}
	if partial.Status != "partially_paid" || partial.PaidCents != 10000 || partial.BalanceCents != 36000 || len(partial.Payments) != 1 || len(partial.Events) != 2 {
		t.Fatalf("partial payment state=%+v", partial)
	}
	partialRetry, err := s.AddSupplierPayment(invoice.ID, payment)
	if err != nil || len(partialRetry.Payments) != 1 {
		t.Fatalf("payment retry=%+v err=%v", partialRetry, err)
	}
	changedPayment := payment
	changedPayment.AmountCents++
	if _, err := s.AddSupplierPayment(invoice.ID, changedPayment); err == nil {
		t.Fatal("changed payment reused idempotency key")
	} else {
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("changed payment error=%v", err)
		}
	}
	overpayment := SupplierPaymentInput{Date: "2026-12-17", AmountCents: 36001, Method: "EFT", IdempotencyKey: "supplier-payment-overpay-001"}
	if _, err := s.AddSupplierPayment(invoice.ID, overpayment); err == nil {
		t.Fatal("supplier overpayment accepted")
	} else {
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity || appErr.Code != "SUPPLIER_OVERPAYMENT_REJECTED" {
			t.Fatalf("overpayment error=%v", err)
		}
	}
	finalPayment := SupplierPaymentInput{Date: "2026-12-18", AmountCents: 36000, Method: "Card", Reference: "CARD-002", IdempotencyKey: "supplier-payment-final-001"}
	paid, err := s.AddSupplierPayment(invoice.ID, finalPayment)
	if err != nil {
		t.Fatal(err)
	}
	if paid.Status != "paid" || paid.PaidCents != 46000 || paid.BalanceCents != 0 || len(paid.Payments) != 2 || len(paid.Events) != 3 {
		t.Fatalf("paid supplier invoice=%+v", paid)
	}
	if _, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{Date: "2026-12-18", AmountCents: 1, Method: "EFT", IdempotencyKey: "supplier-payment-extra-001"}); err == nil {
		t.Fatal("payment accepted after invoice was paid")
	}
	if _, err := s.VoidSupplierInvoice(invoice.ID, "mistake"); err == nil {
		t.Fatal("paid supplier invoice was voided")
	}

	listed, err := s.ListPurchaseSupplierInvoices(purchase.ID)
	if err != nil || len(listed) != 1 || listed[0].ID != invoice.ID {
		t.Fatalf("purchase invoice list=%+v err=%v", listed, err)
	}
	supplierInvoices, err := s.ListSupplierInvoices(invoice.SupplierID)
	if err != nil || len(supplierInvoices) != 1 || supplierInvoices[0].PaidCents != 46000 {
		t.Fatalf("supplier invoice list=%+v err=%v", supplierInvoices, err)
	}

	if _, err := s.DB.Exec("UPDATE supplier_invoices SET total_cents=1 WHERE id=?", invoice.ID); err == nil {
		t.Fatal("supplier invoice totals were mutable")
	}
	if _, err := s.DB.Exec("UPDATE supplier_payments SET amount_cents=1 WHERE supplier_invoice_id=?", invoice.ID); err == nil {
		t.Fatal("supplier payment ledger was mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM supplier_payments WHERE supplier_invoice_id=?", invoice.ID); err == nil {
		t.Fatal("supplier payment ledger allowed deletion")
	}
}

func TestSupplierInvoiceVoidAndAuditRollback(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	if _, err := s.DB.Exec("CREATE TRIGGER fail_supplier_invoice_audit BEFORE INSERT ON audit_log WHEN NEW.action='supplier_invoice_created' BEGIN SELECT RAISE(ABORT,'injected invoice audit failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-invoice-audit-fail-001"); err == nil {
		t.Fatal("expected invoice audit failure")
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM supplier_invoices").Scan(&count); err != nil || count != 0 {
		t.Fatalf("invoice persisted after audit rollback: count=%d err=%v", count, err)
	}
	if _, err := s.DB.Exec("DROP TRIGGER fail_supplier_invoice_audit"); err != nil {
		t.Fatal(err)
	}
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-invoice-void-001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.VoidSupplierInvoice(invoice.ID, "Duplicate invoice entry"); err != nil {
		t.Fatal(err)
	}
	voided, err := getSupplierInvoice(s.DB, invoice.ID)
	if err != nil || voided.Status != "voided" || voided.VoidReason != "Duplicate invoice entry" || len(voided.Events) != 2 || voided.Events[1].Note != "Duplicate invoice entry" {
		t.Fatalf("voided invoice=%+v err=%v", voided, err)
	}
	retryVoid, err := s.VoidSupplierInvoice(invoice.ID, "Duplicate invoice entry")
	if err != nil || retryVoid.VoidReason != voided.VoidReason || len(retryVoid.Events) != 2 {
		t.Fatalf("idempotent void retry=%+v err=%v", retryVoid, err)
	}
	if _, err := s.VoidSupplierInvoice(invoice.ID, "Different reason"); err == nil {
		t.Fatal("voided invoice accepted a changed reason")
	}
	if _, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{Date: "2026-12-17", AmountCents: 100, Method: "EFT", IdempotencyKey: "supplier-payment-voided-001"}); err == nil {
		t.Fatal("payment accepted for voided invoice")
	} else {
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Code != "SUPPLIER_INVOICE_VOIDED" {
			t.Fatalf("voided invoice payment error=%v", err)
		}
	}
}

func TestSupplierPaymentAuditFailureRollsBackPaymentAndInvoiceStatus(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-invoice-payment-rollback-001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("CREATE TRIGGER fail_supplier_payment_audit BEFORE INSERT ON audit_log WHEN NEW.action='supplier_payment_recorded' BEGIN SELECT RAISE(ABORT,'injected payment audit failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err = s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{Date: "2026-12-17", AmountCents: 5000, Method: "EFT", IdempotencyKey: "supplier-payment-audit-fail-001"})
	if err == nil {
		t.Fatal("expected payment audit failure")
	}
	after, err := getSupplierInvoice(s.DB, invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != "unpaid" || after.PaidCents != 0 || after.BalanceCents != 46000 || len(after.Payments) != 0 || len(after.Events) != 1 {
		t.Fatalf("supplier payment partially committed: %+v", after)
	}
}

func TestSupplierInvoiceConcurrentIdempotentCreate(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	const workers = 12
	type result struct {
		value SupplierInvoice
		err   error
	}
	results := make(chan result, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			value, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-invoice-concurrent-001")
			results <- result{value: value, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var id string
	for got := range results {
		if got.err != nil {
			t.Fatalf("concurrent invoice create: %v", got.err)
		}
		if id == "" {
			id = got.value.ID
		}
		if got.value.ID != id {
			t.Fatalf("concurrent retries created %s and %s", id, got.value.ID)
		}
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM supplier_invoices WHERE purchase_id=?", purchase.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("supplier invoices=%d want 1", count)
	}
}

func TestSupplierPaymentsConcurrentCannotOverpayInvoice(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-invoice-concurrent-pay-001")
	if err != nil {
		t.Fatal(err)
	}
	const workers = 2
	results := make(chan error, workers)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		go func(i int) {
			<-start
			_, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{
				Date: "2026-12-17", AmountCents: 30000, Method: "EFT", Reference: fmt.Sprintf("CONCURRENT-%d", i),
				IdempotencyKey: fmt.Sprintf("supplier-concurrent-payment-%03d", i),
			})
			results <- err
		}(i)
	}
	close(start)
	var success, rejected int
	for i := 0; i < workers; i++ {
		err := <-results
		if err == nil {
			success++
			continue
		}
		var appErr *AppError
		if errors.As(err, &appErr) && appErr.Code == "SUPPLIER_OVERPAYMENT_REJECTED" {
			rejected++
			continue
		}
		t.Fatalf("unexpected concurrent payment error: %v", err)
	}
	if success != 1 || rejected != 1 {
		t.Fatalf("concurrent payment results success=%d rejected=%d", success, rejected)
	}
	after, err := getSupplierInvoice(s.DB, invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.PaidCents != 30000 || after.BalanceCents != 16000 {
		t.Fatalf("concurrent payments overpaid invoice: %+v", after)
	}
}
