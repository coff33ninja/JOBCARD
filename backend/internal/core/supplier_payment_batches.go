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

type SupplierPaymentBatchAllocationInput struct {
	SupplierInvoiceID string `json:"supplierInvoiceId"`
	AmountCents       int64  `json:"amountCents"`
}

type SupplierPaymentBatchInput struct {
	Date           string                                `json:"date"`
	Method         string                                `json:"method"`
	Reference      string                                `json:"reference"`
	Notes          string                                `json:"notes"`
	Allocations    []SupplierPaymentBatchAllocationInput `json:"allocations"`
	IdempotencyKey string                                `json:"-"`
}

type SupplierPaymentBatchAllocation struct {
	ID                string `json:"id"`
	PaymentBatchID    string `json:"paymentBatchId"`
	SupplierPaymentID string `json:"supplierPaymentId"`
	SupplierInvoiceID string `json:"supplierInvoiceId"`
	InvoiceNumber     string `json:"invoiceNumber"`
	PurchaseReference string `json:"purchaseReference"`
	AmountCents       int64  `json:"amountCents"`
	CreatedAt         string `json:"createdAt"`
}

type SupplierPaymentBatch struct {
	ID               string                           `json:"id"`
	SupplierID       string                           `json:"supplierId"`
	SupplierName     string                           `json:"supplierName"`
	Date             string                           `json:"date"`
	TotalAmountCents int64                            `json:"totalAmountCents"`
	Method           string                           `json:"method"`
	Reference        string                           `json:"reference"`
	Notes            string                           `json:"notes"`
	Status           string                           `json:"status"`
	CreatedAt        string                           `json:"createdAt"`
	Allocations      []SupplierPaymentBatchAllocation `json:"allocations"`
}

