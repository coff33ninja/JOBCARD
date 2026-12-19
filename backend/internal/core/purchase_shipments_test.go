package core

import (
	"errors"
	"net/http"
	"reflect"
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
		{Description: "SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 10, WeightGrams: 100},
		{Description: "Battery", Quantity: 1, UnitCostCents: 20000, MarkupPercent: 9, WeightGrams: 500},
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
	if directErr == nil || !strings.Contains(directErr.Error(), "blocked until all parcel freight") {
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

func TestPurchaseShipmentAlternativeFreightAllocationBases(t *testing.T) {
	tests := []struct {
		basis string
		want  []int64
	}{
		{"quantity", []int64{67, 34}},
		{"weight", []int64{29, 72}},
		{"equal", []int64{51, 50}},
	}
	for _, tt := range tests {
		t.Run(tt.basis, func(t *testing.T) {
			s := newTestService(t)
			purchase, receipt, courier := shipmentFixture(t, s)
			shipment, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
				ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-" + tt.basis, ChargeCents: 101, AllocationBasis: tt.basis,
			}, "shipment-basis-"+tt.basis+"-001")
			if err != nil {
				t.Fatal(err)
			}
			if shipment.AllocationBasis != tt.basis {
				t.Fatalf("basis=%q", shipment.AllocationBasis)
			}
			if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "in_transit", ""); err != nil {
				t.Fatal(err)
			}
			shipment, err = s.SetPurchaseShipmentStatus(shipment.ID, "delivered", "")
			if err != nil {
				t.Fatal(err)
			}
			got := []int64{shipment.Allocations[0].AllocatedCents, shipment.Allocations[1].AllocatedCents}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("basis=%s allocations=%v want=%v", tt.basis, got, tt.want)
			}
			for _, allocation := range shipment.Allocations {
				if allocation.AllocationBasis != tt.basis || allocation.AllocationWeight <= 0 {
					t.Fatalf("allocation snapshot=%+v", allocation)
				}
			}
		})
	}
}

func TestPurchaseShipmentWeightBasisRejectsMissingWeightsAtCreation(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Weightless shipment supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-18", Lines: []PurchaseLineInput{
		{Description: "Unknown weight item", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10},
	}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseStatus(purchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}
	receipt, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 1}}}, "weightless-receipt-001")
	if err != nil {
		t.Fatal(err)
	}
	courier, err := s.CreateCourier(CourierInput{Name: "Weightless courier"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-NO-WEIGHT",
		ChargeCents: 100, AllocationBasis: FreightBasisWeight,
	}, "weightless-shipment-001")
	if err == nil {
		t.Fatal("weight-based shipment was created without item weights")
	}
	var shipmentCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_shipments WHERE receipt_id=?", receipt.ReceiptID).Scan(&shipmentCount); err != nil {
		t.Fatal(err)
	}
	if shipmentCount != 0 {
		t.Fatalf("invalid shipment persisted %d rows", shipmentCount)
	}
	var basis string
	if err := s.DB.QueryRow("SELECT courier_allocation_basis FROM stock_intakes WHERE id=?", receipt.Items[0].IntakeID).Scan(&basis); err != nil {
		t.Fatal(err)
	}
	if basis != FreightBasisValue {
		t.Fatalf("failed shipment changed intake allocation basis to %q", basis)
	}

	// The failed weight selection must not strand the receipt. The operator can
	// retry with a supported basis and complete the shipment normally.
	shipment, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-QUANTITY",
		ChargeCents: 100, AllocationBasis: FreightBasisQuantity,
	}, "weightless-shipment-retry-001")
	if err != nil {
		t.Fatalf("valid alternative basis could not be selected after failed validation: %v", err)
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "in_transit", ""); err != nil {
		t.Fatal(err)
	}
	delivered, err := s.SetPurchaseShipmentStatus(shipment.ID, "delivered", "")
	if err != nil {
		t.Fatal(err)
	}
	if delivered.Status != "delivered" || len(delivered.Allocations) != 1 || delivered.Allocations[0].AllocatedCents != 100 {
		t.Fatalf("valid retry did not post freight: %+v", delivered)
	}
}

