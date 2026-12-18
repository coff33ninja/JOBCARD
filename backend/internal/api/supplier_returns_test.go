package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func TestSupplierReturnHTTPWorkflowReservesAndReconcilesStock(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1/stock"
	supplierResponse := do(t, http.MethodPost, base+"/suppliers", `{"name":"Return Workflow Supplier","paymentTermsDays":30}`, jsonHdr)
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResponse.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResponse.Body.Close()
	if supplierResponse.StatusCode != http.StatusCreated {
		t.Fatalf("supplier status=%d", supplierResponse.StatusCode)
	}
	intakePayload := `{"source":"purchase","supplier":"Return Workflow Supplier","supplierId":"` + supplier.ID + `","couriered":false,"courierCostCents":0,"items":[{"description":"Return SSD","quantity":5,"unitCostCents":10000,"markupPercent":9}]}`
	intakeResponse := do(t, http.MethodPost, base+"/intakes", intakePayload, jsonHdr)
	var items []core.StockItem
	if err := json.NewDecoder(intakeResponse.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	intakeResponse.Body.Close()
	if intakeResponse.StatusCode != http.StatusCreated || len(items) != 1 {
		t.Fatalf("intake status=%d items=%+v", intakeResponse.StatusCode, items)
	}
	itemID := items[0].ID
	payload := `{"stockItemId":"` + itemID + `","quantity":2,"reason":"Supplier sent incorrect model"}`
	create := func(body, key string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, base+"/returns", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		response, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	first := create(payload, "supplier-return-http-001")
	var ret core.SupplierReturn
	if err := json.NewDecoder(first.Body).Decode(&ret); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	if first.StatusCode != http.StatusCreated || ret.Status != "requested" || ret.ExpectedCreditCents != 20000 {
		t.Fatalf("return creation status=%d return=%+v", first.StatusCode, ret)
	}
	replay := create(payload, "supplier-return-http-001")
	var replayed core.SupplierReturn
	if err := json.NewDecoder(replay.Body).Decode(&replayed); err != nil {
		t.Fatal(err)
	}
	replay.Body.Close()
	if replay.StatusCode != http.StatusCreated || replayed.ID != ret.ID {
		t.Fatalf("idempotent replay mismatch: %+v", replayed)
	}
	clientResponse := do(t, http.MethodPost, ts.URL+"/api/v1/clients", `{"name":"Return Reservation Client"}`, jsonHdr)
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	clientResponse.Body.Close()
	allocationRequest, _ := http.NewRequest(http.MethodPost, base+"/items/"+itemID+"/assign", strings.NewReader(`{"clientId":"`+client.ID+`","quantity":4}`))
	allocationRequest.Header.Set("Content-Type", "application/json")
	allocationRequest.Header.Set("Idempotency-Key", "return-reserved-allocation-001")
	allocationResponse, err := ts.Client().Do(allocationRequest)
	if err != nil {
		t.Fatal(err)
	}
	allocationResponse.Body.Close()
	if allocationResponse.StatusCode != http.StatusConflict {
		t.Fatalf("allocation consumed reserved return stock: status=%d", allocationResponse.StatusCode)
	}
	conflict := create(`{"stockItemId":"`+itemID+`","quantity":4,"reason":"Different request"}`, "supplier-return-http-001")
	conflict.Body.Close()
	if conflict.StatusCode != http.StatusConflict {
		t.Fatalf("reused idempotency key status=%d", conflict.StatusCode)
	}
	tooMany := create(`{"stockItemId":"`+itemID+`","quantity":4,"reason":"Too many"}`, "supplier-return-http-002")
	tooMany.Body.Close()
	if tooMany.StatusCode != http.StatusConflict {
		t.Fatalf("reserved stock overrun status=%d", tooMany.StatusCode)
	}
	status := func(next, note string) core.SupplierReturn {
		response := do(t, http.MethodPost, base+"/returns/"+ret.ID+"/status", `{"status":"`+next+`","note":"`+note+`"}`, jsonHdr)
		var value core.SupplierReturn
		if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("status %s response=%d", next, response.StatusCode)
		}
		return value
	}
	approved := status("approved", "Supplier approved RMA")
	approvedReplay := status("approved", "Supplier approved RMA")
	if len(approved.Events) != 2 || len(approvedReplay.Events) != 2 {
		t.Fatalf("status retry appended a duplicate event: first=%d replay=%d", len(approved.Events), len(approvedReplay.Events))
	}
	status("dispatched", "Handed parcel to courier")
	stockList := func() core.StockItem {
		response := do(t, http.MethodGet, base, "", nil)
		var values []core.StockItem
		if err := json.NewDecoder(response.Body).Decode(&values); err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if len(values) != 1 {
			t.Fatalf("stock list = %+v", values)
		}
		return values[0]
	}
	dispatched := stockList()
	if dispatched.QuantityReceived != 3 || dispatched.QuantityAvailable != 3 {
		t.Fatalf("dispatch did not remove returned stock: %+v", dispatched)
	}
	status("rejected", "Supplier rejected claim and returned goods")
	restored := stockList()
	if restored.QuantityReceived != 5 || restored.QuantityAvailable != 5 {
		t.Fatalf("rejected return did not restore stock: %+v", restored)
	}
	history := do(t, http.MethodGet, base+"/returns", "", nil)
	var returns []core.SupplierReturn
	if err := json.NewDecoder(history.Body).Decode(&returns); err != nil {
		t.Fatal(err)
	}
	history.Body.Close()
	if history.StatusCode != http.StatusOK || len(returns) != 1 || len(returns[0].Events) != 4 || returns[0].Status != "rejected" {
		t.Fatalf("return history mismatch: %+v", returns)
	}
}

func TestSupplierReturnCreditNoteLinkRequiresAcceptanceAndMatchesSupplierInvoice(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1/stock"
	supplierResponse := do(t, http.MethodPost, base+"/suppliers", `{"name":"Credit Return Supplier","paymentTermsDays":30}`, jsonHdr)
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResponse.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResponse.Body.Close()
	purchasePayload := `{"supplierId":"` + supplier.ID + `","orderDate":"2026-12-18","notes":"Return credit test","lines":[{"description":"SSD","quantity":2,"unitCostCents":10000,"markupPercent":9}]}`
	purchaseResponse := do(t, http.MethodPost, base+"/purchases", purchasePayload, jsonHdr)
	var purchase core.Purchase
	if err := json.NewDecoder(purchaseResponse.Body).Decode(&purchase); err != nil {
		t.Fatal(err)
	}
	purchaseResponse.Body.Close()
	if purchaseResponse.StatusCode != http.StatusCreated {
		t.Fatalf("purchase status=%d", purchaseResponse.StatusCode)
	}
	ordered := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"ordered"}`, jsonHdr)
	ordered.Body.Close()
	invoicePayload := `{"invoiceNumber":"RET-CREDIT-001","invoiceDate":"2026-12-18","dueDate":"2027-01-17","subtotalCents":20000,"taxCents":0,"notes":"Return credit test"}`
	invoiceRequest, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/supplier-invoices", strings.NewReader(invoicePayload))
	invoiceRequest.Header.Set("Content-Type", "application/json")
	invoiceRequest.Header.Set("Idempotency-Key", "return-credit-invoice-001")
	invoiceResponse, err := ts.Client().Do(invoiceRequest)
	if err != nil {
		t.Fatal(err)
	}
	var invoice core.SupplierInvoice
	if err := json.NewDecoder(invoiceResponse.Body).Decode(&invoice); err != nil {
		t.Fatal(err)
	}
	invoiceResponse.Body.Close()
	if invoiceResponse.StatusCode != http.StatusCreated {
		t.Fatalf("invoice status=%d", invoiceResponse.StatusCode)
	}
	creditPayload := `{"creditNoteNumber":"CN-RET-001","creditDate":"2026-12-18","subtotalCents":10000,"taxCents":0,"reason":"Returned one SSD"}`
	creditRequest, _ := http.NewRequest(http.MethodPost, base+"/supplier-invoices/"+invoice.ID+"/credit-notes", strings.NewReader(creditPayload))
	creditRequest.Header.Set("Content-Type", "application/json")
	creditRequest.Header.Set("Idempotency-Key", "return-credit-note-001")
	creditResponse, err := ts.Client().Do(creditRequest)
	if err != nil {
		t.Fatal(err)
	}
	var updatedInvoice core.SupplierInvoice
	if err := json.NewDecoder(creditResponse.Body).Decode(&updatedInvoice); err != nil {
		t.Fatal(err)
	}
	creditResponse.Body.Close()
	if creditResponse.StatusCode != http.StatusCreated || len(updatedInvoice.CreditNotes) != 1 {
		t.Fatalf("credit note status=%d invoice=%+v", creditResponse.StatusCode, updatedInvoice)
	}
	credit := updatedInvoice.CreditNotes[0]
	intakePayload := `{"source":"purchase","supplier":"Credit Return Supplier","supplierId":"` + supplier.ID + `","couriered":false,"courierCostCents":0,"items":[{"description":"Return SSD","quantity":2,"unitCostCents":10000,"markupPercent":9}]}`
	intakeResponse := do(t, http.MethodPost, base+"/intakes", intakePayload, jsonHdr)
	var items []core.StockItem
	if err := json.NewDecoder(intakeResponse.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	intakeResponse.Body.Close()
	if intakeResponse.StatusCode != http.StatusCreated || len(items) != 1 {
		t.Fatalf("intake status=%d", intakeResponse.StatusCode)
	}
	createPayload := `{"stockItemId":"` + items[0].ID + `","supplierInvoiceId":"` + invoice.ID + `","quantity":1,"reason":"Supplier confirmed defect"}`
	createRequest, _ := http.NewRequest(http.MethodPost, base+"/returns", strings.NewReader(createPayload))
	createRequest.Header.Set("Content-Type", "application/json")
	createRequest.Header.Set("Idempotency-Key", "return-credit-create-001")
	createResponse, err := ts.Client().Do(createRequest)
	if err != nil {
		t.Fatal(err)
	}
	var ret core.SupplierReturn
	if err := json.NewDecoder(createResponse.Body).Decode(&ret); err != nil {
		t.Fatal(err)
	}
	createResponse.Body.Close()
	if createResponse.StatusCode != http.StatusCreated {
		t.Fatalf("return status=%d body=%+v", createResponse.StatusCode, ret)
	}
	link := func(returnID string) *http.Response {
		return do(t, http.MethodPost, base+"/returns/"+returnID+"/credit-note", `{"creditNoteId":"`+credit.ID+`","amountCents":10000}`, jsonHdr)
	}
	early := link(ret.ID)
	early.Body.Close()
	if early.StatusCode != http.StatusConflict {
		t.Fatalf("credit linked before supplier acceptance: %d", early.StatusCode)
	}
	for _, step := range []string{"approved", "dispatched", "accepted"} {
		payload := fmt.Sprintf(`{"status":%q,"note":%q}`, step, "Supplier return "+step)
		response := do(t, http.MethodPost, base+"/returns/"+ret.ID+"/status", payload, jsonHdr)
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("transition %s status=%d", step, response.StatusCode)
		}
	}
	linked := link(ret.ID)
	var final core.SupplierReturn
	if err := json.NewDecoder(linked.Body).Decode(&final); err != nil {
		t.Fatal(err)
	}
	linked.Body.Close()
	if linked.StatusCode != http.StatusOK || final.Status != "credited" || final.CreditNoteID == nil || *final.CreditNoteID != credit.ID || final.CreditAmountCents != 10000 {
		t.Fatalf("credit link result=%+v status=%d", final, linked.StatusCode)
	}
	replayLink := link(ret.ID)
	var replayed core.SupplierReturn
	if err := json.NewDecoder(replayLink.Body).Decode(&replayed); err != nil {
		t.Fatal(err)
	}
	replayLink.Body.Close()
	if replayLink.StatusCode != http.StatusOK || replayed.ID != final.ID || len(replayed.Events) != 5 {
		t.Fatalf("credit-note link retry was not idempotent: %+v", replayed)
	}
}
