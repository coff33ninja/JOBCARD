# JobCard backup and recovery

JobCard supports creating and verifying a portable backup archive from the command line.

## Create a backup

Close is not required for backup creation. SQLite produces a consistent database snapshot using VACUUM INTO, which includes committed data even when the live database is using WAL mode. The live -wal and -shm sidecars are never copied.

    JobCard.exe --backup "D:\JobCard-Backups\jobcard-2026-12-16.zip"

The archive contains:
- A standalone SQLite database snapshot.
- Files under the configured data directory, including attachments and exports.
- Files under the configured client-files directory.
- Files under the configured editable-templates directory.
- A manifest with the configured root paths, file sizes, and SHA-256 hashes.

Overlapping configured folders are deduplicated. Files that change while being copied cause the backup to fail rather than silently publishing a potentially inconsistent archive. The archive is written to a temporary file and only published after it has been finalized. On Unix-like systems, the archive file is created with owner-only permissions.

## Verify a backup

    JobCard.exe --verify-backup "D:\JobCard-Backups\jobcard-2026-12-16.zip"

Verification checks the archive structure, manifest, every entry's size and SHA-256 hash, and the database's SQLite integrity_check and foreign_key_check.

## Important limitations

- Backup creation and verification are implemented. **Restore is not yet implemented.**
- Do not manually replace jobcard.sqlite while JobCard or an MCP client is running. A live process may still hold database connections or WAL state.
- Backups contain client records, documents, attachments, exports, and templates. Store them as confidential business data, protect removable drives, and keep an off-device copy.
- The configured folders are captured independently. SQLite is transactionally consistent; the filesystem folders are checked file-by-file for changes during the backup, not captured as one global filesystem transaction.
- The manifest records original configured paths to support a future guided restore. Review it before sharing an archive.
