package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"jobcard/internal/core"
	"jobcard/internal/domain"
	"jobcard/internal/export"
)

func newServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	svc, err := core.NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	return &Server{Svc: svc, Templates: export.Templates{Dir: filepath.Join(dir, "Templates")}, Version: "test"}
}

// rpc sends newline-delimited requests and returns the decoded response lines.
func rpc(t *testing.T, s *Server, lines ...string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var res []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("response is not JSON: %q", l)
		}
		res = append(res, m)
	}
	return res
}

var mcpTestIdempotencySequence uint64

func call(t *testing.T, s *Server, id int, name string, args any) (text string, isErr bool) {
	t.Helper()
	if input, ok := args.(map[string]any); ok {
		switch name {
		case "create_client", "create_draft", "add_payment", "create_stock_intake", "allocate_stock", "update_quotation_revision",
			"archive_draft", "restore_draft", "delete_draft", "issue_document", "update_status", "convert_quotation":
			if _, exists := input["idempotencyKey"]; !exists {
				input["idempotencyKey"] = fmt.Sprintf("mcp-test-key-%d", atomic.AddUint64(&mcpTestIdempotencySequence, 1))
			}
		}
	}
	b, _ := json.Marshal(args)
	r := rpc(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, name, b))
	if len(r) != 1 {
		t.Fatalf("want 1 response, got %d", len(r))
	}
	res, _ := r[0]["result"].(map[string]any)
	if res == nil {
		t.Fatalf("no result: %v", r[0])
	}
	content := res["content"].([]any)[0].(map[string]any)
	return content["text"].(string), res["isError"] == true
}

func TestHandshakeAndNotifications(t *testing.T) {
	s := newServer(t)
	r := rpc(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"nope"}`,
		`not json`)
	if len(r) != 4 { // initialize, ping, unknown method, parse error. The notification gets no reply.
		t.Fatalf("responses: %d %v", len(r), r)
	}
	init := r[0]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-03-26" || init["serverInfo"].(map[string]any)["name"] != "jobcard" {
		t.Fatalf("initialize: %v", init)
	}
	if r[2]["error"].(map[string]any)["code"].(float64) != -32601 || r[3]["error"].(map[string]any)["code"].(float64) != -32700 {
		t.Fatalf("errors: %v %v", r[2], r[3])
	}
}

func TestToolsListMatchesRegistryAndHidesSettingsWrite(t *testing.T) {
	s := newServer(t)
	r := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools := r[0]["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, x := range tools {
		m := x.(map[string]any)
		name := m["name"].(string)
		names[name] = true
		if m["inputSchema"].(map[string]any)["type"] != "object" || m["description"] == "" {
			t.Errorf("bad tool %v", m["name"])
		}
		if map[string]bool{
			"create_client": true, "create_draft": true, "add_payment": true,
			"create_stock_intake": true, "allocate_stock": true,
			"update_quotation_revision": true, "add_services": true, "reverse_payment": true,
			"archive_draft": true, "restore_draft": true, "delete_draft": true,
			"issue_document": true, "convert_quotation": true,
		}[name] {
			required, ok := m["inputSchema"].(map[string]any)["required"].([]any)
			found := false
			if ok {
				for _, field := range required {
					if field == "idempotencyKey" {
						found = true
					}
				}
			}
			if !found {
				t.Errorf("%s schema must require idempotencyKey", name)
			}
		}
		if name == "create_stock_intake" {
			properties := m["inputSchema"].(map[string]any)["properties"].(map[string]any)
			if _, ok := properties["courierAllocationBasis"]; !ok {
				t.Error("create_stock_intake schema is missing courierAllocationBasis")
			}
			itemProperties := properties["items"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
			if _, ok := itemProperties["weightGrams"]; !ok {
				t.Error("create_stock_intake item schema is missing weightGrams")
			}
		}
	}
	for _, want := range []string{"list_clients", "list_stock_items", "create_stock_intake", "allocate_stock", "list_archived_clients", "find_duplicate_clients", "create_client", "update_client", "archive_client", "restore_client", "list_documents", "get_document", "create_draft", "update_draft",
		"issue_document", "set_follow_up", "add_payment", "reverse_payment", "update_status", "convert_quotation", "export_document", "reveal_folder", "get_dashboard",
		"get_settings", "get_storage", "get_capabilities", "export_register_spreadsheet", "get_audit_log"} {
		if !names[want] {
			t.Errorf("missing tool %s", want)
		}
	}
	if names["update_settings"] {
		t.Error("update_settings must not be exposed to the AI")
	}
	if rpc(t, s, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"nope","arguments":{}}}`)[0]["error"] == nil {
		t.Error("unknown tool must be a protocol error")
	}
}

