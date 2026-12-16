# POST /documents/{id}/issue

Issue a draft document, assigning permanent number and dates. A retry after an uncertain response returns the already-issued document without allocating another number.

## ApiClient method
`issueDocument`

## MCP tool
`issue_document`

## Request
Path parameter:
- `id` (string, required): document ID

Optional body:
- `issueDate` (ISODate, optional): defaults to current date if omitted.

## Response
- Status: `200 OK`
- Type: `Doc`
- Returns the issued document with its assigned sequential `number`, calculated dates, and status set to `sent` (or `open` for job card). An identical retry returns the same document and number.

## Errors
| Status | Code | Condition |
|---|---|---|
| 404 | `NOT_FOUND` | Document ID not found |
| 409 | `ALREADY_ISSUED` | Document was already issued with a different explicit issue date, or its later state is cancelled, converted, or declined |
| 400 | `VALIDATION_FAILED` | Invoice or quotation has no line items, or `issueDate` is not `YYYY-MM-DD` |
| 409 | `INVALID_STATE` | Document is cancelled |

## Rules and side effects
- Assigns sequential formatted number (`JC-YYYY-NNN`, `QUO-YYYY-NNN`, `INV-YYYY-NNN`).
- Year in number is derived from the issue date.
- Computes `dueDate` (invoice) or `validUntil` (quotation) using settings terms.
- Fills a blank technician name from the Settings `person` value and a blank technician date from the issue date; manually entered values are preserved.
- Status transitions from `draft` to `sent` (or `open` for jobcard).
- Number and issue date become permanently immutable. Repeating the request with the same explicit issue date, or omitting the date, returns the persisted document. A different explicit date is rejected; no second number is allocated.

## Example
Request: `POST /api/v1/documents/doc-draft-1/issue`

Response:
```json
{
  "id": "doc-draft-1",
  "type": "invoice",
  "number": "INV-2026-002",
  "issueDate": "2026-11-08",
  "dueDate": "2026-11-15",
  "status": "sent"
}
```

## Used by
Document Editor "Issue" button, Document View issue confirmation.
