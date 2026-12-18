# GET /stock/reservations

## ApiClient method

`listStockReservations()`

## MCP tool

`not_exposed`

## Request

`GET /api/v1/stock/reservations`

No request body or query parameters.

## Response

Returns customer stock reservations newest first, including item, client, optional job card, quantity, reason, optional expiry, status, linked allocation ID after conversion, and immutable status events.

## Errors

- `INTERNAL_ERROR`: reservation history could not be read.

## Rules and side effects

- Expired reservations are transitioned to `expired` when this endpoint is read.
- Expiration releases the reserved quantity and appends a system event.
- Only `reserved` records reduce available stock.
- Converted, released and expired reservations remain in history.

## Example

```json
[
  {
    "id": "reservation-example",
    "stockItemId": "stock-item-example",
    "itemDescription": "1TB SSD",
    "clientId": "client-example",
    "clientName": "Example Client",
    "jobCardId": null,
    "jobCardNumber": null,
    "quantity": 1,
    "reason": "Approved repair quotation",
    "expiresAt": null,
    "status": "reserved",
    "allocationId": null,
    "createdAt": "2026-12-18T10:00:00Z",
    "updatedAt": "2026-12-18T10:00:00Z",
    "events": []
  }
]
```

## Used by

Inventory view customer stock reservation register.