func TestFindDuplicateClientsToolReturnsPossibleMatches(t *testing.T) {
	s := newServer(t)
	name, contact := "Acme Holdings", "Jane Doe"
	existing, err := s.Svc.CreateClient(core.ClientInput{
		Name:    core.Opt[string]{Set: true, Val: &name},
		Contact: core.Opt[string]{Set: true, Val: &contact},
	})
	if err != nil {
		t.Fatal(err)
	}

	text, isErr := call(t, s, 2, "find_duplicate_clients", map[string]any{"name": "Jane Doe"})
	if isErr {
		t.Fatalf("find_duplicate_clients returned an error: %s", text)
	}
	var matches []core.ClientDuplicateMatch
	if err := json.Unmarshal([]byte(text), &matches); err != nil {
		t.Fatalf("decode duplicate matches: %v; text: %s", err, text)
	}
	if len(matches) != 1 || matches[0].Client.ID != existing.ID {
		t.Fatalf("duplicate matches = %+v, want client %s", matches, existing.ID)
	}
}

func TestStockToolsIntakeListAndAssignInventory(t *testing.T) {
	s := newServer(t)
	name := "Stock Client"
	client, err := s.Svc.CreateClient(core.ClientInput{Name: core.Opt[string]{Set: true, Val: &name}})
	if err != nil {
		t.Fatal(err)
	}

	if text, isErr := call(t, s, 2, "create_stock_intake", map[string]any{}); !isErr {
		t.Fatalf("invalid stock intake must not create an approval request: %s", text)
	}
	intakeArgs := map[string]any{
		"source": "purchase", "supplier": "Parts Shop", "couriered": true, "courierCostCents": 500, "courierAllocationBasis": "weight",
		"idempotencyKey": "mcp-stock-intake-001",
		"items": []any{map[string]any{
			"description": "SSD", "quantity": 2, "unitCostCents": 10000, "markupPercent": 9, "weightGrams": 100,
		}},
	}
	text, isErr := call(t, s, 3, "create_stock_intake", intakeArgs)
	if isErr {
		t.Fatalf("stock intake approval request: %s", text)
	}
	var intakeApproval approvalRequestResult
	if err := json.Unmarshal([]byte(text), &intakeApproval); err != nil || intakeApproval.ApprovalID == "" || intakeApproval.Status != "pending" {
		t.Fatalf("stock intake approval: %s (%v)", text, err)
	}
	if _, err := s.Svc.DecideActionApproval(intakeApproval.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 4, "execute_approved_action", map[string]any{"approvalId": intakeApproval.ApprovalID})
	if isErr {
		t.Fatalf("approved stock intake failed: %s", text)
	}

	text, isErr = call(t, s, 5, "list_stock_items", map[string]any{})
	if isErr {
		t.Fatalf("list stock items: %s", text)
	}
	var items []core.StockItem
	if err := json.Unmarshal([]byte(text), &items); err != nil {
		t.Fatalf("decode stock items: %v; text: %s", err, text)
	}
	if len(items) != 1 {
		t.Fatalf("stock items = %+v", items)
	}
	if items[0].WeightGrams != 100 || items[0].CourierAllocationBasis != "weight" || items[0].CourierAllocatedCents != 500 {
		t.Fatalf("MCP did not persist the selected freight basis and weight snapshot: %+v", items[0])
	}
	intakeJSON, _ := json.Marshal(intakeArgs)
	var intakeReplay core.StockIntakeInput
	if err := json.Unmarshal(intakeJSON, &intakeReplay); err != nil {
		t.Fatal(err)
	}
	intakeReplay.IdempotencyKey = "mcp-stock-intake-001"
	if _, err := s.Svc.CreateStockIntake(intakeReplay); err != nil {
		t.Fatalf("replay of approved stock intake: %v", err)
	}
	if got, err := s.Svc.ListStockItems(); err != nil || len(got) != 1 || got[0].QuantityAvailable != 2 {
		t.Fatalf("approved stock intake replay duplicated quantity: %+v %v", got, err)
	}

	text, isErr = call(t, s, 6, "allocate_stock", map[string]any{
		"itemId": items[0].ID, "clientId": client.ID, "quantity": 1, "confirm": true, "idempotencyKey": "mcp-stock-allocate-001",
	})
	if isErr {
		t.Fatalf("allocation request should be queued: %s", text)
	}
	var approval approvalRequestResult
	if err := json.Unmarshal([]byte(text), &approval); err != nil || approval.Status != "pending" || approval.ApprovalID == "" {
		t.Fatalf("allocation approval request: %s (%v)", text, err)
	}
	if strings.Contains(text, "targetSnapshot") {
		t.Fatal("MCP approval response must not expose the full client/document snapshot")
	}
	if _, err := s.Svc.DecideActionApproval(approval.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 7, "execute_approved_action", map[string]any{"approvalId": approval.ApprovalID})
	if isErr {
		t.Fatalf("approved allocation failed: %s", text)
	}

	text, isErr = call(t, s, 8, "list_stock_items", map[string]any{})
	if isErr {
		t.Fatalf("list_stock_items returned an error: %s", text)
	}
	if err := json.Unmarshal([]byte(text), &items); err != nil {
		t.Fatalf("decode stock list: %v; text: %s", err, text)
	}
	if len(items) != 1 || items[0].QuantityAvailable != 1 {
		t.Fatalf("approved stock allocation did not update inventory: %+v", items)
	}
	if _, err := s.Svc.AllocateStockWithIdempotency(items[0].ID, client.ID, 1, "mcp-stock-allocate-001"); err != nil {
		t.Fatalf("replay of approved stock allocation: %v", err)
	}
	if got, err := s.Svc.ListStockItems(); err != nil || len(got) != 1 || got[0].QuantityAvailable != 1 {
		t.Fatalf("approved stock allocation replay duplicated movement: %+v %v", got, err)
	}
}

