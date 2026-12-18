# Purchase shipment API

Shipment records connect one purchase receipt to one courier consignment. A receipt can have one shipment record; the shipment's freight charge is allocated to the stock items created by that receipt when the shipment is marked delivered.

All endpoints require the normal JobCard API authentication.

## Create a shipment

`POST /api/v1/stock/purchases/{purchaseId}/shipments`

Headers:

- `Content-Type: application/json`
- `Idempotency-Key: 8-128 ASCII letters, digits, period, underscore, colon or hyphen (required)`

Example:

```json
{
  "receiptId": "purchase-receipt-id",
  "courierId": "courier-id",
  "courierServiceId": "courier-service-id",
  "waybill": "TRACK-123456",
  "shippedAt": "2026-12-17",
  "expectedAt": "2026-12-19",
  "chargeCents": 12500,
  "allocationBasis": "weight",
  "notes": "Handle with care"
}
```

`courierServiceId`, `shippedAt`, `expectedAt`, and `notes` are optional. `allocationBasis` is optional and defaults to `value`; supported values are `value`, `quantity`, `weight`, and `equal`. Weight-based allocation requires a positive per-unit weight in grams on every stock item in the receipt; missing weights are rejected before the shipment is created, so the receipt can be retried with another basis. `chargeCents` is the actual courier charge in ZAR cents, not a rate-card estimate. The selected courier and optional service must be active, and the service must belong to the courier. The receipt must belong to the URL purchase and contain received stock.

The same idempotency key and payload return the original shipment. Reusing the key with a different payload returns `IDEMPOTENCY_KEY_REUSED`. A second shipment for the same receipt returns `RECEIPT_ALREADY_SHIPPED`.

## List shipments

`GET /api/v1/stock/purchases/{purchaseId}/shipments`

Returns shipment records, courier/service names, status history, and any landed-cost allocations.

## Update shipment status

`POST /api/v1/stock/shipments/{shipmentId}/status`

```json
{ "status": "in_transit", "note": "Collected by courier" }
```

Supported transitions:

| Current | Allowed next states |
|---|---|
| booked | in_transit, cancelled |
| in_transit | delivered, exception, cancelled |
| exception | in_transit, cancelled |
| delivered | terminal |
| cancelled | terminal |

Every transition appends an immutable status event and an audit entry. Shipment identity, courier, waybill, dates, charge and allocation basis are immutable after creation.

## Landed-cost posting

The actual shipment charge is posted only when the shipment transitions to `delivered`. The operation is one SQLite transaction:

1. Mark the shipment delivered.
2. Increase the linked stock intake's courier cost by the shipment charge and mark it couriered.
3. Calculate allocation weights using the shipment's immutable basis: extended item value, received quantity, per-unit grams multiplied by received quantity, or one equal share per receipt line.
4. Use integer-cent largest-remainder allocation, with receipt-line order as the deterministic tie-breaker.
5. Append immutable per-item cost allocation records, including the selected basis and each item's allocation weight, shipment history, and the audit event.

A failure at any point rolls back the status and every cost mutation. Retrying a delivered transition is rejected, so the freight cannot be applied twice. Existing stock allocations continue to consume the item's courier share through the existing inventory valuation path.

## Current boundaries

- One shipment per receipt in this increment. Multiple parcels for one receipt are not yet supported.
- To protect client pricing, active stock allocations must be reversed before a shipment can be recorded. Once a shipment exists, stock linked to it cannot be allocated while it is booked, in transit or in exception. Allocation becomes available after delivery posts freight, or after cancellation.
- Allocation basis is selected at shipment creation and cannot be changed afterwards. Value, quantity, weight and equal-per-line allocation are supported; manual allocation is not implemented. Existing shipments remain value-weighted.
- Courier rate cards are reference data only; the shipment stores the actual invoiced charge.
- Shipment creation/status management is exposed by the backend API and the Procurement administration Purchases tab. Courier tracking URLs are rendered as external links when the courier tracking template contains `{waybill}`.
- Supplier invoices/payments and supplier credits are implemented separately. Customs/handling costs, client courier pass-through, returns and stock credits remain separate increments.
