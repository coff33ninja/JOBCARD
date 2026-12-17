# GET /stock/suppliers/{id}/invoices

## ApiClient method

listSupplierInvoices.

## MCP tool

not_exposed.

## Request

No request body.

## Response

Returns all supplier invoices with paid totals, outstanding balances, payments and immutable status events.

## Errors

404 NOT_FOUND for an unknown supplier.

## Rules and side effects

Read-only. Includes unpaid, partially paid, paid and voided invoices.

## Example

JSON array of supplier invoice objects.

## Used by

Procurement administration Purchases tab and supplier invoice register.
