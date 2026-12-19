package api

import (
	"net/http"
	"strings"

	"jobcard/internal/core"
)

func requireIdempotencyKey(r *http.Request) (string, error) {
	key := r.Header.Get("Idempotency-Key")
	if strings.TrimSpace(key) == "" {
		return "", &core.AppError{
			Status:  http.StatusBadRequest,
			Code:    "IDEMPOTENCY_KEY_REQUIRED",
			Message: "Idempotency-Key header is required for this operation",
			Fields:  map[string]string{"idempotencyKey": "Required; use 8-128 ASCII letters, digits, or . _ : -"},
		}
	}
	return key, nil
}
