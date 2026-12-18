import assert from 'node:assert/strict';
import test from 'node:test';
import { MockApi } from './mockApi.ts';

const supplierInput = {
  name: 'Parts House', contactPerson: 'Accounts', phone: '0215550100', email: 'accounts@example.test',
  website: 'https://parts.example.test', accountNumber: 'ACC-001', vatNumber: 'VAT-001',
  address: 'Cape Town', paymentTermsDays: 30, leadTimeDays: 4, notes: '',
};

const courierInput = {
  name: 'Fast Parcel', phone: '0215550101', email: 'dispatch@example.test',
  accountNumber: 'FP-001', trackingUrl: 'https://track.example.test/{waybill}', notes: '',
};

test('MockApi supplier lifecycle and purchase intake linkage', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  assert.equal(supplier.name, 'Parts House');
  await assert.rejects(api.createSupplier({ ...supplierInput, name: ' parts house ' }), /already exists/i);

  const intake = await api.createStockIntake({
    source: 'purchase', supplier: 'Parts House', couriered: false, courierCostCents: 0,
    items: [{ description: 'SSD', quantity: 1, unitCostCents: 10000, markupPercent: 9 }],
  });
  assert.equal(intake[0].supplierId, supplier.id);
  const selectedIntake = await api.createStockIntake({
    source: 'purchase', supplier: 'Parts House', supplierId: supplier.id, couriered: false, courierCostCents: 0,
    items: [{ description: 'RAM', quantity: 1, unitCostCents: 5000, markupPercent: 9 }],
  });
  assert.equal(selectedIntake[0].supplierId, supplier.id);
  await assert.rejects(api.createStockIntake({
    source: 'purchase', supplier: 'Wrong Supplier', supplierId: supplier.id, couriered: false, courierCostCents: 0,
    items: [{ description: 'HDD', quantity: 1, unitCostCents: 4000, markupPercent: 9 }],
  }), /does not match/i);
  assert.equal((await api.listSuppliers()).length, 1);

  await api.setSupplierArchived(supplier.id, true);
  assert.equal((await api.listSuppliers()).length, 0);
  assert.equal((await api.listSuppliers(true))[0].archivedAt !== null, true);
  await assert.rejects(api.createStockIntake({
    source: 'purchase', supplier: 'Parts House', couriered: false, courierCostCents: 0,
    items: [{ description: 'RAM', quantity: 1, unitCostCents: 5000, markupPercent: 9 }],
  }), /restore the supplier/i);
  await api.setSupplierArchived(supplier.id, false);
  assert.equal((await api.listSuppliers()).length, 1);
});

test('MockApi courier and rate-card lifecycle validation', async () => {
  const api = new MockApi();
  const courier = await api.createCourier(courierInput);
  await assert.rejects(api.createCourier({ ...courierInput, name: ' fast parcel ' }), /already exists/i);
  const service = await api.createCourierService(courier.id, {
    name: 'Overnight', pricingModel: 'per_kg', baseCents: 2500, perKgCents: 1200,
    perKmCents: 0, minimumCents: 2500, freeOverCents: 100000, fuelSurchargePercent: 8.5, zone: '', notes: '',
  });
  assert.equal(service.courierId, courier.id);
  assert.equal((await api.listCouriers())[0].services.length, 1);
  await assert.rejects(api.createCourierService(courier.id, {
    name: 'overnight', pricingModel: 'flat', baseCents: 0, perKgCents: 0,
    perKmCents: 0, minimumCents: 0, freeOverCents: null, fuelSurchargePercent: 0, zone: '', notes: '',
  }), /with that name/i);
  await assert.rejects(api.updateCourierService(service.id, {
    name: 'Overnight', pricingModel: 'per_kg', baseCents: -1, perKgCents: 0,
    perKmCents: 0, minimumCents: 0, freeOverCents: null, fuelSurchargePercent: 0, zone: '', notes: '',
  }), /invalid|negative/i);

  await api.setCourierServiceArchived(service.id, true);
  assert.equal((await api.listCouriers())[0].services.length, 0);
  assert.equal((await api.listCouriers(true))[0].services.length, 1);
  await api.setCourierServiceArchived(service.id, false);
  await api.setCourierArchived(courier.id, true);
  await assert.rejects(api.createCourierService(courier.id, {
    name: 'Local', pricingModel: 'manual', baseCents: 0, perKgCents: 0,
    perKmCents: 0, minimumCents: 0, freeOverCents: null, fuelSurchargePercent: 0, zone: '', notes: '',
  }), /restore the courier/i);
  await api.setCourierArchived(courier.id, false);
  assert.equal((await api.listCouriers()).length, 1);
});

