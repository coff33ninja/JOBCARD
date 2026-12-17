package api

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jobcard/internal/core"
)

type supplierUpload struct {
	filename  string
	extension string
	mimeType  string
	data      []byte
	hash      string
}

func readSupplierUpload(w http.ResponseWriter, r *http.Request, label string) (supplierUpload, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxContractDocumentBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return supplierUpload{}, &core.AppError{Status: http.StatusRequestEntityTooLarge, Code: "UPLOAD_TOO_LARGE", Message: "Upload exceeds the 10 MB file limit"}
		}
		return supplierUpload{}, &core.AppError{Status: http.StatusBadRequest, Code: "INVALID_MULTIPART", Message: "A valid multipart upload is required"}
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return supplierUpload{}, &core.AppError{Status: http.StatusBadRequest, Code: "FILE_REQUIRED", Message: "Choose a " + label + " file"}
	}
	defer file.Close()
	_, params, dispositionErr := mime.ParseMediaType(header.Header.Get("Content-Disposition"))
	name := strings.TrimSpace(params["filename"])
	if dispositionErr != nil || name == "" || strings.ContainsAny(name, "/\\") || filepath.Base(name) != name || strings.Contains(name, "..") {
		return supplierUpload{}, &core.AppError{Status: http.StatusBadRequest, Code: "INVALID_FILENAME", Message: "Filename must not contain path components"}
	}
	name = cleanUploadFilename(name)
	if name == "" || len(name) > 180 {
		return supplierUpload{}, &core.AppError{Status: http.StatusBadRequest, Code: "INVALID_FILENAME", Message: "Filename is empty or too long"}
	}
	ext := strings.ToLower(filepath.Ext(name))
	expected, ok := contractDocumentTypes[ext]
	if !ok {
		return supplierUpload{}, &core.AppError{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_MEDIA_TYPE", Message: "Only PDF, PNG, JPEG and WebP files are accepted"}
	}
	data, err := io.ReadAll(io.LimitReader(file, maxContractDocumentBytes+1))
	if err != nil {
		return supplierUpload{}, &core.AppError{Status: http.StatusBadRequest, Code: "UPLOAD_READ_FAILED", Message: "Could not read uploaded file"}
	}
	if len(data) == 0 {
		return supplierUpload{}, &core.AppError{Status: http.StatusBadRequest, Code: "EMPTY_FILE", Message: "Uploaded file is empty"}
	}
	if len(data) > maxContractDocumentBytes {
		return supplierUpload{}, &core.AppError{Status: http.StatusRequestEntityTooLarge, Code: "UPLOAD_TOO_LARGE", Message: "Upload exceeds the 10 MB file limit"}
	}
	detected := sniffContractDocument(data)
	if detected == "" || detected != expected {
		return supplierUpload{}, &core.AppError{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_MEDIA_TYPE", Message: "File contents do not match an accepted file type and extension"}
	}
	sum := sha256.Sum256(data)
	return supplierUpload{filename: name, extension: ext, mimeType: detected, data: data, hash: hex.EncodeToString(sum[:])}, nil
}

func writeSupplierAttachment(target string, data []byte) error {
	if err := core.EnsurePrivateDir(filepath.Dir(target)); err != nil {
		return fmt.Errorf("prepare private supplier attachment directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".upload-*.tmp")
	if err != nil {
		return fmt.Errorf("create private supplier attachment: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return fmt.Errorf("restrict supplier attachment permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write supplier attachment: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("flush supplier attachment: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close supplier attachment: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("publish supplier attachment: %w", err)
	}
	return nil
}

func resolveSupplierAttachment(dataDir, storagePath string) (string, os.FileInfo, error) {
	if storagePath == "" || filepath.IsAbs(filepath.FromSlash(storagePath)) || strings.Contains(storagePath, "..") || strings.Contains(storagePath, "\\") {
		return "", nil, os.ErrNotExist
	}
	root, err := filepath.Abs(filepath.Join(dataDir, "attachments"))
	if err != nil {
		return "", nil, err
	}
	candidate, err := filepath.Abs(filepath.Join(dataDir, filepath.FromSlash(storagePath)))
	if err != nil {
		return "", nil, err
	}
	rel, err := filepath.Rel(root, candidate)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", nil, os.ErrNotExist
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, os.ErrNotExist
	}
	realFile, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", nil, os.ErrNotExist
	}
	realRel, err := filepath.Rel(realRoot, realFile)
	if err != nil || realRel == ".." || filepath.IsAbs(realRel) || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
		return "", nil, os.ErrNotExist
	}
	info, err := os.Lstat(candidate)
	if err != nil || !info.Mode().IsRegular() {
		return "", nil, os.ErrNotExist
	}
	return realFile, info, nil
}

func verifySupplierAttachment(dataDir, storagePath string, size int64, hash, mimeType string) (string, os.FileInfo, bool) {
	path, info, err := resolveSupplierAttachment(dataDir, storagePath)
	if err != nil || info.Size() != size {
		return "", nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil, false
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != size || hex.EncodeToString(sum[:]) != hash || sniffContractDocument(data) != mimeType {
		return "", nil, false
	}
	return path, info, true
}

func downloadSupplierAttachment(w http.ResponseWriter, r *http.Request, dataDir, storagePath, filename, mimeType string, size int64, hash, kind string) {
	path, info, ok := verifySupplierAttachment(dataDir, storagePath, size, hash, mimeType)
	if !ok {
		writeErr(w, &core.AppError{Status: http.StatusConflict, Code: strings.ToUpper(kind) + "_INTEGRITY_FAILED", Message: "Attachment is missing or failed its integrity check"})
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeErr(w, fmt.Errorf("read private supplier attachment: %w", err))
		return
	}
	disposition := mime.FormatMediaType("inline", map[string]string{"filename": filename})
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none';")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, filename, info.ModTime(), bytes.NewReader(data))
}

func newSupplierAttachmentID(prefix string) (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + "-" + hex.EncodeToString(b[:]), nil
}

func (s *Server) listSupplierInvoiceDocuments(w http.ResponseWriter, r *http.Request) {
	items, err := s.Svc.ListSupplierInvoiceDocuments(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) uploadSupplierInvoiceDocument(w http.ResponseWriter, r *http.Request) {
	invoice, err := s.Svc.GetSupplierInvoice(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	upload, err := readSupplierUpload(w, r, "supplier invoice")
	if err != nil {
		writeErr(w, err)
		return
	}
	existing, err := s.Svc.ListSupplierInvoiceDocuments(invoice.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, item := range existing {
		if item.SHA256 == upload.hash && item.SizeBytes == int64(len(upload.data)) && item.MimeType == upload.mimeType {
			if _, _, ok := verifySupplierAttachment(s.Svc.DataDir, item.StoragePath, item.SizeBytes, item.SHA256, item.MimeType); ok {
				writeJSON(w, http.StatusOK, item)
				return
			}
		}
	}
	id, err := newSupplierAttachmentID("sidoc")
	if err != nil {
		writeErr(w, err)
		return
	}
	relative := filepath.ToSlash(filepath.Join("attachments", "suppliers", invoice.SupplierID, "purchases", invoice.PurchaseID, "invoices", invoice.ID, id+upload.extension))
	target := filepath.Join(s.Svc.DataDir, filepath.FromSlash(relative))
	if err := writeSupplierAttachment(target, upload.data); err != nil {
		writeErr(w, err)
		return
	}
	doc := core.SupplierInvoiceDocument{ID: id, SupplierInvoiceID: invoice.ID, SupplierID: invoice.SupplierID, PurchaseID: invoice.PurchaseID,
		OriginalFilename: upload.filename, StoragePath: relative, MimeType: upload.mimeType, SizeBytes: int64(len(upload.data)), SHA256: upload.hash, UploadedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := s.Svc.CreateSupplierInvoiceDocument(doc); err != nil {
		_ = os.Remove(target)
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) downloadSupplierInvoiceDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.Svc.GetSupplierInvoiceDocument(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	downloadSupplierAttachment(w, r, s.Svc.DataDir, doc.StoragePath, doc.OriginalFilename, doc.MimeType, doc.SizeBytes, doc.SHA256, "supplier_invoice_document")
}

func (s *Server) listSupplierPaymentProofs(w http.ResponseWriter, r *http.Request) {
	invoiceID, paymentID := r.PathValue("invoiceId"), r.PathValue("paymentId")
	payment, err := s.Svc.GetSupplierPayment(paymentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if payment.SupplierInvoiceID != invoiceID {
		writeErr(w, &core.AppError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Supplier payment not found"})
		return
	}
	items, err := s.Svc.ListSupplierPaymentProofs(paymentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) uploadSupplierPaymentProof(w http.ResponseWriter, r *http.Request) {
	invoiceID, paymentID := r.PathValue("invoiceId"), r.PathValue("paymentId")
	invoice, err := s.Svc.GetSupplierInvoice(invoiceID)
	if err != nil {
		writeErr(w, err)
		return
	}
	payment, err := s.Svc.GetSupplierPayment(paymentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if payment.SupplierInvoiceID != invoice.ID {
		writeErr(w, &core.AppError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Supplier payment not found"})
		return
	}
	upload, err := readSupplierUpload(w, r, "supplier payment proof")
	if err != nil {
		writeErr(w, err)
		return
	}
	existing, err := s.Svc.ListSupplierPaymentProofs(paymentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, item := range existing {
		if item.SHA256 == upload.hash && item.SizeBytes == int64(len(upload.data)) && item.MimeType == upload.mimeType {
			if _, _, ok := verifySupplierAttachment(s.Svc.DataDir, item.StoragePath, item.SizeBytes, item.SHA256, item.MimeType); ok {
				writeJSON(w, http.StatusOK, item)
				return
			}
		}
	}
	id, err := newSupplierAttachmentID("sproof")
	if err != nil {
		writeErr(w, err)
		return
	}
	relative := filepath.ToSlash(filepath.Join("attachments", "suppliers", invoice.SupplierID, "purchases", invoice.PurchaseID, "payments", payment.ID, id+upload.extension))
	target := filepath.Join(s.Svc.DataDir, filepath.FromSlash(relative))
	if err := writeSupplierAttachment(target, upload.data); err != nil {
		writeErr(w, err)
		return
	}
	proof := core.SupplierPaymentProof{ID: id, SupplierPaymentID: payment.ID, SupplierInvoiceID: invoice.ID, SupplierID: invoice.SupplierID, PurchaseID: invoice.PurchaseID,
		OriginalFilename: upload.filename, StoragePath: relative, MimeType: upload.mimeType, SizeBytes: int64(len(upload.data)), SHA256: upload.hash, UploadedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := s.Svc.CreateSupplierPaymentProof(proof); err != nil {
		_ = os.Remove(target)
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, proof)
}

func (s *Server) downloadSupplierPaymentProof(w http.ResponseWriter, r *http.Request) {
	proof, err := s.Svc.GetSupplierPaymentProof(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	downloadSupplierAttachment(w, r, s.Svc.DataDir, proof.StoragePath, proof.OriginalFilename, proof.MimeType, proof.SizeBytes, proof.SHA256, "supplier_payment_proof")
}
