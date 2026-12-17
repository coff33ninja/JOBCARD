package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func TestPurchaseOrderHTTPWorkflow(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1/stock"
	supplierResponse := do(t, http.MethodPost, base+"/suppliers", `{"name":"Purchase API Supplier","paymentTermsDays":30}`, jsonHdr)
	if supplierResponse.StatusCode != http.StatusCreated {
		t.Fatalf("supplier status=%d", supplierResponse.StatusCode)
	}
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResponse.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResponse.Body.Close()

	payload := `{"supplierId":"` + supplier.ID + `","supplierInvoiceNumber":"SUP-1001","orderDate":"2026-12-17","expectedDate":"2026-12-20","notes":"API purchase","lines":[{"description":"1TB SSD","quantity":2,"unitCostCents":89909,"markupPercent":10},{"description":"Battery","quantity":1,"unitCostCents":118182,"markupPercent":9}]}`
	req, _ := http.NewRequest(http.MethodPost, base+"/purchases", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "purchase-api-key-001")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("purchase create status=%d", response.StatusCode)
	}
	var purchase core.Purchase
	if err := json.NewDecoder(response.Body).Decode(&purchase); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if purchase.Reference != "PO-2026-001" || purchase.Status != "draft" || purchase.TotalCents != 298000 || len(purchase.Lines) != 2 {
		t.Fatalf("purchase=%+v", purchase)
	}

	retryReq, _ := http.NewRequest(http.MethodPost, base+"/purchases", strings.NewReader(payload))
	retryReq.Header.Set("Content-Type", "application/json")
	retryReq.Header.Set("Idempotency-Key", "purchase-api-key-001")
	retry, err := http.DefaultClient.Do(retryReq)
	if err != nil {
		t.Fatal(err)
	}
	var repeated core.Purchase
	if err := json.NewDecoder(retry.Body).Decode(&repeated); err != nil {
		t.Fatal(err)
	}
	retry.Body.Close()
	if repeated.ID != purchase.ID {
		t.Fatalf("retry created another purchase: %+v", repeated)
	}

	listed := do(t, http.MethodGet, base+"/purchases?supplierId="+supplier.ID+"&status=draft&from=2026-12-17&to=2026-12-17", "", nil)
	var values []core.Purchase
	if err := json.NewDecoder(listed.Body).Decode(&values); err != nil {
		t.Fatal(err)
	}
	listed.Body.Close()
	if len(values) != 1 || values[0].ID != purchase.ID {
		t.Fatalf("filtered purchases=%+v", values)
	}
	fetched := do(t, http.MethodGet, base+"/purchases/"+purchase.ID, "", nil)
	var detail core.Purchase
	if err := json.NewDecoder(fetched.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	fetched.Body.Close()
	if detail.SupplierName != supplier.Name || detail.Lines[0].QuantityReceived != 0 {
		t.Fatalf("purchase detail=%+v", detail)
	}

	addedLineResponse := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/lines", `{"description":"USB-C charger","quantity":1,"unitCostCents":5000,"markupPercent":8}`, jsonHdr)
	if addedLineResponse.StatusCode != http.StatusCreated {
		t.Fatalf("add purchase line status=%d", addedLineResponse.StatusCode)
	}
	var withLine core.Purchase
	if err := json.NewDecoder(addedLineResponse.Body).Decode(&withLine); err != nil {
		t.Fatal(err)
	}
	addedLineResponse.Body.Close()
	if len(withLine.Lines) != 3 {
		t.Fatalf("purchase after line add=%+v", withLine)
	}
	newLine := withLine.Lines[2]
	updatedLine := do(t, http.MethodPut, base+"/purchases/"+purchase.ID+"/lines/"+newLine.ID, `{"description":"USB-C charger 65W","quantity":2,"unitCostCents":6000,"markupPercent":9}`, jsonHdr)
	if updatedLine.StatusCode != http.StatusOK {
		t.Fatalf("update purchase line status=%d", updatedLine.StatusCode)
	}
	updatedLine.Body.Close()
	deletedLine := do(t, http.MethodDelete, base+"/purchases/"+purchase.ID+"/lines/"+newLine.ID, "", nil)
	if deletedLine.StatusCode != http.StatusOK {
		t.Fatalf("delete purchase line status=%d", deletedLine.StatusCode)
	}
	deletedLine.Body.Close()
	updated := do(t, http.MethodPut, base+"/purchases/"+purchase.ID, `{"supplierInvoiceNumber":"SUP-1002","expectedDate":"2026-12-22","notes":"updated"}`, jsonHdr)
	if updated.StatusCode != http.StatusOK {
		t.Fatalf("purchase update status=%d", updated.StatusCode)
	}
	updated.Body.Close()
	ordered := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"ordered"}`, jsonHdr)
	if ordered.StatusCode != http.StatusOK {
		t.Fatalf("order status=%d", ordered.StatusCode)
	}
	ordered.Body.Close()
	lineAfterOrder := do(t, http.MethodDelete, base+"/purchases/"+purchase.ID+"/lines/"+purchase.Lines[0].ID, "", nil)
	if lineAfterOrder.StatusCode != http.StatusConflict {
		t.Fatalf("ordered purchase line delete status=%d", lineAfterOrder.StatusCode)
	}
	lineAfterOrder.Body.Close()
	editAfterOrder := do(t, http.MethodPut, base+"/purchases/"+purchase.ID, `{"notes":"no"}`, jsonHdr)
	if editAfterOrder.StatusCode != http.StatusConflict {
		t.Fatalf("ordered purchase edit status=%d", editAfterOrder.StatusCode)
	}
	editAfterOrder.Body.Close()
	cancelled := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"cancelled"}`, jsonHdr)
	if cancelled.StatusCode != http.StatusOK {
		t.Fatalf("cancel status=%d", cancelled.StatusCode)
	}
	cancelled.Body.Close()
	reopen := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"ordered"}`, jsonHdr)
	if reopen.StatusCode != http.StatusConflict {
		t.Fatalf("cancelled reopen status=%d", reopen.StatusCode)
	}
	reopen.Body.Close()

	badFilter := do(t, http.MethodGet, base+"/purchases?from=2026-12-30&to=2026-12-01", "", nil)
	if badFilter.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid date range status=%d", badFilter.StatusCode)
	}
	badFilter.Body.Close()
}

func TestPurchaseReceivingHTTPPostsPartialAndCompleteStock(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1/stock"
	supplierResponse := do(t, http.MethodPost, base+"/suppliers", `{"name":"Receipt API Supplier"}`, jsonHdr)
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResponse.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResponse.Body.Close()
	payload := `{"supplierId":"` + supplier.ID + `","orderDate":"2026-12-17","lines":[{"description":"SSD","quantity":2,"unitCostCents":10000,"markupPercent":10},{"description":"Battery","quantity":1,"unitCostCents":20000,"markupPercent":9}]}`
	created := do(t, http.MethodPost, base+"/purchases", payload, jsonHdr)
	var purchase core.Purchase
	if err := json.NewDecoder(created.Body).Decode(&purchase); err != nil {
		t.Fatal(err)
	}
	created.Body.Close()
	ordered := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"ordered"}`, jsonHdr)
	if ordered.StatusCode != http.StatusOK {
		t.Fatalf("order status=%d", ordered.StatusCode)
	}
	ordered.Body.Close()

	receivePayload := `{"lines":[{"lineId":"` + purchase.Lines[0].ID + `","quantity":1}]}`
	req, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/receive", strings.NewReader(receivePayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "receipt-http-key-001")
	first, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("partial receipt status=%d", first.StatusCode)
	}
	var receipt core.PurchaseReceiptResult
	if err := json.NewDecoder(first.Body).Decode(&receipt); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	if receipt.Purchase.Status != "partially_received" || len(receipt.Items) != 1 || receipt.Purchase.Lines[0].QuantityReceived != 1 {
		t.Fatalf("partial receipt=%+v", receipt)
	}

	retryReq, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/receive", strings.NewReader(receivePayload))
	retryReq.Header.Set("Content-Type", "application/json")
	retryReq.Header.Set("Idempotency-Key", "receipt-http-key-001")
	retry, err := http.DefaultClient.Do(retryReq)
	if err != nil {
		t.Fatal(err)
	}
	var replay core.PurchaseReceiptResult
	if err := json.NewDecoder(retry.Body).Decode(&replay); err != nil {
		t.Fatal(err)
	}
	retry.Body.Close()
	if replay.ReceiptID != receipt.ReceiptID || len(replay.Items) != 1 {
		t.Fatalf("receipt replay=%+v", replay)
	}

	secondPayload := `{"lines":[{"lineId":"` + purchase.Lines[0].ID + `","quantity":1},{"lineId":"` + purchase.Lines[1].ID + `","quantity":1}]}`
	secondReq, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/receive", strings.NewReader(secondPayload))
	secondReq.Header.Set("Content-Type", "application/json")
	secondReq.Header.Set("Idempotency-Key", "receipt-http-key-002")
	second, err := http.DefaultClient.Do(secondReq)
	if err != nil {
		t.Fatal(err)
	}
	if second.StatusCode != http.StatusCreated {
		t.Fatalf("complete receipt status=%d", second.StatusCode)
	}
	var completed core.PurchaseReceiptResult
	if err := json.NewDecoder(second.Body).Decode(&completed); err != nil {
		t.Fatal(err)
	}
	second.Body.Close()
	if completed.Purchase.Status != "received" || completed.Purchase.Lines[0].QuantityReceived != 2 || completed.Purchase.Lines[1].QuantityReceived != 1 || len(completed.Items) != 2 {
		t.Fatalf("complete receipt=%+v", completed)
	}

	receiptsResponse := do(t, http.MethodGet, base+"/purchases/"+purchase.ID+"/receipts", "", nil)
	var receiptHistory []core.PurchaseReceipt
	if err := json.NewDecoder(receiptsResponse.Body).Decode(&receiptHistory); err != nil {
		t.Fatal(err)
	}
	receiptsResponse.Body.Close()
	if len(receiptHistory) != 2 || len(receiptHistory[0].Lines) != 1 || len(receiptHistory[1].Lines) != 2 {
		t.Fatalf("receipt history=%+v", receiptHistory)
	}
	stock := do(t, http.MethodGet, base, "", nil)
	var items []core.StockItem
	if err := json.NewDecoder(stock.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	stock.Body.Close()
	received := 0
	for _, item := range items {
		if item.SupplierID == supplier.ID {
			received += item.QuantityReceived
		}
	}
	if received != 3 {
		t.Fatalf("received stock quantity=%d, want 3 (%+v)", received, items)
	}
	over := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/receive", `{"lines":[{"lineId":"`+purchase.Lines[0].ID+`","quantity":1}]}`, map[string]string{"Content-Type": "application/json", "Idempotency-Key": "receipt-http-key-003"})
	if over.StatusCode != http.StatusConflict {
		t.Fatalf("over-receipt status=%d", over.StatusCode)
	}
	over.Body.Close()
}

