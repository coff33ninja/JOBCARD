package core

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestDiagnoseAttachmentsReportsMissingCorruptAndOrphanFilesReadOnly(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-17" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if _, err := svc.DB.Exec(`INSERT INTO clients(id,name,created_at) VALUES('client-1','Synthetic client','2026-12-17')`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DB.Exec(`INSERT INTO contracts(id,client_id,title,status,start_date,billing_cycle,amount_cents,description,notes,created_at,updated_at) VALUES('contract-1','client-1','Test','active','2026-12-01','monthly',10000,'','','2026-12-17','2026-12-17')`); err != nil {
		t.Fatal(err)
	}

	good := []byte("%PDF-1.7\nvalid")
	wrong := []byte("%PDF-1.7\nwrong")
	goodHash := sha256.Sum256(good)
	expectedWrongHash := sha256.Sum256([]byte("%PDF-1.7\nother"))
	attachmentDir := filepath.Join(dir, "attachments", "contracts", "contract-1")
	if err := os.MkdirAll(attachmentDir, 0700); err != nil {
		t.Fatal(err)
	}
	goodPath := filepath.Join(attachmentDir, "good.pdf")
	corruptPath := filepath.Join(attachmentDir, "corrupt.pdf")
	orphanPath := filepath.Join(attachmentDir, "orphan.pdf")
	if err := os.WriteFile(goodPath, good, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corruptPath, wrong, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(orphanPath, good, 0600); err != nil {
		t.Fatal(err)
	}

	rows := []struct {
		id, path, hash string
		size           int64
	}{
		{"good", filepath.ToSlash(filepath.Join("attachments", "contracts", "contract-1", "good.pdf")), hex.EncodeToString(goodHash[:]), int64(len(good))},
		{"missing", filepath.ToSlash(filepath.Join("attachments", "contracts", "contract-1", "missing.pdf")), hex.EncodeToString(goodHash[:]), int64(len(good))},
		{"corrupt", filepath.ToSlash(filepath.Join("attachments", "contracts", "contract-1", "corrupt.pdf")), hex.EncodeToString(expectedWrongHash[:]), int64(len(wrong))},
	}
	for _, row := range rows {
		if _, err := svc.DB.Exec(`INSERT INTO contract_documents(id,contract_id,kind,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at) VALUES(?, 'contract-1','other',?,?, 'application/pdf',?,?, '2026-12-17T00:00:00Z')`, row.id, row.id+".pdf", row.path, row.size, row.hash); err != nil {
			t.Fatal(err)
		}
	}

	report, err := svc.DiagnoseAttachments()
	if err != nil {
		t.Fatal(err)
	}
	if report.CheckedRecords != 3 || report.OrphanFiles != 1 {
		t.Fatalf("unexpected summary: %+v", report)
	}
	found := map[string]string{}
	for _, item := range report.Findings {
		found[item.RecordID+":"+item.Issue] = item.PathHash
	}
	if _, ok := found["missing:missing_file"]; !ok {
		t.Fatalf("missing file not reported: %+v", report.Findings)
	}
	if _, ok := found["corrupt:hash_mismatch"]; !ok {
		t.Fatalf("hash mismatch not reported: %+v", report.Findings)
	}
	orphanHash, ok := found[":orphan_file"]
	if !ok || len(orphanHash) != 64 {
		t.Fatalf("orphan path was not safely fingerprinted: %+v", report.Findings)
	}
	if _, err := os.Stat(orphanPath); err != nil {
		t.Fatalf("diagnostics changed orphan file: %v", err)
	}
	if _, err := os.Stat(goodPath); err != nil {
		t.Fatalf("diagnostics changed valid file: %v", err)
	}
}
