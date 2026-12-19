# JobCard database schema upgrades

## Upgrade contract

JobCard uses an append-only, ordered SQLite migration ledger (schema_migrations). Each release adds migrations at the end of backend/internal/core/migrations.go; released migration versions and names must never be renumbered, edited or reused. A database at version N is upgraded by applying every migration from N+1 through the current application's latest version. A legacy database without a migration ledger is treated as version 0 and goes through the baseline/legacy-upgrade migration followed by every subsequent migration.

Migrations run in one SQLite transaction. Each migration's schema changes and ledger entry commit together. A failure rolls back the migration transaction, leaving the prior database schema/data available for a corrected application build. Startup performs this upgrade automatically before serving API requests. Users must not export/re-enter business records to accommodate a normal schema change.

## Version direction and safety

Migrations are forward-only. An older executable cannot safely open a database created by a newer schema version. It must not attempt a downgrade, delete the ledger, or recreate the database. Startup now reports an explicit update-required message for this case and logs the detailed underlying error. Install a build whose latest migration is at least the database's recorded version; that build then applies any remaining migrations automatically.

Before production migrations, create and verify a full-profile ZIP containing a consistent SQLite snapshot, client attachments and templates. Keep the pre-upgrade archive until the upgraded application and business records have been verified. Never run a migration against a live database from multiple JobCard processes simultaneously.

## Production recovery verification (2026-12-19)

The production profile at G:\My Drive\BUSINESS was confirmed to be a legacy SQLite database without schema_migrations. A WAL-consistent pre-upgrade snapshot and full-profile archive were created and verified before migration. JobCard v57 applied migrations 1 through 41 in order. JobCard v58 is now deployed with clearer update-required handling when an older executable encounters a newer database schema. Post-upgrade checks returned SQLite integrity_check = ok, no foreign-key violations, 7 clients, 10 documents and 2 payments. The client attachment and template folders remained at their original G: paths.

The production launcher configuration now points to that G: profile. Automatic full-profile backups are enabled daily, retained for 14 copies, and stored separately at G:\My Drive\JobCard-Backups. The pre-upgrade archive is retained there as well. A subsequent full-profile backup was created and passed the application's backup verifier.

## Release checklist for every schema change

1. Add one new migration at the end of the migration list; never edit a released migration.
2. Test upgrade from the immediately preceding schema version and from a legacy schema where relevant.
3. Test idempotent application/reopen, rollback on injected failure, preservation of existing rows, SQLite integrity and foreign-key checks.
4. Confirm the executable embeds the migration and is the executable users actually launch.
5. Verify a full-profile backup before production migration and verify the resulting profile after startup.
