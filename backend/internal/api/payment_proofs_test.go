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
	"jobcard/internal/domain"
)

func createIssuedPaymentForProofTest(t *testing.T, ts *httptest.Server) (domain.Doc, domain.Payment) {
	t.Helper()
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", "{\"name\":\"Payment Proof Client\"}", jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: %d", clientResponse.StatusCode)
	}
	var client struct{ ID string }
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	draftResponse := do(t, http.MethodPost, base+"/documents",
		"{\"type\":\"invoice\",\"clientId\":\""+client.ID+"\",\"reference\":\"PROOF-TEST\",\"lines\":[{\"description\":\"Repair\",\"qty\":1,\"unitPriceCents\":12000}]}", jsonHdr)
	if draftResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create invoice: %d", draftResponse.StatusCode)
	}
	var draft domain.Doc
	if err := json.NewDecoder(draftResponse.Body).Decode(&draft); err != nil {
		t.Fatal(err)
	}
	issue := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/issue", "", nil)
	if issue.StatusCode != http.StatusOK {
		t.Fatalf("issue invoice: %d", issue.StatusCode)
	}
	paymentResponse := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/payments",
		"{\"date\":\"2026-12-17\",\"amountCents\":5000,\"method\":\"EFT\",\"reference\":\"PROOF-EFT-001\"}", jsonHdr)
	if paymentResponse.StatusCode != http.StatusCreated {
		t.Fatalf("record payment: %d", paymentResponse.StatusCode)
	}
	var invoice domain.Doc
	if err := json.NewDecoder(paymentResponse.Body).Decode(&invoice); err != nil {
		t.Fatal(err)
	}
	if len(invoice.Payments) != 1 || invoice.Payments[0].ID == "" {
		t.Fatalf("payment ID missing from invoice: %+v", invoice.Payments)
	}
	return invoice, invoice.Payments[0]
}

func sendPaymentProofUpload(t *testing.T, handler http.Handler, url, filename string, data []byte) *httptest.ResponseRecorder {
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

func TestPaymentProofUploadListDownloadAndInvoiceAssociation(t *testing.T) {
	ts := testServer(t, "")
	invoice, payment := createIssuedPaymentForProofTest(t, ts)
	base := ts.URL + "/api/v1"
	pdf := []byte("%PDF-1.7\nPayment proof receipt\n%%EOF")
	uploaded := sendPaymentProofUpload(t, ts.Config.Handler, base+"/payments/"+payment.ID+"/proofs", "bank-receipt.pdf", pdf)
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("upload status = %d: %s", uploaded.Code, uploaded.Body.String())
	}
	var proof domain.PaymentProof
	if err := json.Unmarshal(uploaded.Body.Bytes(), &proof); err != nil {
		t.Fatal(err)
	}
	if proof.ID == "" || proof.PaymentID != payment.ID || proof.MimeType != "application/pdf" || proof.SizeBytes != int64(len(pdf)) {
		t.Fatalf("unexpected proof metadata: %+v", proof)
	}
	retry := sendPaymentProofUpload(t, ts.Config.Handler, base+"/payments/"+payment.ID+"/proofs", "bank-receipt.pdf", pdf)
	var retried domain.PaymentProof
	if retry.Code != http.StatusOK || json.Unmarshal(retry.Body.Bytes(), &retried) != nil || retried.ID != proof.ID {
		t.Fatalf("same-file upload retry was not idempotent: status=%d body=%s", retry.Code, retry.Body.String())
	}
	encoded, _ := json.Marshal(proof)
	if strings.Contains(string(encoded), "storage_path") || strings.Contains(string(encoded), "attachments") {
		t.Fatal("private payment-proof storage path leaked")
	}

	list := do(t, http.MethodGet, base+"/payments/"+payment.ID+"/proofs", "", nil)
	if list.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d", list.StatusCode)
	}
	var proofs []domain.PaymentProof
	if err := json.NewDecoder(list.Body).Decode(&proofs); err != nil {
		t.Fatal(err)
	}
	if len(proofs) != 1 || proofs[0].ID != proof.ID {
		t.Fatalf("listed proofs = %+v", proofs)
	}

	updated := getInvoiceThroughAPI(t, base, invoice.ID)
	if len(updated.Payments) != 1 || len(updated.Payments[0].Proofs) != 1 || updated.Payments[0].Proofs[0].ID != proof.ID {
		t.Fatalf("invoice payment did not expose its associated proof metadata: %+v", updated.Payments)
	}
	invoiceJSON, _ := json.Marshal(updated)
	if strings.Contains(string(invoiceJSON), "storage_path") || strings.Contains(string(invoiceJSON), "attachments") {
		t.Fatal("payment-proof storage path leaked through invoice payment metadata")
	}

	download := do(t, http.MethodGet, base+"/payment-proofs/"+proof.ID+"/file", "", nil)
	if download.StatusCode != http.StatusOK {
		t.Fatalf("download status = %d", download.StatusCode)
	}
	got, _ := io.ReadAll(download.Body)
	if !bytes.Equal(got, pdf) {
		t.Fatalf("download bytes differ from uploaded proof")
	}
	if download.Header.Get("Content-Type") != "application/pdf" || !strings.Contains(download.Header.Get("Content-Disposition"), "inline") || download.Header.Get("X-Content-Type-Options") != "nosniff" || download.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unsafe proof download headers: %+v", download.Header)
	}
	if missing := do(t, http.MethodGet, base+"/payments/missing-payment/proofs", "", nil); missing.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown payment proof list status = %d, want 404", missing.StatusCode)
	}
}

