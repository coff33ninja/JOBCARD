# POST /approvals/{id}/decision

Approve or reject one pending MCP action request from the JobCard application.

## ApiClient method
`decideActionApproval`

## MCP tool
`execute_approved_action` executes the approved request after this app endpoint records the human decision.

## Request
Path parameter:
- `id` (string, required): opaque approval request ID.

JSON body:
- `approve` (boolean, required): `true` to approve the exact request or `false` to reject it.

## Response
- Status: `200 OK`
- Type: `ActionApproval`
- Returns the updated approval state.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid JSON body |
| 409 | `APPROVAL_NOT_PENDING` | Request was already decided, expired or is no longer pending |
| 401 | `UNAUTHORIZED` | Configured bearer token is missing or invalid |
| 403 | `FORBIDDEN_ORIGIN` | Browser request originated from a disallowed site |

## Rules and side effects
- Only the application API can record a decision. MCP caller-supplied `confirm` values are not authorization.
- Approval is bound to the exact immutable payload and a snapshot of the affected record.
- The request expires after 15 minutes and can be claimed only once.
- If the target record changes after approval, execution is refused and the request is marked failed.
- A decision cannot be changed after it is recorded.

## Example
`POST /api/v1/approvals/apr-{opaque-id}/decision`

```json
{ "approve": true }
```

## Used by
JobCard > Approvals.
