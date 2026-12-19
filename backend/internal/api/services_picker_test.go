package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"jobcard/internal/core"
)

func pickerServer(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	svc, err := core.NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	if _, err := svc.ImportServiceCatalogue(filepath.Join("..", "..", "..", "seed", "service-catalogue.json")); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer((&Server{Svc: svc, Loopback: true}).Handler())
	t.Cleanup(ts.Close)
	return ts.URL + "/api/v1"
}

func decodeBody(t *testing.T, res *http.Response, v any) {
	t.Helper()
	b, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("not JSON (%d): %s", res.StatusCode, b)
	}
}

func TestAddServicesEndpoint(t *testing.T) {
	api := pickerServer(t)

	var client struct{ ID string }
	decodeBody(t, do(t, "POST", api+"/clients", `{"name":"Picker Client"}`, jsonHdr), &client)
	var quote struct{ ID string }
	decodeBody(t, do(t, "POST", api+"/documents", fmt.Sprintf(`{"type":"quotation","clientId":%q,"reference":"Picker"}`, client.ID), jsonHdr), &quote)
	var svcs []struct {
		ID, Code   string
		PriceCents *int64
	}
	decodeBody(t, do(t, "GET", api+"/services?q=REM-01", "", nil), &svcs)
	if len(svcs) == 0 {
		t.Fatal("catalogue search returned nothing")
	}

	servicePayload := fmt.Sprintf("{\"services\":[{\"serviceId\":%q,\"qty\":2}]}", svcs[0].ID)
	serviceHeaders := map[string]string{"Content-Type": "application/json", "Idempotency-Key": "document-service-http-retry-001"}
	res := do(t, "POST", api+"/documents/"+quote.ID+"/services", servicePayload, serviceHeaders)
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("status %d: %s", res.StatusCode, b)
	}
	var doc struct {
		Lines []struct {
			Description         string
			Qty                 float64
			TotalCents          int64
			ServiceCode         string
			PriceBasis          string
			CataloguePriceCents *int64
		}
		WorkItems  []struct{ Title string }
		TotalCents int64
	}
	decodeBody(t, res, &doc)
	if len(doc.Lines) != 1 || doc.Lines[0].Qty != 2 || doc.Lines[0].ServiceCode != "REM-01" || doc.Lines[0].CataloguePriceCents == nil {
		t.Fatalf("line/snapshot not returned: %+v", doc.Lines)
	}
	if doc.TotalCents != 2**svcs[0].PriceCents || len(doc.WorkItems) != 1 {
		t.Fatalf("total %d work items %d", doc.TotalCents, len(doc.WorkItems))
	}
	retryResponse := do(t, "POST", api+"/documents/"+quote.ID+"/services", servicePayload, serviceHeaders)
	var retryDoc struct {
		Lines []struct {
			Description string
			Qty         float64
		}
	}
	decodeBody(t, retryResponse, &retryDoc)
	if retryResponse.StatusCode != http.StatusOK || len(retryDoc.Lines) != 1 || retryDoc.Lines[0].Qty != 2 {
		t.Fatalf("service picker retry duplicated lines: status=%d lines=%+v", retryResponse.StatusCode, retryDoc.Lines)
	}
	changedResponse := do(t, "POST", api+"/documents/"+quote.ID+"/services", fmt.Sprintf("{\"services\":[{\"serviceId\":%q,\"qty\":3}]}", svcs[0].ID), serviceHeaders)
	if changedResponse.StatusCode != http.StatusConflict {
		t.Fatalf("changed service picker key status=%d", changedResponse.StatusCode)
	}
	changedResponse.Body.Close()

	var errBody struct{ Error struct{ Code string } }
	if r := do(t, "POST", api+"/documents/"+quote.ID+"/services", `{"services":[]}`, jsonHdr); r.StatusCode != 400 {
		t.Fatalf("empty selection: %d", r.StatusCode)
	}
	r := do(t, "POST", api+"/documents/missing/services", fmt.Sprintf(`{"services":[{"serviceId":%q}]}`, svcs[0].ID), jsonHdr)
	decodeBody(t, r, &errBody)
	if r.StatusCode != 404 || errBody.Error.Code != "NOT_FOUND" {
		t.Fatalf("unknown document: %d %+v", r.StatusCode, errBody)
	}

	// once issued the document is locked
	if r := do(t, "POST", api+"/documents/"+quote.ID+"/issue", "", nil); r.StatusCode != 200 {
		t.Fatalf("issue: %d", r.StatusCode)
	}
	r = do(t, "POST", api+"/documents/"+quote.ID+"/services", fmt.Sprintf(`{"services":[{"serviceId":%q}]}`, svcs[0].ID), jsonHdr)
	decodeBody(t, r, &errBody)
	if r.StatusCode != 409 || errBody.Error.Code != "CANNOT_EDIT_ISSUED" {
		t.Fatalf("issued document: %d %+v", r.StatusCode, errBody)
	}
}

