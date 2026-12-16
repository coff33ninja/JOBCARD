import { Doc } from '../api/types.ts';

export function relatedDocumentLabel(document: Pick<Doc, 'number' | 'status'>): string {
  const number = document.number?.trim();
  if (number) return number;
  return document.status === 'draft' ? 'Draft (unissued)' : 'Number unavailable';
}
