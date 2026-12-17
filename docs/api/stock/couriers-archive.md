# POST /stock/couriers/{id}/archive

Archive a courier without deleting its rate-card history.

## ApiClient method
`archiveCourier` (HTTP route implemented; frontend ApiClient wrapper not yet added).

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
Existing courier services remain. New rate-card services are blocked until the courier is restored.

## Example
`POST /api/v1/stock/couriers/courier-example/archive`

## Used by
Reserved for Inventory courier administration.
