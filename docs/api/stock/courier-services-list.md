# GET /stock/couriers/{id}/services

List a courier's service rate cards.

## ApiClient method
`listCourierServices` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; optional query parameter `includeArchived=true`.

## Response
- Status: `200 OK`
- Type: `CourierService[]`

## Errors
| Status | Code | Condition |
|---|---|---|
| 404 | `NOT_FOUND` | Courier not found |
| 500 | `INTERNAL_ERROR` | Database query failure |

## Rules and side effects
Read-only. Pricing models are calculator hints; shipment actual costs must be recorded separately.

## Example
`GET /api/v1/stock/couriers/courier-example/services`

## Used by
Reserved for Inventory courier rate-card administration.
