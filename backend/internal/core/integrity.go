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
		{"DOCUMENT_MONEY_INVALID", "documents", "document monetary amounts must not be negative", "SELECT id FROM documents WHERE tax_cents<0 OR subtotal_cents<0 OR total_cents<0 OR (deposit_cents IS NOT NULL AND deposit_cents<0)"},
		{"JOB_CARD_LINK_INVALID", "documents", "jobCardId must reference a jobcard belonging to the same client and cannot be set on a jobcard", "SELECT d.id FROM documents d LEFT JOIN documents linked ON linked.id=d.job_card_id WHERE d.job_card_id IS NOT NULL AND (d.type='jobcard' OR linked.id IS NULL OR linked.type<>'jobcard' OR linked.client_id<>d.client_id)"},
		{"QUOTATION_LINK_INVALID", "documents", "quotationId must be on an invoice and reference a quotation belonging to the same client", "SELECT d.id FROM documents d LEFT JOIN documents linked ON linked.id=d.quotation_id WHERE d.quotation_id IS NOT NULL AND (d.type<>'invoice' OR linked.id IS NULL OR linked.type<>'quotation' OR linked.client_id<>d.client_id)"},
		{"QUOTATION_CONVERSION_DUPLICATE", "documents", "more than one invoice is linked to the same source quotation", "SELECT d.id FROM documents d JOIN (SELECT quotation_id FROM documents WHERE type='invoice' AND quotation_id IS NOT NULL GROUP BY quotation_id HAVING COUNT(*)>1) duplicate ON duplicate.quotation_id=d.quotation_id WHERE d.type='invoice'"},
		{"REVISION_LINK_INVALID", "documents", "revisionOfQuotationId must reference a quotation belonging to the same client", "SELECT d.id FROM documents d LEFT JOIN documents linked ON linked.id=d.revision_of_quotation_id WHERE d.revision_of_quotation_id IS NOT NULL AND (d.type<>'quotation' OR linked.id IS NULL OR linked.type<>'quotation' OR linked.client_id<>d.client_id)"},
		{"PAYMENT_DOCUMENT_TYPE_INVALID", "payments", "payment must belong to an invoice", "SELECT p.id FROM payments p JOIN documents d ON d.id=p.document_id WHERE d.type<>'invoice'"},
		{"STOCK_INVOICE_LINK_INVALID", "stock_invoice_links", "stock invoice link must reference an invoice belonging to the mapped client", "SELECT l.client_id FROM stock_invoice_links l LEFT JOIN documents d ON d.id=l.invoice_id WHERE d.id IS NULL OR d.type<>'invoice' OR d.client_id<>l.client_id"},
		{"STOCK_ALLOCATION_INVOICE_INVALID", "stock_allocations", "allocation invoice must be an invoice belonging to the allocated client", "SELECT a.id FROM stock_allocations a LEFT JOIN documents d ON d.id=a.invoice_id WHERE a.invoice_id IS NOT NULL AND (d.id IS NULL OR d.type<>'invoice' OR d.client_id<>a.client_id)"},
		{"STOCK_ALLOCATION_EXCEEDS_INTAKE", "stock_items", "allocated quantity or courier cost exceeds the received stock allocation", "SELECT i.id FROM stock_items i LEFT JOIN (SELECT item_id,SUM(quantity) AS quantity,SUM(courier_cost_cents) AS courier FROM stock_allocations GROUP BY item_id) a ON a.item_id=i.id WHERE COALESCE(a.quantity,0)>i.quantity_received OR COALESCE(a.courier,0)>i.courier_allocated_cents"},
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
