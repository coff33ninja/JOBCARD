// Package api is the HTTP layer: thin handlers over core.Service, JSON in and out.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"jobcard/internal/backup"
	"jobcard/internal/core"
	"jobcard/internal/export"
)

// Server serves the JobCard API and optional static frontend.
type Server struct {
	Svc       *core.Service
	Backup    *backup.Manager
	Templates export.Templates // editable .docx layouts
	Static    string           // optional: directory with the built UI (dist)

	// Loopback is true when the listener is bound to localhost only (enables the Host check).
	Loopback     bool
	TrustedHosts []string // exact hostnames accepted behind a trusted reverse proxy
	// Token, when set, is required as "Authorization: Bearer <token>" on every /api/ request.
	Token           string
	ActivateProfile func(string)
	MoveData        func(string, string)
	PickFolder      func(string, string) (string, error)
}

// Handler returns the secured HTTP handler for the API and optional frontend.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	const v = "/api/v1"
	mux.HandleFunc("GET "+v+"/clients", s.listClients)
	mux.HandleFunc("GET "+v+"/clients/archived", s.listArchivedClients)
	mux.HandleFunc("POST "+v+"/clients/check-duplicates", s.findDuplicateClients)
	mux.HandleFunc("POST "+v+"/clients", s.createClient)
	mux.HandleFunc("PUT "+v+"/clients/{id}", s.updateClient)
	mux.HandleFunc("DELETE "+v+"/clients/{id}", s.archiveClient)
	mux.HandleFunc("POST "+v+"/clients/{id}/restore", s.restoreClient)
	mux.HandleFunc("GET "+v+"/contracts", s.listContracts)
	mux.HandleFunc("POST "+v+"/contracts", s.createContract)
	mux.HandleFunc("GET "+v+"/contracts/{id}", s.getContract)
	mux.HandleFunc("PUT "+v+"/contracts/{id}", s.updateContract)
	mux.HandleFunc("POST "+v+"/contracts/{id}/status", s.setContractStatus)
	mux.HandleFunc("GET "+v+"/contracts/{id}/documents", s.listContractDocuments)
	mux.HandleFunc("POST "+v+"/contracts/{id}/documents", s.uploadContractDocument)
	mux.HandleFunc("GET "+v+"/contract-documents/{id}/file", s.downloadContractDocument)
	mux.HandleFunc("GET "+v+"/stock/suppliers", s.listSuppliers)
	mux.HandleFunc("POST "+v+"/stock/suppliers", s.createSupplier)
	mux.HandleFunc("PUT "+v+"/stock/suppliers/{id}", s.updateSupplier)
	mux.HandleFunc("POST "+v+"/stock/suppliers/{id}/archive", s.archiveSupplier)
	mux.HandleFunc("POST "+v+"/stock/suppliers/{id}/restore", s.restoreSupplier)
	mux.HandleFunc("GET "+v+"/stock/suppliers/{id}/invoices", s.listSupplierInvoices)
	mux.HandleFunc("GET "+v+"/stock/suppliers/{id}/payment-batches", s.listSupplierPaymentBatches)
	mux.HandleFunc("POST "+v+"/stock/suppliers/{id}/payment-batches", s.createSupplierPaymentBatch)
	mux.HandleFunc("GET "+v+"/stock/couriers", s.listCouriers)
	mux.HandleFunc("POST "+v+"/stock/couriers", s.createCourier)
	mux.HandleFunc("PUT "+v+"/stock/couriers/{id}", s.updateCourier)
	mux.HandleFunc("POST "+v+"/stock/couriers/{id}/archive", s.archiveCourier)
	mux.HandleFunc("POST "+v+"/stock/couriers/{id}/restore", s.restoreCourier)
	mux.HandleFunc("GET "+v+"/stock/couriers/{id}/services", s.listCourierServices)
	mux.HandleFunc("POST "+v+"/stock/couriers/{id}/services", s.createCourierService)
	mux.HandleFunc("PUT "+v+"/stock/courier-services/{id}", s.updateCourierService)
	mux.HandleFunc("POST "+v+"/stock/courier-services/{id}/archive", s.archiveCourierService)
	mux.HandleFunc("POST "+v+"/stock/courier-services/{id}/restore", s.restoreCourierService)
	mux.HandleFunc("GET "+v+"/stock/purchases", s.listPurchases)
	mux.HandleFunc("POST "+v+"/stock/purchases", s.createPurchase)
	mux.HandleFunc("GET "+v+"/stock/purchases/{id}", s.getPurchase)
	mux.HandleFunc("PUT "+v+"/stock/purchases/{id}", s.updatePurchase)
	mux.HandleFunc("POST "+v+"/stock/purchases/{id}/status", s.setPurchaseStatus)
	mux.HandleFunc("POST "+v+"/stock/purchases/{id}/receive", s.receivePurchase)
	mux.HandleFunc("GET "+v+"/stock/purchases/{id}/receipts", s.listPurchaseReceipts)
	mux.HandleFunc("GET "+v+"/stock/purchases/{id}/shipments", s.listPurchaseShipments)
	mux.HandleFunc("GET "+v+"/stock/purchases/{id}/supplier-invoices", s.listPurchaseSupplierInvoices)
	mux.HandleFunc("POST "+v+"/stock/purchases/{id}/supplier-invoices", s.createPurchaseSupplierInvoice)
	mux.HandleFunc("POST "+v+"/stock/purchases/{id}/shipments", s.createPurchaseShipment)
	mux.HandleFunc("POST "+v+"/stock/shipments/{id}/status", s.setPurchaseShipmentStatus)
	mux.HandleFunc("POST "+v+"/stock/shipments/{id}/parcels", s.createPurchaseShipmentParcel)
	mux.HandleFunc("POST "+v+"/stock/shipments/{id}/parcels/{parcelId}/status", s.setPurchaseShipmentParcelStatus)
	mux.HandleFunc("POST "+v+"/stock/supplier-invoices/{id}/payments", s.addSupplierInvoicePayment)
	mux.HandleFunc("POST "+v+"/stock/supplier-invoices/{id}/credit-notes", s.createSupplierCreditNote)
	mux.HandleFunc("GET "+v+"/stock/supplier-invoices/{id}/reconciliation", s.getSupplierInvoiceReconciliation)
	mux.HandleFunc("POST "+v+"/stock/supplier-invoices/{id}/reconciliation", s.reconcileSupplierInvoice)
	mux.HandleFunc("POST "+v+"/stock/supplier-invoices/{invoiceId}/payments/{paymentId}/reversals", s.reverseSupplierPayment)
	mux.HandleFunc("POST "+v+"/stock/supplier-invoices/{id}/void", s.voidSupplierInvoice)
	mux.HandleFunc("GET "+v+"/stock/supplier-invoices/{id}/documents", s.listSupplierInvoiceDocuments)
	mux.HandleFunc("POST "+v+"/stock/supplier-invoices/{id}/documents", s.uploadSupplierInvoiceDocument)
	mux.HandleFunc("GET "+v+"/stock/supplier-invoice-documents/{id}/file", s.downloadSupplierInvoiceDocument)
	mux.HandleFunc("GET "+v+"/stock/supplier-invoices/{invoiceId}/payments/{paymentId}/proofs", s.listSupplierPaymentProofs)
	mux.HandleFunc("POST "+v+"/stock/supplier-invoices/{invoiceId}/payments/{paymentId}/proofs", s.uploadSupplierPaymentProof)
	mux.HandleFunc("GET "+v+"/stock/supplier-payment-proofs/{id}/file", s.downloadSupplierPaymentProof)
	mux.HandleFunc("POST "+v+"/stock/purchases/{id}/lines", s.addPurchaseLine)
	mux.HandleFunc("PUT "+v+"/stock/purchases/{id}/lines/{lineId}", s.updatePurchaseLine)
	mux.HandleFunc("DELETE "+v+"/stock/purchases/{id}/lines/{lineId}", s.deletePurchaseLine)
	mux.HandleFunc("GET "+v+"/stock", s.listStockItems)
	mux.HandleFunc("GET "+v+"/stock/allocations", s.listStockAllocations)
	mux.HandleFunc("GET "+v+"/stock/adjustments", s.listStockAdjustments)
	mux.HandleFunc("GET "+v+"/stock/returns", s.listSupplierReturns)
	mux.HandleFunc("POST "+v+"/stock/returns", s.createSupplierReturn)
	mux.HandleFunc("POST "+v+"/stock/returns/{id}/status", s.setSupplierReturnStatus)
	mux.HandleFunc("POST "+v+"/stock/returns/{id}/credit-note", s.linkSupplierReturnCreditNote)
	mux.HandleFunc("GET "+v+"/stock/return-dispatches", s.listSupplierReturnDispatches)
	mux.HandleFunc("POST "+v+"/stock/returns/{id}/dispatch", s.createSupplierReturnDispatch)
	mux.HandleFunc("POST "+v+"/stock/return-dispatches/{id}/status", s.setSupplierReturnDispatchStatus)
	mux.HandleFunc("POST "+v+"/stock/return-dispatches/{id}/proofs", s.uploadSupplierReturnDispatchProof)
	mux.HandleFunc("GET "+v+"/stock/return-dispatch-proofs/{id}/download", s.downloadSupplierReturnDispatchProof)
	mux.HandleFunc("GET "+v+"/stock/reservations", s.listStockReservations)
	mux.HandleFunc("POST "+v+"/stock/reservations", s.createStockReservation)
	mux.HandleFunc("POST "+v+"/stock/reservations/{id}/status", s.setStockReservationStatus)
	mux.HandleFunc("POST "+v+"/stock/reservations/{id}/convert", s.convertStockReservation)
	mux.HandleFunc("GET "+v+"/stock/serials", s.listStockSerials)
	mux.HandleFunc("POST "+v+"/stock/serials/{id}/events", s.recordStockSerialEvent)
	mux.HandleFunc("POST "+v+"/stock/intakes", s.createStockIntake)
	mux.HandleFunc("POST "+v+"/stock/items/{id}/assign", s.assignStock)
	mux.HandleFunc("POST "+v+"/stock/allocations/{id}/reverse", s.reverseStockAllocation)
	mux.HandleFunc("POST "+v+"/stock/items/{id}/adjustments", s.adjustStock)
	mux.HandleFunc("POST "+v+"/services", s.createService)
	mux.HandleFunc("POST "+v+"/services/categories", s.createServiceCategory)
	mux.HandleFunc("PUT "+v+"/services/categories/{key}", s.updateServiceCategory)
	mux.HandleFunc("DELETE "+v+"/services/categories/{key}", s.deleteServiceCategory)
	mux.HandleFunc("GET "+v+"/services", s.listServices)
	mux.HandleFunc("GET "+v+"/services/categories", s.listServiceCategories)
	mux.HandleFunc("GET "+v+"/services/usage", s.listServiceUsage)
	mux.HandleFunc("GET "+v+"/services/{id}/price-history", s.listServicePriceHistory)
	mux.HandleFunc("GET "+v+"/services/{id}", s.getService)
	mux.HandleFunc("PUT "+v+"/services/{id}", s.updateService)
	mux.HandleFunc("POST "+v+"/services/{id}/archive", s.archiveService)
	mux.HandleFunc("POST "+v+"/services/{id}/restore", s.restoreService)
	mux.HandleFunc("POST "+v+"/documents/{id}/services", s.addServicesToDocument)
	mux.HandleFunc("GET "+v+"/documents", s.listDocuments)
	mux.HandleFunc("GET "+v+"/documents/archived", s.listArchivedDocuments)
	mux.HandleFunc("GET "+v+"/documents/{id}", s.getDocument)
	mux.HandleFunc("POST "+v+"/documents", s.createDraft)
	mux.HandleFunc("PUT "+v+"/documents/{id}", s.updateDraft)
	mux.HandleFunc("POST "+v+"/documents/{id}/archive", s.archiveDraft)
	mux.HandleFunc("POST "+v+"/documents/{id}/restore", s.restoreDraft)
	mux.HandleFunc("DELETE "+v+"/documents/{id}", s.deleteDraft)
	mux.HandleFunc("POST "+v+"/documents/{id}/issue", s.issue)
	mux.HandleFunc("POST "+v+"/documents/{id}/follow-up", s.setFollowUp)
	mux.HandleFunc("POST "+v+"/documents/{id}/payments", s.addPayment)
	mux.HandleFunc("POST "+v+"/documents/{id}/payments/{paymentId}/reversals", s.reversePayment)
	mux.HandleFunc("GET "+v+"/payments/{id}/proofs", s.listPaymentProofs)
	mux.HandleFunc("POST "+v+"/payments/{id}/proofs", s.uploadPaymentProof)
	mux.HandleFunc("GET "+v+"/payment-proofs/{id}/file", s.downloadPaymentProof)
	mux.HandleFunc("POST "+v+"/documents/{id}/status", s.setStatus)
	mux.HandleFunc("POST "+v+"/quotations/{id}/replacement", s.createReplacementQuotation)
	mux.HandleFunc("PUT "+v+"/quotations/{id}/revision", s.updateIssuedQuotation)
	mux.HandleFunc("GET "+v+"/quotations/{id}/revisions", s.listQuotationRevisions)
	mux.HandleFunc("POST "+v+"/quotations/{id}/convert", s.convert)
	mux.HandleFunc("POST "+v+"/documents/{id}/export", s.exportDoc)
	mux.HandleFunc("POST "+v+"/documents/{id}/reveal", s.reveal)
	mux.HandleFunc("GET "+v+"/dashboard", s.dashboard)
	mux.HandleFunc("GET "+v+"/approvals", s.listActionApprovals)
	mux.HandleFunc("GET "+v+"/approvals/history", s.listActionApprovalHistory)
	mux.HandleFunc("POST "+v+"/approvals/{id}/decision", s.decideActionApproval)
	mux.HandleFunc("POST "+v+"/approvals/{id}/reconciliation", s.reconcileActionApproval)
	mux.HandleFunc("GET "+v+"/attachments/diagnostics", s.attachmentDiagnostics)
	mux.HandleFunc("GET "+v+"/backup/status", s.backupStatus)
	mux.HandleFunc("POST "+v+"/backup/run", s.runBackup)
	mux.HandleFunc("GET "+v+"/backup/export", s.exportBackup)
	mux.HandleFunc("POST "+v+"/data/import", s.importData)
	mux.HandleFunc("POST "+v+"/data/activate", s.activateImportedProfile)
	mux.HandleFunc("POST "+v+"/data/move", s.moveDataLocation)
	mux.HandleFunc("POST "+v+"/storage/pick-folder", s.pickStorageFolder)
	mux.HandleFunc("GET "+v+"/settings", s.getSettings)
	mux.HandleFunc("PUT "+v+"/settings", s.putSettings)
	mux.HandleFunc("GET "+v+"/storage", func(w http.ResponseWriter, _ *http.Request) {
		storage := s.Svc.Storage()
		storage.TemplatesDir = s.Templates.Dir
		writeJSON(w, 200, storage)
	})
	mux.HandleFunc("GET "+v+"/capabilities", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, export.DetectCapabilities()) })
	mux.HandleFunc("GET "+v+"/register/export.xlsx", s.registerXLSX)
	mux.HandleFunc(v+"/", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, &core.AppError{Status: 404, Code: "NOT_FOUND", Message: "No such endpoint"})
	})
	if s.Static != "" {
		mux.HandleFunc("/", s.static)
	}
	return s.secure(cors(s.auditWrites(mux)))
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	var ae *core.AppError
	if !errors.As(err, &ae) {
		log.Printf("event=api_internal_error error_type=%T", err)
		ae = &core.AppError{Status: 500, Code: "INTERNAL_ERROR", Message: "Internal server error"}
	}
	body := map[string]any{"code": ae.Code, "message": ae.Message}
	if len(ae.Fields) > 0 {
		body["fields"] = ae.Fields
	}
	writeJSON(w, ae.Status, map[string]any{"error": body})
}

