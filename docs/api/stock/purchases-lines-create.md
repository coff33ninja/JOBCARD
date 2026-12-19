# POST /stock/purchases/{id}/lines

## ApiClient method

addPurchaseLine.

## MCP tool

not_exposed.

## Request

JSON body: description, quantity, unitCostCents, markupPercent (8-10), optional weightGrams and notes. An Idempotency-Key header (8-128 ASCII characters) is required for retry-safe creation. The frontend generates a key for each add attempt and retains it after an uncertain response; editing the payload generates a new key.

## Response

Returns the complete purchase with the added line and recalculated total. A matching retry returns the same purchase without appending another line.

## Errors

404 NOT_FOUND; 409 PURCHASE_NOT_EDITABLE, IDEMPOTENCY_KEY_REUSED, IDEMPOTENCY_TARGET_DELETED; 400 VALIDATION_FAILED.

## Rules and side effects

Only draft purchases can gain lines. Purchase must retain at least one line. The line insert, audit event and immutable retry-ledger record commit in one SQLite transaction. A matching key and fingerprint returns the original line's purchase; changed payload reuse is rejected. The retry ledger retains a tombstone if the line is subsequently deleted.

## Example

POST /api/v1/stock/purchases/po_123/lines with Content-Type application/json and Idempotency-Key purchase-line-add-001. JSON body: {"description":"USB-C adapter","quantity":2,"unitCostCents":2500,"markupPercent":9,"weightGrams":80,"notes":""}.

## Used by

Procurement administration Purchases tab.
