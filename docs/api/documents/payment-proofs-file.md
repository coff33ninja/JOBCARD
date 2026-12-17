# GET /payment-proofs/{id}/file

## ApiClient method

getPaymentProofFile(id)

## MCP tool

not_exposed

## Request

No request body. Proof ID is part of the path.

## Response

The original file bytes with validated MIME type and safe inline content disposition.

## Errors

- 401 when bearer authentication is configured and missing/invalid.
- 404 when proof metadata or the file is unavailable.
- 409 when file size, SHA-256 or content signature fails integrity validation.

## Rules and side effects

The handler verifies the resolved path remains inside private attachment storage, rejects symlink escapes and non-regular files, verifies the stored size/hash/signature, and sends nosniff, restrictive sandbox CSP and private no-store headers.

## Example

GET /api/v1/payment-proofs/proof-123/file

## Used by

Invoice payment history preview/download.
