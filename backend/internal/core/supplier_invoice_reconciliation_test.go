package core

import (
	"errors"
	"net/http"
	"testing"
)

func TestSupplierInvoiceLineReconciliationAndImmutableSnapshot(t *testing.T) {
	s := newTestService(t)
	purchase, _, _ := shipmentFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, SupplierInvoiceInput{
		InvoiceNumber: "RECON-001", InvoiceDate: "2026-12-17", DueDate: "2027-01-16",
		SubtotalCents: 40000, TaxCents: 6000,
	}, "supplier-reconcile-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	input := SupplierInvoiceReconciliationInput{Lines: []SupplierInvoiceReconciliationLineInput{
		{PurchaseLineID: purchase.Lines[0].ID, Description: "SSD 1TB", Quantity: 2, SubtotalCents: 20000, TaxCents: 3000},
		{PurchaseLineID: purchase.Lines[1].ID, Description: "Laptop battery", Quantity: 1, SubtotalCents: 20000, TaxCents: 3000},
	}}
	got, err := s.ReconcileSupplierInvoice(invoice.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 2 || got.Lines[0].UnitPriceVarianceCents != 0 || got.Lines[1].UnitPriceVarianceCents != 0 || got.Lines[0].NotYetReceivedQuantity != 0 {
		t.Fatalf("unexpected reconciliation snapshot: %+v", got)
	}
	loaded, err := s.GetSupplierInvoiceReconciliation(invoice.ID)
	if err != nil || len(loaded.Lines) != 2 || loaded.Lines[0].PreviouslyBilledQuantity != 0 {
		t.Fatalf("loaded reconciliation=%+v err=%v", loaded, err)
	}
	retry, err := s.ReconcileSupplierInvoice(invoice.ID, input)
	if err != nil || retry.ID != got.ID {
		t.Fatalf("identical reconciliation retry=%+v err=%v", retry, err)
	}
	changed := input
	changed.Lines = append([]SupplierInvoiceReconciliationLineInput(nil), input.Lines...)
	changed.Lines[0].Description = "Changed after posting"
	if _, err := s.ReconcileSupplierInvoice(invoice.ID, changed); err == nil {
		t.Fatal("changed reconciliation payload was accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Code != "SUPPLIER_INVOICE_ALREADY_RECONCILED" {
			t.Fatalf("changed reconciliation error=%v", err)
		}
	}
	if _, err := s.DB.Exec("UPDATE supplier_invoice_reconciliation_lines SET quantity=99 WHERE reconciliation_id=?", got.ID); err == nil {
		t.Fatal("reconciliation lines were mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM supplier_invoice_reconciliations WHERE id=?", got.ID); err == nil {
		t.Fatal("reconciliation header could be deleted")
	}
}

func TestSupplierInvoiceReconciliationRejectsMismatchesAndOverbilling(t *testing.T) {
	s := newTestService(t)
	purchase, _, _ := shipmentFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, SupplierInvoiceInput{
		InvoiceNumber: "RECON-002", InvoiceDate: "2026-12-17", DueDate: "2027-01-16", SubtotalCents: 40000, TaxCents: 6000,
	}, "supplier-reconcile-invoice-002")
	if err != nil {
		t.Fatal(err)
	}
	line := purchase.Lines[0]
	wrongTotal := SupplierInvoiceReconciliationInput{Lines: []SupplierInvoiceReconciliationLineInput{
		{PurchaseLineID: line.ID, Description: "SSD", Quantity: 2, SubtotalCents: 19999, TaxCents: 3000},
		{PurchaseLineID: purchase.Lines[1].ID, Description: "Battery", Quantity: 1, SubtotalCents: 20000, TaxCents: 3000},
	}}
	if _, err := s.ReconcileSupplierInvoice(invoice.ID, wrongTotal); err == nil {
		t.Fatal("header/line total mismatch accepted")
	}
	overQty := SupplierInvoiceReconciliationInput{Lines: []SupplierInvoiceReconciliationLineInput{
		{PurchaseLineID: line.ID, Description: "SSD", Quantity: 3, SubtotalCents: 30000, TaxCents: 4500},
		{PurchaseLineID: purchase.Lines[1].ID, Description: "Battery", Quantity: 1, SubtotalCents: 20000, TaxCents: 1500},
	}}
	if _, err := s.ReconcileSupplierInvoice(invoice.ID, overQty); err == nil {
		t.Fatal("invoice quantity exceeding ordered quantity accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != http.StatusConflict || ae.Code != "SUPPLIER_INVOICE_QUANTITY_EXCEEDED" {
			t.Fatalf("overbill error=%v", err)
		}
	}
	duplicate := SupplierInvoiceReconciliationInput{Lines: []SupplierInvoiceReconciliationLineInput{
		{PurchaseLineID: line.ID, Description: "SSD", Quantity: 1, SubtotalCents: 10000, TaxCents: 1500},
		{PurchaseLineID: line.ID, Description: "SSD again", Quantity: 1, SubtotalCents: 10000, TaxCents: 1500},
		{PurchaseLineID: purchase.Lines[1].ID, Description: "Battery", Quantity: 1, SubtotalCents: 20000, TaxCents: 3000},
	}}
	if _, err := s.ReconcileSupplierInvoice(invoice.ID, duplicate); err == nil {
		t.Fatal("duplicate purchase line accepted")
	}
	if _, err := s.GetSupplierInvoiceReconciliation(invoice.ID); err == nil {
		t.Fatal("failed reconciliation left a partial record")
	}
}

