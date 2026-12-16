# JobCard database migrations

## Migration model

JobCard now records ordered schema versions in the SQLite schema_migrations table. NewService applies missing migrations inside one SQLite transaction before the service begins handling requests.

The first migration is a baseline migration. It creates the current base schema and runs the existing idempotent legacy-upgrade steps for document report/lifecycle fields, client archive fields, stock tables, service catalogue tables, approval snapshot fields, and approval reconciliation storage. The schema DDL, legacy ALTER TABLE statements, and migration-ledger insert are committed together. If any step or the ledger write fails, the transaction is rolled back.

The migration registry is append-only. Future schema changes must add a new, higher version with a new migration function. Do not edit or renumber a migration after it has shipped. The application rejects a non-contiguous ledger and refuses to open a database whose recorded version is newer than the application supports.

## Verification

Synthetic tests cover:

- Applying the baseline migration and recording version 1.
- Re-running the migration without duplicating ledger rows or changing existing client data.
- Rolling back created application tables when the migration-ledger insert is forced to fail.
- Rejecting a non-contiguous version ledger before creating application tables.
- Reopening unversioned legacy databases with selected older document/client columns removed, preserving existing records while restoring the required columns.
- Existing approval migration tests continue to cover older approval-table layouts.

The full backend test suite, go vet, and Windows Go executable build passed after introducing the migration framework on 2026-12-16. Detailed command results are in docs/AI_ENGINEERING_DIALOGUE.md.

## Upgrade precautions and limits

The first versioned migration has been tested only against isolated synthetic databases and existing legacy-shape tests. It has not yet been run against the configured live JobCard database. Before first launching a build containing this migration framework against real records, create and verify a fresh backup using the supported backup path.

This framework does not mean every historical database release has a dedicated fixture yet. The broader legacy-schema review remains open, as do database-level business constraints, future migration upgrade tests, installed-app upgrade/rollback acceptance, disk-full behavior, and hardware/power-loss testing.
