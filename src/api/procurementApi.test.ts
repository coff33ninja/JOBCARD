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
