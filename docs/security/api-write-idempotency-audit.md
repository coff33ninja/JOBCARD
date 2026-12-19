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
- Issue, archive, restore, void, approval decision and other lifecycle operations are state transitions rather than independent resource creation. They may still append history or audit rows. A state guard alone does not prove retry safety; repeated same-state requests need route-specific tests before these operations can be classified as fully retry-safe.
- Settings updates are replacement-style writes. Backup execution is intentionally repeatable and produces a distinct verified backup archive.

## Remaining verification

1. Finish a route-by-route replay audit of purchase, shipment, parcel, supplier-return, reservation, contract-status, document-status, archive/restore and approval state-transition handlers. Verify repeated same-state requests do not append duplicate history or trigger duplicate side effects.
2. Review any future POST route against this inventory before exposing it through HTTP, MCP or the frontend.
3. Keep compatibility for callers that omit optional Idempotency-Key headers where documented, but all first-party UI and MCP create/append workflows should supply stable keys.

Do not close the broader API idempotency TODO until the remaining state-transition routes have explicit tests and the route inventory is reconciled with server.go.
