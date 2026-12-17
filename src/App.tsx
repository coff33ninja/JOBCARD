/**
 * @license
 * SPDX-License-Identifier: Apache-2.0
 */

import React, { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { Navbar, ActiveTab } from './components/Navbar.tsx';
import { DocType } from './api/types.ts';
import {
  AppNavigationState,
  ClientsNavigationState,
  restoreNavigationState,
  RegisterNavigationState,
  serializeNavigationState,
} from './navigation.ts';

const DashboardView = lazy(() => import('./views/DashboardView.tsx').then((m) => ({ default: m.DashboardView })));
const RegisterView = lazy(() => import('./views/RegisterView.tsx').then((m) => ({ default: m.RegisterView })));
const DocumentEditorView = lazy(() => import('./views/DocumentEditorView.tsx').then((m) => ({ default: m.DocumentEditorView })));
const DocumentDetailView = lazy(() => import('./views/DocumentDetailView.tsx').then((m) => ({ default: m.DocumentDetailView })));
const ClientsView = lazy(() => import('./views/ClientsView.tsx').then((m) => ({ default: m.ClientsView })));
const InventoryView = lazy(() => import('./views/InventoryView.tsx').then((m) => ({ default: m.InventoryView })));
const CatalogueAdminView = lazy(() => import('./views/CatalogueAdminView.tsx').then((m) => ({ default: m.CatalogueAdminView })));
const ProcurementAdminView = lazy(() => import('./views/ProcurementAdminView.tsx').then((m) => ({ default: m.ProcurementAdminView })));
const ContractsView = lazy(() => import('./views/ContractsView.tsx').then((m) => ({ default: m.ContractsView })));
const SettingsView = lazy(() => import('./views/SettingsView.tsx').then((m) => ({ default: m.SettingsView })));
const ApprovalQueueView = lazy(() => import('./views/ApprovalQueueView.tsx').then((m) => ({ default: m.ApprovalQueueView })));

type JobCardHistoryState = { jobCard: true; jobCardIndex: number; jobCardRoute: AppNavigationState };

function currentHistoryIndex(): number {
  const state = window.history.state as Partial<JobCardHistoryState> | null;
  return state?.jobCard === true && Number.isInteger(state.jobCardIndex)
    ? Math.max(0, state.jobCardIndex as number)
    : 0;
}

export default function App() {
  const historyIndex = useRef(0);
  const [route, setRoute] = useState<AppNavigationState>(() => {
    const existing = window.history.state as Partial<JobCardHistoryState> | null;
    const initial = restoreNavigationState(window.location.search, existing?.jobCardRoute);
    historyIndex.current = currentHistoryIndex();
    window.history.replaceState(
      { ...(existing && typeof existing === 'object' ? existing : {}), jobCard: true, jobCardIndex: historyIndex.current, jobCardRoute: initial },
      '',
      `${window.location.pathname}${serializeNavigationState(initial, window.location.search)}${window.location.hash}`,
    );
    return initial;
  });

  const routeRef = useRef(route);

  useEffect(() => {
    const restoreFromHistory = (event: PopStateEvent) => {
      historyIndex.current = currentHistoryIndex();
      const saved = event.state as Partial<JobCardHistoryState> | null;
      const restored = restoreNavigationState(window.location.search, saved?.jobCardRoute);
      routeRef.current = restored;
      setRoute(restored);
    };
    window.addEventListener('popstate', restoreFromHistory);
    return () => window.removeEventListener('popstate', restoreFromHistory);
  }, []);

  const writeRoute = (next: AppNavigationState, mode: 'push' | 'replace' = 'push') => {
    const nextIndex = mode === 'push' ? historyIndex.current + 1 : historyIndex.current;
    const url = `${window.location.pathname}${serializeNavigationState(next, window.location.search)}${window.location.hash}`;
    const state: JobCardHistoryState = { jobCard: true, jobCardIndex: nextIndex, jobCardRoute: next };
    if (mode === 'push') window.history.pushState(state, '', url);
    else window.history.replaceState(state, '', url);
    historyIndex.current = nextIndex;
    routeRef.current = next;
    setRoute(next);
  };

  const updateRegisterState = (patch: Partial<RegisterNavigationState>) => {
    writeRoute({ ...routeRef.current, register: { ...routeRef.current.register, ...patch } }, 'replace');
  };

  const updateClientsState = (patch: Partial<ClientsNavigationState>) => {
    writeRoute({ ...routeRef.current, clients: { ...routeRef.current.clients, ...patch } }, 'replace');
  };

  const handleNavigate = (tab: ActiveTab) => {
    if (tab === routeRef.current.activeTab) return;
    writeRoute({
      ...routeRef.current,
      activeTab: tab,
      currentDocId: tab === 'detail' || tab === 'editor' ? routeRef.current.currentDocId : null,
    });
  };

  const handleNewDoc = (type: DocType = 'invoice', clientId?: string) => {
    writeRoute({
      ...routeRef.current,
      activeTab: 'editor',
      currentDocId: null,
      editorInitialClientId: clientId,
      editorInitialType: type,
    });
  };

  const handleOpenDoc = (docId: string) => {
    writeRoute({ ...routeRef.current, activeTab: 'detail', currentDocId: docId, editorInitialClientId: undefined });
  };

  const handleEditDoc = (docId: string) => {
    writeRoute({ ...routeRef.current, activeTab: 'editor', currentDocId: docId, editorInitialClientId: undefined });
  };

  const goBackOrNavigate = (fallback: ActiveTab) => {
    if (historyIndex.current > 0) {
      window.history.back();
      return;
    }
    writeRoute({ ...routeRef.current, activeTab: fallback, currentDocId: null });
  };

  const handleDashboardNavigateToRegister = (filter?: { status?: string }) => {
    writeRoute({
      ...routeRef.current,
      activeTab: 'register',
      currentDocId: null,
      register: { ...routeRef.current.register, statusFilter: filter?.status || 'all' },
    });
  };

  return (
    <div className="min-h-screen bg-slate-100/70 text-slate-900 flex flex-col font-sans selection:bg-indigo-100 selection:text-indigo-900">
      <Navbar activeTab={route.activeTab} onNavigate={handleNavigate} onNewDoc={handleNewDoc} />

      <main className="min-w-0 flex-1 pb-16">
        <Suspense fallback={<div className="mx-auto max-w-7xl p-8 text-sm text-slate-500" role="status">Loading view...</div>}>
          {route.activeTab === 'dashboard' && (
            <DashboardView onNavigateToRegister={handleDashboardNavigateToRegister} onNavigateToNewDoc={handleNewDoc} />
          )}

          {route.activeTab === 'register' && (
            <RegisterView
              navigationState={routeRef.current.register}
              onNavigationStateChange={updateRegisterState}
              onOpenDocument={handleOpenDoc}
              onNewDocument={handleNewDoc}
            />
          )}

          {route.activeTab === 'clients' && (
            <ClientsView
              navigationState={route.clients}
              onNavigationStateChange={updateClientsState}
              onOpenDocument={handleOpenDoc}
              onNewDocumentForClient={(clientId) => handleNewDoc('invoice', clientId)}
            />
          )}

          {route.activeTab === 'inventory' && <InventoryView />}
          {route.activeTab === 'catalogue' && <CatalogueAdminView />}
          {route.activeTab === 'procurement' && <ProcurementAdminView />}
          {route.activeTab === 'contracts' && <ContractsView />}
          {route.activeTab === 'approvals' && <ApprovalQueueView />}
          {route.activeTab === 'settings' && <SettingsView />}

          {route.activeTab === 'editor' && (
            <DocumentEditorView
              docId={routeRef.current.currentDocId}
              initialType={routeRef.current.editorInitialType}
              initialClientId={routeRef.current.editorInitialClientId}
              onBack={() => goBackOrNavigate('register')}
              onSaved={(savedId) => writeRoute({ ...routeRef.current, activeTab: 'detail', currentDocId: savedId })}
            />
          )}

          {route.activeTab === 'detail' && routeRef.current.currentDocId && (
            <DocumentDetailView
              docId={routeRef.current.currentDocId}
              onBack={() => goBackOrNavigate('register')}
              onEdit={handleEditDoc}
              onNavigateToInvoice={handleOpenDoc}
            />
          )}
        </Suspense>
      </main>
    </div>
  );
}
