import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Archive, Building2, Plus, RefreshCw, Save, ShoppingCart, Truck } from 'lucide-react';
import { PurchasesView } from './PurchasesView.tsx';
import { getApiClient } from '../api/factory.ts';
import { Courier, CourierInput, CourierService, CourierServiceInput, Supplier, SupplierInput } from '../api/types.ts';
import { parseRandsToCents } from '../domain/money.ts';
import { useConfirmAction } from '../hooks/useConfirmAction.tsx';

const emptySupplier = (): SupplierInput => ({
  name: '', contactPerson: '', phone: '', email: '', website: '', accountNumber: '',
  vatNumber: '', address: '', paymentTermsDays: 0, leadTimeDays: 0, notes: '',
});
const emptyCourier = (): CourierInput => ({
  name: '', phone: '', email: '', accountNumber: '', trackingUrl: '', notes: '',
});
const emptyRateCard = (): CourierServiceInput => ({
  name: '', pricingModel: 'flat', baseCents: 0, perKgCents: 0, perKmCents: 0,
  minimumCents: 0, freeOverCents: null, fuelSurchargePercent: 0, zone: '', notes: '',
});

const moneyInput = (value: number | null) => value === null ? '' : (value / 100).toFixed(2);
const moneyValue = (value: string): number | null => value.trim() === '' ? null : parseRandsToCents(value);