test('MockApi purchase receiving, shipment tracking and landed-cost pricing', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  const courier = await api.createCourier(courierInput);
  const client = await api.createClient({ name: 'Purchase allocation client', phone: '0820000000' });
  const purchaseInput = {
    supplierId: supplier.id, supplierInvoiceNumber: 'INV-100', orderDate: '2026-12-17',
    expectedDate: '2026-12-20', notes: 'Test purchase',
    lines: [
      { description: 'SSD', quantity: 2, unitCostCents: 10000, markupPercent: 10, notes: '' },
      { description: 'Battery', quantity: 1, unitCostCents: 20000, markupPercent: 9, notes: '' },
    ],
  };
  const purchase = await api.createPurchase(purchaseInput, 'mock-purchase-key-001');
  assert.equal((await api.createPurchase(purchaseInput, 'mock-purchase-key-001')).id, purchase.id);
  assert.equal(purchase.totalCents, 40000);
  assert.equal(purchase.status, 'draft');

  const ordered = await api.setPurchaseStatus(purchase.id, 'ordered');
  assert.equal(ordered.status, 'ordered');
  const receipt = await api.receivePurchase(purchase.id, {
    lines: [{ lineId: purchase.lines[0].id, quantity: 2 }, { lineId: purchase.lines[1].id, quantity: 1 }],
  }, 'mock-receipt-key-001');
  assert.equal(receipt.items.length, 2);
  assert.equal(receipt.purchase.status, 'received');
  assert.equal((await api.listPurchaseReceipts(purchase.id)).length, 1);

  const shipmentInput = {
    receiptId: receipt.receiptId, courierId: courier.id, courierServiceId: null,
    waybill: 'WB 100/1', shippedAt: '2026-12-17', expectedAt: '2026-12-20',
    chargeCents: 101, notes: '',
  };
  const shipment = await api.createPurchaseShipment(purchase.id, shipmentInput, 'mock-shipment-key-001');
  assert.equal(shipment.status, 'booked');
  assert.equal(shipment.trackingUrl, 'https://track.example.test/WB%20100%2F1');
  await assert.rejects(api.allocateStock(receipt.items[0].id, client.id, 1), (error: unknown) =>
    error instanceof Error && 'code' in error && error.code === 'SHIPMENT_NOT_LANDED');

  await api.setPurchaseShipmentStatus(shipment.id, 'in_transit', 'Collected');
  await assert.rejects(api.allocateStock(receipt.items[0].id, client.id, 1), (error: unknown) =>
    error instanceof Error && 'code' in error && error.code === 'SHIPMENT_NOT_LANDED');
  const delivered = await api.setPurchaseShipmentStatus(shipment.id, 'delivered', 'Received');
  assert.equal(delivered.status, 'delivered');
  assert.deepEqual(delivered.allocations.map((item) => item.allocatedCents), [51, 50]);
  const allocation = await api.allocateStock(receipt.items[0].id, client.id, 1);
  assert.ok(allocation.document.lines[0].unitPriceCents > 11000);
  assert.equal((await api.listPurchaseShipments(purchase.id))[0].status, 'delivered');
  await assert.rejects(api.setPurchaseShipmentStatus(shipment.id, 'delivered'), /cannot make that status transition/i);
});

