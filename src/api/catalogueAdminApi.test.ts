import test from 'node:test';
import assert from 'node:assert/strict';
import { MockApi } from './mockApi.ts';
import { ApiError } from './types.ts';
import rawSeedData from '../../seed/seed.json';
import type { RawSeedData } from './seedLoader.ts';

test('MockApi creates services and manages categories with stable identifiers', async () => {
  const api = new MockApi(rawSeedData as unknown as RawSeedData, '2026-11-08');
  const category = await api.createServiceCategory({ key: 'new-labour', label: 'New labour', sortOrder: 20 });
  assert.equal(category.key, 'new-labour');
  const renamed = await api.updateServiceCategory(category.key, { label: 'Specialist labour', sortOrder: 21 });
  assert.equal(renamed.key, 'new-labour');
  assert.equal(renamed.label, 'Specialist labour');

  const created = await api.createService({
    code: ' new-01 ',
    name: 'New catalogue service',
    category: category.key,
    deliveryMode: 'remote',
    priceBasis: 'fixed',
    priceCents: 12500,
    priceUnit: 'service',
    durationText: '1 hour',
    description: 'Description',
    outcome: 'Outcome',
    exclusions: '',
    notes: '',
    quoteRequired: false,
    bookingAction: 'book',
    sortOrder: 1,
  });
  assert.equal(created.code, 'NEW-01');
  assert.equal((await api.listServicePriceHistory(created.id)).length, 1);
  await assert.rejects(() => api.deleteServiceCategory(category.key), (error: unknown) =>
    error instanceof ApiError && error.status === 409 && error.code === 'CATEGORY_IN_USE');
  await assert.rejects(() => api.createService({ ...created, code: 'REM-01' }), (error: unknown) =>
    error instanceof ApiError && error.status === 409);
  await api.setServiceActive(created.id, false);
  // Archived services retain their category reference, so the category remains protected.
  await assert.rejects(() => api.deleteServiceCategory(category.key), (error: unknown) =>
    error instanceof ApiError && error.status === 409 && error.code === 'CATEGORY_IN_USE');
});
