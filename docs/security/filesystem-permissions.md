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
- Windows ACL verification and automated hardening for custom paths remain an open production-readiness task.
