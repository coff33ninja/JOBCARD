# GET /stock/allocations

List the immutable stock allocation history, including reversal state.

## ApiClient method

`listStockAllocations`

## MCP tool

`not_exposed`. The Inventory UI uses the HTTP API.

## Request

No parameters.

## Response

`200 OK` with an array of allocation records. Each record includes its stock item, client, quantity, courier share, linked invoice, creation timestamp and nullable `reversedAt` timestamp.

## Errors

- `500 INTERNAL_ERROR` when allocation history cannot be loaded.

## Rules and side effects

- Original allocation records are never deleted or edited.
- Reversed allocations remain visible with `reversedAt` populated.
- Reversal reasons are retained in the separate append-only reversal ledger.
- This endpoint does not mutate inventory.

## Example

```http
GET /api/v1/stock/allocations
```

## Used by

- Inventory allocation history
