package main

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"
)

func TestLogFailureDoesNotWriteErrorDetails(t *testing.T) {
	const sensitive = "customer@example.com bank-reference-SECRET C:\\Clients\\Private Name"
	previous := log.Writer()
	var output bytes.Buffer
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })

	logFailure("synthetic_operation_failed", errors.New(sensitive))

	got := output.String()
	if !strings.Contains(got, "event=synthetic_operation_failed") || !strings.Contains(got, "error_type=*errors.errorString") {
		t.Fatalf("safe diagnostic event missing: %q", got)
	}
	if strings.Contains(got, sensitive) || strings.Contains(got, "customer@example.com") || strings.Contains(got, "bank-reference-SECRET") {
		t.Fatalf("sensitive error details leaked into logs: %q", got)
	}
}
