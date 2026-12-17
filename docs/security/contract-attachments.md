# Private contract attachments

Status: private contract-document and proof-of-payment storage, upload/list/private download, UI preview/download, backup/restore and read-only integrity diagnostics implemented.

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

All routes pass through the existing API security middleware, including the configured bearer-token check. Multipart is accepted only for the contract-document and payment-proof POST routes; other write routes remain JSON-only. See docs/security/payment-proofs.md for the payment-specific association and retry workflow.

## Backups and restore

The backup creator already walks the complete DataDir and records size and SHA-256 for every regular file. Restore verifies the archive manifest and each extracted file before publishing a new independent data tree. Regression tests include both a contract attachment and a payment proof beneath their private DataDir paths and verify the restored bytes. No separate attachment backup format or migration is required.

## Validation evidence

Go API tests cover contract and payment-proof upload/list/download, private-path omission from JSON, correct bytes and response headers, spoofed content, unsupported extensions, empty files, the 10 MiB limit, traversal filenames, unknown contract/payment/document IDs, stored-byte corruption and same-proof retry idempotency. Backup restore tests cover both attachment paths and content. Frontend contract tests pass against MockApi and the real isolated HTTP server. Headless Edge exercised valid-PDF upload, failure/retry and preview at desktop and a forced 390px mobile viewport; both layouts had no horizontal overflow. The Save file link rendered and API bytes passed, but Edge canceled the automated file-save click; confirm in a normal interactive browser during Stage 3. The existing security middleware remains in force.

## Diagnostics and maintenance

The authenticated `GET /api/v1/attachments/diagnostics` endpoint performs a read-only integrity scan across contract documents and payment proofs. It reports missing/unreadable files, unsafe paths/types, size/hash mismatches and orphan files. Orphan paths are returned as SHA-256 fingerprints rather than filesystem paths. The scan never deletes or repairs data; operators must review findings and use a verified backup before any manual repair.

API contract: [attachments diagnostics](../api/attachments/diagnostics.md).

## Remaining

- Add a guided operator repair workflow only after the report has been reviewed against real backup/restore cases.
- Attachment deletion is intentionally not exposed; proof and contract records remain append-only.
