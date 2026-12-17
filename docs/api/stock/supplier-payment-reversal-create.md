# POST /stock/supplier-invoices/:invoiceId/payments/:paymentId/reversals

## ApiClient method

`reverseSupplierPayment(invoiceId, paymentId, input, idempotencyKey)`

## MCP tool

`not_exposed`

## Request

JSON body:
- `date`: reversal date in YYYY-MM-DD format.
- `amountCents`: positive integer amount. Partial reversals are supported.
- `reason`: required explanation, up to 1000 characters.

Requires an `Idempotency-Key` header.

## Response

HTTP 201 with the updated supplier invoice, including the net paid amount, outstanding balance, payment reversal history, and recalculated invoice status.

## Errors

- 400 `VALIDATION_FAILED`: invalid date, amount, reason or idempotency key.
- 404 `NOT_FOUND`: invoice or payment not found, or payment does not belong to invoice.
- 409 `IDEMPOTENCY_KEY_REUSED`: key reused with different request data.
- 409 `SUPPLIER_INVOICE_VOIDED`: voided invoice cannot be adjusted.
- 422 `SUPPLIER_PAYMENT_REVERSAL_EXCEEDS_REMAINDER`: reversal exceeds the payment's unreversed amount.

## Rules and side effects

- Reversals are append-only. Original payment records and payment proofs are retained.
- Multiple partial reversals are permitted, but their sum cannot exceed the original payment.
- Invoice paid and balance amounts are derived from total payments minus recorded reversals.
- Invoice status can move from paid to partially paid or unpaid, and from partially paid to unpaid.
- A subsequent payment may settle the restored balance.
- The reversal and audit event commit in one transaction. Failed audit insertion rolls back the reversal and balance change.
- Identical retries return the current invoice without adding another reversal.

## Example

`POST /api/v1/stock/supplier-invoices/sinv-123/payments/spay-123/reversals`

```json
{
  "date": "2026-12-19",
  "amountCents": 12500,
  "reason": "Supplier refunded an overcharge"
}
```

## Used by

Procurement Purchases tab, payment history, Reverse payment action.
