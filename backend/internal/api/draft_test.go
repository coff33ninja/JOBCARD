package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/domain"
)

func TestDocumentDiscountsHTTPCreateUpdateAndValidation(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Discount API Client"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client status %d", clientResponse.StatusCode)
	}
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	clientResponse.Body.Close()
	settingsResponse := do(t, http.MethodGet, base+"/settings", "", nil)
	var settings domain.Settings
	if err := json.NewDecoder(settingsResponse.Body).Decode(&settings); err != nil {
		t.Fatal(err)
	}
	settingsResponse.Body.Close()
	body := `{"type":"invoice","clientId":"` + client.ID + `","reference":"Discount API","documentDiscountBasisPoints":1000,"lines":[{"description":"Service A","qty":1,"unitPriceCents":10000,"discountBasisPoints":1000},{"description":"Part B","qty":1,"unitPriceCents":5000,"discountBasisPoints":2000}]}`
	createdResponse := do(t, http.MethodPost, base+"/documents", body, jsonHdr)
	if createdResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create discounted draft status %d", createdResponse.StatusCode)
	}
	var created domain.Doc
	if err := json.NewDecoder(createdResponse.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	createdResponse.Body.Close()
	expectedTax := domain.Round(11700 * settings.TaxRate)
	if created.SubtotalCents != 15000 || created.DiscountCents != 3300 || created.DocumentDiscountCents != 1300 || created.TaxCents != expectedTax || created.TotalCents != 11700+expectedTax {
		t.Fatalf("discounted HTTP response: %+v", created)
	}
	if len(created.Lines) != 2 || created.Lines[0].DiscountCents != 1000 || created.Lines[0].TotalCents != 9000 {
		t.Fatalf("line discounts not returned: %+v", created.Lines)
	}
	updatedResponse := do(t, http.MethodPut, base+"/documents/"+created.ID, `{"documentDiscountBasisPoints":2000}`, jsonHdr)
	if updatedResponse.StatusCode != http.StatusOK {
		t.Fatalf("update discount status %d", updatedResponse.StatusCode)
	}
	var updated domain.Doc
	if err := json.NewDecoder(updatedResponse.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	updatedResponse.Body.Close()
	if updated.DocumentDiscountBasisPoints != 2000 || updated.DocumentDiscountCents != 2600 || updated.DiscountCents != 4600 || updated.TotalCents != 10400+domain.Round(10400*settings.TaxRate) {
		t.Fatalf("updated discount response: %+v", updated)
	}
	updatedRetry := do(t, http.MethodPut, base+"/documents/"+created.ID, `{"documentDiscountBasisPoints":2000}`, jsonHdr)
	if updatedRetry.StatusCode != http.StatusOK {
		t.Fatalf("identical draft PUT retry=%d", updatedRetry.StatusCode)
	}
	updatedRetry.Body.Close()
	invalidResponse := do(t, http.MethodPut, base+"/documents/"+created.ID, `{"documentDiscountBasisPoints":10001}`, jsonHdr)
	if invalidResponse.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid discount status %d, want 400", invalidResponse.StatusCode)
	}
	invalidResponse.Body.Close()
}

func TestCreateDraftAPIRetryReturnsOriginalDocument(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Draft Creation Retry API"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: status %d", clientResponse.StatusCode)
	}
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}

	sendDraft := func(body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+"/documents", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "document-api-create-001")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	body := `{"type":"invoice","clientId":"` + client.ID + `","reference":"API retry draft","lines":[{"description":"Repair","qty":1,"unitPriceCents":19000}]}`
	first := sendDraft(body)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first create status = %d", first.StatusCode)
	}
	var created domain.Doc
	if err := json.NewDecoder(first.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()

	retry := sendDraft(body)
	if retry.StatusCode != http.StatusCreated {
		t.Fatalf("identical retry status = %d", retry.StatusCode)
	}
	var replayed domain.Doc
	if err := json.NewDecoder(retry.Body).Decode(&replayed); err != nil {
		t.Fatal(err)
	}
	retry.Body.Close()
	if created.ID == "" || replayed.ID != created.ID {
		t.Fatalf("draft retry created another document: first=%s retry=%s", created.ID, replayed.ID)
	}

	changed := sendDraft(strings.Replace(body, "API retry draft", "Different draft payload", 1))
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("changed request with reused key status = %d, want %d", changed.StatusCode, http.StatusConflict)
	}
	changed.Body.Close()

	get := do(t, http.MethodGet, base+"/documents/"+created.ID, "", nil)
	if get.StatusCode != http.StatusOK {
		t.Fatalf("get created draft: status %d", get.StatusCode)
	}
	var persisted domain.Doc
	if err := json.NewDecoder(get.Body).Decode(&persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.ID != created.ID || persisted.Reference != "API retry draft" {
		t.Fatalf("persisted draft changed after retry: %+v", persisted)
	}
}
