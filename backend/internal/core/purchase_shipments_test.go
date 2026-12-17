package core

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func shipmentFixture(t *testing.T, s *Service) (Purchase, PurchaseReceiptResult, Courier) {
	t.Helper()
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Shipment supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{
		{Description: "SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 10},
		{Description: "Battery", Quantity: 1, UnitCostCents: 20000, MarkupPercent: 9},
	}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseStatus(purchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}
	receipt, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{
		{LineID: purchase.Lines[0].ID, Quantity: 2},
		{LineID: purchase.Lines[1].ID, Quantity: 1},
	}}, "shipment-fixture-receipt-001")
	if err != nil {
		t.Fatal(err)
	}
	courier, err := s.CreateCourier(CourierInput{Name: "Shipment courier", TrackingURL: "https://track.example.test/{waybill}"})
	if err != nil {
		t.Fatal(err)
	}
	return purchase, receipt, courier
}

func TestPurchaseShipmentLifecycleAndLandedCostAllocation(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	service, err := s.CreateCourierService(courier.ID, CourierServiceInput{Name: "Road", PricingModel: "flat", BaseCents: 101})
	if err != nil {
		t.Fatal(err)
	}
	input := PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, CourierServiceID: &service.ID,
		Waybill: "WB-1001", ShippedAt: stringPointer("2026-12-17"), ExpectedAt: stringPointer("2026-12-20"),
		ChargeCents: 101, Notes: "Fragile",
	}
	shipment, err := s.CreatePurchaseShipment(purchase.ID, input, "shipment-create-key-001")
	if err != nil {
		t.Fatal(err)
	}
	if shipment.Status != "booked" || shipment.CourierName != courier.Name || shipment.TrackingURL != "https://track.example.test/WB-1001" || shipment.CourierService == nil || *shipment.CourierService != service.Name || len(shipment.Events) != 1 {
		t.Fatalf("unexpected booked shipment: %+v", shipment)
	}
	retry, err := s.CreatePurchaseShipment(purchase.ID, input, "shipment-create-key-001")
	if err != nil || retry.ID != shipment.ID {
		t.Fatalf("idempotent create retry=%+v err=%v", retry, err)
	}
	changed := input
	changed.ChargeCents++
	if _, err := s.CreatePurchaseShipment(purchase.ID, changed, "shipment-create-key-001"); err == nil {
		t.Fatal("changed shipment payload reused idempotency key")
	} else {
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("changed retry error=%v", err)
		}
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "delivered", ""); err == nil {
		t.Fatal("booked shipment skipped in_transit")
	}
	shipment, err = s.SetPurchaseShipmentStatus(shipment.ID, "in_transit", "Collected")
	if err != nil || shipment.Status != "in_transit" || len(shipment.Events) != 2 {
		t.Fatalf("in_transit=%+v err=%v", shipment, err)
	}
	shipment, err = s.SetPurchaseShipmentStatus(shipment.ID, "delivered", "Signed for")
	if err != nil {
		t.Fatal(err)
	}
	if shipment.Status != "delivered" || shipment.DeliveredAt == nil || len(shipment.Events) != 3 || len(shipment.Allocations) != 2 {
		t.Fatalf("delivered shipment=%+v", shipment)
	}
	var totalAllocated int64
	for _, allocation := range shipment.Allocations {
		totalAllocated += allocation.AllocatedCents
	}
	if totalAllocated != 101 {
		t.Fatalf("landed cost allocated=%d want 101", totalAllocated)
	}
	if shipment.Allocations[0].AllocatedCents != 51 || shipment.Allocations[1].AllocatedCents != 50 {
		t.Fatalf("deterministic largest-remainder split incorrect: %+v", shipment.Allocations)
	}
	items, err := s.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	var courierCost int64
	for _, item := range items {
		if item.IntakeID == receipt.Items[0].IntakeID {
			courierCost = item.CourierCostCents
		}
	}
	if courierCost != 101 {
		t.Fatalf("intake courier cost=%d want 101", courierCost)
	}
	listed, err := s.ListPurchaseShipments(purchase.ID)
	if err != nil || len(listed) != 1 || listed[0].ID != shipment.ID {
		t.Fatalf("shipment list=%+v err=%v", listed, err)
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "delivered", "duplicate"); err == nil {
		t.Fatal("delivered shipment accepted duplicate delivery")
	}
	var eventCount, allocationCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_shipment_events WHERE shipment_id=?", shipment.ID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_shipment_cost_allocations WHERE shipment_id=?", shipment.ID).Scan(&allocationCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 3 || allocationCount != 2 {
		t.Fatalf("events=%d allocations=%d", eventCount, allocationCount)
	}
}

func stringPointer(value string) *string { return &value }

func TestPurchaseShipmentDeliveryRollsBackCostAndStatusWhenAuditFails(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	shipment, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-ROLLBACK", ChargeCents: 250,
	}, "shipment-rollback-key-001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "in_transit", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("CREATE TRIGGER fail_shipment_audit BEFORE INSERT ON audit_log WHEN NEW.action='purchase_shipment_status_changed' BEGIN SELECT RAISE(ABORT,'injected shipment audit failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "delivered", ""); err == nil {
		t.Fatal("expected injected audit failure")
	}
	current, err := getPurchaseShipment(s.DB, shipment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Status != "in_transit" || len(current.Allocations) != 0 {
		t.Fatalf("shipment mutated after rollback: %+v", current)
	}
	var couriered, cost, allocations int
	if err := s.DB.QueryRow("SELECT couriered,courier_cost_cents FROM stock_intakes WHERE id=?", receipt.Items[0].IntakeID).Scan(&couriered, &cost); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_shipment_cost_allocations WHERE shipment_id=?", shipment.ID).Scan(&allocations); err != nil {
		t.Fatal(err)
	}
	if couriered != 0 || cost != 0 || allocations != 0 {
		t.Fatalf("partial cost mutation after rollback: couriered=%d cost=%d allocations=%d", couriered, cost, allocations)
	}
}

