package core

import (
	"errors"
	"net/http"
	"sync"
	"testing"
)

func TestPurchasePartialAndCompleteReceivingPostsStockExactlyOnce(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Receipt supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{
		{Description: "1TB SSD", Quantity: 2, UnitCostCents: 89909, MarkupPercent: 10},
		{Description: "Battery", Quantity: 1, UnitCostCents: 118182, MarkupPercent: 9},
	}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseStatus(purchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}

	first, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, "receipt-retry-001")
	if err != nil {
		t.Fatal(err)
	}
	if first.Purchase.Status != "partially_received" || first.Purchase.Lines[0].QuantityReceived != 1 || len(first.Items) != 1 || first.Items[0].QuantityAvailable != 1 {
		t.Fatalf("unexpected partial receipt: %+v", first)
	}
	retry, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, "receipt-retry-001")
	if err != nil || retry.ReceiptID != first.ReceiptID || len(retry.Items) != 1 {
		t.Fatalf("receipt retry=%+v err=%v", retry, err)
	}
	if _, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 2}}}, "receipt-retry-001"); err == nil {
		t.Fatal("changed receipt payload reused the key")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("changed receipt retry=%v", err)
		}
	}

	second, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}, {LineID: purchase.Lines[1].ID, Quantity: 1}}}, "receipt-retry-002")
	if err != nil {
		t.Fatal(err)
	}
	if second.Purchase.Status != "received" || second.Purchase.Lines[0].QuantityReceived != 2 || second.Purchase.Lines[1].QuantityReceived != 1 || len(second.Items) != 2 {
		t.Fatalf("unexpected complete receipt: %+v", second)
	}
	stock, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, item := range stock {
		if item.SupplierID == supplier.ID && item.Source == "purchase" {
			count++
		}
	}
	if count != 3 {
		t.Fatalf("received stock rows=%d, want 3 across two receipts", count)
	}
	if _, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, "receipt-retry-003"); err == nil {
		t.Fatal("received purchase accepted another receipt")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != http.StatusConflict {
			t.Fatalf("late receipt error=%v", err)
		}
	}
}

func TestPurchaseReceivingRejectsInvalidOrExcessQuantitiesWithoutMutation(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Receipt validation supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "SSD", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, "receipt-draft-001"); err == nil {
		t.Fatal("draft purchase accepted a receipt")
	}
	if _, err := s.SetPurchaseStatus(purchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}
	for _, input := range []ReceivePurchaseInput{{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 2}}}, {Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}, {LineID: purchase.Lines[0].ID, Quantity: 1}}}} {
		if _, err := s.ReceivePurchase(purchase.ID, input, "receipt-invalid-001"); err == nil {
			t.Fatal("invalid/excess receipt accepted")
		}
	}
	if _, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, ""); err == nil {
		t.Fatal("receipt without idempotency key accepted")
	}
	stock, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if len(stock) != 0 {
		t.Fatalf("invalid receipts created stock: %+v", stock)
	}
	fresh, err := s.GetPurchase(purchase.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Status != "ordered" || fresh.Lines[0].QuantityReceived != 0 {
		t.Fatalf("invalid receipt changed order: %+v", fresh)
	}
}

func TestPurchaseReceivingRollsBackStockAndReceiptWhenAuditFails(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Receipt audit supplier"})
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
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_purchase_receipt_audit BEFORE INSERT ON audit_log WHEN NEW.action='purchase_received' BEGIN SELECT RAISE(ABORT,'injected receipt audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err = s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, "receipt-audit-001")
	if err == nil {
		t.Fatal("injected audit failure did not abort receipt")
	}
	var receipts, intakes, items int
	for query, dest := range map[string]*int{"SELECT COUNT(*) FROM purchase_receipts": &receipts, "SELECT COUNT(*) FROM stock_intakes WHERE purchase_id=?": &intakes, "SELECT COUNT(*) FROM stock_items WHERE purchase_line_id=?": &items} {
		var err error
		if query == "SELECT COUNT(*) FROM purchase_receipts" {
			err = s.DB.QueryRow(query).Scan(dest)
		} else {
			err = s.DB.QueryRow(query, purchase.ID).Scan(dest)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if receipts != 0 || intakes != 0 || items != 0 {
		t.Fatalf("receipt rollback left rows: receipts=%d intakes=%d items=%d", receipts, intakes, items)
	}
	unchanged, err := s.GetPurchase(purchase.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Status != "ordered" || unchanged.Lines[0].QuantityReceived != 0 {
		t.Fatalf("receipt rollback changed purchase: %+v", unchanged)
	}
}

func TestPurchaseReceiptConcurrentIdempotentRetries(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Concurrent receipt supplier"})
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
	input := ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}
	const workers = 12
	var wg sync.WaitGroup
	results := make(chan PurchaseReceiptResult, workers)
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			value, err := s.ReceivePurchase(purchase.ID, input, "receipt-concurrent-001")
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
		t.Errorf("concurrent receipt retry: %v", err)
	}
	var receiptID string
	count := 0
	for value := range results {
		count++
		if receiptID == "" {
			receiptID = value.ReceiptID
		} else if receiptID != value.ReceiptID {
			t.Errorf("concurrent receipt IDs differ: %s vs %s", receiptID, value.ReceiptID)
		}
	}
	if count != workers {
		t.Fatalf("successful receipt retries=%d, want %d", count, workers)
	}
	var receipts, intakes, items int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_receipts").Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_intakes WHERE purchase_id=?", purchase.ID).Scan(&intakes); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_items WHERE purchase_line_id=?", purchase.Lines[0].ID).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if receipts != 1 || intakes != 1 || items != 1 {
		t.Fatalf("concurrent retries duplicated records: receipts=%d intakes=%d items=%d", receipts, intakes, items)
	}
}

func TestPartiallyReceivedPurchaseCanCancelOnlyItsOutstandingRemainder(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Partial cancel supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 10}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseStatus(purchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}
	receipt, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, "partial-cancel-receipt-001")
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := s.SetPurchaseStatus(purchase.ID, "cancelled")
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != "cancelled" || cancelled.Lines[0].QuantityReceived != 1 {
		t.Fatalf("cancelled partial purchase=%+v", cancelled)
	}
	if _, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, "partial-cancel-receipt-002"); err == nil {
		t.Fatal("cancelled remainder was receivable")
	}
	stock, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if len(stock) != 1 || stock[0].QuantityReceived != 1 || receipt.Items[0].ID != stock[0].ID {
		t.Fatalf("cancelled remainder changed received stock: %+v", stock)
	}
}
