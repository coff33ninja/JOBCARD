package mcp

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogueToolsListAndAddServices(t *testing.T) {
	s := newServer(t)
	if _, err := s.Svc.ImportServiceCatalogue(filepath.Join("..", "..", "..", "seed", "service-catalogue.json")); err != nil {
		t.Fatal(err)
	}

	r := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	names := map[string]bool{}
	for _, x := range r[0]["result"].(map[string]any)["tools"].([]any) {
		names[x.(map[string]any)["name"].(string)] = true
	}
	if !names["list_services"] || !names["add_services"] {
		t.Fatalf("catalogue tools missing: %v", names)
	}

	text, isErr := call(t, s, 2, "list_services", map[string]any{"q": "REM-01"})
	if isErr {
		t.Fatal(text)
	}
	var found []struct {
		ID, Code   string
		PriceCents int64
	}
	if err := json.Unmarshal([]byte(text), &found); err != nil || len(found) == 0 {
		t.Fatalf("list_services: %v %s", err, text)
	}
	if strings.Contains(text, "description") {
		t.Fatal("list_services should return slim rows, not full descriptions")
	}

	text, _ = call(t, s, 3, "create_client", map[string]any{"name": "Picker MCP"})
	var client struct{ ID string }
	json.Unmarshal([]byte(text), &client)
	text, isErr = call(t, s, 4, "create_draft", map[string]any{"type": "quotation", "clientId": client.ID, "reference": "Picker MCP"})
	if isErr {
		t.Fatal(text)
	}
	var d struct{ ID string }
	json.Unmarshal([]byte(text), &d)

	serviceArgs := map[string]any{"id": d.ID, "idempotencyKey": "mcp-service-retry-001", "services": []map[string]any{{"serviceId": found[0].ID, "qty": 3}}}
	text, isErr = call(t, s, 5, "add_services", serviceArgs)
	if isErr || !strings.Contains(text, `"serviceCode":"REM-01"`) {
		t.Fatalf("add_services: %v %s", isErr, text)
	}
	var out struct {
		TotalCents int64
	}
	json.Unmarshal([]byte(text), &out)
	if out.TotalCents != 3*found[0].PriceCents {
		t.Fatalf("total %d, want %d", out.TotalCents, 3*found[0].PriceCents)
	}
	text, isErr = call(t, s, 6, "add_services", serviceArgs)
	if isErr || !strings.Contains(text, "\"serviceCode\":\"REM-01\"") {
		t.Fatalf("add_services retry: %v %s", isErr, text)
	}
	var replay struct {
		Lines []any `json:"lines"`
	}
	if err := json.Unmarshal([]byte(text), &replay); err != nil {
		t.Fatal(err)
	}
	if len(replay.Lines) != 1 {
		t.Fatalf("MCP retry appended duplicate service lines: %d", len(replay.Lines))
	}

	// failures are readable results, not protocol errors
	text, isErr = call(t, s, 7, "add_services", map[string]any{"id": d.ID, "idempotencyKey": "mcp-service-invalid-002", "services": []map[string]any{{"serviceId": "svc-nope"}}})
	if !isErr || !strings.Contains(text, "VALIDATION_FAILED") {
		t.Fatalf("unknown service: %v %s", isErr, text)
	}
	// the audit log records the write
	text, _ = call(t, s, 8, "get_audit_log", map[string]any{})
	if !strings.Contains(text, "add_services") {
		t.Fatalf("add_services not audited: %s", text)
	}
}
