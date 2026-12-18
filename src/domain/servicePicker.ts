import {
  ApiError,
  CatalogueService,
  Cents,
  Doc,
  DocType,
  LineItem,
  ServiceCategory,
  ServiceSelection,
  WorkItem,
} from '../api/types.ts';
import { calculateLineTotal, calculateTotals } from './totals.ts';
import { formatCents } from './money.ts';

export const INDICATIVE_DISCLAIMER =
  'Indicative pricing. Final cost is confirmed after diagnosis and your written approval. No unapproved work is billed.';

const UNIT_LABELS: Record<string, string> = {
  hour: 'per hour',
  device_month: 'per device / month',
  visit: 'per visit',
  pc: 'per PC',
};

export function unitLabel(unit: string): string {
  return UNIT_LABELS[unit] ?? '';
}

/** What the picker shows in the price column. */
export function priceLabel(service: CatalogueService): string {
  if (service.priceBasis === 'custom' || service.priceCents === null) return 'Quote required';
  const amount = formatCents(service.priceCents);
  if (service.priceBasis === 'from') return `From ${amount}`;
  if (service.priceBasis === 'per_unit') {
    const unit = unitLabel(service.priceUnit);
    return unit ? `${amount} ${unit}` : amount;
  }
  return amount;
}

// ---------- filtering, sorting, grouping ----------

export interface ServiceFilter {
  query?: string;
  category?: string; // 'all' or empty means every category
  delivery?: string; // 'all' or empty means every delivery mode
}

export function filterServices(list: CatalogueService[], filter: ServiceFilter): CatalogueService[] {
  const query = (filter.query ?? '').trim().toLowerCase();
  const category = filter.category && filter.category !== 'all' ? filter.category : '';
  const delivery = filter.delivery && filter.delivery !== 'all' ? filter.delivery : '';
  return list.filter(
    (s) =>
      (!category || s.category === category) &&
      (!delivery || s.deliveryMode === delivery) &&
      (query === '' ||
        s.code.toLowerCase().includes(query) ||
        s.name.toLowerCase().includes(query) ||
        s.description.toLowerCase().includes(query))
  );
}

export type ServiceSort = 'catalogue' | 'name' | 'priceLow' | 'priceHigh';

function comparePrice(a: CatalogueService, b: CatalogueService, direction: 1 | -1): number {
  // quote-only services have no price and always sort last
  if (a.priceCents === null && b.priceCents === null) return 0;
  if (a.priceCents === null) return 1;
  if (b.priceCents === null) return -1;
  return direction * (a.priceCents - b.priceCents);
}

export function sortServices(list: CatalogueService[], sort: ServiceSort): CatalogueService[] {
  const copy = [...list];
  switch (sort) {
    case 'name':
      copy.sort((a, b) => a.name.localeCompare(b.name));
      break;
    case 'priceLow':
      copy.sort((a, b) => comparePrice(a, b, 1) || a.sortOrder - b.sortOrder);
      break;
    case 'priceHigh':
      copy.sort((a, b) => comparePrice(a, b, -1) || a.sortOrder - b.sortOrder);
      break;
    default:
      copy.sort((a, b) => a.sortOrder - b.sortOrder || a.code.localeCompare(b.code));
  }
  return copy;
}

export interface ServiceGroup {
  category: ServiceCategory;
  services: CatalogueService[];
}

/** Groups services under their category, in the published category order. Empty categories are dropped. */
export function groupByCategory(list: CatalogueService[], categories: ServiceCategory[]): ServiceGroup[] {
  return [...categories]
    .sort((a, b) => a.sortOrder - b.sortOrder)
    .map((category) => ({ category, services: list.filter((s) => s.category === category.key) }))
    .filter((group) => group.services.length > 0);
}

/** Custom (quote-only) services have no price, so they cannot be put on an invoice. */
export function canAddToDocument(service: CatalogueService, docType: DocType): boolean {
  if (!service.active) return false;
  return !(service.priceBasis === 'custom' && docType === 'invoice');
}

export interface PickedService {
  service: CatalogueService;
  qty: number;
}

/** Running total shown in the picker. `indicative` is true when any selected price is a "from" or quote-only price. */
export function indicativeTotal(picked: PickedService[]): { totalCents: Cents; indicative: boolean } {
  let totalCents = 0;
  let indicative = false;
  for (const { service, qty } of picked) {
    if (service.priceBasis === 'from' || service.priceBasis === 'custom') indicative = true;
    if (service.priceCents !== null) {
      totalCents += calculateLineTotal(qty > 0 ? qty : 1, service.priceCents);
    }
  }
  return { totalCents, indicative };
}

// ---------- applying services to a draft (mirrors POST /documents/{id}/services) ----------

/** Adds each text as its own line unless that exact line is already present. */
function appendUnique(existing: string, ...additions: string[]): string {
  const seen = new Set<string>();
  const lines: string[] = [];
  for (const raw of existing.split('\n')) {
    const trimmed = raw.trim();
    if (trimmed) {
      seen.add(trimmed);
      lines.push(raw.replace(/\s+$/, ''));
    }
  }
  for (const text of additions) {
    for (const raw of text.split('\n')) {
      const trimmed = raw.trim();
      if (trimmed && !seen.has(trimmed)) {
        seen.add(trimmed);
        lines.push(trimmed);
      }
    }
  }
  return lines.join('\n');
}

