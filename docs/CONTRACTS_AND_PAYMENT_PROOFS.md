# Business Records Database Design — Contracts, Payment Proofs & Payment Methods

Status: partially implemented, acceptance incomplete
Scope: database, API and UI for client contracts, proof-of-payment uploads, and Cash/EFT payment markings.  
Does not cover stock: parts already use `stock_intakes`, `stock_items`, `stock_allocations` and `stock_invoice_links`.  
See [PROCUREMENT_SUPPLIERS_AND_COURIERS.md](PROCUREMENT_SUPPLIERS_AND_COURIERS.md) for supplier, courier and landed-cost design.

---

## 1. What exists today

| Area | Tables | Current implementation |
|---|---|---|
| Contracts | `contracts`, `contract_documents` | Migration v20 creates the tables; core create/list/get/update/status methods and HTTP CRUD/status routes are implemented. Contract documents are metadata-only; upload and download routes are not implemented. |
| Payment proofs | `payment_proofs` | Migration v20 creates the metadata table and core metadata methods. No multipart upload, file streaming, payment payload integration or proof UI exists yet. |
| Payments | `payments` | Existing method values are retained; backend and MockApi now reject unsupported methods and preserve Cash, EFT, Card, SnapScan, Zapper and Other. |
| Stock | `stock_*` | Purchase cost, markup, allocation, immutable reversal history and audit trail are implemented. Supplier/courier master data and purchase/shipment workflows remain proposals. |
| Settings | `settings` | Single JSON row. |

The contract schema and core/API CRUD layer are partial foundations, not a finished contract feature. Migration v20 is additive and preserves existing records. File attachment storage, content sniffing, private file delivery, backup/restore of attachments, UI, and end-to-end acceptance remain unimplemented.

---

## 2. Goals

1. Record recurring or once-off **contracts** per client, including the signed contract file.
2. Attach **PDF or image proof of payment** to a recorded payment.
3. Mark every payment explicitly as **Cash**, **EFT**, or another supported method, and show that marking wherever payments are listed.
4. Keep issued invoices immutable; attachments hang off payments, not off invoice JSON.
5. Store files safely, relative to the app data directory, so a backup of `DataDir` includes the database and all proofs.

Non-goals for this phase: automatic invoice generation from contracts, debit orders, online payment gateways, OCR of proof files.

---

## 3. Entity model

```mermaid
erDiagram
  clients ||--o{ contracts : has
  contracts ||--o{ contract_documents : contains
  documents ||--o{ payments : receives
  payments ||--o{ payment_proofs : proves
  contracts ||--o{ documents : "billed by (optional)"

  contracts {
    text id PK
    text client_id FK
    text title
    text status
    text start_date
    text end_date
    text billing_cycle
    integer billing_day
    integer amount_cents
    text description
    text notes
    text created_at
    text updated_at
  }
  contract_documents {
    text id PK
    text contract_id FK
    text kind
    text original_filename
    text storage_path
    text mime_type
    integer size_bytes
    text sha256
    text uploaded_at
  }
  payment_proofs {
    text id PK
    text payment_id FK
    text original_filename
    text storage_path
    text mime_type
    integer size_bytes
    text sha256
    text uploaded_at
  }
```

### 3.1 `contracts`

```sql
CREATE TABLE IF NOT EXISTS contracts(
  id             TEXT PRIMARY KEY,
  client_id      TEXT NOT NULL REFERENCES clients(id),
  title          TEXT NOT NULL,
  status         TEXT NOT NULL CHECK(status IN ('draft','active','paused','ended','cancelled')),
  start_date     TEXT NOT NULL,
  end_date       TEXT,
  billing_cycle  TEXT NOT NULL CHECK(billing_cycle IN ('weekly','monthly','quarterly','annual','once_off')),
  billing_day    INTEGER CHECK(billing_day BETWEEN 1 AND 31),
  amount_cents   INTEGER NOT NULL CHECK(amount_cents >= 0),
  description    TEXT NOT NULL DEFAULT '',
  notes          TEXT NOT NULL DEFAULT '',
  created_at     TEXT NOT NULL,
  updated_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_contracts_client ON contracts(client_id, status);
```

Rules:

- `status = 'active'` means the agreement is in force. `ended` and `cancelled` are terminal; `paused` can return to `active`.
- `end_date` is null for open-ended agreements.
- `billing_day` is only meaningful for `weekly`, `monthly`, `quarterly` and `annual`; it may be null when the cycle starts from `start_date`.
- `amount_cents` is the agreed charge per cycle, excluding VAT (the app is a non-VAT vendor at 0%).
- `once_off` contracts use `start_date` and may use `end_date`; `billing_day` is null.
- A client may have more than one contract, but only one `active` contract per title is expected. Do not enforce this in the database until the UI supports merging duplicates.