func TestServiceUsageEndpointReflectsDraftSelections(t *testing.T) {
	api := pickerServer(t)
	var client struct{ ID string }
	decodeBody(t, do(t, "POST", api+"/clients", `{"name":"Usage Client"}`, jsonHdr), &client)
	var quote struct{ ID string }
	decodeBody(t, do(t, "POST", api+"/documents", fmt.Sprintf(`{"type":"quotation","clientId":%q,"reference":"Usage"}`, client.ID), jsonHdr), &quote)
	var services []struct {
		ID   string
		Code string
	}
	decodeBody(t, do(t, "GET", api+"/services?q=REM-01", "", nil), &services)
	if len(services) == 0 {
		t.Fatal("service missing")
	}
	for _, qty := range []int{2, 1} {
		headers := map[string]string{"Content-Type": "application/json", "Idempotency-Key": fmt.Sprintf("service-usage-http-%d", qty)}
		res := do(t, "POST", api+"/documents/"+quote.ID+"/services", fmt.Sprintf("{\"services\":[{\"serviceId\":%q,\"qty\":%d}]}", services[0].ID, qty), headers)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("add service status=%d", res.StatusCode)
		}
		res.Body.Close()
	}
	usageResponse := do(t, "GET", api+"/services/usage", "", nil)
	if usageResponse.StatusCode != http.StatusOK {
		t.Fatalf("usage status=%d", usageResponse.StatusCode)
	}
	var usage []core.ServiceUsage
	decodeBody(t, usageResponse, &usage)
	if len(usage) == 0 || usage[0].ServiceID != services[0].ID || usage[0].Count != 2 {
		t.Fatalf("unexpected usage ranking: %+v", usage)
	}
}

func TestCatalogueAdministrationHTTPUpdateArchiveAndRestore(t *testing.T) {
	api := pickerServer(t)
	var services []core.CatalogueService
	decodeBody(t, do(t, "GET", api+"/services?q=REM-01", "", nil), &services)
	if len(services) == 0 {
		t.Fatal("service not found")
	}
	service := services[0]
	newPrice := *service.PriceCents + 2500
	input := core.ServiceUpdateInput{
		Name: service.Name, Category: service.Category, DeliveryMode: service.DeliveryMode,
		PriceBasis: service.PriceBasis, PriceCents: &newPrice, PriceUnit: service.PriceUnit,
		DurationText: service.DurationText, Description: service.Description, Outcome: service.Outcome,
		Exclusions: service.Exclusions, Notes: service.Notes, QuoteRequired: service.QuoteRequired,
		BookingAction: service.BookingAction, SortOrder: service.SortOrder,
	}
	body, _ := json.Marshal(input)
	updatedResponse := do(t, "PUT", api+"/services/"+service.ID, string(body), jsonHdr)
	if updatedResponse.StatusCode != http.StatusOK {
		t.Fatalf("update status=%d", updatedResponse.StatusCode)
	}
	var updated core.CatalogueService
	decodeBody(t, updatedResponse, &updated)
	if updated.PriceCents == nil || *updated.PriceCents != newPrice {
		t.Fatalf("updated price not returned: %+v", updated)
	}
	updatedRetry := do(t, "PUT", api+"/services/"+service.ID, string(body), jsonHdr)
	if updatedRetry.StatusCode != http.StatusOK {
		t.Fatalf("identical catalogue PUT retry=%d", updatedRetry.StatusCode)
	}
	updatedRetry.Body.Close()
	var priceHistory []core.ServicePriceHistory
	decodeBody(t, do(t, "GET", api+"/services/"+service.ID+"/price-history", "", nil), &priceHistory)
	if len(priceHistory) != 2 || priceHistory[0].PriceCents == nil || *priceHistory[0].PriceCents != newPrice {
		t.Fatalf("price history not persisted: %+v", priceHistory)
	}
	archivedResponse := do(t, "POST", api+"/services/"+service.ID+"/archive", "", nil)
	var archived core.CatalogueService
	decodeBody(t, archivedResponse, &archived)
	if archivedResponse.StatusCode != http.StatusOK || archived.Active {
		t.Fatalf("archive response: status=%d service=%+v", archivedResponse.StatusCode, archived)
	}
	archiveRetry := do(t, "POST", api+"/services/"+service.ID+"/archive", "", nil)
	if archiveRetry.StatusCode != http.StatusOK {
		t.Fatalf("repeated catalogue archive=%d", archiveRetry.StatusCode)
	}
	archiveRetry.Body.Close()
	var active []core.CatalogueService
	decodeBody(t, do(t, "GET", api+"/services", "", nil), &active)
	for _, row := range active {
		if row.ID == service.ID {
			t.Fatal("archived service returned by active list")
		}
	}
	restoredResponse := do(t, "POST", api+"/services/"+service.ID+"/restore", "", nil)
	var restored core.CatalogueService
	decodeBody(t, restoredResponse, &restored)
	if restoredResponse.StatusCode != http.StatusOK || !restored.Active {
		t.Fatalf("restore response: status=%d service=%+v", restoredResponse.StatusCode, restored)
	}
	restoreRetry := do(t, "POST", api+"/services/"+service.ID+"/restore", "", nil)
	if restoreRetry.StatusCode != http.StatusOK {
		t.Fatalf("repeated catalogue restore=%d", restoreRetry.StatusCode)
	}
	restoreRetry.Body.Close()
}
