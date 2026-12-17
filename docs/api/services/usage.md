# GET /services/usage

Return the most frequently selected active services for quick-pick controls.

## ApiClient method

`listServiceUsage`

## MCP tool

`not_exposed`. The document editor uses this endpoint for service-picker quick picks.

## Request

No parameters. The server returns up to eight ranked entries.

## Response

`200 OK` with `serviceId`, selection `count` and `lastUsedAt` for each ranked service.

## Errors

- `500 INTERNAL_ERROR` when usage data cannot be loaded.

## Rules and side effects

- Usage is recorded in the same transaction as adding a service to a draft.
- Events contain only service, document, quantity and timestamp. No client name or contact details are stored.
- Events are append-only and are not deleted when the service is archived.
- Ranking uses selection frequency, then most recent use.

## Example

```http
GET /api/v1/services/usage
```

## Used by

- Service catalogue quick picks
