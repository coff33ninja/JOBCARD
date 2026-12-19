# JobCard database migrations

## Migration model

JobCard now records ordered schema versions in the SQLite schema_migrations table. NewService applies missing migrations inside one SQLite transaction before the service begins handling requests.

The first migration is a baseline migration. It creates the current base schema and runs the existing idempotent legacy-upgrade steps for document report/lifecycle fields, client archive fields, stock tables, service catalogue tables, approval snapshot fields, and approval reconciliation storage. The schema DDL, legacy ALTER TABLE statements, and migration-ledger insert are committed together. If any step or the ledger write fails, the transaction is rolled back.

The second migration adds database triggers for payment integrity. New payment rows must be positive, belong to an issued non-cancelled invoice, and not exceed its outstanding balance. Existing payment rows are not rewritten or rejected during migration, and recorded payments are now immutable through direct SQL UPDATE/DELETE operations. This allows the application to preserve unusual historical rows while preventing new invalid financial records.

The third migration adds a nullable `idempotency_key` column and a partial unique index. Existing payment rows retain a null key. New API requests may supply an `Idempotency-Key` header so a retry after an uncertain network result can return the original payment rather than insert a duplicate. The key is globally unique across the payment ledger.

The fourth migration adds nullable `idempotency_key` and `request_fingerprint` columns to `stock_intakes`, plus a partial unique index. Existing stock intake rows remain unchanged. The HTTP API can now safely replay the same stock intake after an uncertain response without adding inventory twice; reusing a key with a different normalized request is rejected.

The fifth migration adds the same nullable retry metadata and a partial unique index to `stock_allocations`. Existing allocation rows are preserved. The HTTP API can safely replay the same item/client/quantity assignment without reducing inventory or appending invoice lines twice. A key reused for a different allocation is rejected.

The sixth migration adds stock-integrity triggers. New intakes and item rows must have internally consistent supplier/courier values; stock item updates cannot reduce received quantity or courier allocation below existing allocations; new allocations cannot exceed received quantity or courier cost, must reference an existing client and a same-client invoice; allocation rows are immutable; stock invoice links must reference same-client invoices; and documents with stock links cannot be reassigned, retyped, or deleted. The triggers do not rewrite or scan existing rows during migration. The integrity scanner remains responsible for reporting historical violations.

The seventh migration adds document-relationship triggers for `job_card_id`, `quotation_id`, and `revision_of_quotation_id`. Links must reference the required document type and same client; self-links are rejected. Documents referenced by another document cannot be deleted or changed to a different type/client. Existing links are not rewritten or rejected during migration; the integrity scanner reports historical violations. Development seeding now inserts all documents first and applies relationships in a second pass, so seed file order does not bypass or conflict with the database rules.

The eighth migration adds insert/update triggers that prevent more than one active, unissued replacement quotation draft for the same source quotation. Existing duplicate drafts are not rewritten or removed. The service returns the existing active draft on a repeated replacement request, making retries after an uncertain response safe; the database trigger also protects against duplicate creation by another process or direct SQL.

The ninth migration adds insert/update triggers that prevent multiple invoices from linking to the same source quotation. Existing duplicate links are preserved for inspection and are reported by the read-only integrity scanner as `QUOTATION_CONVERSION_DUPLICATE`. The conversion service returns the already-created invoice when a converted quotation is submitted again, including after restart. This closes the uncertain-response retry gap without creating another invoice.

The tenth migration creates `document_creation_idempotency`, storing the idempotency key, request fingerprint, created document ID and timestamp. It deliberately has no cascading or restrictive foreign key to the document: deleting a draft must remain possible, while the key tombstone prevents a delayed network retry from silently recreating a deleted document. Reusing a key with a different request is rejected. The idempotency record and new document are committed in one transaction.

The eleventh migration creates `client_creation_idempotency`, using the same key/fingerprint/resource/timestamp pattern for client creation. It has no foreign key so the idempotency record remains independent of the client row. Matching retries return the original client; changed payloads using the same key are rejected.

