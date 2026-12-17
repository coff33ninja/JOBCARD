# GET /stock/supplier-payment-proofs/{id}/file

## ApiClient method

downloadSupplierPaymentProof.

## MCP tool

not_exposed.

## Request

No request body.

## Response

Returns the original proof inline with private/no-store caching and nosniff headers.

## Errors

404 NOT_FOUND; 409 SUPPLIER_PAYMENT_PROOF_INTEGRITY_FAILED.

## Rules and side effects

Storage paths are resolved beneath the private attachments root, symlink escapes are rejected, and size, SHA-256 and detected MIME are revalidated before serving.

## Example

GET file URL using the proof ID.

## Used by

Procurement Purchases tab supplier invoice and payment panels.