func bad(msg string) error {
	return &core.AppError{Status: 400, Code: "VALIDATION_FAILED", Message: msg}
}

func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return bad("Request body must be valid JSON")
	}
	return nil
}

// cors lets the Vite dev server (any localhost port) call the API.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" {
			if u, err := url.Parse(o); err == nil {
				h, _, _ := net.SplitHostPort(u.Host)
				if h == "" {
					h = u.Host
				}
				if h == "localhost" || h == "127.0.0.1" || h == "[::1]" || h == "::1" {
					w.Header().Set("Access-Control-Allow-Origin", o)
					w.Header().Set("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
					w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, Idempotency-Key")
					w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition, X-Saved-Path")
				}
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	p := filepath.Join(s.Static, filepath.FromSlash(strings.TrimPrefix(filepath.ToSlash(filepath.Clean("/"+r.URL.Path)), "/")))
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		http.ServeFile(w, r, p)
		return
	}
	http.ServeFile(w, r, filepath.Join(s.Static, "index.html"))
}

// ---------- clients ----------

func (s *Server) listClients(w http.ResponseWriter, _ *http.Request) {
	v, err := s.Svc.ListClients()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) listArchivedClients(w http.ResponseWriter, _ *http.Request) {
	v, err := s.Svc.ListArchivedClients()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) createClient(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in core.ClientInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = key
	c, err := s.Svc.CreateClient(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, c)
}

