# POST /stock/reservations/{id}/status

## ApiClient method

`setStockReservationStatus(id, status, note)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/reservations/{id}/status`

Only `released` is accepted as a manual status.

```json
{
  "status": "released",
  "note": "Client postponed the repair"
}
```

## Response

Returns the updated reservation and complete immutable event history.

## Errors

- `NOT_FOUND`: reservation does not exist.
- `RESERVATION_NOT_ACTIVE`: reservation is already converted, released or expired.
- `VALIDATION_FAILED`: status or note is invalid.

## Rules and side effects

- Only an active reservation can be released.
- Release restores the reserved quantity to available stock without changing on-hand quantity.
- Repeating the same release request with the same note is idempotent.
- Reservation details cannot be edited; status events are append-only and audited.

## Example

Release a two-unit reservation after a client declines the quotation. The two units become available to other clients.

## Used by

Inventory view reservation release action.
