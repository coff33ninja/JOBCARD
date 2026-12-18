package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"jobcard/internal/domain"
)

func TestClientPaymentReversalHTTPWorkflowAndIdempotency(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"
	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Refund API Client"}`, jsonHdr)
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	clientResponse.Body.Close()
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("client status=%d", clientResponse.StatusCode)
	}
	draftResponse := do(t, http.MethodPost, base+"/documents", `{"type":"invoice","clientId":"`+client.ID+`","reference":"REFUND-API-001","lines":[{"description":"Repair","qty":1,"unitPriceCents":20000}]}`, jsonHdr)
	var draft domain.Doc
	if err := json.NewDecoder(draftResponse.Body).Decode(&draft); err != nil {
		t.Fatal(err)
	}
	draftResponse.Body.Close()
	if draftResponse.StatusCode != http.StatusCreated {
		t.Fatalf("draft status=%d", draftResponse.StatusCode)
	}
	issue := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/issue", "", nil)
	var issued domain.Doc
	if err := json.NewDecoder(issue.Body).Decode(&issued); err != nil {
		t.Fatal(err)
	}
	issue.Body.Close()
	if issue.StatusCode != http.StatusOK || issued.IssueDate == nil {
		t.Fatalf("issue status=%d doc=%+v", issue.StatusCode, issued)
	}
	paymentResponse := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/payments", `{"date":"`+*issued.IssueDate+`","amountCents":20000,"method":"EFT","reference":"REFUND-PAY-001"}`, jsonHdr)
	var paid domain.Doc
	if err := json.NewDecoder(paymentResponse.Body).Decode(&paid); err != nil {
		t.Fatal(err)
	}
	paymentResponse.Body.Close()
	if paymentResponse.StatusCode != http.StatusCreated || paid.Status != "paid" {
		t.Fatalf("payment status=%d doc=%+v", paymentResponse.StatusCode, paid)
	}
	paymentID := paid.Payments[0].ID
	payload := `{"date":"` + *issued.IssueDate + `","amountCents":5000,"reason":"Customer returned an unused part"}`
	post := func(body string, key string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+"/documents/"+draft.ID+"/payments/"+paymentID+"/reversals", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	refund := post(payload, "refund-http-key-001")
	var partial domain.Doc
	if err := json.NewDecoder(refund.Body).Decode(&partial); err != nil {
		t.Fatal(err)
	}
	refund.Body.Close()
	if refund.StatusCode != http.StatusCreated || partial.Status != "partially_paid" || domain.PaidSum(partial.Payments) != 15000 || partial.TotalCents-domain.PaidSum(partial.Payments) != 5000 {
		t.Fatalf("partial refund status=%d doc=%+v", refund.StatusCode, partial)
	}
	payment := partial.Payments[0]
	if payment.ReversedCents != 5000 || len(payment.Reversals) != 1 || payment.Reversals[0].Reason != "Customer returned an unused part" {
		t.Fatalf("refund ledger missing from payment: %+v", payment)
	}
	replay := post(payload, "refund-http-key-001")
	var replayed domain.Doc
	if err := json.NewDecoder(replay.Body).Decode(&replayed); err != nil {
		t.Fatal(err)
	}
	replay.Body.Close()
	if replay.StatusCode != http.StatusCreated || len(replayed.Payments[0].Reversals) != 1 || domain.PaidSum(replayed.Payments) != 15000 {
		t.Fatalf("refund replay duplicated or changed balance: status=%d doc=%+v", replay.StatusCode, replayed)
	}
	changed := post(`{"date":"`+*issued.IssueDate+`","amountCents":4000,"reason":"Different payload"}`, "refund-http-key-001")
	changed.Body.Close()
	if changed.StatusCode != http.StatusConflict {
		t.Fatalf("changed idempotency replay status=%d", changed.StatusCode)
	}
	tooMuch := post(`{"date":"`+*issued.IssueDate+`","amountCents":15001,"reason":"Over refund"}`, "refund-http-key-002")
	tooMuch.Body.Close()
	if tooMuch.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("over-refund status=%d", tooMuch.StatusCode)
	}
	full := post(`{"date":"`+*issued.IssueDate+`","amountCents":15000,"reason":"Remaining payment refunded"}`, "refund-http-key-003")
	var refunded domain.Doc
	if err := json.NewDecoder(full.Body).Decode(&refunded); err != nil {
		t.Fatal(err)
	}
	full.Body.Close()
	if full.StatusCode != http.StatusCreated || refunded.Status != "sent" || domain.PaidSum(refunded.Payments) != 0 || refunded.TotalCents-domain.PaidSum(refunded.Payments) != 20000 {
		t.Fatalf("full refund status=%d doc=%+v", full.StatusCode, refunded)
	}
	repaid := do(t, http.MethodPost, base+"/documents/"+draft.ID+"/payments", `{"date":"`+*issued.IssueDate+`","amountCents":20000,"method":"Card","reference":"REPAY"}`, jsonHdr)
	var settled domain.Doc
	if err := json.NewDecoder(repaid.Body).Decode(&settled); err != nil {
		t.Fatal(err)
	}
	repaid.Body.Close()
	if repaid.StatusCode != http.StatusCreated || settled.Status != "paid" || domain.PaidSum(settled.Payments) != 20000 {
		t.Fatalf("invoice could not be repaid after refund: status=%d doc=%+v", repaid.StatusCode, settled)
	}
}
