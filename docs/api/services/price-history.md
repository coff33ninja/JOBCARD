# GET /services/{id}/price-history

List recorded price and price-basis changes for a catalogue service.

## ApiClient method

`listServicePriceHistory`

## MCP tool

`not_exposed`. The catalogue administration screen uses this endpoint.

## Request

Path parameter `id` is the service ID. No body is required.

## Response

`200 OK` with history rows containing price basis, nullable price cents, timestamp and change note, newest first.

## Errors

- `404 NOT_FOUND` when the service does not exist.
- `500 INTERNAL_ERROR` when history cannot be loaded.

## Rules and side effects

- History is append-only and cannot be edited through this API.
- Only actual price or price-basis changes create rows.
- Existing issued document snapshots are not affected by catalogue edits.

## Example

```http
GET /api/v1/services/svc-123/price-history
```

## Used by

- Service catalogue administration
