# Private contract attachments

Status: private backend storage, upload, listing, preview/download UI, and backup/restore coverage implemented. Payment-proof attachments and orphan-file reconciliation remain separate work.

## Storage

Contract files live beneath **DataDir/attachments/contracts/<contract-id>/**. The stored filename is generated from a cryptographically random document ID and the validated extension. The uploaded filename is retained only as display/download metadata. The database stores a relative path; API JSON never returns it.

The application creates the attachment directory with private directory permissions and writes files with owner-only permissions on Unix-like systems. Uploads are staged in the destination directory, flushed, and renamed into place before the metadata transaction is committed. If the metadata insert fails, the published file is removed.

## Upload API

**POST /api/v1/contracts/{id}/documents**

Multipart fields:
- **file**: required file.
- **kind**: signed_contract, addendum, acceptance, or other.

Accepted extensions and content signatures:
- **.pdf**: %PDF-
- **.png**: PNG signature
- **.jpg / .jpeg**: JPEG signature
- **.webp**: RIFF / WEBP signature

The file limit is 10 MiB. The HTTP request body is bounded before multipart parsing, and the file stream is independently bounded. Empty files, unsupported extensions, mismatched signatures, path-bearing filenames, and oversized requests are rejected. The browser-supplied MIME type is not trusted.

**GET /api/v1/contracts/{id}/documents** returns metadata only.

**GET /api/v1/contract-documents/{id}/file** resolves the metadata row first, verifies the resolved path remains inside the private attachments root, rejects symlink escapes and non-regular/missing files, then verifies size, SHA-256 and content signature before serving. Responses use the stored MIME type, inline content disposition, X-Content-Type-Options: nosniff, a restrictive sandbox CSP, and Cache-Control: private, no-store.

All routes pass through the existing API security middleware, including the configured bearer-token check. Multipart is accepted only for the contract-document POST route; other write routes remain JSON-only.

## Backups and restore

The backup creator already walks the complete DataDir and records size and SHA-256 for every regular file. Restore verifies the archive manifest and each extracted file before publishing a new independent data tree. A regression test now includes a contract attachment under data/attachments/contracts/... and checks the restored bytes. No separate attachment backup format or migration is required.

## Validation evidence

Go API tests cover upload/list/download, private-path omission from JSON, correct bytes and response headers, spoofed content, unsupported extensions, empty files, the 10 MiB limit, traversal filenames, unknown contract/document IDs and stored-byte corruption. Backup restore tests cover the attachment path and content. Frontend contract tests pass against both MockApi and the real isolated HTTP server. Headless Edge exercised an actual valid-PDF upload and preview at desktop and a forced 390px mobile viewport; both layouts had no horizontal overflow. The existing security middleware remains in force.

## Not yet included

- Payment-proof upload and payment association.
- Attachment deletion and orphan-file reconciliation.
- Startup scan/report of metadata rows whose files are missing.
