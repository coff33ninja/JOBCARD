package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func createSupplierInvoicePaymentForAttachmentTest(t *testing.T, ts *httptest.Server) (core.SupplierInvoice, core.SupplierPayment) {
	t.Helper()
	base := ts.URL + "/api/v1/stock"
	supplierResponse := do(t, http.MethodPost, base+"/suppliers", `{"name":"Supplier Attachment Test","paymentTermsDays":14}`, jsonHdr)
	if supplierResponse.StatusCode != http.StatusCreated {
		t.Fatalf("supplier create status=%d", supplierResponse.StatusCode)
	}
	var supplier core.Supplier
	if err := json.NewDecoder(supplierResponse.Body).Decode(&supplier); err != nil {
		t.Fatal(err)
	}
	supplierResponse.Body.Close()
	purchaseResponse := do(t, http.MethodPost, base+"/purchases", `{"supplierId":"`+supplier.ID+`","orderDate":"2026-12-17","lines":[{"description":"SSD","quantity":1,"unitCostCents":10000,"markupPercent":10}]}`, jsonHdr)
	if purchaseResponse.StatusCode != http.StatusCreated {
		t.Fatalf("purchase create status=%d: %s", purchaseResponse.StatusCode, readBody(t, purchaseResponse.Body))
	}
	var purchase core.Purchase
	if err := json.NewDecoder(purchaseResponse.Body).Decode(&purchase); err != nil {
		t.Fatal(err)
	}
	purchaseResponse.Body.Close()
	ordered := do(t, http.MethodPost, base+"/purchases/"+purchase.ID+"/status", `{"status":"ordered"}`, jsonHdr)
	if ordered.StatusCode != http.StatusOK {
		t.Fatalf("order status=%d", ordered.StatusCode)
	}
	ordered.Body.Close()
	invoiceBody := `{"invoiceNumber":"ATTACH-INV-1","invoiceDate":"2026-12-17","dueDate":"2026-12-31","subtotalCents":10000,"taxCents":1500}`
	invoiceReq, _ := http.NewRequest(http.MethodPost, base+"/purchases/"+purchase.ID+"/supplier-invoices", strings.NewReader(invoiceBody))
	invoiceReq.Header.Set("Content-Type", "application/json")
	invoiceReq.Header.Set("Idempotency-Key", "supplier-attachment-invoice-001")
	invoiceResponse, err := http.DefaultClient.Do(invoiceReq)
	if err != nil {
		t.Fatal(err)
	}
	if invoiceResponse.StatusCode != http.StatusCreated {
		t.Fatalf("invoice status=%d: %s", invoiceResponse.StatusCode, readBody(t, invoiceResponse.Body))
	}
	var invoice core.SupplierInvoice
	if err := json.NewDecoder(invoiceResponse.Body).Decode(&invoice); err != nil {
		t.Fatal(err)
	}
	invoiceResponse.Body.Close()
	paymentReq, _ := http.NewRequest(http.MethodPost, base+"/supplier-invoices/"+invoice.ID+"/payments", strings.NewReader(`{"date":"2026-12-18","amountCents":5000,"method":"EFT","reference":"ATTACH-EFT"}`))
	paymentReq.Header.Set("Content-Type", "application/json")
	paymentReq.Header.Set("Idempotency-Key", "supplier-attachment-payment-001")
	paymentResponse, err := http.DefaultClient.Do(paymentReq)
	if err != nil {
		t.Fatal(err)
	}
	if paymentResponse.StatusCode != http.StatusCreated {
		t.Fatalf("payment status=%d: %s", paymentResponse.StatusCode, readBody(t, paymentResponse.Body))
	}
	var updated core.SupplierInvoice
	if err := json.NewDecoder(paymentResponse.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	paymentResponse.Body.Close()
	if len(updated.Payments) != 1 {
		t.Fatalf("supplier payment missing: %+v", updated)
	}
	return updated, updated.Payments[0]
}

func readBody(t *testing.T, body io.ReadCloser) string {
	t.Helper()
	data, _ := io.ReadAll(body)
	body.Close()
	return string(data)
}

func sendSupplierAttachmentUpload(t *testing.T, handler http.Handler, url, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestSupplierInvoiceDocumentsAndPaymentProofsUploadListDownload(t *testing.T) {
	ts := testServer(t, "")
	invoice, payment := createSupplierInvoicePaymentForAttachmentTest(t, ts)
	base := ts.URL + "/api/v1/stock"
	pdf := []byte("%PDF-1.7\nSupplier invoice and payment proof\n%%EOF")
	docURL := base + "/supplier-invoices/" + invoice.ID + "/documents"
	uploaded := sendSupplierAttachmentUpload(t, ts.Config.Handler, docURL, "supplier-invoice.pdf", pdf)
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("invoice document upload status=%d: %s", uploaded.Code, uploaded.Body.String())
	}
	var doc core.SupplierInvoiceDocument
	if err := json.Unmarshal(uploaded.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.ID == "" || doc.SupplierInvoiceID != invoice.ID || doc.SupplierID != invoice.SupplierID || doc.PurchaseID != invoice.PurchaseID || doc.MimeType != "application/pdf" || doc.SizeBytes != int64(len(pdf)) {
		t.Fatalf("invoice document metadata=%+v", doc)
	}
	encoded, _ := json.Marshal(doc)
	if strings.Contains(string(encoded), "storage_path") || strings.Contains(string(encoded), "attachments") {
		t.Fatal("supplier invoice storage path leaked")
	}
	retry := sendSupplierAttachmentUpload(t, ts.Config.Handler, docURL, "supplier-invoice.pdf", pdf)
	var repeated core.SupplierInvoiceDocument
	if retry.Code != http.StatusOK || json.Unmarshal(retry.Body.Bytes(), &repeated) != nil || repeated.ID != doc.ID {
		t.Fatalf("invoice doc duplicate upload was not deduplicated: %d %s", retry.Code, retry.Body.String())
	}
	list := do(t, http.MethodGet, docURL, "", nil)
	var docs []core.SupplierInvoiceDocument
	if err := json.NewDecoder(list.Body).Decode(&docs); err != nil {
		t.Fatal(err)
	}
	list.Body.Close()
	if list.StatusCode != http.StatusOK || len(docs) != 1 || docs[0].ID != doc.ID {
		t.Fatalf("invoice documents list=%+v", docs)
	}
	download := do(t, http.MethodGet, base+"/supplier-invoice-documents/"+doc.ID+"/file", "", nil)
	got, _ := io.ReadAll(download.Body)
	download.Body.Close()
	if download.StatusCode != http.StatusOK || !bytes.Equal(got, pdf) || download.Header.Get("Content-Type") != "application/pdf" || download.Header.Get("X-Content-Type-Options") != "nosniff" || download.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("invoice document download status=%d headers=%v", download.StatusCode, download.Header)
	}

	proofURL := base + "/supplier-invoices/" + invoice.ID + "/payments/" + payment.ID + "/proofs"
	proofUpload := sendSupplierAttachmentUpload(t, ts.Config.Handler, proofURL, "bank-proof.pdf", pdf)
	if proofUpload.Code != http.StatusCreated {
		t.Fatalf("payment proof upload status=%d: %s", proofUpload.Code, proofUpload.Body.String())
	}
	var proof core.SupplierPaymentProof
	if err := json.Unmarshal(proofUpload.Body.Bytes(), &proof); err != nil {
		t.Fatal(err)
	}
	if proof.ID == "" || proof.SupplierPaymentID != payment.ID || proof.SupplierInvoiceID != invoice.ID || proof.SupplierID != invoice.SupplierID || proof.PurchaseID != invoice.PurchaseID {
		t.Fatalf("supplier payment proof metadata=%+v", proof)
	}
	proofList := do(t, http.MethodGet, proofURL, "", nil)
	var proofs []core.SupplierPaymentProof
	if err := json.NewDecoder(proofList.Body).Decode(&proofs); err != nil {
		t.Fatal(err)
	}
	proofList.Body.Close()
	if proofList.StatusCode != http.StatusOK || len(proofs) != 1 || proofs[0].ID != proof.ID {
		t.Fatalf("supplier payment proof list=%+v", proofs)
	}
	proofDownload := do(t, http.MethodGet, base+"/supplier-payment-proofs/"+proof.ID+"/file", "", nil)
	proofBytes, _ := io.ReadAll(proofDownload.Body)
	proofDownload.Body.Close()
	if proofDownload.StatusCode != http.StatusOK || !bytes.Equal(proofBytes, pdf) {
		t.Fatalf("supplier payment proof download status=%d", proofDownload.StatusCode)
	}
	wrongPayment := sendSupplierAttachmentUpload(t, ts.Config.Handler, base+"/supplier-invoices/other-invoice/payments/"+payment.ID+"/proofs", "proof.pdf", pdf)
	if wrongPayment.Code != http.StatusNotFound {
		t.Fatalf("mismatched invoice/payment proof status=%d", wrongPayment.Code)
	}
}

func TestSupplierAttachmentUploadRejectsSpoofedAndUnsafeFiles(t *testing.T) {
	ts := testServer(t, "")
	invoice, _ := createSupplierInvoicePaymentForAttachmentTest(t, ts)
	url := ts.URL + "/api/v1/stock/supplier-invoices/" + invoice.ID + "/documents"
	for _, tc := range []struct {
		name, file string
		data       []byte
		want       int
	}{
		{name: "spoofed PDF", file: "fake.pdf", data: []byte("MZ executable"), want: http.StatusUnsupportedMediaType},
		{name: "unsupported extension", file: "invoice.txt", data: []byte("%PDF-1.7\n"), want: http.StatusUnsupportedMediaType},
		{name: "empty file", file: "empty.pdf", data: nil, want: http.StatusBadRequest},
		{name: "oversized file", file: "large.pdf", data: append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("x"), maxContractDocumentBytes)...), want: http.StatusRequestEntityTooLarge},
	} {
		rec := sendSupplierAttachmentUpload(t, ts.Config.Handler, url, tc.file, tc.data)
		if rec.Code != tc.want {
			t.Errorf("%s status=%d want=%d body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(map[string][]string)
	header["Content-Disposition"] = []string{"form-data; name=\"file\"; filename=\"../../escape.pdf\""}
	header["Content-Type"] = []string{"application/pdf"}
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("%PDF-1.7\n"))
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal filename status=%d", rec.Code)
	}
}

