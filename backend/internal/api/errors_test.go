package api

import (
	"bytes"
	"errors"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteErrDoesNotLogOrReturnInternalErrorDetails(t *testing.T) {
	const sensitive = "customer@example.com bank-reference-SECRET"
	previous := log.Writer()
	var output bytes.Buffer
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })

	response := httptest.NewRecorder()
	writeErr(response, errors.New(sensitive))

	if response.Code != 500 {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if strings.Contains(response.Body.String(), sensitive) {
		t.Fatal("internal error details leaked into the API response")
	}
	if strings.Contains(output.String(), sensitive) {
		t.Fatal("internal error details leaked into application logs")
	}
	if !strings.Contains(output.String(), "event=api_internal_error") ||
		!strings.Contains(output.String(), "error_type=") {
		t.Fatalf("safe diagnostic event missing: %q", output.String())
	}
}