Example: Avondrust Tannie, monthly support, R200.00, billing day 1, active from 2026-09-01.

### 3.2 `contract_documents`

```sql
CREATE TABLE IF NOT EXISTS contract_documents(
  id                TEXT PRIMARY KEY,
  contract_id       TEXT NOT NULL REFERENCES contracts(id) ON DELETE CASCADE,
  kind              TEXT NOT NULL CHECK(kind IN ('signed_contract','addendum','acceptance','other')),
  original_filename TEXT NOT NULL,
  storage_path      TEXT NOT NULL,
  mime_type         TEXT NOT NULL,
  size_bytes        INTEGER NOT NULL CHECK(size_bytes > 0),
  sha256            TEXT NOT NULL,
  uploaded_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_contract_documents_contract ON contract_documents(contract_id, uploaded_at);
```

A contract may have several documents: the signed agreement, addenda, and a signed acceptance page.

### 3.3 `payment_proofs`

```sql
CREATE TABLE IF NOT EXISTS payment_proofs(
  id                TEXT PRIMARY KEY,
  payment_id        TEXT NOT NULL REFERENCES payments(id) ON DELETE CASCADE,
  original_filename TEXT NOT NULL,
  storage_path      TEXT NOT NULL,
  mime_type         TEXT NOT NULL,
  size_bytes        INTEGER NOT NULL CHECK(size_bytes > 0),
  sha256            TEXT NOT NULL,
  uploaded_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_payment_proofs_payment ON payment_proofs(payment_id, uploaded_at);
```

One payment may have multiple proofs (for example a bank screenshot plus a matching receipt). The proof belongs to the payment, not the invoice, so partial payments each keep their own evidence.

### 3.4 Optional contract link on invoices

Only add this when contract invoices are actually generated from the contract screen:

```sql
ALTER TABLE documents ADD COLUMN contract_id TEXT REFERENCES contracts(id);
ALTER TABLE documents ADD COLUMN billing_period_start TEXT;
ALTER TABLE documents ADD COLUMN billing_period_end TEXT;
CREATE INDEX IF NOT EXISTS idx_documents_contract ON documents(contract_id);
```

Until then, leave `documents` unchanged. A contract can be recorded without linking historical invoices.

### 3.5 Payment method marking

No schema change is required. `payments.method` already stores the label. The change is validation plus presentation:

- Canonical values: `Cash`, `EFT`, `Card`, `Other`.
- Keep accepting legacy `SnapScan` and `Zapper`; display them as their own badge.
- Blank `method` on old rows displays as `Unspecified`; new payments must choose a method.
- `Cash` shows a green badge with a banknote icon.
- `EFT` shows a blue badge with a bank/arrow icon.
- The method is independent of invoice status. Recording a payment still moves the invoice to `partially_paid` or `paid` exactly as today.

Recommended API validation:

```text
method ∈ {Cash, EFT, Card, SnapScan, Zapper, Other}
reference required when method = EFT?      No, recommended only
reference accepted for Cash?               Yes (receipt book number)
```

Do not block a payment because proof is missing. Show a `No proof` marker instead.

---

## 4. File storage

Root: `<DataDir>\attachments\`

```text
attachments\
  clients\<client-id>\
    payments\<payment-id>\
      <proof-id>.pdf
      <proof-id>.jpg
    contracts\<contract-id>\
      <document-id>.pdf
