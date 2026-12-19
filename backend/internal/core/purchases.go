package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"jobcard/internal/domain"
	"math"
	"net/http"
	"strings"
)

type PurchaseLineInput struct {
	Description   string `json:"description"`
	Quantity      int    `json:"quantity"`
	UnitCostCents int64  `json:"unitCostCents"`
	MarkupPercent int    `json:"markupPercent"`
	WeightGrams   int    `json:"weightGrams"`
	Notes         string `json:"notes"`
}

type PurchaseInput struct {
	SupplierID            string              `json:"supplierId"`
	SupplierInvoiceNumber string              `json:"supplierInvoiceNumber"`
	OrderDate             string              `json:"orderDate"`
	ExpectedDate          *string             `json:"expectedDate"`
	Notes                 string              `json:"notes"`
	Lines                 []PurchaseLineInput `json:"lines"`
}

type PurchaseUpdateInput struct {
	SupplierInvoiceNumber string  `json:"supplierInvoiceNumber"`
	ExpectedDate          *string `json:"expectedDate"`
	Notes                 string  `json:"notes"`
}

type PurchaseLine struct {
	ID               string `json:"id"`
	PurchaseID       string `json:"purchaseId"`
	Description      string `json:"description"`
	QuantityOrdered  int    `json:"quantityOrdered"`
	QuantityReceived int    `json:"quantityReceived"`
	UnitCostCents    int64  `json:"unitCostCents"`
	MarkupPercent    int    `json:"markupPercent"`
	WeightGrams      int    `json:"weightGrams"`
	Notes            string `json:"notes"`
}

type Purchase struct {
	ID                    string         `json:"id"`
	SupplierID            string         `json:"supplierId"`
	SupplierName          string         `json:"supplierName"`
	Reference             string         `json:"reference"`
	SupplierInvoiceNumber string         `json:"supplierInvoiceNumber"`
	OrderDate             string         `json:"orderDate"`
	ExpectedDate          *string        `json:"expectedDate"`
	Status                string         `json:"status"`
	Currency              string         `json:"currency"`
	Notes                 string         `json:"notes"`
	Lines                 []PurchaseLine `json:"lines"`
	TotalCents            int64          `json:"totalCents"`
	CreatedAt             string         `json:"createdAt"`
	UpdatedAt             string         `json:"updatedAt"`
}

type PurchaseFilter struct{ SupplierID, Status, From, To string }

func normalizePurchaseInput(in PurchaseInput) PurchaseInput {
	in.SupplierID = strings.TrimSpace(in.SupplierID)
	in.SupplierInvoiceNumber = strings.TrimSpace(in.SupplierInvoiceNumber)
	in.OrderDate = strings.TrimSpace(in.OrderDate)
	in.Notes = strings.TrimSpace(in.Notes)
	for i := range in.Lines {
		in.Lines[i].Description = strings.TrimSpace(in.Lines[i].Description)
		in.Lines[i].Notes = strings.TrimSpace(in.Lines[i].Notes)
	}
	return in
}

