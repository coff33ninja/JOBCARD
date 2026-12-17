import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { FileText, Plus, RefreshCw, Save, X } from 'lucide-react';
import { getApiClient } from '../api/factory.ts';
import { Client, Contract, ContractBillingCycle, ContractInput, ContractStatus } from '../api/types.ts';
import { parseRandsToCents } from '../domain/money.ts';

const emptyForm = (clientId = ''): ContractInput => ({
  clientId, title: '', status: 'draft', startDate: new Date().toISOString().slice(0, 10),
  endDate: null, billingCycle: 'monthly', billingDay: 1, amountCents: 0, description: '', notes: '',
});
const money = (cents: number) => (cents / 100).toLocaleString('en-ZA', { style: 'currency', currency: 'ZAR' });
const statusLabel: Record<ContractStatus, string> = { draft: 'Draft', active: 'Active', paused: 'Paused', ended: 'Ended', cancelled: 'Cancelled' };

export const ContractsView: React.FC = () => {
  const api = getApiClient();
  const [contracts, setContracts] = useState<Contract[]>([]);
  const [clients, setClients] = useState<Client[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [form, setForm] = useState<ContractInput>(emptyForm());
  const [amountText, setAmountText] = useState('0.00');
  const [statusFilter, setStatusFilter] = useState<'all' | ContractStatus>('all');
  const [query, setQuery] = useState('');
  const [editing, setEditing] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const load = useCallback(async () => {
    setLoading(true); setError('');
    try {
      const [rows, clientRows] = await Promise.all([api.listContracts(), api.listClients()]);
      setContracts(rows); setClients(clientRows);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load contracts.');
    } finally { setLoading(false); }
  }, [api]);
  useEffect(() => { void load(); }, [load]);

  const visible = useMemo(() => contracts.filter((item) =>
    (statusFilter === 'all' || item.status === statusFilter) &&
    (!query.trim() || [item.title, item.clientName, item.description].some((value) => value.toLowerCase().includes(query.trim().toLowerCase())))
  ), [contracts, statusFilter, query]);
  const selected = contracts.find((item) => item.id === selectedId);

  const startNew = () => {
    setSelectedId(''); setForm(emptyForm(clients[0]?.id || '')); setAmountText('0.00');
    setEditing(true); setError(''); setNotice('');
  };
  const selectContract = (item: Contract) => {
    setSelectedId(item.id);
    setForm({ clientId: item.clientId, title: item.title, status: item.status, startDate: item.startDate, endDate: item.endDate, billingCycle: item.billingCycle, billingDay: item.billingDay, amountCents: item.amountCents, description: item.description, notes: item.notes });
    setAmountText((item.amountCents / 100).toFixed(2));
    setEditing(false); setError(''); setNotice('');
  };
  const save = async () => {
    if (!form.clientId || !form.title.trim() || !form.startDate) { setError('Client, contract title and start date are required.'); return; }
    let amountCents: number;
    try { amountCents = parseRandsToCents(amountText); } catch { setError('Enter a valid non-negative contract amount.'); return; }
    if (!Number.isSafeInteger(amountCents) || amountCents < 0) { setError('Enter a valid non-negative contract amount.'); return; }
    const submission: ContractInput = { ...form, amountCents, billingDay: form.billingCycle === 'once_off' ? null : form.billingDay };
    setSaving(true); setError(''); setNotice('');
    try {
      const saved = selectedId ? await api.updateContract(selectedId, submission) : await api.createContract(submission);
      await load(); selectContract(saved); setNotice(selectedId ? 'Contract updated.' : 'Contract created.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not save contract.'); }
    finally { setSaving(false); }
  };
  const changeStatus = async (status: ContractStatus) => {
    if (!selected) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.setContractStatus(selected.id, status);
      await load(); selectContract(updated); setNotice('Contract status updated.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not update contract status.'); }
    finally { setSaving(false); }
  };
  const patch = <K extends keyof ContractInput>(key: K, value: ContractInput[K]) => setForm((current) => ({ ...current, [key]: value }));

  return <div className="mx-auto w-full min-w-0 max-w-7xl overflow-x-hidden px-4 py-8 sm:px-6 lg:px-8">
    <div className="mb-6 flex min-w-0 flex-wrap items-center justify-between gap-3">
      <div className="min-w-0 flex-1"><h1 className="text-2xl font-black text-slate-900">Contracts</h1><p className="mt-1 max-w-full text-sm text-slate-500">Manage client agreements and recurring service terms. Contracts do not automatically generate invoices.</p></div>
      <div className="flex w-full flex-wrap gap-2 sm:w-auto">
        <button type="button" onClick={() => void load()} disabled={loading} className="inline-flex items-center gap-2 rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-semibold"><RefreshCw className="h-4 w-4"/> Refresh</button>
        <button type="button" onClick={startNew} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-3 py-2 text-sm font-semibold text-white"><Plus className="h-4 w-4"/> New contract</button>
      </div>
    </div>
    {error && <div role="alert" className="mb-4 rounded-md border border-rose-200 bg-rose-50 p-3 text-sm text-rose-800">{error}</div>}
    {notice && <div role="status" className="mb-4 rounded-md border border-emerald-200 bg-emerald-50 p-3 text-sm text-emerald-800">{notice}</div>}
    <div className="grid min-w-0 gap-5 lg:grid-cols-[minmax(280px,0.9fr)_minmax(0,1.5fr)]">
      <section className="min-w-0 overflow-hidden rounded-lg border border-slate-200 bg-white p-4 shadow-sm">
        <div className="grid min-w-0 grid-cols-1 gap-2 sm:grid-cols-[minmax(0,1fr)_150px]">
          <input aria-label="Search contracts" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search title or client…" className="w-full min-w-0 max-w-full rounded-md border border-slate-300 px-3 py-2 text-sm"/>
          <select aria-label="Filter contract status" value={statusFilter} onChange={(event) => setStatusFilter(event.target.value as typeof statusFilter)} className="w-full min-w-0 max-w-full rounded-md border border-slate-300 bg-white px-2 py-2 text-sm">
            <option value="all">All statuses</option>{Object.entries(statusLabel).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
          </select>
        </div>
        <div className="mt-3 divide-y divide-slate-100">
          {loading ? <p role="status" className="py-8 text-center text-sm text-slate-500">Loading contracts…</p> :
            visible.length === 0 ? <p className="py-8 text-center text-sm text-slate-500">No contracts match this view.</p> :
            visible.map((item) => <button key={item.id} type="button" onClick={() => selectContract(item)} className={'w-full rounded-md px-3 py-3 text-left hover:bg-slate-50 '+(selectedId === item.id ? 'bg-indigo-50 ring-1 ring-indigo-200' : '')}>
              <div className="flex items-start justify-between gap-2"><span className="font-semibold text-slate-900">{item.title}</span><span className="shrink-0 rounded-full bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slate-600">{statusLabel[item.status]}</span></div>
              <div className="mt-1 text-xs text-slate-500">{item.clientName} · {item.billingCycle.replace('_', ' ')}</div>
              <div className="mt-1 text-sm font-semibold text-slate-700">{money(item.amountCents)}</div>
            </button>)}
        </div>
      </section>
      <section className="min-w-0 rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
        {editing ? <>
          <div className="mb-4 flex items-center justify-between"><h2 className="text-lg font-bold">{selectedId ? 'Edit contract' : 'Create contract'}</h2><button type="button" onClick={() => { setEditing(false); if (!selectedId) setForm(emptyForm()); }} aria-label="Close editor" className="rounded p-1 text-slate-500 hover:bg-slate-100"><X className="h-5 w-5"/></button></div>
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="text-xs font-semibold text-slate-600 sm:col-span-2">Client<select value={form.clientId} disabled={Boolean(selectedId)} onChange={(event) => patch('clientId', event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal"><option value="">Choose client</option>{clients.map((client) => <option key={client.id} value={client.id}>{client.name}</option>)}</select></label>
            <label className="text-xs font-semibold text-slate-600 sm:col-span-2">Contract title<input value={form.title} maxLength={160} onChange={(event) => patch('title', event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"/></label>
            <label className="text-xs font-semibold text-slate-600">Start date<input type="date" value={form.startDate} onChange={(event) => patch('startDate', event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"/></label>
            <label className="text-xs font-semibold text-slate-600">End date (optional)<input type="date" value={form.endDate || ''} min={form.startDate} onChange={(event) => patch('endDate', event.target.value || null)} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"/></label>
            <label className="text-xs font-semibold text-slate-600">Billing cycle<select value={form.billingCycle} onChange={(event) => { const cycle = event.target.value as ContractBillingCycle; patch('billingCycle', cycle); if (cycle === 'once_off') patch('billingDay', null); else if (form.billingDay === null) patch('billingDay', 1); }} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal"><option value="weekly">Weekly</option><option value="monthly">Monthly</option><option value="quarterly">Quarterly</option><option value="annual">Annually</option><option value="once_off">Once-off</option></select></label>
            <label className="text-xs font-semibold text-slate-600">Billing day{form.billingCycle === 'once_off' ? <input disabled value="Not applicable" className="mt-1 w-full rounded-md border border-slate-200 bg-slate-100 px-3 py-2 text-sm font-normal"/> : <input type="number" min="1" max="31" value={form.billingDay ?? 1} onChange={(event) => patch('billingDay', Number(event.target.value))} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"/>}</label>
            <label className="text-xs font-semibold text-slate-600">Amount (R)<input inputMode="decimal" value={amountText} onChange={(event) => { setAmountText(event.target.value); try { patch('amountCents', parseRandsToCents(event.target.value)); } catch { /* keep invalid text visible until corrected */ } }} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"/></label>
            <label className="text-xs font-semibold text-slate-600">Initial status<select value={form.status || 'draft'} disabled={Boolean(selectedId)} onChange={(event) => patch('status', event.target.value as ContractStatus)} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal"><option value="draft">Draft</option><option value="active">Active</option></select></label>
          </div>
          <label className="mt-3 block text-xs font-semibold text-slate-600">Description<textarea rows={3} value={form.description} maxLength={4000} onChange={(event) => patch('description', event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"/></label>
          <label className="mt-3 block text-xs font-semibold text-slate-600">Internal notes<textarea rows={2} value={form.notes} maxLength={4000} onChange={(event) => patch('notes', event.target.value)} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"/></label>
          <div className="mt-5 flex justify-end gap-2"><button type="button" onClick={() => setEditing(false)} disabled={saving} className="rounded-md border border-slate-300 px-3 py-2 text-sm">Cancel</button><button type="button" onClick={() => void save()} disabled={saving || !clients.length} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-sm font-semibold text-white disabled:opacity-50"><Save className="h-4 w-4"/>{saving ? 'Saving…' : 'Save contract'}</button></div>
        </> : selected ? <>
          <div className="flex flex-wrap items-start justify-between gap-3"><div><p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Contract</p><h2 className="mt-1 text-xl font-bold text-slate-900">{selected.title}</h2><p className="mt-1 text-sm text-slate-600">{selected.clientName}</p></div><span className="rounded-full bg-slate-100 px-3 py-1 text-xs font-semibold">{statusLabel[selected.status]}</span></div>
          <div className="mt-5 grid gap-4 sm:grid-cols-2">
            <div><p className="text-xs text-slate-500">Contract value</p><p className="mt-1 text-lg font-bold">{money(selected.amountCents)}</p></div>
            <div><p className="text-xs text-slate-500">Billing</p><p className="mt-1 text-sm font-semibold capitalize">{selected.billingCycle.replace('_', ' ')}{selected.billingDay ? ' · day '+selected.billingDay : ''}</p></div>
            <div><p className="text-xs text-slate-500">Start date</p><p className="mt-1 text-sm">{selected.startDate}</p></div>
            <div><p className="text-xs text-slate-500">End date</p><p className="mt-1 text-sm">{selected.endDate || 'Open-ended'}</p></div>
          </div>
          {selected.description && <div className="mt-5"><h3 className="text-xs font-bold uppercase tracking-wide text-slate-500">Description</h3><p className="mt-2 whitespace-pre-wrap text-sm text-slate-700">{selected.description}</p></div>}
          {selected.notes && <div className="mt-4"><h3 className="text-xs font-bold uppercase tracking-wide text-slate-500">Internal notes</h3><p className="mt-2 whitespace-pre-wrap text-sm text-slate-700">{selected.notes}</p></div>}
          <div className="mt-6 flex flex-wrap gap-2 border-t border-slate-100 pt-4">
            {selected.status !== 'ended' && selected.status !== 'cancelled' && <button type="button" onClick={() => setEditing(true)} className="rounded-md border border-slate-300 px-3 py-2 text-sm font-semibold">Edit details</button>}
            {selected.status === 'draft' && <button type="button" disabled={saving} onClick={() => void changeStatus('active')} className="rounded-md bg-emerald-600 px-3 py-2 text-sm font-semibold text-white">Activate</button>}
            {selected.status === 'active' && <button type="button" disabled={saving} onClick={() => void changeStatus('paused')} className="rounded-md border border-amber-300 px-3 py-2 text-sm font-semibold text-amber-800">Pause</button>}
            {selected.status === 'paused' && <button type="button" disabled={saving} onClick={() => void changeStatus('active')} className="rounded-md bg-emerald-600 px-3 py-2 text-sm font-semibold text-white">Resume</button>}
            {(selected.status === 'active' || selected.status === 'paused') && <button type="button" disabled={saving} onClick={() => void changeStatus('ended')} className="rounded-md border border-slate-300 px-3 py-2 text-sm font-semibold">End contract</button>}
            {selected.status !== 'ended' && selected.status !== 'cancelled' && <button type="button" disabled={saving} onClick={() => { if (window.confirm('Cancel this contract? This status change is recorded and cannot be undone.')) void changeStatus('cancelled'); }} className="rounded-md border border-rose-200 px-3 py-2 text-sm font-semibold text-rose-700">Cancel contract</button>}
          </div>
          <div className="mt-5 rounded-md bg-slate-50 p-3 text-xs text-slate-600"><FileText className="mr-1 inline h-4 w-4"/> Attachments are not enabled in this increment. Contract documents and payment proofs will use the separate secure-upload workflow.</div>
        </> : <div className="flex min-h-64 flex-col items-center justify-center text-center"><FileText className="h-10 w-10 text-slate-300"/><h2 className="mt-3 font-semibold text-slate-800">No contract selected</h2><p className="mt-1 text-sm text-slate-500">Choose a contract or create a new agreement.</p></div>}
      </section>
    </div>
  </div>;
};