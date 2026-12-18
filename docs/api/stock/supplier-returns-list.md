# GET /stock/returns

## ApiClient method

`listSupplierReturns()`

## MCP tool

`not_exposed`

## Request

`GET /api/v1/stock/returns`

No request body or query parameters.

## Response

Returns supplier returns newest first. Each record includes stock item, supplier, optional supplier invoice, quantity, estimated credit value, reason, current status, optional linked credit note, and append-only status events.

## Errors

- `INTERNAL_ERROR`: return history could not be read.

## Rules and side effects

- Read-only endpoint.
- Requested and approved returns reserve available inventory.
- Dispatched, accepted and credited returns reduce effective on-hand inventory.
- Rejected dispatched returns restore returned stock; cancelled pre-dispatch returns release their reservation.
- Return events are append-only.

## Example

```json
[
  {
    "id": "return-example",
    "stockItemId": "stock-item-example",
    "stockItemDescription": "1TB SSD",
    "supplierId": "supplier-example",
    "supplierName": "Parts Supplier",
    "supplierInvoiceId": null,
    "quantity": 2,
    "expectedCreditCents": 20000,
    "reason": "Incorrect model supplied",
    "status": "requested",
    "creditNoteId": null,
    "creditNoteNumber": null,
    "creditAmountCents": 0,
    "createdAt": "2026-12-18T10:00:00Z",
    "updatedAt": "2026-12-18T10:00:00Z",
    "events": []
  }
]
```

## Used by

Purchases view supplier return register.
