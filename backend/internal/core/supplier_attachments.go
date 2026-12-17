package core

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
)

type SupplierInvoiceDocument struct {
	ID                string `json:"id"`
	SupplierInvoiceID string `json:"supplierInvoiceId"`
	SupplierID        string `json:"supplierId"`
	PurchaseID        string `json:"purchaseId"`
	OriginalFilename  string `json:"originalFilename"`
	StoragePath       string `json:"-"`
	MimeType          string `json:"mimeType"`
	SizeBytes         int64  `json:"sizeBytes"`
	SHA256            string `json:"sha256"`
	UploadedAt        string `json:"uploadedAt"`
}

type SupplierPaymentProof struct {
	ID                string `json:"id"`
	SupplierPaymentID string `json:"supplierPaymentId"`
	SupplierInvoiceID string `json:"supplierInvoiceId"`
	SupplierID        string `json:"supplierId"`
	PurchaseID        string `json:"purchaseId"`
	OriginalFilename  string `json:"originalFilename"`
	StoragePath       string `json:"-"`
	MimeType          string `json:"mimeType"`
	SizeBytes         int64  `json:"sizeBytes"`
	SHA256            string `json:"sha256"`
	UploadedAt        string `json:"uploadedAt"`
}

func (s *Service) GetSupplierInvoice(id string) (SupplierInvoice, error) {
	return getSupplierInvoice(s.DB, id)
}

func (s *Service) GetSupplierPayment(id string) (SupplierPayment, error) {
	var payment SupplierPayment
	err := s.DB.QueryRow(`SELECT id,supplier_invoice_id,supplier_id,date,amount_cents,method,reference,notes,created_at
		FROM supplier_payments WHERE id=?`, id).Scan(
		&payment.ID, &payment.SupplierInvoiceID, &payment.SupplierID, &payment.Date,
		&payment.AmountCents, &payment.Method, &payment.Reference, &payment.Notes, &payment.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SupplierPayment{}, notFound("Supplier payment", id)
	}
	return payment, err
}

