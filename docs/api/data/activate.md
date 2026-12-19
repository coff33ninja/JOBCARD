# POST /data/activate

Switch JobCard to a previously imported and verified profile, then restart the desktop application.

## ApiClient method
`activateImportedProfile`

## MCP tool
`application-only` (not exposed through MCP)

## Request
JSON body:
```json
{"destination":"D:\\JobCard Imported Profile"}
```

## Response
- Status: `202 Accepted`
- JSON success message. The application restarts shortly after the response.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Destination is not an absolute path to a completed import profile or overlaps the active profile. |
| 503 | `PROFILE_ACTIVATION_UNAVAILABLE` | This server session cannot restart the desktop application. |

## Rules and side effects
The destination must contain `data/jobcard.sqlite`, `clients/`, `templates/` and `restore-config.json`. The current profile is not deleted or overwritten. The launcher configuration is updated to use the imported profile and the application restarts. If the configuration change fails, the old profile remains selected.

## Example
Request: `POST /api/v1/data/activate`

## Used by
Settings screen action shown after a successful profile import.
