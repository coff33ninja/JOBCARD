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

func TestStockIntakeAssignmentAndInventoryEndpoints(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"

	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Stock Client"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: status %d", clientResponse.StatusCode)
	}
	var client domain.Client
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}

	intakeResponse := do(t, http.MethodPost, base+"/stock/intakes",
		`{"source":"purchase","supplier":"Parts Shop","couriered":true,"courierCostCents":500,"items":[{"description":"SSD","quantity":2,"unitCostCents":10000,"markupPercent":9}]}`,
		jsonHdr)
	if intakeResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create stock intake: status %d", intakeResponse.StatusCode)
	}
	var items []core.StockItem
	if err := json.NewDecoder(intakeResponse.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].QuantityAvailable != 2 {
		t.Fatalf("unexpected intake response: %+v", items)
	}

	assignResponse := do(t, http.MethodPost, base+"/stock/items/"+items[0].ID+"/assign",
		`{"clientId":"`+client.ID+`","quantity":1}`, jsonHdr)
	if assignResponse.StatusCode != http.StatusCreated {
		t.Fatalf("assign stock: status %d", assignResponse.StatusCode)
	}
	var assignment core.StockAllocationResult
	if err := json.NewDecoder(assignResponse.Body).Decode(&assignment); err != nil {
		t.Fatal(err)
	}
	if assignment.Document.Type != "invoice" || assignment.Document.ClientID != client.ID ||
		assignment.QuantityAssigned != 1 || assignment.Item.QuantityAvailable != 1 {
		t.Fatalf("unexpected assignment response: %+v", assignment)
	}

	inventoryResponse := do(t, http.MethodGet, base+"/stock", "", nil)
	if inventoryResponse.StatusCode != http.StatusOK {
		t.Fatalf("list stock: status %d", inventoryResponse.StatusCode)
	}
	if err := json.NewDecoder(inventoryResponse.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].QuantityAvailable != 1 {
		t.Fatalf("inventory did not reflect the assignment: %+v", items)
	}
}

func TestStockAssignmentRejectsInvalidRequest(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"

	response := do(t, http.MethodPost, base+"/stock/items/missing/assign",
		`{"clientId":"missing","quantity":0}`, jsonHdr)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid assignment: status %d", response.StatusCode)
	}
}

func TestStockIntakeAPIIdempotencyHeaderPreventsDuplicateInventory(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	body := `{"source":"purchase","supplier":"Parts Shop","couriered":false,"courierCostCents":0,"items":[{"description":"SSD","quantity":2,"unitCostCents":10000,"markupPercent":9}]}`
	send := func(payload string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+"/stock/intakes", strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "stock-api-intake-001")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	first := send(body)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first intake status = %d", first.StatusCode)
	}
	var firstItems []core.StockItem
	if err := json.NewDecoder(first.Body).Decode(&firstItems); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()

	replay := send(body)
	if replay.StatusCode != http.StatusCreated {
		t.Fatalf("identical retry status = %d", replay.StatusCode)
	}
	var replayItems []core.StockItem
	if err := json.NewDecoder(replay.Body).Decode(&replayItems); err != nil {
		t.Fatal(err)
	}
	replay.Body.Close()
	if len(firstItems) != 1 || len(replayItems) != 1 || firstItems[0].ID != replayItems[0].ID {
		t.Fatalf("retry returned different stock item records: first=%+v replay=%+v", firstItems, replayItems)
	}

	changed := send(`{"source":"purchase","supplier":"Parts Shop","couriered":false,"courierCostCents":0,"items":[{"description":"RAM","quantity":2,"unitCostCents":10000,"markupPercent":9}]}`)
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("changed intake with reused key status = %d, want %d", changed.StatusCode, http.StatusConflict)
	}
	changed.Body.Close()

	inventory := do(t, http.MethodGet, base+"/stock", "", nil)
	if inventory.StatusCode != http.StatusOK {
		t.Fatalf("list inventory status = %d", inventory.StatusCode)
	}
	var items []core.StockItem
	if err := json.NewDecoder(inventory.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Description != "SSD" || items[0].QuantityReceived != 2 {
		t.Fatalf("idempotent retry duplicated or changed inventory: %+v", items)
	}
}