func (s *Server) findDuplicateClients(w http.ResponseWriter, r *http.Request) {
	var in core.ClientInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	matches, err := s.Svc.FindPotentialDuplicateClients(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, matches)
}

func (s *Server) updateClient(w http.ResponseWriter, r *http.Request) {
	var in core.ClientInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	c, err := s.Svc.UpdateClient(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, c)
}

func (s *Server) archiveClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.Svc.ArchiveClient(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, c)
}

func (s *Server) restoreClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.Svc.RestoreClient(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, c)
}

// ---------- documents ----------

func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	docs, err := s.Svc.ListDocuments(core.DocFilters{
		Type: q.Get("type"), Status: q.Get("status"), ClientID: q.Get("clientId"), Q: q.Get("q"), From: q.Get("from"), To: q.Get("to"),
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, docs)
}

func (s *Server) listArchivedDocuments(w http.ResponseWriter, _ *http.Request) {
	docs, err := s.Svc.ListArchivedDocuments()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (s *Server) getDocument(w http.ResponseWriter, r *http.Request) {
	d, err := s.Svc.GetDocument(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) archiveDraft(w http.ResponseWriter, r *http.Request) {
	d, err := s.Svc.ArchiveDraft(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) restoreDraft(w http.ResponseWriter, r *http.Request) {
	d, err := s.Svc.RestoreDraft(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) deleteDraft(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	if !body.Confirm {
		writeErr(w, &core.AppError{Status: http.StatusBadRequest, Code: "CONFIRMATION_REQUIRED",
			Message: "Permanently deleting a draft requires explicit confirmation"})
		return
	}
	d, err := s.Svc.DeleteDraft(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) createDraft(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in core.DraftInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = key
	d, err := s.Svc.CreateDraft(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, d)
}

func (s *Server) updateDraft(w http.ResponseWriter, r *http.Request) {
	var in core.DraftInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	d, err := s.Svc.UpdateDraft(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) createReplacementQuotation(w http.ResponseWriter, r *http.Request) {
	d, err := s.Svc.CreateReplacementQuotation(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) updateIssuedQuotation(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		core.DraftInput
		Confirm bool `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = key
	d, err := s.Svc.UpdateIssuedQuotation(r.PathValue("id"), in.DraftInput, in.Confirm)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) listQuotationRevisions(w http.ResponseWriter, r *http.Request) {
	revisions, err := s.Svc.ListQuotationRevisions(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, revisions)
}

func (s *Server) issue(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IssueDate string `json:"issueDate"`
	}
	if r.ContentLength != 0 {
		if err := decode(r, &body); err != nil {
			writeErr(w, err)
			return
		}
	}
	d, err := s.Svc.IssueDocument(r.PathValue("id"), body.IssueDate)
	if err != nil {
		writeErr(w, err)
		return
	}
	if _, ferr := s.Svc.EnsureClientFolder(d.ClientID); ferr != nil {
		log.Printf("event=client_folder_create_failed error_type=%T", ferr) // numbering already committed; folder is retried on export
	}
	writeJSON(w, 200, d)
}

func (s *Server) setFollowUp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FollowUpDate json.RawMessage `json:"followUpDate"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	if body.FollowUpDate == nil {
		writeErr(w, bad("followUpDate is required"))
		return
	}

	var followUpDate *string
	if string(body.FollowUpDate) != "null" {
		var value string
		if err := json.Unmarshal(body.FollowUpDate, &value); err != nil {
			writeErr(w, bad("followUpDate must be a date or null"))
			return
		}
		followUpDate = &value
	}
	d, err := s.Svc.SetFollowUpDate(r.PathValue("id"), followUpDate)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) addPayment(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in core.PaymentInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = key
	d, err := s.Svc.AddPayment(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, d)
}

func (s *Server) reversePayment(w http.ResponseWriter, r *http.Request) {
	var in core.PaymentReversalInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = r.Header.Get("Idempotency-Key")
	doc, err := s.Svc.ReversePayment(r.PathValue("id"), r.PathValue("paymentId"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) setStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if strings.TrimSpace(in.Status) == "" {
		writeErr(w, &core.AppError{Status: 400, Code: "VALIDATION_FAILED", Message: "status is required", Fields: map[string]string{"status": "Required"}})
		return
	}
	d, err := s.Svc.SetStatusWithReason(r.PathValue("id"), in.Status, in.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) convert(w http.ResponseWriter, r *http.Request) {
	d, err := s.Svc.ConvertQuotation(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, d)
}

// ---------- export / reveal ----------

func (s *Server) exportDoc(w http.ResponseWriter, r *http.Request) {
	res, err := s.Svc.ExportDocument(r.PathValue("id"), r.URL.Query().Get("format"), s.Templates)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", res.Mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, res.Filename))
	w.Header().Set("X-Saved-Path", res.SavedPath)
	w.WriteHeader(200)
	_, _ = w.Write(res.Data)
}

func (s *Server) reveal(w http.ResponseWriter, r *http.Request) {
	folder, err := s.Svc.RevealFolder(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"success": true, "path": folder})
}

func (s *Server) backupStatus(w http.ResponseWriter, _ *http.Request) {
	if s.Backup == nil {
		writeJSON(w, http.StatusOK, backup.Status{})
		return
	}
	writeJSON(w, http.StatusOK, s.Backup.Status())
}

func (s *Server) runBackup(w http.ResponseWriter, r *http.Request) {
	if s.Backup == nil {
		writeErr(w, &core.AppError{Status: http.StatusServiceUnavailable, Code: "BACKUP_UNAVAILABLE", Message: "Backup service is unavailable"})
		return
	}
	manifest, err := s.Backup.RunNow(r.Context())
	if err != nil {
		log.Printf("event=backup_run_failed error_type=%T", err)
		writeErr(w, &core.AppError{Status: http.StatusInternalServerError, Code: "BACKUP_FAILED", Message: "Backup could not be completed. Check the backup status and application log."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "createdAt": manifest.CreatedAt, "entries": len(manifest.Entries), "status": s.Backup.Status()})
}

// ---------- dashboard / settings / register ----------

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	year := 0
	if y := r.URL.Query().Get("year"); y != "" {
		n, err := strconv.Atoi(y)
		if err != nil || n < 1970 || n > 9999 {
			writeErr(w, bad("year must be a four digit year"))
			return
		}
		year = n
	}
	d, err := s.Svc.Dashboard(year)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) listActionApprovals(w http.ResponseWriter, _ *http.Request) {
	approvals, err := s.Svc.ListPendingActionApprovals()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approvals)
}

func (s *Server) listActionApprovalHistory(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			writeErr(w, bad("limit must be an integer from 1 to 200"))
			return
		}
		limit = n
	}
	approvals, err := s.Svc.ListRecentActionApprovals(limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approvals)
}

func (s *Server) decideActionApproval(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Approve *bool `json:"approve"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	if body.Approve == nil {
		writeErr(w, bad("approve must be provided as a boolean"))
		return
	}
	approval, err := s.Svc.DecideActionApproval(r.PathValue("id"), *body.Approve)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approval)
}

func (s *Server) reconcileActionApproval(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Outcome     string `json:"outcome"`
		Explanation string `json:"explanation"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	approval, err := s.Svc.ReconcileActionApproval(r.PathValue("id"), body.Outcome, body.Explanation)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approval)
}

func (s *Server) getSettings(w http.ResponseWriter, _ *http.Request) {
	st, err := s.Svc.GetSettings()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, st)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.Svc.GetSettings() // start from current so omitted fields keep their value
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := decode(r, &st); err != nil {
		writeErr(w, err)
		return
	}
	out, err := s.Svc.UpdateSettings(st)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) registerXLSX(w http.ResponseWriter, _ *http.Request) {
	data, name, err := s.Svc.RegisterSpreadsheet()
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

// auditWrites records every state-changing API call (method, path, status). Bodies are not stored.
func (s *Server) auditWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isDuplicateCheck := r.Method == http.MethodPost && r.URL.Path == "/api/v1/clients/check-duplicates"
		if isDuplicateCheck {
			next.ServeHTTP(w, r)
			return
		}
		isBackupExport := r.Method == http.MethodGet && r.URL.Path == "/api/v1/backup/export"
		if ((r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodDelete) && !isBackupExport) || !strings.HasPrefix(r.URL.Path, "/api/") || s.Svc == nil {
			next.ServeHTTP(w, r)
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		action := safeAuditAction(r.Method, r.URL.Path)
		defer func() {
			if recovered := recover(); recovered != nil {
				s.Svc.Audit("api", action, "", "handler panicked; status 500")
				panic(recovered)
			}
			s.Svc.Audit("api", action, "", fmt.Sprintf("status %d", rec.status))
		}()
		next.ServeHTTP(rec, r)
	})
}

// safeAuditAction retains route structure but never records user-controlled resource IDs or unknown path segments.
func safeAuditAction(method, path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 3 || parts[0] != "api" || parts[1] != "v1" {
		return method + " /api/v1/{unknown}"
	}
	route := []string{"api", "v1", parts[2]}
	appendKnown := func(values ...string) {
		for _, value := range values {
			route = append(route, value)
		}
	}
	switch parts[2] {
	case "clients":
		if len(parts) >= 4 {
			if parts[3] == "archived" || parts[3] == "check-duplicates" {
				appendKnown(parts[3])
			} else {
				appendKnown("{id}")
				if len(parts) >= 5 && parts[4] == "restore" {
					appendKnown("restore")
				}
			}
		}
	case "stock":
		if len(parts) >= 4 {
			if parts[3] == "intakes" {
				appendKnown("intakes")
			} else if parts[3] == "items" {
				appendKnown("items")
				if len(parts) >= 5 {
					appendKnown("{id}")
				}
				if len(parts) >= 6 && parts[5] == "assign" {
					appendKnown("assign")
				}
			}
		}
	case "documents":
		if len(parts) >= 4 {
			appendKnown("{id}")
			if len(parts) >= 5 {
				switch parts[4] {
				case "archive", "restore", "issue", "follow-up", "payments", "status", "export", "reveal":
					appendKnown(parts[4])
				}
			}
		}
	case "quotations":
		if len(parts) >= 4 {
			appendKnown("{id}")
			if len(parts) >= 5 {
				switch parts[4] {
				case "replacement", "revision", "revisions", "convert":
					appendKnown(parts[4])
				}
			}
		}
	case "approvals":
		if len(parts) >= 4 {
			if parts[3] == "history" {
				appendKnown("history")
			} else {
				appendKnown("{id}")
				if len(parts) >= 5 {
					switch parts[4] {
					case "decision", "reconciliation":
						appendKnown(parts[4])
					}
				}
			}
		}
	case "settings":
		// No dynamic path segments.
	case "backup":
		if len(parts) >= 4 && parts[3] == "export" {
			appendKnown("export")
		}
	case "data":
		if len(parts) >= 4 {
			switch parts[3] {
			case "import", "activate", "move":
				appendKnown(parts[3])
			}
		}
	case "register":
		if len(parts) >= 4 && parts[3] == "export.xlsx" {
			appendKnown("export.xlsx")
		}
	default:
		return method + " /api/v1/{unknown}"
	}
	return method + " /" + strings.Join(route, "/")
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.wroteHeader {
		return
	}
	r.status = code
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// exportBackup creates a verified full-profile archive and streams it to the caller.
func (s *Server) exportBackup(w http.ResponseWriter, r *http.Request) {
	if s.Svc == nil || s.Svc.DB == nil {
		writeErr(w, &core.AppError{Status: http.StatusServiceUnavailable, Code: "STORAGE_UNAVAILABLE", Message: "Storage service is unavailable"})
		return
	}
	tmp, err := os.CreateTemp("", "jobcard-export-*.zip")
	if err != nil {
		writeErr(w, &core.AppError{Status: 500, Code: "EXPORT_FAILED", Message: "Could not prepare the export archive"})
		return
	}
	path := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(path)
	defer os.Remove(path)
	_, err = backup.Create(r.Context(), backup.Options{DB: s.Svc.DB, DatabasePath: s.Svc.DBPath, DataDir: s.Svc.DataDir, ClientsDir: s.Svc.ClientsDir, TemplatesDir: s.Templates.Dir, OutputPath: path})
	if err != nil {
		log.Printf("event=data_export_failed error_type=%T", err)
		writeErr(w, &core.AppError{Status: 500, Code: "EXPORT_FAILED", Message: "Full-profile export failed. Check storage availability and the application log."})
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeErr(w, &core.AppError{Status: 500, Code: "EXPORT_FAILED", Message: "Could not read the completed export"})
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeErr(w, &core.AppError{Status: 500, Code: "EXPORT_FAILED", Message: "Could not inspect the completed export"})
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=jobcard-full-backup-%s.zip", time.Now().UTC().Format("20060102-150405")))
	w.Header().Set("Cache-Control", "no-store, private")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, file); err != nil {
		log.Printf("event=data_export_stream_failed error_type=%T", err)
	}
}

// importData accepts a verified full-profile archive or an existing JobCard SQLite database.
// Both formats are staged into a new profile. The active profile is never overwritten.
func (s *Server) importData(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.Svc == nil || s.Svc.DB == nil {
		writeErr(w, &core.AppError{Status: http.StatusServiceUnavailable, Code: "STORAGE_UNAVAILABLE", Message: "Storage service is unavailable"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeErr(w, &core.AppError{Status: http.StatusRequestEntityTooLarge, Code: "PAYLOAD_TOO_LARGE", Message: "Import request exceeds the 1 GB limit"})
			return
		}
		writeErr(w, bad("Select a JobCard backup archive or SQLite database and a new destination folder"))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	destination := strings.TrimSpace(r.FormValue("destination"))
	if destination == "" {
		writeErr(w, bad("A new destination folder is required"))
		return
	}
	if !filepath.IsAbs(destination) {
		writeErr(w, bad("Destination must be an absolute folder path on the computer running JobCard"))
		return
	}
	if err := rejectImportDestinationOverlap(destination, s.Svc.DataDir, s.Svc.DBPath, s.Svc.ClientsDir, s.Templates.Dir); err != nil {
		writeErr(w, bad("Choose a new destination folder outside the active JobCard data, client and template folders"))
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, bad("A backup archive or SQLite database file is required"))
		return
	}
	defer file.Close()
	tmp, err := os.CreateTemp("", "jobcard-import-*")
	if err != nil {
		writeErr(w, &core.AppError{Status: 500, Code: "IMPORT_FAILED", Message: "Could not prepare the import workspace"})
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	prefix := make([]byte, 16)
	n, readErr := io.ReadFull(file, prefix)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		tmp.Close()
		writeErr(w, bad("The selected import file could not be read"))
		return
	}
	if _, err := tmp.Write(prefix[:n]); err != nil {
		tmp.Close()
		writeErr(w, &core.AppError{Status: 500, Code: "IMPORT_FAILED", Message: "Could not stage the import file"})
		return
	}
	if _, err := io.Copy(tmp, file); err != nil {
		tmp.Close()
		writeErr(w, &core.AppError{Status: 500, Code: "IMPORT_FAILED", Message: "Could not stage the complete import file"})
		return
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		writeErr(w, &core.AppError{Status: 500, Code: "IMPORT_FAILED", Message: "Could not flush the staged import file"})
		return
	}
	if err := tmp.Close(); err != nil {
		writeErr(w, &core.AppError{Status: 500, Code: "IMPORT_FAILED", Message: "Could not close the staged import file"})
		return
	}
	switch {
	case n >= 4 && string(prefix[:2]) == "PK":
		result, err := backup.Restore(r.Context(), tmpPath, destination)
		if err != nil {
			log.Printf("event=backup_import_failed error=%q", err)
			writeErr(w, bad(importErrorMessage(err)))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"kind": "full-profile", "destination": result.Destination,
			"dataDir": result.DataDir, "clientsDir": result.ClientsDir, "templatesDir": result.TemplatesDir,
			"message": "Full profile imported and verified into a new location. Active business data and files were not changed; this import request was recorded in the active audit log.",
		})
	case n >= 16 && string(prefix[:15]) == "SQLite format 3":
		result, err := backup.ImportDatabase(r.Context(), tmpPath, destination)
		if err != nil {
			log.Printf("event=sqlite_import_failed error=%q", err)
			writeErr(w, bad(importErrorMessage(err)))
			return
		}
		limitations := []string{
			"A SQLite-only import contains database records only.",
			"Client attachments, client export files and custom templates are not included.",
			"Use a full-profile ZIP export to preserve those files.",
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"kind": "database", "destination": result.Destination,
			"dataDir":       filepath.Join(result.Destination, "data"),
			"clientsDir":    filepath.Join(result.Destination, "clients"),
			"templatesDir":  filepath.Join(result.Destination, "templates"),
			"databasePath":  result.DatabasePath,
			"sourceVersion": result.SourceVersion, "targetVersion": result.TargetVersion,
			"limitations": limitations,
			"message":     "Database records imported and migrated into a new profile. Attached files and custom templates are not included; use a full-profile ZIP to preserve them. Active business data and files were not changed; this import request was recorded in the active audit log.",
		})
	default:
		writeErr(w, bad("Unsupported file. Select a JobCard full-backup ZIP or a SQLite database file."))
	}
}

func importErrorMessage(err error) string {
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "already exists"):
		return "The destination folder already exists. Choose a new, empty folder."
	case strings.Contains(message, "newer than this application supports"):
		return "This database was created by a newer JobCard version and cannot be imported by this version."
	case strings.Contains(message, "expected jobcard"):
		return "The selected SQLite file is not a valid JobCard database."
	case strings.Contains(message, "integrity_check") || strings.Contains(message, "foreign_key_check"):
		return "The selected database failed integrity validation and was not imported."
	case strings.Contains(message, "migration"):
		return "The selected database could not be migrated to this version; the active profile was not changed."
	default:
		return "Import failed. Verify that the file is a valid JobCard backup or database and choose a new destination."
	}
}