function scopeFromNames(names: string[]): string {
  if (names.length === 0) return '';
  if (names.length === 1) return names[0];
  const joined = names.join(', ');
  return joined.length <= 120 ? joined : `${names[0]} (+${names.length - 1} more)`;
}

/**
 * Appends catalogue services to an unissued draft and returns the updated document; the input is not changed.
 * Quotations and job cards get priced lines, work items, scope (only when empty), exclusions and turnaround
 * (only when empty). Invoices get lines and notes only. Custom services add a work item and no priced line.
 * The whole selection is rejected if any part of it is invalid.
 */
export function applyServices(
  doc: Doc,
  catalogue: CatalogueService[],
  selections: ServiceSelection[],
  taxRate: number
): Doc {
  if (selections.length === 0 || selections.length > 50) {
    throw new ApiError(400, 'VALIDATION_FAILED', 'Select between 1 and 50 services', {
      services: 'Select between 1 and 50 services',
    });
  }
  if (doc.number !== null && doc.number !== undefined) {
    throw new ApiError(409, 'CANNOT_EDIT_ISSUED', 'Cannot edit an already issued document');
  }
  if (doc.archivedAt) {
    throw new ApiError(409, 'DOCUMENT_ARCHIVED', 'Restore the draft before adding services');
  }
  if (doc.status !== 'draft') {
    throw new ApiError(409, 'INVALID_STATE', 'Services can only be added to a draft');
  }

  const isInvoice = doc.type === 'invoice';
  const lines: LineItem[] = [...(doc.lines || [])];
  const workItems: WorkItem[] = [...(doc.workItems || [])];
  const names: string[] = [];
  const exclusions: string[] = [];
  const notes: string[] = [];
  let duration = '';
  let indicative = false;

  selections.forEach((selection, index) => {
    const qty = selection.qty === undefined || selection.qty === 0 ? 1 : selection.qty;
    if (qty < 0) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Quantity must be greater than 0', {
        services: `Service ${index + 1}: quantity must be greater than 0`,
      });
    }
    const service = catalogue.find((s) => s.id === selection.serviceId);
    if (!service) {
      throw new ApiError(400, 'VALIDATION_FAILED', `Unknown service ${selection.serviceId}`, {
        services: `Unknown service ${selection.serviceId}`,
      });
    }
    if (!service.active) {
      throw new ApiError(409, 'SERVICE_INACTIVE', `Service ${service.code} is archived and can no longer be added`);
    }
    if (service.priceBasis === 'custom' && isInvoice) {
      throw new ApiError(
        409,
        'SERVICE_NOT_QUOTABLE',
        `Service ${service.code} has no fixed price. Quote it first, then add a priced line to the invoice`
      );
    }
    if (service.priceBasis === 'from' || service.priceBasis === 'custom') indicative = true;

    if (service.priceBasis !== 'custom' && service.priceCents !== null) {
      const unit = unitLabel(service.priceUnit);
      const description =
        service.priceBasis === 'per_unit' && unit ? `${service.name} (${unit})` : service.name;
      lines.push({
        description,
        detail: service.description,
        qty,
        unitPriceCents: service.priceCents,
        totalCents: calculateLineTotal(qty, service.priceCents),
        serviceId: service.id,
        serviceCode: service.code,
        priceBasis: service.priceBasis,
        cataloguePriceCents: service.priceCents,
      });
    }
    if (!isInvoice) {
      workItems.push({ title: service.name, detail: service.outcome });
      names.push(service.name);
      exclusions.push(service.exclusions);
      if (!duration) duration = service.durationText.trim();
    }
    notes.push(service.notes);
  });

  let scope = doc.scope || '';
  let docExclusions = doc.exclusions || '';
  let turnaround = doc.turnaround || '';
  let terms = doc.terms || '';
  if (!isInvoice) {
    if (!scope.trim()) scope = scopeFromNames(names);
    docExclusions = appendUnique(docExclusions, ...exclusions);
    if (!turnaround.trim()) turnaround = duration;
  }
  if (indicative) {
    notes.push(INDICATIVE_DISCLAIMER);
    if (doc.type === 'quotation') terms = appendUnique(terms, INDICATIVE_DISCLAIMER);
  }
  const docNotes = appendUnique(doc.notes || '', ...notes);

  const totals = calculateTotals(lines, taxRate, [],doc.documentDiscountBasisPoints||0);
  return {
    ...doc,
    lines,
    workItems,
    scope,
    exclusions: docExclusions,
    turnaround,
    terms,
    notes: docNotes,
    subtotalCents: totals.subtotalCents,
    taxCents: totals.taxCents,
    totalCents: totals.totalCents,
    documentDiscountCents:totals.documentDiscountCents,discountCents:totals.discountCents,
    updatedAt: new Date().toISOString(),
  };
}
