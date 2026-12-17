# GET /stock/purchases/{id}/receipts

## ApiClient method

listPurchaseReceipts.

## MCP tool

not_exposed.

## Request

No request body.

## Response

Returns immutable receipt headers with received date and lines linked to purchase lines and stock item IDs.

## Errors

404 NOT_FOUND for an unknown purchase.

## Rules and side effects

Read-only. Receipt history remains available after purchase cancellation.

## Example

JSON array of receipt records with id, receivedAt and lines.

## Used by

Procurement administration Purchases tab.
