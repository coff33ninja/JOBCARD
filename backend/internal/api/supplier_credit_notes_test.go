package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func TestSupplierCreditNoteHTTPRouteAndIdempotency(t *testing.T) {
	ts := testServer(t, "")
	invoice, _ := createSupplierInvoicePaymentForAttachmentTest(t, ts)
	url := ts.URL + "/api/v1/stock/supplier-invoices/" + invoice.ID + "/credit-notes"
	body := `{"creditNoteNumber":"CN-API-001","creditDate":"2026-12-19","subtotalCents":5000,"taxCents":750,"reason":"Returned defective stock"}`
	request := func(key string) *httptest.ResponseRecorder {
		req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		ts.Config.Handler.ServeHTTP(rec, req)
		return rec
	}
	first := request("supplier-credit-http-001")
	if first.Code != http.StatusCreated {
		t.Fatalf("credit note status=%d body=%s", first.Code, first.Body.String())
	}
	var updated core.SupplierInvoice
	if err := json.Unmarshal(first.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.PaidCents != 5000 || updated.CreditedCents != 5750 || updated.BalanceCents != 750 || updated.Status != "partially_paid" || len(updated.CreditNotes) != 1 {
		t.Fatalf("credit note response=%+v", updated)
	}
	retry := request("supplier-credit-http-001")
	if retry.Code != http.StatusCreated {
		t.Fatalf("credit note retry status=%d body=%s", retry.Code, retry.Body.String())
	}
	var repeated core.SupplierInvoice
	if err := json.Unmarshal(retry.Body.Bytes(), &repeated); err != nil {
		t.Fatal(err)
	}
	if repeated.CreditedCents != 5750 || len(repeated.CreditNotes) != 1 {
		t.Fatalf("credit note retry duplicated ledger: %+v", repeated)
	}

	overBody := `{"creditNoteNumber":"CN-API-OVER","creditDate":"2026-12-19","subtotalCents":1000,"taxCents":0,"reason":"Over credit"}`
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(overBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "supplier-credit-http-002")
	rec := httptest.NewRecorder()
	ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "SUPPLIER_CREDIT_NOTE_EXCEEDS_BALANCE") {
		t.Fatalf("over credit status=%d body=%s", rec.Code, rec.Body.String())
	}
}
