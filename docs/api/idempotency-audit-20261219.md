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

## Remaining boundary

The HTTP API audit is closed for the current route inventory. MCP tools call core services directly and therefore do not pass through the HTTP Idempotency-Key requirement. A separate MCP write-tool audit remains open, especially direct create_client/create_draft operations and approved payment/stock actions. Do not treat the HTTP handler guard as protection for MCP.

## Patched executable HTTP smoke

The final handler/CORS change was built through the supported desktop build script with Go 1.27.5:

- Candidate: C:\Temp\jobcard-v54.exe, 27,490,816 bytes.
- SHA-256: C004E89A59B0B03C5E2C78988607E49B9039544ECEAE2E5EF8C9A802E7E88ED9.
- Isolated server on 127.0.0.1:18158 used temporary APPDATA, LOCALAPPDATA, Data, Clients and Templates.
- POST /clients without a key returned 400 IDEMPOTENCY_KEY_REQUIRED. With a key it returned 201; an identical retry returned 201 with the same client ID; changed payload reuse returned 409.
- POST /documents without a key returned 400 IDEMPOTENCY_KEY_REQUIRED. With a key it returned 201; an identical retry returned 201 with the same document ID.
- Local Vite CORS preflight returned 204 and explicitly allowed Idempotency-Key.
- Application integrity scan reported zero findings. The isolated server was stopped and port 18158 was closed.
- The running v49 experimental executable and Cloudflare Tunnel were not changed.
