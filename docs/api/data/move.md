# POST /data/move

Move the active JobCard data directory to a new location and restart the application.

## ApiClient method
moveDataLocation

## MCP tool
application-only (not exposed through MCP)

## Request
JSON body:
{"destination":"D:\\JobCard Data"}

The destination must be an absolute path to a new or empty directory, separate from the active data, client and template directories.

## Response
- Status: 202 Accepted
- The application creates and verifies a full-profile safety archive, closes SQLite, moves the complete data directory, updates saved paths and restarts.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | VALIDATION_FAILED | Relative path, overlapping active directory, non-directory destination or non-empty destination. |
| 503 | DATA_MOVE_UNAVAILABLE | This server session cannot restart the desktop application. |

## Rules and side effects
The existing source is retained until the copy succeeds. Cross-volume copies are verified file-by-file with SHA-256. The pre-move full-profile archive is verified before shutdown. Client files and templates configured inside the data directory move with it; separately configured directories remain in place. A failed move attempts to restart using the previous configuration.

## Example
POST /api/v1/data/move with an absolute destination path.

## Used by
Settings screen Data Storage Location section.
