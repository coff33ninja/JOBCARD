# GET /stock/couriers

List courier companies and their active service rate cards.

## ApiClient method
`listCouriers` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Optional query parameter: `includeArchived=true`.

## Response
- Status: `200 OK`
- Type: `Courier[]`

## Errors
| Status | Code | Condition |
|---|---|---|
| 500 | `INTERNAL_ERROR` | Database query failure |

## Rules and side effects
Read-only. Archived couriers are excluded by default.

## Example
`GET /api/v1/stock/couriers`

## Used by
Reserved for Inventory courier administration.
