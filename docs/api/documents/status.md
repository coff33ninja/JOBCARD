# POST /documents/{id}/status

Update document status directly (such as accepting or declining quotations, or cancelling invoices).

## ApiClient method
`updateStatus`

## MCP tool
`update_status`

## Request
Path parameter:
- `id` (string, required): document ID

Body:
- `status` (string, required): target status, e.g. accepted, declined, cancelled, completed or closed
- `reason` (string, required when status is cancelled): non-empty cancellation explanation, maximum 1,000 characters. Retained in the document-linked audit event.

## Response
- Status: `200 OK`
- Type: `Doc`
- Returns updated document with new status.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Missing/oversized cancellation reason or unsupported status transition |
| 404 | `NOT_FOUND` | Document not found |
| 409 | `STOCK_ALLOCATIONS_ATTACHED` | Invoice still has stock allocations |

## Rules and side effects
Cancellation and its `document_cancelled` audit event are committed in one transaction. The event targets the exact document ID and records `fromStatus`, `toStatus` and the supplied reason. If audit insertion fails, the status change rolls back. Paid invoices and invoices with stock allocations remain non-cancellable.

Allowed transitions (from the stored status): invoice draft/sent/overdue to cancelled (not when payments exist); quotation draft to cancelled, sent to accepted/declined/cancelled, accepted to cancelled; job card open to in_progress, in_progress to completed/open, completed to invoiced/closed/in_progress, invoiced to closed, closed to open. partially_paid, paid and converted are never set directly: payments and conversion set them.

## Example
Request: `POST /api/v1/documents/doc-1/status`
```json
{
  "status": "cancelled",
  "reason": "Customer requested cancellation after reviewing the estimate."
}
```

## Used by
Document View status action buttons (Cancel, Accept, Decline).
