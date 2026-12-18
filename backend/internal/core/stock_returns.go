package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
)

type SupplierReturn struct {
	ID                   string                `json:"id"`
	StockItemID          string                `json:"stockItemId"`
	StockItemDescription string                `json:"stockItemDescription"`
	SupplierID           string                `json:"supplierId"`
	SupplierName         string                `json:"supplierName"`
	SupplierInvoiceID    *string               `json:"supplierInvoiceId"`
	Quantity             int                   `json:"quantity"`
	ExpectedCreditCents  int64                 `json:"expectedCreditCents"`
	Reason               string                `json:"reason"`
	Status               string                `json:"status"`
	CreditNoteID         *string               `json:"creditNoteId"`
	CreditNoteNumber     *string               `json:"creditNoteNumber"`
	CreditAmountCents    int64                 `json:"creditAmountCents"`
	CreatedAt            string                `json:"createdAt"`
	UpdatedAt            string                `json:"updatedAt"`
	Events               []SupplierReturnEvent `json:"events"`
}

type SupplierReturnEvent struct {
	ID         string  `json:"id"`
	FromStatus *string `json:"fromStatus"`
	ToStatus   string  `json:"toStatus"`
	Note       string  `json:"note"`
	OccurredAt string  `json:"occurredAt"`
}

type SupplierReturnInput struct {
	StockItemID       string `json:"stockItemId"`
	SupplierInvoiceID string `json:"supplierInvoiceId"`
	Quantity          int    `json:"quantity"`
	Reason            string `json:"reason"`
	IdempotencyKey    string `json:"-"`
}

type SupplierReturnCreditInput struct {
	CreditNoteID string `json:"creditNoteId"`
	AmountCents  int64  `json:"amountCents"`
}

