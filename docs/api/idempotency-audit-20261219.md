# HTTP API write idempotency audit (2026-12-19)

## Scope

Audited the HTTP route registrations in backend/internal/api/server.go and the API handlers/core methods for create, append-only, financial, stock-ledger, file-upload and state-transition writes. The audit distinguishes duplicate business effects from replaying the original HTTP response.

## Gaps closed in this pass

The core service already had durable idempotency ledgers and replay/fingerprint checks for the following operations, but the HTTP handlers accepted an omitted header and silently fell back to non-idempotent behavior. The API now rejects a missing key before decoding or mutating state:

| Endpoint | Effect protected |
|---|---|
| POST /api/v1/clients | Client creation and creation audit |
| POST /api/v1/contracts | Contract row, audit and immutable creation ledger |
| POST /api/v1/documents | Draft creation and creation ledger |
| PUT /api/v1/quotations/{id}/revision | Issued quotation revision snapshot and updated document |
| POST /api/v1/documents/{id}/payments | Append-only customer payment ledger |
| POST /api/v1/stock/purchases | Purchase order creation |
| POST /api/v1/stock/purchases/{id}/lines | Purchase line and line audit |
| POST /api/v1/stock/intakes | Inventory intake rows and quantity changes |
| POST /api/v1/stock/items/{id}/assign | Stock allocation, invoice line and quantity reduction |
| POST /api/v1/documents/{id}/services | Catalogue usage and document line append |

The required header is Idempotency-Key. Missing values return HTTP 400 IDEMPOTENCY_KEY_REQUIRED. Malformed keys are rejected by the core validator. Keys are 8-128 ASCII letters, digits, or . _ : - characters. An identical retry returns the original result; a changed payload with the same key returns HTTP 409. Existing durable ledgers survive process restarts.

The browser development CORS policy now explicitly allows Idempotency-Key in preflight requests. This prevents local Vite-to-Go development from failing when the frontend sends the required custom header.

## Already protected append-only and financial operations

Existing handlers already require or pass an idempotency key for:

- Supplier invoice creation, supplier payments, payment reversals, supplier credit notes and multi-invoice payment batches.
- Purchase receiving, supplier invoice attachment to a purchase, purchase shipment creation and shipment parcel creation.
- Supplier returns, return dispatch creation, stock reservations, reservation conversion, stock serial events, stock adjustments and stock allocation reversals.
- Content-addressed invoice documents, payment proofs, contract documents and supplier-return dispatch proofs. Duplicate content is detected by SHA-256 rather than creating duplicate stored files.
- Supplier invoice-line reconciliation uses a single immutable reconciliation per invoice with a normalized request fingerprint. An identical replay returns the stored reconciliation; changed data conflicts.
- Supplier return credit-note linking and quotation replacement/conversion have resource-level uniqueness/state guards.

## Natural uniqueness and state-setting operations

The following operations do not create duplicate append-only financial effects on a network retry:

- Supplier, courier and courier-service creation uses natural unique keys; catalogue services use unique service codes and service categories use unique category keys. A duplicate create may return a conflict rather than replaying the original success response.
- Archive/restore, status changes, follow-up dates, document issue, quotation conversion and approval decisions are state transitions guarded by current state and/or unique resource relationships. Repeated transitions may return a conflict or not-found response, but do not create a second payment, issue number, shipment receipt, approval decision or status side effect.
- PUT updates replace resource state; DELETE operations remove/archive a resource once. A repeated DELETE can return 404 after the first successful deletion.
- Export, reveal, duplicate-client checks and backup creation are not append-only business-ledger mutations. Repeating them may create another export/backup artifact or open the same folder, but does not duplicate a payment, stock movement or invoice line.

This is effect-idempotency, not cached response replay. Clients should reload the affected resource after an uncertain state-transition response.

## Tests

- TestRetrySensitiveWriteRoutesRequireIdempotencyKey covers all ten newly enforced routes and asserts the missing-key error is returned before request decoding or side effects.
- TestDevelopmentCORSAllowsIdempotencyKey verifies the local development preflight response.
- Existing API tests cover client, draft, contract, quotation revision, payment, purchase, purchase-line, receipt, stock-intake, stock-allocation and catalogue-service retries.
- Existing core tests cover matching replay, changed-payload conflict, concurrent same-key requests, restart persistence, tombstones and transaction rollback for the underlying ledgers.
- Full Go test suite and go vet pass with Go 1.27.5; govulncheck reports no vulnerabilities.

## MCP boundary closed

MCP tools call core services directly and do not pass through HTTP handler guards. A separate MCP audit was therefore completed:

- Direct create_client and create_draft require keys. The combined draft-plus-new-client operation uses one transaction and one composite request fingerprint in the document creation ledger.
- add_services, reverse_payment, stock intake/allocation, payment, and issued-quotation revision tools require stable keys. Approval execution explicitly restores the key into the core input rather than losing it to JSON-hidden internal fields.
- Every app-approved action request (issue, archive/restore/delete draft, cancellation, quotation conversion/revision, payment/refund, stock intake/allocation) requires a key. The new immutable action_approval_idempotency ledger replays the same approval ID/status for the same action/key/payload and rejects changed-payload reuse.
- Approval execution remains a one-shot state transition. The underlying payment/stock/revision operation also receives its idempotency key, covering the uncertain commit/approval-completion window.
- Tests cover composite create replay, changed payload conflicts, approval request replay, payment/stock/revision key propagation and required tool-schema fields.

Evidence: docs/mcp-idempotency-audit-20261219.md and backend/internal/mcp/*_test.go. The HTTP API and MCP write boundaries are both audited for the current tool/route inventory.

The MCP approval request ledger is append-only: SQLite update/delete triggers reject mutation, and an eight-worker concurrency test verifies one approval ID and one ledger row for identical concurrent requests.

The v56 executable/schema smoke also confirmed the new approval ledger and immutable triggers are created on a fresh profile; SQLite integrity was ok, foreign-key violations were zero, and the required HTTP key guard still replayed a client create correctly. See docs/mcp-idempotency-audit-20261219.md for candidate hash and full evidence.
