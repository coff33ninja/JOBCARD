import { test } from 'node:test';
import assert from 'node:assert/strict';
import { paidSum, paymentNetCents } from './payments.ts';

test('payment net amounts subtract partial and full reversals',()=>{
  assert.equal(paymentNetCents({amountCents:10000,reversedCents:2500}),7500);
  assert.equal(paymentNetCents({amountCents:10000,reversedCents:10000}),0);
  assert.equal(paymentNetCents({amountCents:10000,reversals:[{id:'r1',date:'2026-12-01',amountCents:1000,reason:'Refund',createdAt:'2026-12-01T10:00:00Z'}]}),9000);
});

test('paid sum uses net payments and supports legacy payments without reversal fields',()=>{
  assert.equal(paidSum([
    {id:'p1',date:'2026-12-01',amountCents:10000,method:'EFT',reference:'',reversedCents:2500},
    {id:'p2',date:'2026-12-02',amountCents:5000,method:'Cash',reference:''},
  ]),12500);
});
