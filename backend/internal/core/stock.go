// Package core implements the JobCard business rules.
package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"time"

	"jobcard/internal/domain"
)

// StockIntakeLineInput describes one product and its purchase cost and markup.
type StockIntakeLineInput struct {
	Description    string   `json:"description"`
	Quantity       int      `json:"quantity"`
	UnitCostCents  int64    `json:"unitCostCents"`
	MarkupPercent  int      `json:"markupPercent"`
	WeightGrams    int      `json:"weightGrams"`
	SerialNumbers  []string `json:"serialNumbers,omitempty"`
	WarrantyMonths int      `json:"warrantyMonths,omitempty"`
	WarrantyTerms  string   `json:"warrantyTerms,omitempty"`
}

// StockIntakeInput records a purchase or existing stock on hand.
type StockIntakeInput struct {
	Source                 string                 `json:"source"`
	Supplier               string                 `json:"supplier"`
	SupplierID             string                 `json:"supplierId"`
	Couriered              bool                   `json:"couriered"`
	CourierCostCents       int64                  `json:"courierCostCents"`
	CourierAllocationBasis string                 `json:"courierAllocationBasis"`
	Items                  []StockIntakeLineInput `json:"items"`
	IdempotencyKey         string                 `json:"-"`
}

// StockItem describes an inventory line and its remaining available quantity.
type StockItem struct {
	ID                     string `json:"id"`
	IntakeID               string `json:"intakeId"`
	Source                 string `json:"source"`
	Supplier               string `json:"supplier"`
	SupplierID             string `json:"supplierId"`
	Couriered              bool   `json:"couriered"`
	CourierCostCents       int64  `json:"courierCostCents"`
	Description            string `json:"description"`
	QuantityReceived       int    `json:"quantityReceived"`
	QuantityAvailable      int    `json:"quantityAvailable"`
	UnitCostCents          int64  `json:"unitCostCents"`
	MarkupPercent          int    `json:"markupPercent"`
	CourierAllocatedCents  int64  `json:"courierAllocatedCents"`
	WeightGrams            int    `json:"weightGrams"`
	CourierAllocationBasis string `json:"courierAllocationBasis"`
	CreatedAt              string `json:"createdAt"`
	SerialTrackingEnabled  bool   `json:"serialTrackingEnabled"`
}

// StockAllocationResult reports the inventory change and its client draft invoice.
type StockAllocationResult struct {
	AllocationID     string     `json:"allocationId,omitempty"`
	Item             StockItem  `json:"item"`
	Document         domain.Doc `json:"document"`
	QuantityAssigned int        `json:"quantityAssigned"`
}

type stockItemRecord struct {
	StockItem
	AllocatedQuantity int
}

