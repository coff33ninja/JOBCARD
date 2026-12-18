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

type SupplierReturnDispatchStatus string

const (
	SupplierReturnDispatchBooked    SupplierReturnDispatchStatus = "booked"
	SupplierReturnDispatchCollected SupplierReturnDispatchStatus = "collected"
	SupplierReturnDispatchInTransit SupplierReturnDispatchStatus = "in_transit"
	SupplierReturnDispatchDelivered SupplierReturnDispatchStatus = "delivered"
	SupplierReturnDispatchException SupplierReturnDispatchStatus = "exception"
	SupplierReturnDispatchCancelled SupplierReturnDispatchStatus = "cancelled"
)

type SupplierReturnDispatchEvent struct {
	ID         string                        `json:"id"`
	FromStatus *SupplierReturnDispatchStatus `json:"fromStatus"`
	ToStatus   SupplierReturnDispatchStatus  `json:"toStatus"`
	Note       string                        `json:"note"`
	OccurredAt string                        `json:"occurredAt"`
}

type SupplierReturnDispatchProof struct {
	ID               string `json:"id"`
	DispatchID       string `json:"dispatchId"`
	ProofType        string `json:"proofType"`
	OriginalFilename string `json:"originalFilename"`
	StoragePath      string `json:"-"`
	MimeType         string `json:"mimeType"`
	SizeBytes        int64  `json:"sizeBytes"`
	SHA256           string `json:"sha256"`
	UploadedAt       string `json:"uploadedAt"`
}

type SupplierReturnDispatch struct {
	ID                 string                        `json:"id"`
	SupplierReturnID   string                        `json:"supplierReturnId"`
	CourierID          string                        `json:"courierId"`
	CourierName        string                        `json:"courierName"`
	CourierServiceID   *string                       `json:"courierServiceId"`
	CourierServiceName *string                       `json:"courierServiceName"`
	Waybill            string                        `json:"waybill"`
	Status             SupplierReturnDispatchStatus  `json:"status"`
	BookedAt           string                        `json:"bookedAt"`
	DispatchedAt       *string                       `json:"dispatchedAt"`
	ExpectedDeliveryAt *string                       `json:"expectedDeliveryAt"`
	DeliveredAt        *string                       `json:"deliveredAt"`
	Notes              string                        `json:"notes"`
	CreatedAt          string                        `json:"createdAt"`
	UpdatedAt          string                        `json:"updatedAt"`
	Events             []SupplierReturnDispatchEvent `json:"events"`
	Proofs             []SupplierReturnDispatchProof `json:"proofs"`
}

type SupplierReturnDispatchInput struct {
	CourierID          string `json:"courierId"`
	CourierServiceID   string `json:"courierServiceId,omitempty"`
	Waybill            string `json:"waybill"`
	ExpectedDeliveryAt string `json:"expectedDeliveryAt,omitempty"`
	Notes              string `json:"notes,omitempty"`
	IdempotencyKey     string `json:"-"`
}

