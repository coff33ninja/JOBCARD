# GET /payments/{id}/proofs

## ApiClient method

listPaymentProofs(paymentId)

## MCP tool

not_exposed

## Request

No request body. Payment ID is part of the path.

## Response

An array of safe payment-proof metadata: ID, payment ID, original filename, MIME type, size, SHA-256 and upload timestamp. Storage paths are never returned.

## Errors

- 404 when the payment does not exist.

## Rules and side effects

Lists only proofs associated with the requested payment. It does not return file bytes or filesystem paths.

## Example

GET /api/v1/payments/pay-123/proofs

## Used by

Invoice payment history.
