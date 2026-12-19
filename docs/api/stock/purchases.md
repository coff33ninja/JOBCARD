# Purchase orders API

## ApiClient method

The frontend ApiClient exposes `listPurchases`, `createPurchase`, `updatePurchase`, `setPurchaseStatus`, `addPurchaseLine`, `updatePurchaseLine`, `deletePurchaseLine`, `listPurchaseReceipts`, `receivePurchase`, `listPurchaseShipments`, `createPurchaseShipment`, `setPurchaseShipmentStatus`, `listSupplierInvoices`, `listPurchaseSupplierInvoices`, `createSupplierInvoice`, `addSupplierPayment`, `createSupplierCreditNote`, `reverseSupplierPayment`, `voidSupplierInvoice`, and supplier invoice/payment attachment methods.

## MCP tool

No MCP tool yet.

## Request

All routes are under `/api/v1/stock/purchases`:

- `GET /stock/purchases?supplierId=&status=&from=&to=` lists orders with optional supplier, lifecycle status and inclusive order-date filters.
- `POST /stock/purchases` creates a draft order with a supplier, order date, optional expected date, supplier invoice reference, notes and 1-100 lines. An `Idempotency-Key` header is required for retry safety.
- `GET /stock/purchases/{id}` returns the order, supplier name, lines and total purchase value in ZAR cents.
- `PUT /stock/purchases/{id}` updates supplier invoice number, expected date and notes while the order is draft.
- `POST /stock/purchases/{id}/status` accepts `{ "status": "ordered" }` or `{ "status": "cancelled" }`; a partially received order may be cancelled to close its outstanding remainder.
- `POST /stock/purchases/{id}/lines` adds a line to a draft order.
- `PUT /stock/purchases/{id}/lines/{lineId}` edits a line on a draft order.
- `DELETE /stock/purchases/{id}/lines/{lineId}` removes a line from a draft order, provided at least one line remains.
- `GET /stock/purchases/{id}/receipts` lists immutable receipt history and the purchase-line/stock-item links.
- `POST /stock/purchases/{id}/receive` posts a partial or complete receipt into stock. Requires an `Idempotency-Key` header and body `{ "lines": [{ "lineId": "...", "quantity": 1 }] }`; returns the receipt ID, updated purchase and new stock items.
- `GET /stock/purchases/{id}/shipments` lists courier shipments, status history and landed-cost allocations.
- `POST /stock/purchases/{id}/shipments` creates an idempotent courier shipment for one receipt; include courier, waybill, actual charge in ZAR cents and optional courier service/dates.
- `POST /stock/shipments/{id}/status` advances the shipment lifecycle; marking it delivered posts freight to the receipt stock in the same transaction.
- `POST /stock/supplier-invoices/{id}/credit-notes` records an append-only supplier credit note against the current invoice balance; see [supplier credit note details](supplier-credit-note-create.md).
- `POST /stock/supplier-invoices/{invoiceId}/payments/{paymentId}/reversals` records an idempotent full or partial supplier payment reversal; see [supplier payment reversal details](supplier-payment-reversal-create.md).

Line fields are `description`, `quantity`, `unitCostCents`, `markupPercent` (8-10, matching the current stock model), optional `weightGrams` (per-unit weight, 0-1,000,000,000 grams) and optional `notes`. Weight is captured while the order is draft, frozen when ordered, and copied to received stock as an immutable snapshot.

## Response

Create and update operations return the complete purchase object, including `reference` (for example `PO-2026-001`), `status`, `supplierName`, `lines`, and `totalCents`. New orders begin as `draft`; received quantities are updated only by verified receipt records. Each receipt creates a linked stock intake and stock item rows; the purchase moves to `partially_received` or `received` based on remaining quantities.

## Errors

- `400 VALIDATION_FAILED` for invalid dates, supplier ID, line values, or filters.
- `404 NOT_FOUND` for an unknown supplier, purchase or purchase line.
- `409 SUPPLIER_ARCHIVED` when creating against an archived supplier.
- `409 IDEMPOTENCY_KEY_REUSED` when a key is reused with a different request.
- `409 PURCHASE_NOT_EDITABLE` when editing lines or metadata after ordering, partial receipt or cancellation.
- `409 PURCHASE_STATUS_CONFLICT` for invalid or stale lifecycle transitions.
- `409 PURCHASE_NOT_RECEIVABLE` when the purchase is draft, cancelled or already received.
- `409 RECEIPT_QUANTITY_EXCEEDED` when the receipt exceeds outstanding ordered quantities.
- `409 IDEMPOTENCY_KEY_REUSED` when a receipt key is reused for a different payload.

## Rules and side effects

- Supplier must exist and be active when a purchase is created.
- Purchase references are generated sequentially per order year and are never reused because purchase records cannot be hard-deleted.
- Draft orders may be edited; ordered, partially received and cancelled orders retain their original lines. A partially received purchase may be cancelled, retaining already received stock and closing the remaining balance.
- A purchase must retain at least one line.
- Purchase creation, edits, line changes, status transitions and receipts write audit events in the same database transaction.
- Receiving requires an idempotency key, creates one stock intake per receipt, links every stock item to its purchase line, and records an immutable receipt/receipt-line history. Partial receipts are supported; the same line can be received again only up to its outstanding quantity.
- Creation retries with a matching idempotency key return the original purchase; changed-payload key reuse is rejected.
- Migration v24 adds shipment records and immutable status/cost-allocation ledgers. One shipment is supported per receipt. The actual courier charge is allocated only when delivered; migration v31 supports value, quantity, weight and equal-per-line bases, with the selected basis and allocation weights retained in the immutable ledger. Active stock allocations must be reversed before shipment creation, and stock linked to a pending shipment cannot be allocated until delivery or cancellation so client pricing cannot miss freight. See [shipment API details](shipments.md).
- Supplier invoice/payment tracking is implemented in migration v25, private invoice documents/payment proofs in migration v26, append-only full/partial payment reversals in migration v27, supplier credit notes in migration v28, invoice-line reconciliation in migration v29 and multi-invoice remittance allocations in migration v30. Alternative freight allocation bases and immutable weight snapshots are implemented in migration v31. Multiple parcels per receipt, returns, stock adjustments/reservations and serial/warranty tracking remain open.

## Example

```json
{
  "supplierId": "supplier-...",
  "orderDate": "2026-12-17",
  "expectedDate": "2026-12-20",
  "supplierInvoiceNumber": "",
  "notes": "",
  "lines": [
    { "description": "1TB SSD", "quantity": 2, "unitCostCents": 89909, "markupPercent": 10, "weightGrams": 75 }
  ]
}
```

## Used by

The Procurement administration Purchases tab, backend purchase-order API integration tests, and the frontend ApiClient contract.