```

Rules:

- Store `storage_path` relative to `DataDir`, never an absolute path. Moving the data directory or restoring a backup must keep working.
- Generate the stored filename from the new row ID plus a safe extension. Never reuse the uploaded filename on disk.
- Keep `original_filename` for display and for `Content-Disposition`.
- Write to a temporary file in the same directory, flush, then rename before committing the database row. Delete the temporary or orphaned file if the transaction fails.
- Store SHA-256 so duplicate uploads and corruption can be detected later.
- Maximum size: 10 MB per file (configurable through settings later).
- Accepted types:
  - `application/pdf` (`.pdf`, magic bytes `%PDF-`)
  - `image/png` (`.png`)
  - `image/jpeg` (`.jpg`, `.jpeg`)
  - `image/webp` (`.webp`)
- Reject everything else with `415 UNSUPPORTED_MEDIA_TYPE`. Validate magic bytes, not just the extension or browser-supplied MIME type.
- Do not serve directory listings. The file endpoint must resolve the row, then stream the stored path under the attachments root; reject any path that escapes it.
- Audit log entries: `payment_proof.upload`, `payment_proof.delete`, `contract_document.upload`, `contract_document.delete`.

Proofs are private internal records. Do not add them to client-facing invoice PDFs.

---

## 5. API contract

All endpoints remain under `/api/v1`. JSON unless marked multipart.

### 5.1 Payments

`POST /documents/{id}/payments` — unchanged JSON body, with stricter `method` validation.

```json
{
  "date": "2026-11-12",
  "amountCents": 20000,
  "method": "Cash",
  "reference": "Receipt 041"
}
```

`POST /payments/{id}/proofs` — `multipart/form-data`, field `file`.

Response `201`:

```json
{
  "id": "proof-...",
  "paymentId": "pay-...",
  "originalFilename": "fnb-notice.pdf",
  "mimeType": "application/pdf",
  "sizeBytes": 84213,
  "sha256": "…",
  "uploadedAt": "2026-11-12T17:05:00Z"
}
```

`GET /payments/{id}/proofs` — metadata list, no file bytes.

`GET /proofs/{id}/file` — streams the file. `Content-Disposition: inline` for PDF/images; use `filename*=UTF-8''…` with the original filename safely encoded.

`DELETE /proofs/{id}` — optional. If added, delete the row and the file, and write an audit entry. Refuse only if the app later makes proofs legally required.

The document payload should include proof metadata under each payment:

```json
{
  "payments": [
    {
      "id": "pay-...",
      "date": "2026-11-12",
      "amountCents": 20000,
      "method": "Cash",
      "reference": "Receipt 041",
      "proofs": [
        { "id": "proof-...", "originalFilename": "receipt.jpg", "mimeType": "image/jpeg" }
      ]
    }
  ]
}
```

### 5.2 Contracts

- `GET /contracts?status=active&clientId=…` — list.
- `POST /contracts` — create.
- `GET /contracts/{id}` — contract, documents and linked invoice summaries.
- `PUT /contracts/{id}` — update draft/active fields; changing `amount_cents` does not rewrite issued invoices.
- `POST /contracts/{id}/status` — `{ "status": "paused" | "active" | "ended" | "cancelled" }`.
- `POST /contracts/{id}/documents` — multipart `file` plus `kind`.
- `GET /contracts/{id}/documents` — metadata list.
- `GET /contract-documents/{id}/file` — stream.
- `DELETE /contract-documents/{id}` — optional.

Contract create body:

```json
{
  "clientId": "cli-...",
  "title": "Monthly computer support",
  "status": "active",
  "startDate": "2026-09-01",
  "endDate": null,
  "billingCycle": "monthly",
  "billingDay": 1,
  "amountCents": 20000,
  "description": "Ongoing monthly support arrangement.",
  "notes": ""
}
```

Validation errors use the existing shape:

```json
{ "error": { "code": "VALIDATION_FAILED", "message": "...", "fields": { "amountCents": "Must be zero or greater" } } }
```

Do not hard-delete a contract that has documents or linked invoices. End or cancel it instead.

### 5.3 MCP tools

Optional, phase 2:

- `list_contracts`, `create_contract`, `update_contract_status`
- `attach_payment_proof` would need base64 input because MCP has no file upload; prefer leaving proof upload to the UI.

---

## 6. UI: the “mark as paid” area

### 6.1 Record Payment modal

Replace the plain method `<select>` with a prominent two-option control, keeping the extra methods behind “More”:

```text
[ Cash ]  [ EFT ]  [ Card ▾ ]

Amount      R [ 200.00 ]   Pay full balance
Date        [ 2026-11-12 ]
Reference   [ Receipt 041 ]        (label changes: Cash receipt / Bank reference)
Proof       [ Drop PDF or image ]  (optional, max 10 MB)
            fnb-notice.pdf  84 KB  [view] [remove]
```

Behaviour:

- Cash selected: label the reference field “Cash receipt / book number”; do not demand a bank reference.
- EFT selected: label it “Bank reference”; show “Attach proof of payment” as the recommended action.
- The proof can be selected before submit. The modal uploads it after the payment is created.
- If the payment succeeds but the upload fails, keep the modal open with: “Payment saved. Proof upload failed — retry.” Never roll back the payment because a file failed.
- If the user closes without a proof on an EFT payment, the payment is still valid; the payments panel shows `No proof`.
- Existing overpayment and amount validations stay unchanged.

### 6.2 Payments panel on the invoice

Each row shows:

```text
[Cash]  R200.00   12 Nov 2026   Receipt 041
        Proof: receipt.jpg (view)
