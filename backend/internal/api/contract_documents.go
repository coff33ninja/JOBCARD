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
	"unicode"

	"jobcard/internal/core"
)

const maxContractDocumentBytes = 10 << 20

var contractDocumentTypes = map[string]string{
	".pdf":  "application/pdf",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
}

func (s *Server) listContractDocuments(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Svc.GetContract(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	docs, err := s.Svc.ListContractDocuments(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (s *Server) uploadContractDocument(w http.ResponseWriter, r *http.Request) {
	contractID := r.PathValue("id")
	if _, err := s.Svc.GetContract(contractID); err != nil {
		writeErr(w, err)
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
	kind := strings.TrimSpace(r.FormValue("kind"))
	switch kind {
	case "signed_contract", "addendum", "acceptance", "other":
	default:
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "Choose a valid document kind"})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "FILE_REQUIRED", Message: "Choose a file to upload"})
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
	fingerprint := hex.EncodeToString(hash[:])
	existingDocuments, err := s.Svc.ListContractDocuments(contractID)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, existing := range existingDocuments {
		if existing.Kind != kind || existing.SHA256 != fingerprint || existing.SizeBytes != int64(len(data)) || existing.MimeType != detected {
			continue
		}
		if _, _, err := s.readContractDocumentAttachment(existing); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, existing)
		return
	}

	id, err := newAttachmentID()
	if err != nil {
		writeErr(w, err)
		return
	}
	relative := filepath.ToSlash(filepath.Join("attachments", "contracts", contractID, id+ext))
	target := filepath.Join(s.Svc.DataDir, filepath.FromSlash(relative))
	if err := core.EnsurePrivateDir(filepath.Dir(target)); err != nil {
		writeErr(w, fmt.Errorf("prepare private attachment directory: %w", err))
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".upload-*.tmp")
	if err != nil {
		writeErr(w, fmt.Errorf("create private attachment: %w", err))
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		writeErr(w, fmt.Errorf("restrict attachment permissions: %w", err))
		return
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		writeErr(w, fmt.Errorf("write private attachment: %w", err))
		return
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		writeErr(w, fmt.Errorf("flush private attachment: %w", err))
		return
	}
	if err := tmp.Close(); err != nil {
		writeErr(w, fmt.Errorf("close private attachment: %w", err))
		return
	}
	if err := os.Rename(tmpPath, target); err != nil {
		writeErr(w, fmt.Errorf("publish private attachment: %w", err))
		return
	}
	doc := core.ContractDocument{
		ID: id, ContractID: contractID, Kind: kind, OriginalFilename: name,
		StoragePath: relative, MimeType: detected, SizeBytes: int64(len(data)),
		SHA256: fingerprint, UploadedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.Svc.CreateContractDocument(doc); err != nil {
		_ = os.Remove(target)
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) readContractDocumentAttachment(doc core.ContractDocument) ([]byte, os.FileInfo, error) {
	root, err := filepath.Abs(filepath.Join(s.Svc.DataDir, "attachments"))
	if err != nil {
		return nil, nil, fmt.Errorf("resolve attachment root: %w", err)
	}
	candidate := filepath.Join(s.Svc.DataDir, filepath.FromSlash(doc.StoragePath))
	absolute, err := filepath.Abs(candidate)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve attachment path: %w", err)
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, nil, &core.AppError{Status: http.StatusNotFound, Code: "ATTACHMENT_NOT_FOUND", Message: "Attachment is unavailable"}
	}
	realRoot, rootErr := filepath.EvalSymlinks(root)
	realFile, fileErr := filepath.EvalSymlinks(absolute)
	if rootErr != nil || fileErr != nil {
		return nil, nil, &core.AppError{Status: http.StatusNotFound, Code: "ATTACHMENT_NOT_FOUND", Message: "Attachment is unavailable"}
	}
	realRel, err := filepath.Rel(realRoot, realFile)
	if err != nil || realRel == ".." || filepath.IsAbs(realRel) || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
		return nil, nil, &core.AppError{Status: http.StatusNotFound, Code: "ATTACHMENT_NOT_FOUND", Message: "Attachment is unavailable"}
	}
	info, err := os.Stat(realFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() != doc.SizeBytes {
		return nil, nil, &core.AppError{Status: http.StatusNotFound, Code: "ATTACHMENT_UNAVAILABLE", Message: "Attachment is missing or invalid"}
	}
	data, err := os.ReadFile(realFile)
	if err != nil {
		return nil, nil, fmt.Errorf("read private attachment: %w", err)
	}
	hash := sha256.Sum256(data)
	if int64(len(data)) != doc.SizeBytes || hex.EncodeToString(hash[:]) != doc.SHA256 || sniffContractDocument(data) != doc.MimeType {
		return nil, nil, &core.AppError{Status: http.StatusConflict, Code: "ATTACHMENT_INTEGRITY_FAILED", Message: "Attachment failed its integrity check"}
	}
	return data, info, nil
}

func (s *Server) downloadContractDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.Svc.GetContractDocument(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	data, info, err := s.readContractDocumentAttachment(doc)
	if err != nil {
		writeErr(w, err)
		return
	}
	disposition := mime.FormatMediaType("inline", map[string]string{"filename": doc.OriginalFilename})
	w.Header().Set("Content-Type", doc.MimeType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none';")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, doc.OriginalFilename, info.ModTime(), bytes.NewReader(data))
}

func cleanUploadFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func sniffContractDocument(data []byte) string {
	switch {
	case len(data) >= 5 && string(data[:5]) == "%PDF-":
		return "application/pdf"
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}):
		return "image/png"
	case len(data) >= 3 && bytes.Equal(data[:3], []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	default:
		return ""
	}
}

func newAttachmentID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "doc-" + hex.EncodeToString(b[:]), nil
}
