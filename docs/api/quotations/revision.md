# PUT /quotations/{id}/revision

Edit an open, issued quotation in place while preserving its prior version.

## ApiClient method

`updateIssuedQuotation`

## MCP tool

`update_quotation_revision`

## Request

Path parameter:

- `id` (string, required): issued quotation ID

Required header:

- `Idempotency-Key` (string, required): 8-128 ASCII letters, digits, or `._:-` characters. Reuse this key only for an identical revision request.

Body: Editable document fields accepted by `PUT /documents/{id}` plus:

- `confirm` (boolean, required): must be `true`

The MCP tool also requires `confirm: true`, representing explicit user approval.

## Response

- Status: `200 OK`
- Type: `Doc`
- Returns the updated quotation. Its issued number and status are unchanged. An identical retry with the same key returns the original response snapshot without creating another history entry.

## Errors

| Status | Code | Condition |
|---|---|---|
| 400 | `IDEMPOTENCY_KEY_REQUIRED` | Idempotency-Key header is missing |
| 400 | `CONFIRMATION_REQUIRED` | `confirm` is not `true` |
| 400 | `VALIDATION_FAILED` | No editable fields or invalid field values |
| 404 | `NOT_FOUND` | Quotation ID not found |
| 409 | `INVALID_STATE` | Document is not an open, issued quotation |
| 409 | `IDEMPOTENCY_KEY_REUSED` | The key was already used with a different quotation or revision payload |

## Rules and side effects

- Each successful edit saves a complete snapshot of the quotation before the edit.
- The required key, request fingerprint, document ID and resulting document snapshot are committed with the revision. A matching retry returns the stored result and does not append another revision.
- The snapshot and document update are committed together; a failed update does not create a revision.
- The quotation number and status remain unchanged. Other issued document types cannot be revised in place.
- Read prior versions with `GET /quotations/{id}/revisions`.

## Example

Request: `PUT /api/v1/quotations/quo-1/revision`
Header: `Idempotency-Key: quotation-revision-001`
```json
{
  "confirm": true,
  "scope": "Updated repair scope",
  "lines": [
    { "description": "Replacement part", "qty": 1, "unitPriceCents": 125000 }
  ]
}
```

## Used by

Issued quotation edit flow.
