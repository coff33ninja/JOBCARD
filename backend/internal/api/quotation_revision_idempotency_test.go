package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/domain"
)

func TestIssuedQuotationRevisionAPIRetryCreatesOneHistoryEntry(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Quotation Revision Retry API"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: status %d", clientResponse.StatusCode)
	}
	var client struct { ID string `json:"id"` }
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	draftResponse := do(t, http.MethodPost, base+"/documents",
		`{"type":"quotation","clientId":"`+client.ID+`","reference":"REVISION-RETRY-API","scope":"Original scope","lines":[{"description":"Repair","qty":1,"unitPriceCents":10000}]}`,
		jsonHdr)
	if draftResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create quotation: status %d", draftResponse.StatusCode)
	}
	var quotation domain.Doc
	if err := json.NewDecoder(draftResponse.Body).Decode(&quotation); err != nil {
		t.Fatal(err)
	}
	issued := do(t, http.MethodPost, base+"/documents/"+quotation.ID+"/issue", `{"issueDate":"2026-12-16"}`, jsonHdr)
	if issued.StatusCode != http.StatusOK {
		t.Fatalf("issue quotation: status %d", issued.StatusCode)
	}

	sendRevision := func(scope string) *http.Response {
		t.Helper()
		body := `{"confirm":true,"scope":"`+scope+`"}`
		req, err := http.NewRequest(http.MethodPut, base+"/quotations/"+quotation.ID+"/revision", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "quotation-revision-api-001")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	first := sendRevision("Revised scope")
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first revision status = %d", first.StatusCode)
	}
	var revised domain.Doc
	if err := json.NewDecoder(first.Body).Decode(&revised); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	retry := sendRevision("Revised scope")
	if retry.StatusCode != http.StatusOK {
		t.Fatalf("revision retry status = %d", retry.StatusCode)
	}
	var replayed domain.Doc
	if err := json.NewDecoder(retry.Body).Decode(&replayed); err != nil {
		t.Fatal(err)
	}
	retry.Body.Close()
	if replayed.ID != revised.ID || replayed.Scope != revised.Scope || replayed.UpdatedAt != revised.UpdatedAt {
		t.Fatalf("revision retry returned a different result: first=%+v retry=%+v", revised, replayed)
	}

	changed := sendRevision("Different scope")
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("changed payload with reused key status = %d, want %d", changed.StatusCode, http.StatusConflict)
	}
	changed.Body.Close()
	revisions := do(t, http.MethodGet, base+"/quotations/"+quotation.ID+"/revisions", "", nil)
	if revisions.StatusCode != http.StatusOK {
		t.Fatalf("list revision history: status %d", revisions.StatusCode)
	}
	var history []domain.DocumentRevision
	if err := json.NewDecoder(revisions.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 {
		t.Fatalf("revision retry created %d history entries, want 1", len(history))
	}
}