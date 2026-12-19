# POST /stock/intakes

Record a purchase or stock that was already on hand.

## ApiClient method

`createStockIntake`

## MCP tool

`create_stock_intake`

## Request

```json
{
  "source": "purchase",
  "supplier": "Parts Shop",
  "supplierId": "supplier-existing-id",
  "couriered": true,
  "courierCostCents": 1000,
  "items": [
    {
      "description": "SSD",
      "quantity": 2,
      "unitCostCents": 10000,
      "markupPercent": 10,
      "serialNumbers": ["SSD-SN-001", "SSD-SN-002"],
      "warrantyMonths": 24,
      "warrantyTerms": "24-month manufacturer warranty"
    },
    {
      "description": "RAM",
      "quantity": 1,
      "unitCostCents": 10000,
      "markupPercent": 8
    }
  ]
}
```

Use `source: "on_hand"` for stock being entered from existing inventory; supplier and courier details are omitted or empty. For purchases, `supplierId` is optional: if omitted, the supplier name is matched case-insensitively or a new supplier master record is created automatically. When `supplierId` is supplied, the server verifies that the selected active supplier matches the supplied name.

Required header:
- `Idempotency-Key`: 8-128 ASCII letters, digits, or `._:-` characters. Reuse the same key only when retrying the exact same intake after an uncertain network result. Keys are globally unique across stock intakes.

## Response

`201 Created` with the stock entries created by the intake.

## Errors

- 400 IDEMPOTENCY_KEY_REQUIRED: missing Idempotency-Key header.
- `400 VALIDATION_FAILED` — invalid source, missing purchase supplier, invalid quantity/cost/markup, courier details inconsistent with the source, or invalid idempotency key.
- `404 NOT_FOUND` — the selected supplier ID does not exist.
- `409 SUPPLIER_ARCHIVED` — the selected or name-matched supplier is archived.
- `409 IDEMPOTENCY_KEY_REUSED` — the key was already used for a different intake payload.
- `500 INTERNAL_ERROR` — the intake could not be stored.

## Rules and side effects

- Every item must have a positive quantity and unit cost, and a markup of 8%, 9%, or 10%.
- Serial tracking is optional per intake line. When `serialNumbers` is supplied, the list must contain exactly one unique serial per unit; serial numbers are globally unique, case-insensitively.
- `warrantyMonths` is optional from 0-120 and `warrantyTerms` is limited to 300 characters. Warranty details require serial tracking. Warranty start is the intake timestamp and expiry is calculated from the selected month count.
- Serial-tracked units are assigned individually during stock allocation and are linked to allocation reversals and supplier returns. Warranty and repair history is recorded through the stock serial event endpoint.
- Purchased stock must include its supplier. Existing stock on hand cannot include a courier charge.
- When a purchase is couriered, the courier cost is split between its items in proportion to each item's purchase value. Rounding cents are fully distributed.
- The intake and all its item entries are saved atomically.
- An identical retry with the same `Idempotency-Key` returns the existing stock items without increasing inventory again. A different payload or item set using the same key is rejected. The key and request fingerprint are stored in SQLite and survive application restarts.

## Example

```http
POST /api/v1/stock/intakes
Content-Type: application/json
Idempotency-Key: stock-intake-request-001

{"source":"purchase","supplier":"Parts Shop","couriered":false,"courierCostCents":0,"items":[{"description":"SSD","quantity":2,"unitCostCents":10000,"markupPercent":9}]}
```

## Used by

- Inventory intake form
- `create_stock_intake` MCP tool
