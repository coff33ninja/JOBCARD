# Database integrity checks

JobCard can scan an existing database for broken SQLite foreign keys and important cross-record relationships.

Run:

    JobCard.exe --check-integrity

The command requires an existing JobCard database. It uses the configured data directory, runs the application's idempotent schema compatibility migrations, and then performs a read-only data scan. It does not repair or delete records. A clean database exits successfully; findings are printed with a stable code, table, record identifier, and a short rule description. The process exits with code 2 when findings are present.

The scan currently checks:

- SQLite foreign-key violations.
- Blank client names.
- Supported document types and nonnegative document monetary amounts.
- Stock intake source/courier rules and stock item quantity, cost, markup and allocation values.
- Service category labels, service catalogue fields/pricing, and service price-history pricing.
- Job-card, quotation, and quotation-revision links, including document type and same-client ownership.
- Duplicate invoice conversions where multiple invoices are linked to the same source quotation.
- Payments attached only to invoices.
- Stock invoice links and stock allocations pointing to invoices for the correct client.
- Allocated stock quantity and courier cost not exceeding the stock intake allocation.

The report deliberately omits client names, contact details, payment references, and private notes. Record identifiers are included so an operator can locate affected records. `CLIENT_NAME_INVALID` identifies blank names, `DOCUMENT_TYPE_INVALID` identifies unsupported legacy document types, and `DOCUMENT_MONEY_INVALID` identifies negative tax, subtotal, total, or deposit amounts. `STOCK_INTAKE_INVALID`, `STOCK_ITEM_INVALID`, `SERVICE_CATEGORY_INVALID`, `SERVICE_INVALID`, and `SERVICE_PRICE_HISTORY_INVALID` identify invalid legacy stock and service-catalogue values. `AUDIT_LOG_INVALID`, `DOCUMENT_REVISION_INVALID`, `ACTION_APPROVAL_INVALID`, `ACTION_APPROVAL_RECONCILIATION_INVALID`, `DOCUMENT_IDEMPOTENCY_INVALID`, `CLIENT_IDEMPOTENCY_INVALID`, and `QUOTATION_REVISION_IDEMPOTENCY_INVALID` identify malformed legacy audit, approval, revision and retry records. `SETTINGS_JSON_INVALID` and `SCHEMA_MIGRATION_LEDGER_INVALID` identify invalid settings payloads and tampered/non-contiguous migration history.

## Important

This is a diagnostic, not a repair tool. Do not edit the database by hand based only on a finding code. Make a verified backup first, inspect the affected records in JobCard, and determine the intended business relationship before repairing legacy data. New database guards are added conservatively: they reject future invalid writes without rewriting or blocking unrelated access to existing legacy rows. The broader legacy-schema review remains open.

## Live installation result: KUSANAGI, 2026-12-16

A verified pre-scan backup was created from the configured live database before running the scanner. The scan then completed with **zero findings**. The backup was created using the backup package against a separate SQLite connection, so the backup operation did not invoke JobCard schema migrations before the snapshot.

The verified archive contained 12 entries and was 882,274 bytes. The isolated restore test also completed successfully; the restored database passed the integrity scan with zero findings. The original database and configured client/template folders remained present and untouched by restore. The temporary restored copy was removed after verification.

This result applies to the KUSANAGI installation checked on this date. It does not establish that every older installation or future database is clean.


## Transaction-boundary regression evidence: 2026-12-16

The first focused transaction-boundary test slice covers two multi-row financial/document operations. Tests use isolated temporary SQLite databases created by `newTestService`; they do not access the configured installation or customer records.

- `TestAddPaymentRollsBackPaymentInsertWhenInvoiceUpdateFails`: a synthetic SQLite trigger rejects the invoice update after the payment insert. The operation returns an error, the payment row is absent, and the invoice remains in its pre-payment issued state with no payment history.
- `TestConvertQuotationRollsBackInvoiceWhenSourceUpdateFails`: a synthetic trigger rejects the source quotation update after the new invoice insert. The operation returns an error, no linked invoice remains, and the source quotation remains issued with its original number.

These tests verify statement-failure rollback at the transaction boundary. They do **not** simulate process termination, operating-system crash, power loss, or storage-device failure, and they do not complete the broader SQLite crash-consistency audit.

Further areas still requiring separate inspection and coverage include service-catalogue import, approval claim/finish, and backup/restore interactions. No database schema or runtime behaviour was changed in this test slice.


## Additional transaction rollback evidence: replacement issuance and stock intake (2026-12-16)

Two isolated SQLite failure-injection tests were added. Both use the temporary database from `newTestService`; neither reads the configured installation or customer records.

- `TestReplacementQuotationIssueRollsBackWhenSourceCancellationFails`: creates and issues a synthetic source quotation, creates its replacement, snapshots all rows in `documents`, `document_revisions` and `audit_log`, then installs a trigger that rejects the source quotation update. Issuing the replacement returns an error. All three snapshots remain byte-for-byte equivalent at the scanned-value level; the replacement remains an unnumbered draft and the source remains issued with its original number.
- `TestStockIntakeRollsBackIntakeItemsAndAuditWhenLaterItemInsertFails`: snapshots all rows in `stock_intakes`, `stock_items` and `audit_log`, then installs a trigger rejecting the second synthetic stock item. `CreateStockIntake` returns an error and all snapshots remain unchanged, proving the intake header and first item do not survive the later item failure.

