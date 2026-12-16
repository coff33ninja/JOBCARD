# GET /backup/status

Read the current automatic backup configuration and last-run status.

## ApiClient method
`getBackupStatus`

## MCP tool
`application-only` (not exposed through MCP)

## Request
No query parameters or body required.

## Response
- Status: `200 OK`
- Type: `BackupStatus`
- Fields: `enabled`, `running`, optional `lastAttemptAt`, `lastSuccessAt`, `nextRunAt`, `lastBackup`, optional safe `lastError`, and `retainedCount`.
- Times are UTC RFC 3339 timestamps.

## Errors
| Status | Code | Condition |
|---|---|---|
| 200 | - | Status returned. If settings cannot be read, the status includes a safe error and reports the schedule as disabled. |

## Rules and side effects
Read-only. The endpoint does not start a backup. The scheduler runs while the JobCard application process is running.

## Example
Request: `GET /api/v1/backup/status`

Response:
```json
{
  "enabled": true,
  "running": false,
  "lastAttemptAt": "2026-12-16T17:51:20Z",
  "lastSuccessAt": "2026-12-16T17:51:20Z",
  "nextRunAt": "2026-12-17T17:51:20Z",
  "lastBackup": "jobcard-20261216-175120.zip",
  "retainedCount": 1
}
```

## Used by
Settings screen backup status panel.
