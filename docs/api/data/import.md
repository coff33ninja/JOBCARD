# POST /data/import

Import a JobCard full-profile archive or an existing JobCard SQLite database into a new profile folder.

## ApiClient method
`importData`

## MCP tool
`application-only` (not exposed through MCP)

## Request
Multipart form data:
- `file`: JobCard full-backup ZIP or SQLite database.
- `destination`: absolute path to a new, unused profile directory.

## Response
- Status: `200 OK`
- JSON describing the new profile's destination, data, client and template directories.
- SQLite-only imports also include source and target schema versions.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Unsupported file, invalid path, corrupt archive/database, invalid migration ledger, or unsafe destination. |
| 500 | `IMPORT_FAILED` | Import workspace or extraction could not be completed. |

## Rules and side effects
Full-profile archives are verified for format, manifest, entry uniqueness, path safety, sizes, SHA-256 checksums and SQLite integrity before extraction. The extracted database is upgraded using only registered forward migrations and checked for SQLite integrity and foreign-key violations.

SQLite-only imports preserve the original file and migrate an isolated copy. Close the old JobCard version cleanly before selecting a raw SQLite file so SQLite can checkpoint any WAL sidecar; a raw upload contains only the selected database file. The source must contain the expected JobCard clients and documents tables. Legacy databases without a migration ledger are accepted through the legacy baseline migration path; future schema versions, non-contiguous ledgers and migration-name mismatches are rejected.

The active profile is never overwritten or merged. The destination must not exist and must be separate from the active data, client and template roots. A SQLite-only import does not include attachments, client files or templates; use a full-profile ZIP to preserve those.

## Example
Request: `POST /api/v1/data/import` with multipart fields `file` and `destination`.

## Used by
Settings screen Import & Export Business Data section.
