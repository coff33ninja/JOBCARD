package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type StockSerialStatus string
type StockWarrantyStatus string
type StockSerialEventType string

const (
	StockSerialAvailable      StockSerialStatus   = "available"
	StockSerialAllocated      StockSerialStatus   = "allocated"
	StockSerialReturnReserved StockSerialStatus   = "return_reserved"
	StockSerialReturned       StockSerialStatus   = "returned"
	StockWarrantyNone         StockWarrantyStatus = "none"
	StockWarrantyOpen         StockWarrantyStatus = "open"
	StockWarrantyInRepair     StockWarrantyStatus = "in_repair"
	StockWarrantyRepaired     StockWarrantyStatus = "repaired"
	StockWarrantyReplaced     StockWarrantyStatus = "replaced"
	StockWarrantyFailed       StockWarrantyStatus = "failed"
	StockWarrantyClosed       StockWarrantyStatus = "closed"
)

type StockSerialEvent struct {
	ID                 string               `json:"id"`
	EventType          StockSerialEventType `json:"eventType"`
	FromStatus         *StockSerialStatus   `json:"fromStatus"`
	ToStatus           StockSerialStatus    `json:"toStatus"`
	FromWarrantyStatus *StockWarrantyStatus `json:"fromWarrantyStatus"`
	ToWarrantyStatus   StockWarrantyStatus  `json:"toWarrantyStatus"`
	Note               string               `json:"note"`
	RelatedSerialID    *string              `json:"relatedSerialId"`
	OccurredAt         string               `json:"occurredAt"`
}

type StockSerial struct {
	ID              string              `json:"id"`
	StockItemID     string              `json:"stockItemId"`
	ItemDescription string              `json:"itemDescription"`
	SerialNumber    string              `json:"serialNumber"`
	Status          StockSerialStatus   `json:"status"`
	AllocationID    *string             `json:"allocationId"`
	WarrantyStart   *string             `json:"warrantyStart"`
	WarrantyEnd     *string             `json:"warrantyEnd"`
	WarrantyTerms   string              `json:"warrantyTerms"`
	WarrantyStatus  StockWarrantyStatus `json:"warrantyStatus"`
	CreatedAt       string              `json:"createdAt"`
	UpdatedAt       string              `json:"updatedAt"`
	Events          []StockSerialEvent  `json:"events"`
}

type StockSerialEventInput struct {
	EventType       StockSerialEventType `json:"eventType"`
	Note            string               `json:"note"`
	RelatedSerialID string               `json:"relatedSerialId,omitempty"`
	IdempotencyKey  string               `json:"-"`
}

