package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestSQLiteFullRollsBackPaymentAndInvoiceUpdateAndRecovers(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	invoice := draft(t, s, "invoice", client.ID, 2500)
	if _, err := s.IssueDocument(invoice.ID, "2026-11-08"); err != nil {
		t.Fatal(err)
	}

	// Force a storage-full error during the invoice UPDATE, after AddPayment
	// has already inserted its payment row inside the same transaction.
	if _, err := s.DB.Exec(`
CREATE TRIGGER test_force_sqlite_full_on_document_update
BEFORE UPDATE ON documents
BEGIN
  INSERT INTO audit_log(ts,source,action,target,detail)
  VALUES('2026-11-08T12:00:00Z','test','force_full','',randomblob(2097152));
END`); err != nil {
		t.Fatal(err)
	}

	var pageCount int
	if err := s.DB.QueryRow("PRAGMA page_count").Scan(&pageCount); err != nil {
		t.Fatal(err)
	}
	var maxPageCount int
	if err := s.DB.QueryRow(fmt.Sprintf("PRAGMA max_page_count = %d", pageCount+1)).Scan(&maxPageCount); err != nil {
		t.Fatalf("set isolated SQLite page limit: %v", err)
	}
	if maxPageCount <= 0 || maxPageCount > pageCount+1 {
		t.Fatalf("SQLite max_page_count = %d, current pages = %d", maxPageCount, pageCount)
	}

	_, err := s.AddPayment(invoice.ID, PaymentInput{
		Date: "2026-11-08", AmountCents: 500, Method: "EFT", Reference: "DISK-FULL-ROLLBACK",
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "full") {
		t.Fatalf("AddPayment error = %v, want SQLite storage-full failure", err)
	}

	var paymentCount, auditCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM payments WHERE document_id=?", invoice.ID).Scan(&paymentCount); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='force_full'").Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if paymentCount != 0 || auditCount != 0 {
		t.Fatalf("disk-full transaction left partial writes: payments=%d trigger_audit=%d", paymentCount, auditCount)
	}
	afterFailure, err := s.GetDocument(invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterFailure.Status != "sent" || len(afterFailure.Payments) != 0 || afterFailure.TotalCents != 2500 {
		t.Fatalf("invoice changed after disk-full rollback: %+v", afterFailure)
	}

	// Restore the normal SQLite limit and remove the test-only failure trigger.
	if err := s.DB.QueryRow("PRAGMA max_page_count = 0").Scan(&maxPageCount); err != nil {
		t.Fatalf("restore SQLite page limit: %v", err)
	}
	if _, err := s.DB.Exec("DROP TRIGGER test_force_sqlite_full_on_document_update"); err != nil {
		t.Fatal(err)
	}

	recovered, err := s.AddPayment(invoice.ID, PaymentInput{
		Date: "2026-11-08", AmountCents: 500, Method: "EFT", Reference: "AFTER-DISK-FULL",
	})
	if err != nil {
		t.Fatalf("database did not recover after storage limit was removed: %v", err)
	}
	if recovered.Status != "partially_paid" || len(recovered.Payments) != 1 || recovered.Payments[0].Reference != "AFTER-DISK-FULL" {
		t.Fatalf("recovered payment was not committed correctly: %+v", recovered)
	}
}
