package core

import (
	crand "crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const approvalLifetime = 15 * time.Minute

// ActionApproval is a consequential MCP action awaiting a decision in the JobCard UI.
// Payload is the immutable set of parameters that the user reviews before approval.
type ActionApproval struct {
	ID             string          `json:"id"`
	Action         string          `json:"action"`
	TargetID       string          `json:"targetId"`
	Summary        string          `json:"summary"`
	Payload        json.RawMessage `json:"payload"`
	TargetSnapshot json.RawMessage `json:"targetSnapshot"`
	Status         string          `json:"status"`
	CreatedAt      string          `json:"createdAt"`
	ExpiresAt      string          `json:"expiresAt"`
	DecidedAt      *string         `json:"decidedAt,omitempty"`
}

var approvalActions = map[string]bool{
	"allocate_stock": true, "create_stock_intake": true, "archive_draft": true, "restore_draft": true,
	"delete_draft": true, "update_quotation_revision": true, "issue_document": true,
	"add_payment": true, "cancel_document": true, "convert_quotation": true,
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
func ensureActionApprovalColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(action_approvals)`)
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
		if _, err := db.Exec(`ALTER TABLE action_approvals ADD COLUMN target_hash TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if !found["target_snapshot"] {
		if _, err := db.Exec(`ALTER TABLE action_approvals ADD COLUMN target_snapshot TEXT NOT NULL DEFAULT '{}'`); err != nil {
			return err
		}
	}
	return nil
}

// CreateActionApproval stores a frozen action request. It cannot be approved by the MCP caller.
func (s *Service) CreateActionApproval(action, targetID, summary string, payload json.RawMessage) (ActionApproval, error) {
	action, targetID, summary = strings.TrimSpace(action), strings.TrimSpace(targetID), strings.TrimSpace(summary)
	if !approvalActions[action] || targetID == "" || summary == "" || len(summary) > 500 || len(payload) == 0 || !json.Valid(payload) {
		return ActionApproval{}, invalid("A supported action, target, summary and valid payload are required", nil)
	}
	if action == "create_stock_intake" && targetID != "inventory" {
		return ActionApproval{}, invalid("Stock intake approvals must target the inventory register", nil)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return ActionApproval{}, err
	}
	defer tx.Rollback()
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
	_, err = tx.Exec(`INSERT INTO action_approvals(id,action,target_id,summary,payload,target_hash,target_snapshot,status,created_at,expires_at)
		VALUES(?,?,?,?,?,?,?,'pending',?,?)`, a.ID, a.Action, a.TargetID, a.Summary, string(a.Payload), fingerprint, string(a.TargetSnapshot), a.CreatedAt, a.ExpiresAt)
	if err != nil {
		return ActionApproval{}, err
	}
	if err := tx.Commit(); err != nil {
		return ActionApproval{}, err
	}
	s.Audit("mcp", "request_action_approval", a.TargetID, a.Action)
	return a, nil
}

// ListPendingActionApprovals returns only requests that are still actionable.
func (s *Service) ListPendingActionApprovals() ([]ActionApproval, error) {
	now := nowISO()
	if _, err := s.DB.Exec(`UPDATE action_approvals SET status='expired' WHERE status='pending' AND expires_at <= ?`, now); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT id,action,target_id,summary,payload,target_snapshot,status,created_at,expires_at,decided_at FROM action_approvals WHERE status='pending' ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ActionApproval{}
	for rows.Next() {
		var a ActionApproval
		var payload, targetSnapshot string
		var decided sql.NullString
		if err := rows.Scan(&a.ID, &a.Action, &a.TargetID, &a.Summary, &payload, &targetSnapshot, &a.Status, &a.CreatedAt, &a.ExpiresAt, &decided); err != nil {
			return nil, err
		}
		a.Payload = json.RawMessage(payload)
		a.TargetSnapshot = json.RawMessage(targetSnapshot)
		if decided.Valid {
			a.DecidedAt = &decided.String
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DecideActionApproval is called only by the secured application API.
func (s *Service) DecideActionApproval(id string, approve bool) (ActionApproval, error) {
	status := "rejected"
	if approve {
		status = "approved"
	}
	now := nowISO()
	res, err := s.DB.Exec(`UPDATE action_approvals SET status=?,decided_at=? WHERE id=? AND status='pending' AND expires_at > ?`, status, now, id, now)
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
	s.Audit("app", "action_approval_"+status, id, "human decision recorded")
	return s.GetActionApproval(id)
}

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
	return a, nil
}

// ClaimActionApproval atomically validates the reviewed record snapshot and consumes the approval once.
func (s *Service) ClaimActionApproval(id string) (ActionApproval, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return ActionApproval{}, err
	}
	defer tx.Rollback()
	var action, targetID, payload, storedHash, status, expires string
	err = tx.QueryRow(`SELECT action,target_id,payload,target_hash,status,expires_at FROM action_approvals WHERE id=?`, id).Scan(&action, &targetID, &payload, &storedHash, &status, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return ActionApproval{}, notFound("approval", id)
	}
	if err != nil {
		return ActionApproval{}, err
	}
	now := nowISO()
	if status == "approved" && expires <= now {
		if _, err := tx.Exec(`UPDATE action_approvals SET status='expired' WHERE id=? AND status='approved'`, id); err != nil {
			return ActionApproval{}, err
		}
		if err := tx.Commit(); err != nil {
			return ActionApproval{}, err
		}
		s.Audit("mcp", "action_approval_expired", id, "approved request expired before execution")
		return ActionApproval{}, appErr(409, "APPROVAL_EXPIRED", "This approved request has expired. Create a new request and ask the user to review it again.")
	}
	if status != "approved" {
		return ActionApproval{}, appErr(409, "APPROVAL_NOT_EXECUTABLE", "The request is not approved or has already been consumed")
	}
	actualHash, _, hashErr := s.approvalFingerprint(tx, action, targetID, json.RawMessage(payload))
	if hashErr != nil || actualHash != storedHash {
		if _, err := tx.Exec(`UPDATE action_approvals SET status='failed',executed_at=?,result='target changed after approval' WHERE id=? AND status='approved'`, now, id); err != nil {
			return ActionApproval{}, err
		}
		if err := tx.Commit(); err != nil {
			return ActionApproval{}, err
		}
		s.Audit("mcp", "action_approval_failed", id, "target changed after approval")
		return ActionApproval{}, appErr(409, "APPROVAL_TARGET_CHANGED", "The record changed after approval. Create a new request and review it again.")
	}
	res, err := tx.Exec(`UPDATE action_approvals SET status='executing' WHERE id=? AND status='approved' AND expires_at > ?`, id, now)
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
	if err := tx.Commit(); err != nil {
		return ActionApproval{}, err
	}
	s.Audit("mcp", "action_approval_claimed", id, "approved request consumed")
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
	res, err := s.DB.Exec(`UPDATE action_approvals SET status=?,executed_at=?,result=? WHERE id=? AND status='executing'`, status, nowISO(), safeResult, id)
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
	s.Audit("mcp", "action_approval_"+status, id, "execution recorded")
	return nil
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
	now := nowISO()
	if _, err := s.DB.Exec(`UPDATE action_approvals SET status='expired' WHERE status='approved' AND expires_at <= ?`, now); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT id,action,target_id,summary,payload,target_snapshot,status,created_at,expires_at,decided_at
		FROM action_approvals WHERE status <> 'pending' ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ActionApproval{}
	for rows.Next() {
		var a ActionApproval
		var payload, snapshot string
		var decided sql.NullString
		if err := rows.Scan(&a.ID, &a.Action, &a.TargetID, &a.Summary, &payload, &snapshot, &a.Status, &a.CreatedAt, &a.ExpiresAt, &decided); err != nil {
			return nil, err
		}
		a.Payload = json.RawMessage(payload)
		a.TargetSnapshot = json.RawMessage(snapshot)
		if decided.Valid {
			a.DecidedAt = &decided.String
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
