package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func TestSupplierPaymentBatchHTTPAllocatesOneRemittanceAcrossInvoices(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1/stock"
	supplierResp := do(t, http.MethodPost, base+"/suppliers", `{"name":"Batch API Supplier"}`, jsonHdr)
	if supplierResp.StatusCode != http.StatusCreated {
		t.Fatalf("supplier status=%d", supplierResp.StatusCode)
	}
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResp.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResp.Body.Close()
	purchaseBody, _ := json.Marshal(map[string]any{"supplierId": supplier.ID, "orderDate": "2026-12-18", "lines": []map[string]any{{"description": "SSD", "quantity": 2, "unitCostCents": 10000, "markupPercent": 10}}})
	purchaseReq, _ := http.NewRequest(http.MethodPost, base+"/purchases", strings.NewReader(string(purchaseBody)))
	purchaseReq.Header.Set("Content-Type", "application/json")
	purchaseReq.Header.Set("Idempotency-Key", "batch-api-purchase-001")
	purchaseResp, err := http.DefaultClient.Do(purchaseReq)
	if err != nil {
		t.Fatal(err)
	}
	if purchaseResp.StatusCode != http.StatusCreated {
		t.Fatalf("purchase status=%d", purchaseResp.StatusCode)
	}
	var purchase core.Purchase
	if err := json.NewDecoder(purchaseResp.Body).Decode(&purchase); err != nil {
		t.Fatal(err)
	}
	purchaseResp.Body.Close()
	statusResp := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"ordered"}`, jsonHdr)
	statusResp.Body.Close()
	createInvoice := func(number, key string) core.SupplierInvoice {
		body, _ := json.Marshal(map[string]any{"invoiceNumber": number, "invoiceDate": "2026-12-18", "dueDate": "2027-01-17", "subtotalCents": 20000, "taxCents": 3000})
		req, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/supplier-invoices", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("invoice %s status=%d", number, resp.StatusCode)
		}
		defer resp.Body.Close()
		var invoice core.SupplierInvoice
		if err := json.NewDecoder(resp.Body).Decode(&invoice); err != nil {
			t.Fatal(err)
		}
		return invoice
	}
	first := createInvoice("BATCH-API-001", "batch-api-invoice-001")
	second := createInvoice("BATCH-API-002", "batch-api-invoice-002")
	body, _ := json.Marshal(map[string]any{"date": "2026-12-18", "method": "EFT", "reference": "BANK-REM-API-001", "notes": "One transfer for two invoices", "allocations": []map[string]any{
		{"supplierInvoiceId": first.ID, "amountCents": 12500}, {"supplierInvoiceId": second.ID, "amountCents": 22500},
	}})
	req, _ := http.NewRequest(http.MethodPost, base+"/suppliers/"+supplier.ID+"/payment-batches", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "batch-api-create-001")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("payment batch status=%d", resp.StatusCode)
	}
	var batch core.SupplierPaymentBatch
	if err := json.NewDecoder(resp.Body).Decode(&batch); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if batch.Status != "posted" || batch.TotalAmountCents != 35000 || len(batch.Allocations) != 2 {
		t.Fatalf("payment batch=%+v", batch)
	}
	retryReq, _ := http.NewRequest(http.MethodPost, base+"/suppliers/"+supplier.ID+"/payment-batches", strings.NewReader(string(body)))
	retryReq.Header.Set("Content-Type", "application/json")
	retryReq.Header.Set("Idempotency-Key", "batch-api-create-001")
	retry, err := http.DefaultClient.Do(retryReq)
	if err != nil {
		t.Fatal(err)
	}
	var repeated core.SupplierPaymentBatch
	if retry.StatusCode != http.StatusCreated {
		t.Fatalf("idempotent retry status=%d", retry.StatusCode)
	}
	if err := json.NewDecoder(retry.Body).Decode(&repeated); err != nil {
		t.Fatal(err)
	}
	retry.Body.Close()
	if repeated.ID != batch.ID {
		t.Fatalf("retry created a different batch: %+v", repeated)
	}
	listed := do(t, http.MethodGet, base+"/suppliers/"+supplier.ID+"/payment-batches", "", nil)
	if listed.StatusCode != http.StatusOK {
		t.Fatalf("batch list status=%d", listed.StatusCode)
	}
	var batches []core.SupplierPaymentBatch
	if err := json.NewDecoder(listed.Body).Decode(&batches); err != nil {
		t.Fatal(err)
	}
	listed.Body.Close()
	if len(batches) != 1 || batches[0].ID != batch.ID {
		t.Fatalf("batch list=%+v", batches)
	}
	invoiceList := do(t, http.MethodGet, base+"/suppliers/"+supplier.ID+"/invoices", "", nil)
	var invoices []core.SupplierInvoice
	if err := json.NewDecoder(invoiceList.Body).Decode(&invoices); err != nil {
		t.Fatal(err)
	}
	invoiceList.Body.Close()
	if len(invoices) != 2 {
		t.Fatalf("supplier invoice list=%+v", invoices)
	}
	for _, invoice := range invoices {
		if invoice.PaidCents == 0 || len(invoice.Payments) != 1 || invoice.Payments[0].PaymentBatchID != batch.ID || invoice.Payments[0].PaymentBatchReference != "BANK-REM-API-001" {
			t.Fatalf("invoice batch payment linkage=%+v", invoice)
		}
	}
}
