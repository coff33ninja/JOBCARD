import React, { useCallback, useEffect, useState } from 'react';
import { Package, Plus, Trash2 } from 'lucide-react';
import { getApiClient } from '../api/factory.ts';
import { useConfirmAction } from '../hooks/useConfirmAction.tsx';
import { Client, Doc, StockItem, StockSource, StockAllocation, StockAdjustment, StockAdjustmentKind, Supplier, StockReservation, StockReservationInput, StockSerial, StockSerialEventType } from '../api/types.ts';
import { formatCents, parseRandsToCents } from '../domain/money.ts';

interface IntakeRow {
  description: string;
  quantity: string;
  unitCost: string;
  markupPercent: string;
  weightGrams: string;
  serialNumbers: string;
  warrantyMonths: string;
  warrantyTerms: string;
}

const newIntakeRow = (): IntakeRow => ({
  description: '',
  quantity: '1',
  unitCost: '',
  markupPercent: '9',
  weightGrams: '0',
  serialNumbers: '',
  warrantyMonths: '0',
  warrantyTerms: '',
});

function messageFromError(error: unknown): string {
  return error instanceof Error ? error.message : 'The stock operation failed.';
}

function createIntakeIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `stock-intake-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

export const InventoryView: React.FC = () => {
  const api = getApiClient();
  const { confirm, dialog: confirmationDialog } = useConfirmAction();
  const [items, setItems] = useState<StockItem[]>([]);
  const [allocations, setAllocations] = useState<StockAllocation[]>([]);
  const [adjustments, setAdjustments] = useState<StockAdjustment[]>([]);
  const [serials,setSerials]=useState<StockSerial[]>([]);
  const [serialEventTypes,setSerialEventTypes]=useState<Record<string,StockSerialEventType>>({});
  const [serialEventNotes,setSerialEventNotes]=useState<Record<string,string>>({});
  const [serialEventRetries,setSerialEventRetries]=useState<Record<string,{fingerprint:string;key:string}>>({});
  const [reservations, setReservations] = useState<StockReservation[]>([]);
  const [reservationForm, setReservationForm] = useState<StockReservationInput>({ stockItemId: '', clientId: '', quantity: 1, reason: '', expiresAt: '' });
  const [reservationRetry, setReservationRetry] = useState<{ fingerprint: string; key: string } | null>(null);
  const [reservationReleaseReasons, setReservationReleaseReasons] = useState<Record<string,string>>({});
  const [reservationConversionKeys, setReservationConversionKeys] = useState<Record<string,string>>({});
  const [reversalReasons, setReversalReasons] = useState<Record<string, string>>({});
  const [clients, setClients] = useState<Client[]>([]);
  const [jobCards, setJobCards] = useState<Doc[]>([]);
  const [suppliers, setSuppliers] = useState<Supplier[]>([]);
  const [source, setSource] = useState<StockSource>('purchase');
  const [supplier, setSupplier] = useState('');
  const [supplierId, setSupplierId] = useState('');
  const [couriered, setCouriered] = useState(false);
  const [courierCost, setCourierCost] = useState('');
  const [courierAllocationBasis, setCourierAllocationBasis] = useState<'value' | 'quantity' | 'weight' | 'equal'>('value');
  const [rows, setRows] = useState<IntakeRow[]>([newIntakeRow()]);
  const [selectedClients, setSelectedClients] = useState<Record<string, string>>({});
  const [assignmentQuantities, setAssignmentQuantities] = useState<Record<string, string>>({});
  const [assignmentRetries, setAssignmentRetries] = useState<Record<string, { fingerprint: string; key: string }>>({});
  const [adjustmentKinds, setAdjustmentKinds] = useState<Record<string, StockAdjustmentKind>>({});
  const [adjustmentQuantities, setAdjustmentQuantities] = useState<Record<string, string>>({});
  const [adjustmentReasons, setAdjustmentReasons] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [intakeRetry, setIntakeRetry] = useState<{ fingerprint: string; key: string } | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const stockReservations = await api.listStockReservations();
      const [stockItems, activeClients, stockAllocations, stockAdjustments, activeSuppliers, activeJobCards, stockSerials] = await Promise.all([api.listStockItems(), api.listClients(), api.listStockAllocations(), api.listStockAdjustments(), api.listSuppliers(), api.listDocuments({type:'jobcard'}),api.listStockSerials()]);
      setItems(stockItems);
      setClients(activeClients);
      setJobCards(activeJobCards);
      setAllocations(stockAllocations);
      setAdjustments(stockAdjustments);
      setSerials(stockSerials);
      setReservations(stockReservations);
      setSuppliers(activeSuppliers);
      setReservationForm((current) => {
        const clientId=activeClients.some((client)=>client.id===current.clientId)?current.clientId:activeClients[0]?.id||'';
        return {...current,stockItemId:stockItems.some((item)=>item.id===current.stockItemId&&item.quantityAvailable>0)?current.stockItemId:stockItems.find((item)=>item.quantityAvailable>0)?.id||'',clientId,jobCardId:activeJobCards.some((job)=>job.id===current.jobCardId&&job.clientId===clientId)?current.jobCardId:undefined};
      });
      setError('');
    } catch (loadError) {
      setError(messageFromError(loadError));
    } finally {
      setLoading(false);
    }
  }, [api]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const updateRow = (index: number, patch: Partial<IntakeRow>) => {
    setRows((current) => current.map((row, rowIndex) => rowIndex === index ? { ...row, ...patch } : row));
  };

  const handleCreateIntake = async (event: React.FormEvent) => {
    event.preventDefault();
    setError('');
    setNotice('');

    if (source === 'purchase' && !supplier.trim()) {
      setError('Enter the shop or supplier for purchased stock.');
      return;
    }

    const intakeItems = rows.map((row) => ({
      description: row.description.trim(),
      quantity: Number(row.quantity),
      unitCostCents: parseRandsToCents(row.unitCost),
      markupPercent: Number(row.markupPercent),
      weightGrams: Number(row.weightGrams),
      serialNumbers: row.serialNumbers.split(/[\n,;]+/).map((serial)=>serial.trim()).filter(Boolean),
      warrantyMonths: Number(row.warrantyMonths),
      warrantyTerms: row.warrantyTerms.trim(),
    }));
    if (intakeItems.some((item) =>
      !item.description || !Number.isInteger(item.quantity) || item.quantity < 1 ||
      item.unitCostCents <= 0 || ![8, 9, 10].includes(item.markupPercent) || !Number.isInteger(item.warrantyMonths) || item.warrantyMonths<0 || item.warrantyMonths>120 || (item.serialNumbers.length>0&&item.serialNumbers.length!==item.quantity) || (item.serialNumbers.length===0&&(item.warrantyMonths>0||!!item.warrantyTerms))
    )) {
      setError('Check each item: description, quantity, cost, markup and warranty values must be valid. Serial-tracked items need exactly one serial number per unit; warranty details require serial tracking.');
      return;
    }

    const courierCostInput = courierCost.trim();
    const courierCostValue = couriered ? Number(courierCostInput) : 0;
    const courierCostCents = Math.round(courierCostValue * 100);
    if (couriered && (
      !courierCostInput ||
      !Number.isFinite(courierCostValue) ||
      courierCostValue < 0 ||
      !Number.isSafeInteger(courierCostCents)
    )) {
      setError('Enter a valid courier cost in rand, or enter 0 when delivery was free.');
      return;
    }

    const intakePayload = {
      source,
      supplier: supplier.trim(),
      supplierId: source === 'purchase' ? supplierId : '',
      couriered: source === 'purchase' && couriered,
      courierCostCents: source === 'purchase' ? courierCostCents : 0,
      items: intakeItems,
    };
    const fingerprint = JSON.stringify(intakePayload);
    const idempotencyKey = intakeRetry?.fingerprint === fingerprint ? intakeRetry.key : createIntakeIdempotencyKey();
    if (intakeRetry?.fingerprint !== fingerprint) {
      setIntakeRetry({ fingerprint, key: idempotencyKey });
    }

    setSaving(true);
    try {
      const created = await api.createStockIntake({ ...intakePayload, idempotencyKey });
      setIntakeRetry(null);
      setRows([newIntakeRow()]);
      setSupplier('');
      setSupplierId('');
      setCouriered(false);
      setCourierCost('');
      setNotice(`Recorded ${created.length} stock item${created.length === 1 ? '' : 's'}.`);
      await loadData();
    } catch (saveError) {
      setError(messageFromError(saveError));
    } finally {
      setSaving(false);
    }
  };

  const handleAssign = async (item: StockItem) => {
    setError('');
    setNotice('');
    const clientId = selectedClients[item.id] || '';
    const quantity = Number(assignmentQuantities[item.id] || '1');
    if (!clientId) {
      setError('Choose a client before assigning stock.');
      return;
    }
    if (!Number.isInteger(quantity) || quantity < 1 || quantity > item.quantityAvailable) {
      setError('Enter a quantity within the available stock.');
      return;
    }

    const fingerprint = JSON.stringify({ itemId: item.id, clientId, quantity });
    const retry = assignmentRetries[item.id];
    const idempotencyKey = retry?.fingerprint === fingerprint ? retry.key : createIntakeIdempotencyKey();
    if (retry?.fingerprint !== fingerprint) {
      setAssignmentRetries((current) => ({ ...current, [item.id]: { fingerprint, key: idempotencyKey } }));
    }

    setSaving(true);
    try {
      const result = await api.allocateStock(item.id, clientId, quantity, idempotencyKey);
      setAssignmentRetries((current) => {
        const next = { ...current };
        delete next[item.id];
        return next;
      });
      const client = clients.find((candidate) => candidate.id === clientId);
      setNotice(`${quantity} × ${item.description} added to ${client?.name || 'the client'}'s draft invoice.`);
      setAssignmentQuantities((current) => ({ ...current, [item.id]: '1' }));
      await loadData();
      if (result.document.status !== 'draft') {
        setError('The stock was assigned, but its invoice is not in draft status.');
      }
    } catch (assignError) {
      setError(messageFromError(assignError));
    } finally {
      setSaving(false);
    }
  };

  const handleReverseAllocation = async (allocation: StockAllocation) => {
    const reason = (reversalReasons[allocation.id] || '').trim();
    if (!reason) {
      setError('Enter a reason before reversing this stock allocation.');
      return;
    }
    if (!(await confirm({ title: 'Reverse stock allocation?', message: `Reverse ${allocation.quantity} × ${allocation.itemDescription} from ${allocation.clientName}'s draft invoice? This restores stock and removes the exact stock charges.`, confirmLabel: 'Reverse allocation', isDestructive: true }))) return;
    setSaving(true);
    setError('');
    setNotice('');
    try {
      const key = createIntakeIdempotencyKey();
      await api.reverseStockAllocation(allocation.id, reason, key);
      setNotice(`Reversed allocation for ${allocation.clientName}; stock has been restored.`);
      setReversalReasons((current) => ({ ...current, [allocation.id]: '' }));
      await loadData();
    } catch (reverseError) {
      setError(messageFromError(reverseError));
    } finally {
      setSaving(false);
    }
  };

  const handleAdjustStock = async (item: StockItem) => {
    const kind = adjustmentKinds[item.id] || 'damaged';
    const entered = Number(adjustmentQuantities[item.id] || '0');
    const reason = (adjustmentReasons[item.id] || '').trim();
    if (!Number.isInteger(entered) || entered === 0 || (kind !== 'stock_count' && entered < 1)) {
      setError(kind === 'stock_count' ? 'Enter a non-zero signed stock-count difference.' : 'Enter the number of units to write off.');
      return;
    }
    if (!reason) { setError('Enter a reason for the stock adjustment.'); return; }
    const quantityDelta = kind === 'stock_count' ? entered : -entered;
    if (!(await confirm({ title: 'Confirm stock adjustment?', message: `Record ${kind.replace('_', ' ')} adjustment of ${quantityDelta > 0 ? '+' : ''}${quantityDelta} for ${item.description}?`, confirmLabel: 'Apply adjustment', isDestructive: true }))) return;
    setSaving(true); setError(''); setNotice('');
    try {
      const result = await api.adjustStock(item.id, { kind, quantityDelta, reason, idempotencyKey: createIntakeIdempotencyKey() });
      setNotice(`Stock adjusted: ${result.adjustment.quantityBefore} → ${result.adjustment.quantityAfter} units for ${item.description}.`);
      setAdjustmentQuantities((current) => ({ ...current, [item.id]: '' }));
      setAdjustmentReasons((current) => ({ ...current, [item.id]: '' }));
      await loadData();
    } catch (adjustError) { setError(messageFromError(adjustError)); }
    finally { setSaving(false); }
  };

  const handleCreateReservation = async () => {
    const reason=reservationForm.reason.trim();
    const selectedItem=items.find((item)=>item.id===reservationForm.stockItemId);
    if(!selectedItem||!reservationForm.clientId||!reason||!Number.isInteger(reservationForm.quantity)||reservationForm.quantity<1||reservationForm.quantity>selectedItem.quantityAvailable){setError('Choose available stock and a client, enter a quantity within availability and provide a reason.');return;}
    const payload:StockReservationInput={...reservationForm,reason,expiresAt:reservationForm.expiresAt?new Date(reservationForm.expiresAt).toISOString():undefined};
    const fingerprint=JSON.stringify(payload);
    const key=reservationRetry?.fingerprint===fingerprint?reservationRetry.key:createIntakeIdempotencyKey();
    if(reservationRetry?.fingerprint!==fingerprint)setReservationRetry({fingerprint,key});
    setSaving(true);setError('');setNotice('');
    try{
      const reservation=await api.createStockReservation(payload,key);
      setReservationRetry(null);
      setReservationForm((current)=>({...current,quantity:1,reason:'',expiresAt:''}));
      setNotice(`Reserved ${reservation.quantity} × ${reservation.itemDescription} for ${reservation.clientName}. The quantity is unavailable to other clients until release or expiry.`);
      await loadData();
    }catch(reserveError){setError(messageFromError(reserveError));}
    finally{setSaving(false);}
  };

  const handleReleaseReservation = async (reservation:StockReservation) => {
    const note=(reservationReleaseReasons[reservation.id]||'').trim();
    if(!note){setError('Enter a reason before releasing this reservation.');return;}
    setSaving(true);setError('');setNotice('');
    try{
      await api.setStockReservationStatus(reservation.id,'released',note);
      setReservationReleaseReasons((current)=>({...current,[reservation.id]:''}));
      setNotice(`Released ${reservation.quantity} × ${reservation.itemDescription}; the stock is available again.`);
      await loadData();
    }catch(releaseError){setError(messageFromError(releaseError));}
    finally{setSaving(false);}
  };

  const handleConvertReservation = async (reservation:StockReservation) => {
    if (!(await confirm({ title: 'Convert stock reservation?', message: `Convert ${reservation.quantity} × ${reservation.itemDescription} into ${reservation.clientName}'s draft invoice?`, confirmLabel: 'Convert reservation' }))) return;
    const key=reservationConversionKeys[reservation.id]||createIntakeIdempotencyKey();
    setReservationConversionKeys((current)=>({...current,[reservation.id]:key}));
    setSaving(true);setError('');setNotice('');
    try{
      const result=await api.convertStockReservation(reservation.id,key);
      setReservationConversionKeys((current)=>{const next={...current};delete next[reservation.id];return next;});
      setNotice(`Converted reservation to a stock allocation on ${result.allocation.document.number||'the client draft invoice'}.`);
      await loadData();
    }catch(convertError){setError(messageFromError(convertError));}
    finally{setSaving(false);}
  };

  const handleSerialEvent = async (serial:StockSerial) => {
    const eventType=serialEventTypes[serial.id]||'warranty_claim_opened';
    const note=(serialEventNotes[serial.id]||'').trim();
    if(!note){setError('Enter a note for the serial warranty or repair event.');return;}
    const fingerprint=JSON.stringify({eventType,note});
    const retry=serialEventRetries[serial.id];
    const key=retry?.fingerprint===fingerprint?retry.key:createIntakeIdempotencyKey();
    if(retry?.fingerprint!==fingerprint)setSerialEventRetries((current)=>({...current,[serial.id]:{fingerprint,key}}));
    setSaving(true);setError('');setNotice('');
    try{
      const updated=await api.recordStockSerialEvent(serial.id,{eventType,note},key);
      setSerialEventRetries((current)=>{const next={...current};delete next[serial.id];return next;});
      setNotice(`Recorded ${eventType.replaceAll('_',' ')} for serial ${updated.serialNumber}.`);
      setSerialEventNotes((current)=>({...current,[serial.id]:''}));
      await loadData();
    }catch(eventError){setError(messageFromError(eventError));}
    finally{setSaving(false);}
  };

  const availableUnits = items.reduce((total, item) => total + item.quantityAvailable, 0);
  const allocatedUnits = allocations.filter((allocation) => !allocation.reversedAt).reduce((total, allocation) => total + allocation.quantity, 0);

  return (
    <div className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
      <header className="mb-6 flex items-start gap-3">
        <div className="rounded-lg bg-indigo-100 p-2 text-indigo-700">
          <Package className="h-6 w-6" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Stock &amp; Inventory</h1>
          <p className="mt-1 text-sm text-slate-600">Record purchases or stock on hand, then assign items to clients.</p>
        </div>
      </header>

      {(error || notice) && (
        <div
          role={error ? 'alert' : 'status'}
          className={`mb-5 rounded-md border px-4 py-3 text-sm ${
            error ? 'border-red-200 bg-red-50 text-red-800' : 'border-green-200 bg-green-50 text-green-800'
          }`}
        >
          {error || notice}
        </div>
      )}

      <section className="mb-6 grid gap-4 sm:grid-cols-3">
        <div className="rounded-lg border border-slate-200 bg-white p-4 shadow-sm">
          <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Stock entries</p>
          <p className="mt-1 text-2xl font-bold text-slate-900">{items.length}</p>
        </div>
        <div className="rounded-lg border border-slate-200 bg-white p-4 shadow-sm">
          <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Units available</p>
          <p className="mt-1 text-2xl font-bold text-slate-900">{availableUnits}</p>
        </div>
        <div className="rounded-lg border border-slate-200 bg-white p-4 shadow-sm">
          <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Units assigned</p>
          <p className="mt-1 text-2xl font-bold text-slate-900">{allocatedUnits}</p>
        </div>
      </section>

      <section className="mb-8 rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
        <h2 className="mb-4 text-lg font-semibold text-slate-900">Record stock intake</h2>
        <form onSubmit={handleCreateIntake} className="space-y-5">
          <div className="grid gap-4 sm:grid-cols-2">
            <label className="block text-sm font-medium text-slate-700">
              Stock source
              <select
                value={source}
                onChange={(event) => {
                  const nextSource = event.target.value as StockSource;
                  setSource(nextSource);
                  if (nextSource === 'on_hand') {
                    setSupplier('');
                    setSupplierId('');
                    setCouriered(false);
                    setCourierCost('');
                  }
                }}
                className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm"
              >
                <option value="purchase">New purchase</option>
                <option value="on_hand">Stock already on hand</option>
              </select>
            </label>
            {source === 'purchase' && (
              <label className="block text-sm font-medium text-slate-700">
                Existing supplier
                <select
                  value={supplierId}
                  onChange={(event) => {
                    const nextId = event.target.value;
                    setSupplierId(nextId);
                    setSupplier(suppliers.find((item) => item.id === nextId)?.name || '');
                  }}
                  disabled={saving}
                  className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm"
                >
                  <option value="">New supplier (enter name below)</option>
                  {suppliers.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
                </select>
                <span className="mt-1 block text-xs font-normal text-slate-500">Choose an active supplier to link this purchase, or enter a new supplier name below.</span>
              </label>
            )}
            <label className="block text-sm font-medium text-slate-700">
              Supplier or shop {source === 'purchase' ? <span className="text-red-600">*</span> : <span className="text-slate-500">(optional)</span>}
              <input
                value={supplier}
                onChange={(event) => { setSupplier(event.target.value); setSupplierId(''); }}
                required={source === 'purchase'}
                disabled={source === 'purchase' && Boolean(supplierId)}
                className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm disabled:bg-slate-100 disabled:text-slate-500"
                placeholder="Where the stock was bought"
              />
            </label>
          </div>

          {source === 'purchase' && (
            <div className="grid gap-4 sm:grid-cols-2">
              <label className="flex items-center gap-2 text-sm font-medium text-slate-700">
                <input
                  type="checkbox"
                  checked={couriered}
                  onChange={(event) => {
                    setCouriered(event.target.checked);
                    if (!event.target.checked) setCourierCost('');
                  }}
                  className="h-4 w-4 rounded border-slate-300 text-indigo-600"
                />
                This purchase was couriered
              </label>
              {couriered && (
                <label className="block text-sm font-medium text-slate-700">
                  Courier cost (R)
                  <input
                    type="number"
                    min="0"
                    step="0.01"
                    value={courierCost}
                    onChange={(event) => setCourierCost(event.target.value)}
                    className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                    placeholder="0.00"
                  />
                </label>
              )}
            </div>
          )}

          <div className="space-y-3">
            <div className="hidden grid-cols-[minmax(12rem,2fr)_6rem_8rem_8rem_auto] gap-3 text-xs font-semibold uppercase tracking-wide text-slate-500 md:grid">
              <span>Item</span><span>Quantity</span><span>Unit cost (R)</span><span>Markup</span><span />
            </div>
            {rows.map((row, index) => (
              <div key={index} className="grid gap-3 rounded-md border border-slate-200 p-3 md:grid-cols-[minmax(12rem,2fr)_6rem_8rem_8rem_auto] md:items-end md:border-0 md:p-0">
                <label className="block text-xs font-semibold text-slate-500 md:text-sm md:text-slate-700">
                  Item description
                  <input
                    value={row.description}
                    onChange={(event) => updateRow(index, { description: event.target.value })}
                    className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"
                    placeholder="e.g. 1TB SSD"
                    required
                  />
                </label>
                <label className="block text-xs font-semibold text-slate-500 md:text-sm md:text-slate-700">
                  Quantity
                  <input
                    type="number"
                    min="1"
                    step="1"
                    value={row.quantity}
                    onChange={(event) => updateRow(index, { quantity: event.target.value })}
                    className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"
                    required
                  />
                </label>
                <label className="block text-xs font-semibold text-slate-500 md:text-sm md:text-slate-700">
                  Unit cost (R)
                  <input
                    type="number"
                    min="0.01"
                    step="0.01"
                    value={row.unitCost}
                    onChange={(event) => updateRow(index, { unitCost: event.target.value })}
                    className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal"
                    placeholder="0.00"
                    required
                  />
                </label>
                <label className="block text-xs font-semibold text-slate-500 md:text-sm md:text-slate-700">
                  Markup
                  <select
                    value={row.markupPercent}
                    onChange={(event) => updateRow(index, { markupPercent: event.target.value })}
                    className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-normal"
                  >
                    <option value="8">8%</option>
                    <option value="9">9%</option>
                    <option value="10">10%</option>
                  </select>
                </label>
                <button
                  type="button"
                  onClick={() => setRows((current) => current.filter((_, rowIndex) => rowIndex !== index))}
                  disabled={rows.length === 1}
                  className="inline-flex h-9 items-center justify-center rounded-md border border-slate-300 px-3 text-slate-600 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                  aria-label="Remove item"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
                <div className="grid gap-3 md:col-span-5 md:grid-cols-[minmax(0,2fr)_8rem_minmax(0,2fr)]">
                  <label className="block text-xs font-semibold text-slate-600">Serial numbers (optional, one per unit)
                    <textarea rows={2} value={row.serialNumbers} onChange={(event)=>updateRow(index,{serialNumbers:event.target.value})} placeholder="Paste serials separated by lines, commas or semicolons" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-xs font-normal" />
                  </label>
                  <label className="block text-xs font-semibold text-slate-600">Warranty months
                    <input type="number" min="0" max="120" step="1" value={row.warrantyMonths} onChange={(event)=>updateRow(index,{warrantyMonths:event.target.value})} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
                  </label>
                  <label className="block text-xs font-semibold text-slate-600">Warranty terms
                    <input value={row.warrantyTerms} maxLength={300} onChange={(event)=>updateRow(index,{warrantyTerms:event.target.value})} placeholder="e.g. Manufacturer warranty" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal" />
                  </label>
                </div>
              </div>
            ))}
            <button
              type="button"
              onClick={() => setRows((current) => [...current, newIntakeRow()])}
              className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-sm font-semibold text-indigo-700 hover:bg-indigo-50"
            >
              <Plus className="h-4 w-4" /> Add another item to this intake
            </button>
          </div>

          {couriered && (
            <p className="text-xs text-slate-500">
              Courier cost is split between these items according to their purchase cost and included in client prices.
            </p>
          )}
          <div className="flex justify-end">
            <button
              type="submit"
              disabled={saving}
              className="rounded-md bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-500 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {saving ? 'Saving…' : 'Save stock intake'}
            </button>
          </div>
        </form>
      </section>

      <section className="rounded-lg border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-200 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Inventory</h2>
          <p className="mt-1 text-sm text-slate-500">Assigning stock reduces its available quantity and updates a draft invoice for the client.</p>
        </div>
        {loading ? (
          <p className="px-5 py-8 text-sm text-slate-500">Loading inventory…</p>
        ) : items.length === 0 ? (
          <p className="px-5 py-8 text-sm text-slate-500">No stock recorded yet. Add a purchase or enter stock you already have.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-200 text-sm">
              <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="px-4 py-3">Item</th>
                  <th className="px-4 py-3">Source / supplier</th>
                  <th className="px-4 py-3">Cost / courier share</th>
                  <th className="px-4 py-3">Markup</th>
                  <th className="px-4 py-3">Available</th>
                  <th className="px-4 py-3">Assign to client</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {items.map((item) => (
                  <React.Fragment key={item.id}>
                  <tr key={item.id} className="align-top">
                    <td className="px-4 py-3">
                      <p className="font-semibold text-slate-900">{item.description}</p>
                      <p className="mt-1 text-xs text-slate-500">{item.quantityReceived} on hand · {item.createdAt.slice(0, 10)}</p>
                    </td>
                    <td className="px-4 py-3 text-slate-700">
                      <p>{item.source === 'purchase' ? 'Purchase' : 'On hand'}</p>
                      <p className="mt-1 text-xs text-slate-500">{item.supplier || 'Supplier not recorded'}</p>
                      <p className="text-xs text-slate-500">{item.couriered ? 'Couriered' : 'Not couriered'}</p>
                    </td>
                    <td className="px-4 py-3 text-slate-700">
                      <p>{formatCents(item.unitCostCents)} per unit</p>
                      <p className="mt-1 text-xs text-slate-500">Courier allocated: {formatCents(item.courierAllocatedCents)}</p>
                    </td>
                    <td className="px-4 py-3 text-slate-700">{item.markupPercent}%</td>
                    <td className="px-4 py-3">
                      <span className={`font-semibold ${item.quantityAvailable ? 'text-emerald-700' : 'text-slate-500'}`}>
                        {item.quantityAvailable} / {item.quantityReceived}
                      </span>
                    </td>
                    <td className="min-w-64 px-4 py-3">
                      {item.quantityAvailable > 0 ? (
                        <div className="flex flex-wrap gap-2">
                          <select
                            value={selectedClients[item.id] || ''}
                            onChange={(event) => setSelectedClients((current) => ({ ...current, [item.id]: event.target.value }))}
                            className="min-w-36 flex-1 rounded-md border border-slate-300 bg-white px-2 py-1.5 text-xs"
                            aria-label={`Client for ${item.description}`}
                          >
                            <option value="">Choose client</option>
                            {clients.map((client) => <option key={client.id} value={client.id}>{client.name}</option>)}
                          </select>
                          <input
                            type="number"
                            min="1"
                            max={item.quantityAvailable}
                            value={assignmentQuantities[item.id] || '1'}
                            onChange={(event) => setAssignmentQuantities((current) => ({ ...current, [item.id]: event.target.value }))}
                            className="w-16 rounded-md border border-slate-300 px-2 py-1.5 text-xs"
                            aria-label={`Quantity of ${item.description}`}
                          />
                          <button
                            type="button"
                            onClick={() => void handleAssign(item)}
                            disabled={saving || clients.length === 0}
                            className="rounded-md bg-slate-900 px-3 py-1.5 text-xs font-semibold text-white hover:bg-slate-700 disabled:cursor-not-allowed disabled:opacity-50"
                          >
                            Assign
                          </button>
                        </div>
                      ) : (
                        <span className="text-xs text-slate-500">Out of stock</span>
                      )}
                    </td>
                  </tr>
                  <tr key={item.id + '-adjustment'} className="bg-slate-50/70">
                    <td colSpan={6} className="px-4 pb-4 pt-1">
                      <div className="grid gap-2 sm:grid-cols-[10rem_8rem_minmax(12rem,1fr)_auto] sm:items-end">
                        <label className="block text-xs font-medium text-slate-600">
                          Adjustment type
                          <select value={adjustmentKinds[item.id] || 'damaged'} onChange={(event) => setAdjustmentKinds((current) => ({ ...current, [item.id]: event.target.value as StockAdjustmentKind }))} disabled={saving} className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-2 py-1.5 text-xs">
                            <option value="damaged">Damaged</option>
                            <option value="lost">Lost</option>
                            <option value="internal_use">Internal use</option>
                            <option value="stock_count">Stock count correction</option>
                          </select>
                        </label>
                        <label className="block text-xs font-medium text-slate-600">
                          {adjustmentKinds[item.id] === 'stock_count' ? 'Signed difference' : 'Units to write off'}
                          <input type="number" step="1" value={adjustmentQuantities[item.id] || ''} onChange={(event) => setAdjustmentQuantities((current) => ({ ...current, [item.id]: event.target.value }))} placeholder={adjustmentKinds[item.id] === 'stock_count' ? '+/- units' : 'Units'} className="mt-1 block w-full rounded-md border border-slate-300 px-2 py-1.5 text-xs" aria-label={`Adjustment quantity for ${item.description}`} />
                        </label>
                        <label className="block text-xs font-medium text-slate-600">
                          Reason (required)
                          <input maxLength={300} value={adjustmentReasons[item.id] || ''} onChange={(event) => setAdjustmentReasons((current) => ({ ...current, [item.id]: event.target.value }))} placeholder="Explain the stock movement" className="mt-1 block w-full rounded-md border border-slate-300 px-2 py-1.5 text-xs" aria-label={`Adjustment reason for ${item.description}`} />
                        </label>
                        <button type="button" onClick={() => void handleAdjustStock(item)} disabled={saving} className="rounded-md border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100 disabled:opacity-50">Adjust stock</button>
                      </div>
                    </td>
                  </tr>
                  </React.Fragment>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section className="mt-8 rounded-lg border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-200 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Customer stock reservations</h2>
          <p className="mt-1 text-sm text-slate-500">Hold stock for a client or upcoming repair without creating an invoice. Reservations expire automatically when an expiry time is set.</p>
        </div>
        <div className="grid gap-3 border-b border-slate-100 bg-slate-50 p-4 sm:grid-cols-2 lg:grid-cols-6">
          <label className="lg:col-span-2"><span className="block text-xs font-medium text-slate-600">Stock item *</span><select className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-2 py-2 text-xs" value={reservationForm.stockItemId} onChange={(event)=>setReservationForm((current)=>({...current,stockItemId:event.target.value}))}><option value="">Choose stock…</option>{items.filter((item)=>item.quantityAvailable>0).map((item)=><option key={item.id} value={item.id}>{item.description} · {item.quantityAvailable} available</option>)}</select></label>
          <label className="lg:col-span-2"><span className="block text-xs font-medium text-slate-600">Client *</span><select className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-2 py-2 text-xs" value={reservationForm.clientId} onChange={(event)=>setReservationForm((current)=>({...current,clientId:event.target.value,jobCardId:''}))}><option value="">Choose client…</option>{clients.map((client)=><option key={client.id} value={client.id}>{client.name}</option>)}</select></label>
          <label><span className="block text-xs font-medium text-slate-600">Quantity *</span><input type="number" min="1" max={items.find((item)=>item.id===reservationForm.stockItemId)?.quantityAvailable||1} step="1" value={reservationForm.quantity} onChange={(event)=>setReservationForm((current)=>({...current,quantity:Math.max(1,Number.parseInt(event.target.value,10)||1)}))} className="mt-1 block w-full rounded-md border border-slate-300 px-2 py-2 text-xs" /></label>
          <label><span className="block text-xs font-medium text-slate-600">Expires (optional)</span><input type="datetime-local" value={reservationForm.expiresAt||''} onChange={(event)=>setReservationForm((current)=>({...current,expiresAt:event.target.value}))} className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-2 py-2 text-xs" /></label>
          <label className="sm:col-span-2 lg:col-span-2"><span className="block text-xs font-medium text-slate-600">Job card (optional)</span><select value={reservationForm.jobCardId||''} onChange={(event)=>setReservationForm((current)=>({...current,jobCardId:event.target.value||undefined}))} className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-2 py-2 text-xs"><option value="">Client only</option>{jobCards.filter((job)=>job.clientId===reservationForm.clientId).map((job)=><option key={job.id} value={job.id}>{job.number||('Draft job card · '+job.createdAt.slice(0,10))} · {job.status}</option>)}</select></label>
          <label className="sm:col-span-2 lg:col-span-3"><span className="block text-xs font-medium text-slate-600">Reservation reason *</span><input maxLength={300} value={reservationForm.reason} onChange={(event)=>setReservationForm((current)=>({...current,reason:event.target.value}))} placeholder="Client accepted quote, awaiting deposit, part ordered for repair…" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-xs" /></label>
          <div className="flex items-end"><button type="button" onClick={()=>void handleCreateReservation()} disabled={saving||!items.some((item)=>item.quantityAvailable>0)||clients.length===0} className="w-full rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white hover:bg-indigo-500 disabled:opacity-50">Reserve stock</button></div>
        </div>
        {reservations.length===0 ? <p className="px-5 py-6 text-sm text-slate-500">No customer stock reservations recorded.</p> : <div className="divide-y divide-slate-100">{reservations.map((reservation)=>(
          <article key={reservation.id} className="grid gap-3 px-5 py-4 lg:grid-cols-[minmax(0,1fr)_minmax(260px,360px)]">
            <div>
              <div className="flex flex-wrap items-center gap-2"><strong className="text-sm text-slate-900">{reservation.quantity} × {reservation.itemDescription}</strong><span className={"rounded-full px-2 py-0.5 text-[10px] font-semibold "+(reservation.status==='reserved'?'bg-amber-50 text-amber-800':reservation.status==='converted'?'bg-emerald-50 text-emerald-700':'bg-slate-100 text-slate-600')}>{reservation.status}</span></div>
              <p className="mt-1 text-xs text-slate-600">{reservation.clientName}{reservation.jobCardNumber ? ' · Job '+reservation.jobCardNumber : ''} · {reservation.reason}</p>
              <p className="mt-1 text-[10px] text-slate-500">{reservation.expiresAt ? 'Expires '+new Date(reservation.expiresAt).toLocaleString() : 'No expiry set'} · Created {new Date(reservation.createdAt).toLocaleDateString()}</p>
              {reservation.allocationId&&<p className="mt-1 text-[10px] font-semibold text-emerald-700">Converted to allocation {reservation.allocationId}</p>}
              <div className="mt-2 space-y-1">{reservation.events.map((event)=><p key={event.id} className="text-[10px] text-slate-500"><strong className="text-slate-700">{event.toStatus}</strong> · {event.note} · {new Date(event.occurredAt).toLocaleString()}</p>)}</div>
            </div>
            {reservation.status==='reserved'&&<div className="flex flex-wrap items-end gap-2">
              <label className="min-w-40 flex-1"><span className="block text-xs font-medium text-slate-600">Release reason</span><input maxLength={1000} value={reservationReleaseReasons[reservation.id]||''} onChange={(event)=>setReservationReleaseReasons((current)=>({...current,[reservation.id]:event.target.value}))} placeholder="Client cancelled / no deposit…" className="mt-1 block w-full rounded-md border border-slate-300 px-2 py-2 text-xs" /></label>
              <button type="button" onClick={()=>void handleReleaseReservation(reservation)} disabled={saving||!reservationReleaseReasons[reservation.id]?.trim()} className="rounded-md border border-rose-200 bg-rose-50 px-3 py-2 text-xs font-semibold text-rose-700 disabled:opacity-50">Release</button>
              <button type="button" onClick={()=>void handleConvertReservation(reservation)} disabled={saving} className="rounded-md bg-emerald-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">Convert to allocation</button>
            </div>}
          </article>
        ))}</div>}
      </section>

      <section className="mt-8 rounded-lg border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-200 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Serial numbers, warranty &amp; repairs</h2>
          <p className="mt-1 text-sm text-slate-500">Each serialized unit has its own allocation, supplier-return and warranty history. Warranty events are permanently audited.</p>
        </div>
        {serials.length===0 ? <p className="px-5 py-6 text-sm text-slate-500">No serialized units recorded. Add serial numbers during a stock intake to enable unit-level tracking.</p> : (
          <div className="divide-y divide-slate-100">
            {serials.map((serial)=>(
              <article key={serial.id} className="space-y-3 px-5 py-4">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <p className="text-sm font-semibold text-slate-900">{serial.itemDescription} · <span className="font-mono">{serial.serialNumber}</span></p>
                    <p className="mt-1 text-xs text-slate-600">Stock: {serial.status.replaceAll('_',' ')} · Warranty: {serial.warrantyStatus.replaceAll('_',' ')}{serial.warrantyEnd ? ` · Expires ${new Date(serial.warrantyEnd).toLocaleDateString()}` : ''}</p>
                    {serial.warrantyTerms&&<p className="mt-1 text-xs text-slate-500">{serial.warrantyTerms}</p>}
                  </div>
                  <span className="text-[10px] text-slate-500">Received {new Date(serial.createdAt).toLocaleDateString()}</span>
                </div>
                <div className="grid gap-2 md:grid-cols-[12rem_minmax(0,1fr)_auto]">
                  <select aria-label={`Warranty event for ${serial.serialNumber}`} value={serialEventTypes[serial.id]||'warranty_claim_opened'} onChange={(event)=>setSerialEventTypes((current)=>({...current,[serial.id]:event.target.value as StockSerialEventType}))} className="rounded-md border border-slate-300 bg-white px-2 py-2 text-xs">
                    <option value="warranty_claim_opened">Open warranty claim</option><option value="repair_sent">Send for repair</option><option value="repair_returned">Repair returned</option><option value="replacement_received">Replacement received</option><option value="failed">Mark failed</option><option value="warranty_closed">Close warranty case</option><option value="note">Add note</option>
                  </select>
                  <input aria-label={`Warranty or repair note for ${serial.serialNumber}`} maxLength={1000} value={serialEventNotes[serial.id]||''} onChange={(event)=>setSerialEventNotes((current)=>({...current,[serial.id]:event.target.value}))} placeholder="Describe the fault, repair, replacement or outcome" className="rounded-md border border-slate-300 px-3 py-2 text-xs" />
                  <button type="button" onClick={()=>void handleSerialEvent(serial)} disabled={saving||!(serialEventNotes[serial.id]||'').trim()} className="rounded-md bg-indigo-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">Record event</button>
                </div>
                <details className="text-xs">
                  <summary className="cursor-pointer font-semibold text-slate-600">View unit history ({serial.events.length})</summary>
                  <div className="mt-2 space-y-1 border-l-2 border-slate-200 pl-3">
                    {serial.events.slice().reverse().map((event)=><p key={event.id} className="text-slate-600"><strong className="text-slate-800">{event.eventType.replaceAll('_',' ')}</strong> · {event.note} · {new Date(event.occurredAt).toLocaleString()}</p>)}
                  </div>
                </details>
              </article>
            ))}
          </div>
        )}
      </section>

      <section className="mt-8 rounded-lg border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-200 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Stock adjustment history</h2>
          <p className="mt-1 text-sm text-slate-500">Write-offs and physical count corrections are permanent audit records.</p>
        </div>
        {adjustments.length === 0 ? (
          <p className="px-5 py-6 text-sm text-slate-500">No stock adjustments recorded.</p>
        ) : (
          <div className="divide-y divide-slate-100">
            {adjustments.map((adjustment) => (
              <div key={adjustment.id} className="grid gap-1 px-5 py-3 sm:grid-cols-[minmax(0,1fr)_auto]">
                <div>
                  <p className="text-sm font-semibold text-slate-900">{items.find((item) => item.id === adjustment.stockItemId)?.description || 'Stock item'} · {adjustment.kind.replace('_', ' ')}</p>
                  <p className="mt-1 text-xs text-slate-600">{adjustment.reason}</p>
                  <p className="mt-1 text-xs text-slate-500">{adjustment.createdAt.slice(0, 10)} · {adjustment.quantityBefore} before → {adjustment.quantityAfter} after</p>
                </div>
                <p className={`text-sm font-semibold tabular-nums ${adjustment.quantityDelta < 0 ? 'text-rose-700' : 'text-emerald-700'}`}>{adjustment.quantityDelta > 0 ? '+' : ''}{adjustment.quantityDelta} units</p>
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="mt-8 rounded-lg border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-200 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Allocation history</h2>
          <p className="mt-1 text-sm text-slate-500">Original allocations remain in the audit trail. Reversal is available only while the linked invoice is still an unchanged, unpaid draft.</p>
        </div>
        {allocations.length === 0 ? (
          <p className="px-5 py-6 text-sm text-slate-500">No stock allocations recorded yet.</p>
        ) : (
          <div className="divide-y divide-slate-100">
            {allocations.map((allocation) => (
              <div key={allocation.id} className="grid gap-3 px-5 py-4 md:grid-cols-[minmax(0,1fr)_minmax(280px,420px)] md:items-center">
                <div>
                  <p className="text-sm font-semibold text-slate-900">{allocation.quantity} × {allocation.itemDescription}</p>
                  <p className="mt-1 text-xs text-slate-600">{allocation.clientName} · {allocation.invoiceNumber || 'Draft invoice'} · {allocation.createdAt.slice(0, 10)}</p>
                  <p className="mt-1 text-xs text-slate-500">Courier share: {formatCents(allocation.courierCostCents)}</p>
                  {allocation.reversedAt && <p className="mt-1 text-xs font-semibold text-amber-700">Reversed {allocation.reversedAt.slice(0, 10)}</p>}
                </div>
                {allocation.reversedAt ? (
                  <span className="text-xs text-slate-500">Reversal recorded. Original allocation retained.</span>
                ) : (
                  <div className="flex flex-wrap gap-2">
                    <input
                      value={reversalReasons[allocation.id] || ''}
                      onChange={(event) => setReversalReasons((current) => ({ ...current, [allocation.id]: event.target.value }))}
                      maxLength={300}
                      placeholder="Reason for reversal"
                      aria-label={`Reason for reversing ${allocation.itemDescription} allocation`}
                      className="min-w-48 flex-1 rounded-md border border-slate-300 px-3 py-2 text-xs"
                    />
                    <button
                      type="button"
                      onClick={() => void handleReverseAllocation(allocation)}
                      disabled={saving || !reversalReasons[allocation.id]?.trim()}
                      className="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-xs font-semibold text-amber-800 hover:bg-amber-100 disabled:cursor-not-allowed disabled:opacity-50"
                    >
                      Reverse allocation
                    </button>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </section>
      {confirmationDialog}
    </div>
  );
};
