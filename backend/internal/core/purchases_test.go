package core

import (
	"errors"
	"sync"
	"testing"
)

func TestPurchaseOrderLifecycleAndIdempotency(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Parts Warehouse", PaymentTermsDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	input := PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", ExpectedDate: ptrString("2026-12-20"), Lines: []PurchaseLineInput{
		{Description: "1TB SSD", Quantity: 2, UnitCostCents: 89909, MarkupPercent: 10},
		{Description: "Laptop battery", Quantity: 1, UnitCostCents: 118182, MarkupPercent: 9},
	}}
	first, err := s.CreatePurchase(input, "purchase-retry-001")
	if err != nil {
		t.Fatal(err)
	}
	if first.Reference != "PO-2026-001" || first.Status != "draft" || first.SupplierName != supplier.Name || len(first.Lines) != 2 || first.TotalCents != 298000 {
		t.Fatalf("unexpected purchase: %+v", first)
	}
	retry, err := s.CreatePurchase(input, "purchase-retry-001")
	if err != nil || retry.ID != first.ID {
		t.Fatalf("idempotent retry=%+v err=%v", retry, err)
	}
	changed := input
	changed.Notes = "different payload"
	if _, err := s.CreatePurchase(changed, "purchase-retry-001"); err == nil {
		t.Fatal("changed payload reused an idempotency key")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("changed retry error=%v", err)
		}
	}

	updated, err := s.UpdatePurchase(first.ID, PurchaseUpdateInput{SupplierInvoiceNumber: "SUP-INV-991", ExpectedDate: ptrString("2026-12-22"), Notes: "Awaiting dispatch"})
	if err != nil || updated.SupplierInvoiceNumber != "SUP-INV-991" || updated.Notes != "Awaiting dispatch" {
		t.Fatalf("update=%+v err=%v", updated, err)
	}
	updatedRetry, err := s.UpdatePurchase(first.ID, PurchaseUpdateInput{SupplierInvoiceNumber: "SUP-INV-991", ExpectedDate: ptrString("2026-12-22"), Notes: "Awaiting dispatch"})
	if err != nil || updatedRetry.UpdatedAt != updated.UpdatedAt {
		t.Fatalf("identical purchase update changed timestamp: first=%+v retry=%+v err=%v", updated, updatedRetry, err)
	}
	var purchaseUpdates int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE target=? AND action='purchase_updated'", first.ID).Scan(&purchaseUpdates); err != nil {
		t.Fatal(err)
	}
	if purchaseUpdates != 1 {
		t.Fatalf("purchase update audit rows=%d, want 1", purchaseUpdates)
	}
	lineUpdate := input.Lines[0]
	lineUpdate.Description = "1TB NVMe SSD"
	lineUpdated, err := s.UpdatePurchaseLine(first.ID, first.Lines[0].ID, lineUpdate)
	if err != nil {
		t.Fatal(err)
	}
	lineUpdatedRetry, err := s.UpdatePurchaseLine(first.ID, first.Lines[0].ID, lineUpdate)
	if err != nil || lineUpdatedRetry.UpdatedAt != lineUpdated.UpdatedAt {
		t.Fatalf("identical purchase-line update changed timestamp: first=%+v retry=%+v err=%v", lineUpdated, lineUpdatedRetry, err)
	}
	var lineUpdates int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE target=? AND action='purchase_line_updated'", first.Lines[0].ID).Scan(&lineUpdates); err != nil {
		t.Fatal(err)
	}
	if lineUpdates != 1 {
		t.Fatalf("purchase-line update audit rows=%d, want 1", lineUpdates)
	}
	ordered, err := s.SetPurchaseStatus(first.ID, "ordered")
	if err != nil || ordered.Status != "ordered" {
		t.Fatalf("order status=%+v err=%v", ordered, err)
	}
	if _, err := s.UpdatePurchase(first.ID, PurchaseUpdateInput{Notes: "not allowed"}); err == nil {
		t.Fatal("ordered purchase was editable")
	}
	cancelled, err := s.SetPurchaseStatus(first.ID, "cancelled")
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancel=%+v err=%v", cancelled, err)
	}
	if _, err := s.SetPurchaseStatus(first.ID, "ordered"); err == nil {
		t.Fatal("cancelled purchase was reopened")
	}

	second, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-18", Lines: []PurchaseLineInput{{Description: "USB-C charger", Quantity: 1, UnitCostCents: 5000, MarkupPercent: 8}}}, "")
	if err != nil || second.Reference != "PO-2026-002" {
		t.Fatalf("second purchase=%+v err=%v", second, err)
	}
	list, err := s.ListPurchases(PurchaseFilter{SupplierID: supplier.ID, Status: "draft", From: "2026-12-18", To: "2026-12-18"})
	if err != nil || len(list) != 1 || list[0].ID != second.ID {
		t.Fatalf("filtered purchases=%+v err=%v", list, err)
	}
}

