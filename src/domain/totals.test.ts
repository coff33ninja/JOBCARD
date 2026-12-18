import test from 'node:test';
import assert from 'node:assert/strict';
import { calculateLineTotal, calculateLineNetTotal, calculateTotals, percentOfCents } from './totals.ts';

test('calculateLineTotal rounds correctly', () => {
  assert.equal(calculateLineTotal(1, 5000), 5000);
  assert.equal(calculateLineTotal(2.5, 1000), 2500);
  assert.equal(calculateLineTotal(3, 3333), 9999);
});

test('calculateTotals computes subtotal, zero tax, payments, and balance', () => {
  const lines = [
    { description: 'Service A', qty: 2, unitPriceCents: 5000, totalCents: 10000 },
    { description: 'Part B', qty: 1, unitPriceCents: 15000, totalCents: 15000 },
  ];
  const payments = [
    { id: 'p1', date: '2026-11-01', amountCents: 10000, method: 'EFT', reference: 'INV-1' }
  ];

  const result = calculateTotals(lines, 0, payments);
  assert.equal(result.subtotalCents, 25000);
  assert.equal(result.taxCents, 0);
  assert.equal(result.totalCents, 25000);
  assert.equal(result.paidCents, 10000);
  assert.equal(result.balanceCents, 15000);
});


test('line and document percentage discounts reduce the VAT base before tax',()=>{
  const lines=[
    {description:'Service A',qty:1,unitPriceCents:10000,totalCents:9000,discountBasisPoints:1000},
    {description:'Part B',qty:1,unitPriceCents:5000,totalCents:4000,discountBasisPoints:2000},
  ];
  assert.equal(calculateLineNetTotal(1,10000,1000),9000);
  const result=calculateTotals(lines,0.15,[],1000);
  assert.deepEqual({subtotal:result.subtotalCents,lineDiscount:result.lineDiscountCents,documentDiscount:result.documentDiscountCents,discount:result.discountCents,taxable:result.taxableSubtotalCents,tax:result.taxCents,total:result.totalCents},{subtotal:15000,lineDiscount:2000,documentDiscount:1300,discount:3300,taxable:11700,tax:1755,total:13455});
});

test('discount percentage arithmetic uses integer half-up rounding',()=>{
  assert.equal(percentOfCents(1,5000),1);
  assert.equal(percentOfCents(1,4999),0);
  assert.equal(percentOfCents(999,100),10);
  assert.equal(percentOfCents(10000,10000),10000);
});

test('calculateTotals handles tax rate > 0', () => {
  const lines = [
    { description: 'Service', qty: 1, unitPriceCents: 10000, totalCents: 10000 },
  ];
  const result = calculateTotals(lines, 0.15, []);
  assert.equal(result.subtotalCents, 10000);
  assert.equal(result.taxCents, 1500);
  assert.equal(result.totalCents, 11500);
  assert.equal(result.paidCents, 0);
  assert.equal(result.balanceCents, 11500);
});
