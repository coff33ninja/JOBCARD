package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jobcard/internal/core"
)

func (s *Server) listSupplierReturnDispatches(w http.ResponseWriter, _ *http.Request) {
	values, err := s.Svc.ListSupplierReturnDispatches()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createSupplierReturnDispatch(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierReturnDispatchInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	input.IdempotencyKey = r.Header.Get("Idempotency-Key")
	value, err := s.Svc.CreateSupplierReturnDispatch(r.PathValue("id"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) setSupplierReturnDispatchStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status core.SupplierReturnDispatchStatus `json:"status"`
		Note   string                            `json:"note"`
	}
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.SetSupplierReturnDispatchStatus(r.PathValue("id"), input.Status, input.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) uploadSupplierReturnDispatchProof(w http.ResponseWriter, r *http.Request) {
	dispatch, err := s.Svc.GetSupplierReturnDispatch(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	upload, err := readSupplierUpload(w, r, "supplier return dispatch proof")
	if err != nil {
		writeErr(w, err)
		return
	}
	proofType := strings.TrimSpace(r.FormValue("proofType"))
	if proofType != "dispatch" && proofType != "receipt" {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "Proof type must be dispatch or receipt"})
		return
	}
	if dispatch.Status == core.SupplierReturnDispatchCancelled || proofType == "receipt" && dispatch.Status != core.SupplierReturnDispatchDelivered {
		writeErr(w, &core.AppError{Status: http.StatusConflict, Code: "INVALID_PROOF_STAGE", Message: "Receipt proof requires confirmed delivery; cancelled dispatches cannot receive proof"})
		return
	}
	existing, err := s.Svc.ListSupplierReturnDispatchProofs(dispatch.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, item := range existing {
		if item.ProofType == proofType && item.SHA256 == upload.hash && item.SizeBytes == int64(len(upload.data)) && item.MimeType == upload.mimeType {
			if _, _, ok := verifySupplierAttachment(s.Svc.DataDir, item.StoragePath, item.SizeBytes, item.SHA256, item.MimeType); ok {
				writeJSON(w, http.StatusOK, item)
				return
			}
			writeErr(w, &core.AppError{Status: http.StatusConflict, Code: "ATTACHMENT_INTEGRITY_ERROR", Message: "An existing proof with this content has a missing or corrupt stored file"})
			return
		}
	}
	id, err := newSupplierAttachmentID("sretproof")
	if err != nil {
		writeErr(w, err)
		return
	}
	relative := filepath.ToSlash(filepath.Join("attachments", "supplier-returns", dispatch.SupplierReturnID, dispatch.ID, proofType, id+upload.extension))
	target := filepath.Join(s.Svc.DataDir, filepath.FromSlash(relative))
	if err := writeSupplierAttachment(target, upload.data); err != nil {
		writeErr(w, err)
		return
	}
	proof := core.SupplierReturnDispatchProof{ID: id, DispatchID: dispatch.ID, ProofType: proofType, OriginalFilename: upload.filename, StoragePath: relative, MimeType: upload.mimeType, SizeBytes: int64(len(upload.data)), SHA256: upload.hash, UploadedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := s.Svc.CreateSupplierReturnDispatchProof(proof); err != nil {
		_ = os.Remove(target)
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, proof)
}

func (s *Server) downloadSupplierReturnDispatchProof(w http.ResponseWriter, r *http.Request) {
	proof, err := s.Svc.GetSupplierReturnDispatchProof(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	downloadSupplierAttachment(w, r, s.Svc.DataDir, proof.StoragePath, proof.OriginalFilename, proof.MimeType, proof.SizeBytes, proof.SHA256, "supplier_return_dispatch_proof")
}
