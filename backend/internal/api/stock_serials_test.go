package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/core"
	"jobcard/internal/domain"
)

func TestStockSerialHTTPIntakeAllocationAndWarrantyEvents(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Serial API Client"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client status=%d", clientResponse.StatusCode)
	}
	var client domain.Client
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	clientResponse.Body.Close()

	intake := do(t, http.MethodPost, base+"/stock/intakes", `{"source":"purchase","supplier":"Serial Supplier","couriered":false,"courierCostCents":0,"items":[{"description":"Serialized Laptop","quantity":2,"unitCostCents":500000,"markupPercent":10,"serialNumbers":["LAPTOP-API-001","LAPTOP-API-002"],"warrantyMonths":24,"warrantyTerms":"24-month manufacturer warranty"}]}`, jsonHdr)
	if intake.StatusCode != http.StatusCreated {
		t.Fatalf("serial intake status=%d", intake.StatusCode)
	}
	var items []core.StockItem
	if err := json.NewDecoder(intake.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	intake.Body.Close()
	if len(items) != 1 || !items[0].SerialTrackingEnabled {
		t.Fatalf("serial intake result=%+v", items)
	}

	list := do(t, http.MethodGet, base+"/stock/serials", "", nil)
	var serials []core.StockSerial
	if err := json.NewDecoder(list.Body).Decode(&serials); err != nil {
		t.Fatal(err)
	}
	list.Body.Close()
	if list.StatusCode != http.StatusOK || len(serials) != 2 || serials[0].WarrantyEnd == nil || serials[0].WarrantyTerms != "24-month manufacturer warranty" {
		t.Fatalf("serial list response status=%d serials=%+v", list.StatusCode, serials)
	}

	assignReq, err := http.NewRequest(http.MethodPost, base+"/stock/items/"+items[0].ID+"/assign", strings.NewReader(`{"clientId":"`+client.ID+`","quantity":1}`))
	if err != nil {
		t.Fatal(err)
	}
	assignReq.Header.Set("Content-Type", "application/json")
	assignReq.Header.Set("Idempotency-Key", "serial-http-allocate-001")
	assignResp, err := ts.Client().Do(assignReq)
	if err != nil {
		t.Fatal(err)
	}
	if assignResp.StatusCode != http.StatusCreated {
		t.Fatalf("serial allocation status=%d", assignResp.StatusCode)
	}
	assignResp.Body.Close()
	list = do(t, http.MethodGet, base+"/stock/serials", "", nil)
	if err := json.NewDecoder(list.Body).Decode(&serials); err != nil {
		t.Fatal(err)
	}
	list.Body.Close()
	allocated := 0
	for _, serial := range serials {
		if serial.Status == core.StockSerialAllocated && serial.AllocationID != nil {
			allocated++
		}
	}
	if allocated != 1 {
		t.Fatalf("expected one allocated serial, got %+v", serials)
	}

	eventRequest := func(note string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, base+"/stock/serials/"+serials[0].ID+"/events", strings.NewReader(`{"eventType":"warranty_claim_opened","note":"`+note+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "serial-http-warranty-001")
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	first := eventRequest("Device stopped powering on")
	var updated core.StockSerial
	if err := json.NewDecoder(first.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	replay := eventRequest("Device stopped powering on")
	var replayed core.StockSerial
	if err := json.NewDecoder(replay.Body).Decode(&replayed); err != nil {
		t.Fatal(err)
	}
	replay.Body.Close()
	if first.StatusCode != http.StatusCreated || replay.StatusCode != http.StatusCreated || updated.WarrantyStatus != core.StockWarrantyOpen || len(updated.Events) != len(replayed.Events) {
		t.Fatalf("serial event retry mismatch first=%+v replay=%+v", updated, replayed)
	}
	changed := eventRequest("Different fault")
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("changed event payload status=%d", changed.StatusCode)
	}
	changed.Body.Close()
}
