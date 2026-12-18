package core

import (
	"path/filepath"
	"testing"
)

func TestStockSerialReceiptAllocationReversalWarrantyAndSupplierReturn(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-18" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if _, err := svc.DB.Exec("INSERT INTO suppliers(id,name,created_at,updated_at) VALUES('serial-supplier','Serial Supplier','2026-12-18T00:00:00Z','2026-12-18T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	clientName := "Serial Test Client"
	client, err := svc.CreateClient(ClientInput{Name: Opt[string]{Set: true, Val: &clientName}})
	if err != nil {
		t.Fatal(err)
	}
	items, err := svc.CreateStockIntake(StockIntakeInput{Source: "purchase", Supplier: "Serial Supplier", SupplierID: "serial-supplier", Items: []StockIntakeLineInput{{Description: "Serialized Laptop", Quantity: 2, UnitCostCents: 500000, MarkupPercent: 10, SerialNumbers: []string{"LAPTOP-SN-001", "LAPTOP-SN-002"}, WarrantyMonths: 24, WarrantyTerms: "24-month manufacturer warranty"}}, IdempotencyKey: "serial-intake-test-001"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || !items[0].SerialTrackingEnabled {
		t.Fatalf("serial tracking not enabled: %+v", items)
	}
	serials, err := svc.ListStockSerials()
	if err != nil {
		t.Fatal(err)
	}
	if len(serials) != 2 || serials[0].WarrantyEnd == nil || serials[0].WarrantyTerms != "24-month manufacturer warranty" {
		t.Fatalf("serials not captured with warranty: %+v", serials)
	}
	if _, err := svc.DB.Exec("UPDATE stock_serials SET warranty_status='open' WHERE id=?", serials[0].ID); err == nil {
		t.Fatal("direct serial warranty change without an immutable event was accepted")
	}
	if _, err := svc.AdjustStock(items[0].ID, StockAdjustmentInput{Kind: "stock_count", QuantityDelta: -1, Reason: "Count correction", IdempotencyKey: "serial-adjustment-test-001"}); err == nil {
		t.Fatal("serial-tracked stock accepted a quantity-only adjustment")
	}
	allocation, err := svc.AllocateStockWithIdempotency(items[0].ID, client.ID, 1, "serial-allocation-test-001")
	if err != nil {
		t.Fatal(err)
	}
	serials, err = svc.ListStockSerials()
	if err != nil {
		t.Fatal(err)
	}
	allocated := 0
	for _, serial := range serials {
		if serial.Status == StockSerialAllocated && serial.AllocationID != nil {
			allocated++
		}
	}
	if allocated != 1 {
		t.Fatalf("allocation did not consume exactly one serial: %+v", serials)
	}
	_, err = svc.ReverseStockAllocation(allocation.AllocationID, StockAllocationReversalInput{Reason: "Client cancelled", IdempotencyKey: "serial-reversal-test-001"})
	if err != nil {
		t.Fatal(err)
	}
	serials, err = svc.ListStockSerials()
	if err != nil {
		t.Fatal(err)
	}
	for _, serial := range serials {
		if serial.Status != StockSerialAvailable || serial.AllocationID != nil {
			t.Fatalf("reversal did not restore serial availability: %+v", serial)
		}
	}
	serialID := serials[0].ID
	events := []StockSerialEventInput{
		{EventType: "warranty_claim_opened", Note: "Device stopped powering on", IdempotencyKey: "serial-event-test-001"},
		{EventType: "repair_sent", Note: "Sent to authorised repair centre", IdempotencyKey: "serial-event-test-002"},
		{EventType: "repair_returned", Note: "Mainboard replaced under warranty", IdempotencyKey: "serial-event-test-003"},
		{EventType: "warranty_closed", Note: "Device tested and returned to service", IdempotencyKey: "serial-event-test-004"},
	}
	for index, event := range events {
		updated, err := svc.RecordStockSerialEvent(serialID, event)
		if err != nil {
			t.Fatalf("record %s: %v", event.EventType, err)
		}
		if index == 0 {
			replayed, err := svc.RecordStockSerialEvent(serialID, event)
			if err != nil {
				t.Fatal(err)
			}
			if len(replayed.Events) != len(updated.Events) {
				t.Fatal("serial event retry duplicated event")
			}
			if _, err := svc.RecordStockSerialEvent(serialID, StockSerialEventInput{EventType: "note", Note: "different payload", IdempotencyKey: event.IdempotencyKey}); err == nil {
				t.Fatal("serial event idempotency key reuse was accepted")
			}
			stock, err := svc.ListStockItems()
			if err != nil {
				t.Fatal(err)
			}
			if stock[0].QuantityAvailable != 1 {
				t.Fatalf("open warranty case did not block available serial: %+v", stock[0])
			}
		}
		if index == 2 {
			stock, err := svc.ListStockItems()
			if err != nil {
				t.Fatal(err)
			}
			if stock[0].QuantityAvailable != 2 {
				t.Fatalf("repaired serial did not return to availability: %+v", stock[0])
			}
		}
	}
	serial, err := getStockSerial(svc.DB, serialID)
	if err != nil {
		t.Fatal(err)
	}
	if serial.WarrantyStatus != StockWarrantyClosed || len(serial.Events) < 5 {
		t.Fatalf("warranty event history incomplete: %+v", serial)
	}
	returned, err := svc.CreateSupplierReturn(SupplierReturnInput{StockItemID: items[0].ID, Quantity: 1, Reason: "Supplier replacement request", IdempotencyKey: "serial-return-test-001"})
	if err != nil {
		t.Fatal(err)
	}
	serials, err = svc.ListStockSerials()
	if err != nil {
		t.Fatal(err)
	}
	reserved := 0
	for _, serial := range serials {
		if serial.Status == StockSerialReturnReserved {
			reserved++
		}
	}
	if reserved != 1 {
		t.Fatalf("supplier return did not reserve one serial: %+v", serials)
	}
	if _, err := svc.SetSupplierReturnStatus(returned.ID, "approved", "Supplier approved RMA"); err != nil {
		t.Fatal(err)
	}
	courier, err := svc.CreateCourier(CourierInput{Name: "Serial Return Courier"})
	if err != nil {
		t.Fatal(err)
	}
	dispatch, err := svc.CreateSupplierReturnDispatch(returned.ID, SupplierReturnDispatchInput{CourierID: courier.ID, Waybill: "SERIAL-RETURN-001", IdempotencyKey: "serial-return-dispatch-001"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchCollected, "Courier collected return"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchInTransit, "Courier scan"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchDelivered, "Supplier received parcel"); err != nil {
		t.Fatal(err)
	}
	serials, err = svc.ListStockSerials()
	if err != nil {
		t.Fatal(err)
	}
	returnedSerials := 0
	for _, serial := range serials {
		if serial.Status == StockSerialReturned {
			returnedSerials++
		}
	}
	if returnedSerials != 1 {
		t.Fatalf("dispatch did not mark returned serial: %+v", serials)
	}
	if _, err := svc.SetSupplierReturnStatus(returned.ID, "rejected", "Supplier rejected warranty claim"); err != nil {
		t.Fatal(err)
	}
	serials, err = svc.ListStockSerials()
	if err != nil {
		t.Fatal(err)
	}
	available := 0
	for _, serial := range serials {
		if serial.Status == StockSerialAvailable {
			available++
		}
	}
	if available != 2 {
		t.Fatalf("rejected supplier return did not restore serial: %+v", serials)
	}
	if _, err := svc.DB.Exec("UPDATE stock_serial_events SET note='tampered' WHERE serial_id=?", serialID); err == nil {
		t.Fatal("serial event history was mutable")
	}
	if _, err := svc.DB.Exec("DELETE FROM stock_serial_events WHERE serial_id=?", serialID); err == nil {
		t.Fatal("serial event history was deletable")
	}
}
