# PUT /stock/suppliers/{id}

Update an active supplier.

## ApiClient method
`updateSupplier` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; JSON body uses the supplier create fields.

## Response
- Status: `200 OK`
- Type: `Supplier`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid fields |
| 404 | `NOT_FOUND` | Supplier not found |
| 409 | `SUPPLIER_ARCHIVED` | Supplier must be restored before editing |
| 409 | `NAME_ALREADY_EXISTS` | Duplicate supplier name |

## Rules and side effects
Writes an audit event. Supplier identity is retained by stock intake references.

## Example
`PUT /api/v1/stock/suppliers/supplier-example`

## Used by
Reserved for Inventory supplier administration.
