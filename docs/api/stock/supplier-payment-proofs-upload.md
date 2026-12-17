# POST /stock/supplier-invoices/:invoiceId/payments/:paymentId/proofs

## ApiClient method

uploadSupplierPaymentProof.

## MCP tool

not_exposed.

## Request

Multipart form field file. Maximum 10 MB. PDF, PNG, JPEG and WebP only.

## Response

HTTP 201 with proof metadata; identical content retries return HTTP 200 and the existing record.

## Errors

400 INVALID_MULTIPART, FILE_REQUIRED, INVALID_FILENAME or EMPTY_FILE; 413 UPLOAD_TOO_LARGE; 415 UNSUPPORTED_MEDIA_TYPE; 404 NOT_FOUND for unknown/mismatched payment.

## Rules and side effects

File content is sniffed, SHA-256 recorded, written privately and atomically, and deduplicated only after verifying the existing file. Payment must belong to the invoice in the route.

## Example

multipart/form-data with file field.

## Used by

Procurement Purchases tab supplier invoice and payment panels.