func TestLifecycleToolsAreRegisteredAndRequireAppApproval(t *testing.T) {
	s := newServer(t)
	stringPtr := func(value string) *string { return &value }
	response := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools := response[0]["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, entry := range tools {
		names[entry.(map[string]any)["name"].(string)] = true
	}
	for _, name := range []string{
		"list_archived_documents", "archive_draft", "restore_draft", "delete_draft",
		"create_replacement_quotation", "update_quotation_revision", "list_quotation_revisions",
	} {
		if !names[name] {
			t.Errorf("missing lifecycle tool %s", name)
		}
	}

	client, err := s.Svc.CreateClient(core.ClientInput{Name: core.Opt[string]{Set: true, Val: stringPtr("Lifecycle")}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.Svc.CreateDraft(core.DraftInput{
		Type:      core.Opt[string]{Set: true, Val: stringPtr("jobcard")},
		ClientID:  core.Opt[string]{Set: true, Val: stringPtr(client.ID)},
		Reference: core.Opt[string]{Set: true, Val: stringPtr("Delete safely")},
	})
	if err != nil {
		t.Fatal(err)
	}
	text, isErr := call(t, s, 2, "delete_draft", map[string]any{"id": doc.ID, "confirm": true})
	if isErr {
		t.Fatalf("delete request should be queued: %s", text)
	}
	var approval approvalRequestResult
	if err := json.Unmarshal([]byte(text), &approval); err != nil || approval.Status != "pending" {
		t.Fatalf("delete approval request: %s (%v)", text, err)
	}
	if _, err := s.Svc.GetDocument(doc.ID); err != nil {
		t.Fatalf("draft deleted before approval: %v", err)
	}
	if _, err := s.Svc.DecideActionApproval(approval.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	if text, isErr = call(t, s, 3, "execute_approved_action", map[string]any{"approvalId": approval.ApprovalID}); isErr {
		t.Fatalf("approved delete failed: %s", text)
	}
	if _, err := s.Svc.GetDocument(doc.ID); err == nil {
		t.Fatal("draft remains after approved delete")
	}
}

func TestDraftToolsExposeAndPersistReportFields(t *testing.T) {
	s := newServer(t)
	response := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools := response[0]["result"].(map[string]any)["tools"].([]any)
	for _, entry := range tools {
		tool := entry.(map[string]any)
		name := tool["name"].(string)
		if name != "create_draft" && name != "update_draft" {
			continue
		}
		schema := tool["inputSchema"].(map[string]any)
		properties := schema["properties"].(map[string]any)
		for _, field := range []string{"intakeItems", "diagnosticSections", "authorization"} {
			if _, ok := properties[field]; !ok {
				t.Errorf("%s input schema is missing %s", name, field)
			}
		}
		lines := properties["lines"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
		if _, ok := lines["detail"]; !ok {
			t.Errorf("%s line schema is missing detail", name)
		}
		if name == "create_draft" {
			if _, ok := properties["newClient"]; !ok {
				t.Error("create_draft input schema is missing newClient")
			}
			if _, ok := tool["inputSchema"].(map[string]any)["oneOf"]; !ok {
				t.Error("create_draft input schema must require exactly one client option")
			}
		}
	}

	text, isErr := call(t, s, 2, "create_draft", map[string]any{
		"type": "invoice", "reference": "Laptop",
		"newClient": map[string]string{
			"name": "Report Client", "contact": "Example Contact", "phone": "000",
		},
		"intakeItems":        []map[string]string{{"label": "Charger", "value": "Received"}},
		"diagnosticSections": []map[string]string{{"title": "Battery test", "status": "FAILED", "details": "No charge"}},
		"authorization":      map[string]string{"technicianSignature": "Tech", "technicianDate": "2026-11-10", "clientSignature": "Client", "clientDate": "2026-11-10"},
		"lines":              []map[string]any{{"description": "Battery", "detail": "OEM replacement", "qty": 1, "unitPriceCents": 1000}},
	})
	if isErr {
		t.Fatal(text)
	}
	var document struct {
		ID       string `json:"id"`
		ClientID string `json:"clientId"`
	}
	if err := json.Unmarshal([]byte(text), &document); err != nil {
		t.Fatal(err)
	}
	if document.ClientID == "" {
		t.Fatalf("newly created draft has no linked client: %s", text)
	}

	text, isErr = call(t, s, 3, "update_draft", map[string]any{
		"id":          document.ID,
		"intakeItems": []map[string]string{{"label": "Power adapter", "value": "Included"}},
	})
	if isErr {
		t.Fatal(text)
	}
	got, err := s.Svc.GetDocument(document.ID)
	if err != nil {
		t.Fatal(err)
	}
	client, err := s.Svc.GetClient(got.ClientID)
	if err != nil || client.Name != "Report Client" || client.Contact != "Example Contact" || client.Phone != "000" {
		t.Fatalf("inline client was not created and linked: %+v, %v", client, err)
	}
	if len(got.IntakeItems) != 1 || got.IntakeItems[0].Label != "Power adapter" ||
		len(got.DiagnosticSections) != 1 || got.DiagnosticSections[0].Details != "No charge" ||
		got.Authorization.TechnicianSignature != "Tech" || len(got.Lines) != 1 || got.Lines[0].Detail != "OEM replacement" {
		t.Fatalf("MCP report fields were not persisted as expected: %+v", got)
	}

	if text, isErr = call(t, s, 4, "create_draft", map[string]any{
		"type": "invoice", "clientId": got.ClientID, "newClient": map[string]string{"name": "Duplicate"},
		"reference": "Conflicting client choices",
	}); !isErr || !strings.Contains(text, "Provide either clientId or newClient") {
		t.Fatalf("supplying both client options should fail: %s, error %v", text, isErr)
	}

	if text, isErr = call(t, s, 5, "create_draft", map[string]any{
		"type": "invoice", "newClient": map[string]string{"name": "Rolled Back Client"},
	}); !isErr {
		t.Fatalf("draft without reference should fail: %s", text)
	}
	clients, err := s.Svc.ListClients()
	if err != nil {
		t.Fatal(err)
	}
	if len(clients) != 1 || clients[0].ID != got.ClientID {
		t.Fatalf("invalid draft left an orphan client: %+v", clients)
	}
}

func TestArchivedClientsCanBeRestored(t *testing.T) {
	s := newServer(t)
	text, isErr := call(t, s, 1, "create_client", map[string]any{"name": "Archive Test"})
	if isErr {
		t.Fatal(text)
	}
	var client struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(text), &client); err != nil {
		t.Fatal(err)
	}

	text, isErr = call(t, s, 2, "create_draft", map[string]any{
		"type": "jobcard", "clientId": client.ID, "reference": "Archive history",
	})
	if isErr {
		t.Fatal(text)
	}
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	if text, isErr = call(t, s, 3, "archive_client", map[string]any{"id": client.ID}); isErr {
		t.Fatal(text)
	}
	if text, isErr = call(t, s, 4, "list_clients", map[string]any{}); isErr || text != "[]" {
		t.Fatalf("active clients = %s, error %v", text, isErr)
	}
	if text, isErr = call(t, s, 5, "list_archived_clients", map[string]any{}); isErr || !strings.Contains(text, client.ID) {
		t.Fatalf("archived clients = %s, error %v", text, isErr)
	}
	if text, isErr = call(t, s, 6, "get_document", map[string]any{"id": doc.ID}); isErr || !strings.Contains(text, client.ID) {
		t.Fatalf("historical document = %s, error %v", text, isErr)
	}
	if text, isErr = call(t, s, 7, "create_draft", map[string]any{
		"type": "jobcard", "clientId": client.ID, "reference": "New work",
	}); !isErr || !strings.Contains(text, "VALIDATION_FAILED") {
		t.Fatalf("draft for archived client = %s, error %v", text, isErr)
	}
	if text, isErr = call(t, s, 8, "restore_client", map[string]any{"id": client.ID}); isErr {
		t.Fatal(text)
	}
	if text, isErr = call(t, s, 9, "list_clients", map[string]any{}); isErr || !strings.Contains(text, client.ID) {
		t.Fatalf("restored clients = %s, error %v", text, isErr)
	}
}

func TestDraftThenConfirmedIssueAndPayment(t *testing.T) {
	s := newServer(t)
	text, isErr := call(t, s, 1, "create_client", map[string]any{"name": "Acme", "email": "a@acme.test"})
	if isErr {
		t.Fatal(text)
	}
	var client struct{ ID string }
	json.Unmarshal([]byte(text), &client)

	text, isErr = call(t, s, 2, "create_draft", map[string]any{
		"type": "invoice", "clientId": client.ID, "reference": "Router setup",
		"lines": []map[string]any{{"description": "Labour", "qty": 2, "unitPriceCents": 45000, "totalCents": 1}},
	})
	if isErr {
		t.Fatal(text)
	}
	var d struct {
		ID         string
		TotalCents int64
		Number     *string
	}
	json.Unmarshal([]byte(text), &d)
	if d.TotalCents != 90000 || d.Number != nil {
		t.Fatalf("server must compute money and leave drafts unnumbered: %s", text)
	}

	// The MCP tool creates a pending request. It cannot issue until the app records approval.
	text, isErr = call(t, s, 3, "issue_document", map[string]any{"id": d.ID})
	if isErr {
		t.Fatalf("issue request: %s", text)
	}
	var issueApproval approvalRequestResult
	if err := json.Unmarshal([]byte(text), &issueApproval); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Svc.GetDocument(d.ID); got.Number != nil {
		t.Fatal("document issued before approval")
	}
	if _, err := s.Svc.DecideActionApproval(issueApproval.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 4, "execute_approved_action", map[string]any{"approvalId": issueApproval.ApprovalID})
	if isErr || !strings.Contains(text, "INV-2026-001") {
		t.Fatalf("approved issue: %v %s", isErr, text)
	}

	paymentKey := "mcp-payment-approval-001"
	text, isErr = call(t, s, 5, "add_payment", map[string]any{"id": d.ID, "date": "2026-11-08", "amountCents": 10000, "reference": "EFT 1", "idempotencyKey": paymentKey})
	if isErr {
		t.Fatalf("payment request: %s", text)
	}
	var paymentApproval approvalRequestResult
	if err := json.Unmarshal([]byte(text), &paymentApproval); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Svc.DecideActionApproval(paymentApproval.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 6, "execute_approved_action", map[string]any{"approvalId": paymentApproval.ApprovalID})
	if isErr || !strings.Contains(text, "partially_paid") {
		t.Fatalf("approved payment: %v %s", isErr, text)
	}

	paidDoc, err := s.Svc.GetDocument(d.ID)
	if err != nil || len(paidDoc.Payments) != 1 {
		t.Fatalf("read payment before refund approval: %+v %v", paidDoc, err)
	}
	replayedPayment, err := s.Svc.AddPayment(d.ID, core.PaymentInput{
		Date: "2026-11-08", AmountCents: 10000, Reference: "EFT 1", IdempotencyKey: paymentKey,
	})
	if err != nil || len(replayedPayment.Payments) != 1 || replayedPayment.Payments[0].ID != paidDoc.Payments[0].ID {
		t.Fatalf("approved payment did not preserve its idempotency key: %+v %v", replayedPayment, err)
	}
	text, isErr = call(t, s, 7, "reverse_payment", map[string]any{"id": d.ID, "paymentId": paidDoc.Payments[0].ID, "date": "2026-11-08", "amountCents": 2500, "reason": "Customer refund", "idempotencyKey": "mcp-refund-key-001"})
	if isErr {
		t.Fatalf("refund approval request: %s", text)
	}
	var refundApproval approvalRequestResult
	if err := json.Unmarshal([]byte(text), &refundApproval); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Svc.DecideActionApproval(refundApproval.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 8, "execute_approved_action", map[string]any{"approvalId": refundApproval.ApprovalID})
	if isErr || !strings.Contains(text, "client_payment_reversed") && !strings.Contains(text, "reversedCents") {
		t.Fatalf("approved payment refund: %v %s", isErr, text)
	}
	refundedDoc, err := s.Svc.GetDocument(d.ID)
	if err != nil || domain.PaidSum(refundedDoc.Payments) != 7500 || len(refundedDoc.Payments[0].Reversals) != 1 {
		t.Fatalf("approved refund did not apply exactly once: %+v %v", refundedDoc, err)
	}

	text, isErr = call(t, s, 9, "update_status", map[string]any{"id": d.ID, "status": "cancelled", "reason": "Customer requested cancellation"})
	if isErr {
		t.Fatalf("cancel request: %s", text)
	}
	var cancelApproval approvalRequestResult
	if err := json.Unmarshal([]byte(text), &cancelApproval); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Svc.DecideActionApproval(cancelApproval.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	if _, isErr = call(t, s, 9, "execute_approved_action", map[string]any{"approvalId": cancelApproval.ApprovalID}); !isErr {
		t.Fatal("cancelling an invoice with payments must still fail")
	}

	// everything written through MCP is in the audit log
	text, isErr = call(t, s, 9, "get_audit_log", map[string]any{})
	if isErr || !strings.Contains(text, `"source":"mcp"`) || !strings.Contains(text, "issue_document") || !strings.Contains(text, "create_draft") {
		t.Fatalf("audit: %s", text)
	}
}

func TestReadToolsAndValidation(t *testing.T) {
	s := newServer(t)
	for i, name := range []string{"list_clients", "list_documents", "get_dashboard", "get_settings", "get_storage", "get_capabilities"} {
		if text, isErr := call(t, s, i+1, name, map[string]any{}); isErr {
			t.Errorf("%s failed: %s", name, text)
		}
	}
	if text, isErr := call(t, s, 20, "create_client", map[string]any{"name": " "}); !isErr || !strings.Contains(text, "VALIDATION_FAILED") {
		t.Errorf("empty name: %s", text)
	}
	if text, isErr := call(t, s, 21, "create_client", "not an object"); !isErr {
		t.Errorf("bad arguments should be an error result: %s", text)
	}
	if text, isErr := call(t, s, 22, "get_document", map[string]any{"id": "missing"}); !isErr || !strings.Contains(text, "NOT_FOUND") {
		t.Errorf("missing doc: %s", text)
	}
}

func TestEveryMCPWriteToolIsAuditedAndRiskDocumented(t *testing.T) {
	s := newServer(t)
	doc, err := os.ReadFile("../../../docs/security/mcp-write-risk.md")
	if err != nil {
		t.Fatal(err)
	}
	approvalGated := map[string]bool{
		"create_stock_intake": true, "allocate_stock": true, "archive_draft": true,
		"restore_draft": true, "delete_draft": true, "update_quotation_revision": true,
		"issue_document": true, "add_payment": true, "reverse_payment": true, "convert_quotation": true,
		"update_status": true, "execute_approved_action": true,
	}
	for _, tool := range s.tools() {
		if !tool.Write {
			continue
		}
		if !strings.Contains(string(doc), "`"+tool.Name+"`") {
			t.Errorf("write tool %q is missing from the risk register", tool.Name)
		}
		if approvalGated[tool.Name] && !strings.Contains(strings.ToLower(tool.Description), "approval") && tool.Name != "execute_approved_action" {
			t.Errorf("approval-gated tool %q does not explain its approval boundary", tool.Name)
		}
		delete(approvalGated, tool.Name)
	}
	for name := range approvalGated {
		t.Errorf("approval-gated tool %q is not registered", name)
	}
}

func TestMCPCreateClientAndDraftReplayWithStableKeys(t *testing.T) {
	s := newServer(t)
	clientArgs := map[string]any{"name": "MCP Idempotent Client", "idempotencyKey": "mcp-client-create-001"}
	text, isErr := call(t, s, 1, "create_client", clientArgs)
	if isErr {
		t.Fatal(text)
	}
	var firstClient struct{ ID string }
	if err := json.Unmarshal([]byte(text), &firstClient); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 2, "create_client", clientArgs)
	if isErr {
		t.Fatal(text)
	}
	var replayClient struct{ ID string }
	if err := json.Unmarshal([]byte(text), &replayClient); err != nil || replayClient.ID != firstClient.ID {
		t.Fatalf("client retry did not replay original client: %s (%v)", text, err)
	}
	changedClient := map[string]any{"name": "Changed MCP Client", "idempotencyKey": "mcp-client-create-001"}
	if text, isErr = call(t, s, 3, "create_client", changedClient); !isErr || !strings.Contains(text, "IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("changed client payload should conflict: %v %s", isErr, text)
	}

	draftArgs := map[string]any{
		"type": "invoice", "reference": "MCP Composite Draft",
		"idempotencyKey": "mcp-draft-client-001",
		"newClient":      map[string]any{"name": "MCP Composite Client", "email": "composite@example.test"},
	}
	text, isErr = call(t, s, 4, "create_draft", draftArgs)
	if isErr {
		t.Fatal(text)
	}
	var firstDraft struct {
		ID       string
		ClientID string
	}
	if err := json.Unmarshal([]byte(text), &firstDraft); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 5, "create_draft", draftArgs)
	if isErr {
		t.Fatal(text)
	}
	var replayDraft struct {
		ID       string
		ClientID string
	}
	if err := json.Unmarshal([]byte(text), &replayDraft); err != nil || replayDraft.ID != firstDraft.ID || replayDraft.ClientID != firstDraft.ClientID {
		t.Fatalf("composite draft retry changed result: %s (%v)", text, err)
	}
	changedDraft := map[string]any{
		"type": "invoice", "reference": "MCP Composite Draft",
		"idempotencyKey": "mcp-draft-client-001",
		"newClient":      map[string]any{"name": "MCP Composite Client", "email": "changed@example.test"},
	}
	if text, isErr = call(t, s, 6, "create_draft", changedDraft); !isErr || !strings.Contains(text, "IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("changed composite payload should conflict: %v %s", isErr, text)
	}
	var clients, drafts int
	if err := s.Svc.DB.QueryRow("SELECT COUNT(*) FROM clients WHERE name='MCP Composite Client'").Scan(&clients); err != nil {
		t.Fatal(err)
	}
	if err := s.Svc.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE reference='MCP Composite Draft'").Scan(&drafts); err != nil {
		t.Fatal(err)
	}
	if clients != 1 || drafts != 1 {
		t.Fatalf("composite MCP retry duplicated records: clients=%d drafts=%d", clients, drafts)
	}
}
