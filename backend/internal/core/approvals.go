package core

import (
	crand "crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const approvalLifetime = 15 * time.Minute

// ActionApproval is a consequential MCP action awaiting a decision in the JobCard UI.
// Payload is the immutable set of parameters that the user reviews before approval.
type ActionApproval struct {
	ID             string                        `json:"id"`
	Action         string                        `json:"action"`
	TargetID       string                        `json:"targetId"`
	Summary        string                        `json:"summary"`
	Payload        json.RawMessage               `json:"payload"`
	TargetSnapshot json.RawMessage               `json:"targetSnapshot"`
	Status         string                        `json:"status"`
	CreatedAt      string                        `json:"createdAt"`
	ExpiresAt      string                        `json:"expiresAt"`
	DecidedAt      *string                       `json:"decidedAt,omitempty"`
	Reconciliation *ActionApprovalReconciliation `json:"reconciliation,omitempty"`
}

// ActionApprovalReconciliation records an operator's inspected outcome for an interrupted approval.
type ActionApprovalReconciliation struct {
	Outcome        string `json:"outcome"`
	Explanation    string `json:"explanation"`
	ReconciledAt   string `json:"reconciledAt"`
	OperatorOrigin string `json:"operatorOrigin"`
}

var approvalActions = map[string]bool{
	"allocate_stock": true, "create_stock_intake": true, "archive_draft": true, "restore_draft": true,
	"delete_draft": true, "update_quotation_revision": true, "issue_document": true,
	"add_payment": true, "reverse_payment": true, "cancel_document": true, "convert_quotation": true,
}

// approvalFingerprint captures the live record state that the user is approving.
// It is recomputed inside the claim transaction to prevent approving one version and executing another.
func (s *Service) approvalFingerprint(q queryer, action, targetID string, payload json.RawMessage) (string, json.RawMessage, error) {
	var snapshot any
	if action == "create_stock_intake" {
		items, err := listStockItems(q)
		if err != nil {
			return "", nil, err
		}
		snapshot = struct {
			Inventory []StockItem `json:"inventory"`
		}{items}
	} else if action == "allocate_stock" {
		var in struct {
			ClientID string `json:"clientId"`
		}
		if err := json.Unmarshal(payload, &in); err != nil {
			return "", nil, err
		}
		items, err := listStockItems(q)
		if err != nil {
			return "", nil, err
		}
		var found *StockItem
		for i := range items {
			if items[i].ID == targetID {
				found = &items[i]
				break
			}
		}
		if found == nil {
			return "", nil, notFound("stock item", targetID)
		}
		client, err := getClient(q, in.ClientID)
		if err != nil {
			return "", nil, err
		}
		rows, err := q.Query(`SELECT id FROM documents WHERE client_id=? ORDER BY id`, in.ClientID)
		if err != nil {
			return "", nil, err
		}
		var documentIDs []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return "", nil, err
			}
			documentIDs = append(documentIDs, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return "", nil, err
		}
		if err := rows.Close(); err != nil {
			return "", nil, err
		}
		documents := make([]any, 0, len(documentIDs))
		for _, id := range documentIDs {
			doc, err := s.getDoc(q, id)
			if err != nil {
				return "", nil, err
			}
			documents = append(documents, doc)
		}
		snapshot = struct {
			Item            StockItem `json:"item"`
			Client          any       `json:"client"`
			ClientDocuments []any     `json:"clientDocuments"`
		}{*found, client, documents}
	} else {
		doc, err := s.getDoc(q, targetID)
		if err != nil {
			return "", nil, err
		}
		client, err := getClient(q, doc.ClientID)
		if err != nil {
			return "", nil, err
		}
		snapshot = struct {
			Document any `json:"document"`
			Client   any `json:"client"`
		}{doc, client}
	}
	b, err := json.Marshal(snapshot)
	if err != nil {
		return "", nil, err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), json.RawMessage(b), nil
}

