import assert from 'node:assert/strict';
import test from 'node:test';
import {
  DEFAULT_NAVIGATION_STATE,
  parseNavigationState,
  restoreNavigationState,
  serializeNavigationState,
} from './navigation.ts';

test('history state restores active view, document and editor client after reload', () => {
  const state = { ...DEFAULT_NAVIGATION_STATE, activeTab: 'editor' as const, currentDocId: 'doc-123', editorInitialType: 'quotation' as const, editorInitialClientId: 'client-456' };
  const url = serializeNavigationState(state);
  assert.deepEqual(restoreNavigationState(url, state), state);
  assert.equal(parseNavigationState(url).activeTab, 'editor');
});

test('register search, filters, archived mode and date range restore from history state', () => {
  const state = { ...DEFAULT_NAVIGATION_STATE, activeTab: 'register' as const, register: { showingArchived: true, typeFilter: 'quotation' as const, statusFilter: 'sent', clientIdFilter: 'client-1', searchQuery: 'screen repair & hinge', dateFrom: '2026-01-01', dateTo: '2026-12-31' } };
  const url = serializeNavigationState(state);
  assert.deepEqual(restoreNavigationState(url, state), state);
  assert.doesNotMatch(url, /screen|client-1|2026-01-01/);
});

test('client search and selected client restore from history state without URL disclosure', () => {
  const state = { ...DEFAULT_NAVIGATION_STATE, activeTab: 'clients' as const, clients: { showArchived: false, searchQuery: 'OPENCODE-FE-CHECK-001', selectedClientId: 'cli-bc4dbf5134af' } };
  const url = serializeNavigationState(state);
  assert.deepEqual(restoreNavigationState(url, state), state);
  assert.doesNotMatch(url, /OPENCODE|cli-bc4dbf5134af/);
});

test('legacy URL filters remain readable and unrelated query parameters survive', () => {
  const parsed = parseNavigationState('?jc_tab=not-a-view&jc_r_type=invalid&jc_r_search=legacy&keep=1');
  assert.equal(parsed.activeTab, 'dashboard');
  assert.equal(parsed.register.typeFilter, 'all');
  assert.equal(parsed.register.searchQuery, 'legacy');
  const serialized = serializeNavigationState(DEFAULT_NAVIGATION_STATE, '?keep=1&other=value');
  assert.match(serialized, /keep=1/);
  assert.match(serialized, /other=value/);
  assert.doesNotMatch(serialized, /jc_r_search/);
});

test('invalid persisted state falls back to the URL defaults', () => {
  const restored = restoreNavigationState('?jc_tab=settings', { activeTab: 'not-a-tab', register: { searchQuery: 42 } });
  assert.equal(restored.activeTab, 'settings');
  assert.equal(restored.register.searchQuery, '');
});

test('procurement administration tab is a valid persisted route', () => {
  const state = { ...DEFAULT_NAVIGATION_STATE, activeTab: 'procurement' as const };
  const url = serializeNavigationState(state);
  assert.equal(parseNavigationState(url).activeTab, 'procurement');
  assert.equal(restoreNavigationState(url, state).activeTab, 'procurement');
});

test('contracts administration tab is a valid persisted route', () => {
  const state = { ...DEFAULT_NAVIGATION_STATE, activeTab: 'contracts' as const };
  const url = serializeNavigationState(state);
  assert.equal(parseNavigationState(url).activeTab, 'contracts');
  assert.equal(restoreNavigationState(url, state).activeTab, 'contracts');
});

test('catalogue administration tab is a valid persisted route', () => {
  const state = { ...DEFAULT_NAVIGATION_STATE, activeTab: 'catalogue' as const };
  const url = serializeNavigationState(state);
  assert.equal(parseNavigationState(url).activeTab, 'catalogue');
  assert.equal(restoreNavigationState(url, state).activeTab, 'catalogue');
});
