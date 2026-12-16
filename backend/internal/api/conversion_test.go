package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"jobcard/internal/domain"
)

func TestQuotationConversionAPIRetryReturnsOriginalInvoice(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"

	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Quotation Conversion Retry API"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: status %d", clientResponse.StatusCode)
	}
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}

	draftResponse := do(t, http.MethodPost, base+"/documents",
		`{"type":"quotation","clientId":"`+client.ID+`","reference":"CONVERSION-RETRY-API","lines":[{"description":"Repair","qty":1,"unitPriceCents":12500}]}`,
		jsonHdr)
	if draftResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create quotation: status %d", draftResponse.StatusCode)
	}
	var quotation domain.Doc
	if err := json.NewDecoder(draftResponse.Body).Decode(&quotation); err != nil {
		t.Fatal(err)
	}

	issuedResponse := do(t, http.MethodPost, base+"/documents/"+quotation.ID+"/issue", `{"issueDate":"2026-12-16"}`, jsonHdr)
	if issuedResponse.StatusCode != http.StatusOK {
		t.Fatalf("issue quotation: status %d", issuedResponse.StatusCode)
	}

	convert := func() domain.Doc {
		t.Helper()
		response := do(t, http.MethodPost, base+"/quotations/"+quotation.ID+"/convert", "", nil)
		if response.StatusCode != http.StatusCreated {
			t.Fatalf("convert quotation: status %d", response.StatusCode)
		}
		var invoice domain.Doc
		if err := json.NewDecoder(response.Body).Decode(&invoice); err != nil {
			t.Fatal(err)
		}
		return invoice
	}

	first := convert()
	second := convert()
	if first.ID == "" || second.ID != first.ID || second.QuotationID == nil || *second.QuotationID != quotation.ID {
		t.Fatalf("conversion retry did not return original invoice: first=%+v second=%+v", first, second)
	}

	invoiceResponse := do(t, http.MethodGet, base+"/documents/"+first.ID, "", nil)
	if invoiceResponse.StatusCode != http.StatusOK {
		t.Fatalf("get converted invoice: status %d", invoiceResponse.StatusCode)
	}
	var persisted domain.Doc
	if err := json.NewDecoder(invoiceResponse.Body).Decode(&persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.ID != first.ID || persisted.QuotationID == nil || *persisted.QuotationID != quotation.ID {
		t.Fatalf("persisted conversion link changed: %+v", persisted)
	}
}
