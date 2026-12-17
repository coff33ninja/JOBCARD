# POST /stock/purchases/{id}/shipments

## ApiClient method

`not_exposed` (backend-only in this increment).

## MCP tool

`not_exposed`.

## Request

`POST /api/v1/stock/purchases/{id}/shipments`. Requires `Content-Type: application/json` and a required `Idempotency-Key` header (8-128 allowed ASCII characters).

Body fields: `receiptId`, `courierId`, `waybill`, `chargeCents`; optional `courierServiceId`, `shippedAt`, `expectedAt`, and `notes`. Dates use `YYYY-MM-DD`; charge is ZAR cents.

## Response

Returns HTTP 201 and the created shipment, initial `booked` status event, courier/service display names and an empty allocations array.

## Errors

- `400 VALIDATION_FAILED` for invalid fields or missing/invalid idempotency key.
- `404 NOT_FOUND` for unknown purchase, receipt or courier.
- `409 COURIER_ARCHIVED` or `COURIER_SERVICE_ARCHIVED` for archived courier data.
- `409 IDEMPOTENCY_KEY_REUSED` when the key is reused with a different payload.
- `409 RECEIPT_ALREADY_SHIPPED` when the receipt already has a shipment.
- `409 SHIPMENT_STOCK_ALREADY_ALLOCATED` when active stock allocations already exist for the receipt; reverse them before recording freight.
- `409 EMPTY_PURCHASE_RECEIPT` when the receipt contains no stock.

## Rules and side effects

The receipt must belong to the purchase in the URL. A courier service, when supplied, must belong to the selected active courier. One shipment per receipt is enforced by a unique database constraint. Creation, initial status history and audit event commit in one transaction.

## Example

```json
{
  "receiptId": "purchase-receipt-...",
  "courierId": "courier-...",
  "courierServiceId": "courier-service-...",
  "waybill": "TRACK-123456",
  "shippedAt": "2026-12-17",
  "expectedAt": "2026-12-19",
  "chargeCents": 12500,
  "notes": "Handle with care"
}
```

## Used by

Backend purchase shipment API integration tests. A future purchase-management UI will use this route.
