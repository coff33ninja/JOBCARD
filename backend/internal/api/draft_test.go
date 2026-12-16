package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/domain"
)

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
