package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/domain"
)

func TestInvoiceIssuePaymentsOverpaymentAndCancellationThroughAPI(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"

	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Payment API Integration"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: status %d", clientResponse.StatusCode)
	}
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}

	draftResponse := do(t, http.MethodPost, base+"/documents",
		`{"type":"invoice","clientId":"`+client.ID+`","reference":"PAYMENT-API-001","lines":[{"description":"SSD replacement","qty":2,"unitPriceCents":15000}]}`,
		jsonHdr)
	if draftResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create invoice draft: status %d", draftResponse.StatusCode)
	}
	var draft domain.Doc
	if err := json.NewDecoder(draftResponse.Body).Decode(&draft); err != nil {
		t.Fatal(err)
	}
	if draft.TotalCents != 30000 || draft.Number != nil || draft.Status != "draft" {
		t.Fatalf("unexpected invoice draft: total=%d number=%v status=%q", draft.TotalCents, draft.Number, draft.Status)
	}

	issueResponse := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/issue", "", nil)
	if issueResponse.StatusCode != http.StatusOK {
		t.Fatalf("issue invoice: status %d", issueResponse.StatusCode)
	}
	var issued domain.Doc
	if err := json.NewDecoder(issueResponse.Body).Decode(&issued); err != nil {
		t.Fatal(err)
	}
	if issued.Number == nil || issued.Status != "sent" || issued.IssueDate == nil {
		t.Fatalf("issued invoice did not receive its permanent number/date: %+v", issued)
	}

	overpaymentResponse := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/payments",
		`{"date":"2026-11-08","amountCents":30001,"method":"EFT","reference":"OVERPAYMENT-REJECT"}`,
		jsonHdr)
	if overpaymentResponse.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("overpayment status = %d, want %d", overpaymentResponse.StatusCode, http.StatusUnprocessableEntity)
	}
	var overpayment struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(overpaymentResponse.Body).Decode(&overpayment); err != nil {
		t.Fatal(err)
	}
	if overpayment.Error.Code != "OVERPAYMENT_REJECTED" {
		t.Fatalf("overpayment error code = %q", overpayment.Error.Code)
	}

	afterRejected := getInvoiceThroughAPI(t, base, draft.ID)
	if len(afterRejected.Payments) != 0 || afterRejected.Status != "sent" {
		t.Fatalf("rejected overpayment changed invoice state: status=%q payments=%+v", afterRejected.Status, afterRejected.Payments)
	}

	partialResponse := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/payments",
		`{"date":"2026-11-08","amountCents":10000,"method":"EFT","reference":"PARTIAL-API-001"}`,
		jsonHdr)
	if partialResponse.StatusCode != http.StatusCreated {
		t.Fatalf("record partial payment: status %d", partialResponse.StatusCode)
	}
	var partial domain.Doc
	if err := json.NewDecoder(partialResponse.Body).Decode(&partial); err != nil {
		t.Fatal(err)
	}
	if partial.Status != "partially_paid" || len(partial.Payments) != 1 ||
		partial.Payments[0].AmountCents != 10000 || partial.Payments[0].Reference != "PARTIAL-API-001" {
		t.Fatalf("partial payment not reflected correctly: status=%q payments=%+v", partial.Status, partial.Payments)
	}

	finalResponse := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/payments",
		`{"date":"2026-11-09","amountCents":20000,"method":"EFT","reference":"FINAL-API-001"}`,
		jsonHdr)
	if finalResponse.StatusCode != http.StatusCreated {
		t.Fatalf("record final payment: status %d", finalResponse.StatusCode)
	}
	var paid domain.Doc
	if err := json.NewDecoder(finalResponse.Body).Decode(&paid); err != nil {
		t.Fatal(err)
	}
	if paid.Status != "paid" || len(paid.Payments) != 2 || domain.PaidSum(paid.Payments) != paid.TotalCents {
		t.Fatalf("invoice did not settle to paid: total=%d payments=%+v status=%q", paid.TotalCents, paid.Payments, paid.Status)
	}

	cancelResponse := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/status", `{"status":"cancelled","reason":"Customer requested cancellation"}`, jsonHdr)
	if cancelResponse.StatusCode != http.StatusBadRequest {
		t.Fatalf("cancelling an invoice with payments: status %d, want %d", cancelResponse.StatusCode, http.StatusBadRequest)
	}
	afterCancel := getInvoiceThroughAPI(t, base, draft.ID)
	if afterCancel.Status != "paid" || len(afterCancel.Payments) != 2 || domain.PaidSum(afterCancel.Payments) != afterCancel.TotalCents {
		t.Fatalf("rejected cancellation changed settled invoice: status=%q payments=%+v", afterCancel.Status, afterCancel.Payments)
	}
}

func getInvoiceThroughAPI(t *testing.T, base, id string) domain.Doc {
	t.Helper()
	response := do(t, http.MethodGet, base+"/documents/"+id, "", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("get invoice: status %d", response.StatusCode)
	}
	var doc domain.Doc
	if err := json.NewDecoder(response.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestPaymentAPIIdempotencyHeaderPreventsDuplicateAndRejectsKeyReuse(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"

	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Payment Idempotency API"}`, jsonHdr)
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: status %d", clientResponse.StatusCode)
	}
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	draftResponse := do(t, http.MethodPost, base+"/documents",
		`{"type":"invoice","clientId":"`+client.ID+`","reference":"IDEMPOTENCY-API","lines":[{"description":"Repair","qty":1,"unitPriceCents":10000}]}`,
		jsonHdr)
	if draftResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create invoice: status %d", draftResponse.StatusCode)
	}
	var draft domain.Doc
	if err := json.NewDecoder(draftResponse.Body).Decode(&draft); err != nil {
		t.Fatal(err)
	}
	issue := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/issue", "", nil)
	if issue.StatusCode != http.StatusOK {
		t.Fatalf("issue invoice: status %d", issue.StatusCode)
	}

	sendPayment := func(body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+"/documents/"+draft.ID+"/payments", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "payment-api-request-001")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	body := `{"date":"2026-11-08","amountCents":4000,"method":"EFT","reference":"IDEMPOTENCY-API-001"}`
	first := sendPayment(body)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first payment status = %d", first.StatusCode)
	}
	first.Body.Close()

	replay := sendPayment(body)
	if replay.StatusCode != http.StatusCreated {
		t.Fatalf("identical retry status = %d", replay.StatusCode)
	}
	replay.Body.Close()

	changed := sendPayment(`{"date":"2026-11-08","amountCents":5000,"method":"EFT","reference":"IDEMPOTENCY-API-001"}`)
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("changed request with reused key status = %d, want %d", changed.StatusCode, http.StatusConflict)
	}
	changed.Body.Close()

	after := getInvoiceThroughAPI(t, base, draft.ID)
	if len(after.Payments) != 1 || after.Payments[0].AmountCents != 4000 || after.Payments[0].Reference != "IDEMPOTENCY-API-001" {
		t.Fatalf("idempotent payment API produced duplicate or changed records: %+v", after.Payments)
	}
}