// ensureActionApprovalColumns upgrades databases created by an earlier approval-queue build.
func ensureActionApprovalColumns(q queryer) error {
	rows, err := q.Query(`PRAGMA table_info(action_approvals)`)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !found["target_hash"] {
		if _, err := q.Exec(`ALTER TABLE action_approvals ADD COLUMN target_hash TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if !found["target_snapshot"] {
		if _, err := q.Exec(`ALTER TABLE action_approvals ADD COLUMN target_snapshot TEXT NOT NULL DEFAULT '{}'`); err != nil {
			return err
		}
	}
	return nil
}

func ensureActionApprovalReconciliationTable(q queryer) error {
	_, err := q.Exec(`CREATE TABLE IF NOT EXISTS action_approval_reconciliations(
		approval_id TEXT PRIMARY KEY REFERENCES action_approvals(id) ON DELETE RESTRICT,
		outcome TEXT NOT NULL CHECK(outcome IN ('confirmed_executed','confirmed_not_executed')),
		explanation TEXT NOT NULL,
		reconciled_at TEXT NOT NULL,
		operator_origin TEXT NOT NULL)`)
	return err
}

func actionApprovalRequestFingerprint(action, targetID string, payload json.RawMessage) (string, error) {
	var normalized any
	if err := json.Unmarshal(payload, &normalized); err != nil {
		return "", fmt.Errorf("decode action approval request payload: %w", err)
	}
	normalizedPayload, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("normalize action approval request payload: %w", err)
	}
	request, err := json.Marshal(struct {
		Action  string          `json:"action"`
		Target  string          `json:"target"`
		Payload json.RawMessage `json:"payload"`
	}{Action: action, Target: targetID, Payload: normalizedPayload})
	if err != nil {
		return "", fmt.Errorf("encode action approval request fingerprint: %w", err)
	}
	digest := sha256.Sum256(request)
	return hex.EncodeToString(digest[:]), nil
}

// CreateActionApproval stores a frozen action request. It cannot be approved by the MCP caller.
// This legacy entry point remains for internal tests and non-retryable local workflows.
func (s *Service) CreateActionApproval(action, targetID, summary string, payload json.RawMessage) (ActionApproval, error) {
	return s.createActionApproval(action, targetID, summary, payload, "")
}

// CreateActionApprovalWithIdempotency replays an existing approval request for the same action/key/payload.
func (s *Service) CreateActionApprovalWithIdempotency(action, targetID, summary string, payload json.RawMessage, idempotencyKey string) (ActionApproval, error) {
	key := strings.TrimSpace(idempotencyKey)
	if idempotencyKey != key || !validIdempotencyKey(key) {
		return ActionApproval{}, invalid("A valid Idempotency-Key is required for action approval requests", map[string]string{"idempotencyKey": "Required; use 8-128 ASCII letters, digits, or . _ : -"})
	}
	var payloadKey struct {
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if err := json.Unmarshal(payload, &payloadKey); err != nil || payloadKey.IdempotencyKey != key {
		return ActionApproval{}, invalid("The action approval payload must contain the same idempotencyKey", map[string]string{"idempotencyKey": "Must match the request key"})
	}
	return s.createActionApproval(action, targetID, summary, payload, key)
}

func (s *Service) createActionApproval(action, targetID, summary string, payload json.RawMessage, idempotencyKey string) (ActionApproval, error) {
	action, targetID, summary = strings.TrimSpace(action), strings.TrimSpace(targetID), strings.TrimSpace(summary)
	if !approvalActions[action] || targetID == "" || summary == "" || len(summary) > 500 || len(payload) == 0 || !json.Valid(payload) {
		return ActionApproval{}, invalid("A supported action, target, summary and valid payload are required", nil)
	}
	if action == "create_stock_intake" && targetID != "inventory" {
		return ActionApproval{}, invalid("Stock intake approvals must target the inventory register", nil)
	}
	requestFingerprint := ""
	if idempotencyKey != "" {
		var err error
		requestFingerprint, err = actionApprovalRequestFingerprint(action, targetID, payload)
		if err != nil {
			return ActionApproval{}, err
		}
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return ActionApproval{}, err
	}
	defer tx.Rollback()
	if idempotencyKey != "" {
		var existingID, existingFingerprint string
		err := tx.QueryRow("SELECT approval_id,request_fingerprint FROM action_approval_idempotency WHERE action=? AND idempotency_key=?", action, idempotencyKey).Scan(&existingID, &existingFingerprint)
		if err == nil {
			if existingFingerprint != requestFingerprint {
				return ActionApproval{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different action approval request")
			}
			if err := tx.Commit(); err != nil {
				return ActionApproval{}, err
			}
			return s.GetActionApproval(existingID)
		}
		if err != sql.ErrNoRows {
			return ActionApproval{}, err
		}
	}
	fingerprint, targetSnapshot, err := s.approvalFingerprint(tx, action, targetID, payload)
	if err != nil {
		return ActionApproval{}, err
	}
	idBytes := make([]byte, 24)
	if _, err := crand.Read(idBytes); err != nil {
		return ActionApproval{}, fmt.Errorf("generate approval ID: %w", err)
	}
	now := time.Now().UTC()
	a := ActionApproval{
		ID: "apr-" + hex.EncodeToString(idBytes), Action: action, TargetID: targetID, Summary: summary,
		Payload: append(json.RawMessage(nil), payload...), TargetSnapshot: targetSnapshot, Status: "pending",
		CreatedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(approvalLifetime).Format(time.RFC3339),
	}
	if _, err := tx.Exec("INSERT INTO action_approvals(id,action,target_id,summary,payload,target_hash,target_snapshot,status,created_at,expires_at) VALUES(?,?,?,?,?,?,?,'pending',?,?)",
		a.ID, a.Action, a.TargetID, a.Summary, string(a.Payload), fingerprint, string(a.TargetSnapshot), a.CreatedAt, a.ExpiresAt); err != nil {
		return ActionApproval{}, err
	}
	if idempotencyKey != "" {
		if _, err := tx.Exec("INSERT INTO action_approval_idempotency(action,idempotency_key,request_fingerprint,approval_id,created_at) VALUES(?,?,?,?,?)",
			action, idempotencyKey, requestFingerprint, a.ID, a.CreatedAt); err != nil {
			return ActionApproval{}, err
		}
	}
	if err := insertApprovalAudit(tx, "mcp", "request_action_approval", a.TargetID, a.Action); err != nil {
		return ActionApproval{}, err
	}
	if err := tx.Commit(); err != nil {
		return ActionApproval{}, err
	}
	return a, nil
}

// expireActionApprovals atomically transitions expired requests and records each audit event.
func expireActionApprovals(tx *sql.Tx, fromStatus, now string) error {
	rows, err := tx.Query("SELECT id FROM action_approvals WHERE status=? AND expires_at <= ? ORDER BY created_at ASC", fromStatus, now)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range ids {
		result, err := tx.Exec("UPDATE action_approvals SET status='expired' WHERE id=? AND status=? AND expires_at <= ?", id, fromStatus, now)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 1 {
			if err := insertApprovalAudit(tx, "app", "action_approval_expired", id, "expired from "+fromStatus+" state"); err != nil {
				return err
			}
		}
	}
	return nil
}

// ListPendingActionApprovals returns only requests that are still actionable.
func (s *Service) ListPendingActionApprovals() ([]ActionApproval, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := expireActionApprovals(tx, "pending", nowISO()); err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT id,action,target_id,summary,payload,target_snapshot,status,created_at,expires_at,decided_at FROM action_approvals WHERE status='pending' ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	out := []ActionApproval{}
	for rows.Next() {
		var a ActionApproval
		var payload, targetSnapshot string
		var decided sql.NullString
		if err := rows.Scan(&a.ID, &a.Action, &a.TargetID, &a.Summary, &payload, &targetSnapshot, &a.Status, &a.CreatedAt, &a.ExpiresAt, &decided); err != nil {
			rows.Close()
			return nil, err
		}
		a.Payload = json.RawMessage(payload)
		a.TargetSnapshot = json.RawMessage(targetSnapshot)
		if decided.Valid {
			a.DecidedAt = &decided.String
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// DecideActionApproval is called only by the secured application API.
func (s *Service) DecideActionApproval(id string, approve bool) (ActionApproval, error) {
	status := "rejected"
	if approve {
		status = "approved"
	}
	now := nowISO()
	tx, err := s.DB.Begin()
	if err != nil {
		return ActionApproval{}, err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE action_approvals SET status=?,decided_at=? WHERE id=? AND status='pending' AND expires_at > ?", status, now, id, now)
	if err != nil {
		return ActionApproval{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ActionApproval{}, err
	}
	if n != 1 {
		return ActionApproval{}, appErr(409, "APPROVAL_NOT_PENDING", "This request is no longer pending or has expired")
	}
	if err := insertApprovalAudit(tx, "app", "action_approval_"+status, id, "human decision recorded"); err != nil {
		return ActionApproval{}, err
	}
	if err := tx.Commit(); err != nil {
		return ActionApproval{}, err
	}
	return s.GetActionApproval(id)
}

// GetActionApproval returns an approval and its optional reconciliation record.
func (s *Service) GetActionApproval(id string) (ActionApproval, error) {
	var a ActionApproval
	var payload, targetSnapshot string
	var decided sql.NullString
	err := s.DB.QueryRow(`SELECT id,action,target_id,summary,payload,target_snapshot,status,created_at,expires_at,decided_at FROM action_approvals WHERE id=?`, id).Scan(&a.ID, &a.Action, &a.TargetID, &a.Summary, &payload, &targetSnapshot, &a.Status, &a.CreatedAt, &a.ExpiresAt, &decided)
	if errors.Is(err, sql.ErrNoRows) {
		return ActionApproval{}, notFound("approval", id)
	}
	if err != nil {
		return ActionApproval{}, err
	}
	a.Payload = json.RawMessage(payload)
	a.TargetSnapshot = json.RawMessage(targetSnapshot)
	if decided.Valid {
		a.DecidedAt = &decided.String
	}
	reconciliation, err := s.getActionApprovalReconciliation(id)
	if err != nil {
		return ActionApproval{}, err
	}
	a.Reconciliation = reconciliation
	return a, nil
}

func (s *Service) getActionApprovalReconciliation(id string) (*ActionApprovalReconciliation, error) {
	var reconciliation ActionApprovalReconciliation
	err := s.DB.QueryRow(`SELECT outcome,explanation,reconciled_at,operator_origin
		FROM action_approval_reconciliations WHERE approval_id=?`, id).
		Scan(&reconciliation.Outcome, &reconciliation.Explanation, &reconciliation.ReconciledAt, &reconciliation.OperatorOrigin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &reconciliation, nil
}

// ReconcileActionApproval records an operator's inspected outcome for an interrupted request.
// It never executes or changes the status of the original approved business operation.
func (s *Service) ReconcileActionApproval(id, outcome, explanation string) (ActionApproval, error) {
	id = strings.TrimSpace(id)
	outcome = strings.TrimSpace(outcome)
	explanation = strings.TrimSpace(explanation)
	if id == "" {
		return ActionApproval{}, invalid("Approval ID is required", nil)
	}
	if outcome != "confirmed_executed" && outcome != "confirmed_not_executed" {
		return ActionApproval{}, invalid("Reconciliation outcome must be confirmed_executed or confirmed_not_executed", map[string]string{"outcome": "Invalid reconciliation outcome"})
	}
	if explanation == "" {
		return ActionApproval{}, invalid("An operator explanation is required", map[string]string{"explanation": "Required"})
	}
	if utf8.RuneCountInString(explanation) > 1000 {
		return ActionApproval{}, invalid("Operator explanation must be 1000 characters or fewer", map[string]string{"explanation": "Too long"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return ActionApproval{}, err
	}
	defer tx.Rollback()
	var status string
	err = tx.QueryRow(`SELECT status FROM action_approvals WHERE id=?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return ActionApproval{}, notFound("approval", id)
	}
	if err != nil {
		return ActionApproval{}, err
	}
	if status != "executing" {
		return ActionApproval{}, appErr(409, "APPROVAL_NOT_RECONCILABLE", "Only interrupted requests in executing state can be reconciled")
	}
	reconciledAt := nowISO()
	res, err := tx.Exec(`INSERT INTO action_approval_reconciliations(approval_id,outcome,explanation,reconciled_at,operator_origin)
		VALUES(?,?,?,?,?)`, id, outcome, explanation, reconciledAt, "jobcard-app")
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "constraint") {
			return ActionApproval{}, appErr(409, "APPROVAL_ALREADY_RECONCILED", "This request has already been reconciled")
		}
		return ActionApproval{}, err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return ActionApproval{}, appErr(409, "APPROVAL_ALREADY_RECONCILED", "This request has already been reconciled")
	}
	if _, err := tx.Exec(`INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)`,
		reconciledAt, "app", "action_approval_reconciled", id, "outcome="+outcome); err != nil {
		return ActionApproval{}, err
	}
	if err := tx.Commit(); err != nil {
		return ActionApproval{}, err
	}
	return s.GetActionApproval(id)
}

