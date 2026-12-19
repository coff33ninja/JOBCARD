# API write idempotency audit

Updated 2026-12-19. This is an operation inventory, not a claim that every write path has been load-tested. A write is considered retry-safe when the same request cannot append duplicate business records or side effects after an uncertain response.

## Explicit idempotency-key protection

| Operation | Protection | Evidence |
|---|---|---|
| Client creation | Client creation ledger and normalized request fingerprint | Core/API replay, changed-payload and reopen tests |
| Draft document creation | Draft creation ledger | Core/API replay tests |
| Contract creation | v40 immutable contract creation ledger | Core/API tests and authenticated Cloudflare acceptance |
| Quotation revision | Revision ledger | Core/API retry tests |
| Purchase order creation | Purchase creation ledger | Core/API tests |
| Purchase line addition | v41 operation-scoped append ledger | Core/API replay, changed payload, deletion tombstone, concurrency and rollback tests; local EGO response-loss test; Cloudflare POST acceptance |
| Purchase receipt and shipment creation | Purchase/receipt/shipment idempotency records | API and core retry tests |
| Shipment parcel creation | Parcel idempotency record | API/core retry tests |
| Supplier invoice creation, payment allocation, credit notes and payment reversals | Operation-specific ledgers | Core/API retry tests |
| Supplier payment batches | Batch idempotency ledger | Core/API replay tests |
| Stock intake, allocation, reversal, adjustment and serial events | Operation-specific ledgers | Core/API retry tests |
| Stock reservations, conversions, supplier returns and return dispatch creation | Operation-specific ledgers | Core/API retry tests |
| Document payment and payment reversal | Operation-specific ledgers | Core/API retry tests |
| Document service-picker additions | v41 operation-scoped append ledger | Core/API/MCP replay, changed-payload, concurrency-compatible transaction and rollback tests; local EGO response-loss test; Cloudflare POST acceptance |

The v41 append ledger is operation-scoped and immutable. It stores the request fingerprint and resource ID without a foreign key, retaining a tombstone if an appended line or parent document is later deleted. Its insert validation and update/delete prevention triggers are included in the integrity scanner.

## Content-addressed upload retries

The following upload handlers deduplicate by owning resource, content SHA-256, size and MIME type, and verify the stored bytes before returning the existing metadata:

- Contract documents: v41 code update, same contract + kind + file content.
- Supplier invoice documents.
- Supplier payment proofs.
- Supplier return dispatch proofs.
- Customer payment proofs.

An existing matching attachment that fails integrity verification is not silently accepted as a successful retry.

## Naturally constrained or state-guarded writes

- Supplier and courier creation use case-insensitive unique names.
- Courier service creation uses a per-courier unique name.
- Catalogue service/category creation uses stable unique service codes/category keys.
- Supplier invoice numbers and supplier credit-note numbers are unique within their supplier scope.
- Quotation replacement and quotation conversion are constrained to one active replacement/conversion per source quotation.
- Lifecycle/state-transition retry behavior is now explicitly covered for the highest-risk routes: purchase status rejects a repeated transition without another audit event; shipment status rejects a repeated transition without another shipment event or freight allocation; parcel status rejects a repeated transition; document status rejects a repeated transition; contract status returns the existing contract for the same status; supplier-return, return-dispatch and stock-reservation status handlers return the existing event history for an identical status/note retry; supplier-invoice void and document issue retries return the existing result; draft archive/restore retries are no-ops that preserve the original timestamps. Approval decision and reconciliation remain single-use state machines; tests verify duplicate decisions and concurrent reconciliation do not create duplicate effects. These are intentional replay contracts: some return the original resource, while state guards return a conflict when the operation is not safe to repeat.
- Settings updates are replacement-style writes. Backup execution is intentionally repeatable and produces a distinct verified backup archive.

## Quotation conversion snapshot contract

