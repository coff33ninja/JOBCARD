import test from 'node:test';
import assert from 'node:assert/strict';
import rawCatalogue from '../../seed/service-catalogue.json';
import { loadCatalogue, RawCatalogue } from '../api/catalogueLoader.ts';
import { ApiError, CatalogueService, Doc, DocType } from '../api/types.ts';
import { formatCents } from './money.ts';
import {
  INDICATIVE_DISCLAIMER,
  applyServices,
  canAddToDocument,
  filterServices,
  groupByCategory,
  indicativeTotal,
  priceLabel,
  sortServices,
} from './servicePicker.ts';

const catalogue = loadCatalogue(rawCatalogue as unknown as RawCatalogue, '2026-11-08T00:00:00.000Z');
const byCode = (code: string): CatalogueService => {
  const found = catalogue.services.find((s) => s.code === code);
  assert.ok(found, `catalogue has ${code}`);
  return found;
};
const sel = (code: string, qty?: number) => ({ serviceId: byCode(code).id, qty });

function draftDoc(type: DocType, over: Partial<Doc> = {}): Doc {
  return {
    id: 'doc-1',
    type,
    number: null,
    status: 'draft',
    archivedAt: null,
    lines: [],
    workItems: [],
    scope: '',
    exclusions: '',
    notes: '',
    terms: '',
    turnaround: '',
    subtotalCents: 0,
    taxCents: 0,
    totalCents: 0,
    ...over,
  } as unknown as Doc;
}

function expectApiError(fn: () => unknown, status: number, code: string) {
  assert.throws(fn, (err: unknown) => {
    assert.ok(err instanceof ApiError, 'throws ApiError');
    assert.equal(err.status, status);
    assert.equal(err.code, code);
    return true;
  });
}

// ---------- catalogue loading ----------

test('loadCatalogue: 67 services in six categories, stable ids, custom services have no price', () => {
  assert.equal(catalogue.categories.length, 6);
  assert.equal(catalogue.services.length, 67);
  assert.equal(byCode('REM-01').id, 'svc-rem-01');
  assert.equal(byCode('ONS-04').priceBasis, 'custom');
  assert.equal(byCode('ONS-04').priceCents, null);
  assert.equal(byCode('REM-01').priceCents, 20000);
  assert.ok(catalogue.services.every((s) => s.active));
  assert.equal(catalogue.services[0].category, catalogue.categories[0].key);
});

// ---------- display helpers ----------

test('priceLabel: fixed, from, per unit and custom', () => {
  assert.equal(priceLabel(byCode('REM-01')), formatCents(20000));
  assert.equal(priceLabel(byCode('ONS-01')), `From ${formatCents(byCode('ONS-01').priceCents as number)}`);
  assert.equal(priceLabel(byCode('BIZ-01')), `${formatCents(byCode('BIZ-01').priceCents as number)} per device / month`);
  assert.equal(priceLabel(byCode('ONS-04')), 'Quote required');
});

test('filterServices: text matches code, name and description; category and delivery narrow the list', () => {
  const all = catalogue.services;
  assert.equal(filterServices(all, {}).length, 67);
  assert.equal(filterServices(all, { category: 'all', delivery: 'all' }).length, 67);
  assert.deepEqual(filterServices(all, { query: 'rem-01' }).map((s) => s.code), ['REM-01']);
  const firstWord = byCode('REM-01').name.split(' ')[0].toLowerCase();
  assert.ok(filterServices(all, { query: firstWord }).some((s) => s.code === 'REM-01'));
  const remoteKey = byCode('REM-01').category;
  const remote = filterServices(all, { category: remoteKey });
  assert.ok(remote.length > 0 && remote.every((s) => s.category === remoteKey));
  const onsiteMode = filterServices(all, { delivery: 'onsite' });
  assert.ok(onsiteMode.length > 0 && onsiteMode.every((s) => s.deliveryMode === 'onsite'));
  assert.equal(filterServices(all, { query: 'zzzz-no-such-service' }).length, 0);
});

test('sortServices: price sorts keep quote-only services last; catalogue order is by sortOrder', () => {
  const [cheap, dear] = [byCode('REM-01'), byCode('REM-02')].sort((a, b) => (a.priceCents as number) - (b.priceCents as number));
  assert.ok((cheap.priceCents as number) < (dear.priceCents as number), 'test needs two services with different prices');
  const some = [byCode('ONS-04'), dear, cheap];
  const low = sortServices(some, 'priceLow').map((s) => s.code);
  assert.deepEqual(low, [cheap.code, dear.code, 'ONS-04']);
  const high = sortServices(some, 'priceHigh').map((s) => s.code);
  assert.deepEqual(high, [dear.code, cheap.code, 'ONS-04']);
  const ordered = [byCode('REM-01'), byCode('REM-02')].sort((a, b) => a.sortOrder - b.sortOrder).map((s) => s.code);
  assert.deepEqual(sortServices([byCode('REM-02'), byCode('REM-01')], 'catalogue').map((s) => s.code), ordered);
  const names = sortServices(some, 'name').map((s) => s.name);
  assert.deepEqual(names, [...names].sort((a, b) => a.localeCompare(b)));
  assert.equal(some[0].code, 'ONS-04', 'input array is not mutated');
});

