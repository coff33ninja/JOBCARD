# POST /stock/purchases

## ApiClient method

createPurchase.

## MCP tool

not_exposed.

## Request

Requires Idempotency-Key. Body: supplierId, orderDate, optional expectedDate, supplierInvoiceNumber, notes and 1-100 lines. Each line has description, quantity, unitCostCents, markupPercent (8-10), and notes.

## Response

HTTP 201 with the complete draft purchase and generated annual PO reference.

## Errors

400 VALIDATION_FAILED; 404 NOT_FOUND; 409 SUPPLIER_ARCHIVED; 409 IDEMPOTENCY_KEY_REUSED.

## Rules and side effects

Supplier must be active. Creation, reference assignment and audit event are transactional. Matching retries return the original purchase.

## Example

JSON body with supplierId, orderDate, and lines containing description, quantity, unitCostCents and markupPercent.

## Used by

Procurement administration Purchases tab.
