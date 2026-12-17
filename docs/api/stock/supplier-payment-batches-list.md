# GET /stock/suppliers/{id}/payment-batches

## ApiClient method

listSupplierPaymentBatches.

## MCP tool

not_exposed.

## Request

No request body. The path ID is the supplier ID.

## Response

HTTP 200 with the supplier's posted remittances, each including its immutable allocations and linked invoice/payment identifiers. Results are ordered newest first and limited to the latest 200 batches.

## Errors

Returns an empty array when the supplier has no posted payment batches.

## Rules and side effects

Read-only. Reversing an allocated child payment does not alter the original remittance amount or allocation record; the affected invoice payment history contains the reversal.

## Example

GET `/api/v1/stock/suppliers/{id}/payment-batches`.

## Used by

Procurement Purchases supplier payment allocation workflow.
