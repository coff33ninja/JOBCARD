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

type PurchaseShipmentLineInput struct {
	ReceiptLineID string `json:"receiptLineId"`
	Quantity      int    `json:"quantity"`
}

type PurchaseShipmentInput struct {
	ReceiptID        string                      `json:"receiptId"`
	CourierID        string                      `json:"courierId"`
	CourierServiceID *string                     `json:"courierServiceId"`
	Waybill          string                      `json:"waybill"`
	ShippedAt        *string                     `json:"shippedAt"`
	ExpectedAt       *string                     `json:"expectedAt"`
	ChargeCents      int64                       `json:"chargeCents"`
	AllocationBasis  string                      `json:"allocationBasis"`
	Notes            string                      `json:"notes"`
	Lines            []PurchaseShipmentLineInput `json:"lines,omitempty"`
}

type PurchaseShipmentParcelInput struct {
	CourierID        string                      `json:"courierId"`
	CourierServiceID *string                     `json:"courierServiceId"`
	Waybill          string                      `json:"waybill"`
	ShippedAt        *string                     `json:"shippedAt"`
	ExpectedAt       *string                     `json:"expectedAt"`
	ChargeCents      int64                       `json:"chargeCents"`
	AllocationBasis  string                      `json:"allocationBasis"`
	Notes            string                      `json:"notes"`
	Lines            []PurchaseShipmentLineInput `json:"lines"`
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

type PurchaseShipmentParcelLine struct {
	ReceiptLineID string `json:"receiptLineId"`
	StockItemID   string `json:"stockItemId"`
	Description   string `json:"description"`
	Quantity      int    `json:"quantity"`
}

type PurchaseShipmentParcel struct {
	ID               string                       `json:"id"`
	ShipmentID       string                       `json:"shipmentId"`
	IsPrimary        bool                         `json:"isPrimary"`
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
	Lines            []PurchaseShipmentParcelLine `json:"lines"`
	Events           []PurchaseShipmentEvent      `json:"events"`
	Allocations      []PurchaseShipmentAllocation `json:"allocations"`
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
	Parcels          []PurchaseShipmentParcel     `json:"parcels"`
}

func normalizePurchaseShipmentInput(in PurchaseShipmentInput) PurchaseShipmentInput {
	in.ReceiptID = strings.TrimSpace(in.ReceiptID)
	in.CourierID = strings.TrimSpace(in.CourierID)
	in.Waybill = strings.TrimSpace(in.Waybill)
	in.Notes = strings.TrimSpace(in.Notes)
	for i := range in.Lines {
		in.Lines[i].ReceiptLineID = strings.TrimSpace(in.Lines[i].ReceiptLineID)
	}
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
	if len(in.Lines) > 100 {
		fields["lines"] = "Maximum 100 parcel lines"
	}
	seenLines := map[string]bool{}
	for i, line := range in.Lines {
		if line.ReceiptLineID == "" || line.Quantity < 1 || line.Quantity > 1000000 || seenLines[line.ReceiptLineID] {
			fields[fmt.Sprintf("lines.%d", i)] = "Choose a unique receipt line and a quantity between 1 and 1,000,000"
		}
		seenLines[line.ReceiptLineID] = true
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
	type receiptParcelLine struct {
		receiptLineID, stockItemID, description string
		quantity, weightGrams                   int
		unitCostCents                           int64
	}
	receiptRows, err := tx.Query(`SELECT rl.id,rl.stock_item_id,si.description,rl.quantity,si.unit_cost_cents,si.weight_grams
		FROM purchase_receipt_lines rl JOIN stock_items si ON si.id=rl.stock_item_id
		WHERE rl.receipt_id=? ORDER BY rl.rowid`, in.ReceiptID)
	if err != nil {
		return PurchaseShipment{}, err
	}
	receiptLines := make(map[string]receiptParcelLine, itemCount)
	orderedReceiptLines := make([]receiptParcelLine, 0, itemCount)
	for receiptRows.Next() {
		var line receiptParcelLine
		if err := receiptRows.Scan(&line.receiptLineID, &line.stockItemID, &line.description, &line.quantity, &line.unitCostCents, &line.weightGrams); err != nil {
			receiptRows.Close()
			return PurchaseShipment{}, err
		}
		receiptLines[line.receiptLineID] = line
		orderedReceiptLines = append(orderedReceiptLines, line)
	}
	if err := receiptRows.Err(); err != nil {
		receiptRows.Close()
		return PurchaseShipment{}, err
	}
	if err := receiptRows.Close(); err != nil {
		return PurchaseShipment{}, err
	}
	selectedLines := make([]receiptParcelLine, 0, itemCount)
	if len(in.Lines) == 0 {
		selectedLines = append(selectedLines, orderedReceiptLines...)
	} else {
		for _, requested := range in.Lines {
			line, ok := receiptLines[requested.ReceiptLineID]
			if !ok {
				return PurchaseShipment{}, invalid("Parcel line does not belong to this receipt", map[string]string{"lines": "Choose receipt lines from the selected receipt"})
			}
			if requested.Quantity > line.quantity {
				return PurchaseShipment{}, invalid("Parcel quantity exceeds the received quantity", map[string]string{"lines": "A parcel cannot contain more than the received quantity"})
			}
			line.quantity = requested.Quantity
			selectedLines = append(selectedLines, line)
		}
	}
	if len(selectedLines) == 0 {
		return PurchaseShipment{}, invalid("A parcel must contain at least one receipt line", map[string]string{"lines": "Select at least one item and quantity"})
	}
	freightLines := make([]FreightAllocationLine, 0, len(selectedLines))
	for _, line := range selectedLines {
		freightLines = append(freightLines, FreightAllocationLine{Quantity: line.quantity, UnitCostCents: line.unitCostCents, WeightGrams: line.weightGrams})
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
	if _, err := tx.Exec(`INSERT INTO purchase_shipment_parcels(id,shipment_id,is_primary,courier_id,courier_service_id,waybill,status,shipped_at,expected_at,charge_cents,allocation_basis,notes,created_at,updated_at)
		VALUES(?,?,1,?,?,?,'booked',?,?,?,?,?,?,?)`, id, id, in.CourierID, serviceID, in.Waybill, in.ShippedAt, in.ExpectedAt, in.ChargeCents, in.AllocationBasis, in.Notes, now, now); err != nil {
		return PurchaseShipment{}, err
	}
	for _, line := range selectedLines {
		if _, err := tx.Exec(`INSERT INTO purchase_shipment_parcel_lines(id,parcel_id,receipt_line_id,quantity,created_at) VALUES(?,?,?,?,?)`, newID("shipment-parcel-line"), id, line.receiptLineID, line.quantity, now); err != nil {
			return PurchaseShipment{}, err
		}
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
	value.Parcels, err = listPurchaseShipmentParcels(q, id)
	if err != nil {
		return value, err
	}
	if len(value.Parcels) == 0 {
		return value, fmt.Errorf("shipment %s has no parcel records", id)
	}
	value.Allocations = []PurchaseShipmentAllocation{}
	allocations, err := q.Query(`SELECT a.stock_item_id,si.description,SUM(a.quantity),SUM(a.allocated_cents),
			CASE WHEN COUNT(DISTINCT a.allocation_basis)>1 THEN 'mixed' ELSE MIN(a.allocation_basis) END,
			SUM(a.allocation_weight)
		FROM purchase_shipment_parcel_cost_allocations a JOIN stock_items si ON si.id=a.stock_item_id
		JOIN purchase_shipment_parcel_lines pl ON pl.parcel_id=a.parcel_id
		JOIN purchase_receipt_lines rl ON rl.id=pl.receipt_line_id AND rl.stock_item_id=a.stock_item_id
		WHERE a.shipment_id=? GROUP BY a.stock_item_id,si.description ORDER BY MIN(pl.rowid)`, id)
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
	statuses := make([]string, 0, len(value.Parcels))
	value.ChargeCents = 0
	value.AllocationBasis = value.Parcels[0].AllocationBasis
	basisSet := map[string]bool{}
	allDelivered, allCancelled := true, true
	for _, parcel := range value.Parcels {
		statuses = append(statuses, parcel.Status)
		value.ChargeCents += parcel.ChargeCents
		basisSet[parcel.AllocationBasis] = true
		allDelivered = allDelivered && parcel.Status == "delivered"
		allCancelled = allCancelled && parcel.Status == "cancelled"
	}
	if len(basisSet) > 1 {
		value.AllocationBasis = "mixed"
	}
	switch {
	case allDelivered:
		value.Status = "delivered"
	case allCancelled:
		value.Status = "cancelled"
	case containsStatus(statuses, "exception"):
		value.Status = "exception"
	case containsStatus(statuses, "in_transit"):
		value.Status = "in_transit"
	case containsStatus(statuses, "cancelled"):
		value.Status = "exception"
	default:
		value.Status = "booked"
	}
	value.DeliveredAt = nil
	if allDelivered {
		latest := ""
		for _, parcel := range value.Parcels {
			if parcel.DeliveredAt != nil && *parcel.DeliveredAt > latest {
				latest = *parcel.DeliveredAt
			}
		}
		if latest != "" {
			value.DeliveredAt = &latest
		}
	}
	return value, nil
}

func containsStatus(statuses []string, target string) bool {
	for _, status := range statuses {
		if status == target {
			return true
		}
	}
	return false
}

func listPurchaseShipmentParcels(q queryer, shipmentID string) ([]PurchaseShipmentParcel, error) {
	rows, err := q.Query(`SELECT p.id,p.shipment_id,p.is_primary,p.courier_id,c.name,c.tracking_url,
		p.courier_service_id,cs.name,p.waybill,p.status,p.shipped_at,p.expected_at,p.delivered_at,
		p.charge_cents,p.allocation_basis,p.notes,p.created_at,p.updated_at
		FROM purchase_shipment_parcels p JOIN couriers c ON c.id=p.courier_id
		LEFT JOIN courier_services cs ON cs.id=p.courier_service_id
		WHERE p.shipment_id=? ORDER BY p.is_primary DESC,p.rowid`, shipmentID)
	if err != nil {
		return nil, err
	}
	out := []PurchaseShipmentParcel{}
	for rows.Next() {
		var parcel PurchaseShipmentParcel
		var isPrimary int
		var serviceID, serviceName, shippedAt, expectedAt, deliveredAt sql.NullString
		if err := rows.Scan(&parcel.ID, &parcel.ShipmentID, &isPrimary, &parcel.CourierID, &parcel.CourierName, &parcel.TrackingURL,
			&serviceID, &serviceName, &parcel.Waybill, &parcel.Status, &shippedAt, &expectedAt, &deliveredAt,
			&parcel.ChargeCents, &parcel.AllocationBasis, &parcel.Notes, &parcel.CreatedAt, &parcel.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		parcel.IsPrimary = isPrimary == 1
		if strings.Contains(parcel.TrackingURL, "{waybill}") {
			parcel.TrackingURL = strings.ReplaceAll(parcel.TrackingURL, "{waybill}", url.PathEscape(parcel.Waybill))
		} else {
			parcel.TrackingURL = ""
		}
		if serviceID.Valid {
			parcel.CourierServiceID = &serviceID.String
		}
		if serviceName.Valid {
			parcel.CourierService = &serviceName.String
		}
		if shippedAt.Valid {
			parcel.ShippedAt = &shippedAt.String
		}
		if expectedAt.Valid {
			parcel.ExpectedAt = &expectedAt.String
		}
		if deliveredAt.Valid {
			parcel.DeliveredAt = &deliveredAt.String
		}
		out = append(out, parcel)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Lines, err = listPurchaseShipmentParcelLines(q, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Events, err = listPurchaseShipmentParcelEvents(q, out[i].ID, out[i].IsPrimary)
		if err != nil {
			return nil, err
		}
		out[i].Allocations, err = listPurchaseShipmentParcelAllocations(q, shipmentID, out[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func listPurchaseShipmentParcelLines(q queryer, parcelID string) ([]PurchaseShipmentParcelLine, error) {
	rows, err := q.Query(`SELECT rl.id,rl.stock_item_id,si.description,pl.quantity
		FROM purchase_shipment_parcel_lines pl
		JOIN purchase_receipt_lines rl ON rl.id=pl.receipt_line_id
		JOIN stock_items si ON si.id=rl.stock_item_id
		WHERE pl.parcel_id=? ORDER BY pl.rowid`, parcelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PurchaseShipmentParcelLine{}
	for rows.Next() {
		var line PurchaseShipmentParcelLine
		if err := rows.Scan(&line.ReceiptLineID, &line.StockItemID, &line.Description, &line.Quantity); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

func listPurchaseShipmentParcelEvents(q queryer, parcelID string, primary bool) ([]PurchaseShipmentEvent, error) {
	query := "SELECT id,from_status,to_status,note,occurred_at FROM purchase_shipment_parcel_events WHERE parcel_id=? ORDER BY rowid"
	if primary {
		query = "SELECT id,from_status,to_status,note,occurred_at FROM purchase_shipment_events WHERE shipment_id=? ORDER BY rowid"
	}
	rows, err := q.Query(query, parcelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PurchaseShipmentEvent{}
	for rows.Next() {
		var event PurchaseShipmentEvent
		var from sql.NullString
		if err := rows.Scan(&event.ID, &from, &event.ToStatus, &event.Note, &event.OccurredAt); err != nil {
			return nil, err
		}
		if from.Valid {
			event.FromStatus = &from.String
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

func listPurchaseShipmentParcelAllocations(q queryer, shipmentID, parcelID string) ([]PurchaseShipmentAllocation, error) {
	rows, err := q.Query(`SELECT a.stock_item_id,si.description,a.quantity,a.allocated_cents,a.allocation_basis,a.allocation_weight
		FROM purchase_shipment_parcel_cost_allocations a JOIN stock_items si ON si.id=a.stock_item_id
		JOIN purchase_shipment_parcel_lines pl ON pl.parcel_id=a.parcel_id
		JOIN purchase_receipt_lines rl ON rl.id=pl.receipt_line_id AND rl.stock_item_id=a.stock_item_id
		WHERE a.shipment_id=? AND a.parcel_id=? ORDER BY pl.rowid`, shipmentID, parcelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PurchaseShipmentAllocation{}
	for rows.Next() {
		var allocation PurchaseShipmentAllocation
		if err := rows.Scan(&allocation.StockItemID, &allocation.Description, &allocation.Quantity, &allocation.AllocatedCents, &allocation.AllocationBasis, &allocation.AllocationWeight); err != nil {
			return nil, err
		}
		out = append(out, allocation)
	}
	return out, rows.Err()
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
	if status == "cancelled" {
		var deliveredParcels int
		if err := tx.QueryRow("SELECT COUNT(*) FROM purchase_shipment_parcels WHERE shipment_id=? AND is_primary=0 AND status='delivered'", id).Scan(&deliveredParcels); err != nil {
			return PurchaseShipment{}, err
		}
		if deliveredParcels > 0 {
			return PurchaseShipment{}, appErr(http.StatusConflict, "SHIPMENT_PARCEL_ALREADY_DELIVERED", "A shipment group cannot be cancelled after an additional parcel has been delivered; replace or complete the remaining parcels")
		}
	}
	now := nowISO()
	var delivered any
	if status == "delivered" {
		delivered = now
	}
	if _, err := tx.Exec("UPDATE purchase_shipments SET status=?,delivered_at=?,updated_at=? WHERE id=?", status, delivered, now, id); err != nil {
		return PurchaseShipment{}, err
	}
	if status == "cancelled" {
		parcels, err := tx.Query("SELECT id,status FROM purchase_shipment_parcels WHERE shipment_id=? AND is_primary=0 AND status<>'cancelled'", id)
		if err != nil {
			return PurchaseShipment{}, err
		}
		type parcelStatus struct{ id, status string }
		pending := []parcelStatus{}
		for parcels.Next() {
			var parcel parcelStatus
			if err := parcels.Scan(&parcel.id, &parcel.status); err != nil {
				parcels.Close()
				return PurchaseShipment{}, err
			}
			pending = append(pending, parcel)
		}
		if err := parcels.Err(); err != nil {
			parcels.Close()
			return PurchaseShipment{}, err
		}
		parcels.Close()
		for _, parcel := range pending {
			if _, err := tx.Exec("UPDATE purchase_shipment_parcels SET status='cancelled',updated_at=? WHERE id=?", now, parcel.id); err != nil {
				return PurchaseShipment{}, err
			}
			if _, err := tx.Exec("INSERT INTO purchase_shipment_parcel_events(id,parcel_id,from_status,to_status,note,occurred_at) VALUES(?,?,?,'cancelled','Shipment group cancelled',?)", newID("shipment-parcel-event"), parcel.id, parcel.status, now); err != nil {
				return PurchaseShipment{}, err
			}
		}
	}
	if status == "delivered" {
		var intakeID string
		if err := tx.QueryRow("SELECT stock_intake_id FROM purchase_receipts WHERE id=?", receiptID).Scan(&intakeID); err != nil {
			return PurchaseShipment{}, err
		}
		type itemWeight struct {
			id, description                        string
			quantity, receiptQuantity, weightGrams int
			unitCost                               int64
		}
		rows, err := tx.Query(`SELECT si.id,si.description,pl.quantity,rl.quantity,si.unit_cost_cents,si.weight_grams
			FROM purchase_shipment_parcel_lines pl
			JOIN purchase_receipt_lines rl ON rl.id=pl.receipt_line_id
			JOIN stock_items si ON si.id=rl.stock_item_id
			WHERE pl.parcel_id=? ORDER BY pl.rowid`, id)
		if err != nil {
			return PurchaseShipment{}, err
		}
		items := []itemWeight{}
		freightLines := []FreightAllocationLine{}
		valueWeights := []int64{}
		for rows.Next() {
			var item itemWeight
			if err := rows.Scan(&item.id, &item.description, &item.quantity, &item.receiptQuantity, &item.unitCost, &item.weightGrams); err != nil {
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
			if _, err := tx.Exec(`INSERT INTO purchase_shipment_parcel_cost_allocations(
				id,shipment_id,parcel_id,stock_item_id,quantity,value_weight_cents,allocated_cents,allocation_basis,allocation_weight,created_at
			) VALUES(?,?,?,?,?,?,?,?,?,?)`, newID("shipment-parcel-cost"), id, id, item.id, item.quantity, valueWeights[i], shares[i], allocationBasis, weights[i], now); err != nil {
				return PurchaseShipment{}, err
			}
			// Preserve the original v24 ledger for whole-line primary parcels.
			// Partial quantities and all later parcels use the parcel-aware ledger.
			if item.quantity == item.receiptQuantity {
				if _, err := tx.Exec("INSERT INTO purchase_shipment_cost_allocations(id,shipment_id,stock_item_id,weight_cents,allocated_cents,created_at,allocation_basis,allocation_weight) VALUES(?,?,?,?,?,?,?,?)",
					newID("shipment-cost-allocation"), id, item.id, valueWeights[i], shares[i], now, allocationBasis, weights[i]); err != nil {
					return PurchaseShipment{}, err
				}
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

func normalizePurchaseShipmentParcelInput(in PurchaseShipmentParcelInput) PurchaseShipmentParcelInput {
	in.CourierID = strings.TrimSpace(in.CourierID)
	in.Waybill = strings.TrimSpace(in.Waybill)
	in.Notes = strings.TrimSpace(in.Notes)
	for i := range in.Lines {
		in.Lines[i].ReceiptLineID = strings.TrimSpace(in.Lines[i].ReceiptLineID)
	}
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

func validatePurchaseShipmentParcelInput(in PurchaseShipmentParcelInput) error {
	base := PurchaseShipmentInput{
		ReceiptID: "receipt", CourierID: in.CourierID, CourierServiceID: in.CourierServiceID,
		Waybill: in.Waybill, ShippedAt: in.ShippedAt, ExpectedAt: in.ExpectedAt,
		ChargeCents: in.ChargeCents, AllocationBasis: in.AllocationBasis, Notes: in.Notes, Lines: in.Lines,
	}
	if err := validatePurchaseShipmentInput(base); err != nil {
		return err
	}
	if len(in.Lines) == 0 {
		return invalid("A parcel must contain at least one receipt line", map[string]string{"lines": "Select at least one item and quantity"})
	}
	return nil
}

func (s *Service) CreatePurchaseShipmentParcel(shipmentID string, input PurchaseShipmentParcelInput, idempotencyKey string) (PurchaseShipmentParcel, error) {
	shipmentID = strings.TrimSpace(shipmentID)
	in := normalizePurchaseShipmentParcelInput(input)
	if err := validatePurchaseShipmentParcelInput(in); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	key := strings.TrimSpace(idempotencyKey)
	if key == "" || key != idempotencyKey || !validIdempotencyKey(key) {
		return PurchaseShipmentParcel{}, invalid("A valid Idempotency-Key is required", map[string]string{"Idempotency-Key": "Use 8-128 ASCII letters, digits, or . _ : - characters"})
	}
	encoded, err := json.Marshal(struct {
		ShipmentID string
		Input      PurchaseShipmentParcelInput
	}{shipmentID, in})
	if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])
	tx, err := s.DB.Begin()
	if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	defer tx.Rollback()

	var existingID, existingShipmentID, existingFingerprint string
	err = tx.QueryRow("SELECT id,shipment_id,request_fingerprint FROM purchase_shipment_parcels WHERE idempotency_key=?", key).Scan(&existingID, &existingShipmentID, &existingFingerprint)
	if err == nil {
		if existingShipmentID != shipmentID || existingFingerprint != fingerprint {
			return PurchaseShipmentParcel{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different parcel")
		}
		value, err := getPurchaseShipmentParcel(tx, shipmentID, existingID)
		if err != nil {
			return PurchaseShipmentParcel{}, err
		}
		if err := tx.Commit(); err != nil {
			return PurchaseShipmentParcel{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipmentParcel{}, err
	}

	var receiptID, parentStatus string
	if err := tx.QueryRow("SELECT receipt_id,status FROM purchase_shipments WHERE id=?", shipmentID).Scan(&receiptID, &parentStatus); errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipmentParcel{}, notFound("Shipment", shipmentID)
	} else if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	if parentStatus == "cancelled" {
		return PurchaseShipmentParcel{}, appErr(http.StatusConflict, "SHIPMENT_CANCELLED", "A cancelled shipment group cannot accept new parcels")
	}
	var archived sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM couriers WHERE id=?", in.CourierID).Scan(&archived); errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipmentParcel{}, notFound("Courier", in.CourierID)
	} else if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	if archived.Valid {
		return PurchaseShipmentParcel{}, appErr(http.StatusConflict, "COURIER_ARCHIVED", "Restore the courier before recording a parcel")
	}
	if in.CourierServiceID != nil {
		var serviceArchived sql.NullString
		if err := tx.QueryRow("SELECT archived_at FROM courier_services WHERE id=? AND courier_id=?", *in.CourierServiceID, in.CourierID).Scan(&serviceArchived); errors.Is(err, sql.ErrNoRows) {
			return PurchaseShipmentParcel{}, invalid("Courier service does not belong to the selected courier", map[string]string{"courierServiceId": "Choose a service belonging to this courier"})
		} else if err != nil {
			return PurchaseShipmentParcel{}, err
		}
		if serviceArchived.Valid {
			return PurchaseShipmentParcel{}, appErr(http.StatusConflict, "COURIER_SERVICE_ARCHIVED", "Restore the courier service before recording a parcel")
		}
	}

	type receiptLine struct {
		id, stockItemID       string
		quantity, weightGrams int
		unitCostCents         int64
	}
	availableLines := map[string]receiptLine{}
	rows, err := tx.Query(`SELECT rl.id,rl.stock_item_id,rl.quantity,si.unit_cost_cents,si.weight_grams
		FROM purchase_receipt_lines rl JOIN stock_items si ON si.id=rl.stock_item_id
		WHERE rl.receipt_id=? ORDER BY rl.rowid`, receiptID)
	if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	for rows.Next() {
		var line receiptLine
		if err := rows.Scan(&line.id, &line.stockItemID, &line.quantity, &line.unitCostCents, &line.weightGrams); err != nil {
			rows.Close()
			return PurchaseShipmentParcel{}, err
		}
		availableLines[line.id] = line
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return PurchaseShipmentParcel{}, err
	}
	rows.Close()

	selected := make([]receiptLine, 0, len(in.Lines))
	freightLines := make([]FreightAllocationLine, 0, len(in.Lines))
	for i, requested := range in.Lines {
		line, ok := availableLines[requested.ReceiptLineID]
		if !ok {
			return PurchaseShipmentParcel{}, invalid("Parcel line does not belong to this receipt", map[string]string{fmt.Sprintf("lines.%d", i): "Choose a line from this receipt"})
		}
		var assigned int
		if err := tx.QueryRow(`SELECT COALESCE(SUM(pl.quantity),0)
			FROM purchase_shipment_parcel_lines pl JOIN purchase_shipment_parcels p ON p.id=pl.parcel_id
			WHERE pl.receipt_line_id=? AND p.status<>'cancelled'`, line.id).Scan(&assigned); err != nil {
			return PurchaseShipmentParcel{}, err
		}
		if requested.Quantity > line.quantity-assigned {
			return PurchaseShipmentParcel{}, appErr(http.StatusConflict, "PARCEL_QUANTITY_EXCEEDED", "Parcel quantity exceeds the unassigned quantity remaining on this receipt line")
		}
		var activeAllocations int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM stock_allocations sa
			LEFT JOIN stock_allocation_reversals sr ON sr.allocation_id=sa.id
			WHERE sa.item_id=? AND sr.id IS NULL`, line.stockItemID).Scan(&activeAllocations); err != nil {
			return PurchaseShipmentParcel{}, err
		}
		if activeAllocations > 0 {
			return PurchaseShipmentParcel{}, appErr(http.StatusConflict, "SHIPMENT_STOCK_ALREADY_ALLOCATED", "Reverse active stock allocations before adding parcel freight")
		}
		line.quantity = requested.Quantity
		selected = append(selected, line)
		freightLines = append(freightLines, FreightAllocationLine{Quantity: line.quantity, UnitCostCents: line.unitCostCents, WeightGrams: line.weightGrams})
	}
	if _, _, err := calculateFreightAllocationWeights(in.AllocationBasis, freightLines); err != nil {
		return PurchaseShipmentParcel{}, err
	}

	now := nowISO()
	id := newID("purchase-shipment-parcel")
	var serviceID any
	if in.CourierServiceID != nil {
		serviceID = *in.CourierServiceID
	}
	if _, err := tx.Exec(`INSERT INTO purchase_shipment_parcels(
		id,shipment_id,is_primary,courier_id,courier_service_id,waybill,status,shipped_at,expected_at,
		charge_cents,allocation_basis,notes,idempotency_key,request_fingerprint,created_at,updated_at
	) VALUES(?,?,0,?,?,?,'booked',?,?,?,?,?,?,?,?,?)`,
		id, shipmentID, in.CourierID, serviceID, in.Waybill, in.ShippedAt, in.ExpectedAt,
		in.ChargeCents, in.AllocationBasis, in.Notes, key, fingerprint, now, now); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	for _, line := range selected {
		if _, err := tx.Exec("INSERT INTO purchase_shipment_parcel_lines(id,parcel_id,receipt_line_id,quantity,created_at) VALUES(?,?,?,?,?)", newID("shipment-parcel-line"), id, line.id, line.quantity, now); err != nil {
			return PurchaseShipmentParcel{}, err
		}
	}
	if _, err := tx.Exec("INSERT INTO purchase_shipment_parcel_events(id,parcel_id,from_status,to_status,note,occurred_at) VALUES(?,?,NULL,'booked','Additional parcel recorded',?)", newID("shipment-parcel-event"), id, now); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	detail, _ := json.Marshal(map[string]any{"shipmentId": shipmentID, "waybill": in.Waybill, "chargeCents": in.ChargeCents, "lineCount": len(selected)})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_shipment_parcel_created", id, string(detail)); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	value, err := getPurchaseShipmentParcel(tx, shipmentID, id)
	if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	if err := tx.Commit(); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	return value, nil
}

func getPurchaseShipmentParcel(q queryer, shipmentID, parcelID string) (PurchaseShipmentParcel, error) {
	parcels, err := listPurchaseShipmentParcels(q, shipmentID)
	if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	for _, parcel := range parcels {
		if parcel.ID == parcelID {
			return parcel, nil
		}
	}
	return PurchaseShipmentParcel{}, notFound("Shipment parcel", parcelID)
}

func (s *Service) SetPurchaseShipmentParcelStatus(shipmentID, parcelID, status, note string) (PurchaseShipmentParcel, error) {
	shipmentID = strings.TrimSpace(shipmentID)
	parcelID = strings.TrimSpace(parcelID)
	status = strings.TrimSpace(status)
	note = strings.TrimSpace(note)
	if len(note) > 1000 {
		return PurchaseShipmentParcel{}, invalid("Parcel status note is too long", map[string]string{"note": "Maximum 1,000 characters"})
	}
	var isPrimary int
	if err := s.DB.QueryRow("SELECT is_primary FROM purchase_shipment_parcels WHERE id=? AND shipment_id=?", parcelID, shipmentID).Scan(&isPrimary); errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipmentParcel{}, notFound("Shipment parcel", parcelID)
	} else if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	if isPrimary == 1 {
		_, err := s.SetPurchaseShipmentStatus(shipmentID, status, note)
		if err != nil {
			return PurchaseShipmentParcel{}, err
		}
		return getPurchaseShipmentParcel(s.DB, shipmentID, parcelID)
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	defer tx.Rollback()
	var current, receiptID, allocationBasis string
	var charge int64
	err = tx.QueryRow(`SELECT p.status,p.allocation_basis,p.charge_cents,sh.receipt_id
		FROM purchase_shipment_parcels p JOIN purchase_shipments sh ON sh.id=p.shipment_id
		WHERE p.id=? AND p.shipment_id=?`, parcelID, shipmentID).Scan(&current, &allocationBasis, &charge, &receiptID)
	if errors.Is(err, sql.ErrNoRows) {
		return PurchaseShipmentParcel{}, notFound("Shipment parcel", parcelID)
	}
	if err != nil {
		return PurchaseShipmentParcel{}, err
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
		return PurchaseShipmentParcel{}, appErr(http.StatusConflict, "SHIPMENT_PARCEL_STATUS_CONFLICT", "Parcel cannot make that status transition")
	}
	now := nowISO()
	var delivered any
	if status == "delivered" {
		delivered = now
	}
	if _, err := tx.Exec("UPDATE purchase_shipment_parcels SET status=?,delivered_at=?,updated_at=? WHERE id=?", status, delivered, now, parcelID); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	if status == "delivered" {
		var intakeID string
		if err := tx.QueryRow("SELECT stock_intake_id FROM purchase_receipts WHERE id=?", receiptID).Scan(&intakeID); err != nil {
			return PurchaseShipmentParcel{}, err
		}
		type parcelItem struct {
			stockItemID, description string
			quantity, weightGrams    int
			unitCostCents            int64
		}
		rows, err := tx.Query(`SELECT si.id,si.description,pl.quantity,si.unit_cost_cents,si.weight_grams
			FROM purchase_shipment_parcel_lines pl
			JOIN purchase_receipt_lines rl ON rl.id=pl.receipt_line_id
			JOIN stock_items si ON si.id=rl.stock_item_id
			WHERE pl.parcel_id=? ORDER BY pl.rowid`, parcelID)
		if err != nil {
			return PurchaseShipmentParcel{}, err
		}
		items := []parcelItem{}
		freightLines := []FreightAllocationLine{}
		valueWeights := []int64{}
		for rows.Next() {
			var item parcelItem
			if err := rows.Scan(&item.stockItemID, &item.description, &item.quantity, &item.unitCostCents, &item.weightGrams); err != nil {
				rows.Close()
				return PurchaseShipmentParcel{}, err
			}
			if item.quantity < 1 || item.unitCostCents <= 0 || int64(item.quantity) > math.MaxInt64/item.unitCostCents {
				rows.Close()
				return PurchaseShipmentParcel{}, fmt.Errorf("parcel stock value exceeds supported range")
			}
			valueWeights = append(valueWeights, item.unitCostCents*int64(item.quantity))
			freightLines = append(freightLines, FreightAllocationLine{Quantity: item.quantity, UnitCostCents: item.unitCostCents, WeightGrams: item.weightGrams})
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return PurchaseShipmentParcel{}, err
		}
		rows.Close()
		weights, totalWeight, err := calculateFreightAllocationWeights(allocationBasis, freightLines)
		if err != nil {
			return PurchaseShipmentParcel{}, err
		}
		shares, err := allocateCourierCost(charge, totalWeight, weights)
		if err != nil {
			return PurchaseShipmentParcel{}, err
		}
		if _, err := tx.Exec("UPDATE stock_intakes SET couriered=1,courier_cost_cents=courier_cost_cents+? WHERE id=?", charge, intakeID); err != nil {
			return PurchaseShipmentParcel{}, err
		}
		for i, item := range items {
			if _, err := tx.Exec("UPDATE stock_items SET courier_allocated_cents=courier_allocated_cents+? WHERE id=?", shares[i], item.stockItemID); err != nil {
				return PurchaseShipmentParcel{}, err
			}
			if _, err := tx.Exec(`INSERT INTO purchase_shipment_parcel_cost_allocations(
				id,shipment_id,parcel_id,stock_item_id,quantity,value_weight_cents,allocated_cents,allocation_basis,allocation_weight,created_at
			) VALUES(?,?,?,?,?,?,?,?,?,?)`, newID("shipment-parcel-cost"), shipmentID, parcelID, item.stockItemID, item.quantity, valueWeights[i], shares[i], allocationBasis, weights[i], now); err != nil {
				return PurchaseShipmentParcel{}, err
			}
		}
	}
	if _, err := tx.Exec("INSERT INTO purchase_shipment_parcel_events(id,parcel_id,from_status,to_status,note,occurred_at) VALUES(?,?,?,?,?,?)", newID("shipment-parcel-event"), parcelID, current, status, note, now); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	detail, _ := json.Marshal(map[string]any{"shipmentId": shipmentID, "from": current, "to": status, "chargeCents": charge})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_shipment_parcel_status_changed", parcelID, string(detail)); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	value, err := getPurchaseShipmentParcel(tx, shipmentID, parcelID)
	if err != nil {
		return PurchaseShipmentParcel{}, err
	}
	if err := tx.Commit(); err != nil {
		return PurchaseShipmentParcel{}, err
	}
	return value, nil
}