func TestPurchaseOrderRejectsInvalidSupplierAndInput(t *testing.T) {
	s := newTestService(t)
	valid := PurchaseInput{SupplierID: "missing", OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "SSD", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10}}}
	if _, err := s.CreatePurchase(valid, ""); err == nil {
		t.Fatal("unknown supplier accepted")
	}
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Archived supplier"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSupplierArchived(supplier.ID, true); err != nil {
		t.Fatal(err)
	}
	valid.SupplierID = supplier.ID
	if _, err := s.CreatePurchase(valid, ""); err == nil {
		t.Fatal("archived supplier accepted")
	}
	valid.SupplierID = "some-id"
	valid.ExpectedDate = ptrString("2026-12-16")
	if err := validatePurchaseInput(normalizePurchaseInput(valid)); err == nil {
		t.Fatal("expected date before order date accepted")
	}
	valid.ExpectedDate = nil
	valid.Lines[0].Quantity = 0
	if err := validatePurchaseInput(normalizePurchaseInput(valid)); err == nil {
		t.Fatal("zero quantity accepted")
	}
}

func TestPurchaseCreationRollsBackWhenAuditFails(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Audit supplier"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_purchase_audit BEFORE INSERT ON audit_log WHEN NEW.action='purchase_created' BEGIN SELECT RAISE(ABORT,'injected audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "SSD", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10}}}, "")
	if err == nil {
		t.Fatal("injected audit failure did not fail purchase creation")
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchases").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("purchase survived audit rollback: %d", count)
	}

}

func ptrString(value string) *string { return &value }

func TestPurchaseCreationConcurrentIdempotentRetries(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Concurrent supplier"})
	if err != nil {
		t.Fatal(err)
	}
	input := PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "SSD", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10}}}
	const workers = 12
	var wg sync.WaitGroup
	results := make(chan Purchase, workers)
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			value, err := s.CreatePurchase(input, "purchase-concurrent-001")
			if err != nil {
				errs <- err
				return
			}
			results <- value
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Errorf("concurrent idempotent create: %v", err)
	}
	var id string
	count := 0
	for value := range results {
		count++
		if id == "" {
			id = value.ID
		} else if value.ID != id {
			t.Errorf("retry returned different IDs: %s and %s", id, value.ID)
		}
	}
	if count != workers {
		t.Fatalf("successful retries=%d, want %d", count, workers)
	}
	var stored int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchases").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 1 {
		t.Fatalf("concurrent requests created %d purchases", stored)
	}
}

func TestPurchaseDatabaseGuardsProtectOrderedRecords(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Guarded supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "SSD", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseStatus(purchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}
	lineID := purchase.Lines[0].ID
	if _, err := s.DB.Exec("UPDATE purchase_lines SET description='tampered' WHERE id=?", lineID); err == nil {
		t.Fatal("ordered purchase line update bypassed database guard")
	}
	if _, err := s.DB.Exec("DELETE FROM purchase_lines WHERE id=?", lineID); err == nil {
		t.Fatal("ordered purchase line delete bypassed database guard")
	}
	if _, err := s.DB.Exec("INSERT INTO purchase_lines(id,purchase_id,description,quantity_ordered,unit_cost_cents,markup_percent) VALUES('extra',?,'extra',1,100,10)", purchase.ID); err == nil {
		t.Fatal("line insert into ordered purchase bypassed database guard")
	}
	if _, err := s.DB.Exec("UPDATE purchases SET status='draft' WHERE id=?", purchase.ID); err == nil {
		t.Fatal("ordered purchase was reopened by direct SQL")
	}
}

