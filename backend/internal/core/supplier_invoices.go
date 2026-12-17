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
	"strings"

	"jobcard/internal/domain"
)

type SupplierInvoice struct {
	ID                string                 `json:"id"`
	SupplierID        string                 `json:"supplierId"`
	SupplierName      string                 `json:"supplierName"`
	PurchaseID        string                 `json:"purchaseId"`
	PurchaseReference string                 `json:"purchaseReference"`
	InvoiceNumber     string                 `json:"invoiceNumber"`
	InvoiceDate       string                 `json:"invoiceDate"`
	DueDate           string                 `json:"dueDate"`
	Currency          string                 `json:"currency"`
	SubtotalCents     int64                  `json:"subtotalCents"`
	TaxCents          int64                  `json:"taxCents"`
	TotalCents        int64                  `json:"totalCents"`
	PaidCents         int64                  `json:"paidCents"`
	CreditedCents     int64                  `json:"creditedCents"`
	BalanceCents      int64                  `json:"balanceCents"`
	Status            string                 `json:"status"`
	Notes             string                 `json:"notes"`
	VoidReason        string                 `json:"voidReason"`
	CreatedAt         string                 `json:"createdAt"`
	UpdatedAt         string                 `json:"updatedAt"`
	Payments          []SupplierPayment      `json:"payments"`
	Events            []SupplierInvoiceEvent `json:"events"`
	CreditNotes       []SupplierCreditNote   `json:"creditNotes"`
}

type SupplierPayment struct {
	ID                    string                    `json:"id"`
	SupplierInvoiceID     string                    `json:"supplierInvoiceId"`
	SupplierID            string                    `json:"supplierId"`
	Date                  string                    `json:"date"`
	AmountCents           int64                     `json:"amountCents"`
	Method                string                    `json:"method"`
	Reference             string                    `json:"reference"`
	Notes                 string                    `json:"notes"`
	CreatedAt             string                    `json:"createdAt"`
	PaymentBatchID        string                    `json:"paymentBatchId,omitempty"`
	PaymentBatchReference string                    `json:"paymentBatchReference,omitempty"`
	ReversedCents         int64                     `json:"reversedCents"`
	Reversals             []SupplierPaymentReversal `json:"reversals"`
}

type SupplierPaymentReversal struct {
	ID                string `json:"id"`
	SupplierPaymentID string `json:"supplierPaymentId"`
	SupplierInvoiceID string `json:"supplierInvoiceId"`
	SupplierID        string `json:"supplierId"`
	Date              string `json:"date"`
	AmountCents       int64  `json:"amountCents"`
	Reason            string `json:"reason"`
	CreatedAt         string `json:"createdAt"`
}

type SupplierCreditNote struct {
	ID                string `json:"id"`
	SupplierInvoiceID string `json:"supplierInvoiceId"`
	SupplierID        string `json:"supplierId"`
	PurchaseID        string `json:"purchaseId"`
	CreditNoteNumber  string `json:"creditNoteNumber"`
	CreditDate        string `json:"creditDate"`
	SubtotalCents     int64  `json:"subtotalCents"`
	TaxCents          int64  `json:"taxCents"`
	TotalCents        int64  `json:"totalCents"`
	Reason            string `json:"reason"`
	CreatedAt         string `json:"createdAt"`
}

type SupplierCreditNoteInput struct {
	CreditNoteNumber string `json:"creditNoteNumber"`
	CreditDate       string `json:"creditDate"`
	SubtotalCents    int64  `json:"subtotalCents"`
	TaxCents         int64  `json:"taxCents"`
	Reason           string `json:"reason"`
	IdempotencyKey   string `json:"-"`
}

type SupplierPaymentReversalInput struct {
	Date           string `json:"date"`
	AmountCents    int64  `json:"amountCents"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"-"`
}

type SupplierInvoiceEvent struct {
	ID                string  `json:"id"`
	SupplierInvoiceID string  `json:"supplierInvoiceId"`
	FromStatus        *string `json:"fromStatus"`
	ToStatus          string  `json:"toStatus"`
	Note              string  `json:"note"`
	OccurredAt        string  `json:"occurredAt"`
}

