# POST /services/{id}/restore

Restore an archived catalogue service.

## ApiClient method

`setServiceActive`

## MCP tool

`not_exposed`. The catalogue administration screen uses the HTTP API.

## Request

Path parameter `id` is the service ID. No body is required.

## Response

`200 OK` with the updated service (`active: true`).

## Errors

- `404 NOT_FOUND` when the service does not exist.
- `500 INTERNAL_ERROR` when the change cannot be committed.

## Rules and side effects

- Restored services return to the normal picker and can be selected again.
- Existing document snapshots are unchanged.
- The service record, price history and usage history are retained.
- An audit event is written with the state change.

## Example

```http
POST /api/v1/services/svc-123/restore
```

## Used by

- Service catalogue administration