func ensureStockTables(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS stock_intakes(
  id TEXT PRIMARY KEY, source TEXT NOT NULL CHECK(source IN ('purchase','on_hand')),
  supplier TEXT NOT NULL DEFAULT '', couriered INTEGER NOT NULL CHECK(couriered IN (0,1)),
  courier_cost_cents INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS stock_items(
  id TEXT PRIMARY KEY, intake_id TEXT NOT NULL REFERENCES stock_intakes(id),
  description TEXT NOT NULL, quantity_received INTEGER NOT NULL CHECK(quantity_received > 0),
  unit_cost_cents INTEGER NOT NULL CHECK(unit_cost_cents > 0),
  markup_percent INTEGER NOT NULL CHECK(markup_percent BETWEEN 8 AND 10),
  courier_allocated_cents INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS idx_stock_items_intake ON stock_items(intake_id);
CREATE TABLE IF NOT EXISTS stock_allocations(
  id TEXT PRIMARY KEY, item_id TEXT NOT NULL REFERENCES stock_items(id),
  client_id TEXT NOT NULL REFERENCES clients(id), quantity INTEGER NOT NULL CHECK(quantity > 0),
  courier_cost_cents INTEGER NOT NULL DEFAULT 0,
  invoice_id TEXT REFERENCES documents(id) ON DELETE SET NULL, created_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS idx_stock_allocations_item ON stock_allocations(item_id);
CREATE TABLE IF NOT EXISTS stock_invoice_links(
  client_id TEXT PRIMARY KEY REFERENCES clients(id),
  invoice_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE, updated_at TEXT NOT NULL);
`)
	return err
}

// validateStockIntake is shared by approval requests and execution so both enforce identical rules.
func validateStockIntake(in StockIntakeInput) (StockIntakeInput, []int64, error) {
	in.Source = strings.TrimSpace(in.Source)
	in.Supplier = strings.TrimSpace(in.Supplier)
	in.SupplierID = strings.TrimSpace(in.SupplierID)
	basis, basisErr := normalizeFreightAllocationBasis(in.CourierAllocationBasis)
	if basisErr != nil {
		return in, nil, basisErr
	}
	in.CourierAllocationBasis = basis
	if in.Source != "purchase" && in.Source != "on_hand" {
		return in, nil, invalid("Source must be purchase or on_hand", map[string]string{"source": "Invalid source"})
	}
	if in.Source == "purchase" && in.Supplier == "" && in.SupplierID == "" {
		return in, nil, invalid("Supplier is required for purchased stock", map[string]string{"supplier": "Supplier is required"})
	}
	if in.CourierCostCents < 0 {
		return in, nil, invalid("Courier cost cannot be negative", map[string]string{"courierCostCents": "Cannot be negative"})
	}
	if in.Source == "on_hand" && (in.Couriered || in.CourierCostCents != 0 || in.SupplierID != "" || basis != FreightBasisValue) {
		return in, nil, invalid("Existing stock cannot include a supplier ID or courier charge", map[string]string{"supplierId": "Not allowed for existing stock"})
	}
	if !in.Couriered && in.CourierCostCents != 0 {
		return in, nil, invalid("Courier cost requires couriered stock", map[string]string{"courierCostCents": "Couriered must be true"})
	}
	if len(in.Items) == 0 {
		return in, nil, invalid("At least one stock item is required", map[string]string{"items": "Add at least one item"})
	}
	if _, _, err := validateStockLines(in.Items); err != nil {
		return in, nil, err
	}
	seenSerials := map[string]bool{}
	for i := range in.Items {
		line := &in.Items[i]
		line.WarrantyTerms = strings.TrimSpace(line.WarrantyTerms)
		if line.WarrantyMonths < 0 || line.WarrantyMonths > 120 || len(line.WarrantyTerms) > 300 {
			return in, nil, invalid("Warranty must be between 0 and 120 months and terms must be at most 300 characters", map[string]string{fmt.Sprintf("items.%d.warrantyMonths", i): "Out of range"})
		}
		for j, serial := range line.SerialNumbers {
			serial = strings.TrimSpace(serial)
			if serial == "" || len(serial) > 160 {
				return in, nil, invalid("Serial numbers must contain 1-160 characters", map[string]string{fmt.Sprintf("items.%d.serialNumbers.%d", i, j): "Invalid serial number"})
			}
			key := strings.ToLower(serial)
			if seenSerials[key] {
				return in, nil, invalid("Serial numbers must be unique within the intake", map[string]string{fmt.Sprintf("items.%d.serialNumbers.%d", i, j): "Duplicate serial number"})
			}
			seenSerials[key] = true
			line.SerialNumbers[j] = serial
		}
		if len(line.SerialNumbers) > 0 && len(line.SerialNumbers) != line.Quantity {
			return in, nil, invalid("A serial-tracked intake line requires one serial number per unit", map[string]string{fmt.Sprintf("items.%d.serialNumbers", i): "Serial count must equal quantity"})
		}
		if len(line.SerialNumbers) == 0 && (line.WarrantyMonths > 0 || line.WarrantyTerms != "") {
			return in, nil, invalid("Warranty details require serial tracking", map[string]string{fmt.Sprintf("items.%d.serialNumbers", i): "Add serial numbers first"})
		}
	}
	freightLines := make([]FreightAllocationLine, len(in.Items))
	for i, item := range in.Items {
		freightLines[i] = FreightAllocationLine{Quantity: item.Quantity, UnitCostCents: item.UnitCostCents, WeightGrams: item.WeightGrams}
	}
	weights, totalWeight, err := calculateFreightAllocationWeights(basis, freightLines)
	if err != nil {
		return in, nil, err
	}
	shares, err := allocateCourierCost(in.CourierCostCents, totalWeight, weights)
	if err != nil {
		return in, nil, err
	}
	return in, shares, nil
}

// ValidateStockIntake checks an intake without changing inventory.
func (s *Service) ValidateStockIntake(in StockIntakeInput) error {
	_, _, err := validateStockIntake(in)
	return err
}

// CreateStockIntake records purchased stock or stock already on hand.
func (s *Service) CreateStockIntake(in StockIntakeInput) ([]StockItem, error) {
	in, courierShares, err := validateStockIntake(in)
	if err != nil {
		return nil, err
	}
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != "" && (rawKey != key || !validIdempotencyKey(key)) {
		return nil, invalid("Idempotency-Key must be 8-128 ASCII letters, digits, or . _ : - characters", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	for i := range in.Items {
		in.Items[i].Description = strings.TrimSpace(in.Items[i].Description)
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		return nil, fmt.Errorf("encode stock intake request fingerprint: %w", err)
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])

	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if key != "" {
		var existingIntakeID, existingFingerprint string
		err := tx.QueryRow("SELECT id,request_fingerprint FROM stock_intakes WHERE idempotency_key=?", key).
			Scan(&existingIntakeID, &existingFingerprint)
		if err == nil {
			if existingFingerprint != fingerprint {
				return nil, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different stock intake")
			}
			allItems, err := listStockItems(tx)
			if err != nil {
				return nil, err
			}
			items := make([]StockItem, 0, len(in.Items))
			for _, item := range allItems {
				if item.IntakeID == existingIntakeID {
					items = append(items, item)
				}
			}
			if len(items) != len(in.Items) {
				return nil, fmt.Errorf("stock intake %s has %d items; retry expected %d", existingIntakeID, len(items), len(in.Items))
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			return items, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}

	createdAt := nowISO()
	var supplierID any
	if in.Source == "purchase" {
		var resolvedName string
		var archived sql.NullString
		if in.SupplierID != "" {
			err := tx.QueryRow("SELECT name,archived_at FROM suppliers WHERE id=?", in.SupplierID).Scan(&resolvedName, &archived)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, notFound("Supplier", in.SupplierID)
			}
			if err != nil {
				return nil, err
			}
			if archived.Valid {
				return nil, appErr(http.StatusConflict, "SUPPLIER_ARCHIVED", "Restore the supplier before recording a purchase")
			}
			if in.Supplier != "" && !strings.EqualFold(in.Supplier, resolvedName) {
				return nil, invalid("Supplier name does not match the selected supplier", map[string]string{"supplierId": "Supplier mismatch"})
			}
			in.Supplier = resolvedName
			supplierID = in.SupplierID
		} else {
			err := tx.QueryRow("SELECT id,archived_at FROM suppliers WHERE lower(name)=lower(?)", in.Supplier).Scan(&in.SupplierID, &archived)
			if err == nil && archived.Valid {
				return nil, appErr(http.StatusConflict, "SUPPLIER_ARCHIVED", "Restore the supplier before recording a purchase")
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if errors.Is(err, sql.ErrNoRows) {
				in.SupplierID = newID("supplier")
				if _, err := tx.Exec("INSERT INTO suppliers(id,name,created_at,updated_at) VALUES(?,?,?,?)", in.SupplierID, in.Supplier, createdAt, createdAt); err != nil {
					return nil, err
				}
				detail, _ := json.Marshal(map[string]string{"source": "stock_intake"})
				if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", createdAt, "api", "supplier_created_from_stock_intake", in.SupplierID, string(detail)); err != nil {
					return nil, err
				}
			}
			supplierID = in.SupplierID
		}
	}
	intakeID := newID("stock-intake")
	var storedKey, storedFingerprint any
	if key != "" {
		storedKey = key
		storedFingerprint = fingerprint
	}
	if _, err := tx.Exec(`INSERT INTO stock_intakes(id,source,supplier,supplier_id,couriered,courier_cost_cents,courier_allocation_basis,created_at,idempotency_key,request_fingerprint) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		intakeID, in.Source, in.Supplier, supplierID, in.Couriered, in.CourierCostCents, in.CourierAllocationBasis, createdAt, storedKey, storedFingerprint); err != nil {
		return nil, err
	}

	items := make([]StockItem, 0, len(in.Items))
	for i, line := range in.Items {
		item := StockItem{
			ID:                     newID("stock-item"),
			IntakeID:               intakeID,
			Source:                 in.Source,
			Supplier:               in.Supplier,
			SupplierID:             in.SupplierID,
			Couriered:              in.Couriered,
			CourierCostCents:       in.CourierCostCents,
			Description:            line.Description,
			QuantityReceived:       line.Quantity,
			QuantityAvailable:      line.Quantity,
			UnitCostCents:          line.UnitCostCents,
			MarkupPercent:          line.MarkupPercent,
			CourierAllocatedCents:  courierShares[i],
			WeightGrams:            line.WeightGrams,
			CourierAllocationBasis: in.CourierAllocationBasis,
			CreatedAt:              createdAt,
			SerialTrackingEnabled:  len(line.SerialNumbers) > 0,
		}
		if _, err := tx.Exec(`INSERT INTO stock_items(id,intake_id,description,quantity_received,unit_cost_cents,markup_percent,courier_allocated_cents,weight_grams,serial_tracking_enabled) VALUES(?,?,?,?,?,?,?,?,?)`,
			item.ID, item.IntakeID, item.Description, item.QuantityReceived, item.UnitCostCents, item.MarkupPercent, item.CourierAllocatedCents, item.WeightGrams, item.SerialTrackingEnabled); err != nil {
			return nil, err
		}
		if item.SerialTrackingEnabled {
			warrantyStart := createdAt
			var warrantyEnd any
			if line.WarrantyMonths > 0 {
				parsed, parseErr := time.Parse(time.RFC3339Nano, createdAt)
				if parseErr != nil {
					return nil, parseErr
				}
				warrantyEnd = parsed.AddDate(0, line.WarrantyMonths, 0).Format(time.RFC3339)
			}
			for _, serial := range line.SerialNumbers {
				serialID := newID("stock-serial")
				if _, err := tx.Exec(`INSERT INTO stock_serials(id,stock_item_id,serial_number,status,allocation_id,warranty_start,warranty_end,warranty_terms,warranty_status,created_at,updated_at) VALUES(?,?,?,'available',NULL,?,?,?,'none',?,?)`, serialID, item.ID, serial, warrantyStart, warrantyEnd, line.WarrantyTerms, createdAt, createdAt); err != nil {
					return nil, err
				}
				if _, err := tx.Exec(`INSERT INTO stock_serial_events(id,serial_id,event_type,from_status,to_status,from_warranty_status,to_warranty_status,note,occurred_at) VALUES(?,?,'received',NULL,'available',NULL,'none','Serial captured on stock intake',?)`, newID("serial-event"), serialID, createdAt); err != nil {
					return nil, err
				}
			}
		}
		items = append(items, item)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return items, nil
}

func validateStockLines(lines []StockIntakeLineInput) (int64, []int64, error) {
	weights := make([]int64, len(lines))
	var totalCost int64
	for i, line := range lines {
		field := fmt.Sprintf("items.%d", i)
		if strings.TrimSpace(line.Description) == "" {
			return 0, nil, invalid("Stock item description is required", map[string]string{field + ".description": "Required"})
		}
		if line.Quantity < 1 || line.Quantity > 1_000_000 {
			return 0, nil, invalid("Stock quantity must be between 1 and 1,000,000", map[string]string{field + ".quantity": "Out of range"})
		}
		if line.UnitCostCents <= 0 || line.UnitCostCents > int64(^uint64(0)>>1)/int64(line.Quantity) {
			return 0, nil, invalid("Unit cost must be positive and within the supported range", map[string]string{field + ".unitCostCents": "Out of range"})
		}
		if line.WeightGrams < 0 || line.WeightGrams > 1000000000 {
			return 0, nil, invalid("Item weight must be between 0 and 1,000,000,000 grams", map[string]string{field + ".weightGrams": "Out of range"})
		}
		if line.MarkupPercent < 8 || line.MarkupPercent > 10 {
			return 0, nil, invalid("Markup must be between 8 and 10 percent", map[string]string{field + ".markupPercent": "Must be 8, 9 or 10"})
		}
		weight := line.UnitCostCents * int64(line.Quantity)
		if totalCost > int64(^uint64(0)>>1)-weight {
			return 0, nil, invalid("Stock intake value is too large", map[string]string{"items": "Value exceeds supported range"})
		}
		weights[i] = weight
		totalCost += weight
	}
	return totalCost, weights, nil
}

func allocateCourierCost(courierCost, totalCost int64, weights []int64) ([]int64, error) {
	shares := make([]int64, len(weights))
	if courierCost == 0 {
		return shares, nil
	}
	if totalCost == 0 {
		return nil, invalid("Courier cost cannot be split without item costs", map[string]string{"courierCostCents": "No positive item cost"})
	}

	type remainder struct {
		index int
		value *big.Int
	}
	remainders := make([]remainder, 0, len(weights))
	total := big.NewInt(totalCost)
	assigned := int64(0)
	for i, weight := range weights {
		product := new(big.Int).Mul(big.NewInt(courierCost), big.NewInt(weight))
		quotient, rem := new(big.Int), new(big.Int)
		quotient.QuoRem(product, total, rem)
		shares[i] = quotient.Int64()
		assigned += shares[i]
		remainders = append(remainders, remainder{index: i, value: rem})
	}
	sort.Slice(remainders, func(i, j int) bool {
		if comparison := remainders[i].value.Cmp(remainders[j].value); comparison != 0 {
			return comparison > 0
		}
		return remainders[i].index < remainders[j].index
	})
	for i := 0; assigned < courierCost; i++ {
		if i >= len(remainders) {
			return nil, fmt.Errorf("could not distribute courier cost remainder")
		}
		shares[remainders[i].index]++
		assigned++
	}
	return shares, nil
}

// ListStockItems returns inventory entries, including entries with no stock left.
func (s *Service) ListStockItems() ([]StockItem, error) {
	return listStockItems(s.DB)
}

func listStockItems(q queryer) ([]StockItem, error) {
	rows, err := q.Query(`
SELECT i.id,i.intake_id,t.source,t.supplier,COALESCE(t.supplier_id,''),t.couriered,t.courier_cost_cents,
       CASE WHEN (SELECT COUNT(DISTINCT a.allocation_basis) FROM purchase_shipment_parcel_cost_allocations a WHERE a.stock_item_id=i.id)>1 THEN 'mixed'
            WHEN EXISTS(SELECT 1 FROM purchase_shipment_parcel_cost_allocations a WHERE a.stock_item_id=i.id) THEN (SELECT MIN(a.allocation_basis) FROM purchase_shipment_parcel_cost_allocations a WHERE a.stock_item_id=i.id)
            ELSE t.courier_allocation_basis END,
       i.description,i.quantity_received+COALESCE((SELECT SUM(sa.quantity_delta) FROM stock_adjustments sa WHERE sa.stock_item_id=i.id),0)-COALESCE((SELECT SUM(sr.quantity) FROM stock_returns sr WHERE sr.stock_item_id=i.id AND sr.status IN ('dispatched','accepted','credited')),0),i.unit_cost_cents,i.markup_percent,i.weight_grams,i.serial_tracking_enabled,
       i.courier_allocated_cents,i.quantity_received+COALESCE((SELECT SUM(sa.quantity_delta) FROM stock_adjustments sa WHERE sa.stock_item_id=i.id),0)-COALESCE((SELECT SUM(sr.quantity) FROM stock_returns sr WHERE sr.stock_item_id=i.id AND sr.status IN ('dispatched','accepted','credited')),0)-COALESCE(SUM(a.quantity),0)-COALESCE((SELECT SUM(sr.quantity) FROM stock_returns sr WHERE sr.stock_item_id=i.id AND sr.status IN ('requested','approved')),0)-COALESCE((SELECT SUM(cr.quantity) FROM stock_reservations cr WHERE cr.stock_item_id=i.id AND cr.status='reserved' AND (cr.expires_at IS NULL OR datetime(cr.expires_at)>datetime('now'))),0)-CASE WHEN i.serial_tracking_enabled=1 THEN COALESCE((SELECT COUNT(*) FROM stock_serials ss WHERE ss.stock_item_id=i.id AND ss.status='available' AND ss.warranty_status IN ('open','in_repair','failed','replaced')),0) ELSE 0 END,t.created_at
FROM stock_items i
JOIN stock_intakes t ON t.id=i.intake_id
LEFT JOIN stock_allocations a ON a.item_id=i.id
 AND NOT EXISTS (SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)
GROUP BY i.id
ORDER BY i.rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []StockItem{}
	for rows.Next() {
		var item StockItem
		var couriered int
		if err := rows.Scan(
			&item.ID, &item.IntakeID, &item.Source, &item.Supplier, &item.SupplierID, &couriered, &item.CourierCostCents, &item.CourierAllocationBasis,
			&item.Description, &item.QuantityReceived, &item.UnitCostCents, &item.MarkupPercent, &item.WeightGrams, &item.SerialTrackingEnabled,
			&item.CourierAllocatedCents, &item.QuantityAvailable, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Couriered = couriered != 0
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// AllocateStock removes available stock and adds its all-in price to the client's stock draft invoice.
func (s *Service) AllocateStock(itemID, clientID string, quantity int) (StockAllocationResult, error) {
	return s.AllocateStockWithIdempotency(itemID, clientID, quantity, "")
}

// AllocateStockWithIdempotency safely replays an identical allocation request after an uncertain response.
func (s *Service) AllocateStockWithIdempotency(itemID, clientID string, quantity int, idempotencyKey string) (StockAllocationResult, error) {
	return s.allocateStockWithIdempotency(itemID, clientID, quantity, idempotencyKey, "")
}

func (s *Service) allocateStockWithIdempotency(itemID, clientID string, quantity int, idempotencyKey, reservationID string) (StockAllocationResult, error) {
	if quantity < 1 || quantity > 1_000_000 {
		return StockAllocationResult{}, invalid("Assignment quantity must be between 1 and 1,000,000", map[string]string{"quantity": "Out of range"})
	}
	rawKey := idempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != "" && (rawKey != key || !validIdempotencyKey(key)) {
		return StockAllocationResult{}, invalid("Idempotency-Key must be 8-128 ASCII letters, digits, or . _ : - characters", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	fingerprint := ""
	if key != "" {
		encoded, err := json.Marshal(struct {
			ItemID        string `json:"itemId"`
			ClientID      string `json:"clientId"`
			Quantity      int    `json:"quantity"`
			ReservationID string `json:"reservationId,omitempty"`
		}{ItemID: itemID, ClientID: clientID, Quantity: quantity, ReservationID: reservationID})
		if err != nil {
			return StockAllocationResult{}, fmt.Errorf("encode stock allocation request fingerprint: %w", err)
		}
		sum := sha256.Sum256(encoded)
		fingerprint = hex.EncodeToString(sum[:])
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return StockAllocationResult{}, err
	}
	defer tx.Rollback()
	if err := expireDueStockReservations(tx); err != nil {
		return StockAllocationResult{}, err
	}

	if key != "" {
		var existingAllocationID, existingItemID, existingClientID, existingFingerprint string
		var existingQuantity int
		var existingInvoiceID, existingReservationID sql.NullString
		err := tx.QueryRow("SELECT id,item_id,client_id,quantity,invoice_id,request_fingerprint,reservation_id FROM stock_allocations WHERE idempotency_key=?", key).
			Scan(&existingAllocationID, &existingItemID, &existingClientID, &existingQuantity, &existingInvoiceID, &existingFingerprint, &existingReservationID)
		if err == nil {
			existingReservation := ""
			if existingReservationID.Valid {
				existingReservation = existingReservationID.String
			}
			if existingFingerprint != fingerprint || existingItemID != itemID || existingClientID != clientID || existingQuantity != quantity || existingReservation != reservationID {
				return StockAllocationResult{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different stock allocation")
			}
			if !existingInvoiceID.Valid || existingInvoiceID.String == "" {
				return StockAllocationResult{}, appErr(http.StatusConflict, "ALLOCATION_RESULT_UNAVAILABLE", "The original stock allocation no longer has an associated invoice")
			}
			item, _, _, err := getStockItem(tx, itemID)
			if err != nil {
				return StockAllocationResult{}, err
			}
			doc, err := s.getDoc(tx, existingInvoiceID.String)
			if err != nil {
				return StockAllocationResult{}, err
			}
			if err := tx.Commit(); err != nil {
				return StockAllocationResult{}, err
			}
			return StockAllocationResult{AllocationID: existingAllocationID, Item: item, Document: doc, QuantityAssigned: existingQuantity}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return StockAllocationResult{}, err
		}
	}

	if reservationID != "" {
		var reservedItem, reservedClient, status string
		var reservedQuantity int
		if err := tx.QueryRow("SELECT stock_item_id,client_id,quantity,status FROM stock_reservations WHERE id=?", reservationID).Scan(&reservedItem, &reservedClient, &reservedQuantity, &status); err != nil {
			return StockAllocationResult{}, err
		}
		if status != "reserved" || reservedItem != itemID || reservedClient != clientID || reservedQuantity != quantity {
			if status == "expired" {
				if err := tx.Commit(); err != nil {
					return StockAllocationResult{}, err
				}
			}
			return StockAllocationResult{}, appErr(http.StatusConflict, "RESERVATION_NOT_ACTIVE", "The stock reservation is no longer active or does not match this allocation")
		}
	}
	if _, err := getActiveClient(tx, clientID); err != nil {
		var appError *AppError
		if errors.As(err, &appError) && appError.Status == http.StatusNotFound {
			return StockAllocationResult{}, invalid("Client not found", map[string]string{"clientId": "Client not found"})
		}
		return StockAllocationResult{}, err
	}
	item, _, allocatedCourier, err := getStockItem(tx, itemID)
	if err != nil {
		return StockAllocationResult{}, err
	}
	var pendingShipment int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM purchase_receipt_lines rl
		JOIN purchase_shipments sh ON sh.receipt_id=rl.receipt_id
		WHERE rl.stock_item_id=? AND NOT (
			(SELECT COUNT(*) FROM purchase_shipment_parcels p WHERE p.shipment_id=sh.id)>0
			AND (
				(SELECT COUNT(*) FROM purchase_shipment_parcels p WHERE p.shipment_id=sh.id AND p.status='cancelled')
					=(SELECT COUNT(*) FROM purchase_shipment_parcels p WHERE p.shipment_id=sh.id)
				OR (
					COALESCE((
						SELECT SUM(pl.quantity) FROM purchase_shipment_parcel_lines pl
						JOIN purchase_shipment_parcels p ON p.id=pl.parcel_id
						WHERE pl.receipt_line_id=rl.id AND p.status<>'cancelled'
					),0)=rl.quantity
					AND NOT EXISTS(
						SELECT 1 FROM purchase_shipment_parcel_lines pl
						JOIN purchase_shipment_parcels p ON p.id=pl.parcel_id
						WHERE pl.receipt_line_id=rl.id AND p.status NOT IN ('delivered','cancelled')
					)
				)
			)
		)`, itemID).Scan(&pendingShipment); err != nil {
		return StockAllocationResult{}, err
	}
	if pendingShipment > 0 {
		return StockAllocationResult{}, appErr(http.StatusConflict, "SHIPMENT_NOT_LANDED", "Wait for the purchase shipment to be delivered before allocating this stock")
	}
	available := item.QuantityAvailable
	if reservationID != "" {
		available += quantity
	}
	if quantity > available {
		return StockAllocationResult{}, appErr(http.StatusConflict, "INSUFFICIENT_STOCK", "Requested quantity exceeds available stock")
	}

	courierShare := allocatedCourier
	if quantity < available {
		courierShare, err = roundedRatio(allocatedCourier, int64(quantity), int64(available))
		if err != nil {
			return StockAllocationResult{}, err
		}
	}
	lines, err := stockInvoiceLines(item, quantity, courierShare)
	if err != nil {
		return StockAllocationResult{}, err
	}

	doc, err := linkedStockInvoice(s, tx, clientID)
	if err != nil {
		return StockAllocationResult{}, err
	}
	if doc.ID == "" {
		typeName, client, reference := "invoice", clientID, "Stock items"
		doc, err = createDraft(s, tx, DraftInput{
			Type:      Opt[string]{Set: true, Val: &typeName},
			ClientID:  Opt[string]{Set: true, Val: &client},
			Reference: Opt[string]{Set: true, Val: &reference},
		})
		if err != nil {
			return StockAllocationResult{}, err
		}
	}
	doc.Lines = append(doc.Lines, lines...)
	if err := validLines(doc.Lines); err != nil {
		return StockAllocationResult{}, err
	}
	doc.Lines = domain.NormalizeLines(doc.Lines)
	settings, err := getSettings(tx)
	if err != nil {
		return StockAllocationResult{}, err
	}
	if err := validateTaxableTotal(doc.Lines, settings.TaxRate, doc.DocumentDiscountBasisPoints); err != nil {
		return StockAllocationResult{}, err
	}
	totals := domain.CalcTotals(doc.Lines, settings.TaxRate, doc.Payments, doc.DocumentDiscountBasisPoints)
	if err := validateDeposit(doc.DepositCents, totals.Total); err != nil {
		return StockAllocationResult{}, err
	}
	doc.SubtotalCents, doc.TaxCents, doc.TotalCents = totals.Subtotal, totals.Tax, totals.Total
	doc.DocumentDiscountCents = totals.DocumentDiscount
	doc.DiscountCents = totals.Discount
	doc.UpdatedAt = nowISO()
	if err := updateDoc(tx, &doc); err != nil {
		return StockAllocationResult{}, err
	}
	if _, err := tx.Exec(`INSERT INTO stock_invoice_links(client_id,invoice_id,updated_at) VALUES(?,?,?)
ON CONFLICT(client_id) DO UPDATE SET invoice_id=excluded.invoice_id,updated_at=excluded.updated_at`,
		clientID, doc.ID, doc.UpdatedAt); err != nil {
		return StockAllocationResult{}, err
	}
	var storedKey, storedFingerprint any
	if key != "" {
		storedKey = key
		storedFingerprint = fingerprint
	}
	allocationID := newID("stock-allocation")
	if _, err := tx.Exec(`INSERT INTO stock_allocations(id,item_id,client_id,quantity,courier_cost_cents,invoice_id,created_at,idempotency_key,request_fingerprint,reservation_id) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		allocationID, itemID, clientID, quantity, courierShare, doc.ID, nowISO(), storedKey, storedFingerprint, nullIfEmpty(reservationID)); err != nil {
		return StockAllocationResult{}, err
	}
	allocationAt := nowISO()
	if item.SerialTrackingEnabled {
		if err := allocateStockSerials(tx, itemID, allocationID, quantity, allocationAt); err != nil {
			return StockAllocationResult{}, err
		}
	}
	if reservationID != "" {
		now := allocationAt
		if _, err := tx.Exec("UPDATE stock_reservations SET status='converted',updated_at=? WHERE id=? AND status='reserved'", now, reservationID); err != nil {
			return StockAllocationResult{}, err
		}
		if _, err := tx.Exec("INSERT INTO stock_reservation_events(id,reservation_id,from_status,to_status,note,occurred_at) VALUES(?,?,'reserved','converted',?,?)", newID("srese"), reservationID, "Converted to stock allocation", now); err != nil {
			return StockAllocationResult{}, err
		}
		detail, _ := json.Marshal(map[string]any{"reservationId": reservationID, "allocationId": allocationID})
		if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "stock_reservation_converted", reservationID, string(detail)); err != nil {
			return StockAllocationResult{}, err
		}
	}

	updatedItem, _, _, err := getStockItem(tx, itemID)
	if err != nil {
		return StockAllocationResult{}, err
	}
	doc, err = s.getDoc(tx, doc.ID)
	if err != nil {
		return StockAllocationResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return StockAllocationResult{}, err
	}
	return StockAllocationResult{AllocationID: allocationID, Item: updatedItem, Document: doc, QuantityAssigned: quantity}, nil
}

func linkedStockInvoice(s *Service, q queryer, clientID string) (domain.Doc, error) {
	var invoiceID string
	err := q.QueryRow(`SELECT invoice_id FROM stock_invoice_links WHERE client_id=?`, clientID).Scan(&invoiceID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Doc{}, nil
	}
	if err != nil {
		return domain.Doc{}, err
	}
	doc, err := s.getDoc(q, invoiceID)
	if err != nil {
		return domain.Doc{}, err
	}
	if doc.Type != "invoice" || doc.ClientID != clientID || doc.Number != nil || doc.ArchivedAt != nil || doc.Status != "draft" {
		return domain.Doc{}, nil
	}
	return doc, nil
}

func getStockItem(q queryer, id string) (StockItem, int, int64, error) {
	var item StockItem
	var couriered, allocatedQuantity int
	var allocatedCourier int64
	err := q.QueryRow(`
SELECT i.id,i.intake_id,t.source,t.supplier,COALESCE(t.supplier_id,''),t.couriered,t.courier_cost_cents,
       i.description,i.quantity_received+COALESCE((SELECT SUM(sa.quantity_delta) FROM stock_adjustments sa WHERE sa.stock_item_id=i.id),0)-COALESCE((SELECT SUM(sr.quantity) FROM stock_returns sr WHERE sr.stock_item_id=i.id AND sr.status IN ('dispatched','accepted','credited')),0),i.unit_cost_cents,i.markup_percent,i.serial_tracking_enabled,
       i.courier_allocated_cents,t.created_at,
       COALESCE(SUM(a.quantity),0),COALESCE(SUM(a.courier_cost_cents),0)
FROM stock_items i
JOIN stock_intakes t ON t.id=i.intake_id
LEFT JOIN stock_allocations a ON a.item_id=i.id
 AND NOT EXISTS (SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)
WHERE i.id=?
GROUP BY i.id`, id).Scan(
		&item.ID, &item.IntakeID, &item.Source, &item.Supplier, &item.SupplierID, &couriered, &item.CourierCostCents,
		&item.Description, &item.QuantityReceived, &item.UnitCostCents, &item.MarkupPercent, &item.SerialTrackingEnabled,
		&item.CourierAllocatedCents, &item.CreatedAt, &allocatedQuantity, &allocatedCourier,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return StockItem{}, 0, 0, notFound("Stock item", id)
	}
	if err != nil {
		return StockItem{}, 0, 0, err
	}
	item.Couriered = couriered != 0
	var reservedReturns, reservedCustomers int
	if err := q.QueryRow("SELECT COALESCE(SUM(quantity),0) FROM stock_returns WHERE stock_item_id=? AND status IN ('requested','approved')", id).Scan(&reservedReturns); err != nil {
		return StockItem{}, 0, 0, err
	}
	if err := q.QueryRow("SELECT COALESCE(SUM(quantity),0) FROM stock_reservations WHERE stock_item_id=? AND status='reserved' AND (expires_at IS NULL OR datetime(expires_at)>datetime('now'))", id).Scan(&reservedCustomers); err != nil {
		return StockItem{}, 0, 0, err
	}
	var unavailableSerials int
	if item.SerialTrackingEnabled {
		if err := q.QueryRow("SELECT COUNT(*) FROM stock_serials WHERE stock_item_id=? AND status='available' AND warranty_status IN ('open','in_repair','failed','replaced')", id).Scan(&unavailableSerials); err != nil {
			return StockItem{}, 0, 0, err
		}
	}
	item.QuantityAvailable = item.QuantityReceived - allocatedQuantity - reservedReturns - reservedCustomers - unavailableSerials
	if item.QuantityAvailable < 0 {
		item.QuantityAvailable = 0
	}
	return item, allocatedQuantity, item.CourierAllocatedCents - allocatedCourier, nil
}

func roundedRatio(value, numerator, denominator int64) (int64, error) {
	if denominator <= 0 || value < 0 || numerator < 0 {
		return 0, invalid("Invalid stock cost allocation", map[string]string{"quantity": "Invalid cost allocation"})
	}
	product := new(big.Int).Mul(big.NewInt(value), big.NewInt(numerator))
	divisor := big.NewInt(denominator)
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(product, divisor, remainder)
	if remainder.Mul(remainder, big.NewInt(2)).Cmp(divisor) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	if !quotient.IsInt64() {
		return 0, invalid("Stock cost allocation exceeds the supported range", map[string]string{"quantity": "Out of range"})
	}
	return quotient.Int64(), nil
}

func applyMarkup(cost int64, markupPercent int) (int64, error) {
	if cost < 0 || markupPercent < 8 || markupPercent > 10 {
		return 0, invalid("Invalid stock markup", map[string]string{"markupPercent": "Must be 8, 9 or 10"})
	}
	product := new(big.Int).Mul(big.NewInt(cost), big.NewInt(int64(100+markupPercent)))
	product.Add(product, big.NewInt(50))
	product.Div(product, big.NewInt(100))
	if !product.IsInt64() {
		return 0, invalid("Stock price exceeds the supported range", map[string]string{"unitCostCents": "Out of range"})
	}
	return product.Int64(), nil
}

func stockInvoiceLines(item StockItem, quantity int, courierShare int64) ([]domain.Line, error) {
	baseCourierPerUnit := courierShare / int64(quantity)
	unitsWithExtraCent := int(courierShare % int64(quantity))
	basePrice, err := applyMarkup(item.UnitCostCents+baseCourierPerUnit, item.MarkupPercent)
	if err != nil {
		return nil, err
	}
	baseQuantity := quantity - unitsWithExtraCent
	if unitsWithExtraCent == 0 {
		return []domain.Line{{Description: item.Description, Qty: float64(quantity), UnitPriceCents: basePrice}}, nil
	}
	extraPrice, err := applyMarkup(item.UnitCostCents+baseCourierPerUnit+1, item.MarkupPercent)
	if err != nil {
		return nil, err
	}
	if extraPrice == basePrice {
		return []domain.Line{{Description: item.Description, Qty: float64(quantity), UnitPriceCents: basePrice}}, nil
	}
	lines := make([]domain.Line, 0, 2)
	if baseQuantity > 0 {
		lines = append(lines, domain.Line{Description: item.Description, Qty: float64(baseQuantity), UnitPriceCents: basePrice})
	}
	lines = append(lines, domain.Line{Description: item.Description, Qty: float64(unitsWithExtraCent), UnitPriceCents: extraPrice})
	return lines, nil
}

// StockAllocationReversalInput requests a full reversal of one stock allocation.
type StockAllocationReversalInput struct {
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"-"`
}

// StockAllocationReversalResult reports restored stock and the corrected draft invoice.
type StockAllocationReversalResult struct {
	AllocationID string     `json:"allocationId"`
	Item         StockItem  `json:"item"`
	Document     domain.Doc `json:"document"`
	ReversedAt   string     `json:"reversedAt"`
}

// ReverseStockAllocation reverses one allocation without deleting its immutable history.
// Only the exact stock lines on an unissued, unmodified draft invoice may be removed.
func (s *Service) ReverseStockAllocation(allocationID string, in StockAllocationReversalInput) (StockAllocationReversalResult, error) {
	allocationID = strings.TrimSpace(allocationID)
	in.Reason = strings.TrimSpace(in.Reason)
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if allocationID == "" {
		return StockAllocationReversalResult{}, invalid("Allocation ID is required", map[string]string{"allocationId": "Required"})
	}
	if in.Reason == "" || len(in.Reason) > 300 {
		return StockAllocationReversalResult{}, invalid("A reversal reason of 1-300 characters is required", map[string]string{"reason": "Enter a reason (maximum 300 characters)"})
	}
	if rawKey == "" || rawKey != key || !validIdempotencyKey(key) {
		return StockAllocationReversalResult{}, invalid("A valid Idempotency-Key is required", map[string]string{"idempotencyKey": "Required; use 8-128 ASCII letters, digits, or . _ : -"})
	}
	encoded, err := json.Marshal(struct {
		AllocationID string `json:"allocationId"`
		Reason       string `json:"reason"`
	}{allocationID, in.Reason})
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])

	tx, err := s.DB.Begin()
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	defer tx.Rollback()

	var priorID, priorFingerprint, priorAt string
	err = tx.QueryRow(`SELECT id,request_fingerprint,reversed_at FROM stock_allocation_reversals WHERE idempotency_key=?`, key).
		Scan(&priorID, &priorFingerprint, &priorAt)
	if err == nil {
		if priorFingerprint != fingerprint {
			return StockAllocationReversalResult{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different stock reversal")
		}
		result, err := stockReversalResult(s, tx, allocationID, priorAt)
		if err != nil {
			return StockAllocationReversalResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return StockAllocationReversalResult{}, err
		}
		return result, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return StockAllocationReversalResult{}, err
	}

	var itemID, clientID, invoiceID string
	var quantity int
	var courierShare int64
	err = tx.QueryRow(`SELECT item_id,client_id,quantity,courier_cost_cents,invoice_id
FROM stock_allocations WHERE id=?`, allocationID).Scan(&itemID, &clientID, &quantity, &courierShare, &invoiceID)
	if errors.Is(err, sql.ErrNoRows) {
		return StockAllocationReversalResult{}, notFound("Stock allocation", allocationID)
	}
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	var alreadyReversed int
	if err := tx.QueryRow("SELECT COUNT(*) FROM stock_allocation_reversals WHERE allocation_id=?", allocationID).Scan(&alreadyReversed); err != nil {
		return StockAllocationReversalResult{}, err
	}
	if alreadyReversed != 0 {
		return StockAllocationReversalResult{}, appErr(http.StatusConflict, "ALLOCATION_ALREADY_REVERSED", "This stock allocation has already been reversed")
	}

	doc, err := s.getDoc(tx, invoiceID)
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	if doc.Type != "invoice" || doc.ClientID != clientID || doc.Number != nil || doc.ArchivedAt != nil || doc.Status != "draft" || len(doc.Payments) != 0 {
		return StockAllocationReversalResult{}, appErr(http.StatusConflict, "STOCK_REVERSAL_REQUIRES_DRAFT", "Stock can only be reversed while its linked invoice remains an unpaid, unissued draft")
	}
	item, _, _, err := getStockItem(tx, itemID)
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	expected, err := stockInvoiceLines(item, quantity, courierShare)
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	updatedLines, err := removeExactStockLines(doc.Lines, expected)
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	doc.Lines = updatedLines
	if err := validLines(doc.Lines); err != nil {
		return StockAllocationReversalResult{}, err
	}
	settings, err := getSettings(tx)
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	if err := validateTaxableTotal(doc.Lines, settings.TaxRate, doc.DocumentDiscountBasisPoints); err != nil {
		return StockAllocationReversalResult{}, err
	}
	totals := domain.CalcTotals(doc.Lines, settings.TaxRate, doc.Payments, doc.DocumentDiscountBasisPoints)
	if err := validateDeposit(doc.DepositCents, totals.Total); err != nil {
		return StockAllocationReversalResult{}, err
	}
	doc.SubtotalCents, doc.TaxCents, doc.TotalCents = totals.Subtotal, totals.Tax, totals.Total
	doc.DocumentDiscountCents = totals.DocumentDiscount
	doc.DiscountCents = totals.Discount
	doc.UpdatedAt = nowISO()
	if err := updateDoc(tx, &doc); err != nil {
		return StockAllocationReversalResult{}, err
	}
	reversedAt := nowISO()
	if _, err := tx.Exec(`INSERT INTO stock_allocation_reversals(id,allocation_id,idempotency_key,request_fingerprint,reason,reversed_at)
VALUES(?,?,?,?,?,?)`, newID("stock-reversal"), allocationID, key, fingerprint, in.Reason, reversedAt); err != nil {
		return StockAllocationReversalResult{}, err
	}
	if err := releaseStockSerialsForAllocation(tx, allocationID, reversedAt); err != nil {
		return StockAllocationReversalResult{}, err
	}
	detail, _ := json.Marshal(map[string]any{"allocationId": allocationID, "invoiceId": invoiceID, "quantity": quantity})
	if _, err := tx.Exec(`INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)`,
		reversedAt, "api", "stock_allocation_reversed", allocationID, string(detail)); err != nil {
		return StockAllocationReversalResult{}, fmt.Errorf("record stock reversal audit event: %w", err)
	}
	result, err := stockReversalResult(s, tx, allocationID, reversedAt)
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return StockAllocationReversalResult{}, err
	}
	return result, nil
}

func removeExactStockLines(current, expected []domain.Line) ([]domain.Line, error) {
	out := append([]domain.Line(nil), current...)
	for _, wanted := range expected {
		remaining := wanted.Qty
		for i := 0; i < len(out) && remaining > 0; i++ {
			if out[i].Description != wanted.Description || out[i].UnitPriceCents != wanted.UnitPriceCents {
				continue
			}
			take := out[i].Qty
			if take > remaining {
				take = remaining
			}
			out[i].Qty -= take
			remaining -= take
			if out[i].Qty == 0 {
				out = append(out[:i], out[i+1:]...)
				i--
			}
		}
		if remaining > 0 {
			return nil, appErr(http.StatusConflict, "STOCK_LINES_CHANGED", "The linked draft invoice no longer contains the exact stock charges; no reversal was made")
		}
	}
	return domain.NormalizeLines(out), nil
}

func stockReversalResult(s *Service, q queryer, allocationID, reversedAt string) (StockAllocationReversalResult, error) {
	var itemID, invoiceID string
	if err := q.QueryRow("SELECT item_id,invoice_id FROM stock_allocations WHERE id=?", allocationID).Scan(&itemID, &invoiceID); err != nil {
		return StockAllocationReversalResult{}, err
	}
	item, _, _, err := getStockItem(q, itemID)
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	doc, err := s.getDoc(q, invoiceID)
	if err != nil {
		return StockAllocationReversalResult{}, err
	}
	return StockAllocationReversalResult{AllocationID: allocationID, Item: item, Document: doc, ReversedAt: reversedAt}, nil
}

// StockAllocation is the auditable history of a stock assignment.
type StockAllocation struct {
	ID               string  `json:"id"`
	ItemID           string  `json:"itemId"`
	ItemDescription  string  `json:"itemDescription"`
	ClientID         string  `json:"clientId"`
	ClientName       string  `json:"clientName"`
	Quantity         int     `json:"quantity"`
	CourierCostCents int64   `json:"courierCostCents"`
	InvoiceID        string  `json:"invoiceId"`
	InvoiceNumber    *string `json:"invoiceNumber"`
	CreatedAt        string  `json:"createdAt"`
	ReversedAt       *string `json:"reversedAt"`
}

// ListStockAllocations returns active and reversed allocation history, newest first.
func (s *Service) ListStockAllocations() ([]StockAllocation, error) {
	rows, err := s.DB.Query(`SELECT a.id,a.item_id,i.description,a.client_id,c.name,a.quantity,a.courier_cost_cents,
a.invoice_id,d.number,a.created_at,r.reversed_at
FROM stock_allocations a
JOIN stock_items i ON i.id=a.item_id
JOIN clients c ON c.id=a.client_id
JOIN documents d ON d.id=a.invoice_id
LEFT JOIN stock_allocation_reversals r ON r.allocation_id=a.id
ORDER BY a.rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StockAllocation{}
	for rows.Next() {
		var a StockAllocation
		var number, reversed sql.NullString
		if err := rows.Scan(&a.ID, &a.ItemID, &a.ItemDescription, &a.ClientID, &a.ClientName, &a.Quantity, &a.CourierCostCents, &a.InvoiceID, &number, &a.CreatedAt, &reversed); err != nil {
			return nil, err
		}
		if number.Valid {
			v := number.String
			a.InvoiceNumber = &v
		}
		if reversed.Valid {
			v := reversed.String
			a.ReversedAt = &v
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type StockAdjustmentInput struct {
	Kind           string `json:"kind"`
	QuantityDelta  int    `json:"quantityDelta"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"-"`
}

type StockAdjustment struct {
	ID             string `json:"id"`
	StockItemID    string `json:"stockItemId"`
	Kind           string `json:"kind"`
	QuantityDelta  int    `json:"quantityDelta"`
	QuantityBefore int    `json:"quantityBefore"`
	QuantityAfter  int    `json:"quantityAfter"`
	Reason         string `json:"reason"`
	CreatedAt      string `json:"createdAt"`
}

type StockAdjustmentResult struct {
	Adjustment StockAdjustment `json:"adjustment"`
	Item       StockItem       `json:"item"`
}

func (s *Service) AdjustStock(itemID string, in StockAdjustmentInput) (StockAdjustmentResult, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if itemID == "" {
		return StockAdjustmentResult{}, invalid("Stock item is required", map[string]string{"itemId": "Required"})
	}
	if key == "" || key != in.IdempotencyKey || !validIdempotencyKey(key) {
		return StockAdjustmentResult{}, invalid("A valid Idempotency-Key is required", map[string]string{"idempotencyKey": "Required; use 8-128 ASCII letters, digits, or . _ : -"})
	}
	if in.Kind != "damaged" && in.Kind != "lost" && in.Kind != "internal_use" && in.Kind != "stock_count" {
		return StockAdjustmentResult{}, invalid("Choose damaged, lost, internal_use, or stock_count", map[string]string{"kind": "Invalid adjustment type"})
	}
	if in.QuantityDelta == 0 || in.QuantityDelta < -1000000 || in.QuantityDelta > 1000000 || (in.Kind != "stock_count" && in.QuantityDelta > 0) {
		return StockAdjustmentResult{}, invalid("Adjustment quantity must be non-zero; operational write-offs must be negative and stock counts may be positive or negative", map[string]string{"quantityDelta": "Invalid adjustment quantity"})
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" || len(reason) > 300 {
		return StockAdjustmentResult{}, invalid("A reason of 1-300 characters is required", map[string]string{"reason": "Required; maximum 300 characters"})
	}
	encoded, err := json.Marshal(struct {
		ItemID string `json:"itemId"`
		Kind   string `json:"kind"`
		Delta  int    `json:"quantityDelta"`
		Reason string `json:"reason"`
	}{itemID, in.Kind, in.QuantityDelta, reason})
	if err != nil {
		return StockAdjustmentResult{}, fmt.Errorf("encode stock adjustment fingerprint: %w", err)
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])
	tx, err := s.DB.Begin()
	if err != nil {
		return StockAdjustmentResult{}, err
	}
	defer tx.Rollback()
	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM stock_adjustments WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return StockAdjustmentResult{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different stock adjustment")
		}
		if err := tx.Commit(); err != nil {
			return StockAdjustmentResult{}, err
		}
		return stockAdjustmentResult(s, existingID)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return StockAdjustmentResult{}, err
	}
	var serialTracked int
	if err := tx.QueryRow("SELECT serial_tracking_enabled FROM stock_items WHERE id=?", itemID).Scan(&serialTracked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return StockAdjustmentResult{}, notFound("Stock item", itemID)
		}
		return StockAdjustmentResult{}, err
	}
	if serialTracked != 0 {
		return StockAdjustmentResult{}, appErr(http.StatusConflict, "SERIAL_TRACKED_ADJUSTMENT_REQUIRED", "Serialized stock must be changed through its serial lifecycle so the unit history remains accurate")
	}
	var before int
	if err := tx.QueryRow("SELECT i.quantity_received+COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=i.id),0)-COALESCE((SELECT SUM(quantity) FROM stock_returns WHERE stock_item_id=i.id AND status IN ('dispatched','accepted','credited')),0) FROM stock_items i WHERE i.id=?", itemID).Scan(&before); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return StockAdjustmentResult{}, notFound("Stock item", itemID)
		}
		return StockAdjustmentResult{}, err
	}
	after := before + in.QuantityDelta
	if after < 0 {
		return StockAdjustmentResult{}, appErr(http.StatusConflict, "INSUFFICIENT_STOCK", "The adjustment would make on-hand stock negative")
	}
	var allocated int
	if err := tx.QueryRow("SELECT COALESCE(SUM(a.quantity),0) FROM stock_allocations a WHERE a.item_id=? AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)", itemID).Scan(&allocated); err != nil {
		return StockAdjustmentResult{}, err
	}
	if after < allocated {
		return StockAdjustmentResult{}, appErr(http.StatusConflict, "STOCK_ALREADY_ALLOCATED", "The adjustment cannot reduce on-hand stock below quantities already allocated to clients")
	}
	var reservedReturns, reservedCustomers int
	if err := tx.QueryRow("SELECT COALESCE(SUM(quantity),0) FROM stock_returns WHERE stock_item_id=? AND status IN ('requested','approved')", itemID).Scan(&reservedReturns); err != nil {
		return StockAdjustmentResult{}, err
	}
	if err := tx.QueryRow("SELECT COALESCE(SUM(quantity),0) FROM stock_reservations WHERE stock_item_id=? AND status='reserved' AND (expires_at IS NULL OR datetime(expires_at)>datetime('now'))", itemID).Scan(&reservedCustomers); err != nil {
		return StockAdjustmentResult{}, err
	}
	if after < allocated+reservedReturns+reservedCustomers {
		return StockAdjustmentResult{}, appErr(http.StatusConflict, "STOCK_RESERVED", "The adjustment cannot reduce stock below quantities reserved for supplier returns or clients")
	}
	id := newID("stock-adjustment")
	now := nowISO()
	_, err = tx.Exec("INSERT INTO stock_adjustments(id,stock_item_id,kind,quantity_delta,quantity_before,quantity_after,reason,idempotency_key,request_fingerprint,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)", id, itemID, in.Kind, in.QuantityDelta, before, after, reason, key, fingerprint, now)
	if err != nil {
		return StockAdjustmentResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return StockAdjustmentResult{}, err
	}
	return stockAdjustmentResult(s, id)
}

func (s *Service) ListStockAdjustments() ([]StockAdjustment, error) {
	rows, err := s.DB.Query("SELECT id,stock_item_id,kind,quantity_delta,quantity_before,quantity_after,reason,created_at FROM stock_adjustments ORDER BY rowid DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StockAdjustment{}
	for rows.Next() {
		var a StockAdjustment
		if err := rows.Scan(&a.ID, &a.StockItemID, &a.Kind, &a.QuantityDelta, &a.QuantityBefore, &a.QuantityAfter, &a.Reason, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func stockAdjustmentResult(s *Service, id string) (StockAdjustmentResult, error) {
	var a StockAdjustment
	if err := s.DB.QueryRow("SELECT id,stock_item_id,kind,quantity_delta,quantity_before,quantity_after,reason,created_at FROM stock_adjustments WHERE id=?", id).Scan(&a.ID, &a.StockItemID, &a.Kind, &a.QuantityDelta, &a.QuantityBefore, &a.QuantityAfter, &a.Reason, &a.CreatedAt); err != nil {
		return StockAdjustmentResult{}, err
	}
	items, err := s.ListStockItems()
	if err != nil {
		return StockAdjustmentResult{}, err
	}
	for _, item := range items {
		if item.ID == a.StockItemID {
			return StockAdjustmentResult{Adjustment: a, Item: item}, nil
		}
	}
	return StockAdjustmentResult{}, notFound("Stock item", a.StockItemID)
}
