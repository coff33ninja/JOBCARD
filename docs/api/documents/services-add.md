# POST /documents/{id}/services

## ApiClient method

addServices.

## MCP tool

add_services.

## Request

JSON body: services, an array of 1-50 catalogue selections containing serviceId and optional qty (zero defaults to one). An Idempotency-Key header (8-128 ASCII characters) is required for HTTP clients. The add_services MCP tool requires idempotencyKey in its arguments. Reuse the same key and exact payload after an uncertain response.

## Response

Returns the updated draft document. A matching retry returns the existing document without adding duplicate lines, work items or service-usage events.

## Errors

404 NOT_FOUND; 409 CANNOT_EDIT_ISSUED, DOCUMENT_ARCHIVED, INVALID_STATE, IDEMPOTENCY_KEY_REUSED, IDEMPOTENCY_TARGET_DELETED; 400 VALIDATION_FAILED.

## Rules and side effects

Services can only be added to an unissued, unarchived draft. Priced lines snapshot the catalogue price. Quotations and job cards also receive work items and derived scope/exclusions/turnaround; invoices receive lines and notes only. The document update, service-usage events and immutable retry-ledger record commit in one transaction. A matching key/fingerprint never repeats the append. Changed-payload reuse returns HTTP 409.

## Example

POST /api/v1/documents/doc_123/services with Content-Type application/json and Idempotency-Key document-services-add-001. JSON body: {"services":[{"serviceId":"service-rem-01","qty":2}]}.

## Used by

Document editor ServicePicker and the add_services MCP tool.
