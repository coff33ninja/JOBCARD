import React, { useEffect, useState } from 'react';
import { X, CreditCard, AlertCircle } from 'lucide-react';
import { Doc, Cents } from '../api/types.ts';
import { formatCents, parseRandsToCents } from '../domain/money.ts';
import { getTodayISO } from '../domain/dates.ts';
import { paidSum } from '../domain/payments.ts';
import { useAccessibleDialog } from './useAccessibleDialog.ts';

export interface PaymentModalProps {
  isOpen: boolean;
  onClose: () => void;
  doc: Doc;
  onSubmit: (payment: { date: string; amountCents: Cents; method: string; reference: string; idempotencyKey: string }) => Promise<string>;
  onUploadProof: (paymentId: string, file: File) => Promise<void>;
}

const createPaymentIdempotencyKey = () => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `payment-${Date.now()}-${Math.random().toString(36).slice(2)}`;
};

export const PaymentModal: React.FC<PaymentModalProps> = ({
  isOpen,
  onClose,
  doc,
  onSubmit,
  onUploadProof,
}) => {
  const [date, setDate] = useState(getTodayISO());
  const [amountStr, setAmountStr] = useState('');
  const [method, setMethod] = useState('EFT');
  const [reference, setReference] = useState('');
  const [idempotencyKey, setIdempotencyKey] = useState(createPaymentIdempotencyKey);
  const [error, setError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [proofFile, setProofFile] = useState<File | null>(null);
  const [pendingPaymentId, setPendingPaymentId] = useState<string | null>(null);

  useEffect(() => {
    if (!pendingPaymentId) setIdempotencyKey(createPaymentIdempotencyKey());
  }, [date, amountStr, method, reference, pendingPaymentId]);
  useEffect(() => {
    if (!isOpen) { setPendingPaymentId(null); setProofFile(null); setError(null); }
  }, [isOpen]);

  const dialogRef = useAccessibleDialog<HTMLDivElement>(isOpen, onClose, isSubmitting);

  if (!isOpen) return null;

  const currentPaid = paidSum(doc.payments);
  const balanceCents = doc.totalCents - currentPaid;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    const enteredCents = parseRandsToCents(amountStr);
    if (!pendingPaymentId && enteredCents <= 0) {
      setError('Please enter a payment amount greater than R0.00');
      return;
    }

    if (!pendingPaymentId && enteredCents > balanceCents) {
      setError(`Payment (${formatCents(enteredCents)}) cannot exceed the outstanding balance of ${formatCents(balanceCents)}`);
      return;
    }

    let paymentRecorded = Boolean(pendingPaymentId);
    try {
      setIsSubmitting(true);
      let paymentId = pendingPaymentId;
      if (!paymentId) {
        paymentId = await onSubmit({
          date,
          amountCents: enteredCents,
          method,
          reference: reference.trim(),
          idempotencyKey,
        });
        setPendingPaymentId(paymentId);
        paymentRecorded = true;
      }
      if (proofFile) await onUploadProof(paymentId, proofFile);
      setIdempotencyKey(createPaymentIdempotencyKey());
      onClose();
    } catch (err: unknown) {
      const detail = err instanceof Error ? err.message : 'The operation failed';
      setError(paymentRecorded ? `Payment is already recorded, but its proof was not uploaded: ${detail}. Retry the proof upload or close this dialog and attach it from payment history.` : detail);
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 backdrop-blur-xs p-4">
      <div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="payment-dialog-title"
        aria-describedby="payment-dialog-balance"
        aria-busy={isSubmitting}
        tabIndex={-1}
        className="bg-white rounded-lg shadow-xl border border-slate-200 w-full max-w-md overflow-hidden animate-in fade-in zoom-in-95 duration-150"
      >
        <div className="flex items-center justify-between px-5 py-4 border-b border-slate-100 bg-slate-50/50">
          <div className="flex items-center gap-2">
            <CreditCard className="w-5 h-5 text-indigo-600" />
            <h2 id="payment-dialog-title" className="text-base font-semibold text-slate-800">Record Payment</h2>
          </div>
          <button
            onClick={onClose}
            disabled={isSubmitting}
            aria-label="Close payment dialog"
            className="text-slate-400 hover:text-slate-600 p-1 rounded-md"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="p-5 space-y-4 text-sm">
          <div id="payment-dialog-balance" className="bg-slate-50 p-3 rounded-md border border-slate-200 flex justify-between items-center text-xs">
            <div>
              <span className="text-slate-500 block">Invoice Total:</span>
              <span className="font-mono font-semibold text-slate-800">{formatCents(doc.totalCents)}</span>
            </div>
            <div>
              <span className="text-slate-500 block">Already Paid:</span>
              <span className="font-mono font-medium text-emerald-700">{formatCents(currentPaid)}</span>
            </div>
            <div>
              <span className="text-slate-500 block font-semibold text-slate-700">Balance Due:</span>
              <span className="font-mono font-bold text-slate-900">{formatCents(balanceCents)}</span>
            </div>
          </div>

          <div>
            <label htmlFor="payment-date" className="block text-xs font-semibold text-slate-700 mb-1">
              Payment Date
            </label>
            <input
              id="payment-date"
              type="date"
              required
              value={date}
              onChange={(e) => setDate(e.target.value)}
              disabled={Boolean(pendingPaymentId) || isSubmitting}
              className="w-full px-3 py-2 border border-slate-300 rounded-md focus:outline-hidden focus:ring-2 focus:ring-slate-900 text-sm"
            />
          </div>

          <div>
            <label htmlFor="payment-amount" className="block text-xs font-semibold text-slate-700 mb-1">
              Amount (Rands)
            </label>
            <div className="relative">
              <span className="absolute left-3 top-2 text-slate-400 font-mono text-sm">R</span>
              <input
                id="payment-amount"
                type="text"
                required
                placeholder="0.00"
                value={amountStr}
                onChange={(e) => setAmountStr(e.target.value)}
                disabled={Boolean(pendingPaymentId) || isSubmitting}
                className="w-full pl-8 pr-3 py-2 border border-slate-300 rounded-md focus:outline-hidden focus:ring-2 focus:ring-slate-900 text-sm font-mono"
              />
            </div>
            <button
              type="button"
              onClick={() => setAmountStr((balanceCents / 100).toFixed(2))}
              disabled={Boolean(pendingPaymentId) || isSubmitting}
              className="text-xs text-indigo-600 hover:text-indigo-800 font-medium mt-1 inline-block"
            >
              Pay full balance ({formatCents(balanceCents)})
            </button>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="payment-method" className="block text-xs font-semibold text-slate-700 mb-1">
                Payment Method
              </label>
              <select
                id="payment-method"
                value={method}
                onChange={(e) => setMethod(e.target.value)}
                disabled={Boolean(pendingPaymentId) || isSubmitting}
                className="w-full px-3 py-2 border border-slate-300 rounded-md focus:outline-hidden focus:ring-2 focus:ring-slate-900 text-sm"
              >
                <option value="EFT">EFT / Bank Transfer</option>
                <option value="Cash">Cash</option>
                <option value="Card">Card</option>
                <option value="SnapScan">SnapScan</option>
                <option value="Zapper">Zapper</option>
                <option value="Other">Other</option>
              </select>
            </div>
            <div>
              <label htmlFor="payment-reference" className="block text-xs font-semibold text-slate-700 mb-1">
                Bank Reference
              </label>
              <input
                id="payment-reference"
                type="text"
                placeholder="e.g. EFT-9821"
                value={reference}
                onChange={(e) => setReference(e.target.value)}
                disabled={Boolean(pendingPaymentId) || isSubmitting}
                className="w-full px-3 py-2 border border-slate-300 rounded-md focus:outline-hidden focus:ring-2 focus:ring-slate-900 text-sm"
              />
            </div>
          </div>

          <div>
            <label htmlFor="payment-proof" className="block text-xs font-semibold text-slate-700 mb-1">Proof of Payment (optional)</label>
            <input id="payment-proof" type="file" accept=".pdf,.png,.jpg,.jpeg,.webp,application/pdf,image/png,image/jpeg,image/webp" onChange={(event) => setProofFile(event.target.files?.[0] || null)} disabled={isSubmitting} className="block w-full min-w-0 text-xs file:mr-3 file:rounded-md file:border-0 file:bg-indigo-50 file:px-3 file:py-2 file:font-semibold file:text-indigo-700" />
            <p className="mt-1 text-[11px] text-slate-500">PDF or image, maximum 10 MB. The payment is saved first, then the proof is attached to that exact payment.</p>
            {proofFile && <p className="mt-1 break-all text-[11px] text-slate-600">Selected: {proofFile.name}</p>}
            {pendingPaymentId && <p role="status" className="mt-2 text-xs font-semibold text-amber-700">Payment recorded. Only the proof upload will be retried, so no duplicate payment will be created.</p>}
          </div>

          {error && (
            <div role="alert" className="flex items-center gap-2 p-3 text-xs bg-rose-50 text-rose-800 border border-rose-200 rounded-md">
              <AlertCircle className="w-4 h-4 shrink-0" />
              <span>{error}</span>
            </div>
          )}

          <div className="flex justify-end gap-2 pt-3 border-t border-slate-100">
            <button
              type="button"
              onClick={onClose}
              disabled={isSubmitting}
              className="px-4 py-2 text-xs font-medium text-slate-700 bg-white border border-slate-300 rounded-md hover:bg-slate-50"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={isSubmitting}
              className="px-4 py-2 text-xs font-semibold text-white bg-slate-900 rounded-md hover:bg-slate-800 transition-colors shadow-xs"
            >
              {isSubmitting ? (pendingPaymentId ? 'Uploading proof...' : 'Recording...') : pendingPaymentId ? (proofFile ? 'Retry proof upload' : 'Finish payment') : 'Record Payment'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
