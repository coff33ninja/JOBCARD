# POST /stock/shipments/{id}/status

## ApiClient method

`setPurchaseShipmentStatus`.

## MCP tool

`not_exposed`.

## Request

`POST /api/v1/stock/shipments/{id}/status`.

Body: `{ "status": "in_transit", "note": "Collected by courier" }`. The note is optional and limited to 1,000 characters.

## Response

Returns HTTP 200 and the updated shipment, complete immutable status history, and any landed-cost allocations.

## Errors

- `404 NOT_FOUND` for an unknown shipment.
- `409 SHIPMENT_STATUS_CONFLICT` for an invalid or repeated transition.
- `400 VALIDATION_FAILED` for an overlong note or invalid landed-cost inputs.
- Database/audit failures return the normal safe API error response and roll back the operation.

## Rules and side effects

Allowed transitions are `booked -> in_transit|cancelled`, `in_transit -> delivered|exception|cancelled`, and `exception -> in_transit|cancelled`. Delivered and cancelled are terminal.

On delivery, the actual courier charge is allocated across receipt stock items by received extended purchase value using deterministic integer-cent largest-remainder allocation. Intake courier cost, stock-item courier allocations, shipment status, status event and audit event are one transaction. A failure rolls all of them back. Shipment status history and cost-allocation rows are append-only.

## Example

```json
{ "status": "delivered", "note": "Signed for at receiving desk" }
```

## Used by

The Procurement administration Purchases tab and backend shipment tests, including audit-failure rollback.
