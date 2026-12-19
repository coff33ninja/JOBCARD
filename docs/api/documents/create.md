# POST /documents

Create a new draft document (invoice, quotation, or job card). A required idempotency key makes uncertain network retries safe.

## ApiClient method
`createDraft`

## MCP tool
`create_draft`

## Request
Required header:
- `Idempotency-Key` (string, required): 8-128 ASCII letters, digits, or `._:-` characters. Reuse this key only for an identical document-creation request.

Body:
- `type` ("quotation" | "invoice" | "jobcard", required)
- `clientId` (string, required)
- `reference` (string, required)
- `scope` (string, optional)
- `jobCardId` (string, optional)
- `quotationId` (string, optional)
- `workItems` (WorkItem[], optional)
- `intakeItems` (`{ label: string, value: string }[]`, optional): equipment and condition received
- `diagnosticSections` (`{ title: string, status: string, details: string }[]`, optional)
- `authorization` (`{ technicianSignature, technicianDate, clientSignature, clientDate }`, optional; all values are strings)
- `lines` (LineItem[], optional): each line may include `discountBasisPoints` (0–10000; 100 = 1%)
- `documentDiscountBasisPoints` (integer, optional): document-level percentage after line discounts (0–10000; 100 = 1%)
- `depositCents` (Cents, optional): required-deposit target on a quotation; it cannot exceed the discounted document total and is not itself a payment receipt.
- `terms` (string, optional)
- `exclusions` (string, optional)
- `turnaround` (string, optional)
- `notes` (string, optional)

## Response
- Status: `201 Created`
- Type: `Doc`
- Returns draft document with `number: null` and `status: "draft"`. Replaying the same request and key returns the original document with the same `201 Created` status.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `IDEMPOTENCY_KEY_REQUIRED` | Idempotency-Key header is missing |
| 400 | `VALIDATION_FAILED` | Missing type, clientId, or reference, or invalid idempotency key |
| 409 | `IDEMPOTENCY_KEY_REUSED` | The key was already used with a different document payload |
| 409 | `IDEMPOTENCY_TARGET_DELETED` | The original draft was deleted; use a new key to create a new document |

## Rules and side effects
- Document is saved with `number: null` and `status: "draft"`.
- The required key and normalized request fingerprint are stored atomically with the document. A matching retry returns the original draft; a changed payload is rejected. The key tombstone remains if the draft is later deleted so a delayed retry cannot silently recreate it.
- Calculates gross subtotal, line discounts, document discount, taxable subtotal, VAT and total based on the configured tax rate. Discounts are applied before VAT; all discount amounts and totals are server-calculated.
- When using `newClient`, check for existing clients with [POST /clients/check-duplicates](../clients/check-duplicates.md) first; this warns about possible matches but does not block creation.

Money is server-authoritative: each gross line amount is recomputed as round(qty x unitPriceCents), line discounts and the document discount are rounded to cents, and any supplied line/document totals are ignored. VAT is calculated from the post-discount taxable subtotal using the current `taxRate` setting. See `docs/financial-discounts.md`. `jobCardId` and `quotationId`, when given, must reference an existing job card or quotation.

## Example
Request: `POST /api/v1/documents`
Header: `Idempotency-Key: document-create-001`
```json
{
  "type": "quotation",
  "clientId": "cli-1",
  "reference": "Dell Latitude 5420",
  "scope": "Battery replacement",
  "intakeItems": [{ "label": "Charger", "value": "Received with laptop" }],
  "diagnosticSections": [{ "title": "Battery test", "status": "FAILED", "details": "Battery does not hold charge." }],
  "authorization": {
    "technicianSignature": "Example Technician",
    "technicianDate": "2026-10-12",
    "clientSignature": "Example Client",
    "clientDate": "2026-10-12"
  },
  "documentDiscountBasisPoints": 500,
  "lines": [{ "description": "OEM Battery", "detail": "Replacement part", "qty": 1, "unitPriceCents": 120000, "discountBasisPoints": 1000 }]
}
```

Response:
```json
{
  "id": "doc-draft-1",
  "type": "quotation",
  "number": null,
  "clientId": "cli-1",
  "status": "draft",
  "lines": [{ "description": "OEM Battery", "qty": 1, "unitPriceCents": 120000, "discountBasisPoints": 1000, "discountCents": 12000, "totalCents": 108000 }],
  "subtotalCents": 120000,
  "documentDiscountBasisPoints": 500,
  "documentDiscountCents": 5400,
  "discountCents": 17400,
  "taxCents": 15390,
  "totalCents": 117990
}
```

## Used by
Document Editor create flow.
