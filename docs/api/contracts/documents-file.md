# GET /contract-documents/{id}/file

## ApiClient method

getContractDocumentFile(id)

## MCP tool

not_exposed

## Request

No request body. The document ID is part of the path.

## Response

The original file bytes with the validated stored MIME type and a safe inline content disposition.

## Errors

- 401 when bearer authentication is configured and missing/invalid.
- 404 when the metadata row or file is unavailable.
- 409 when stored bytes fail the size, SHA-256 or content-signature integrity check.

## Rules and side effects

The handler resolves the metadata row first, verifies path containment beneath the private attachments root, rejects symlink escapes, verifies integrity, and sends nosniff, restrictive CSP and private no-store headers. Files are never served from the frontend static directory.

## Example

GET /api/v1/contract-documents/doc-123/file

## Used by

ContractsView preview and download controls.
