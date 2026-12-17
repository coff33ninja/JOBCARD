# POST /stock/courier-services/{id}/restore

Restore an archived courier service rate card.

## ApiClient method
`restoreCourierService` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; empty JSON body.

## Response
- Status: `200 OK`
- Type: `CourierService`

## Errors
| Status | Code | Condition |
|---|---|---|
| 404 | `NOT_FOUND` | Service not found |
| 500 | `INTERNAL_ERROR` | Database or audit failure |

## Rules and side effects
Restores the existing rate card without creating a duplicate.

## Example
`POST /api/v1/stock/courier-services/service-example/restore`

## Used by
Reserved for Inventory courier rate-card administration.
