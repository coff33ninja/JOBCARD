package core

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type AttachmentFinding struct {
	Kind     string `json:"kind"`
	RecordID string `json:"recordId,omitempty"`
	Issue    string `json:"issue"`
	PathHash string `json:"pathHash,omitempty"`
}

type AttachmentDiagnostics struct {
	CheckedRecords int                 `json:"checkedRecords"`
	OrphanFiles    int                 `json:"orphanFiles"`
	Findings       []AttachmentFinding `json:"findings"`
}

type attachmentRecord struct {
	kind, id, path, hash string
	size                 int64
}

// DiagnoseAttachments is read-only. It never deletes files or metadata.
func (s *Service) DiagnoseAttachments() (AttachmentDiagnostics, error) {
	result := AttachmentDiagnostics{Findings: []AttachmentFinding{}}
	rows, err := s.DB.Query(`SELECT 'contract',id,storage_path,size_bytes,sha256 FROM contract_documents
        UNION ALL SELECT 'payment_proof',id,storage_path,size_bytes,sha256 FROM payment_proofs
        UNION ALL SELECT 'supplier_invoice_document',id,storage_path,size_bytes,sha256 FROM supplier_invoice_documents
        UNION ALL SELECT 'supplier_payment_proof',id,storage_path,size_bytes,sha256 FROM supplier_payment_proofs
        UNION ALL SELECT 'supplier_return_dispatch_proof',id,storage_path,size_bytes,sha256 FROM stock_return_dispatch_proofs`)
	if err != nil {
		return result, err
	}
	defer rows.Close()

	root := filepath.Join(s.DataDir, "attachments")
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return result, err
	}
	realRoot, rootErr := filepath.EvalSymlinks(rootAbs)
	if rootErr == nil {
		rootAbs = realRoot
	}
	known := map[string]bool{}

	for rows.Next() {
		var rec attachmentRecord
		if err := rows.Scan(&rec.kind, &rec.id, &rec.path, &rec.size, &rec.hash); err != nil {
			return result, err
		}
		result.CheckedRecords++
		rel := filepath.FromSlash(rec.path)
		if rec.path == "" || filepath.IsAbs(rel) || filepath.Clean(rel) != rel || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: "unsafe_path"})
			continue
		}
		candidate, err := filepath.Abs(filepath.Join(s.DataDir, rel))
		if err != nil {
			return result, err
		}
		lexicalRel, err := filepath.Rel(filepath.Join(s.DataDir, "attachments"), candidate)
		if err != nil || lexicalRel == "." || lexicalRel == ".." || filepath.IsAbs(lexicalRel) || strings.HasPrefix(lexicalRel, ".."+string(filepath.Separator)) {
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: "unsafe_path"})
			continue
		}
		realFile, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			issue := "missing_file"
			if !os.IsNotExist(err) {
				issue = "unreadable_file"
			}
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: issue})
			continue
		}
		resolvedRel, err := filepath.Rel(rootAbs, realFile)
		if err != nil || resolvedRel == ".." || filepath.IsAbs(resolvedRel) || strings.HasPrefix(resolvedRel, ".."+string(filepath.Separator)) {
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: "unsafe_path"})
			continue
		}
		known[filepath.Clean(candidate)] = true
		info, err := os.Lstat(candidate)
		if err != nil || !info.Mode().IsRegular() {
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: "unsafe_file_type"})
			continue
		}
		if info.Size() != rec.size {
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: "size_mismatch"})
			continue
		}
		file, err := os.Open(candidate)
		if err != nil {
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: "unreadable_file"})
			continue
		}
		hash := sha256.New()
		_, copyErr := io.Copy(hash, file)
		closeErr := file.Close()
		if copyErr != nil || closeErr != nil {
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: "unreadable_file"})
			continue
		}
		if hex.EncodeToString(hash.Sum(nil)) != rec.hash {
			result.Findings = append(result.Findings, AttachmentFinding{Kind: rec.kind, RecordID: rec.id, Issue: "hash_mismatch"})
		}
	}
	if err := rows.Err(); err != nil {
		return result, err
	}

	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if !known[filepath.Clean(abs)] {
			rel, err := filepath.Rel(rootAbs, abs)
			if err != nil {
				return err
			}
			sum := sha256.Sum256([]byte(filepath.ToSlash(rel)))
			result.OrphanFiles++
			result.Findings = append(result.Findings, AttachmentFinding{Kind: "file", Issue: "orphan_file", PathHash: hex.EncodeToString(sum[:])})
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return result, err
	}
	return result, nil
}