Validation on KUSANAGI, 2026-12-16:
- Focused: `go test -count=1 ./internal/core -run 'TestReplacementQuotationIssueRollsBackWhenSourceCancellationFails|TestStockIntakeRollsBackIntakeItemsAndAuditWhenLaterItemInsertFails'` PASS, exit 0.
- Full suite: `go test -count=1 ./...` from `backend` PASS, all packages, exit 0.

These tests verify transaction rollback after SQL statement failure. They do not simulate process termination, OS crash, power loss or storage failure. They do not establish that all business write paths have adequate rollback coverage.


## Stock allocation rollback evidence (2026-12-16)

Inspected `AllocateStock` in `backend/internal/core/stock.go` and its callers/tests. The method uses one SQL transaction for client validation, stock lookup, optional draft-invoice creation, draft line/total update, `stock_invoice_links` upsert and `stock_allocations` insert. A synthetic trigger on `stock_allocations` was used to fail the last statement after earlier writes had occurred.

Two isolated tests were added to `backend/internal/core/stock_test.go`:

- `TestAllocateStockRollsBackNewDraftInvoiceWhenAllocationInsertFails`: with no prior stock invoice, a forced allocation insert failure must leave `documents`, `stock_invoice_links`, `stock_allocations` and `audit_log` unchanged, and inventory must still show two available units.
- `TestAllocateStockRollsBackExistingDraftInvoiceChangesWhenAllocationInsertFails`: after one successful allocation, a forced second allocation failure must leave the existing draft invoice rows, its stock link, the original allocation, audit history and available inventory unchanged.

Validation on KUSANAGI, 2026-12-16:
- Focused: `go test -count=1 ./internal/core -run 'TestAllocateStockRollsBack|TestStockIntakeRollsBackIntakeItemsAndAuditWhenLaterItemInsertFails'` PASS, exit 0.
- Full suite: `go test -count=1 ./...` from `backend` PASS, all packages, exit 0.

These tests prove SQL statement-failure rollback in isolated temporary databases. They do not prove crash/power-loss durability, cross-process atomicity under all isolation levels, or correctness of every stock reversal workflow. No schema or runtime behavior was changed.


## Service catalogue and approval lifecycle rollback evidence (2026-12-16)

This slice extends the isolated SQLite transaction audit to the service catalogue and the approval claim/finish boundary.

### Service catalogue import

- `TestImportServiceCatalogueRollsBackAllTablesWhenPriceHistoryInsertFails` first imports the synthetic catalogue, snapshots every row in `service_categories`, `services` and `service_price_history`, then changes one synthetic service price and installs a trigger that rejects the later `catalogue import` price-history insert.
- The import returns an error and all three table snapshots remain unchanged. This verifies that category upserts, service updates and price-history writes share one transaction.

### Approval claim and finish

- Claiming an approved request now writes the `executing` state and its `action_approval_claimed` audit row in one transaction.
- Expiry and stale-target failure transitions now also write their corresponding audit rows inside the same transaction as the state change.
- Finishing an executing request now updates status, execution timestamp and safe result together with its audit row in one transaction.
- `TestClaimAuditFailureRollsBackApprovalConsumption`, `TestClaimExpiryAuditFailureRollsBackExpiry` and `TestClaimStaleTargetAuditFailureRollsBackFailureState` force the respective audit insert to fail and verify the approval remains in its pre-transition state.
- `TestFinishApprovalAuditFailureRollsBackExecutionResult` forces the finish audit insert to fail and verifies status, execution timestamp and result remain unchanged.

These approval tests intentionally establish that an audit-write failure prevents the corresponding state transition from committing. If the external action has already occurred before finish recording fails, the approval remains `executing` and therefore non-replayable; it must be handled through the existing manual reconciliation process. The action executor is not retried.

Validation on KUSANAGI, 2026-12-16:
- Focused five-test slice: PASS, exit 0.
- Full Go suite: `go test -count=1 ./...` from `backend`, PASS across all packages, exit 0.

All tests use isolated temporary SQLite databases and synthetic records. They test SQL statement/audit failure rollback, not process termination, OS crash, power loss or storage-device failure. The broader SQLite integrity and crash-consistency audit remains open.


The optional Go race-enabled core test was attempted on Windows KUSANAGI but could not link because the installed Zig/lld toolchain reported unresolved Windows synchronization symbols from the race runtime. The ordinary full Go suite and executable build passed; race validation remains unavailable on this toolchain.


### Approval request creation and human decision

The same audit/state atomicity rule now also covers the earlier approval lifecycle steps:
- `CreateActionApproval` inserts the pending approval and its `request_action_approval` event in one transaction.
- `DecideActionApproval` records the approved/rejected state, decision timestamp and matching app audit event in one transaction.
- `TestCreateApprovalAuditFailureRollsBackRequest` forces request-audit insertion to fail and verifies neither the approval nor its audit event remains.
- `TestDecideApprovalAuditFailureRollsBackDecision` covers both approval and rejection, forcing each audit insert to fail and verifying the request remains pending with no decision timestamp.

Together with the claim/finish tests above, the create, decide, claim and finish lifecycle operations now commit their corresponding audit events atomically. The existing general-purpose best-effort `Service.Audit` behavior remains unchanged for unrelated callers.
