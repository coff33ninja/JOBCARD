import React, { useState, useEffect } from 'react';
import {
  ArrowLeft,
  Edit3,
  Send,
  CreditCard,
  Ban,
  Check,
  XCircle,
  FileCheck,
  AlertCircle,
  Clock,
  Printer,
  Download,
  Upload,
  Eye,
} from 'lucide-react';
import { Doc, Client, Settings, Capabilities, DocumentRevision, PaymentProof, Payment } from '../api/types.ts';
import { DocumentPreview } from '../components/DocumentPreview.tsx';
import { ExportMenu } from '../components/ExportMenu.tsx';
import { PaymentModal } from '../components/PaymentModal.tsx';
import { ConfirmModal } from '../components/ConfirmModal.tsx';
import { StatusPill } from '../components/StatusPill.tsx';
import { FollowUpPanel } from '../components/FollowUpPanel.tsx';
import { formatCents, parseRandsToCents } from '../domain/money.ts';
import { paidSum } from '../domain/payments.ts';
import { calculateDaysOverdue, getTodayISO } from '../domain/dates.ts';
import { deriveInvoiceStatus, deriveQuotationStatus } from '../domain/status.ts';
import { relatedDocumentLabel } from '../domain/documentLabels.ts';
import { getApiClient } from '../api/factory.ts';
import { usePromptForm } from '../hooks/usePromptForm.tsx';

export interface DocumentDetailViewProps {
  docId: string;
  onBack: () => void;
  onEdit: (docId: string) => void;
  onNavigateToInvoice: (invoiceId: string) => void;
}

