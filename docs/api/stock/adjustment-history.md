# GET /stock/adjustments

## ApiClient method

`listStockAdjustments()`

## MCP tool

`not_exposed`

## Request

`GET /api/v1/stock/adjustments`

No request body or query parameters.

## Response

Returns an array of immutable stock adjustment records, newest first. Each record includes stock item ID, adjustment kind, signed quantity delta, quantity before and after, reason and creation timestamp.

## Errors

- `INTERNAL_ERROR`: the adjustment ledger could not be read.

## Rules and side effects

- This endpoint is read-only.
- Records are never updated or deleted.
- Use the stock item list to resolve the current description and effective on-hand quantity.

## Example

```json
[
  {
    "id": "stock-adjustment-example",
    "stockItemId": "stock-item-example",
    "kind": "damaged",
    "quantityDelta": -1,
    "quantityBefore": 4,
    "quantityAfter": 3,
    "reason": "Failed visual inspection",
    "createdAt": "2026-12-18T10:00:00Z"
  }
]
```

## Used by

Inventory view stock adjustment history.
