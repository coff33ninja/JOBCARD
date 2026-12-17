# POST /stock/couriers/{id}/services

Add a service rate card to an active courier.

## ApiClient method
`createCourierService` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
Path parameter `id`; JSON fields: name, pricingModel (flat, per_kg, per_km, zone, percent_value, manual), baseCents, perKgCents, perKmCents, minimumCents, optional freeOverCents, fuelSurchargePercent, zone and notes.

## Response
- Status: `201 Created`
- Type: `CourierService`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid rate-card values |
| 404 | `NOT_FOUND` | Courier not found |
| 409 | `COURIER_ARCHIVED` | Courier must be restored |
| 409 | `NAME_ALREADY_EXISTS` | Duplicate service name for this courier |

## Rules and side effects
The create and audit event share one transaction. Actual shipment costs remain authoritative over rate-card estimates.

## Example
`POST /api/v1/stock/couriers/courier-example/services`

## Used by
Reserved for Inventory courier rate-card administration.
