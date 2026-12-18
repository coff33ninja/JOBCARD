package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"

	"jobcard/internal/domain"
)

type PurchaseShipmentInput struct {
	ReceiptID        string  `json:"receiptId"`
	CourierID        string  `json:"courierId"`
	CourierServiceID *string `json:"courierServiceId"`
	Waybill          string  `json:"waybill"`
	ShippedAt        *string `json:"shippedAt"`
	ExpectedAt       *string `json:"expectedAt"`
	ChargeCents      int64   `json:"chargeCents"`
	AllocationBasis  string  `json:"allocationBasis"`
	Notes            string  `json:"notes"`
}

type PurchaseShipmentEvent struct {
	ID         string  `json:"id"`
	FromStatus *string `json:"fromStatus"`
	ToStatus   string  `json:"toStatus"`
	Note       string  `json:"note"`
	OccurredAt string  `json:"occurredAt"`
}

type PurchaseShipmentAllocation struct {
	StockItemID      string `json:"stockItemId"`
	Description      string `json:"description"`
	Quantity         int    `json:"quantity"`
	AllocatedCents   int64  `json:"allocatedCents"`
	AllocationBasis  string `json:"allocationBasis"`
	AllocationWeight int64  `json:"allocationWeight"`
}

type PurchaseShipment struct {
	ID               string                       `json:"id"`
	PurchaseID       string                       `json:"purchaseId"`
	ReceiptID        string                       `json:"receiptId"`
	CourierID        string                       `json:"courierId"`
	CourierName      string                       `json:"courierName"`
	TrackingURL      string                       `json:"trackingUrl"`
	CourierServiceID *string                      `json:"courierServiceId"`
	CourierService   *string                      `json:"courierService"`
	Waybill          string                       `json:"waybill"`
	Status           string                       `json:"status"`
	ShippedAt        *string                      `json:"shippedAt"`
	ExpectedAt       *string                      `json:"expectedAt"`
	DeliveredAt      *string                      `json:"deliveredAt"`
	ChargeCents      int64                        `json:"chargeCents"`
	AllocationBasis  string                       `json:"allocationBasis"`
	Notes            string                       `json:"notes"`
	CreatedAt        string                       `json:"createdAt"`
	UpdatedAt        string                       `json:"updatedAt"`
	Events           []PurchaseShipmentEvent      `json:"events"`
	Allocations      []PurchaseShipmentAllocation `json:"allocations"`
}

func normalizePurchaseShipmentInput(in PurchaseShipmentInput) PurchaseShipmentInput {
	in.ReceiptID = strings.TrimSpace(in.ReceiptID)
	in.CourierID = strings.TrimSpace(in.CourierID)
	in.Waybill = strings.TrimSpace(in.Waybill)
	in.Notes = strings.TrimSpace(in.Notes)
	if basis, err := normalizeFreightAllocationBasis(in.AllocationBasis); err == nil {
		in.AllocationBasis = basis
	}
	if in.CourierServiceID != nil {
		value := strings.TrimSpace(*in.CourierServiceID)
		if value == "" {
			in.CourierServiceID = nil
		} else {
			in.CourierServiceID = &value
		}
	}
	return in
}

func validatePurchaseShipmentInput(in PurchaseShipmentInput) error {
	fields := map[string]string{}
	if _, err := normalizeFreightAllocationBasis(in.AllocationBasis); err != nil {
		fields["allocationBasis"] = "Choose value, quantity, weight or equal"
	}
	if in.ReceiptID == "" || len(in.ReceiptID) > 160 {
		fields["receiptId"] = "Choose a valid purchase receipt"
	}
	if in.CourierID == "" || len(in.CourierID) > 160 {
		fields["courierId"] = "Choose a courier"
	}
	if in.Waybill == "" || len(in.Waybill) > 160 {
		fields["waybill"] = "Required (maximum 160 characters)"
	}
	if in.ChargeCents < 0 {
		fields["chargeCents"] = "Must be zero or greater"
	}
	if in.ShippedAt != nil && !domain.ValidDate(*in.ShippedAt) {
		fields["shippedAt"] = "Must be YYYY-MM-DD"
	}
	if in.ExpectedAt != nil && !domain.ValidDate(*in.ExpectedAt) {
		fields["expectedAt"] = "Must be YYYY-MM-DD"
	}
	if in.ShippedAt != nil && in.ExpectedAt != nil && *in.ExpectedAt < *in.ShippedAt {
		fields["expectedAt"] = "Must be on or after the shipped date"
	}
	if len(in.Notes) > 4000 {
		fields["notes"] = "Maximum 4,000 characters"
	}
	if len(fields) > 0 {
		return invalid("Invalid shipment details", fields)
	}
	return nil
}

