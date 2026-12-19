package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/core"
	"jobcard/internal/domain"
)

func TestContractLifecycleEndpoints(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"

	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Contract API Client"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client status = %d", clientResponse.StatusCode)
	}
	var client domain.Client
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	clientResponse.Body.Close()

	create := do(t, http.MethodPost, base+"/contracts", `{"clientId":"`+client.ID+`","title":"Monthly support","status":"active","startDate":"2026-09-01","billingCycle":"monthly","billingDay":1,"amountCents":20000,"description":"Remote support"}`, jsonHdr)
	if create.StatusCode != http.StatusCreated {
		t.Fatalf("create contract status = %d", create.StatusCode)
	}
	var contract core.Contract
	if err := json.NewDecoder(create.Body).Decode(&contract); err != nil {
		t.Fatal(err)
	}
	create.Body.Close()
	if contract.ClientID != client.ID || contract.AmountCents != 20000 || contract.Status != "active" {
		t.Fatalf("unexpected contract: %+v", contract)
	}

	list := do(t, http.MethodGet, base+"/contracts?status=active&clientId="+client.ID, "", nil)
	if list.StatusCode != http.StatusOK {
		t.Fatalf("list contracts status = %d", list.StatusCode)
	}
	var contracts []core.Contract
	if err := json.NewDecoder(list.Body).Decode(&contracts); err != nil {
		t.Fatal(err)
	}
	list.Body.Close()
	if len(contracts) != 1 || contracts[0].ID != contract.ID {
		t.Fatalf("filtered contracts = %+v", contracts)
	}

	update := do(t, http.MethodPut, base+"/contracts/"+contract.ID,
		`{"clientId":"`+client.ID+`","title":"Monthly support plus","status":"active","startDate":"2026-09-01","billingCycle":"monthly","billingDay":1,"amountCents":25000,"description":"Updated scope"}`, jsonHdr)
	if update.StatusCode != http.StatusOK {
		t.Fatalf("update contract status = %d", update.StatusCode)
	}
	var updated core.Contract
	if err := json.NewDecoder(update.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	update.Body.Close()
	if updated.AmountCents != 25000 || updated.Title != "Monthly support plus" {
		t.Fatalf("updated contract = %+v", updated)
	}
	updateRetry := do(t, http.MethodPut, base+"/contracts/"+contract.ID, `{"clientId":"`+client.ID+`","title":"Monthly support plus","status":"active","startDate":"2026-09-01","billingCycle":"monthly","billingDay":1,"amountCents":25000,"description":"Updated scope"}`, jsonHdr)
	if updateRetry.StatusCode != http.StatusOK {
		t.Fatalf("identical contract PUT retry=%d", updateRetry.StatusCode)
	}
	updateRetry.Body.Close()

	pause := do(t, http.MethodPost, base+"/contracts/"+contract.ID+"/status", `{"status":"paused"}`, jsonHdr)
	if pause.StatusCode != http.StatusOK {
		t.Fatalf("pause contract status = %d", pause.StatusCode)
	}
	pause.Body.Close()
	pauseRetry := do(t, http.MethodPost, base+"/contracts/"+contract.ID+"/status", `{"status":"paused"}`, jsonHdr)
	if pauseRetry.StatusCode != http.StatusOK {
		t.Fatalf("same paused status retry = %d, want 200", pauseRetry.StatusCode)
	}
	pauseRetry.Body.Close()

	end := do(t, http.MethodPost, base+"/contracts/"+contract.ID+"/status", `{"status":"ended"}`, jsonHdr)
	if end.StatusCode != http.StatusOK {
		t.Fatalf("end contract status = %d", end.StatusCode)
	}
	end.Body.Close()
	endRetry := do(t, http.MethodPost, base+"/contracts/"+contract.ID+"/status", `{"status":"ended"}`, jsonHdr)
	if endRetry.StatusCode != http.StatusOK {
		t.Fatalf("same ended status retry = %d, want 200", endRetry.StatusCode)
	}
	endRetry.Body.Close()

	reopen := do(t, http.MethodPost, base+"/contracts/"+contract.ID+"/status", `{"status":"active"}`, jsonHdr)
	if reopen.StatusCode != http.StatusConflict {
		t.Fatalf("terminal contract transition status = %d, want 409", reopen.StatusCode)
	}
	reopen.Body.Close()

	get := do(t, http.MethodGet, base+"/contracts/"+contract.ID, "", nil)
	if get.StatusCode != http.StatusOK {
		t.Fatalf("get contract status = %d", get.StatusCode)
	}
	var final core.Contract
	if err := json.NewDecoder(get.Body).Decode(&final); err != nil {
		t.Fatal(err)
	}
	get.Body.Close()
	if final.Status != "ended" || final.AmountCents != 25000 {
		t.Fatalf("final contract = %+v", final)
	}
}

func TestContractEndpointRejectsInvalidInput(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	response := do(t, http.MethodPost, base+"/contracts",
		`{"clientId":"missing","title":"Bad","startDate":"2026-09-01","billingCycle":"monthly","amountCents":-1}`, jsonHdr)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid contract status = %d", response.StatusCode)
	}
	response.Body.Close()
}

func TestContractCreationIdempotencyHeader(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	cr := do(t, http.MethodPost, base+"/clients", "{\"name\":\"Contract Retry API Client\"}", jsonHdr)
	if cr.StatusCode != http.StatusCreated {
		t.Fatalf("client status=%d", cr.StatusCode)
	}
	var client domain.Client
	if err := json.NewDecoder(cr.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	cr.Body.Close()
	payload := fmt.Sprintf("{\"clientId\":%q,\"title\":\"Retry-safe contract\",\"startDate\":\"2026-12-01\",\"billingCycle\":\"monthly\",\"billingDay\":1,\"amountCents\":30000,\"description\":\"API retry\",\"notes\":\"\"}", client.ID)
	request := func(body, key string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, base+"/contracts", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	first := request(payload, "contract-api-retry-001")
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first status=%d", first.StatusCode)
	}
	var created core.Contract
	if err := json.NewDecoder(first.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	retry := request(payload, "contract-api-retry-001")
	if retry.StatusCode != http.StatusCreated {
		t.Fatalf("retry status=%d", retry.StatusCode)
	}
	var replay core.Contract
	if err := json.NewDecoder(retry.Body).Decode(&replay); err != nil {
		t.Fatal(err)
	}
	retry.Body.Close()
	if replay.ID != created.ID {
		t.Fatalf("retry ID=%s want %s", replay.ID, created.ID)
	}
	changed := strings.Replace(payload, "30000", "31000", 1)
	conflict := request(changed, "contract-api-retry-001")
	if conflict.StatusCode != http.StatusConflict {
		t.Fatalf("changed payload status=%d", conflict.StatusCode)
	}
	conflict.Body.Close()
	bad := request(payload, "short")
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid key status=%d", bad.StatusCode)
	}
	bad.Body.Close()
}
