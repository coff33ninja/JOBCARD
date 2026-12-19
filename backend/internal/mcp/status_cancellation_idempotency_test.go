package mcp

import (
	"encoding/json"
	"testing"
)

func TestMCPStatusCancellationRequiresStableKey(t *testing.T) {
	s := newServer(t)
	text, isErr := call(t, s, 1, "create_client", map[string]any{
		"name": "MCP Cancel Key Client", "idempotencyKey": "mcp-cancel-client-001",
	})
	if isErr {
		t.Fatal(text)
	}
	var client struct{ ID string }
	if err := json.Unmarshal([]byte(text), &client); err != nil {
		t.Fatal(err)
	}
	text, isErr = call(t, s, 2, "create_draft", map[string]any{
		"type": "invoice", "clientId": client.ID, "reference": "MCP Cancel Key Draft",
		"idempotencyKey": "mcp-cancel-draft-001",
	})
	if isErr {
		t.Fatal(text)
	}
	var draft struct{ ID string }
	if err := json.Unmarshal([]byte(text), &draft); err != nil {
		t.Fatal(err)
	}
	_, isErr = call(t, s, 3, "update_status", map[string]any{
		"id": draft.ID, "status": "cancelled", "reason": "Test cancellation", "idempotencyKey": "",
	})
	if !isErr {
		t.Fatal("cancellation approval was accepted without an idempotency key")
	}
}