func (s *Service) ListStockSerials() ([]StockSerial, error) {
	rows, err := s.DB.Query("SELECT id FROM stock_serials ORDER BY created_at DESC,serial_number")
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
	out := make([]StockSerial, 0, len(ids))
	for _, id := range ids {
		value, err := getStockSerial(s.DB, id)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func getStockSerial(q queryer, id string) (StockSerial, error) {
	var value StockSerial
	var allocation, warrantyStart, warrantyEnd sql.NullString
	err := q.QueryRow(`SELECT s.id,s.stock_item_id,i.description,s.serial_number,s.status,s.allocation_id,s.warranty_start,s.warranty_end,s.warranty_terms,s.warranty_status,s.created_at,s.updated_at
		FROM stock_serials s JOIN stock_items i ON i.id=s.stock_item_id WHERE s.id=?`, id).Scan(
		&value.ID, &value.StockItemID, &value.ItemDescription, &value.SerialNumber, &value.Status, &allocation, &warrantyStart, &warrantyEnd, &value.WarrantyTerms, &value.WarrantyStatus, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return StockSerial{}, notFound("Stock serial", id)
	}
	if err != nil {
		return StockSerial{}, err
	}
	if allocation.Valid {
		v := allocation.String
		value.AllocationID = &v
	}
	if warrantyStart.Valid {
		v := warrantyStart.String
		value.WarrantyStart = &v
	}
	if warrantyEnd.Valid {
		v := warrantyEnd.String
		value.WarrantyEnd = &v
	}
	rows, err := q.Query("SELECT id,event_type,from_status,to_status,from_warranty_status,to_warranty_status,note,related_serial_id,occurred_at FROM stock_serial_events WHERE serial_id=? ORDER BY rowid", id)
	if err != nil {
		return StockSerial{}, err
	}
	defer rows.Close()
	value.Events = []StockSerialEvent{}
	for rows.Next() {
		var event StockSerialEvent
		var fromStatus, fromWarranty, related sql.NullString
		if err := rows.Scan(&event.ID, &event.EventType, &fromStatus, &event.ToStatus, &fromWarranty, &event.ToWarrantyStatus, &event.Note, &related, &event.OccurredAt); err != nil {
			return StockSerial{}, err
		}
		if fromStatus.Valid {
			v := StockSerialStatus(fromStatus.String)
			event.FromStatus = &v
		}
		if fromWarranty.Valid {
			v := StockWarrantyStatus(fromWarranty.String)
			event.FromWarrantyStatus = &v
		}
		if related.Valid {
			v := related.String
			event.RelatedSerialID = &v
		}
		value.Events = append(value.Events, event)
	}
	return value, rows.Err()
}

func (s *Service) RecordStockSerialEvent(id string, in StockSerialEventInput) (StockSerial, error) {
	id = strings.TrimSpace(id)
	in.Note = strings.TrimSpace(in.Note)
	in.RelatedSerialID = strings.TrimSpace(in.RelatedSerialID)
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if id == "" || in.Note == "" || len(in.Note) > 1000 || rawKey != key || !validIdempotencyKey(key) {
		return StockSerial{}, invalid("A serial ID, event note and valid Idempotency-Key are required", map[string]string{"note": "Required", "idempotencyKey": "Invalid"})
	}
	encoded, err := json.Marshal(struct {
		SerialID        string               `json:"serialId"`
		EventType       StockSerialEventType `json:"eventType"`
		Note            string               `json:"note"`
		RelatedSerialID string               `json:"relatedSerialId,omitempty"`
	}{id, in.EventType, in.Note, in.RelatedSerialID})
	if err != nil {
		return StockSerial{}, err
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])
	tx, err := s.DB.Begin()
	if err != nil {
		return StockSerial{}, err
	}
	defer tx.Rollback()
	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM stock_serial_events WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return StockSerial{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different serial event")
		}
		value, err := getStockSerial(tx, id)
		if err != nil {
			return StockSerial{}, err
		}
		if err := tx.Commit(); err != nil {
			return StockSerial{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return StockSerial{}, err
	}
	var currentStock StockSerialStatus
	var currentWarranty StockWarrantyStatus
	if err := tx.QueryRow("SELECT status,warranty_status FROM stock_serials WHERE id=?", id).Scan(&currentStock, &currentWarranty); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return StockSerial{}, notFound("Stock serial", id)
		}
		return StockSerial{}, err
	}
	next := currentWarranty
	switch in.EventType {
	case "warranty_claim_opened":
		if currentWarranty != "none" && currentWarranty != "repaired" {
			return StockSerial{}, appErr(http.StatusConflict, "INVALID_WARRANTY_TRANSITION", "A warranty claim can only be opened from none or repaired")
		}
		next = "open"
	case "repair_sent":
		if currentWarranty != "open" && currentWarranty != "failed" {
			return StockSerial{}, appErr(http.StatusConflict, "INVALID_WARRANTY_TRANSITION", "Only an open or failed warranty case can be sent for repair")
		}
		next = "in_repair"
	case "repair_returned":
		if currentWarranty != "in_repair" {
			return StockSerial{}, appErr(http.StatusConflict, "INVALID_WARRANTY_TRANSITION", "Serial is not currently in repair")
		}
		next = "repaired"
	case "replacement_received":
		if currentWarranty != "open" && currentWarranty != "failed" && currentWarranty != "in_repair" {
			return StockSerial{}, appErr(http.StatusConflict, "INVALID_WARRANTY_TRANSITION", "Replacement requires an open warranty or repair case")
		}
		next = "replaced"
	case "failed":
		if currentWarranty != "open" && currentWarranty != "in_repair" {
			return StockSerial{}, appErr(http.StatusConflict, "INVALID_WARRANTY_TRANSITION", "A serial can only be marked failed from an open warranty or repair case")
		}
		next = "failed"
	case "warranty_closed":
		if currentWarranty != "open" && currentWarranty != "repaired" && currentWarranty != "replaced" && currentWarranty != "failed" {
			return StockSerial{}, appErr(http.StatusConflict, "INVALID_WARRANTY_TRANSITION", "Warranty case cannot be closed from its current state")
		}
		next = "closed"
	case "note":
		next = currentWarranty
	default:
		return StockSerial{}, invalid("Unsupported serial event type", map[string]string{"eventType": "Invalid event type"})
	}
	now := nowISO()
	if _, err := tx.Exec(`INSERT INTO stock_serial_events(id,serial_id,event_type,from_status,to_status,from_warranty_status,to_warranty_status,note,related_serial_id,occurred_at,idempotency_key,request_fingerprint)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, newID("serial-event"), id, in.EventType, currentStock, currentStock, currentWarranty, next, in.Note, nullIfEmpty(in.RelatedSerialID), now, key, fingerprint); err != nil {
		return StockSerial{}, err
	}
	if next != currentWarranty {
		if _, err := tx.Exec("UPDATE stock_serials SET warranty_status=?,updated_at=? WHERE id=?", next, now, id); err != nil {
			return StockSerial{}, err
		}
	}
	detail, _ := json.Marshal(map[string]any{"eventType": in.EventType, "fromWarrantyStatus": currentWarranty, "toWarrantyStatus": next, "relatedSerialId": in.RelatedSerialID})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "stock_serial_event_recorded", id, string(detail)); err != nil {
		return StockSerial{}, err
	}
	value, err := getStockSerial(tx, id)
	if err != nil {
		return StockSerial{}, err
	}
	if err := tx.Commit(); err != nil {
		return StockSerial{}, err
	}
	return value, nil
}

func allocateStockSerials(tx *sql.Tx, itemID, allocationID string, quantity int, now string) error {
	rows, err := tx.Query("SELECT id FROM stock_serials WHERE stock_item_id=? AND status='available' AND warranty_status NOT IN ('open','in_repair','failed','replaced') ORDER BY created_at,serial_number LIMIT ?", itemID, quantity)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(ids) != quantity {
		return appErr(http.StatusConflict, "INSUFFICIENT_SERIALS", "Not enough available serial-tracked units to fulfil this allocation")
	}
	for _, id := range ids {
		if _, err := tx.Exec(`INSERT INTO stock_serial_events(id,serial_id,event_type,from_status,to_status,from_warranty_status,to_warranty_status,note,occurred_at)
			SELECT ?,id,'allocated','available','allocated',warranty_status,warranty_status,'Allocated to client invoice',? FROM stock_serials WHERE id=?`, newID("serial-event"), now, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE stock_serials SET status='allocated',allocation_id=?,updated_at=? WHERE id=? AND status='available'", allocationID, now, id); err != nil {
			return err
		}
	}
	return nil
}

func releaseStockSerialsForAllocation(tx *sql.Tx, allocationID, now string) error {
	rows, err := tx.Query("SELECT id FROM stock_serials WHERE allocation_id=? AND status='allocated' ORDER BY serial_number", allocationID)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`INSERT INTO stock_serial_events(id,serial_id,event_type,from_status,to_status,from_warranty_status,to_warranty_status,note,occurred_at)
			SELECT ?,id,'allocation_reversed','allocated','available',warranty_status,warranty_status,'Stock allocation reversed',? FROM stock_serials WHERE id=?`, newID("serial-event"), now, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE stock_serials SET status='available',allocation_id=NULL,updated_at=? WHERE id=? AND status='allocated'", now, id); err != nil {
			return err
		}
	}
	return nil
}

func reserveStockSerialsForSupplierReturn(tx *sql.Tx, returnID, itemID string, quantity int, now string) error {
	rows, err := tx.Query("SELECT id FROM stock_serials WHERE stock_item_id=? AND status='available' ORDER BY created_at,serial_number LIMIT ?", itemID, quantity)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(ids) != quantity {
		return appErr(http.StatusConflict, "INSUFFICIENT_SERIALS", "Not enough available serials to return this quantity")
	}
	for _, id := range ids {
		if _, err := tx.Exec("INSERT INTO stock_return_serials(stock_return_id,serial_id,created_at) VALUES(?,?,?)", returnID, id, now); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO stock_serial_events(id,serial_id,event_type,from_status,to_status,from_warranty_status,to_warranty_status,note,occurred_at)
			SELECT ?,id,'supplier_return_reserved','available','return_reserved',warranty_status,warranty_status,'Reserved for supplier return',? FROM stock_serials WHERE id=?`, newID("serial-event"), now, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE stock_serials SET status='return_reserved',updated_at=? WHERE id=? AND status='available'", now, id); err != nil {
			return err
		}
	}
	return nil
}

