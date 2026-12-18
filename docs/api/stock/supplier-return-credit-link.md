# POST /stock/returns/{id}/credit-note

## ApiClient method

`linkSupplierReturnCreditNote(id, input)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/returns/{id}/credit-note`

```json
{
  "creditNoteId": "supplier-credit-note-example",
  "amountCents": 20000
}
```

## Response

Returns the supplier return in `credited` status, including the linked credit-note number and amount.

## Errors

- `NOT_FOUND`: return does not exist.
- `RETURN_NOT_ACCEPTED`: supplier must accept the return first.
- `RETURN_CREDIT_MISMATCH`: supplier/invoice mismatch, duplicate link, or amount exceeds the return estimate or credit-note total.

## Rules and side effects

- Credit note must belong to the same supplier.
- If the return references a supplier invoice, the credit note must belong to that invoice.
- A supplier credit note can only be linked to one return.
- Link and status transition are atomic and append a status event plus audit entry.
- Credit-note creation remains a separate invoice-ledger action. This endpoint links an existing credit note rather than creating a duplicate financial credit.

## Example

After a supplier accepts a dispatched return, link its existing credit note to reconcile the return's financial outcome.

## Used by

Purchases view supplier return credit reconciliation.