// CreatePurchaseShipment records one courier consignment for a single purchase receipt.
// A receipt has one shipment record so its freight charge can be allocated exactly once.
func (s *Service) CreatePurchaseShipment(purchaseID string, input PurchaseShipmentInput, idempotencyKey string) (PurchaseShipment, error) {
	purchaseID = strings.TrimSpace(purchaseID)
	in := normalizePurchaseShipmentInput(input)
	if err := validatePurchaseShipmentInput(in); err != nil {
		return PurchaseShipment{}, err
	}
	key := strings.TrimSpace(idempotencyKey)
	if key == "" || key != idempotencyKey || !validIdempotencyKey(key) {
		return PurchaseShipment{}, invalid("A valid Idempotency-Key is required", map[string]string{"Idempotency-Key": "Use 8-128 ASCII letters, digits, or . _ : - characters"})
	}
	encoded, err := json.Marshal(struct {
		PurchaseID string
		Input      PurchaseShipmentInput
	}{purchaseID, in})
	if err != nil {
		return PurchaseShipment{}, err
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])
	tx, err := s.DB.Begin()
	if err != nil {
		return PurchaseShipment{}, err
	}
	defer tx.Rollback()

	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM purchase_shipments WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return PurchaseShipment{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different shipment")
		}
		value, err := getPurchaseShipment(tx, existingID)
		if err != nil {
			return PurchaseShipment{}, err
		}
		if err := tx.Commit(); err != nil {
			return PurchaseShipment{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipment{}, err
	}

	var receiptPurchaseID string
	if err := tx.QueryRow("SELECT purchase_id FROM purchase_receipts WHERE id=?", in.ReceiptID).Scan(&receiptPurchaseID); errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipment{}, notFound("Purchase receipt", in.ReceiptID)
	} else if err != nil {
		return PurchaseShipment{}, err
	}
	if receiptPurchaseID != purchaseID {
		return PurchaseShipment{}, notFound("Purchase receipt", in.ReceiptID)
	}
	var activeAllocations int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM purchase_receipt_lines rl
		JOIN stock_allocations sa ON sa.item_id=rl.stock_item_id
		LEFT JOIN stock_allocation_reversals sr ON sr.allocation_id=sa.id
		WHERE rl.receipt_id=? AND sr.id IS NULL`, in.ReceiptID).Scan(&activeAllocations); err != nil {
		return PurchaseShipment{}, err
	}
	if activeAllocations > 0 {
		return PurchaseShipment{}, appErr(http.StatusConflict, "SHIPMENT_STOCK_ALREADY_ALLOCATED", "Reverse active stock allocations before adding freight so landed cost is included in client pricing")
	}
	var archived sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM couriers WHERE id=?", in.CourierID).Scan(&archived); errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipment{}, notFound("Courier", in.CourierID)
	} else if err != nil {
		return PurchaseShipment{}, err
	}
	if archived.Valid {
		return PurchaseShipment{}, appErr(http.StatusConflict, "COURIER_ARCHIVED", "Restore the courier before recording a shipment")
	}
	if in.CourierServiceID != nil {
		var serviceArchived sql.NullString
		if err := tx.QueryRow("SELECT archived_at FROM courier_services WHERE id=? AND courier_id=?", *in.CourierServiceID, in.CourierID).Scan(&serviceArchived); errors.Is(err, sql.ErrNoRows) {
			return PurchaseShipment{}, invalid("Courier service does not belong to the selected courier", map[string]string{"courierServiceId": "Choose a service belonging to this courier"})
		} else if err != nil {
			return PurchaseShipment{}, err
		}
		if serviceArchived.Valid {
			return PurchaseShipment{}, appErr(http.StatusConflict, "COURIER_SERVICE_ARCHIVED", "Restore the courier service before recording a shipment")
		}
	}
	var existingShipment string
	if err := tx.QueryRow("SELECT id FROM purchase_shipments WHERE receipt_id=?", in.ReceiptID).Scan(&existingShipment); err == nil {
		return PurchaseShipment{}, appErr(http.StatusConflict, "RECEIPT_ALREADY_SHIPPED", "This receipt already has a shipment record")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipment{}, err
	}
	var itemCount int
	if err := tx.QueryRow("SELECT COUNT(*) FROM purchase_receipt_lines WHERE receipt_id=?", in.ReceiptID).Scan(&itemCount); err != nil {
		return PurchaseShipment{}, err
	}
	if itemCount == 0 {
		return PurchaseShipment{}, appErr(http.StatusConflict, "EMPTY_PURCHASE_RECEIPT", "A shipment requires a receipt containing stock")
	}
	freightRows, err := tx.Query(`SELECT rl.quantity,si.unit_cost_cents,si.weight_grams
		FROM purchase_receipt_lines rl JOIN stock_items si ON si.id=rl.stock_item_id
		WHERE rl.receipt_id=? ORDER BY rl.rowid`, in.ReceiptID)
	if err != nil {
		return PurchaseShipment{}, err
	}
	freightLines := make([]FreightAllocationLine, 0, itemCount)
	for freightRows.Next() {
		var line FreightAllocationLine
		if err := freightRows.Scan(&line.Quantity, &line.UnitCostCents, &line.WeightGrams); err != nil {
			freightRows.Close()
			return PurchaseShipment{}, err
		}
		freightLines = append(freightLines, line)
	}
	if err := freightRows.Err(); err != nil {
		freightRows.Close()
		return PurchaseShipment{}, err
	}
	if err := freightRows.Close(); err != nil {
		return PurchaseShipment{}, err
	}
	if _, _, err := calculateFreightAllocationWeights(in.AllocationBasis, freightLines); err != nil {
		return PurchaseShipment{}, err
	}
	now := nowISO()
	id := newID("purchase-shipment")
	var serviceID any
	if in.CourierServiceID != nil {
		serviceID = *in.CourierServiceID
	}
	if _, err := tx.Exec("UPDATE stock_intakes SET courier_allocation_basis=? WHERE id=(SELECT stock_intake_id FROM purchase_receipts WHERE id=?)", in.AllocationBasis, in.ReceiptID); err != nil {
		return PurchaseShipment{}, err
	}
	if _, err := tx.Exec(`INSERT INTO purchase_shipments(id,purchase_id,receipt_id,courier_id,courier_service_id,waybill,status,shipped_at,expected_at,charge_cents,allocation_basis,notes,idempotency_key,request_fingerprint,created_at,updated_at) VALUES(?,?,?,?,?,?,'booked',?,?,?,?,?,?,?,?,?)`,
		id, purchaseID, in.ReceiptID, in.CourierID, serviceID, in.Waybill, in.ShippedAt, in.ExpectedAt, in.ChargeCents, in.AllocationBasis, in.Notes, key, fingerprint, now, now); err != nil {
		return PurchaseShipment{}, err
	}
	if _, err := tx.Exec("INSERT INTO purchase_shipment_events(id,shipment_id,from_status,to_status,note,occurred_at) VALUES(?,?,NULL,'booked','Shipment recorded',?)", newID("shipment-event"), id, now); err != nil {
		return PurchaseShipment{}, err
	}
	detail, _ := json.Marshal(map[string]any{"receiptId": in.ReceiptID, "courierId": in.CourierID, "chargeCents": in.ChargeCents})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_shipment_created", id, string(detail)); err != nil {
		return PurchaseShipment{}, err
	}
	value, err := getPurchaseShipment(tx, id)
	if err != nil {
		return PurchaseShipment{}, err
	}
	if err := tx.Commit(); err != nil {
		return PurchaseShipment{}, err
	}
	return value, nil
}

func (s *Service) ListPurchaseShipments(purchaseID string) ([]PurchaseShipment, error) {
	if _, err := s.GetPurchase(purchaseID); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query("SELECT id FROM purchase_shipments WHERE purchase_id=? ORDER BY created_at,id", purchaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]PurchaseShipment, 0, len(ids))
	for _, id := range ids {
		value, err := getPurchaseShipment(s.DB, id)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func getPurchaseShipment(q queryer, id string) (PurchaseShipment, error) {
	var value PurchaseShipment
	var serviceID, serviceName, shippedAt, expectedAt, deliveredAt sql.NullString
	err := q.QueryRow(`SELECT sh.id,sh.purchase_id,sh.receipt_id,sh.courier_id,c.name,c.tracking_url,sh.courier_service_id,cs.name,
		sh.waybill,sh.status,sh.shipped_at,sh.expected_at,sh.delivered_at,sh.charge_cents,sh.allocation_basis,sh.notes,sh.created_at,sh.updated_at
		FROM purchase_shipments sh JOIN couriers c ON c.id=sh.courier_id
		LEFT JOIN courier_services cs ON cs.id=sh.courier_service_id WHERE sh.id=?`, id).Scan(
		&value.ID, &value.PurchaseID, &value.ReceiptID, &value.CourierID, &value.CourierName, &value.TrackingURL, &serviceID, &serviceName,
		&value.Waybill, &value.Status, &shippedAt, &expectedAt, &deliveredAt, &value.ChargeCents, &value.AllocationBasis, &value.Notes, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return value, notFound("Shipment", id)
	}
	if err != nil {
		return value, err
	}
	if strings.Contains(value.TrackingURL, "{waybill}") {
		value.TrackingURL = strings.ReplaceAll(value.TrackingURL, "{waybill}", url.PathEscape(value.Waybill))
	} else {
		value.TrackingURL = ""
	}
	if serviceID.Valid {
		value.CourierServiceID = &serviceID.String
	}
	if serviceName.Valid {
		value.CourierService = &serviceName.String
	}
	if shippedAt.Valid {
		value.ShippedAt = &shippedAt.String
	}
	if expectedAt.Valid {
		value.ExpectedAt = &expectedAt.String
	}
	if deliveredAt.Valid {
		value.DeliveredAt = &deliveredAt.String
	}
	value.Events = []PurchaseShipmentEvent{}
	events, err := q.Query("SELECT id,from_status,to_status,note,occurred_at FROM purchase_shipment_events WHERE shipment_id=? ORDER BY rowid", id)
	if err != nil {
		return value, err
	}
	for events.Next() {
		var event PurchaseShipmentEvent
		var from sql.NullString
		if err := events.Scan(&event.ID, &from, &event.ToStatus, &event.Note, &event.OccurredAt); err != nil {
			events.Close()
			return value, err
		}
		if from.Valid {
			event.FromStatus = &from.String
		}
		value.Events = append(value.Events, event)
	}
	if err := events.Err(); err != nil {
		events.Close()
		return value, err
	}
	events.Close()
	value.Allocations = []PurchaseShipmentAllocation{}
	allocations, err := q.Query(`SELECT a.stock_item_id,si.description,rl.quantity,a.allocated_cents,a.allocation_basis,
			CASE WHEN a.allocation_weight=0 AND a.allocation_basis='value' THEN a.weight_cents ELSE a.allocation_weight END
		FROM purchase_shipment_cost_allocations a JOIN stock_items si ON si.id=a.stock_item_id
		JOIN purchase_receipt_lines rl ON rl.stock_item_id=si.id WHERE a.shipment_id=? ORDER BY a.rowid`, id)
	if err != nil {
		return value, err
	}
	for allocations.Next() {
		var allocation PurchaseShipmentAllocation
		if err := allocations.Scan(&allocation.StockItemID, &allocation.Description, &allocation.Quantity, &allocation.AllocatedCents, &allocation.AllocationBasis, &allocation.AllocationWeight); err != nil {
			allocations.Close()
			return value, err
		}
		value.Allocations = append(value.Allocations, allocation)
	}
	if err := allocations.Err(); err != nil {
		allocations.Close()
		return value, err
	}
	allocations.Close()
	return value, nil
}

func (s *Service) SetPurchaseShipmentStatus(id, status, note string) (PurchaseShipment, error) {
	id = strings.TrimSpace(id)
	status = strings.TrimSpace(status)
	note = strings.TrimSpace(note)
	if len(note) > 1000 {
		return PurchaseShipment{}, invalid("Shipment status note is too long", map[string]string{"note": "Maximum 1,000 characters"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return PurchaseShipment{}, err
	}
	defer tx.Rollback()
	var current, receiptID, allocationBasis string
	var charge int64
	err = tx.QueryRow("SELECT status,receipt_id,charge_cents,allocation_basis FROM purchase_shipments WHERE id=?", id).Scan(&current, &receiptID, &charge, &allocationBasis)
	if errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipment{}, notFound("Shipment", id)
	}
	if err != nil {
		return PurchaseShipment{}, err
	}
	allowed := false
	switch current {
	case "booked":
		allowed = status == "in_transit" || status == "cancelled"
	case "in_transit":
		allowed = status == "delivered" || status == "exception" || status == "cancelled"
	case "exception":
		allowed = status == "in_transit" || status == "cancelled"
	}
	if !allowed {
		return PurchaseShipment{}, appErr(http.StatusConflict, "SHIPMENT_STATUS_CONFLICT", "Shipment cannot make that status transition")
	}
	now := nowISO()
	var delivered any
	if status == "delivered" {
		delivered = now
	}
	if _, err := tx.Exec("UPDATE purchase_shipments SET status=?,delivered_at=?,updated_at=? WHERE id=?", status, delivered, now, id); err != nil {
		return PurchaseShipment{}, err
	}
	if status == "delivered" {
		var intakeID string
		if err := tx.QueryRow("SELECT stock_intake_id FROM purchase_receipts WHERE id=?", receiptID).Scan(&intakeID); err != nil {
			return PurchaseShipment{}, err
		}
		type itemWeight struct {
			id, description       string
			quantity, weightGrams int
			unitCost              int64
		}
		rows, err := tx.Query(`SELECT si.id,si.description,prl.quantity,si.unit_cost_cents,si.weight_grams
			FROM purchase_receipt_lines prl JOIN stock_items si ON si.id=prl.stock_item_id
			WHERE prl.receipt_id=? ORDER BY prl.rowid`, receiptID)
		if err != nil {
			return PurchaseShipment{}, err
		}
		items := []itemWeight{}
		freightLines := []FreightAllocationLine{}
		valueWeights := []int64{}
		for rows.Next() {
			var item itemWeight
			if err := rows.Scan(&item.id, &item.description, &item.quantity, &item.unitCost, &item.weightGrams); err != nil {
				rows.Close()
				return PurchaseShipment{}, err
			}
			if item.quantity < 1 || item.unitCost <= 0 || int64(item.quantity) > math.MaxInt64/item.unitCost {
				rows.Close()
				return PurchaseShipment{}, fmt.Errorf("shipment stock value exceeds supported range")
			}
			valueWeight := item.unitCost * int64(item.quantity)
			valueWeights = append(valueWeights, valueWeight)
			freightLines = append(freightLines, FreightAllocationLine{Quantity: item.quantity, UnitCostCents: item.unitCost, WeightGrams: item.weightGrams})
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return PurchaseShipment{}, err
		}
		rows.Close()
		weights, totalWeight, err := calculateFreightAllocationWeights(allocationBasis, freightLines)
		if err != nil {
			return PurchaseShipment{}, err
		}
		shares, err := allocateCourierCost(charge, totalWeight, weights)
		if err != nil {
			return PurchaseShipment{}, err
		}
		if _, err := tx.Exec("UPDATE stock_intakes SET couriered=1,courier_cost_cents=courier_cost_cents+?,courier_allocation_basis=? WHERE id=?", charge, allocationBasis, intakeID); err != nil {
			return PurchaseShipment{}, err
		}
		for i, item := range items {
			if _, err := tx.Exec("UPDATE stock_items SET courier_allocated_cents=courier_allocated_cents+? WHERE id=?", shares[i], item.id); err != nil {
				return PurchaseShipment{}, err
			}
			if _, err := tx.Exec("INSERT INTO purchase_shipment_cost_allocations(id,shipment_id,stock_item_id,weight_cents,allocated_cents,created_at,allocation_basis,allocation_weight) VALUES(?,?,?,?,?,?,?,?)",
				newID("shipment-cost-allocation"), id, item.id, valueWeights[i], shares[i], now, allocationBasis, weights[i]); err != nil {
				return PurchaseShipment{}, err
			}
		}
	}
	if _, err := tx.Exec("INSERT INTO purchase_shipment_events(id,shipment_id,from_status,to_status,note,occurred_at) VALUES(?,?,?,?,?,?)",
		newID("shipment-event"), id, current, status, note, now); err != nil {
		return PurchaseShipment{}, err
	}
	detail, _ := json.Marshal(map[string]any{"from": current, "to": status, "chargeCents": charge})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_shipment_status_changed", id, string(detail)); err != nil {
		return PurchaseShipment{}, err
	}
	value, err := getPurchaseShipment(tx, id)
	if err != nil {
		return PurchaseShipment{}, err
	}
	if err := tx.Commit(); err != nil {
		return PurchaseShipment{}, err
	}
	return value, nil
}
