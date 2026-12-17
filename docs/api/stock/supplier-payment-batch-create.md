# POST /stock/suppliers/{id}/payment-batches

## ApiClient method

createSupplierPaymentBatch.

## MCP tool

not_exposed.

## Request

Requires an Idempotency-Key header and a JSON body containing date, method, reference, notes and at least two allocations. Each allocation contains supplierInvoiceId and amountCents. All invoices must belong to the supplier in the path, remain open and have sufficient outstanding balance. Each invoice may appear once.

The batch total is derived from the allocation amounts. The entire transfer must be allocated across the selected invoices.

## Response

HTTP 201 with the posted supplier payment batch and immutable allocations, including the child supplier payment IDs and invoice references.

## Errors

404 NOT_FOUND; 409 IDEMPOTENCY_KEY_REUSED; 409 SUPPLIER_PAYMENT_INVOICE_MISMATCH; 409 SUPPLIER_INVOICE_NOT_ALLOCATABLE; 422 SUPPLIER_OVERPAYMENT_REJECTED; 422 VALIDATION_FAILED.

## Rules and side effects

One remittance creates one supplier payment batch and one child payment per invoice allocation. Every child payment participates in the existing invoice balance, status, audit and reversal ledgers. A reversal is recorded against its individual child payment; it does not rewrite the original batch or allocation. Batch posting, all child payments, allocations and audit records commit atomically. The batch header and allocation rows are immutable after posting. Identical retries return the original batch; changed payloads with the same key are rejected.

## Example

```json
{
  "date": "2026-12-18",
  "method": "EFT",
  "reference": "BANK-REM-001",
  "notes": "One bank transfer for two invoices",
  "allocations": [
    { "supplierInvoiceId": "invoice-1", "amountCents": 12500 },
    { "supplierInvoiceId": "invoice-2", "amountCents": 22500 }
  ]
}
```

## Used by

Procurement Purchases supplier payment allocation workflow.
