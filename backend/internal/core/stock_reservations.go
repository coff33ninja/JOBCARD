package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type StockReservationStatus string

const (
	StockReservationReserved  StockReservationStatus = "reserved"
	StockReservationConverted StockReservationStatus = "converted"
	StockReservationReleased  StockReservationStatus = "released"
	StockReservationExpired   StockReservationStatus = "expired"
)

type StockReservationInput struct {
	StockItemID    string `json:"stockItemId"`
	ClientID       string `json:"clientId"`
	JobCardID      string `json:"jobCardId,omitempty"`
	Quantity       int    `json:"quantity"`
	Reason         string `json:"reason"`
	ExpiresAt      string `json:"expiresAt,omitempty"`
	IdempotencyKey string `json:"-"`
}

type StockReservationEvent struct {
	ID         string                  `json:"id"`
	FromStatus *StockReservationStatus `json:"fromStatus"`
	ToStatus   StockReservationStatus  `json:"toStatus"`
	Note       string                  `json:"note"`
	OccurredAt string                  `json:"occurredAt"`
}

type StockReservation struct {
	ID              string                  `json:"id"`
	StockItemID     string                  `json:"stockItemId"`
	ItemDescription string                  `json:"itemDescription"`
	ClientID        string                  `json:"clientId"`
	ClientName      string                  `json:"clientName"`
	JobCardID       *string                 `json:"jobCardId"`
	JobCardNumber   *string                 `json:"jobCardNumber"`
	Quantity        int                     `json:"quantity"`
	Reason          string                  `json:"reason"`
	ExpiresAt       *string                 `json:"expiresAt"`
	Status          StockReservationStatus  `json:"status"`
	AllocationID    *string                 `json:"allocationId"`
	CreatedAt       string                  `json:"createdAt"`
	UpdatedAt       string                  `json:"updatedAt"`
	Events          []StockReservationEvent `json:"events"`
}

type StockReservationConversionResult struct {
	Reservation StockReservation      `json:"reservation"`
	Allocation  StockAllocationResult `json:"allocation"`
}

func (s *Service) CreateStockReservation(in StockReservationInput) (StockReservation, error) {
	in.StockItemID = strings.TrimSpace(in.StockItemID)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.JobCardID = strings.TrimSpace(in.JobCardID)
	in.Reason = strings.TrimSpace(in.Reason)
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != key || in.StockItemID == "" || in.ClientID == "" || in.Quantity < 1 || in.Quantity > 1000000 ||
		in.Reason == "" || len(in.Reason) > 300 || key == "" || key != in.IdempotencyKey || !validIdempotencyKey(key) {
		return StockReservation{}, invalid("A stock item, client, positive quantity, reason and valid Idempotency-Key are required", map[string]string{"stockItemId": "Required", "clientId": "Required", "quantity": "Must be between 1 and 1,000,000", "reason": "Required; maximum 300 characters", "idempotencyKey": "Invalid"})
	}
	if in.ExpiresAt != "" {
		expires, err := time.Parse(time.RFC3339, in.ExpiresAt)
		if err != nil || !expires.After(time.Now()) {
			return StockReservation{}, invalid("Reservation expiry must be a future RFC3339 timestamp", map[string]string{"expiresAt": "Must be a future date and time"})
		}
		in.ExpiresAt = expires.UTC().Format(time.RFC3339)
	}
	payload, err := json.Marshal(struct{ Input StockReservationInput }{in})
	if err != nil {
		return StockReservation{}, err
	}
	sum := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(sum[:])
	tx, err := s.DB.Begin()
	if err != nil {
		return StockReservation{}, err
	}
	defer tx.Rollback()
	if err := expireDueStockReservations(tx); err != nil {
		return StockReservation{}, err
	}
	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM stock_reservations WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return StockReservation{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different stock reservation")
		}
		value, err := getStockReservation(tx, existingID)
		if err != nil {
			return StockReservation{}, err
		}
		if err := tx.Commit(); err != nil {
			return StockReservation{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return StockReservation{}, err
	}
	if _, err := getActiveClient(tx, in.ClientID); err != nil {
		return StockReservation{}, err
	}
	var itemExists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM stock_items WHERE id=?", in.StockItemID).Scan(&itemExists); err != nil {
		return StockReservation{}, err
	}
	if itemExists != 1 {
		return StockReservation{}, notFound("Stock item", in.StockItemID)
	}
	if in.JobCardID != "" {
		var validJob int
		if err := tx.QueryRow("SELECT COUNT(*) FROM documents WHERE id=? AND type='jobcard' AND client_id=?", in.JobCardID, in.ClientID).Scan(&validJob); err != nil {
			return StockReservation{}, err
		}
		if validJob != 1 {
			return StockReservation{}, invalid("Job card must belong to the selected client", map[string]string{"jobCardId": "Invalid job card or client mismatch"})
		}
	}
	now := nowISO()
	id := newID("stock-reservation")
	_, err = tx.Exec(`INSERT INTO stock_reservations(id,stock_item_id,client_id,job_card_id,quantity,reason,expires_at,status,idempotency_key,request_fingerprint,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,'reserved',?,?,?,?)`, id, in.StockItemID, in.ClientID, nullIfEmpty(in.JobCardID), in.Quantity, in.Reason, nullIfEmpty(in.ExpiresAt), key, fingerprint, now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "insufficient available stock") {
			return StockReservation{}, appErr(http.StatusConflict, "INSUFFICIENT_AVAILABLE_STOCK", "Reservation quantity exceeds unallocated stock")
		}
		return StockReservation{}, err
	}
	if _, err := tx.Exec("INSERT INTO stock_reservation_events(id,reservation_id,from_status,to_status,note,occurred_at) VALUES(?, ?,NULL,'reserved',?,?)", newID("srese"), id, "Reserved for "+in.Reason, now); err != nil {
		return StockReservation{}, err
	}
	detail, _ := json.Marshal(map[string]any{"stockItemId": in.StockItemID, "clientId": in.ClientID, "jobCardId": in.JobCardID, "quantity": in.Quantity, "expiresAt": in.ExpiresAt})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "stock_reserved", id, string(detail)); err != nil {
		return StockReservation{}, err
	}
	value, err := getStockReservation(tx, id)
	if err != nil {
		return StockReservation{}, err
	}
	if err := tx.Commit(); err != nil {
		return StockReservation{}, err
	}
	return value, nil
}

