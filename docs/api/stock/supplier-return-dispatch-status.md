# POST /stock/return-dispatches/{id}/status

## ApiClient method

`setSupplierReturnDispatchStatus(id, status, note)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/return-dispatches/{id}/status`

```json
{
  "status": "collected",
  "note": "Courier collected the parcel"
}
```

Supported statuses: `collected`, `in_transit`, `delivered`, `exception`, `cancelled`.

## Response

Returns the updated dispatch, timestamps, immutable dispatch events and proof metadata.

## Errors

- `NOT_FOUND`: dispatch does not exist.
- `INVALID_DISPATCH_TRANSITION`: requested status is not valid from the current state.
- `INVALID_RETURN_TRANSITION`: associated supplier return could not move to the required state.

## Rules and side effects

- `booked` can move to `collected` or `cancelled`.
- `collected` can move to `in_transit`, `delivered` or `exception`.
- `in_transit` can move to `delivered` or `exception`; `exception` can resume transit or be delivered.
- Collection atomically marks the supplier return as `dispatched` and removes the returned quantity from on-hand stock.
- Cancelling a booked dispatch atomically cancels the approved return and releases its reservation.
- Delivery records courier delivery to the supplier. Supplier acceptance/rejection remains a separate supplier decision.
- Every status transition requires a note and is retained in immutable history.

## Example

```http
POST /api/v1/stock/return-dispatches/dispatch-123/status
Content-Type: application/json
```

## Used by

Purchases view courier progress controls.