test('groupByCategory: categories in published order, empty categories dropped', () => {
  const groups = groupByCategory(filterServices(catalogue.services, { query: 'rem-0' }), catalogue.categories);
  assert.equal(groups.length, 1);
  assert.equal(groups[0].category.key, byCode('REM-01').category);
  const all = groupByCategory(catalogue.services, catalogue.categories);
  assert.deepEqual(all.map((g) => g.category.key), catalogue.categories.map((c) => c.key));
  assert.equal(all.reduce((n, g) => n + g.services.length, 0), 67);
});

test('canAddToDocument: custom services cannot go on invoices; archived services never', () => {
  assert.equal(canAddToDocument(byCode('ONS-04'), 'invoice'), false);
  assert.equal(canAddToDocument(byCode('ONS-04'), 'quotation'), true);
  assert.equal(canAddToDocument(byCode('ONS-04'), 'jobcard'), true);
  assert.equal(canAddToDocument(byCode('REM-01'), 'invoice'), true);
  assert.equal(canAddToDocument({ ...byCode('REM-01'), active: false }, 'quotation'), false);
});

test('indicativeTotal: sums priced services by quantity and flags from/custom as indicative', () => {
  const fixedOnly = indicativeTotal([{ service: byCode('REM-01'), qty: 1 }, { service: byCode('REM-02'), qty: 2 }]);
  assert.equal(fixedOnly.totalCents, 20000 + 2 * (byCode('REM-02').priceCents as number));
  assert.equal(fixedOnly.indicative, false);
  const withFrom = indicativeTotal([{ service: byCode('REM-01'), qty: 1 }, { service: byCode('ONS-01'), qty: 1 }]);
  assert.equal(withFrom.totalCents, 20000 + (byCode('ONS-01').priceCents as number));
  assert.equal(withFrom.indicative, true);
  const custom = indicativeTotal([{ service: byCode('ONS-04'), qty: 1 }]);
  assert.deepEqual(custom, { totalCents: 0, indicative: true });
  assert.equal(indicativeTotal([]).totalCents, 0);
});

// ---------- applyServices (same rules as POST /documents/{id}/services) ----------

test('applyServices: quotation gets a priced line with snapshot, a work item, scope and totals', () => {
  const svc = byCode('REM-01');
  const doc = applyServices(draftDoc('quotation'), catalogue.services, [sel('REM-01')], 0);
  assert.equal(doc.lines.length, 1);
  const line = doc.lines[0];
  assert.equal(line.description, svc.name);
  assert.equal(line.detail, svc.description);
  assert.equal(line.qty, 1);
  assert.equal(line.unitPriceCents, 20000);
  assert.equal(line.totalCents, 20000);
  assert.equal(line.serviceId, svc.id);
  assert.equal(line.serviceCode, 'REM-01');
  assert.equal(line.priceBasis, 'fixed');
  assert.equal(line.cataloguePriceCents, 20000);
  assert.deepEqual(doc.workItems, [{ title: svc.name, detail: svc.outcome }]);
  assert.equal(doc.scope, svc.name);
  assert.equal(doc.subtotalCents, 20000);
  assert.equal(doc.totalCents, 20000);
});

test('applyServices: tax is applied from the settings rate and the input document is not mutated', () => {
  const input = draftDoc('quotation');
  const doc = applyServices(input, catalogue.services, [sel('REM-01')], 0.15);
  assert.equal(doc.taxCents, 3000);
  assert.equal(doc.totalCents, 23000);
  assert.equal(input.lines.length, 0);
  assert.equal(input.scope, '');
});

test('applyServices: an existing scope is kept', () => {
  const doc = applyServices(draftDoc('quotation', { scope: 'My own scope' }), catalogue.services, [sel('REM-01')], 0);
  assert.equal(doc.scope, 'My own scope');
});

test('applyServices: a from price adds the disclaimer once to notes and quotation terms', () => {
  let doc = applyServices(draftDoc('quotation'), catalogue.services, [sel('ONS-01')], 0);
  assert.equal(doc.lines[0].priceBasis, 'from');
  assert.ok(doc.notes.includes(INDICATIVE_DISCLAIMER));
  assert.ok(doc.terms.includes(INDICATIVE_DISCLAIMER));
  doc = applyServices(doc, catalogue.services, [sel('ONS-01')], 0);
  assert.equal(doc.notes.split(INDICATIVE_DISCLAIMER).length - 1, 1);
  assert.equal(doc.terms.split(INDICATIVE_DISCLAIMER).length - 1, 1);
  assert.equal(doc.lines.length, 2);
});

