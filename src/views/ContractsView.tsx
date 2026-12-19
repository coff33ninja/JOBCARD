import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Download, Eye, FileText, Plus, RefreshCw, Save, Upload, X } from 'lucide-react';
import { getApiClient } from '../api/factory.ts';
import { Client, Contract, ContractBillingCycle, ContractDocument, ContractDocumentKind, ContractInput, ContractStatus } from '../api/types.ts';
import { parseRandsToCents } from '../domain/money.ts';
import { useConfirmAction } from '../hooks/useConfirmAction.tsx';

const emptyForm = (clientId = ''): ContractInput => ({
  clientId, title: '', status: 'draft', startDate: new Date().toISOString().slice(0, 10),
  endDate: null, billingCycle: 'monthly', billingDay: 1, amountCents: 0, description: '', notes: '',
});
const money = (cents: number) => (cents / 100).toLocaleString('en-ZA', { style: 'currency', currency: 'ZAR' });
const statusLabel: Record<ContractStatus, string> = { draft: 'Draft', active: 'Active', paused: 'Paused', ended: 'Ended', cancelled: 'Cancelled' };

export const ContractsView: React.FC = () => {
  const api = getApiClient();
  const { confirm, dialog } = useConfirmAction();
  const [contracts, setContracts] = useState<Contract[]>([]);
  const [clients, setClients] = useState<Client[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const createIdempotency = useRef<{ key: string; fingerprint: string } | null>(null);
  const [form, setForm] = useState<ContractInput>(emptyForm());
  const [amountText, setAmountText] = useState('0.00');
  const [statusFilter, setStatusFilter] = useState<'all' | ContractStatus>('all');
  const [query, setQuery] = useState('');
  const [editing, setEditing] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [contractDocuments, setContractDocuments] = useState<ContractDocument[]>([]);
  const [documentsLoading, setDocumentsLoading] = useState(false);
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [documentKind, setDocumentKind] = useState<ContractDocumentKind>('signed_contract');
  const [uploading, setUploading] = useState(false);
  const [fileInputKey, setFileInputKey] = useState(0);
  const [preview, setPreview] = useState<{ id: string; url: string; mimeType: string; filename: string } | null>(null);
  const [downloadReady, setDownloadReady] = useState<{ documentId: string; url: string; filename: string } | null>(null);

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
  useEffect(() => {
    if (!selectedId) { setContractDocuments([]); setDocumentsLoading(false); return; }
    let current = true;
    setDocumentsLoading(true);
    api.listContractDocuments(selectedId).then((rows) => { if (current) setContractDocuments(rows); }).catch((err) => {
      if (current) { setContractDocuments([]); setError(err instanceof Error ? err.message : 'Could not load contract documents.'); }
    }).finally(() => { if (current) setDocumentsLoading(false); });
    return () => { current = false; };
  }, [api, selectedId]);
  useEffect(() => () => { if (preview) URL.revokeObjectURL(preview.url); }, [preview]);
  useEffect(() => () => { if (downloadReady) URL.revokeObjectURL(downloadReady.url); }, [downloadReady]);

  const visible = useMemo(() => contracts.filter((item) =>
    (statusFilter === 'all' || item.status === statusFilter) &&
    (!query.trim() || [item.title, item.clientName, item.description].some((value) => value.toLowerCase().includes(query.trim().toLowerCase())))
  ), [contracts, statusFilter, query]);
  const selected = contracts.find((item) => item.id === selectedId);

  const startNew = () => {
    createIdempotency.current = null;
    setSelectedId(''); setForm(emptyForm(clients[0]?.id || '')); setAmountText('0.00'); setSelectedFile(null); setPreview(null);
    setEditing(true); setError(''); setNotice('');
  };
  const selectContract = (item: Contract) => {
    createIdempotency.current = null;
    setSelectedId(item.id); setSelectedFile(null); setPreview(null); setDownloadReady(null);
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
    let createSubmission = submission;
    if (!selectedId) {
      const fingerprint = JSON.stringify(submission);
      if (!createIdempotency.current || createIdempotency.current.fingerprint !== fingerprint) {
        const key = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
          ? crypto.randomUUID()
          : 'contract-' + Date.now() + '-' + Math.random().toString(36).slice(2);
        createIdempotency.current = { key, fingerprint };
      }
      createSubmission = { ...submission, idempotencyKey: createIdempotency.current.key };
    }
    setSaving(true); setError(''); setNotice('');
    try {
      const saved = selectedId ? await api.updateContract(selectedId, submission) : await api.createContract(createSubmission);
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
  const uploadDocument = async () => {
    if (!selectedId || !selectedFile) return;
    setUploading(true); setError(''); setNotice('');
    try {
      await api.uploadContractDocument(selectedId, selectedFile, documentKind);
      const rows = await api.listContractDocuments(selectedId);
      setContractDocuments(rows); setSelectedFile(null); setFileInputKey((key) => key + 1);
      setNotice('Document uploaded and verified.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Document upload failed. Select the file again to retry.'); }
    finally { setUploading(false); }
  };
  const previewDocument = async (document: ContractDocument) => {
    setError('');
    try {
      const blob = await api.getContractDocumentFile(document.id);
      const url = URL.createObjectURL(blob);
      setPreview({ id: document.id, url, mimeType: document.mimeType, filename: document.originalFilename });
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not open this document.'); }
  };
  const downloadDocument = async (document: ContractDocument) => {
    setError('');
    try {
      const blob = await api.getContractDocumentFile(document.id);
      setDownloadReady({ documentId: document.id, url: URL.createObjectURL(blob), filename: document.originalFilename });
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not download this document.'); }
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
            {selected.status !== 'ended' && selected.status !== 'cancelled' && <button type="button" disabled={saving} onClick={async () => { if (await confirm({ title: 'Cancel contract?', message: 'This status change is recorded and cannot be undone.', confirmLabel: 'Cancel contract', isDestructive: true })) void changeStatus('cancelled'); }} className="rounded-md border border-rose-200 px-3 py-2 text-sm font-semibold text-rose-700">Cancel contract</button>}
          </div>
          <section className="mt-6 border-t border-slate-100 pt-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div><h3 className="font-bold text-slate-900">Contract documents</h3><p className="mt-1 text-xs text-slate-500">Signed agreements, addenda and acceptance documents. PDF and image files up to 10 MB.</p></div>
              <span className="rounded-full bg-slate-100 px-2.5 py-1 text-xs font-semibold text-slate-600">{contractDocuments.length} file{contractDocuments.length === 1 ? '' : 's'}</span>
            </div>
            <div className="mt-3 grid min-w-0 gap-2 sm:grid-cols-[minmax(0,1fr)_180px]">
              <label className="block min-w-0 text-xs font-semibold text-slate-600">Choose a document
                <input key={fileInputKey} type="file" accept=".pdf,.png,.jpg,.jpeg,.webp,application/pdf,image/png,image/jpeg,image/webp" onChange={(event) => setSelectedFile(event.target.files?.[0] || null)} className="mt-1 block w-full min-w-0 text-sm font-normal file:mr-3 file:rounded-md file:border-0 file:bg-indigo-50 file:px-3 file:py-2 file:text-xs file:font-semibold file:text-indigo-700"/>
              </label>
              <label className="block text-xs font-semibold text-slate-600">Document type
                <select value={documentKind} onChange={(event) => setDocumentKind(event.target.value as ContractDocumentKind)} className="mt-1 w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal">
                  <option value="signed_contract">Signed contract</option><option value="addendum">Addendum</option><option value="acceptance">Acceptance</option><option value="other">Other</option>
                </select>
              </label>
            </div>
            <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
              <p className="min-w-0 text-xs text-slate-500">{selectedFile ? selectedFile.name + ' · ' + Math.max(1, Math.round(selectedFile.size / 1024)) + ' KB' : 'No file selected'}</p>
              <button type="button" onClick={() => void uploadDocument()} disabled={!selectedFile || uploading} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-3 py-2 text-sm font-semibold text-white disabled:cursor-not-allowed disabled:opacity-50"><Upload className="h-4 w-4"/>{uploading ? 'Uploading…' : 'Upload document'}</button>
            </div>
            {uploading && <p role="status" aria-live="polite" className="mt-2 text-xs font-medium text-indigo-700">Uploading and verifying document. Keep this page open…</p>}
            <div className="mt-4 divide-y divide-slate-100 rounded-md border border-slate-200">
              {documentsLoading ? <p role="status" className="p-4 text-center text-sm text-slate-500">Loading documents…</p> : contractDocuments.length === 0 ? <p className="p-4 text-center text-sm text-slate-500">No documents attached yet.</p> : contractDocuments.map((document) => (
                <div key={document.id} className="flex min-w-0 flex-wrap items-center justify-between gap-3 p-3">
                  <div className="flex min-w-0 items-start gap-2"><FileText className="mt-0.5 h-4 w-4 shrink-0 text-slate-500"/><div className="min-w-0"><p className="break-all text-sm font-semibold text-slate-800">{document.originalFilename}</p><p className="mt-0.5 text-xs capitalize text-slate-500">{document.kind.replace('_', ' ')} · {Math.max(1, Math.round(document.sizeBytes / 1024))} KB · {new Date(document.uploadedAt).toLocaleDateString('en-ZA')}</p></div></div>
                  <div className="flex shrink-0 gap-1">
                    <button type="button" onClick={() => void previewDocument(document)} className="inline-flex items-center gap-1 rounded-md border border-slate-300 px-2 py-1.5 text-xs font-semibold text-slate-700"><Eye className="h-3.5 w-3.5"/> Preview</button>
                    <button type="button" onClick={() => void downloadDocument(document)} className="inline-flex items-center gap-1 rounded-md border border-slate-300 px-2 py-1.5 text-xs font-semibold text-slate-700"><Download className="h-3.5 w-3.5"/> Prepare download</button>
                    {downloadReady?.documentId === document.id && <a href={downloadReady.url} download={downloadReady.filename} className="inline-flex items-center rounded-md bg-indigo-50 px-2 py-1.5 text-xs font-semibold text-indigo-700">Save file</a>}
                  </div>
                </div>
              ))}
            </div>
            {preview && <div className="mt-4 overflow-hidden rounded-md border border-slate-200">
              <div className="flex flex-wrap items-center justify-between gap-2 bg-slate-50 px-3 py-2"><p className="min-w-0 break-all text-sm font-semibold text-slate-700">Preview: {preview.filename}</p><button type="button" onClick={() => setPreview(null)} className="rounded-md border border-slate-300 px-2 py-1 text-xs font-semibold">Close preview</button></div>
              {preview.mimeType.startsWith('image/') ? <img src={preview.url} alt={preview.filename} className="mx-auto max-h-[520px] max-w-full object-contain"/> : <iframe title={'Preview '+preview.filename} src={preview.url} className="h-[520px] w-full bg-slate-100"/>}
            </div>}
          </section>
        </> : <div className="flex min-h-64 flex-col items-center justify-center text-center"><FileText className="h-10 w-10 text-slate-300"/><h2 className="mt-3 font-semibold text-slate-800">No contract selected</h2><p className="mt-1 text-sm text-slate-500">Choose a contract or create a new agreement.</p></div>}
      </section>
    </div>
    {dialog}
  </div>;
};