func TestFreightAllocationWeightAndBasisSnapshotsAreImmutable(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)

	if _, err := s.DB.Exec("UPDATE purchase_lines SET weight_grams=999 WHERE id=?", purchase.Lines[0].ID); err == nil {
		t.Fatal("ordered purchase line weight was mutable")
	}
	if _, err := s.DB.Exec("UPDATE stock_items SET weight_grams=999 WHERE id=?", receipt.Items[0].ID); err == nil {
		t.Fatal("received stock weight snapshot was mutable")
	}

	shipment, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-IMMUTABLE-BASIS",
		ChargeCents: 101, AllocationBasis: FreightBasisQuantity,
	}, "shipment-immutable-basis-001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE purchase_shipments SET allocation_basis='equal' WHERE id=?", shipment.ID); err == nil {
		t.Fatal("shipment allocation basis was mutable")
	}
	var intakeID string
	if err := s.DB.QueryRow("SELECT stock_intake_id FROM purchase_receipts WHERE id=?", receipt.ReceiptID).Scan(&intakeID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE stock_intakes SET courier_allocation_basis='equal' WHERE id=?", intakeID); err == nil {
		t.Fatal("stock intake allocation basis was mutable after shipment creation")
	}
}

func TestParcelAwareLedgerPreservesValueWeightsForWholeReceipt(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	shipment, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-PARCEL-VALUE-WEIGHT",
		ChargeCents: 101, AllocationBasis: FreightBasisValue,
	}, "shipment-parcel-value-weight-001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "in_transit", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseShipmentStatus(shipment.ID, "delivered", ""); err != nil {
		t.Fatal(err)
	}
	var legacyRows, parcelRows int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_shipment_cost_allocations WHERE shipment_id=?", shipment.ID).Scan(&legacyRows); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchase_shipment_parcel_cost_allocations WHERE shipment_id=?", shipment.ID).Scan(&parcelRows); err != nil {
		t.Fatal(err)
	}
	if legacyRows != 2 || parcelRows != 2 {
		t.Fatalf("legacy/parcel ledger rows=%d/%d", legacyRows, parcelRows)
	}
	loaded, err := getPurchaseShipment(s.DB, shipment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Allocations) != 2 || loaded.Allocations[0].AllocationWeight != 20000 || loaded.Allocations[1].AllocationWeight != 20000 {
		t.Fatalf("parcel-aware value weights=%+v", loaded.Allocations)
	}
}