func TestSupplierAttachmentDownloadDetectsCorruptionAndDiagnostics(t *testing.T) {
	dir := t.TempDir()
	svc, err := core.NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-17" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	server := (&Server{Svc: svc, Loopback: true}).Handler()
	ts := httptest.NewServer(server)
	defer ts.Close()
	invoice, payment := createSupplierInvoicePaymentForAttachmentTest(t, ts)
	base := ts.URL + "/api/v1/stock"
	pdf := []byte("%PDF-1.7\nIntegrity test\n")
	upload := sendSupplierAttachmentUpload(t, server, base+"/supplier-invoices/"+invoice.ID+"/documents", "invoice.pdf", pdf)
	var doc core.SupplierInvoiceDocument
	if upload.Code != http.StatusCreated || json.Unmarshal(upload.Body.Bytes(), &doc) != nil {
		t.Fatalf("upload status=%d body=%s", upload.Code, upload.Body.String())
	}
	stored := filepath.Join(dir, "attachments", "suppliers", invoice.SupplierID, "purchases", invoice.PurchaseID, "invoices", invoice.ID, doc.ID+".pdf")
	corrupt := append([]byte(nil), pdf...)
	corrupt[len(corrupt)-2] = 'X'
	if err := os.WriteFile(stored, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	download := do(t, http.MethodGet, base+"/supplier-invoice-documents/"+doc.ID+"/file", "", nil)
	if download.StatusCode != http.StatusConflict {
		t.Fatalf("corrupt download status=%d", download.StatusCode)
	}
	diagnostics, err := svc.DiagnoseAttachments()
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics.CheckedRecords != 1 || len(diagnostics.Findings) != 1 || diagnostics.Findings[0].Kind != "supplier_invoice_document" || diagnostics.Findings[0].Issue != "hash_mismatch" {
		t.Fatalf("attachment diagnostics=%+v", diagnostics)
	}
	_ = payment
}

func TestSupplierAttachmentAuditFailureRollsBackMetadataAndPublishedFile(t *testing.T) {
	dir := t.TempDir()
	svc, err := core.NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-17" })
	if err != nil { t.Fatal(err) }
	defer svc.Close()
	server := (&Server{Svc: svc, Loopback: true}).Handler()
	ts := httptest.NewServer(server)
	defer ts.Close()
	invoice, payment := createSupplierInvoicePaymentForAttachmentTest(t, ts)
	base := ts.URL + "/api/v1/stock"
	pdf := []byte("%PDF-1.7\nsupplier audit rollback\n")

	if _, err := svc.DB.Exec("CREATE TRIGGER fail_supplier_invoice_document_audit BEFORE INSERT ON audit_log WHEN NEW.action='supplier_invoice_document_uploaded' BEGIN SELECT RAISE(ABORT,'injected supplier invoice document audit failure'); END"); err != nil { t.Fatal(err) }
	docUpload := sendSupplierAttachmentUpload(t, server, base+"/supplier-invoices/"+invoice.ID+"/documents", "invoice.pdf", pdf)
	if docUpload.Code != http.StatusInternalServerError { t.Fatalf("invoice doc audit failure status=%d body=%s", docUpload.Code, docUpload.Body.String()) }
	var docCount int
	if err := svc.DB.QueryRow("SELECT COUNT(*) FROM supplier_invoice_documents").Scan(&docCount); err != nil || docCount != 0 { t.Fatalf("invoice document metadata survived audit failure: count=%d err=%v", docCount, err) }
	if _, err := svc.DB.Exec("DROP TRIGGER fail_supplier_invoice_document_audit"); err != nil { t.Fatal(err) }

	if _, err := svc.DB.Exec("CREATE TRIGGER fail_supplier_payment_proof_audit BEFORE INSERT ON audit_log WHEN NEW.action='supplier_payment_proof_uploaded' BEGIN SELECT RAISE(ABORT,'injected supplier payment proof audit failure'); END"); err != nil { t.Fatal(err) }
	proofURL := base+"/supplier-invoices/"+invoice.ID+"/payments/"+payment.ID+"/proofs"
	proofUpload := sendSupplierAttachmentUpload(t, server, proofURL, "proof.pdf", pdf)
	if proofUpload.Code != http.StatusInternalServerError { t.Fatalf("payment proof audit failure status=%d body=%s", proofUpload.Code, proofUpload.Body.String()) }
	var proofCount int
	if err := svc.DB.QueryRow("SELECT COUNT(*) FROM supplier_payment_proofs").Scan(&proofCount); err != nil || proofCount != 0 { t.Fatalf("payment proof metadata survived audit failure: count=%d err=%v", proofCount, err) }
	if _, err := svc.DB.Exec("DROP TRIGGER fail_supplier_payment_proof_audit"); err != nil { t.Fatal(err) }

	var files int
	if err := filepath.Walk(filepath.Join(dir, "attachments"), func(path string, info os.FileInfo, err error) error {
		if err != nil { if os.IsNotExist(err) { return nil }; return err }
		if !info.IsDir() { files++ }
		return nil
	}); err != nil { t.Fatal(err) }
	if files != 0 { t.Fatalf("private files remained after metadata/audit rollback: %d", files) }
	diagnostics, err := svc.DiagnoseAttachments()
	if err != nil { t.Fatal(err) }
	if diagnostics.CheckedRecords != 0 || diagnostics.OrphanFiles != 0 || len(diagnostics.Findings) != 0 { t.Fatalf("diagnostics after rollback=%+v", diagnostics) }
}
