# Line and document discounts

JobCard supports percentage discounts at two levels:

- **Line discount:** applied to the gross amount of that individual line.
- **Document discount:** applied once to the subtotal remaining after all line discounts.

Both are stored as integer basis points to avoid floating-point percentages in the API. 100 basis points is 1.00%; 10000 is 100.00%. The accepted range is 0–10000.

## Calculation order

1. Calculate each gross line amount as quantity × unit price, rounded to the nearest cent using the existing half-up rule.
2. Calculate each line discount from that gross line amount. Discount amounts are rounded to the nearest cent, half up.
3. Subtract all line discounts from the gross subtotal.
4. Apply the document percentage to that post-line-discount amount, rounded once to the nearest cent.
5. Subtract the document discount to obtain the taxable subtotal.
6. Calculate VAT on the taxable subtotal using the business tax rate and the existing cent-rounding rule.
7. Add VAT to the taxable subtotal to obtain the document total.

Discounts therefore reduce the VAT base. The backend recalculates all discount amounts and totals; clients cannot supply authoritative discountCents, subtotalCents, taxCents or totalCents values.

## Stored and returned values

- subtotalCents: gross subtotal before discounts.
- lines[].discountBasisPoints: line percentage.
- lines[].discountCents: server-calculated line discount.
- lines[].totalCents: line amount after its line discount.
- documentDiscountBasisPoints: document percentage after line discounts.
- documentDiscountCents: server-calculated document discount.
- discountCents: total of all line and document discounts.
- taxCents: VAT on subtotalCents minus discountCents.
- totalCents: taxable subtotal plus VAT.

Older documents default to zero discounts. The built-in DOCX template now includes the discount column and summary rows. Custom DOCX templates remain user-controlled and can use the placeholders {{line.discount}}, {{line.discount_percent}}, {{line_discount}}, {{document_discount}}, {{document_discount_percent}}, {{discount_total}} and {{taxable_subtotal}} to display the same breakdown.

## Required deposits

The quotation `depositCents` field is a required-deposit target, not a payment receipt. It must be between zero and the final discounted document total. Changing lines or discounts cannot leave the required deposit above the recalculated total. Actual money received is recorded as an invoice payment after an invoice has been issued. Quotation-to-invoice conversion preserves the line and document discount calculations and the subtotal/tax/total snapshot, but deliberately leaves `depositCents` on the quotation only. A deposit received after invoice issue is recorded as a normal invoice payment.

## Validation

Discount percentages outside 0–100% are rejected. The database prevents negative discounts, document discounts greater than the combined discount, and total discounts greater than the gross subtotal. The integrity scan reports inconsistent discount values. All amounts remain integer cents.
