package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func TestSupplierPaymentReversalHTTPRouteAndIdempotency(t *testing.T) {
	ts := testServer(t, "")
	invoice, payment := createSupplierInvoicePaymentForAttachmentTest(t, ts)
	url := ts.URL + "/api/v1/stock/supplier-invoices/" + invoice.ID + "/payments/" + payment.ID + "/reversals"
	body := `{"date":"2026-12-19","amountCents":1000,"reason":"Supplier refunded part of an overcharge"}`
	request := func(key string) *httptest.ResponseRecorder {
		req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		ts.Config.Handler.ServeHTTP(rec, req)
		return rec
	}
	first := request("supplier-reversal-http-001")
	if first.Code != http.StatusCreated {
		t.Fatalf("reversal status=%d body=%s", first.Code, first.Body.String())
	}
	var updated core.SupplierInvoice
	if err := json.Unmarshal(first.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.PaidCents != 4000 || updated.BalanceCents != 7500 || updated.Status != "partially_paid" || updated.Payments[0].ReversedCents != 1000 {
		t.Fatalf("reversal response=%+v", updated)
	}
	retry := request("supplier-reversal-http-001")
	if retry.Code != http.StatusCreated {
		t.Fatalf("reversal retry status=%d body=%s", retry.Code, retry.Body.String())
	}
	var repeated core.SupplierInvoice
	if err := json.Unmarshal(retry.Body.Bytes(), &repeated); err != nil {
		t.Fatal(err)
	}
	if repeated.PaidCents != 4000 || len(repeated.Payments[0].Reversals) != 1 {
		t.Fatalf("reversal retry duplicated ledger: %+v", repeated)
	}

	wrong := strings.Replace(url, "/payments/"+payment.ID+"/", "/payments/other-payment/", 1)
	req, _ := http.NewRequest(http.MethodPost, wrong, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "supplier-reversal-http-002")
	rec := httptest.NewRecorder()
	ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("mismatched payment reversal status=%d body=%s", rec.Code, rec.Body.String())
	}
}
