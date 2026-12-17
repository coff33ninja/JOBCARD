# POST /stock/supplier-invoices/{id}/credit-notes

## ApiClient method

`createSupplierCreditNote(invoiceId, input, idempotencyKey)`

## MCP tool

`not_exposed`

## Request

Requires an `Idempotency-Key` header and JSON body:
- `creditNoteNumber`: supplier-issued reference, required and unique per supplier (case-insensitive).
- `creditDate`: YYYY-MM-DD.
- `subtotalCents` and `taxCents`: non-negative integer ZAR cents; combined total must be positive.
- `reason`: required explanation, up to 1000 characters.

## Response

HTTP 201 with the updated supplier invoice, including credited total, net paid amount, remaining balance, credit-note history and recalculated status.

## Errors

- 400 `VALIDATION_FAILED`: invalid reference, date, amounts, reason or idempotency key.
- 404 `NOT_FOUND`: supplier invoice not found.
- 409 `IDEMPOTENCY_KEY_REUSED`: key reused with different request data.
- 409 `SUPPLIER_INVOICE_NOT_CREDITABLE`: invoice is voided or has no outstanding balance.
- 409 `SUPPLIER_CREDIT_NOTE_NUMBER_EXISTS`: reference already recorded for this supplier.
- 422 `SUPPLIER_CREDIT_NOTE_EXCEEDS_BALANCE`: credit total exceeds the current outstanding balance.

## Rules and side effects

- Credit notes are append-only and immutable; they cannot be edited or deleted.
- A credit note applies to one exact supplier invoice and cannot exceed its current outstanding balance.
- Subtotal and VAT are retained separately; the total reduces the invoice balance.
- Cash paid and credited amounts remain separate. Invoice status becomes paid when payments less reversals plus credit notes settle the full invoice. The UI labels a fully credited settlement explicitly.
- A later payment reversal recalculates the balance after credit notes; a later payment may settle the remaining balance.
- The credit note and audit event commit in one transaction. Failed audit insertion rolls back the credit note and balance change.
- Identical retries return the current invoice without creating another credit note.
- Credit notes cannot be applied to already-settled invoices; supplier cash refunds must use the payment reversal workflow.

## Example

`POST /api/v1/stock/supplier-invoices/sinv-123/credit-notes`

```json
{
  "creditNoteNumber": "CN-2026-001",
  "creditDate": "2026-12-19",
  "subtotalCents": 5000,
  "taxCents": 750,
  "reason": "Returned defective stock"
}
```

## Used by

Procurement Purchases tab, supplier invoice credit-note action.