test('MockApi supports partial quantities across independently tracked parcels', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  const courier = await api.createCourier(courierInput);
  const client = await api.createClient({ name: 'Multi parcel client' });
  const purchase = await api.createPurchase({
    supplierId: supplier.id, supplierInvoiceNumber: '', orderDate: '2026-12-18',
    expectedDate: null, notes: '',
    lines: [{ description: 'SSD', quantity: 3, unitCostCents: 10000, markupPercent: 9, weightGrams: 500, notes: '' }],
  }, 'mock-parcel-purchase-001');
  await api.setPurchaseStatus(purchase.id, 'ordered');
  const receipt = await api.receivePurchase(purchase.id, {
    lines: [{ lineId: purchase.lines[0].id, quantity: 3 }],
  }, 'mock-parcel-receipt-001');
  const receiptRecord = (await api.listPurchaseReceipts(purchase.id))[0];
  const first = await api.createPurchaseShipment(purchase.id, {
    receiptId: receipt.receiptId, courierId: courier.id, waybill: 'BOX-ONE',
    chargeCents: 101, allocationBasis: 'quantity', notes: '',
    lines: [{ receiptLineId: receiptRecord.lines[0].id, quantity: 1 }],
  }, 'mock-parcel-shipment-001');
  assert.equal(first.parcels[0].lines[0].quantity, 1);
  await api.setPurchaseShipmentParcelStatus(first.id, first.parcels[0].id, 'in_transit');
  await api.setPurchaseShipmentParcelStatus(first.id, first.parcels[0].id, 'delivered');

  const secondInput = {
    courierId: courier.id, courierServiceId: null, waybill: 'BOX-TWO',
    shippedAt: '2026-12-18', expectedAt: '2026-12-20', chargeCents: 202,
    allocationBasis: 'weight' as const, notes: 'Remaining stock',
    lines: [{ receiptLineId: receiptRecord.lines[0].id, quantity: 2 }]
  };
  const second = await api.createPurchaseShipmentParcel(first.id, secondInput, 'mock-parcel-extra-001');
  assert.equal(second.lines[0].quantity, 2);
  assert.equal((await api.createPurchaseShipmentParcel(first.id, secondInput, 'mock-parcel-extra-001')).id, second.id);
  await assert.rejects(api.createPurchaseShipmentParcel(first.id, {
    ...secondInput, waybill: 'CHANGED',
  }, 'mock-parcel-extra-001'), /different parcel/i);

  await assert.rejects(api.allocateStock(receipt.items[0].id, client.id, 1), (error: unknown) =>
    error instanceof Error && 'code' in error && error.code === 'SHIPMENT_NOT_LANDED');
  await api.setPurchaseShipmentParcelStatus(first.id, second.id, 'in_transit');
  await api.setPurchaseShipmentParcelStatus(first.id, second.id, 'delivered');
  const loaded = (await api.listPurchaseShipments(purchase.id))[0];
  assert.equal(loaded.status, 'delivered');
  assert.equal(loaded.parcels.length, 2);
  assert.equal(loaded.allocations[0].quantity, 3);
  assert.equal(loaded.allocations[0].allocatedCents, 303);
  const allocated = await api.allocateStock(receipt.items[0].id, client.id, 1);
  assert.ok(allocated.document.lines[0].unitPriceCents > 10900);
});

test('MockApi rejects a shipment created after stock has already been allocated', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  const courier = await api.createCourier(courierInput);
  const client = await api.createClient({ name: 'Allocated stock client' });
  const purchase = await api.createPurchase({
    supplierId: supplier.id, supplierInvoiceNumber: '', orderDate: '2026-12-17',
    expectedDate: null, notes: '',
    lines: [{ description: 'RAM', quantity: 1, unitCostCents: 5000, markupPercent: 8, notes: '' }],
  }, 'mock-purchase-key-002');
  await api.setPurchaseStatus(purchase.id, 'ordered');
  const receipt = await api.receivePurchase(purchase.id, { lines: [{ lineId: purchase.lines[0].id, quantity: 1 }] }, 'mock-receipt-key-002');
  await api.allocateStock(receipt.items[0].id, client.id, 1);
  await assert.rejects(api.createPurchaseShipment(purchase.id, {
    receiptId: receipt.receiptId, courierId: courier.id, waybill: 'LATE-1', chargeCents: 100, notes: '',
  }, 'mock-shipment-key-002'), (error: unknown) =>
    error instanceof Error && 'code' in error && error.code === 'SHIPMENT_STOCK_ALREADY_ALLOCATED');
});

