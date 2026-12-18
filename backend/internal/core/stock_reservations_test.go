package core

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCustomerStockReservationLifecycleReleaseExpiryAndConversion(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-18" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	name := "Reservation Client"
	client, err := svc.CreateClient(ClientInput{Name: Opt[string]{Set: true, Val: &name}})
	if err != nil {
		t.Fatal(err)
	}
	items, err := svc.CreateStockIntake(StockIntakeInput{Source: "on_hand", Items: []StockIntakeLineInput{{Description: "Reserved NVMe", Quantity: 5, UnitCostCents: 10000, MarkupPercent: 9}}})
	if err != nil {
		t.Fatal(err)
	}
	itemID := items[0].ID
	first, err := svc.CreateStockReservation(StockReservationInput{StockItemID: itemID, ClientID: client.ID, Quantity: 3, Reason: "Client approved quotation", IdempotencyKey: "customer-reserve-test-001"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != StockReservationReserved {
		t.Fatalf("initial reservation=%+v", first)
	}
	stock, err := svc.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if stock[0].QuantityAvailable != 2 {
		t.Fatalf("reserved quantity not removed from availability: %+v", stock[0])
	}
	if _, err := svc.AllocateStockWithIdempotency(itemID, client.ID, 3, "customer-reserve-allocate-001"); err == nil {
		t.Fatal("normal allocation consumed reserved units")
	}
	_, err = svc.AdjustStock(itemID, StockAdjustmentInput{Kind: "stock_count", QuantityDelta: -3, Reason: "Count mismatch", IdempotencyKey: "customer-reserve-adjust-001"})
	if appError, ok := err.(*AppError); !ok || appError.Code != "STOCK_RESERVED" {
		t.Fatalf("adjustment did not respect reservation: %v", err)
	}
	released, err := svc.SetStockReservationStatus(first.ID, StockReservationReleased, "Client postponed repair")
	if err != nil {
		t.Fatal(err)
	}
	replayRelease, err := svc.SetStockReservationStatus(first.ID, StockReservationReleased, "Client postponed repair")
	if err != nil {
		t.Fatal(err)
	}
	if released.Status != StockReservationReleased || len(replayRelease.Events) != 2 {
		t.Fatalf("release retry duplicated event: %+v", replayRelease)
	}
	converted, err := svc.CreateStockReservation(StockReservationInput{StockItemID: itemID, ClientID: client.ID, Quantity: 2, Reason: "Client accepted quotation", IdempotencyKey: "customer-reserve-test-002"})
	if err != nil { t.Fatal(err) }
	if _,err:=svc.DB.Exec("UPDATE stock_reservations SET reason='tampered' WHERE id=?",converted.ID);err==nil{t.Fatal("reservation details were mutable")}
	if _,err:=svc.DB.Exec("UPDATE stock_reservations SET status='converted' WHERE id=?",converted.ID);err==nil{t.Fatal("reservation converted without a linked stock allocation")}
	if _,err:=svc.DB.Exec("INSERT INTO stock_reservation_events(id,reservation_id,from_status,to_status,note,occurred_at) VALUES('duplicate-reservation-event',?,NULL,'reserved','duplicate','2026-12-18T00:00:00Z')",converted.ID);err==nil{t.Fatal("duplicate initial reservation event was accepted")}
	conversion, err := svc.ConvertStockReservation(converted.ID, "customer-reservation-convert-001")
	if err != nil {
		t.Fatal(err)
	}
	if conversion.Reservation.Status != StockReservationConverted || conversion.Reservation.AllocationID == nil || conversion.Allocation.QuantityAssigned != 2 {
		t.Fatalf("conversion result=%+v", conversion)
	}
	replayed, err := svc.ConvertStockReservation(converted.ID, "customer-reservation-convert-001")
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Reservation.AllocationID == nil || *replayed.Reservation.AllocationID != *conversion.Reservation.AllocationID {
		t.Fatalf("conversion retry created another allocation: %+v", replayed)
	}
	if _, err := svc.ConvertStockReservation(converted.ID, "customer-reservation-convert-002"); err == nil {
		t.Fatal("converted reservation accepted a second allocation key")
	}
	var allocations int
	if err := svc.DB.QueryRow("SELECT COUNT(*) FROM stock_allocations WHERE reservation_id=?", converted.ID).Scan(&allocations); err != nil {
		t.Fatal(err)
	}
	if allocations != 1 {
		t.Fatalf("reservation conversion allocations=%d", allocations)
	}
	stock, err = svc.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if stock[0].QuantityReceived != 5 || stock[0].QuantityAvailable != 3 {
		t.Fatalf("conversion did not replace reservation with allocation: %+v", stock[0])
	}
	expires := time.Now().Add(1200 * time.Millisecond).UTC().Format(time.RFC3339)
	expiring, err := svc.CreateStockReservation(StockReservationInput{StockItemID: itemID, ClientID: client.ID, Quantity: 1, Reason: "Temporary hold", ExpiresAt: expires, IdempotencyKey: "customer-reserve-test-003"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1300 * time.Millisecond)
	reservations, err := svc.ListStockReservations()
	if err != nil {
		t.Fatal(err)
	}
	foundExpired := false
	for _, reservation := range reservations {
		if reservation.ID == expiring.ID && reservation.Status == StockReservationExpired {
			foundExpired = true
		}
	}
	if !foundExpired {
		t.Fatalf("expired reservation not transitioned: %+v", reservations)
	}
	stock, err = svc.ListStockItems()
	if err != nil {
		t.Fatal(err)
	}
	if stock[0].QuantityAvailable != 3 {
		t.Fatalf("expired reservation did not release available quantity: %+v", stock[0])
	}
	if _, err := svc.DB.Exec("UPDATE stock_reservation_events SET note='tampered' WHERE reservation_id=?", converted.ID); err == nil {
		t.Fatal("reservation event history was mutable")
	}
	if _, err := svc.DB.Exec("DELETE FROM stock_reservation_events WHERE reservation_id=?", converted.ID); err == nil {
		t.Fatal("reservation event history was deletable")
	}
}
