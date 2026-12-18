package core

import (
	"strings"
	"sync"
	"testing"

	"jobcard/internal/domain"
)

func TestClientPaymentReversalsArePartialIdempotentAndRestoreBalance(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	lines := []domain.Line{{Description: "Repair", Qty: 1, UnitPriceCents: 20000}}
	draft, err := s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str(client.ID), Reference: str("Refund lifecycle"), Lines: Opt[[]domain.Line]{Set: true, Val: &lines}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.IssueDocument(draft.ID, s.Today())
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.AddPayment(doc.ID, PaymentInput{Date: s.Today(), AmountCents: 12000, Method: "EFT", Reference: "PAY-001", IdempotencyKey: "refund-test-payment-001"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.AddPayment(doc.ID, PaymentInput{Date: s.Today(), AmountCents: 8000, Method: "Card", Reference: "PAY-002", IdempotencyKey: "refund-test-payment-002"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "partially_paid" || second.Status != "paid" {
		t.Fatalf("invoice did not become paid: first=%s second=%s", first.Status, second.Status)
	}
	reversalInput := PaymentReversalInput{Date: s.Today(), AmountCents: 2000, Reason: "Customer returned unused component", IdempotencyKey: "refund-test-reversal-001"}
	partial, err := s.ReversePayment(doc.ID, first.Payments[0].ID, reversalInput)
	if err != nil {
		t.Fatal(err)
	}
	if partial.Status != "partially_paid" || domain.PaidSum(partial.Payments) != 18000 || partial.TotalCents-domain.PaidSum(partial.Payments) != 2000 {
		t.Fatalf("partial refund did not restore invoice balance: %+v", partial)
	}
	payment := partial.Payments[0]
	if payment.ReversedCents != 2000 || len(payment.Reversals) != 1 || payment.Reversals[0].Reason != reversalInput.Reason {
		t.Fatalf("payment reversal not attached to payment: %+v", payment)
	}
	var auditCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='client_payment_reversed' AND target=?", payment.Reversals[0].ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("payment reversal audit entries=%d, want 1", auditCount)
	}
	replay, err := s.ReversePayment(doc.ID, payment.ID, reversalInput)
	if err != nil {
		t.Fatal(err)
	}
	if domain.PaidSum(replay.Payments) != 18000 || len(replay.Payments[0].Reversals) != 1 {
		t.Fatalf("idempotent reversal replay duplicated refund: %+v", replay.Payments[0])
	}
	changed := reversalInput
	changed.AmountCents = 1000
	if _, err := s.ReversePayment(doc.ID, payment.ID, changed); err == nil {
		t.Fatal("idempotency key reuse with changed refund was accepted")
	}
	if _, err := s.ReversePayment(doc.ID, payment.ID, PaymentReversalInput{Date: s.Today(), AmountCents: 10001, Reason: "Too much", IdempotencyKey: "refund-test-over-amount"}); err == nil {
		t.Fatal("refund above remaining original payment was accepted")
	}
	if _, err := s.ReversePayment(doc.ID, payment.ID, PaymentReversalInput{Date: "2026-12-17", AmountCents: 100, Reason: "Before payment", IdempotencyKey: "refund-test-before-date"}); err == nil {
		t.Fatal("refund dated before original payment was accepted")
	}
	if _, err := s.ReversePayment(doc.ID, payment.ID, PaymentReversalInput{Date: "2026-12-19", AmountCents: 100, Reason: "Future", IdempotencyKey: "refund-test-future-date"}); err == nil {
		t.Fatal("future-dated refund was accepted")
	}
	rest, err := s.ReversePayment(doc.ID, payment.ID, PaymentReversalInput{Date: s.Today(), AmountCents: 10000, Reason: "Remaining first payment refund", IdempotencyKey: "refund-test-reversal-002"})
	if err != nil {
		t.Fatal(err)
	}
	if rest.Status != "partially_paid" || domain.PaidSum(rest.Payments) != 8000 {
		t.Fatalf("second partial refund state=%+v", rest)
	}
	full, err := s.ReversePayment(doc.ID, second.Payments[1].ID, PaymentReversalInput{Date: s.Today(), AmountCents: 8000, Reason: "Full second payment refund", IdempotencyKey: "refund-test-reversal-003"})
	if err != nil {
		t.Fatal(err)
	}
	if full.Status != "sent" || domain.PaidSum(full.Payments) != 0 || full.TotalCents-domain.PaidSum(full.Payments) != 20000 {
		t.Fatalf("full refund did not restore full invoice balance: %+v", full)
	}
	repaid, err := s.AddPayment(doc.ID, PaymentInput{Date: s.Today(), AmountCents: 20000, Method: "EFT", Reference: "REPAY-001", IdempotencyKey: "refund-test-repayment-001"})
	if err != nil {
		t.Fatal(err)
	}
	if repaid.Status != "paid" || domain.PaidSum(repaid.Payments) != 20000 {
		t.Fatalf("new payment after refunds was rejected or miscalculated: %+v", repaid)
	}
	if _, err := s.DB.Exec("UPDATE payment_reversals SET reason='tampered' WHERE id=?", replay.Payments[0].Reversals[0].ID); err == nil {
		t.Fatal("payment reversal was mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM payment_reversals WHERE id=?", replay.Payments[0].Reversals[0].ID); err == nil {
		t.Fatal("payment reversal was deletable")
	}
	if _, err := s.DB.Exec("INSERT INTO payment_reversals(id,payment_id,document_id,date,amount_cents,reason,idempotency_key,request_fingerprint,created_at) VALUES(?,?,?,?,?,?,?,?,?)", "direct-over-refund", payment.ID, doc.ID, s.Today(), 1, "Direct DB over-refund", "direct-over-refund-key", strings.Repeat("a", 64), nowISO()); err == nil {
		t.Fatal("database accepted refunds above the original payment amount")
	}
	integrity, err := s.InspectIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	if len(integrity.Findings) != 0 {
		t.Fatalf("valid payment refund lifecycle produced integrity findings: %+v", integrity.Findings)
	}
}

func TestConcurrentClientPaymentRefundRetryCreatesOneReversal(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	invoice := draft(t, s, "invoice", client.ID, 10000)
	issued, err := s.IssueDocument(invoice.ID, s.Today())
	if err != nil {
		t.Fatal(err)
	}
	paid, err := s.AddPayment(issued.ID, PaymentInput{Date: s.Today(), AmountCents: 10000, Method: "EFT", Reference: "REFUND-CONCURRENT", IdempotencyKey: "refund-concurrent-payment"})
	if err != nil {
		t.Fatal(err)
	}
	input := PaymentReversalInput{Date: s.Today(), AmountCents: 2500, Reason: "Concurrent refund retry", IdempotencyKey: "refund-concurrent-key-001"}
	start := make(chan struct{})
	errs := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := s.ReversePayment(issued.ID, paid.Payments[0].ID, input)
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent refund retry: %v", err)
		}
	}
	got, err := s.GetDocument(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Payments) != 1 || got.Payments[0].ReversedCents != 2500 || len(got.Payments[0].Reversals) != 1 || domain.PaidSum(got.Payments) != 7500 {
		t.Fatalf("concurrent retry duplicated or changed refund: %+v", got.Payments)
	}
}

func TestPaidSumSubtractsReversedPaymentAmounts(t *testing.T) {
	payments := []domain.Payment{{AmountCents: 10000, ReversedCents: 2500}, {AmountCents: 5000, ReversedCents: 5000}, {AmountCents: 3000}}
	if got := domain.PaidSum(payments); got != 10500 {
		t.Fatalf("net paid sum=%d, want 10500", got)
	}
}