func (s *Service) CreateSupplierInvoiceDocument(doc SupplierInvoiceDocument) error {
	if doc.ID == "" || doc.SupplierInvoiceID == "" || doc.SupplierID == "" || doc.PurchaseID == "" ||
		doc.OriginalFilename == "" || len(doc.OriginalFilename) > 180 || strings.ContainsAny(doc.OriginalFilename, "/\\\\") ||
		doc.StoragePath == "" || doc.SizeBytes < 1 || doc.SizeBytes > 10*1024*1024 || len(doc.SHA256) != 64 ||
		(doc.MimeType != "application/pdf" && doc.MimeType != "image/png" && doc.MimeType != "image/jpeg" && doc.MimeType != "image/webp") {
		return invalid("Invalid supplier invoice document metadata", map[string]string{"file": "Invalid file metadata"})
	}
	expectedPrefix := filepath.ToSlash(filepath.Join("attachments", "suppliers", doc.SupplierID, "purchases", doc.PurchaseID, "invoices", doc.SupplierInvoiceID)) + "/"
	if !strings.HasPrefix(doc.StoragePath, expectedPrefix) || strings.Contains(doc.StoragePath, "..") || strings.Contains(doc.StoragePath, "\\\\") {
		return invalid("Invalid supplier invoice document storage path", map[string]string{"file": "Unsafe storage path"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO supplier_invoice_documents(
		id,supplier_invoice_id,supplier_id,purchase_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at
	) VALUES(?,?,?,?,?,?,?,?,?,?)`, doc.ID, doc.SupplierInvoiceID, doc.SupplierID, doc.PurchaseID,
		doc.OriginalFilename, doc.StoragePath, doc.MimeType, doc.SizeBytes, doc.SHA256, doc.UploadedAt)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)",
		doc.UploadedAt, "api", "supplier_invoice_document_uploaded", doc.ID, "{}"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListSupplierInvoiceDocuments(invoiceID string) ([]SupplierInvoiceDocument, error) {
	if _, err := getSupplierInvoice(s.DB, invoiceID); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT id,supplier_invoice_id,supplier_id,purchase_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at
		FROM supplier_invoice_documents WHERE supplier_invoice_id=? ORDER BY uploaded_at DESC,rowid DESC`, invoiceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SupplierInvoiceDocument, 0)
	for rows.Next() {
		var doc SupplierInvoiceDocument
		if err := rows.Scan(&doc.ID, &doc.SupplierInvoiceID, &doc.SupplierID, &doc.PurchaseID, &doc.OriginalFilename,
			&doc.StoragePath, &doc.MimeType, &doc.SizeBytes, &doc.SHA256, &doc.UploadedAt); err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, rows.Err()
}

func (s *Service) GetSupplierInvoiceDocument(id string) (SupplierInvoiceDocument, error) {
	var doc SupplierInvoiceDocument
	err := s.DB.QueryRow(`SELECT id,supplier_invoice_id,supplier_id,purchase_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at
		FROM supplier_invoice_documents WHERE id=?`, id).Scan(
		&doc.ID, &doc.SupplierInvoiceID, &doc.SupplierID, &doc.PurchaseID, &doc.OriginalFilename,
		&doc.StoragePath, &doc.MimeType, &doc.SizeBytes, &doc.SHA256, &doc.UploadedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoiceDocument{}, notFound("Supplier invoice document", id)
	}
	return doc, err
}

func (s *Service) CreateSupplierPaymentProof(proof SupplierPaymentProof) error {
	if proof.ID == "" || proof.SupplierPaymentID == "" || proof.SupplierInvoiceID == "" || proof.SupplierID == "" || proof.PurchaseID == "" ||
		proof.OriginalFilename == "" || len(proof.OriginalFilename) > 180 || strings.ContainsAny(proof.OriginalFilename, "/\\\\") ||
		proof.StoragePath == "" || proof.SizeBytes < 1 || proof.SizeBytes > 10*1024*1024 || len(proof.SHA256) != 64 ||
		(proof.MimeType != "application/pdf" && proof.MimeType != "image/png" && proof.MimeType != "image/jpeg" && proof.MimeType != "image/webp") {
		return invalid("Invalid supplier payment proof metadata", map[string]string{"file": "Invalid file metadata"})
	}
	expectedPrefix := filepath.ToSlash(filepath.Join("attachments", "suppliers", proof.SupplierID, "purchases", proof.PurchaseID, "payments", proof.SupplierPaymentID)) + "/"
	if !strings.HasPrefix(proof.StoragePath, expectedPrefix) || strings.Contains(proof.StoragePath, "..") || strings.Contains(proof.StoragePath, "\\\\") {
		return invalid("Invalid supplier payment proof storage path", map[string]string{"file": "Unsafe storage path"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO supplier_payment_proofs(
		id,supplier_payment_id,supplier_invoice_id,supplier_id,purchase_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at
	) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, proof.ID, proof.SupplierPaymentID, proof.SupplierInvoiceID, proof.SupplierID, proof.PurchaseID,
		proof.OriginalFilename, proof.StoragePath, proof.MimeType, proof.SizeBytes, proof.SHA256, proof.UploadedAt)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)",
		proof.UploadedAt, "api", "supplier_payment_proof_uploaded", proof.ID, "{}"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListSupplierPaymentProofs(paymentID string) ([]SupplierPaymentProof, error) {
	if _, err := s.GetSupplierPayment(paymentID); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT id,supplier_payment_id,supplier_invoice_id,supplier_id,purchase_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at
		FROM supplier_payment_proofs WHERE supplier_payment_id=? ORDER BY uploaded_at DESC,rowid DESC`, paymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SupplierPaymentProof, 0)
	for rows.Next() {
		var proof SupplierPaymentProof
		if err := rows.Scan(&proof.ID, &proof.SupplierPaymentID, &proof.SupplierInvoiceID, &proof.SupplierID, &proof.PurchaseID,
			&proof.OriginalFilename, &proof.StoragePath, &proof.MimeType, &proof.SizeBytes, &proof.SHA256, &proof.UploadedAt); err != nil {
			return nil, err
		}
		out = append(out, proof)
	}
	return out, rows.Err()
}

func (s *Service) GetSupplierPaymentProof(id string) (SupplierPaymentProof, error) {
	var proof SupplierPaymentProof
	err := s.DB.QueryRow(`SELECT id,supplier_payment_id,supplier_invoice_id,supplier_id,purchase_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at
		FROM supplier_payment_proofs WHERE id=?`, id).Scan(
		&proof.ID, &proof.SupplierPaymentID, &proof.SupplierInvoiceID, &proof.SupplierID, &proof.PurchaseID,
		&proof.OriginalFilename, &proof.StoragePath, &proof.MimeType, &proof.SizeBytes, &proof.SHA256, &proof.UploadedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SupplierPaymentProof{}, notFound("Supplier payment proof", id)
	}
	return proof, err
}
