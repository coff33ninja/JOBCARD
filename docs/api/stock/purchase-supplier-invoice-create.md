# POST /stock/purchases/{id}/supplier-invoices

## ApiClient method

createSupplierInvoice.

## MCP tool

not_exposed.

## Request

Requires Idempotency-Key. Body: invoiceNumber, invoiceDate, dueDate, subtotalCents, taxCents and notes.

## Response

HTTP 201 with the created invoice, totals, current balance and initial status event.

## Errors

400 VALIDATION_FAILED; 404 NOT_FOUND; 409 PURCHASE_NOT_INVOICEABLE; 409 SUPPLIER_INVOICE_NUMBER_EXISTS; 409 IDEMPOTENCY_KEY_REUSED.

## Rules and side effects

Only ordered, partially received or received purchases can be invoiced. Invoice numbers are unique per supplier, case-insensitively. Total is subtotal plus tax. Invoice creation and audit event are transactional.

## Example

JSON body with invoiceNumber, invoiceDate, dueDate, subtotalCents and taxCents.

## Used by

Procurement administration Purchases tab and supplier invoice register.