func validatePurchaseInput(in PurchaseInput) error {
	fields := map[string]string{}
	if in.SupplierID == "" {
		fields["supplierId"] = "Choose a supplier"
	}
	if !domain.ValidDate(in.OrderDate) {
		fields["orderDate"] = "Must be YYYY-MM-DD"
	}
	if in.ExpectedDate != nil && (!domain.ValidDate(*in.ExpectedDate) || *in.ExpectedDate < in.OrderDate) {
		fields["expectedDate"] = "Must be a valid date on or after the order date"
	}
	if len(in.SupplierInvoiceNumber) > 120 || len(in.Notes) > 4000 {
		fields["details"] = "Purchase details exceed supported length"
	}
	if len(in.Lines) == 0 || len(in.Lines) > 100 {
		fields["lines"] = "Add between 1 and 100 purchase lines"
	}
	for i, line := range in.Lines {
		prefix := fmt.Sprintf("lines.%d", i)
		if line.Description == "" || len(line.Description) > 200 {
			fields[prefix+".description"] = "Required (maximum 200 characters)"
		}
		if line.Quantity < 1 || line.Quantity > 1000000 {
			fields[prefix+".quantity"] = "Must be between 1 and 1,000,000"
		}
		if line.UnitCostCents <= 0 || (line.Quantity > 0 && line.UnitCostCents > math.MaxInt64/int64(line.Quantity)) {
			fields[prefix+".unitCostCents"] = "Must be positive and within range"
		}
		if line.WeightGrams < 0 || line.WeightGrams > 1000000000 {
			fields[prefix+".weightGrams"] = "Must be between 0 and 1,000,000,000 grams"
		}
		if line.MarkupPercent < 8 || line.MarkupPercent > 10 {
			fields[prefix+".markupPercent"] = "Must be 8, 9 or 10"
		}
		if len(line.Notes) > 1000 {
			fields[prefix+".notes"] = "Maximum 1,000 characters"
		}
	}
	if len(fields) > 0 {
		return invalid("Invalid purchase order", fields)
	}
	return nil
}

func (s *Service) CreatePurchase(input PurchaseInput, idempotencyKey string) (Purchase, error) {
	in := normalizePurchaseInput(input)
	if err := validatePurchaseInput(in); err != nil {
		return Purchase{}, err
	}
	key := strings.TrimSpace(idempotencyKey)
	if idempotencyKey != "" && (key != idempotencyKey || !validIdempotencyKey(key)) {
		return Purchase{}, invalid("Invalid Idempotency-Key", map[string]string{"Idempotency-Key": "Use 8-128 ASCII letters, digits, or . _ : - characters"})
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		return Purchase{}, err
	}
	fingerprintBytes := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(fingerprintBytes[:])

	tx, err := s.DB.Begin()
	if err != nil {
		return Purchase{}, err
	}
	defer tx.Rollback()
	if key != "" {
		var existingID, existingFingerprint string
		err := tx.QueryRow("SELECT id,request_fingerprint FROM purchases WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
		if err == nil {
			if existingFingerprint != fingerprint {
				return Purchase{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was used for a different purchase")
			}
			value, err := getPurchase(tx, existingID)
			if err != nil {
				return Purchase{}, err
			}
			if err := tx.Commit(); err != nil {
				return Purchase{}, err
			}
			return value, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Purchase{}, err
		}
	}
	var supplierName string
	var archived sql.NullString
	if err := tx.QueryRow("SELECT name,archived_at FROM suppliers WHERE id=?", in.SupplierID).Scan(&supplierName, &archived); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Purchase{}, notFound("Supplier", in.SupplierID)
		}
		return Purchase{}, err
	}
	if archived.Valid {
		return Purchase{}, appErr(http.StatusConflict, "SUPPLIER_ARCHIVED", "Restore the supplier before creating a purchase")
	}

	now := nowISO()
	year := in.OrderDate[:4]
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM purchases WHERE reference LIKE ?", "PO-"+year+"-%").Scan(&count); err != nil {
		return Purchase{}, err
	}
	reference := fmt.Sprintf("PO-%s-%03d", year, count+1)
	id := newID("purchase")
	var storedKey, storedFingerprint any
	if key != "" {
		storedKey, storedFingerprint = key, fingerprint
	}
	if _, err := tx.Exec(`INSERT INTO purchases(id,supplier_id,reference,supplier_invoice_number,order_date,expected_date,status,currency,notes,idempotency_key,request_fingerprint,created_at,updated_at) VALUES(?,?,?,?,?,?,'draft','ZAR',?,?,?,?,?)`,
		id, in.SupplierID, reference, in.SupplierInvoiceNumber, in.OrderDate, in.ExpectedDate, in.Notes, storedKey, storedFingerprint, now, now); err != nil {
		return Purchase{}, err
	}
	for _, line := range in.Lines {
		if _, err := tx.Exec(`INSERT INTO purchase_lines(id,purchase_id,description,quantity_ordered,quantity_received,unit_cost_cents,markup_percent,weight_grams,notes) VALUES(?,?,?, ?,0,?,?,?,?)`,
			newID("purchase-line"), id, line.Description, line.Quantity, line.UnitCostCents, line.MarkupPercent, line.WeightGrams, line.Notes); err != nil {
			return Purchase{}, err
		}
	}
	detail, _ := json.Marshal(map[string]any{"reference": reference, "supplierId": in.SupplierID, "lineCount": len(in.Lines)})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_created", id, string(detail)); err != nil {
		return Purchase{}, err
	}
	value, err := getPurchase(tx, id)
	if err != nil {
		return Purchase{}, err
	}
	if err := tx.Commit(); err != nil {
		return Purchase{}, err
	}
	return value, nil
}

