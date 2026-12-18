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

type PurchaseReceiptLineInput struct {
	LineID   string `json:"lineId"`
	Quantity int    `json:"quantity"`
}

type ReceivePurchaseInput struct {
	Lines []PurchaseReceiptLineInput `json:"lines"`
}

type PurchaseReceiptResult struct {
	ReceiptID  string      `json:"receiptId"`
	ReceivedAt string      `json:"receivedAt"`
	Purchase   Purchase    `json:"purchase"`
	Items      []StockItem `json:"items"`
}

type receivablePurchaseLine struct {
	id, description                        string
	ordered, received, markup, weightGrams int
	unitCost                               int64
}

func (s *Service) ReceivePurchase(purchaseID string, input ReceivePurchaseInput, idempotencyKey string) (PurchaseReceiptResult, error) {
	in := input
	if len(in.Lines) == 0 || len(in.Lines) > 100 {
		return PurchaseReceiptResult{}, invalid("Add between 1 and 100 receipt lines", map[string]string{"lines": "Required (maximum 100)"})
	}
	seen := map[string]bool{}
	for i := range in.Lines {
		in.Lines[i].LineID = strings.TrimSpace(in.Lines[i].LineID)
		if in.Lines[i].LineID == "" || in.Lines[i].Quantity < 1 || in.Lines[i].Quantity > 1000000 {
			return PurchaseReceiptResult{}, invalid("Invalid receipt line", map[string]string{fmt.Sprintf("lines.%d", i): "Line ID and a quantity between 1 and 1,000,000 are required"})
		}
		if seen[in.Lines[i].LineID] {
			return PurchaseReceiptResult{}, invalid("A purchase line may appear only once per receipt", map[string]string{fmt.Sprintf("lines.%d.lineId", i): "Duplicate line"})
		}
		seen[in.Lines[i].LineID] = true
	}
	key := strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" || key != idempotencyKey || !validIdempotencyKey(key) {
		return PurchaseReceiptResult{}, invalid("A valid Idempotency-Key is required for receiving stock", map[string]string{"Idempotency-Key": "Use 8-128 ASCII letters, digits, or . _ : - characters"})
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		return PurchaseReceiptResult{}, err
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])

	tx, err := s.DB.Begin()
	if err != nil {
		return PurchaseReceiptResult{}, err
	}
	defer tx.Rollback()
	var existingID, existingPurchaseID, existingFingerprint, existingIntakeID string
	err = tx.QueryRow("SELECT id,purchase_id,request_fingerprint,stock_intake_id FROM purchase_receipts WHERE idempotency_key=?", key).Scan(&existingID, &existingPurchaseID, &existingFingerprint, &existingIntakeID)
	if err == nil {
		if existingPurchaseID != purchaseID || existingFingerprint != fingerprint {
			return PurchaseReceiptResult{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different purchase receipt")
		}
		value, err := purchaseReceiptResult(tx, existingID, existingIntakeID, purchaseID)
		if err != nil {
			return PurchaseReceiptResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return PurchaseReceiptResult{}, err
		}
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return PurchaseReceiptResult{}, err
	}

	purchase, err := getPurchase(tx, purchaseID)
	if err != nil {
		return PurchaseReceiptResult{}, err
	}
	if purchase.Status != "ordered" && purchase.Status != "partially_received" {
		return PurchaseReceiptResult{}, appErr(http.StatusConflict, "PURCHASE_NOT_RECEIVABLE", "Only ordered or partially received purchases can receive stock")
	}
	lines := make([]receivablePurchaseLine, 0, len(in.Lines))
	stockLines := make([]StockIntakeLineInput, 0, len(in.Lines))
	for _, requested := range in.Lines {
		var line receivablePurchaseLine
		err := tx.QueryRow(`SELECT id,description,quantity_ordered,quantity_received,unit_cost_cents,markup_percent,weight_grams FROM purchase_lines WHERE id=? AND purchase_id=?`, requested.LineID, purchaseID).Scan(&line.id, &line.description, &line.ordered, &line.received, &line.unitCost, &line.markup, &line.weightGrams)
		if errors.Is(err, sql.ErrNoRows) {
			return PurchaseReceiptResult{}, notFound("Purchase line", requested.LineID)
		}
		if err != nil {
			return PurchaseReceiptResult{}, err
		}
		if requested.Quantity > line.ordered-line.received {
			return PurchaseReceiptResult{}, appErr(http.StatusConflict, "RECEIPT_QUANTITY_EXCEEDED", "Receipt quantity exceeds the outstanding ordered quantity")
		}
		if line.unitCost <= 0 {
			return PurchaseReceiptResult{}, invalid("A purchase line must have a positive unit cost before it can be received into stock", map[string]string{"unitCostCents": "Must be positive for inventory"})
		}
		lines = append(lines, line)
		stockLines = append(stockLines, StockIntakeLineInput{Description: line.description, Quantity: requested.Quantity, UnitCostCents: line.unitCost, MarkupPercent: line.markup, WeightGrams: line.weightGrams})
	}
	if _, _, err := validateStockLines(stockLines); err != nil {
		return PurchaseReceiptResult{}, err
	}

	now := nowISO()
	intakeID := newID("stock-intake")
	if _, err := tx.Exec(`INSERT INTO stock_intakes(id,source,supplier,supplier_id,couriered,courier_cost_cents,created_at,purchase_id) VALUES(?,'purchase',?,?,0,0,?,?)`, intakeID, purchase.SupplierName, purchase.SupplierID, now, purchaseID); err != nil {
		return PurchaseReceiptResult{}, err
	}
	receiptID := newID("purchase-receipt")
	if _, err := tx.Exec(`INSERT INTO purchase_receipts(id,purchase_id,stock_intake_id,received_at,idempotency_key,request_fingerprint,created_at) VALUES(?,?,?,?,?,?,?)`, receiptID, purchaseID, intakeID, now, key, fingerprint, now); err != nil {
		return PurchaseReceiptResult{}, err
	}

	for i, line := range lines {
		stockItemID := newID("stock-item")
		requested := in.Lines[i]
		if _, err := tx.Exec(`INSERT INTO stock_items(id,intake_id,description,quantity_received,unit_cost_cents,markup_percent,courier_allocated_cents,purchase_line_id,weight_grams) VALUES(?,?,?,?,?,?,0,?,?)`, stockItemID, intakeID, line.description, requested.Quantity, line.unitCost, line.markup, line.id, line.weightGrams); err != nil {
			return PurchaseReceiptResult{}, err
		}
		receiptLineID := newID("purchase-receipt-line")
		if _, err := tx.Exec(`INSERT INTO purchase_receipt_lines(id,receipt_id,purchase_line_id,stock_item_id,quantity) VALUES(?,?,?,?,?)`, receiptLineID, receiptID, line.id, stockItemID, requested.Quantity); err != nil {
			return PurchaseReceiptResult{}, err
		}
		if _, err := tx.Exec(`UPDATE purchase_lines SET quantity_received=quantity_received+? WHERE id=?`, requested.Quantity, line.id); err != nil {
			return PurchaseReceiptResult{}, err
		}
		if _, err := tx.Exec(`UPDATE purchase_receipt_lines SET applied_at=? WHERE id=?`, now, receiptLineID); err != nil {
			return PurchaseReceiptResult{}, err
		}
	}
	var outstanding int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM purchase_lines WHERE purchase_id=? AND quantity_received<quantity_ordered`, purchaseID).Scan(&outstanding); err != nil {
		return PurchaseReceiptResult{}, err
	}
	nextStatus := "partially_received"
	if outstanding == 0 {
		nextStatus = "received"
	}
	if _, err := tx.Exec(`UPDATE purchases SET status=?,updated_at=? WHERE id=?`, nextStatus, now, purchaseID); err != nil {
		return PurchaseReceiptResult{}, err
	}
	detail, _ := json.Marshal(map[string]any{"receiptId": receiptID, "stockIntakeId": intakeID, "lineCount": len(lines)})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "purchase_received", purchaseID, string(detail)); err != nil {
		return PurchaseReceiptResult{}, err
	}
	value, err := purchaseReceiptResult(tx, receiptID, intakeID, purchaseID)
	if err != nil {
		return PurchaseReceiptResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return PurchaseReceiptResult{}, err
	}
	return value, nil
}

func purchaseReceiptResult(q queryer, receiptID, intakeID, purchaseID string) (PurchaseReceiptResult, error) {
	var value PurchaseReceiptResult
	value.ReceiptID = receiptID
	if err := q.QueryRow("SELECT received_at FROM purchase_receipts WHERE id=?", receiptID).Scan(&value.ReceivedAt); err != nil {
		return value, err
	}
	purchase, err := getPurchase(q, purchaseID)
	if err != nil {
		return value, err
	}
	value.Purchase = purchase
	all, err := listStockItems(q)
	if err != nil {
		return value, err
	}
	value.Items = []StockItem{}
	for _, item := range all {
		if item.IntakeID == intakeID {
			value.Items = append(value.Items, item)
		}
	}
	return value, nil
}

type PurchaseReceiptLine struct {
	ID             string `json:"id"`
	PurchaseLineID string `json:"purchaseLineId"`
	Description    string `json:"description"`
	Quantity       int    `json:"quantity"`
	StockItemID    string `json:"stockItemId"`
}

type PurchaseReceipt struct {
	ID         string                `json:"id"`
	ReceivedAt string                `json:"receivedAt"`
	Lines      []PurchaseReceiptLine `json:"lines"`
}

func (s *Service) ListPurchaseReceipts(purchaseID string) ([]PurchaseReceipt, error) {
	if _, err := s.GetPurchase(purchaseID); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT r.id,r.received_at,rl.id,rl.purchase_line_id,pl.description,rl.quantity,rl.stock_item_id
        FROM purchase_receipts r JOIN purchase_receipt_lines rl ON rl.receipt_id=r.id
        JOIN purchase_lines pl ON pl.id=rl.purchase_line_id
        WHERE r.purchase_id=? ORDER BY r.rowid,rl.rowid`, purchaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[string]int{}
	out := []PurchaseReceipt{}
	for rows.Next() {
		var receiptID, receivedAt string
		var line PurchaseReceiptLine
		if err := rows.Scan(&receiptID, &receivedAt, &line.ID, &line.PurchaseLineID, &line.Description, &line.Quantity, &line.StockItemID); err != nil {
			return nil, err
		}
		index, ok := byID[receiptID]
		if !ok {
			index = len(out)
			byID[receiptID] = index
			out = append(out, PurchaseReceipt{ID: receiptID, ReceivedAt: receivedAt, Lines: []PurchaseReceiptLine{}})
		}
		out[index].Lines = append(out[index].Lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
