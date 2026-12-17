# POST /stock/suppliers

Create a supplier master record.

## ApiClient method
`createSupplier` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
JSON supplier fields: name (required), contactPerson, phone, email, website, accountNumber, vatNumber, address, paymentTermsDays, leadTimeDays and notes.

## Response
- Status: `201 Created`
- Type: `Supplier`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid fields or day ranges |
| 409 | `NAME_ALREADY_EXISTS` | Case-insensitive duplicate name |

## Rules and side effects
Writes a supplier-created audit event. Names are unique case-insensitively. Supplier bank details are intentionally not stored.

## Example
`POST /api/v1/stock/suppliers` with `{"name":"Parts Shop","paymentTermsDays":30,"leadTimeDays":4}`.

## Used by
Reserved for Inventory supplier administration.
