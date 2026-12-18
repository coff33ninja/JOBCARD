# POST /stock/reservations

## ApiClient method

`createStockReservation(input, idempotencyKey)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/reservations`

Requires an `Idempotency-Key` header with 8-128 ASCII letters, digits, or `. _ : -` characters.

```json
{
  "stockItemId": "stock-item-example",
  "clientId": "client-example",
  "jobCardId": "job-card-example",
  "quantity": 1,
  "reason": "Approved repair quotation",
  "expiresAt": "2026-12-20T16:00:00Z"
}
```

Job card and expiry are optional. When supplied, the job card must belong to the selected client and expiry must be a future RFC3339 timestamp.

## Response

Returns the immutable reservation in `reserved` status with an initial status event.

## Errors

- `VALIDATION_FAILED`: invalid client, item, job card, quantity, reason, expiry or idempotency key.
- `IDEMPOTENCY_KEY_REUSED`: key was used for a different request.
- `INSUFFICIENT_AVAILABLE_STOCK`: requested quantity exceeds stock not already allocated or reserved.

## Rules and side effects

- Reservation is created atomically with its initial event and audit entry.
- Reserved quantity is removed from available inventory immediately.
- Reservation does not create an invoice or consume on-hand stock.
- Active supplier-return reservations and other customer reservations reduce the available quantity.

## Example

A five-unit item with no other commitments can reserve three units for a client. Available stock becomes two while on-hand remains five.

## Used by

Inventory view customer stock reservation form.
