# POST /stock/return-dispatches/{id}/proofs and GET /stock/return-dispatch-proofs/{id}/download

## ApiClient methods

- `uploadSupplierReturnDispatchProof(id, proofType, file)`
- `downloadSupplierReturnDispatchProof(id)`

## MCP tool

`not_exposed`

## Request

Upload uses `multipart/form-data` with a `file` field and a `proofType` field (`dispatch` or `receipt`).

Accepted formats: PDF, PNG, JPEG and WebP. Maximum file size is 10 MB.

Download uses `GET /api/v1/stock/return-dispatch-proofs/{id}/download`.

## Response

Upload returns immutable proof metadata: ID, dispatch, proof type, original filename, MIME type, byte size, SHA-256 and upload timestamp. Download returns the verified original file.

## Errors

- `NOT_FOUND`: dispatch or proof does not exist.
- `FILE_REQUIRED`, `INVALID_MULTIPART`, `INVALID_FILENAME`, `EMPTY_FILE`, `UNSUPPORTED_MEDIA_TYPE`, `UPLOAD_TOO_LARGE`: upload validation failed.
- `INVALID_PROOF_STAGE`: receipt proof requires courier status `delivered`; cancelled dispatches cannot receive proof.
- `DUPLICATE_ATTACHMENT`: same proof content already exists.
- `ATTACHMENT_INTEGRITY_ERROR`: a duplicate metadata record has a missing/corrupt file.
- `SUPPLIER_RETURN_DISPATCH_PROOF_INTEGRITY_FAILED`: stored file is missing or fails its size/MIME/SHA-256 verification at download.

## Rules and side effects

- Proof files are written under the private attachments directory with restricted file permissions.
- The database stores metadata, a relative storage path and SHA-256. Storage paths are not returned to clients.
- Dispatch proof can be uploaded after booking; receipt proof is accepted only after delivery.
- Duplicate uploads of the same proof content return the existing metadata when the stored file verifies.
- Proof metadata is append-only; stored files are checked against recorded size and SHA-256 before download.
- Attachment diagnostics include supplier-return dispatch proofs.

## Example

```http
POST /api/v1/stock/return-dispatches/dispatch-123/proofs
Content-Type: multipart/form-data
```

## Used by

Purchases view for courier handover and supplier delivery evidence.
