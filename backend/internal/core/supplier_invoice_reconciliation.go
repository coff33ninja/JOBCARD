package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
)

type SupplierInvoiceReconciliationLineInput struct {
	PurchaseLineID string `json:"purchaseLineId"`
	Description    string `json:"description"`
	Quantity       int    `json:"quantity"`
	SubtotalCents  int64  `json:"subtotalCents"`
	TaxCents       int64  `json:"taxCents"`
}

type SupplierInvoiceReconciliationLine struct {
	ID                       string `json:"id"`
	PurchaseLineID           string `json:"purchaseLineId"`
	Description              string `json:"description"`
	Quantity                 int    `json:"quantity"`
	SubtotalCents            int64  `json:"subtotalCents"`
	TaxCents                 int64  `json:"taxCents"`
	OrderedQuantity          int    `json:"orderedQuantity"`
	ReceivedQuantity         int    `json:"receivedQuantity"`
	PreviouslyBilledQuantity int    `json:"previouslyBilledQuantity"`
	PurchaseUnitCostCents    int64  `json:"purchaseUnitCostCents"`
	UnitPriceVarianceCents   int64  `json:"unitPriceVarianceCents"`
	NotYetReceivedQuantity   int    `json:"notYetReceivedQuantity"`
}

type SupplierInvoiceReconciliation struct {
	ID                string                              `json:"id"`
	SupplierInvoiceID string                              `json:"supplierInvoiceId"`
	ReconciledAt      string                              `json:"reconciledAt"`
	Lines             []SupplierInvoiceReconciliationLine `json:"lines"`
}

type SupplierInvoiceReconciliationInput struct {
	Lines []SupplierInvoiceReconciliationLineInput `json:"lines"`
}

