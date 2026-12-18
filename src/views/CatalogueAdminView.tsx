import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Archive, RefreshCw, Save, Search, Tags } from 'lucide-react';
import { getApiClient } from '../api/factory.ts';
import { CatalogueService, CreateCatalogueServiceInput, ServiceCategory, ServicePriceHistory, UpdateCatalogueServiceInput } from '../api/types.ts';
import { formatCents, parseRandsToCents } from '../domain/money.ts';
import { useConfirmAction } from '../hooks/useConfirmAction.tsx';
import { usePromptForm } from '../hooks/usePromptForm.tsx';

const emptyForm = (): UpdateCatalogueServiceInput => ({
  name: '', category: '', deliveryMode: 'remote', priceBasis: 'fixed', priceCents: 0,
  priceUnit: 'service', durationText: '', description: '', outcome: '', exclusions: '',
  notes: '', quoteRequired: false, bookingAction: 'book', sortOrder: 0,
});

export const CatalogueAdminView: React.FC = () => {
  const api = getApiClient();
  const { confirm, dialog } = useConfirmAction();
  const { prompt: promptForm, dialog: promptDialog } = usePromptForm();
  const [services, setServices] = useState<CatalogueService[]>([]);
  const [categories, setCategories] = useState<ServiceCategory[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [priceHistory, setPriceHistory] = useState<ServicePriceHistory[]>([]);
  const [form, setForm] = useState<UpdateCatalogueServiceInput>(emptyForm());
  const [priceRands, setPriceRands] = useState('0.00');
  const [query, setQuery] = useState('');
  const [showArchived, setShowArchived] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [creating, setCreating] = useState(false);
  const [createForm, setCreateForm] = useState<CreateCatalogueServiceInput>({
    code: '', name: '', category: '', deliveryMode: 'remote', priceBasis: 'fixed',
    priceCents: 0, priceUnit: 'service', durationText: '', description: '', outcome: '',
    exclusions: '', notes: '', quoteRequired: false, bookingAction: 'book', sortOrder: 0,
  });
  const [createPrice, setCreatePrice] = useState('0.00');
  const [newCategoryKey, setNewCategoryKey] = useState('');
  const [newCategoryLabel, setNewCategoryLabel] = useState('');
  const [categoryBusy, setCategoryBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [rows, categoryRows] = await Promise.all([api.listServices(true), api.listServiceCategories()]);
      setServices(rows);
      setCategories(categoryRows);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the service catalogue.');
    } finally {
      setLoading(false);
    }
  }, [api]);

  useEffect(() => { void load(); }, [load]);

  const visible = useMemo(() => services.filter((service) =>
    (showArchived || service.active) &&
    (!query.trim() || [service.code, service.name, service.description].some((value) => value.toLowerCase().includes(query.trim().toLowerCase())))
  ), [services, showArchived, query]);

  const selectService = (service: CatalogueService) => {
    setSelectedId(service.id);
    const next: UpdateCatalogueServiceInput = {
      name: service.name, category: service.category, deliveryMode: service.deliveryMode,
      priceBasis: service.priceBasis, priceCents: service.priceCents, priceUnit: service.priceUnit,
      durationText: service.durationText, description: service.description, outcome: service.outcome,
      exclusions: service.exclusions, notes: service.notes, quoteRequired: service.quoteRequired,
      bookingAction: service.bookingAction, sortOrder: service.sortOrder,
    };
    setForm(next);
    setPriceRands(service.priceCents === null ? '' : (service.priceCents / 100).toFixed(2));
    setError('');
    setNotice('');
    void api.listServicePriceHistory(service.id).then(setPriceHistory).catch(() => setPriceHistory([]));
  };

  const change = <K extends keyof UpdateCatalogueServiceInput>(key: K, value: UpdateCatalogueServiceInput[K]) => {
    setForm((current) => ({ ...current, [key]: value }));
  };

  const save = async () => {
    if (!selectedId) return;
    let cents: number | null = null;
    if (form.priceBasis !== 'custom') {
      try { cents = parseRandsToCents(priceRands); }
      catch { setError('Enter a valid price in rand.'); return; }
      if (!Number.isSafeInteger(cents) || cents < 0) { setError('Price must be a non-negative amount.'); return; }
    }
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.updateService(selectedId, { ...form, priceCents: cents });
      setServices((current) => current.map((service) => service.id === updated.id ? updated : service));
      setNotice('Service saved. Any price change has been added to its price history.');
      selectService(updated);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save this service.');
    } finally { setSaving(false); }
  };

  const toggleActive = async () => {
    const selected = services.find((service) => service.id === selectedId);
    if (!selected) return;
    const active = !selected.active;
    const approved = await confirm({ title: active ? 'Archive service?' : 'Restore service?', message: active ? 'Archive this service? Existing document snapshots will remain unchanged.' : 'Restore this service to the picker?', confirmLabel: active ? 'Archive service' : 'Restore service', isDestructive: active });
    if (!approved) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.setServiceActive(selected.id, active);
      setServices((current) => current.map((service) => service.id === updated.id ? updated : service));
      setNotice(active ? 'Service restored to the picker.' : 'Service archived. Existing documents were not changed.');
      selectService(updated);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not change the service status.');
    } finally { setSaving(false); }
  };

  const selected = services.find((service) => service.id === selectedId);

  const createService = async () => {
    const code = createForm.code.trim().toUpperCase();
    const name = createForm.name.trim();
    if (!code || !name || !createForm.category) { setError('Enter a service code, name and category.'); return; }
    let cents: number | null = null;
    if (createForm.priceBasis !== 'custom') {
      try { cents = parseRandsToCents(createPrice); }
      catch { setError('Enter a valid price in rand.'); return; }
      if (!Number.isSafeInteger(cents) || cents < 0) { setError('Price must be a non-negative amount.'); return; }
    }
    setSaving(true); setError(''); setNotice('');
    try {
      const created = await api.createService({ ...createForm, code, name, priceCents: cents });
      setServices((current) => [...current, created]);
      setCreating(false);
      setNotice('Service created and added to the catalogue.');
      selectService(created);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not create this service.'); }
    finally { setSaving(false); }
  };

  const createCategory = async () => {
    const key = newCategoryKey.trim().toLowerCase();
    const label = newCategoryLabel.trim();
    if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(key) || !label) {
      setError('Use a category key with lowercase letters, numbers and hyphens, plus a display name.');
      return;
    }
    setCategoryBusy(true); setError(''); setNotice('');
    try {
      const created = await api.createServiceCategory({ key, label, sortOrder: categories.length + 1 });
      setCategories((current) => [...current, created].sort((a, b) => a.sortOrder - b.sortOrder));
      setCreateForm((current) => ({ ...current, category: current.category || created.key }));
      setNewCategoryKey(''); setNewCategoryLabel(''); setNotice('Category created.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not create this category.'); }
    finally { setCategoryBusy(false); }
  };

  const renameCategory = async (category: ServiceCategory) => {
    const values = await promptForm({ title: 'Rename category', message: 'Enter the category display name.', submitLabel: 'Save name', fields: [{ label: 'Category display name', initialValue: category.label, required: true, maxLength: 100 }] });
    if (!values) return;
    const label = values[0].trim();
    if (!label || label === category.label) return;
    setCategoryBusy(true); setError(''); setNotice('');
    try {
      const updated = await api.updateServiceCategory(category.key, { label, sortOrder: category.sortOrder });
      setCategories((current) => current.map((item) => item.key === updated.key ? updated : item));
      setNotice('Category renamed.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not rename this category.'); }
    finally { setCategoryBusy(false); }
  };

  const deleteCategory = async (category: ServiceCategory) => {
    const approved = await confirm({ title: 'Delete category?', message: `Delete category "${category.label}"? Categories containing services cannot be deleted.`, confirmLabel: 'Delete category', isDestructive: true });
    if (!approved) return;
    setCategoryBusy(true); setError(''); setNotice('');
    try {
      await api.deleteServiceCategory(category.key);
      setCategories((current) => current.filter((item) => item.key !== category.key));
      if (createForm.category === category.key) setCreateForm((current) => ({ ...current, category: '' }));
      setNotice('Category deleted.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not delete this category.'); }
    finally { setCategoryBusy(false); }
  };

  return (
    <div className="mx-auto min-w-0 max-w-7xl overflow-x-hidden px-4 py-8 sm:px-6 lg:px-8">
      <header className="mb-6 flex items-start gap-3">
        <div className="rounded-lg bg-indigo-100 p-2 text-indigo-700"><Tags className="h-6 w-6" /></div>
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Service catalogue</h1>
          <p className="mt-1 text-sm text-slate-500">Edit service descriptions and prices, or archive and restore entries. Price changes are recorded; issued documents keep their original snapshots.</p>
        </div>
      </header>

      {error && <div role="alert" className="mb-4 rounded-md border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">{error}</div>}
      {notice && <div role="status" className="mb-4 rounded-md border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">{notice}</div>}

      <div className="mb-5 flex flex-wrap gap-2">
        <button type="button" onClick={() => { setCreating((value) => !value); setError(''); }} className="rounded-md bg-indigo-600 px-3 py-2 text-sm font-semibold text-white hover:bg-indigo-700">{creating ? 'Close new service' : 'Add service'}</button>
        <button type="button" onClick={() => document.getElementById('catalogue-category-tools')?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })} className="rounded-md border border-slate-300 px-3 py-2 text-sm font-semibold text-slate-700">Manage categories</button>
      </div>

      {creating && <section className="mb-5 rounded-lg border border-indigo-200 bg-white p-5 shadow-sm">
        <h2 className="text-base font-bold text-slate-900">Create catalogue service</h2>
        <p className="mt-1 text-xs text-slate-500">Service codes are permanent identifiers. Choose a unique code before saving.</p>
        <div className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <label className="text-xs font-semibold text-slate-600">Service code
            <input value={createForm.code} maxLength={40} onChange={(event) => setCreateForm((current) => ({ ...current, code: event.target.value.toUpperCase() }))} placeholder="e.g. REM-02" className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
          </label>
          <label className="text-xs font-semibold text-slate-600">Service name
            <input value={createForm.name} maxLength={160} onChange={(event) => setCreateForm((current) => ({ ...current, name: event.target.value }))} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
          </label>
          <label className="text-xs font-semibold text-slate-600">Category
            <select value={createForm.category} onChange={(event) => setCreateForm((current) => ({ ...current, category: event.target.value }))} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
              <option value="">Choose category</option>{categories.map((category) => <option key={category.key} value={category.key}>{category.label}</option>)}
            </select>
          </label>
          <label className="text-xs font-semibold text-slate-600">Delivery mode
            <select value={createForm.deliveryMode} onChange={(event) => setCreateForm((current) => ({ ...current, deliveryMode: event.target.value as CreateCatalogueServiceInput['deliveryMode'] }))} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
              <option value="remote">Remote</option><option value="onsite">Onsite</option><option value="workshop">Workshop</option><option value="hybrid">Hybrid</option>
            </select>
          </label>
          <label className="text-xs font-semibold text-slate-600">Price basis
            <select value={createForm.priceBasis} onChange={(event) => setCreateForm((current) => ({ ...current, priceBasis: event.target.value as CreateCatalogueServiceInput['priceBasis'] }))} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
              <option value="fixed">Fixed</option><option value="from">From</option><option value="per_unit">Per unit</option><option value="custom">Custom quote</option>
            </select>
          </label>
          <label className="text-xs font-semibold text-slate-600">Price (R)
            <input type="number" min="0" step="0.01" disabled={createForm.priceBasis === 'custom'} value={createForm.priceBasis === 'custom' ? '' : createPrice} onChange={(event) => setCreatePrice(event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal disabled:bg-slate-100" />
          </label>
          <label className="text-xs font-semibold text-slate-600">Price unit
            <select value={createForm.priceUnit} onChange={(event) => setCreateForm((current) => ({ ...current, priceUnit: event.target.value }))} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
              <option value="service">Service</option><option value="hour">Per hour</option><option value="device_month">Per device / month</option><option value="visit">Per visit</option><option value="pc">Per PC</option>
            </select>
          </label>
          <label className="text-xs font-semibold text-slate-600">Typical duration
            <input value={createForm.durationText} maxLength={120} onChange={(event) => setCreateForm((current) => ({ ...current, durationText: event.target.value }))} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
          </label>
          <label className="text-xs font-semibold text-slate-600">Sort order
            <input type="number" min="0" step="1" value={createForm.sortOrder} onChange={(event) => setCreateForm((current) => ({ ...current, sortOrder: Number(event.target.value) }))} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
          </label>
        </div>
        <label className="mt-3 block text-xs font-semibold text-slate-600">Description
          <textarea rows={2} value={createForm.description} onChange={(event) => setCreateForm((current) => ({ ...current, description: event.target.value }))} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
        </label>
        <label className="mt-3 flex items-center gap-2 text-xs text-slate-600"><input type="checkbox" checked={createForm.quoteRequired} onChange={(event) => setCreateForm((current) => ({ ...current, quoteRequired: event.target.checked }))} /> Quote required</label>
        <div className="mt-4 flex justify-end gap-2">
          <button type="button" onClick={() => setCreating(false)} disabled={saving} className="rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-700">Cancel</button>
          <button type="button" onClick={() => void createService()} disabled={saving || categories.length === 0} className="rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white disabled:opacity-50">{saving ? 'Creating…' : 'Create service'}</button>
        </div>
      </section>}

      <section id="catalogue-category-tools" className="mb-5 min-w-0 rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
        <h2 className="text-sm font-bold text-slate-900">Category management</h2>
        <p className="mt-1 text-xs text-slate-500">Category keys stay stable after creation. Categories in use by services are protected from deletion.</p>
        <div className="mt-3 grid min-w-0 max-w-full grid-cols-1 gap-3 sm:grid-cols-[1fr_1.5fr_auto]">
          <label className="min-w-0 text-xs font-semibold text-slate-600">New category key
            <input value={newCategoryKey} onChange={(event) => setNewCategoryKey(event.target.value.toLowerCase().replace(/[^a-z0-9-]/g, '-'))} placeholder="e.g. data-recovery" className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
          </label>
          <label className="min-w-0 text-xs font-semibold text-slate-600">Display name
            <input value={newCategoryLabel} onChange={(event) => setNewCategoryLabel(event.target.value)} placeholder="e.g. Data recovery" className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
          </label>
          <div className="flex items-end"><button type="button" onClick={() => void createCategory()} disabled={categoryBusy || !newCategoryKey.trim() || !newCategoryLabel.trim()} className="w-full rounded-md bg-slate-800 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">Add category</button></div>
        </div>
        <ul className="mt-3 divide-y divide-slate-100">
          {categories.map((category) => <li key={category.key} className="flex min-w-0 flex-wrap items-center justify-between gap-2 py-2 text-sm">
            <span className="min-w-0 flex-1 break-words"><strong className="text-slate-800">{category.label}</strong> <span className="ml-2 font-mono text-xs text-slate-500">{category.key}</span></span>
            <span className="flex gap-2">
              <button type="button" onClick={() => void renameCategory(category)} disabled={categoryBusy} className="rounded border border-slate-300 px-2 py-1 text-xs">Rename</button>
              <button type="button" onClick={() => void deleteCategory(category)} disabled={categoryBusy} className="rounded border border-rose-200 px-2 py-1 text-xs text-rose-700">Delete</button>
            </span>
          </li>)}
        </ul>
      </section>

      <div className="grid gap-5 lg:grid-cols-[minmax(280px,0.85fr)_minmax(0,1.5fr)]">
        <section className="overflow-hidden rounded-lg border border-slate-200 bg-white shadow-sm">
          <div className="border-b border-slate-200 p-4">
            <label className="relative block">
              <span className="sr-only">Search catalogue</span>
              <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500" />
              <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search code, name or description" className="w-full rounded-md border border-slate-300 py-2 pl-9 pr-3 text-sm" />
            </label>
            <label className="mt-3 flex items-center gap-2 text-xs text-slate-600">
              <input type="checkbox" aria-label="Show archived services" checked={showArchived} onChange={(event) => setShowArchived(event.target.checked)} />
              Show archived services
            </label>
          </div>
          {loading ? <p className="p-5 text-sm text-slate-500">Loading catalogue…</p> : (
            <div className="max-h-[70vh] divide-y divide-slate-100 overflow-y-auto">
              {visible.map((service) => (
                <button key={service.id} type="button" onClick={() => selectService(service)} className={`block w-full px-4 py-3 text-left hover:bg-slate-50 ${selectedId === service.id ? 'bg-indigo-50 ring-1 ring-inset ring-indigo-200' : ''}`}>
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <p className="truncate text-sm font-semibold text-slate-900">{service.name}</p>
                      <p className="mt-0.5 text-xs text-slate-500">{service.code} · {service.category}</p>
                    </div>
                    <span className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold ${service.active ? 'bg-emerald-50 text-emerald-700' : 'bg-slate-100 text-slate-500'}`}>{service.active ? 'Active' : 'Archived'}</span>
                  </div>
                  <p className="mt-1 text-xs text-slate-600">{service.priceCents === null ? 'Custom quote' : `${service.priceBasis === 'from' ? 'From ' : ''}${formatCents(service.priceCents)}`}</p>
                </button>
              ))}
              {visible.length === 0 && <p className="p-5 text-sm text-slate-500">No matching services.</p>}
            </div>
          )}
        </section>

        <section className="rounded-lg border border-slate-200 bg-white shadow-sm">
          {!selected ? <div className="flex min-h-64 items-center justify-center p-6 text-sm text-slate-500">Choose a service to edit its catalogue entry.</div> : (
            <div className="space-y-4 p-5">
              <div className="flex items-start justify-between gap-3 border-b border-slate-200 pb-3">
                <div>
                  <p className="font-mono text-xs text-slate-500">{selected.code}</p>
                  <h2 className="text-lg font-bold text-slate-900">Edit service</h2>
                </div>
                <span className="text-xs text-slate-500">ID remains unchanged</span>
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                <label className="text-xs font-semibold text-slate-600">Service name
                  <input value={form.name} onChange={(event) => change('name', event.target.value)} maxLength={160} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
                </label>
                <label className="text-xs font-semibold text-slate-600">Category
                  <select value={form.category} onChange={(event) => change('category', event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
                    {categories.map((category) => <option key={category.key} value={category.key}>{category.label}</option>)}
                  </select>
                </label>
                <label className="text-xs font-semibold text-slate-600">Delivery mode
                  <select value={form.deliveryMode} onChange={(event) => change('deliveryMode', event.target.value as UpdateCatalogueServiceInput['deliveryMode'])} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
                    <option value="remote">Remote</option><option value="onsite">Onsite</option><option value="workshop">Workshop</option><option value="hybrid">Hybrid</option>
                  </select>
                </label>
                <label className="text-xs font-semibold text-slate-600">Price basis
                  <select value={form.priceBasis} onChange={(event) => change('priceBasis', event.target.value as UpdateCatalogueServiceInput['priceBasis'])} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
                    <option value="fixed">Fixed</option><option value="from">From</option><option value="per_unit">Per unit</option><option value="custom">Custom quote</option>
                  </select>
                </label>
                <label className="text-xs font-semibold text-slate-600">Price (R)
                  <input type="number" min="0" step="0.01" disabled={form.priceBasis === 'custom'} value={form.priceBasis === 'custom' ? '' : priceRands} onChange={(event) => setPriceRands(event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal disabled:bg-slate-100" />
                </label>
                <label className="text-xs font-semibold text-slate-600">Price unit
                  <select value={form.priceUnit} onChange={(event) => change('priceUnit', event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
                    <option value="service">Service</option><option value="hour">Per hour</option><option value="device_month">Per device / month</option><option value="visit">Per visit</option><option value="pc">Per PC</option>
                  </select>
                </label>
                <label className="text-xs font-semibold text-slate-600">Typical duration
                  <input value={form.durationText} onChange={(event) => change('durationText', event.target.value)} maxLength={120} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
                </label>
                <label className="text-xs font-semibold text-slate-600">Booking action
                  <select value={form.bookingAction} onChange={(event) => change('bookingAction', event.target.value as UpdateCatalogueServiceInput['bookingAction'])} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
                    <option value="book">Book</option><option value="quote">Request quote</option>
                  </select>
                </label>
              </div>
              {([
                ['description', 'Description'], ['outcome', 'Outcome'], ['exclusions', 'Exclusions'], ['notes', 'Internal / customer notes'],
              ] as const).map(([key, label]) => (
                <label key={key} className="block text-xs font-semibold text-slate-600">{label}
                  <textarea value={form[key]} onChange={(event) => change(key, event.target.value)} rows={2} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
                </label>
              ))}
              <div className="flex flex-wrap gap-4 text-xs text-slate-600">
                <label className="flex items-center gap-2"><input type="checkbox" checked={form.quoteRequired} onChange={(event) => change('quoteRequired', event.target.checked)} /> Quote required</label>
              </div>
              <section className="border-t border-slate-200 pt-4">
                <h3 className="text-sm font-bold text-slate-800">Price history</h3>
                {priceHistory.length === 0 ? <p className="mt-2 text-xs text-slate-500">No manual price changes recorded for this service yet.</p> : (
                  <div className="mt-2 overflow-x-auto">
                    <table className="w-full text-left text-xs">
                      <thead><tr className="border-b border-slate-200 text-slate-500"><th className="py-2 pr-3">Changed</th><th className="py-2 pr-3">Basis</th><th className="py-2 pr-3">Price</th><th className="py-2">Note</th></tr></thead>
                      <tbody>{priceHistory.map((entry) => <tr key={entry.id} className="border-b border-slate-100"><td className="py-2 pr-3 text-slate-600">{entry.changedAt.slice(0, 16).replace('T', ' ')}</td><td className="py-2 pr-3">{entry.priceBasis}</td><td className="py-2 pr-3">{entry.priceCents === null ? 'Custom' : formatCents(entry.priceCents)}</td><td className="py-2 text-slate-500">{entry.note}</td></tr>)}</tbody>
                    </table>
                  </div>
                )}
              </section>
              <div className="flex flex-wrap justify-between gap-2 border-t border-slate-200 pt-4">
                <button type="button" onClick={() => void toggleActive()} disabled={saving} className="inline-flex items-center gap-2 rounded-md border border-amber-300 px-3 py-2 text-xs font-semibold text-amber-800 hover:bg-amber-50 disabled:opacity-50">
                  <Archive className="h-4 w-4" /> {selected.active ? 'Archive service' : 'Restore service'}
                </button>
                <div className="flex gap-2">
                  <button type="button" onClick={() => void load()} disabled={saving} className="inline-flex items-center gap-2 rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-700"><RefreshCw className="h-4 w-4" /> Refresh</button>
                  <button type="button" onClick={() => void save()} disabled={saving} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"><Save className="h-4 w-4" /> {saving ? 'Saving…' : 'Save changes'}</button>
                </div>
              </div>
            </div>
          )}
        </section>
      </div>
      {dialog}
      {promptDialog}
    </div>
  );
};
