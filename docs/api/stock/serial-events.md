# POST /stock/serials/{id}/events

## ApiClient method

`recordStockSerialEvent(id, input, idempotencyKey)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/serials/{id}/events`

Requires an `Idempotency-Key` header containing 8-128 ASCII letters, digits, dot, underscore, colon or hyphen characters.

Supported event types: `warranty_claim_opened`, `repair_sent`, `repair_returned`, `replacement_received`, `failed`, `warranty_closed`, `note`.

## Response

Returns the updated serial and complete immutable stock/warranty event history.

## Errors

- `NOT_FOUND`: serial does not exist.
- `VALIDATION_FAILED`: event type, note or idempotency key is invalid.
- `INVALID_WARRANTY_TRANSITION`: requested warranty transition is not valid from the current status.
- `IDEMPOTENCY_KEY_REUSED`: key was used for a different serial event.

## Rules and side effects

- Warranty status changes and the corresponding event/audit record commit atomically.
- Identical retries return the current serial without duplicating the event.
- Reusing a key with a different payload is rejected.
- Event records cannot be updated or deleted.
- Stock status is managed by receipt, allocation/reversal and supplier-return workflows, not by warranty events.

## Example

```http
POST /api/v1/stock/serials/serial-123/events
Idempotency-Key: warranty-claim-20261218-001
Content-Type: application/json
```

```json
{
  "eventType": "warranty_claim_opened",
  "note": "Device stopped powering on"
}
```

## Used by

Inventory view warranty and repair event controls.