func TestStockAllocationAPIIdempotencyHeaderPreventsDuplicateCharges(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Allocation Retry Client"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client status = %d", clientResponse.StatusCode)
	}
	var client domain.Client
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	clientResponse.Body.Close()

	intake := do(t, http.MethodPost, base+"/stock/intakes",
		`{"source":"on_hand","supplier":"","couriered":false,"courierCostCents":0,"items":[{"description":"SSD","quantity":2,"unitCostCents":10000,"markupPercent":9}]}`,
		jsonHdr)
	if intake.StatusCode != http.StatusCreated {
		t.Fatalf("create stock intake status = %d", intake.StatusCode)
	}
	var items []core.StockItem
	if err := json.NewDecoder(intake.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	intake.Body.Close()
	if len(items) != 1 {
		t.Fatalf("created stock items = %d, want 1", len(items))
	}

	send := func(quantity int) *http.Response {
		t.Helper()
		body := `{"clientId":"` + client.ID + `","quantity":` + fmt.Sprint(quantity) + `}`
		req, err := http.NewRequest(http.MethodPost, base+"/stock/items/"+items[0].ID+"/assign", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "stock-api-allocation-001")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	first := send(1)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first allocation status = %d", first.StatusCode)
	}
	var firstResult core.StockAllocationResult
	if err := json.NewDecoder(first.Body).Decode(&firstResult); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()

	replay := send(1)
	if replay.StatusCode != http.StatusCreated {
		t.Fatalf("identical allocation retry status = %d", replay.StatusCode)
	}
	var replayResult core.StockAllocationResult
	if err := json.NewDecoder(replay.Body).Decode(&replayResult); err != nil {
		t.Fatal(err)
	}
	replay.Body.Close()
	if firstResult.Document.ID != replayResult.Document.ID || firstResult.Item.ID != replayResult.Item.ID ||
		firstResult.Item.QuantityAvailable != 1 || replayResult.Item.QuantityAvailable != 1 {
		t.Fatalf("allocation retry duplicated stock or invoice changes: first=%+v replay=%+v", firstResult, replayResult)
	}

	changed := send(2)
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("changed allocation with reused key status = %d, want %d", changed.StatusCode, http.StatusConflict)
	}
	changed.Body.Close()

	inventory := do(t, http.MethodGet, base+"/stock", "", nil)
	var current []core.StockItem
	if err := json.NewDecoder(inventory.Body).Decode(&current); err != nil {
		t.Fatal(err)
	}
	inventory.Body.Close()
	if len(current) != 1 || current[0].QuantityAvailable != 1 {
		t.Fatalf("idempotent retry changed available inventory more than once: %+v", current)
	}
	docResponse := do(t, http.MethodGet, base+"/documents/"+firstResult.Document.ID, "", nil)
	if docResponse.StatusCode != http.StatusOK {
		t.Fatalf("get allocation invoice status = %d", docResponse.StatusCode)
	}
	var doc domain.Doc
	if err := json.NewDecoder(docResponse.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	docResponse.Body.Close()
	if len(doc.Lines) != 1 || doc.Lines[0].Qty != 1 {
		t.Fatalf("idempotent retry duplicated invoice lines: %+v", doc.Lines)
	}
}

