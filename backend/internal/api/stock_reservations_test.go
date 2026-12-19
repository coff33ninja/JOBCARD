package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func TestCustomerStockReservationHTTPLifecycleAndAtomicConversion(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Reservation API Client"}`, jsonHdr)
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	clientResponse.Body.Close()
	intake := do(t, http.MethodPost, base+"/stock/intakes", `{"source":"on_hand","supplier":"","couriered":false,"courierCostCents":0,"items":[{"description":"Reservation API SSD","quantity":4,"unitCostCents":10000,"markupPercent":9}]}`, jsonHdr)
	var items []core.StockItem
	if err := json.NewDecoder(intake.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	intake.Body.Close()
	if intake.StatusCode != http.StatusCreated || len(items) != 1 {
		t.Fatalf("intake status=%d items=%+v", intake.StatusCode, items)
	}
	itemID := items[0].ID
	create := func(quantity int, key string) *http.Response {
		payload := `{"stockItemId":"` + itemID + `","clientId":"` + client.ID + `","quantity":` + fmt.Sprint(quantity) + `,"reason":"Approved client quote"}`
		req, err := http.NewRequest(http.MethodPost, base+"/stock/reservations", strings.NewReader(payload))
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
	first := create(2, "customer-reservation-http-001")
	var reservation core.StockReservation
	if err := json.NewDecoder(first.Body).Decode(&reservation); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	if first.StatusCode != http.StatusCreated || reservation.Status != core.StockReservationReserved {
		t.Fatalf("reservation create status=%d result=%+v", first.StatusCode, reservation)
	}
	replay := create(2, "customer-reservation-http-001")
	var replayed core.StockReservation
	if err := json.NewDecoder(replay.Body).Decode(&replayed); err != nil {
		t.Fatal(err)
	}
	replay.Body.Close()
	if replay.StatusCode != http.StatusCreated || replayed.ID != reservation.ID {
		t.Fatalf("reservation replay mismatch: %+v", replayed)
	}
	conflict := create(1, "customer-reservation-http-001")
	conflict.Body.Close()
	if conflict.StatusCode != http.StatusConflict {
		t.Fatalf("idempotency reuse status=%d", conflict.StatusCode)
	}
	stock := do(t, http.MethodGet, base+"/stock", "", nil)
	var stockItems []core.StockItem
	if err := json.NewDecoder(stock.Body).Decode(&stockItems); err != nil {
		t.Fatal(err)
	}
	stock.Body.Close()
	if stockItems[0].QuantityAvailable != 2 {
		t.Fatalf("reservation not reflected in available stock: %+v", stockItems[0])
	}
	clientAllocation := do(t, http.MethodPost, base+"/stock/items/"+itemID+"/assign", `{"clientId":"`+client.ID+`","quantity":3}`, jsonHdr)
	clientAllocation.Body.Close()
	if clientAllocation.StatusCode != http.StatusConflict {
		t.Fatalf("allocation consumed reserved quantity: %d", clientAllocation.StatusCode)
	}
	release := do(t, http.MethodPost, base+"/stock/reservations/"+reservation.ID+"/status", `{"status":"released","note":"Client postponed repair"}`, jsonHdr)
	var released core.StockReservation
	if err := json.NewDecoder(release.Body).Decode(&released); err != nil {
		t.Fatal(err)
	}
	release.Body.Close()
	if release.StatusCode != http.StatusOK || released.Status != core.StockReservationReleased {
		t.Fatalf("release status=%d reservation=%+v", release.StatusCode, released)
	}
	releaseRetry := do(t, http.MethodPost, base+"/stock/reservations/"+reservation.ID+"/status", `{"status":"released","note":"Client postponed repair"}`, jsonHdr)
	var releasedAgain core.StockReservation
	if err := json.NewDecoder(releaseRetry.Body).Decode(&releasedAgain); err != nil {
		t.Fatal(err)
	}
	releaseRetry.Body.Close()
	if releaseRetry.StatusCode != http.StatusOK || len(releasedAgain.Events) != len(released.Events) {
		t.Fatalf("release retry duplicated events: status=%d first=%d retry=%d", releaseRetry.StatusCode, len(released.Events), len(releasedAgain.Events))
	}
	second := create(2, "customer-reservation-http-002")
	var pending core.StockReservation
	if err := json.NewDecoder(second.Body).Decode(&pending); err != nil {
		t.Fatal(err)
	}
	second.Body.Close()
	convert := func() *http.Response {
		req, err := http.NewRequest(http.MethodPost, base+"/stock/reservations/"+pending.ID+"/convert", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Idempotency-Key", "customer-reservation-convert-http-001")
		response, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	convertedResponse := convert()
	var converted core.StockReservationConversionResult
	if err := json.NewDecoder(convertedResponse.Body).Decode(&converted); err != nil {
		t.Fatal(err)
	}
	convertedResponse.Body.Close()
	if convertedResponse.StatusCode != http.StatusCreated || converted.Reservation.Status != core.StockReservationConverted || converted.Reservation.AllocationID == nil || converted.Allocation.QuantityAssigned != 2 {
		t.Fatalf("conversion response=%+v status=%d", converted, convertedResponse.StatusCode)
	}
	retryResponse := convert()
	var retry core.StockReservationConversionResult
	if err := json.NewDecoder(retryResponse.Body).Decode(&retry); err != nil {
		t.Fatal(err)
	}
	retryResponse.Body.Close()
	if retryResponse.StatusCode != http.StatusCreated || retry.Reservation.AllocationID == nil || *retry.Reservation.AllocationID != *converted.Reservation.AllocationID {
		t.Fatalf("conversion retry created duplicate allocation: %+v", retry)
	}
	history := do(t, http.MethodGet, base+"/stock/reservations", "", nil)
	var reservations []core.StockReservation
	if err := json.NewDecoder(history.Body).Decode(&reservations); err != nil {
		t.Fatal(err)
	}
	history.Body.Close()
	if history.StatusCode != http.StatusOK || len(reservations) != 2 {
		t.Fatalf("reservation history status=%d rows=%+v", history.StatusCode, reservations)
	}
}
