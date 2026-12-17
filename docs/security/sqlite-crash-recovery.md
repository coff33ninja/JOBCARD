# SQLite process-crash recovery verification

## Scope

On 2026-12-16, an isolated Go integration test was added for SQLite WAL recovery after abrupt termination of a separate process. The test uses a temporary database and synthetic rows only. It does not open or modify the configured JobCard installation.

The test database uses the same relevant durability settings as JobCard: WAL journal mode, synchronous=FULL, foreign-key enforcement, a 5-second busy timeout, and immediate transaction locking.

## Scenarios

The parent test process creates a committed seed row, closes its connection, and starts a child copy of the Go test binary.

1. **Uncommitted transaction:** the child inserts a parent row and a related child row inside one transaction, signals that both writes have executed, and waits. The parent forcibly terminates the child before commit. A fresh connection reopens the database and verifies that neither row exists while the previously committed seed row remains.
2. **Committed transaction:** the child inserts the same related rows, commits, signals only after Commit returns, and waits. The parent forcibly terminates the child. A fresh connection reopens the database and verifies that both related rows and their relationship survive.

The test is implemented in backend/internal/core/sqlite_crash_test.go as TestSQLiteWALRecoversCommittedAndUncommittedTransactionsAfterProcessTermination.

## Evidence

- Focused test: go test -count=1 ./internal/core -run 'TestSQLite(WALRecoversCommittedAndUncommittedTransactionsAfterProcessTermination|CrashRecoveryHelper)$' -v - PASS on Windows.
- Stability repetition: go test -count=10 ./internal/core -run '^TestSQLiteWALRecoversCommittedAndUncommittedTransactionsAfterProcessTermination$' - PASS (10 runs).
- The full backend test suite was run separately; its result is recorded in the engineering dialogue for this change.

## Limits

This verifies SQLite's recovery behavior after process termination while the operating system remains running. It is not a power-loss test and does not prove behavior under storage-controller failure, torn sectors, filesystem corruption, sudden machine power-off, or cloud-sync rollback. synchronous=FULL requests SQLite's documented synchronization behavior, but actual durability still depends on the operating system, filesystem, storage device and its cache guarantees.

The broader SQLite audit remained open when this document was first drafted. Subsequent migration v13-v15 work, synthetic legacy-schema tests, disk-full rollback tests and backup/restore acceptance are recorded below and in the migration/backup documents. Actual hardware power-loss, storage-controller cache behavior and a complete installed/production acceptance still require separate evidence.

## Disk-full transaction rollback

A second isolated integration test, `TestSQLiteFullRollsBackPaymentAndInvoiceUpdateAndRecovers`, constrains a synthetic SQLite database with `PRAGMA max_page_count` and injects a trigger that forces a storage-full error during the invoice update, after the payment insert has occurred inside the transaction. It verifies that neither the payment nor trigger audit row remains, the invoice status and balance are unchanged, and a subsequent payment succeeds after removing the artificial limit and trigger.

- Focused stability repetition: `go test -count=10 ./internal/core -run '^TestSQLiteFullRollsBackPaymentAndInvoiceUpdateAndRecovers$'` - PASS (10 runs).
- This tests SQLite transaction rollback under a synthetic page-limit failure. It does not simulate an actual filesystem reaching zero free bytes, filesystem metadata exhaustion, or storage-device failure.

## Transaction-boundary inventory and export recovery

A source-level review of the core write paths and the non-core backend packages was completed on 2026-12-17. No direct SQL write sites were found outside the core service layer. Multi-statement business changes use explicit SQLite transactions, including schema migrations, seed loading, approval creation/decision/claim/finish/reconciliation, idempotent client and document creation, issued-quotation revision, document issue/payment/conversion/replacement, stock intake/allocation, service-catalogue import, and service selection. Approval state changes that require an audit event write that event in the same transaction. Single-row settings/client updates and the best-effort general audit append are individual SQL statements; the latter is deliberately non-blocking and must not be confused with approval audit records. Migrations v16-v17 also make audit, approval, revision, idempotency and migration-ledger records append-only and validate settings JSON.

Rollback injection now also covers the idempotency ledgers for client creation, draft creation and quotation revision. TestIdempotentWriteLedgersRollbackWithBusinessWrites forces each ledger insert to fail and verifies that the associated client/document/revision state and retry record are all absent after rollback.

Exported client copies are filesystem writes rather than SQLite transactions. ExportDocument now writes a private temporary file in the destination directory, flushes and closes it, applies file permissions, and only then renames it over the final path. This prevents a failed or interrupted write from truncating the previous complete export. TestWriteFileAtomicallyReplacesExistingFile and TestWriteFileAtomicallyPreservesDestinationWhenReplacementFails verify replacement, destination preservation and temporary-file cleanup on Windows. The temporary file is on the same volume as the destination so the final rename uses the filesystem's same-volume replacement operation. The atomic replacement/failure-preservation tests passed 50 repeated runs on Windows; the idempotency-ledger rollback test passed 20 repeated runs.

The source-level transaction-boundary audit and software-level crash/write-failure checks are complete. They do not prove directory-entry persistence after sudden power loss, storage-controller cache behavior, or hardware durability. Those remain explicit external limitations; live-database upgrade and second-physical-client production-CA acceptance are tracked separately.
