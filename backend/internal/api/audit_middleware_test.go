package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"jobcard/internal/core"
)

func auditTestService(t *testing.T) *core.Service {
	t.Helper()
	dir := t.TempDir()
	svc, err := core.NewService(dir, dir, func() string { return "2026-12-16" })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

func TestAuditWritesRedactsResourceIDs(t *testing.T) {
	if got := safeAuditAction(http.MethodPost, "/api/v1/unknown-route/private.person@example.com"); got != "POST /api/v1/{unknown}" {
		t.Fatalf("unknown route was not sanitized: %q", got)
	}
	svc := auditTestService(t)
	handler := (&Server{Svc: svc}).auditWrites(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) }))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/clients/private.person@example.com", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d", response.Code)
	}
	entries, err := svc.ListAudit(10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("audit entries: %+v, %v", entries, err)
	}
	if entries[0].Action != "POST /api/v1/clients/{id}" || strings.Contains(entries[0].Action, "private.person") {
		t.Fatalf("unsafe audit action: %q", entries[0].Action)
	}
	if entries[0].Detail != "status 201" {
		t.Fatalf("audit detail = %q", entries[0].Detail)
	}
}

func TestAuditWritesRecordsPanicsAsServerErrors(t *testing.T) {
	svc := auditTestService(t)
	handler := (&Server{Svc: svc}).auditWrites(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("private panic payload") }))
	request := httptest.NewRequest(http.MethodDelete, "/api/v1/documents/secret-customer-id", nil)
	func() { defer func() { _ = recover() }(); handler.ServeHTTP(httptest.NewRecorder(), request) }()
	entries, err := svc.ListAudit(10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("audit entries: %+v, %v", entries, err)
	}
	if entries[0].Action != "DELETE /api/v1/documents/{id}" || entries[0].Detail != "handler panicked; status 500" {
		t.Fatalf("panic audit entry: %+v", entries[0])
	}
	if strings.Contains(entries[0].Action+entries[0].Detail, "secret-customer-id") || strings.Contains(entries[0].Detail, "private panic payload") {
		t.Fatal("audit entry leaked a path identifier or panic value")
	}
}

func TestAuditWritesRedactsApprovalReconciliationPath(t *testing.T) {
	svc := auditTestService(t)
	handler := (&Server{Svc: svc}).auditWrites(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/approvals/apr-private/reconciliation", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	entries, err := svc.ListAudit(10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("audit entries: %+v, %v", entries, err)
	}
	if entries[0].Action != "POST /api/v1/approvals/{id}/reconciliation" {
		t.Fatalf("unsafe reconciliation audit action: %q", entries[0].Action)
	}
	if strings.Contains(entries[0].Action, "apr-private") {
		t.Fatal("reconciliation approval ID leaked into audit action")
	}
}

func TestAuditWritesRecordsProfileImportAndBackupExport(t *testing.T) {
	svc := auditTestService(t)
	handler := (&Server{Svc: svc}).auditWrites(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, tc := range []struct {
		method, path, want string
	}{
		{method: http.MethodGet, path: "/api/v1/backup/export", want: "GET /api/v1/backup/export"},
		{method: http.MethodPost, path: "/api/v1/data/import", want: "POST /api/v1/data/import"},
		{method: http.MethodPost, path: "/api/v1/data/activate", want: "POST /api/v1/data/activate"},
		{method: http.MethodPost, path: "/api/v1/data/move", want: "POST /api/v1/data/move"},
	} {
		request := httptest.NewRequest(tc.method, tc.path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("%s %s status = %d", tc.method, tc.path, response.Code)
		}
	}

	entries, err := svc.ListAudit(10)
	if err != nil || len(entries) != 4 {
		t.Fatalf("audit entries: %+v, %v", entries, err)
	}
	actions := map[string]bool{}
	for _, entry := range entries {
		actions[entry.Action] = true
	}
	if !actions["GET /api/v1/backup/export"] || !actions["POST /api/v1/data/import"] || !actions["POST /api/v1/data/activate"] || !actions["POST /api/v1/data/move"] {
		t.Fatalf("profile portability actions missing from audit: %+v", actions)
	}
}
