package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"jobcard/internal/domain"
)

func TestIssueDocumentAPIRetryReturnsOriginalNumber(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Issue Retry API"}`, jsonHdr)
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
		`{"type":"invoice","clientId":"`+client.ID+`","reference":"ISSUE-RETRY-API","lines":[{"description":"Repair","qty":1,"unitPriceCents":15000}]}`,
		jsonHdr)
	if draftResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create invoice: status %d", draftResponse.StatusCode)
	}
	var invoice domain.Doc
	if err := json.NewDecoder(draftResponse.Body).Decode(&invoice); err != nil {
		t.Fatal(err)
	}

	issue := func(body string) domain.Doc {
		t.Helper()
		response := do(t, http.MethodPost, base+"/documents/"+invoice.ID+"/issue", body, jsonHdr)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("issue request status = %d", response.StatusCode)
		}
		var result domain.Doc
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := issue(`{"issueDate":"2026-11-08"}`)
	second := issue(`{"issueDate":"2026-11-08"}`)
	third := issue(`{}`)
	if first.Number == nil || second.Number == nil || third.Number == nil ||
		first.ID != second.ID || first.ID != third.ID || *first.Number != *second.Number || *first.Number != *third.Number {
		t.Fatalf("issue retry changed invoice identity or number: first=%+v second=%+v third=%+v", first, second, third)
	}

	differentDate := do(t, http.MethodPost, base+"/documents/"+invoice.ID+"/issue", `{"issueDate":"2026-11-09"}`, jsonHdr)
	if differentDate.StatusCode != http.StatusConflict {
		t.Fatalf("different-date issue retry status = %d, want %d", differentDate.StatusCode, http.StatusConflict)
	}
}
