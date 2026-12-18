package core

import (
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"jobcard/internal/domain"
)

func TestStockIntakeCourierAllocationAndClientAssignment(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)

	_, err := s.CreateStockIntake(StockIntakeInput{
		Source:           "purchase",
		Supplier:         "Parts Shop",
		Couriered:        true,
		CourierCostCents: 1000,
		Items: []StockIntakeLineInput{
			{Description: "SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 10},
			{Description: "RAM", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 8},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	items, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].CourierAllocatedCents+items[1].CourierAllocatedCents != 1000 {
		t.Fatalf("courier fee was not fully allocated: %+v", items)
	}
	ssd := items[0]
	if ssd.Description != "SSD" || ssd.CourierAllocatedCents != 667 {
		t.Fatalf("courier fee should be split by item cost: %+v", ssd)
	}

	first, err := s.AllocateStock(ssd.ID, client.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if first.Document.Type != "invoice" || first.Document.Status != "draft" || first.QuantityAssigned != 1 {
		t.Fatalf("unexpected stock invoice: %+v", first)
	}
	if got := first.Document.Lines[0].UnitPriceCents; got != 11367 {
		t.Fatalf("expected all-in price with 10%% markup, got %d cents", got)
	}
	if first.Item.QuantityAvailable != 1 {
		t.Fatalf("expected one SSD left in inventory, got %d", first.Item.QuantityAvailable)
	}

	second, err := s.AllocateStock(ssd.ID, client.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if second.Document.ID != first.Document.ID || len(second.Document.Lines) != 2 {
		t.Fatalf("stock allocations should accumulate in one client draft invoice: %+v", second.Document)
	}
	if got := second.Document.Lines[1].UnitPriceCents; got != 11366 {
		t.Fatalf("expected remaining courier cents to be included, got %d cents", got)
	}
}

func TestStockAllocationRejectsExcessQuantityWithoutChangingInventory(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items: []StockIntakeLineInput{
			{Description: "Keyboard", Quantity: 2, UnitCostCents: 5000, MarkupPercent: 9},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.AllocateStock(items[0].ID, client.ID, 3)
	wantStatus(t, err, 409, "INSUFFICIENT_STOCK")

	inventory, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if inventory[0].QuantityAvailable != 2 {
		t.Fatalf("failed allocation changed inventory: %+v", inventory[0])
	}
	docs, err := s.AllDocuments()
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 0 {
		t.Fatalf("failed allocation created a document: %+v", docs)
	}
}

func TestStockIntakeValidatesMarkupAndSupportsExistingStock(t *testing.T) {
	s := newTestService(t)

	_, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items: []StockIntakeLineInput{
			{Description: "Mouse", Quantity: 1, UnitCostCents: 1000, MarkupPercent: 11},
		},
	})
	wantStatus(t, err, 400, "VALIDATION_FAILED")

	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items: []StockIntakeLineInput{
			{Description: "Mouse", Quantity: 1, UnitCostCents: 1000, MarkupPercent: 8},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if items[0].Source != "on_hand" || items[0].Couriered || items[0].Supplier != "" {
		t.Fatalf("unexpected existing-stock entry: %+v", items[0])
	}
	if items[0].CourierAllocatedCents != 0 {
		t.Fatalf("existing stock should not have a courier allocation: %+v", items[0])
	}
}

func TestStockInvoiceUsesFinalPriceOnly(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source:   "purchase",
		Supplier: "Parts Shop",
		Items: []StockIntakeLineInput{
			{Description: "Network adapter", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 8},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := s.AllocateStock(items[0].ID, client.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Document.Lines) != 1 || result.Document.Lines[0].Description != "Network adapter" {
		t.Fatalf("invoice should show the item, not internal cost details: %+v", result.Document.Lines)
	}
	if result.Document.Lines[0].UnitPriceCents != domain.Round(10000*1.08) {
		t.Fatalf("unexpected all-in price: %+v", result.Document.Lines[0])
	}
}

func TestStockAllocatedInvoiceCannotLoseItsLinkedCharges(t *testing.T) {
	s := newTestService(t)
	client, otherClient := mustClient(t, s), mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items:  []StockIntakeLineInput{{Description: "SSD", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 9}},
	})
	if err != nil {
		t.Fatal(err)
	}
	allocation, err := s.AllocateStock(items[0].ID, client.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	invoiceID := allocation.Document.ID
	emptyLines := []domain.Line{}
	_, err = s.UpdateDraft(invoiceID, DraftInput{Lines: Opt[[]domain.Line]{Set: true, Val: &emptyLines}})
	wantStatus(t, err, 409, "STOCK_ALLOCATIONS_ATTACHED")
	_, err = s.UpdateDraft(invoiceID, DraftInput{ClientID: str(otherClient.ID)})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.ArchiveDraft(invoiceID)
	wantStatus(t, err, 409, "STOCK_ALLOCATIONS_ATTACHED")
	_, err = s.DeleteDraft(invoiceID)
	wantStatus(t, err, 409, "STOCK_ALLOCATIONS_ATTACHED")
	unchanged, err := s.GetDocument(invoiceID)
	if err != nil || unchanged.ClientID != client.ID || len(unchanged.Lines) != 1 || unchanged.ArchivedAt != nil {
		t.Fatalf("failed destructive operations changed stock invoice: %+v, %v", unchanged, err)
	}
	issued, err := s.IssueDocument(invoiceID, "2026-11-08")
	if err != nil {
		t.Fatalf("stock invoice should still be issuable: %v", err)
	}
	_, err = s.SetStatus(issued.ID, "cancelled")
	wantStatus(t, err, 409, "STOCK_ALLOCATIONS_ATTACHED")
}

func TestStockIntakeRollsBackIntakeItemsAndAuditWhenLaterItemInsertFails(t *testing.T) {
	s := newTestService(t)
	beforeIntakes := snapshotSQLiteTable(t, s.DB, "stock_intakes")
	beforeItems := snapshotSQLiteTable(t, s.DB, "stock_items")
	beforeAudit := snapshotSQLiteTable(t, s.DB, "audit_log")
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_second_stock_item BEFORE INSERT ON stock_items WHEN NEW.description='Second item' BEGIN SELECT RAISE(ABORT, 'forced second stock item failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreateStockIntake(StockIntakeInput{
		Source: "purchase", Supplier: "Synthetic Supplier",
		Items: []StockIntakeLineInput{
			{Description: "First item", Quantity: 2, UnitCostCents: 1000, MarkupPercent: 8},
			{Description: "Second item", Quantity: 1, UnitCostCents: 2000, MarkupPercent: 9},
		},
	})
	if err == nil {
		t.Fatal("expected later stock item insert failure")
	}
	if got := snapshotSQLiteTable(t, s.DB, "stock_intakes"); got != beforeIntakes {
		t.Fatalf("failed intake left intake rows: before=%s after=%s", beforeIntakes, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "stock_items"); got != beforeItems {
		t.Fatalf("failed intake left stock item rows: before=%s after=%s", beforeItems, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "audit_log"); got != beforeAudit {
		t.Fatalf("failed intake changed audit history: before=%s after=%s", beforeAudit, got)
	}
}

func TestAllocateStockRollsBackNewDraftInvoiceWhenAllocationInsertFails(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items:  []StockIntakeLineInput{{Description: "SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	beforeDocs := snapshotSQLiteTable(t, s.DB, "documents")
	beforeLinks := snapshotSQLiteTable(t, s.DB, "stock_invoice_links")
	beforeAllocations := snapshotSQLiteTable(t, s.DB, "stock_allocations")
	beforeAudit := snapshotSQLiteTable(t, s.DB, "audit_log")
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_stock_allocation_insert BEFORE INSERT ON stock_allocations BEGIN SELECT RAISE(ABORT, 'forced allocation insert failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err = s.AllocateStock(items[0].ID, client.ID, 1)
	if err == nil {
		t.Fatal("expected allocation insert failure")
	}
	if got := snapshotSQLiteTable(t, s.DB, "documents"); got != beforeDocs {
		t.Fatalf("allocation failure left document changes behind: before=%s after=%s", beforeDocs, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "stock_invoice_links"); got != beforeLinks {
		t.Fatalf("allocation failure left stock link changes behind: before=%s after=%s", beforeLinks, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "stock_allocations"); got != beforeAllocations {
		t.Fatalf("allocation failure left allocation rows behind: before=%s after=%s", beforeAllocations, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "audit_log"); got != beforeAudit {
		t.Fatalf("allocation failure changed audit history: before=%s after=%s", beforeAudit, got)
	}
	inventory, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory) != 1 || inventory[0].QuantityAvailable != 2 {
		t.Fatalf("allocation failure changed inventory: %+v", inventory)
	}
}

func TestAllocateStockRollsBackExistingDraftInvoiceChangesWhenAllocationInsertFails(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items:  []StockIntakeLineInput{{Description: "SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.AllocateStock(items[0].ID, client.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	beforeDocs := snapshotSQLiteTable(t, s.DB, "documents")
	beforeLinks := snapshotSQLiteTable(t, s.DB, "stock_invoice_links")
	beforeAllocations := snapshotSQLiteTable(t, s.DB, "stock_allocations")
	beforeAudit := snapshotSQLiteTable(t, s.DB, "audit_log")
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_second_stock_allocation BEFORE INSERT ON stock_allocations BEGIN SELECT RAISE(ABORT, 'forced second allocation insert failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err = s.AllocateStock(items[0].ID, client.ID, 1)
	if err == nil {
		t.Fatal("expected allocation insert failure")
	}
	if got := snapshotSQLiteTable(t, s.DB, "documents"); got != beforeDocs {
		t.Fatalf("allocation failure changed existing draft invoice: before=%s after=%s", beforeDocs, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "stock_invoice_links"); got != beforeLinks {
		t.Fatalf("allocation failure changed stock links: before=%s after=%s", beforeLinks, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "stock_allocations"); got != beforeAllocations {
		t.Fatalf("allocation failure changed allocations: before=%s after=%s", beforeAllocations, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "audit_log"); got != beforeAudit {
		t.Fatalf("allocation failure changed audit history: before=%s after=%s", beforeAudit, got)
	}
	doc, err := s.GetDocument(first.Document.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 || doc.TotalCents != first.Document.TotalCents {
		t.Fatalf("existing stock draft invoice changed after rollback: %+v", doc)
	}
	inventory, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory) != 1 || inventory[0].QuantityAvailable != 1 {
		t.Fatalf("allocation failure changed available inventory: %+v", inventory)
	}
}

func TestCreateStockIntakeIdempotencyReplaysAndRejectsKeyReuse(t *testing.T) {
	s := newTestService(t)
	input := StockIntakeInput{
		Source: "purchase", Supplier: "Parts Shop", Couriered: true, CourierCostCents: 500,
		Items:          []StockIntakeLineInput{{Description: "  SSD  ", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 9}},
		IdempotencyKey: "stock-intake-request-001",
	}
	first, err := s.CreateStockIntake(input)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := s.CreateStockIntake(input)
	if err != nil {
		t.Fatalf("identical intake retry failed: %v", err)
	}
	if len(first) != 1 || len(replayed) != 1 || first[0].ID != replayed[0].ID || first[0].IntakeID != replayed[0].IntakeID {
		t.Fatalf("retry created another stock intake: first=%+v replay=%+v", first, replayed)
	}

	changed := input
	changed.Items = []StockIntakeLineInput{{Description: "RAM", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 9}}
	if _, err := s.CreateStockIntake(changed); err == nil {
		t.Fatal("reusing an intake idempotency key with a different payload was accepted")
	} else {
		var appError *AppError
		if !errors.As(err, &appError) || appError.Status != http.StatusConflict || appError.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("key reuse error = %v, want IDEMPOTENCY_KEY_REUSED conflict", err)
		}
	}

	invalid := input
	invalid.IdempotencyKey = "bad key"
	if _, err := s.CreateStockIntake(invalid); err == nil {
		t.Fatal("invalid stock intake idempotency key was accepted")
	}
	invalid.IdempotencyKey = "        "
	if _, err := s.CreateStockIntake(invalid); err == nil {
		t.Fatal("whitespace-only stock intake idempotency key was silently treated as absent")
	}

	var intakes, items int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_intakes").Scan(&intakes); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_items").Scan(&items); err != nil {
		t.Fatal(err)
	}
	if intakes != 1 || items != 1 {
		t.Fatalf("idempotent intake changed inventory counts: intakes=%d items=%d", intakes, items)
	}
}

func TestConcurrentCreateStockIntakeWithSameIdempotencyKeyCreatesOneIntake(t *testing.T) {
	s := newTestService(t)
	input := StockIntakeInput{
		Source: "on_hand", Items: []StockIntakeLineInput{{Description: "Mouse", Quantity: 3, UnitCostCents: 1000, MarkupPercent: 8}},
		IdempotencyKey: "stock-intake-concurrent-001",
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	results := make(chan []StockItem, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			items, err := s.CreateStockIntake(input)
			results <- items
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	close(results)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var firstID string
	for items := range results {
		if len(items) != 1 {
			t.Fatalf("concurrent intake returned %d items, want 1", len(items))
		}
		if firstID == "" {
			firstID = items[0].ID
		} else if items[0].ID != firstID {
			t.Fatalf("concurrent retry returned different stock item IDs: %s and %s", firstID, items[0].ID)
		}
	}
	var intakes, items int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_intakes").Scan(&intakes); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_items").Scan(&items); err != nil {
		t.Fatal(err)
	}
	if intakes != 1 || items != 1 {
		t.Fatalf("concurrent retry duplicated inventory: intakes=%d items=%d", intakes, items)
	}
}

func TestStockIntakeIdempotencySurvivesServiceRestart(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	input := StockIntakeInput{
		Source: "on_hand", Items: []StockIntakeLineInput{{Description: "Keyboard", Quantity: 2, UnitCostCents: 1500, MarkupPercent: 8}},
		IdempotencyKey: "stock-intake-restart-001",
	}
	first, err := s.CreateStockIntake(input)
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	replayed, err := reopened.CreateStockIntake(input)
	if err != nil {
		t.Fatalf("retry after service restart failed: %v", err)
	}
	if len(first) != 1 || len(replayed) != 1 || replayed[0].ID != first[0].ID {
		t.Fatalf("idempotency did not survive service restart: first=%+v replay=%+v", first, replayed)
	}
}

func TestAllocateStockIdempotencyReplaysAndRejectsKeyReuse(t *testing.T) {
	s := newTestService(t)
	clientA := mustClient(t, s)
	clientB := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items:  []StockIntakeLineInput{{Description: "SSD", Quantity: 3, UnitCostCents: 10000, MarkupPercent: 9}},
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "stock-allocation-request-001"
	first, err := s.AllocateStockWithIdempotency(items[0].ID, clientA.ID, 1, key)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := s.AllocateStockWithIdempotency(items[0].ID, clientA.ID, 1, key)
	if err != nil {
		t.Fatalf("identical allocation retry failed: %v", err)
	}
	if first.Document.ID != replayed.Document.ID || first.QuantityAssigned != replayed.QuantityAssigned ||
		first.Item.ID != replayed.Item.ID || replayed.Item.QuantityAvailable != 2 {
		t.Fatalf("retry duplicated allocation or changed result: first=%+v replay=%+v", first, replayed)
	}

	if _, err := s.AllocateStockWithIdempotency(items[0].ID, clientA.ID, 2, key); err == nil {
		t.Fatal("reusing allocation key with a different quantity was accepted")
	} else {
		var appError *AppError
		if !errors.As(err, &appError) || appError.Status != http.StatusConflict || appError.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("key reuse error = %v, want IDEMPOTENCY_KEY_REUSED conflict", err)
		}
	}
	if _, err := s.AllocateStockWithIdempotency(items[0].ID, clientB.ID, 1, key); err == nil {
		t.Fatal("reusing allocation key for another client was accepted")
	}
	if _, err := s.AllocateStockWithIdempotency(items[0].ID, clientA.ID, 1, "        "); err == nil {
		t.Fatal("whitespace-only allocation key was silently treated as absent")
	}

	var allocations int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_allocations").Scan(&allocations); err != nil {
		t.Fatal(err)
	}
	if allocations != 1 {
		t.Fatalf("idempotent allocation created %d rows, want 1", allocations)
	}
}

func TestConcurrentAllocateStockWithSameIdempotencyKeyCreatesOneAllocation(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items:  []StockIntakeLineInput{{Description: "RAM", Quantity: 3, UnitCostCents: 5000, MarkupPercent: 8}},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	results := make(chan StockAllocationResult, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := s.AllocateStockWithIdempotency(items[0].ID, client.ID, 1, "stock-allocation-concurrent-001")
			results <- result
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	close(results)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var firstDocID string
	for result := range results {
		if result.QuantityAssigned != 1 || result.Item.QuantityAvailable != 2 {
			t.Fatalf("concurrent retry returned unexpected allocation result: %+v", result)
		}
		if firstDocID == "" {
			firstDocID = result.Document.ID
		} else if result.Document.ID != firstDocID {
			t.Fatalf("concurrent retry returned different invoices: %s and %s", firstDocID, result.Document.ID)
		}
	}
	var allocations int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_allocations").Scan(&allocations); err != nil {
		t.Fatal(err)
	}
	if allocations != 1 {
		t.Fatalf("concurrent retry created %d allocation rows, want 1", allocations)
	}
	doc, err := s.GetDocument(firstDocID)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 || doc.Lines[0].Qty != 1 {
		t.Fatalf("concurrent retry duplicated invoice lines: %+v", doc.Lines)
	}
}

func TestStockAllocationIdempotencySurvivesServiceRestart(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	client, err := s.CreateClient(ClientInput{Name: str("Allocation Restart Client")})
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items:  []StockIntakeLineInput{{Description: "Keyboard", Quantity: 2, UnitCostCents: 1500, MarkupPercent: 8}},
	})
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	first, err := s.AllocateStockWithIdempotency(items[0].ID, client.ID, 1, "stock-allocation-restart-001")
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	replayed, err := reopened.AllocateStockWithIdempotency(items[0].ID, client.ID, 1, "stock-allocation-restart-001")
	if err != nil {
		t.Fatalf("allocation retry after service restart failed: %v", err)
	}
	if first.Document.ID != replayed.Document.ID || replayed.Item.QuantityAvailable != 1 {
		t.Fatalf("allocation idempotency did not survive restart: first=%+v replay=%+v", first, replayed)
	}
	var allocations int
	if err := reopened.DB.QueryRow("SELECT COUNT(*) FROM stock_allocations").Scan(&allocations); err != nil {
		t.Fatal(err)
	}
	if allocations != 1 {
		t.Fatalf("retry after restart created %d allocation rows, want 1", allocations)
	}
}

func TestStockIntegrityTriggersRejectInvalidDirectSQLWrites(t *testing.T) {
	s := newTestService(t)
	clientA := mustClient(t, s)
	clientB := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "purchase", Supplier: "Trigger Test Supplier", Couriered: true, CourierCostCents: 1000,
		Items: []StockIntakeLineInput{{Description: "SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 9}},
	})
	if err != nil {
		t.Fatal(err)
	}
	allocation, err := s.AllocateStock(items[0].ID, clientA.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	quotation := draft(t, s, "quotation", clientA.ID, 1000)
	otherInvoice := draft(t, s, "invoice", clientB.ID, 1000)

	assertRejected := func(name, query string, args ...any) {
		t.Helper()
		if _, err := s.DB.Exec(query, args...); err == nil {
			t.Errorf("%s: database accepted invalid write", name)
		}
	}
	insertAllocation := func(id, clientID string, quantity int, courierCost int64, invoiceID any) {
		t.Helper()
		_, err := s.DB.Exec(`INSERT INTO stock_allocations(id,item_id,client_id,quantity,courier_cost_cents,invoice_id,created_at) VALUES(?,?,?,?,?,?,?)`,
			id, items[0].ID, clientID, quantity, courierCost, invoiceID, "2026-11-08T00:00:00Z")
		if err == nil {
			t.Errorf("invalid allocation %s was accepted", id)
		}
	}

	insertAllocation("over-quantity", clientA.ID, 1, 0, allocation.Document.ID)
	insertAllocation("over-courier", clientA.ID, 1, 1, allocation.Document.ID)
	insertAllocation("negative-courier", clientA.ID, 1, -1, allocation.Document.ID)
	insertAllocation("quotation-invoice-link", clientA.ID, 1, 0, quotation.ID)
	insertAllocation("cross-client-invoice-link", clientA.ID, 1, 0, otherInvoice.ID)
	insertAllocation("missing-invoice-link", clientA.ID, 1, 0, nil)

	assertRejected("allocation update", "UPDATE stock_allocations SET quantity=1 WHERE item_id=?", items[0].ID)
	assertRejected("allocation delete", "DELETE FROM stock_allocations WHERE item_id=?", items[0].ID)
	assertRejected("stock invoice link client mismatch", "UPDATE stock_invoice_links SET invoice_id=? WHERE client_id=?", otherInvoice.ID, clientA.ID)
	assertRejected("stock invoice link insert mismatch", "INSERT INTO stock_invoice_links(client_id,invoice_id,updated_at) VALUES(?,?,?)", clientB.ID, allocation.Document.ID, nowISO())
	assertRejected("document client reassignment", "UPDATE documents SET client_id=? WHERE id=?", clientB.ID, allocation.Document.ID)
	assertRejected("document type change", "UPDATE documents SET type='quotation' WHERE id=?", allocation.Document.ID)
	assertRejected("delete invoice with stock allocations", "DELETE FROM documents WHERE id=?", allocation.Document.ID)

	assertRejected("stock item quantity below allocations", "UPDATE stock_items SET quantity_received=1 WHERE id=?", items[0].ID)
	assertRejected("stock item courier allocation below allocations", "UPDATE stock_items SET courier_allocated_cents=999 WHERE id=?", items[0].ID)
	assertRejected("stock intake courier reduction below item shares", "UPDATE stock_intakes SET courier_cost_cents=999 WHERE id=?", items[0].IntakeID)
	assertRejected("stock item courier allocation above intake", "INSERT INTO stock_items(id,intake_id,description,quantity_received,unit_cost_cents,markup_percent,courier_allocated_cents) VALUES('extra-courier-item',?,?,1,10000,9,1)", items[0].IntakeID, "Extra item")
	assertRejected("existing stock with courier fee", "INSERT INTO stock_intakes(id,source,supplier,couriered,courier_cost_cents,created_at) VALUES('invalid-on-hand','on_hand','',0,1,'2026-11-08T00:00:00Z')")

	var allocations, intakes, stockItems int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_allocations").Scan(&allocations); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_intakes").Scan(&intakes); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_items").Scan(&stockItems); err != nil {
		t.Fatal(err)
	}
	if allocations != 1 || intakes != 1 || stockItems != 1 {
		t.Fatalf("rejected direct writes changed stock records: allocations=%d intakes=%d items=%d", allocations, intakes, stockItems)
	}
}

func TestStockIntegrityTriggerMigrationPreservesExistingLegacyAllocation(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "on_hand",
		Items:  []StockIntakeLineInput{{Description: "Legacy SSD", Quantity: 1, UnitCostCents: 1000, MarkupPercent: 8}},
	})
	if err != nil {
		t.Fatal(err)
	}
	invoice := draft(t, s, "invoice", client.ID, 1000)
	if _, err := s.DB.Exec("DROP TRIGGER stock_allocations_validate_insert"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO stock_allocations(id,item_id,client_id,quantity,courier_cost_cents,invoice_id,created_at) VALUES('legacy-overallocation',?,?,2,0,?,'2026-11-08T00:00:00Z')`,
		items[0].ID, client.ID, invoice.ID); err != nil {
		t.Fatalf("insert synthetic legacy over-allocation: %v", err)
	}

	if err := migrateStockIntegrityTriggers(s.DB); err != nil {
		t.Fatalf("reapply stock integrity triggers: %v", err)
	}
	var legacyRows int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_allocations WHERE id='legacy-overallocation' AND quantity=2").Scan(&legacyRows); err != nil {
		t.Fatal(err)
	}
	if legacyRows != 1 {
		t.Fatalf("stock integrity migration rewrote or removed legacy allocation: count=%d", legacyRows)
	}
	if _, err := s.DB.Exec(`INSERT INTO stock_allocations(id,item_id,client_id,quantity,courier_cost_cents,invoice_id,created_at) VALUES('new-overallocation',?,?,1,0,?,'2026-11-08T00:00:00Z')`,
		items[0].ID, client.ID, invoice.ID); err == nil {
		t.Fatal("stock integrity trigger accepted a new allocation on top of legacy over-allocation")
	}
}

func TestStockAllocationReversalRestoresInventoryAndAuditsAtomically(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "purchase", Supplier: "Reversal Supplier", Couriered: true, CourierCostCents: 101,
		Items: []StockIntakeLineInput{{Description: "Reversal SSD", Quantity: 3, UnitCostCents: 10000, MarkupPercent: 9}},
	})
	if err != nil {
		t.Fatal(err)
	}
	allocation, err := s.AllocateStockWithIdempotency(items[0].ID, client.ID, 2, "stock-alloc-reversal-001")
	if err != nil {
		t.Fatal(err)
	}
	if allocation.Item.QuantityAvailable != 1 || len(allocation.Document.Lines) == 0 {
		t.Fatalf("unexpected allocation result: %+v", allocation)
	}

	input := StockAllocationReversalInput{Reason: "Client changed mind", IdempotencyKey: "stock-reversal-001"}
	reversed, err := s.ReverseStockAllocation(func() string {
		var id string
		if err := s.DB.QueryRow("SELECT id FROM stock_allocations WHERE item_id=?", items[0].ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}(), input)
	if err != nil {
		t.Fatal(err)
	}
	if reversed.Item.QuantityAvailable != 3 {
		t.Fatalf("available quantity after reversal=%d, want 3", reversed.Item.QuantityAvailable)
	}
	if len(reversed.Document.Lines) != 0 || reversed.Document.SubtotalCents != 0 || reversed.Document.TotalCents != 0 {
		t.Fatalf("reversal did not remove exact stock charges: %+v", reversed.Document)
	}
	var allocationRows, reversalRows, auditRows int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_allocations").Scan(&allocationRows); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_allocation_reversals").Scan(&reversalRows); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='stock_allocation_reversed'").Scan(&auditRows); err != nil {
		t.Fatal(err)
	}
	if allocationRows != 1 || reversalRows != 1 || auditRows != 1 {
		t.Fatalf("history/audit not preserved atomically: allocations=%d reversals=%d audit=%d", allocationRows, reversalRows, auditRows)
	}

	replay, err := s.ReverseStockAllocation(reversed.AllocationID, input)
	if err != nil {
		t.Fatalf("identical reversal retry: %v", err)
	}
	if replay.Item.QuantityAvailable != 3 {
		t.Fatalf("retry changed available stock: %+v", replay.Item)
	}
	if _, err := s.ReverseStockAllocation(reversed.AllocationID, StockAllocationReversalInput{Reason: "Different reason", IdempotencyKey: "stock-reversal-001"}); err == nil {
		t.Fatal("changed-payload idempotency key reuse was accepted")
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='stock_allocation_reversed'").Scan(&auditRows); err != nil {
		t.Fatal(err)
	}
	if auditRows != 1 {
		t.Fatalf("idempotent retry wrote %d audit rows", auditRows)
	}

	again, err := s.AllocateStock(items[0].ID, client.ID, 3)
	if err != nil {
		t.Fatalf("reallocation after reversal: %v", err)
	}
	if again.Item.QuantityAvailable != 0 {
		t.Fatalf("reallocation available=%d, want 0", again.Item.QuantityAvailable)
	}
}

func TestStockAllocationReversalRejectsEditedOrIssuedInvoiceWithoutMutation(t *testing.T) {
	for _, mode := range []string{"edited", "issued"} {
		t.Run(mode, func(t *testing.T) {
			s := newTestService(t)
			client := mustClient(t, s)
			items, err := s.CreateStockIntake(StockIntakeInput{Source: "on_hand", Items: []StockIntakeLineInput{{Description: "Guard SSD", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 9}}})
			if err != nil {
				t.Fatal(err)
			}
			allocation, err := s.AllocateStock(items[0].ID, client.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			var allocationID string
			if err := s.DB.QueryRow("SELECT id FROM stock_allocations WHERE item_id=?", items[0].ID).Scan(&allocationID); err != nil {
				t.Fatal(err)
			}
			if mode == "edited" {
				doc := allocation.Document
				doc.Lines[0].UnitPriceCents++
				doc.SubtotalCents++
				doc.TotalCents++
				if err := updateDoc(s.DB, &doc); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := s.IssueDocument(allocation.Document.ID, "2026-12-17"); err != nil {
					t.Fatal(err)
				}
			}
			_, err = s.ReverseStockAllocation(allocationID, StockAllocationReversalInput{Reason: "Test", IdempotencyKey: "stock-reversal-guard-001"})
			if err == nil {
				t.Fatal("invalid reversal unexpectedly succeeded")
			}
			var reversalRows int
			if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_allocation_reversals").Scan(&reversalRows); err != nil {
				t.Fatal(err)
			}
			if reversalRows != 0 {
				t.Fatalf("failed reversal wrote %d reversal records", reversalRows)
			}
			current, err := s.ListStockItems()
			if err != nil {
				t.Fatal(err)
			}
			if current[0].QuantityAvailable != 0 {
				t.Fatalf("failed reversal changed inventory: %+v", current[0])
			}
		})
	}
}

func TestStockAllocationReversalAuditFailureRollsBackInvoiceAndInventory(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{Source: "on_hand", Items: []StockIntakeLineInput{{Description: "Audit SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 9}}})
	if err != nil {
		t.Fatal(err)
	}
	allocation, err := s.AllocateStock(items[0].ID, client.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	var allocationID string
	if err := s.DB.QueryRow("SELECT id FROM stock_allocations WHERE item_id=?", items[0].ID).Scan(&allocationID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER reject_stock_reversal_audit BEFORE INSERT ON audit_log WHEN NEW.action='stock_allocation_reversed' BEGIN SELECT RAISE(ABORT,'injected audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err = s.ReverseStockAllocation(allocationID, StockAllocationReversalInput{Reason: "Audit failure test", IdempotencyKey: "stock-reversal-audit-001"})
	if err == nil {
		t.Fatal("reversal succeeded despite audit failure")
	}
	current, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if current[0].QuantityAvailable != 1 {
		t.Fatalf("audit failure changed inventory: %+v", current[0])
	}
	doc, err := s.GetDocument(allocation.Document.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 {
		t.Fatalf("audit failure changed invoice lines: %+v", doc.Lines)
	}
	var reversals int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_allocation_reversals").Scan(&reversals); err != nil {
		t.Fatal(err)
	}
	if reversals != 0 {
		t.Fatalf("audit failure persisted %d reversal rows", reversals)
	}
}

func TestStockIntakeFreightAllocationBasisAndWeightSnapshots(t *testing.T) {
	s := newTestService(t)
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "purchase", Supplier: "Freight basis supplier", Couriered: true,
		CourierCostCents: 101, CourierAllocationBasis: "weight", IdempotencyKey: "stock-weight-basis-001",
		Items: []StockIntakeLineInput{
			{Description: "SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 10, WeightGrams: 100},
			{Description: "Battery", Quantity: 1, UnitCostCents: 20000, MarkupPercent: 9, WeightGrams: 500},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items=%+v", items)
	}
	if items[0].CourierAllocatedCents != 29 || items[1].CourierAllocatedCents != 72 {
		t.Fatalf("weight shares=%+v", items)
	}
	for _, item := range items {
		if item.WeightGrams == 0 || item.CourierAllocationBasis != "weight" {
			t.Fatalf("weight snapshot=%+v", item)
		}
	}
	_, err = s.CreateStockIntake(StockIntakeInput{
		Source: "purchase", Supplier: "Missing weight supplier", Couriered: true,
		CourierCostCents: 100, CourierAllocationBasis: "weight", IdempotencyKey: "stock-weight-basis-missing-001",
		Items: []StockIntakeLineInput{{Description: "No weight", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10}},
	})
	if err == nil {
		t.Fatal("weight basis accepted an item with no weight")
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_intakes").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("failed weight intake persisted, intake count=%d", count)
	}
}

func TestStockAdjustmentsAreAuditedIdempotentAndRespectAllocatedQuantity(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	items, err := s.CreateStockIntake(StockIntakeInput{Source: "on_hand", Items: []StockIntakeLineInput{{Description: "Adjustment SSD", Quantity: 5, UnitCostCents: 10000, MarkupPercent: 9}}})
	if err != nil {
		t.Fatal(err)
	}
	itemID := items[0].ID
	input := StockAdjustmentInput{Kind: "damaged", QuantityDelta: -2, Reason: "Two units failed inspection", IdempotencyKey: "stock-adjustment-001"}
	first, err := s.AdjustStock(itemID, input)
	if err != nil {
		t.Fatal(err)
	}
	if first.Adjustment.QuantityBefore != 5 || first.Adjustment.QuantityAfter != 3 || first.Item.QuantityReceived != 3 || first.Item.QuantityAvailable != 3 {
		t.Fatalf("unexpected damaged adjustment result: %+v", first)
	}
	replay, err := s.AdjustStock(itemID, input)
	if err != nil {
		t.Fatal(err)
	}
	if replay.Adjustment.ID != first.Adjustment.ID {
		t.Fatalf("idempotent retry created another adjustment: %+v", replay)
	}
	changed := input
	changed.QuantityDelta = -1
	if _, err := s.AdjustStock(itemID, changed); err == nil {
		t.Fatal("expected reused idempotency key with changed payload to fail")
	}
	allocated, err := s.AllocateStock(itemID, client.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if allocated.Item.QuantityAvailable != 1 {
		t.Fatalf("expected one remaining unit: %+v", allocated.Item)
	}
	if _, err := s.AdjustStock(itemID, StockAdjustmentInput{Kind: "lost", QuantityDelta: -2, Reason: "Missing", IdempotencyKey: "stock-adjustment-002"}); err == nil {
		t.Fatal("adjustment must not reduce stock below allocated quantity")
	}
	counted, err := s.AdjustStock(itemID, StockAdjustmentInput{Kind: "stock_count", QuantityDelta: 1, Reason: "Physical recount found one", IdempotencyKey: "stock-adjustment-003"})
	if err != nil {
		t.Fatal(err)
	}
	if counted.Item.QuantityReceived != 4 || counted.Item.QuantityAvailable != 2 {
		t.Fatalf("stock count did not update effective on-hand: %+v", counted.Item)
	}
	if _, err := s.DB.Exec("UPDATE stock_adjustments SET reason='tampered' WHERE id=?", first.Adjustment.ID); err == nil {
		t.Fatal("adjustment ledger must reject updates")
	}
	if _, err := s.DB.Exec("DELETE FROM stock_adjustments WHERE id=?", first.Adjustment.ID); err == nil {
		t.Fatal("adjustment ledger must reject deletes")
	}
}
