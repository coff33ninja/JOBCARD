# POST /stock/returns/{id}/dispatch

## ApiClient method

`createSupplierReturnDispatch(returnId, input, idempotencyKey)`

## MCP tool

`not_exposed`

## Request

`POST /api/v1/stock/returns/{id}/dispatch`

Requires `Idempotency-Key` with 8-128 valid characters.

```json
{
  "courierId": "courier-123",
  "courierServiceId": "courier-service-123",
  "waybill": "RET-2026-001",
  "expectedDeliveryAt": "2026-12-20T12:00:00Z",
  "notes": "Return under supplier RMA"
}
```

`courierServiceId`, `expectedDeliveryAt` and `notes` are optional.

## Response

Returns the booked dispatch with courier/service details, waybill, timestamps, initial `booked` event and proof metadata.

## Errors

- `NOT_FOUND`: supplier return does not exist.
- `RETURN_NOT_APPROVED`: return must be approved before booking.
- `VALIDATION_FAILED`: courier/service, waybill, timestamp or idempotency key is invalid.
- `IDEMPOTENCY_KEY_REUSED`: key was used for a different dispatch.
- `DISPATCH_ALREADY_EXISTS`: this return already has a dispatch.
- `WAYBILL_ALREADY_USED`: this courier waybill is already assigned to another return.

## Rules and side effects

- Courier and service must be active; a selected service must belong to the selected courier.
- Waybill is unique per courier.
- Dispatch metadata is immutable after booking.
- Identical retries return the original dispatch; changed payload reuse is rejected.
- Booking alone does not reduce stock. Courier collection performs the supplier-return transition to `dispatched`.

## Example

```http
POST /api/v1/stock/returns/return-123/dispatch
Idempotency-Key: return-dispatch-20261218-001
Content-Type: application/json
```

## Used by

Purchases view courier booking form for an approved supplier return.
