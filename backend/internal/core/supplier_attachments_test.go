package core

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSupplierInvoiceDocumentsAndPaymentProofsArePrivateImmutableAndDiagnosable(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-attachment-core-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.AddSupplierPayment(invoice.ID, SupplierPaymentInput{
		Date: "2026-12-17", AmountCents: 10000, Method: "EFT", Reference: "ATTACH-EFT",
		IdempotencyKey: "supplier-attachment-core-payment-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Payments) != 1 {
		t.Fatalf("payment not created: %+v", updated)
	}
	payment := updated.Payments[0]

	pdf := []byte("%PDF-1.7\nsupplier attachment integrity\n%%EOF")
	sum := sha256.Sum256(pdf)
	hash := hex.EncodeToString(sum[:])
	now := time.Now().UTC().Format(time.RFC3339)
	invoiceRelative := filepath.ToSlash(filepath.Join("attachments", "suppliers", invoice.SupplierID, "purchases", purchase.ID, "invoices", invoice.ID, "invoice.pdf"))
	invoicePath := filepath.Join(s.DataDir, filepath.FromSlash(invoiceRelative))
	if err := os.MkdirAll(filepath.Dir(invoicePath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(invoicePath, pdf, 0600); err != nil {
		t.Fatal(err)
	}
	doc := SupplierInvoiceDocument{
		ID: "sidoc-core-001", SupplierInvoiceID: invoice.ID, SupplierID: invoice.SupplierID, PurchaseID: purchase.ID,
		OriginalFilename: "invoice.pdf", StoragePath: invoiceRelative, MimeType: "application/pdf", SizeBytes: int64(len(pdf)), SHA256: hash, UploadedAt: now,
	}
	if err := s.CreateSupplierInvoiceDocument(doc); err != nil {
		t.Fatal(err)
	}
	docs, err := s.ListSupplierInvoiceDocuments(invoice.ID)
	if err != nil || len(docs) != 1 || docs[0].ID != doc.ID {
		t.Fatalf("invoice documents=%+v err=%v", docs, err)
	}
	gotDoc, err := s.GetSupplierInvoiceDocument(doc.ID)
	if err != nil || gotDoc.StoragePath != invoiceRelative {
		t.Fatalf("get invoice document=%+v err=%v", gotDoc, err)
	}

	proofRelative := filepath.ToSlash(filepath.Join("attachments", "suppliers", invoice.SupplierID, "purchases", purchase.ID, "payments", payment.ID, "proof.pdf"))
	proofPath := filepath.Join(s.DataDir, filepath.FromSlash(proofRelative))
	if err := os.MkdirAll(filepath.Dir(proofPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proofPath, pdf, 0600); err != nil {
		t.Fatal(err)
	}
	proof := SupplierPaymentProof{
		ID: "sproof-core-001", SupplierPaymentID: payment.ID, SupplierInvoiceID: invoice.ID, SupplierID: invoice.SupplierID, PurchaseID: purchase.ID,
		OriginalFilename: "proof.pdf", StoragePath: proofRelative, MimeType: "application/pdf", SizeBytes: int64(len(pdf)), SHA256: hash, UploadedAt: now,
	}
	if err := s.CreateSupplierPaymentProof(proof); err != nil {
		t.Fatal(err)
	}
	proofs, err := s.ListSupplierPaymentProofs(payment.ID)
	if err != nil || len(proofs) != 1 || proofs[0].ID != proof.ID {
		t.Fatalf("supplier payment proofs=%+v err=%v", proofs, err)
	}
	gotProof, err := s.GetSupplierPaymentProof(proof.ID)
	if err != nil || gotProof.StoragePath != proofRelative {
		t.Fatalf("get supplier payment proof=%+v err=%v", gotProof, err)
	}

	if _, err := s.DB.Exec("UPDATE supplier_invoice_documents SET original_filename='changed.pdf' WHERE id=?", doc.ID); err == nil {
		t.Fatal("supplier invoice document metadata was mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM supplier_invoice_documents WHERE id=?", doc.ID); err == nil {
		t.Fatal("supplier invoice document metadata was deletable")
	}
	if _, err := s.DB.Exec("UPDATE supplier_payment_proofs SET original_filename='changed.pdf' WHERE id=?", proof.ID); err == nil {
		t.Fatal("supplier payment proof metadata was mutable")
	}
	if _, err := s.DB.Exec("DELETE FROM supplier_payment_proofs WHERE id=?", proof.ID); err == nil {
		t.Fatal("supplier payment proof metadata was deletable")
	}

	diagnostics, err := s.DiagnoseAttachments()
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics.CheckedRecords != 2 || len(diagnostics.Findings) != 0 || diagnostics.OrphanFiles != 0 {
		t.Fatalf("clean attachment diagnostics=%+v", diagnostics)
	}

	orphan := filepath.Join(s.DataDir, "attachments", "suppliers", "orphan", "untracked.pdf")
	if err := os.MkdirAll(filepath.Dir(orphan), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(orphan, pdf, 0600); err != nil {
		t.Fatal(err)
	}
	corrupt := append([]byte(nil), pdf...)
	corrupt[len(corrupt)-2] = 'X'
	if err := os.WriteFile(invoicePath, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	diagnostics, err = s.DiagnoseAttachments()
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics.OrphanFiles != 1 || len(diagnostics.Findings) != 2 {
		t.Fatalf("orphan/corrupt diagnostics=%+v", diagnostics)
	}
	foundHash, foundOrphan := false, false
	for _, finding := range diagnostics.Findings {
		if finding.Kind == "supplier_invoice_document" && finding.Issue == "hash_mismatch" {
			foundHash = true
		}
		if finding.Kind == "file" && finding.Issue == "orphan_file" && finding.PathHash != "" {
			foundOrphan = true
		}
	}
	if !foundHash || !foundOrphan {
		t.Fatalf("diagnostics findings=%+v", diagnostics.Findings)
	}
}

func TestSupplierAttachmentMetadataRejectsWrongParentAndUnsafePath(t *testing.T) {
	s := newTestService(t)
	purchase, input := supplierInvoiceFixture(t, s)
	invoice, err := s.CreateSupplierInvoice(purchase.ID, input, "supplier-attachment-parent-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	err = s.CreateSupplierInvoiceDocument(SupplierInvoiceDocument{
		ID: "bad-parent-doc", SupplierInvoiceID: invoice.ID, SupplierID: invoice.SupplierID, PurchaseID: "other-purchase",
		OriginalFilename: "invoice.pdf", StoragePath: "attachments/suppliers/" + invoice.SupplierID + "/purchases/other-purchase/invoices/" + invoice.ID + "/invoice.pdf",
		MimeType: "application/pdf", SizeBytes: 10, SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", UploadedAt: nowISO(),
	})
	if err == nil {
		t.Fatal("supplier invoice document with mismatched purchase was accepted")
	}
	err = s.CreateSupplierInvoiceDocument(SupplierInvoiceDocument{
		ID: "unsafe-path-doc", SupplierInvoiceID: invoice.ID, SupplierID: invoice.SupplierID, PurchaseID: purchase.ID,
		OriginalFilename: "invoice.pdf", StoragePath: "attachments/../../outside.pdf", MimeType: "application/pdf", SizeBytes: 10,
		SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", UploadedAt: nowISO(),
	})
	if err == nil {
		t.Fatal("unsafe supplier invoice document path was accepted")
	}
}
