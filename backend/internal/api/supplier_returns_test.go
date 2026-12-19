package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func uploadReturnDispatchProof(t *testing.T, client *http.Client, url, proofType, filename string, data []byte) *http.Response {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("proofType", proofType); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, url, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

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
	courierResponse := do(t, http.MethodPost, base+"/couriers", `{"name":"Return Dispatch Courier","trackingUrl":"https://track.example/{waybill}"}`, jsonHdr)
	var courier core.Courier
	if err := json.NewDecoder(courierResponse.Body).Decode(&courier); err != nil {
		t.Fatal(err)
	}
	courierResponse.Body.Close()
	if courierResponse.StatusCode != http.StatusCreated {
		t.Fatalf("courier status=%d", courierResponse.StatusCode)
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
	directDispatch := do(t, http.MethodPost, base+"/returns/"+ret.ID+"/status", `{"status":"dispatched","note":"Manual dispatch without courier"}`, jsonHdr)
	directDispatch.Body.Close()
	if directDispatch.StatusCode != http.StatusConflict {
		t.Fatalf("manual dispatch without courier details status=%d", directDispatch.StatusCode)
	}
	dispatchRequest, _ := http.NewRequest(http.MethodPost, base+"/returns/"+ret.ID+"/dispatch", strings.NewReader(`{"courierId":"`+courier.ID+`","waybill":"RET-HTTP-001","expectedDeliveryAt":"2026-12-20T12:00:00Z"}`))
	dispatchRequest.Header.Set("Content-Type", "application/json")
	dispatchRequest.Header.Set("Idempotency-Key", "return-dispatch-http-001")
	dispatchResponse, err := ts.Client().Do(dispatchRequest)
	if err != nil {
		t.Fatal(err)
	}
	var dispatch core.SupplierReturnDispatch
	if err := json.NewDecoder(dispatchResponse.Body).Decode(&dispatch); err != nil {
		t.Fatal(err)
	}
	dispatchResponse.Body.Close()
	if dispatchResponse.StatusCode != http.StatusCreated || dispatch.Waybill != "RET-HTTP-001" || dispatch.Status != "booked" {
		t.Fatalf("dispatch booking status=%d dispatch=%+v", dispatchResponse.StatusCode, dispatch)
	}
	dispatchProofData := []byte("%PDF-1.7\\nCourier handover proof\\n")
	invalidReceipt := uploadReturnDispatchProof(t, ts.Client(), base+"/return-dispatches/"+dispatch.ID+"/proofs", "receipt", "early-receipt.pdf", dispatchProofData)
	invalidReceipt.Body.Close()
	if invalidReceipt.StatusCode != http.StatusConflict {
		t.Fatalf("receipt proof before delivery status=%d", invalidReceipt.StatusCode)
	}
	dispatchProofResponse := uploadReturnDispatchProof(t, ts.Client(), base+"/return-dispatches/"+dispatch.ID+"/proofs", "dispatch", "handover.pdf", dispatchProofData)
	var dispatchProof core.SupplierReturnDispatchProof
	if err := json.NewDecoder(dispatchProofResponse.Body).Decode(&dispatchProof); err != nil {
		t.Fatal(err)
	}
	dispatchProofResponse.Body.Close()
	if dispatchProofResponse.StatusCode != http.StatusCreated || dispatchProof.ProofType != "dispatch" {
		t.Fatalf("dispatch proof upload status=%d proof=%+v", dispatchProofResponse.StatusCode, dispatchProof)
	}
	duplicateProof := uploadReturnDispatchProof(t, ts.Client(), base+"/return-dispatches/"+dispatch.ID+"/proofs", "dispatch", "handover-copy.pdf", dispatchProofData)
	var duplicate core.SupplierReturnDispatchProof
	if err := json.NewDecoder(duplicateProof.Body).Decode(&duplicate); err != nil {
		t.Fatal(err)
	}
	duplicateProof.Body.Close()
	if duplicateProof.StatusCode != http.StatusOK || duplicate.ID != dispatchProof.ID {
		t.Fatalf("duplicate proof was not deduplicated: status=%d proof=%+v", duplicateProof.StatusCode, duplicate)
	}
	collected := do(t, http.MethodPost, base+"/return-dispatches/"+dispatch.ID+"/status", `{"status":"collected","note":"Courier collected parcel"}`, jsonHdr)
	var collectedValue core.SupplierReturnDispatch
	if err := json.NewDecoder(collected.Body).Decode(&collectedValue); err != nil {
		t.Fatal(err)
	}
	collected.Body.Close()
	if collected.StatusCode != http.StatusOK {
		t.Fatalf("courier collection status=%d", collected.StatusCode)
	}
	collectedRetry := do(t, http.MethodPost, base+"/return-dispatches/"+dispatch.ID+"/status", `{"status":"collected","note":"Courier collected parcel"}`, jsonHdr)
	var collectedAgain core.SupplierReturnDispatch
	if err := json.NewDecoder(collectedRetry.Body).Decode(&collectedAgain); err != nil {
		t.Fatal(err)
	}
	collectedRetry.Body.Close()
	if collectedRetry.StatusCode != http.StatusOK || len(collectedAgain.Events) != len(collectedValue.Events) {
		t.Fatalf("dispatch status retry duplicated events: status=%d first=%d retry=%d", collectedRetry.StatusCode, len(collectedValue.Events), len(collectedAgain.Events))
	}
	changedNoteRetry := do(t, http.MethodPost, base+"/return-dispatches/"+dispatch.ID+"/status", `{"status":"collected","note":"Different note"}`, jsonHdr)
	changedNoteRetry.Body.Close()
	if changedNoteRetry.StatusCode != http.StatusConflict {
		t.Fatalf("same dispatch status with changed note=%d, want 409", changedNoteRetry.StatusCode)
	}
	inTransit := do(t, http.MethodPost, base+"/return-dispatches/"+dispatch.ID+"/status", `{"status":"in_transit","note":"Courier scan received"}`, jsonHdr)
	inTransit.Body.Close()
	if inTransit.StatusCode != http.StatusOK {
		t.Fatalf("in-transit status=%d", inTransit.StatusCode)
	}
	delivered := do(t, http.MethodPost, base+"/return-dispatches/"+dispatch.ID+"/status", `{"status":"delivered","note":"Supplier received parcel"}`, jsonHdr)
	delivered.Body.Close()
	if delivered.StatusCode != http.StatusOK {
		t.Fatalf("delivery status=%d", delivered.StatusCode)
	}
	receiptProofData := []byte("%PDF-1.7\\nSupplier receipt proof\\n")
	receiptProofResponse := uploadReturnDispatchProof(t, ts.Client(), base+"/return-dispatches/"+dispatch.ID+"/proofs", "receipt", "supplier-receipt.pdf", receiptProofData)
	var receiptProof core.SupplierReturnDispatchProof
	if err := json.NewDecoder(receiptProofResponse.Body).Decode(&receiptProof); err != nil {
		t.Fatal(err)
	}
	receiptProofResponse.Body.Close()
	if receiptProofResponse.StatusCode != http.StatusCreated || receiptProof.ProofType != "receipt" {
		t.Fatalf("receipt proof upload status=%d proof=%+v", receiptProofResponse.StatusCode, receiptProof)
	}
	dispatchList := do(t, http.MethodGet, base+"/return-dispatches", "", nil)
	var dispatches []core.SupplierReturnDispatch
	if err := json.NewDecoder(dispatchList.Body).Decode(&dispatches); err != nil {
		t.Fatal(err)
	}
	dispatchList.Body.Close()
	if dispatchList.StatusCode != http.StatusOK || len(dispatches) != 1 || len(dispatches[0].Proofs) != 2 || dispatches[0].Status != "delivered" {
		t.Fatalf("dispatch register mismatch: %+v", dispatches)
	}
	download := do(t, http.MethodGet, base+"/return-dispatch-proofs/"+receiptProof.ID+"/download", "", nil)
	downloaded, err := io.ReadAll(download.Body)
	if err != nil {
		t.Fatal(err)
	}
	download.Body.Close()
	if download.StatusCode != http.StatusOK || !bytes.Equal(downloaded, receiptProofData) {
		t.Fatalf("receipt proof download status=%d bytes=%q", download.StatusCode, downloaded)
	}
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
	courierResponse := do(t, http.MethodPost, base+"/couriers", `{"name":"Credit Return Courier"}`, jsonHdr)
	var courier core.Courier
	if err := json.NewDecoder(courierResponse.Body).Decode(&courier); err != nil {
		t.Fatal(err)
	}
	courierResponse.Body.Close()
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
	approved := do(t, http.MethodPost, base+"/returns/"+ret.ID+"/status", `{"status":"approved","note":"Supplier return approved"}`, jsonHdr)
	approved.Body.Close()
	if approved.StatusCode != http.StatusOK {
		t.Fatalf("approval status=%d", approved.StatusCode)
	}
	dispatchReq, _ := http.NewRequest(http.MethodPost, base+"/returns/"+ret.ID+"/dispatch", strings.NewReader(`{"courierId":"`+courier.ID+`","waybill":"RET-CREDIT-WB-001"}`))
	dispatchReq.Header.Set("Content-Type", "application/json")
	dispatchReq.Header.Set("Idempotency-Key", "return-credit-dispatch-001")
	dispatchResp, err := ts.Client().Do(dispatchReq)
	if err != nil {
		t.Fatal(err)
	}
	var dispatch core.SupplierReturnDispatch
	if err := json.NewDecoder(dispatchResp.Body).Decode(&dispatch); err != nil {
		t.Fatal(err)
	}
	dispatchResp.Body.Close()
	if dispatchResp.StatusCode != http.StatusCreated {
		t.Fatalf("courier dispatch status=%d", dispatchResp.StatusCode)
	}
	collected := do(t, http.MethodPost, base+"/return-dispatches/"+dispatch.ID+"/status", `{"status":"collected","note":"Courier collected return"}`, jsonHdr)
	collected.Body.Close()
	if collected.StatusCode != http.StatusOK {
		t.Fatalf("courier collection status=%d", collected.StatusCode)
	}
	inTransit := do(t, http.MethodPost, base+"/return-dispatches/"+dispatch.ID+"/status", `{"status":"in_transit","note":"Courier scan received"}`, jsonHdr)
	inTransit.Body.Close()
	if inTransit.StatusCode != http.StatusOK {
		t.Fatalf("in-transit status=%d", inTransit.StatusCode)
	}
	delivered := do(t, http.MethodPost, base+"/return-dispatches/"+dispatch.ID+"/status", `{"status":"delivered","note":"Supplier received parcel"}`, jsonHdr)
	delivered.Body.Close()
	if delivered.StatusCode != http.StatusOK {
		t.Fatalf("delivery status=%d", delivered.StatusCode)
	}
	accepted := do(t, http.MethodPost, base+"/returns/"+ret.ID+"/status", `{"status":"accepted","note":"Supplier accepted return"}`, jsonHdr)
	accepted.Body.Close()
	if accepted.StatusCode != http.StatusOK {
		t.Fatalf("supplier acceptance status=%d", accepted.StatusCode)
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
