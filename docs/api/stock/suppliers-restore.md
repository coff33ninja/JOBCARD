# POST /stock/suppliers/{id}/restore

Restore an archived supplier.

## ApiClient method
`restoreSupplier` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; empty JSON body.

## Response
- Status: `200 OK`
- Type: `Supplier`

## Errors
| Status | Code | Condition |
|---|---|---|
| 404 | `NOT_FOUND` | Supplier not found |
| 500 | `INTERNAL_ERROR` | Database or audit failure |

## Rules and side effects
Restores the existing record and preserves its original identity and stock-intake links.

## Example
`POST /api/v1/stock/suppliers/supplier-example/restore`

## Used by
Reserved for Inventory supplier administration.
