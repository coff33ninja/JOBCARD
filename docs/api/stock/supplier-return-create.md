# POST /stock/returns

## ApiClient method

`createSupplierReturn(input, idempotencyKey)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/returns`

Requires `Idempotency-Key` with 8-128 ASCII letters, digits, or `. _ : -` characters.

```json
{
  "stockItemId": "stock-item-example",
  "supplierInvoiceId": "supplier-invoice-example",
  "quantity": 2,
  "reason": "Incorrect model supplied"
}
```

Supplier invoice ID is optional, but when supplied it must belong to the supplier linked to the purchased stock item and, when the intake is linked to a purchase order, to that same purchase. Only supplier-purchased stock can be returned.

## Response

Returns a supplier return in `requested` status, with estimated supplier credit value and an initial immutable status event.

## Errors

- `VALIDATION_FAILED`: invalid item, quantity, reason, supplier or invoice.
- `IDEMPOTENCY_KEY_REUSED`: key was used for a different return request.
- `INSUFFICIENT_AVAILABLE_STOCK`: requested quantity exceeds unallocated stock.

## Rules and side effects

- Quantity is reserved immediately and cannot be allocated to a client while requested or approved.
- Estimated credit uses purchase unit cost plus proportional allocated freight.
- Original purchase and receipt records are not modified.
- Request and audit event are committed atomically.

## Example

A five-unit stock item with no client allocations can reserve two units for return. Its available quantity immediately becomes three.

## Used by

Purchases view supplier return workflow.
