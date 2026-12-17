# GET /contracts/{id}

Read one contract and its currently recorded document metadata.

## ApiClient method
`getContract` (HTTP handler available; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id` is required.

## Response
- Status: `200 OK`
- Type: `Contract`

## Errors
| Status | Code | Condition |
|---|---|---|
| 404 | `NOT_FOUND` | Contract does not exist |
| 500 | `INTERNAL_ERROR` | Database query failure |

## Rules and side effects
Read-only. Contract-document metadata may be empty. This endpoint does not stream files.

## Example
`GET /api/v1/contracts/contract-example`

## Used by
No production UI currently calls this route.
