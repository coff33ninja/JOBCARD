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
