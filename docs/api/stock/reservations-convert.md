# POST /stock/reservations/{id}/convert

## ApiClient method

`convertStockReservation(id, idempotencyKey)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/reservations/{id}/convert`

Requires an `Idempotency-Key` header with 8-128 ASCII letters, digits, or `. _ : -` characters. No request body.

## Response

Returns both the converted reservation and the normal stock allocation result, including the updated stock item and client draft invoice.

## Errors

- `NOT_FOUND`: reservation does not exist.
- `RESERVATION_NOT_ACTIVE`: reservation is released, expired or already converted with a different key.
- `INSUFFICIENT_AVAILABLE_STOCK`: inventory no longer supports the allocation.
- `IDEMPOTENCY_KEY_REUSED`: key was used for a different allocation request.

## Rules and side effects

- Conversion creates the normal stock allocation and draft invoice line.
- The reservation is marked `converted` and linked to the created allocation in the same database transaction.
- The reservation's own held quantity is excluded from the allocation guard while converting; other reservations remain protected.
- Allocation, reservation transition, event and audit record commit atomically.
- Retrying with the same key returns the original allocation and does not create a second invoice line.

## Example

A two-unit reservation is converted to an allocation. On-hand quantity remains unchanged, available quantity decreases by two, and the client's draft invoice receives the stock line.

## Used by

Inventory view convert-to-allocation action.
