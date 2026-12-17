# POST /stock/supplier-invoices/{id}/payments

## ApiClient method

addSupplierPayment.

## MCP tool

not_exposed.

## Request

Requires Idempotency-Key. Body: date, amountCents, method (Cash, EFT, Card, SnapScan, Zapper or Other), reference and notes.

## Response

HTTP 201 with the updated invoice, payment ledger, paid amount and remaining balance.

## Errors

400 VALIDATION_FAILED; 404 NOT_FOUND; 409 SUPPLIER_INVOICE_VOIDED; 409 IDEMPOTENCY_KEY_REUSED; 422 SUPPLIER_OVERPAYMENT_REJECTED.

## Rules and side effects

Payments are append-only. Partial payments are supported. A payment cannot exceed the outstanding balance. The payment, invoice status update, status event and audit event are transactional. Matching retries return the original result.

## Example

JSON body with date, amountCents, method and reference.

## Used by

Procurement administration Purchases tab and supplier invoice register.
