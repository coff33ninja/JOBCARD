// Package mcp exposes the JobCard service over the Model Context Protocol.
package mcp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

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

var confirmProp = boolean("Legacy compatibility field only. This value is not human approval and cannot authorize the operation.")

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
			"serviceId":           str("Catalogue service ID this line came from. Keep it when rewriting lines"),
			"serviceCode":         str("Catalogue service code, e.g. ONS-01. Keep it when rewriting lines"),
			"priceBasis":          enum("Catalogue price basis. \"from\" means the price is indicative and blocks issuing an invoice; set to \"fixed\" only after the price is agreed with the client", "fixed", "from", "per_unit"),
			"cataloguePriceCents": integer("Catalogue price at the time of selection. Keep it when rewriting lines"),
		}, "description", "qty", "unitPriceCents"), "Line items. Totals are computed by the server."),
		"depositCents": integer("Deposit in cents (quotations), or null"),
		"terms":        str("Payment terms text"),
		"exclusions":   str("Exclusions / assumptions (quotations)"),
		"turnaround":   str("Estimated turnaround (quotations)"),
		"notes":        str("Notes and recommendations"),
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

func draftCreateProps() map[string]any {
	props := withProps(draftProps(), map[string]any{
		"type":      enum("Document type", "quotation", "invoice", "jobcard"),
		"clientId":  str("Existing client ID (use this or newClient)"),
		"newClient": obj(clientProps(), "name"),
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

func needConfirm(_ bool, what string) error {
	return &core.AppError{Status: 403, Code: "HUMAN_APPROVAL_REQUIRED",
		Message: what + " cannot be performed through MCP. The confirm flag is not human approval. Complete this action directly in the JobCard app after reviewing the exact details."}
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
		{Name: "create_stock_intake", Description: "Record purchased stock or stock already on hand. Purchased stock requires its supplier; courier charges are split across items by purchase cost. Each item must have an 8–10% markup.", Write: true,
			Schema: obj(map[string]any{
				"source":           enum("purchase or stock already on hand", "purchase", "on_hand"),
				"supplier":         str("Supplier or shop; required for purchases"),
				"couriered":        boolean("Whether this stock intake was couriered"),
				"courierCostCents": integer("Courier charge in cents, included in allocated client prices"),
				"items": arr(obj(map[string]any{
					"description":   str("Stock item description"),
					"quantity":      integer("Quantity received"),
					"unitCostCents": integer("Purchase cost per unit in cents"),
					"markupPercent": integer("Markup for this stock line: 8, 9 or 10"),
				}, "description", "quantity", "unitCostCents", "markupPercent"), "Items received in this intake"),
			}, "source", "couriered", "courierCostCents", "items"),
			Run: func(a json.RawMessage) (any, error) {
				var in core.StockIntakeInput
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.CreateStockIntake(in)
			}},
		{Name: "allocate_stock", Description: "Assign available stock to a client. This reduces inventory and adds the all-in stock price to that client's draft invoice; it does not issue the invoice. Currently blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(map[string]any{
				"itemId":   str("Stock item ID from list_stock_items"),
				"clientId": str("Existing client ID"),
				"quantity": integer("Quantity to allocate from available stock"),
				"confirm":  confirmProp,
			}, "itemId", "clientId", "quantity", "confirm"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ItemID   string `json:"itemId"`
					ClientID string `json:"clientId"`
					Quantity int    `json:"quantity"`
					Confirm  bool   `json:"confirm"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if err := needConfirm(in.Confirm, "Stock allocation"); err != nil {
					return nil, err
				}
				return svc.AllocateStock(in.ItemID, in.ClientID, in.Quantity)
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
		{Name: "create_client", Description: "Create a client. Before creation, call find_duplicate_clients and surface any possible matches to the user. Only name is required.", Write: true,
			Schema: obj(clientProps(), "name"),
			Run: func(a json.RawMessage) (any, error) {
				var in core.ClientInput
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.CreateClient(in)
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
		{Name: "create_draft", Description: "Create a draft quotation, invoice or job card. Supply either an existing clientId or newClient details to create and link a client in the same operation. Before using newClient, call find_duplicate_clients and surface any possible matches to the user. Drafts have no number yet and can be edited.", Write: true,
			Schema: func() map[string]any {
				schema := obj(draftCreateProps(), "type", "reference")
				schema["oneOf"] = []any{
					map[string]any{"required": []string{"clientId"}, "not": map[string]any{"required": []string{"newClient"}}},
					map[string]any{"required": []string{"newClient"}, "not": map[string]any{"required": []string{"clientId"}}},
				}
				return schema
			}(),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					core.DraftInput
					NewClient *core.ClientInput `json:"newClient,omitempty"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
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
		{Name: "archive_draft", Description: "Archive an unissued draft so it is preserved for reference but removed from the active register. Currently blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(map[string]any{"id": str("Draft ID"), "confirm": confirmProp}, "id", "confirm"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID      string `json:"id"`
					Confirm bool   `json:"confirm"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if err := needConfirm(in.Confirm, "Archiving a draft"); err != nil {
					return nil, err
				}
				return svc.ArchiveDraft(in.ID)
			}},
		{Name: "restore_draft", Description: "Restore an archived draft to the active register. Currently blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(map[string]any{"id": str("Draft ID"), "confirm": confirmProp}, "id", "confirm"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID      string `json:"id"`
					Confirm bool   `json:"confirm"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if err := needConfirm(in.Confirm, "Restoring a draft"); err != nil {
					return nil, err
				}
				return svc.RestoreDraft(in.ID)
			}},
		{Name: "delete_draft", Description: "PERMANENT. Delete an unissued draft. Issued documents cannot be deleted, and linked drafts cannot be removed. Currently blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(map[string]any{"id": str("Draft ID"), "confirm": confirmProp}, "id", "confirm"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID      string `json:"id"`
					Confirm bool   `json:"confirm"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if err := needConfirm(in.Confirm, "Permanently deleting a draft"); err != nil {
					return nil, err
				}
				return svc.DeleteDraft(in.ID)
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
		{Name: "update_quotation_revision", Description: "PERMANENT. Revise fields in an open issued quotation in place. Its number and status stay unchanged; the previous version is saved in revision history. Currently blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(withProps(draftProps(), map[string]any{
				"id": str("Issued quotation ID"), "clientId": str("Client ID"), "confirm": confirmProp,
			}), "id", "confirm"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID      string `json:"id"`
					Confirm bool   `json:"confirm"`
					core.DraftInput
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if err := needConfirm(in.Confirm, "Revising an issued quotation"); err != nil {
					return nil, err
				}
				return svc.UpdateIssuedQuotation(in.ID, in.DraftInput, true)
			}},
		{Name: "list_quotation_revisions", Description: "Read the saved pre-edit versions of a quotation, newest first.", Schema: obj(map[string]any{"id": str("Quotation ID")}, "id"),
			Run: func(a json.RawMessage) (any, error) {
				var id idArgs
				if err := decode(a, &id); err != nil {
					return nil, err
				}
				return svc.ListQuotationRevisions(id.ID)
			}},
		{Name: "issue_document", Description: "PERMANENT. Issue a draft: assigns its permanent number (JC-/QUO-/INV-), sets dates, locks it. Currently blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(map[string]any{"id": str("Document ID"), "issueDate": str("YYYY-MM-DD, defaults to today"), "confirm": confirmProp}, "id", "confirm"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID        string `json:"id"`
					IssueDate string `json:"issueDate"`
					Confirm   bool   `json:"confirm"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if err := needConfirm(in.Confirm, "Issuing a document"); err != nil {
					return nil, err
				}
				d, err := svc.IssueDocument(in.ID, in.IssueDate)
				if err == nil {
					_, _ = svc.EnsureClientFolder(d.ClientID)
				}
				return d, err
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
		{Name: "add_payment", Description: "PERMANENT. Record a payment against an issued invoice. Payments cannot be deleted. Currently blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(map[string]any{
				"id": str("Invoice ID"), "date": str("Payment date YYYY-MM-DD"), "amountCents": integer("Amount in cents, greater than 0"),
				"method": str("e.g. EFT, cash"), "reference": str("Bank or transaction reference"), "confirm": confirmProp,
			}, "id", "date", "amountCents", "confirm"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID      string `json:"id"`
					Confirm bool   `json:"confirm"`
					core.PaymentInput
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if err := needConfirm(in.Confirm, "Recording a payment"); err != nil {
					return nil, err
				}
				return svc.AddPayment(in.ID, in.PaymentInput)
			}},
		{Name: "update_status", Description: "Change a document's status (quotation: accepted/declined/cancelled; invoice: cancelled; job card: open, in_progress, completed, invoiced, closed). Cancellation is blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(map[string]any{"id": str("Document ID"), "status": str("New status"), "confirm": boolean("Legacy compatibility field only. This value is not human approval and cannot authorize cancellation.")}, "id", "status"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID      string `json:"id"`
					Status  string `json:"status"`
					Confirm bool   `json:"confirm"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if in.Status == "cancelled" {
					if err := needConfirm(in.Confirm, "Cancelling a document"); err != nil {
						return nil, err
					}
				}
				return svc.SetStatus(in.ID, in.Status)
			}},
		{Name: "convert_quotation", Description: "PERMANENT. Create a draft invoice from an issued quotation and mark the quotation converted. Currently blocked through MCP until app-mediated human approval is implemented.", Write: true,
			Schema: obj(map[string]any{"id": str("Quotation ID"), "confirm": confirmProp}, "id", "confirm"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID      string `json:"id"`
					Confirm bool   `json:"confirm"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				if err := needConfirm(in.Confirm, "Converting a quotation"); err != nil {
					return nil, err
				}
				return svc.ConvertQuotation(in.ID)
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
		{Name: "reveal_folder", Description: "Open the document's client folder in Windows Explorer on the user's machine.",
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
		{Name: "add_services", Description: "Add catalogue services to an unissued draft in one step: priced lines (with a catalogue price snapshot), and for quotations and job cards also work items, scope, exclusions and turnaround. Invoices only get lines and notes. Custom services have no price and cannot go on an invoice. A \"from\" price is indicative: the disclaimer is added, and an invoice cannot be issued until the line price basis is set to fixed. Never issues or records payments.", Write: true,
			Schema: obj(map[string]any{
				"id": str("Draft document ID"),
				"services": arr(obj(map[string]any{
					"serviceId": str("Catalogue service ID from list_services"),
					"qty":       num("Quantity, default 1 (use for per-unit services such as per device)"),
				}, "serviceId"), "Services to add"),
			}, "id", "services"),
			Run: func(a json.RawMessage) (any, error) {
				var in struct {
					ID       string                  `json:"id"`
					Services []core.ServiceSelection `json:"services"`
				}
				if err := decode(a, &in); err != nil {
					return nil, err
				}
				return svc.AddServicesToDocument(in.ID, in.Services)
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
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return nil, err
				}
				p := filepath.Join(dir, name)
				if err := os.WriteFile(p, data, 0o644); err != nil {
					return nil, err
				}
				return map[string]any{"savedPath": p, "bytes": len(data)}, nil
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
