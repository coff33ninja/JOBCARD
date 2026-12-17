# GET /stock/purchases

## ApiClient method

listPurchases.

## MCP tool

not_exposed.

## Request

Optional supplierId, status, from and to query filters. Dates use YYYY-MM-DD.

## Response

Returns purchase records with supplier, lines, received quantities, status and ZAR-cent total.

## Errors

400 VALIDATION_FAILED for invalid filters.

## Rules and side effects

Read-only. Results are ordered newest order date first.

## Example

[]

## Used by

Procurement administration Purchases tab.
