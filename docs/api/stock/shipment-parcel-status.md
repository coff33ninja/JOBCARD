# POST /stock/shipments/{id}/parcels/:parcelId/status

Advance an individual parcel through its courier lifecycle and post its freight when delivered.

## ApiClient method

`setPurchaseShipmentParcelStatus`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/shipments/{id}/parcels/{parcelId}/status`

```json
{
  "status": "delivered",
  "note": "Received and checked"
}
```

Requires the normal JobCard API authentication.

## Response

Returns the updated parcel, including its status history and any parcel-specific landed-cost allocations. HTTP status is `200 OK`.

## Errors

- `SHIPMENT_PARCEL_STATUS_CONFLICT`: transition is not permitted.
- `SHIPMENT_STOCK_ALREADY_ALLOCATED`: active stock allocations conflict with landed-cost posting.
- Validation errors for unknown parcel, invalid status or oversized note.
- Weight-basis errors if immutable stock weights are unavailable.

## Rules and side effects

Allowed transitions are booked to in-transit/cancelled, in-transit to delivered/exception/cancelled, and exception to in-transit/cancelled. Delivered and cancelled are terminal. Delivery atomically marks the parcel delivered, adds its actual freight charge to the receipt intake, calculates deterministic largest-remainder allocation for only the quantities in that parcel, writes immutable allocation snapshots, appends status history and records an audit event. Failure rolls back the entire operation. A parcel cannot post freight twice.

## Example

A shipment may contain two parcels with separate waybills and charges. Marking parcel one delivered posts only parcel one's freight and stock quantities; parcel two remains in transit and continues to block allocation of its still-unlanded stock.

## Used by

Procurement administration, Purchases tab, parcel tracking and landed-cost inventory valuation.