func transitionSupplierReturnSerials(tx *sql.Tx, returnID, status, now string) error {
	target, eventType := "", ""
	switch status {
	case "dispatched":
		target, eventType = "returned", "supplier_return_dispatched"
	case "cancelled":
		target, eventType = "available", "supplier_return_cancelled"
	case "rejected":
		target, eventType = "available", "supplier_return_rejected"
	default:
		return nil
	}
	rows, err := tx.Query("SELECT s.id,s.status FROM stock_serials s JOIN stock_return_serials rs ON rs.serial_id=s.id WHERE rs.stock_return_id=? ORDER BY s.serial_number", returnID)
	if err != nil {
		return err
	}
	type serialState struct {
		id     string
		status StockSerialStatus
	}
	serials := []serialState{}
	for rows.Next() {
		var v serialState
		if err := rows.Scan(&v.id, &v.status); err != nil {
			rows.Close()
			return err
		}
		serials = append(serials, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, serial := range serials {
		if _, err := tx.Exec(`INSERT INTO stock_serial_events(id,serial_id,event_type,from_status,to_status,from_warranty_status,to_warranty_status,note,occurred_at)
			SELECT ?,id,?,?,?,warranty_status,warranty_status,?,? FROM stock_serials WHERE id=?`, newID("serial-event"), eventType, serial.status, target, "Supplier return "+status, now, serial.id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE stock_serials SET status=?,updated_at=? WHERE id=?", target, now, serial.id); err != nil {
			return err
		}
	}
	return nil
}
