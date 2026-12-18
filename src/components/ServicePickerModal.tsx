import React, { useEffect, useMemo, useState } from 'react';
import { X, Search, Plus, Minus, ShoppingCart, Loader2 } from 'lucide-react';
import { CatalogueService, DocType, ServiceCategory, ServiceSelection } from '../api/types.ts';
import { getApiClient } from '../api/factory.ts';
import {
  canAddToDocument,
  filterServices,
  groupByCategory,
  indicativeTotal,
  priceLabel,
  sortServices,
  ServiceSort,
} from '../domain/servicePicker.ts';
import { formatCents } from '../domain/money.ts';
import { useAccessibleDialog } from './useAccessibleDialog.ts';

export interface ServicePickerModalProps {
  isOpen: boolean;
  documentType: DocType;
  onClose: () => void;
  onAdd: (services: ServiceSelection[]) => Promise<void>;
}

const DELIVERY_OPTIONS = [
  { value: 'all', label: 'All delivery modes' },
  { value: 'remote', label: 'Remote' },
  { value: 'onsite', label: 'Onsite' },
  { value: 'workshop', label: 'Workshop' },
  { value: 'hybrid', label: 'Hybrid' },
];

export const ServicePickerModal: React.FC<ServicePickerModalProps> = ({
  isOpen,
  documentType,
  onClose,
  onAdd,
}) => {
  const [services, setServices] = useState<CatalogueService[]>([]);
  const [categories, setCategories] = useState<ServiceCategory[]>([]);
  const [usage, setUsage] = useState<{ serviceId: string; count: number; lastUsedAt: string }[]>([]);
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState('all');
  const [delivery, setDelivery] = useState('all');
  const [sort, setSort] = useState<ServiceSort>('catalogue');
  const [picked, setPicked] = useState<Record<string, number>>({});
  const [loading, setLoading] = useState(false);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    let active = true;
    setLoading(true);
    setError(null);
    Promise.all([getApiClient().listServices(), getApiClient().listServiceCategories(), getApiClient().listServiceUsage()])
      .then(([serviceRows, categoryRows, usageRows]) => {
        if (!active) return;
        setServices(serviceRows);
        setCategories(categoryRows);
        setUsage(usageRows);
      })
      .catch((err: unknown) => {
        if (active) setError(err instanceof Error ? err.message : 'Could not load the service catalogue.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [isOpen]);

  useEffect(() => {
    if (!isOpen) {
      setQuery('');
      setCategory('all');
      setDelivery('all');
      setSort('catalogue');
      setPicked({});
      setError(null);
    }
  }, [isOpen]);

  const filtered = useMemo(() => sortServices(
    filterServices(services, { query, category, delivery }),
    sort
  ), [services, query, category, delivery, sort]);

  const groups = useMemo(() => groupByCategory(filtered, categories), [filtered, categories]);
  const selected = useMemo(() => services
    .filter((service) => (picked[service.id] || 0) > 0 && canAddToDocument(service, documentType))
    .map((service) => ({ service, qty: picked[service.id] })), [services, picked, documentType]);
  const total = indicativeTotal(selected);

  const changeQuantity = (service: CatalogueService, delta: number) => {
    setPicked((current) => {
      const next = { ...current };
      const qty = Math.max(0, Math.min(999, (next[service.id] || 0) + delta));
      if (qty === 0) delete next[service.id];
      else next[service.id] = qty;
      return next;
    });
  };

  const setQuantity = (service: CatalogueService, value: string) => {
    const parsed = Number.parseInt(value, 10);
    setPicked((current) => {
      const next = { ...current };
      if (!Number.isFinite(parsed) || parsed <= 0) delete next[service.id];
      else next[service.id] = Math.min(999, parsed);
      return next;
    });
  };

  const handleAdd = async () => {
    if (selected.length === 0) return;
    try {
      setAdding(true);
      setError(null);
      await onAdd(selected.map(({ service, qty }) => ({ serviceId: service.id, qty })));
      onClose();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Could not add the selected services.');
    } finally {
      setAdding(false);
    }
  };

  const dialogRef = useAccessibleDialog<HTMLElement>(isOpen, onClose, adding);

  if (!isOpen) return null;

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center bg-slate-950/60 backdrop-blur-sm p-2 sm:p-4">
      <section
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="service-picker-title"
        aria-describedby="service-picker-description"
        aria-busy={adding}
        tabIndex={-1}
        className="flex max-h-[94vh] w-full max-w-5xl flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-2xl"
      >
        <header className="flex items-center justify-between border-b border-slate-200 bg-slate-50 px-4 py-3 sm:px-6">
          <div>
            <h2 id="service-picker-title" className="text-base font-bold text-slate-900">Service catalogue</h2>
            <p id="service-picker-description" className="mt-0.5 text-xs text-slate-500">Choose services and quantities. Prices are copied into this document as snapshots.</p>
          </div>
          <button type="button" onClick={onClose} disabled={adding} aria-label="Close service catalogue" className="rounded-md p-2 text-slate-500 hover:bg-slate-200 hover:text-slate-800">
            <X className="h-5 w-5" />
          </button>
        </header>

        <div className="grid grid-cols-1 gap-2 border-b border-slate-200 p-3 sm:grid-cols-[minmax(0,1fr)_190px_180px_150px] sm:p-4">
          <label className="relative block">
            <span className="sr-only">Search services</span>
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
            <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search by service, code or description" className="w-full rounded-md border border-slate-300 py-2 pl-9 pr-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100" />
          </label>
          <label className="text-xs font-medium text-slate-600">
            <span className="sr-only">Category</span>
            <select value={category} onChange={(event) => setCategory(event.target.value)} className="w-full rounded-md border border-slate-300 bg-white px-2.5 py-2 text-sm">
              <option value="all">All categories</option>
              {categories.map((item) => <option key={item.key} value={item.key}>{item.label}</option>)}
            </select>
          </label>
          <label className="text-xs font-medium text-slate-600">
            <span className="sr-only">Delivery mode</span>
            <select value={delivery} onChange={(event) => setDelivery(event.target.value)} className="w-full rounded-md border border-slate-300 bg-white px-2.5 py-2 text-sm">
              {DELIVERY_OPTIONS.map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}
            </select>
          </label>
          <label className="text-xs font-medium text-slate-600">
            <span className="sr-only">Sort services</span>
            <select value={sort} onChange={(event) => setSort(event.target.value as ServiceSort)} className="w-full rounded-md border border-slate-300 bg-white px-2.5 py-2 text-sm">
              <option value="catalogue">Catalogue order</option>
              <option value="name">Name A-Z</option>
              <option value="priceLow">Price: low to high</option>
              <option value="priceHigh">Price: high to low</option>
            </select>
          </label>
        </div>

        {!loading && usage.length > 0 && (
          <div className="border-b border-slate-200 px-3 py-3 sm:px-5">
            <p className="mb-2 text-[11px] font-bold uppercase tracking-wide text-slate-500">Frequently selected</p>
            <div className="flex flex-wrap gap-2">
              {usage.slice(0, 5).map((entry) => {
                const service = services.find((candidate) => candidate.id === entry.serviceId && canAddToDocument(candidate, documentType));
                if (!service) return null;
                return (
                  <button
                    key={entry.serviceId}
                    type="button"
                    onClick={() => changeQuantity(service, 1)}
                    className="rounded-full border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-left text-xs font-semibold text-indigo-800 hover:bg-indigo-100"
                    title={`Selected ${entry.count} times`}
                  >
                    + {service.name}
                    <span className="ml-1.5 text-[10px] font-normal text-indigo-600">{entry.count}×</span>
                  </button>
                );
              })}
            </div>
          </div>
        )}

        <div className="min-h-0 flex-1 overflow-y-auto p-3 sm:p-5">
          {loading ? (
            <div className="flex min-h-48 items-center justify-center gap-2 text-sm text-slate-500"><Loader2 className="h-5 w-5 animate-spin" /> Loading services…</div>
          ) : filtered.length === 0 ? (
            <div className="flex min-h-48 flex-col items-center justify-center text-center">
              <p className="text-sm font-semibold text-slate-700">No matching services</p>
              <p className="mt-1 text-xs text-slate-500">Try another search or clear the filters.</p>
              <button type="button" onClick={() => { setQuery(''); setCategory('all'); setDelivery('all'); }} className="mt-3 text-xs font-semibold text-indigo-700 hover:underline">Clear filters</button>
            </div>
          ) : (
            <div className="space-y-6">
              {groups.map((group) => (
                <section key={group.category.key}>
                  <div className="mb-2 flex items-center justify-between border-b border-slate-200 pb-2">
                    <h3 className="text-xs font-bold uppercase tracking-wide text-slate-700">{group.category.label}</h3>
                    <span className="text-[11px] text-slate-400">{group.services.length} services</span>
                  </div>
                  <div className="grid grid-cols-1 gap-2 lg:grid-cols-2">
                    {group.services.map((service) => {
                      const qty = picked[service.id] || 0;
                      const disabled = !service.active || (service.priceBasis === 'custom' && documentType === 'invoice');
                      return (
                        <article key={service.id} className={`rounded-lg border p-3 transition-colors ${qty ? 'border-indigo-300 bg-indigo-50/40' : 'border-slate-200 bg-white hover:border-slate-300'}`}>
                          <div className="flex items-start justify-between gap-3">
                            <div className="min-w-0 flex-1">
                              <div className="flex flex-wrap items-center gap-2">
                                <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-slate-600">{service.code}</span>
                                <span className="text-[10px] text-slate-400">{service.deliveryMode}</span>
                              </div>
                              <h4 className="mt-1 text-sm font-semibold text-slate-900">{service.name}</h4>
                              <p className="mt-1 text-xs leading-relaxed text-slate-600">{service.description}</p>
                              {service.outcome && <p className="mt-1 text-[11px] text-slate-500">Outcome: {service.outcome}</p>}
                              {service.exclusions && <p className="mt-1 text-[11px] text-slate-500">Excludes: {service.exclusions}</p>}
                              <p className="mt-2 text-xs font-bold text-slate-800">{priceLabel(service)}</p>
                              {service.durationText && <p className="mt-0.5 text-[11px] text-slate-500">Typical duration: {service.durationText}</p>}
                              {service.priceBasis === 'from' && <p className="mt-1 text-[11px] text-amber-700">Indicative starting price. Confirm the final amount before invoicing.</p>}
                              {service.priceBasis === 'custom' && <p className="mt-1 text-[11px] text-amber-700">Custom quote required.</p>}
                              {service.priceBasis === 'custom' && documentType === 'invoice' && <p className="mt-1 text-[11px] text-rose-700">Add this to a quotation first, then invoice the agreed price.</p>}
                            </div>
                            <div className="flex shrink-0 items-center gap-1">
                              <button type="button" disabled={disabled || qty <= 0} onClick={() => changeQuantity(service, -1)} aria-label={`Remove one ${service.name}`} className="rounded-md border border-slate-300 p-1.5 text-slate-600 hover:bg-white disabled:opacity-30"><Minus className="h-3.5 w-3.5" /></button>
                              <input aria-label={`Quantity for ${service.name}`} type="number" min="0" max="999" value={qty} onChange={(event) => setQuantity(service, event.target.value)} disabled={disabled} className="w-12 rounded-md border border-slate-300 px-1 py-1.5 text-center text-xs disabled:bg-slate-100" />
                              <button type="button" disabled={disabled || qty >= 999} onClick={() => changeQuantity(service, 1)} aria-label={`Add one ${service.name}`} className="rounded-md border border-slate-300 p-1.5 text-slate-600 hover:bg-white disabled:opacity-30"><Plus className="h-3.5 w-3.5" /></button>
                            </div>
                          </div>
                        </article>
                      );
                    })}
                  </div>
                </section>
              ))}
            </div>
          )}
        </div>

        <footer className="border-t border-slate-200 bg-slate-50 p-3 sm:px-5">
          {error && <p role="alert" className="mb-2 rounded-md border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700">{error}</p>}
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="text-xs text-slate-600">
              <span className="font-semibold">{selected.length} selected</span>
              <span className="mx-2 text-slate-300">•</span>
              <span className="font-mono font-semibold text-slate-900">{formatCents(total.totalCents)}</span>
              {total.indicative && <span className="ml-2 text-amber-700">Indicative total</span>}
            </div>
            <div className="flex items-center justify-end gap-2">
              <button type="button" onClick={onClose} disabled={adding} className="rounded-md border border-slate-300 bg-white px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
              <button type="button" onClick={handleAdd} disabled={adding || loading || selected.length === 0} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-50">
                {adding ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShoppingCart className="h-4 w-4" />}
                Add {selected.length} service{selected.length === 1 ? '' : 's'}
              </button>
            </div>
          </div>
        </footer>
      </section>
    </div>
  );
};
