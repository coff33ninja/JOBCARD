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

func createUploadTestContract(t *testing.T, ts *httptest.Server) core.Contract {
	t.Helper()
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", "{\"name\":\"Attachment Test Client\"}", jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: %d", clientResponse.StatusCode)
	}
	var client domain.Client
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	created := do(t, http.MethodPost, base+"/contracts", "{\"clientId\":\""+client.ID+"\",\"title\":\"Signed agreement\",\"status\":\"active\",\"startDate\":\"2026-12-01\",\"billingCycle\":\"monthly\",\"amountCents\":20000}", jsonHdr)
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create contract: %d", created.StatusCode)
	}
	var contract core.Contract
	if err := json.NewDecoder(created.Body).Decode(&contract); err != nil {
		t.Fatal(err)
	}
	return contract
}

func TestContractDocumentUploadListAndPrivateDownload(t *testing.T) {
	ts := testServer(t, "")
	contract := createUploadTestContract(t, ts)
	base := ts.URL + "/api/v1"
	pdf := []byte("%PDF-1.7\nJobCard contract test\n%%EOF")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("kind", "signed_contract")
	part, err := writer.CreateFormFile("file", "signed-agreement.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(pdf)
	_ = writer.Close()
	req, _ := http.NewRequest(http.MethodPost, base+"/contracts/"+contract.ID+"/documents", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		payload, _ := io.ReadAll(response.Body)
		response.Body.Close()
		t.Fatalf("upload status = %d: %s", response.StatusCode, payload)
	}
	var doc core.ContractDocument
	if err := json.NewDecoder(response.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if doc.ContractID != contract.ID || doc.Kind != "signed_contract" || doc.MimeType != "application/pdf" || doc.SizeBytes != int64(len(pdf)) {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	var retryBody bytes.Buffer
	retryWriter := multipart.NewWriter(&retryBody)
	_ = retryWriter.WriteField("kind", "signed_contract")
	retryPart, err := retryWriter.CreateFormFile("file", "same-content-different-name.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = retryPart.Write(pdf)
	_ = retryWriter.Close()
	retryRequest, _ := http.NewRequest(http.MethodPost, base+"/contracts/"+contract.ID+"/documents", &retryBody)
	retryRequest.Header.Set("Content-Type", retryWriter.FormDataContentType())
	retryResponse, err := http.DefaultClient.Do(retryRequest)
	if err != nil {
		t.Fatal(err)
	}
	var retriedDoc core.ContractDocument
	if err := json.NewDecoder(retryResponse.Body).Decode(&retriedDoc); err != nil {
		t.Fatal(err)
	}
	retryResponse.Body.Close()
	if retryResponse.StatusCode != http.StatusOK || retriedDoc.ID != doc.ID {
		t.Fatalf("identical contract upload retry status/id=%d/%s want %s", retryResponse.StatusCode, retriedDoc.ID, doc.ID)
	}
	encoded, _ := json.Marshal(doc)
	if strings.Contains(string(encoded), "storage_path") || strings.Contains(string(encoded), "attachments") {
		t.Fatal("private storage path leaked in API metadata")
	}

	list := do(t, http.MethodGet, base+"/contracts/"+contract.ID+"/documents", "", nil)
	if list.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d", list.StatusCode)
	}
	var docs []core.ContractDocument
	if err := json.NewDecoder(list.Body).Decode(&docs); err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].ID != doc.ID {
		t.Fatalf("listed documents = %+v", docs)
	}

	download := do(t, http.MethodGet, base+"/contract-documents/"+doc.ID+"/file", "", nil)
	if download.StatusCode != http.StatusOK {
		t.Fatalf("download status = %d", download.StatusCode)
	}
	got, _ := io.ReadAll(download.Body)
	if !bytes.Equal(got, pdf) {
		t.Fatalf("download bytes = %q, want original PDF", got)
	}
	if download.Header.Get("Content-Type") != "application/pdf" || !strings.Contains(download.Header.Get("Content-Disposition"), "inline") || download.Header.Get("X-Content-Type-Options") != "nosniff" || download.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unsafe download headers: %+v", download.Header)
	}
}

func TestContractDocumentUploadRejectsSpoofedAndUnsafeFiles(t *testing.T) {
	ts := testServer(t, "")
	contract := createUploadTestContract(t, ts)
	base := ts.URL + "/api/v1/contracts/" + contract.ID + "/documents"
	for _, tc := range []struct {
		name string
		file string
		data []byte
		want int
	}{
		{name: "spoofed PDF", file: "malware.pdf", data: []byte("MZ executable"), want: http.StatusUnsupportedMediaType},
		{name: "unsupported extension", file: "notes.txt", data: []byte("%PDF-1.7\n"), want: http.StatusUnsupportedMediaType},
		{name: "empty file", file: "empty.pdf", data: nil, want: http.StatusBadRequest},
		{name: "oversized file", file: "large.pdf", data: append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("x"), maxContractDocumentBytes)...), want: http.StatusRequestEntityTooLarge},
	} {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		_ = writer.WriteField("kind", "other")
		part, _ := writer.CreateFormFile("file", tc.file)
		_, _ = part.Write(tc.data)
		_ = writer.Close()
		req := httptest.NewRequest(http.MethodPost, base, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		rec := httptest.NewRecorder()
		ts.Config.Handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s status = %d, want %d: %s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestContractDocumentUploadRejectsTraversalFilename(t *testing.T) {
	ts := testServer(t, "")
	contract := createUploadTestContract(t, ts)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("kind", "other")
	header := make(map[string][]string)
	header["Content-Disposition"] = []string{`form-data; name="file"; filename="../../escape.pdf"`}
	header["Content-Type"] = []string{"application/pdf"}
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("%PDF-1.7\\n"))
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, ts.URL+"/api/v1/contracts/"+contract.ID+"/documents", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal filename status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

func TestContractDocumentDownloadReturnsNotFoundForUnknownDocument(t *testing.T) {
	ts := testServer(t, "")
	response := do(t, http.MethodGet, ts.URL+"/api/v1/contract-documents/missing/file", "", nil)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown document status = %d", response.StatusCode)
	}
}

func TestContractDocumentDownloadRejectsCorruptedStoredBytes(t *testing.T) {
	dir := t.TempDir()
	svc, err := core.NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-12-17" })
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	ts := httptest.NewServer((&Server{Svc: svc, Loopback: true}).Handler())
	defer ts.Close()
	contract := createUploadTestContract(t, ts)
	pdf := []byte("%PDF-1.7\nIntegrity test\n")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("kind", "other")
	part, _ := writer.CreateFormFile("file", "agreement.pdf")
	_, _ = part.Write(pdf)
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, ts.URL+"/api/v1/contracts/"+contract.ID+"/documents", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d: %s", rec.Code, rec.Body.String())
	}
	var doc core.ContractDocument
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	stored := filepath.Join(dir, "attachments", "contracts", contract.ID, doc.ID+".pdf")
	if err := os.MkdirAll(filepath.Dir(stored), 0700); err != nil {
		t.Fatal(err)
	}
	corrupt := append([]byte(nil), pdf...)
	corrupt[len(corrupt)-2] = 88
	if err := os.WriteFile(stored, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	download := do(t, http.MethodGet, ts.URL+"/api/v1/contract-documents/"+doc.ID+"/file", "", nil)
	if download.StatusCode != http.StatusConflict {
		t.Fatalf("corrupt attachment status = %d, want 409", download.StatusCode)
	}
	var retryBody bytes.Buffer
	retryWriter := multipart.NewWriter(&retryBody)
	_ = retryWriter.WriteField("kind", "other")
	retryPart, _ := retryWriter.CreateFormFile("file", "agreement-retry.pdf")
	_, _ = retryPart.Write(pdf)
	_ = retryWriter.Close()
	retryRequest := httptest.NewRequest(http.MethodPost, ts.URL+"/api/v1/contracts/"+contract.ID+"/documents", &retryBody)
	retryRequest.Header.Set("Content-Type", retryWriter.FormDataContentType())
	retryRecorder := httptest.NewRecorder()
	ts.Config.Handler.ServeHTTP(retryRecorder, retryRequest)
	if retryRecorder.Code != http.StatusConflict || !strings.Contains(retryRecorder.Body.String(), "ATTACHMENT_INTEGRITY_FAILED") {
		t.Fatalf("corrupt duplicate retry status/body=%d/%s", retryRecorder.Code, retryRecorder.Body.String())
	}
}

func TestContractDocumentListRejectsUnknownContract(t *testing.T) {
	ts := testServer(t, "")
	response := do(t, http.MethodGet, ts.URL+"/api/v1/contracts/missing-contract/documents", "", nil)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown contract document list status = %d, want 404", response.StatusCode)
	}
}
