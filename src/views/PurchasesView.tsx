import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AlertCircle, CheckCircle2, ClipboardList, ExternalLink, PackageCheck, Plus, RefreshCw, Save, Truck } from 'lucide-react';
import { getApiClient } from '../api/factory.ts';
import {
  Courier, Purchase, PurchaseInput, PurchaseLineInput, PurchaseReceipt, PurchaseShipment,
  PurchaseShipmentInput, PurchaseShipmentParcelInput, PurchaseShipmentStatus, Supplier, SupplierInvoice, SupplierInvoiceInput, SupplierPaymentInput, SupplierPaymentReversalInput, SupplierCreditNoteInput, SupplierPaymentMethod, SupplierInvoiceDocument, SupplierPaymentProof, SupplierInvoiceReconciliation, SupplierInvoiceReconciliationLineInput, SupplierPaymentBatch, SupplierPaymentBatchInput, StockItem, SupplierReturn, SupplierReturnStatus, SupplierReturnInput, SupplierReturnDispatch, SupplierReturnDispatchInput, SupplierReturnDispatchStatus, SupplierReturnDispatchProofType,
} from '../api/types.ts';
import { formatCents, parseRandsToCents } from '../domain/money.ts';
import { getTodayISO } from '../domain/dates.ts';
import { useConfirmAction } from '../hooks/useConfirmAction.tsx';
import { usePromptForm } from '../hooks/usePromptForm.tsx';
import { downloadBlob } from '../utils/download.ts';

const keyFor = (prefix: string) => `${prefix}-${crypto.randomUUID()}`;
const emptyLine = (): PurchaseLineInput => ({ description: '', quantity: 1, unitCostCents: 0, markupPercent: 8, weightGrams: 0, notes: '' });
const emptyPurchase = (): PurchaseInput => ({
  supplierId: '', supplierInvoiceNumber: '', orderDate: getTodayISO(), expectedDate: null,
  notes: '', lines: [emptyLine()],
});
const emptyShipment = (): PurchaseShipmentInput => ({
  receiptId: '', courierId: '', courierServiceId: null, waybill: '', shippedAt: getTodayISO(),
  expectedAt: null, chargeCents: 0, allocationBasis: 'value', notes: '',
});
const field = 'w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm text-slate-800 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100';
const label = 'mb-1 block text-xs font-semibold text-slate-600';

function StatusPill({ status }: { status: string }) {
  const styles: Record<string, string> = {
    draft: 'bg-slate-100 text-slate-700', ordered: 'bg-blue-50 text-blue-700',
    partially_received: 'bg-amber-50 text-amber-800', received: 'bg-emerald-50 text-emerald-700',
    cancelled: 'bg-rose-50 text-rose-700', booked: 'bg-slate-100 text-slate-700',
    in_transit: 'bg-blue-50 text-blue-700', delivered: 'bg-emerald-50 text-emerald-700',
    exception: 'bg-amber-50 text-amber-800', unpaid: 'bg-amber-50 text-amber-800',
    partially_paid: 'bg-blue-50 text-blue-700', paid: 'bg-emerald-50 text-emerald-700', voided: 'bg-rose-50 text-rose-700',
    requested: 'bg-amber-50 text-amber-800', approved: 'bg-blue-50 text-blue-700', dispatched: 'bg-indigo-50 text-indigo-700',
    accepted: 'bg-emerald-50 text-emerald-700', credited: 'bg-emerald-50 text-emerald-700', rejected: 'bg-rose-50 text-rose-700',
  };
  return <span className={`inline-flex rounded-full px-2.5 py-1 text-[10px] font-bold uppercase tracking-wide ${styles[status] || 'bg-slate-100 text-slate-700'}`}>{status.replaceAll('_', ' ')}</span>;
}

function dateTime(value: string) {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? value : parsed.toLocaleString();
}

function addDays(date: string, days: number) {
  const parsed = new Date(date + 'T12:00:00');
  parsed.setDate(parsed.getDate() + Math.max(0, days));
  return parsed.toISOString().slice(0, 10);
}

function saveBlob(blob: Blob, filename: string) {
  downloadBlob(blob, filename);
}

