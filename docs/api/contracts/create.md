# POST /contracts

Create a contract for an active client.

## ApiClient method
`createContract` (implemented in HttpApi and MockApi; used by ContractsView).

## MCP tool
`not_exposed`

## Request
JSON body: `clientId`, `title`, `status` (optional, defaults to draft), `startDate`, optional `endDate`, `billingCycle`, optional `billingDay`, `amountCents`, optional `description` and `notes`.

Required HTTP header: `Idempotency-Key`. Keys must be 8-128 ASCII letters, digits, or `.`, `_`, `:`, `-` characters. The key is a header, not a JSON-body field.

## Response
- Status: `201 Created`
- Type: `Contract`
- A matching retry returns the original contract, including its original ID.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `IDEMPOTENCY_KEY_REQUIRED` | Idempotency-Key header is missing |
| 400 | `VALIDATION_FAILED` | Invalid contract details or idempotency key |
| 404 | `NOT_FOUND` | Client is missing or archived |
| 409 | `IDEMPOTENCY_KEY_REUSED` | The same key was already used with different normalized contract details |
| 409 | `IDEMPOTENCY_TARGET_DELETED` | The original contract for this key has since been deleted; use a new key for a new contract |
| 500 | `INTERNAL_ERROR` | Database or audit write failure |

## Rules and side effects
Contract creation, its audit event and the immutable idempotency record are committed in one SQLite transaction. The request fingerprint is calculated from the normalized contract input and excludes the key itself. Reusing a key with the same request returns the original contract without creating another row or audit event. Reusing it with changed details is rejected with HTTP 409. The retry record is deliberately not foreign-key-coupled to the contract, so deletion cannot make an old key silently create a replacement. The endpoint rejects a missing header with `400 IDEMPOTENCY_KEY_REQUIRED`. New contracts start as draft or active. This route does not create invoices or schedule billing.

The Contracts screen retains the same key while retrying an unchanged create request after an uncertain response. Editing the request after a failed attempt causes the next submission to use a new key.

## Example
```http
POST /api/v1/contracts
Content-Type: application/json
Idempotency-Key: contract-create-2026-0001

{"clientId":"cli-example","title":"Monthly support","status":"active","startDate":"2026-09-01","billingCycle":"monthly","billingDay":1,"amountCents":20000}
```

## Used by
ContractsView creates contract records through this route. Attachments are uploaded separately through the contract-document endpoints.
