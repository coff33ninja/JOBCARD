# JobCard backup and recovery

JobCard supports creating, verifying, and restoring portable backup archives from the command line.

## Create a backup

A running JobCard instance can create a consistent SQLite snapshot using VACUUM INTO. This includes committed data even when the live database is using WAL mode. The live -wal and -shm sidecars are never copied.

    JobCard.exe --backup "D:\JobCard-Backups\jobcard.zip"

The archive contains:
- A standalone SQLite database snapshot.
- Files under the configured data directory, including attachments and exports.
- Files under the configured client-files directory.
- Files under the configured editable-templates directory.
- A manifest with configured root paths, file sizes, and SHA-256 hashes.

Overlapping configured folders are deduplicated. Files that change while being copied cause the backup to fail rather than silently publishing a potentially inconsistent archive. The archive is written to a temporary file and published only after it is finalized. On Unix-like systems, the archive file is created with owner-only permissions.

## Verify a backup

    JobCard.exe --verify-backup "D:\JobCard-Backups\jobcard.zip"

Verification checks the archive structure, manifest, every entry's size and SHA-256 hash, and the database's SQLite integrity_check and foreign_key_check.

## Restore to a new location

Restore never replaces the current data directory. It requires a destination path that does not already exist and must be separate from all original backup folders.

    JobCard.exe --restore "D:\JobCard-Backups\jobcard.zip" --restore-to "D:\JobCard-Restored"

Restore verifies the archive first, extracts into a private staging directory beside the destination, checks every extracted file's hash again, runs SQLite integrity and foreign-key checks on the extracted database, writes restore-config.json, and only then publishes the new directory.

The resulting layout is:
- data\jobcard.sqlite and other data/export files.
- clients\ for client files.
- templates\ for editable Word templates.
- restore-config.json with the exact paths to use.

The command prints the startup arguments. Start the restored copy explicitly with those --data-dir, --clients-dir, and --templates-dir values. The existing launcher configuration is deliberately not changed. This lets you inspect and test the restored copy before deciding to use it.

Because restore writes to a new independent location, the original JobCard instance can remain open and its database is never replaced. If a restore is interrupted, the original data is untouched; a hidden staging directory may remain beside the destination and can be removed after confirming the restore process has stopped.

## Important limitations and handling

- Restore does not automatically switch the running application or rewrite launcher settings.
- Backups contain client records, documents, attachments, exports, and templates. Treat archives as confidential business data and keep them protected and off-device.
- SQLite is transactionally consistent. Filesystem folders are checked file-by-file for changes during backup, not captured as one global filesystem transaction.
- Symlinks are skipped during backup.
- The manifest records original configured paths. Review it before sharing an archive.

## Live recovery acceptance: KUSANAGI, 2026-12-16

A backup of the configured live database, client files, and templates was created while the MCP process remained running. The archive was independently verified: 12 entries, 882,274 bytes, SHA-256 manifest checks passed, and SQLite integrity/foreign-key checks passed.

The archive was then restored into a new temporary destination. The restored database passed JobCard's relationship integrity scan with zero findings. The original database and source folders remained present. The temporary restore copy was removed after the test. This verifies the backup/restore path against the actual configured data set, but does not yet count as a full installed desktop UI upgrade/restore acceptance test.

## Live-data migration rehearsal: KUSANAGI, 2026-12-17

A fresh backup of the configured JobCard dataset was created and verified (12 entries, 890,501 bytes; manifest hashes and SQLite checks passed). The archive was restored to a separate temporary directory. The current Windows executable was then run with explicit restored data/client/template paths and --check-integrity, which applied the complete migration chain through v17 to the restored copy and reported zero integrity findings. The configured live database remained untouched; its file timestamp remained at the backup creation time. The temporary archive and restored copy were deleted after acceptance. This is a real-data snapshot upgrade rehearsal, not a direct migration of the configured live database.

## Automatic backups in Settings

The desktop application also supports scheduled backups. In **Settings → Automatic Backups & Recovery**:

