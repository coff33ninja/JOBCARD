# Database integrity checks

JobCard can scan an existing database for broken SQLite foreign keys and important cross-record relationships.

Run:

    JobCard.exe --check-integrity

The command requires an existing JobCard database. It uses the configured data directory, runs the application's idempotent schema compatibility migrations, and then performs a read-only data scan. It does not repair or delete records. A clean database exits successfully; findings are printed with a stable code, table, record identifier, and a short rule description. The process exits with code 2 when findings are present.

The scan currently checks:

- SQLite foreign-key violations.
- Supported document types.
- Job-card, quotation, and quotation-revision links, including document type and same-client ownership.
- Payments attached only to invoices.
- Stock invoice links and stock allocations pointing to invoices for the correct client.
- Allocated stock quantity and courier cost not exceeding the stock intake allocation.

The report deliberately omits client names, contact details, payment references, and private notes. Record identifiers are included so an operator can locate affected records.

## Important

This is a diagnostic, not a repair tool. Do not edit the database by hand based only on a finding code. Make a verified backup first, inspect the affected records in JobCard, and determine the intended business relationship before repairing legacy data. Database-level constraints will be considered only after the scan has been run against real installations and any legacy exceptions are understood.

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
