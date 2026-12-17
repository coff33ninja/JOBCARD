# POST /contracts/{id}/status

Change the lifecycle state of a contract.

## ApiClient method
`setContractStatus` (implemented in HttpApi and MockApi; used by ContractsView).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; JSON body: `{"status":"paused"}`. Supported target states: active, paused, ended, cancelled.

## Response
- Status: `200 OK`
- Type: `Contract`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Unsupported target status |
| 404 | `NOT_FOUND` | Contract does not exist |
| 409 | `INVALID_CONTRACT_TRANSITION` | Transition is not allowed |
| 500 | `INTERNAL_ERROR` | Database or audit write failure |

## Rules and side effects
Allowed transitions: draft to active/cancelled; active to paused/ended/cancelled; paused to active/ended/cancelled. Ended and cancelled are terminal. Each real transition writes an audit event; repeating the current status is a no-op.

## Example
`POST /api/v1/contracts/contract-example/status` with `{"status":"paused"}`.

## Used by
ContractsView uses this route for permitted draft/active/paused/ended/cancelled lifecycle transitions.
