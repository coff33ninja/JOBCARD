# JobCard API Reference

Base path: `/api/v1`  
Protocol: JSON over HTTP; multipart/form-data on documented upload routes
Authentication: None for the loopback single-user app; non-loopback listeners require API-only mode, a bearer token and TLS. Cloudflare Access is the external browser gate for the documented KUSANAGI tunnel deployment.

Retry-sensitive create and append endpoints require an Idempotency-Key header. Reuse the same 8-128 character ASCII key only for the identical request after an uncertain response; a changed payload with the same key is rejected with HTTP 409. The API rejects a missing key with HTTP 400 IDEMPOTENCY_KEY_REQUIRED. This applies to client/contract/draft creation, issued-quotation revisions, payments, stock intake/allocation, purchase creation/line addition and document service appends, in addition to supplier, shipment, return and stock-ledger writes.

Error shape: `{ "error": { "code": string, "message": string, "fields"?: Record<string, string> } }`

## Type Glossary

- `Cents`: Integer cents representing currency in South African Rand (ZAR). Example: `100000` is `R1,000.00`.
- `ISODate`: Date formatted as `YYYY-MM-DD`. Example: `2026-11-08`.
- Server-Assigned Numbers: `JC-YYYY-NNN`, `QUO-YYYY-NNN`, `INV-YYYY-NNN` (assigned on issue, null while draft, immutable once assigned).

## Endpoint Index

### Clients

- [GET /clients](clients/list.md) — List active clients
- [GET /clients/archived](clients/archived.md) — List archived clients
- [POST /clients/check-duplicates](clients/check-duplicates.md) — Find possible existing client matches
- [POST /clients](clients/create.md) — Create a new client
- [PUT /clients/{id}](clients/update.md) — Update an existing client
- [DELETE /clients/{id}](clients/archive.md) — Archive a client while preserving documents
- [POST /clients/{id}/restore](clients/restore.md) — Restore an archived client

### Service catalogue

- [GET /services](services/list.md) — List catalogue services
- [POST /services](services/create.md) — Create a catalogue service
- [GET /services/categories](services/categories-list.md) — List categories
- [POST /services/categories](services/categories-create.md) — Create a category
- [PUT /services/categories/{key}](services/categories-update.md) — Rename/reorder a category
- [DELETE /services/categories/{key}](services/categories-delete.md) — Delete an unused category
- [PUT /services/{id}](services/update.md) — Update service content and pricing
- [POST /services/{id}/archive](services/archive.md) — Archive a service
- [POST /services/{id}/restore](services/restore.md) — Restore a service
- [GET /services/{id}/price-history](services/price-history.md) — Read price history
- [GET /services/usage](services/usage.md) — Read service usage rankings
### Contracts

- [GET /contracts](contracts/list.md) — List contracts with optional status and client filters
- [POST /contracts](contracts/create.md) — Create a contract for an active client
- [GET /contracts/{id}](contracts/get.md) — Read contract details
- [PUT /contracts/{id}](contracts/update.md) — Update a non-terminal contract
- [POST /contracts/{id}/status](contracts/status.md) — Change contract lifecycle status

These routes support contract metadata CRUD/status, a dedicated Contracts screen, and private contract-document upload/download. Contract creation requires the Idempotency-Key header; see contracts/create.md for replay and conflict behaviour. Contract billing is metadata only and does not automatically create invoices.

### Inventory, Suppliers & Couriers

