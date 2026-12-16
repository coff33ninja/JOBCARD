# GET /approvals

List pending consequential actions requested by the MCP server. This endpoint is used by the JobCard Approvals screen.

## ApiClient method
`listActionApprovals`

## MCP tool
`execute_approved_action` consumes the approved request after the user has decided in the app. This listing endpoint is called by the JobCard UI.

## Request
No parameters.

## Response
- Status: `200 OK`
- Type: `ActionApproval[]`
- Includes immutable operation parameters and the affected record snapshot for review.
- Only pending, unexpired requests are returned. Expired pending requests are transitioned to `expired`.

## Errors
| Status | Code | Condition |
|---|---|---|
| 500 | `INTERNAL_ERROR` | Approval queue could not be read |

## Rules and side effects
- Requests are created by consequential MCP tools and shared through the SQLite database.
- The user must inspect the operation parameters and target snapshot in JobCard before deciding.
- Each request expires after 15 minutes.
- The approval screen is protected by the same local-host, Origin and optional bearer-token guards as the rest of the API.

## Example
`GET /api/v1/approvals` returns a list of pending approval requests.

## Used by
JobCard > Approvals.