func TestPurchaseLineAdditionIdempotencyAndTombstone(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Purchase line retry supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "Initial", Quantity: 1, UnitCostCents: 1000, MarkupPercent: 8}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	input := PurchaseLineInput{Description: "USB-C adapter", Quantity: 2, UnitCostCents: 2500, MarkupPercent: 9, WeightGrams: 80, Notes: "Retry-safe line"}
	first, err := s.AddPurchaseLine(purchase.ID, input, "purchase-line-retry-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Lines) != 2 {
		t.Fatalf("first line count=%d", len(first.Lines))
	}
	lineID := first.Lines[1].ID
	retry, err := s.AddPurchaseLine(purchase.ID, input, "purchase-line-retry-001")
	if err != nil || len(retry.Lines) != 2 || retry.Lines[1].ID != lineID {
		t.Fatalf("retry=%+v err=%v", retry, err)
	}
	var audits, records int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='purchase_line_added' AND target=?", purchase.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM append_operation_idempotency WHERE operation='purchase_line_add' AND idempotency_key='purchase-line-retry-001'").Scan(&records); err != nil {
		t.Fatal(err)
	}
	if audits != 1 || records != 1 {
		t.Fatalf("audit/ledger counts=%d/%d", audits, records)
	}
	changed := input
	changed.Quantity = 3
	if _, err := s.AddPurchaseLine(purchase.ID, changed, "purchase-line-retry-001"); err == nil {
		t.Fatal("changed payload reused key")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != 409 || ae.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("changed payload error=%v", err)
		}
	}
	if _, err := s.DeletePurchaseLine(purchase.ID, lineID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPurchaseLine(purchase.ID, input, "purchase-line-retry-001"); err == nil {
		t.Fatal("deleted target retry accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != 409 || ae.Code != "IDEMPOTENCY_TARGET_DELETED" {
			t.Fatalf("deleted target error=%v", err)
		}
	}
	if _, err := s.AddPurchaseLine(purchase.ID, input, " bad-key "); err == nil {
		t.Fatal("invalid idempotency key accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != 400 {
			t.Fatalf("invalid key error=%v", err)
		}
	}
}

func TestPurchaseLineIdempotencyLedgerFailureRollsBackLineAndAudit(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Purchase line rollback supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "Initial", Quantity: 1, UnitCostCents: 1000, MarkupPercent: 8}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("CREATE TRIGGER fail_purchase_line_retry BEFORE INSERT ON append_operation_idempotency WHEN NEW.operation='purchase_line_add' BEGIN SELECT RAISE(ABORT,'injected ledger failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err = s.AddPurchaseLine(purchase.ID, PurchaseLineInput{Description: "Rollback", Quantity: 1, UnitCostCents: 1000, MarkupPercent: 8}, "purchase-line-rollback-001")
	if err == nil {
		t.Fatal("injected ledger failure did not fail")
	}
	var lines, audits int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_lines WHERE purchase_id=?", purchase.ID).Scan(&lines); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='purchase_line_added' AND target=?", purchase.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if lines != 1 || audits != 0 {
		t.Fatalf("rollback left lines/audits=%d/%d", lines, audits)
	}
}

func TestPurchaseLineAdditionConcurrentRetriesCreateOneLine(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Concurrent line supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-19", Lines: []PurchaseLineInput{{Description: "Initial", Quantity: 1, UnitCostCents: 1000, MarkupPercent: 8}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	input := PurchaseLineInput{Description: "Concurrent retry line", Quantity: 2, UnitCostCents: 2500, MarkupPercent: 9, Notes: "same request"}
	const workers = 12
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	ids := make(chan string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			value, callErr := s.AddPurchaseLine(purchase.ID, input, "purchase-line-concurrent-001")
			if callErr != nil {
				errs <- callErr
				return
			}
			if len(value.Lines) != 2 {
				errs <- errors.New("concurrent retry returned duplicate or missing lines")
				return
			}
			ids <- value.Lines[1].ID
		}()
	}
	wg.Wait()
	close(errs)
	close(ids)
	for callErr := range errs {
		t.Error(callErr)
	}
	first := ""
	for id := range ids {
		if first == "" {
			first = id
		} else if first != id {
			t.Errorf("concurrent retry IDs differ: %s and %s", first, id)
		}
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_lines WHERE purchase_id=?", purchase.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("purchase line count=%d, want 2", count)
	}
}
