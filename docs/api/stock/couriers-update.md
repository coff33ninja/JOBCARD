# PUT /stock/couriers/{id}

Update an active courier company.

## ApiClient method
`updateCourier` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; JSON body uses courier create fields.

## Response
- Status: `200 OK`
- Type: `Courier`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid fields |
| 404 | `NOT_FOUND` | Courier not found |
| 409 | `COURIER_ARCHIVED` | Restore before editing |
| 409 | `NAME_ALREADY_EXISTS` | Duplicate courier name |

## Rules and side effects
Writes an audit event.

## Example
`PUT /api/v1/stock/couriers/courier-example`

## Used by
Reserved for Inventory courier administration.
