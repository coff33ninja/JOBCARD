# POST /quotations/{id}/convert

Convert a quotation into a draft invoice. Repeated requests return the invoice created by the original conversion.

## ApiClient method
`convertQuotation`

## MCP tool
`convert_quotation`

## Request
Path parameter:
- `id` (string, required): quotation document ID

Body: empty.

## Response
- Status: `201 Created`
- Type: `Doc`
- Returns the draft invoice linked through `quotationId`. The first request creates it; a retry after an uncertain response returns the existing invoice instead of creating another one.

## Errors
| Status | Code | Condition |
|---|---|---|
| 404 | `NOT_FOUND` | Quotation ID not found |
| 409 | `INVALID_STATE` | Document is not a quotation, is still a draft, declined, cancelled, or is marked converted without a linked invoice |

## Rules and side effects
- Copies client ID, reference, scope, work items, and line items into a new draft invoice (`number: null`, `status: "draft"`).
- Sets source quotation's status to `converted`.
- Only one invoice may be linked to a source quotation. An identical retry returns the existing invoice, including after application restart. SQLite triggers reject a second linked invoice from direct SQL or concurrent writers; existing historical rows are not rewritten by the migration.
- Does not mutate any other fields on the source quotation.

## Example
Request: `POST /api/v1/quotations/quo-1/convert`

Response:
```json
{
  "id": "inv-from-quo-1",
  "type": "invoice",
  "number": null,
  "quotationId": "quo-1",
  "clientId": "cli-1",
  "status": "draft",
  "totalCents": 450000
}
```

## Used by
Document View and Document Editor "Convert to invoice" button.
