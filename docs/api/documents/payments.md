# POST /documents/{id}/payments

Record a payment received against an invoice.

## ApiClient method
`addPayment`

## MCP tool
`add_payment`

## Request
Path parameter:
- `id` (string, required): invoice document ID

Body:
- `date` (ISODate, required): payment date
- `amountCents` (Cents, required, integer > 0)
- `method` (string, required): payment method, e.g. "EFT", "Cash", "Card"
- `reference` (string, optional): bank or transaction reference

Header:
- `Idempotency-Key` (string, required): 8-128 ASCII letters, digits, or `._:-` characters. Reuse the same key only when retrying the exact same payment request after an uncertain network result. A key is scoped globally to the payment ledger, not just one invoice.

## Response
- Status: `201 Created`
- Type: `Doc`
- Returns the current invoice with its payment history.
- An identical retry with the same key and payload returns the existing payment in the invoice; it does not append a duplicate. The endpoint currently uses the same `201 Created` response for a replay.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `IDEMPOTENCY_KEY_REQUIRED` | Idempotency-Key header is missing |
| 400 | `VALIDATION_FAILED` | Missing payment date or amount |
| 404 | `NOT_FOUND` | Document not found |
| 422 | `OVERPAYMENT_REJECTED` | Payment amount exceeds remaining balance |
| 409 | `INVALID_STATE` | Invoice is not issued yet, or is cancelled |
| 409 | `IDEMPOTENCY_KEY_REUSED` | The key was already used with a different invoice or payment payload |

## Rules and side effects
- Appends payment to document payments list.
- The required key and exact payload can be safely retried. A different payload or invoice using the same key is rejected.
- Keys are stored in a unique SQLite index. Payments remain append-only; the key does not permit updates or deletion.
- Calculates new balance.
- If balance reaches 0, status transitions to `paid`.
- If balance > 0 and paid > 0, status transitions to `partially_paid`.

## Example
Request: `POST /api/v1/documents/doc-1/payments`
Header: `Idempotency-Key: payment-request-001`
```json
{
  "date": "2026-11-08",
  "amountCents": 150000,
  "method": "EFT",
  "reference": "EFT-8849"
}
```

Response:
```json
{
  "id": "doc-1",
  "status": "paid",
  "totalCents": 150000,
  "payments": [
    {
      "id": "pay-1",
      "date": "2026-11-08",
      "amountCents": 150000,
      "method": "EFT",
      "reference": "EFT-8849"
    }
  ]
}
```

## Used by
Document View payment dialog.

## Refunds and reversals

Recorded payments remain immutable. A partial or full refund is recorded separately through `POST /documents/{id}/payments/{paymentId}/reversals` using an idempotency key, refund date, positive amount and reason. The invoice's paid amount is the original payment total less cumulative reversals. The response exposes `reversedCents` and the reversal history on each payment. Refunds restore the invoice balance and can move an invoice from `paid` back to `partially_paid` or `sent`; a later payment can settle it again. See `docs/api/documents/payment-reversals.md` for the reversal contract.
