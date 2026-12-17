# PUT /stock/purchases/{id}/lines/:lineId

## ApiClient method

updatePurchaseLine.

## MCP tool

not_exposed.

## Request

Body: description, quantity, unitCostCents, markupPercent (8-10), and notes.

## Response

Returns the complete purchase with updated line and recalculated total.

## Errors

404 NOT_FOUND; 409 PURCHASE_NOT_EDITABLE; 400 VALIDATION_FAILED.

## Rules and side effects

Only draft purchase lines can be edited. Update and audit event are transactional.

## Example

JSON body with description, quantity, unitCostCents, markupPercent and notes.

## Used by

Procurement administration Purchases tab.