func (s *Service) CreateSupplierReturnDispatch(returnID string, in SupplierReturnDispatchInput) (SupplierReturnDispatch, error) {
	returnID = strings.TrimSpace(returnID)
	in.CourierID = strings.TrimSpace(in.CourierID)
	in.CourierServiceID = strings.TrimSpace(in.CourierServiceID)
	in.Waybill = strings.TrimSpace(in.Waybill)
	in.ExpectedDeliveryAt = strings.TrimSpace(in.ExpectedDeliveryAt)
	in.Notes = strings.TrimSpace(in.Notes)
	key := strings.TrimSpace(in.IdempotencyKey)
	if returnID == "" || in.CourierID == "" || in.Waybill == "" || len(in.Waybill) > 160 || len(in.Notes) > 1000 || key == "" || key != in.IdempotencyKey || !validIdempotencyKey(key) {
		return SupplierReturnDispatch{}, invalid("A return, active courier, waybill and valid Idempotency-Key are required", map[string]string{"courierId": "Required", "waybill": "Required; maximum 160 characters", "idempotencyKey": "Invalid"})
	}
	if in.ExpectedDeliveryAt != "" {
		parsed, err := time.Parse(time.RFC3339, in.ExpectedDeliveryAt)
		if err != nil {
			return SupplierReturnDispatch{}, invalid("Expected delivery must be an RFC3339 timestamp", map[string]string{"expectedDeliveryAt": "Invalid timestamp"})
		}
		in.ExpectedDeliveryAt = parsed.UTC().Format(time.RFC3339)
	}
	encoded, err := json.Marshal(struct {
		ReturnID string                      `json:"returnId"`
		Input    SupplierReturnDispatchInput `json:"input"`
	}{returnID, in})
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	defer tx.Rollback()
	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM stock_return_dispatches WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return SupplierReturnDispatch{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different courier dispatch")
		}
		value, err := getSupplierReturnDispatch(tx, existingID)
		if err != nil {
			return SupplierReturnDispatch{}, err
		}
		if err := tx.Commit(); err != nil {
			return SupplierReturnDispatch{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierReturnDispatch{}, err
	}
	var returnStatus string
	if err := tx.QueryRow("SELECT status FROM stock_returns WHERE id=?", returnID).Scan(&returnStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierReturnDispatch{}, notFound("Supplier return", returnID)
		}
		return SupplierReturnDispatch{}, err
	}
	if returnStatus != "approved" {
		return SupplierReturnDispatch{}, appErr(http.StatusConflict, "RETURN_NOT_APPROVED", "Approve the supplier return before booking a courier dispatch")
	}
	var existingForReturn string
	if err := tx.QueryRow("SELECT id FROM stock_return_dispatches WHERE stock_return_id=?", returnID).Scan(&existingForReturn); err == nil {
		return SupplierReturnDispatch{}, appErr(http.StatusConflict, "DISPATCH_ALREADY_EXISTS", "A courier dispatch already exists for this supplier return")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return SupplierReturnDispatch{}, err
	}
	var courierActive int
	if err := tx.QueryRow("SELECT COUNT(*) FROM couriers WHERE id=? AND archived_at IS NULL", in.CourierID).Scan(&courierActive); err != nil {
		return SupplierReturnDispatch{}, err
	}
	if courierActive != 1 {
		return SupplierReturnDispatch{}, invalid("Choose an active courier", map[string]string{"courierId": "Unknown or archived courier"})
	}
	if in.CourierServiceID != "" {
		var serviceActive int
		if err := tx.QueryRow("SELECT COUNT(*) FROM courier_services WHERE id=? AND courier_id=? AND archived_at IS NULL", in.CourierServiceID, in.CourierID).Scan(&serviceActive); err != nil {
			return SupplierReturnDispatch{}, err
		}
		if serviceActive != 1 {
			return SupplierReturnDispatch{}, invalid("Courier service must belong to the selected active courier", map[string]string{"courierServiceId": "Courier/service mismatch"})
		}
	}
	var duplicateWaybill string
	if err := tx.QueryRow("SELECT id FROM stock_return_dispatches WHERE courier_id=? AND waybill=?", in.CourierID, in.Waybill).Scan(&duplicateWaybill); err == nil {
		return SupplierReturnDispatch{}, appErr(http.StatusConflict, "WAYBILL_ALREADY_USED", "This waybill is already assigned to another supplier return")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return SupplierReturnDispatch{}, err
	}
	now := nowISO()
	id := newID("sret-dispatch")
	_, err = tx.Exec(`INSERT INTO stock_return_dispatches(id,stock_return_id,courier_id,courier_service_id,waybill,status,booked_at,expected_delivery_at,notes,idempotency_key,request_fingerprint,created_at,updated_at)
		VALUES(?,?,?,?,?,'booked',?,?,?,?,?,?,?)`, id, returnID, in.CourierID, nullIfEmpty(in.CourierServiceID), in.Waybill, now, nullIfEmpty(in.ExpectedDeliveryAt), in.Notes, key, fingerprint, now, now)
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	if _, err := tx.Exec("INSERT INTO stock_return_dispatch_events(id,dispatch_id,from_status,to_status,note,occurred_at) VALUES(?,?,NULL,'booked',?,?)", newID("sret-dispatch-event"), id, "Courier dispatch booked: "+in.Waybill, now); err != nil {
		return SupplierReturnDispatch{}, err
	}
	detail, _ := json.Marshal(map[string]any{"supplierReturnId": returnID, "courierId": in.CourierID, "courierServiceId": in.CourierServiceID, "waybill": in.Waybill})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_return_courier_dispatch_booked", id, string(detail)); err != nil {
		return SupplierReturnDispatch{}, err
	}
	value, err := getSupplierReturnDispatch(tx, id)
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierReturnDispatch{}, err
	}
	return value, nil
}

