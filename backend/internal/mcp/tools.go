// Package mcp exposes the JobCard service over the Model Context Protocol.
package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jobcard/internal/core"
	"jobcard/internal/domain"
	"jobcard/internal/export"
)

type tool struct {
	Name        string
	Description string
	Schema      map[string]any
	Write       bool // recorded in the audit log
	Run         func(args json.RawMessage) (any, error)
}

// ---------- JSON schema helpers ----------

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func enum(desc string, vals ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": vals}
}
func arr(items map[string]any, desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": items}
}
func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

var draftProps = func() map[string]any {
	return map[string]any{
		"reference":   str("Short job/device reference, e.g. 'Dell laptop screen replacement'"),
		"scope":       str("Scope of service"),
		"jobCardId":   str("ID (not number) of the related job card, or null to clear"),
		"quotationId": str("ID of the related quotation, or null to clear"),
		"workItems":   arr(obj(map[string]any{"title": str("Item"), "detail": str("What was or will be done")}, "title"), "Work done / proposed"),
		"intakeItems": arr(obj(map[string]any{
			"label": str("Equipment or intake item"),
			"value": str("Received condition, accessories or notes"),
		}, "label", "value"), "Equipment and condition received from the client"),
		"diagnosticSections": arr(obj(map[string]any{
			"title":   str("Diagnostic or report section title"),
			"status":  str("Status or outcome"),
			"details": str("Tests performed, findings, diagnosis or resolution"),
		}, "title", "status", "details"), "Diagnostic findings and resolution sections"),
		"authorization": obj(map[string]any{
			"technicianSignature": str("Technician signature or name"),
			"technicianDate":      str("Technician sign-off date (YYYY-MM-DD)"),
			"clientSignature":     str("Client signature or name"),
			"clientDate":          str("Client sign-off date (YYYY-MM-DD)"),
		}, "technicianSignature", "technicianDate", "clientSignature", "clientDate"),
		"lines": arr(obj(map[string]any{
			"description":         str("Line description"),
			"detail":              str("Optional secondary line description"),
			"qty":                 num("Quantity, greater than 0"),
			"unitPriceCents":      integer("Unit price in cents, excluding tax"),
			"discountBasisPoints": map[string]any{"type": "integer", "minimum": 0, "maximum": 10000, "description": "Optional line discount in basis points: 100 = 1%, 10000 = 100%."},
			"serviceId":           str("Catalogue service ID this line came from. Keep it when rewriting lines"),
			"serviceCode":         str("Catalogue service code, e.g. ONS-01. Keep it when rewriting lines"),
			"priceBasis":          enum("Catalogue price basis. \"from\" means the price is indicative and blocks issuing an invoice; set to \"fixed\" only after the price is agreed with the client", "fixed", "from", "per_unit"),
			"cataloguePriceCents": integer("Catalogue price at the time of selection. Keep it when rewriting lines"),
		}, "description", "qty", "unitPriceCents"), "Line items. Totals are computed by the server."),
		"depositCents":                integer("Deposit in cents (quotations), or null"),
		"documentDiscountBasisPoints": map[string]any{"type": "integer", "minimum": 0, "maximum": 10000, "description": "Optional whole-document discount applied after line discounts and before VAT; 100 = 1%, 10000 = 100%."},
		"terms":                       str("Payment terms text"),
		"exclusions":                  str("Exclusions / assumptions (quotations)"),
		"turnaround":                  str("Estimated turnaround (quotations)"),
		"notes":                       str("Notes and recommendations"),
	}
}

func withProps(base map[string]any, extra map[string]any) map[string]any {
	for k, v := range extra {
		base[k] = v
	}
	return base
}

func clientProps() map[string]any {
	return map[string]any{
		"name": str("Client or business name"), "contact": str("Contact person"), "phone": str("Phone"),
		"email": str("Email"), "address": str("Billing address"), "notes": str("Notes"),
	}
}

func clientCreateProps() map[string]any {
	return withProps(clientProps(), map[string]any{
		"idempotencyKey": str("Required stable 8-128 character retry key"),
	})
}

func draftCreateProps() map[string]any {
	props := withProps(draftProps(), map[string]any{
		"type":           enum("Document type", "quotation", "invoice", "jobcard"),
		"clientId":       str("Existing client ID (use this or newClient)"),
		"newClient":      obj(clientProps(), "name"),
		"idempotencyKey": str("Required stable 8-128 character retry key for the complete draft operation"),
	})
	return props
}

