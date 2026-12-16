# JobCard filesystem permissions

JobCard stores client records, payment information, issued documents and exports locally. File permissions are therefore part of the data-protection boundary.

## Unix-like systems

- Data and client directory roots are created and normalized to owner-only `0700` permissions.
- The SQLite database is normalized to `0600`; SQLite WAL/SHM files live beneath the private data directory.
- Client document exports and register spreadsheets are created and normalized to `0600`.
- The application configuration directory is normalized to `0700`; its atomic temporary config file is `0600`.
- The application log is created with `0600` permissions.

## Windows

Go's Unix permission bits do not establish a Windows DACL. On Windows, the current implementation relies on inherited NTFS ACLs from the parent directory. The default configuration location is under the current user's profile, which should be restricted to that user. Custom data/client locations must be checked to ensure their ACLs do not grant other local users access.

## Operational requirements

- Do not place the data directory or client files in a broadly shared folder unless its ACLs are deliberately configured.
- Protect backups at least as strongly as the source data. A backup archive contains the database and client records.
- Recheck permissions after moving data directories, restoring backups, or changing configured storage locations.
- Local Windows ACL verification for the configured KUSANAGI paths is recorded below. Automated ACL hardening for arbitrary custom paths is not implemented, and cloud-provider sharing permissions remain outside this local inspection.


## Windows ACL verification: KUSANAGI, 2026-12-16

A read-only ACL inspection was performed against the configured JobCard paths on the Windows workstation. No permissions were changed.

- The default configuration directory and config file, the default data directory, SQLite database and its WAL/SHM sidecars, and the inspected data descendants showed inherited access for the current interactive account, `BUILTIN\Administrators`, and `NT AUTHORITY\SYSTEM`. No `BUILTIN\Users` or `NT AUTHORITY\Authenticated Users` allow entries were present in the inspected objects. The data tree contained 10 inspected filesystem objects.
- The configured custom client-files tree contained 13 inspected objects and the custom templates tree contained 5. Their inspected ACLs granted Full Control only to the current interactive account, with no broader inherited allow entries.
- The config directory and file also showed only the current account, Administrators, and SYSTEM.

This verifies the local Windows ACL view for the inspected paths at this date. The custom paths reside on a mounted/synchronized drive. This inspection did **not** inspect the provider's cloud-sharing permissions, remote collaborators, retention, or server-side access policy. Those controls are separate from the local NTFS ACL and must be checked with the storage provider before treating cloud-stored client files as private. A future path change or restore requires a new ACL check.
