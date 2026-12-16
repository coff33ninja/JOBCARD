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

	"jobcard/internal/domain"
)

// StockIntakeLineInput describes one product and its purchase cost and markup.
type StockIntakeLineInput struct {
	Description   string `json:"description"`
	Quantity      int    `json:"quantity"`
	UnitCostCents int64  `json:"unitCostCents"`
	MarkupPercent int    `json:"markupPercent"`
}

// StockIntakeInput records a purchase or existing stock on hand.
type StockIntakeInput struct {
	Source           string                 `json:"source"`
	Supplier         string                 `json:"supplier"`
	Couriered        bool                   `json:"couriered"`
	CourierCostCents int64                  `json:"courierCostCents"`
	Items            []StockIntakeLineInput `json:"items"`
	IdempotencyKey   string                 `json:"-"`
}

// StockItem describes an inventory line and its remaining available quantity.
type StockItem struct {
	ID                    string `json:"id"`
	IntakeID              string `json:"intakeId"`
	Source                string `json:"source"`
	Supplier              string `json:"supplier"`
	Couriered             bool   `json:"couriered"`
	CourierCostCents      int64  `json:"courierCostCents"`
	Description           string `json:"description"`
	QuantityReceived      int    `json:"quantityReceived"`
	QuantityAvailable     int    `json:"quantityAvailable"`
	UnitCostCents         int64  `json:"unitCostCents"`
	MarkupPercent         int    `json:"markupPercent"`
	CourierAllocatedCents int64  `json:"courierAllocatedCents"`
	CreatedAt             string `json:"createdAt"`
}

