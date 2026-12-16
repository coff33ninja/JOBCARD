package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testCatalogue = `{
  "version": 1,
  "currency": "ZAR",
  "categories": [
    { "key": "remote", "label": "Remote IT Support", "sortOrder": 1 },
    { "key": "workshop", "label": "Workshop", "sortOrder": 2 }
  ],
  "services": [
    {
      "code": "REM-01",
      "name": "Driver Installation",
      "category": "remote",
      "deliveryMode": "remote",
      "priceBasis": "fixed",
      "priceCents": 20000,
      "priceUnit": "service",
      "durationText": "30 mins",
      "description": "Install drivers.",
      "outcome": "Devices work.",
      "quoteRequired": false,
      "bookingAction": "book",
      "sortOrder": 1
    },
    {
      "code": "WS-01",
      "name": "Bench Diagnosis",
      "category": "workshop",
      "deliveryMode": "workshop",
      "priceBasis": "from",
      "priceCents": 25000,
      "priceUnit": "service",
      "durationText": "24 hours",
      "description": "Bench test.",
      "outcome": "Fault found.",
      "quoteRequired": true,
      "bookingAction": "quote",
      "sortOrder": 1
    }
  ]
}`

func writeCatalogue(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "catalogue.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportServiceCatalogueIsIdempotent(t *testing.T) {
	s := newTestService(t)
	path := writeCatalogue(t, testCatalogue)

	res, err := s.ImportServiceCatalogue(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Inserted != 2 || res.PriceChanges != 2 {
		t.Fatalf("first import = %+v", res)
	}

	res, err = s.ImportServiceCatalogue(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Inserted != 0 || res.Updated != 0 || res.Unchanged != 2 || res.PriceChanges != 0 {
		t.Fatalf("second import = %+v", res)
	}

	var services, history int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM services`).Scan(&services); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM service_price_history`).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if services != 2 || history != 2 {
		t.Fatalf("services=%d history=%d, want 2 and 2", services, history)
	}
}

func TestImportServiceCatalogueRecordsPriceChange(t *testing.T) {
	s := newTestService(t)
	if _, err := s.ImportServiceCatalogue(writeCatalogue(t, testCatalogue)); err != nil {
		t.Fatal(err)
	}

	changed := testCatalogue
	for i := 0; i+len(`"priceCents": 20000`) <= len(changed); i++ {
		if changed[i:i+len(`"priceCents": 20000`)] == `"priceCents": 20000` {
			changed = changed[:i] + `"priceCents": 22000` + changed[i+len(`"priceCents": 20000`):]
			break
		}
	}
	res, err := s.ImportServiceCatalogue(writeCatalogue(t, changed))
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || res.PriceChanges != 1 || res.Unchanged != 1 {
		t.Fatalf("price change import = %+v", res)
	}

	items, err := s.ListServices(ServiceFilter{Query: "Driver"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].PriceCents == nil || *items[0].PriceCents != 22000 {
		t.Fatalf("driver service = %+v", items)
	}
	var history int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM service_price_history`).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if history != 3 {
		t.Fatalf("history = %d, want 3", history)
	}
}

func TestImportServiceCatalogueDeactivatesMissing(t *testing.T) {
	s := newTestService(t)
	if _, err := s.ImportServiceCatalogue(writeCatalogue(t, testCatalogue)); err != nil {
		t.Fatal(err)
	}

	onlyRemote := `{
	  "categories": [{ "key": "remote", "label": "Remote IT Support", "sortOrder": 1 }],
	  "services": [{
	    "code": "REM-01", "name": "Driver Installation", "category": "remote",
	    "deliveryMode": "remote", "priceBasis": "fixed", "priceCents": 20000,
	    "priceUnit": "service", "quoteRequired": false, "bookingAction": "book"
	  }]
	}`
	res, err := s.ImportServiceCatalogue(writeCatalogue(t, onlyRemote))
	if err != nil {
		t.Fatal(err)
	}
	if res.Deactivated != 1 {
		t.Fatalf("deactivate = %+v", res)
	}

	active, err := s.ListServices(ServiceFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 1 || active[0].Code != "REM-01" {
		t.Fatalf("active = %+v", active)
	}
	all, err := s.ListServices(ServiceFilter{IncludeInactive: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("all = %d, want 2", len(all))
	}
}

func TestImportServiceCatalogueRejectsCustomWithPrice(t *testing.T) {
	s := newTestService(t)
	bad := `{
	  "categories": [{ "key": "remote", "label": "Remote", "sortOrder": 1 }],
	  "services": [{
	    "code": "REM-01", "name": "Custom", "category": "remote",
	    "deliveryMode": "remote", "priceBasis": "custom", "priceCents": 100,
	    "priceUnit": "service", "bookingAction": "quote"
	  }]
	}`
	if _, err := s.ImportServiceCatalogue(writeCatalogue(t, bad)); err == nil {
		t.Fatal("expected an error for a custom service with a price")
	}
}

func TestListServicesFilters(t *testing.T) {
	s := newTestService(t)
	if _, err := s.ImportServiceCatalogue(writeCatalogue(t, testCatalogue)); err != nil {
		t.Fatal(err)
	}

	byCategory, err := s.ListServices(ServiceFilter{Category: "workshop"})
	if err != nil {
		t.Fatal(err)
	}
	if len(byCategory) != 1 || byCategory[0].Code != "WS-01" {
		t.Fatalf("category filter = %+v", byCategory)
	}

	byBasis, err := s.ListServices(ServiceFilter{PriceBasis: "from"})
	if err != nil {
		t.Fatal(err)
	}
	if len(byBasis) != 1 || byBasis[0].Code != "WS-01" {
		t.Fatalf("basis filter = %+v", byBasis)
	}

	byMode, err := s.ListServices(ServiceFilter{DeliveryMode: "remote"})
	if err != nil {
		t.Fatal(err)
	}
	if len(byMode) != 1 || byMode[0].Code != "REM-01" {
		t.Fatalf("mode filter = %+v", byMode)
	}

	if _, err := s.GetService(byCategory[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetService("missing"); err == nil {
		t.Fatal("expected not found")
	}
}

func TestImportServiceCatalogueRollsBackAllTablesWhenPriceHistoryInsertFails(t *testing.T) {
	s := newTestService(t)
	if _, err := s.ImportServiceCatalogue(writeCatalogue(t, testCatalogue)); err != nil {
		t.Fatal(err)
	}

	beforeCategories := snapshotSQLiteTable(t, s.DB, "service_categories")
	beforeServices := snapshotSQLiteTable(t, s.DB, "services")
	beforeHistory := snapshotSQLiteTable(t, s.DB, "service_price_history")
	changed := strings.Replace(testCatalogue, "20000", "22000", 1)
	if changed == testCatalogue {
		t.Fatal("test catalogue price fixture was not changed")
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_catalogue_price_history
		BEFORE INSERT ON service_price_history WHEN NEW.note='catalogue import'
		BEGIN SELECT RAISE(ABORT, 'forced price history failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportServiceCatalogue(writeCatalogue(t, changed)); err == nil {
		t.Fatal("catalogue import should fail when a later price-history insert fails")
	}

	if got := snapshotSQLiteTable(t, s.DB, "service_categories"); got != beforeCategories {
		t.Fatalf("failed import changed categories: before=%s after=%s", beforeCategories, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "services"); got != beforeServices {
		t.Fatalf("failed import changed services: before=%s after=%s", beforeServices, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "service_price_history"); got != beforeHistory {
		t.Fatalf("failed import changed price history: before=%s after=%s", beforeHistory, got)
	}
}