func TestPurchaseShipmentMultipleParcelsSplitReceiptAndGateStockUntilLanded(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	receipts, err := s.ListPurchaseReceipts(purchase.ID)
	if err != nil || len(receipts) != 1 || len(receipts[0].Lines) != 2 {
		t.Fatalf("receipt lines=%+v err=%v", receipts, err)
	}
	lines := receipts[0].Lines
	clientName := "Parcel allocation client"
	client, err := s.CreateClient(ClientInput{Name: str(clientName)})
	if err != nil {
		t.Fatal(err)
	}
	primary, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-PARCEL-PRIMARY",
		ChargeCents: 101, AllocationBasis: FreightBasisValue,
		Lines: []PurchaseShipmentLineInput{{ReceiptLineID: lines[0].ID, Quantity: 1}},
	}, "shipment-primary-partial-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(primary.Parcels) != 1 || len(primary.Parcels[0].Lines) != 1 || primary.Parcels[0].Lines[0].Quantity != 1 {
		t.Fatalf("primary parcel contents=%+v", primary.Parcels)
	}
	extra, err := s.CreatePurchaseShipmentParcel(primary.ID, PurchaseShipmentParcelInput{
		CourierID: courier.ID, Waybill: "WB-PARCEL-EXTRA", ChargeCents: 50,
		AllocationBasis: FreightBasisQuantity,
		Lines: []PurchaseShipmentLineInput{
			{ReceiptLineID: lines[0].ID, Quantity: 1},
			{ReceiptLineID: lines[1].ID, Quantity: 1},
		},
	}, "shipment-extra-parcel-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(extra.Lines) != 2 {
		t.Fatalf("extra parcel lines=%+v", extra.Lines)
	}
	if _, err := s.CreatePurchaseShipmentParcel(primary.ID, PurchaseShipmentParcelInput{
		CourierID: courier.ID, Waybill: "WB-PARCEL-OVER", ChargeCents: 10,
		AllocationBasis: FreightBasisQuantity,
		Lines:           []PurchaseShipmentLineInput{{ReceiptLineID: lines[0].ID, Quantity: 1}},
	}, "shipment-extra-over-001"); err == nil {
		t.Fatal("parcel accepted a quantity already assigned to other parcels")
	}
	if _, err := s.SetPurchaseShipmentStatus(primary.ID, "in_transit", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseShipmentParcelStatus(primary.ID, extra.ID, "in_transit", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseShipmentParcelStatus(primary.ID, extra.ID, "in_transit", ""); err == nil {
		t.Fatal("parcel accepted the same in_transit transition twice")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Code != "SHIPMENT_PARCEL_STATUS_CONFLICT" {
			t.Fatalf("duplicate parcel status error=%v", err)
		}
	}
	if _, err := s.AllocateStock(receipt.Items[0].ID, client.ID, 1); err == nil {
		t.Fatal("stock was allocatable while both parcels were in transit")
	}
	if _, err := s.SetPurchaseShipmentStatus(primary.ID, "delivered", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AllocateStock(receipt.Items[0].ID, client.ID, 1); err == nil {
		t.Fatal("stock was allocatable while its second parcel was still in transit")
	}
	if _, err := s.SetPurchaseShipmentParcelStatus(primary.ID, extra.ID, "delivered", ""); err != nil {
		t.Fatal(err)
	}
	allocated, err := s.AllocateStock(receipt.Items[0].ID, client.ID, 1)
	if err != nil {
		t.Fatalf("stock did not unlock after every parcel containing it landed: %v", err)
	}
	if allocated.QuantityAssigned != 1 {
		t.Fatalf("allocated quantity=%d", allocated.QuantityAssigned)
	}
	loaded, err := getPurchaseShipment(s.DB, primary.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != "delivered" || loaded.ChargeCents != 151 || len(loaded.Parcels) != 2 || len(loaded.Allocations) != 2 {
		t.Fatalf("shipment group summary=%+v", loaded)
	}
	if loaded.Allocations[0].Quantity != 2 || loaded.Allocations[0].AllocatedCents != 126 || loaded.Allocations[0].AllocationBasis != "mixed" {
		t.Fatalf("aggregated split-item landed cost=%+v", loaded.Allocations)
	}
	if loaded.Parcels[0].IsPrimary != true || len(loaded.Parcels[0].Allocations) != 1 || len(loaded.Parcels[1].Allocations) != 2 {
		t.Fatalf("parcel allocation details=%+v", loaded.Parcels)
	}
}

func TestPurchaseShipmentParcelCancellationReleasesQuantityAndGroupCancelCascades(t *testing.T) {
	s := newTestService(t)
	purchase, receipt, courier := shipmentFixture(t, s)
	receipts, err := s.ListPurchaseReceipts(purchase.ID)
	if err != nil || len(receipts) != 1 {
		t.Fatalf("receipts=%+v err=%v", receipts, err)
	}
	line := receipts[0].Lines[0]
	primary, err := s.CreatePurchaseShipment(purchase.ID, PurchaseShipmentInput{
		ReceiptID: receipt.ReceiptID, CourierID: courier.ID, Waybill: "WB-CANCEL-PRIMARY",
		ChargeCents: 100, Lines: []PurchaseShipmentLineInput{{ReceiptLineID: line.ID, Quantity: 1}},
	}, "shipment-cancel-primary-001")
	if err != nil {
		t.Fatal(err)
	}
	extra, err := s.CreatePurchaseShipmentParcel(primary.ID, PurchaseShipmentParcelInput{
		CourierID: courier.ID, Waybill: "WB-CANCEL-EXTRA", ChargeCents: 50,
		Lines: []PurchaseShipmentLineInput{{ReceiptLineID: line.ID, Quantity: 1}},
	}, "shipment-cancel-extra-001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseShipmentParcelStatus(primary.ID, extra.ID, "cancelled", ""); err != nil {
		t.Fatal(err)
	}
	replacement, err := s.CreatePurchaseShipmentParcel(primary.ID, PurchaseShipmentParcelInput{
		CourierID: courier.ID, Waybill: "WB-CANCEL-REPLACEMENT", ChargeCents: 50,
		Lines: []PurchaseShipmentLineInput{{ReceiptLineID: line.ID, Quantity: 1}},
	}, "shipment-cancel-replacement-001")
	if err != nil {
		t.Fatalf("cancelled parcel did not release its quantity for replacement: %v", err)
	}
	if _, err := s.SetPurchaseShipmentStatus(primary.ID, "cancelled", ""); err != nil {
		t.Fatal(err)
	}
	loaded, err := getPurchaseShipment(s.DB, primary.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != "cancelled" || len(loaded.Parcels) != 3 || loaded.Parcels[0].Status != "cancelled" || loaded.Parcels[2].ID != replacement.ID || loaded.Parcels[2].Status != "cancelled" {
		t.Fatalf("shipment cancellation did not cascade: %+v", loaded.Parcels)
	}
	clientName := "Cancelled parcel allocation client"
	client, err := s.CreateClient(ClientInput{Name: str(clientName)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AllocateStock(receipt.Items[0].ID, client.ID, 1); err != nil {
		t.Fatalf("fully cancelled shipment did not release stock: %v", err)
	}
}