// StockAllocationResult reports the inventory change and its client draft invoice.
type StockAllocationResult struct {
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
	if in.Source != "purchase" && in.Source != "on_hand" {
		return in, nil, invalid("Source must be purchase or on_hand", map[string]string{"source": "Invalid source"})
	}
	if in.Source == "purchase" && in.Supplier == "" {
		return in, nil, invalid("Supplier is required for purchased stock", map[string]string{"supplier": "Supplier is required"})
	}
	if in.CourierCostCents < 0 {
		return in, nil, invalid("Courier cost cannot be negative", map[string]string{"courierCostCents": "Cannot be negative"})
	}
	if in.Source == "on_hand" && (in.Couriered || in.CourierCostCents != 0) {
		return in, nil, invalid("Existing stock cannot include a courier charge", map[string]string{"couriered": "Not allowed for existing stock"})
	}
	if !in.Couriered && in.CourierCostCents != 0 {
		return in, nil, invalid("Courier cost requires couriered stock", map[string]string{"courierCostCents": "Couriered must be true"})
	}
	if len(in.Items) == 0 {
		return in, nil, invalid("At least one stock item is required", map[string]string{"items": "Add at least one item"})
	}
	totalCost, weights, err := validateStockLines(in.Items)
	if err != nil {
		return in, nil, err
	}
	shares, err := allocateCourierCost(in.CourierCostCents, totalCost, weights)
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

	intakeID := newID("stock-intake")
	createdAt := nowISO()
	var storedKey, storedFingerprint any
	if key != "" {
		storedKey = key
		storedFingerprint = fingerprint
	}
	if _, err := tx.Exec(`INSERT INTO stock_intakes(id,source,supplier,couriered,courier_cost_cents,created_at,idempotency_key,request_fingerprint) VALUES(?,?,?,?,?,?,?,?)`,
		intakeID, in.Source, in.Supplier, in.Couriered, in.CourierCostCents, createdAt, storedKey, storedFingerprint); err != nil {
		return nil, err
	}

	items := make([]StockItem, 0, len(in.Items))
	for i, line := range in.Items {
		item := StockItem{
			ID:                    newID("stock-item"),
			IntakeID:              intakeID,
			Source:                in.Source,
			Supplier:              in.Supplier,
			Couriered:             in.Couriered,
			CourierCostCents:      in.CourierCostCents,
			Description:           line.Description,
			QuantityReceived:      line.Quantity,
			QuantityAvailable:     line.Quantity,
			UnitCostCents:         line.UnitCostCents,
			MarkupPercent:         line.MarkupPercent,
			CourierAllocatedCents: courierShares[i],
			CreatedAt:             createdAt,
		}
		if _, err := tx.Exec(`INSERT INTO stock_items(id,intake_id,description,quantity_received,unit_cost_cents,markup_percent,courier_allocated_cents) VALUES(?,?,?,?,?,?,?)`,
			item.ID, item.IntakeID, item.Description, item.QuantityReceived, item.UnitCostCents, item.MarkupPercent, item.CourierAllocatedCents); err != nil {
			return nil, err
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
SELECT i.id,i.intake_id,t.source,t.supplier,t.couriered,t.courier_cost_cents,
       i.description,i.quantity_received,i.unit_cost_cents,i.markup_percent,
       i.courier_allocated_cents,i.quantity_received-COALESCE(SUM(a.quantity),0),t.created_at
FROM stock_items i
JOIN stock_intakes t ON t.id=i.intake_id
LEFT JOIN stock_allocations a ON a.item_id=i.id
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
			&item.ID, &item.IntakeID, &item.Source, &item.Supplier, &couriered, &item.CourierCostCents,
			&item.Description, &item.QuantityReceived, &item.UnitCostCents, &item.MarkupPercent,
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
			ItemID   string `json:"itemId"`
			ClientID string `json:"clientId"`
			Quantity int    `json:"quantity"`
		}{ItemID: itemID, ClientID: clientID, Quantity: quantity})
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

	if key != "" {
		var existingItemID, existingClientID, existingFingerprint string
		var existingQuantity int
		var existingInvoiceID sql.NullString
		err := tx.QueryRow("SELECT item_id,client_id,quantity,invoice_id,request_fingerprint FROM stock_allocations WHERE idempotency_key=?", key).
			Scan(&existingItemID, &existingClientID, &existingQuantity, &existingInvoiceID, &existingFingerprint)
		if err == nil {
			if existingFingerprint != fingerprint || existingItemID != itemID || existingClientID != clientID || existingQuantity != quantity {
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
			return StockAllocationResult{Item: item, Document: doc, QuantityAssigned: existingQuantity}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return StockAllocationResult{}, err
		}
	}

	if _, err := getActiveClient(tx, clientID); err != nil {
		var appError *AppError
		if errors.As(err, &appError) && appError.Status == http.StatusNotFound {
			return StockAllocationResult{}, invalid("Client not found", map[string]string{"clientId": "Client not found"})
		}
		return StockAllocationResult{}, err
	}
	item, allocatedQuantity, allocatedCourier, err := getStockItem(tx, itemID)
	if err != nil {
		return StockAllocationResult{}, err
	}
	available := item.QuantityReceived - allocatedQuantity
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
	doc.Lines = domain.NormalizeLines(doc.Lines)
	settings, err := getSettings(tx)
	if err != nil {
		return StockAllocationResult{}, err
	}
	totals := domain.CalcTotals(doc.Lines, settings.TaxRate, doc.Payments)
	doc.SubtotalCents, doc.TaxCents, doc.TotalCents = totals.Subtotal, totals.Tax, totals.Total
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
	if _, err := tx.Exec(`INSERT INTO stock_allocations(id,item_id,client_id,quantity,courier_cost_cents,invoice_id,created_at,idempotency_key,request_fingerprint) VALUES(?,?,?,?,?,?,?,?,?)`,
		newID("stock-allocation"), itemID, clientID, quantity, courierShare, doc.ID, nowISO(), storedKey, storedFingerprint); err != nil {
		return StockAllocationResult{}, err
	}

	updatedItem, _, _, err := getStockItem(tx, itemID)
	if err != nil {
		return StockAllocationResult{}, err
	}
	updatedItem.QuantityAvailable = item.QuantityReceived - allocatedQuantity - quantity
	doc, err = s.getDoc(tx, doc.ID)
	if err != nil {
		return StockAllocationResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return StockAllocationResult{}, err
	}
	return StockAllocationResult{Item: updatedItem, Document: doc, QuantityAssigned: quantity}, nil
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
SELECT i.id,i.intake_id,t.source,t.supplier,t.couriered,t.courier_cost_cents,
       i.description,i.quantity_received,i.unit_cost_cents,i.markup_percent,
       i.courier_allocated_cents,t.created_at,
       COALESCE(SUM(a.quantity),0),COALESCE(SUM(a.courier_cost_cents),0)
FROM stock_items i
JOIN stock_intakes t ON t.id=i.intake_id
LEFT JOIN stock_allocations a ON a.item_id=i.id
WHERE i.id=?
GROUP BY i.id`, id).Scan(
		&item.ID, &item.IntakeID, &item.Source, &item.Supplier, &couriered, &item.CourierCostCents,
		&item.Description, &item.QuantityReceived, &item.UnitCostCents, &item.MarkupPercent,
		&item.CourierAllocatedCents, &item.CreatedAt, &allocatedQuantity, &allocatedCourier,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return StockItem{}, 0, 0, notFound("Stock item", id)
	}
	if err != nil {
		return StockItem{}, 0, 0, err
	}
	item.Couriered = couriered != 0
	item.QuantityAvailable = item.QuantityReceived - allocatedQuantity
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
