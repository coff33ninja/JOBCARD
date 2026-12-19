package core

import (
	"path/filepath"
	"testing"
)

func TestSupplierReturnLedgerAndStatusEventsAreImmutable(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-18" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	supplier, err := svc.CreateSupplier(SupplierInput{Name: "Return Ledger Supplier", PaymentTermsDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	items, err := svc.CreateStockIntake(StockIntakeInput{Source: "purchase", Supplier: "Return Ledger Supplier", SupplierID: supplier.ID, Items: []StockIntakeLineInput{{Description: "Ledger SSD", Quantity: 3, UnitCostCents: 10000, MarkupPercent: 9}}})
	if err != nil {
		t.Fatal(err)
	}
	ret, err := svc.CreateSupplierReturn(SupplierReturnInput{StockItemID: items[0].ID, Quantity: 1, Reason: "Wrong part", IdempotencyKey: "return-ledger-test-001"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.AdjustStock(items[0].ID, StockAdjustmentInput{Kind: "stock_count", QuantityDelta: -3, Reason: "Count mismatch", IdempotencyKey: "return-reserved-adjust-001"})
	if err == nil {
		t.Fatal("stock adjustment reduced inventory below supplier-return reservation")
	}
	if appError, ok := err.(*AppError); !ok || appError.Code != "STOCK_RESERVED" {
		t.Fatalf("unexpected reserved-stock adjustment error: %v", err)
	}
	if _, err := svc.DB.Exec("UPDATE stock_returns SET reason='tampered' WHERE id=?", ret.ID); err == nil {
		t.Fatal("supplier return immutable details were updated")
	}
	if _, err := svc.DB.Exec("INSERT INTO stock_return_events(id,stock_return_id,from_status,to_status,note,occurred_at) VALUES('duplicate-event',?,NULL,'requested','duplicate request','2026-12-18T00:00:00Z')", ret.ID); err == nil {
		t.Fatal("duplicate initial return event was accepted")
	}
	if _, err := svc.DB.Exec("DELETE FROM stock_return_events WHERE stock_return_id=?", ret.ID); err == nil {
		t.Fatal("supplier return event history was deleted")
	}
	if _, err := svc.DB.Exec("UPDATE stock_return_events SET note='tampered' WHERE stock_return_id=?", ret.ID); err == nil {
		t.Fatal("supplier return event history was updated")
	}
	approved, err := svc.SetSupplierReturnStatus(ret.ID, "approved", "Supplier approved RMA")
	if err != nil {
		t.Fatal(err)
	}
	approvedRetry, err := svc.SetSupplierReturnStatus(ret.ID, "approved", "Supplier approved RMA")
	if err != nil || len(approvedRetry.Events) != len(approved.Events) {
		t.Fatalf("same supplier-return status retry duplicated events: first=%d retry=%d err=%v", len(approved.Events), len(approvedRetry.Events), err)
	}
	if _, err := svc.SetSupplierReturnStatus(ret.ID, "approved", "Different note"); err == nil {
		t.Fatal("same supplier-return status accepted a changed event note")
	}
	courier, err := svc.CreateCourier(CourierInput{Name: "Return Courier", TrackingURL: "https://track.example/{waybill}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnStatus(ret.ID, "dispatched", "Courier collected"); err == nil {
		t.Fatal("supplier return dispatched without a courier dispatch")
	}
	dispatch, err := svc.CreateSupplierReturnDispatch(ret.ID, SupplierReturnDispatchInput{CourierID: courier.ID, Waybill: "RET-001", IdempotencyKey: "return-dispatch-core-001"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchCollected, "Courier collected"); err != nil {
		t.Fatal(err)
	}
	stock, err := svc.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if stock[0].QuantityReceived != 2 || stock[0].QuantityAvailable != 2 {
		t.Fatalf("dispatched return not reflected in stock: %+v", stock[0])
	}
	if _, err := svc.SetSupplierReturnStatus(ret.ID, "cancelled", "Attempt to reopen"); err == nil {
		t.Fatal("dispatched return was cancelled")
	}
}
