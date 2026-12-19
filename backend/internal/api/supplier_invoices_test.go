package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func TestSupplierInvoiceAndPaymentHTTPWorkflow(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1/stock"
	supplierResponse := do(t, http.MethodPost, base+"/suppliers", `{"name":"Supplier Invoice API Supplier","paymentTermsDays":30}`, jsonHdr)
	if supplierResponse.StatusCode != http.StatusCreated {
		t.Fatalf("supplier status=%d", supplierResponse.StatusCode)
	}
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResponse.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResponse.Body.Close()

	purchasePayload := `{"supplierId":"` + supplier.ID + `","orderDate":"2026-12-17","lines":[{"description":"SSD","quantity":2,"unitCostCents":10000,"markupPercent":10}]}`
	purchaseResponse := do(t, http.MethodPost, base+"/purchases", purchasePayload, jsonHdr)
	if purchaseResponse.StatusCode != http.StatusCreated {
		t.Fatalf("purchase status=%d", purchaseResponse.StatusCode)
	}
	var purchase core.Purchase
	if err := json.NewDecoder(purchaseResponse.Body).Decode(&purchase); err != nil {
		t.Fatal(err)
	}
	purchaseResponse.Body.Close()
	ordered := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"ordered"}`, jsonHdr)
	if ordered.StatusCode != http.StatusOK {
		t.Fatalf("order status=%d", ordered.StatusCode)
	}
	ordered.Body.Close()

	invoicePayload := `{"invoiceNumber":"INV-1001","invoiceDate":"2026-12-17","dueDate":"2027-01-16","subtotalCents":20000,"taxCents":3000,"notes":"API supplier invoice"}`
	req, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/supplier-invoices", strings.NewReader(invoicePayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "supplier-invoice-http-001")
	createdResponse, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if createdResponse.StatusCode != http.StatusCreated {
		t.Fatalf("supplier invoice create status=%d", createdResponse.StatusCode)
	}
	var invoice core.SupplierInvoice
	if err := json.NewDecoder(createdResponse.Body).Decode(&invoice); err != nil {
		t.Fatal(err)
	}
	createdResponse.Body.Close()
	if invoice.Status != "unpaid" || invoice.TotalCents != 23000 || invoice.BalanceCents != 23000 || len(invoice.Events) != 1 {
		t.Fatalf("supplier invoice=%+v", invoice)
	}

	retryReq, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/supplier-invoices", strings.NewReader(invoicePayload))
	retryReq.Header.Set("Content-Type", "application/json")
	retryReq.Header.Set("Idempotency-Key", "supplier-invoice-http-001")
	retryResponse, err := http.DefaultClient.Do(retryReq)
	if err != nil {
		t.Fatal(err)
	}
	var repeated core.SupplierInvoice
	if err := json.NewDecoder(retryResponse.Body).Decode(&repeated); err != nil {
		t.Fatal(err)
	}
	retryResponse.Body.Close()
	if repeated.ID != invoice.ID {
		t.Fatalf("invoice retry created another row: %+v", repeated)
	}

	listed := do(t, http.MethodGet, base+"/purchases/"+purchase.ID+"/supplier-invoices", "", nil)
	var purchaseInvoices []core.SupplierInvoice
	if err := json.NewDecoder(listed.Body).Decode(&purchaseInvoices); err != nil {
		t.Fatal(err)
	}
	listed.Body.Close()
	if len(purchaseInvoices) != 1 || purchaseInvoices[0].ID != invoice.ID {
		t.Fatalf("purchase supplier invoices=%+v", purchaseInvoices)
	}

	paymentPayload := `{"date":"2026-12-18","amountCents":8000,"method":"EFT","reference":"EFT-1001","notes":"First instalment"}`
	paymentReq, _ := http.NewRequest(http.MethodPost, base+"/supplier-invoices/"+invoice.ID+"/payments", strings.NewReader(paymentPayload))
	paymentReq.Header.Set("Content-Type", "application/json")
	paymentReq.Header.Set("Idempotency-Key", "supplier-payment-http-001")
	paymentResponse, err := http.DefaultClient.Do(paymentReq)
	if err != nil {
		t.Fatal(err)
	}
	if paymentResponse.StatusCode != http.StatusCreated {
		t.Fatalf("supplier payment status=%d", paymentResponse.StatusCode)
	}
	var partial core.SupplierInvoice
	if err := json.NewDecoder(paymentResponse.Body).Decode(&partial); err != nil {
		t.Fatal(err)
	}
	paymentResponse.Body.Close()
	if partial.Status != "partially_paid" || partial.PaidCents != 8000 || partial.BalanceCents != 15000 || len(partial.Payments) != 1 || len(partial.Events) != 2 {
		t.Fatalf("partial supplier payment=%+v", partial)
	}

	overpayReq, _ := http.NewRequest(http.MethodPost, base+"/supplier-invoices/"+invoice.ID+"/payments", strings.NewReader(`{"date":"2026-12-18","amountCents":15001,"method":"EFT"}`))
	overpayReq.Header.Set("Content-Type", "application/json")
	overpayReq.Header.Set("Idempotency-Key", "supplier-payment-overpay-http-001")
	overpay, err := http.DefaultClient.Do(overpayReq)
	if err != nil {
		t.Fatal(err)
	}
	if overpay.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("supplier overpayment status=%d", overpay.StatusCode)
	}
	overpay.Body.Close()

	finalReq, _ := http.NewRequest(http.MethodPost, base+"/supplier-invoices/"+invoice.ID+"/payments", strings.NewReader(`{"date":"2026-12-19","amountCents":15000,"method":"Card"}`))
	finalReq.Header.Set("Content-Type", "application/json")
	finalReq.Header.Set("Idempotency-Key", "supplier-payment-http-002")
	finalResponse, err := http.DefaultClient.Do(finalReq)
	if err != nil {
		t.Fatal(err)
	}
	var paid core.SupplierInvoice
	if err := json.NewDecoder(finalResponse.Body).Decode(&paid); err != nil {
		t.Fatal(err)
	}
	finalResponse.Body.Close()
	if finalResponse.StatusCode != http.StatusCreated || paid.Status != "paid" || paid.BalanceCents != 0 || len(paid.Payments) != 2 {
		t.Fatalf("paid supplier invoice status=%d value=%+v", finalResponse.StatusCode, paid)
	}

	supplierInvoices := do(t, http.MethodGet, base+"/suppliers/"+supplier.ID+"/invoices", "", nil)
	var allInvoices []core.SupplierInvoice
	if err := json.NewDecoder(supplierInvoices.Body).Decode(&allInvoices); err != nil {
		t.Fatal(err)
	}
	supplierInvoices.Body.Close()
	if len(allInvoices) != 1 || allInvoices[0].PaidCents != 23000 {
		t.Fatalf("supplier invoice list=%+v", allInvoices)
	}

	voidPaid := do(t, http.MethodPost, base+"/supplier-invoices/"+invoice.ID+"/void", `{"reason":"mistake"}`, jsonHdr)
	if voidPaid.StatusCode != http.StatusConflict {
		t.Fatalf("void paid invoice status=%d", voidPaid.StatusCode)
	}
	voidPaid.Body.Close()
}

func TestSupplierInvoiceCanBeVoidedOnlyBeforePayment(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1/stock"
	supplierResponse := do(t, http.MethodPost, base+"/suppliers", `{"name":"Supplier Void API Supplier"}`, jsonHdr)
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResponse.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResponse.Body.Close()
	purchaseResponse := do(t, http.MethodPost, base+"/purchases", `{"supplierId":"`+supplier.ID+`","orderDate":"2026-12-17","lines":[{"description":"RAM","quantity":1,"unitCostCents":5000,"markupPercent":8}]}`, jsonHdr)
	var purchase core.Purchase
	if err := json.NewDecoder(purchaseResponse.Body).Decode(&purchase); err != nil {
		t.Fatal(err)
	}
	purchaseResponse.Body.Close()
	ordered := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"ordered"}`, jsonHdr)
	ordered.Body.Close()
	req, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/supplier-invoices", strings.NewReader(`{"invoiceNumber":"VOID-100","invoiceDate":"2026-12-17","dueDate":"2026-12-17","subtotalCents":5000,"taxCents":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "supplier-invoice-void-http-001")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var invoice core.SupplierInvoice
	if err := json.NewDecoder(response.Body).Decode(&invoice); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("invoice create status=%d", response.StatusCode)
	}
	voided := do(t, http.MethodPost, base+"/supplier-invoices/"+invoice.ID+"/void", `{"reason":"Duplicate entry"}`, jsonHdr)
	if voided.StatusCode != http.StatusOK {
		t.Fatalf("void unpaid invoice status=%d", voided.StatusCode)
	}
	voided.Body.Close()
	voidedRetry := do(t, http.MethodPost, base+"/supplier-invoices/"+invoice.ID+"/void", `{"reason":"Duplicate entry"}`, jsonHdr)
	if voidedRetry.StatusCode != http.StatusOK {
		t.Fatalf("same-reason supplier invoice void retry=%d", voidedRetry.StatusCode)
	}
	voidedRetry.Body.Close()
}