func TestSupplierInvoiceReconciliationAuditFailureRollsBack(t *testing.T) {
	s := newTestService(t)
	purchase, _, _ := shipmentFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, SupplierInvoiceInput{
		InvoiceNumber: "RECON-003", InvoiceDate: "2026-12-17", DueDate: "2027-01-16", SubtotalCents: 40000, TaxCents: 6000,
	}, "supplier-reconcile-invoice-003")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("CREATE TRIGGER fail_supplier_reconciliation_audit BEFORE INSERT ON audit_log WHEN NEW.action='supplier_invoice_reconciled' BEGIN SELECT RAISE(ABORT,'injected reconciliation audit failure'); END"); err != nil {
		t.Fatal(err)
	}
	input := SupplierInvoiceReconciliationInput{Lines: []SupplierInvoiceReconciliationLineInput{
		{PurchaseLineID: purchase.Lines[0].ID, Description: "SSD", Quantity: 2, SubtotalCents: 20000, TaxCents: 3000},
		{PurchaseLineID: purchase.Lines[1].ID, Description: "Battery", Quantity: 1, SubtotalCents: 20000, TaxCents: 3000},
	}}
	if _, err := s.ReconcileSupplierInvoice(invoice.ID, input); err == nil {
		t.Fatal("expected audit failure")
	}
	var headers, lines int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM supplier_invoice_reconciliations WHERE supplier_invoice_id=?", invoice.ID).Scan(&headers); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM supplier_invoice_reconciliation_lines").Scan(&lines); err != nil {
		t.Fatal(err)
	}
	if headers != 0 || lines != 0 {
		t.Fatalf("partial reconciliation survived rollback: headers=%d lines=%d", headers, lines)
	}
}

func TestSupplierInvoiceReconciliationSnapshotsUnreceivedAndCumulativeBilledQuantity(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{Name: "Unreceived reconciliation supplier"})
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(PurchaseInput{SupplierID: supplier.ID, OrderDate: "2026-12-17", Lines: []PurchaseLineInput{
		{Description: "NVMe SSD", Quantity: 2, UnitCostCents: 10000, MarkupPercent: 10},
	}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseStatus(purchase.ID, "ordered"); err != nil {
		t.Fatal(err)
	}
	var purchaseStatusEvents int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='purchase_status_changed' AND target=?", purchase.ID).Scan(&purchaseStatusEvents); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPurchaseStatus(purchase.ID, "ordered"); err == nil {
		t.Fatal("same purchase status was accepted twice")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Code != "PURCHASE_STATUS_CONFLICT" {
			t.Fatalf("same purchase status retry error=%v", err)
		}
	}
	var purchaseStatusEventsAfter int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='purchase_status_changed' AND target=?", purchase.ID).Scan(&purchaseStatusEventsAfter); err != nil {
		t.Fatal(err)
	}
	if purchaseStatusEventsAfter != purchaseStatusEvents {
		t.Fatalf("duplicate purchase status audit events: before=%d after=%d", purchaseStatusEvents, purchaseStatusEventsAfter)
	}
	first, err := s.CreateSupplierInvoice(purchase.ID, SupplierInvoiceInput{InvoiceNumber: "UNREC-001", InvoiceDate: "2026-12-17", DueDate: "2027-01-16", SubtotalCents: 11000, TaxCents: 1650}, "supplier-unreceived-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	firstResult, err := s.ReconcileSupplierInvoice(first.ID, SupplierInvoiceReconciliationInput{Lines: []SupplierInvoiceReconciliationLineInput{
		{PurchaseLineID: purchase.Lines[0].ID, Description: "NVMe SSD", Quantity: 1, SubtotalCents: 11000, TaxCents: 1650},
	}})
	if err != nil {
		t.Fatal(err)
	}
	line := firstResult.Lines[0]
	if line.UnitPriceVarianceCents != 1000 || line.NotYetReceivedQuantity != 1 || line.ReceivedQuantity != 0 {
		t.Fatalf("unreceived/price variance snapshot=%+v", line)
	}
	if _, err := s.ReceivePurchase(purchase.ID, ReceivePurchaseInput{Lines: []PurchaseReceiptLineInput{{LineID: purchase.Lines[0].ID, Quantity: 2}}}, "supplier-reconciliation-receipt-001"); err != nil {
		t.Fatal(err)
	}
	loadedAfterReceipt, err := s.GetSupplierInvoiceReconciliation(first.ID)
	if err != nil || loadedAfterReceipt.Lines[0].ReceivedQuantity != 0 || loadedAfterReceipt.Lines[0].NotYetReceivedQuantity != 1 {
		t.Fatalf("reconciliation snapshot changed after stock receipt: %+v err=%v", loadedAfterReceipt, err)
	}
	second, err := s.CreateSupplierInvoice(purchase.ID, SupplierInvoiceInput{InvoiceNumber: "UNREC-002", InvoiceDate: "2026-12-18", DueDate: "2027-01-17", SubtotalCents: 22000, TaxCents: 3300}, "supplier-unreceived-invoice-002")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ReconcileSupplierInvoice(second.ID, SupplierInvoiceReconciliationInput{Lines: []SupplierInvoiceReconciliationLineInput{
		{PurchaseLineID: purchase.Lines[0].ID, Description: "NVMe SSD", Quantity: 2, SubtotalCents: 22000, TaxCents: 3300},
	}})
	var ae *AppError
	if !errors.As(err, &ae) || ae.Code != "SUPPLIER_INVOICE_QUANTITY_EXCEEDED" {
		t.Fatalf("cumulative overbilling error=%v", err)
	}
	loaded, err := s.GetSupplierInvoiceReconciliation(first.ID)
	if err != nil || loaded.Lines[0].NotYetReceivedQuantity != 1 {
		t.Fatalf("reconciliation snapshot changed after later activity: %+v err=%v", loaded, err)
	}
}