```

- Badge colour: Cash green, EFT blue, other slate.
- A paperclip count when there are multiple proofs.
- “View” opens `GET /proofs/{id}/file` in a new tab; “Download” uses the original filename.
- Keep the existing running balance and “+ Add Payment” button.

### 6.3 Contracts screen

New sidebar item **Contracts**:

- List: client, title, status, amount per cycle, next billing date, document count.
- Filters: active/ended, client.
- Detail drawer/page: dates, amount, description, notes, signed contract upload, linked invoices.
- Client detail: a “Contracts” card listing that client’s agreements.
- Phase 2: “Create invoice for this period” from an active contract, pre-filling the client, line item and period.

Avondrust’s three R200 payments can be entered as three invoices or as one contract with three payments once the contract screen exists; the contract itself should start 2026-09-01 at R200/month.

---

## 7. Validation & security

- Local single-user app, but the API still validates every field.
- Multipart requests must enforce the size limit before reading the whole body (`http.MaxBytesReader`).
- Reject filenames containing path separators; use only the generated storage name.
- Serve files with `X-Content-Type-Options: nosniff` and a restrictive `Content-Security-Policy` for inline PDFs.
- Never trust the browser MIME type; sniff the first bytes.
- Store the file outside any directory the static frontend serves.
- Backups must copy `DataDir` including `attachments\`; a database-only backup will contain rows whose files are missing. Add a startup consistency check that reports missing files rather than deleting rows.
- Deleting a payment is not currently supported. If it is added later, `payment_proofs` cascades; delete the files in the same operation.

---

## 8. Migration plan

The project has no migration runner; `core.NewService` runs idempotent `ensure…` functions after the base schema. Add:

```go
if err := ensureContractTables(db); err != nil { … }
if err := ensurePaymentProofTables(db); err != nil { … }
```

Order in `NewService`:

1. base schema
2. column migrations
3. stock tables
4. contract tables
5. payment-proof tables

`CREATE TABLE IF NOT EXISTS` and `CREATE INDEX IF NOT EXISTS` make the change safe on the existing live database. No existing table is rebuilt and no payment data is rewritten.

Backfill:

- Existing payments keep their `method`; blank methods display as `Unspecified`.
- No proofs exist, so every old payment shows `No proof`.
- Existing contracts are entered manually; the Avondrust one is the first candidate.

---

## 9. Acceptance tests

1. Create a monthly contract with `amountCents = 20000`, billing day 1; list it as active.
2. Attach a PDF and a JPG to the contract; both download with the original filenames.
3. Reject an `.exe` renamed to `.pdf` with `415`.
4. Reject a file over 10 MB with `413`.
5. Record an EFT payment without proof; invoice status becomes `paid`; panel shows `No proof`.
6. Upload a PDF proof to that payment; panel shows `EFT`, the bank reference and one proof.
7. Record a Cash payment; panel shows the green `Cash` badge.
8. Two proofs on one payment both appear and download.
9. Payment succeeds even when the proof upload fails; retry succeeds without creating a second payment.
10. A database backup restored on another machine resolves proofs through relative paths.
11. Existing invoices 001–009 still load and export unchanged.

---

## 10. Open decisions

| Decision | Recommendation |
|---|---|
| Store attachments under `DataDir` or the Google Drive client folder? | `DataDir\attachments` — one portable backup unit; export copies later if wanted |
| One proof per payment or many? | Many |
| Require proof before an invoice can be marked paid? | No; show `No proof` and a follow-up flag instead |
| Auto-generate monthly contract invoices? | Phase 2; phase 1 records the contract and links invoices manually |
| Allow deleting proofs? | Yes, with an audit entry; do not delete payment rows |
| Contract versioning for amended signed PDFs? | Keep multiple `contract_documents` rows with `kind = addendum`; no version column needed |
| Payment methods beyond Cash/EFT? | Keep Card, SnapScan, Zapper, Other for compatibility; Cash and EFT are the primary markings |


## Implementation status: 17 December 2026

The contract and payment-proof attachment workflows now use private DataDir storage. Contract documents belong to a contract; proof-of-payment files belong to an exact invoice payment. Both workflows expose safe metadata only, keep filesystem paths out of JSON, validate PDF/PNG/JPEG/WebP content and size, use generated storage names, verify SHA-256 before serving, and are included in backup/restore integrity checks.

The Contracts screen supports contract document upload, listing, preview and a prepared Save file link. Invoice payment history supports proof upload, listing, preview and a prepared Save file link. PaymentModal can attach an optional proof while recording a payment. If proof upload fails after the payment is recorded, retry reuses the same payment ID and does not create a second payment. Re-uploading identical bytes to the same payment returns the existing proof metadata rather than creating a duplicate.

Implementation and endpoint details:
- docs/security/contract-attachments.md
- docs/security/payment-proofs.md
- docs/api/contracts/documents-*.md
- docs/api/documents/payment-proofs-*.md

Remaining attachment maintenance work is orphan-file/missing-metadata reconciliation. Attachment deletion is intentionally not exposed; both metadata ledgers remain append-only.
