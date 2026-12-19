# JobCard v56 data-management acceptance

Date: 2026-12-19
Machine: KUSANAGI
Branch: main
Executable: C:\Users\coff3\AppData\Local\JobCard-Experiments\jobcard-v56.exe
Listener: 127.0.0.1:8080
SHA-256: BAABF010B1B6F453F09D568BAD7B71F538A7FF8A04157762069A1B0DBFB524D9

## Delivered

Settings now contains:
- Full-profile ZIP export.
- Import of a full-profile ZIP or an existing JobCard SQLite database.
- Import into a separate, isolated profile with a confirmation and validation summary.
- An explicit action to switch to the imported profile and restart.
- A data-directory destination field and move/restart action.

Full-profile archives contain a SQLite snapshot, application data and attachments, client files, templates, and a versioned manifest with SHA-256 checksums. The active database is snapshotted with SQLite VACUUM INTO rather than copying a live database file and its WAL sidecars.

SQLite-only import preserves the original source and migrates a staged copy through the registered forward migration registry. Legacy databases without a migration ledger use the legacy baseline migration. Unknown/future schemas and mismatched migration identities are rejected.

Imports are published as new profiles. Activation updates the saved data/client/template paths and restarts the app while retaining the previous profile on disk. Independent databases are never merged and the active profile is never silently overwritten.

Moving the active data directory creates and verifies a full-profile safety archive before shutdown. Cross-volume copies verify each copied file with SHA-256 before the source is removed. Client and template directories configured inside the data directory move with it; separate external directories remain configured independently.

## Automated verification

- go test ./...: passed.
- go vet ./...: passed.
- bun run typecheck: passed.
- bun test: 107 passed, 0 failed.
- git diff --check: passed.
- API documentation registry test: passed.

New backend coverage includes:
- Full-profile export and ZIP import through HTTP.
- SQLite-only import through HTTP.
- Initial Go release legacy database schema imported and upgraded to schema version 41.
- Initial Go release full-profile archive restored and upgraded to schema version 41.
- Preservation of the original client, invoice number, partial-payment ledger and zero-value historical payment row.
- Legacy database without a migration ledger upgraded from version 0 to 41.
- Raw SQLite import rejects a non-empty WAL sidecar so uncheckpointed source writes cannot be silently lost.
- Rejection of future schema versions, migration-name mismatch, unrelated SQLite files, corrupt uploads and existing destinations.
- Imported-profile activation and data-move request validation.
- Cross-volume file-copy byte verification and no-overwrite behaviour.

## EGO Browser acceptance

Using the existing TaskSpace JobCard new ChatGPT TODO session, Page p4:

1. Opened Settings on the live port 8080 application.
2. Exported a full-profile ZIP through the Settings button.
3. Uploaded that ZIP through the Settings import control and imported it into a new profile.
4. Verified the imported-profile confirmation and activation action.
5. Activated the imported profile through the Settings action and observed the application restart onto the new data path.
6. Used the Settings move control to move the active data directory to C:\Temp\JobCard-Promotion-20261219\Moved Data Folder (path containing spaces), observed the restart and confirmed the new path.
7. Moved the data directory back to the standard JobCard-Experiments path and confirmed the second restart.
8. Finished the TaskSpace with Page p4 handed back to the user on Settings.

## Live v56 verification

- Port 8080 is owned by jobcard-v56.exe and serves the current embedded frontend.
- GET /api/v1/clients, /api/v1/documents, and /api/v1/contracts each return HTTP 200 and an empty array.
- GET /api/v1/storage reports the standard JobCard-Experiments data and client directories.
- The final v56 binary (including the raw SQLite WAL-sidecar guard) returned HTTP 200 for a fresh full-profile export (59,675 bytes), and its backup verification command confirmed all 5 archive entries.
- The existing synthetic test profile, imported test profiles and temporary test archives were removed. The standard Data and Clients folders were recreated empty. Default document templates were retained.

## Rollback

Previous v55 and v54 executables are retained under C:\Temp\JobCard-Promotion-20261219; v49 rollback binary is also retained there. Restore the previous executable and launch with the same original data/client/template paths if required.

## Remaining acceptance

Still open in TODO.md:
- Fault injection for interrupted moves/imports, disk-full, locked database, restart failure, removable drives and Unicode paths.
- Additional fixtures for intermediate historical schema versions beyond the initial Go release and current schema.
- Optional decision on a destructive replace-current workflow. The current separate-profile activation is the safer default.

Cloudflare Tunnel, DNS and Access configuration were not changed.
