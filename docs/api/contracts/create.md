# POST /contracts

Create a contract for an active client.

## ApiClient method
`createContract` (implemented in HttpApi and MockApi; used by ContractsView).

## MCP tool
`not_exposed`

## Request
JSON body: `clientId`, `title`, `status` (optional, defaults to draft), `startDate`, optional `endDate`, `billingCycle`, optional `billingDay`, `amountCents`, optional `description` and `notes`.

## Response
- Status: `201 Created`
- Type: `Contract`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid dates, cycle, billing day, amount or text |
| 404 | `NOT_FOUND` | Client is missing or archived |
| 500 | `INTERNAL_ERROR` | Database or audit write failure |

## Rules and side effects
Creates an audit event in the same transaction. New contracts start as draft or active. This route does not create invoices or schedule billing.

## Example
`POST /api/v1/contracts` with `{"clientId":"cli-example","title":"Monthly support","status":"active","startDate":"2026-09-01","billingCycle":"monthly","billingDay":1,"amountCents":20000}`.

## Used by
ContractsView creates contract records through this route. Attachments are not uploaded through contract creation.
