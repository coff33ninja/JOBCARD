# GET /stock/purchases/{id}/shipments

## ApiClient method

`not_exposed` (backend-only in this increment).

## MCP tool

`not_exposed`.

## Request

`GET /api/v1/stock/purchases/{id}/shipments`. Requires a valid purchase ID.

## Response

Returns an array of shipment records, including courier and service names, waybill, current status, immutable status events, and landed-cost allocations (empty until delivered).

## Errors

- `404 NOT_FOUND` when the purchase does not exist.

## Rules and side effects

The response is ordered by shipment creation. The endpoint is read-only and does not contact courier tracking services.

## Example

```json
[
  {
    "id": "purchase-shipment-...",
    "purchaseId": "purchase-...",
    "receiptId": "purchase-receipt-...",
    "courierName": "Courier",
    "trackingUrl": "https://tracking.example.test/TRACK-123",
    "waybill": "TRACK-123",
    "status": "in_transit",
    "chargeCents": 12500,
    "events": [],
    "allocations": []
  }
]
```

## Used by

Backend purchase shipment API integration tests and the planned purchase-management UI.
