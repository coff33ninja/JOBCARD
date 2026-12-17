# Purchase orders API

## ApiClient method

No frontend ApiClient method yet. The current increment provides the authenticated Go HTTP API and backend service layer; the purchase screen and frontend client integration are a separate UI increment.

## MCP tool

No MCP tool yet.

## Request

All routes are under `/api/v1/stock/purchases`:

- `GET /stock/purchases?supplierId=&status=&from=&to=` lists orders with optional supplier, lifecycle status and inclusive order-date filters.
- `POST /stock/purchases` creates a draft order with a supplier, order date, optional expected date, supplier invoice reference, notes and 1-100 lines. Send an `Idempotency-Key` header for retry safety.
- `GET /stock/purchases/{id}` returns the order, supplier name, lines and total purchase value in ZAR cents.
- `PUT /stock/purchases/{id}` updates supplier invoice number, expected date and notes while the order is draft.
- `POST /stock/purchases/{id}/status` accepts `{ "status": "ordered" }` or `{ "status": "cancelled" }`.
- `POST /stock/purchases/{id}/lines` adds a line to a draft order.
- `PUT /stock/purchases/{id}/lines/{lineId}` edits a line on a draft order.
- `DELETE /stock/purchases/{id}/lines/{lineId}` removes a line from a draft order, provided at least one line remains.

Line fields are `description`, `quantity`, `unitCostCents`, `markupPercent` (8-10, matching the current stock model), and optional `notes`.

## Response

Create and update operations return the complete purchase object, including `reference` (for example `PO-2026-001`), `status`, `supplierName`, `lines`, and `totalCents`. New orders begin as `draft`; received quantities are zero until the separate receiving workflow is implemented.

## Errors

- `400 VALIDATION_FAILED` for invalid dates, supplier ID, line values, or filters.
- `404 NOT_FOUND` for an unknown supplier, purchase or purchase line.
- `409 SUPPLIER_ARCHIVED` when creating against an archived supplier.
- `409 IDEMPOTENCY_KEY_REUSED` when a key is reused with a different request.
- `409 PURCHASE_NOT_EDITABLE` when editing lines or metadata after ordering/cancellation.
- `409 PURCHASE_STATUS_CONFLICT` for invalid or stale lifecycle transitions.

## Rules and side effects

- Supplier must exist and be active when a purchase is created.
- Purchase references are generated sequentially per order year and are never reused because purchase records cannot be hard-deleted.
- Draft orders may be edited; ordered and cancelled orders retain their original lines.
- A purchase must retain at least one line.
- Purchase creation, edits, line changes and status transitions write audit events in the same database transaction.
- Creation retries with a matching idempotency key return the original purchase; changed-payload key reuse is rejected.
- This increment does not yet receive stock, create shipments, record supplier payments or change existing stock-intake behavior.

## Example

```json
{
  "supplierId": "supplier-...",
  "orderDate": "2026-12-17",
  "expectedDate": "2026-12-20",
  "supplierInvoiceNumber": "",
  "notes": "",
  "lines": [
    { "description": "1TB SSD", "quantity": 2, "unitCostCents": 89909, "markupPercent": 10 }
  ]
}
```

## Used by

Backend purchase-order API integration tests. A future Inventory/Purchases UI will use these routes.
