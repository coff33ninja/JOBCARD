package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestRetrySensitiveWriteRoutesRequireIdempotencyKey(t *testing.T) {
	ts := testServer(t, "")
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/clients"},
		{http.MethodPost, "/contracts"},
		{http.MethodPost, "/documents"},
		{http.MethodPut, "/quotations/missing/revision"},
		{http.MethodPost, "/documents/missing/payments"},
		{http.MethodPost, "/stock/purchases"},
		{http.MethodPost, "/stock/purchases/missing/lines"},
		{http.MethodPost, "/stock/intakes"},
		{http.MethodPost, "/stock/items/missing/assign"},
		{http.MethodPost, "/documents/missing/services"},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+strings.ReplaceAll(tc.path, "/", "_"), func(t *testing.T) {
			req, err := http.NewRequest(tc.method, ts.URL+"/api/v1"+tc.path, strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			response, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusBadRequest)
			}
			var payload struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload.Error.Code != "IDEMPOTENCY_KEY_REQUIRED" {
				t.Fatalf("error code = %q, want IDEMPOTENCY_KEY_REQUIRED", payload.Error.Code)
			}
		})
	}
}

func TestDevelopmentCORSAllowsIdempotencyKey(t *testing.T) {
	ts := testServer(t, "")
	req, err := http.NewRequest(http.MethodOptions, ts.URL+"/api/v1/clients", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "content-type,idempotency-key")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want %d", response.StatusCode, http.StatusNoContent)
	}
	allowed := strings.ToLower(response.Header.Get("Access-Control-Allow-Headers"))
	if !strings.Contains(allowed, "idempotency-key") {
		t.Fatalf("Idempotency-Key missing from CORS allow headers: %q", allowed)
	}
}