func (s *Service) ReconcileSupplierInvoice(id string, input SupplierInvoiceReconciliationInput) (SupplierInvoiceReconciliation, error) {
	for i := range input.Lines {
		input.Lines[i].PurchaseLineID = strings.TrimSpace(input.Lines[i].PurchaseLineID)
		input.Lines[i].Description = strings.TrimSpace(input.Lines[i].Description)
	}
	if len(input.Lines) == 0 || len(input.Lines) > 100 {
		return SupplierInvoiceReconciliation{}, invalid("Add between 1 and 100 invoice lines", map[string]string{"lines": "Required (maximum 100)"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return SupplierInvoiceReconciliation{}, err
	}
	defer tx.Rollback()

	var supplierID, purchaseID, status string
	var invoiceSubtotal, invoiceTax int64
	err = tx.QueryRow("SELECT supplier_id,purchase_id,status,subtotal_cents,tax_cents FROM supplier_invoices WHERE id=?", id).Scan(&supplierID, &purchaseID, &status, &invoiceSubtotal, &invoiceTax)
	if errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoiceReconciliation{}, notFound("Supplier invoice", id)
	}
	if err != nil {
		return SupplierInvoiceReconciliation{}, err
	}
	if status == "voided" {
		return SupplierInvoiceReconciliation{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_VOIDED", "A voided supplier invoice cannot be reconciled")
	}
	var existing string
	err = tx.QueryRow("SELECT id FROM supplier_invoice_reconciliations WHERE supplier_invoice_id=?", id).Scan(&existing)
	if err == nil {
		value, loadErr := getSupplierInvoiceReconciliation(tx, id)
		if loadErr != nil {
			return SupplierInvoiceReconciliation{}, loadErr
		}
		if sameSupplierInvoiceReconciliationInput(value, input) {
			if commitErr := tx.Commit(); commitErr != nil {
				return SupplierInvoiceReconciliation{}, commitErr
			}
			return value, nil
		}
		return SupplierInvoiceReconciliation{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_ALREADY_RECONCILED", "This supplier invoice already has a different immutable line reconciliation")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SupplierInvoiceReconciliation{}, err
	}

	seen := map[string]bool{}
	var subtotal, tax int64
	type prepared struct {
		input                       SupplierInvoiceReconciliationLineInput
		ordered, received, previous int
		cost                        int64
		description                 string
	}
	preparedLines := make([]prepared, 0, len(input.Lines))
	for i, line := range input.Lines {
		if line.PurchaseLineID == "" || line.Description == "" || len(line.Description) > 200 || line.Quantity < 1 || line.Quantity > 1000000 || line.SubtotalCents < 0 || line.TaxCents < 0 || line.SubtotalCents > math.MaxInt64-line.TaxCents {
			return SupplierInvoiceReconciliation{}, invalid("Invalid supplier invoice line", map[string]string{fmt.Sprintf("lines.%d", i): "Purchase line, description, positive quantity and non-negative amounts are required"})
		}
		if seen[line.PurchaseLineID] {
			return SupplierInvoiceReconciliation{}, invalid("A purchase line may appear only once per invoice", map[string]string{fmt.Sprintf("lines.%d.purchaseLineId", i): "Duplicate purchase line"})
		}
		seen[line.PurchaseLineID] = true
		if subtotal > math.MaxInt64-line.SubtotalCents || tax > math.MaxInt64-line.TaxCents {
			return SupplierInvoiceReconciliation{}, invalid("Invoice line totals exceed supported range", map[string]string{"lines": "Total is too large"})
		}
		subtotal += line.SubtotalCents
		tax += line.TaxCents
		var p prepared
		p.input = line
		err = tx.QueryRow(`SELECT pl.quantity_ordered,pl.quantity_received,pl.unit_cost_cents,pl.description,
			COALESCE((SELECT SUM(srl.quantity) FROM supplier_invoice_reconciliation_lines srl
			 JOIN supplier_invoice_reconciliations sir ON sir.id=srl.reconciliation_id
			 WHERE srl.purchase_line_id=pl.id),0)
			FROM purchase_lines pl WHERE pl.id=? AND pl.purchase_id=?`, line.PurchaseLineID, purchaseID).Scan(&p.ordered, &p.received, &p.cost, &p.description, &p.previous)
		if errors.Is(err, sql.ErrNoRows) {
			return SupplierInvoiceReconciliation{}, notFound("Purchase line", line.PurchaseLineID)
		}
		if err != nil {
			return SupplierInvoiceReconciliation{}, err
		}
		if line.Quantity > p.ordered-p.previous {
			return SupplierInvoiceReconciliation{}, appErr(http.StatusConflict, "SUPPLIER_INVOICE_QUANTITY_EXCEEDED", "Billed quantity exceeds the purchase order quantity remaining after earlier supplier invoices")
		}
		preparedLines = append(preparedLines, p)
	}
	if subtotal != invoiceSubtotal || tax != invoiceTax {
		return SupplierInvoiceReconciliation{}, invalid("Invoice lines must reconcile exactly to the supplier invoice header", map[string]string{
			"subtotalCents": fmt.Sprintf("Line subtotal is %d cents; invoice header is %d cents", subtotal, invoiceSubtotal),
			"taxCents":      fmt.Sprintf("Line tax is %d cents; invoice header is %d cents", tax, invoiceTax),
		})
	}
	now := nowISO()
	reconciliationID := newID("sinv-reconciliation")
	if _, err = tx.Exec("INSERT INTO supplier_invoice_reconciliations(id,supplier_invoice_id,reconciled_at) VALUES(?,?,?)", reconciliationID, id, now); err != nil {
		return SupplierInvoiceReconciliation{}, err
	}
	value := SupplierInvoiceReconciliation{ID: reconciliationID, SupplierInvoiceID: id, ReconciledAt: now, Lines: make([]SupplierInvoiceReconciliationLine, 0, len(preparedLines))}
	for _, p := range preparedLines {
		line := p.input
		if p.cost > 0 && int64(line.Quantity) > math.MaxInt64/p.cost {
			return SupplierInvoiceReconciliation{}, invalid("Purchase line comparison exceeds supported range", map[string]string{"lines": "Comparison is too large"})
		}
		variance := line.SubtotalCents - p.cost*int64(line.Quantity)
		result := SupplierInvoiceReconciliationLine{ID: newID("sinv-reconciliation-line"), PurchaseLineID: line.PurchaseLineID, Description: line.Description, Quantity: line.Quantity, SubtotalCents: line.SubtotalCents, TaxCents: line.TaxCents, OrderedQuantity: p.ordered, ReceivedQuantity: p.received, PreviouslyBilledQuantity: p.previous, PurchaseUnitCostCents: p.cost, UnitPriceVarianceCents: variance}
		previousUnreceived := p.previous - p.received
		if previousUnreceived < 0 {
			previousUnreceived = 0
		}
		currentUnreceived := p.previous + line.Quantity - p.received
		if currentUnreceived < 0 {
			currentUnreceived = 0
		}
		result.NotYetReceivedQuantity = currentUnreceived - previousUnreceived
		if _, err = tx.Exec(`INSERT INTO supplier_invoice_reconciliation_lines(id,reconciliation_id,purchase_line_id,description,quantity,ordered_quantity,received_quantity,subtotal_cents,tax_cents,previous_billed_quantity,purchase_unit_cost_cents,unit_price_variance_cents,not_yet_received_quantity) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, result.ID, reconciliationID, line.PurchaseLineID, line.Description, line.Quantity, p.ordered, p.received, line.SubtotalCents, line.TaxCents, p.previous, p.cost, result.UnitPriceVarianceCents, result.NotYetReceivedQuantity); err != nil {
			return SupplierInvoiceReconciliation{}, err
		}
		value.Lines = append(value.Lines, result)
	}
	detail, _ := json.Marshal(map[string]any{"invoiceId": id, "lineCount": len(value.Lines), "subtotalCents": subtotal, "taxCents": tax})
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_invoice_reconciled", id, string(detail)); err != nil {
		return SupplierInvoiceReconciliation{}, err
	}
	if err = tx.Commit(); err != nil {
		return SupplierInvoiceReconciliation{}, err
	}
	return value, nil
}

func (s *Service) GetSupplierInvoiceReconciliation(id string) (SupplierInvoiceReconciliation, error) {
	return getSupplierInvoiceReconciliation(s.DB, id)
}

func getSupplierInvoiceReconciliation(q queryer, id string) (SupplierInvoiceReconciliation, error) {
	var value SupplierInvoiceReconciliation
	err := q.QueryRow("SELECT id,supplier_invoice_id,reconciled_at FROM supplier_invoice_reconciliations WHERE supplier_invoice_id=?", id).Scan(&value.ID, &value.SupplierInvoiceID, &value.ReconciledAt)
	if errors.Is(err, sql.ErrNoRows) {
		return value, notFound("Supplier invoice reconciliation", id)
	}
	if err != nil {
		return value, err
	}
	rows, err := q.Query(`SELECT id,purchase_line_id,description,quantity,subtotal_cents,tax_cents,
		ordered_quantity,received_quantity,previous_billed_quantity,
		purchase_unit_cost_cents,unit_price_variance_cents,not_yet_received_quantity
		FROM supplier_invoice_reconciliation_lines WHERE reconciliation_id=? ORDER BY rowid`, value.ID)
	if err != nil {
		return value, err
	}
	defer rows.Close()
	value.Lines = make([]SupplierInvoiceReconciliationLine, 0)
	for rows.Next() {
		var line SupplierInvoiceReconciliationLine
		if err := rows.Scan(&line.ID, &line.PurchaseLineID, &line.Description, &line.Quantity, &line.SubtotalCents, &line.TaxCents, &line.OrderedQuantity, &line.ReceivedQuantity, &line.PreviouslyBilledQuantity, &line.PurchaseUnitCostCents, &line.UnitPriceVarianceCents, &line.NotYetReceivedQuantity); err != nil {
			return value, err
		}
		value.Lines = append(value.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return value, err
	}
	return value, nil
}

func sameSupplierInvoiceReconciliationInput(value SupplierInvoiceReconciliation, input SupplierInvoiceReconciliationInput) bool {
	if len(value.Lines) != len(input.Lines) {
		return false
	}
	seen := make(map[string]bool, len(input.Lines))
	existing := make(map[string]SupplierInvoiceReconciliationLine, len(value.Lines))
	for _, line := range value.Lines {
		existing[line.PurchaseLineID] = line
	}
	for _, line := range input.Lines {
		if seen[line.PurchaseLineID] {
			return false
		}
		seen[line.PurchaseLineID] = true
		stored, ok := existing[line.PurchaseLineID]
		if !ok || stored.Description != line.Description || stored.Quantity != line.Quantity || stored.SubtotalCents != line.SubtotalCents || stored.TaxCents != line.TaxCents {
			return false
		}
	}
	return true
}
