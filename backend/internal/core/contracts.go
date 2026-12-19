package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"jobcard/internal/domain"
)

type Contract struct {
	ID           string             `json:"id"`
	ClientID     string             `json:"clientId"`
	ClientName   string             `json:"clientName"`
	Title        string             `json:"title"`
	Status       string             `json:"status"`
	StartDate    string             `json:"startDate"`
	EndDate      *string            `json:"endDate"`
	BillingCycle string             `json:"billingCycle"`
	BillingDay   *int               `json:"billingDay"`
	AmountCents  int64              `json:"amountCents"`
	Description  string             `json:"description"`
	Notes        string             `json:"notes"`
	CreatedAt    string             `json:"createdAt"`
	UpdatedAt    string             `json:"updatedAt"`
	Documents    []ContractDocument `json:"documents"`
}

type ContractInput struct {
	IdempotencyKey string  `json:"-"`
	ClientID       string  `json:"clientId"`
	Title          string  `json:"title"`
	Status         string  `json:"status"`
	StartDate      string  `json:"startDate"`
	EndDate        *string `json:"endDate"`
	BillingCycle   string  `json:"billingCycle"`
	BillingDay     *int    `json:"billingDay"`
	AmountCents    int64   `json:"amountCents"`
	Description    string  `json:"description"`
	Notes          string  `json:"notes"`
}

type ContractFilter struct {
	Status   string
	ClientID string
}

type ContractDocument struct {
	ID               string `json:"id"`
	ContractID       string `json:"contractId"`
	Kind             string `json:"kind"`
	OriginalFilename string `json:"originalFilename"`
	StoragePath      string `json:"-"`
	MimeType         string `json:"mimeType"`
	SizeBytes        int64  `json:"sizeBytes"`
	SHA256           string `json:"sha256"`
	UploadedAt       string `json:"uploadedAt"`
}

type PaymentProof = domain.PaymentProof

func validateContractInput(in ContractInput, creating bool) error {
	in.Title = strings.TrimSpace(in.Title)
	if in.ClientID == "" || in.Title == "" || len(in.Title) > 160 || !domain.ValidDate(in.StartDate) || in.AmountCents < 0 {
		return invalid("Invalid contract details", map[string]string{"clientId": "Required", "title": "Required (maximum 160 characters)", "startDate": "Must be YYYY-MM-DD", "amountCents": "Must be zero or greater"})
	}
	if in.EndDate != nil && (!domain.ValidDate(*in.EndDate) || *in.EndDate < in.StartDate) {
		return invalid("Invalid contract end date", map[string]string{"endDate": "Must be a valid date on or after the start date"})
	}
	switch in.BillingCycle {
	case "weekly", "monthly", "quarterly", "annual", "once_off":
	default:
		return invalid("Unsupported billing cycle", map[string]string{"billingCycle": "Choose weekly, monthly, quarterly, annual or once_off"})
	}
	if in.BillingCycle == "once_off" && in.BillingDay != nil {
		return invalid("Once-off contracts do not have a billing day", map[string]string{"billingDay": "Must be empty for once-off contracts"})
	}
	if in.BillingDay != nil && (*in.BillingDay < 1 || *in.BillingDay > 31) {
		return invalid("Invalid billing day", map[string]string{"billingDay": "Must be between 1 and 31"})
	}
	if creating {
		if in.Status == "" {
			in.Status = "draft"
		}
		if in.Status != "draft" && in.Status != "active" {
			return invalid("New contracts must start as draft or active", map[string]string{"status": "Choose draft or active"})
		}
	}
	if in.Status != "" {
		switch in.Status {
		case "draft", "active", "paused", "ended", "cancelled":
		default:
			return invalid("Unsupported contract status", map[string]string{"status": "Invalid status"})
		}
	}
	if len(in.Description) > 4000 || len(in.Notes) > 4000 {
		return invalid("Contract text is too long", map[string]string{"description": "Maximum 4000 characters"})
	}
	return nil
}