func expireDueStockReservations(tx *sql.Tx) error {
	rows, err := tx.Query("SELECT id FROM stock_reservations WHERE status='reserved' AND expires_at IS NOT NULL AND datetime(expires_at)<=datetime('now') ORDER BY created_at")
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
		now := nowISO()
		if _, err := tx.Exec("UPDATE stock_reservations SET status='expired',updated_at=? WHERE id=? AND status='reserved'", now, id); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO stock_reservation_events(id,reservation_id,from_status,to_status,note,occurred_at) VALUES(?,?,'reserved','expired','Reservation expiry reached',?)", newID("srese"), id, now); err != nil {
			return err
		}
		detail, _ := json.Marshal(map[string]string{"reason": "expires_at reached"})
		if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "system", "stock_reservation_expired", id, string(detail)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ListStockReservations() ([]StockReservation, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	if err := expireDueStockReservations(tx); err != nil {
		tx.Rollback()
		return nil, err
	}
	rows, err := tx.Query("SELECT id FROM stock_reservations ORDER BY created_at DESC,rowid DESC")
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			tx.Rollback()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		tx.Rollback()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		tx.Rollback()
		return nil, err
	}
	out := make([]StockReservation, 0, len(ids))
	for _, id := range ids {
		value, err := getStockReservation(tx, id)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		out = append(out, value)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func getStockReservation(q queryer, id string) (StockReservation, error) {
	var value StockReservation
	var jobCardID, jobCardNumber, expires, allocation sql.NullString
	err := q.QueryRow(`SELECT r.id,r.stock_item_id,i.description,r.client_id,c.name,r.job_card_id,d.number,r.quantity,r.reason,r.expires_at,r.status,
		(SELECT a.id FROM stock_allocations a WHERE a.reservation_id=r.id),r.created_at,r.updated_at
		FROM stock_reservations r JOIN stock_items i ON i.id=r.stock_item_id JOIN clients c ON c.id=r.client_id
		LEFT JOIN documents d ON d.id=r.job_card_id WHERE r.id=?`, id).Scan(&value.ID, &value.StockItemID, &value.ItemDescription, &value.ClientID, &value.ClientName, &jobCardID, &jobCardNumber, &value.Quantity, &value.Reason, &expires, &value.Status, &allocation, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return StockReservation{}, notFound("Stock reservation", id)
	}
	if err != nil {
		return StockReservation{}, err
	}
	if jobCardID.Valid {
		v := jobCardID.String
		value.JobCardID = &v
	}
	if jobCardNumber.Valid {
		v := jobCardNumber.String
		value.JobCardNumber = &v
	}
	if expires.Valid {
		v := expires.String
		value.ExpiresAt = &v
	}
	if allocation.Valid {
		v := allocation.String
		value.AllocationID = &v
	}
	rows, err := q.Query("SELECT id,from_status,to_status,note,occurred_at FROM stock_reservation_events WHERE reservation_id=? ORDER BY rowid", id)
	if err != nil {
		return StockReservation{}, err
	}
	defer rows.Close()
	value.Events = []StockReservationEvent{}
	for rows.Next() {
		var event StockReservationEvent
		var from sql.NullString
		if err := rows.Scan(&event.ID, &from, &event.ToStatus, &event.Note, &event.OccurredAt); err != nil {
			return StockReservation{}, err
		}
		if from.Valid {
			v := StockReservationStatus(from.String)
			event.FromStatus = &v
		}
		value.Events = append(value.Events, event)
	}
	return value, rows.Err()
}

func (s *Service) SetStockReservationStatus(id string, status StockReservationStatus, note string) (StockReservation, error) {
	id = strings.TrimSpace(id)
	note = strings.TrimSpace(note)
	if id == "" || note == "" || len(note) > 1000 {
		return StockReservation{}, invalid("A reservation ID and note of 1-1,000 characters are required", map[string]string{"note": "Required"})
	}
	if status != StockReservationReleased {
		return StockReservation{}, invalid("Only release is available as a manual reservation status change", map[string]string{"status": "Must be released"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return StockReservation{}, err
	}
	defer tx.Rollback()
	if err := expireDueStockReservations(tx); err != nil {
		return StockReservation{}, err
	}
	var current string
	if err := tx.QueryRow("SELECT status FROM stock_reservations WHERE id=?", id).Scan(&current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return StockReservation{}, notFound("Stock reservation", id)
		}
		return StockReservation{}, err
	}
	if current == "released" {
		var lastNote string
		if err := tx.QueryRow("SELECT note FROM stock_reservation_events WHERE reservation_id=? ORDER BY rowid DESC LIMIT 1", id).Scan(&lastNote); err == nil && lastNote == note {
			value, err := getStockReservation(tx, id)
			if err != nil {
				return StockReservation{}, err
			}
			if err := tx.Commit(); err != nil {
				return StockReservation{}, err
			}
			return value, nil
		}
		return StockReservation{}, appErr(http.StatusConflict, "RESERVATION_NOT_ACTIVE", "Reservation has already been released")
	}
	if current != "reserved" {
		if current == "expired" {
			value, err := getStockReservation(tx, id)
			if err != nil {
				return StockReservation{}, err
			}
			if err := tx.Commit(); err != nil {
				return StockReservation{}, err
			}
			return value, appErr(http.StatusConflict, "RESERVATION_NOT_ACTIVE", "Reservation has expired")
		}
		return StockReservation{}, appErr(http.StatusConflict, "RESERVATION_NOT_ACTIVE", "Only an active reservation can be released")
	}
	now := nowISO()
	if _, err := tx.Exec("UPDATE stock_reservations SET status='released',updated_at=? WHERE id=? AND status='reserved'", now, id); err != nil {
		return StockReservation{}, err
	}
	if _, err := tx.Exec("INSERT INTO stock_reservation_events(id,reservation_id,from_status,to_status,note,occurred_at) VALUES(?,?,'reserved','released',?,?)", newID("srese"), id, note, now); err != nil {
		return StockReservation{}, err
	}
	detail, _ := json.Marshal(map[string]string{"note": note})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "stock_reservation_released", id, string(detail)); err != nil {
		return StockReservation{}, err
	}
	value, err := getStockReservation(tx, id)
	if err != nil {
		return StockReservation{}, err
	}
	if err := tx.Commit(); err != nil {
		return StockReservation{}, err
	}
	return value, nil
}

func (s *Service) ConvertStockReservation(id, key string) (StockReservationConversionResult, error) {
	id = strings.TrimSpace(id)
	rawKey := key
	key = strings.TrimSpace(key)
	if id == "" {
		return StockReservationConversionResult{}, invalid("Reservation ID is required", map[string]string{"id": "Required"})
	}
	if rawKey != key || key == "" || !validIdempotencyKey(key) {
		return StockReservationConversionResult{}, invalid("A valid Idempotency-Key is required", map[string]string{"idempotencyKey": "Invalid"})
	}
	reservation, err := getStockReservation(s.DB, id)
	if err != nil {
		return StockReservationConversionResult{}, err
	}
	allocation, err := s.allocateStockWithIdempotency(reservation.StockItemID, reservation.ClientID, reservation.Quantity, key, id)
	if err != nil {
		return StockReservationConversionResult{}, err
	}
	updated, err := getStockReservation(s.DB, id)
	if err != nil {
		return StockReservationConversionResult{}, err
	}
	return StockReservationConversionResult{Reservation: updated, Allocation: allocation}, nil
}
