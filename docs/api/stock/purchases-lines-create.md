# POST /stock/purchases/{id}/lines

## ApiClient method

addPurchaseLine.

## MCP tool

not_exposed.

## Request

Body: description, quantity, unitCostCents, markupPercent (8-10), and notes.

## Response

Returns the complete purchase with added line and recalculated total.

## Errors

404 NOT_FOUND; 409 PURCHASE_NOT_EDITABLE; 400 VALIDATION_FAILED.

## Rules and side effects

Only draft purchases can gain lines. Purchase must retain at least one line.

## Example

JSON body with description, quantity, unitCostCents, markupPercent and notes.

## Used by

Procurement administration Purchases tab.
