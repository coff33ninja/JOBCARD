# POST /contracts/{id}/documents

## ApiClient method

uploadContractDocument(contractId, file, kind)

## MCP tool

not_exposed

## Request

Multipart form data:
- file: required PDF, PNG, JPEG or WebP file.
- kind: signed_contract, addendum, acceptance or other.

Maximum file size is 10 MiB. The request is authenticated by the existing API security middleware.

## Response

201 with safe document metadata for a new attachment; 200 with the original metadata when the same contract, document kind and file content are uploaded again. No filesystem path is returned.

## Errors

- 400 for missing/empty files, invalid kind or unsafe filename.
- 401 when bearer authentication is configured and missing/invalid.
- 404 when the contract does not exist.
- 413 when the upload exceeds the size limit.
- 415 for unsupported extensions or content signatures that do not match.
- 409 ATTACHMENT_INTEGRITY_FAILED when a matching existing attachment is present but its stored bytes fail verification.

## Rules and side effects

The server validates the file extension and content signature, ignores the browser MIME claim, generates a random stored filename, writes beneath private DataDir attachments storage, and records SHA-256 metadata. An identical retry for the same contract and kind returns the existing verified document instead of creating a duplicate. If the stored copy fails its integrity check, the request returns 409 rather than silently creating a second record. A failed metadata insert removes the newly published file. The UI must not retry by creating a new contract.

## Example

POST /api/v1/contracts/contract-123/documents with multipart fields file and kind=signed_contract.

## Used by

ContractsView secure document upload.