export const DocumentDetailView: React.FC<DocumentDetailViewProps> = ({
  docId,
  onBack,
  onEdit,
  onNavigateToInvoice,
}) => {
  const [doc, setDoc] = useState<Doc | null>(null);
  const [client, setClient] = useState<Client | null>(null);
  const [settings, setSettings] = useState<Settings | null>(null);
  const [capabilities, setCapabilities] = useState<Capabilities>({
    docx: true,
    pdf: true,
    revealInFolder: true,
  });
  const [linkedQuote, setLinkedQuote] = useState<Doc | null>(null);
  const [linkedJobCard, setLinkedJobCard] = useState<Doc | null>(null);
  const [linkedInvoice, setLinkedInvoice] = useState<Doc | null>(null);
  const [revisionSource, setRevisionSource] = useState<Doc | null>(null);
  const [quotationRevisions, setQuotationRevisions] = useState<DocumentRevision[]>([]);
  const [paymentProofFiles, setPaymentProofFiles] = useState<Record<string, File | null>>({});
  const [paymentProofUploading, setPaymentProofUploading] = useState<string | null>(null);
  const [paymentProofError, setPaymentProofError] = useState<string | null>(null);
  const [paymentProofPreview, setPaymentProofPreview] = useState<{ url: string; mimeType: string; filename: string } | null>(null);
  const [paymentProofDownload, setPaymentProofDownload] = useState<{ proofId: string; url: string; filename: string } | null>(null);
  const [paymentReversalDrafts,setPaymentReversalDrafts]=useState<Record<string,{date:string;amount:string;reason:string}>>({});
  const [paymentReversalKeys,setPaymentReversalKeys]=useState<Record<string,{fingerprint:string;key:string}>>({});
  const [paymentReversalError,setPaymentReversalError]=useState<string|null>(null);
  const [paymentReversalSaving,setPaymentReversalSaving]=useState<string|null>(null);

  const [loading, setLoading] = useState<boolean>(true);
  const [actionLoading, setActionLoading] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);

  // Modals
  const [isPaymentModalOpen, setIsPaymentModalOpen] = useState(false);
  const [confirmModal, setConfirmModal] = useState<{
    isOpen: boolean;
    title: string;
    message: string;
    action: () => Promise<void>;
    isDestructive?: boolean;
    confirmLabel?: string;
  }>({
    isOpen: false,
    title: '',
    message: '',
    action: async () => {},
  });

  const api = getApiClient();
  const { prompt: promptForm, dialog: promptDialog } = usePromptForm();
  useEffect(() => () => { if (paymentProofPreview) URL.revokeObjectURL(paymentProofPreview.url); }, [paymentProofPreview]);
  useEffect(() => () => { if (paymentProofDownload) URL.revokeObjectURL(paymentProofDownload.url); }, [paymentProofDownload]);

  const beginPaymentReversal=(payment:Payment)=>{
    const reversed=payment.reversedCents??(payment.reversals||[]).reduce((sum,row)=>sum+row.amountCents,0);
    const remaining=Math.max(0,payment.amountCents-reversed);
    setPaymentReversalError(null);
    setPaymentReversalDrafts((current)=>({...current,[payment.id]:{date:getTodayISO(),amount:(remaining/100).toFixed(2),reason:''}}));
  };

  const submitPaymentReversal=async(paymentId:string)=>{
    if(!doc)return;
    const draft=paymentReversalDrafts[paymentId];
    if(!draft)return;
    const amountCents=parseRandsToCents(draft.amount);
    const reason=draft.reason.trim();
    if(!Number.isSafeInteger(amountCents)||amountCents<=0||!reason){setPaymentReversalError('Enter a valid refund amount and a reason.');return;}
    const fingerprint=JSON.stringify({date:draft.date,amountCents,reason});
    const previous=paymentReversalKeys[paymentId];
    const key=previous?.fingerprint===fingerprint?previous.key:`payment-reversal-${Date.now()}-${Math.random().toString(36).slice(2,10)}`;
    if(previous?.fingerprint!==fingerprint)setPaymentReversalKeys((current)=>({...current,[paymentId]:{fingerprint,key}}));
    setPaymentReversalSaving(paymentId);setPaymentReversalError(null);
    try{
      const updated=await api.reversePayment(doc.id,paymentId,{date:draft.date,amountCents,reason},key);
      setDoc(updated);
      setPaymentReversalDrafts((current)=>{const next={...current};delete next[paymentId];return next;});
      setPaymentReversalKeys((current)=>{const next={...current};delete next[paymentId];return next;});
    }catch(err){setPaymentReversalError(err instanceof Error?err.message:'Could not record payment refund.');}
    finally{setPaymentReversalSaving(null);}
  };

  const uploadProofForPayment = async (paymentId: string, file: File) => {
    setPaymentProofUploading(paymentId); setPaymentProofError(null);
    try {
      await api.uploadPaymentProof(paymentId, file);
      setPaymentProofFiles((current) => ({ ...current, [paymentId]: null }));
      void api.getDocument(docId).then(setDoc).catch((err) => setPaymentProofError(err instanceof Error ? err.message : 'Proof uploaded, but payment history could not refresh.'));
    } catch (err) {
      setPaymentProofError(err instanceof Error ? err.message : 'Proof upload failed.');
      throw err;
    } finally { setPaymentProofUploading(null); }
  };

  const previewPaymentProof = async (proof: PaymentProof) => {
    try {
      const blob = await api.getPaymentProofFile(proof.id);
      setPaymentProofPreview({ url: URL.createObjectURL(blob), mimeType: proof.mimeType, filename: proof.originalFilename });
    } catch (err) { setPaymentProofError(err instanceof Error ? err.message : 'Could not open proof of payment.'); }
  };

  const downloadPaymentProof = async (proof: PaymentProof) => {
    try {
      const blob = await api.getPaymentProofFile(proof.id);
      setPaymentProofDownload({ proofId: proof.id, url: URL.createObjectURL(blob), filename: proof.originalFilename });
    } catch (err) { setPaymentProofError(err instanceof Error ? err.message : 'Could not download proof of payment.'); }
  };
  const today = getTodayISO();

  const loadDocumentData = async () => {
    try {
      setLoading(true);
      setError(null);
      const [fetchedDoc, fetchedSettings, fetchedCaps] = await Promise.all([
        api.getDocument(docId),
        api.getSettings(),
        api.getCapabilities(),
      ]);

      setDoc(fetchedDoc);
      setSettings(fetchedSettings);
      setCapabilities(fetchedCaps);
      setRevisionSource(null);
      setQuotationRevisions([]);

      if (fetchedDoc.clientId) {
        const clients = await api.listClients();
        const found = clients.find((c) => c.id === fetchedDoc.clientId);
        setClient(found || null);
      }

      if (fetchedDoc.quotationId) {
        try {
          const q = await api.getDocument(fetchedDoc.quotationId);
          setLinkedQuote(q);
        } catch {
          // ignore
        }
      }

      if (fetchedDoc.revisionOfQuotationId) {
        try {
          setRevisionSource(await api.getDocument(fetchedDoc.revisionOfQuotationId));
        } catch {
          setRevisionSource(null);
        }
      }

      if (fetchedDoc.jobCardId) {
        try {
          const jc = await api.getDocument(fetchedDoc.jobCardId);
          setLinkedJobCard(jc);
        } catch {
          // ignore
        }
      }

      // If quotation, look for converted invoice
      if (fetchedDoc.type === 'quotation') {
        const [allDocs, revisions] = await Promise.all([
          api.listDocuments({ type: 'invoice' }),
          api.listQuotationRevisions(fetchedDoc.id),
        ]);
        const linkedInv = allDocs.find((d) => d.quotationId === fetchedDoc.id);
        if (linkedInv) setLinkedInvoice(linkedInv);
        setQuotationRevisions(revisions);
      }
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Failed to load document');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadDocumentData();
  }, [docId]);

  if (loading) {
    return (
      <div className="flex items-center justify-center min-h-[400px]">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-slate-900" />
      </div>
    );
  }

  if (error || !doc) {
    return (
      <div className="p-8 max-w-4xl mx-auto space-y-4">
        <button onClick={onBack} className="text-xs font-semibold text-slate-600 flex items-center gap-1">
          <ArrowLeft className="w-4 h-4" /> Back to Register
        </button>
        <div className="bg-rose-50 border border-rose-200 text-rose-800 p-4 rounded-lg">
          <h4 className="font-semibold text-sm">Error Loading Document</h4>
          <p className="text-xs">{error || 'Document not found'}</p>
        </div>
      </div>
    );
  }

  const isArchivedDraft = Boolean(doc.archivedAt);
  const isDraft = doc.number === null || doc.status === 'draft';
  const totalPaid = paidSum(doc.payments);
  const balanceCents = doc.totalCents - totalPaid;

  const derivedStatus = doc.type === 'invoice'
    ? deriveInvoiceStatus(doc, today)
    : doc.type === 'quotation'
    ? deriveQuotationStatus(doc, today)
    : doc.status;

  const daysOverdue = calculateDaysOverdue(doc.dueDate, today, balanceCents);

  // Status Actions
  const handleIssue = () => {
    setConfirmModal({
      isOpen: true,
      title: 'Issue Document',
      message: doc.revisionOfQuotationId
        ? 'Issuing this replacement assigns a permanent number and cancels the original quotation. The original remains preserved for reference.'
        : 'Number can\'t be changed after issuing. Once issued, a sequential number and issue date will be permanently locked.',
      confirmLabel: 'Issue Document',
      action: async () => {
        setActionLoading(true);
        try {
          await api.issueDocument(doc.id);
          await loadDocumentData();
        } catch (err: unknown) {
          setError(err instanceof Error ? err.message : 'Failed to issue document');
        } finally {
          setActionLoading(false);
          setConfirmModal((prev) => ({ ...prev, isOpen: false }));
        }
      },
    });
  };

  const handleArchiveDraft = () => {
    setConfirmModal({
      isOpen: true,
      title: 'Archive Draft',
      message: 'This draft will be removed from the active register but preserved so you can restore it later.',
      confirmLabel: 'Archive Draft',
      action: async () => {
        setActionLoading(true);
        try {
          await api.archiveDraft(doc.id);
          await loadDocumentData();
        } catch (err: unknown) {
          setError(err instanceof Error ? err.message : 'Failed to archive draft');
        } finally {
          setActionLoading(false);
          setConfirmModal((prev) => ({ ...prev, isOpen: false }));
        }
      },
    });
  };

  const handleRestoreDraft = () => {
    setConfirmModal({
      isOpen: true,
      title: 'Restore Draft',
      message: 'This draft will return to the active register and can be edited again.',
      confirmLabel: 'Restore Draft',
      action: async () => {
        setActionLoading(true);
        try {
          await api.restoreDraft(doc.id);
          await loadDocumentData();
        } catch (err: unknown) {
          setError(err instanceof Error ? err.message : 'Failed to restore draft');
        } finally {
          setActionLoading(false);
          setConfirmModal((prev) => ({ ...prev, isOpen: false }));
        }
      },
    });
  };

  const handleDeleteDraft = () => {
    setConfirmModal({
      isOpen: true,
      title: 'Permanently Delete Draft',
      message: 'This cannot be undone. The unissued draft will be permanently removed.',
      confirmLabel: 'Delete Draft',
      isDestructive: true,
      action: async () => {
        setActionLoading(true);
        try {
          await api.deleteDraft(doc.id, true);
          onBack();
        } catch (err: unknown) {
          setError(err instanceof Error ? err.message : 'Failed to delete draft');
        } finally {
          setActionLoading(false);
          setConfirmModal((prev) => ({ ...prev, isOpen: false }));
        }
      },
    });
  };

  const handleCreateReplacement = async () => {
    setActionLoading(true);
    setError(null);
    try {
      const replacement = await api.createReplacementQuotation(doc.id);
      onEdit(replacement.id);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Failed to create replacement quotation');
    } finally {
      setActionLoading(false);
    }
  };

  const handleCancel = async () => {
    if (!doc) return;
    const values = await promptForm({
      title: 'Cancel Document',
      message: 'Cancellation is permanent. Record why this document is being cancelled. The reason will be retained in its audit history.',
      submitLabel: 'Cancel document',
      fields: [{ label: 'Reason for cancellation', required: true, type: 'textarea', maxLength: 1000 }],
    });
    if (!values) return;
    const reason = values[0].trim();
    if (!reason) return;
    setActionLoading(true);
    setError(null);
    try {
      await api.updateStatus(doc.id, 'cancelled', reason);
      await loadDocumentData();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Failed to cancel document');
    } finally {
      setActionLoading(false);
    }
  };

  const handleQuotationStatus = (newStatus: 'accepted' | 'declined') => {
    setConfirmModal({
      isOpen: true,
      title: `Mark Quotation as ${newStatus}`,
      message: `Are you sure you want to mark this quotation as ${newStatus}?`,
      confirmLabel: `Mark as ${newStatus}`,
      action: async () => {
        setActionLoading(true);
        try {
          await api.updateStatus(doc.id, newStatus);
          await loadDocumentData();
        } finally {
          setActionLoading(false);
          setConfirmModal((prev) => ({ ...prev, isOpen: false }));
        }
      },
    });
  };

  const handleConvertToInvoice = () => {
    setConfirmModal({
      isOpen: true,
      title: 'Convert Quotation to Invoice',
      message: 'This will create a new draft invoice populated with the client, scope, and line items from this quotation.',
      confirmLabel: 'Convert to Invoice',
      action: async () => {
        setActionLoading(true);
        try {
          const newInvoice = await api.convertQuotation(doc.id);
          onNavigateToInvoice(newInvoice.id);
        } finally {
          setActionLoading(false);
          setConfirmModal((prev) => ({ ...prev, isOpen: false }));
        }
      },
    });
  };

  return (
    <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-6 space-y-6">
      {/* Top Action Bar */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 pb-4 border-b border-slate-200 print:hidden">
        <div className="flex items-center gap-3">
          <button
            onClick={onBack}
            className="flex items-center gap-1.5 text-xs font-semibold text-slate-600 hover:text-slate-900 transition-colors"
          >
            <ArrowLeft className="w-4 h-4" />
            <span>Register</span>
          </button>
          <span className="text-slate-300">/</span>
          <span className="font-mono font-bold text-slate-800 text-sm">
            {doc.number || 'Draft'}
          </span>
          <StatusPill status={derivedStatus} daysOverdue={daysOverdue} />
        </div>

        {/* Action Buttons */}
        <div className="flex flex-wrap items-center gap-2">
          {isDraft && (
            <>
              {isArchivedDraft ? (
                <button
                  onClick={handleRestoreDraft}
                  className="px-3 py-1.5 text-xs font-semibold text-slate-700 bg-white border border-slate-300 rounded-md hover:bg-slate-50"
                >
                  Restore Draft
                </button>
              ) : (
                <>
                  <button
                    onClick={() => onEdit(doc.id)}
                    className="flex items-center gap-1 px-3 py-1.5 text-xs font-semibold text-slate-700 bg-white border border-slate-300 rounded-md hover:bg-slate-50 shadow-xs"
                  >
                    <Edit3 className="w-3.5 h-3.5" />
                    <span>Edit Draft</span>
                  </button>
                  <button
                    onClick={handleIssue}
                    className="flex items-center gap-1 px-3.5 py-1.5 text-xs font-bold text-white bg-slate-900 hover:bg-slate-800 rounded-md shadow-xs transition-colors"
                  >
                    <Send className="w-3.5 h-3.5" />
                    <span>Issue</span>
                  </button>
                  <button
                    onClick={handleArchiveDraft}
                    className="px-3 py-1.5 text-xs font-semibold text-slate-700 bg-white border border-slate-300 rounded-md hover:bg-slate-50"
                  >
                    Archive Draft
                  </button>
                </>
              )}
              <button
                onClick={handleDeleteDraft}
                className="px-3 py-1.5 text-xs font-semibold text-rose-700 bg-white border border-rose-200 rounded-md hover:bg-rose-50"
              >
                Delete Draft
              </button>
            </>
          )}

          {doc.type === 'quotation' && !isDraft && (
            <>
              {(doc.status === 'sent' || doc.status === 'accepted') && (
                <button
                  onClick={handleConvertToInvoice}
                  className="flex items-center gap-1 px-3 py-1.5 text-xs font-semibold text-white bg-indigo-600 hover:bg-indigo-700 rounded-md shadow-xs transition-colors"
                >
                  <FileCheck className="w-3.5 h-3.5" />
                  <span>Convert to Invoice</span>
                </button>
              )}
              {doc.status === 'sent' && (
                <>
                  <button
                    onClick={handleCreateReplacement}
                    disabled={actionLoading}
                    className="px-3 py-1.5 text-xs font-semibold text-slate-700 bg-white border border-slate-300 rounded-md hover:bg-slate-50"
                  >
                    Create Replacement Draft
                  </button>
                  <button
                    onClick={() => onEdit(doc.id)}
                    className="px-3 py-1.5 text-xs font-semibold text-indigo-700 bg-indigo-50 border border-indigo-200 rounded-md hover:bg-indigo-100"
                  >
                    Revise Issued Quote
                  </button>
                  <button
                    onClick={() => handleQuotationStatus('accepted')}
                    className="flex items-center gap-1 px-3 py-1.5 text-xs font-semibold text-emerald-700 bg-emerald-50 border border-emerald-200 rounded-md hover:bg-emerald-100"
                  >
                    <Check className="w-3.5 h-3.5" />
                    <span>Accept</span>
                  </button>
                  <button
                    onClick={() => handleQuotationStatus('declined')}
                    className="flex items-center gap-1 px-3 py-1.5 text-xs font-semibold text-rose-700 bg-rose-50 border border-rose-200 rounded-md hover:bg-rose-100"
                  >
                    <XCircle className="w-3.5 h-3.5" />
                    <span>Decline</span>
                  </button>
                </>
              )}
            </>
          )}

          {doc.type === 'invoice' && !isDraft && doc.status !== 'cancelled' && (
            <>
              {balanceCents > 0 && (
                <button
                  onClick={() => setIsPaymentModalOpen(true)}
                  className="flex items-center gap-1.5 px-3.5 py-1.5 text-xs font-bold text-white bg-emerald-700 hover:bg-emerald-800 rounded-md shadow-xs transition-colors"
                >
                  <CreditCard className="w-3.5 h-3.5" />
                  <span>Record Payment</span>
                </button>
              )}
              <button
                onClick={handleCancel}
                className="flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium text-slate-500 hover:text-rose-700 hover:bg-rose-50 rounded-md border border-slate-200"
              >
                <Ban className="w-3.5 h-3.5" />
                <span>Cancel</span>
              </button>
            </>
          )}

          {doc.type === 'jobcard' && !isDraft && (
            <div className="flex items-center gap-1.5">
              {doc.status === 'open' && (
                <button
                  onClick={async () => {
                    await api.updateStatus(doc.id, 'in_progress');
                    await loadDocumentData();
                  }}
                  className="px-3 py-1.5 text-xs font-semibold text-white bg-blue-600 hover:bg-blue-700 rounded-md shadow-xs transition-colors"
                >
                  Start Work (In Progress)
                </button>
              )}
              {doc.status === 'in_progress' && (
                <button
                  onClick={async () => {
                    await api.updateStatus(doc.id, 'completed');
                    await loadDocumentData();
                  }}
                  className="px-3 py-1.5 text-xs font-semibold text-white bg-teal-600 hover:bg-teal-700 rounded-md shadow-xs transition-colors"
                >
                  Mark Work Completed
                </button>
              )}
              {doc.status === 'completed' && (
                <button
                  onClick={async () => {
                    await api.updateStatus(doc.id, 'closed');
                    await loadDocumentData();
                  }}
                  className="px-3 py-1.5 text-xs font-semibold text-slate-700 bg-white border border-slate-300 hover:bg-slate-50 rounded-md shadow-xs transition-colors"
                >
                  Close Job Card
                </button>
              )}
              {doc.status === 'closed' && (
                <button
                  onClick={async () => {
                    await api.updateStatus(doc.id, 'open');
                    await loadDocumentData();
                  }}
                  className="px-2.5 py-1.5 text-xs font-medium text-slate-500 hover:text-slate-800 rounded-md border border-slate-200"
                >
                  Reopen
                </button>
              )}
            </div>
          )}

          <button
            onClick={() => window.print()}
            className="flex items-center gap-1 px-3 py-1.5 text-xs font-medium text-slate-700 bg-white border border-slate-300 rounded-md hover:bg-slate-50 shadow-xs"
          >
            <Printer className="w-3.5 h-3.5" />
            <span>Print</span>
          </button>
        </div>
      </div>

      {/* Main Content Layout: Left Document Preview, Right Sidebar */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 items-start">
        {/* Document Preview (Main) */}
        <div className="lg:col-span-8 flex justify-center">
          <DocumentPreview
            doc={doc}
            client={client}
            settings={settings}
            linkedQuote={linkedQuote}
            linkedInvoice={linkedInvoice}
            linkedJobCard={linkedJobCard}
            todayISO={today}
          />
        </div>

        {/* Sidebar Controls (Export Menu, Payments Panel) */}
        <div className="lg:col-span-4 space-y-6 print:hidden sticky top-20">
          {/* Export Menu */}
          <ExportMenu
            doc={doc}
            client={client}
            settings={settings}
            capabilities={capabilities}
          />

          {/* Payments Panel (Invoices Only) */}
          {doc.type === 'invoice' && (
            <div className="bg-white border border-slate-200 rounded-lg p-4 shadow-sm space-y-3">
              <div className="flex items-center justify-between pb-2 border-b border-slate-100">
                <div className="flex items-center gap-2">
                  <CreditCard className="w-4 h-4 text-emerald-600" />
                  <h3 className="text-sm font-semibold text-slate-800">Payments Recorded</h3>
                </div>
                {!isDraft && doc.status !== 'cancelled' && balanceCents > 0 && (
                  <button
                    onClick={() => setIsPaymentModalOpen(true)}
                    className="text-xs text-indigo-600 hover:text-indigo-800 font-semibold"
                  >
                    + Add Payment
                  </button>
                )}
              </div>

              {paymentProofError && <div role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-rose-200 bg-rose-50 p-2 text-xs text-rose-800"><span>{paymentProofError}</span><button type="button" onClick={() => setPaymentProofError(null)} className="font-semibold underline">Dismiss</button></div>}

              {/* Balance Summary Box */}
              <div className="bg-slate-50 p-3 rounded border border-slate-200 text-xs flex justify-between items-center">
                <div>
                  <span className="text-slate-500 block">Total Invoiced:</span>
                  <span className="font-mono font-medium text-slate-800">{formatCents(doc.totalCents)}</span>
                </div>
                <div>
                  <span className="text-slate-500 block">Total Paid:</span>
                  <span className="font-mono font-semibold text-emerald-700">{formatCents(totalPaid)}</span>
                </div>
                <div>
                  <span className="text-slate-500 block">Balance Due:</span>
                  <span className={`font-mono font-bold ${balanceCents <= 0 ? 'text-emerald-700' : 'text-slate-900'}`}>
                    {formatCents(balanceCents)}
                  </span>
                </div>
              </div>

              {/* Payments List */}
              {doc.payments && doc.payments.length > 0 ? (
                <>
                <div className="divide-y divide-slate-100 text-xs">
                  {doc.payments.map((p) => (
                    <div key={p.id} className="min-w-0 space-y-2 py-3">
                      <div className="flex min-w-0 flex-wrap items-center justify-between gap-2">
                        <div className="min-w-0">
                          <div className="font-medium text-slate-800">{p.method} Payment</div>
                          <div className="text-[11px] text-slate-500">{p.date} {p.reference ? `• Ref: ${p.reference}` : ''}</div>
                        </div>
                        <span className="font-mono font-bold text-emerald-700">{formatCents(p.amountCents)}</span>
                      </div>
                      <div className="flex min-w-0 flex-wrap items-center gap-2">
                        {(p.proofs || []).length === 0 ? <span className="text-[11px] text-slate-500">No proof attached</span> : (p.proofs || []).map((proof) => (
                          <span key={proof.id} className="inline-flex min-w-0 flex-wrap items-center gap-1 rounded-md bg-slate-50 px-2 py-1">
                            <span className="max-w-[180px] break-all text-[11px] text-slate-600">{proof.originalFilename}</span>
                            <button type="button" onClick={() => void previewPaymentProof(proof)} title="Preview proof" className="rounded p-1 text-indigo-700 hover:bg-indigo-50"><Eye className="h-3.5 w-3.5"/></button>
                            <button type="button" onClick={() => void downloadPaymentProof(proof)} title="Prepare proof download" className="rounded p-1 text-slate-700 hover:bg-slate-200"><Download className="h-3.5 w-3.5"/></button>
                            {paymentProofDownload?.proofId === proof.id && <a href={paymentProofDownload.url} download={paymentProofDownload.filename} className="rounded bg-indigo-50 px-2 py-1 text-[11px] font-semibold text-indigo-700">Save file</a>}
                          </span>
                        ))}
                      </div>
                      <div className="flex min-w-0 flex-wrap items-center gap-2">
                        <input key={p.id + (paymentProofFiles[p.id]?.name || '')} type="file" accept=".pdf,.png,.jpg,.jpeg,.webp,application/pdf,image/png,image/jpeg,image/webp" onChange={(event) => setPaymentProofFiles((current) => ({ ...current, [p.id]: event.target.files?.[0] || null }))} className="min-w-0 max-w-full text-[11px] file:mr-2 file:rounded file:border-0 file:bg-slate-100 file:px-2 file:py-1.5 file:font-semibold file:text-slate-700"/>
                        {paymentProofFiles[p.id] && <button type="button" onClick={() => void uploadProofForPayment(p.id, paymentProofFiles[p.id]!)} disabled={paymentProofUploading === p.id} className="inline-flex items-center gap-1 rounded-md bg-indigo-600 px-2.5 py-1.5 text-[11px] font-semibold text-white disabled:opacity-50"><Upload className="h-3 w-3"/>{paymentProofUploading === p.id ? 'Uploading…' : 'Attach proof'}</button>}
                      </div>
                      {(p.reversedCents??(p.reversals||[]).reduce((sum,row)=>sum+row.amountCents,0))>0&&<p className="text-[11px] text-rose-700">Refunded: {formatCents(p.reversedCents??(p.reversals||[]).reduce((sum,row)=>sum+row.amountCents,0))} · Net received: {formatCents(p.amountCents-(p.reversedCents??(p.reversals||[]).reduce((sum,row)=>sum+row.amountCents,0)))}</p>}
                      {(p.reversals||[]).length>0&&<div className="rounded-md bg-rose-50/70 p-2"><p className="mb-1 text-[10px] font-bold uppercase tracking-wide text-rose-700">Refund history</p>{p.reversals!.map((reversal)=><p key={reversal.id} className="text-[11px] text-rose-800">{reversal.date} · {formatCents(reversal.amountCents)} · {reversal.reason}</p>)}</div>}
                      {doc.type==='invoice'&&doc.status!=='cancelled'&&p.amountCents>(p.reversedCents??(p.reversals||[]).reduce((sum,row)=>sum+row.amountCents,0))&&<button type="button" onClick={()=>beginPaymentReversal(p)} className="rounded border border-rose-200 px-2.5 py-1.5 text-[11px] font-semibold text-rose-700 hover:bg-rose-50">Refund / reverse payment</button>}
                      {paymentReversalDrafts[p.id]&&<div className="grid gap-2 rounded-md border border-rose-200 bg-rose-50/50 p-3 sm:grid-cols-3">
                        <label><span className="mb-1 block text-[10px] font-semibold text-slate-600">Refund date</span><input type="date" min={p.date} max={getTodayISO()} value={paymentReversalDrafts[p.id].date} onChange={(event)=>setPaymentReversalDrafts((current)=>({...current,[p.id]:{...current[p.id],date:event.target.value}}))} className="w-full rounded border border-slate-300 bg-white px-2 py-1.5 text-xs"/></label>
                        <label><span className="mb-1 block text-[10px] font-semibold text-slate-600">Amount (R)</span><input type="number" min="0.01" step="0.01" max={((p.amountCents-(p.reversedCents??(p.reversals||[]).reduce((sum,row)=>sum+row.amountCents,0)))/100).toFixed(2)} value={paymentReversalDrafts[p.id].amount} onChange={(event)=>setPaymentReversalDrafts((current)=>({...current,[p.id]:{...current[p.id],amount:event.target.value}}))} className="w-full rounded border border-slate-300 bg-white px-2 py-1.5 text-xs"/></label>
                        <label className="sm:col-span-3"><span className="mb-1 block text-[10px] font-semibold text-slate-600">Reason for refund / reversal *</span><textarea rows={2} maxLength={1000} value={paymentReversalDrafts[p.id].reason} onChange={(event)=>setPaymentReversalDrafts((current)=>({...current,[p.id]:{...current[p.id],reason:event.target.value}}))} className="w-full rounded border border-slate-300 bg-white px-2 py-1.5 text-xs" placeholder="Refund reason and supporting context…"/></label>
                        {paymentReversalError&&<p role="alert" className="sm:col-span-3 text-[11px] text-rose-700">{paymentReversalError}</p>}
                        <div className="flex flex-wrap gap-2 sm:col-span-3"><button type="button" onClick={()=>void submitPaymentReversal(p.id)} disabled={paymentReversalSaving===p.id} className="rounded bg-rose-600 px-3 py-1.5 text-[11px] font-semibold text-white disabled:opacity-50">{paymentReversalSaving===p.id?'Recording…':'Record refund'}</button><button type="button" onClick={()=>{setPaymentReversalDrafts((current)=>{const next={...current};delete next[p.id];return next;});setPaymentReversalError(null);}} className="rounded border border-slate-300 bg-white px-3 py-1.5 text-[11px] font-semibold text-slate-700">Cancel</button></div>
                      </div>}
                    </div>
                  ))}
                </div>
                {paymentProofPreview && <div className="mt-3 overflow-hidden rounded-md border border-slate-200">
                  <div className="flex flex-wrap items-center justify-between gap-2 bg-slate-50 px-3 py-2"><span className="min-w-0 break-all text-xs font-semibold text-slate-700">Proof preview: {paymentProofPreview.filename}</span><button type="button" onClick={() => setPaymentProofPreview(null)} className="rounded border border-slate-300 px-2 py-1 text-[11px] font-semibold">Close</button></div>
                  {paymentProofPreview.mimeType.startsWith('image/') ? <img src={paymentProofPreview.url} alt={paymentProofPreview.filename} className="mx-auto max-h-[420px] max-w-full object-contain"/> : <iframe title={'Proof preview '+paymentProofPreview.filename} src={paymentProofPreview.url} className="h-[420px] w-full bg-slate-100"/>}
                </div>}
                </>
              ) : (
                <p className="text-xs text-slate-500 italic py-2 text-center">
                  No payments recorded for this invoice.
                </p>
              )}
            </div>
          )}

          {/* Follow-up reminder (issued invoices only) */}
          {doc.type === 'invoice' && (
            <FollowUpPanel
              doc={doc}
              onSave={async (date) => {
                await api.setFollowUp(doc.id, date);
                await loadDocumentData();
              }}
            />
          )}

          {/* Linked Document Links */}
          {(linkedQuote || linkedInvoice || linkedJobCard || revisionSource) && (
            <div className="bg-white border border-slate-200 rounded-lg p-4 shadow-sm text-xs space-y-2">
              <h4 className="font-semibold text-slate-700 uppercase tracking-wider text-[10px]">
                Related Documents
              </h4>
              {linkedQuote && (
                <div className="flex justify-between items-center py-1">
                  <span className="text-slate-500">Quotation:</span>
                  <button
                    onClick={() => onNavigateToInvoice(linkedQuote.id)}
                    className="font-mono font-bold text-blue-600 hover:underline"
                  >
                    {relatedDocumentLabel(linkedQuote)}
                  </button>
                </div>
              )}
              {linkedInvoice && (
                <div className="flex justify-between items-center py-1">
                  <span className="text-slate-500">Invoice:</span>
                  <button
                    onClick={() => onNavigateToInvoice(linkedInvoice.id)}
                    className="font-mono font-bold text-emerald-600 hover:underline"
                  >
                    {relatedDocumentLabel(linkedInvoice)}
                  </button>
                </div>
              )}
              {linkedJobCard && (
                <div className="flex justify-between items-center py-1">
                  <span className="text-slate-500">Job Card:</span>
                  <button
                    onClick={() => onNavigateToInvoice(linkedJobCard.id)}
                    className="font-mono font-bold text-slate-800 hover:underline"
                  >
                    {relatedDocumentLabel(linkedJobCard)}
                  </button>
                </div>
              )}
              {revisionSource && (
                <div className="flex justify-between items-center py-1">
                  <span className="text-slate-500">Replaces:</span>
                  <button
                    onClick={() => onNavigateToInvoice(revisionSource.id)}
                    className="font-mono font-bold text-indigo-600 hover:underline"
                  >
                    {relatedDocumentLabel(revisionSource)}
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
      </div>

      {doc.type === 'quotation' && quotationRevisions.length > 0 && (
        <section className="bg-white border border-slate-200 rounded-lg p-4 sm:p-6 shadow-sm space-y-3 print:hidden">
          <div>
            <h3 className="text-sm font-bold text-slate-800">Quotation Revision History</h3>
            <p className="text-xs text-slate-500 mt-1">Each entry is the complete saved version before an in-place change.</p>
          </div>
          <div className="space-y-2">
            {quotationRevisions.map((revision, index) => (
              <details key={revision.id} className="rounded-md border border-slate-200">
                <summary className="cursor-pointer px-3 py-2 text-xs font-semibold text-slate-700">
                  Version {quotationRevisions.length - index} · {new Date(revision.recordedAt).toLocaleString()} · {formatCents(revision.snapshot.totalCents)}
                </summary>
                <div className="border-t border-slate-100 p-3 space-y-3 text-xs">
                  <div className="grid gap-1 sm:grid-cols-2">
                    <p><span className="font-semibold">Reference:</span> {revision.snapshot.reference}</p>
                    <p><span className="font-semibold">Number:</span> {revision.snapshot.number || 'Draft'}</p>
                    <p><span className="font-semibold">Scope:</span> {revision.snapshot.scope || '—'}</p>
                    <p><span className="font-semibold">Terms:</span> {revision.snapshot.terms || '—'}</p>
                    <p><span className="font-semibold">Exclusions:</span> {revision.snapshot.exclusions || '—'}</p>
                    <p><span className="font-semibold">Turnaround:</span> {revision.snapshot.turnaround || '—'}</p>
                    <p className="sm:col-span-2"><span className="font-semibold">Notes:</span> {revision.snapshot.notes || '—'}</p>
                  </div>
                  <div className="divide-y divide-slate-100">
                    {revision.snapshot.lines.map((line, lineIndex) => (
                      <div key={`${revision.id}-line-${lineIndex}`} className="flex justify-between gap-3 py-1.5">
                        <span>{line.description}{line.detail ? ` — ${line.detail}` : ''} × {line.qty}</span>
                        <span className="font-mono whitespace-nowrap">{formatCents(line.totalCents)}</span>
                      </div>
                    ))}
                  </div>
                  {revision.snapshot.workItems.length > 0 && (
                    <div>
                      <p className="font-semibold">Work items</p>
                      {revision.snapshot.workItems.map((item, itemIndex) => (
                        <p key={`${revision.id}-work-${itemIndex}`}>{item.title}{item.detail ? ` — ${item.detail}` : ''}</p>
                      ))}
                    </div>
                  )}
                  {revision.snapshot.intakeItems.length > 0 && (
                    <div>
                      <p className="font-semibold">Intake</p>
                      {revision.snapshot.intakeItems.map((item, itemIndex) => (
                        <p key={`${revision.id}-intake-${itemIndex}`}>{item.label}: {item.value}</p>
                      ))}
                    </div>
                  )}
                  {revision.snapshot.diagnosticSections.length > 0 && (
                    <div>
                      <p className="font-semibold">Diagnostics</p>
                      {revision.snapshot.diagnosticSections.map((section, sectionIndex) => (
                        <p key={`${revision.id}-diagnostic-${sectionIndex}`}>
                          {section.title} — {section.status}: {section.details}
                        </p>
                      ))}
                    </div>
                  )}
                </div>
              </details>
            ))}
          </div>
        </section>
      )}

      {/* Payment Modal */}
      <PaymentModal
        isOpen={isPaymentModalOpen}
        onClose={() => setIsPaymentModalOpen(false)}
        doc={doc}
        onSubmit={async (payInput) => {
          const existingIds = new Set((doc.payments || []).map((payment) => payment.id));
          const updated = await api.addPayment(doc.id, payInput);
          const matches = updated.payments.filter((payment) => payment.date === payInput.date && payment.amountCents === payInput.amountCents && payment.method === payInput.method && payment.reference === payInput.reference);
          const created = updated.payments.find((payment) => !existingIds.has(payment.id)) || matches[matches.length - 1];
          if (!created) throw new Error('Payment was saved, but its payment ID could not be confirmed. Refresh the invoice before retrying.');
          setDoc(updated);
          return created.id;
        }}
        onUploadProof={async (paymentId, file) => { await uploadProofForPayment(paymentId, file); }}
      />

      {/* Confirmation Modal */}
      {promptDialog}
      <ConfirmModal
        isOpen={confirmModal.isOpen}
        title={confirmModal.title}
        message={confirmModal.message}
        confirmLabel={confirmModal.confirmLabel}
        isDestructive={confirmModal.isDestructive}
        onConfirm={confirmModal.action}
        onCancel={() => setConfirmModal((prev) => ({ ...prev, isOpen: false }))}
        isLoading={actionLoading}
      />
    </div>
  );
};