// ---------- tool table (names match mcpTool in src/api/endpoints.ts) ----------

func decode(args json.RawMessage, v any) error {
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	if err := json.Unmarshal(args, v); err != nil {
		return &core.AppError{Status: 400, Code: "VALIDATION_FAILED", Message: "invalid arguments: " + err.Error()}
	}
	return nil
}

type idArgs struct {
	ID string `json:"id"`
}

func (s *Server) tools() []tool {
	svc := s.Svc
	return []tool{
		{Name: "list_clients", Description: "List active clients. Archived clients are available with list_archived_clients.", Schema: obj(map[string]any{}),
			Run: func(_ json.RawMessage) (any, error) { return svc.ListClients() }},
		{Name: "list_stock_items", Description: "List stock intake entries, available quantities, supplier and courier details, and stored markup. Check before assigning stock.", Schema: obj(map[string]any{}),
			Run: func(_ json.RawMessage) (any, error) { return svc.ListStockItems() }},
		{Name: "create_stock_intake", Description: "Request app approval to record purchased stock or stock already on hand. Purchased stock requires its supplier; courier charges can be allocated by item value, quantity, weight in grams, or equally per line. Weight allocation requires a positive per-unit weight for every item. Each item must have an 8–10% markup. After approval, execute the returned ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{
				"source":                 enum("purchase or stock already on hand", "purchase", "on_hand"),
				"idempotencyKey":         str("Required stable 8-128 character retry key"),
				"supplier":               str("Supplier or shop; required for purchases"),
				"couriered":              boolean("Whether this stock intake was couriered"),
				"courierCostCents":       integer("Courier charge in cents, included in allocated client prices"),
				"courierAllocationBasis": enum("How to split courier charges; defaults to value", "value", "quantity", "weight", "equal"),
				"items": arr(obj(map[string]any{
					"description":   str("Stock item description"),
					"quantity":      integer("Quantity received"),
					"unitCostCents": integer("Purchase cost per unit in cents"),
					"markupPercent": integer("Markup for this stock line: 8, 9 or 10"),
					"weightGrams":   integer("Optional per-unit item weight in grams; required when courierAllocationBasis is weight"),
				}, "description", "quantity", "unitCostCents", "markupPercent"), "Items received in this intake"),
			}, "source", "couriered", "courierCostCents", "items", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					core.StockIntakeInput
					IdempotencyKey string `json:"idempotencyKey"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				in.StockIntakeInput.IdempotencyKey = in.IdempotencyKey
				if err := svc.ValidateStockIntake(in.StockIntakeInput); err != nil {
					return nil, err
				}
				return requestActionApproval(svc, "create_stock_intake", "inventory",
					fmt.Sprintf("Record %d stock intake item(s) from %s", len(in.Items), in.Supplier), a)
			}},
		{Name: "allocate_stock", Description: "Request approval to assign available stock to a client. The app shows the item, client and quantity. After the user approves in JobCard > Approvals, execute the returned approval ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{
				"itemId":         str("Stock item ID from list_stock_items"),
				"clientId":       str("Existing client ID"),
				"quantity":       integer("Quantity to allocate from available stock"),
				"idempotencyKey": str("Required stable 8-128 character retry key"),
			}, "itemId", "clientId", "quantity", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ItemID         string `json:"itemId"`
					ClientID       string `json:"clientId"`
					Quantity       int    `json:"quantity"`
					IdempotencyKey string `json:"idempotencyKey"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return requestActionApproval(svc, "allocate_stock", in.ItemID,
					approvalStockSummary(svc, in.ItemID, in.ClientID, in.Quantity), a)
			}},
		{Name: "list_archived_clients", Description: "List archived clients, including those with existing documents.", Schema: obj(map[string]any{}),
			Run: func(_ json.RawMessage) (any, error) { return svc.ListArchivedClients() }},
		{Name: "find_duplicate_clients", Description: "Check active and archived clients for exact name/contact, phone or email matches. Call before create_client or create_draft with newClient and tell the user about possible matches. This is warning-only; duplicates may still be created when intended.", Schema: obj(clientProps(), "name"),
			Run: func(a json.RawMessage) (any, error) {
				var in core.ClientInput
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.FindPotentialDuplicateClients(in)
			}},
		{Name: "create_client", Description: "Create a client. Before creation, call find_duplicate_clients and surface any possible matches to the user. Name and a stable idempotencyKey are required; reuse the key only for an identical retry.", Write: true,
			Schema: obj(clientCreateProps(), "name", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					core.ClientInput
					IdempotencyKey string `json:"idempotencyKey"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				in.ClientInput.IdempotencyKey = in.IdempotencyKey
				return svc.CreateClient(in.ClientInput)
			}},
		{Name: "update_client", Description: "Update a client's details. Only fields you send change.", Write: true,
			Schema: obj(withProps(clientProps(), map[string]any{"id": str("Client ID")}), "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				var in core.ClientInput
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.UpdateClient(id.ID, in)
			}},
		{Name: "archive_client", Description: "Archive a client without deleting its documents. This can be undone with restore_client.", Write: true,
			Schema: obj(map[string]any{"id": str("Client ID")}, "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				return svc.ArchiveClient(id.ID)
			}},
		{Name: "restore_client", Description: "Restore an archived client so it appears in active lists and can be used for new documents.", Write: true,
			Schema: obj(map[string]any{"id": str("Client ID")}, "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				return svc.RestoreClient(id.ID)
			}},
		{Name: "list_documents", Description: "List quotations, invoices and job cards, newest first. Status filters use the derived status (e.g. overdue).",
			Schema: obj(map[string]any{
				"type":     enum("Document type", "quotation", "invoice", "jobcard"),
				"status":   str("Status, e.g. draft, sent, partially_paid, paid, overdue, cancelled, accepted, open"),
				"clientId": str("Client ID"), "q": str("Text search in number, reference, scope"),
				"from": str("Issue date from, YYYY-MM-DD"), "to": str("Issue date to, YYYY-MM-DD"),
				"limit": integer("Max results (default 50)"),
			}),
			Run: func(a json.RawMessage) (any, error) {
				var raw struct {
					Type, Status, ClientID, Q, From, To string
					Limit                               int
				}
				if err := decode(a, &raw); err != nil {
					return nil, err
				}
				docs, err := svc.ListDocuments(core.DocFilters{Type: raw.Type, Status: raw.Status, ClientID: raw.ClientID, Q: raw.Q, From: raw.From, To: raw.To})
				if err != nil {
					return nil, err
				}
				lim := raw.Limit
				if lim <= 0 {
					lim = 50
				}
				if len(docs) > lim {
					docs = docs[:lim]
				}
				return docs, nil
			}},
		{Name: "list_archived_documents", Description: "List archived drafts. Archived drafts are excluded from the active register and dashboard totals.", Schema: obj(map[string]any{}),
			Run: func(_ json.RawMessage) (any, error) { return svc.ListArchivedDocuments() }},
		{Name: "get_document", Description: "Get one document with its lines, payments and client folder path.",
			Schema: obj(map[string]any{"id": str("Document ID")}, "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				return svc.GetDocument(id.ID)
			}},
		{Name: "create_draft", Description: "Create a draft quotation, invoice or job card. A stable idempotencyKey is required and covers the complete operation, including newClient creation. Reuse it only for an identical retry. Supply either an existing clientId or newClient details. Before using newClient, call find_duplicate_clients and surface any possible matches to the user.", Write: true,
			Schema: func() map[string]any {
				schema := obj(draftCreateProps(), "type", "reference", "idempotencyKey")
				schema["oneOf"] = []any{
					map[string]any{"required": []string{"clientId"}, "not": map[string]any{"required": []string{"newClient"}}},
					map[string]any{"required": []string{"newClient"}, "not": map[string]any{"required": []string{"clientId"}}},
				}
				return schema
			}(),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					core.DraftInput
					IdempotencyKey string            `json:"idempotencyKey"`
					NewClient      *core.ClientInput `json:"newClient,omitempty"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				in.DraftInput.IdempotencyKey = in.IdempotencyKey
				if in.NewClient != nil {
					if in.ClientID.Val != nil {
						return nil, &core.AppError{
							Status: 400, Code: "VALIDATION_FAILED",
							Message: "Provide either clientId or newClient, not both",
							Fields:  map[string]string{"clientId": "Cannot be combined with newClient"},
						}
					}
					return svc.CreateDraftWithClient(in.DraftInput, *in.NewClient)
				}
				return svc.CreateDraft(in.DraftInput)
			}},
		{Name: "update_draft", Description: "Edit a draft, including intake inventory, diagnostics, line details and authorization fields. Only fields you send change; arrays and authorization objects are replaced as a whole. Issued documents cannot be edited.", Write: true,
			Schema: obj(withProps(draftProps(), map[string]any{"id": str("Document ID"), "clientId": str("Client ID")}), "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				var in core.DraftInput
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.UpdateDraft(id.ID, in)
			}},
		{Name: "archive_draft", Description: "Request app approval to archive an unissued draft. After the user approves in JobCard > Approvals, execute the returned approval ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{"id": str("Draft ID"), "idempotencyKey": str("Required stable 8-128 character retry key")}, "id", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID string `json:"id"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return requestActionApproval(svc, "archive_draft", in.ID, approvalDocumentSummary(svc, "Archive", in.ID), a)
			}},
		{Name: "restore_draft", Description: "Request app approval to restore an archived draft. After the user approves in JobCard > Approvals, execute the returned approval ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{"id": str("Draft ID"), "idempotencyKey": str("Required stable 8-128 character retry key")}, "id", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID string `json:"id"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return requestActionApproval(svc, "restore_draft", in.ID, approvalDocumentSummary(svc, "Restore", in.ID), a)
			}},
		{Name: "delete_draft", Description: "PERMANENT. Request app approval to delete an unissued draft. Issued or linked drafts cannot be removed. After approval, execute the returned ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{"id": str("Draft ID"), "idempotencyKey": str("Required stable 8-128 character retry key")}, "id", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID string `json:"id"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return requestActionApproval(svc, "delete_draft", in.ID, approvalDocumentSummary(svc, "Permanently delete", in.ID), a)
			}},
		{Name: "create_replacement_quotation", Description: "Create a replacement draft from an open issued quotation. The source remains open until the replacement is issued, when the source is marked cancelled and retained for reference.", Write: true,
			Schema: obj(map[string]any{"id": str("Source quotation ID")}, "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				return svc.CreateReplacementQuotation(id.ID)
			}},
		{Name: "update_quotation_revision", Description: "PERMANENT. Request app approval to revise an open issued quotation in place. A stable idempotencyKey is required and is preserved through approval execution. The previous version is saved in revision history. After approval, execute the returned ID with execute_approved_action.", Write: true,
			Schema: obj(withProps(draftProps(), map[string]any{
				"id": str("Issued quotation ID"), "clientId": str("Client ID"), "idempotencyKey": str("Required stable 8-128 character retry key"),
			}), "id", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID             string `json:"id"`
					IdempotencyKey string `json:"idempotencyKey"`
					core.DraftInput
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				in.DraftInput.IdempotencyKey = in.IdempotencyKey
				return requestActionApproval(svc, "update_quotation_revision", in.ID, approvalDocumentSummary(svc, "Revise issued quotation", in.ID), a)
			}},
		{Name: "list_quotation_revisions", Description: "Read the saved pre-edit versions of a quotation, newest first.", Schema: obj(map[string]any{"id": str("Quotation ID")}, "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				return svc.ListQuotationRevisions(id.ID)
			}},
		{Name: "issue_document", Description: "PERMANENT. Request app approval to issue a draft. Issuing assigns its permanent number and locks it. After approval, execute the returned ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{"id": str("Document ID"), "issueDate": str("YYYY-MM-DD, defaults to today"), "idempotencyKey": str("Required stable 8-128 character retry key")}, "id", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID        string `json:"id"`
					IssueDate string `json:"issueDate"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return requestActionApproval(svc, "issue_document", in.ID, approvalDocumentSummary(svc, "Issue", in.ID), a)
			}},
		{Name: "set_follow_up", Description: "Set or clear a reminder date on an issued, non-cancelled invoice.", Write: true,
			Schema: obj(map[string]any{
				"id":           str("Invoice ID"),
				"followUpDate": map[string]any{"type": []string{"string", "null"}, "description": "ISO date YYYY-MM-DD, or null to clear the reminder"},
			}, "id", "followUpDate"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID           string  `json:"id"`
					FollowUpDate *string `json:"followUpDate"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.SetFollowUpDate(in.ID, in.FollowUpDate)
			}},
		{Name: "add_payment", Description: "PERMANENT. Request app approval to record a payment against an issued invoice. A stable idempotencyKey is required and is preserved through approval execution. Payments cannot be deleted. After approval, execute the returned ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{
				"id": str("Invoice ID"), "date": str("Payment date YYYY-MM-DD"), "amountCents": integer("Amount in cents, greater than 0"),
				"method": str("e.g. EFT, cash"), "reference": str("Bank or transaction reference"),
				"idempotencyKey": str("Required stable 8-128 character retry key"),
			}, "id", "date", "amountCents", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID             string `json:"id"`
					IdempotencyKey string `json:"idempotencyKey"`
					core.PaymentInput
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				in.PaymentInput.IdempotencyKey = in.IdempotencyKey
				return requestActionApproval(svc, "add_payment", in.ID,
					fmt.Sprintf("Record payment of R%d.%02d against %s", in.AmountCents/100, in.AmountCents%100, approvalDocumentSummary(svc, "", in.ID)), a)
			}},
		{Name: "reverse_payment", Description: "PERMANENT FINANCIAL ACTION. Request app approval to record a partial or full refund against one original invoice payment. Refunds are append-only and cannot be deleted. After approval, execute the returned ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{"id": str("Invoice ID"), "paymentId": str("Original payment ID"), "date": str("Refund date YYYY-MM-DD"), "amountCents": integer("Refund amount in cents, greater than 0"), "reason": str("Required refund reason"), "idempotencyKey": str("Stable 8-128 character retry key")}, "id", "paymentId", "date", "amountCents", "reason", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID             string `json:"id"`
					PaymentID      string `json:"paymentId"`
					Date           string `json:"date"`
					AmountCents    int64  `json:"amountCents"`
					Reason         string `json:"reason"`
					IdempotencyKey string `json:"idempotencyKey"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if in.AmountCents <= 0 || in.IdempotencyKey == "" {
					return nil, fmt.Errorf("positive refund amount and idempotencyKey are required")
				}
				return requestActionApproval(svc, "reverse_payment", in.ID, fmt.Sprintf("Refund R%d.%02d from invoice payment: %s", in.AmountCents/100, in.AmountCents%100, approvalDocumentSummary(svc, "", in.ID)), a)
			}},
		{Name: "update_status", Description: "Change a document's status. Cancellation creates a pending app approval request and requires a stable idempotencyKey; after the user approves, execute the returned ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{"id": str("Document ID"), "status": str("New status"), "reason": str("Required when status is cancelled; retained in the document audit history"), "idempotencyKey": str("Required stable 8-128 character retry key when status is cancelled")}, "id", "status"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID     string `json:"id"`
					Status string `json:"status"`
					Reason string `json:"reason"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if in.Status == "cancelled" {
					if strings.TrimSpace(in.Reason) == "" {
						return nil, fmt.Errorf("reason is required when cancelling a document")
					}
					if len(in.Reason) > 1000 {
						return nil, fmt.Errorf("cancellation reason must be 1,000 characters or fewer")
					}
					return requestActionApproval(svc, "cancel_document", in.ID, approvalDocumentSummary(svc, "Cancel", in.ID)+": "+strings.TrimSpace(in.Reason), a)
				}
				return svc.SetStatus(in.ID, in.Status)
			}},
		{Name: "convert_quotation", Description: "PERMANENT. Request app approval to create a draft invoice from an issued quotation and mark the quotation converted. After approval, execute the returned ID with execute_approved_action.", Write: true,
			Schema: obj(map[string]any{"id": str("Quotation ID"), "idempotencyKey": str("Required stable 8-128 character retry key")}, "id", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID string `json:"id"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return requestActionApproval(svc, "convert_quotation", in.ID, approvalDocumentSummary(svc, "Convert quotation into invoice", in.ID), a)
			}},
		{Name: "export_document", Description: "Render an issued document from its template and save it into the client's folder. Returns the saved path (not the file contents).", Write: true,
			Schema: obj(map[string]any{"id": str("Document ID"), "format": enum("File format", "pdf", "docx")}, "id", "format"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct{ ID, Format string }
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				res, err := svc.ExportDocument(in.ID, in.Format, s.Templates)
				if err != nil {
					return nil, err
				}
				return map[string]any{"savedPath": res.SavedPath, "filename": res.Filename, "bytes": len(res.Data)}, nil
			}},
		{Name: "reveal_folder", Description: "Open the document's client folder in Windows Explorer on the user's machine.", Write: true,
			Schema: obj(map[string]any{"id": str("Document ID")}, "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				p, err := svc.RevealFolder(id.ID)
				return map[string]any{"success": err == nil, "path": p}, err
			}},
		{Name: "list_services", Description: "List the service catalogue (labour and service prices) in category order. Use it to find service IDs for add_services. Prices are in cents; priceBasis fixed/from/per_unit/custom; custom services have no price.",
			Schema: obj(map[string]any{
				"category":     str("Category key"),
				"deliveryMode": enum("Delivery mode", "remote", "onsite", "workshop", "hybrid"),
				"priceBasis":   enum("Price basis", "fixed", "from", "custom", "per_unit"),
				"q":            str("Search in name, code and description"),
				"limit":        integer("Max results (default 40)"),
			}),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					Category, DeliveryMode, PriceBasis, Q string
					Limit                                 int
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				items, err := svc.ListServices(core.ServiceFilter{Category: in.Category, DeliveryMode: in.DeliveryMode, PriceBasis: in.PriceBasis, Query: in.Q})
				if err != nil {
					return nil, err
				}
				if in.Limit <= 0 {
					in.Limit = 40
				}
				if len(items) > in.Limit {
					items = items[:in.Limit]
				}
				out := make([]map[string]any, 0, len(items))
				for _, it := range items {
					out = append(out, map[string]any{
						"id": it.ID, "code": it.Code, "name": it.Name, "category": it.Category, "deliveryMode": it.DeliveryMode,
						"priceBasis": it.PriceBasis, "priceCents": it.PriceCents, "priceUnit": it.PriceUnit,
						"durationText": it.DurationText, "quoteRequired": it.QuoteRequired,
					})
				}
				return out, nil
			}},
		{Name: "add_services", Description: "Add catalogue services to an unissued draft. Supply a unique 8-128 character idempotencyKey and reuse the same key and payload after an uncertain response; changed payload reuse is rejected. The operation appends priced lines and the appropriate work/scope details without issuing or recording payments.", Write: true,
			Schema: obj(map[string]any{
				"id":             str("Draft document ID"),
				"idempotencyKey": str("Unique 8-128 character retry key; reuse the same key and payload after an uncertain response"),
				"services": arr(obj(map[string]any{
					"serviceId": str("Catalogue service ID from list_services"),
					"qty":       num("Quantity, default 1 (use for per-unit services such as per device)"),
				}, "serviceId"), "Services to add"),
			}, "id", "services", "idempotencyKey"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID             string                  `json:"id"`
					Services       []core.ServiceSelection `json:"services"`
					IdempotencyKey string                  `json:"idempotencyKey"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.AddServicesToDocument(in.ID, in.Services, in.IdempotencyKey)
			}},
		{Name: "get_dashboard", Description: "Totals invoiced/paid/outstanding/overdue, status counts, ageing, monthly figures and the next free numbers for a year.",
			Schema: obj(map[string]any{"year": integer("Four digit year, defaults to the current year")}),
			Run: func(a json.RawMessage) (any, error) {
				var in struct{ Year int }
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.Dashboard(in.Year)
			}},
		{Name: "get_settings", Description: "Read business and bank details, tax rate and default terms (read-only here; the user edits them in the app).",
			Schema: obj(map[string]any{}),
			Run:    func(_ json.RawMessage) (any, error) { return svc.GetSettings() }},
		{Name: "get_storage", Description: "Where the database and client folders live.", Schema: obj(map[string]any{}),
			Run: func(_ json.RawMessage) (any, error) { return svc.Storage(), nil }},
		{Name: "get_capabilities", Description: "Which export formats and actions this machine supports (docx, pdf, reveal in folder).", Schema: obj(map[string]any{}),
			Run: func(_ json.RawMessage) (any, error) { return capabilities(), nil }},
		{Name: "export_register_spreadsheet", Description: "Write the full register (invoices, quotations, job cards) to an .xlsx file and return its path.", Write: true,
			Schema: obj(map[string]any{}),
			Run: func(_ json.RawMessage) (any, error) {
				data, name, err := svc.RegisterSpreadsheet()
				if err != nil {
					return nil, err
				}
				dir := filepath.Join(svc.DataDir, "Exports")
				if err := core.EnsurePrivateDir(dir); err != nil {
					return nil, err
				}
				p := filepath.Join(dir, name)
				if err := os.WriteFile(p, data, 0o600); err != nil {
					return nil, err
				}
				if err := core.RestrictFilePermissions(p); err != nil {
					return nil, err
				}
				return map[string]any{"savedPath": p, "bytes": len(data)}, nil
			}},
		{Name: "execute_approved_action", Description: "Execute one exact action after the user has approved it in the JobCard app. Supply the approval ID returned by the original action tool. Requests expire after 15 minutes and can execute only once.", Write: true,
			Schema: obj(map[string]any{"approvalId": str("Approval request ID returned by the original action tool")}, "approvalId"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ApprovalID string `json:"approvalId"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return s.executeApprovedAction(in.ApprovalID)
			}},
		{Name: "get_audit_log", Description: "Recent changes made through the API and MCP (newest first). Use it to tell the user what was changed.",
			Schema: obj(map[string]any{"limit": integer("Max entries (default 50, max 500)")}),
			Run: func(a json.RawMessage) (any, error) {
				var in struct{ Limit int }
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.ListAudit(in.Limit)
			}},
	}
}

func capabilities() domain.Capabilities { return export.DetectCapabilities() }

// call runs a tool and builds the MCP result. found=false means the tool name is unknown.
func (s *Server) call(name string, args json.RawMessage) (map[string]any, bool) {
	for _, t := range s.tools() {
		if t.Name != name {
			continue
		}
		val, err := t.Run(args)
		result := func(text string, isErr bool) map[string]any {
			return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}
		}
		if t.Write {
			// Tool arguments can contain client PII, payment references, private notes,
			// addresses and other business data. Never persist them in the audit log.
			// Error messages can echo submitted values, so record only a stable code.
			outcome := "succeeded"
			if err != nil {
				outcome = "failed"
				var ae *core.AppError
				if errors.As(err, &ae) && ae.Code != "" {
					outcome += " (" + ae.Code + ")"
				}
			}
			s.Svc.Audit("mcp", t.Name, "", outcome)
		}
		if err != nil {
			var ae *core.AppError
			body := map[string]any{"code": "INTERNAL_ERROR", "message": "Internal error"}
			if errors.As(err, &ae) {
				body = map[string]any{"code": ae.Code, "message": ae.Message}
				if len(ae.Fields) > 0 {
					body["fields"] = ae.Fields
				}
			}
			b, _ := json.Marshal(map[string]any{"error": body})
			return result(string(b), true), true
		}
		b, mErr := json.Marshal(val)
		if mErr != nil {
			return result(`{"error":{"code":"INTERNAL_ERROR","message":"could not encode result"}}`, true), true
		}
		return result(string(b), false), true
	}
	return nil, false
}

// executeApprovedAction consumes an app-approved immutable request and runs its allowlisted operation once.
func (s *Server) executeApprovedAction(id string) (any, error) {
	a, err := s.Svc.ClaimActionApproval(id)
	if err != nil {
		return nil, err
	}
	var result any
	switch a.Action {
	case "create_stock_intake":
		var in struct {
			core.StockIntakeInput
			IdempotencyKey string `json:"idempotencyKey"`
		}
		err = decode(a.Payload, &in)
		if err == nil {
			in.StockIntakeInput.IdempotencyKey = in.IdempotencyKey
			result, err = s.Svc.CreateStockIntake(in.StockIntakeInput)
		}
	case "allocate_stock":
		var in struct {
			ItemID         string `json:"itemId"`
			ClientID       string `json:"clientId"`
			Quantity       int    `json:"quantity"`
			IdempotencyKey string `json:"idempotencyKey"`
		}
		err = decode(a.Payload, &in)
		if err == nil {
			result, err = s.Svc.AllocateStockWithIdempotency(in.ItemID, in.ClientID, in.Quantity, in.IdempotencyKey)
		}
	case "archive_draft", "restore_draft", "delete_draft":
		var in idArgs
		err = decode(a.Payload, &in)
		if err == nil {
			switch a.Action {
			case "archive_draft":
				result, err = s.Svc.ArchiveDraft(in.ID)
			case "restore_draft":
				result, err = s.Svc.RestoreDraft(in.ID)
			case "delete_draft":
				result, err = s.Svc.DeleteDraft(in.ID)
			}
		}
	case "update_quotation_revision":
		var in struct {
			ID             string `json:"id"`
			IdempotencyKey string `json:"idempotencyKey"`
			core.DraftInput
		}
		err = decode(a.Payload, &in)
		if err == nil {
			in.DraftInput.IdempotencyKey = in.IdempotencyKey
			result, err = s.Svc.UpdateIssuedQuotation(in.ID, in.DraftInput, true)
		}
	case "issue_document":
		var in struct {
			ID        string `json:"id"`
			IssueDate string `json:"issueDate"`
		}
		err = decode(a.Payload, &in)
		if err == nil {
			var doc domain.Doc
			doc, err = s.Svc.IssueDocument(in.ID, in.IssueDate)
			if err == nil {
				_, _ = s.Svc.EnsureClientFolder(doc.ClientID)
				result = doc
			}
		}
	case "add_payment":
		var in struct {
			ID             string `json:"id"`
			IdempotencyKey string `json:"idempotencyKey"`
			core.PaymentInput
		}
		err = decode(a.Payload, &in)
		if err == nil {
			in.PaymentInput.IdempotencyKey = in.IdempotencyKey
			result, err = s.Svc.AddPayment(in.ID, in.PaymentInput)
		}
	case "reverse_payment":
		var in struct {
			ID             string `json:"id"`
			PaymentID      string `json:"paymentId"`
			Date           string `json:"date"`
			AmountCents    int64  `json:"amountCents"`
			Reason         string `json:"reason"`
			IdempotencyKey string `json:"idempotencyKey"`
		}
		err = decode(a.Payload, &in)
		if err == nil {
			result, err = s.Svc.ReversePayment(in.ID, in.PaymentID, core.PaymentReversalInput{Date: in.Date, AmountCents: in.AmountCents, Reason: in.Reason, IdempotencyKey: in.IdempotencyKey})
		}
	case "cancel_document":
		var in struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Reason string `json:"reason"`
		}
		err = decode(a.Payload, &in)
		if err == nil && in.Status != "cancelled" {
			err = &core.AppError{Status: 400, Code: "APPROVAL_PAYLOAD_MISMATCH", Message: "Approved cancellation payload is invalid"}
		}
		if err == nil {
			result, err = s.Svc.SetStatusWithReason(in.ID, "cancelled", in.Reason)
		}
	case "convert_quotation":
		var in idArgs
		err = decode(a.Payload, &in)
		if err == nil {
			result, err = s.Svc.ConvertQuotation(in.ID)
		}
	default:
		err = &core.AppError{Status: 400, Code: "UNSUPPORTED_APPROVED_ACTION", Message: "This approved action type is not supported"}
	}
	if err != nil {
		_ = s.Svc.FinishActionApproval(id, false, "execution failed")
		return nil, err
	}
	if err := s.Svc.FinishActionApproval(id, true, "completed"); err != nil {
		return nil, &core.AppError{Status: 500, Code: "APPROVAL_RESULT_RECORD_FAILED", Message: "The action ran, but its approval record could not be finalized. Do not retry it; inspect the document and audit history."}
	}
	return result, nil
}

func approvalDocumentSummary(svc *core.Service, action, id string) string {
	doc, err := svc.GetDocument(id)
	if err != nil {
		return fmt.Sprintf("%s document %s", action, id)
	}
	clientName := "client " + doc.ClientID
	if client, err := svc.GetClient(doc.ClientID); err == nil {
		clientName = client.Name
	}
	ref := doc.Reference
	if doc.Number != nil {
		ref = *doc.Number
	}
	if action == "" {
		return fmt.Sprintf("%s for %s: %s", doc.Type, clientName, ref)
	}
	return fmt.Sprintf("%s %s for %s: %s", action, doc.Type, clientName, ref)
}

func approvalStockSummary(svc *core.Service, itemID, clientID string, quantity int) string {
	description := "stock item " + itemID
	if items, err := svc.ListStockItems(); err == nil {
		for _, item := range items {
			if item.ID == itemID {
				description = item.Description
				break
			}
		}
	}
	clientName := "client " + clientID
	if client, err := svc.GetClient(clientID); err == nil {
		clientName = client.Name
	}
	return fmt.Sprintf("Allocate %d × %s to %s", quantity, description, clientName)
}

type approvalRequestResult struct {
	ApprovalID string `json:"approvalId"`
	Action     string `json:"action"`
	Summary    string `json:"summary"`
	Status     string `json:"status"`
	ExpiresAt  string `json:"expiresAt"`
}

func requestActionApproval(svc *core.Service, action, targetID, summary string, payload json.RawMessage) (any, error) {
	var request struct {
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if err := json.Unmarshal(payload, &request); err != nil {
		return nil, err
	}
	if request.IdempotencyKey == "" {
		return nil, fmt.Errorf("idempotencyKey is required for approval requests")
	}
	a, err := svc.CreateActionApprovalWithIdempotency(action, targetID, summary, payload, request.IdempotencyKey)
	if err != nil {
		return nil, err
	}
	// Keep the full client/document snapshot in the app-only approval API response, not in model context.
	return approvalRequestResult{ApprovalID: a.ID, Action: a.Action, Summary: a.Summary, Status: a.Status, ExpiresAt: a.ExpiresAt}, nil
}
