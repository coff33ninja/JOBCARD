# GET /stock/serials

## ApiClient method

`listStockSerials()`

## MCP tool

`not_exposed`

## Request

`GET /api/v1/stock/serials`

No request body or query parameters.

## Response

Returns serial-tracked stock units newest first, including stock item, serial number, stock status, linked allocation, warranty dates/terms, current warranty status and immutable event history.

## Errors

- `INTERNAL_ERROR`: serial register could not be read.

## Rules and side effects

- Read-only.
- Serial numbers are globally unique, case-insensitively.
- Only available serials can be allocated or selected for a supplier return.
- Serial status follows receipt, allocation/reversal and supplier-return lifecycle.
- Warranty/repair events are append-only.

## Example

```http
GET /api/v1/stock/serials
```

```json
[
  {
    "id": "serial-123",
    "stockItemId": "stock-456",
    "itemDescription": "1TB SSD",
    "serialNumber": "SSD-SN-001",
    "status": "available",
    "allocationId": null,
    "warrantyStart": "2026-12-18T10:00:00Z",
    "warrantyEnd": "2028-12-18T10:00:00Z",
    "warrantyTerms": "24-month manufacturer warranty",
    "warrantyStatus": "none",
    "events": []
  }
]
```

## Used by

Inventory view serial and warranty register.
