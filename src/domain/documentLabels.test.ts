import test from 'node:test';
import assert from 'node:assert/strict';
import { relatedDocumentLabel } from './documentLabels.ts';

test('related document label prefers the permanent document number', () => {
  assert.equal(relatedDocumentLabel({ number: 'INV-2026-009', status: 'sent' }), 'INV-2026-009');
});

test('related draft document never exposes its internal ID', () => {
  assert.equal(relatedDocumentLabel({ number: null, status: 'draft' }), 'Draft (unissued)');
});

test('related unnumbered non-draft document never exposes its internal ID', () => {
  assert.equal(relatedDocumentLabel({ number: null, status: 'open' }), 'Number unavailable');
});