func insertApprovalAudit(tx *sql.Tx, source, action, target, detail string) error {
	_, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)",
		nowISO(), source, action, target, detail)
	return err
}

// ClaimActionApproval atomically validates the reviewed record snapshot and consumes the approval once.
func (s *Service) ClaimActionApproval(id string) (ActionApproval, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return ActionApproval{}, err
	}
	defer tx.Rollback()
	var action, targetID, payload, storedHash, status, expires string
	err = tx.QueryRow("SELECT action,target_id,payload,target_hash,status,expires_at FROM action_approvals WHERE id=?", id).Scan(&action, &targetID, &payload, &storedHash, &status, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return ActionApproval{}, notFound("approval", id)
	}
	if err != nil {
		return ActionApproval{}, err
	}
	now := nowISO()
	if status == "approved" && expires <= now {
		if _, err := tx.Exec("UPDATE action_approvals SET status='expired' WHERE id=? AND status='approved'", id); err != nil {
			return ActionApproval{}, err
		}
		if err := insertApprovalAudit(tx, "mcp", "action_approval_expired", id, "approved request expired before execution"); err != nil {
			return ActionApproval{}, err
		}
		if err := tx.Commit(); err != nil {
			return ActionApproval{}, err
		}
		return ActionApproval{}, appErr(409, "APPROVAL_EXPIRED", "This approved request has expired. Create a new request and ask the user to review it again.")
	}
	if status != "approved" {
		return ActionApproval{}, appErr(409, "APPROVAL_NOT_EXECUTABLE", "The request is not approved or has already been consumed")
	}
	actualHash, _, hashErr := s.approvalFingerprint(tx, action, targetID, json.RawMessage(payload))
	if hashErr != nil || actualHash != storedHash {
		if _, err := tx.Exec("UPDATE action_approvals SET status='failed',executed_at=?,result='target changed after approval' WHERE id=? AND status='approved'", now, id); err != nil {
			return ActionApproval{}, err
		}
		if err := insertApprovalAudit(tx, "mcp", "action_approval_failed", id, "target changed after approval"); err != nil {
			return ActionApproval{}, err
		}
		if err := tx.Commit(); err != nil {
			return ActionApproval{}, err
		}
		return ActionApproval{}, appErr(409, "APPROVAL_TARGET_CHANGED", "The record changed after approval. Create a new request and review it again.")
	}
	res, err := tx.Exec("UPDATE action_approvals SET status='executing' WHERE id=? AND status='approved' AND expires_at > ?", id, now)
	if err != nil {
		return ActionApproval{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ActionApproval{}, err
	}
	if n != 1 {
		return ActionApproval{}, appErr(409, "APPROVAL_NOT_EXECUTABLE", "The approval was already consumed")
	}
	if err := insertApprovalAudit(tx, "mcp", "action_approval_claimed", id, "approved request consumed"); err != nil {
		return ActionApproval{}, err
	}
	if err := tx.Commit(); err != nil {
		return ActionApproval{}, err
	}
	return s.GetActionApproval(id)
}

