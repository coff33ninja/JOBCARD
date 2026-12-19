package api

import (
	"net/http"
	"strings"

	"jobcard/internal/core"
	"jobcard/internal/domain"
)

func (s *Server) listPurchases(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := core.PurchaseFilter{SupplierID: strings.TrimSpace(query.Get("supplierId")), Status: strings.TrimSpace(query.Get("status")), From: strings.TrimSpace(query.Get("from")), To: strings.TrimSpace(query.Get("to"))}
	if filter.Status != "" && filter.Status != "draft" && filter.Status != "ordered" && filter.Status != "partially_received" && filter.Status != "received" && filter.Status != "cancelled" {
		writeErr(w, bad("Unsupported purchase status filter"))
		return
	}
	if filter.From != "" && !domain.ValidDate(filter.From) {
		writeErr(w, bad("from must be YYYY-MM-DD"))
		return
	}
	if filter.To != "" && !domain.ValidDate(filter.To) {
		writeErr(w, bad("to must be YYYY-MM-DD"))
		return
	}
	if filter.From != "" && filter.To != "" && filter.From > filter.To {
		writeErr(w, bad("from must be on or before to"))
		return
	}
	values, err := s.Svc.ListPurchases(filter)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createPurchase(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var input core.PurchaseInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.CreatePurchase(input, key)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) getPurchase(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.GetPurchase(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) updatePurchase(w http.ResponseWriter, r *http.Request) {
	var input core.PurchaseUpdateInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.UpdatePurchase(r.PathValue("id"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) setPurchaseStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status string `json:"status"`
	}
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.SetPurchaseStatus(r.PathValue("id"), input.Status)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) addPurchaseLine(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var input core.PurchaseLineInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.AddPurchaseLine(r.PathValue("id"), input, key)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) updatePurchaseLine(w http.ResponseWriter, r *http.Request) {
	var input core.PurchaseLineInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.UpdatePurchaseLine(r.PathValue("id"), r.PathValue("lineId"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) deletePurchaseLine(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.DeletePurchaseLine(r.PathValue("id"), r.PathValue("lineId"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) receivePurchase(w http.ResponseWriter, r *http.Request) {
	var input core.ReceivePurchaseInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.ReceivePurchase(r.PathValue("id"), input, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) listPurchaseReceipts(w http.ResponseWriter, r *http.Request) {
	values, err := s.Svc.ListPurchaseReceipts(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createPurchaseShipment(w http.ResponseWriter, r *http.Request) {
	var input core.PurchaseShipmentInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.CreatePurchaseShipment(r.PathValue("id"), input, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) listPurchaseShipments(w http.ResponseWriter, r *http.Request) {
	values, err := s.Svc.ListPurchaseShipments(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) setPurchaseShipmentStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.SetPurchaseShipmentStatus(r.PathValue("id"), input.Status, input.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) listPurchaseSupplierInvoices(w http.ResponseWriter, r *http.Request) {
	values, err := s.Svc.ListPurchaseSupplierInvoices(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createPurchaseSupplierInvoice(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierInvoiceInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.CreateSupplierInvoice(r.PathValue("id"), input, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) listSupplierInvoices(w http.ResponseWriter, r *http.Request) {
	values, err := s.Svc.ListSupplierInvoices(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) addSupplierInvoicePayment(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierPaymentInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	input.IdempotencyKey = r.Header.Get("Idempotency-Key")
	value, err := s.Svc.AddSupplierPayment(r.PathValue("id"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) listSupplierReturns(w http.ResponseWriter, _ *http.Request) {
	values, err := s.Svc.ListSupplierReturns()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createSupplierReturn(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierReturnInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	input.IdempotencyKey = r.Header.Get("Idempotency-Key")
	value, err := s.Svc.CreateSupplierReturn(input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) setSupplierReturnStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.SetSupplierReturnStatus(r.PathValue("id"), input.Status, input.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) linkSupplierReturnCreditNote(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierReturnCreditInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.LinkSupplierReturnCreditNote(r.PathValue("id"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) createSupplierCreditNote(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierCreditNoteInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	input.IdempotencyKey = r.Header.Get("Idempotency-Key")
	value, err := s.Svc.CreateSupplierCreditNote(r.PathValue("id"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) reverseSupplierPayment(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierPaymentReversalInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	input.IdempotencyKey = r.Header.Get("Idempotency-Key")
	value, err := s.Svc.ReverseSupplierPayment(r.PathValue("invoiceId"), r.PathValue("paymentId"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) voidSupplierInvoice(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.VoidSupplierInvoice(r.PathValue("id"), input.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) getSupplierInvoiceReconciliation(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.GetSupplierInvoiceReconciliation(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) reconcileSupplierInvoice(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierInvoiceReconciliationInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.ReconcileSupplierInvoice(r.PathValue("id"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) listSupplierPaymentBatches(w http.ResponseWriter, r *http.Request) {
	values, err := s.Svc.ListSupplierPaymentBatches(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createSupplierPaymentBatch(w http.ResponseWriter, r *http.Request) {
	var input core.SupplierPaymentBatchInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	input.IdempotencyKey = r.Header.Get("Idempotency-Key")
	value, err := s.Svc.CreateSupplierPaymentBatch(r.PathValue("id"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) createPurchaseShipmentParcel(w http.ResponseWriter, r *http.Request) {
	var input core.PurchaseShipmentParcelInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.CreatePurchaseShipmentParcel(r.PathValue("id"), input, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) setPurchaseShipmentParcelStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.SetPurchaseShipmentParcelStatus(r.PathValue("id"), r.PathValue("parcelId"), input.Status, input.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}
