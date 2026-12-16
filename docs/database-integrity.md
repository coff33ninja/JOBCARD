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