func contractRequestFingerprint(in ContractInput) (string, error) {
	in.IdempotencyKey = ""
	payload, err := json.Marshal(in)
	if err != nil {
		return "", fmt.Errorf("encode contract idempotency fingerprint: %w", err)
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func (s *Service) findIdempotentContract(tx *sql.Tx, key, fingerprint string) (Contract, bool, error) {
	var storedFingerprint, contractID string
	err := tx.QueryRow("SELECT request_fingerprint,contract_id FROM contract_creation_idempotency WHERE idempotency_key=?", key).Scan(&storedFingerprint, &contractID)
	if errors.Is(err, sql.ErrNoRows) {
		return Contract{}, false, nil
	}
	if err != nil {
		return Contract{}, false, err
	}
	if storedFingerprint != fingerprint {
		return Contract{}, false, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different contract request")
	}
	contract, err := getContractQ(tx, contractID)
	if err != nil {
		var appError *AppError
		if errors.As(err, &appError) && appError.Status == http.StatusNotFound {
			return Contract{}, false, appErr(http.StatusConflict, "IDEMPOTENCY_TARGET_DELETED", "The contract created by this Idempotency-Key no longer exists; use a new key for a new contract")
		}
		return Contract{}, false, err
	}
	return contract, true, nil
}

func (s *Service) CreateContract(in ContractInput) (Contract, error) {
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != "" && (rawKey != key || !validIdempotencyKey(key)) {
		return Contract{}, invalid("Idempotency-Key must be 8-128 ASCII letters, digits, or . _ : - characters", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Status == "" {
		in.Status = "draft"
	}
	if err := validateContractInput(in, true); err != nil {
		return Contract{}, err
	}
	var fingerprint string
	var err error
	if key != "" {
		fingerprint, err = contractRequestFingerprint(in)
		if err != nil {
			return Contract{}, err
		}
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Contract{}, err
	}
	defer tx.Rollback()
	if key != "" {
		if existing, found, err := s.findIdempotentContract(tx, key, fingerprint); err != nil {
			return Contract{}, err
		} else if found {
			if err := tx.Commit(); err != nil {
				return Contract{}, err
			}
			return s.GetContract(existing.ID)
		}
	}
	var exists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM clients WHERE id=? AND archived_at IS NULL", in.ClientID).Scan(&exists); err != nil {
		return Contract{}, err
	}
	if exists == 0 {
		return Contract{}, notFound("Active client", in.ClientID)
	}
	id := newID("contract")
	now := nowISO()
	_, err = tx.Exec("INSERT INTO contracts(id,client_id,title,status,start_date,end_date,billing_cycle,billing_day,amount_cents,description,notes,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)",
		id, in.ClientID, in.Title, in.Status, in.StartDate, in.EndDate, in.BillingCycle, in.BillingDay, in.AmountCents, in.Description, in.Notes, now, now)
	if err != nil {
		return Contract{}, err
	}
	detail, _ := json.Marshal(map[string]any{"clientId": in.ClientID, "status": in.Status, "billingCycle": in.BillingCycle})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "contract_created", id, string(detail)); err != nil {
		return Contract{}, err
	}
	if key != "" {
		if _, err := tx.Exec("INSERT INTO contract_creation_idempotency(idempotency_key,request_fingerprint,contract_id,created_at) VALUES(?,?,?,?)", key, fingerprint, id, now); err != nil {
			return Contract{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Contract{}, err
	}
	return s.GetContract(id)
}

func (s *Service) UpdateContract(id string, in ContractInput) (Contract, error) {
	id = strings.TrimSpace(id)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.Title = strings.TrimSpace(in.Title)
	if err := validateContractInput(in, false); err != nil {
		return Contract{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Contract{}, err
	}
	defer tx.Rollback()
	current, err := getContractQ(tx, id)
	if err != nil {
		return Contract{}, err
	}
	if current.Status == "ended" || current.Status == "cancelled" {
		return Contract{}, appErr(http.StatusConflict, "CONTRACT_TERMINAL", "Ended or cancelled contracts cannot be edited")
	}
	if current.ClientID != in.ClientID {
		return Contract{}, appErr(http.StatusConflict, "CONTRACT_CLIENT_IMMUTABLE", "A contract cannot be moved to another client")
	}
	if current.Title == in.Title && sameOptionalValue(current.EndDate, in.EndDate) && current.BillingCycle == in.BillingCycle && sameOptionalValue(current.BillingDay, in.BillingDay) && current.AmountCents == in.AmountCents && current.Description == strings.TrimSpace(in.Description) && current.Notes == strings.TrimSpace(in.Notes) {
		if err := tx.Commit(); err != nil { return Contract{}, err }
		return current, nil
	}
	now := nowISO()
	_, err = tx.Exec(`UPDATE contracts SET title=?,start_date=?,end_date=?,billing_cycle=?,billing_day=?,amount_cents=?,description=?,notes=?,updated_at=? WHERE id=?`,
		in.Title, in.StartDate, in.EndDate, in.BillingCycle, in.BillingDay, in.AmountCents, strings.TrimSpace(in.Description), strings.TrimSpace(in.Notes), now, id)
	if err != nil {
		return Contract{}, err
	}
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "contract_updated", id, `{}`); err != nil {
		return Contract{}, err
	}
	if err := tx.Commit(); err != nil {
		return Contract{}, err
	}
	return s.GetContract(id)
}

func (s *Service) SetContractStatus(id, status string) (Contract, error) {
	id = strings.TrimSpace(id)
	status = strings.TrimSpace(status)
	if status != "active" && status != "paused" && status != "ended" && status != "cancelled" {
		return Contract{}, invalid("Unsupported contract status", map[string]string{"status": "Choose active, paused, ended or cancelled"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Contract{}, err
	}
	defer tx.Rollback()
	current, err := getContractQ(tx, id)
	if err != nil {
		return Contract{}, err
	}
	allowed := false
	switch current.Status {
	case "draft":
		allowed = status == "active" || status == "cancelled"
	case "active":
		allowed = status == "paused" || status == "ended" || status == "cancelled"
	case "paused":
		allowed = status == "active" || status == "ended" || status == "cancelled"
	}
	if current.Status == status {
		if err := tx.Commit(); err != nil {
			return Contract{}, err
		}
		return s.GetContract(id)
	}
	if !allowed {
		return Contract{}, appErr(http.StatusConflict, "INVALID_CONTRACT_TRANSITION", fmt.Sprintf("Cannot change contract status from %s to %s", current.Status, status))
	}
	now := nowISO()
	if _, err := tx.Exec("UPDATE contracts SET status=?,updated_at=? WHERE id=?", status, now, id); err != nil {
		return Contract{}, err
	}
	detail, _ := json.Marshal(map[string]string{"from": current.Status, "to": status})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "contract_status_changed", id, string(detail)); err != nil {
		return Contract{}, err
	}
	if err := tx.Commit(); err != nil {
		return Contract{}, err
	}
	return s.GetContract(id)
}

func (s *Service) ListContracts(filter ContractFilter) ([]Contract, error) {
	query := `SELECT c.id,c.client_id,cl.name,c.title,c.status,c.start_date,c.end_date,c.billing_cycle,c.billing_day,c.amount_cents,c.description,c.notes,c.created_at,c.updated_at
FROM contracts c JOIN clients cl ON cl.id=c.client_id WHERE (?='' OR c.status=?) AND (?='' OR c.client_id=?) ORDER BY c.start_date DESC,c.created_at DESC`
	rows, err := s.DB.Query(query, filter.Status, filter.Status, filter.ClientID, filter.ClientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contract{}
	for rows.Next() {
		c, err := scanContract(rows)
		if err != nil {
			return nil, err
		}
		c.Documents = []ContractDocument{}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) GetContract(id string) (Contract, error) {
	c, err := getContractQ(s.DB, id)
	if err != nil {
		return Contract{}, err
	}
	docs, err := s.ListContractDocuments(id)
	if err != nil {
		return Contract{}, err
	}
	c.Documents = docs
	return c, nil
}

func getContractQ(q queryer, id string) (Contract, error) {
	row := q.QueryRow(`SELECT c.id,c.client_id,cl.name,c.title,c.status,c.start_date,c.end_date,c.billing_cycle,c.billing_day,c.amount_cents,c.description,c.notes,c.created_at,c.updated_at
FROM contracts c JOIN clients cl ON cl.id=c.client_id WHERE c.id=?`, id)
	return scanContract(row)
}

type scanner interface{ Scan(...any) error }

func scanContract(row scanner) (Contract, error) {
	var c Contract
	var end sql.NullString
	var day sql.NullInt64
	err := row.Scan(&c.ID, &c.ClientID, &c.ClientName, &c.Title, &c.Status, &c.StartDate, &end, &c.BillingCycle, &day, &c.AmountCents, &c.Description, &c.Notes, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return Contract{}, notFound("Contract", "")
		}
		return Contract{}, err
	}
	if end.Valid {
		v := end.String
		c.EndDate = &v
	}
	if day.Valid {
		v := int(day.Int64)
		c.BillingDay = &v
	}
	return c, nil
}

func (s *Service) CreateContractDocument(doc ContractDocument) error {
	if doc.ID == "" || doc.ContractID == "" || doc.OriginalFilename == "" || doc.StoragePath == "" || doc.SizeBytes < 1 || doc.SizeBytes > 10*1024*1024 || len(doc.SHA256) != 64 {
		return invalid("Invalid contract document metadata", map[string]string{"file": "Invalid file metadata"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO contract_documents(id,contract_id,kind,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		doc.ID, doc.ContractID, doc.Kind, doc.OriginalFilename, doc.StoragePath, doc.MimeType, doc.SizeBytes, doc.SHA256, doc.UploadedAt)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", doc.UploadedAt, "api", "contract_document_uploaded", doc.ID, `{}`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListContractDocuments(contractID string) ([]ContractDocument, error) {
	rows, err := s.DB.Query("SELECT id,contract_id,kind,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at FROM contract_documents WHERE contract_id=? ORDER BY uploaded_at DESC", contractID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ContractDocument{}
	for rows.Next() {
		var d ContractDocument
		if err := rows.Scan(&d.ID, &d.ContractID, &d.Kind, &d.OriginalFilename, &d.StoragePath, &d.MimeType, &d.SizeBytes, &d.SHA256, &d.UploadedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) GetContractDocument(id string) (ContractDocument, error) {
	var d ContractDocument
	err := s.DB.QueryRow("SELECT id,contract_id,kind,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at FROM contract_documents WHERE id=?", id).Scan(&d.ID, &d.ContractID, &d.Kind, &d.OriginalFilename, &d.StoragePath, &d.MimeType, &d.SizeBytes, &d.SHA256, &d.UploadedAt)
	if err == sql.ErrNoRows {
		return d, notFound("Contract document", id)
	}
	return d, err
}

func (s *Service) GetPaymentDocumentID(paymentID string) (string, error) {
	var documentID string
	err := s.DB.QueryRow("SELECT document_id FROM payments WHERE id=?", paymentID).Scan(&documentID)
	if err == sql.ErrNoRows {
		return "", notFound("Payment", paymentID)
	}
	return documentID, err
}

func (s *Service) CreatePaymentProof(proof PaymentProof) error {
	if proof.ID == "" || proof.PaymentID == "" || proof.OriginalFilename == "" || proof.StoragePath == "" || proof.SizeBytes < 1 || proof.SizeBytes > 10*1024*1024 || len(proof.SHA256) != 64 {
		return invalid("Invalid payment proof metadata", map[string]string{"file": "Invalid file metadata"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO payment_proofs(id,payment_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at) VALUES(?,?,?,?,?,?,?,?)`,
		proof.ID, proof.PaymentID, proof.OriginalFilename, proof.StoragePath, proof.MimeType, proof.SizeBytes, proof.SHA256, proof.UploadedAt)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", proof.UploadedAt, "api", "payment_proof_uploaded", proof.ID, `{}`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListPaymentProofs(paymentID string) ([]PaymentProof, error) {
	rows, err := s.DB.Query("SELECT id,payment_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at FROM payment_proofs WHERE payment_id=? ORDER BY uploaded_at DESC", paymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PaymentProof{}
	for rows.Next() {
		var p PaymentProof
		if err := rows.Scan(&p.ID, &p.PaymentID, &p.OriginalFilename, &p.StoragePath, &p.MimeType, &p.SizeBytes, &p.SHA256, &p.UploadedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) GetPaymentProof(id string) (PaymentProof, error) {
	var p PaymentProof
	err := s.DB.QueryRow("SELECT id,payment_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at FROM payment_proofs WHERE id=?", id).Scan(&p.ID, &p.PaymentID, &p.OriginalFilename, &p.StoragePath, &p.MimeType, &p.SizeBytes, &p.SHA256, &p.UploadedAt)
	if err == sql.ErrNoRows {
		return p, notFound("Payment proof", id)
	}
	return p, err
}
