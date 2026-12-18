# GET /stock/return-dispatches

## ApiClient method

`listSupplierReturnDispatches()`

## MCP tool

`not_exposed`

## Request

`GET /api/v1/stock/return-dispatches`

## Response

Returns courier dispatches newest first. Each record includes supplier return ID, courier and optional service, waybill, booking/collection/expected/delivery timestamps, current status, append-only event history and uploaded proof metadata.

## Errors

- `INTERNAL_ERROR`: dispatch register could not be read.

## Rules and side effects

- Read-only.
- A supplier return can have one courier dispatch record.
- Only approved returns can be booked.
- Proof metadata is included; stored file paths are never exposed.

## Example

```http
GET /api/v1/stock/return-dispatches
```

## Used by

Purchases view supplier-return courier tracking.