func supplierPaymentBatchFingerprint(supplierID string, in SupplierPaymentBatchInput) (string, error) {
	payload, err := json.Marshal(struct {
		SupplierID string
		Input      SupplierPaymentBatchInput
	}{supplierID, in})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) CreateSupplierPaymentBatch(supplierID string, in SupplierPaymentBatchInput) (SupplierPaymentBatch, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if in.IdempotencyKey != key || !validIdempotencyKey(key) {
		return SupplierPaymentBatch{}, invalid("A valid Idempotency-Key is required", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	in.Method = strings.TrimSpace(in.Method)
	if in.Method == "" {
		in.Method = "EFT"
	}
	switch in.Method {
	case "Cash", "EFT", "Card", "SnapScan", "Zapper", "Other":
	default:
		return SupplierPaymentBatch{}, invalid("Unsupported supplier payment method", map[string]string{"method": "Choose Cash, EFT, Card, SnapScan, Zapper or Other"})
	}
	in.Reference = strings.TrimSpace(in.Reference)
	in.Notes = strings.TrimSpace(in.Notes)
	if !domain.ValidDate(in.Date) {
		return SupplierPaymentBatch{}, invalid("A valid supplier payment date is required", map[string]string{"date": "Must be YYYY-MM-DD"})
	}
	if len(in.Allocations) < 2 || len(in.Allocations) > 100 {
		return SupplierPaymentBatch{}, invalid("A supplier payment batch must allocate to 2–100 invoices", map[string]string{"allocations": "Choose at least two invoices (maximum 100)"})
	}
	seen := make(map[string]bool, len(in.Allocations))
	var total int64
	for i := range in.Allocations {
		in.Allocations[i].SupplierInvoiceID = strings.TrimSpace(in.Allocations[i].SupplierInvoiceID)
		allocation := in.Allocations[i]
		if allocation.SupplierInvoiceID == "" || allocation.AmountCents <= 0 {
			return SupplierPaymentBatch{}, invalid("Every allocation needs an invoice and positive amount", map[string]string{fmt.Sprintf("allocations.%d", i): "Invoice and positive amount are required"})
		}
		if seen[allocation.SupplierInvoiceID] {
			return SupplierPaymentBatch{}, invalid("Each supplier invoice may appear only once in a payment batch", map[string]string{fmt.Sprintf("allocations.%d.supplierInvoiceId", i): "Duplicate invoice"})
		}
		seen[allocation.SupplierInvoiceID] = true
		if total > math.MaxInt64-allocation.AmountCents {
			return SupplierPaymentBatch{}, invalid("Supplier payment batch total exceeds supported range", map[string]string{"allocations": "Total is too large"})
		}
		total += allocation.AmountCents
	}
	if total <= 0 {
		return SupplierPaymentBatch{}, invalid("Supplier payment batch total must be positive", map[string]string{"allocations": "Total must be positive"})
	}
	fingerprint, err := supplierPaymentBatchFingerprint(supplierID, in)
	if err != nil {
		return SupplierPaymentBatch{}, err
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierPaymentBatch{}, err
	}
	defer tx.Rollback()

	var existingID, existingFingerprint string
	err = tx.QueryRow("SELECT id,request_fingerprint FROM supplier_payment_batches WHERE idempotency_key=?", key).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return SupplierPaymentBatch{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different supplier payment batch")
		}
		value, loadErr := getSupplierPaymentBatch(tx, existingID)
		if loadErr != nil {
			return SupplierPaymentBatch{}, loadErr
		}
		if err := tx.Commit(); err != nil {
			return SupplierPaymentBatch{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierPaymentBatch{}, err
	}
	var supplierName string
	if err := tx.QueryRow("SELECT name FROM suppliers WHERE id=?", supplierID).Scan(&supplierName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierPaymentBatch{}, notFound("Supplier", supplierID)
		}
		return SupplierPaymentBatch{}, err
	}

	invoices := make([]SupplierInvoice, 0, len(in.Allocations))
	for _, allocation := range in.Allocations {
		invoice, loadErr := getSupplierInvoice(tx, allocation.SupplierInvoiceID)
		if loadErr != nil {
			return SupplierPaymentBatch{}, loadErr
		}
		if invoice.SupplierID != supplierID {
			return SupplierPaymentBatch{}, appErr(http.StatusConflict, "SUPPLIER_PAYMENT_INVOICE_MISMATCH", "Every invoice in a supplier payment batch must belong to the selected supplier")
		}
		if (invoice.Status != "unpaid" && invoice.Status != "partially_paid") || invoice.BalanceCents <= 0 {
			return SupplierPaymentBatch{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_NOT_ALLOCATABLE", "Voided or settled supplier invoices cannot receive another payment allocation")
		}
		if allocation.AmountCents > invoice.BalanceCents {
			return SupplierPaymentBatch{}, appErr(http.StatusUnprocessableEntity, "SUPPLIER_OVERPAYMENT_REJECTED", fmt.Sprintf("Allocation of %d cents exceeds invoice %s outstanding balance of %d cents", allocation.AmountCents, invoice.InvoiceNumber, invoice.BalanceCents))
		}
		invoices = append(invoices, invoice)
	}

	now := nowISO()
	batchID := newID("spbatch")
	if _, err := tx.Exec(`INSERT INTO supplier_payment_batches(id,supplier_id,date,total_amount_cents,method,reference,notes,status,idempotency_key,request_fingerprint,created_at)
		VALUES(?,?,?,?,?,?,?,'pending',?,?,?)`, batchID, supplierID, in.Date, total, in.Method, in.Reference, in.Notes, key, fingerprint, now); err != nil {
		return SupplierPaymentBatch{}, err
	}

	for i, allocation := range in.Allocations {
		invoice := invoices[i]
		paymentID := newID("spay")
		internalKey := "batch-" + batchID + "-" + invoice.ID
		paymentInput := SupplierPaymentInput{Date: in.Date, AmountCents: allocation.AmountCents, Method: in.Method, Reference: in.Reference, Notes: in.Notes, IdempotencyKey: internalKey}
		paymentFingerprint, fpErr := supplierPaymentFingerprint(invoice.ID, paymentInput)
		if fpErr != nil {
			return SupplierPaymentBatch{}, fpErr
		}
		if _, err := tx.Exec(`INSERT INTO supplier_payments(
			id,supplier_invoice_id,supplier_id,date,amount_cents,method,reference,notes,idempotency_key,request_fingerprint,created_at,payment_batch_id
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, paymentID, invoice.ID, supplierID, in.Date, allocation.AmountCents, in.Method, in.Reference, in.Notes, internalKey, paymentFingerprint, now, batchID); err != nil {
			return SupplierPaymentBatch{}, err
		}
		allocationID := newID("spalloc")
		if _, err := tx.Exec(`INSERT INTO supplier_payment_allocations(id,payment_batch_id,supplier_payment_id,supplier_invoice_id,amount_cents,created_at)
			VALUES(?,?,?,?,?,?)`, allocationID, batchID, paymentID, invoice.ID, allocation.AmountCents, now); err != nil {
			return SupplierPaymentBatch{}, err
		}
		detail, _ := json.Marshal(map[string]any{"supplierInvoiceId": invoice.ID, "supplierPaymentBatchId": batchID, "amountCents": allocation.AmountCents, "method": in.Method})
		if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_payment_recorded", paymentID, string(detail)); err != nil {
			return SupplierPaymentBatch{}, err
		}
	}
	if _, err := tx.Exec("UPDATE supplier_payment_batches SET status='posted' WHERE id=?", batchID); err != nil {
		return SupplierPaymentBatch{}, err
	}
	detail, _ := json.Marshal(map[string]any{"supplierId": supplierID, "totalAmountCents": total, "allocationCount": len(in.Allocations), "method": in.Method})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_payment_batch_recorded", batchID, string(detail)); err != nil {
		return SupplierPaymentBatch{}, err
	}
	value, err := getSupplierPaymentBatch(tx, batchID)
	if err != nil {
		return SupplierPaymentBatch{}, err
	}
	if err := tx.Commit(); err != nil {
		return SupplierPaymentBatch{}, err
	}
	return value, nil
}

func (s *Service) ListSupplierPaymentBatches(supplierID string) ([]SupplierPaymentBatch, error) {
	rows, err := s.DB.Query("SELECT id FROM supplier_payment_batches WHERE supplier_id=? AND status='posted' ORDER BY date DESC,created_at DESC LIMIT 200", supplierID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0)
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
	values := make([]SupplierPaymentBatch, 0, len(ids))
	for _, id := range ids {
		value, err := getSupplierPaymentBatch(s.DB, id)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func getSupplierPaymentBatch(q queryer, id string) (SupplierPaymentBatch, error) {
	var value SupplierPaymentBatch
	err := q.QueryRow(`SELECT b.id,b.supplier_id,s.name,b.date,b.total_amount_cents,b.method,b.reference,b.notes,b.status,b.created_at
		FROM supplier_payment_batches b JOIN suppliers s ON s.id=b.supplier_id WHERE b.id=? AND b.status='posted'`, id).Scan(
		&value.ID, &value.SupplierID, &value.SupplierName, &value.Date, &value.TotalAmountCents, &value.Method, &value.Reference, &value.Notes, &value.Status, &value.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return value, notFound("Supplier payment batch", id)
	}
	if err != nil {
		return value, err
	}
	rows, err := q.Query(`SELECT a.id,a.payment_batch_id,a.supplier_payment_id,a.supplier_invoice_id,si.invoice_number,p.reference,a.amount_cents,a.created_at
		FROM supplier_payment_allocations a JOIN supplier_invoices si ON si.id=a.supplier_invoice_id
		JOIN purchases p ON p.id=si.purchase_id WHERE a.payment_batch_id=? ORDER BY a.rowid`, id)
	if err != nil {
		return value, err
	}
	defer rows.Close()
	value.Allocations = make([]SupplierPaymentBatchAllocation, 0)
	for rows.Next() {
		var allocation SupplierPaymentBatchAllocation
		if err := rows.Scan(&allocation.ID, &allocation.PaymentBatchID, &allocation.SupplierPaymentID, &allocation.SupplierInvoiceID, &allocation.InvoiceNumber, &allocation.PurchaseReference, &allocation.AmountCents, &allocation.CreatedAt); err != nil {
			return value, err
		}
		value.Allocations = append(value.Allocations, allocation)
	}
	if err := rows.Err(); err != nil {
		return value, err
	}
	return value, nil
}
