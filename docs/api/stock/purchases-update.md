# PUT /stock/purchases/{id}

## ApiClient method

updatePurchase.

## MCP tool

not_exposed.

## Request

Body fields: supplierInvoiceNumber, expectedDate (date or null), and notes.

## Response

Returns the complete updated purchase.

## Errors

404 NOT_FOUND; 409 PURCHASE_NOT_EDITABLE; 400 VALIDATION_FAILED.

## Rules and side effects

Only draft purchase header fields may be updated; supplier, order date, lines and reference remain fixed.

## Example

JSON body with supplierInvoiceNumber, expectedDate and notes.

## Used by

Procurement administration Purchases tab.
