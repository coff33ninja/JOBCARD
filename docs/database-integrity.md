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
