# POST /stock/couriers/{id}/restore

Restore an archived courier.

## ApiClient method
`restoreCourier` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; empty JSON body.

## Response
- Status: `200 OK`
- Type: `Courier`

## Errors
| Status | Code | Condition |
|---|---|---|
| 404 | `NOT_FOUND` | Courier not found |
| 500 | `INTERNAL_ERROR` | Database or audit failure |

## Rules and side effects
Restores the existing courier and retains all historical rate cards.

## Example
`POST /api/v1/stock/couriers/courier-example/restore`

## Used by
Reserved for Inventory courier administration.
