# POST /stock/suppliers/{id}/archive

Archive a supplier without deleting its history.

## ApiClient method
`archiveSupplier` (HTTP route implemented; frontend ApiClient wrapper not yet added).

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
Supplier and stock-intake history remain. New purchases against an archived supplier are rejected.

## Example
`POST /api/v1/stock/suppliers/supplier-example/archive`

## Used by
Reserved for Inventory supplier administration.