export const PurchasesView: React.FC = () => {
  const api = getApiClient();
  const { confirm, dialog } = useConfirmAction();
  const { prompt: promptForm, dialog: promptDialog } = usePromptForm();
  const [purchases, setPurchases] = useState<Purchase[]>([]);
  const [suppliers, setSuppliers] = useState<Supplier[]>([]);
  const [couriers, setCouriers] = useState<Courier[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [selected, setSelected] = useState<Purchase | null>(null);
  const [receipts, setReceipts] = useState<PurchaseReceipt[]>([]);
  const [shipments, setShipments] = useState<PurchaseShipment[]>([]);
  const [supplierInvoices, setSupplierInvoices] = useState<SupplierInvoice[]>([]);
  const [supplierWideInvoices, setSupplierWideInvoices] = useState<SupplierInvoice[]>([]);
  const [supplierPaymentBatches, setSupplierPaymentBatches] = useState<SupplierPaymentBatch[]>([]);
  const [stockItems, setStockItems] = useState<StockItem[]>([]);
  const [supplierReturns, setSupplierReturns] = useState<SupplierReturn[]>([]);
  const [returnDispatches,setReturnDispatches]=useState<SupplierReturnDispatch[]>([]);
  const [returnDispatchDrafts,setReturnDispatchDrafts]=useState<Record<string,SupplierReturnDispatchInput>>({});
  const [returnDispatchKeys,setReturnDispatchKeys]=useState<Record<string,{fingerprint:string;key:string}>>({});
  const [returnInvoices, setReturnInvoices] = useState<SupplierInvoice[]>([]);
  const [returnForm, setReturnForm] = useState<SupplierReturnInput>({ stockItemId: '', supplierInvoiceId: '', quantity: 1, reason: '' });
  const [returnKey, setReturnKey] = useState(() => keyFor('supplier-return'));
  const [returnStatusNote, setReturnStatusNote] = useState('Supplier confirmed return status.');
  const [returnCreditDrafts, setReturnCreditDrafts] = useState<Record<string, { creditNoteId: string; amount: string }>>({});
  const [showBatchPayment, setShowBatchPayment] = useState(false);
  const [batchPaymentForm, setBatchPaymentForm] = useState<Omit<SupplierPaymentBatchInput, 'allocations'>>({ date: getTodayISO(), method: 'EFT', reference: '', notes: '' });
  const [batchPaymentAmounts, setBatchPaymentAmounts] = useState<Record<string, string>>({});
  const [batchPaymentKey, setBatchPaymentKey] = useState(() => keyFor('supplier-payment-batch'));
  const [invoiceReconciliations, setInvoiceReconciliations] = useState<Record<string, SupplierInvoiceReconciliation>>({});
  const [reconcilingInvoiceId, setReconcilingInvoiceId] = useState('');
  const [reconciliationLines, setReconciliationLines] = useState<SupplierInvoiceReconciliationLineInput[]>([]);
  const [invoiceDocuments, setInvoiceDocuments] = useState<Record<string, SupplierInvoiceDocument[]>>({});
  const [paymentProofs, setPaymentProofs] = useState<Record<string, SupplierPaymentProof[]>>({});
  const [invoiceForm, setInvoiceForm] = useState<SupplierInvoiceInput>({ invoiceNumber: '', invoiceDate: getTodayISO(), dueDate: addDays(getTodayISO(), 30), subtotalCents: 0, taxCents: 0, notes: '' });
  const [invoiceKey, setInvoiceKey] = useState(() => keyFor('supplier-invoice'));
  const [paymentForm, setPaymentForm] = useState<SupplierPaymentInput>({ date: getTodayISO(), amountCents: 0, method: 'EFT', reference: '', notes: '' });
  const [paymentAmount, setPaymentAmount] = useState('0.00');
  const [paymentKey, setPaymentKey] = useState(() => keyFor('supplier-payment'));
  const [reversalKeys, setReversalKeys] = useState<Record<string, { fingerprint: string; key: string }>>({});
  const [creditNoteKeys, setCreditNoteKeys] = useState<Record<string, { fingerprint: string; key: string }>>({});
  const [payingInvoiceId, setPayingInvoiceId] = useState('');
  const paymentAmountInputRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (payingInvoiceId) paymentAmountInputRef.current?.focus();
  }, [payingInvoiceId]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState('all');
  const [supplierFilter, setSupplierFilter] = useState('all');
  const [showCreate, setShowCreate] = useState(false);
  const [createForm, setCreateForm] = useState<PurchaseInput>(emptyPurchase());
  const [createKey, setCreateKey] = useState(() => keyFor('purchase'));
  const [headerForm, setHeaderForm] = useState({ supplierInvoiceNumber: '', expectedDate: '', notes: '' });
  const [lineForm, setLineForm] = useState<PurchaseLineInput>(emptyLine());
  const [editingLineId, setEditingLineId] = useState('');
  const purchaseLineAttemptRef = useRef<{ fingerprint: string; key: string } | null>(null);
  const [receiveQuantities, setReceiveQuantities] = useState<Record<string, string>>({});
  const [receiveKey, setReceiveKey] = useState(() => keyFor('receipt'));
  const [shipmentForm, setShipmentForm] = useState<PurchaseShipmentInput>(emptyShipment());
  const [shipmentCharge, setShipmentCharge] = useState('0.00');
  const [shipmentLineQuantities, setShipmentLineQuantities] = useState<Record<string, string>>({});
  const [shipmentKey, setShipmentKey] = useState(() => keyFor('shipment'));
  const [addingParcelShipmentId, setAddingParcelShipmentId] = useState('');
  const [parcelForm, setParcelForm] = useState<PurchaseShipmentParcelInput>({ courierId: '', courierServiceId: null, waybill: '', shippedAt: getTodayISO(), expectedAt: null, chargeCents: 0, allocationBasis: 'value', notes: '', lines: [] });
  const [parcelCharge, setParcelCharge] = useState('0.00');
  const [parcelLineQuantities, setParcelLineQuantities] = useState<Record<string, string>>({});
  const [parcelKey, setParcelKey] = useState(() => keyFor('shipment-parcel'));

  const loadDetails = useCallback(async (purchase: Purchase | null) => {
    if (!purchase) {
      setSelected(null); setSelectedId(''); setReceipts([]); setShipments([]); setSupplierInvoices([]); setSupplierWideInvoices([]); setSupplierPaymentBatches([]); setShowBatchPayment(false); setBatchPaymentAmounts({}); setBatchPaymentForm({ date: getTodayISO(), method: 'EFT', reference: '', notes: '' }); setBatchPaymentKey(keyFor('supplier-payment-batch')); setInvoiceReconciliations({}); setReconcilingInvoiceId(''); setReconciliationLines([]); setInvoiceDocuments({}); setPaymentProofs({});
      return;
    }
    setSelected(purchase); setSelectedId(purchase.id);
    setHeaderForm({
      supplierInvoiceNumber: purchase.supplierInvoiceNumber,
      expectedDate: purchase.expectedDate || '',
      notes: purchase.notes,
    });
    const [receiptRows, shipmentRows, invoiceRows, supplierInvoiceRows, paymentBatchRows] = await Promise.all([
      api.listPurchaseReceipts(purchase.id),
      api.listPurchaseShipments(purchase.id),
      api.listPurchaseSupplierInvoices(purchase.id),
      api.listSupplierInvoices(purchase.supplierId),
      api.listSupplierPaymentBatches(purchase.supplierId),
    ]);
    setReceipts(receiptRows);
    setShipments(shipmentRows);
    setSupplierInvoices(invoiceRows);
    setSupplierWideInvoices(supplierInvoiceRows);
    setSupplierPaymentBatches(paymentBatchRows);
    setShowBatchPayment(false);
    setBatchPaymentAmounts({});
    const reconciliationEntries = await Promise.all(invoiceRows.map(async (invoice) => {
      try { return [invoice.id, await api.getSupplierInvoiceReconciliation(invoice.id)] as const; }
      catch (err) { if (err instanceof Error && /404|not found/i.test(err.message)) return null; throw err; }
    }));
    setInvoiceReconciliations(Object.fromEntries(reconciliationEntries.filter((entry): entry is NonNullable<typeof entry> => entry !== null)));
    setReconcilingInvoiceId('');
    setReconciliationLines([]);
    const documentEntries = await Promise.all(invoiceRows.map(async (invoice) => [invoice.id, await api.listSupplierInvoiceDocuments(invoice.id)] as const));
    const proofEntries = await Promise.all(invoiceRows.flatMap((invoice) => invoice.payments.map(async (payment) => [payment.id, await api.listSupplierPaymentProofs(invoice.id, payment.id)] as const)));
    setInvoiceDocuments(Object.fromEntries(documentEntries));
    setPaymentProofs(Object.fromEntries(proofEntries));
    const supplier = suppliers.find((item) => item.id === purchase.supplierId);
    const invoiceDate = getTodayISO();
    setInvoiceForm({ invoiceNumber: '', invoiceDate, dueDate: addDays(invoiceDate, supplier?.paymentTermsDays ?? 30), subtotalCents: purchase.totalCents, taxCents: 0, notes: '' });
    setInvoiceKey(keyFor('supplier-invoice'));
    setPayingInvoiceId('');
    setPaymentForm({ date: invoiceDate, amountCents: 0, method: 'EFT', reference: '', notes: '' });
    setPaymentAmount('0.00');
    setPaymentKey(keyFor('supplier-payment'));
    setBatchPaymentForm({ date: invoiceDate, method: 'EFT', reference: '', notes: '' });
    setBatchPaymentKey(keyFor('supplier-payment-batch'));
    setReceiveQuantities(Object.fromEntries(purchase.lines.map((line) => [line.id, String(Math.max(0, line.quantityOrdered - line.quantityReceived))])));
    setReceiveKey(keyFor('receipt'));
    const nextReceipt = receiptRows.find((receipt) => !shipmentRows.some((shipment) => shipment.receiptId === receipt.id));
    setShipmentForm((current) => ({ ...emptyShipment(), courierId: couriers.find((courier) => !courier.archivedAt)?.id || '', receiptId: nextReceipt?.id || '' }));
    setShipmentLineQuantities(Object.fromEntries((nextReceipt?.lines || []).map((line) => [line.id, String(line.quantity)])));
    setShipmentCharge('0.00');
    setShipmentKey(keyFor('shipment'));
    setAddingParcelShipmentId('');
  }, [api, couriers, suppliers]);

  const load = useCallback(async (preferredId = selectedId) => {
    setLoading(true); setError('');
    try {
      const [purchaseRows, supplierRows, courierRows, stockRows, returnRows, returnDispatchRows] = await Promise.all([
        api.listPurchases(), api.listSuppliers(), api.listCouriers(), api.listStockItems(), api.listSupplierReturns(), api.listSupplierReturnDispatches(),
      ]);
      const invoiceRows = (await Promise.all(supplierRows.map((supplier) => api.listSupplierInvoices(supplier.id)))).flat();
      setPurchases(purchaseRows); setSuppliers(supplierRows); setCouriers(courierRows);
      setStockItems(stockRows); setSupplierReturns(returnRows); setReturnDispatches(returnDispatchRows); setReturnInvoices(invoiceRows);
      setReturnForm((current) => ({ ...current, stockItemId: stockRows.some((item) => item.id === current.stockItemId && item.source === 'purchase' && item.supplierId && item.quantityAvailable > 0) ? current.stockItemId : stockRows.find((item) => item.source === 'purchase' && item.supplierId && item.quantityAvailable > 0)?.id || '' }));
      const next = purchaseRows.find((purchase) => purchase.id === preferredId) || purchaseRows[0] || null;
      await loadDetails(next);
      if (next) {
        const supplier = supplierRows.find((item) => item.id === next.supplierId);
        const invoiceDate = getTodayISO();
        setInvoiceForm({ invoiceNumber: '', invoiceDate, dueDate: addDays(invoiceDate, supplier?.paymentTermsDays ?? 30), subtotalCents: next.totalCents, taxCents: 0, notes: '' });
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load purchase records.');
    } finally { setLoading(false); }
  }, [api, selectedId, loadDetails]);

  useEffect(() => { void load(''); }, []); // initial load only

  const visiblePurchases = useMemo(() => purchases.filter((purchase) =>
    (statusFilter === 'all' || purchase.status === statusFilter) &&
    (supplierFilter === 'all' || purchase.supplierId === supplierFilter) &&
    (!query.trim() || [purchase.reference, purchase.supplierName, purchase.supplierInvoiceNumber].some((value) => value.toLowerCase().includes(query.trim().toLowerCase())))
  ), [purchases, statusFilter, supplierFilter, query]);

  const activeCouriers = couriers.filter((courier) => !courier.archivedAt);
  const selectedSupplier = suppliers.find((supplier) => supplier.id === selected?.supplierId);
  const invoiceable = !!selected && ['ordered', 'partially_received', 'received'].includes(selected.status);
  const selectedCourier = activeCouriers.find((courier) => courier.id === shipmentForm.courierId);
  const activeServices = selectedCourier?.services.filter((service) => !service.archivedAt) || [];
  const unshippedReceipts = receipts.filter((receipt) => !shipments.some((shipment) => shipment.receiptId === receipt.id));
  const outstandingLines = (selected?.lines || []).filter((line) => line.quantityOrdered > line.quantityReceived);

  const refresh = async () => { await load(selectedId); setNotice('Purchase and supplier return records refreshed.'); };

  const saveSupplierReturn = async () => {
    if (!returnForm.stockItemId || !returnForm.reason.trim() || returnForm.quantity < 1) { setError('Choose stock, enter a positive quantity and provide a return reason.'); return; }
    setSaving(true); setError('');
    try {
      await api.createSupplierReturn({ ...returnForm, supplierInvoiceId: returnForm.supplierInvoiceId || undefined }, returnKey);
      const [rows, items] = await Promise.all([api.listSupplierReturns(), api.listStockItems()]);
      setSupplierReturns(rows); setStockItems(items); setReturnKey(keyFor('supplier-return'));
      setReturnForm((current) => ({ ...current, stockItemId: items.some((item) => item.id === current.stockItemId && item.quantityAvailable > 0) ? current.stockItemId : items.find((item) => item.source === 'purchase' && item.supplierId && item.quantityAvailable > 0)?.id || '', quantity: 1, reason: '' }));
      setNotice('Supplier return created. Quantity is now reserved and unavailable for client allocation.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not create supplier return.'); }
    finally { setSaving(false); }
  };

  const updateSupplierReturn = async (item: SupplierReturn, status: SupplierReturnStatus) => {
    if (!returnStatusNote.trim()) { setError('Enter a note for the supplier return history.'); return; }
    setSaving(true); setError('');
    try {
      await api.setSupplierReturnStatus(item.id, status, returnStatusNote.trim());
      const [rows, items] = await Promise.all([api.listSupplierReturns(), api.listStockItems()]);
      setSupplierReturns(rows); setStockItems(items); setNotice('Return ' + item.id + ' moved to ' + status.replaceAll('_', ' ') + '.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not update supplier return.'); }
    finally { setSaving(false); }
  };

  const saveReturnDispatch = async (item:SupplierReturn) => {
    const draft=returnDispatchDrafts[item.id]||{courierId:activeCouriers[0]?.id||'',waybill:'',expectedDeliveryAt:'',notes:''};
    if(!draft.courierId||!draft.waybill.trim()){setError('Choose a courier and enter its waybill before booking this return.');return;}
    let expectedDeliveryAt:string|undefined;
    if(draft.expectedDeliveryAt){const parsed=new Date(draft.expectedDeliveryAt);if(Number.isNaN(parsed.getTime())){setError('Enter a valid expected delivery date and time.');return;}expectedDeliveryAt=parsed.toISOString();}
    const input={...draft,waybill:draft.waybill.trim(),expectedDeliveryAt};
    const fingerprint=JSON.stringify(input);
    const previous=returnDispatchKeys[item.id];
    const key=previous?.fingerprint===fingerprint?previous.key:keyFor('supplier-return-dispatch');
    if(previous?.fingerprint!==fingerprint)setReturnDispatchKeys((current)=>({...current,[item.id]:{fingerprint,key}}));
    setSaving(true);setError('');setNotice('');
    try{
      const dispatch=await api.createSupplierReturnDispatch(item.id,input,key);
      setReturnDispatchKeys((current)=>{const next={...current};delete next[item.id];return next;});
      const [rows,dispatchRows]=await Promise.all([api.listSupplierReturns(),api.listSupplierReturnDispatches()]);
      setSupplierReturns(rows);setReturnDispatches(dispatchRows);
      setNotice(`Courier booking ${dispatch.waybill} recorded. Stock remains reserved until collection.`);
    }catch(err){setError(err instanceof Error?err.message:'Could not book courier dispatch.');}
    finally{setSaving(false);}
  };

  const updateReturnDispatchStatus = async (dispatch:SupplierReturnDispatch,status:SupplierReturnDispatchStatus) => {
    if(!returnStatusNote.trim()){setError('Enter a note for the courier status event.');return;}
    setSaving(true);setError('');
    try{
      await api.setSupplierReturnDispatchStatus(dispatch.id,status,returnStatusNote.trim());
      const [rows,dispatchRows,items]=await Promise.all([api.listSupplierReturns(),api.listSupplierReturnDispatches(),api.listStockItems()]);
      setSupplierReturns(rows);setReturnDispatches(dispatchRows);setStockItems(items);
      setNotice(`Courier ${dispatch.waybill} updated to ${status.replaceAll('_',' ')}.`);
    }catch(err){setError(err instanceof Error?err.message:'Could not update courier dispatch.');}
    finally{setSaving(false);}
  };

  const uploadReturnDispatchProof = async (dispatch:SupplierReturnDispatch,proofType:SupplierReturnDispatchProofType,file:File) => {
    setSaving(true);setError('');
    try{
      const proof=await api.uploadSupplierReturnDispatchProof(dispatch.id,proofType,file);
      setReturnDispatches(await api.listSupplierReturnDispatches());
      setNotice(`${proofType==='dispatch'?'Courier handover':'Supplier receipt'} proof saved: ${proof.originalFilename}.`);
    }catch(err){setError(err instanceof Error?err.message:'Could not upload courier proof.');}
    finally{setSaving(false);}
  };

  const downloadReturnDispatchProof = async (proofId:string,filename:string) => {
    try{const blob=await api.downloadSupplierReturnDispatchProof(proofId);saveBlob(blob,filename);}
    catch(err){setError(err instanceof Error?err.message:'Could not download courier proof.');}
  };

  const linkReturnCredit = async (item: SupplierReturn) => {
    const draft = returnCreditDrafts[item.id];
    if (!draft?.creditNoteId || parseRandsToCents(draft.amount) <= 0) { setError('Choose a supplier credit note and enter the credited amount.'); return; }
    setSaving(true); setError('');
    try {
      await api.linkSupplierReturnCreditNote(item.id, { creditNoteId: draft.creditNoteId, amountCents: parseRandsToCents(draft.amount) });
      setSupplierReturns(await api.listSupplierReturns());
      setNotice('Supplier credit note linked to return ' + item.id + '.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not link supplier credit note.'); }
    finally { setSaving(false); }
  };

  const updateCreateForm = (patch: Partial<PurchaseInput>) => {
    setCreateForm((current) => ({ ...current, ...patch }));
    setCreateKey(keyFor('purchase'));
  };
  const updateCreateLine = (index: number, patch: Partial<PurchaseLineInput>) => {
    setCreateForm((current) => ({ ...current, lines: current.lines.map((line, i) => i === index ? { ...line, ...patch } : line) }));
    setCreateKey(keyFor('purchase'));
  };

  const saveNewPurchase = async () => {
    if (!createForm.supplierId) { setError('Choose a supplier before creating the purchase.'); return; }
    if (!createForm.lines.length || createForm.lines.some((line) => !line.description.trim() || line.quantity < 1 || line.unitCostCents <= 0 || (line.weightGrams ?? 0) < 0 || (line.weightGrams ?? 0) > 1000000000 || ![8, 9, 10].includes(line.markupPercent))) {
      setError('Complete every purchase line with a description, quantity, unit cost and 8–10% markup.'); return;
    }
    setSaving(true); setError(''); setNotice('');
    try {
      const created = await api.createPurchase(createForm, createKey);
      setShowCreate(false); setCreateForm(emptyPurchase()); setCreateKey(keyFor('purchase'));
      await load(created.id);
      setNotice(`Purchase ${created.reference} created as a draft.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not create purchase.'); }
    finally { setSaving(false); }
  };

  const saveHeader = async () => {
    if (!selected) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.updatePurchase(selected.id, {
        supplierInvoiceNumber: headerForm.supplierInvoiceNumber,
        expectedDate: headerForm.expectedDate || null,
        notes: headerForm.notes,
      });
      setPurchases((current) => current.map((item) => item.id === updated.id ? updated : item));
      await loadDetails(updated);
      setNotice('Purchase details saved.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not update purchase.'); }
    finally { setSaving(false); }
  };

  const changePurchaseStatus = async (status: 'ordered' | 'cancelled') => {
    if (!selected) return;
    const prompt = status === 'ordered'
      ? 'Place this purchase order? Its lines become locked after ordering.'
      : 'Cancel this purchase? Any stock already received will remain in inventory.';
    const approved = await confirm({ title: status === 'ordered' ? 'Place purchase order?' : 'Cancel purchase?', message: prompt, confirmLabel: status === 'ordered' ? 'Place order' : 'Cancel purchase', isDestructive: status === 'cancelled' });
    if (!approved) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.setPurchaseStatus(selected.id, status);
      setPurchases((current) => current.map((item) => item.id === updated.id ? updated : item));
      await loadDetails(updated);
      setNotice(status === 'ordered' ? 'Purchase order placed.' : 'Purchase cancelled. Received stock was preserved.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not change purchase status.'); }
    finally { setSaving(false); }
  };

  const saveLine = async () => {
    if (!selected) return;
    setSaving(true); setError(''); setNotice('');
    try {
      let updated: Purchase;
      if (editingLineId) {
        updated = await api.updatePurchaseLine(selected.id, editingLineId, lineForm);
      } else {
        const fingerprint = JSON.stringify({ purchaseId: selected.id, input: lineForm });
        if (!purchaseLineAttemptRef.current || purchaseLineAttemptRef.current.fingerprint !== fingerprint) {
          purchaseLineAttemptRef.current = { fingerprint, key: keyFor('purchase-line') };
        }
        updated = await api.addPurchaseLine(selected.id, lineForm, purchaseLineAttemptRef.current.key);
        purchaseLineAttemptRef.current = null;
      }
      setPurchases((current) => current.map((item) => item.id === updated.id ? updated : item));
      setEditingLineId(''); setLineForm(emptyLine());
      await loadDetails(updated);
      setNotice(editingLineId ? 'Purchase line updated.' : 'Purchase line added.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not save purchase line.'); }
    finally { setSaving(false); }
  };

  const editLine = (line: Purchase['lines'][number]) => {
    setEditingLineId(line.id);
    setLineForm({ description: line.description, quantity: line.quantityOrdered, unitCostCents: line.unitCostCents, markupPercent: line.markupPercent, weightGrams: line.weightGrams, notes: line.notes });
  };

  const deleteLine = async (lineId: string) => {
    if (!selected) return;
    const approved = await confirm({ title: 'Remove purchase line?', message: 'Remove this line from the draft purchase?', confirmLabel: 'Remove line', isDestructive: true });
    if (!approved) return;
    setSaving(true); setError('');
    try {
      const updated = await api.deletePurchaseLine(selected.id, lineId);
      setPurchases((current) => current.map((item) => item.id === updated.id ? updated : item));
      await loadDetails(updated);
      setNotice('Purchase line removed.');
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not remove purchase line.'); }
    finally { setSaving(false); }
  };

  const receiveStock = async () => {
    if (!selected) return;
    const lines = selected.lines.map((line) => ({ lineId: line.id, quantity: Number(receiveQuantities[line.id] || 0) })).filter((line) => line.quantity > 0);
    if (!lines.length || lines.some((line) => !Number.isInteger(line.quantity))) { setError('Enter at least one whole-unit quantity to receive.'); return; }
    setSaving(true); setError(''); setNotice('');
    try {
      const result = await api.receivePurchase(selected.id, { lines }, receiveKey);
      setPurchases((current) => current.map((item) => item.id === result.purchase.id ? result.purchase : item));
      await loadDetails(result.purchase);
      setNotice(`Receipt posted. ${result.items.length} stock item record(s) added to inventory.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not receive purchase stock.'); }
    finally { setSaving(false); }
  };

  const updateShipmentForm = (patch: Partial<PurchaseShipmentInput>) => {
    setShipmentForm((current) => ({ ...current, ...patch }));
    if (patch.receiptId) {
      const receipt = receipts.find((item) => item.id === patch.receiptId);
      setShipmentLineQuantities(Object.fromEntries((receipt?.lines || []).map((line) => [line.id, String(line.quantity)])));
    }
    setShipmentKey(keyFor('shipment'));
  };

  const beginAddParcel = (shipment: PurchaseShipment) => {
    const receipt = receipts.find((item) => item.id === shipment.receiptId);
    if (!receipt) { setError('The shipment receipt could not be loaded.'); return; }
    const assigned = new Map<string, number>();
    for (const parcel of shipment.parcels.filter((item) => item.status !== 'cancelled')) {
      for (const line of parcel.lines) assigned.set(line.receiptLineId, (assigned.get(line.receiptLineId) || 0) + line.quantity);
    }
    setAddingParcelShipmentId(shipment.id);
    setParcelForm({ courierId: activeCouriers[0]?.id || '', courierServiceId: null, waybill: '', shippedAt: getTodayISO(), expectedAt: null, chargeCents: 0, allocationBasis: 'value', notes: '', lines: [] });
    setParcelCharge('0.00');
    setParcelLineQuantities(Object.fromEntries(receipt.lines.map((line) => [line.id, String(Math.max(0, line.quantity - (assigned.get(line.id) || 0)))])));
    setParcelKey(keyFor('shipment-parcel'));
    setError('');
  };

  const saveParcel = async (shipment: PurchaseShipment) => {
    const receipt = receipts.find((item) => item.id === shipment.receiptId);
    if (!receipt || !parcelForm.courierId || !parcelForm.waybill.trim()) { setError('Choose a courier and enter this parcel’s waybill.'); return; }
    const normalizedCharge = parcelCharge.trim().replace(/^R\s*/i, '');
    if (!/^(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d{1,2})?$/.test(normalizedCharge)) { setError('Enter a valid parcel freight charge in rand.'); return; }
    const lines = receipt.lines.map((line) => ({ receiptLineId: line.id, quantity: Number(parcelLineQuantities[line.id] || 0) })).filter((line) => line.quantity > 0);
    if (!lines.length || lines.some((line) => !Number.isInteger(line.quantity))) { setError('Enter at least one whole-unit quantity for this parcel.'); return; }
    setSaving(true); setError(''); setNotice('');
    try {
      const created = await api.createPurchaseShipmentParcel(shipment.id, { ...parcelForm, chargeCents: parseRandsToCents(normalizedCharge), lines }, parcelKey);
      setAddingParcelShipmentId('');
      await loadDetails(selected);
      setNotice(`Parcel ${created.waybill} recorded with ${created.lines.reduce((sum, line) => sum + line.quantity, 0)} unit(s).`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not record parcel.'); }
    finally { setSaving(false); }
  };

  const changeParcelStatus = async (shipment: PurchaseShipment, parcelId: string, status: PurchaseShipmentStatus) => {
    const action = status === 'delivered' ? 'Mark this parcel delivered and post its freight to the included stock quantities?' : `Change this parcel status to ${status.replaceAll('_', ' ')}?`;
    const approved = await confirm({ title: status === 'delivered' ? 'Mark parcel delivered?' : 'Update parcel status?', message: action, confirmLabel: status === 'delivered' ? 'Mark delivered' : 'Update status' });
    if (!approved) return;
    setSaving(true); setError(''); setNotice('');
    try {
      await api.setPurchaseShipmentParcelStatus(shipment.id, parcelId, status, status === 'delivered' ? 'Marked delivered in JobCard' : '');
      await loadDetails(selected);
      setNotice(status === 'delivered' ? 'Parcel delivered. Its freight was allocated to the included stock.' : `Parcel marked ${status.replaceAll('_', ' ')}.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not update parcel status.'); }
    finally { setSaving(false); }
  };

  const createShipment = async () => {
    if (!selected) return;
    if (!shipmentForm.receiptId || !shipmentForm.courierId || !shipmentForm.waybill.trim()) {
      setError('Choose a receipt and courier, then enter the waybill.'); return;
    }
    const normalizedCharge = shipmentCharge.trim().replace(/^R\s*/i, '');
    if (!/^(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d{1,2})?$/.test(normalizedCharge)) {
      setError('Enter a valid courier charge in rand, for example 125.50.');
      return;
    }
    const chargeCents = parseRandsToCents(normalizedCharge);
    const receipt = receipts.find((item) => item.id === shipmentForm.receiptId);
    const lines = (receipt?.lines || []).map((line) => ({ receiptLineId: line.id, quantity: Number(shipmentLineQuantities[line.id] || 0) })).filter((line) => line.quantity > 0);
    if (!lines.length || lines.some((line) => !Number.isInteger(line.quantity))) { setError('Choose at least one whole-unit quantity for the first parcel.'); return; }
    setSaving(true); setError(''); setNotice('');
    try {
      const created = await api.createPurchaseShipment(selected.id, { ...shipmentForm, chargeCents, lines }, shipmentKey);
      setShipmentForm(emptyShipment()); setShipmentCharge('0.00'); setShipmentKey(keyFor('shipment'));
      await loadDetails(selected);
      setNotice(`Shipment ${created.waybill} recorded. Freight will be posted when it is marked delivered.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not record shipment.'); }
    finally { setSaving(false); }
  };

  const updateInvoiceForm = (patch: Partial<SupplierInvoiceInput>) => {
    setInvoiceForm((current) => ({ ...current, ...patch }));
    setInvoiceKey(keyFor('supplier-invoice'));
  };

  const createSupplierInvoice = async () => {
    if (!selected) return;
    if (!invoiceForm.invoiceNumber.trim()) { setError('Enter the supplier invoice number.'); return; }
    if (!invoiceForm.invoiceDate || !invoiceForm.dueDate || invoiceForm.dueDate < invoiceForm.invoiceDate) {
      setError('Check the supplier invoice and due dates.'); return;
    }
    if (invoiceForm.subtotalCents < 0 || invoiceForm.taxCents < 0 || invoiceForm.subtotalCents + invoiceForm.taxCents <= 0) {
      setError('The supplier invoice total must be greater than zero.'); return;
    }
    setSaving(true); setError(''); setNotice('');
    try {
      const created = await api.createSupplierInvoice(selected.id, invoiceForm, invoiceKey);
      await loadDetails(selected);
      setNotice(`Supplier invoice ${created.invoiceNumber} recorded. Outstanding balance: ${formatCents(created.balanceCents)}.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not record supplier invoice.'); }
    finally { setSaving(false); }
  };

  const startInvoiceReconciliation = (invoice: SupplierInvoice) => {
    if (!selected) return;
    setReconcilingInvoiceId(invoice.id);
    setReconciliationLines(selected.lines.map((line) => ({
      purchaseLineId: line.id, description: line.description, quantity: 0, subtotalCents: 0, taxCents: 0,
    })));
    setError('');
  };

  const updateReconciliationLine = (index: number, patch: Partial<SupplierInvoiceReconciliationLineInput>) => {
    setReconciliationLines((current) => current.map((line, i) => i === index ? { ...line, ...patch } : line));
  };

  const saveInvoiceReconciliation = async (invoice: SupplierInvoice) => {
    const lines = reconciliationLines.filter((line) => line.quantity > 0);
    if (!lines.length) { setError('Add at least one billed purchase-order line.'); return; }
    const subtotal = lines.reduce((sum, line) => sum + line.subtotalCents, 0);
    const tax = lines.reduce((sum, line) => sum + line.taxCents, 0);
    if (subtotal !== invoice.subtotalCents || tax !== invoice.taxCents) {
      setError(`Line totals must match the invoice exactly. Current: ${formatCents(subtotal)} subtotal and ${formatCents(tax)} VAT.`);
      return;
    }
    setSaving(true); setError(''); setNotice('');
    try {
      const value = await api.reconcileSupplierInvoice(invoice.id, { lines });
      setInvoiceReconciliations((current) => ({ ...current, [invoice.id]: value }));
      setReconcilingInvoiceId('');
      setReconciliationLines([]);
      setNotice(`Invoice ${invoice.invoiceNumber} reconciled against ${value.lines.length} purchase-order line(s).`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not reconcile supplier invoice lines.'); }
    finally { setSaving(false); }
  };

  const startSupplierPayment = (invoice: SupplierInvoice) => {
    setShowBatchPayment(false);
    setPayingInvoiceId(invoice.id);
    setPaymentForm({ date: getTodayISO(), amountCents: invoice.balanceCents, method: 'EFT', reference: '', notes: '' });
    setPaymentAmount((invoice.balanceCents / 100).toFixed(2));
    setPaymentKey(keyFor('supplier-payment'));
  };

  const updatePaymentForm = (patch: Partial<SupplierPaymentInput>) => {
    setPaymentForm((current) => ({ ...current, ...patch }));
    setPaymentKey(keyFor('supplier-payment'));
  };

  const startBatchPayment = async () => {
    if (!selected) return;
    setPayingInvoiceId('');
    setSaving(true); setError('');
    try {
      const invoices = await api.listSupplierInvoices(selected.supplierId);
      const open = invoices.filter((invoice) => invoice.balanceCents > 0 && (invoice.status === 'unpaid' || invoice.status === 'partially_paid'));
      setSupplierWideInvoices(invoices);
      if (open.length < 2) { setError('This supplier needs at least two outstanding invoices for a combined payment.'); return; }
      setBatchPaymentAmounts(Object.fromEntries(open.map((invoice) => [invoice.id, '0.00'])));
      setBatchPaymentForm({ date: getTodayISO(), method: 'EFT', reference: '', notes: '' });
      setBatchPaymentKey(keyFor('supplier-payment-batch'));
      setShowBatchPayment(true);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not load this supplier’s outstanding invoices.'); }
    finally { setSaving(false); }
  };

  const updateBatchPaymentForm = (patch: Partial<Omit<SupplierPaymentBatchInput, 'allocations'>>) => {
    setBatchPaymentForm((current) => ({ ...current, ...patch }));
    setBatchPaymentKey(keyFor('supplier-payment-batch'));
  };

  const updateBatchPaymentAmount = (invoiceId: string, amount: string) => {
    setBatchPaymentAmounts((current) => ({ ...current, [invoiceId]: amount }));
    setBatchPaymentKey(keyFor('supplier-payment-batch'));
  };

  const saveBatchPayment = async () => {
    if (!selected) return;
    const allocations: SupplierPaymentBatchInput['allocations'] = [];
    for (const invoice of supplierWideInvoices) {
      const raw = (batchPaymentAmounts[invoice.id] || '0').trim().replace(/^R\s*/i, '');
      if (!raw) continue;
      if (!/^(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d{1,2})?$/.test(raw)) { setError(`Enter a valid amount for invoice ${invoice.invoiceNumber}.`); return; }
      const amountCents = parseRandsToCents(raw);
      if (amountCents === 0) continue;
      if (!Number.isSafeInteger(amountCents) || amountCents < 0 || amountCents > invoice.balanceCents) { setError(`Allocation to ${invoice.invoiceNumber} must be positive and no greater than its outstanding balance.`); return; }
      allocations.push({ supplierInvoiceId: invoice.id, amountCents });
    }
    if (allocations.length < 2) { setError('Allocate the transfer to at least two outstanding invoices.'); return; }
    const total = allocations.reduce((sum, allocation) => sum + allocation.amountCents, 0);
    if (!Number.isSafeInteger(total) || total <= 0) { setError('The combined payment total is invalid.'); return; }
    setSaving(true); setError(''); setNotice('');
    try {
      const input: SupplierPaymentBatchInput = { ...batchPaymentForm, allocations };
      const batch = await api.createSupplierPaymentBatch(selected.supplierId, input, batchPaymentKey);
      await loadDetails(selected);
      setNotice(`Supplier remittance ${batch.reference || batch.id.slice(-8)} recorded: ${formatCents(batch.totalAmountCents)} across ${batch.allocations.length} invoices.`);
      setBatchPaymentKey(keyFor('supplier-payment-batch'));
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not record the supplier remittance.'); }
    finally { setSaving(false); }
  };

  const recordSupplierPayment = async (invoice: SupplierInvoice) => {
    const normalizedAmount = paymentAmount.trim().replace(/^R\s*/i, '');
    if (!/^(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d{1,2})?$/.test(normalizedAmount)) {
      setError('Enter a valid supplier payment amount in rand.'); return;
    }
    const amountCents = parseRandsToCents(normalizedAmount);
    if (amountCents <= 0 || amountCents > invoice.balanceCents) {
      setError('Payment must be greater than zero and cannot exceed the outstanding balance.'); return;
    }
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.addSupplierPayment(invoice.id, { ...paymentForm, amountCents }, paymentKey);
      await loadDetails(selected);
      setNotice(`Payment recorded. Remaining supplier balance: ${formatCents(updated.balanceCents)}.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not record supplier payment.'); }
    finally { setSaving(false); }
  };



  const createSupplierCreditNote = async (invoice: SupplierInvoice) => {
    if (invoice.balanceCents <= 0 || invoice.status === 'voided') return;
    const values = await promptForm({ title: 'Record supplier credit note', message: `Enter the credit note details for invoice ${invoice.invoiceNumber}. The total cannot exceed the outstanding balance of ${formatCents(invoice.balanceCents)}.`, submitLabel: 'Continue', fields: [{ label: 'Supplier credit note number', required: true, maxLength: 100 }, { label: 'Credit note subtotal (R)', initialValue: '0.00', required: true, inputMode: 'decimal' }, { label: 'Credit note VAT amount (R)', initialValue: '0.00', required: true, inputMode: 'decimal' }, { label: 'Reason', required: true, type: 'textarea', maxLength: 1000 }] });
    if (!values) return;
    const [creditNoteNumber, subtotalText, taxText, reason] = values;
    const normalizedNumber = creditNoteNumber.trim();
    if (!normalizedNumber || normalizedNumber.length > 100) { setError('A credit note number of 1 to 100 characters is required.'); return; }
    let subtotalCents: number;
    let taxCents: number;
    try {
      subtotalCents = parseRandsToCents(subtotalText.trim().replace(/^R\s*/i, ''));
      taxCents = parseRandsToCents(taxText.trim().replace(/^R\s*/i, ''));
    } catch { setError('Enter valid subtotal and VAT amounts in rand.'); return; }
    if (!Number.isSafeInteger(subtotalCents) || !Number.isSafeInteger(taxCents) || subtotalCents < 0 || taxCents < 0 || subtotalCents + taxCents <= 0) {
      setError('Enter valid non-negative subtotal and VAT amounts with a positive total.');
      return;
    }
    const totalCents = subtotalCents + taxCents;
    if (totalCents > invoice.balanceCents) { setError(`Credit note total ${formatCents(totalCents)} exceeds the outstanding balance of ${formatCents(invoice.balanceCents)}.`); return; }
    const normalizedReason = reason.trim();
    if (!normalizedReason || normalizedReason.length > 1000) { setError('A credit note reason of 1 to 1000 characters is required.'); return; }
    const input: SupplierCreditNoteInput = { creditNoteNumber: normalizedNumber, creditDate: getTodayISO(), subtotalCents, taxCents, reason: normalizedReason };
    const fingerprint = JSON.stringify({ invoiceId: invoice.id, input });
    const previous = creditNoteKeys[invoice.id];
    const idempotencyKey = previous?.fingerprint === fingerprint ? previous.key : keyFor('supplier-credit-note');
    setCreditNoteKeys((current) => ({ ...current, [invoice.id]: { fingerprint, key: idempotencyKey } }));
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.createSupplierCreditNote(invoice.id, input, idempotencyKey);
      await loadDetails(selected);
      setCreditNoteKeys((current) => { const next = { ...current }; delete next[invoice.id]; return next; });
      setNotice(`Supplier credit note recorded. Remaining balance: ${formatCents(updated.balanceCents)}.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not record supplier credit note.'); }
    finally { setSaving(false); }
  };

  const reverseSupplierPayment = async (invoice: SupplierInvoice, payment: SupplierInvoice['payments'][number]) => {
    const remaining = payment.amountCents - payment.reversedCents;
    if (remaining <= 0) return;
    const values = await promptForm({ title: 'Reverse supplier payment', message: `Enter the amount and reason. Maximum reversible amount: ${formatCents(remaining)}.`, submitLabel: 'Continue', fields: [{ label: 'Amount to reverse (R)', initialValue: (remaining / 100).toFixed(2), required: true, inputMode: 'decimal' }, { label: 'Reason for reversal', required: true, type: 'textarea', maxLength: 1000 }] });
    if (!values) return;
    const [amountText, reason] = values;
    let amountCents: number;
    try { amountCents = parseRandsToCents(amountText.trim().replace(/^R\s*/i, '')); }
    catch { setError(`Enter a valid amount between R0.01 and ${formatCents(remaining)}.`); return; }
    if (!Number.isSafeInteger(amountCents) || amountCents <= 0 || amountCents > remaining) {
      setError(`Enter a valid amount between R0.01 and ${formatCents(remaining)}.`);
      return;
    }
    const normalizedReason = reason.trim();
    if (!normalizedReason || normalizedReason.length > 1000) { setError('A reversal reason of 1 to 1000 characters is required.'); return; }
    const input: SupplierPaymentReversalInput = { date: getTodayISO(), amountCents, reason: normalizedReason };
    const fingerprint = JSON.stringify({ invoiceId: invoice.id, paymentId: payment.id, input });
    const previous = reversalKeys[payment.id];
    const idempotencyKey = previous?.fingerprint === fingerprint ? previous.key : keyFor('supplier-payment-reversal');
    setReversalKeys((current) => ({ ...current, [payment.id]: { fingerprint, key: idempotencyKey } }));
    setSaving(true); setError(''); setNotice('');
    try {
      const updated = await api.reverseSupplierPayment(invoice.id, payment.id, input, idempotencyKey);
      await loadDetails(selected);
      setReversalKeys((current) => { const next = { ...current }; delete next[payment.id]; return next; });
      setNotice(`Payment reversal recorded. Remaining supplier balance: ${formatCents(updated.balanceCents)}.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not reverse supplier payment.'); }
    finally { setSaving(false); }
  };

  const voidSupplierInvoice = async (invoice: SupplierInvoice) => {
    const values = await promptForm({ title: 'Void supplier invoice', message: `Explain why supplier invoice ${invoice.invoiceNumber} is being voided.`, submitLabel: 'Void invoice', fields: [{ label: 'Reason for voiding', required: true, type: 'textarea', maxLength: 1000 }] });
    if (!values) return;
    const reason = values[0].trim();
    if (!reason || reason.length > 1000) { setError('A void reason of 1 to 1000 characters is required.'); return; }
    setSaving(true); setError(''); setNotice('');
    try {
      await api.voidSupplierInvoice(invoice.id, reason);
      await loadDetails(selected);
      setNotice(`Supplier invoice ${invoice.invoiceNumber} voided.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not void supplier invoice.'); }
    finally { setSaving(false); }
  };


  const uploadInvoiceFile = async (invoice: SupplierInvoice, file?: File) => {
    if (!file) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const uploaded = await api.uploadSupplierInvoiceDocument(invoice.id, file);
      await loadDetails(selected);
      setNotice(`Invoice document ${uploaded.originalFilename} attached.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not upload supplier invoice document.'); }
    finally { setSaving(false); }
  };

  const uploadPaymentProofFile = async (invoice: SupplierInvoice, paymentId: string, file?: File) => {
    if (!file) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const uploaded = await api.uploadSupplierPaymentProof(invoice.id, paymentId, file);
      await loadDetails(selected);
      setNotice(`Payment proof ${uploaded.originalFilename} attached.`);
    } catch (err) { setError(err instanceof Error ? err.message : 'Could not upload supplier payment proof.'); }
    finally { setSaving(false); }
  };

  const downloadInvoiceFile = async (doc: SupplierInvoiceDocument) => {
    try { saveBlob(await api.downloadSupplierInvoiceDocument(doc.id), doc.originalFilename); }
    catch (err) { setError(err instanceof Error ? err.message : 'Could not download supplier invoice document.'); }
  };

  const downloadPaymentProofFile = async (proof: SupplierPaymentProof) => {
    try { saveBlob(await api.downloadSupplierPaymentProof(proof.id), proof.originalFilename); }
    catch (err) { setError(err instanceof Error ? err.message : 'Could not download supplier payment proof.'); }
  };

  return (
    <div className="mx-auto max-w-7xl px-4 py-6 sm:px-6 lg:px-8">
      <header className="mb-5 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold text-slate-900">Purchase orders</h2>
          <p className="mt-1 text-sm text-slate-500">Create supplier orders, receive stock, track courier waybills, record supplier invoices and payments, and post landed freight costs.</p>
        </div>
        <div className="flex gap-2">
          <button type="button" onClick={() => void refresh()} disabled={loading || saving} className="inline-flex items-center gap-2 rounded-md border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-700 disabled:opacity-50"><RefreshCw className="h-4 w-4" /> Refresh</button>
          <button type="button" onClick={() => { setShowCreate((value) => !value); setError(''); }} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white hover:bg-indigo-700"><Plus className="h-4 w-4" /> New purchase</button>
        </div>
      </header>

      {error && <div role="alert" className="mb-4 flex items-start gap-2 rounded-md border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700"><AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />{error}</div>}
      {notice && <div role="status" className="mb-4 rounded-md border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">{notice}</div>}

      {showCreate && (
        <section className="mb-5 rounded-lg border border-indigo-200 bg-white p-4 shadow-sm sm:p-5">
          <div className="mb-4 flex items-center justify-between"><h3 className="text-sm font-bold">New supplier purchase</h3><button type="button" onClick={() => setShowCreate(false)} className="text-xs font-semibold text-slate-500 hover:text-slate-800">Close</button></div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <label><span className={label}>Supplier *</span><select className={field} value={createForm.supplierId} onChange={(event) => updateCreateForm({ supplierId: event.target.value })}><option value="">Select supplier…</option>{suppliers.map((supplier) => <option key={supplier.id} value={supplier.id}>{supplier.name}</option>)}</select></label>
            <label><span className={label}>Order date *</span><input type="date" className={field} value={createForm.orderDate} onChange={(event) => updateCreateForm({ orderDate: event.target.value })} /></label>
            <label><span className={label}>Expected date</span><input type="date" className={field} min={createForm.orderDate} value={createForm.expectedDate || ''} onChange={(event) => updateCreateForm({ expectedDate: event.target.value || null })} /></label>
            <label><span className={label}>Supplier reference (optional)</span><input className={field} value={createForm.supplierInvoiceNumber} onChange={(event) => updateCreateForm({ supplierInvoiceNumber: event.target.value })} /></label>
            <label className="sm:col-span-2 lg:col-span-4"><span className={label}>Notes</span><textarea rows={2} className={field} value={createForm.notes} onChange={(event) => updateCreateForm({ notes: event.target.value })} /></label>
          </div>
          <div className="mt-4 overflow-x-auto">
            <table className="w-full min-w-[720px] text-left text-xs">
              <thead className="border-b border-slate-200 text-slate-500"><tr><th className="py-2 pr-2">Description</th><th className="py-2 pr-2">Qty</th><th className="py-2 pr-2">Unit cost (R)</th><th className="py-2 pr-2">Weight (g)</th><th className="py-2 pr-2">Markup</th><th className="py-2 pr-2">Line total</th><th /></tr></thead>
              <tbody>{createForm.lines.map((line, index) => <tr key={index} className="border-b border-slate-100">
                <td className="py-2 pr-2"><input aria-label={`Description for purchase line ${index + 1}`} className={field} value={line.description} onChange={(event) => updateCreateLine(index, { description: event.target.value })} placeholder="Stock item description" /></td>
                <td className="py-2 pr-2"><input aria-label={`Quantity for purchase line ${index + 1}`} type="number" min="1" step="1" className={field} value={line.quantity} onChange={(event) => updateCreateLine(index, { quantity: Number(event.target.value) })} /></td>
                <td className="py-2 pr-2"><input aria-label={`Unit cost in rand for purchase line ${index + 1}`} inputMode="decimal" className={field} value={(line.unitCostCents / 100).toFixed(2)} onChange={(event) => updateCreateLine(index, { unitCostCents: parseRandsToCents(event.target.value) })} /></td>
                <td className="py-2 pr-2"><input aria-label={`Weight in grams for purchase line ${index + 1}`} type="number" min="0" step="1" className={field} value={line.weightGrams ?? 0} onChange={(event) => updateCreateLine(index, { weightGrams: Math.max(0, Number.parseInt(event.target.value, 10) || 0) })} /></td>
                <td className="py-2 pr-2"><select aria-label={`Markup for purchase line ${index + 1}`} className={field} value={line.markupPercent} onChange={(event) => updateCreateLine(index, { markupPercent: Number(event.target.value) })}><option value={8}>8%</option><option value={9}>9%</option><option value={10}>10%</option></select></td>
                <td className="whitespace-nowrap py-2 pr-2 font-semibold">{formatCents(line.quantity * line.unitCostCents)}</td>
                <td className="py-2 text-right"><button type="button" disabled={createForm.lines.length <= 1} onClick={() => { updateCreateForm({ lines: createForm.lines.filter((_, i) => i !== index) }); }} className="text-rose-600 disabled:opacity-30">Remove</button></td>
              </tr>)}</tbody>
            </table>
          </div>
          <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
            <button type="button" onClick={() => updateCreateForm({ lines: [...createForm.lines, emptyLine()] })} className="inline-flex items-center gap-1 rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-700"><Plus className="h-3.5 w-3.5" /> Add line</button>
            <div className="flex items-center gap-4"><span className="text-xs text-slate-500">Purchase total</span><strong className="text-lg">{formatCents(createForm.lines.reduce((sum, line) => sum + line.quantity * line.unitCostCents, 0))}</strong><button type="button" onClick={() => void saveNewPurchase()} disabled={saving || !suppliers.length} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white disabled:opacity-50"><Save className="h-4 w-4" /> Create draft</button></div>
          </div>
        </section>
      )}

      <section className="mb-5 rounded-lg border border-slate-200 bg-white p-4 shadow-sm sm:p-5">
        <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div><h3 className="text-sm font-bold text-slate-900">Supplier returns & stock reservations</h3><p className="mt-1 text-xs text-slate-500">Reserve unallocated purchased stock, dispatch it to the supplier, record the supplier's decision and reconcile the credit note.</p></div>
          <span className="text-[10px] font-semibold text-slate-500">{supplierReturns.length} return record(s)</span>
        </div>
        <div className="grid gap-3 rounded-md border border-slate-200 bg-slate-50 p-3 sm:grid-cols-2 lg:grid-cols-5">
          <label className="lg:col-span-2"><span className={label}>Purchased stock item *</span><select className={field} value={returnForm.stockItemId} onChange={(event) => { setReturnForm((current) => ({ ...current, stockItemId: event.target.value, supplierInvoiceId: '' })); setReturnKey(keyFor('supplier-return')); }}><option value="">Select stock…</option>{stockItems.filter((item) => item.source === 'purchase' && item.supplierId && item.quantityAvailable > 0).map((item) => <option key={item.id} value={item.id}>{item.description} · {item.supplier} · {item.quantityAvailable} available</option>)}</select></label>
          <label><span className={label}>Quantity *</span><input type="number" min="1" max={stockItems.find((item) => item.id === returnForm.stockItemId)?.quantityAvailable || 1} step="1" className={field} value={returnForm.quantity} onChange={(event) => { setReturnForm((current) => ({ ...current, quantity: Math.max(1, Number.parseInt(event.target.value, 10) || 1) })); setReturnKey(keyFor('supplier-return')); }} /></label>
          <label className="lg:col-span-2"><span className={label}>Related supplier invoice (optional)</span><select className={field} value={returnForm.supplierInvoiceId || ''} onChange={(event) => { setReturnForm((current) => ({ ...current, supplierInvoiceId: event.target.value })); setReturnKey(keyFor('supplier-return')); }}><option value="">Link later using supplier credit note</option>{returnInvoices.filter((invoice) => invoice.supplierId === stockItems.find((item) => item.id === returnForm.stockItemId)?.supplierId && invoice.status !== 'voided').map((invoice) => <option key={invoice.id} value={invoice.id}>{invoice.invoiceNumber} · {formatCents(invoice.balanceCents)} outstanding</option>)}</select></label>
          <label className="sm:col-span-2 lg:col-span-4"><span className={label}>Return reason *</span><input className={field} maxLength={1000} value={returnForm.reason} onChange={(event) => { setReturnForm((current) => ({ ...current, reason: event.target.value })); setReturnKey(keyFor('supplier-return')); }} placeholder="Wrong model, defective on arrival, excess stock…" /></label>
          <div className="flex items-end"><button type="button" onClick={() => void saveSupplierReturn()} disabled={saving || !stockItems.some((item) => item.source === 'purchase' && item.supplierId && item.quantityAvailable > 0)} className="w-full rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">Create & reserve return</button></div>
        </div>
        <div className="mt-3 grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)] sm:items-center">
          <p className="text-[10px] text-slate-500">Every transition requires a note and is retained in the return history.</p>
          <label><span className={label}>Status / dispatch note</span><input className={field} value={returnStatusNote} onChange={(event) => setReturnStatusNote(event.target.value)} maxLength={1000} /></label>
        </div>
        <div className="mt-4 space-y-3">
          {supplierReturns.length === 0 ? <p className="rounded-md bg-slate-50 px-3 py-5 text-center text-xs text-slate-500">No supplier returns recorded.</p> : supplierReturns.map((item) => {
            const dispatch=returnDispatches.find((row)=>row.supplierReturnId===item.id);
            const dispatchDraft=returnDispatchDrafts[item.id]||{courierId:activeCouriers[0]?.id||'',courierServiceId:'',waybill:'',expectedDeliveryAt:'',notes:''};
            const dispatchCourier=activeCouriers.find((courier)=>courier.id===dispatchDraft.courierId);
            const dispatchServices=dispatchCourier?.services.filter((service)=>!service.archivedAt)||[];
            const creditOptions = returnInvoices.filter((invoice) => invoice.supplierId === item.supplierId && (!item.supplierInvoiceId || invoice.id === item.supplierInvoiceId)).flatMap((invoice) => invoice.creditNotes.map((credit) => ({ credit, invoice })));
            const draft = returnCreditDrafts[item.id] || { creditNoteId: '', amount: (item.expectedCreditCents / 100).toFixed(2) };
            return <article key={item.id} className="rounded-md border border-slate-200 p-3">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div><div className="flex flex-wrap items-center gap-2"><strong className="text-sm text-slate-900">{item.stockItemDescription}</strong><StatusPill status={item.status} /></div><p className="mt-1 text-xs text-slate-600">{item.supplierName} · {item.quantity} unit(s) · Expected credit {formatCents(item.expectedCreditCents)}</p><p className="mt-1 text-[10px] text-slate-500">{item.reason}</p></div>
                <span className="text-[10px] text-slate-500">{item.createdAt.slice(0, 10)}</span>
              </div>
              {item.creditNoteNumber && <p className="mt-2 rounded bg-emerald-50 px-2 py-1.5 text-[10px] font-semibold text-emerald-800">Credit note {item.creditNoteNumber} linked · {formatCents(item.creditAmountCents)}</p>}
              <div className="mt-3 flex flex-wrap gap-2">
                {item.status === 'requested' && <><button type="button" onClick={() => void updateSupplierReturn(item, 'approved')} disabled={saving} className="rounded border border-indigo-200 px-3 py-1.5 text-[10px] font-semibold text-indigo-700 disabled:opacity-50">Approve RMA</button><button type="button" onClick={() => void updateSupplierReturn(item, 'cancelled')} disabled={saving} className="rounded border border-rose-200 px-3 py-1.5 text-[10px] font-semibold text-rose-700 disabled:opacity-50">Cancel & release stock</button></>}

                {item.status === 'approved' && !dispatch && <div className="mt-2 grid w-full gap-2 rounded-md bg-indigo-50/60 p-3 sm:grid-cols-2 lg:grid-cols-4">
                  <label><span className={label}>Courier *</span><select className={field} value={dispatchDraft.courierId} onChange={(event)=>setReturnDispatchDrafts((current)=>({...current,[item.id]:{...dispatchDraft,courierId:event.target.value,courierServiceId:''}}))}><option value="">Choose courier…</option>{activeCouriers.map((courier)=><option key={courier.id} value={courier.id}>{courier.name}</option>)}</select></label>
                  <label><span className={label}>Courier service</span><select className={field} value={dispatchDraft.courierServiceId||''} onChange={(event)=>setReturnDispatchDrafts((current)=>({...current,[item.id]:{...dispatchDraft,courierServiceId:event.target.value}}))}><option value="">No specific service</option>{dispatchServices.map((service)=><option key={service.id} value={service.id}>{service.name}</option>)}</select></label>
                  <label><span className={label}>Waybill / tracking number *</span><input className={field} maxLength={160} value={dispatchDraft.waybill} onChange={(event)=>setReturnDispatchDrafts((current)=>({...current,[item.id]:{...dispatchDraft,waybill:event.target.value}}))} placeholder="Courier waybill" /></label>
                  <label><span className={label}>Expected delivery</span><input type="datetime-local" className={field} value={dispatchDraft.expectedDeliveryAt||''} onChange={(event)=>setReturnDispatchDrafts((current)=>({...current,[item.id]:{...dispatchDraft,expectedDeliveryAt:event.target.value}}))} /></label>
                  <label className="sm:col-span-2 lg:col-span-3"><span className={label}>Dispatch notes</span><input className={field} maxLength={1000} value={dispatchDraft.notes||''} onChange={(event)=>setReturnDispatchDrafts((current)=>({...current,[item.id]:{...dispatchDraft,notes:event.target.value}}))} placeholder="RMA reference, parcel contents, collection instructions…" /></label>
                  <div className="flex items-end"><button type="button" onClick={()=>void saveReturnDispatch(item)} disabled={saving||!activeCouriers.length} className="w-full rounded bg-indigo-600 px-3 py-2 text-[10px] font-semibold text-white disabled:opacity-50">Book courier dispatch</button></div>
                  <div className="sm:col-span-2 lg:col-span-4"><button type="button" onClick={()=>void updateSupplierReturn(item,'cancelled')} disabled={saving} className="rounded border border-rose-200 px-3 py-1.5 text-[10px] font-semibold text-rose-700 disabled:opacity-50">Cancel return & release stock</button></div>
                  {!activeCouriers.length&&<p className="sm:col-span-2 lg:col-span-4 text-[10px] text-amber-700">Add an active courier in Procurement administration before booking dispatch.</p>}
                </div>}
                {dispatch && <div className="mt-3 w-full space-y-3 rounded-md border border-slate-200 bg-slate-50 p-3">
                  <div className="flex flex-wrap items-start justify-between gap-2"><div><p className="text-xs font-bold text-slate-800">{dispatch.courierName}{dispatch.courierServiceName && <span className="font-normal"> · {dispatch.courierServiceName}</span>}</p><p className="mt-1 text-[10px] text-slate-600">Waybill <strong className="font-mono">{dispatch.waybill}</strong> · Booked {dateTime(dispatch.bookedAt)}</p>{dispatch.dispatchedAt&&<p className="text-[10px] text-slate-600">Collected {dateTime(dispatch.dispatchedAt)}</p>}{dispatch.expectedDeliveryAt&&<p className="text-[10px] text-slate-600">Expected {dateTime(dispatch.expectedDeliveryAt)}</p>}{dispatch.deliveredAt&&<p className="text-[10px] text-slate-600">Delivered {dateTime(dispatch.deliveredAt)}</p>}</div><StatusPill status={dispatch.status}/></div>
                  <div className="flex flex-wrap gap-2">
                    {dispatch.status==='booked'&&<><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'collected')} disabled={saving} className="rounded bg-indigo-600 px-3 py-1.5 text-[10px] font-semibold text-white disabled:opacity-50">Mark collected</button><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'cancelled')} disabled={saving} className="rounded border border-rose-200 px-3 py-1.5 text-[10px] font-semibold text-rose-700 disabled:opacity-50">Cancel dispatch & release stock</button></>}
                    {dispatch.status==='collected'&&<><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'in_transit')} disabled={saving} className="rounded bg-indigo-600 px-3 py-1.5 text-[10px] font-semibold text-white disabled:opacity-50">In transit</button><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'delivered')} disabled={saving} className="rounded bg-emerald-600 px-3 py-1.5 text-[10px] font-semibold text-white disabled:opacity-50">Delivered to supplier</button><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'exception')} disabled={saving} className="rounded border border-amber-300 px-3 py-1.5 text-[10px] font-semibold text-amber-800 disabled:opacity-50">Courier exception</button></>}
                    {dispatch.status==='in_transit'&&<><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'delivered')} disabled={saving} className="rounded bg-emerald-600 px-3 py-1.5 text-[10px] font-semibold text-white disabled:opacity-50">Delivered to supplier</button><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'exception')} disabled={saving} className="rounded border border-amber-300 px-3 py-1.5 text-[10px] font-semibold text-amber-800 disabled:opacity-50">Courier exception</button></>}
                    {dispatch.status==='exception'&&<><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'in_transit')} disabled={saving} className="rounded bg-indigo-600 px-3 py-1.5 text-[10px] font-semibold text-white disabled:opacity-50">Resume transit</button><button type="button" onClick={()=>void updateReturnDispatchStatus(dispatch,'delivered')} disabled={saving} className="rounded bg-emerald-600 px-3 py-1.5 text-[10px] font-semibold text-white disabled:opacity-50">Confirm delivery</button></>}
                    {item.status==='dispatched'&&dispatch.status==='delivered'&&<><button type="button" onClick={()=>void updateSupplierReturn(item,'accepted')} disabled={saving} className="rounded bg-emerald-600 px-3 py-1.5 text-[10px] font-semibold text-white disabled:opacity-50">Supplier accepted</button><button type="button" onClick={()=>void updateSupplierReturn(item,'rejected')} disabled={saving} className="rounded border border-rose-200 px-3 py-1.5 text-[10px] font-semibold text-rose-700 disabled:opacity-50">Supplier rejected / goods returned</button></>}
                  </div>
                  {dispatch.status!=='cancelled'&&<div className="grid gap-2 sm:grid-cols-2">
                    <label className="block rounded border border-dashed border-slate-300 bg-white p-2"><span className={label}>Courier handover proof</span><input type="file" accept=".pdf,.png,.jpg,.jpeg,.webp,application/pdf,image/png,image/jpeg,image/webp" disabled={saving} onChange={(event)=>{const file=event.target.files?.[0];if(file)void uploadReturnDispatchProof(dispatch,'dispatch',file);event.currentTarget.value='';}} className="block w-full text-[10px] text-slate-600" /></label>
                    {dispatch.status==='delivered'&&<label className="block rounded border border-dashed border-slate-300 bg-white p-2"><span className={label}>Supplier receipt proof</span><input type="file" accept=".pdf,.png,.jpg,.jpeg,.webp,application/pdf,image/png,image/jpeg,image/webp" disabled={saving} onChange={(event)=>{const file=event.target.files?.[0];if(file)void uploadReturnDispatchProof(dispatch,'receipt',file);event.currentTarget.value='';}} className="block w-full text-[10px] text-slate-600" /></label>}
                  </div>}
                  {dispatch.proofs.length>0&&<div className="flex flex-wrap gap-2">{dispatch.proofs.map((proof)=><button key={proof.id} type="button" onClick={()=>void downloadReturnDispatchProof(proof.id,proof.originalFilename)} className="rounded border border-slate-300 bg-white px-2 py-1 text-[10px] font-semibold text-indigo-700 hover:bg-indigo-50">{proof.proofType==='dispatch'?'Handover':'Receipt'}: {proof.originalFilename} · Download</button>)}</div>}
                  <div className="border-t border-slate-200 pt-2"><p className="mb-1 text-[10px] font-bold uppercase tracking-wide text-slate-500">Courier event history</p>{dispatch.events.map((event)=><p key={event.id} className="text-[10px] text-slate-600"><strong>{event.toStatus.replaceAll('_',' ')}</strong> · {event.note} · {dateTime(event.occurredAt)}</p>)}</div>
                </div>}
                {item.status === 'accepted' && <><label className="min-w-[220px] flex-1"><span className={label}>Supplier credit note</span><select className={field} value={draft.creditNoteId} onChange={(event) => setReturnCreditDrafts((current) => ({ ...current, [item.id]: { ...draft, creditNoteId: event.target.value } }))}><option value="">Choose recorded credit note…</option>{creditOptions.map(({ credit, invoice }) => <option key={credit.id} value={credit.id}>{invoice.invoiceNumber} · {credit.creditNoteNumber} · {formatCents(credit.totalCents)}</option>)}</select></label><label className="w-32"><span className={label}>Credit amount (R)</span><input inputMode="decimal" className={field} value={draft.amount} onChange={(event) => setReturnCreditDrafts((current) => ({ ...current, [item.id]: { ...draft, amount: event.target.value } }))} /></label><div className="flex items-end"><button type="button" onClick={() => void linkReturnCredit(item)} disabled={saving || creditOptions.length === 0} className="rounded bg-emerald-600 px-3 py-2 text-[10px] font-semibold text-white disabled:opacity-50">Link credit note</button></div>{creditOptions.length === 0 && <p className="self-end text-[10px] text-amber-700">Record a supplier credit note against this supplier first.</p>}</>}
              </div>
              <div className="mt-3 border-t border-slate-100 pt-2"><p className="mb-1 text-[10px] font-bold uppercase tracking-wide text-slate-500">Return history</p><div className="space-y-1">{item.events.map((event) => <div key={event.id} className="flex flex-wrap justify-between gap-2 text-[10px] text-slate-500"><span><strong className="text-slate-700">{event.toStatus.replaceAll('_', ' ')}</strong> · {event.note}</span><span>{dateTime(event.occurredAt)}</span></div>)}</div></div>
            </article>;
          })}
        </div>
      </section>

      <div className="grid min-w-0 gap-5 lg:grid-cols-[minmax(280px,0.75fr)_minmax(0,1.6fr)]">
        <section className="min-w-0 overflow-hidden rounded-lg border border-slate-200 bg-white">
          <div className="border-b border-slate-200 p-3">
            <div className="mb-2 flex items-center justify-between"><h3 className="text-sm font-bold">Purchase register</h3><span className="text-[10px] text-slate-500">{visiblePurchases.length} records</span></div>
            <input aria-label="Search purchase orders by PO, supplier or invoice" className={field} value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search PO, supplier or invoice…" />
            <div className="mt-2 grid grid-cols-2 gap-2">
              <select aria-label="Filter purchase status" className={field} value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)}><option value="all">All statuses</option><option value="draft">Draft</option><option value="ordered">Ordered</option><option value="partially_received">Part received</option><option value="received">Received</option><option value="cancelled">Cancelled</option></select>
              <select aria-label="Filter purchase supplier" className={field} value={supplierFilter} onChange={(event) => setSupplierFilter(event.target.value)}><option value="all">All suppliers</option>{suppliers.map((supplier) => <option key={supplier.id} value={supplier.id}>{supplier.name}</option>)}</select>
            </div>
          </div>
          {loading ? <div role="status" className="p-8 text-center text-xs text-slate-500">Loading purchases…</div> : (
            <div className="max-h-[70vh] divide-y divide-slate-100 overflow-y-auto">
              {visiblePurchases.map((purchase) => <button key={purchase.id} type="button" onClick={() => { void loadDetails(purchase).catch((err) => setError(err instanceof Error ? err.message : 'Could not load purchase details.')); setNotice(''); setError(''); }} className={`block w-full px-4 py-3 text-left hover:bg-slate-50 ${selectedId === purchase.id ? 'bg-indigo-50' : ''}`}>
                <div className="flex items-center justify-between gap-2"><strong className="text-sm text-slate-800">{purchase.reference}</strong><StatusPill status={purchase.status} /></div>
                <div className="mt-1 text-xs text-slate-600">{purchase.supplierName}</div>
                <div className="mt-1 flex items-center justify-between gap-2 text-[10px] text-slate-500"><span>{purchase.orderDate}</span><span className="font-semibold text-slate-600">{formatCents(purchase.totalCents)}</span></div>
              </button>)}
              {visiblePurchases.length === 0 && <p className="p-6 text-center text-xs text-slate-500">No purchase orders match these filters.</p>}
            </div>
          )}
        </section>

        <section className="min-w-0 space-y-5">
          {!selected ? <div className="rounded-lg border border-dashed border-slate-300 bg-white p-10 text-center"><ClipboardList className="mx-auto h-8 w-8 text-slate-300" /><p className="mt-3 text-sm font-semibold text-slate-700">Select a purchase order</p><p className="mt-1 text-xs text-slate-500">Choose a record from the register or create a new purchase.</p></div> : (
            <>
              <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-5">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div><div className="flex flex-wrap items-center gap-2"><h3 className="text-lg font-bold">{selected.reference}</h3><StatusPill status={selected.status} /></div><p className="mt-1 text-sm text-slate-600">{selected.supplierName} · Ordered {selected.orderDate}</p><p className="mt-1 text-xs text-slate-500">{selected.lines.length} line(s) · {formatCents(selected.totalCents)}</p></div>
                  <div className="flex flex-wrap gap-2">
                    {selected.status === 'draft' && <button type="button" onClick={() => void changePurchaseStatus('ordered')} disabled={saving} className="rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">Place order</button>}
                    {['draft', 'ordered', 'partially_received'].includes(selected.status) && <button type="button" onClick={() => void changePurchaseStatus('cancelled')} disabled={saving} className="rounded-md border border-rose-200 px-3 py-2 text-xs font-semibold text-rose-700 disabled:opacity-50">Cancel purchase</button>}
                  </div>
                </div>
                {selected.status === 'draft' ? (
                  <div className="mt-4 grid gap-3 border-t border-slate-100 pt-4 sm:grid-cols-2">
                    <label><span className={label}>Supplier reference (optional)</span><input className={field} value={headerForm.supplierInvoiceNumber} onChange={(event) => setHeaderForm({ ...headerForm, supplierInvoiceNumber: event.target.value })} /></label>
                    <label><span className={label}>Expected date</span><input type="date" min={selected.orderDate} className={field} value={headerForm.expectedDate} onChange={(event) => setHeaderForm({ ...headerForm, expectedDate: event.target.value })} /></label>
                    <label className="sm:col-span-2"><span className={label}>Notes</span><textarea rows={2} className={field} value={headerForm.notes} onChange={(event) => setHeaderForm({ ...headerForm, notes: event.target.value })} /></label>
                    <div className="sm:col-span-2 flex justify-end"><button type="button" onClick={() => void saveHeader()} disabled={saving} className="rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-700 disabled:opacity-50">Save details</button></div>
                  </div>
                ) : (
                  <div className="mt-4 grid gap-2 border-t border-slate-100 pt-3 text-xs sm:grid-cols-3">
                    <div><span className="block text-slate-500">Order reference</span><strong>{selected.supplierInvoiceNumber || 'Not supplied'}</strong></div>
                    <div><span className="block text-slate-500">Expected date</span><strong>{selected.expectedDate || 'Not set'}</strong></div>
                    <div><span className="block text-slate-500">Notes</span><strong className="font-medium">{selected.notes || 'None'}</strong></div>
                  </div>
                )}
              </section>

              <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-5">
                <div className="mb-3 flex items-center justify-between"><h3 className="text-sm font-bold">Purchase lines</h3><span className="text-xs text-slate-500">{formatCents(selected.totalCents)}</span></div>
                <div className="overflow-x-auto">
                  <table className="w-full min-w-[560px] text-left text-xs">
                    <thead className="border-b border-slate-200 text-slate-500"><tr><th className="py-2 pr-2">Item</th><th className="py-2 pr-2">Ordered</th><th className="py-2 pr-2">Received</th><th className="py-2 pr-2">Unit cost</th><th className="py-2 pr-2">Weight (g)</th><th className="py-2 pr-2">Line total</th>{selected.status === 'draft' && <th />}</tr></thead>
                    <tbody>{selected.lines.map((line) => <tr key={line.id} className="border-b border-slate-100"><td className="py-2 pr-2"><strong>{line.description}</strong><div className="text-[10px] text-slate-500">{line.markupPercent}% markup</div></td><td className="py-2 pr-2">{line.quantityOrdered}</td><td className="py-2 pr-2">{line.quantityReceived}</td><td className="py-2 pr-2">{formatCents(line.unitCostCents)}</td><td className="py-2 pr-2">{line.weightGrams > 0 ? line.weightGrams.toLocaleString() : 'Not set'}</td><td className="py-2 pr-2 font-semibold">{formatCents(line.unitCostCents * line.quantityOrdered)}</td>{selected.status === 'draft' && <td className="whitespace-nowrap py-2 text-right"><button type="button" aria-label={`Edit ${line.description}`} onClick={() => editLine(line)} className="mr-2 font-semibold text-indigo-700">Edit</button><button type="button" aria-label={`Remove ${line.description}`} onClick={() => void deleteLine(line.id)} disabled={selected.lines.length <= 1 || saving} className="font-semibold text-rose-600 disabled:opacity-30">Remove</button></td>}</tr>)}</tbody>
                  </table>
                </div>
                {selected.status === 'draft' && <div className="mt-4 border-t border-slate-100 pt-4">
                  <h4 className="mb-2 text-xs font-bold">{editingLineId ? 'Edit purchase line' : 'Add purchase line'}</h4>
                  <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-6">
                    <label className="lg:col-span-2"><span className={label}>Description</span><input className={field} value={lineForm.description} onChange={(event) => setLineForm({ ...lineForm, description: event.target.value })} /></label>
                    <label><span className={label}>Quantity</span><input type="number" min="1" className={field} value={lineForm.quantity} onChange={(event) => setLineForm({ ...lineForm, quantity: Number(event.target.value) })} /></label>
                    <label><span className={label}>Unit cost (R)</span><input inputMode="decimal" className={field} value={(lineForm.unitCostCents / 100).toFixed(2)} onChange={(event) => setLineForm({ ...lineForm, unitCostCents: parseRandsToCents(event.target.value) })} /></label>
                    <label><span className={label}>Weight (g)</span><input type="number" min="0" step="1" className={field} value={lineForm.weightGrams ?? 0} onChange={(event) => setLineForm({ ...lineForm, weightGrams: Math.max(0, Number.parseInt(event.target.value, 10) || 0) })} /></label>
                    <label><span className={label}>Markup</span><select className={field} value={lineForm.markupPercent} onChange={(event) => setLineForm({ ...lineForm, markupPercent: Number(event.target.value) })}><option value={8}>8%</option><option value={9}>9%</option><option value={10}>10%</option></select></label>
                  </div>
                  <div className="mt-3 flex justify-end gap-2"><button type="button" onClick={() => { setEditingLineId(''); setLineForm(emptyLine()); purchaseLineAttemptRef.current = null; }} className="rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-600">Reset</button><button type="button" onClick={() => void saveLine()} disabled={saving} className="rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">{editingLineId ? 'Save line' : 'Add line'}</button></div>
                </div>}
              </section>

              {['ordered', 'partially_received'].includes(selected.status) && (
                <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-5">
                  <div className="mb-3 flex items-center gap-2"><PackageCheck className="h-4 w-4 text-indigo-600" /><h3 className="text-sm font-bold">Receive stock</h3></div>
                  <p className="mb-3 text-xs text-slate-500">Enter the quantities arriving in this delivery. Each receipt creates traceable stock entries.</p>
                  <div className="overflow-x-auto"><table className="w-full min-w-[500px] text-left text-xs"><thead className="border-b border-slate-200 text-slate-500"><tr><th className="py-2">Item</th><th>Outstanding</th><th className="w-36">Receive now</th></tr></thead><tbody>{outstandingLines.map((line) => <tr key={line.id} className="border-b border-slate-100"><td className="py-2 pr-2 font-semibold">{line.description}</td><td>{line.quantityOrdered - line.quantityReceived}</td><td><input aria-label={`Quantity to receive for ${line.description}`} type="number" min="0" max={line.quantityOrdered - line.quantityReceived} step="1" className={field} value={receiveQuantities[line.id] ?? '0'} onChange={(event) => { setReceiveQuantities((current) => ({ ...current, [line.id]: event.target.value })); setReceiveKey(keyFor('receipt')); }} /></td></tr>)}</tbody></table></div>
                  <div className="mt-3 flex justify-end"><button type="button" onClick={() => void receiveStock()} disabled={saving || !outstandingLines.length} className="rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white disabled:opacity-50">Post receipt to inventory</button></div>
                </section>
              )}

              <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-5">
                <div className="mb-3 flex items-center justify-between gap-2"><h3 className="text-sm font-bold">Receipts & courier shipments</h3><span className="text-xs text-slate-500">{receipts.length} receipt(s) · {shipments.length} shipment(s)</span></div>
                {receipts.length === 0 ? <p className="rounded-md bg-slate-50 p-4 text-xs text-slate-500">No stock receipts recorded yet.</p> : <div className="space-y-3">
                  {receipts.map((receipt) => {
                    const shipment = shipments.find((item) => item.receiptId === receipt.id);
                    return <div key={receipt.id} className="rounded-md border border-slate-200 p-3">
                      <div className="flex flex-wrap items-center justify-between gap-2"><div><strong className="text-xs">Receipt {receipt.id.slice(-8)}</strong><span className="ml-2 text-[10px] text-slate-500">{dateTime(receipt.receivedAt)}</span></div>{shipment ? <StatusPill status={shipment.status} /> : <span className="text-[10px] font-semibold text-amber-700">Shipment not recorded</span>}</div>
                      <ul className="mt-2 space-y-1 text-xs text-slate-600">{receipt.lines.map((line) => <li key={line.id} className="flex justify-between gap-2"><span>{line.description}</span><span className="font-semibold">× {line.quantity}</span></li>)}</ul>
                      {shipment && <div className="mt-3 border-t border-slate-100 pt-3">
                        <div className="flex flex-wrap items-center justify-between gap-2"><div><strong className="text-xs">{shipment.courierName} · {shipment.waybill}</strong><div className="mt-1 text-[10px] text-slate-500">Courier charge {formatCents(shipment.chargeCents)} · Allocation: {shipment.allocationBasis}{shipment.expectedAt ? ` · Expected ${shipment.expectedAt}` : ''}</div></div>{shipment.trackingUrl && <a href={shipment.trackingUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-xs font-semibold text-indigo-700 hover:underline">Track <ExternalLink className="h-3 w-3" /></a>}</div>
                        <div className="mt-3 rounded-md border border-slate-200 p-3">
                          <div className="mb-2 flex flex-wrap items-center justify-between gap-2"><p className="text-xs font-bold text-slate-700">Parcels ({shipment.parcels.length})</p>{shipment.status !== 'cancelled' && <button type="button" onClick={() => beginAddParcel(shipment)} disabled={saving || addingParcelShipmentId === shipment.id} className="rounded-md border border-indigo-200 px-2.5 py-1.5 text-[10px] font-semibold text-indigo-700">Add parcel</button>}</div>
                          <div className="space-y-2">{shipment.parcels.map((parcel) => <div key={parcel.id} className="rounded bg-slate-50 p-2">
                            <div className="flex flex-wrap items-center justify-between gap-2"><div className="text-xs"><strong>{parcel.courierName} · {parcel.waybill}</strong><span className="ml-2 text-[10px] text-slate-500">{formatCents(parcel.chargeCents)} · {parcel.allocationBasis}</span></div><StatusPill status={parcel.status} /></div>
                            <div className="mt-1 flex flex-wrap items-center justify-between gap-2 text-[10px] text-slate-500"><span>{parcel.lines.map((line) => `${line.description} × ${line.quantity}`).join(' · ')}</span>{parcel.trackingUrl && <a href={parcel.trackingUrl} target="_blank" rel="noreferrer" className="font-semibold text-indigo-700 hover:underline">Track parcel</a>}</div>
                            <div className="mt-2 flex flex-wrap gap-1.5">
                              {parcel.status === 'booked' && <><button type="button" onClick={() => void changeParcelStatus(shipment, parcel.id, 'in_transit')} disabled={saving} className="rounded border border-slate-300 px-2 py-1 text-[10px]">In transit</button><button type="button" onClick={() => void changeParcelStatus(shipment, parcel.id, 'cancelled')} disabled={saving} className="rounded border border-rose-200 px-2 py-1 text-[10px] text-rose-700">Cancel parcel</button></>}
                              {parcel.status === 'in_transit' && <><button type="button" onClick={() => void changeParcelStatus(shipment, parcel.id, 'delivered')} disabled={saving} className="rounded bg-emerald-600 px-2 py-1 text-[10px] font-semibold text-white">Delivered & post freight</button><button type="button" onClick={() => void changeParcelStatus(shipment, parcel.id, 'exception')} disabled={saving} className="rounded border border-amber-300 px-2 py-1 text-[10px] text-amber-800">Exception</button><button type="button" onClick={() => void changeParcelStatus(shipment, parcel.id, 'cancelled')} disabled={saving} className="rounded border border-rose-200 px-2 py-1 text-[10px] text-rose-700">Cancel parcel</button></>}
                              {parcel.status === 'exception' && <><button type="button" onClick={() => void changeParcelStatus(shipment, parcel.id, 'in_transit')} disabled={saving} className="rounded border border-slate-300 px-2 py-1 text-[10px]">Resume transit</button><button type="button" onClick={() => void changeParcelStatus(shipment, parcel.id, 'cancelled')} disabled={saving} className="rounded border border-rose-200 px-2 py-1 text-[10px] text-rose-700">Cancel parcel</button></>}
                            </div>
                            {parcel.allocations.length > 0 && <div className="mt-2 border-t border-slate-200 pt-2 text-[10px] text-emerald-800">{parcel.allocations.map((allocation) => <div key={allocation.stockItemId} className="flex justify-between gap-2"><span>{allocation.description} × {allocation.quantity}</span><strong>{formatCents(allocation.allocatedCents)}</strong></div>)}</div>}
                            <div className="mt-2 border-t border-slate-200 pt-2">{parcel.events.map((event) => <div key={event.id} className="flex flex-wrap justify-between gap-2 py-0.5 text-[9px] text-slate-500"><span><strong className="text-slate-700">{event.toStatus.replaceAll('_', ' ')}</strong>{event.note ? ` · ${event.note}` : ''}</span><span>{dateTime(event.occurredAt)}</span></div>)}</div>
                          </div>)}</div>
                        </div>
                        {addingParcelShipmentId === shipment.id && <div className="mt-3 rounded-md border border-indigo-200 bg-indigo-50/40 p-3">
                          <div className="mb-2 flex items-center justify-between"><strong className="text-xs">Record additional parcel</strong><button type="button" onClick={() => setAddingParcelShipmentId('')} className="text-[10px] font-semibold text-slate-500">Close</button></div>
                          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                            <label><span className={label}>Courier *</span><select className={field} value={parcelForm.courierId} onChange={(event) => { setParcelForm((current) => ({ ...current, courierId: event.target.value, courierServiceId: null })); setParcelKey(keyFor('shipment-parcel')); }}><option value="">Select courier</option>{activeCouriers.map((courier) => <option key={courier.id} value={courier.id}>{courier.name}</option>)}</select></label>
                            <label><span className={label}>Courier service</span><select className={field} value={parcelForm.courierServiceId || ''} onChange={(event) => { setParcelForm((current) => ({ ...current, courierServiceId: event.target.value || null })); setParcelKey(keyFor('shipment-parcel')); }}><option value="">Not specified</option>{(activeCouriers.find((courier) => courier.id === parcelForm.courierId)?.services || []).filter((service) => !service.archivedAt).map((service) => <option key={service.id} value={service.id}>{service.name}</option>)}</select></label>
                            <label><span className={label}>Waybill *</span><input className={field} value={parcelForm.waybill} onChange={(event) => { setParcelForm((current) => ({ ...current, waybill: event.target.value })); setParcelKey(keyFor('shipment-parcel')); }} /></label>
                            <label><span className={label}>Freight charge (R)</span><input inputMode="decimal" className={field} value={parcelCharge} onChange={(event) => { setParcelCharge(event.target.value); setParcelKey(keyFor('shipment-parcel')); }} /></label>
                            <label><span className={label}>Allocation basis</span><select className={field} value={parcelForm.allocationBasis || 'value'} onChange={(event) => { setParcelForm((current) => ({ ...current, allocationBasis: event.target.value as PurchaseShipmentParcelInput['allocationBasis'] })); setParcelKey(keyFor('shipment-parcel')); }}><option value="value">Item value</option><option value="quantity">Quantity</option><option value="weight">Weight (grams)</option><option value="equal">Equal per line</option></select></label>
                            <label><span className={label}>Shipped date</span><input type="date" className={field} value={parcelForm.shippedAt || ''} onChange={(event) => { setParcelForm((current) => ({ ...current, shippedAt: event.target.value || null })); setParcelKey(keyFor('shipment-parcel')); }} /></label>
                            <label><span className={label}>Expected delivery</span><input type="date" min={parcelForm.shippedAt || undefined} className={field} value={parcelForm.expectedAt || ''} onChange={(event) => { setParcelForm((current) => ({ ...current, expectedAt: event.target.value || null })); setParcelKey(keyFor('shipment-parcel')); }} /></label>
                            <label className="sm:col-span-2 lg:col-span-3"><span className={label}>Parcel notes</span><input className={field} value={parcelForm.notes} onChange={(event) => { setParcelForm((current) => ({ ...current, notes: event.target.value })); setParcelKey(keyFor('shipment-parcel')); }} /></label>
                          </div>
                          <div className="mt-3 rounded border border-slate-200 bg-white p-2"><p className="mb-1 text-[10px] font-bold text-slate-600">Unassigned receipt quantities</p>{receipts.find((item) => item.id === shipment.receiptId)?.lines.map((line) => <label key={line.id} className="grid grid-cols-[minmax(0,1fr)_6rem] items-center gap-2 border-t border-slate-100 py-1.5 text-xs"><span>{line.description}</span><input aria-label={`Additional parcel quantity for ${line.description}`} type="number" min="0" step="1" className={field} value={parcelLineQuantities[line.id] ?? '0'} onChange={(event) => { setParcelLineQuantities((current) => ({ ...current, [line.id]: event.target.value })); setParcelKey(keyFor('shipment-parcel')); }} /></label>)}</div>
                          <div className="mt-3 flex justify-end"><button type="button" onClick={() => void saveParcel(shipment)} disabled={saving} className="rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">Save parcel</button></div>
                        </div>}
                        {shipment.allocations.length > 0 && <div className="mt-3 rounded bg-emerald-50 p-3"><div className="mb-2 flex items-center gap-2 text-xs font-bold text-emerald-800"><CheckCircle2 className="h-4 w-4" /> Landed cost allocated</div>{shipment.allocations.map((allocation) => <div key={allocation.stockItemId} className="flex justify-between gap-2 text-[11px] text-emerald-900"><span>{allocation.description} × {allocation.quantity}<span className="ml-1 text-[9px] opacity-70">{allocation.allocationBasis}: {allocation.allocationWeight}</span></span><strong>{formatCents(allocation.allocatedCents)}</strong></div>)}</div>}
                        <div className="mt-3 border-t border-slate-100 pt-2"><p className="mb-1 text-[10px] font-bold uppercase tracking-wide text-slate-500">Status history</p>{shipment.events.map((event) => <div key={event.id} className="flex flex-wrap items-center justify-between gap-2 py-1 text-[10px] text-slate-500"><span><strong className="text-slate-700">{event.toStatus.replaceAll('_', ' ')}</strong>{event.note ? ` · ${event.note}` : ''}</span><span>{dateTime(event.occurredAt)}</span></div>)}</div>
                      </div>}
                    </div>;
                  })}
                </div>}

                {unshippedReceipts.length > 0 && selected.status !== 'cancelled' && (
                  <div className="mt-4 border-t border-slate-100 pt-4">
                    <div className="mb-3 flex items-center gap-2"><Truck className="h-4 w-4 text-indigo-600" /><h4 className="text-xs font-bold">Record courier shipment</h4></div>
                    {activeCouriers.length === 0 ? <p className="text-xs text-slate-500">Add an active courier in the Couriers tab before recording shipments.</p> : (
                      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                        <label><span className={label}>Purchase receipt *</span><select className={field} value={shipmentForm.receiptId} onChange={(event) => updateShipmentForm({ receiptId: event.target.value })}>{unshippedReceipts.map((receipt) => <option key={receipt.id} value={receipt.id}>{receipt.id.slice(-8)} · {receipt.lines.length} line(s)</option>)}</select></label>
                        <label><span className={label}>Courier *</span><select className={field} value={shipmentForm.courierId} onChange={(event) => updateShipmentForm({ courierId: event.target.value, courierServiceId: null })}><option value="">Select courier…</option>{activeCouriers.map((courier) => <option key={courier.id} value={courier.id}>{courier.name}</option>)}</select></label>
                        <label><span className={label}>Courier service</span><select className={field} value={shipmentForm.courierServiceId || ''} onChange={(event) => updateShipmentForm({ courierServiceId: event.target.value || null })}><option value="">Not specified</option>{activeServices.map((service) => <option key={service.id} value={service.id}>{service.name}</option>)}</select></label>
                        <label><span className={label}>Waybill / tracking number *</span><input className={field} value={shipmentForm.waybill} onChange={(event) => updateShipmentForm({ waybill: event.target.value })} /></label>
                        <label><span className={label}>Actual courier charge (R)</span><input inputMode="decimal" className={field} value={shipmentCharge} onChange={(event) => { setShipmentCharge(event.target.value); setShipmentKey(keyFor('shipment')); }} /></label>
                        <label><span className={label}>Freight allocation basis</span><select className={field} value={shipmentForm.allocationBasis || 'value'} onChange={(event) => updateShipmentForm({ allocationBasis: event.target.value as PurchaseShipmentInput['allocationBasis'] })}><option value="value">Item value</option><option value="quantity">Quantity</option><option value="weight">Weight (grams)</option><option value="equal">Equal per line</option></select></label>
                        <label><span className={label}>Shipped date</span><input type="date" className={field} value={shipmentForm.shippedAt || ''} onChange={(event) => updateShipmentForm({ shippedAt: event.target.value || null })} /></label>
                        <label><span className={label}>Expected delivery</span><input type="date" min={shipmentForm.shippedAt || undefined} className={field} value={shipmentForm.expectedAt || ''} onChange={(event) => updateShipmentForm({ expectedAt: event.target.value || null })} /></label>
                        <label className="sm:col-span-2 lg:col-span-3"><span className={label}>Shipment notes</span><input className={field} value={shipmentForm.notes} onChange={(event) => updateShipmentForm({ notes: event.target.value })} /></label>
                      </div>
                    )}
                    {shipmentForm.receiptId && (receipts.find((receipt) => receipt.id === shipmentForm.receiptId)?.lines.length || 0) > 0 && <div className="sm:col-span-2 lg:col-span-3 rounded-md border border-slate-200 p-3"><p className="mb-2 text-xs font-bold text-slate-700">Contents of first parcel</p><p className="mb-2 text-[10px] text-slate-500">Set the quantities travelling under this waybill. Any remaining units can be assigned to additional parcels later.</p>{receipts.find((receipt) => receipt.id === shipmentForm.receiptId)?.lines.map((line) => <label key={line.id} className="grid grid-cols-[minmax(0,1fr)_6rem] items-center gap-3 border-t border-slate-100 py-2 text-xs"><span>{line.description} <span className="text-slate-500">({line.quantity} received)</span></span><input aria-label={`First parcel quantity for ${line.description}`} type="number" min="0" max={line.quantity} step="1" className={field} value={shipmentLineQuantities[line.id] ?? String(line.quantity)} onChange={(event) => { setShipmentLineQuantities((current) => ({ ...current, [line.id]: event.target.value })); setShipmentKey(keyFor('shipment')); }} /></label>)}</div>}
                    {activeCouriers.length > 0 && <div className="mt-3 flex justify-end"><button type="button" onClick={() => void createShipment()} disabled={saving || !unshippedReceipts.length} className="rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white disabled:opacity-50">Save first parcel & shipment</button></div>}
                  </div>
                )}

              </section>

              <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-5">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div><h3 className="text-sm font-bold">Supplier invoices & payments</h3><p className="mt-1 text-xs text-slate-500">{selectedSupplier ? `Payment terms: ${selectedSupplier.paymentTermsDays} days` : 'Supplier invoice register'}</p></div>
                  <div className="flex flex-wrap items-center gap-2"><span className="text-xs text-slate-500">{supplierInvoices.length} invoice(s) on this purchase</span>{supplierWideInvoices.filter((invoice) => invoice.balanceCents > 0 && (invoice.status === 'unpaid' || invoice.status === 'partially_paid')).length >= 2 && <button type="button" onClick={() => void startBatchPayment()} disabled={saving} className="rounded-md bg-indigo-600 px-3 py-2 text-[10px] font-semibold text-white disabled:opacity-50">Record combined payment</button>}</div>
                </div>
                {showBatchPayment && <div className="mb-4 rounded-lg border border-indigo-200 bg-indigo-50/40 p-4">
                  <div className="mb-3 flex flex-wrap items-start justify-between gap-2"><div><h4 className="text-sm font-bold text-slate-800">Allocate one supplier remittance</h4><p className="mt-1 text-xs text-slate-500">Enter the amount from this single bank transfer to apply to each invoice. At least two invoices must receive an allocation.</p></div><button type="button" onClick={() => setShowBatchPayment(false)} className="text-xs font-semibold text-slate-600 hover:underline">Close</button></div>
                  <div className="mb-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
                    <label><span className={label}>Payment date</span><input type="date" className={field} value={batchPaymentForm.date} onChange={(event) => updateBatchPaymentForm({ date: event.target.value })} /></label>
                    <label><span className={label}>Method</span><select className={field} value={batchPaymentForm.method} onChange={(event) => updateBatchPaymentForm({ method: event.target.value as SupplierPaymentMethod })}><option value="EFT">EFT</option><option value="Cash">Cash</option><option value="Card">Card</option><option value="SnapScan">SnapScan</option><option value="Zapper">Zapper</option><option value="Other">Other</option></select></label>
                    <label><span className={label}>Bank reference</span><input className={field} value={batchPaymentForm.reference} onChange={(event) => updateBatchPaymentForm({ reference: event.target.value })} /></label>
                    <label><span className={label}>Notes</span><input className={field} value={batchPaymentForm.notes} onChange={(event) => updateBatchPaymentForm({ notes: event.target.value })} /></label>
                  </div>
                  <div className="overflow-x-auto rounded-md border border-slate-200 bg-white">
                    <table className="w-full min-w-[620px] text-left text-xs">
                      <thead className="border-b border-slate-200 bg-slate-50 text-[10px] uppercase text-slate-500"><tr><th className="px-3 py-2">Invoice</th><th className="px-3 py-2">Purchase</th><th className="px-3 py-2 text-right">Outstanding</th><th className="w-40 px-3 py-2">Allocate (R)</th></tr></thead>
                      <tbody>{supplierWideInvoices.filter((invoice) => invoice.balanceCents > 0 && (invoice.status === 'unpaid' || invoice.status === 'partially_paid')).map((invoice) => <tr key={invoice.id} className="border-b border-slate-100 last:border-0">
                        <td className="px-3 py-2"><strong>{invoice.invoiceNumber}</strong><span className="ml-2 text-[10px] text-slate-500">{invoice.dueDate}</span></td>
                        <td className="px-3 py-2 text-slate-600">{invoice.purchaseReference}</td>
                        <td className="px-3 py-2 text-right font-semibold">{formatCents(invoice.balanceCents)}</td>
                        <td className="px-3 py-2"><input aria-label={`Payment allocation for invoice ${invoice.invoiceNumber}`} inputMode="decimal" className={field} value={batchPaymentAmounts[invoice.id] ?? '0.00'} onChange={(event) => updateBatchPaymentAmount(invoice.id, event.target.value)} /></td>
                      </tr>)}</tbody>
                    </table>
                  </div>
                  <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
                    <div><p className="text-[10px] text-slate-500">Remittance total</p><strong className="text-lg text-slate-900">{formatCents(supplierWideInvoices.reduce((sum, invoice) => sum + parseRandsToCents((batchPaymentAmounts[invoice.id] || '0').trim().replace(/^R\s*/i, '')), 0))}</strong></div>
                    <div className="flex gap-2"><button type="button" onClick={() => setShowBatchPayment(false)} className="rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-600">Cancel</button><button type="button" onClick={() => void saveBatchPayment()} disabled={saving} className="rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white disabled:opacity-50">Post remittance & allocations</button></div>
                  </div>
                </div>}
                {supplierPaymentBatches.length > 0 && <div className="mb-4 rounded-md border border-slate-200 p-3">
                  <p className="mb-2 text-[10px] font-bold uppercase tracking-wide text-slate-500">Recent supplier remittances</p>
                  <div className="space-y-2">{supplierPaymentBatches.slice(0, 5).map((batch) => <div key={batch.id} className="border-t border-slate-100 pt-2 first:border-0 first:pt-0">
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs"><span><strong>{batch.reference || batch.id.slice(-8)}</strong><span className="ml-2 text-[10px] text-slate-500">{batch.date} · {batch.method} · {batch.allocations.length} invoices</span></span><strong>{formatCents(batch.totalAmountCents)}</strong></div>
                    <div className="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-[10px] text-slate-500">{batch.allocations.map((allocation) => <span key={allocation.id}>{allocation.invoiceNumber}: {formatCents(allocation.amountCents)}</span>)}</div>
                  </div>)}</div>
                </div>}
                {supplierInvoices.length === 0
                  ? <p className="mb-4 rounded-md bg-slate-50 p-4 text-xs text-slate-500">No supplier invoices recorded against this purchase yet.</p>
                  : <div className="space-y-3">
                    {supplierInvoices.map((invoice) => {
                      const overdue = invoice.balanceCents > 0 && invoice.status !== 'voided' && invoice.dueDate < getTodayISO();
                      return <div key={invoice.id} className="rounded-md border border-slate-200 p-3">
                        <div className="flex flex-wrap items-start justify-between gap-2">
                          <div><div className="flex flex-wrap items-center gap-2"><strong className="text-sm">{invoice.invoiceNumber}</strong><StatusPill status={invoice.status} />{invoice.balanceCents === 0 && invoice.creditedCents > 0 && invoice.paidCents < invoice.totalCents && <span className="rounded-full bg-amber-50 px-2 py-1 text-[10px] font-bold text-amber-800">Settled with credit</span>}{overdue && <span className="rounded-full bg-rose-50 px-2 py-1 text-[10px] font-bold text-rose-700">Overdue</span>}</div><p className="mt-1 text-[10px] text-slate-500">Invoice date {invoice.invoiceDate} · Due {invoice.dueDate}</p></div>
                          <div className="flex gap-2">
                            {!invoiceReconciliations[invoice.id] && invoice.status !== 'voided' && <button type="button" onClick={() => startInvoiceReconciliation(invoice)} disabled={saving} className="rounded-md border border-indigo-200 px-3 py-1.5 text-[10px] font-semibold text-indigo-700 disabled:opacity-50">Reconcile lines</button>}{invoice.balanceCents > 0 && invoice.status !== 'voided' && <><button type="button" onClick={() => void createSupplierCreditNote(invoice)} disabled={saving} className="rounded-md border border-amber-300 px-3 py-1.5 text-[10px] font-semibold text-amber-800 disabled:opacity-50">Record credit note</button><button type="button" onClick={() => startSupplierPayment(invoice)} disabled={saving} className="rounded-md bg-indigo-600 px-3 py-1.5 text-[10px] font-semibold text-white disabled:opacity-50">Record payment</button></>}
                            {invoice.status === 'unpaid' && <button type="button" onClick={() => void voidSupplierInvoice(invoice)} disabled={saving} className="rounded-md border border-rose-200 px-3 py-1.5 text-[10px] font-semibold text-rose-700 disabled:opacity-50">Void invoice</button>}
                          </div>
                        </div>
                        <div className="mt-3 grid grid-cols-2 gap-2 border-y border-slate-100 py-3 text-xs sm:grid-cols-6">
                          <div><span className="block text-[10px] text-slate-500">Subtotal</span><strong>{formatCents(invoice.subtotalCents)}</strong></div>
                          <div><span className="block text-[10px] text-slate-500">Tax</span><strong>{formatCents(invoice.taxCents)}</strong></div>
                          <div><span className="block text-[10px] text-slate-500">Invoice total</span><strong>{formatCents(invoice.totalCents)}</strong></div>
                          <div><span className="block text-[10px] text-slate-500">Paid</span><strong className="text-emerald-700">{formatCents(invoice.paidCents)}</strong></div>
                          <div><span className="block text-[10px] text-slate-500">Credited</span><strong className="text-amber-700">{formatCents(invoice.creditedCents)}</strong></div>
                          <div><span className="block text-[10px] text-slate-500">Outstanding</span><strong className={invoice.balanceCents > 0 ? 'text-amber-700' : 'text-emerald-700'}>{formatCents(invoice.balanceCents)}</strong></div>
                        </div>
                        {invoice.notes && <p className="mt-2 text-xs text-slate-500">{invoice.notes}</p>}
                        {invoice.voidReason && <p className="mt-2 rounded bg-rose-50 px-3 py-2 text-xs text-rose-700">Void reason: {invoice.voidReason}</p>}
                        {invoice.creditNotes.length > 0 && <div className="mt-3 rounded-md border border-amber-100 bg-amber-50/50 p-3"><p className="mb-2 text-[10px] font-bold uppercase tracking-wide text-amber-800">Supplier credit notes</p>{invoice.creditNotes.map((credit) => <div key={credit.id} className="flex flex-wrap items-start justify-between gap-2 border-b border-amber-100 py-1.5 last:border-0 text-xs"><span><strong>{credit.creditNoteNumber}</strong><span className="ml-2 text-[10px] text-slate-500">{credit.creditDate} · {credit.reason}</span></span><strong className="text-amber-800">{formatCents(credit.totalCents)}</strong></div>)}</div>}
                        {invoiceReconciliations[invoice.id] && <div className="mt-3 rounded-md border border-emerald-200 bg-emerald-50/50 p-3">
                          <div className="mb-2 flex flex-wrap items-center justify-between gap-2"><p className="text-[10px] font-bold uppercase tracking-wide text-emerald-800">Purchase-order reconciliation</p><span className="text-[10px] text-slate-500">Recorded {dateTime(invoiceReconciliations[invoice.id].reconciledAt)}</span></div>
                          {invoiceReconciliations[invoice.id].lines.map((line) => <div key={line.id} className="border-t border-emerald-100 py-2 text-xs">
                            <div className="flex flex-wrap justify-between gap-2"><strong>{line.description}</strong><strong>{line.quantity} billed · {formatCents(line.subtotalCents + line.taxCents)}</strong></div>
                            <p className="mt-1 text-[10px] text-slate-600">Ordered {line.orderedQuantity} · Received {line.receivedQuantity} · Previously billed {line.previouslyBilledQuantity}</p>
                            <p className="text-[10px] text-slate-600">Purchase cost {formatCents(line.purchaseUnitCostCents)} per unit · Price variance {line.unitPriceVarianceCents > 0 ? '+' : ''}{formatCents(line.unitPriceVarianceCents)} total</p>
                            {line.notYetReceivedQuantity > 0 && <p className="mt-1 text-[10px] font-semibold text-amber-800">{line.notYetReceivedQuantity} invoiced unit(s) have not yet been received into stock.</p>}
                          </div>)}
                        </div>}
                        {reconcilingInvoiceId === invoice.id && <div className="mt-3 rounded-md border border-indigo-200 bg-indigo-50/40 p-3">
                          <div className="mb-2 flex flex-wrap items-center justify-between gap-2"><div><h4 className="text-xs font-bold text-slate-800">Match invoice lines to purchase order</h4><p className="mt-1 text-[10px] text-slate-500">Enter only the lines appearing on this supplier invoice. Amounts must match the invoice header exactly.</p></div><button type="button" onClick={() => { setReconcilingInvoiceId(''); setReconciliationLines([]); }} className="text-[10px] font-semibold text-slate-600 hover:underline">Cancel</button></div>
                          <div className="space-y-2">
                            {selected?.lines.map((poLine, index) => {
                              const draft = reconciliationLines[index];
                              if (!draft) return null;
                              return <div key={poLine.id} className="rounded-md border border-slate-200 bg-white p-2">
                                <div className="mb-2 flex flex-wrap items-center justify-between gap-2"><strong className="text-xs">{poLine.description}</strong><span className="text-[10px] text-slate-500">Ordered {poLine.quantityOrdered} · Received {poLine.quantityReceived} · PO unit cost {formatCents(poLine.unitCostCents)}</span></div>
                                <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                                  <label><span className={label}>Billed quantity</span><input aria-label={`Billed quantity for ${poLine.description}`} type="number" min="0" max={poLine.quantityOrdered} step="1" className={field} value={draft.quantity || ''} onChange={(event) => updateReconciliationLine(index, { quantity: Math.max(0, Number.parseInt(event.target.value, 10) || 0) })} /></label>
                                  <label><span className={label}>Line subtotal (R)</span><input aria-label={`Invoice subtotal for ${poLine.description}`} inputMode="decimal" className={field} value={(draft.subtotalCents / 100).toFixed(2)} onChange={(event) => updateReconciliationLine(index, { subtotalCents: parseRandsToCents(event.target.value) })} /></label>
                                  <label><span className={label}>Line VAT (R)</span><input aria-label={`Invoice VAT for ${poLine.description}`} inputMode="decimal" className={field} value={(draft.taxCents / 100).toFixed(2)} onChange={(event) => updateReconciliationLine(index, { taxCents: parseRandsToCents(event.target.value) })} /></label>
                                </div>
                              </div>;
                            })}
                          </div>
                          <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-indigo-100 pt-3 text-xs">
                            <span>Entered: {formatCents(reconciliationLines.filter((line) => line.quantity > 0).reduce((sum, line) => sum + line.subtotalCents, 0))} subtotal + {formatCents(reconciliationLines.filter((line) => line.quantity > 0).reduce((sum, line) => sum + line.taxCents, 0))} VAT</span>
                            <button type="button" onClick={() => void saveInvoiceReconciliation(invoice)} disabled={saving} className="rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">Save immutable reconciliation</button>
                          </div>
                        </div>}
                        <div className="mt-3 border-t border-slate-100 pt-3">
                          <div className="mb-2 flex flex-wrap items-center justify-between gap-2"><p className="text-[10px] font-bold uppercase tracking-wide text-slate-500">Invoice documents</p><label className="cursor-pointer rounded-md border border-slate-300 px-2.5 py-1.5 text-[10px] font-semibold text-slate-700">Attach PDF / image<input aria-label={`Attach file to supplier invoice ${invoice.invoiceNumber}`} type="file" accept=".pdf,.png,.jpg,.jpeg,.webp,application/pdf,image/png,image/jpeg,image/webp" className="sr-only" disabled={saving} onChange={(event) => { const file = event.target.files?.[0]; void uploadInvoiceFile(invoice, file); event.target.value = ''; }} /></label></div>
                          {(invoiceDocuments[invoice.id] || []).length === 0 ? <p className="text-[10px] text-slate-500">No invoice file attached.</p> : <div className="space-y-1">{(invoiceDocuments[invoice.id] || []).map((doc) => <div key={doc.id} className="flex flex-wrap items-center justify-between gap-2 rounded bg-slate-50 px-2 py-1.5 text-xs"><span>{doc.originalFilename} <span className="text-[10px] text-slate-500">· {(doc.sizeBytes / 1024).toFixed(1)} KB</span></span><button type="button" onClick={() => void downloadInvoiceFile(doc)} className="font-semibold text-indigo-700 hover:underline">Download</button></div>)}</div>}
                        </div>
                        {invoice.payments.length > 0 && <div className="mt-3"><p className="mb-1 text-[10px] font-bold uppercase tracking-wide text-slate-500">Payment history</p><div className="divide-y divide-slate-100">{invoice.payments.map((payment) => <div key={payment.id} className="py-2 text-xs">
                          <div className="flex flex-wrap items-center justify-between gap-2"><span><strong>{payment.method}</strong>{payment.reference ? ` · ${payment.reference}` : ''}{payment.paymentBatchId && <span className="ml-2 text-[10px] font-semibold text-indigo-700">Shared remittance {payment.paymentBatchReference || payment.paymentBatchId.slice(-8)}</span>}<span className="ml-2 text-[10px] text-slate-500">{payment.date}</span></span><strong className="text-emerald-700">{formatCents(payment.amountCents)}</strong></div>
                          {payment.reversedCents > 0 && <p className="mt-1 text-[10px] font-semibold text-rose-700">Reversed {formatCents(payment.reversedCents)} · Net payment {formatCents(payment.amountCents - payment.reversedCents)}</p>}
                          <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap gap-2">{(paymentProofs[payment.id] || []).map((proof) => <button key={proof.id} type="button" onClick={() => void downloadPaymentProofFile(proof)} className="text-[10px] font-semibold text-indigo-700 hover:underline">{proof.originalFilename} · Download</button>)}</div>
                            <div className="flex flex-wrap items-center gap-2">
                              {payment.amountCents > payment.reversedCents && <button type="button" onClick={() => void reverseSupplierPayment(invoice, payment)} disabled={saving} className="rounded-md border border-rose-200 px-2 py-1 text-[10px] font-semibold text-rose-700 disabled:opacity-50">Reverse payment</button>}
                              <label className="cursor-pointer rounded-md border border-slate-300 px-2 py-1 text-[10px] font-semibold text-slate-600">Attach payment proof<input aria-label={`Attach proof for supplier payment ${payment.reference || payment.id}`} type="file" accept=".pdf,.png,.jpg,.jpeg,.webp,application/pdf,image/png,image/jpeg,image/webp" className="sr-only" disabled={saving} onChange={(event) => { const file = event.target.files?.[0]; void uploadPaymentProofFile(invoice, payment.id, file); event.target.value = ''; }} /></label>
                            </div>
                          </div>
                          {payment.reversals.length > 0 && <div className="mt-2 space-y-1 border-l-2 border-rose-200 pl-2">{payment.reversals.map((reversal) => <div key={reversal.id} className="text-[10px] text-rose-700"><strong>{formatCents(reversal.amountCents)} reversed</strong> · {reversal.date} · {reversal.reason}</div>)}</div>}
                        </div>)}</div></div>}
                        {invoice.events.length > 0 && <div className="mt-3 border-t border-slate-100 pt-2"><p className="mb-1 text-[10px] font-bold uppercase tracking-wide text-slate-500">Invoice history</p>{invoice.events.map((event) => <div key={event.id} className="flex flex-wrap justify-between gap-2 py-1 text-[10px] text-slate-500"><span><strong className="text-slate-700">{event.toStatus.replaceAll('_', ' ')}</strong>{event.note ? ` · ${event.note}` : ''}</span><span>{dateTime(event.occurredAt)}</span></div>)}</div>}
                        {payingInvoiceId === invoice.id && <div className="mt-3 rounded-md bg-slate-50 p-3">
                          <h4 className="mb-3 text-xs font-bold">Record payment against {invoice.invoiceNumber}</h4>
                          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                            <label><span className={label}>Payment date</span><input type="date" className={field} value={paymentForm.date} onChange={(event) => updatePaymentForm({ date: event.target.value })} /></label>
                            <label><span className={label}>Amount (R)</span><input ref={paymentAmountInputRef} inputMode="decimal" className={field} value={paymentAmount} onChange={(event) => { setPaymentAmount(event.target.value); setPaymentKey(keyFor('supplier-payment')); }} /></label>
                            <label><span className={label}>Method</span><select className={field} value={paymentForm.method} onChange={(event) => updatePaymentForm({ method: event.target.value as SupplierPaymentMethod })}><option value="EFT">EFT</option><option value="Cash">Cash</option><option value="Card">Card</option><option value="SnapScan">SnapScan</option><option value="Zapper">Zapper</option><option value="Other">Other</option></select></label>
                            <label><span className={label}>Reference</span><input className={field} value={paymentForm.reference} onChange={(event) => updatePaymentForm({ reference: event.target.value })} /></label>
                            <label className="sm:col-span-2"><span className={label}>Notes</span><input className={field} value={paymentForm.notes} onChange={(event) => updatePaymentForm({ notes: event.target.value })} /></label>
                          </div>
                          <div className="mt-3 flex justify-end gap-2"><button type="button" onClick={() => setPayingInvoiceId('')} className="rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-600">Close</button><button type="button" onClick={() => void recordSupplierPayment(invoice)} disabled={saving} className="rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">Save payment</button></div>
                        </div>}
                      </div>;
                    })}
                  </div>
                }

                {invoiceable ? <div className="mt-4 border-t border-slate-100 pt-4">
                  <h4 className="mb-3 text-xs font-bold">Record supplier invoice</h4>
                  <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                    <label><span className={label}>Supplier invoice number *</span><input className={field} value={invoiceForm.invoiceNumber} onChange={(event) => updateInvoiceForm({ invoiceNumber: event.target.value })} /></label>
                    <label><span className={label}>Invoice date *</span><input type="date" className={field} value={invoiceForm.invoiceDate} onChange={(event) => updateInvoiceForm({ invoiceDate: event.target.value, dueDate: event.target.value > invoiceForm.dueDate ? addDays(event.target.value, selectedSupplier?.paymentTermsDays ?? 30) : invoiceForm.dueDate })} /></label>
                    <label><span className={label}>Due date *</span><input type="date" min={invoiceForm.invoiceDate} className={field} value={invoiceForm.dueDate} onChange={(event) => updateInvoiceForm({ dueDate: event.target.value })} /></label>
                    <label><span className={label}>Subtotal (R)</span><input inputMode="decimal" className={field} value={(invoiceForm.subtotalCents / 100).toFixed(2)} onChange={(event) => updateInvoiceForm({ subtotalCents: parseRandsToCents(event.target.value) })} /></label>
                    <label><span className={label}>Tax / VAT (R)</span><input inputMode="decimal" className={field} value={(invoiceForm.taxCents / 100).toFixed(2)} onChange={(event) => updateInvoiceForm({ taxCents: parseRandsToCents(event.target.value) })} /></label>
                    <div className="flex items-end justify-between rounded-md bg-slate-50 px-3 py-2"><span className="text-xs text-slate-500">Invoice total</span><strong>{formatCents(invoiceForm.subtotalCents + invoiceForm.taxCents)}</strong></div>
                    <label className="sm:col-span-2 lg:col-span-3"><span className={label}>Notes</span><input className={field} value={invoiceForm.notes} onChange={(event) => updateInvoiceForm({ notes: event.target.value })} /></label>
                  </div>
                  <div className="mt-3 flex justify-end"><button type="button" onClick={() => void createSupplierInvoice()} disabled={saving} className="rounded-md bg-indigo-600 px-4 py-2 text-xs font-semibold text-white disabled:opacity-50">Record supplier invoice</button></div>
                </div> : <p className="mt-3 text-xs text-slate-500">Supplier invoices can be recorded once the purchase order has been placed.</p>}
              </section>
            </>
          )}
        </section>
      </div>
      {dialog}
      {promptDialog}
    </div>
  );
};