func TestStockAllocationReversalHTTPWorkflow(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Reversal API Client"}`, jsonHdr)
	var client domain.Client
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	clientResponse.Body.Close()
	intake := do(t, http.MethodPost, base+"/stock/intakes", `{"source":"on_hand","supplier":"","couriered":false,"courierCostCents":0,"items":[{"description":"API Reversal SSD","quantity":2,"unitCostCents":10000,"markupPercent":9}]}`, jsonHdr)
	var items []core.StockItem
	if err := json.NewDecoder(intake.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	intake.Body.Close()
	assigned := do(t, http.MethodPost, base+"/stock/items/"+items[0].ID+"/assign", `{"clientId":"`+client.ID+`","quantity":1}`, jsonHdr)
	var allocation core.StockAllocationResult
	if err := json.NewDecoder(assigned.Body).Decode(&allocation); err != nil {
		t.Fatal(err)
	}
	assigned.Body.Close()
	history := do(t, http.MethodGet, base+"/stock/allocations", "", nil)
	var allocations []core.StockAllocation
	if err := json.NewDecoder(history.Body).Decode(&allocations); err != nil {
		t.Fatal(err)
	}
	history.Body.Close()
	if len(allocations) != 1 || allocations[0].ReversedAt != nil {
		t.Fatalf("unexpected allocation history: %+v", allocations)
	}

	req, err := http.NewRequest(http.MethodPost, base+"/stock/allocations/"+allocations[0].ID+"/reverse", strings.NewReader(`{"reason":"Client cancelled before issue"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "stock-reversal-http-001")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("reverse allocation status=%d", response.StatusCode)
	}
	var result core.StockAllocationReversalResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if result.Item.QuantityAvailable != 2 || len(result.Document.Lines) != 0 {
		t.Fatalf("unexpected reversal result: %+v", result)
	}

	inventory := do(t, http.MethodGet, base+"/stock", "", nil)
	if err := json.NewDecoder(inventory.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	inventory.Body.Close()
	if len(items) != 1 || items[0].QuantityAvailable != 2 {
		t.Fatalf("inventory was not restored: %+v", items)
	}
	history = do(t, http.MethodGet, base+"/stock/allocations", "", nil)
	if err := json.NewDecoder(history.Body).Decode(&allocations); err != nil {
		t.Fatal(err)
	}
	history.Body.Close()
	if len(allocations) != 1 || allocations[0].ReversedAt == nil {
		t.Fatalf("reversal not visible in immutable history: %+v", allocations)
	}
}

func TestStockAdjustmentHTTPWorkflowIsIdempotentAndProtectsAllocations(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	intake := do(t, http.MethodPost, base+"/stock/intakes", `{"source":"on_hand","supplier":"","couriered":false,"courierCostCents":0,"items":[{"description":"Adjustment SSD","quantity":5,"unitCostCents":10000,"markupPercent":9}]}`, jsonHdr)
	var items []core.StockItem
	if err := json.NewDecoder(intake.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	intake.Body.Close()
	if intake.StatusCode != http.StatusCreated || len(items) != 1 {
		t.Fatalf("intake status=%d items=%+v", intake.StatusCode, items)
	}
	url := base + "/stock/items/" + items[0].ID + "/adjustments"
	request := func(payload string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "stock-adjustment-http-001")
		response, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	payload := `{"kind":"damaged","quantityDelta":-2,"reason":"Failed inspection"}`
	first := request(payload)
	var firstResult core.StockAdjustmentResult
	if err := json.NewDecoder(first.Body).Decode(&firstResult); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	replay := request(payload)
	var replayResult core.StockAdjustmentResult
	if err := json.NewDecoder(replay.Body).Decode(&replayResult); err != nil {
		t.Fatal(err)
	}
	replay.Body.Close()
	if first.StatusCode != http.StatusCreated || replay.StatusCode != http.StatusCreated || firstResult.Adjustment.ID != replayResult.Adjustment.ID || firstResult.Item.QuantityAvailable != 3 {
		t.Fatalf("adjustment retry mismatch: first=%+v replay=%+v", firstResult, replayResult)
	}
	changed := request(`{"kind":"damaged","quantityDelta":-1,"reason":"Different payload"}`)
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("idempotency key reuse status=%d", changed.StatusCode)
	}
	history := do(t, http.MethodGet, base+"/stock/adjustments", "", nil)
	var records []core.StockAdjustment
	if err := json.NewDecoder(history.Body).Decode(&records); err != nil {
		t.Fatal(err)
	}
	history.Body.Close()
	if history.StatusCode != http.StatusOK || len(records) != 1 || records[0].QuantityAfter != 3 {
		t.Fatalf("adjustment history not visible: status=%d records=%+v", history.StatusCode, records)
	}
}
