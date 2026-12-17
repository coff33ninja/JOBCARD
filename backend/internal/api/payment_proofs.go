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

func (s *Server) listPaymentProofs(w http.ResponseWriter, r *http.Request) {
	paymentID := r.PathValue("id")
	if _, err := s.Svc.GetPaymentDocumentID(paymentID); err != nil {
		writeErr(w, err)
		return
	}
	proofs, err := s.Svc.ListPaymentProofs(paymentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, proofs)
}

func (s *Server) uploadPaymentProof(w http.ResponseWriter, r *http.Request) {
	paymentID := r.PathValue("id")
	documentID, err := s.Svc.GetPaymentDocumentID(paymentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	doc, err := s.Svc.GetDocument(documentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if doc.Type != "invoice" {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "INVALID_DOCUMENT_TYPE", Message: "Payment proofs can only be attached to invoice payments"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxContractDocumentBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeErr(w, &core.AppError{Status: http.StatusRequestEntityTooLarge, Code: "UPLOAD_TOO_LARGE", Message: "Upload exceeds the 10 MB file limit"})
			return
		}
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "INVALID_MULTIPART", Message: "A valid multipart upload is required"})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "FILE_REQUIRED", Message: "Choose a proof-of-payment file"})
		return
	}
	defer file.Close()

	_, dispositionParams, dispositionErr := mime.ParseMediaType(header.Header.Get("Content-Disposition"))
	name := strings.TrimSpace(dispositionParams["filename"])
	if dispositionErr != nil || name == "" || strings.ContainsAny(name, "/\\") || filepath.Base(name) != name || strings.Contains(name, "..") {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "INVALID_FILENAME", Message: "Filename must not contain path components"})
		return
	}
	name = cleanUploadFilename(name)
	if name == "" || len(name) > 180 {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "INVALID_FILENAME", Message: "Filename is empty or too long"})
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	expectedType, ok := contractDocumentTypes[ext]
	if !ok {
		writeErr(w, &core.AppError{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_MEDIA_TYPE", Message: "Only PDF, PNG, JPEG and WebP files are accepted"})
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxContractDocumentBytes+1))
	if err != nil {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "UPLOAD_READ_FAILED", Message: "Could not read uploaded file"})
		return
	}
	if len(data) == 0 {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "EMPTY_FILE", Message: "Uploaded file is empty"})
		return
	}
	if len(data) > maxContractDocumentBytes {
		writeErr(w, &core.AppError{Status: http.StatusRequestEntityTooLarge, Code: "UPLOAD_TOO_LARGE", Message: "Upload exceeds the 10 MB file limit"})
		return
	}
	detected := sniffContractDocument(data)
	if detected == "" || detected != expectedType {
		writeErr(w, &core.AppError{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_MEDIA_TYPE", Message: "File contents do not match an accepted file type and extension"})
		return
	}
	hash := sha256.Sum256(data)
	hashHex := hex.EncodeToString(hash[:])
	existingProofs, err := s.Svc.ListPaymentProofs(paymentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, existing := range existingProofs {
		if existing.SHA256 != hashHex || existing.SizeBytes != int64(len(data)) || existing.MimeType != detected {
			continue
		}
		root, rootErr := filepath.Abs(filepath.Join(s.Svc.DataDir, "attachments"))
		candidate, pathErr := filepath.Abs(filepath.Join(s.Svc.DataDir, filepath.FromSlash(existing.StoragePath)))
		if rootErr != nil || pathErr != nil {
			continue
		}
		rel, relErr := filepath.Rel(root, candidate)
		if relErr != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		realRoot, rootErr := filepath.EvalSymlinks(root)
		realFile, fileErr := filepath.EvalSymlinks(candidate)
		if rootErr != nil || fileErr != nil {
			continue
		}
		realRel, relErr := filepath.Rel(realRoot, realFile)
		if relErr != nil || realRel == ".." || filepath.IsAbs(realRel) || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
			continue
		}
		info, statErr := os.Stat(realFile)
		if statErr != nil || !info.Mode().IsRegular() || info.Size() != existing.SizeBytes {
			continue
		}
		existingData, readErr := os.ReadFile(realFile)
		if readErr != nil {
			continue
		}
		existingHash := sha256.Sum256(existingData)
		if hex.EncodeToString(existingHash[:]) == existing.SHA256 && sniffContractDocument(existingData) == existing.MimeType {
			writeJSON(w, http.StatusOK, existing)
			return
		}
	}

	id, err := newPaymentProofID()
	if err != nil {
		writeErr(w, err)
		return
	}
	relative := filepath.ToSlash(filepath.Join("attachments", "clients", doc.ClientID, "payments", paymentID, id+ext))
	target := filepath.Join(s.Svc.DataDir, filepath.FromSlash(relative))
	if err := core.EnsurePrivateDir(filepath.Dir(target)); err != nil {
		writeErr(w, fmt.Errorf("prepare private payment-proof directory: %w", err))
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".upload-*.tmp")
	if err != nil {
		writeErr(w, fmt.Errorf("create private payment proof: %w", err))
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		writeErr(w, fmt.Errorf("restrict payment-proof permissions: %w", err))
		return
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		writeErr(w, fmt.Errorf("write private payment proof: %w", err))
		return
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		writeErr(w, fmt.Errorf("flush private payment proof: %w", err))
		return
	}
	if err := tmp.Close(); err != nil {
		writeErr(w, fmt.Errorf("close private payment proof: %w", err))
		return
	}
	if err := os.Rename(tmpPath, target); err != nil {
		writeErr(w, fmt.Errorf("publish private payment proof: %w", err))
		return
	}
	proof := core.PaymentProof{
		ID: id, PaymentID: paymentID, OriginalFilename: name, StoragePath: relative,
		MimeType: detected, SizeBytes: int64(len(data)), SHA256: hashHex,
		UploadedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.Svc.CreatePaymentProof(proof); err != nil {
		_ = os.Remove(target)
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, proof)
}

func (s *Server) downloadPaymentProof(w http.ResponseWriter, r *http.Request) {
	proof, err := s.Svc.GetPaymentProof(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	root, err := filepath.Abs(filepath.Join(s.Svc.DataDir, "attachments"))
	if err != nil {
		writeErr(w, fmt.Errorf("resolve payment-proof root: %w", err))
		return
	}
	candidate := filepath.Join(s.Svc.DataDir, filepath.FromSlash(proof.StoragePath))
	absolute, err := filepath.Abs(candidate)
	if err != nil {
		writeErr(w, fmt.Errorf("resolve payment-proof path: %w", err))
		return
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		writeErr(w, &core.AppError{Status: http.StatusNotFound, Code: "PAYMENT_PROOF_NOT_FOUND", Message: "Payment proof is unavailable"})
		return
	}
	realRoot, rootErr := filepath.EvalSymlinks(root)
	realFile, fileErr := filepath.EvalSymlinks(absolute)
	if rootErr != nil || fileErr != nil {
		writeErr(w, &core.AppError{Status: http.StatusNotFound, Code: "PAYMENT_PROOF_NOT_FOUND", Message: "Payment proof is unavailable"})
		return
	}
	realRel, err := filepath.Rel(realRoot, realFile)
	if err != nil || realRel == ".." || filepath.IsAbs(realRel) || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
		writeErr(w, &core.AppError{Status: http.StatusNotFound, Code: "PAYMENT_PROOF_NOT_FOUND", Message: "Payment proof is unavailable"})
		return
	}
	info, err := os.Stat(realFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() != proof.SizeBytes {
		writeErr(w, &core.AppError{Status: http.StatusNotFound, Code: "PAYMENT_PROOF_UNAVAILABLE", Message: "Payment proof is missing or invalid"})
		return
	}
	data, err := os.ReadFile(realFile)
	if err != nil {
		writeErr(w, fmt.Errorf("read private payment proof: %w", err))
		return
	}
	hash := sha256.Sum256(data)
	if int64(len(data)) != proof.SizeBytes || hex.EncodeToString(hash[:]) != proof.SHA256 || sniffContractDocument(data) != proof.MimeType {
		writeErr(w, &core.AppError{Status: http.StatusConflict, Code: "PAYMENT_PROOF_INTEGRITY_FAILED", Message: "Payment proof failed its integrity check"})
		return
	}
	disposition := mime.FormatMediaType("inline", map[string]string{"filename": proof.OriginalFilename})
	w.Header().Set("Content-Type", proof.MimeType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none';")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, proof.OriginalFilename, info.ModTime(), bytes.NewReader(data))
}

func newPaymentProofID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "proof-" + hex.EncodeToString(b[:]), nil
}
