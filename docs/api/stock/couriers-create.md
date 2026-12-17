# POST /stock/couriers

Create a courier company record.

## ApiClient method
`createCourier` (HTTP route implemented; frontend ApiClient wrapper not yet added).

## MCP tool
`not_exposed`

## Request
JSON fields: name (required), phone, email, accountNumber, trackingUrl and notes.

## Response
- Status: `201 Created`
- Type: `Courier`

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid fields |
| 409 | `NAME_ALREADY_EXISTS` | Case-insensitive duplicate name |

## Rules and side effects
Writes an audit event. Courier account identifiers are stored as ordinary references; no bank details are collected.

## Example
`POST /api/v1/stock/couriers` with `{"name":"Fast Parcel"}`.

## Used by
Reserved for Inventory courier administration.
