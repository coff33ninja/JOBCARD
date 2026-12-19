package core

import (
	"database/sql"
	"fmt"
	"sort"
	"time"
)

// IntegrityFinding identifies a legacy or manually introduced relationship
// problem. It intentionally contains identifiers and rule descriptions only,
// never client names, contact details, payment references, or private notes.
type IntegrityFinding struct {
	Code     string `json:"code"`
	Table    string `json:"table"`
	RecordID string `json:"recordId"`
	Detail   string `json:"detail"`
}

type IntegrityReport struct {
	CheckedAt time.Time          `json:"checkedAt"`
	Findings  []IntegrityFinding `json:"findings"`
}

// InspectIntegrity is read-only. It checks SQLite foreign keys and the
// cross-record business relationships that cannot currently be expressed as
// SQLite foreign-key constraints.
func (s *Service) InspectIntegrity() (IntegrityReport, error) {
	report := IntegrityReport{CheckedAt: time.Now().UTC(), Findings: []IntegrityFinding{}}
	rows, err := s.DB.Query("PRAGMA foreign_key_check")
	if err != nil {
		return report, fmt.Errorf("check SQLite foreign keys: %w", err)
	}
	for rows.Next() {
		var table, parent string
		var rowID sql.NullInt64
		var constraint int
		if err := rows.Scan(&table, &rowID, &parent, &constraint); err != nil {
			rows.Close()
			return report, err
		}
		recordID := ""
		if rowID.Valid {
			recordID = fmt.Sprint(rowID.Int64)
		}
		report.Findings = append(report.Findings, IntegrityFinding{
			Code: "SQLITE_FOREIGN_KEY_VIOLATION", Table: table, RecordID: recordID,
			Detail: fmt.Sprintf("references a missing row in %s (constraint %d)", parent, constraint),
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return report, err
	}
	if err := rows.Close(); err != nil {
		return report, err
	}

	checks := []struct {
		code, table, detail, query string
	}{
		{"CLIENT_NAME_INVALID", "clients", "client name is blank", "SELECT id FROM clients WHERE LENGTH(TRIM(name, CHAR(9)||CHAR(10)||CHAR(11)||CHAR(12)||CHAR(13)||' '))=0"},
		{"DOCUMENT_TYPE_INVALID", "documents", "document type is not supported", "SELECT id FROM documents WHERE type NOT IN ('jobcard','quotation','invoice')"},
		{"DOCUMENT_MONEY_INVALID", "documents", "document monetary amounts must not be negative", "SELECT id FROM documents WHERE tax_cents<0 OR subtotal_cents<0 OR total_cents<0 OR (deposit_cents IS NOT NULL AND deposit_cents<0) OR document_discount_cents<0 OR discount_cents<0"},
		{"DOCUMENT_DISCOUNT_INVALID", "documents", "document discount basis points and cents must be valid and no greater than the gross subtotal", "SELECT id FROM documents WHERE document_discount_basis_points NOT BETWEEN 0 AND 10000 OR document_discount_cents>discount_cents OR discount_cents>subtotal_cents"},
		{"STOCK_INTAKE_INVALID", "stock_intakes", "stock intake source or courier details are invalid", "SELECT id FROM stock_intakes WHERE source IS NULL OR source NOT IN ('purchase','on_hand') OR couriered IS NULL OR couriered NOT IN (0,1) OR courier_cost_cents IS NULL OR courier_cost_cents<0 OR (source='purchase' AND (supplier IS NULL OR TRIM(supplier)='')) OR (source='on_hand' AND (couriered<>0 OR courier_cost_cents<>0)) OR (couriered=0 AND courier_cost_cents<>0)"},
		{"STOCK_ITEM_INVALID", "stock_items", "stock item description, quantity, cost, markup or courier allocation is invalid", "SELECT id FROM stock_items WHERE description IS NULL OR TRIM(description)='' OR quantity_received IS NULL OR quantity_received<1 OR unit_cost_cents IS NULL OR unit_cost_cents<=0 OR markup_percent IS NULL OR markup_percent NOT BETWEEN 8 AND 10 OR courier_allocated_cents IS NULL OR courier_allocated_cents<0"},
		{"SERVICE_CATEGORY_INVALID", "service_categories", "service category key or label is blank", "SELECT key FROM service_categories WHERE key IS NULL OR TRIM(key)='' OR label IS NULL OR TRIM(label)=''"},
		{"SERVICE_INVALID", "services", "service catalogue record contains invalid fields", "SELECT id FROM services WHERE code IS NULL OR TRIM(code)='' OR name IS NULL OR TRIM(name)='' OR category IS NULL OR NOT EXISTS (SELECT 1 FROM service_categories c WHERE c.key=services.category) OR delivery_mode IS NULL OR delivery_mode NOT IN ('remote','onsite','workshop','hybrid') OR price_basis IS NULL OR price_basis NOT IN ('fixed','from','custom','per_unit') OR price_unit IS NULL OR price_unit NOT IN ('service','hour','device_month','visit','pc') OR (price_cents IS NOT NULL AND price_cents<0) OR (price_basis='custom' AND price_cents IS NOT NULL) OR (price_basis<>'custom' AND price_cents IS NULL) OR quote_required IS NULL OR quote_required NOT IN (0,1) OR booking_action IS NULL OR booking_action NOT IN ('book','quote') OR active IS NULL OR active NOT IN (0,1)"},
		{"SERVICE_PRICE_HISTORY_INVALID", "service_price_history", "service price history record contains invalid pricing", "SELECT id FROM service_price_history WHERE price_basis IS NULL OR price_basis NOT IN ('fixed','from','custom','per_unit') OR (price_cents IS NOT NULL AND price_cents<0) OR (price_basis='custom' AND price_cents IS NOT NULL) OR (price_basis<>'custom' AND price_cents IS NULL)"},
		{"AUDIT_LOG_INVALID", "audit_log", "audit log timestamp, source or action is blank", "SELECT CAST(id AS TEXT) FROM audit_log WHERE ts IS NULL OR TRIM(ts)='' OR source IS NULL OR TRIM(source)='' OR action IS NULL OR TRIM(action)=''"},
		{"DOCUMENT_REVISION_INVALID", "document_revisions", "document revision snapshot fields are blank", "SELECT id FROM document_revisions WHERE id IS NULL OR TRIM(id)='' OR document_id IS NULL OR TRIM(document_id)='' OR recorded_at IS NULL OR TRIM(recorded_at)='' OR snapshot IS NULL OR TRIM(snapshot)=''"},
		{"ACTION_APPROVAL_INVALID", "action_approvals", "action approval request contains invalid fields or status", "SELECT id FROM action_approvals WHERE action IS NULL OR action NOT IN ('allocate_stock','create_stock_intake','archive_draft','restore_draft','delete_draft','update_quotation_revision','issue_document','add_payment','reverse_payment','cancel_document','convert_quotation') OR target_id IS NULL OR TRIM(target_id)='' OR summary IS NULL OR TRIM(summary)='' OR payload IS NULL OR TRIM(payload)='' OR target_hash IS NULL OR LENGTH(target_hash)<>64 OR target_snapshot IS NULL OR TRIM(target_snapshot)='' OR status IS NULL OR status NOT IN ('pending','approved','rejected','executing','executed','failed','expired') OR created_at IS NULL OR TRIM(created_at)='' OR expires_at IS NULL OR TRIM(expires_at)=''"},
		{"ACTION_APPROVAL_RECONCILIATION_INVALID", "action_approval_reconciliations", "approval reconciliation record contains invalid fields", "SELECT approval_id FROM action_approval_reconciliations WHERE outcome IS NULL OR outcome NOT IN ('confirmed_executed','confirmed_not_executed') OR explanation IS NULL OR TRIM(explanation)='' OR reconciled_at IS NULL OR TRIM(reconciled_at)='' OR operator_origin IS NULL OR TRIM(operator_origin)=''"},
		{"DOCUMENT_IDEMPOTENCY_INVALID", "document_creation_idempotency", "document creation retry record contains blank fields", "SELECT idempotency_key FROM document_creation_idempotency WHERE idempotency_key IS NULL OR TRIM(idempotency_key)='' OR request_fingerprint IS NULL OR TRIM(request_fingerprint)='' OR document_id IS NULL OR TRIM(document_id)='' OR created_at IS NULL OR TRIM(created_at)=''"},
		{"CLIENT_IDEMPOTENCY_INVALID", "client_creation_idempotency", "client creation retry record contains blank fields", "SELECT idempotency_key FROM client_creation_idempotency WHERE idempotency_key IS NULL OR TRIM(idempotency_key)='' OR request_fingerprint IS NULL OR TRIM(request_fingerprint)='' OR client_id IS NULL OR TRIM(client_id)='' OR created_at IS NULL OR TRIM(created_at)=''"},
		{"QUOTATION_REVISION_IDEMPOTENCY_INVALID", "quotation_revision_idempotency", "quotation revision retry record contains blank fields", "SELECT idempotency_key FROM quotation_revision_idempotency WHERE idempotency_key IS NULL OR TRIM(idempotency_key)='' OR request_fingerprint IS NULL OR TRIM(request_fingerprint)='' OR document_id IS NULL OR TRIM(document_id)='' OR result_snapshot IS NULL OR TRIM(result_snapshot)='' OR created_at IS NULL OR TRIM(created_at)=''"},
		{"CONTRACT_IDEMPOTENCY_INVALID", "contract_creation_idempotency", "contract creation retry record contains blank fields", "SELECT idempotency_key FROM contract_creation_idempotency WHERE idempotency_key IS NULL OR LENGTH(TRIM(idempotency_key))=0 OR request_fingerprint IS NULL OR LENGTH(TRIM(request_fingerprint))=0 OR contract_id IS NULL OR LENGTH(TRIM(contract_id))=0 OR created_at IS NULL OR LENGTH(TRIM(created_at))=0"},
		{"APPEND_OPERATION_IDEMPOTENCY_INVALID", "append_operation_idempotency", "append operation retry record contains invalid fields", "SELECT operation||':'||idempotency_key FROM append_operation_idempotency WHERE operation NOT IN ('purchase_line_add','document_services_add') OR idempotency_key IS NULL OR LENGTH(TRIM(idempotency_key))<8 OR LENGTH(idempotency_key)>128 OR request_fingerprint IS NULL OR LENGTH(request_fingerprint)<>64 OR resource_id IS NULL OR TRIM(resource_id)='' OR created_at IS NULL OR TRIM(created_at)=''"},
		{"SETTINGS_JSON_INVALID", "settings", "settings record contains invalid JSON", "SELECT CAST(id AS TEXT) FROM settings WHERE id<>1 OR json_valid(json)=0"},
		{"SCHEMA_MIGRATION_LEDGER_INVALID", "schema_migrations", "schema migration ledger contains invalid or non-contiguous entries", "SELECT CAST(version AS TEXT) FROM schema_migrations WHERE version<1 OR name IS NULL OR TRIM(name)='' OR applied_at IS NULL OR TRIM(applied_at)='' OR version<>(SELECT COUNT(*) FROM schema_migrations m WHERE m.version<=schema_migrations.version)"},
		{"JOB_CARD_LINK_INVALID", "documents", "jobCardId must reference a jobcard belonging to the same client and cannot be set on a jobcard", "SELECT d.id FROM documents d LEFT JOIN documents linked ON linked.id=d.job_card_id WHERE d.job_card_id IS NOT NULL AND (d.type='jobcard' OR linked.id IS NULL OR linked.type<>'jobcard' OR linked.client_id<>d.client_id)"},
		{"QUOTATION_LINK_INVALID", "documents", "quotationId must be on an invoice and reference a quotation belonging to the same client", "SELECT d.id FROM documents d LEFT JOIN documents linked ON linked.id=d.quotation_id WHERE d.quotation_id IS NOT NULL AND (d.type<>'invoice' OR linked.id IS NULL OR linked.type<>'quotation' OR linked.client_id<>d.client_id)"},
		{"QUOTATION_CONVERSION_DUPLICATE", "documents", "more than one invoice is linked to the same source quotation", "SELECT d.id FROM documents d JOIN (SELECT quotation_id FROM documents WHERE type='invoice' AND quotation_id IS NOT NULL GROUP BY quotation_id HAVING COUNT(*)>1) duplicate ON duplicate.quotation_id=d.quotation_id WHERE d.type='invoice'"},
		{"REVISION_LINK_INVALID", "documents", "revisionOfQuotationId must reference a quotation belonging to the same client", "SELECT d.id FROM documents d LEFT JOIN documents linked ON linked.id=d.revision_of_quotation_id WHERE d.revision_of_quotation_id IS NOT NULL AND (d.type<>'quotation' OR linked.id IS NULL OR linked.type<>'quotation' OR linked.client_id<>d.client_id)"},
		{"PAYMENT_DOCUMENT_TYPE_INVALID", "payments", "payment must belong to an invoice", "SELECT p.id FROM payments p JOIN documents d ON d.id=p.document_id WHERE d.type<>'invoice'"},
		{"PAYMENT_REVERSAL_INVALID", "payment_reversals", "refund must reference its original payment and invoice, be dated after payment, and stay within the original payment amount", "SELECT r.id FROM payment_reversals r LEFT JOIN payments p ON p.id=r.payment_id LEFT JOIN documents d ON d.id=r.document_id WHERE p.id IS NULL OR d.id IS NULL OR d.type<>'invoice' OR p.document_id<>r.document_id OR r.amount_cents<=0 OR TRIM(r.reason)='' OR date(r.date) IS NULL OR date(r.date)<date(p.date) OR (SELECT COALESCE(SUM(x.amount_cents),0) FROM payment_reversals x WHERE x.payment_id=r.payment_id)>p.amount_cents"},
		{"STOCK_INVOICE_LINK_INVALID", "stock_invoice_links", "stock invoice link must reference an invoice belonging to the mapped client", "SELECT l.client_id FROM stock_invoice_links l LEFT JOIN documents d ON d.id=l.invoice_id WHERE d.id IS NULL OR d.type<>'invoice' OR d.client_id<>l.client_id"},
		{"STOCK_ALLOCATION_INVOICE_INVALID", "stock_allocations", "allocation invoice must be an invoice belonging to the allocated client", "SELECT a.id FROM stock_allocations a LEFT JOIN documents d ON d.id=a.invoice_id WHERE a.invoice_id IS NOT NULL AND (d.id IS NULL OR d.type<>'invoice' OR d.client_id<>a.client_id)"},
		{"STOCK_ALLOCATION_EXCEEDS_INTAKE", "stock_items", "allocated quantity or courier cost exceeds the received stock allocation", "SELECT i.id FROM stock_items i LEFT JOIN (SELECT a.item_id,SUM(a.quantity) AS quantity,SUM(a.courier_cost_cents) AS courier FROM stock_allocations a WHERE NOT EXISTS (SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id) GROUP BY a.item_id) a ON a.item_id=i.id WHERE COALESCE(a.quantity,0)>i.quantity_received OR COALESCE(a.courier,0)>i.courier_allocated_cents"},
	}
	for _, check := range checks {
		rows, err := s.DB.Query(check.query)
		if err != nil {
			return report, fmt.Errorf("inspect %s: %w", check.code, err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return report, err
			}
			report.Findings = append(report.Findings, IntegrityFinding{
				Code: check.code, Table: check.table, RecordID: id, Detail: check.detail,
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return report, err
		}
		if err := rows.Close(); err != nil {
			return report, err
		}
	}
	sort.Slice(report.Findings, func(i, j int) bool {
		a, b := report.Findings[i], report.Findings[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Table != b.Table {
			return a.Table < b.Table
		}
		return a.RecordID < b.RecordID
	})
	return report, nil
}