Repeated quotation conversion returns the original linked invoice. Conversion preserves line discounts, document discounts, subtotal, VAT, total, work/intake/diagnostic/authorization snapshots, terms, exclusions, turnaround and notes. `depositCents` is intentionally quotation-only and is not copied to the invoice; actual receipts are recorded as invoice payments. `TestConvertQuotation` verifies the financial/content snapshot and repeat-conversion contract, and the public EGO flow `QUO-2026-004 -> INV-2026-003` verified the same values against SQLite.

## Remaining verification

All high-risk lifecycle routes now have HTTP replay assertions: client/supplier/courier/courier-service/catalogue archive and restore; contract/document/purchase/shipment/parcel/reservation/return/dispatch status; supplier-invoice void and reconciliation; issue/quotation conversion and replacement; approval decision/reconciliation; and return credit-note linking. Audited replacement PUTs now return unchanged rows for identical normalized payloads, preventing duplicate audit/price-history events; HTTP tests repeat contract, supplier, courier, courier-service, purchase, purchase-line, catalogue service/category and draft updates. DELETE replay tests verify one-time deletion semantics and not-found on repeat. The remaining non-audited single-record replacement endpoints (client/settings) do not append business/history records.
2. Review any future POST route against this inventory before exposing it through HTTP, MCP or the frontend.
3. Keep compatibility for callers that omit optional Idempotency-Key headers where documented, but all first-party UI and MCP create/append workflows should supply stable keys.

Do not close the broader API idempotency TODO until the remaining state-transition routes have explicit tests and the route inventory is reconciled with server.go.


## Complete write-route inventory from server.go

Reconciled against the registered routes in backend/internal/api/server.go on 2026-12-19. This includes all 83 POST, PUT and DELETE routes; GET routes are excluded. An automated set comparison reported 83 routes in server.go, 83 documented, zero missing and zero extra.

