# POST /stock/purchases/{id}/status

## ApiClient method

setPurchaseStatus.

## MCP tool

not_exposed.

## Request

Body accepts status ordered or cancelled.

## Response

Returns the complete purchase with updated lifecycle status.

## Errors

404 NOT_FOUND; 409 PURCHASE_STATUS_CONFLICT.

## Rules and side effects

Draft may be ordered or cancelled. Ordered and partially received may be cancelled; received stock is retained. Ordered lines become immutable.

## Example

JSON body with status ordered.

## Used by

Procurement administration Purchases tab.