export const ProcurementAdminView: React.FC = () => {
  const api = getApiClient();
  const { confirm, dialog } = useConfirmAction();
  const [tab, setTab] = useState<'suppliers' | 'couriers' | 'purchases'>('suppliers');
  const [suppliers, setSuppliers] = useState<Supplier[]>([]);
  const [couriers, setCouriers] = useState<Courier[]>([]);
  const [selectedSupplierId, setSelectedSupplierId] = useState('');
  const [selectedCourierId, setSelectedCourierId] = useState('');
  const [selectedServiceId, setSelectedServiceId] = useState('');
  const [supplierForm, setSupplierForm] = useState<SupplierInput>(emptySupplier());
  const [courierForm, setCourierForm] = useState<CourierInput>(emptyCourier());
  const [rateForm, setRateForm] = useState<CourierServiceInput>(emptyRateCard());
  const [baseRands, setBaseRands] = useState('0.00');
  const [perKgRands, setPerKgRands] = useState('0.00');
  const [perKmRands, setPerKmRands] = useState('0.00');
  const [minimumRands, setMinimumRands] = useState('0.00');
  const [freeOverRands, setFreeOverRands] = useState('');
  const [query, setQuery] = useState('');
  const [showArchived, setShowArchived] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [supplierRows, courierRows] = await Promise.all([
        api.listSuppliers(true),
        api.listCouriers(true),
      ]);
      setSuppliers(supplierRows);
      setCouriers(courierRows);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load supplier and courier records.');
    } finally {
      setLoading(false);
    }
  }, [api]);

  useEffect(() => { void load(); }, [load]);

  const visibleSuppliers = useMemo(() => suppliers.filter((item) =>
    (showArchived || !item.archivedAt) &&
    (!query.trim() || [item.name, item.contactPerson, item.phone, item.email].some((value) => value.toLowerCase().includes(query.trim().toLowerCase())))
  ), [suppliers, showArchived, query]);

  const visibleCouriers = useMemo(() => couriers.filter((item) =>
    (showArchived || !item.archivedAt) &&
    (!query.trim() || [item.name, item.phone, item.email].some((value) => value.toLowerCase().includes(query.trim().toLowerCase())))
  ), [couriers, showArchived, query]);

  const selectedSupplier = suppliers.find((item) => item.id === selectedSupplierId);
  const selectedCourier = couriers.find((item) => item.id === selectedCourierId);
  const selectedService = selectedCourier?.services.find((item) => item.id === selectedServiceId);
  const visibleServices = selectedCourier?.services.filter((item) => showArchived || !item.archivedAt) || [];

  const selectSupplier = (item: Supplier) => {
    setSelectedSupplierId(item.id);
    setSupplierForm({
      name: item.name, contactPerson: item.contactPerson, phone: item.phone, email: item.email,
      website: item.website, accountNumber: item.accountNumber, vatNumber: item.vatNumber,
      address: item.address, paymentTermsDays: item.paymentTermsDays, leadTimeDays: item.leadTimeDays, notes: item.notes,
    });
    setError(''); setNotice('');
  };

  const selectCourier = (item: Courier) => {
    setSelectedCourierId(item.id);
    setCourierForm({ name: item.name, phone: item.phone, email: item.email, accountNumber: item.accountNumber, trackingUrl: item.trackingUrl, notes: item.notes });
    setSelectedServiceId('');
    setRateForm(emptyRateCard());
    setBaseRands('0.00'); setPerKgRands('0.00'); setPerKmRands('0.00'); setMinimumRands('0.00'); setFreeOverRands('');
    setError(''); setNotice('');
  };

  const selectRateCard = (item: CourierService) => {
    setSelectedServiceId(item.id);
    setRateForm({
      name: item.name, pricingModel: item.pricingModel, baseCents: item.baseCents,
      perKgCents: item.perKgCents, perKmCents: item.perKmCents, minimumCents: item.minimumCents,
      freeOverCents: item.freeOverCents, fuelSurchargePercent: item.fuelSurchargePercent, zone: item.zone, notes: item.notes,
    });
    setBaseRands(moneyInput(item.baseCents));
    setPerKgRands(moneyInput(item.perKgCents));
    setPerKmRands(moneyInput(item.perKmCents));
    setMinimumRands(moneyInput(item.minimumCents));
    setFreeOverRands(moneyInput(item.freeOverCents));
    setError(''); setNotice('');
  };

  const resetSupplier = () => { setSelectedSupplierId(''); setSupplierForm(emptySupplier()); setError(''); setNotice(''); };
  const resetCourier = () => { setSelectedCourierId(''); setCourierForm(emptyCourier()); setSelectedServiceId(''); setRateForm(emptyRateCard()); setError(''); setNotice(''); };
  const resetRateCard = () => { setSelectedServiceId(''); setRateForm(emptyRateCard()); setBaseRands('0.00'); setPerKgRands('0.00'); setPerKmRands('0.00'); setMinimumRands('0.00'); setFreeOverRands(''); };

  const saveSupplier = async () => {
    if (!supplierForm.name.trim()) { setError('Supplier name is required.'); return; }
    setSaving(true); setError(''); setNotice('');
    try {
      const saved = selectedSupplierId
        ? await api.updateSupplier(selectedSupplierId, supplierForm)
        : await api.createSupplier(supplierForm);
      await load();
      selectSupplier(saved);
      setNotice(selectedSupplierId ? 'Supplier updated.' : 'Supplier created.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save supplier.');
    } finally { setSaving(false); }
  };

  const toggleSupplierArchived = async () => {
    if (!selectedSupplier) return;
    const archived = !selectedSupplier.archivedAt;
    const approved = await confirm({ title: archived ? 'Archive supplier?' : 'Restore supplier?', message: archived ? 'Existing purchase history remains linked.' : 'Restore this supplier for new purchases?', confirmLabel: archived ? 'Archive supplier' : 'Restore supplier', isDestructive: archived });
    if (!approved) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.setSupplierArchived(selectedSupplier.id, archived);
      await load(); selectSupplier(updated);
      setNotice(archived ? 'Supplier archived. Purchase history was preserved.' : 'Supplier restored.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not change supplier status.'); }
    finally { setSaving(false); }
  };

  const saveCourier = async () => {
    if (!courierForm.name.trim()) { setError('Courier name is required.'); return; }
    setSaving(true); setError(''); setNotice('');
    try {
      const saved = selectedCourierId
        ? await api.updateCourier(selectedCourierId, courierForm)
        : await api.createCourier(courierForm);
      await load(); selectCourier(saved);
      setNotice(selectedCourierId ? 'Courier updated.' : 'Courier created.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not save courier.'); }
    finally { setSaving(false); }
  };

  const toggleCourierArchived = async () => {
    if (!selectedCourier) return;
    const archived = !selectedCourier.archivedAt;
    const approved = await confirm({ title: archived ? 'Archive courier?' : 'Restore courier?', message: archived ? 'Existing rate cards will remain.' : 'Restore this courier?', confirmLabel: archived ? 'Archive courier' : 'Restore courier', isDestructive: archived });
    if (!approved) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.setCourierArchived(selectedCourier.id, archived);
      await load(); selectCourier(updated);
      setNotice(archived ? 'Courier archived.' : 'Courier restored.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not change courier status.'); }
    finally { setSaving(false); }
  };

  const saveRateCard = async () => {
    if (!selectedCourierId) { setError('Save or select a courier first.'); return; }
    if (!rateForm.name.trim()) { setError('Rate-card name is required.'); return; }
    try {
      const baseCents = parseRandsToCents(baseRands);
      const perKgCents = parseRandsToCents(perKgRands);
      const perKmCents = parseRandsToCents(perKmRands);
      const minimumCents = parseRandsToCents(minimumRands);
      const freeOverCents = moneyValue(freeOverRands);
      const input: CourierServiceInput = { ...rateForm, baseCents, perKgCents, perKmCents, minimumCents, freeOverCents };
      setSaving(true); setError(''); setNotice('');
      const saved = selectedServiceId
        ? await api.updateCourierService(selectedServiceId, input)
        : await api.createCourierService(selectedCourierId, input);
      await load();
      const courier = (await api.listCouriers(true)).find((item) => item.id === selectedCourierId);
      if (courier) setCouriers((current) => current.map((item) => item.id === courier.id ? courier : item));
      selectRateCard(saved);
      setNotice(selectedServiceId ? 'Courier rate card updated.' : 'Courier rate card created.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Enter valid non-negative rate values.');
    } finally { setSaving(false); }
  };

  const toggleRateArchived = async () => {
    if (!selectedService) return;
    const archived = !selectedService.archivedAt;
    const approved = await confirm({ title: archived ? 'Archive rate card?' : 'Restore rate card?', message: archived ? 'It will no longer appear in active rate cards.' : 'Restore this rate card?', confirmLabel: archived ? 'Archive rate card' : 'Restore rate card', isDestructive: archived });
    if (!approved) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.setCourierServiceArchived(selectedService.id, archived);
      const courier = (await api.listCouriers(true)).find((item) => item.id === selectedCourierId);
      if (courier) setCouriers((current) => current.map((item) => item.id === courier.id ? courier : item));
      selectRateCard(updated);
      setNotice(archived ? 'Rate card archived.' : 'Rate card restored.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not change rate-card status.'); }
    finally { setSaving(false); }
  };

  const fieldClass = 'w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm text-slate-800 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100';
  const labelClass = 'mb-1 block text-xs font-semibold text-slate-600';

  return (
    <div className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
      <header className="mb-6 flex flex-wrap items-start justify-between gap-4">
        <div className="flex items-start gap-3">
          <div className="rounded-lg bg-indigo-100 p-2 text-indigo-700">{tab === 'purchases' ? <ShoppingCart className="h-6 w-6" /> : <Truck className="h-6 w-6" />}</div>
          <div>
            <h1 className="text-2xl font-bold text-slate-900">{tab === 'purchases' ? 'Purchase management' : 'Suppliers & couriers'}</h1>
            <p className="mt-1 text-sm text-slate-500">{tab === 'purchases' ? 'Manage supplier orders, receipts, courier waybills, landed stock costs and supplier payments.' : 'Manage supplier records, courier companies and their rate cards. Archived records remain linked to historical purchases.'}</p>
          </div>
        </div>
        {tab !== 'purchases' && <button type="button" onClick={() => void load()} disabled={loading || saving} className="inline-flex items-center gap-2 rounded-md border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"><RefreshCw className="h-4 w-4" /> Refresh</button>}
      </header>

      {error && <div role="alert" className="mb-4 rounded-md border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">{error}</div>}
      {notice && <div role="status" className="mb-4 rounded-md border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">{notice}</div>}

      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-lg border border-slate-200 bg-white p-1">
          <button type="button" onClick={() => { setTab('suppliers'); setQuery(''); }} aria-pressed={tab === 'suppliers'} className={`rounded-md px-4 py-2 text-xs font-semibold ${tab === 'suppliers' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'}`}><Building2 className="mr-1 inline h-4 w-4" /> Suppliers</button>
          <button type="button" onClick={() => { setTab('couriers'); setQuery(''); }} aria-pressed={tab === 'couriers'} className={`rounded-md px-4 py-2 text-xs font-semibold ${tab === 'couriers' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'}`}><Truck className="mr-1 inline h-4 w-4" /> Couriers</button>
          <button type="button" onClick={() => { setTab('purchases'); setError(''); setNotice(''); }} aria-pressed={tab === 'purchases'} className={`rounded-md px-4 py-2 text-xs font-semibold ${tab === 'purchases' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'}`}><ShoppingCart className="mr-1 inline h-4 w-4" /> Purchases</button>
        </div>
        {tab !== 'purchases' && <label className="flex items-center gap-2 text-xs text-slate-600"><input type="checkbox" checked={showArchived} onChange={(event) => setShowArchived(event.target.checked)} /> Show archived</label>}
      </div>

      {tab !== 'purchases' && <label className="mb-4 block max-w-md">
        <span className="sr-only">Search {tab}</span>
        <input className={fieldClass} value={query} onChange={(event) => setQuery(event.target.value)} placeholder={tab === 'suppliers' ? 'Search supplier name, contact or phone' : 'Search courier name or contact'} />
      </label>}

      {tab === 'purchases' ? <PurchasesView /> : loading ? <div role="status" className="rounded-lg border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">Loading supplier and courier records…</div> : tab === 'suppliers' ? (
        <div className="grid gap-5 lg:grid-cols-[minmax(260px,0.8fr)_minmax(0,1.5fr)]">
          <section className="overflow-hidden rounded-lg border border-slate-200 bg-white">
            <div className="flex items-center justify-between border-b border-slate-200 p-3"><h2 className="text-sm font-bold">Suppliers</h2><button type="button" onClick={resetSupplier} className="inline-flex items-center gap-1 rounded-md bg-indigo-600 px-2.5 py-1.5 text-xs font-semibold text-white"><Plus className="h-3.5 w-3.5" /> New</button></div>
            <div className="max-h-[65vh] divide-y divide-slate-100 overflow-y-auto">
              {visibleSuppliers.map((item) => <button key={item.id} type="button" onClick={() => selectSupplier(item)} className={`block w-full px-4 py-3 text-left hover:bg-slate-50 ${selectedSupplierId === item.id ? 'bg-indigo-50' : ''}`}><span className="flex items-center justify-between gap-2 text-sm font-semibold text-slate-800">{item.name}{item.archivedAt && <span className="text-[10px] font-medium text-amber-700">Archived</span>}</span><span className="mt-1 block text-xs text-slate-500">{item.contactPerson || item.phone || item.email || 'No contact details'}</span></button>)}
              {visibleSuppliers.length === 0 && <p className="p-5 text-center text-xs text-slate-500">No suppliers found.</p>}
            </div>
          </section>

          <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-6">
            <div className="mb-4 flex items-center justify-between gap-3"><h2 className="text-sm font-bold">{selectedSupplierId ? 'Supplier details' : 'New supplier'}</h2>{selectedSupplier && <button type="button" onClick={() => void toggleSupplierArchived()} disabled={saving} className="inline-flex items-center gap-1 rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-600"><Archive className="h-3.5 w-3.5" />{selectedSupplier.archivedAt ? 'Restore' : 'Archive'}</button>}</div>
            <div className="grid gap-3 sm:grid-cols-2">
              <label><span className={labelClass}>Supplier name *</span><input className={fieldClass} value={supplierForm.name} onChange={(e) => setSupplierForm({ ...supplierForm, name: e.target.value })} /></label>
              <label><span className={labelClass}>Contact person</span><input className={fieldClass} value={supplierForm.contactPerson} onChange={(e) => setSupplierForm({ ...supplierForm, contactPerson: e.target.value })} /></label>
              <label><span className={labelClass}>Phone</span><input className={fieldClass} value={supplierForm.phone} onChange={(e) => setSupplierForm({ ...supplierForm, phone: e.target.value })} /></label>
              <label><span className={labelClass}>Email</span><input type="email" className={fieldClass} value={supplierForm.email} onChange={(e) => setSupplierForm({ ...supplierForm, email: e.target.value })} /></label>
              <label><span className={labelClass}>Website</span><input type="url" className={fieldClass} value={supplierForm.website} onChange={(e) => setSupplierForm({ ...supplierForm, website: e.target.value })} /></label>
              <label><span className={labelClass}>Account reference</span><input className={fieldClass} value={supplierForm.accountNumber} onChange={(e) => setSupplierForm({ ...supplierForm, accountNumber: e.target.value })} /></label>
              <label><span className={labelClass}>VAT number</span><input className={fieldClass} value={supplierForm.vatNumber} onChange={(e) => setSupplierForm({ ...supplierForm, vatNumber: e.target.value })} /></label>
              <label><span className={labelClass}>Payment terms (days)</span><input type="number" min="0" max="365" className={fieldClass} value={supplierForm.paymentTermsDays} onChange={(e) => setSupplierForm({ ...supplierForm, paymentTermsDays: Number(e.target.value) })} /></label>
              <label><span className={labelClass}>Typical lead time (days)</span><input type="number" min="0" max="365" className={fieldClass} value={supplierForm.leadTimeDays} onChange={(e) => setSupplierForm({ ...supplierForm, leadTimeDays: Number(e.target.value) })} /></label>
              <label className="sm:col-span-2"><span className={labelClass}>Address</span><textarea rows={2} className={fieldClass} value={supplierForm.address} onChange={(e) => setSupplierForm({ ...supplierForm, address: e.target.value })} /></label>
              <label className="sm:col-span-2"><span className={labelClass}>Notes</span><textarea rows={3} className={fieldClass} value={supplierForm.notes} onChange={(e) => setSupplierForm({ ...supplierForm, notes: e.target.value })} /></label>
            </div>
            <div className="mt-5 flex justify-end"><button type="button" onClick={() => void saveSupplier()} disabled={saving || !!selectedSupplier?.archivedAt} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"><Save className="h-4 w-4" /> Save supplier</button></div>
          </section>
        </div>
      ) : (
        <div className="grid gap-5 lg:grid-cols-[minmax(250px,0.75fr)_minmax(0,1.6fr)]">
          <section className="overflow-hidden rounded-lg border border-slate-200 bg-white">
            <div className="flex items-center justify-between border-b border-slate-200 p-3"><h2 className="text-sm font-bold">Couriers</h2><button type="button" onClick={resetCourier} className="inline-flex items-center gap-1 rounded-md bg-indigo-600 px-2.5 py-1.5 text-xs font-semibold text-white"><Plus className="h-3.5 w-3.5" /> New</button></div>
            <div className="max-h-[65vh] divide-y divide-slate-100 overflow-y-auto">
              {visibleCouriers.map((item) => <button key={item.id} type="button" onClick={() => selectCourier(item)} className={`block w-full px-4 py-3 text-left hover:bg-slate-50 ${selectedCourierId === item.id ? 'bg-indigo-50' : ''}`}><span className="flex items-center justify-between gap-2 text-sm font-semibold text-slate-800">{item.name}{item.archivedAt && <span className="text-[10px] font-medium text-amber-700">Archived</span>}</span><span className="mt-1 block text-xs text-slate-500">{item.phone || item.email || 'No contact details'}</span></button>)}
              {visibleCouriers.length === 0 && <p className="p-5 text-center text-xs text-slate-500">No couriers found.</p>}
            </div>
          </section>

          <div className="space-y-5">
            <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-6">
              <div className="mb-4 flex items-center justify-between gap-3"><h2 className="text-sm font-bold">{selectedCourierId ? 'Courier details' : 'New courier'}</h2>{selectedCourier && <button type="button" onClick={() => void toggleCourierArchived()} disabled={saving} className="inline-flex items-center gap-1 rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-600"><Archive className="h-3.5 w-3.5" />{selectedCourier.archivedAt ? 'Restore' : 'Archive'}</button>}</div>
              <div className="grid gap-3 sm:grid-cols-2">
                <label><span className={labelClass}>Courier name *</span><input className={fieldClass} value={courierForm.name} onChange={(e) => setCourierForm({ ...courierForm, name: e.target.value })} /></label>
                <label><span className={labelClass}>Phone</span><input className={fieldClass} value={courierForm.phone} onChange={(e) => setCourierForm({ ...courierForm, phone: e.target.value })} /></label>
                <label><span className={labelClass}>Email</span><input type="email" className={fieldClass} value={courierForm.email} onChange={(e) => setCourierForm({ ...courierForm, email: e.target.value })} /></label>
                <label><span className={labelClass}>Account reference</span><input className={fieldClass} value={courierForm.accountNumber} onChange={(e) => setCourierForm({ ...courierForm, accountNumber: e.target.value })} /></label>
                <label className="sm:col-span-2"><span className={labelClass}>Tracking URL template</span><input type="url" className={fieldClass} placeholder="https://tracking.example/{waybill}" value={courierForm.trackingUrl} onChange={(e) => setCourierForm({ ...courierForm, trackingUrl: e.target.value })} /></label>
                <label className="sm:col-span-2"><span className={labelClass}>Notes</span><textarea rows={2} className={fieldClass} value={courierForm.notes} onChange={(e) => setCourierForm({ ...courierForm, notes: e.target.value })} /></label>
              </div>
              <div className="mt-5 flex justify-end"><button type="button" onClick={() => void saveCourier()} disabled={saving || !!selectedCourier?.archivedAt} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"><Save className="h-4 w-4" /> Save courier</button></div>
            </section>

            {selectedCourier && (
              <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-6">
                <div className="mb-4 flex flex-wrap items-center justify-between gap-3"><div><h2 className="text-sm font-bold">Service rate cards</h2><p className="mt-1 text-xs text-slate-500">Indicative carrier pricing. Actual shipment charges must be recorded separately.</p></div><button type="button" onClick={resetRateCard} disabled={!!selectedCourier.archivedAt} className="inline-flex items-center gap-1 rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-700 disabled:opacity-50"><Plus className="h-3.5 w-3.5" /> New rate card</button></div>
                <div className="mb-4 flex flex-wrap gap-2">{visibleServices.map((item) => <button key={item.id} type="button" onClick={() => selectRateCard(item)} className={`rounded-md border px-3 py-2 text-xs font-semibold ${selectedServiceId === item.id ? 'border-indigo-300 bg-indigo-50 text-indigo-800' : 'border-slate-200 text-slate-700'}`}>{item.name}{item.archivedAt ? ' (archived)' : ''}</button>)}{visibleServices.length === 0 && <p className="text-xs text-slate-500">No rate cards yet.</p>}</div>
                <div className="grid gap-3 sm:grid-cols-2">
                  <label><span className={labelClass}>Service name *</span><input className={fieldClass} value={rateForm.name} onChange={(e) => setRateForm({ ...rateForm, name: e.target.value })} /></label>
                  <label><span className={labelClass}>Pricing model</span><select className={fieldClass} value={rateForm.pricingModel} onChange={(e) => setRateForm({ ...rateForm, pricingModel: e.target.value as CourierServiceInput['pricingModel'] })}><option value="flat">Flat fee</option><option value="per_kg">Per kilogram</option><option value="per_km">Per kilometre</option><option value="zone">Zone-based</option><option value="percent_value">Percentage of value</option><option value="manual">Manual quote</option></select></label>
                  <label><span className={labelClass}>Base charge (R)</span><input inputMode="decimal" className={fieldClass} value={baseRands} onChange={(e) => setBaseRands(e.target.value)} /></label>
                  <label><span className={labelClass}>Per kg (R)</span><input inputMode="decimal" className={fieldClass} value={perKgRands} onChange={(e) => setPerKgRands(e.target.value)} /></label>
                  <label><span className={labelClass}>Per km (R)</span><input inputMode="decimal" className={fieldClass} value={perKmRands} onChange={(e) => setPerKmRands(e.target.value)} /></label>
                  <label><span className={labelClass}>Minimum charge (R)</span><input inputMode="decimal" className={fieldClass} value={minimumRands} onChange={(e) => setMinimumRands(e.target.value)} /></label>
                  <label><span className={labelClass}>Free delivery above (R, optional)</span><input inputMode="decimal" className={fieldClass} value={freeOverRands} onChange={(e) => setFreeOverRands(e.target.value)} /></label>
                  <label><span className={labelClass}>Fuel surcharge (%)</span><input type="number" min="0" max="100" step="0.01" className={fieldClass} value={rateForm.fuelSurchargePercent} onChange={(e) => setRateForm({ ...rateForm, fuelSurchargePercent: Number(e.target.value) })} /></label>
                  <label><span className={labelClass}>Zone</span><input className={fieldClass} value={rateForm.zone} onChange={(e) => setRateForm({ ...rateForm, zone: e.target.value })} /></label>
                  <label className="sm:col-span-2"><span className={labelClass}>Notes</span><textarea rows={2} className={fieldClass} value={rateForm.notes} onChange={(e) => setRateForm({ ...rateForm, notes: e.target.value })} /></label>
                </div>
                <div className="mt-4 flex flex-wrap justify-end gap-2">
                  {selectedService && <button type="button" onClick={() => void toggleRateArchived()} disabled={saving || !!selectedCourier.archivedAt} className="inline-flex items-center gap-1 rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-600"><Archive className="h-3.5 w-3.5" />{selectedService.archivedAt ? 'Restore rate card' : 'Archive rate card'}</button>}
                  <button type="button" onClick={() => void saveRateCard()} disabled={saving || !!selectedCourier.archivedAt || !!selectedService?.archivedAt} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"><Save className="h-4 w-4" /> Save rate card</button>
                </div>
              </section>
            )}
          </div>
        </div>
      )}
      {dialog}
    </div>
  );
};