test('applyServices: custom services are work items only and are refused on invoices', () => {
  const doc = applyServices(draftDoc('quotation'), catalogue.services, [sel('ONS-04')], 0);
  assert.equal(doc.lines.length, 0);
  assert.equal(doc.totalCents, 0);
  assert.equal(doc.workItems[0].title, byCode('ONS-04').name);
  assert.ok(doc.notes.includes(INDICATIVE_DISCLAIMER));
  expectApiError(() => applyServices(draftDoc('invoice'), catalogue.services, [sel('ONS-04')], 0), 409, 'SERVICE_NOT_QUOTABLE');
});

test('applyServices: per-unit quantity multiplies the price and shows the unit', () => {
  const doc = applyServices(draftDoc('quotation'), catalogue.services, [sel('BIZ-01', 4)], 0);
  const unit = byCode('BIZ-01').priceCents as number;
  assert.equal(doc.lines[0].qty, 4);
  assert.equal(doc.lines[0].totalCents, 4 * unit);
  assert.equal(doc.totalCents, 4 * unit);
  assert.ok(doc.lines[0].description.includes('per device / month'));
});

test('applyServices: exclusions are de-duplicated and turnaround is filled only once', () => {
  const ws03 = byCode('WS-03');
  const ws01 = byCode('WS-01');
  assert.ok(ws03.exclusions && ws01.durationText, 'catalogue has WS-03 exclusions and WS-01 duration');
  let doc = applyServices(draftDoc('quotation'), catalogue.services, [sel('WS-03')], 0);
  doc = applyServices(doc, catalogue.services, [sel('WS-03')], 0);
  assert.equal(doc.exclusions.split(ws03.exclusions).length - 1, 1);
  doc = applyServices(doc, catalogue.services, [sel('WS-01')], 0);
  const first = doc.turnaround;
  assert.ok(first.length > 0);
  doc = applyServices(doc, catalogue.services, [sel('REM-01')], 0);
  assert.equal(doc.turnaround, first);
});

test('applyServices: invoices only get lines and notes', () => {
  const doc = applyServices(draftDoc('invoice'), catalogue.services, [sel('WS-03'), sel('ONS-01')], 0);
  assert.equal(doc.lines.length, 2);
  assert.equal(doc.workItems.length, 0);
  assert.equal(doc.scope, '');
  assert.equal(doc.exclusions, '');
  assert.equal(doc.turnaround, '');
  assert.ok(doc.notes.includes(INDICATIVE_DISCLAIMER));
});

test('applyServices: several services give an indicative total of the priced ones', () => {
  const doc = applyServices(draftDoc('quotation'), catalogue.services, [sel('REM-01'), sel('REM-02', 2), sel('ONS-04')], 0);
  assert.equal(doc.totalCents, 20000 + 2 * (byCode('REM-02').priceCents as number));
  assert.equal(doc.lines.length, 2);
  assert.equal(doc.workItems.length, 3);
});

test('applyServices: rejections', () => {
  const quote = draftDoc('quotation');
  expectApiError(() => applyServices(quote, catalogue.services, [], 0), 400, 'VALIDATION_FAILED');
  expectApiError(() => applyServices(quote, catalogue.services, [{ serviceId: 'svc-nope' }], 0), 400, 'VALIDATION_FAILED');
  expectApiError(() => applyServices(quote, catalogue.services, [sel('REM-01', -1)], 0), 400, 'VALIDATION_FAILED');
  // all or nothing: a bad second selection throws and the input stays untouched
  expectApiError(() => applyServices(quote, catalogue.services, [sel('REM-01'), { serviceId: 'svc-nope' }], 0), 400, 'VALIDATION_FAILED');
  assert.equal(quote.lines.length, 0);
  const inactive = catalogue.services.map((s) => (s.code === 'REM-02' ? { ...s, active: false } : s));
  expectApiError(() => applyServices(quote, inactive, [sel('REM-02')], 0), 409, 'SERVICE_INACTIVE');
  expectApiError(() => applyServices(draftDoc('quotation', { archivedAt: '2026-11-01T00:00:00Z' }), catalogue.services, [sel('REM-01')], 0), 409, 'DOCUMENT_ARCHIVED');
  expectApiError(() => applyServices(draftDoc('invoice', { number: 'INV-2026-001', status: 'sent' }), catalogue.services, [sel('REM-01')], 0), 409, 'CANNOT_EDIT_ISSUED');
  expectApiError(() => applyServices(draftDoc('invoice', { status: 'cancelled' }), catalogue.services, [sel('REM-01')], 0), 409, 'INVALID_STATE');
});