func TestPurchaseShipmentHTTPWorkflow(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1/stock"
	courierResponse := do(t, http.MethodPost, base+"/couriers", `{"name":"Shipment HTTP Courier","trackingUrl":"https://track.example.test/{waybill}"}`, jsonHdr)
	if courierResponse.StatusCode != http.StatusCreated {
		t.Fatalf("courier status=%d", courierResponse.StatusCode)
	}
	var courier core.Courier
	if err := json.NewDecoder(courierResponse.Body).Decode(&courier); err != nil {
		t.Fatal(err)
	}
	courierResponse.Body.Close()

	supplierResponse := do(t, http.MethodPost, base+"/suppliers", `{"name":"Shipment HTTP Supplier"}`, jsonHdr)
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResponse.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResponse.Body.Close()
	purchasePayload := `{"supplierId":"` + supplier.ID + `","orderDate":"2026-12-17","lines":[{"description":"SSD","quantity":2,"unitCostCents":10000,"markupPercent":10},{"description":"Battery","quantity":1,"unitCostCents":20000,"markupPercent":9}]}`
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
	if ordered.StatusCode != http.StatusOK {
		t.Fatalf("order status=%d", ordered.StatusCode)
	}
	receive := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/receive", `{"lines":[{"lineId":"`+purchase.Lines[0].ID+`","quantity":2},{"lineId":"`+purchase.Lines[1].ID+`","quantity":1}]}`, map[string]string{"Content-Type": "application/json", "Idempotency-Key": "shipment-http-receive-001"})
	var receipt core.PurchaseReceiptResult
	if err := json.NewDecoder(receive.Body).Decode(&receipt); err != nil {
		t.Fatal(err)
	}
	receive.Body.Close()
	if receive.StatusCode != http.StatusCreated {
		t.Fatalf("receive status=%d", receive.StatusCode)
	}

	shipmentPayload := `{"receiptId":"` + receipt.ReceiptID + `","courierId":"` + courier.ID + `","waybill":"HTTP-WB-001","chargeCents":101}`
	shipmentReq, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/shipments", strings.NewReader(shipmentPayload))
	shipmentReq.Header.Set("Content-Type", "application/json")
	shipmentReq.Header.Set("Idempotency-Key", "shipment-http-create-001")
	shipmentResponse, err := http.DefaultClient.Do(shipmentReq)
	if err != nil {
		t.Fatal(err)
	}
	var shipment core.PurchaseShipment
	if err := json.NewDecoder(shipmentResponse.Body).Decode(&shipment); err != nil {
		t.Fatal(err)
	}
	shipmentResponse.Body.Close()
	if shipmentResponse.StatusCode != http.StatusCreated || shipment.Status != "booked" {
		t.Fatalf("shipment status=%d value=%+v", shipmentResponse.StatusCode, shipment)
	}

	for _, status := range []string{"in_transit", "delivered"} {
		response := do(t, http.MethodPost, base+"/shipments/"+shipment.ID+"/status", `{"status":"`+status+`"}`, jsonHdr)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s status=%d", status, response.StatusCode)
		}
		response.Body.Close()
	}
	listed := do(t, http.MethodGet, base+"/purchases/"+purchase.ID+"/shipments", "", nil)
	var shipments []core.PurchaseShipment
	if err := json.NewDecoder(listed.Body).Decode(&shipments); err != nil {
		t.Fatal(err)
	}
	listed.Body.Close()
	if listed.StatusCode != http.StatusOK || len(shipments) != 1 || shipments[0].Status != "delivered" || len(shipments[0].Allocations) != 2 {
		t.Fatalf("shipment list response status=%d values=%+v", listed.StatusCode, shipments)
	}
}
