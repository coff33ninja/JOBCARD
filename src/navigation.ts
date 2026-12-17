import type { ActiveTab } from './components/Navbar.tsx';
import type { DocType } from './api/types.ts';

export interface RegisterNavigationState {
  showingArchived: boolean;
  typeFilter: 'all' | 'invoice' | 'quotation' | 'jobcard';
  statusFilter: string;
  clientIdFilter: string;
  searchQuery: string;
  dateFrom: string;
  dateTo: string;
}

export interface ClientsNavigationState {
  showArchived: boolean;
  searchQuery: string;
  selectedClientId: string;
}

export interface AppNavigationState {
  activeTab: ActiveTab;
  currentDocId: string | null;
  editorInitialType: DocType;
  editorInitialClientId: string | undefined;
  register: RegisterNavigationState;
  clients: ClientsNavigationState;
}

export const DEFAULT_NAVIGATION_STATE: AppNavigationState = {
  activeTab: 'dashboard',
  currentDocId: null,
  editorInitialType: 'invoice',
  editorInitialClientId: undefined,
  register: { showingArchived: false, typeFilter: 'all', statusFilter: 'all', clientIdFilter: 'all', searchQuery: '', dateFrom: '', dateTo: '' },
  clients: { showArchived: false, searchQuery: '', selectedClientId: '' },
};

const validTabs = new Set<ActiveTab>(['dashboard', 'register', 'clients', 'inventory', 'catalogue', 'procurement', 'contracts', 'approvals', 'settings', 'editor', 'detail']);
const validDocTypes = new Set<DocType>(['invoice', 'quotation', 'jobcard']);
const validRegisterTypes = new Set<RegisterNavigationState['typeFilter']>(['all', 'invoice', 'quotation', 'jobcard']);

function readBoolean(params: URLSearchParams, key: string): boolean {
  return params.get(key) === '1';
}

/** Parses route identity and legacy filter parameters from the URL. */
export function parseNavigationState(search: string): AppNavigationState {
  const params = new URLSearchParams(search);
  const tab = params.get('jc_tab') as ActiveTab | null;
  const type = params.get('jc_r_type') as RegisterNavigationState['typeFilter'] | null;
  const docType = params.get('jc_kind') as DocType | null;
  return {
    activeTab: tab && validTabs.has(tab) ? tab : 'dashboard',
    currentDocId: params.get('jc_doc'),
    editorInitialType: docType && validDocTypes.has(docType) ? docType : 'invoice',
    editorInitialClientId: params.get('jc_editor_client') || undefined,
    register: {
      showingArchived: readBoolean(params, 'jc_r_archived'),
      typeFilter: type && validRegisterTypes.has(type) ? type : 'all',
      statusFilter: params.get('jc_r_status') ?? 'all',
      clientIdFilter: params.get('jc_r_client') ?? 'all',
      searchQuery: params.get('jc_r_search') ?? '',
      dateFrom: params.get('jc_r_from') ?? '',
      dateTo: params.get('jc_r_to') ?? '',
    },
    clients: {
      showArchived: readBoolean(params, 'jc_c_archived'),
      searchQuery: params.get('jc_c_search') ?? '',
      selectedClientId: params.get('jc_c_selected') ?? '',
    },
  };
}

/** Restores validated per-entry UI state without putting search terms in URLs. */
export function restoreNavigationState(search: string, persisted: unknown): AppNavigationState {
  const fromURL = parseNavigationState(search);
  if (!persisted || typeof persisted !== 'object') return fromURL;
  const saved = persisted as Partial<AppNavigationState>;
  const register: Partial<RegisterNavigationState> = saved.register && typeof saved.register === 'object' ? saved.register : {};
  const clients: Partial<ClientsNavigationState> = saved.clients && typeof saved.clients === 'object' ? saved.clients : {};
  return {
    activeTab: saved.activeTab && validTabs.has(saved.activeTab) ? saved.activeTab : fromURL.activeTab,
    currentDocId: typeof saved.currentDocId === 'string' ? saved.currentDocId : fromURL.currentDocId,
    editorInitialType: saved.editorInitialType && validDocTypes.has(saved.editorInitialType)
      ? saved.editorInitialType
      : fromURL.editorInitialType,
    editorInitialClientId: typeof saved.editorInitialClientId === 'string'
      ? saved.editorInitialClientId
      : fromURL.editorInitialClientId,
    register: {
      showingArchived: typeof register.showingArchived === 'boolean' ? register.showingArchived : fromURL.register.showingArchived,
      typeFilter: register.typeFilter && validRegisterTypes.has(register.typeFilter) ? register.typeFilter : fromURL.register.typeFilter,
      statusFilter: typeof register.statusFilter === 'string' ? register.statusFilter : fromURL.register.statusFilter,
      clientIdFilter: typeof register.clientIdFilter === 'string' ? register.clientIdFilter : fromURL.register.clientIdFilter,
      searchQuery: typeof register.searchQuery === 'string' ? register.searchQuery : fromURL.register.searchQuery,
      dateFrom: typeof register.dateFrom === 'string' ? register.dateFrom : fromURL.register.dateFrom,
      dateTo: typeof register.dateTo === 'string' ? register.dateTo : fromURL.register.dateTo,
    },
    clients: {
      showArchived: typeof clients.showArchived === 'boolean' ? clients.showArchived : fromURL.clients.showArchived,
      searchQuery: typeof clients.searchQuery === 'string' ? clients.searchQuery : fromURL.clients.searchQuery,
      selectedClientId: typeof clients.selectedClientId === 'string' ? clients.selectedClientId : fromURL.clients.selectedClientId,
    },
  };
}

/** Serializes route identity only; private search/filter state stays in history.state. */
export function serializeNavigationState(state: AppNavigationState, currentSearch = ''): string {
  const params = new URLSearchParams(currentSearch);
  ['jc_tab', 'jc_doc', 'jc_kind', 'jc_editor_client', 'jc_r_archived', 'jc_r_type', 'jc_r_status', 'jc_r_client', 'jc_r_search', 'jc_r_from', 'jc_r_to', 'jc_c_archived', 'jc_c_search', 'jc_c_selected']
    .forEach((key) => params.delete(key));
  params.set('jc_tab', state.activeTab);
  if (state.currentDocId) params.set('jc_doc', state.currentDocId);
  if (state.activeTab === 'editor' || state.activeTab === 'detail') {
    params.set('jc_kind', state.editorInitialType);
    if (state.editorInitialClientId) params.set('jc_editor_client', state.editorInitialClientId);
  }
  const query = params.toString();
  return query ? `?${query}` : '';
}
