# GET /api/v1/attachments/diagnostics

## ApiClient method

No frontend ApiClient method. This is an operator diagnostics endpoint.

## MCP tool

No MCP tool. Diagnostics are available through the authenticated HTTP API.

## Request

`GET /api/v1/attachments/diagnostics`

No request body or query parameters.

## Response

Returns a read-only integrity report:

```json
{
  "checkedRecords": 12,
  "orphanFiles": 1,
  "findings": [
    { "kind": "contract", "recordId": "doc-...", "issue": "missing_file" },
    { "kind": "file", "issue": "orphan_file", "pathHash": "..." }
  ]
}
```

Finding issue values include `missing_file`, `unreadable_file`, `unsafe_path`, `unsafe_file_type`, `size_mismatch`, `hash_mismatch`, and `orphan_file`. Orphan paths are represented only by a SHA-256 fingerprint; the endpoint never returns filesystem paths or original filenames.

## Errors

- `401 UNAUTHORIZED` when the configured bearer token is missing or invalid.
- `500 INTERNAL_ERROR` when the database or attachment scan cannot be completed.

## Rules and side effects

- Uses the existing API security middleware.
- Checks both contract documents and payment proofs.
- Verifies recorded files are regular files with the recorded size and SHA-256.
- Detects unreferenced regular files beneath `DataDir/attachments`.
- Does not delete, move, repair, or rewrite any file or database row. Findings require deliberate operator review.

## Example

```powershell
Invoke-RestMethod -Headers @{ Authorization = "Bearer $env:JOBCARD_API_TOKEN" } `
  http://127.0.0.1:8080/api/v1/attachments/diagnostics
```

## Used by

Operator maintenance and pre-release integrity checks. No user-facing screen currently invokes this endpoint.
