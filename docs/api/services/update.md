# PUT /services/{id}

Update editable service catalogue content. Service code and ID remain stable.

## ApiClient method

`updateService`

## MCP tool

`not_exposed`. The catalogue administration screen uses the HTTP API.

## Request

Path parameter `id` is the service ID. The JSON body contains name, category, delivery mode, price basis and cents, unit, duration, description, outcome, exclusions, notes, quote requirement, booking action and sort order.

## Response

`200 OK` with the updated catalogue service.

## Errors

- `400 VALIDATION_FAILED` for invalid fields or price basis.
- `404 NOT_FOUND` when the service does not exist.
- `500 INTERNAL_ERROR` when the update cannot be committed.

## Rules and side effects

- Service ID and code are immutable identifiers.
- Custom pricing requires `priceCents: null`; all other price bases require a non-negative integer amount.
- Actual price-basis or price changes append one row to `service_price_history`.
- The update and audit event are committed in one transaction. Existing document line snapshots are not rewritten.

## Example

```http
PUT /api/v1/services/svc-123
Content-Type: application/json
```

## Used by

- Service catalogue administration
