# POST /backup/run

Create a backup immediately, verify its archive, and apply the configured verified-archive retention policy.

## ApiClient method
`runBackup`

## MCP tool
`application-only` (not exposed through MCP)

## Request
No body required.

## Response
- Status: `200 OK`
- Type: object containing `success`, `createdAt`, `entries`, and the resulting `status` object.
- The returned status includes the latest successful archive name and verified retained count.

## Errors
| Status | Code | Condition |
|---|---|---|
| 500 | `BACKUP_FAILED` | Backup creation, verification, or retention failed. Read the safe message and inspect GET /backup/status. |
| 503 | `BACKUP_UNAVAILABLE` | Backup manager is not configured. |

## Rules and side effects
Creates a SQLite-consistent snapshot and archives configured application data, client files, and editable templates. The archive is independently verified before it is reported as successful. Retention only considers archives that pass verification and always keeps the newly created archive. A manual run is permitted even when automatic scheduling is disabled, provided a valid destination and retention policy are configured.

This endpoint can take time for large datasets. The manager serializes manual and scheduled runs to prevent overlapping backup/retention operations. The backup destination must be separate from every source directory.

## Example
Request: `POST /api/v1/backup/run`

Response:
```json
{
  "success": true,
  "createdAt": "2026-12-16T17:51:20Z",
  "entries": 5,
  "status": {
    "enabled": true,
    "running": false,
    "lastSuccessAt": "2026-12-16T17:51:20Z",
    "lastBackup": "jobcard-20261216-175120.zip",
    "retainedCount": 1
  }
}
```

## Used by
Settings screen manual backup action.
