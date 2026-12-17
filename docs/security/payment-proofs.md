# Private proof-of-payment attachments

Status: backend storage, upload/list/private download, invoice association, payment-history display, upload retry and preview/download controls are implemented.

## Association and storage

A proof belongs to one recorded invoice payment, not merely to the invoice. Its private file is stored beneath:

**DataDir/attachments/clients/<client-id>/payments/<payment-id>/**

The filename is generated from a cryptographically random proof ID and the validated extension. The original filename is metadata only. StoragePath is excluded from all JSON responses. Payment records expose a safe proofs array, including an empty array when no proofs exist.

## API

- **POST /api/v1/payments/{id}/proofs** uploads a multipart file to an existing invoice payment.
- **GET /api/v1/payments/{id}/proofs** lists metadata for that payment.
- **GET /api/v1/payment-proofs/{id}/file** streams one proof after path and integrity checks.

The existing API security middleware applies to all routes. Multipart is accepted only for the two dedicated upload routes (contract documents and payment proofs).

## Validation and retry behavior

Accepted files are PDF, PNG, JPEG and WebP, up to 10 MiB. The server validates extension and content signature, ignores the browser-supplied MIME type, rejects empty/oversized files and path-bearing filenames, and computes SHA-256.

If the same payment receives the same file bytes again and the existing stored file still passes its integrity check, the API returns the existing proof metadata instead of creating a duplicate. This makes a retry safe when the client loses the upload response. If the existing bytes are missing or corrupt, a new proof record is created so the attachment can be repaired. A different file creates a separate proof record. A failed metadata insert removes the newly published file.

PaymentModal records the payment first and retains its payment ID while retrying a failed proof upload. It never submits the payment a second time during that retry. If the modal is closed after an upload failure, invoice payment history still offers an attach-proof control for that existing payment.

## Private download and preview

The download handler resolves metadata first, verifies path containment beneath the private attachments root, rejects symlink escapes and non-regular/missing files, then verifies size, SHA-256 and content signature. Responses use the validated MIME type, inline content disposition, nosniff, restrictive sandbox CSP and private no-store caching.

The invoice payment history displays proof filenames and offers preview and download controls. PDF and image previews are rendered inline from a fetched Blob URL. For downloads, the app fetches the private file first and then renders a direct Save file link; the browser starts the download from that explicit user click.

## Backup and restore

The backup creator includes all regular files beneath DataDir and records size and SHA-256. Restore verifies the archive manifest and extracted file hashes before publishing the restored tree. Backup regression coverage includes both contract-document and payment-proof attachment paths.

## Validation evidence

- Go API tests cover payment association, upload/list/download, invoice response metadata, private path omission, spoofed/unsupported/empty/oversized/traversal files, unknown payments, corrupted stored bytes, and same-file retry idempotency.
- Backup restore tests cover payment-proof file bytes.
- Frontend tests cover MockApi and real HttpApi payment-proof upload/list/retrieval.
- Headless Edge acceptance exercised a failed spoofed-file upload followed by a valid-PDF retry. The invoice retained exactly one payment and exactly one proof. The proof preview rendered at desktop and a forced 390px mobile viewport with no horizontal overflow. The Save file link rendered and the API returned the exact bytes, but Edge canceled the automated browser download; confirm the final save click in a normal interactive browser during Stage 3.

## Remaining

- Add a guided operator repair workflow only after read-only diagnostics findings have been reviewed against verified backup/restore cases; no automatic deletion or repair is performed.
- Payment-proof deletion is intentionally not exposed; records remain append-only.