test('MockApi supplier invoice ledger records partial payments and prevents overpayment', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  const purchase = await api.createPurchase({
    supplierId: supplier.id, supplierInvoiceNumber: '', orderDate: '2026-12-17',
    expectedDate: null, notes: '',
    lines: [{ description: 'SSD', quantity: 2, unitCostCents: 10000, markupPercent: 10, notes: '' }],
  }, 'mock-supplier-ledger-purchase-001');
  await api.setPurchaseStatus(purchase.id, 'ordered');
  const input = {
    invoiceNumber: 'INV-2026-001', invoiceDate: '2026-12-17', dueDate: '2027-01-16',
    subtotalCents: 20000, taxCents: 3000, notes: 'Supplier invoice',
  };
  const invoice = await api.createSupplierInvoice(purchase.id, input, 'mock-supplier-invoice-001');
  assert.equal((await api.createSupplierInvoice(purchase.id, input, 'mock-supplier-invoice-001')).id, invoice.id);
  assert.equal(invoice.totalCents, 23000);
  assert.equal(invoice.balanceCents, 23000);
  const partial = await api.addSupplierPayment(invoice.id, {
    date: '2026-12-18', amountCents: 8000, method: 'EFT', reference: 'EFT-001', notes: '',
  }, 'mock-supplier-payment-001');
  assert.equal(partial.status, 'partially_paid');
  assert.equal(partial.paidCents, 8000);
  assert.equal(partial.balanceCents, 15000);
  await assert.rejects(api.addSupplierPayment(invoice.id, {
    date: '2026-12-18', amountCents: 15001, method: 'EFT', reference: '', notes: '',
  }, 'mock-supplier-payment-overpay-001'), (error: unknown) =>
    error instanceof Error && 'code' in error && error.code === 'SUPPLIER_OVERPAYMENT_REJECTED');
  const paid = await api.addSupplierPayment(invoice.id, {
    date: '2026-12-19', amountCents: 15000, method: 'Card', reference: 'CARD-001', notes: '',
  }, 'mock-supplier-payment-002');
  assert.equal(paid.status, 'paid');
  assert.equal(paid.balanceCents, 0);
  assert.equal(paid.payments.length, 2);
  const reversalInput = { date: '2026-12-20', amountCents: 5000, reason: 'Supplier refunded an overcharge' };
  const reversed = await api.reverseSupplierPayment(invoice.id, paid.payments[1].id, reversalInput, 'mock-supplier-reversal-001');
  assert.equal(reversed.status, 'partially_paid');
  assert.equal(reversed.paidCents, 18000);
  assert.equal(reversed.balanceCents, 5000);
  assert.equal(reversed.payments[1].reversedCents, 5000);
  const reversalRetry = await api.reverseSupplierPayment(invoice.id, paid.payments[1].id, reversalInput, 'mock-supplier-reversal-001');
  assert.equal(reversalRetry.payments[1].reversals.length, 1);
  await assert.rejects(api.reverseSupplierPayment(invoice.id, paid.payments[1].id, { ...reversalInput, amountCents: 10001 }, 'mock-supplier-reversal-over-001'), (error: unknown) =>
    error instanceof Error && 'code' in error && error.code === 'SUPPLIER_PAYMENT_REVERSAL_EXCEEDS_REMAINDER');
  const creditInput = { creditNoteNumber: 'CN-2026-001', creditDate: '2026-12-20', subtotalCents: 2000, taxCents: 300, reason: 'Returned SSD' };
  const credited = await api.createSupplierCreditNote(invoice.id, creditInput, 'mock-supplier-credit-001');
  assert.equal(credited.creditedCents, 2300);
  assert.equal(credited.balanceCents, 2700);
  assert.equal(credited.status, 'partially_paid');
  const creditRetry = await api.createSupplierCreditNote(invoice.id, creditInput, 'mock-supplier-credit-001');
  assert.equal(creditRetry.creditNotes.length, 1);
  await assert.rejects(api.createSupplierCreditNote(invoice.id, { ...creditInput, subtotalCents: 2500 }, 'mock-supplier-credit-over-001'), (error: unknown) =>
    error instanceof Error && 'code' in error && error.code === 'SUPPLIER_CREDIT_NOTE_EXCEEDS_BALANCE');
  const settledAgain = await api.addSupplierPayment(invoice.id, {
    date: '2026-12-21', amountCents: 2700, method: 'EFT', reference: 'REPAY-001', notes: '',
  }, 'mock-supplier-payment-after-reversal-001');
  assert.equal(settledAgain.status, 'paid');
  assert.equal(settledAgain.paidCents, 20700);
  assert.equal(settledAgain.creditedCents, 2300);
  assert.equal(settledAgain.balanceCents, 0);
  assert.equal((await api.listPurchaseSupplierInvoices(purchase.id)).length, 1);
  assert.equal((await api.listSupplierInvoices(supplier.id))[0].paidCents, 20700);
  assert.equal((await api.listSupplierInvoices(supplier.id))[0].creditedCents, 2300);
  await assert.rejects(api.voidSupplierInvoice(invoice.id, 'Mistake'), /Only unpaid supplier invoices can be voided/i);
});