// FinishActionApproval records a safe outcome. 'executing' requests are never replayed after a crash.
func (s *Service) FinishActionApproval(id string, success bool, safeResult string) error {
	status := "failed"
	if success {
		status = "executed"
	}
	if len(safeResult) > 500 {
		safeResult = safeResult[:500]
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE action_approvals SET status=?,executed_at=?,result=? WHERE id=? AND status='executing'", status, nowISO(), safeResult, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("approval %s is not in executing state", id)
	}
	if err := insertApprovalAudit(tx, "mcp", "action_approval_"+status, id, "execution recorded"); err != nil {
		return err
	}
	return tx.Commit()
}

// ListRecentActionApprovals exposes decided and in-flight requests for crash reconciliation.
// Pending requests remain in the actionable queue and are intentionally excluded here.
func (s *Service) ListRecentActionApprovals(limit int) ([]ActionApproval, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := expireActionApprovals(tx, "approved", nowISO()); err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT id,action,target_id,summary,payload,target_snapshot,status,created_at,expires_at,decided_at
		FROM action_approvals WHERE status <> 'pending' ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	out := []ActionApproval{}
	for rows.Next() {
		var a ActionApproval
		var payload, snapshot string
		var decided sql.NullString
		if err := rows.Scan(&a.ID, &a.Action, &a.TargetID, &a.Summary, &payload, &snapshot, &a.Status, &a.CreatedAt, &a.ExpiresAt, &decided); err != nil {
			rows.Close()
			return nil, err
		}
		a.Payload = json.RawMessage(payload)
		a.TargetSnapshot = json.RawMessage(snapshot)
		if decided.Valid {
			a.DecidedAt = &decided.String
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	for i := range out {
		reconciliation, err := s.getActionApprovalReconciliation(out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Reconciliation = reconciliation
	}
	return out, nil
}
