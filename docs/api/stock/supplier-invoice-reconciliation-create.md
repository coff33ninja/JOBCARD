# POST /stock/supplier-invoices/{id}/reconciliation

## ApiClient method

reconcileSupplierInvoice.

## MCP tool

not_exposed.

## Request

JSON body with a lines array. Each line requires purchaseLineId, description, quantity, subtotalCents and taxCents. Every purchase line may appear once. Quantities are checked against ordered quantity remaining after earlier reconciliations.

## Response

HTTP 201 with the immutable reconciliation snapshot and per-line purchase-order, receiving and price-variance comparisons.

## Errors

404 NOT_FOUND; 409 SUPPLIER_INVOICE_VOIDED; 409 SUPPLIER_INVOICE_ALREADY_RECONCILED; 409 SUPPLIER_INVOICE_QUANTITY_EXCEEDED; 422 VALIDATION_FAILED.

## Rules and side effects

Line subtotal and tax totals must exactly match the supplier invoice header. A line may be invoiced before stock is received; the response identifies the portion not yet received. Positive price variance means the supplier billed more than the purchase-order cost; negative means less. Reconciliation and audit entry commit in one transaction. One reconciliation per invoice. An identical retry returns the original snapshot; a changed payload returns 409. Header and lines are append-only. Existing invoices remain valid and unreconciled until explicitly reconciled. No stock or receiving quantities are changed.

## Example

```json
{
  "lines": [
    {
      "purchaseLineId": "purchase-line-id",
      "description": "1TB SSD",
      "quantity": 2,
      "subtotalCents": 20000,
      "taxCents": 3000
    }
  ]
}
```

## Used by

Procurement administration Purchases tab and supplier invoice register.
