# POST /documents/{id}/payments/:paymentId/reversals

## ApiClient method

`reversePayment(id, paymentId, input, idempotencyKey)`

## MCP tool

`reverse_payment`

## Request

`POST /api/v1/documents/{id}/payments/{paymentId}/reversals`

Requires an `Idempotency-Key` header containing 8-128 valid ASCII letters, digits, dots, underscores, colons or hyphens.

```json
{
  "date": "2026-12-18",
  "amountCents": 2500,
  "reason": "Customer returned an unused component"
}
```

A reversal may be partial or may refund the remaining unreversed amount of the original payment.

## Response

Returns the updated invoice, including each payment's original amount, cumulative `reversedCents`, append-only reversal history, net paid amount and recalculated balance/status.

## Errors

- `NOT_FOUND`: invoice or payment does not exist, or payment does not belong to the invoice.
- `INVALID_STATE`: invoice is not issued or has been cancelled.
- `VALIDATION_FAILED`: invalid date, amount, reason or idempotency key.
- `REVERSAL_EXCEEDS_PAYMENT`: cumulative refunds would exceed the original payment amount.
- `IDEMPOTENCY_KEY_REUSED`: key was used for a different reversal payload.
- `INTERNAL_ERROR`: reversal could not be committed.

## Rules and side effects

- Refund date must be a valid date, no earlier than the original payment date and no later than today.
- Amount must be positive and cannot exceed the payment's unreversed balance.
- A reversal is append-only and cannot be edited or deleted.
- The payment proof remains linked to the original receipt; the reversal has its own reason/date audit entry.
- Net paid equals all payment amounts less all recorded reversals.
- Invoice status and balance are recalculated atomically: zero net paid returns the invoice to `sent` (and derived overdue state where applicable), a partial net amount sets `partially_paid`, and full net payment sets `paid`.
- Subsequent payments may settle the restored balance.
- Identical retries return the current invoice without duplicating the reversal. Reusing a key with changed data is rejected.
- The database independently prevents cumulative refunds above the original payment and prevents reversal ledger edits/deletes.

## Example

```http
POST /api/v1/documents/invoice-123/payments/payment-123/reversals
Idempotency-Key: refund-20261218-001
Content-Type: application/json
```

## Used by

Document detail payment history, refund controls and invoice balance reconciliation.
