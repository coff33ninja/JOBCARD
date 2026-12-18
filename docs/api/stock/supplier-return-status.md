# POST /stock/returns/{id}/status

## ApiClient method

`setSupplierReturnStatus(id, status, note)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/returns/{id}/status`

```json
{
  "status": "dispatched",
  "note": "Courier collected the approved RMA parcel"
}
```

## Response

Returns the updated supplier return, including its complete status history.

## Errors

- `NOT_FOUND`: return does not exist.
- `INVALID_RETURN_TRANSITION`: transition is not allowed.
- `INSUFFICIENT_AVAILABLE_STOCK`: inventory guard rejected the request.

## Rules and side effects

Allowed transitions:
- `requested` → `approved` or `cancelled`
- `approved` → `dispatched` or `cancelled`
- `dispatched` → `accepted` or `rejected`
- `accepted` → `credited` through credit-note linking, or `rejected`

Every transition requires a note of 1-1,000 characters. Terminal states cannot be reopened. Requested and approved quantities are reserved. Dispatch removes stock from on-hand quantity. Rejection after dispatch restores the quantity; cancellation is only allowed before dispatch.

Status and event are committed in one transaction. Return details cannot be edited; event history is append-only and mirrored to the audit log.

## Example

Approving a requested return does not change on-hand stock, but keeps the quantity reserved. Dispatch reduces on-hand stock.

## Used by

Purchases view supplier return lifecycle controls.