- [GET /stock/suppliers](stock/suppliers-list.md) — List suppliers
- [POST /stock/suppliers](stock/suppliers-create.md) — Create a supplier
- [PUT /stock/suppliers/{id}](stock/suppliers-update.md) — Update a supplier
- [POST /stock/suppliers/{id}/archive](stock/suppliers-archive.md) — Archive a supplier
- [POST /stock/suppliers/{id}/restore](stock/suppliers-restore.md) — Restore a supplier
- [GET /stock/couriers](stock/couriers-list.md) — List couriers and rate cards
- [POST /stock/couriers](stock/couriers-create.md) — Create a courier
- [PUT /stock/couriers/{id}](stock/couriers-update.md) — Update a courier
- [POST /stock/couriers/{id}/archive](stock/couriers-archive.md) — Archive a courier
- [POST /stock/couriers/{id}/restore](stock/couriers-restore.md) — Restore a courier
- [GET /stock/couriers/{id}/services](stock/courier-services-list.md) — List courier rate cards
- [POST /stock/couriers/{id}/services](stock/courier-services-create.md) — Add a courier rate card
- [PUT /stock/courier-services/{id}](stock/courier-services-update.md) — Update a courier rate card
- [POST /stock/courier-services/{id}/archive](stock/courier-services-archive.md) — Archive a courier rate card
- [POST /stock/courier-services/{id}/restore](stock/courier-services-restore.md) — Restore a courier rate card
- [GET /stock](stock/list.md) — List stock intake entries and available quantities
- [POST /stock/intakes](stock/intakes.md) — Record purchased stock or stock already on hand
- [POST /stock/items/{id}/assign](stock/assign.md) — Assign stock to a client and add it to their draft invoice
### Documents

- [GET /documents](documents/list.md) — List and filter document register
- [GET /documents/archived](documents/archived.md) — List archived drafts
- [GET /documents/{id}](documents/get.md) — Get document by ID
- [POST /documents/{id}/services](documents/services-add.md) — Add catalogue services to a draft with idempotent retries
- [POST /documents](documents/create.md) — Create draft document
- [PUT /documents/{id}](documents/update.md) — Update draft document
- [POST /documents/{id}/archive](documents/archive.md) — Archive an unissued draft
- [POST /documents/{id}/restore](documents/restore.md) — Restore an archived draft
- [DELETE /documents/{id}](documents/delete.md) — Permanently delete an unissued draft
- [POST /documents/{id}/issue](documents/issue.md) — Issue document and assign number
- [POST /documents/{id}/payments](documents/payments.md) — Record a payment against an invoice
- [POST /documents/{id}/status](documents/status.md) — Update document status (cancel, accept, decline)
- [POST /quotations/{id}/convert](quotations/convert.md) — Convert quotation to draft invoice
- [POST /quotations/{id}/replacement](quotations/replacement.md) — Create a linked replacement quotation draft
- [PUT /quotations/{id}/revision](quotations/revision.md) — Revise an issued quotation in place
- [GET /quotations/{id}/revisions](quotations/revisions.md) — List saved quotation versions
- [POST /documents/{id}/export](documents/export.md) — Export PDF or DOCX file bytes
- [POST /documents/{id}/reveal](documents/reveal.md) — Open client folder on disk

### Dashboard, Settings & Storage

- [GET /dashboard](dashboard/get.md) — Dashboard financial metrics and summaries
- [GET /settings](settings/get.md) — Get business and banking settings
- [PUT /settings](settings/update.md) — Update business and banking settings
- [GET /backup/status](backup/status.md) — Read scheduled backup status
- [POST /backup/run](backup/run.md) — Create and verify a backup immediately
- [GET /backup/export](backup/export.md) - Export a verified full-profile ZIP archive
- [POST /data/import](data/import.md) - Import a full-profile ZIP or legacy SQLite database into a new profile
- [POST /data/activate](data/activate.md) - Switch to a verified imported profile and restart
- [POST /data/move](data/move.md) - Move the active data directory with a verified backup and restart
- [GET /storage](storage/get.md) — Read-only data storage directory paths
- [GET /capabilities](capabilities/get.md) — Export engine capabilities
- [GET /register/export.xlsx](register/export.md) — Download register spreadsheet

## Security

The server accepts only localhost `Host` headers and local or same-origin `Origin`s (403 `FORBIDDEN_HOST` / `FORBIDDEN_ORIGIN`), requires `application/json` for request bodies (415 `UNSUPPORTED_MEDIA_TYPE`), and, when started with `--token`, requires `Authorization: Bearer <token>` on every `/api/` request (401 `UNAUTHORIZED`). The UI client sends the token when built with `VITE_API_TOKEN`.

Retry/idempotency audit and endpoint classification: [idempotency-audit-20261219.md](idempotency-audit-20261219.md).
