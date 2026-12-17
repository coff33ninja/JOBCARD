package api

import (
	"encoding/json"
	"net/http"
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

	pause := do(t, http.MethodPost, base+"/contracts/"+contract.ID+"/status", `{"status":"paused"}`, jsonHdr)
	if pause.StatusCode != http.StatusOK {
		t.Fatalf("pause contract status = %d", pause.StatusCode)
	}
	pause.Body.Close()

	end := do(t, http.MethodPost, base+"/contracts/"+contract.ID+"/status", `{"status":"ended"}`, jsonHdr)
	if end.StatusCode != http.StatusOK {
		t.Fatalf("end contract status = %d", end.StatusCode)
	}
	end.Body.Close()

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
