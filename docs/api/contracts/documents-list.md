# GET /contracts/{id}/documents

## ApiClient method

listContractDocuments(contractId)

## MCP tool

not_exposed

## Request

No request body. The contract ID is part of the path.

## Response

An array of safe document metadata: ID, contract ID, kind, original filename, MIME type, size, SHA-256 and upload timestamp. The private storage path is never returned.

## Errors

- 404 when the contract does not exist.
- 500 for an unexpected storage/database failure.

## Rules and side effects

This endpoint lists metadata only. It does not read or expose file bytes or filesystem paths.

## Example

GET /api/v1/contracts/contract-123/documents

## Used by

ContractsView document list.
