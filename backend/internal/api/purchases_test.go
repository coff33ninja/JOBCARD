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
