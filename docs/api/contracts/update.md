# PUT /contracts/{id}

Update descriptive, date and amount fields for a non-terminal contract.

## ApiClient method
`updateContract` (implemented in HttpApi and MockApi; used by ContractsView).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; JSON body uses the contract create fields. Client ownership is immutable; status changes must use the status endpoint.

## Response
- Status: `200 OK`
- Type: `Contract`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid fields |
| 404 | `NOT_FOUND` | Contract does not exist |
| 409 | `CONTRACT_TERMINAL` | Contract ended or cancelled |
| 409 | `CONTRACT_CLIENT_IMMUTABLE` | Attempt to move contract to another client |
| 500 | `INTERNAL_ERROR` | Database or audit write failure |

## Rules and side effects
Writes a contract-updated audit event. Existing issued invoices are not rewritten.

## Example
`PUT /api/v1/contracts/contract-example`

## Used by
ContractsView uses this route to edit non-terminal contract metadata. Client association remains immutable.
