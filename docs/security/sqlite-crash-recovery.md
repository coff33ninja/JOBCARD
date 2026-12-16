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

The broader SQLite audit remains open. Legacy schema compatibility, migration atomicity/versioning, database constraints, disk-full handling, backup/restore interaction, and real hardware/power-loss scenarios require separate evidence.

## Disk-full transaction rollback

A second isolated integration test, `TestSQLiteFullRollsBackPaymentAndInvoiceUpdateAndRecovers`, constrains a synthetic SQLite database with `PRAGMA max_page_count` and injects a trigger that forces a storage-full error during the invoice update, after the payment insert has occurred inside the transaction. It verifies that neither the payment nor trigger audit row remains, the invoice status and balance are unchanged, and a subsequent payment succeeds after removing the artificial limit and trigger.

- Focused stability repetition: `go test -count=10 ./internal/core -run '^TestSQLiteFullRollsBackPaymentAndInvoiceUpdateAndRecovers$'` - PASS (10 runs).
- This tests SQLite transaction rollback under a synthetic page-limit failure. It does not simulate an actual filesystem reaching zero free bytes, filesystem metadata exhaustion, or storage-device failure.
