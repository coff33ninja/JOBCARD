# GET /backup/export

Download a verified portable full-profile backup archive.

## ApiClient method
`exportFullBackup`

## MCP tool
`application-only` (not exposed through MCP)

## Request
No query parameters or body required.

## Response
- Status: `200 OK`
- Content type: `application/zip`
- Downloads a ZIP containing the SQLite snapshot, data-directory files and attachments, client files, templates, and a versioned manifest with SHA-256 checksums.

## Errors
| Status | Code | Condition |
|---|---|---|
| 500 | `EXPORT_FAILED` | Snapshot, archive creation, verification, or streaming failed. |

## Rules and side effects
The active database is snapshotted with SQLite `VACUUM INTO`. Live WAL and SHM sidecars are not copied. The active profile is not changed. The archive is independently verified before it is streamed.

## Example
Request: `GET /api/v1/backup/export`

Response: ZIP attachment named `jobcard-full-backup-YYYYMMDD-HHMMSS.zip`.

## Used by
Settings screen Import & Export Business Data section.