The twelfth migration creates `quotation_revision_idempotency`, storing the key, request fingerprint, quotation ID, serialized result snapshot and timestamp. It intentionally has no foreign key so replay history remains independent of document lifecycle. The revision snapshot, document update and idempotency result are committed in the same transaction; a matching retry returns the original result without adding another revision history row.

The thirteenth migration adds insert/update triggers that reject blank client names and unsupported document types. It does not rewrite, delete or reject existing legacy rows; those remain readable and can be repaired through valid updates. The integrity scanner reports blank client names and unsupported document types so older data remains visible for review.

The fourteenth migration adds insert/update triggers rejecting negative document tax, subtotal, total, or deposit amounts. It preserves any historical negative values for review and repair rather than rewriting them. The integrity scanner reports these rows as `DOCUMENT_MONEY_INVALID`.

The fifteenth migration adds insert/update triggers for stock intake source/courier flags, stock item description/quantity/cost/markup, service categories, service catalogue fields/pricing, and service price-history pricing. It preserves invalid legacy rows for inspection and repair.

The sixteenth migration adds append-only guards for audit logs, document revision snapshots, service price history, action approvals, approval reconciliations, and the three persistent idempotency ledgers. Approval request parameters are immutable and status changes follow the supported lifecycle transitions. Existing malformed records remain readable and are reported by the integrity scanner.

The seventeenth migration validates settings JSON and makes the schema migration ledger contiguous and append-only. Existing malformed settings or ledger entries are preserved for diagnosis rather than silently rewritten. The integrity scanner reports invalid JSON and non-contiguous/tampered ledger entries.

The migration registry is append-only. Future schema changes must add a new, higher version with a new migration function. Do not edit or renumber a migration after it has shipped. The application rejects a non-contiguous ledger, verifies each recorded migration name against the registered name for that version, and refuses to open a database whose recorded version is newer than the application supports.

## Current schema additions (v40)

Migration 40 creates contract_creation_idempotency with a primary-key idempotency key, normalized-request SHA-256 fingerprint, contract ID and creation timestamp, plus an index on contract ID. It deliberately has no foreign key to the contract: the immutable retry record remains as a tombstone if the contract is later deleted. Insert validation and update/delete prevention triggers protect the ledger. CONTRACT_IDEMPOTENCY_INVALID is included in the read-only integrity scanner. Contract creation writes the contract row, audit event and retry record in one transaction. Matching retries return the original contract; changed-payload reuse and replay after target deletion return HTTP 409.

## Verification

Synthetic tests cover:

