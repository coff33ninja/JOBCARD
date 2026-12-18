# POST /stock/items/{id}/adjustments

## ApiClient method

`adjustStock(itemId, input)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/items/{id}/adjustments`

Requires an `Idempotency-Key` header containing 8-128 ASCII letters, digits, or `. _ : -` characters.

```json
{
  "kind": "damaged",
  "quantityDelta": -1,
  "reason": "Failed visual inspection"
}
```

Supported kinds: `damaged`, `lost`, `internal_use`, and `stock_count`. Operational write-offs require a negative delta. Stock-count corrections accept positive or negative deltas. Delta must be a non-zero integer within +/-1,000,000. Reason is required and limited to 300 characters.

## Response

Returns an immutable adjustment record and the updated stock item, including effective on-hand and available quantities.

## Errors

- `VALIDATION_FAILED`: invalid kind, quantity, reason, or idempotency key.
- `IDEMPOTENCY_KEY_REUSED`: key was already used for a different request.
- `STOCK_ALREADY_ALLOCATED`: adjustment would reduce stock below active client allocations.
- `INSUFFICIENT_STOCK`: adjustment would make on-hand stock negative.
- `NOT_FOUND`: stock item does not exist.

## Rules and side effects

- Adjustment records are append-only. Database triggers reject updates and deletes.
- The database records before/after quantities and validates the adjustment against active allocations.
- Operational write-offs cannot add stock. Only physical stock-count corrections can increase quantity.
- Identical idempotent retries return the original result.
- Stock listing and allocation calculations use adjusted effective on-hand quantity. Original intake quantities remain unchanged as purchase/receipt history.

## Example

A stock item has 4 units on hand. Record one damaged unit with `quantityDelta: -1`. The result records 4 before, 3 after, and the updated item reports 3 units on hand.

## Used by

Inventory view, stock control workflows and authorised administrative stock corrections.