func TestPaymentProofUploadRejectsSpoofedEmptyOversizedAndTraversalFiles(t *testing.T) {
	ts := testServer(t, "")
	_, payment := createIssuedPaymentForProofTest(t, ts)
	url := ts.URL + "/api/v1/payments/" + payment.ID + "/proofs"
	unknown := sendPaymentProofUpload(t, ts.Config.Handler, ts.URL+"/api/v1/payments/missing-payment/proofs", "receipt.pdf", []byte("%PDF-1.7\\n"))
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown payment upload status = %d, want 404", unknown.Code)
	}
	for _, tc := range []struct {
		name string
		file string
		data []byte
		want int
	}{
		{name: "spoofed PDF", file: "fake.pdf", data: []byte("MZ executable"), want: http.StatusUnsupportedMediaType},
		{name: "unsupported extension", file: "receipt.txt", data: []byte("%PDF-1.7\n"), want: http.StatusUnsupportedMediaType},
		{name: "empty file", file: "empty.pdf", data: nil, want: http.StatusBadRequest},
		{name: "oversized file", file: "large.pdf", data: append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("x"), maxContractDocumentBytes)...), want: http.StatusRequestEntityTooLarge},
	} {
		rec := sendPaymentProofUpload(t, ts.Config.Handler, url, tc.file, tc.data)
		if rec.Code != tc.want {
			t.Errorf("%s status = %d, want %d: %s", tc.name, rec.Code, tc.want, rec.Body.String())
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
		t.Fatalf("traversal filename status = %d, want 400", rec.Code)
	}
}

func TestPaymentProofDownloadDetectsCorruptedStoredBytes(t *testing.T) {
	dir := t.TempDir()
	svc, err := core.NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-17" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	ts := httptest.NewServer((&Server{Svc: svc, Loopback: true}).Handler())
	defer ts.Close()
	invoice, payment := createIssuedPaymentForProofTest(t, ts)
	pdf := []byte("%PDF-1.7\nProof integrity test\n")
	uploaded := sendPaymentProofUpload(t, (&Server{Svc: svc, Loopback: true}).Handler(), ts.URL+"/api/v1/payments/"+payment.ID+"/proofs", "receipt.pdf", pdf)
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("upload status = %d: %s", uploaded.Code, uploaded.Body.String())
	}
	var proof domain.PaymentProof
	if err := json.Unmarshal(uploaded.Body.Bytes(), &proof); err != nil {
		t.Fatal(err)
	}
	stored := filepath.Join(dir, "attachments", "clients", invoice.ClientID, "payments", payment.ID, proof.ID+".pdf")
	if err := os.MkdirAll(filepath.Dir(stored), 0700); err != nil {
		t.Fatal(err)
	}
	corrupt := append([]byte(nil), pdf...)
	corrupt[len(corrupt)-2] = 88
	if err := os.WriteFile(stored, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	download := do(t, http.MethodGet, ts.URL+"/api/v1/payment-proofs/"+proof.ID+"/file", "", nil)
	if download.StatusCode != http.StatusConflict {
		t.Fatalf("corrupt proof status = %d, want 409", download.StatusCode)
	}
	repair := sendPaymentProofUpload(t, (&Server{Svc: svc, Loopback: true}).Handler(), ts.URL+"/api/v1/payments/"+payment.ID+"/proofs", "receipt.pdf", pdf)
	var replacement domain.PaymentProof
	if repair.Code != http.StatusCreated || json.Unmarshal(repair.Body.Bytes(), &replacement) != nil || replacement.ID == proof.ID {
		t.Fatalf("re-upload did not repair corrupt proof metadata: status=%d body=%s", repair.Code, repair.Body.String())
	}
	repairedDownload := do(t, http.MethodGet, ts.URL+"/api/v1/payment-proofs/"+replacement.ID+"/file", "", nil)
	if repairedDownload.StatusCode != http.StatusOK {
		t.Fatalf("replacement proof download status = %d, want 200", repairedDownload.StatusCode)
	}
}