type SupplierInvoiceInput struct {
	InvoiceNumber string `json:"invoiceNumber"`
	InvoiceDate   string `json:"invoiceDate"`
	DueDate       string `json:"dueDate"`
	SubtotalCents int64  `json:"subtotalCents"`
	TaxCents      int64  `json:"taxCents"`
	Notes         string `json:"notes"`
}

type SupplierPaymentInput struct {
	Date           string `json:"date"`
	AmountCents    int64  `json:"amountCents"`
	Method         string `json:"method"`
	Reference      string `json:"reference"`
	Notes          string `json:"notes"`
	IdempotencyKey string `json:"-"`
}

func supplierInvoiceFingerprint(purchaseID string, in SupplierInvoiceInput) (string, error) {
	payload, err := json.Marshal(struct {
		PurchaseID string
		Input      SupplierInvoiceInput
	}{purchaseID, in})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func supplierPaymentFingerprint(invoiceID string, in SupplierPaymentInput) (string, error) {
	payload, err := json.Marshal(struct {
		InvoiceID string
		Input     SupplierPaymentInput
	}{invoiceID, in})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) CreateSupplierInvoice(purchaseID string, in SupplierInvoiceInput, idempotencyKey string) (SupplierInvoice, error) {
	key := strings.TrimSpace(idempotencyKey)
	if idempotencyKey != key || !validIdempotencyKey(key) {
		return SupplierInvoice{}, invalid("A valid Idempotency-Key is required", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	in.InvoiceNumber = strings.TrimSpace(in.InvoiceNumber)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.InvoiceNumber == "" || !domain.ValidDate(in.InvoiceDate) || !domain.ValidDate(in.DueDate) ||
		in.DueDate < in.InvoiceDate || in.SubtotalCents < 0 || in.TaxCents < 0 ||
		in.SubtotalCents > math.MaxInt64-in.TaxCents || in.SubtotalCents+in.TaxCents <= 0 {
		return SupplierInvoice{}, invalid("Invoice number, valid dates and positive invoice total are required", map[string]string{
			"invoiceNumber": "Required", "invoiceDate": "Must be YYYY-MM-DD", "dueDate": "Must be on or after invoice date",
			"subtotalCents": "Must be zero or greater", "taxCents": "Must be zero or greater",
		})
	}
	fingerprint, err := supplierInvoiceFingerprint(purchaseID, in)
	if err != nil {
		return SupplierInvoice{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierInvoice{}, err
	}
	defer tx.Rollback()

	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM supplier_invoices WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return SupplierInvoice{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different supplier invoice")
		}
		value, err := getSupplierInvoice(tx, existingID)
		if err != nil {
			return SupplierInvoice{}, err
		}
		if err := tx.Commit(); err != nil {
			return SupplierInvoice{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoice{}, err
	}

	var supplierID, purchaseStatus string
	if err := tx.QueryRow("SELECT supplier_id,status FROM purchases WHERE id=?", purchaseID).Scan(&supplierID, &purchaseStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierInvoice{}, notFound("Purchase", purchaseID)
		}
		return SupplierInvoice{}, err
	}
	if purchaseStatus != "ordered" && purchaseStatus != "partially_received" && purchaseStatus != "received" {
		return SupplierInvoice{}, appErr(http.StatusConflict, "PURCHASE_NOT_INVOICEABLE", "Supplier invoices can only be recorded against an ordered or received purchase")
	}
	var duplicateID string
	err = tx.QueryRow("SELECT id FROM supplier_invoices WHERE supplier_id=? AND lower(invoice_number)=lower(?)", supplierID, in.InvoiceNumber).Scan(&duplicateID)
	if err == nil {
		return SupplierInvoice{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_NUMBER_EXISTS", "This supplier invoice number is already recorded")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoice{}, err
	}

	id := newID("sinv")
	now := nowISO()
	total := in.SubtotalCents + in.TaxCents
	if _, err := tx.Exec(`INSERT INTO supplier_invoices(
		id,supplier_id,purchase_id,invoice_number,invoice_date,due_date,currency,
		subtotal_cents,tax_cents,total_cents,status,notes,idempotency_key,request_fingerprint,created_at,updated_at
	) VALUES(?,?,?,?,?,?,'ZAR',?,?,?,'unpaid',?,?,?,?,?)`,
		id, supplierID, purchaseID, in.InvoiceNumber, in.InvoiceDate, in.DueDate,
		in.SubtotalCents, in.TaxCents, total, in.Notes, key, fingerprint, now, now); err != nil {
		return SupplierInvoice{}, err
	}
	detail, _ := json.Marshal(map[string]any{"purchaseId": purchaseID, "invoiceNumber": in.InvoiceNumber, "totalCents": total})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_invoice_created", id, string(detail)); err != nil {
		return SupplierInvoice{}, err
	}
	value, err := getSupplierInvoice(tx, id)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierInvoice{}, err
	}
	return value, nil
}

func (s *Service) ListPurchaseSupplierInvoices(purchaseID string) ([]SupplierInvoice, error) {
	var exists int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM purchases WHERE id=?", purchaseID).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, notFound("Purchase", purchaseID)
	}
	rows, err := s.DB.Query("SELECT id FROM supplier_invoices WHERE purchase_id=? ORDER BY invoice_date,created_at,id", purchaseID)
	if err != nil {
		return nil, err
	}
	var ids []string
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
	values := make([]SupplierInvoice, 0, len(ids))
	for _, id := range ids {
		value, err := getSupplierInvoice(s.DB, id)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func (s *Service) ListSupplierInvoices(supplierID string) ([]SupplierInvoice, error) {
	var exists int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM suppliers WHERE id=?", supplierID).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, notFound("Supplier", supplierID)
	}
	rows, err := s.DB.Query("SELECT id FROM supplier_invoices WHERE supplier_id=? ORDER BY invoice_date DESC,created_at DESC,id", supplierID)
	if err != nil {
		return nil, err
	}
	var ids []string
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
	values := make([]SupplierInvoice, 0, len(ids))
	for _, id := range ids {
		value, err := getSupplierInvoice(s.DB, id)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func (s *Service) AddSupplierPayment(invoiceID string, in SupplierPaymentInput) (SupplierInvoice, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if in.IdempotencyKey != key || !validIdempotencyKey(key) {
		return SupplierInvoice{}, invalid("A valid Idempotency-Key is required", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	in.Method = strings.TrimSpace(in.Method)
	if in.Method == "" {
		in.Method = "EFT"
	}
	switch in.Method {
	case "Cash", "EFT", "Card", "SnapScan", "Zapper", "Other":
	default:
		return SupplierInvoice{}, invalid("Unsupported supplier payment method", map[string]string{"method": "Choose Cash, EFT, Card, SnapScan, Zapper or Other"})
	}
	in.Reference = strings.TrimSpace(in.Reference)
	in.Notes = strings.TrimSpace(in.Notes)
	if !domain.ValidDate(in.Date) || in.AmountCents <= 0 {
		return SupplierInvoice{}, invalid("A valid payment date and positive amount in cents are required", map[string]string{"date": "Must be YYYY-MM-DD", "amountCents": "Must be greater than 0"})
	}
	fingerprint, err := supplierPaymentFingerprint(invoiceID, in)
	if err != nil {
		return SupplierInvoice{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierInvoice{}, err
	}
	defer tx.Rollback()

	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM supplier_payments WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return SupplierInvoice{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different supplier payment")
		}
		value, err := getSupplierInvoice(tx, invoiceID)
		if err != nil {
			return SupplierInvoice{}, err
		}
		if err := tx.Commit(); err != nil {
			return SupplierInvoice{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoice{}, err
	}

	value, err := getSupplierInvoice(tx, invoiceID)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if value.Status == "voided" {
		return SupplierInvoice{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_VOIDED", "Payments cannot be recorded against a voided supplier invoice")
	}
	if in.AmountCents > value.BalanceCents {
		return SupplierInvoice{}, appErr(http.StatusUnprocessableEntity, "SUPPLIER_OVERPAYMENT_REJECTED",
			fmt.Sprintf("Payment of %d cents exceeds outstanding supplier invoice balance of %d cents", in.AmountCents, value.BalanceCents))
	}
	now := nowISO()
	paymentID := newID("spay")
	if _, err := tx.Exec(`INSERT INTO supplier_payments(
		id,supplier_invoice_id,supplier_id,date,amount_cents,method,reference,notes,idempotency_key,request_fingerprint,created_at
	) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, paymentID, invoiceID, value.SupplierID, in.Date, in.AmountCents, in.Method, in.Reference, in.Notes, key, fingerprint, now); err != nil {
		return SupplierInvoice{}, err
	}
	detail, _ := json.Marshal(map[string]any{"supplierInvoiceId": invoiceID, "amountCents": in.AmountCents, "method": in.Method})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_payment_recorded", paymentID, string(detail)); err != nil {
		return SupplierInvoice{}, err
	}
	updated, err := getSupplierInvoice(tx, invoiceID)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierInvoice{}, err
	}
	return updated, nil
}

func supplierPaymentReversalFingerprint(paymentID string, in SupplierPaymentReversalInput) (string, error) {
	payload, err := json.Marshal(struct {
		PaymentID string
		Input     SupplierPaymentReversalInput
	}{paymentID, in})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) ReverseSupplierPayment(invoiceID, paymentID string, in SupplierPaymentReversalInput) (SupplierInvoice, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if in.IdempotencyKey != key || !validIdempotencyKey(key) {
		return SupplierInvoice{}, invalid("A valid Idempotency-Key is required", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !domain.ValidDate(in.Date) || in.AmountCents <= 0 || in.Reason == "" || len(in.Reason) > 1000 {
		return SupplierInvoice{}, invalid("A valid reversal date, positive amount and reason are required", map[string]string{
			"date": "Must be YYYY-MM-DD", "amountCents": "Must be greater than 0", "reason": "Required, up to 1000 characters",
		})
	}
	fingerprint, err := supplierPaymentReversalFingerprint(paymentID, in)
	if err != nil {
		return SupplierInvoice{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierInvoice{}, err
	}
	defer tx.Rollback()

	var existingID, existingFingerprint, existingInvoiceID string
	err = tx.QueryRow("SELECT id,request_fingerprint,supplier_invoice_id FROM supplier_payment_reversals WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint, &existingInvoiceID)
	if err == nil {
		if existingFingerprint != fingerprint || existingInvoiceID != invoiceID {
			return SupplierInvoice{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different supplier payment reversal")
		}
		value, err := getSupplierInvoice(tx, invoiceID)
		if err != nil {
			return SupplierInvoice{}, err
		}
		if err := tx.Commit(); err != nil {
			return SupplierInvoice{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoice{}, err
	}

	value, err := getSupplierInvoice(tx, invoiceID)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if value.Status == "voided" {
		return SupplierInvoice{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_VOIDED", "A voided supplier invoice cannot have payment reversals")
	}
	var payment SupplierPayment
	err = tx.QueryRow("SELECT id,supplier_invoice_id,supplier_id,amount_cents FROM supplier_payments WHERE id=? AND supplier_invoice_id=?", paymentID, invoiceID).
		Scan(&payment.ID, &payment.SupplierInvoiceID, &payment.SupplierID, &payment.AmountCents)
	if errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoice{}, notFound("Supplier payment", paymentID)
	}
	if err != nil {
		return SupplierInvoice{}, err
	}
	var reversed int64
	if err := tx.QueryRow("SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_payment_id=?", paymentID).Scan(&reversed); err != nil {
		return SupplierInvoice{}, err
	}
	if in.AmountCents > payment.AmountCents-reversed {
		return SupplierInvoice{}, appErr(http.StatusUnprocessableEntity, "SUPPLIER_PAYMENT_REVERSAL_EXCEEDS_REMAINDER",
			fmt.Sprintf("Reversal of %d cents exceeds the unreversed payment amount of %d cents", in.AmountCents, payment.AmountCents-reversed))
	}
	now := nowISO()
	reversalID := newID("sprev")
	if _, err := tx.Exec(`INSERT INTO supplier_payment_reversals(
		id,supplier_payment_id,supplier_invoice_id,supplier_id,date,amount_cents,reason,idempotency_key,request_fingerprint,created_at
	) VALUES(?,?,?,?,?,?,?,?,?,?)`, reversalID, paymentID, invoiceID, payment.SupplierID, in.Date, in.AmountCents, in.Reason, key, fingerprint, now); err != nil {
		return SupplierInvoice{}, err
	}
	detail, _ := json.Marshal(map[string]any{"supplierInvoiceId": invoiceID, "supplierPaymentId": paymentID, "amountCents": in.AmountCents, "reason": in.Reason})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_payment_reversed", reversalID, string(detail)); err != nil {
		return SupplierInvoice{}, err
	}
	updated, err := getSupplierInvoice(tx, invoiceID)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierInvoice{}, err
	}
	return updated, nil
}

func supplierCreditNoteFingerprint(invoiceID string, in SupplierCreditNoteInput) (string, error) {
	payload, err := json.Marshal(struct {
		InvoiceID string
		Input     SupplierCreditNoteInput
	}{invoiceID, in})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) CreateSupplierCreditNote(invoiceID string, in SupplierCreditNoteInput) (SupplierInvoice, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if in.IdempotencyKey != key || !validIdempotencyKey(key) {
		return SupplierInvoice{}, invalid("A valid Idempotency-Key is required", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	in.CreditNoteNumber = strings.TrimSpace(in.CreditNoteNumber)
	in.Reason = strings.TrimSpace(in.Reason)
	if in.CreditNoteNumber == "" || len(in.CreditNoteNumber) > 100 || !domain.ValidDate(in.CreditDate) ||
		in.SubtotalCents < 0 || in.TaxCents < 0 || in.SubtotalCents > math.MaxInt64-in.TaxCents ||
		in.SubtotalCents+in.TaxCents <= 0 || in.Reason == "" || len(in.Reason) > 1000 {
		return SupplierInvoice{}, invalid("A valid credit note number, date, positive total and reason are required", map[string]string{
			"creditNoteNumber": "Required, up to 100 characters", "creditDate": "Must be YYYY-MM-DD",
			"subtotalCents": "Must be zero or greater", "taxCents": "Must be zero or greater", "reason": "Required, up to 1000 characters",
		})
	}
	fingerprint, err := supplierCreditNoteFingerprint(invoiceID, in)
	if err != nil {
		return SupplierInvoice{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierInvoice{}, err
	}
	defer tx.Rollback()

	var existingID, existingFingerprint, existingInvoiceID string
	err = tx.QueryRow("SELECT id,request_fingerprint,supplier_invoice_id FROM supplier_credit_notes WHERE idempotency_key=?", key).
		Scan(&existingID, &existingFingerprint, &existingInvoiceID)
	if err == nil {
		if existingFingerprint != fingerprint || existingInvoiceID != invoiceID {
			return SupplierInvoice{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different supplier credit note")
		}
		value, err := getSupplierInvoice(tx, invoiceID)
		if err != nil {
			return SupplierInvoice{}, err
		}
		if err := tx.Commit(); err != nil {
			return SupplierInvoice{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoice{}, err
	}

	value, err := getSupplierInvoice(tx, invoiceID)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if value.Status == "voided" || value.BalanceCents <= 0 {
		return SupplierInvoice{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_NOT_CREDITABLE", "Only supplier invoices with an outstanding balance can receive a credit note")
	}
	var duplicateNumber int
	if err := tx.QueryRow("SELECT COUNT(*) FROM supplier_credit_notes WHERE supplier_id=? AND credit_note_number=? COLLATE NOCASE", value.SupplierID, in.CreditNoteNumber).Scan(&duplicateNumber); err != nil {
		return SupplierInvoice{}, err
	}
	if duplicateNumber > 0 {
		return SupplierInvoice{}, appErr(http.StatusConflict, "SUPPLIER_CREDIT_NOTE_NUMBER_EXISTS", "This supplier credit note number is already recorded")
	}
	total := in.SubtotalCents + in.TaxCents
	if total > value.BalanceCents {
		return SupplierInvoice{}, appErr(http.StatusUnprocessableEntity, "SUPPLIER_CREDIT_NOTE_EXCEEDS_BALANCE",
			fmt.Sprintf("Credit note total of %d cents exceeds the outstanding invoice balance of %d cents", total, value.BalanceCents))
	}
	now := nowISO()
	creditID := newID("scn")
	if _, err := tx.Exec(`INSERT INTO supplier_credit_notes(
		id,supplier_invoice_id,supplier_id,purchase_id,credit_note_number,credit_date,subtotal_cents,tax_cents,total_cents,reason,idempotency_key,request_fingerprint,created_at
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, creditID, invoiceID, value.SupplierID, value.PurchaseID, in.CreditNoteNumber, in.CreditDate, in.SubtotalCents, in.TaxCents, total, in.Reason, key, fingerprint, now); err != nil {
		return SupplierInvoice{}, err
	}
	detail, _ := json.Marshal(map[string]any{"supplierInvoiceId": invoiceID, "creditNoteNumber": in.CreditNoteNumber, "subtotalCents": in.SubtotalCents, "taxCents": in.TaxCents, "totalCents": total, "reason": in.Reason})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_credit_note_created", creditID, string(detail)); err != nil {
		return SupplierInvoice{}, err
	}
	updated, err := getSupplierInvoice(tx, invoiceID)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierInvoice{}, err
	}
	return updated, nil
}

func (s *Service) VoidSupplierInvoice(id, reason string) (SupplierInvoice, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 1000 {
		return SupplierInvoice{}, invalid("A reason up to 1000 characters is required", map[string]string{"reason": "Required"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierInvoice{}, err
	}
	defer tx.Rollback()
	value, err := getSupplierInvoice(tx, id)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if value.Status == "voided" {
		if value.VoidReason == reason {
			if err := tx.Commit(); err != nil {
				return SupplierInvoice{}, err
			}
			return value, nil
		}
		return SupplierInvoice{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_NOT_VOIDABLE", "Supplier invoice is already voided for a different reason")
	}
	if value.Status != "unpaid" || value.PaidCents != 0 || value.CreditedCents != 0 {
		return SupplierInvoice{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_NOT_VOIDABLE", "Only unpaid supplier invoices without payments or credit notes can be voided")
	}
	now := nowISO()
	if _, err := tx.Exec("UPDATE supplier_invoices SET status='voided',void_reason=?,updated_at=? WHERE id=?", reason, now, id); err != nil {
		return SupplierInvoice{}, err
	}
	detail, _ := json.Marshal(map[string]any{"reason": reason})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_invoice_voided", id, string(detail)); err != nil {
		return SupplierInvoice{}, err
	}
	updated, err := getSupplierInvoice(tx, id)
	if err != nil {
		return SupplierInvoice{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierInvoice{}, err
	}
	return updated, nil
}

func getSupplierInvoice(q queryer, id string) (SupplierInvoice, error) {
	var value SupplierInvoice
	err := q.QueryRow(`SELECT si.id,si.supplier_id,s.name,si.purchase_id,p.reference,
		si.invoice_number,si.invoice_date,si.due_date,si.currency,si.subtotal_cents,si.tax_cents,
		si.total_cents,
		COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=si.id),0)
		  - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=si.id),0),
		COALESCE((SELECT SUM(sc.total_cents) FROM supplier_credit_notes sc WHERE sc.supplier_invoice_id=si.id),0),
		si.status,si.notes,si.void_reason,si.created_at,si.updated_at
		FROM supplier_invoices si
		JOIN suppliers s ON s.id=si.supplier_id
		JOIN purchases p ON p.id=si.purchase_id
		WHERE si.id=?`, id).Scan(
		&value.ID, &value.SupplierID, &value.SupplierName, &value.PurchaseID, &value.PurchaseReference,
		&value.InvoiceNumber, &value.InvoiceDate, &value.DueDate, &value.Currency, &value.SubtotalCents, &value.TaxCents,
		&value.TotalCents, &value.PaidCents, &value.CreditedCents, &value.Status, &value.Notes, &value.VoidReason, &value.CreatedAt, &value.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierInvoice{}, notFound("Supplier invoice", id)
		}
		return SupplierInvoice{}, err
	}
	value.BalanceCents = value.TotalCents - value.PaidCents - value.CreditedCents
	value.Payments = make([]SupplierPayment, 0)
	paymentRows, err := q.Query(`SELECT sp.id,sp.supplier_invoice_id,sp.supplier_id,sp.date,sp.amount_cents,sp.method,sp.reference,sp.notes,sp.created_at,
		COALESCE(sp.payment_batch_id,''),COALESCE(b.reference,''),
		COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_payment_id=sp.id),0)
		FROM supplier_payments sp LEFT JOIN supplier_payment_batches b ON b.id=sp.payment_batch_id
		WHERE sp.supplier_invoice_id=? ORDER BY sp.rowid`, id)
	if err != nil {
		return SupplierInvoice{}, err
	}
	for paymentRows.Next() {
		var payment SupplierPayment
		if err := paymentRows.Scan(&payment.ID, &payment.SupplierInvoiceID, &payment.SupplierID, &payment.Date,
			&payment.AmountCents, &payment.Method, &payment.Reference, &payment.Notes, &payment.CreatedAt, &payment.PaymentBatchID, &payment.PaymentBatchReference, &payment.ReversedCents); err != nil {
			paymentRows.Close()
			return SupplierInvoice{}, err
		}
		payment.Reversals = make([]SupplierPaymentReversal, 0)
		value.Payments = append(value.Payments, payment)
	}
	if err := paymentRows.Err(); err != nil {
		paymentRows.Close()
		return SupplierInvoice{}, err
	}
	if err := paymentRows.Close(); err != nil {
		return SupplierInvoice{}, err
	}
	for i := range value.Payments {
		reversalRows, err := q.Query(`SELECT id,supplier_payment_id,supplier_invoice_id,supplier_id,date,amount_cents,reason,created_at
			FROM supplier_payment_reversals WHERE supplier_payment_id=? ORDER BY rowid`, value.Payments[i].ID)
		if err != nil {
			return SupplierInvoice{}, err
		}
		for reversalRows.Next() {
			var reversal SupplierPaymentReversal
			if err := reversalRows.Scan(&reversal.ID, &reversal.SupplierPaymentID, &reversal.SupplierInvoiceID, &reversal.SupplierID, &reversal.Date, &reversal.AmountCents, &reversal.Reason, &reversal.CreatedAt); err != nil {
				reversalRows.Close()
				return SupplierInvoice{}, err
			}
			value.Payments[i].Reversals = append(value.Payments[i].Reversals, reversal)
		}
		if err := reversalRows.Err(); err != nil {
			reversalRows.Close()
			return SupplierInvoice{}, err
		}
		if err := reversalRows.Close(); err != nil {
			return SupplierInvoice{}, err
		}
	}
	value.CreditNotes = make([]SupplierCreditNote, 0)
	creditRows, err := q.Query(`SELECT id,supplier_invoice_id,supplier_id,purchase_id,credit_note_number,credit_date,subtotal_cents,tax_cents,total_cents,reason,created_at
		FROM supplier_credit_notes WHERE supplier_invoice_id=? ORDER BY rowid`, id)
	if err != nil {
		return SupplierInvoice{}, err
	}
	for creditRows.Next() {
		var credit SupplierCreditNote
		if err := creditRows.Scan(&credit.ID, &credit.SupplierInvoiceID, &credit.SupplierID, &credit.PurchaseID, &credit.CreditNoteNumber, &credit.CreditDate, &credit.SubtotalCents, &credit.TaxCents, &credit.TotalCents, &credit.Reason, &credit.CreatedAt); err != nil {
			creditRows.Close()
			return SupplierInvoice{}, err
		}
		value.CreditNotes = append(value.CreditNotes, credit)
	}
	if err := creditRows.Err(); err != nil {
		creditRows.Close()
		return SupplierInvoice{}, err
	}
	if err := creditRows.Close(); err != nil {
		return SupplierInvoice{}, err
	}
	value.Events = make([]SupplierInvoiceEvent, 0)
	eventRows, err := q.Query(`SELECT id,supplier_invoice_id,from_status,to_status,note,occurred_at
		FROM supplier_invoice_events WHERE supplier_invoice_id=? ORDER BY rowid`, id)
	if err != nil {
		return SupplierInvoice{}, err
	}
	for eventRows.Next() {
		var event SupplierInvoiceEvent
		var fromStatus sql.NullString
		if err := eventRows.Scan(&event.ID, &event.SupplierInvoiceID, &fromStatus, &event.ToStatus, &event.Note, &event.OccurredAt); err != nil {
			eventRows.Close()
			return SupplierInvoice{}, err
		}
		if fromStatus.Valid {
			event.FromStatus = &fromStatus.String
		}
		value.Events = append(value.Events, event)
	}
	if err := eventRows.Err(); err != nil {
		eventRows.Close()
		return SupplierInvoice{}, err
	}
	if err := eventRows.Close(); err != nil {
		return SupplierInvoice{}, err
	}
	return value, nil
}