| Method and route | Classification | Retry semantics / notes |
|---|---|---|
| POST /clients/check-duplicates | Read-only | Does not mutate records. |
| POST /clients | Explicit key | Client creation ledger; same key/fingerprint returns original client. |
| PUT /clients/{id} | Replacement update | Updates one client record; not an append/create operation. |
| DELETE /clients/{id} | Archive transition | Archives the client; repeated archive does not create a second record. |
| POST /clients/{id}/restore | Restore transition | Restores the existing client. |
| POST /contracts | Explicit key | v40 contract creation ledger. |
| PUT /contracts/{id} | Replacement update | Identical normalized payload returns the unchanged contract and skips a duplicate contract_updated audit row. |
| POST /contracts/{id}/status | State transition | Same target status returns the existing contract without a second status event. |
| GET /contracts/{id}/documents | Read-only | List only. |
| POST /contracts/{id}/documents | Content-addressed upload | Same contract, kind and SHA-256 content returns the existing verified attachment. |
| POST /stock/suppliers | Natural-key create | Case-insensitive unique supplier name; duplicate creates are rejected. |
| PUT /stock/suppliers/{id} | Replacement update | Identical normalized payload returns the unchanged supplier and skips duplicate supplier_updated audit. |
| POST /stock/suppliers/{id}/archive | Archive transition | Repeated archive/restore is a no-op that preserves timestamps and avoids duplicate audit. |
| POST /stock/suppliers/{id}/restore | Restore transition | Repeated restore is a no-op that preserves timestamps and avoids duplicate audit. |
| POST /stock/suppliers/{id}/payment-batches | Explicit key | Payment-batch ledger. |
| POST /stock/couriers | Natural-key create | Case-insensitive unique courier name; duplicate creates are rejected. |
| PUT /stock/couriers/{id} | Replacement update | Identical normalized payload returns the unchanged courier and skips duplicate courier_updated audit. |
| POST /stock/couriers/{id}/archive | Archive transition | Repeated archive/restore is a no-op that preserves timestamps and avoids duplicate audit. |
| POST /stock/couriers/{id}/restore | Restore transition | Repeated restore is a no-op that preserves timestamps and avoids duplicate audit. |
| POST /stock/couriers/{id}/services | Natural-key create | Unique service name within the courier. |
| PUT /stock/courier-services/{id} | Replacement update | Identical normalized payload returns the unchanged rate card and skips duplicate courier_service_updated audit. |
| POST /stock/courier-services/{id}/archive | Archive transition | Repeated archive/restore is a no-op that preserves timestamps and avoids duplicate audit. |
| POST /stock/courier-services/{id}/restore | Restore transition | Repeated restore is a no-op that preserves timestamps and avoids duplicate audit. |
| POST /stock/purchases | Explicit key | Purchase creation ledger. |
| PUT /stock/purchases/{id} | Replacement update | Identical normalized payload returns the unchanged purchase and skips duplicate purchase_updated audit. |
| POST /stock/purchases/{id}/status | Guarded transition | Repeated same-state transition returns a conflict before another audit event. |
| POST /stock/purchases/{id}/receive | Explicit key | Purchase receipt ledger. |
| POST /stock/purchases/{id}/supplier-invoices | Explicit key | Supplier-invoice creation ledger. |
| POST /stock/purchases/{id}/shipments | Explicit key | Shipment creation ledger. |
| POST /stock/shipments/{id}/status | Guarded transition | Repeated same-state transition returns a conflict before another event or landed-cost allocation. |
| POST /stock/shipments/{id}/parcels | Explicit key | Parcel creation ledger. |
| POST /stock/shipments/{id}/parcels/{parcelId}/status | Guarded transition | Repeated same-state transition returns a conflict before another parcel event. |
| POST /stock/supplier-invoices/{id}/payments | Explicit key | Supplier payment allocation ledger. |
| POST /stock/supplier-invoices/{id}/credit-notes | Explicit key | Supplier credit-note ledger. |
| POST /stock/supplier-invoices/{id}/reconciliation | Fingerprinted replay | Identical reconciliation returns the existing reconciliation; conflicting details are rejected. |
| POST /stock/supplier-invoices/{invoiceId}/payments/{paymentId}/reversals | Explicit key | Supplier payment reversal ledger. |
| POST /stock/supplier-invoices/{id}/void | State/result replay | Same void reason returns the existing voided invoice; changed reason conflicts. |
| POST /stock/supplier-invoices/{id}/documents | Content-addressed upload | Same invoice, kind and file content returns the existing verified attachment. |
| POST /stock/supplier-invoices/{invoiceId}/payments/{paymentId}/proofs | Content-addressed upload | Identical payment proof returns existing verified metadata. |
| POST /stock/purchases/{id}/lines | Explicit key | v41 append ledger; matching retry returns the same purchase without adding a second line. |
| PUT /stock/purchases/{id}/lines/{lineId} | Replacement update | Identical normalized payload returns the unchanged purchase and skips duplicate purchase_line_updated audit. |
| DELETE /stock/purchases/{id}/lines/{lineId} | Delete operation | Deletes one line; repeat returns not-found and cannot delete another line. |
| POST /stock/returns | Explicit key | Supplier-return creation ledger. |
| POST /stock/returns/{id}/status | State/result replay | Same status and note returns existing event history; changed note conflicts. |
| POST /stock/returns/{id}/credit-note | Natural-link replay | Same credit-note ID and amount returns the existing link; a different link conflicts. |
| POST /stock/returns/{id}/dispatch | Explicit key | Return-dispatch creation ledger. |
| POST /stock/return-dispatches/{id}/status | State/result replay | Same status and note returns existing event history; changed note conflicts. |
| POST /stock/return-dispatches/{id}/proofs | Content-addressed upload | Identical dispatch proof returns existing verified metadata. |
| POST /stock/reservations | Explicit key | Reservation creation ledger. |
| POST /stock/reservations/{id}/status | State/result replay | Same status and note returns existing event history; changed note conflicts. |
| POST /stock/reservations/{id}/convert | Explicit key | Reservation conversion ledger. |
| POST /stock/serials/{id}/events | Explicit key | Serialized-unit event ledger. |
| POST /stock/intakes | Explicit key | Stock-intake ledger. |
| POST /stock/items/{id}/assign | Explicit key | Stock-allocation ledger. |
| POST /stock/allocations/{id}/reverse | Explicit key | Allocation reversal ledger. |
| POST /stock/items/{id}/adjustments | Explicit key | Stock-adjustment ledger. |
| POST /services | Natural-key create | Unique catalogue service code; duplicate codes are rejected. |
| POST /services/categories | Natural-key create | Category key is the primary key; duplicate category keys are rejected. |
| PUT /services/categories/{key} | Replacement update | Identical normalized payload returns the unchanged category and skips duplicate service_category_updated audit. |
| DELETE /services/categories/{key} | Delete operation | Deletes one category; repeat returns not-found. |
| PUT /services/{id} | Replacement update | Identical normalized payload returns the unchanged service and skips duplicate service_catalogue_updated audit/price history. |
| POST /services/{id}/archive | Archive transition | Same active/archive state is a no-op; repeated requests do not append audit or price history. |
| POST /services/{id}/restore | Restore transition | Same active/archive state is a no-op; repeated requests do not append audit or price history. |
| POST /documents/{id}/services | Explicit key | v41 append ledger; matching retry returns the document without repeating lines, work items or usage events. |
| POST /documents | Explicit key | Draft creation ledger. |
| PUT /documents/{id} | Replacement update | Updates one draft row; no append-only history row is created by a repeated save. |
| POST /documents/{id}/archive | State transition | Repeated archive is a no-op and preserves the original timestamp. |
| POST /documents/{id}/restore | State transition | Repeated restore is a no-op and preserves the original timestamp. |
| DELETE /documents/{id} | Delete operation | Deletes one eligible draft; repeat returns not-found. |
| POST /documents/{id}/issue | State/result replay | Same issue date returns the existing issued document; a changed date conflicts. |
| POST /documents/{id}/follow-up | Replacement setter | Sets or clears one follow-up date; does not append a payment or document. |
| POST /documents/{id}/payments | Explicit key | Customer payment ledger. |
| POST /documents/{id}/payments/{paymentId}/reversals | Explicit key | Customer payment reversal ledger. |
| POST /payments/{id}/proofs | Content-addressed upload | Identical customer payment proof returns existing verified metadata. |
| POST /documents/{id}/status | Guarded transition | Repeated same-state transition is rejected before a second status effect. |
| POST /quotations/{id}/replacement | Natural-link replay | Returns an existing active replacement draft for the source quotation. |
| PUT /quotations/{id}/revision | Explicit key | Quotation revision ledger; same revision request returns the original revision. |
| POST /quotations/{id}/convert | Natural-link replay | If already converted, returns the linked invoice rather than creating another. |
| POST /documents/{id}/export | Non-business write | Generates an export; does not create a new business record. |
| POST /documents/{id}/reveal | Non-business write | Reveals an existing file; does not mutate business data. |
| POST /approvals/{id}/decision | Single-use state machine | A pending approval can be decided once; subsequent decisions conflict and cannot execute the action twice. |
| POST /approvals/{id}/reconciliation | Single-use state machine | A reconciliation is persisted once; concurrent submissions produce one winner and one record. |
| POST /backup/run | Intentionally repeatable | Each call creates a distinct backup archive; no business records are appended. |
| PUT /settings | Replacement update | Replaces validated application settings; no business record or append-only history is created. |

## Inventory conclusion

All 83 registered POST/PUT/DELETE routes are classified, with zero inventory mismatches. HTTP replay tests cover every high-risk append, upload, state-transition and lifecycle operation. Identical audited PUT updates now short-circuit before writing another audit/history row; repeated archive/restore operations preserve timestamps; repeated DELETE operations return not-found without a second mutation. No known duplicate-resource, duplicate-audit or duplicate-side-effect gaps remain in the current route inventory. The inventory must be updated and a replay test added whenever server.go gains a write route.