func (s *Service) CreateSupplierReturn(in SupplierReturnInput) (SupplierReturn, error) {
	in.StockItemID = strings.TrimSpace(in.StockItemID)
	in.SupplierInvoiceID = strings.TrimSpace(in.SupplierInvoiceID)
	in.Reason = strings.TrimSpace(in.Reason)
	key := strings.TrimSpace(in.IdempotencyKey)
	if in.StockItemID == "" || in.Quantity < 1 || in.Quantity > 1000000 || in.Reason == "" || len(in.Reason) > 1000 ||
		key == "" || key != in.IdempotencyKey || !validIdempotencyKey(key) {
		return SupplierReturn{}, invalid("A stock item, quantity, reason and valid Idempotency-Key are required", map[string]string{"stockItemId": "Required", "quantity": "Must be between 1 and 1,000,000", "reason": "Required; maximum 1,000 characters", "idempotencyKey": "Invalid"})
	}
	payload, err := json.Marshal(struct{ Input SupplierReturnInput }{in})
	if err != nil {
		return SupplierReturn{}, err
	}
	sum := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(sum[:])
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierReturn{}, err
	}
	defer tx.Rollback()
	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM stock_returns WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return SupplierReturn{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different supplier return")
		}
		value, err := getSupplierReturn(tx, existingID)
		if err != nil {
			return SupplierReturn{}, err
		}
		if err := tx.Commit(); err != nil {
			return SupplierReturn{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierReturn{}, err
	}
	var supplierID string
	var unitCost, freight int64
	var received, serialTracking int
	var purchaseID sql.NullString
	if err := tx.QueryRow(`SELECT t.supplier_id,i.unit_cost_cents,i.courier_allocated_cents,i.quantity_received,t.purchase_id,i.serial_tracking_enabled
		FROM stock_items i JOIN stock_intakes t ON t.id=i.intake_id WHERE i.id=? AND t.source='purchase'`, in.StockItemID).Scan(&supplierID, &unitCost, &freight, &received, &purchaseID, &serialTracking); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierReturn{}, invalid("Only purchased stock linked to a supplier can be returned", map[string]string{"stockItemId": "Not supplier-purchased stock"})
		}
		return SupplierReturn{}, err
	}
	if supplierID == "" {
		return SupplierReturn{}, invalid("The stock item has no linked supplier", map[string]string{"stockItemId": "Supplier link required"})
	}
	if in.SupplierInvoiceID != "" {
		var invoiceSupplier, invoicePurchase string
		if err := tx.QueryRow("SELECT supplier_id,purchase_id FROM supplier_invoices WHERE id=? AND status<>'voided'", in.SupplierInvoiceID).Scan(&invoiceSupplier, &invoicePurchase); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return SupplierReturn{}, notFound("Supplier invoice", in.SupplierInvoiceID)
			}
			return SupplierReturn{}, err
		}
		if invoiceSupplier != supplierID || (purchaseID.Valid && invoicePurchase != purchaseID.String) {
			return SupplierReturn{}, invalid("Supplier invoice must belong to the same supplier and purchase as the stock item", map[string]string{"supplierInvoiceId": "Supplier or purchase mismatch"})
		}
	}
	if unitCost > 0 && int64(in.Quantity) > math.MaxInt64/unitCost {
		return SupplierReturn{}, invalid("Return value exceeds supported range", map[string]string{"quantity": "Out of range"})
	}
	expected := unitCost * int64(in.Quantity)
	if received > 0 && freight > 0 {
		share, err := roundedRatio(freight, int64(in.Quantity), int64(received))
		if err != nil {
			return SupplierReturn{}, err
		}
		if expected > math.MaxInt64-share {
			return SupplierReturn{}, invalid("Return value exceeds supported range", map[string]string{"quantity": "Out of range"})
		}
		expected += share
	}
	now := nowISO()
	id := newID("sret")
	_, err = tx.Exec(`INSERT INTO stock_returns(id,stock_item_id,supplier_id,supplier_invoice_id,quantity,expected_credit_cents,reason,status,idempotency_key,request_fingerprint,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,'requested',?,?,?,?)`, id, in.StockItemID, supplierID, nullIfEmpty(in.SupplierInvoiceID), in.Quantity, expected, in.Reason, key, fingerprint, now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "insufficient unallocated stock") || strings.Contains(strings.ToLower(err.Error()), "serial") {
			return SupplierReturn{}, appErr(http.StatusConflict, "INSUFFICIENT_AVAILABLE_STOCK", "Return quantity exceeds available unallocated stock or serial-tracked units")
		}
		return SupplierReturn{}, err
	}
	if serialTracking != 0 {
		if err := reserveStockSerialsForSupplierReturn(tx, id, in.StockItemID, in.Quantity, now); err != nil {
			return SupplierReturn{}, err
		}
	}
	if _, err = tx.Exec("INSERT INTO stock_return_events(id,stock_return_id,from_status,to_status,note,occurred_at) VALUES(?,?,NULL,'requested',?,?)", newID("srete"), id, "Return requested: "+in.Reason, now); err != nil {
		return SupplierReturn{}, err
	}
	detail, _ := json.Marshal(map[string]any{"stockItemId": in.StockItemID, "supplierId": supplierID, "quantity": in.Quantity, "expectedCreditCents": expected})
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_return_requested", id, string(detail)); err != nil {
		return SupplierReturn{}, err
	}
	value, err := getSupplierReturn(tx, id)
	if err != nil {
		return SupplierReturn{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierReturn{}, err
	}
	return value, nil
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (s *Service) ListSupplierReturns() ([]SupplierReturn, error) {
	rows, err := s.DB.Query("SELECT id FROM stock_returns ORDER BY created_at DESC,rowid DESC")
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	out := make([]SupplierReturn, 0, len(ids))
	for _, id := range ids {
		value, err := getSupplierReturn(s.DB, id)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func setSupplierReturnStatusTx(tx *sql.Tx, id, status, note, now string) error {
	var current string
	if err := tx.QueryRow("SELECT status FROM stock_returns WHERE id=?", id).Scan(&current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("Supplier return", id)
		}
		return err
	}
	if current == status {
		return appErr(http.StatusConflict, "INVALID_RETURN_TRANSITION", "The supplier return is already in this status")
	}
	if status == "dispatched" {
		var dispatchStatus string
		if err := tx.QueryRow("SELECT status FROM stock_return_dispatches WHERE stock_return_id=?", id).Scan(&dispatchStatus); err != nil || dispatchStatus != "collected" && dispatchStatus != "in_transit" && dispatchStatus != "delivered" && dispatchStatus != "exception" {
			return appErr(http.StatusConflict, "COURIER_DISPATCH_REQUIRED", "Record courier collection before marking the supplier return dispatched")
		}
	}
	if status == "accepted" || status == "rejected" {
		var dispatchStatus string
		if err := tx.QueryRow("SELECT status FROM stock_return_dispatches WHERE stock_return_id=?", id).Scan(&dispatchStatus); err != nil || dispatchStatus != "delivered" {
			return appErr(http.StatusConflict, "RETURN_NOT_DELIVERED", "Supplier acceptance or rejection can only be recorded after courier delivery is confirmed")
		}
	}
	if status == "cancelled" {
		var dispatchStatus sql.NullString
		if err := tx.QueryRow("SELECT status FROM stock_return_dispatches WHERE stock_return_id=?", id).Scan(&dispatchStatus); err == nil && dispatchStatus.String == "booked" {
			return appErr(http.StatusConflict, "CANCEL_DISPATCH_FIRST", "Cancel the booked courier dispatch before cancelling this supplier return")
		}
	}
	result, err := tx.Exec("UPDATE stock_returns SET status=?,updated_at=? WHERE id=?", status, now, id)
	if err != nil {
		return appErr(http.StatusConflict, "INVALID_RETURN_TRANSITION", "The supplier return cannot move from "+current+" to "+status)
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return appErr(http.StatusConflict, "INVALID_RETURN_TRANSITION", "The supplier return status did not change")
	}
	if _, err := tx.Exec("INSERT INTO stock_return_events(id,stock_return_id,from_status,to_status,note,occurred_at) VALUES(?,?,?,?,?,?)", newID("srete"), id, current, status, note, now); err != nil {
		return err
	}
	if err := transitionSupplierReturnSerials(tx, id, status, now); err != nil {
		return err
	}
	detail, _ := json.Marshal(map[string]any{"fromStatus": current, "toStatus": status, "note": note})
	_, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_return_status_changed", id, string(detail))
	return err
}

func (s *Service) SetSupplierReturnStatus(id, status, note string) (SupplierReturn, error) {
	id = strings.TrimSpace(id)
	status = strings.TrimSpace(status)
	note = strings.TrimSpace(note)
	if id == "" || note == "" || len(note) > 1000 {
		return SupplierReturn{}, invalid("A return ID and note of 1-1,000 characters are required", map[string]string{"note": "Required"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierReturn{}, err
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRow("SELECT status FROM stock_returns WHERE id=?", id).Scan(&current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierReturn{}, notFound("Supplier return", id)
		}
		return SupplierReturn{}, err
	}
	if current == status {
		var previousNote string
		if err := tx.QueryRow("SELECT note FROM stock_return_events WHERE stock_return_id=? ORDER BY rowid DESC LIMIT 1", id).Scan(&previousNote); err == nil && previousNote == note {
			value, err := getSupplierReturn(tx, id)
			if err != nil {
				return SupplierReturn{}, err
			}
			if err := tx.Commit(); err != nil {
				return SupplierReturn{}, err
			}
			return value, nil
		}
		return SupplierReturn{}, appErr(http.StatusConflict, "INVALID_RETURN_TRANSITION", "The supplier return is already in this status with a different event note")
	}
	if err := setSupplierReturnStatusTx(tx, id, status, note, nowISO()); err != nil {
		return SupplierReturn{}, err
	}
	value, err := getSupplierReturn(tx, id)
	if err != nil {
		return SupplierReturn{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierReturn{}, err
	}
	return value, nil
}

func (s *Service) LinkSupplierReturnCreditNote(id string, in SupplierReturnCreditInput) (SupplierReturn, error) {
	id = strings.TrimSpace(id)
	in.CreditNoteID = strings.TrimSpace(in.CreditNoteID)
	if id == "" || in.CreditNoteID == "" || in.AmountCents <= 0 {
		return SupplierReturn{}, invalid("A return, credit note and positive amount are required", map[string]string{"creditNoteId": "Required", "amountCents": "Must be positive"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierReturn{}, err
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRow("SELECT status FROM stock_returns WHERE id=?", id).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierReturn{}, notFound("Supplier return", id)
		}
		return SupplierReturn{}, err
	}
	if status == "credited" {
		var linkedID string
		var linkedAmount int64
		if err := tx.QueryRow("SELECT supplier_credit_note_id,amount_cents FROM stock_return_credit_links WHERE stock_return_id=?", id).Scan(&linkedID, &linkedAmount); err == nil && linkedID == in.CreditNoteID && linkedAmount == in.AmountCents {
			value, err := getSupplierReturn(tx, id)
			if err != nil {
				return SupplierReturn{}, err
			}
			if err := tx.Commit(); err != nil {
				return SupplierReturn{}, err
			}
			return value, nil
		}
		return SupplierReturn{}, appErr(http.StatusConflict, "RETURN_CREDIT_MISMATCH", "A different credit note is already linked to this return")
	}
	if status != "accepted" {
		return SupplierReturn{}, appErr(http.StatusConflict, "RETURN_NOT_ACCEPTED", "A supplier credit can only be linked after the supplier accepts the return")
	}
	now := nowISO()
	if _, err := tx.Exec("INSERT INTO stock_return_credit_links(id,stock_return_id,supplier_credit_note_id,amount_cents,created_at) VALUES(?,?,?,?,?)", newID("sretcn"), id, in.CreditNoteID, in.AmountCents, now); err != nil {
		return SupplierReturn{}, appErr(http.StatusConflict, "RETURN_CREDIT_MISMATCH", "The credit note must belong to the same supplier/invoice and cannot exceed the return's expected credit; each credit note can be linked once")
	}
	if _, err := tx.Exec("UPDATE stock_returns SET status='credited',updated_at=? WHERE id=?", now, id); err != nil {
		return SupplierReturn{}, err
	}
	if _, err := tx.Exec("INSERT INTO stock_return_events(id,stock_return_id,from_status,to_status,note,occurred_at) VALUES(?,?,'accepted','credited',?,?)", newID("srete"), id, "Supplier credit note linked", now); err != nil {
		return SupplierReturn{}, err
	}
	detail, _ := json.Marshal(map[string]any{"creditNoteId": in.CreditNoteID, "amountCents": in.AmountCents})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_return_credit_linked", id, string(detail)); err != nil {
		return SupplierReturn{}, err
	}
	value, err := getSupplierReturn(tx, id)
	if err != nil {
		return SupplierReturn{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierReturn{}, err
	}
	return value, nil
}

func getSupplierReturn(q queryer, id string) (SupplierReturn, error) {
	var value SupplierReturn
	var invoiceID, creditID, creditNumber sql.NullString
	err := q.QueryRow(`SELECT r.id,r.stock_item_id,i.description,r.supplier_id,s.name,r.supplier_invoice_id,r.quantity,r.expected_credit_cents,r.reason,r.status,
		(SELECT l.supplier_credit_note_id FROM stock_return_credit_links l WHERE l.stock_return_id=r.id),
		(SELECT cn.credit_note_number FROM stock_return_credit_links l JOIN supplier_credit_notes cn ON cn.id=l.supplier_credit_note_id WHERE l.stock_return_id=r.id),
		COALESCE((SELECT l.amount_cents FROM stock_return_credit_links l WHERE l.stock_return_id=r.id),0),r.created_at,r.updated_at
		FROM stock_returns r JOIN stock_items i ON i.id=r.stock_item_id JOIN suppliers s ON s.id=r.supplier_id WHERE r.id=?`, id).Scan(
		&value.ID, &value.StockItemID, &value.StockItemDescription, &value.SupplierID, &value.SupplierName, &invoiceID, &value.Quantity, &value.ExpectedCreditCents, &value.Reason, &value.Status, &creditID, &creditNumber, &value.CreditAmountCents, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SupplierReturn{}, notFound("Supplier return", id)
	}
	if err != nil {
		return SupplierReturn{}, err
	}
	if invoiceID.Valid {
		v := invoiceID.String
		value.SupplierInvoiceID = &v
	}
	if creditID.Valid {
		v := creditID.String
		value.CreditNoteID = &v
	}
	if creditNumber.Valid {
		v := creditNumber.String
		value.CreditNoteNumber = &v
	}
	rows, err := q.Query("SELECT id,from_status,to_status,note,occurred_at FROM stock_return_events WHERE stock_return_id=? ORDER BY rowid", id)
	if err != nil {
		return SupplierReturn{}, err
	}
	defer rows.Close()
	value.Events = []SupplierReturnEvent{}
	for rows.Next() {
		var e SupplierReturnEvent
		var from sql.NullString
		if err := rows.Scan(&e.ID, &from, &e.ToStatus, &e.Note, &e.OccurredAt); err != nil {
			return SupplierReturn{}, err
		}
		if from.Valid {
			v := from.String
			e.FromStatus = &v
		}
		value.Events = append(value.Events, e)
	}
	return value, rows.Err()
}
