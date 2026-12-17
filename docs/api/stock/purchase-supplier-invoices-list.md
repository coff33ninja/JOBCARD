# GET /stock/purchases/{id}/supplier-invoices

## ApiClient method

listPurchaseSupplierInvoices.

## MCP tool

not_exposed.

## Request

No request body.

## Response

Returns supplier invoices recorded against the purchase, including payment history and balances.

## Errors

404 NOT_FOUND for an unknown purchase.

## Rules and side effects

Read-only. A purchase may have multiple supplier invoices.

## Example

JSON array of supplier invoice objects.

## Used by

Procurement administration Purchases tab and supplier invoice register.
