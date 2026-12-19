package api

import (
	"fmt"
	"net/http"
	"testing"

	"jobcard/internal/core"
)

func TestCatalogueAdministrationCreateServiceAndCategoriesHTTP(t *testing.T) {
	api := pickerServer(t)
	categoryResponse := do(t, "POST", api+"/services/categories", `{"key":"new-category","label":"New category","sortOrder":20}`, jsonHdr)
	var category core.ServiceCategory
	decodeBody(t, categoryResponse, &category)
	if categoryResponse.StatusCode != http.StatusCreated || category.Key != "new-category" {
		t.Fatalf("create category status=%d category=%+v", categoryResponse.StatusCode, category)
	}
	price := int64(12345)
	payload := fmt.Sprintf(`{"code":" new-02 ","name":"New service","category":"new-category","deliveryMode":"remote","priceBasis":"fixed","priceCents":%d,"priceUnit":"service","bookingAction":"book"}`, price)
	createdResponse := do(t, "POST", api+"/services", payload, jsonHdr)
	var created core.CatalogueService
	decodeBody(t, createdResponse, &created)
	if createdResponse.StatusCode != http.StatusCreated || created.Code != "NEW-02" || created.PriceCents == nil || *created.PriceCents != price {
		t.Fatalf("create service status=%d service=%+v", createdResponse.StatusCode, created)
	}
	duplicate := do(t, "POST", api+"/services", payload, jsonHdr)
	if duplicate.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate code status=%d, want 409", duplicate.StatusCode)
	}
	updatedResponse := do(t, "PUT", api+"/services/categories/new-category", `{"label":"Updated category","sortOrder":21}`, jsonHdr)
	var updated core.ServiceCategory
	decodeBody(t, updatedResponse, &updated)
	if updatedResponse.StatusCode != http.StatusOK || updated.Label != "Updated category" || updated.Key != "new-category" {
		t.Fatalf("update category status=%d category=%+v", updatedResponse.StatusCode, updated)
	}
	updatedRetry := do(t, "PUT", api+"/services/categories/new-category", `{"label":"Updated category","sortOrder":21}`, jsonHdr)
	if updatedRetry.StatusCode != http.StatusOK {
		t.Fatalf("identical category PUT retry=%d", updatedRetry.StatusCode)
	}
	updatedRetry.Body.Close()
	inUse := do(t, "DELETE", api+"/services/categories/new-category", "", nil)
	if inUse.StatusCode != http.StatusConflict {
		t.Fatalf("in-use category delete status=%d, want 409", inUse.StatusCode)
	}
	unusedCreate := do(t, "POST", api+"/services/categories", `{"key":"unused","label":"Unused","sortOrder":99}`, jsonHdr)
	unusedCreate.Body.Close()
	unusedDelete := do(t, "DELETE", api+"/services/categories/unused", "", nil)
	if unusedDelete.StatusCode != http.StatusOK {
		t.Fatalf("unused category delete status=%d, want 200", unusedDelete.StatusCode)
	}
	unusedDeleteRetry := do(t, "DELETE", api+"/services/categories/unused", "", nil)
	if unusedDeleteRetry.StatusCode != http.StatusNotFound {
		t.Fatalf("repeated category DELETE=%d, want 404", unusedDeleteRetry.StatusCode)
	}
	unusedDeleteRetry.Body.Close()
}
