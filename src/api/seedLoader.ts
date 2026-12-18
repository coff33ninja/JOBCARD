import {
  Client,
  Doc,
  IntakeItem,
  DiagnosticSection,
  Authorization,
  Settings,
  Storage,
  Capabilities,
  ISODate,
} from './types.ts';
import { resolveRelativeDate, getTodayISO } from '../domain/dates.ts';
import { calculateTotals, calculateLineNetTotal, calculateLineDiscountCents } from '../domain/totals.ts';

export interface RawSeedDoc
  extends Omit<
    Doc,
    | 'subtotalCents'
    | 'taxCents'
    | 'totalCents'
    | 'createdAt'
    | 'updatedAt'
    | 'intakeItems'
    | 'diagnosticSections'
    | 'authorization'
  > {
  subtotalCents?: number;
  taxCents?: number;
  totalCents?: number;
  intakeItems?: IntakeItem[];
  diagnosticSections?: DiagnosticSection[];
  authorization?: Authorization;
  createdAt: string;
  updatedAt: string;
}

export interface RawSeedData {
  settings: Settings;
  storage: Storage;
  capabilities: Capabilities;
  clients: Client[];
  documents: RawSeedDoc[];
}

export interface LoadedSeedData {
  settings: Settings;
  storage: Storage;
  capabilities: Capabilities;
  clients: Client[];
  documents: Doc[];
}

export function loadSeed(raw: RawSeedData, todayISO: ISODate = getTodayISO()): LoadedSeedData {
  const settings: Settings = {
    ...raw.settings,
    backupEnabled: raw.settings.backupEnabled ?? false,
    backupDirectory: raw.settings.backupDirectory ?? '',
    backupIntervalDays: raw.settings.backupIntervalDays ?? 1,
    backupRetentionCount: raw.settings.backupRetentionCount ?? 14,
  };
  const storage: Storage = { ...raw.storage };
  const capabilities: Capabilities = { ...raw.capabilities };
  const clients: Client[] = raw.clients.map((c) => ({ ...c }));

  const taxRate = settings.taxRate || 0;

  const documents: Doc[] = raw.documents.map((rawDoc) => {
    // Resolve relative dates
    const issueDate = rawDoc.issueDate ? resolveRelativeDate(rawDoc.issueDate, todayISO) : null;
    const dueDate = rawDoc.dueDate ? resolveRelativeDate(rawDoc.dueDate, todayISO) : null;
    const validUntil = rawDoc.validUntil ? resolveRelativeDate(rawDoc.validUntil, todayISO) : null;
    const followUpDate = rawDoc.followUpDate ? resolveRelativeDate(rawDoc.followUpDate, todayISO) : null;
    const createdAt = rawDoc.createdAt ? resolveRelativeDate(rawDoc.createdAt, todayISO) : new Date().toISOString();
    const updatedAt = rawDoc.updatedAt ? resolveRelativeDate(rawDoc.updatedAt, todayISO) : new Date().toISOString();

    const payments = (rawDoc.payments || []).map((p) => ({
      ...p,
      date: resolveRelativeDate(p.date, todayISO),
    }));

    const lines = (rawDoc.lines || []).map((l) => ({...l,discountBasisPoints:l.discountBasisPoints||0,discountCents:calculateLineDiscountCents(l.qty,l.unitPriceCents,l.discountBasisPoints||0),totalCents:calculateLineNetTotal(l.qty,l.unitPriceCents,l.discountBasisPoints||0)}));
    const documentDiscountBasisPoints=rawDoc.documentDiscountBasisPoints||0;
    const totals = calculateTotals(lines, taxRate, payments,documentDiscountBasisPoints);

    return {
      ...rawDoc,
      issueDate,
      dueDate,
      validUntil,
      followUpDate,
      createdAt,
      updatedAt,
      lines,
      intakeItems: rawDoc.intakeItems || [],
      diagnosticSections: rawDoc.diagnosticSections || [],
      authorization: rawDoc.authorization || {
        technicianSignature: '',
        technicianDate: '',
        clientSignature: '',
        clientDate: '',
      },
      payments,
      subtotalCents: totals.subtotalCents,
      taxCents: totals.taxCents,
      totalCents: totals.totalCents,
      documentDiscountBasisPoints,documentDiscountCents:totals.documentDiscountCents,discountCents:totals.discountCents,
      depositCents: rawDoc.depositCents ?? null,
      folderPath: rawDoc.folderPath ?? null,
    };
  });

  return {
    settings,
    storage,
    capabilities,
    clients,
    documents,
  };
}
