package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"jobcard/internal/core"
)

func TestSupplierAndCourierManagementEndpoints(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"

	createdSupplier := do(t, http.MethodPost, base+"/stock/suppliers",
		`{"name":"API Parts","paymentTermsDays":30,"leadTimeDays":4}`, jsonHdr)
	if createdSupplier.StatusCode != http.StatusCreated {
		t.Fatalf("create supplier status=%d", createdSupplier.StatusCode)
	}
	var supplier core.Supplier
	if err := json.NewDecoder(createdSupplier.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	createdSupplier.Body.Close()
	if supplier.PaymentTermsDays != 30 || supplier.LeadTimeDays != 4 {
		t.Fatalf("supplier response=%+v", supplier)
	}

	duplicate := do(t, http.MethodPost, base+"/stock/suppliers", `{"name":" api parts "}`, jsonHdr)
	if duplicate.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate supplier status=%d", duplicate.StatusCode)
	}
	duplicate.Body.Close()

	updated := do(t, http.MethodPut, base+"/stock/suppliers/"+supplier.ID,
		`{"name":"API Parts","paymentTermsDays":45,"leadTimeDays":6}`, jsonHdr)
	if updated.StatusCode != http.StatusOK {
		t.Fatalf("update supplier status=%d", updated.StatusCode)
	}
	updated.Body.Close()

	archiveSupplier := do(t, http.MethodPost, base+"/stock/suppliers/"+supplier.ID+"/archive", `{}`, jsonHdr)
	if archiveSupplier.StatusCode != http.StatusOK {
		t.Fatalf("archive supplier status=%d", archiveSupplier.StatusCode)
	}
	archiveSupplier.Body.Close()
	activeSuppliers := do(t, http.MethodGet, base+"/stock/suppliers", "", nil)
	var active []core.Supplier
	if err := json.NewDecoder(activeSuppliers.Body).Decode(&active); err != nil {
		t.Fatal(err)
	}
	activeSuppliers.Body.Close()
	if len(active) != 0 {
		t.Fatalf("archived supplier appeared in active list: %+v", active)
	}
	restoreSupplier := do(t, http.MethodPost, base+"/stock/suppliers/"+supplier.ID+"/restore", `{}`, jsonHdr)
	if restoreSupplier.StatusCode != http.StatusOK {
		t.Fatalf("restore supplier status=%d", restoreSupplier.StatusCode)
	}
	restoreSupplier.Body.Close()

	createdCourier := do(t, http.MethodPost, base+"/stock/couriers",
		`{"name":"API Courier","trackingUrl":"https://track.example.test/{waybill}"}`, jsonHdr)
	if createdCourier.StatusCode != http.StatusCreated {
		t.Fatalf("create courier status=%d", createdCourier.StatusCode)
	}
	var courier core.Courier
	if err := json.NewDecoder(createdCourier.Body).Decode(&courier); err != nil {
		t.Fatal(err)
	}
	createdCourier.Body.Close()

	createdService := do(t, http.MethodPost, base+"/stock/couriers/"+courier.ID+"/services",
		`{"name":"Overnight","pricingModel":"per_kg","baseCents":2500,"perKgCents":1000,"minimumCents":2500,"fuelSurchargePercent":5}`, jsonHdr)
	if createdService.StatusCode != http.StatusCreated {
		t.Fatalf("create courier service status=%d", createdService.StatusCode)
	}
	var service core.CourierService
	if err := json.NewDecoder(createdService.Body).Decode(&service); err != nil {
		t.Fatal(err)
	}
	createdService.Body.Close()
	if service.PricingModel != "per_kg" || service.PerKGCents != 1000 {
		t.Fatalf("courier service=%+v", service)
	}

	invalidService := do(t, http.MethodPut, base+"/stock/courier-services/"+service.ID,
		`{"name":"Overnight","pricingModel":"per_kg","baseCents":-1}`, jsonHdr)
	if invalidService.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid courier service status=%d", invalidService.StatusCode)
	}
	invalidService.Body.Close()

	archiveService := do(t, http.MethodPost, base+"/stock/courier-services/"+service.ID+"/archive", `{}`, jsonHdr)
	if archiveService.StatusCode != http.StatusOK {
		t.Fatalf("archive courier service status=%d", archiveService.StatusCode)
	}
	archiveService.Body.Close()
	restoreService := do(t, http.MethodPost, base+"/stock/courier-services/"+service.ID+"/restore", `{}`, jsonHdr)
	if restoreService.StatusCode != http.StatusOK {
		t.Fatalf("restore courier service status=%d", restoreService.StatusCode)
	}
	restoreService.Body.Close()

	archiveCourier := do(t, http.MethodPost, base+"/stock/couriers/"+courier.ID+"/archive", `{}`, jsonHdr)
	if archiveCourier.StatusCode != http.StatusOK {
		t.Fatalf("archive courier status=%d", archiveCourier.StatusCode)
	}
	archiveCourier.Body.Close()
	archivedService := do(t, http.MethodPost, base+"/stock/couriers/"+courier.ID+"/services",
		`{"name":"Local","pricingModel":"manual"}`, jsonHdr)
	if archivedService.StatusCode != http.StatusConflict {
		t.Fatalf("service on archived courier status=%d", archivedService.StatusCode)
	}
	archivedService.Body.Close()
	restoreCourier := do(t, http.MethodPost, base+"/stock/couriers/"+courier.ID+"/restore", `{}`, jsonHdr)
	if restoreCourier.StatusCode != http.StatusOK {
		t.Fatalf("restore courier status=%d", restoreCourier.StatusCode)
	}
	restoreCourier.Body.Close()

	listCouriers := do(t, http.MethodGet, base+"/stock/couriers", "", nil)
	var couriers []core.Courier
	if err := json.NewDecoder(listCouriers.Body).Decode(&couriers); err != nil {
		t.Fatal(err)
	}
	listCouriers.Body.Close()
	if len(couriers) != 1 || len(couriers[0].Services) != 1 {
		t.Fatalf("couriers=%+v", couriers)
	}
}

func TestStockIntakeLinksSupplierMasterRecordThroughHTTP(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	response := do(t, http.MethodPost, base+"/stock/intakes",
		`{"source":"purchase","supplier":"Parts Shop API","couriered":false,"courierCostCents":0,"items":[{"description":"SSD","quantity":1,"unitCostCents":10000,"markupPercent":10}]}`, jsonHdr)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("stock intake status=%d", response.StatusCode)
	}
	var items []core.StockItem
	if err := json.NewDecoder(response.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if len(items) != 1 || items[0].SupplierID == "" {
		t.Fatalf("intake supplier link missing: %+v", items)
	}
	suppliers := do(t, http.MethodGet, base+"/stock/suppliers", "", nil)
	var values []core.Supplier
	if err := json.NewDecoder(suppliers.Body).Decode(&values); err != nil {
		t.Fatal(err)
	}
	suppliers.Body.Close()
	if len(values) != 1 || values[0].ID != items[0].SupplierID {
		t.Fatalf("supplier master list=%+v stock item=%+v", values, items[0])
	}
}
