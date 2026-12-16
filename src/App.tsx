/**
 * @license
 * SPDX-License-Identifier: Apache-2.0
 */

import React, { lazy, Suspense, useState } from 'react';
import { Navbar, ActiveTab } from './components/Navbar.tsx';
import { DocType } from './api/types.ts';

const DashboardView = lazy(() => import('./views/DashboardView.tsx').then((m) => ({ default: m.DashboardView })));
const RegisterView = lazy(() => import('./views/RegisterView.tsx').then((m) => ({ default: m.RegisterView })));
const DocumentEditorView = lazy(() => import('./views/DocumentEditorView.tsx').then((m) => ({ default: m.DocumentEditorView })));
const DocumentDetailView = lazy(() => import('./views/DocumentDetailView.tsx').then((m) => ({ default: m.DocumentDetailView })));
const ClientsView = lazy(() => import('./views/ClientsView.tsx').then((m) => ({ default: m.ClientsView })));
const InventoryView = lazy(() => import('./views/InventoryView.tsx').then((m) => ({ default: m.InventoryView })));
const SettingsView = lazy(() => import('./views/SettingsView.tsx').then((m) => ({ default: m.SettingsView })));
const ApprovalQueueView = lazy(() => import('./views/ApprovalQueueView.tsx').then((m) => ({ default: m.ApprovalQueueView })));

export default function App() {
  const [activeTab, setActiveTab] = useState<ActiveTab>('dashboard');
  const [currentDocId, setCurrentDocId] = useState<string | null>(null);
  const [editorInitialType, setEditorInitialType] = useState<DocType>('invoice');
  const [registerStatusFilter, setRegisterStatusFilter] = useState<string | undefined>(undefined);
  const [editorInitialClientId, setEditorInitialClientId] = useState<string | undefined>(undefined);

  const handleNavigate = (tab: ActiveTab, docId?: string) => {
    if (docId) {
      setCurrentDocId(docId);
    }
    setActiveTab(tab);
  };

  const handleNewDoc = (type: DocType = 'invoice') => {
    setCurrentDocId(null);
    setEditorInitialClientId(undefined);
    setEditorInitialType(type);
    setActiveTab('editor');
  };

  const handleOpenDoc = (docId: string) => {
    setCurrentDocId(docId);
    setActiveTab('detail');
  };

  const handleEditDoc = (docId: string) => {
    setCurrentDocId(docId);
    setActiveTab('editor');
  };

  const handleDashboardNavigateToRegister = (filter?: { status?: string }) => {
    setRegisterStatusFilter(filter?.status || 'all');
    setActiveTab('register');
  };

  return (
    <div className="min-h-screen bg-slate-100/70 text-slate-900 flex flex-col font-sans selection:bg-indigo-100 selection:text-indigo-900">
      <Navbar
        activeTab={activeTab}
        onNavigate={handleNavigate}
        onNewDoc={handleNewDoc}
      />

      <main className="flex-1 pb-16">
        <Suspense fallback={<div className="mx-auto max-w-7xl p-8 text-sm text-slate-500" role="status">Loading view...</div>}>
          {activeTab === 'dashboard' && (
            <DashboardView
              onNavigateToRegister={handleDashboardNavigateToRegister}
              onNavigateToNewDoc={handleNewDoc}
            />
          )}

          {activeTab === 'register' && (
            <RegisterView
              initialStatusFilter={registerStatusFilter}
              onOpenDocument={handleOpenDoc}
              onNewDocument={handleNewDoc}
            />
          )}

          {activeTab === 'clients' && (
            <ClientsView
              onOpenDocument={handleOpenDoc}
              onNewDocumentForClient={(clientId) => {
                setCurrentDocId(null);
                setEditorInitialClientId(clientId);
                setEditorInitialType('invoice');
                setActiveTab('editor');
              }}
            />
          )}

          {activeTab === 'inventory' && <InventoryView />}

          {activeTab === 'approvals' && <ApprovalQueueView />}

          {activeTab === 'settings' && <SettingsView />}

          {activeTab === 'editor' && (
            <DocumentEditorView
              docId={currentDocId}
              initialType={editorInitialType}
              initialClientId={editorInitialClientId}
              onBack={() => setActiveTab('register')}
              onSaved={(savedId) => {
                setCurrentDocId(savedId);
                setActiveTab('detail');
              }}
            />
          )}

          {activeTab === 'detail' && currentDocId && (
            <DocumentDetailView
              docId={currentDocId}
              onBack={() => setActiveTab('register')}
              onEdit={handleEditDoc}
              onNavigateToInvoice={(invId) => {
                setCurrentDocId(invId);
                setActiveTab('detail');
              }}
            />
          )}
        </Suspense>
      </main>
    </div>
  );
}
