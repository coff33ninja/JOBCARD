# GET /stock/suppliers

List supplier master records.

## ApiClient method
`listSuppliers` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Optional query parameter: `includeArchived=true`.

## Response
- Status: `200 OK`
- Type: `Supplier[]`

## Errors
| Status | Code | Condition |
|---|---|---|
| 500 | `INTERNAL_ERROR` | Database query failure |

## Rules and side effects
Read-only. Archived suppliers are excluded unless explicitly requested.

## Example
`GET /api/v1/stock/suppliers?includeArchived=true`

## Used by
Reserved for Inventory supplier administration.
