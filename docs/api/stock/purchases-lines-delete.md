# DELETE /stock/purchases/{id}/lines/:lineId

## ApiClient method

deletePurchaseLine.

## MCP tool

not_exposed.

## Request

No request body.

## Response

Returns the complete purchase with line removed and total recalculated.

## Errors

404 NOT_FOUND; 409 PURCHASE_NOT_EDITABLE; 409 PURCHASE_LINE_REQUIRED.

## Rules and side effects

Only draft lines can be removed. The final remaining line cannot be deleted. Purchase records are never hard-deleted.

## Example

DELETE /api/v1/stock/purchases/purchase-id/lines/line-id

## Used by

Procurement administration Purchases tab.
