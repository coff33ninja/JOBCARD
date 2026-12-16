package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/domain"
)

func TestCreateClientAPIRetryReturnsOriginalClient(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	sendClient := func(body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+"/clients", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "client-api-create-001")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	body := `{"name":"Client Creation Retry API","contact":"Casey Example","phone":"0821112233","email":"casey@example.test"}`
	first := sendClient(body)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first client create status = %d", first.StatusCode)
	}
	var created domain.Client
	if err := json.NewDecoder(first.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()

	retry := sendClient(body)
	if retry.StatusCode != http.StatusCreated {
		t.Fatalf("identical client retry status = %d", retry.StatusCode)
	}
	var replayed domain.Client
	if err := json.NewDecoder(retry.Body).Decode(&replayed); err != nil {
		t.Fatal(err)
	}
	retry.Body.Close()
	if created.ID == "" || replayed.ID != created.ID {
		t.Fatalf("client retry created another row: first=%s retry=%s", created.ID, replayed.ID)
	}

	changed := sendClient(strings.Replace(body, "casey@example.test", "different@example.test", 1))
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("changed client payload with reused key status = %d, want %d", changed.StatusCode, http.StatusConflict)
	}
	changed.Body.Close()

	clientsResponse := do(t, http.MethodGet, base+"/clients", "", nil)
	if clientsResponse.StatusCode != http.StatusOK {
		t.Fatalf("list clients: status %d", clientsResponse.StatusCode)
	}
	var clients []domain.Client
	if err := json.NewDecoder(clientsResponse.Body).Decode(&clients); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, client := range clients {
		if client.ID == created.ID {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("client list contains %d copies of created client, want 1", count)
	}
}
