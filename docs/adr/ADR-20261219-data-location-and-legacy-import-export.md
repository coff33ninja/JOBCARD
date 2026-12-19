# ADR: User-selectable data location and legacy database import/export

Status: Accepted
Date: 2026-12-19

## Context

JobCard derives the SQLite database path as jobcard.sqlite under the configured data directory. Settings exposes storage paths as read-only information. The application already has versioned SQLite migrations, verified full-profile backup archives, backup verification, and restore into a new directory. Restore is currently a maintenance/CLI workflow rather than a user-facing import workflow.

Users may already have a JobCard database created by an earlier released version. Import must preserve the historical migration path rather than treating every incoming database as if it were created by the current schema.

The database is not the whole data set. Attachments and private documents are stored beneath the data directory; client files and editable templates have separate configured directories. Moving or exporting only jobcard.sqlite would risk breaking references to files.

## Decision

Add a dedicated Data Management section to Settings with the following capabilities:

1. Show the active data directory, SQLite database path, client-files directory, templates directory, current schema/migration version, and storage status.
2. Allow the owner/operator to choose and persist a new data location. Moving data must be a controlled offline operation: create a verified backup, copy the complete data directory (including attachments and SQLite sidecar-safe state), verify hashes and SQLite integrity, preserve the original until the new location has successfully opened, then switch the remembered configuration and restart/reopen the application. Never move an open SQLite database by copying only the main SQLite file while WAL activity may exist.
3. Import an existing JobCard SQLite database or a JobCard full backup archive. For legacy databases, inspect the migration ledger, create an untouched source copy, run only the registered forward migrations on an isolated staging copy, run SQLite integrity, foreign-key and application integrity checks, and report the source and target schema versions plus any findings before activation.
4. Support an explicit import mode: replace the current profile only after a fresh verified backup and clear confirmation, or import into a new profile/location. Never silently merge records from two independent business databases; IDs, document sequences, financial ledgers and append-only audit history make naive merging unsafe.
5. Export a portable full-profile archive containing the SQLite database, attachments, client files and templates, with a versioned manifest, file sizes and SHA-256 checksums. Offer a database-only export only if clearly labelled as such and warn that it does not include linked files.
6. Verify any archive before restore/import, reject path traversal, duplicate/ambiguous entries, missing required files, unsupported future schema versions and checksum mismatches. Preserve the original source archive and current active profile.
7. After import, verify counts and key relationships, open the staged profile with the current application version, and confirm migration idempotence. Record a local audit/log entry for the operation without modifying the imported historical audit ledger.
8. Document the compatibility promise: supported older released schemas are upgraded through the immutable migration registry; unknown/tampered migration identities and newer unsupported schemas are rejected safely, never guessed or downgraded.

## Safety and acceptance

- All import/move operations run against a staged copy, not the active database.
- Take and verify a rollback backup before replacing the active profile.
- Keep the old profile intact until the new profile has opened and passed checks.
- Test imports from representative historical migration versions, including empty, populated and attachment-bearing profiles.
- Test interrupted copy, disk-full, locked database, malformed archive, corrupt database, checksum mismatch, duplicate import and application restart.
- Prove business data, financial totals, document links, audit history, attachments and client files survive migration and relocation.
- Test on Windows paths with spaces, Unicode, removable drives and unavailable destinations.
- Provide clear progress, validation findings, confirmation, success and recovery instructions in the UI.
- Never change Cloudflare Tunnel, DNS or Access configuration as part of local data management.

## Implementation status (2026-12-19)

Implemented in the application:
- Settings full-profile ZIP export and import.
- Legacy SQLite import to an isolated profile with registered forward migrations.
- Activation/restart of a verified imported profile while retaining the previous profile.
- Settings data-location move UI and restart action, with a verified pre-move backup and per-file SHA-256 validation for cross-volume copies.

The application deliberately does not merge independent databases or destructively replace the active profile. Remaining acceptance work is tracked in TODO.md, especially fault injection and fixtures from actual historical releases.