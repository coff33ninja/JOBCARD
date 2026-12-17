# GET /stock/supplier-invoices/{id}/documents

## ApiClient method

listSupplierInvoiceDocuments.

## MCP tool

not_exposed.

## Request

No request body.

## Response

Returns private supplier invoice document metadata. Storage paths are never exposed.

## Errors

404 NOT_FOUND for an unknown invoice.

## Rules and side effects

Read-only. Metadata is immutable; file bytes are delivered only by the authenticated file route.

## Example

JSON array of document metadata.

## Used by

Procurement Purchases tab supplier invoice and payment panels.