func (s *Service) ListSupplierReturnDispatches() ([]SupplierReturnDispatch, error) {
	rows, err := s.DB.Query("SELECT id FROM stock_return_dispatches ORDER BY created_at DESC,rowid DESC")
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
	out := make([]SupplierReturnDispatch, 0, len(ids))
	for _, id := range ids {
		value, err := getSupplierReturnDispatch(s.DB, id)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func (s *Service) GetSupplierReturnDispatch(id string) (SupplierReturnDispatch, error) {
	return getSupplierReturnDispatch(s.DB, strings.TrimSpace(id))
}

func (s *Service) SetSupplierReturnDispatchStatus(id string, status SupplierReturnDispatchStatus, note string) (SupplierReturnDispatch, error) {
	id = strings.TrimSpace(id)
	status = SupplierReturnDispatchStatus(strings.TrimSpace(string(status)))
	note = strings.TrimSpace(note)
	if id == "" || note == "" || len(note) > 1000 {
		return SupplierReturnDispatch{}, invalid("A dispatch ID and note of 1-1,000 characters are required", map[string]string{"note": "Required"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	defer tx.Rollback()
	var current, returnID string
	if err := tx.QueryRow("SELECT status,stock_return_id FROM stock_return_dispatches WHERE id=?", id).Scan(&current, &returnID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierReturnDispatch{}, notFound("Supplier return dispatch", id)
		}
		return SupplierReturnDispatch{}, err
	}
	if current == string(status) {
		var previous string
		if err := tx.QueryRow("SELECT note FROM stock_return_dispatch_events WHERE dispatch_id=? ORDER BY rowid DESC LIMIT 1", id).Scan(&previous); err == nil && previous == note {
			value, err := getSupplierReturnDispatch(tx, id)
			if err != nil {
				return SupplierReturnDispatch{}, err
			}
			if err := tx.Commit(); err != nil {
				return SupplierReturnDispatch{}, err
			}
			return value, nil
		}
		return SupplierReturnDispatch{}, appErr(http.StatusConflict, "INVALID_DISPATCH_TRANSITION", "Dispatch is already in this status with a different note")
	}
	allowed := map[SupplierReturnDispatchStatus][]string{SupplierReturnDispatchBooked: {"collected", "cancelled"}, SupplierReturnDispatchCollected: {"in_transit", "delivered", "exception"}, SupplierReturnDispatchInTransit: {"delivered", "exception"}, SupplierReturnDispatchException: {"in_transit", "delivered"}}
	valid := false
	for _, candidate := range allowed[SupplierReturnDispatchStatus(current)] {
		if candidate == string(status) {
			valid = true
			break
		}
	}
	if !valid {
		return SupplierReturnDispatch{}, appErr(http.StatusConflict, "INVALID_DISPATCH_TRANSITION", "Courier dispatch cannot move from "+current+" to "+string(status))
	}
	now := nowISO()
	if _, err := tx.Exec("INSERT INTO stock_return_dispatch_events(id,dispatch_id,from_status,to_status,note,occurred_at) VALUES(?,?,?,?,?,?)", newID("sret-dispatch-event"), id, current, status, note, now); err != nil {
		return SupplierReturnDispatch{}, err
	}
	var result sql.Result
	switch status {
	case SupplierReturnDispatchCollected:
		result, err = tx.Exec("UPDATE stock_return_dispatches SET status=?,dispatched_at=?,updated_at=? WHERE id=?", status, now, now, id)
	case SupplierReturnDispatchDelivered:
		result, err = tx.Exec("UPDATE stock_return_dispatches SET status=?,delivered_at=?,updated_at=? WHERE id=?", status, now, now, id)
	default:
		result, err = tx.Exec("UPDATE stock_return_dispatches SET status=?,updated_at=? WHERE id=?", status, now, id)
	}
	if err != nil {
		return SupplierReturnDispatch{}, appErr(http.StatusConflict, "INVALID_DISPATCH_TRANSITION", "Courier dispatch could not be updated")
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return SupplierReturnDispatch{}, appErr(http.StatusConflict, "INVALID_DISPATCH_TRANSITION", "Courier dispatch status did not change")
	}
	if status == SupplierReturnDispatchCollected {
		if err := setSupplierReturnStatusTx(tx, returnID, "dispatched", "Courier collected return: "+note, now); err != nil {
			return SupplierReturnDispatch{}, err
		}
	}
	if status == SupplierReturnDispatchCancelled {
		if err := setSupplierReturnStatusTx(tx, returnID, "cancelled", "Courier dispatch cancelled: "+note, now); err != nil {
			return SupplierReturnDispatch{}, err
		}
	}
	detail, _ := json.Marshal(map[string]any{"fromStatus": current, "toStatus": status, "note": note})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_return_courier_dispatch_status_changed", id, string(detail)); err != nil {
		return SupplierReturnDispatch{}, err
	}
	value, err := getSupplierReturnDispatch(tx, id)
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierReturnDispatch{}, err
	}
	return value, nil
}

func (s *Service) ListSupplierReturnDispatchProofs(dispatchID string) ([]SupplierReturnDispatchProof, error) {
	dispatchID = strings.TrimSpace(dispatchID)
	var exists int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_return_dispatches WHERE id=?", dispatchID).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, notFound("Supplier return dispatch", dispatchID)
	}
	rows, err := s.DB.Query("SELECT id,dispatch_id,proof_type,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at FROM stock_return_dispatch_proofs WHERE dispatch_id=? ORDER BY uploaded_at DESC,rowid DESC", dispatchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SupplierReturnDispatchProof{}
	for rows.Next() {
		var v SupplierReturnDispatchProof
		if err := rows.Scan(&v.ID, &v.DispatchID, &v.ProofType, &v.OriginalFilename, &v.StoragePath, &v.MimeType, &v.SizeBytes, &v.SHA256, &v.UploadedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) CreateSupplierReturnDispatchProof(proof SupplierReturnDispatchProof) error {
	proof.ID = strings.TrimSpace(proof.ID)
	proof.DispatchID = strings.TrimSpace(proof.DispatchID)
	proof.ProofType = strings.TrimSpace(proof.ProofType)
	proof.OriginalFilename = strings.TrimSpace(proof.OriginalFilename)
	proof.StoragePath = strings.TrimSpace(proof.StoragePath)
	proof.MimeType = strings.TrimSpace(proof.MimeType)
	proof.SHA256 = strings.ToLower(strings.TrimSpace(proof.SHA256))
	_, hashErr := hex.DecodeString(proof.SHA256)
	validMime := proof.MimeType == "application/pdf" || proof.MimeType == "image/png" || proof.MimeType == "image/jpeg" || proof.MimeType == "image/webp"
	if proof.ID == "" || proof.DispatchID == "" || (proof.ProofType != "dispatch" && proof.ProofType != "receipt") || proof.OriginalFilename == "" || len(proof.OriginalFilename) > 180 ||
		!strings.HasPrefix(proof.StoragePath, "attachments/supplier-returns/") || strings.Contains(proof.StoragePath, "..") || strings.Contains(proof.StoragePath, "\\") ||
		!validMime || proof.SizeBytes < 1 || proof.SizeBytes > 10*1024*1024 || len(proof.SHA256) != 64 || hashErr != nil || proof.UploadedAt == "" {
		return invalid("Supplier return proof metadata is invalid", map[string]string{"file": "Invalid proof metadata"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var dispatchStatus string
	if err := tx.QueryRow("SELECT status FROM stock_return_dispatches WHERE id=?", proof.DispatchID).Scan(&dispatchStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("Supplier return dispatch", proof.DispatchID)
		}
		return err
	}
	if dispatchStatus == string(SupplierReturnDispatchCancelled) || proof.ProofType == "receipt" && dispatchStatus != string(SupplierReturnDispatchDelivered) {
		return appErr(http.StatusConflict, "INVALID_PROOF_STAGE", "Receipt proof requires confirmed delivery; cancelled dispatches cannot receive proof")
	}
	_, err = tx.Exec("INSERT INTO stock_return_dispatch_proofs(id,dispatch_id,proof_type,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at) VALUES(?,?,?,?,?,?,?,?,?)", proof.ID, proof.DispatchID, proof.ProofType, proof.OriginalFilename, proof.StoragePath, proof.MimeType, proof.SizeBytes, proof.SHA256, proof.UploadedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return appErr(http.StatusConflict, "DUPLICATE_ATTACHMENT", "This proof file has already been uploaded for this dispatch")
		}
		return err
	}
	detail, _ := json.Marshal(map[string]any{"dispatchId": proof.DispatchID, "proofType": proof.ProofType, "sha256": proof.SHA256, "sizeBytes": proof.SizeBytes})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", proof.UploadedAt, "api", "supplier_return_dispatch_proof_uploaded", proof.ID, string(detail)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) GetSupplierReturnDispatchProof(id string) (SupplierReturnDispatchProof, error) {
	var v SupplierReturnDispatchProof
	err := s.DB.QueryRow("SELECT id,dispatch_id,proof_type,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at FROM stock_return_dispatch_proofs WHERE id=?", strings.TrimSpace(id)).Scan(&v.ID, &v.DispatchID, &v.ProofType, &v.OriginalFilename, &v.StoragePath, &v.MimeType, &v.SizeBytes, &v.SHA256, &v.UploadedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SupplierReturnDispatchProof{}, notFound("Supplier return dispatch proof", id)
	}
	return v, err
}

func getSupplierReturnDispatch(q interface {
	QueryRow(string, ...any) *sql.Row
	Query(string, ...any) (*sql.Rows, error)
}, id string) (SupplierReturnDispatch, error) {
	var v SupplierReturnDispatch
	var serviceID, serviceName, dispatched, expected, delivered sql.NullString
	err := q.QueryRow(`SELECT d.id,d.stock_return_id,d.courier_id,c.name,d.courier_service_id,cs.name,d.waybill,d.status,d.booked_at,d.dispatched_at,d.expected_delivery_at,d.delivered_at,d.notes,d.created_at,d.updated_at
		FROM stock_return_dispatches d JOIN couriers c ON c.id=d.courier_id LEFT JOIN courier_services cs ON cs.id=d.courier_service_id WHERE d.id=?`, id).Scan(&v.ID, &v.SupplierReturnID, &v.CourierID, &v.CourierName, &serviceID, &serviceName, &v.Waybill, &v.Status, &v.BookedAt, &dispatched, &expected, &delivered, &v.Notes, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SupplierReturnDispatch{}, notFound("Supplier return dispatch", id)
	}
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	if serviceID.Valid {
		v.CourierServiceID = &serviceID.String
	}
	if serviceName.Valid {
		v.CourierServiceName = &serviceName.String
	}
	if dispatched.Valid {
		v.DispatchedAt = &dispatched.String
	}
	if expected.Valid {
		v.ExpectedDeliveryAt = &expected.String
	}
	if delivered.Valid {
		v.DeliveredAt = &delivered.String
	}
	rows, err := q.Query("SELECT id,from_status,to_status,note,occurred_at FROM stock_return_dispatch_events WHERE dispatch_id=? ORDER BY occurred_at,rowid", id)
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	v.Events = []SupplierReturnDispatchEvent{}
	for rows.Next() {
		var e SupplierReturnDispatchEvent
		var from sql.NullString
		if err := rows.Scan(&e.ID, &from, &e.ToStatus, &e.Note, &e.OccurredAt); err != nil {
			rows.Close()
			return SupplierReturnDispatch{}, err
		}
		if from.Valid {
			status := SupplierReturnDispatchStatus(from.String)
			e.FromStatus = &status
		}
		v.Events = append(v.Events, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return SupplierReturnDispatch{}, err
	}
	if err := rows.Close(); err != nil {
		return SupplierReturnDispatch{}, err
	}
	proofs, err := q.Query("SELECT id,dispatch_id,proof_type,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at FROM stock_return_dispatch_proofs WHERE dispatch_id=? ORDER BY uploaded_at DESC,rowid DESC", id)
	if err != nil {
		return SupplierReturnDispatch{}, err
	}
	v.Proofs = []SupplierReturnDispatchProof{}
	for proofs.Next() {
		var p SupplierReturnDispatchProof
		if err := proofs.Scan(&p.ID, &p.DispatchID, &p.ProofType, &p.OriginalFilename, &p.StoragePath, &p.MimeType, &p.SizeBytes, &p.SHA256, &p.UploadedAt); err != nil {
			proofs.Close()
			return SupplierReturnDispatch{}, err
		}
		v.Proofs = append(v.Proofs, p)
	}
	if err := proofs.Err(); err != nil {
		proofs.Close()
		return SupplierReturnDispatch{}, err
	}
	if err := proofs.Close(); err != nil {
		return SupplierReturnDispatch{}, err
	}
	return v, nil
}
