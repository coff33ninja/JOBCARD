# POST /services/{id}/archive

Archive a service without deleting its history.

## ApiClient method

`setServiceActive`

## MCP tool

`not_exposed`. The catalogue administration screen uses the HTTP API.

## Request

Path parameter `id` is the service ID. No body is required.

## Response

`200 OK` with the updated service (`active: false`).

## Errors

- `404 NOT_FOUND` when the service does not exist.
- `500 INTERNAL_ERROR` when the change cannot be committed.

## Rules and side effects

- Archived services disappear from the normal picker and quick-pick results.
- Existing documents retain their immutable service text and price snapshots.
- The service record, price history and usage history are retained.
- An audit event is written with the state change.

## Example

```http
POST /api/v1/services/svc-123/archive
```

## Used by

- Service catalogue administration
