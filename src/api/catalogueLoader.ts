import { CatalogueService, DeliveryMode, PriceBasis, ServiceCategory } from './types.ts';

/** Shape of seed/service-catalogue.json (ids and timestamps are generated on load). */
export interface RawCatalogueService {
  code: string;
  name: string;
  category: string;
  deliveryMode: string;
  priceBasis: string;
  priceCents?: number | null;
  priceUnit?: string;
  durationText?: string;
  description?: string;
  outcome?: string;
  exclusions?: string;
  notes?: string;
  quoteRequired?: boolean;
  bookingAction?: string;
  sortOrder?: number;
}

export interface RawCatalogue {
  categories: ServiceCategory[];
  services: RawCatalogueService[];
}

export interface LoadedCatalogue {
  categories: ServiceCategory[];
  services: CatalogueService[];
}

/**
 * Turns the catalogue seed file into the objects the API returns.
 * Ids are derived from the service code so they are stable between loads.
 * Services are returned in catalogue order: category order, then service sortOrder, then code.
 */
export function loadCatalogue(raw: RawCatalogue, nowISO: string = new Date().toISOString()): LoadedCatalogue {
  const categories = raw.categories.map((c) => ({ ...c })).sort((a, b) => a.sortOrder - b.sortOrder);
  const categoryOrder = new Map(categories.map((c) => [c.key, c.sortOrder]));

  const services = raw.services.map(
    (s, index): CatalogueService => ({
      id: `svc-${s.code.toLowerCase()}`,
      code: s.code,
      name: s.name,
      category: s.category,
      deliveryMode: s.deliveryMode as DeliveryMode,
      priceBasis: s.priceBasis as PriceBasis,
      priceCents: s.priceBasis === 'custom' ? null : (s.priceCents ?? null),
      priceUnit: s.priceUnit ?? 'service',
      durationText: s.durationText ?? '',
      description: s.description ?? '',
      outcome: s.outcome ?? '',
      exclusions: s.exclusions ?? '',
      notes: s.notes ?? '',
      quoteRequired: Boolean(s.quoteRequired),
      bookingAction: s.bookingAction ?? '',
      sortOrder: s.sortOrder ?? index + 1,
      active: true,
      createdAt: nowISO,
      updatedAt: nowISO,
    })
  );

  services.sort(
    (a, b) =>
      (categoryOrder.get(a.category) ?? 999) - (categoryOrder.get(b.category) ?? 999) ||
      a.sortOrder - b.sortOrder ||
      a.code.localeCompare(b.code)
  );
  return { categories, services };
}
