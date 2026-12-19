package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

func optionalIdempotencyKey(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	key := strings.TrimSpace(raw)
	if raw != key || !validIdempotencyKey(key) {
		return "", invalid("Invalid Idempotency-Key", map[string]string{"idempotencyKey": "Must be 8-128 ASCII characters"})
	}
	return key, nil
}

func appendOperationFingerprint(operation, resourceID string, payload any) (string, error) {
	encoded, err := json.Marshal(map[string]any{"operation": operation, "resourceId": resourceID, "payload": payload})
	if err != nil {
		return "", fmt.Errorf("encode %s idempotency fingerprint: %w", operation, err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func findAppendOperationIdempotency(tx *sql.Tx, operation, key, fingerprint string) (string, bool, error) {
	var storedFingerprint, resourceID string
	err := tx.QueryRow("SELECT request_fingerprint,resource_id FROM append_operation_idempotency WHERE operation=? AND idempotency_key=?", operation, key).Scan(&storedFingerprint, &resourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if storedFingerprint != fingerprint {
		return "", false, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different request")
	}
	return resourceID, true, nil
}

func recordAppendOperationIdempotency(tx *sql.Tx, operation, key, fingerprint, resourceID string) error {
	_, err := tx.Exec("INSERT INTO append_operation_idempotency(operation,idempotency_key,request_fingerprint,resource_id,created_at) VALUES(?,?,?,?,?)", operation, key, fingerprint, resourceID, nowISO())
	return err
}
