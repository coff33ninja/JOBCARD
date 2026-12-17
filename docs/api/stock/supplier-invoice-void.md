# POST /stock/supplier-invoices/{id}/void

## ApiClient method

voidSupplierInvoice.

## MCP tool

not_exposed.

## Request

Body: reason (required, up to 1000 characters).

## Response

Returns the voided invoice and immutable status history.

## Errors

404 NOT_FOUND; 409 SUPPLIER_INVOICE_NOT_VOIDABLE; 400 VALIDATION_FAILED.

## Rules and side effects

Only unpaid invoices with no recorded payments can be voided. The reason is retained in the invoice and status history. Retrying the same void reason is idempotent; a different reason conflicts. The audit event is retained. Paid or partially paid invoices cannot be voided.

## Example

JSON body with reason.

## Used by

Procurement administration Purchases tab and supplier invoice register.
