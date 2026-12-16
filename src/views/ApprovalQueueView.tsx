import React, { useCallback, useEffect, useState } from 'react';
import { Check, RefreshCw, ShieldAlert, X } from 'lucide-react';
import { getApiClient } from '../api/factory.ts';
import { ActionApproval } from '../api/types.ts';

function friendlyAction(action: string): string {
  return action.replaceAll('_', ' ').replace(/\b\w/g, (letter) => letter.toUpperCase());
}

export const ApprovalQueueView: React.FC = () => {
  const api = getApiClient();
  const [items, setItems] = useState<ActionApproval[]>([]);
  const [history, setHistory] = useState<ActionApproval[]>([]);
  const [loading, setLoading] = useState(true);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState('');
  const [reconciliationId, setReconciliationId] = useState<string | null>(null);
  const [reconciliationOutcome, setReconciliationOutcome] = useState<'confirmed_executed' | 'confirmed_not_executed'>('confirmed_executed');
  const [reconciliationExplanation, setReconciliationExplanation] = useState('');

  const refresh = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [pending, recent] = await Promise.all([api.listActionApprovals(), api.listApprovalHistory(50)]);
      setItems(pending);
      setHistory(recent);
    }
    catch (err) { setError(err instanceof Error ? err.message : 'Could not load approval requests.'); }
    finally { setLoading(false); }
  }, [api]);

  useEffect(() => { void refresh(); }, [refresh]);

  const decide = async (item: ActionApproval, approve: boolean) => {
    setBusyId(item.id);
    setError('');
    try {
      await api.decideActionApproval(item.id, approve);
      setItems((current) => current.filter((entry) => entry.id !== item.id));
      setHistory(await api.listApprovalHistory(50));
    } catch (err) {
      const message = err instanceof Error ? err.message : 'The decision could not be saved. Refresh and check the request status.';
      await refresh();
      setError(message);
    } finally { setBusyId(null); }
  };

  const reconcile = async (item: ActionApproval) => {
    const explanation = reconciliationExplanation.trim();
    if (!explanation) {
      setError('A reconciliation explanation is required.');
      return;
    }
    if (Array.from(explanation).length > 1000) {
      setError('A reconciliation explanation must be 1000 characters or fewer.');
      return;
    }
    setBusyId(item.id);
    setError('');
    try {
      await api.reconcileActionApproval(item.id, reconciliationOutcome, explanation);
      setReconciliationId(null);
      setReconciliationExplanation('');
      await refresh();
    } catch (err) {
      const message = err instanceof Error ? err.message : 'The reconciliation could not be saved.';
      await refresh();
      setError(message);
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="max-w-5xl mx-auto px-4 sm:px-6 py-8">
      <div className="flex items-start justify-between gap-4 mb-6">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Action approvals</h1>
          <p className="text-sm text-slate-600 mt-1">Review consequential actions requested by an AI assistant before they can run.</p>
        </div>
        <button onClick={() => void refresh()} disabled={loading} className="inline-flex items-center gap-2 rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-50">
          <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} /> Refresh
        </button>
      </div>

      <div className="rounded-lg border border-amber-300 bg-amber-50 p-4 mb-6 flex gap-3 text-amber-950">
        <ShieldAlert className="w-5 h-5 shrink-0 mt-0.5" />
        <div className="text-sm"><strong>Read before approving.</strong> Approval authorizes only the exact parameters shown below, expires after 15 minutes, and can be used once. Reject anything unexpected. Approval does not mean the underlying business action is reversible.</div>
      </div>

      {error && <div role="alert" className="rounded-md border border-red-200 bg-red-50 text-red-800 p-3 mb-4 text-sm">{error}</div>}
      {loading && <p className="text-sm text-slate-500 py-8 text-center">Loading approval requests…</p>}
      {!loading && items.length === 0 && <div className="rounded-lg border border-dashed border-slate-300 bg-white p-10 text-center"><p className="font-semibold text-slate-700">No pending approvals</p><p className="text-sm text-slate-500 mt-1">New requests from connected AI assistants will appear here.</p></div>}

      <div className="space-y-4">
        {items.map((item) => (
          <section key={item.id} className="rounded-lg border border-slate-200 bg-white shadow-sm overflow-hidden">
            <div className="p-4 sm:p-5">
              <div className="flex flex-wrap items-center justify-between gap-2 mb-2">
                <span className="text-xs font-bold uppercase tracking-wide text-indigo-700">{friendlyAction(item.action)}</span>
                <span className="text-xs text-slate-500">Expires {new Date(item.expiresAt).toLocaleString()}</span>
              </div>
              <h2 className="font-semibold text-slate-900">{item.summary}</h2>
              <p className="text-xs text-slate-500 mt-1">Request ID: <code>{item.id}</code>{item.targetId ? ` · Target: ${item.targetId}` : ''}</p>
              <details className="mt-4">
                <summary className="cursor-pointer text-sm font-semibold text-slate-700">Inspect exact operation parameters</summary>
                <pre className="mt-2 max-h-72 overflow-auto rounded-md bg-slate-950 text-slate-100 p-3 text-xs whitespace-pre-wrap break-words">{JSON.stringify(item.payload, null, 2)}</pre>
              </details>
              <details className="mt-3">
                <summary className="cursor-pointer text-sm font-semibold text-slate-700">Inspect record details being approved</summary>
                <p className="text-xs text-slate-500 mt-1">This is a snapshot of the affected record when the request was created. If the record changes before execution, the approval becomes invalid.</p>
                <pre className="mt-2 max-h-96 overflow-auto rounded-md bg-slate-950 text-slate-100 p-3 text-xs whitespace-pre-wrap break-words">{JSON.stringify(item.targetSnapshot, null, 2)}</pre>
              </details>
              <div className="flex flex-wrap justify-end gap-2 mt-5">
                <button onClick={() => void decide(item, false)} disabled={busyId !== null} className="inline-flex items-center gap-2 rounded-md border border-slate-300 px-4 py-2 text-sm font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"><X className="w-4 h-4" /> Reject</button>
                <button onClick={() => void decide(item, true)} disabled={busyId !== null} className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"><Check className="w-4 h-4" /> {busyId === item.id ? 'Saving…' : 'Approve exact action'}</button>
              </div>
            </div>
          </section>
        ))}
      </div>

      {history.length > 0 && <section className="mt-10">
        <h2 className="text-lg font-bold text-slate-900 mb-3">Recent decisions and execution status</h2>
        <div className="space-y-3">{history.map((item) => (
          <article key={item.id} className="rounded-lg border border-slate-200 bg-white p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-sm font-semibold text-slate-800">{item.summary}</p>
              <span className={`text-xs font-bold uppercase ${item.status === 'executed' ? 'text-emerald-700' : item.status === 'executing' ? 'text-amber-700' : item.status === 'failed' ? 'text-red-700' : 'text-slate-500'}`}>{item.status}</span>
            </div>
            {item.status === 'executing' && <p className="mt-2 text-sm text-amber-800">Execution was claimed but not finalized. It may have been interrupted after the business operation ran. Do not retry it. Inspect the affected document and audit history before taking further action.</p>}
            {item.status === 'executing' && !item.reconciliation && (
              <div className="mt-3 rounded-md border border-amber-200 bg-amber-50 p-3">
                {reconciliationId !== item.id ? (
                  <button
                    onClick={() => {
                      setReconciliationId(item.id);
                      setReconciliationOutcome('confirmed_executed');
                      setReconciliationExplanation('');
                    }}
                    disabled={busyId !== null}
                    className="text-sm font-semibold text-amber-900 underline"
                  >
                    Record manual reconciliation
                  </button>
                ) : (
                  <div className="space-y-3">
                    <p className="text-xs text-amber-950">This records only your inspected finding. It does not run or retry the original action.</p>
                    <label className="block text-xs font-semibold text-slate-700">
                      Outcome
                      <select
                        value={reconciliationOutcome}
                        onChange={(event) => setReconciliationOutcome(event.target.value as 'confirmed_executed' | 'confirmed_not_executed')}
                        className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                      >
                        <option value="confirmed_executed">Confirmed executed</option>
                        <option value="confirmed_not_executed">Confirmed not executed</option>
                      </select>
                    </label>
                    <label className="block text-xs font-semibold text-slate-700">
                      Operator explanation
                      <textarea
                        value={reconciliationExplanation}
                        onChange={(event) => setReconciliationExplanation(event.target.value)}
                        maxLength={1000}
                        rows={3}
                        className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                      />
                    </label>
                    <div className="flex gap-2">
                      <button onClick={() => void reconcile(item)} disabled={busyId !== null} className="rounded-md bg-amber-800 px-3 py-2 text-sm font-semibold text-white disabled:opacity-50">Save reconciliation</button>
                      <button onClick={() => setReconciliationId(null)} disabled={busyId !== null} className="rounded-md border border-slate-300 px-3 py-2 text-sm font-semibold text-slate-700">Cancel</button>
                    </div>
                  </div>
                )}
              </div>
            )}
            {item.reconciliation && (
              <div className="mt-3 rounded-md border border-slate-300 bg-slate-50 p-3 text-sm">
                <p className="font-semibold text-slate-800">Reconciled: {item.reconciliation.outcome === 'confirmed_executed' ? 'Confirmed executed' : 'Confirmed not executed'}</p>
                <p className="mt-1 text-slate-700">{item.reconciliation.explanation}</p>
                <p className="mt-1 text-xs text-slate-500">Operator origin: {item.reconciliation.operatorOrigin} · {new Date(item.reconciliation.reconciledAt).toLocaleString()}</p>
              </div>
            )}
            {item.status === 'approved' && <p className="mt-2 text-sm text-slate-600">Approved and waiting for the MCP client to execute. It cannot be used after expiry.</p>}
            <details className="mt-2"><summary className="cursor-pointer text-xs font-semibold text-slate-600">View request snapshot</summary><pre className="mt-2 max-h-64 overflow-auto rounded-md bg-slate-950 text-slate-100 p-3 text-xs whitespace-pre-wrap break-words">{JSON.stringify(item.targetSnapshot, null, 2)}</pre></details>
          </article>
        ))}</div>
      </section>}
    </div>
  );
};
