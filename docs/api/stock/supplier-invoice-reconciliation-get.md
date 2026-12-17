# GET /stock/supplier-invoices/{id}/reconciliation

## ApiClient method

getSupplierInvoiceReconciliation.

## MCP tool

not_exposed.

## Request

No request body. The path ID is the supplier invoice ID.

## Response

HTTP 200 with the immutable reconciliation header and line snapshots: purchase-order quantity, received quantity, previously billed quantity, original purchase unit cost, total price variance and quantity invoiced before receipt.

## Errors

404 NOT_FOUND when the invoice has no reconciliation or does not exist.

## Rules and side effects

Read-only. Reconciliation snapshots do not change purchase orders, receiving records, stock quantities or supplier invoice balances.

## Example

GET `/api/v1/stock/supplier-invoices/{id}/reconciliation`.

## Used by

Procurement administration Purchases tab.