func TestPurchaseShipmentRejectsWrongReceiptAndDuplicateReceiptShipment(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	otherSupplier, err := s.CreateSupplier(SupplierInput{Name: "Other shipment supplier"})
	if err != nil {
		t.Fatal(err)
	}
	otherPurchase, err := s.CreatePurchase(PurchaseInput{SupplierID: otherSupplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{{Description: "RAM", Quantity: 1, UnitCostCents: 5000, MarkupPercent: 8}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseStatus(otherPurchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}
	otherReceipt, err := s.ReceivePurchase(otherPurchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: otherPurchase.Lines[0].ID, Quantity: 1}}}, "shipment-other-receipt-001")
	if err != nil {
		t.Fatal(err)
	}
	input := PurchaseShipmentInput{ReceiptID: otherReceipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-WRONG"}
	if _, err := s.CreatePurchaseShipment(purchase.ID, input, "shipment-wrong-receipt-001"); err == nil {
		t.Fatal("purchase accepted another purchase's receipt")
	}
	input.ReceiptID = receipt.ReceiptID
	if _, err := s.CreatePurchaseShipment(purchase.ID, input, "shipment-valid-receipt-001"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePurchaseShipment(purchase.ID, input, "shipment-valid-receipt-002"); err == nil {
		t.Fatal("receipt accepted a second shipment")
	} else {
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Status != http.StatusConflict {
			t.Fatalf("duplicate shipment error=%v", err)
		}
	}
}

func TestPurchaseShipmentConcurrentIdempotentCreate(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	input := PurchaseShipmentInput{ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-CONCURRENT", ChargeCents: 77}
	const workers = 12
	type result struct {
		value PurchaseShipment
		err   error
	}
	results := make(chan result, workers)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		go func() {
			<-start
			value, err := s.CreatePurchaseShipment(purchase.ID, input, "shipment-concurrent-key-001")
			results <- result{value: value, err: err}
		}()
	}
	close(start)
	var shipmentID string
	for i := 0; i < workers; i++ {
		got := <-results
		if got.err != nil {
			t.Fatalf("concurrent shipment create: %v", got.err)
		}
		if shipmentID == "" {
			shipmentID = got.value.ID
		}
		if got.value.ID != shipmentID {
			t.Fatalf("concurrent retries created different shipments: %s and %s", shipmentID, got.value.ID)
		}
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_shipments WHERE receipt_id=?", receipt.ReceiptID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("shipment rows=%d want 1", count)
	}
}

func TestShipmentCannotBeAddedAfterStockHasBeenAllocated(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	client := mustClient(t, s)
	if _, err := s.AllocateStock(receipt.Items[0].ID, client.ID, 1); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-LATE-FREIGHT", ChargeCents: 101,
	}, "shipment-late-freight-key-001")
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "SHIPMENT_STOCK_ALREADY_ALLOCATED" {
		t.Fatalf("shipment after allocation error=%v", err)
	}
}

func TestPendingShipmentBlocksStockAllocationUntilDelivered(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	shipment, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-PENDING", ChargeCents: 101,
	}, "shipment-pending-key-001")
	if err != nil {
		t.Fatal(err)
	}
	client := mustClient(t, s)
	invoice := draft(t, s, "invoice", client.ID, 1000)
	_, directErr := s.DB.Exec(`INSERT INTO stock_allocations(id,item_id,client_id,quantity,courier_cost_cents,invoice_id,created_at,idempotency_key,request_fingerprint)
		VALUES(?,?,?,?,?,?,?,?,?)`, newID("shipment-blocked-allocation"), receipt.Items[0].ID, client.ID, 1, 0, invoice.ID, nowISO(), nil, nil)
	if directErr == nil || !strings.Contains(directErr.Error(), "blocked until its purchase shipment") {
		t.Fatalf("database allowed direct allocation before landed cost: %v", directErr)
	}
	_, err = s.AllocateStock(receipt.Items[0].ID, client.ID, 1)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "SHIPMENT_NOT_LANDED" {
		t.Fatalf("allocation before shipment delivery error=%v", err)
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "in_transit", ""); err != nil {
		t.Fatal(err)
	}
	_, err = s.AllocateStock(receipt.Items[0].ID, client.ID, 1)
	if !errors.As(err, &appErr) || appErr.Code != "SHIPMENT_NOT_LANDED" {
		t.Fatalf("allocation while in transit error=%v", err)
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "delivered", ""); err != nil {
		t.Fatal(err)
	}
	allocated, err := s.AllocateStock(receipt.Items[0].ID, client.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(allocated.Document.Lines) != 1 || allocated.Document.Lines[0].UnitPriceCents <= 11000 {
		t.Fatalf("landed courier cost was not included in the client price: %+v", allocated.Document.Lines)
	}
}