func rejectImportDestinationOverlap(destination string, activeRoots ...string) error {
	target, err := canonicalImportPath(destination)
	if err != nil {
		return err
	}
	for _, root := range activeRoots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		active, err := canonicalImportPath(root)
		if err != nil {
			return err
		}
		if importPathContains(target, active) || importPathContains(active, target) {
			return errors.New("import destination overlaps the active profile")
		}
	}
	return nil
}

func canonicalImportPath(path string) (string, error) {
	absolute, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	resolved := absolute
	current := absolute
	var suffix []string
	for {
		candidate, evalErr := filepath.EvalSymlinks(current)
		if evalErr == nil {
			resolved = candidate
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			break
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
	return strings.ToLower(filepath.Clean(resolved)), nil
}

func importPathContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	rel = strings.ToLower(rel)
	return rel == "." || (rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// activateImportedProfile switches the launcher to a previously verified profile.
// The active profile is retained on disk; only the remembered folder paths change.
func (s *Server) activateImportedProfile(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Destination string `json:"destination"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&input); err != nil {
		writeErr(w, bad("A valid imported profile destination is required"))
		return
	}
	destination := strings.TrimSpace(input.Destination)
	if destination == "" || !filepath.IsAbs(destination) {
		writeErr(w, bad("Imported profile destination must be an absolute path"))
		return
	}
	for _, root := range []string{s.Svc.DataDir, s.Svc.ClientsDir, s.Templates.Dir} {
		if root != "" && pathsOverlap(destination, root) {
			writeErr(w, bad("Imported profile must be separate from the active profile"))
			return
		}
	}
	for _, path := range []string{filepath.Join(destination, "data", "jobcard.sqlite"), filepath.Join(destination, "clients"), filepath.Join(destination, "templates"), filepath.Join(destination, "restore-config.json")} {
		if _, err := os.Stat(path); err != nil {
			writeErr(w, bad("Selected folder is not a completed, verified JobCard import profile"))
			return
		}
	}
	if s.ActivateProfile == nil {
		writeErr(w, &core.AppError{Status: http.StatusServiceUnavailable, Code: "PROFILE_ACTIVATION_UNAVAILABLE", Message: "Profile activation is not available in this server session"})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"success": true, "message": "Imported profile verified. JobCard is restarting with the selected profile."})
	s.ActivateProfile(destination)
}

func pathsOverlap(a, b string) bool {
	aAbs, errA := filepath.Abs(filepath.Clean(a))
	bAbs, errB := filepath.Abs(filepath.Clean(b))
	if errA != nil || errB != nil {
		return true
	}
	return importPathContains(aAbs, bAbs) || importPathContains(bAbs, aAbs)
}

// moveDataLocation moves the complete active data directory and restarts JobCard.
// The move callback uses the verified pre-move backup and checksum-verified copy path.
func (s *Server) moveDataLocation(w http.ResponseWriter, r *http.Request) {
	if s.Svc == nil || s.Svc.DB == nil {
		writeErr(w, &core.AppError{Status: http.StatusServiceUnavailable, Code: "STORAGE_UNAVAILABLE", Message: "Storage service is unavailable"})
		return
	}
	var input struct {
		Destination string `json:"destination"`
		Kind        string `json:"kind"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&input); err != nil {
		writeErr(w, bad("A valid new data folder path is required"))
		return
	}
	destination := strings.TrimSpace(input.Destination)
	kind := strings.TrimSpace(input.Kind)
	if kind == "" {
		kind = "data"
	}
	if kind != "data" && kind != "clients" && kind != "templates" {
		writeErr(w, bad("Storage kind must be data, clients or templates"))
		return
	}
	if destination == "" || !filepath.IsAbs(destination) {
		writeErr(w, bad("New folder must be an absolute path"))
		return
	}
	active := map[string]string{"data": s.Svc.DataDir, "clients": s.Svc.ClientsDir, "templates": s.Templates.Dir}
	for _, root := range active {
		if root != "" && pathsOverlap(destination, root) {
			writeErr(w, bad("New folder must be separate from the other active storage folders"))
			return
		}
	}
	if info, err := os.Stat(destination); err == nil {
		if !info.IsDir() {
			writeErr(w, bad("New location exists and is not a directory"))
			return
		}
		entries, readErr := os.ReadDir(destination)
		if readErr != nil || len(entries) > 0 {
			writeErr(w, bad("Choose a new or empty destination folder"))
			return
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		writeErr(w, bad("Could not inspect the new data location"))
		return
	}
	if s.MoveData == nil {
		writeErr(w, &core.AppError{Status: http.StatusServiceUnavailable, Code: "DATA_MOVE_UNAVAILABLE", Message: "Data-folder move is not available in this server session"})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"success": true, "message": "A verified safety backup will be created, then JobCard will move the selected folder and restart."})
	s.MoveData(kind, destination)
}

// pickStorageFolder opens the native OS folder picker for a storage destination.
func (s *Server) pickStorageFolder(w http.ResponseWriter, r *http.Request) {
	if s.PickFolder == nil {
		writeErr(w, &core.AppError{Status: http.StatusServiceUnavailable, Code: "FOLDER_PICKER_UNAVAILABLE", Message: "Native folder picker is unavailable"})
		return
	}
	var input struct {
		Initial string `json:"initial"`
		Kind    string `json:"kind"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&input); err != nil {
		writeErr(w, bad("A valid folder picker request is required"))
		return
	}
	kind := strings.TrimSpace(input.Kind)
	descriptions := map[string]string{
		"data":      "Choose JobCard application data folder",
		"clients":   "Choose JobCard client files folder",
		"templates": "Choose JobCard templates folder",
		"backups":   "Choose JobCard backup folder",
		"import":    "Choose parent folder for a new imported JobCard profile",
	}
	description, ok := descriptions[kind]
	if !ok {
		writeErr(w, bad("Folder picker kind must be data, clients, templates, backups or import"))
		return
	}
	selected, err := s.PickFolder(input.Initial, description)
	if err != nil {
		writeErr(w, &core.AppError{Status: http.StatusInternalServerError, Code: "FOLDER_PICKER_FAILED", Message: "Could not open the native folder picker"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": selected})
}