1. Choose a backup folder using an absolute path. The default is a `Backups` folder beside the launcher configuration.
2. Choose the interval in days (1–365) and the number of verified archives to retain (1–100).
3. Enable automatic backups and save Settings.
4. Use **Create backup now** to run and verify a backup immediately.

When automatic backups are enabled, JobCard checks the schedule at startup and once per minute while running. If no successful backup exists, it attempts one immediately. A failed attempt is retried after one hour; a successful backup is next due after the configured interval. The process must be running for an automatic backup to execute. JobCard does not install a Windows service or wake a powered-off computer.

Every newly created archive is independently verified before it is reported as successful. Retention considers only archives with the expected JobCard filename and a valid manifest/hash/database verification. It never deletes an archive that fails verification. Retention runs only after a new archive has been verified, and always keeps that newest archive. A retention error is reported separately from the successful creation of the new archive.

The Settings status shows the last successful run, next scheduled run, most recent archive name, verified archive count, and a safe error message. The last-attempt/success state is persisted beside the launcher configuration so it survives application restarts.

### Backup destination security

A backup contains confidential client and business records. The default destination is under the per-user application configuration directory. On Windows, the destination inherits the ACL of its parent directory; JobCard does not silently rewrite ACLs on a custom folder. Before selecting a custom Windows destination, ensure its ACL grants access only to the intended Windows account and trusted administrators. On Unix-like systems, JobCard creates the backup directory and archives with owner-only permissions where supported.

Keep at least one verified copy on a separate physical device or trusted off-device destination. A second folder on the same disk is not protection against disk failure. Cloud-sync and network destinations have their own availability, sharing, and retention behaviour; JobCard cannot verify that a remote provider has replicated the archive.

The backup destination must not be inside the application data, client files, or editable templates folders. This prevents recursive inclusion of backup archives. The destination must also be writable and have enough free space for a complete archive. JobCard does not automatically delete old archives when creation or verification fails.

## Isolated Windows executable acceptance: 2026-12-17

A freshly built Windows executable was launched with an isolated temporary `APPDATA` root and an empty synthetic database. The Settings API accepted and persisted an enabled schedule with a one-day interval, one-archive retention, and a separate temporary backup destination. The embedded JobCard UI was opened in an isolated Edge session and the Settings screen was exercised: it displayed the enabled schedule, last-success time, next run, retained count, and archive name. The **Create backup now** UI action created a verified archive; a second run enforced one-archive retention. A deliberately invalid destination produced a safe, visible error in Settings while preserving the last successful archive. Restoring the valid destination and retrying cleared the error and created a fresh archive. The final archive passed the executable's independent `--verify-backup` command (5 entries, SQLite checks passed) and restored successfully into a separate new directory.

The prior isolated executable test also restarted the process with saved settings and its status file moved aside to simulate a first scheduled run; the startup scheduler created and verified a new archive, and retention reduced the destination to exactly one verified archive. No configured/live JobCard data or client files were opened or changed. The browser session was headless. A separate isolated UI-save check changed the retention setting from one to two, clicked Save Settings, confirmed the API persisted the new value, and then created, verified and restored another archive. Packaged installer/tray launch and upgrade acceptance remain separate release checks.

### Backup status persistence failures

The scheduler writes its status through a same-directory temporary file, flushes it, and atomically replaces the previous status file. Status writes are serialized so concurrent updates cannot overwrite a newer checkpoint with an older snapshot. A status write, flush, close, or replacement failure is no longer silently ignored: the manual backup operation reports that the archive may have been created but its recovery metadata could not be saved, the in-memory Settings status displays a safe diagnostic, and the application log records a safe event name and error type without exposing paths or client data. Corrupt status JSON is also reported safely; it does not block application startup, and a fresh backup may be scheduled. A successfully created and verified archive is not deleted merely because status persistence failed. On restart, the scheduler may repeat a due backup if the last success could not be recorded; this is safer than falsely assuming that a durable schedule checkpoint exists.
