# POST /stock/shipments/{id}/parcels

Create one additional parcel under an existing purchase receipt shipment.

## ApiClient method

`createPurchaseShipmentParcel`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/shipments/{id}/parcels`

Requires the normal JobCard API authentication and an `Idempotency-Key` containing 8-128 ASCII letters, digits, period, underscore, colon or hyphen.

```json
{
  "courierId": "courier-id",
  "courierServiceId": "courier-service-id",
  "waybill": "TRACK-SECOND-PARCEL",
  "shippedAt": "2026-12-18",
  "expectedAt": "2026-12-20",
  "chargeCents": 8500,
  "allocationBasis": "weight",
  "notes": "Second box",
  "lines": [
    { "receiptLineId": "receipt-line-id", "quantity": 2 }
  ]
}
```

Each line must belong to the shipment receipt and specify a positive quantity. The sum of quantities already assigned to non-cancelled parcels plus this parcel cannot exceed the received quantity.

## Response

Returns the created parcel with courier/service details, explicit receipt-line quantities, status events and landed-cost allocations. HTTP status is `201 Created`.

## Errors

- `IDEMPOTENCY_KEY_REUSED`: key was previously used with a different request.
- `SHIPMENT_CANCELLED`: the shipment group is cancelled.
- `PARCEL_QUANTITY_EXCEEDED`: requested units are already assigned to active parcels.
- `SHIPMENT_STOCK_ALREADY_ALLOCATED`: active stock allocations must be reversed before adding freight.
- Validation errors for missing/archived couriers, invalid services, dates, waybill, freight basis or parcel contents.

## Rules and side effects

Creation is atomic with its parcel lines, initial status event and audit record. Parcel contents, courier, waybill, dates, charge and allocation basis are immutable after creation. Cancelled parcels release their quantities for a replacement parcel. Freight is not posted until that individual parcel is delivered.

## Example

A receipt contains 5 keyboards. The first parcel can contain 2 and a second parcel can contain the remaining 3 with a different courier, waybill and freight charge. Each parcel is delivered and costed independently.

## Used by

Procurement administration, Purchases tab, receipt shipment tracking and landed-cost inventory valuation.