- Applying the baseline, payment-integrity, payment-idempotency, stock, document-relationship, replacement-quotation, quotation-conversion, document-creation-idempotency, client-creation-idempotency, quotation-revision-idempotency, base-record-validation, document-money-validation, stock/service-catalogue validation, append-only record guard, settings/migration-ledger guard, and contract-creation-idempotency migrations and recording versions 1 through 40.
- Preserving historical payment and stock intake rows without idempotency keys/fingerprints.
- Adding stock intake idempotency columns/index without changing a pre-existing synthetic legacy intake.
- Adding stock allocation idempotency columns/index without changing a pre-existing synthetic legacy allocation.
- Installing stock integrity triggers without rewriting a pre-existing synthetic over-allocation; the same trigger rejects additional invalid writes.
- Installing v15 stock/service-catalogue validation triggers without rewriting legacy source, courier, quantity, cost, markup, category, service or price-history values; direct SQL invalid writes are rejected and valid repairs remain possible.
- Installing v16 append-only guards without rewriting malformed legacy audit, revision, approval, reconciliation or idempotency rows; immutable update/delete attempts are rejected and supported approval transitions remain possible.
- Installing v17 settings/migration-ledger guards without rewriting invalid legacy JSON; valid settings repair and contiguous ledger insertion work while ledger updates/deletes and gaps are rejected.
- Rejecting invalid document link types, cross-client links, self-links, and deletion/reassignment of referenced documents.
- Rejecting a second active replacement quotation draft for the same source, including direct SQL inserts and updates, while preserving existing rows.
- Rejecting a second invoice linked to the same quotation through direct SQL insert/update while preserving historical links; a dedicated migration test seeds duplicate legacy invoice links before trigger installation and verifies both remain unchanged while new duplicates are rejected.
- Rejecting direct SQL inserts for zero/negative payments, unissued or non-invoice documents, and payments above the outstanding balance.
- Rejecting direct SQL updates/deletes of recorded payments.
- Preserving a pre-existing zero-value payment row from the synthetic initial-release database while applying the new triggers only to future writes.
- Re-running the migration without duplicating ledger rows or changing existing client data.
- Creating the document-creation, client-creation and quotation-revision idempotency tables/indexes transactionally; creating base-record validation triggers without changing legacy values; failed migration-ledger writes roll tables and triggers back with the rest of the schema.
- Creating the contract-creation idempotency table and index, installing its validation and immutable-history triggers, retaining tombstones without a contract foreign key, and verifying replay, changed-payload conflict, deleted-target conflict and transactional rollback.
- Preserving the original supplier, courier, and creation fields of a legacy stock intake while adding null retry metadata.
- Rolling back created application tables when the migration-ledger insert is forced to fail.
- Rejecting a non-contiguous version ledger before creating application tables.
- Rejecting a ledger whose recorded migration name does not match the registered name for that version, before creating application tables.
- Reopening unversioned legacy databases with selected older document/client columns removed, preserving existing records while restoring the required columns.
- A historical initial-Go-release fixture copied from the original schema in commit `fa678b2db28829d7fa5adf61ddcd4ab151e58b21`, with a real client, partially-paid invoice, payment and settings row. The test verifies data and references survive, new columns receive safe defaults, all current application tables are created, the migration ledger contains exactly versions 1 through 41, SQLite `integrity_check` and `foreign_key_check` pass, and reopening the upgraded database does not reapply the migration or alter the invoice/payment.
- Existing approval migration tests continue to cover older approval-table layouts.

The historical initial-release fixture is synthetic and based on the first Go service schema found in Git history. It is stronger than a hand-picked missing-column fixture, but does not cover every release or every possible user-modified database. The focused historical-upgrade test and migration v13-v17 legacy-preservation tests pass. On 2026-12-19 the full Go test suite and go vet ./... passed, TypeScript typecheck passed, all 104 frontend tests passed, and the Windows desktop executable was rebuilt. A verified backup of the KUSANAGI experimental profile was created before v41 was applied; the rebuilt v41-final app then opened that profile and SQLite integrity_check returned ok. The separate production profile was not opened or modified. Detailed command results are recorded in docs/deployment/cloudflare-access-kusanagi.md.

## Upgrade precautions and limits

A verified backup of the KUSANAGI experimental profile was created on 2026-12-19 before the v41 deployment. The rebuilt v41-final executable applied v41 to that experimental profile, and SQLite integrity_check returned ok. The separate production database at %APPDATA%\\JobCard\\jobcard.sqlite was not opened or modified. This was an experimental-data deployment, not a production migration. Continue to create and verify a fresh backup before any future launch against real business records.

Migrations v15-v41 extend safe guards across stock/service records, append-only audit/approval/revision/idempotency records, settings JSON, and the migration ledger. They preserve invalid legacy rows for inspection and repair. Synthetic tests verify idempotent application, legacy-value preservation, rejection of invalid direct writes, immutable history, valid approval transitions, settings repair, contiguous ledger insertion, contract-creation retry records and append-operation retry records. The current application schema inventory has been reviewed through v41; historical release-specific and live-database upgrade acceptance remain separate requirements. Installed-app upgrade/rollback acceptance and actual hardware/power-loss testing remain separate requirements.

## Current schema additions (v41)

Migration 41 creates append_operation_idempotency, an operation-scoped immutable retry ledger for append-style writes. It currently protects purchase-line additions and document service-picker additions. Each record stores the operation, caller key, SHA-256 fingerprint, target resource ID and creation timestamp. The table intentionally has no foreign key so its tombstone survives deletion of the appended line or parent document. Validation and update/delete prevention triggers protect the ledger, and APPEND_OPERATION_IDEMPOTENCY_INVALID is included in the read-only integrity scanner. The purchase-line/document update, audit or service-usage events, and retry record are committed atomically.
