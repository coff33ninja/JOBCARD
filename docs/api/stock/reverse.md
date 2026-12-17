# POST /stock/allocations/{id}/reverse

Reverse a full stock allocation and restore the inventory quantity.

## ApiClient method

`reverseStockAllocation`

## MCP tool

`not_exposed`. Reversal is an explicit UI/API action with an idempotency key and audit record.

## Request

Path parameter `id` is the original stock allocation ID.

Required HTTP header:
- `Idempotency-Key`: 8-128 ASCII letters, digits, or `._:-` characters. Reuse the same key only for the exact same allocation and reason.

```json
{
  "reason": "Client cancelled before invoice issue"
}
```

## Response

`200 OK` with the original allocation ID, updated stock item, corrected draft invoice and reversal timestamp.

## Errors

- `400 VALIDATION_FAILED` - missing or invalid reason/key.
- `404 NOT_FOUND` - allocation does not exist.
- `409 IDEMPOTENCY_KEY_REUSED` - key reused with a different request.
- `409 ALLOCATION_ALREADY_REVERSED` - allocation already reversed.
- `409 STOCK_REVERSAL_REQUIRES_DRAFT` - linked invoice is issued, paid, archived or not a draft.
- `409 STOCK_LINES_CHANGED` - exact original stock charges are no longer present on the draft invoice.

## Rules and side effects

- Reversal is all-or-nothing. It is allowed only while the linked invoice is an unpaid, unissued draft.
- The service verifies and removes only the exact stock charge lines created by the allocation. It never guesses which manually edited line to remove.
- Stock availability and remaining courier allocation are restored through the reversal ledger. The original allocation is retained permanently.
- The reversal ledger entry and audit event are written in the same SQLite transaction as the invoice update. Audit failure rolls the entire operation back.
- Identical retries return the existing reversal result without repeating the inventory or invoice changes.
- Issued invoices must be handled through a separate credit/refund workflow; this endpoint will not rewrite them.

## Example

```http
POST /api/v1/stock/allocations/stock-allocation-123/reverse
Content-Type: application/json
Idempotency-Key: stock-reversal-request-001

{"reason":"Client cancelled before invoice issue"}
```

## Used by

- Inventory allocation history