test('MockApi permits voiding an unpaid supplier invoice and records the event', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  const purchase = await api.createPurchase({
    supplierId: supplier.id, supplierInvoiceNumber: '', orderDate: '2026-12-17',
    expectedDate: null, notes: '',
    lines: [{ description: 'RAM', quantity: 1, unitCostCents: 5000, markupPercent: 8, notes: '' }],
  }, 'mock-supplier-ledger-purchase-002');
  await api.setPurchaseStatus(purchase.id, 'ordered');
  const invoice = await api.createSupplierInvoice(purchase.id, {
    invoiceNumber: 'INV-VOID-1', invoiceDate: '2026-12-17', dueDate: '2026-12-17',
    subtotalCents: 5000, taxCents: 0, notes: '',
  }, 'mock-supplier-invoice-002');
  const voided = await api.voidSupplierInvoice(invoice.id, 'Duplicate entry');
  assert.equal(voided.status, 'voided');
  assert.equal(voided.voidReason, 'Duplicate entry');
  assert.equal(voided.events.length, 2);
});

test('MockApi supplier invoice files and payment proofs upload, deduplicate and download', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  const purchase = await api.createPurchase({
    supplierId: supplier.id, supplierInvoiceNumber: '', orderDate: '2026-12-17',
    expectedDate: null, notes: '',
    lines: [{ description: 'SSD', quantity: 1, unitCostCents: 10000, markupPercent: 10, notes: '' }],
  }, 'mock-supplier-file-purchase-001');
  await api.setPurchaseStatus(purchase.id, 'ordered');
  const invoice = await api.createSupplierInvoice(purchase.id, {
    invoiceNumber: 'FILE-INV-1', invoiceDate: '2026-12-17', dueDate: '2027-01-16',
    subtotalCents: 10000, taxCents: 1500, notes: '',
  }, 'mock-supplier-file-invoice-001');
  const paid = await api.addSupplierPayment(invoice.id, {
    date: '2026-12-18', amountCents: 5000, method: 'EFT', reference: 'EFT-1', notes: '',
  }, 'mock-supplier-file-payment-001');
  const payment = paid.payments[0];
  const file = new File(['%PDF-1.7\nmock supplier attachment'], 'invoice.pdf', { type: 'application/pdf' });
  const document = await api.uploadSupplierInvoiceDocument(invoice.id, file);
  const repeatedDocument = await api.uploadSupplierInvoiceDocument(invoice.id, file);
  assert.equal(repeatedDocument.id, document.id);
  assert.equal((await api.listSupplierInvoiceDocuments(invoice.id)).length, 1);
  assert.match(await (await api.downloadSupplierInvoiceDocument(document.id)).text(), /mock supplier attachment/);
  const proof = await api.uploadSupplierPaymentProof(invoice.id, payment.id, file);
  const repeatedProof = await api.uploadSupplierPaymentProof(invoice.id, payment.id, file);
  assert.equal(repeatedProof.id, proof.id);
  assert.equal((await api.listSupplierPaymentProofs(invoice.id, payment.id)).length, 1);
  assert.match(await (await api.downloadSupplierPaymentProof(proof.id)).text(), /mock supplier attachment/);
  await assert.rejects(api.uploadSupplierInvoiceDocument(invoice.id, new File(['text'], 'invoice.txt', { type: 'text/plain' })), /Only matching PDF/i);
});

