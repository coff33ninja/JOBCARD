# POST /payments/{id}/proofs

## ApiClient method

uploadPaymentProof(paymentId, file)

## MCP tool

not_exposed

## Request

Multipart form data with one required file field. PDF, PNG, JPEG and WebP are accepted up to 10 MiB. The payment must exist and belong to an invoice.

## Response

201 with safe proof metadata for a new file, or 200 with the existing metadata when the same payment already has identical file bytes and the existing stored file passes integrity verification. The file path is never returned.

## Errors

- 400 for missing/empty files, unsafe filenames or payments attached to non-invoice documents.
- 401 when bearer authentication is configured and missing/invalid.
- 404 when the payment does not exist.
- 413 when the upload exceeds 10 MiB.
- 415 for unsupported extensions or mismatched content signatures.

## Rules and side effects

The server validates extension and file signature, ignores browser MIME claims, stores the file under the invoice client's private attachments directory, and records SHA-256 metadata. The proof is associated with the exact payment ID. A failed metadata insert removes the published file. Existing payment records are never modified or duplicated by a proof upload.

## Example

POST /api/v1/payments/pay-123/proofs with multipart field file.

## Used by

PaymentModal and invoice payment history.
