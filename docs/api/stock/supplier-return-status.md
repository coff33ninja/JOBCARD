# POST /stock/returns/{id}/status

## ApiClient method

`setSupplierReturnStatus(id, status, note)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/returns/{id}/status`

Used for supplier approval, supplier acceptance/rejection and cancellation before a courier booking exists.

```json
{
  "status": "approved",
  "note": "Supplier approved the RMA"
}
```

## Response

Returns the updated supplier return, including its complete status history.

## Errors

- `NOT_FOUND`: return does not exist.
- `INVALID_RETURN_TRANSITION`: transition is not allowed.
- `COURIER_DISPATCH_REQUIRED`: courier collection must be recorded through the courier dispatch workflow before the return can be marked dispatched.
- `CANCEL_DISPATCH_FIRST`: cancel an existing booked courier dispatch before cancelling the supplier return.

## Rules and side effects

Allowed transitions:
- `requested` → `approved` or `cancelled`
- `approved` → `cancelled` (or `dispatched` only after courier collection has been recorded)
- `dispatched` → `accepted` or `rejected`
- `accepted` → `credited` through credit-note linking, or `rejected`

Every transition requires a note of 1-1,000 characters. Terminal states cannot be reopened. Requested and approved quantities are reserved. Courier collection atomically moves the return to dispatched and removes stock from on-hand quantity. Rejection after dispatch restores the quantity; cancellation is only allowed before courier collection.

Courier booking and tracking are handled by:
- `POST /stock/returns/{id}/dispatch`
- `POST /stock/return-dispatches/{id}/status`

Status and event are committed in one transaction. Return details cannot be edited; event history is append-only and mirrored to the audit log.

## Example

Approving a requested return does not change on-hand stock. Booking a courier also leaves stock reserved. Recording courier collection moves the return to dispatched and reduces on-hand stock.

## Used by

Purchases view supplier return and courier lifecycle controls.