test('MockApi supplier invoice line reconciliation snapshots price and receipt variances', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  const purchase = await api.createPurchase({
    supplierId: supplier.id, supplierInvoiceNumber: '', orderDate: '2026-12-17', expectedDate: null, notes: '',
    lines: [{ description: 'SSD', quantity: 2, unitCostCents: 10000, markupPercent: 10, notes: '' }],
  }, 'mock-recon-purchase-001');
  await api.setPurchaseStatus(purchase.id, 'ordered');
  const invoice = await api.createSupplierInvoice(purchase.id, {
    invoiceNumber: 'RECON-MOCK-001', invoiceDate: '2026-12-17', dueDate: '2027-01-16',
    subtotalCents: 22000, taxCents: 3300, notes: '',
  }, 'mock-recon-invoice-001');
  const input = { lines: [{
    purchaseLineId: purchase.lines[0].id, description: 'SSD 1TB', quantity: 2,
    subtotalCents: 22000, taxCents: 3300,
  }] };
  const result = await api.reconcileSupplierInvoice(invoice.id, input);
  assert.equal(result.lines.length, 1);
  assert.equal(result.lines[0].unitPriceVarianceCents, 2000);
  assert.equal(result.lines[0].notYetReceivedQuantity, 2);
  assert.equal((await api.getSupplierInvoiceReconciliation(invoice.id)).id, result.id);
  const retry = await api.reconcileSupplierInvoice(invoice.id, input);
  assert.equal(retry.id, result.id);
  await assert.rejects(api.reconcileSupplierInvoice(invoice.id, { lines: [{ ...input.lines[0], description: 'Changed SSD' }] }), /different immutable/i);
  const secondInvoice = await api.createSupplierInvoice(purchase.id, {
    invoiceNumber: 'RECON-MOCK-002', invoiceDate: '2026-12-18', dueDate: '2027-01-17',
    subtotalCents: 10000, taxCents: 1500, notes: '',
  }, 'mock-recon-invoice-002');
  await assert.rejects(api.reconcileSupplierInvoice(secondInvoice.id, { lines: [{ ...input.lines[0], quantity: 1, subtotalCents: 10000, taxCents: 1500 }] }), /remaining after earlier/i);
  await assert.rejects(api.getSupplierInvoiceReconciliation('missing-invoice'), /not found/i);
});

test('MockApi supplier payment batches allocate one remittance across multiple invoices', async () => {
  const api = new MockApi();
  const supplier = await api.createSupplier(supplierInput);
  const purchase = await api.createPurchase({
    supplierId: supplier.id, supplierInvoiceNumber: '', orderDate: '2026-12-18', expectedDate: null, notes: '',
    lines: [{ description: 'SSD', quantity: 2, unitCostCents: 10000, markupPercent: 10, notes: '' }],
  }, 'mock-batch-purchase-001');
  await api.setPurchaseStatus(purchase.id, 'ordered');
  const createInvoice = (invoiceNumber: string, idempotencyKey: string) => api.createSupplierInvoice(purchase.id, {
    invoiceNumber, invoiceDate: '2026-12-18', dueDate: '2027-01-17',
    subtotalCents: 20000, taxCents: 3000, notes: '',
  }, idempotencyKey);
  const first = await createInvoice('MOCK-BATCH-001', 'mock-batch-invoice-001');
  const second = await createInvoice('MOCK-BATCH-002', 'mock-batch-invoice-002');
  const input = {
    date: '2026-12-18' as const, method: 'EFT' as const, reference: 'BANK-MOCK-001', notes: 'One transfer',
    allocations: [{ supplierInvoiceId: first.id, amountCents: 12500 }, { supplierInvoiceId: second.id, amountCents: 22500 }],
  };
  const batch = await api.createSupplierPaymentBatch(supplier.id, input, 'mock-batch-create-001');
  assert.equal(batch.totalAmountCents, 35000);
  assert.equal(batch.allocations.length, 2);
  assert.equal((await api.listSupplierPaymentBatches(supplier.id))[0].id, batch.id);
  const invoices = await api.listSupplierInvoices(supplier.id);
  assert.equal(invoices.find((invoice) => invoice.id === first.id)?.paidCents, 12500);
  assert.equal(invoices.find((invoice) => invoice.id === second.id)?.paidCents, 22500);
  for (const invoice of invoices) {
    assert.equal(invoice.payments[0].paymentBatchId, batch.id);
    assert.equal(invoice.payments[0].paymentBatchReference, 'BANK-MOCK-001');
  }
  const retry = await api.createSupplierPaymentBatch(supplier.id, input, 'mock-batch-create-001');
  assert.equal(retry.id, batch.id);
  await assert.rejects(api.createSupplierPaymentBatch(supplier.id, { ...input, reference: 'CHANGED' }, 'mock-batch-create-001'), /different supplier payment batch/i);
  await assert.rejects(api.createSupplierPaymentBatch(supplier.id, {
    ...input, allocations: [{ supplierInvoiceId: first.id, amountCents: 1 }, { supplierInvoiceId: first.id, amountCents: 1 }],
  }, 'mock-batch-create-002'), /only once/i);
});
