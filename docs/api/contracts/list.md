# GET /contracts

List contracts, optionally filtered by status and client.

## ApiClient method
`listContracts` (implemented in HttpApi and MockApi; used by ContractsView).

## MCP tool
`not_exposed`

## Request
Optional query parameters: `status` and `clientId`.

## Response
- Status: `200 OK`
- Type: `Contract[]`
- Includes contract and client names; list rows have an empty documents array.

## Errors
| Status | Code | Condition |
|---|---|---|
| 500 | `INTERNAL_ERROR` | Database query failure |

## Rules and side effects
Read-only. No billing or invoice is generated from a contract.

## Example
`GET /api/v1/contracts?status=active&clientId=cli-example`

## Used by
ContractsView uses this route for searchable and status-filtered contract listing.
