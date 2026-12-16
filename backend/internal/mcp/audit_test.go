package mcp

import (
	"strings"
	"testing"
)

func TestMCPWriteAuditNeverStoresSubmittedClientData(t *testing.T) {
	s := newServer(t)
	secretValues := []string{
		"CLIENT-SECRET-NAME-7f31",
		"+27820001111",
		"private.client.7f31@example.invalid",
		"12 Confidential Road, Saldanha",
		"PRIVATE-NOTE-7f31",
	}
	_, isErr := call(t, s, 101, "create_client", map[string]any{
		"name":    secretValues[0],
		"phone":   secretValues[1],
		"email":   secretValues[2],
		"address": secretValues[3],
		"notes":   secretValues[4],
	})
	if isErr {
		t.Fatal("create_client unexpectedly failed")
	}

	entries, err := s.Svc.ListAudit(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("want one audit entry, got %d", len(entries))
	}
	entry := entries[0]
	if entry.Source != "mcp" || entry.Action != "create_client" || entry.Detail != "succeeded" {
		t.Fatalf("unexpected audit entry: %+v", entry)
	}
	for _, secret := range secretValues {
		if strings.Contains(entry.Target, secret) || strings.Contains(entry.Detail, secret) || strings.Contains(entry.Action, secret) {
			t.Errorf("audit entry leaked submitted value %q: %+v", secret, entry)
		}
	}
}

func TestMCPFailedWriteAuditStoresOnlyStableErrorCode(t *testing.T) {
	s := newServer(t)
	_, isErr := call(t, s, 102, "create_client", map[string]any{
		"name":  "",
		"notes": "DO-NOT-LOG-THIS-PRIVATE-VALUE",
	})
	if !isErr {
		t.Fatal("expected create_client to fail validation")
	}
	entries, err := s.Svc.ListAudit(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("want one audit entry, got %d", len(entries))
	}
	if entries[0].Detail != "failed (VALIDATION_FAILED)" {
		t.Fatalf("unexpected failure audit detail: %q", entries[0].Detail)
	}
	if strings.Contains(entries[0].Detail, "DO-NOT-LOG-THIS-PRIVATE-VALUE") {
		t.Fatal("audit entry leaked submitted private value")
	}
}
