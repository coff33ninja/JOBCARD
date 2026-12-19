package core

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestSupplierReturnCourierDispatchLifecycleProofsAndAudit(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-18" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	supplier, err := svc.CreateSupplier(SupplierInput{Name: "Dispatch Test Supplier", PaymentTermsDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	courier, err := svc.CreateCourier(CourierInput{Name: "Dispatch Test Courier"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := svc.CreateStockIntake(StockIntakeInput{Source: "purchase", Supplier: supplier.Name, SupplierID: supplier.ID, Items: []StockIntakeLineInput{{Description: "Return HDD", Quantity: 4, UnitCostCents: 20000, MarkupPercent: 9}}})
	if err != nil {
		t.Fatal(err)
	}
	ret, err := svc.CreateSupplierReturn(SupplierReturnInput{StockItemID: items[0].ID, Quantity: 2, Reason: "Damaged on arrival", IdempotencyKey: "dispatch-return-create-001"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnStatus(ret.ID, "dispatched", "Manual courier-free dispatch"); err == nil {
		t.Fatal("return dispatched without a courier booking")
	}
	if _, err := svc.SetSupplierReturnStatus(ret.ID, "approved", "Supplier approved RMA"); err != nil {
		t.Fatal(err)
	}
	input := SupplierReturnDispatchInput{CourierID: courier.ID, Waybill: "RMA-WB-001", ExpectedDeliveryAt: "2026-12-20T12:00:00Z", Notes: "Supplier RMA 456", IdempotencyKey: "dispatch-create-core-001"}
	dispatch, err := svc.CreateSupplierReturnDispatch(ret.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := svc.CreateSupplierReturnDispatch(ret.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if replay.ID != dispatch.ID || len(replay.Events) != 1 {
		t.Fatalf("dispatch idempotent replay mismatch: %+v", replay)
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchDelivered, "Skip courier collection"); err == nil {
		t.Fatal("invalid booked-to-delivered transition was accepted")
	}
	changed := input
	changed.Waybill = "DIFFERENT-WAYBILL"
	if _, err := svc.CreateSupplierReturnDispatch(ret.ID, changed); err == nil {
		t.Fatal("second dispatch for the same return was accepted")
	}
	if _, err := svc.SetSupplierReturnStatus(ret.ID, "accepted", "Supplier accepted early"); err == nil {
		t.Fatal("supplier accepted before courier delivery")
	}
	collected, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchCollected, "Courier collected parcel")
	if err != nil {
		t.Fatal(err)
	}
	collectedRetry, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchCollected, "Courier collected parcel")
	if err != nil || len(collectedRetry.Events) != len(collected.Events) {
		t.Fatalf("same dispatch status retry duplicated events: first=%d retry=%d err=%v", len(collected.Events), len(collectedRetry.Events), err)
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchCollected, "Different note"); err == nil {
		t.Fatal("same dispatch status accepted a changed event note")
	}
	stock, err := svc.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if stock[0].QuantityReceived != 2 || stock[0].QuantityAvailable != 2 {
		t.Fatalf("collection did not dispatch stock: %+v", stock[0])
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchInTransit, "Courier scan"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(dispatch.ID, SupplierReturnDispatchDelivered, "Supplier received parcel"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnStatus(ret.ID, "accepted", "Supplier accepted goods"); err != nil {
		t.Fatal(err)
	}
	proofData := []byte("%PDF-1.7\nProof test\n")
	storagePath := filepath.ToSlash(filepath.Join("attachments", "supplier-returns", ret.ID, dispatch.ID, "receipt", "proof.pdf"))
	absolute := filepath.Join(svc.DataDir, filepath.FromSlash(storagePath))
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absolute, proofData, 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(proofData)
	proof := SupplierReturnDispatchProof{ID: "dispatch-proof-001", DispatchID: dispatch.ID, ProofType: "receipt", OriginalFilename: "receipt.pdf", StoragePath: storagePath, MimeType: "application/pdf", SizeBytes: int64(len(proofData)), SHA256: hex.EncodeToString(sum[:]), UploadedAt: "2026-12-18T12:00:00Z"}
	if err := svc.CreateSupplierReturnDispatchProof(proof); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateSupplierReturnDispatchProof(proof); err == nil {
		t.Fatal("duplicate proof metadata was accepted")
	}
	dispatches, err := svc.ListSupplierReturnDispatches()
	if err != nil {
		t.Fatal(err)
	}
	if len(dispatches) != 1 || dispatches[0].Status != SupplierReturnDispatchDelivered || len(dispatches[0].Proofs) != 1 {
		t.Fatalf("dispatch list/proofs mismatch: %+v", dispatches)
	}
	if _, err := svc.DB.Exec("UPDATE stock_return_dispatch_proofs SET original_filename='tampered.pdf' WHERE id=?", proof.ID); err == nil {
		t.Fatal("dispatch proof metadata was mutable")
	}
	if _, err := svc.DB.Exec("DELETE FROM stock_return_dispatch_proofs WHERE id=?", proof.ID); err == nil {
		t.Fatal("dispatch proof metadata was deletable")
	}
	if _, err := svc.DB.Exec("UPDATE stock_return_dispatches SET waybill='TAMPERED' WHERE id=?", dispatch.ID); err == nil {
		t.Fatal("dispatch courier/waybill details were mutable")
	}
	if _, err := svc.DB.Exec("UPDATE stock_return_dispatch_events SET note='tampered' WHERE dispatch_id=?", dispatch.ID); err == nil {
		t.Fatal("dispatch event history was mutable")
	}
	diagnostics, err := svc.DiagnoseAttachments()
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics.CheckedRecords != 1 || len(diagnostics.Findings) != 0 {
		t.Fatalf("proof attachment diagnostics=%+v", diagnostics)
	}
	second, err := svc.CreateSupplierReturn(SupplierReturnInput{StockItemID: items[0].ID, Quantity: 1, Reason: "Second return", IdempotencyKey: "dispatch-return-create-002"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnStatus(second.ID, "approved", "Second RMA approved"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSupplierReturnDispatch(second.ID, SupplierReturnDispatchInput{CourierID: courier.ID, Waybill: "RMA-WB-001", IdempotencyKey: "dispatch-create-core-002"}); err == nil {
		t.Fatal("duplicate courier waybill was accepted")
	}
	secondDispatch, err := svc.CreateSupplierReturnDispatch(second.ID, SupplierReturnDispatchInput{CourierID: courier.ID, Waybill: "RMA-WB-002", IdempotencyKey: "dispatch-create-core-002"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSupplierReturnDispatchStatus(secondDispatch.ID, SupplierReturnDispatchCancelled, "Courier booking cancelled"); err != nil {
		t.Fatal(err)
	}
	returns, err := svc.ListSupplierReturns()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range returns {
		if row.ID == second.ID {
			second = row
			break
		}
	}
	if second.Status != "cancelled" {
		t.Fatalf("cancelled booking did not cancel return: %+v", second)
	}
	stock, err = svc.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if stock[0].QuantityAvailable != 2 {
		t.Fatalf("cancelled booking did not release reserved stock: %+v", stock[0])
	}
}
