# Purchase shipment API

Shipment records connect one purchase receipt to a shipment group containing one or more courier parcels. Each parcel has its own courier, service, waybill, dates, freight charge, allocation basis, contents and lifecycle. Freight is allocated only to the quantities in that parcel when it is marked delivered.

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

`courierServiceId`, `shippedAt`, `expectedAt`, `notes`, and `lines` are optional. If `lines` is omitted, the primary parcel includes all quantities on the receipt. When supplied, each line names a receipt-line ID and the quantity travelling in this parcel, allowing the remaining units to arrive in later parcels. `allocationBasis` is optional and defaults to `value`; supported values are `value`, `quantity`, `weight`, and `equal`. Weight-based allocation requires a positive per-unit weight in grams on every included stock item; missing weights are rejected before the shipment is created. `chargeCents` is the actual courier charge in ZAR cents, not a rate-card estimate. The selected courier and optional service must be active, and the service must belong to the courier.

The same idempotency key and payload return the original shipment. Reusing the key with a different payload returns `IDEMPOTENCY_KEY_REUSED`. A second shipment group for the same receipt returns `RECEIPT_ALREADY_SHIPPED`; use the additional-parcel endpoint to record more waybills against the existing group.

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

Each parcel's actual charge is posted only when that parcel transitions to `delivered`. The operation is one SQLite transaction:

1. Mark the individual parcel delivered.
2. Increase the linked stock intake's courier cost by this parcel's charge and mark it couriered.
3. Calculate allocation weights using the parcel's immutable basis: extended item value, parcel quantity, per-unit grams multiplied by parcel quantity, or one equal share per included receipt line.
4. Use integer-cent largest-remainder allocation, with parcel-line order as the deterministic tie-breaker.
5. Append immutable per-item cost allocation records, including parcel quantity, selected basis and allocation weight, parcel status history, and the audit event.

A failure at any point rolls back the status and every cost mutation. Retrying a delivered transition is rejected, so the freight cannot be applied twice. Existing stock allocations continue to consume the item's courier share through the existing inventory valuation path.

## Current boundaries

- One shipment group is allowed per receipt, with multiple parcels per group. Each parcel can contain partial quantities from one or more receipt lines. Non-cancelled parcel quantities cannot cumulatively exceed the received quantity. Cancelling a parcel releases its assigned quantity for a replacement parcel.
- To protect client pricing, active stock allocations must be reversed before the first shipment is recorded and before any additional parcel is added. Stock cannot be allocated until every received unit is assigned to a parcel and every parcel containing those units is delivered or cancelled. Delivered parcel freight is posted independently; a cancelled parcel posts no freight.
- Allocation basis is selected per parcel and cannot be changed afterwards. Value, quantity, weight and equal-per-line allocation are supported; manual allocation is not implemented. Existing shipments are migrated as one primary parcel and retain their historical value-weighted ledger.
- Courier rate cards are reference data only; the shipment stores the actual invoiced charge.
- Shipment and parcel creation/status management is exposed by the backend API and the Procurement administration Purchases tab. Courier tracking URLs are rendered as external links when the courier tracking template contains `{waybill}`.
- Supplier invoices/payments and supplier credits are implemented separately. Customs/handling costs, client courier pass-through, returns and stock credits remain separate increments.
