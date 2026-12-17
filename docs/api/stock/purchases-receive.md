# POST /stock/purchases/{id}/receive

## ApiClient method

receivePurchase.

## MCP tool

not_exposed.

## Request

Requires Idempotency-Key. Body: lines array with unique lineId and positive whole-unit quantity.

## Response

HTTP 201 with receipt ID/date, updated purchase and newly created stock items.

## Errors

404 NOT_FOUND; 409 PURCHASE_NOT_RECEIVABLE; 409 RECEIPT_QUANTITY_EXCEEDED; 409 IDEMPOTENCY_KEY_REUSED.

## Rules and side effects

Only ordered or partially received purchases can be received. Stock intake, stock links, received quantities, purchase status, immutable receipt history and audit event commit in one transaction. Partial receipts are supported.

## Example

JSON body with lines array containing lineId and quantity.

## Used by

Procurement administration Purchases tab.
