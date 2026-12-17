# PUT /stock/courier-services/{id}

Update a courier service rate card.

## ApiClient method
`updateCourierService` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; JSON body uses the courier service create fields.

## Response
- Status: `200 OK`
- Type: `CourierService`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid rate-card values |
| 404 | `NOT_FOUND` | Service not found |
| 409 | `COURIER_ARCHIVED` | Courier must be restored |
| 409 | `COURIER_SERVICE_ARCHIVED` | Service must be restored |
| 409 | `NAME_ALREADY_EXISTS` | Duplicate service name |

## Rules and side effects
Rate-card update and audit event share one transaction.

## Example
`PUT /api/v1/stock/courier-services/service-example`

## Used by
Reserved for Inventory courier rate-card administration.
