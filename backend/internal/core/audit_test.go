package core

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestAuditFailureIsLoggedWithoutLeakingCallerDataOrPanicking(t *testing.T) {
	s := newTestService(t)
	if err := s.DB.Close(); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	s.Audit("mcp", "create_client", "", "succeeded")
	if !strings.Contains(output.String(), "event=audit_write_failed") || !strings.Contains(output.String(), "error_type=") {
		t.Fatalf("audit failure was not reported: %q", output.String())
	}
	if strings.Contains(output.String(), "succeeded") || strings.Contains(output.String(), "client name") {
		t.Fatalf("audit failure log included caller data: %q", output.String())
	}
}
