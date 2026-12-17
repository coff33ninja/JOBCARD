# GET /stock/supplier-invoices/:invoiceId/payments/:paymentId/proofs

## ApiClient method

listSupplierPaymentProofs.

## MCP tool

not_exposed.

## Request

No request body.

## Response

Returns private proof metadata for the specified supplier payment. Storage paths are never exposed.

## Errors

404 NOT_FOUND for an unknown or mismatched invoice/payment relationship.

## Rules and side effects

Read-only. Proof metadata is immutable and scoped to the invoice's payment.

## Example

JSON array of proof metadata.

## Used by

Procurement Purchases tab supplier invoice and payment panels.
