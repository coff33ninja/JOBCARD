# GET /approvals/history

List recent non-pending approval requests and execution states for operational reconciliation.

## ApiClient method
`listApprovalHistory`

## MCP tool
`get_audit_log` provides associated audit events; this history endpoint is called by the JobCard UI.

## Request
Optional query parameter:
- `limit` (integer, 1–200, default 50): maximum number of recent records.

## Response
- Status: `200 OK`
- Type: `ActionApproval[]`
- Returns approved, rejected, expired, executing, executed and failed requests, newest first.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Limit is outside 1–200 or not an integer |

## Rules and side effects
- Pending requests are shown in `GET /approvals` and excluded here.
- An `executing` request may have been interrupted after the operation committed. Never replay it automatically.
- Inspect the affected document and audit history before taking manual corrective action.

## Example
`GET /api/v1/approvals/history?limit=50`

## Used by
JobCard > Approvals, Recent decisions and execution status.
