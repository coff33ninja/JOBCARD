# POST /stock/supplier-invoices/{id}/documents

## ApiClient method

uploadSupplierInvoiceDocument.

## MCP tool

not_exposed.

## Request

Multipart form field file. Maximum 10 MB. PDF, PNG, JPEG and WebP only.

## Response

HTTP 201 with document metadata; identical content retries return HTTP 200 and the existing record.

## Errors

400 INVALID_MULTIPART, FILE_REQUIRED, INVALID_FILENAME or EMPTY_FILE; 413 UPLOAD_TOO_LARGE; 415 UNSUPPORTED_MEDIA_TYPE; 404 NOT_FOUND.

## Rules and side effects

File content is sniffed, SHA-256 recorded, written through a private temporary file with restricted permissions, and atomically renamed. Duplicate content is deduplicated only when the existing file still passes integrity verification. Metadata and audit event are transactional; failed metadata creation removes the file.

## Example

multipart/form-data with file field.

## Used by

Procurement Purchases tab supplier invoice and payment panels.