func (s *Service) ListPurchases(filter PurchaseFilter) ([]Purchase, error) {
	where := []string{"1=1"}
	args := []any{}
	if filter.SupplierID != "" {
		where = append(where, "p.supplier_id=?")
		args = append(args, filter.SupplierID)
	}
	if filter.Status != "" {
		where = append(where, "p.status=?")
		args = append(args, filter.Status)
	}
	if filter.From != "" {
		where = append(where, "p.order_date>=?")
		args = append(args, filter.From)
	}
	if filter.To != "" {
		where = append(where, "p.order_date<=?")
		args = append(args, filter.To)
	}
	rows, err := s.DB.Query(`SELECT p.id FROM purchases p WHERE `+strings.Join(where, " AND ")+` ORDER BY p.order_date DESC,p.reference DESC`, args...)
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
	out := make([]Purchase, 0, len(ids))
	for _, id := range ids {
		value, err := getPurchase(s.DB, id)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func (s *Service) GetPurchase(id string) (Purchase, error) { return getPurchase(s.DB, id) }

func getPurchase(q queryer, id string) (Purchase, error) {
	var p Purchase
	err := q.QueryRow(`SELECT p.id,p.supplier_id,s.name,p.reference,p.supplier_invoice_number,p.order_date,p.expected_date,p.status,p.currency,p.notes,p.created_at,p.updated_at FROM purchases p JOIN suppliers s ON s.id=p.supplier_id WHERE p.id=?`, id).Scan(
		&p.ID, &p.SupplierID, &p.SupplierName, &p.Reference, &p.SupplierInvoiceNumber, &p.OrderDate, &p.ExpectedDate, &p.Status, &p.Currency, &p.Notes, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, notFound("Purchase", id)
	}
	if err != nil {
		return p, err
	}
	rows, err := q.Query(`SELECT id,purchase_id,description,quantity_ordered,quantity_received,unit_cost_cents,markup_percent,weight_grams,notes FROM purchase_lines WHERE purchase_id=? ORDER BY rowid`, id)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	p.Lines = []PurchaseLine{}
	for rows.Next() {
		var line PurchaseLine
		if err := rows.Scan(&line.ID, &line.PurchaseID, &line.Description, &line.QuantityOrdered, &line.QuantityReceived, &line.UnitCostCents, &line.MarkupPercent, &line.WeightGrams, &line.Notes); err != nil {
			return p, err
		}
		if line.UnitCostCents > 0 && int64(line.QuantityOrdered) > (math.MaxInt64-p.TotalCents)/line.UnitCostCents {
			return p, fmt.Errorf("purchase total exceeds supported range")
		}
		p.TotalCents += line.UnitCostCents * int64(line.QuantityOrdered)
		p.Lines = append(p.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return p, err
	}
	return p, nil
}

func (s *Service) UpdatePurchase(id string, input PurchaseUpdateInput) (Purchase, error) {
	in := PurchaseUpdateInput{SupplierInvoiceNumber: strings.TrimSpace(input.SupplierInvoiceNumber), ExpectedDate: input.ExpectedDate, Notes: strings.TrimSpace(input.Notes)}
	if len(in.SupplierInvoiceNumber) > 120 || len(in.Notes) > 4000 {
		return Purchase{}, invalid("Invalid purchase details", map[string]string{"details": "Field exceeds supported length"})
	}
	current, err := s.GetPurchase(id)
	if err != nil {
		return Purchase{}, err
	}
	if current.Status != "draft" {
		return Purchase{}, appErr(http.StatusConflict, "PURCHASE_NOT_EDITABLE", "Only draft purchase orders can be edited")
	}
	if in.ExpectedDate != nil && (!domain.ValidDate(*in.ExpectedDate) || *in.ExpectedDate < current.OrderDate) {
		return Purchase{}, invalid("Invalid expected date", map[string]string{"expectedDate": "Must be on or after order date"})
	}
	if current.SupplierInvoiceNumber == in.SupplierInvoiceNumber && sameOptionalValue(current.ExpectedDate, in.ExpectedDate) && current.Notes == in.Notes {
		return current, nil
	}
	now := nowISO()
	tx, err := s.DB.Begin()
	if err != nil {
		return Purchase{}, err
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE purchases SET supplier_invoice_number=?,expected_date=?,notes=?,updated_at=? WHERE id=? AND status='draft'", in.SupplierInvoiceNumber, in.ExpectedDate, in.Notes, now, id)
	if err != nil {
		return Purchase{}, err
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		return Purchase{}, appErr(http.StatusConflict, "PURCHASE_NOT_EDITABLE", "Only draft purchase orders can be edited")
	}
	detail, _ := json.Marshal(map[string]string{"reference": current.Reference})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_updated", id, string(detail)); err != nil {
		return Purchase{}, err
	}
	value, err := getPurchase(tx, id)
	if err != nil {
		return Purchase{}, err
	}
	if err := tx.Commit(); err != nil {
		return Purchase{}, err
	}
	return value, nil
}

func (s *Service) SetPurchaseStatus(id, status string) (Purchase, error) {
	status = strings.TrimSpace(status)
	if status != "ordered" && status != "cancelled" {
		return Purchase{}, invalid("Status must be ordered or cancelled", map[string]string{"status": "Unsupported transition"})
	}
	current, err := s.GetPurchase(id)
	if err != nil {
		return Purchase{}, err
	}
	if current.Status != "draft" && !(current.Status == "ordered" && status == "cancelled") && !(current.Status == "partially_received" && status == "cancelled") {
		return Purchase{}, appErr(http.StatusConflict, "PURCHASE_STATUS_CONFLICT", "Purchase order cannot make that status transition")
	}
	now := nowISO()
	tx, err := s.DB.Begin()
	if err != nil {
		return Purchase{}, err
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE purchases SET status=?,updated_at=? WHERE id=? AND status=?", status, now, id, current.Status)
	if err != nil {
		return Purchase{}, err
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		return Purchase{}, appErr(http.StatusConflict, "PURCHASE_STATUS_CONFLICT", "Purchase order changed; reload and retry")
	}
	detail, _ := json.Marshal(map[string]string{"from": current.Status, "to": status})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_status_changed", id, string(detail)); err != nil {
		return Purchase{}, err
	}
	value, err := getPurchase(tx, id)
	if err != nil {
		return Purchase{}, err
	}
	if err := tx.Commit(); err != nil {
		return Purchase{}, err
	}
	return value, nil
}

func validatePurchaseLine(line PurchaseLineInput) (PurchaseLineInput, error) {
	line.Description = strings.TrimSpace(line.Description)
	line.Notes = strings.TrimSpace(line.Notes)
	fields := map[string]string{}
	if line.Description == "" || len(line.Description) > 200 {
		fields["description"] = "Required (maximum 200 characters)"
	}
	if line.Quantity < 1 || line.Quantity > 1000000 {
		fields["quantity"] = "Must be between 1 and 1,000,000"
	}
	if line.UnitCostCents <= 0 || (line.Quantity > 0 && line.UnitCostCents > math.MaxInt64/int64(line.Quantity)) {
		fields["unitCostCents"] = "Must be positive and within range"
	}
	if line.WeightGrams < 0 || line.WeightGrams > 1000000000 {
		fields["weightGrams"] = "Must be between 0 and 1,000,000,000 grams"
	}
	if line.MarkupPercent < 8 || line.MarkupPercent > 10 {
		fields["markupPercent"] = "Must be 8, 9 or 10"
	}
	if len(line.Notes) > 1000 {
		fields["notes"] = "Maximum 1,000 characters"
	}
	if len(fields) > 0 {
		return line, invalid("Invalid purchase line", fields)
	}
	return line, nil
}

func (s *Service) AddPurchaseLine(purchaseID string, input PurchaseLineInput, idempotencyKey string) (Purchase, error) {
	line, err := validatePurchaseLine(input)
	if err != nil {
		return Purchase{}, err
	}
	key, err := optionalIdempotencyKey(idempotencyKey)
	if err != nil {
		return Purchase{}, err
	}
	fingerprint := ""
	if key != "" {
		fingerprint, err = appendOperationFingerprint("purchase_line_add", purchaseID, line)
		if err != nil {
			return Purchase{}, err
		}
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Purchase{}, err
	}
	defer tx.Rollback()
	if key != "" {
		lineID, found, err := findAppendOperationIdempotency(tx, "purchase_line_add", key, fingerprint)
		if err != nil {
			return Purchase{}, err
		}
		if found {
			var exists int
			if err := tx.QueryRow("SELECT COUNT(*) FROM purchase_lines WHERE id=? AND purchase_id=?", lineID, purchaseID).Scan(&exists); err != nil {
				return Purchase{}, err
			}
			if exists == 0 {
				return Purchase{}, appErr(http.StatusConflict, "IDEMPOTENCY_TARGET_DELETED", "The purchase line created by this Idempotency-Key no longer exists; use a new key")
			}
			return getPurchase(tx, purchaseID)
		}
	}
	var status string
	if err := tx.QueryRow("SELECT status FROM purchases WHERE id=?", purchaseID).Scan(&status); errors.Is(err, sql.ErrNoRows) {
		return Purchase{}, notFound("Purchase", purchaseID)
	} else if err != nil {
		return Purchase{}, err
	}
	if status != "draft" {
		return Purchase{}, appErr(http.StatusConflict, "PURCHASE_NOT_EDITABLE", "Only draft purchase orders can be edited")
	}
	lineID := newID("purchase-line")
	if _, err := tx.Exec("INSERT INTO purchase_lines(id,purchase_id,description,quantity_ordered,quantity_received,unit_cost_cents,markup_percent,weight_grams,notes) VALUES(?,?,?, ?,0,?,?,?,?)", lineID, purchaseID, line.Description, line.Quantity, line.UnitCostCents, line.MarkupPercent, line.WeightGrams, line.Notes); err != nil {
		return Purchase{}, err
	}
	if key != "" {
		if err := recordAppendOperationIdempotency(tx, "purchase_line_add", key, fingerprint, lineID); err != nil {
			return Purchase{}, err
		}
	}
	now := nowISO()
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_line_added", purchaseID, `{}`); err != nil {
		return Purchase{}, err
	}
	value, err := getPurchase(tx, purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if err := tx.Commit(); err != nil {
		return Purchase{}, err
	}
	return value, nil
}

func (s *Service) UpdatePurchaseLine(purchaseID, lineID string, input PurchaseLineInput) (Purchase, error) {
	line, err := validatePurchaseLine(input)
	if err != nil {
		return Purchase{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Purchase{}, err
	}
	defer tx.Rollback()
	var actualPurchaseID, status, currentDescription, currentNotes string
	var currentQuantity, currentMarkup, currentWeight int
	var currentUnitCost int64
	err = tx.QueryRow("SELECT pl.purchase_id,p.status,pl.description,pl.quantity_ordered,pl.unit_cost_cents,pl.markup_percent,pl.weight_grams,pl.notes FROM purchase_lines pl JOIN purchases p ON p.id=pl.purchase_id WHERE pl.id=?", lineID).Scan(&actualPurchaseID, &status, &currentDescription, &currentQuantity, &currentUnitCost, &currentMarkup, &currentWeight, &currentNotes)
	if errors.Is(err, sql.ErrNoRows) {
		return Purchase{}, notFound("Purchase line", lineID)
	}
	if err != nil {
		return Purchase{}, err
	}
	if actualPurchaseID != purchaseID {
		return Purchase{}, notFound("Purchase line", lineID)
	}
	if status != "draft" {
		return Purchase{}, appErr(http.StatusConflict, "PURCHASE_NOT_EDITABLE", "Only draft purchase orders can be edited")
	}
	if currentDescription == line.Description && currentQuantity == line.Quantity && currentUnitCost == line.UnitCostCents && currentMarkup == line.MarkupPercent && currentWeight == line.WeightGrams && currentNotes == line.Notes {
		value, err := getPurchase(tx, purchaseID)
		if err != nil {
			return Purchase{}, err
		}
		if err := tx.Commit(); err != nil {
			return Purchase{}, err
		}
		return value, nil
	}
	if _, err := tx.Exec(`UPDATE purchase_lines SET description=?,quantity_ordered=?,unit_cost_cents=?,markup_percent=?,weight_grams=?,notes=? WHERE id=?`, line.Description, line.Quantity, line.UnitCostCents, line.MarkupPercent, line.WeightGrams, line.Notes, lineID); err != nil {
		return Purchase{}, err
	}
	now := nowISO()
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_line_updated", lineID, `{}`); err != nil {
		return Purchase{}, err
	}
	value, err := getPurchase(tx, purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if err := tx.Commit(); err != nil {
		return Purchase{}, err
	}
	return value, nil
}

func (s *Service) DeletePurchaseLine(purchaseID, lineID string) (Purchase, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return Purchase{}, err
	}
	defer tx.Rollback()
	var actualPurchaseID, status string
	err = tx.QueryRow(`SELECT pl.purchase_id,p.status FROM purchase_lines pl JOIN purchases p ON p.id=pl.purchase_id WHERE pl.id=?`, lineID).Scan(&actualPurchaseID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return Purchase{}, notFound("Purchase line", lineID)
	}
	if err != nil {
		return Purchase{}, err
	}
	if actualPurchaseID != purchaseID {
		return Purchase{}, notFound("Purchase line", lineID)
	}
	if status != "draft" {
		return Purchase{}, appErr(http.StatusConflict, "PURCHASE_NOT_EDITABLE", "Only draft purchase orders can be edited")
	}
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM purchase_lines WHERE purchase_id=?", purchaseID).Scan(&count); err != nil {
		return Purchase{}, err
	}
	if count <= 1 {
		return Purchase{}, invalid("A purchase order must contain at least one line", map[string]string{"lines": "Add another line before removing this one"})
	}
	if _, err := tx.Exec("DELETE FROM purchase_lines WHERE id=?", lineID); err != nil {
		return Purchase{}, err
	}
	now := nowISO()
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_line_removed", lineID, `{}`); err != nil {
		return Purchase{}, err
	}
	value, err := getPurchase(tx, purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if err := tx.Commit(); err != nil {
		return Purchase{}, err
	}
	return value, nil
}
