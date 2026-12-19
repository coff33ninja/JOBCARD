import React, { useState, useEffect } from 'react';
import {
  Building2,
  Landmark,
  FileCheck2,
  FolderOpen,
  Copy,
  Check,
  Download,
  Save,
  CheckCircle2,
  AlertCircle,
  Database,
  RefreshCw,
} from 'lucide-react';
import type { Settings, Storage, BackupStatus, DataImportResult } from '../api/types.ts';
import { getApiClient } from '../api/factory.ts';
import { downloadBlob } from '../utils/download.ts';
import { getTodayISO } from '../domain/dates.ts';

const MAX_BRANDING_IMAGE_BYTES = 256 * 1024;

export const SettingsView: React.FC = () => {
  const [settings, setSettings] = useState<Settings | null>(null);
  const [storage, setStorage] = useState<Storage | null>(null);
  const [backupStatus, setBackupStatus] = useState<BackupStatus | null>(null);
  const [runningBackup, setRunningBackup] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<{ type: 'success' | 'error'; text: string } | null>(null);
  const [downloading, setDownloading] = useState(false);
  const [exportingProfile, setExportingProfile] = useState(false);
  const [importingProfile, setImportingProfile] = useState(false);
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importDestination, setImportDestination] = useState("");
  const [importedProfile, setImportedProfile] = useState<DataImportResult | null>(null);
  const [activatingProfile, setActivatingProfile] = useState(false);
  const [moveDestination, setMoveDestination] = useState("");
  const [movingData, setMovingData] = useState(false);
  const [clientsDestination, setClientsDestination] = useState("");
  const [templatesDestination, setTemplatesDestination] = useState("");

  const api = getApiClient();

  const handleBrandingImageSelect = (
    event: React.ChangeEvent<HTMLInputElement>,
    field: keyof Pick<Settings, 'companyLogo' | 'technicianSignatureImage'>,
    label: string,
  ) => {
    const files = event.currentTarget.files;
    event.target.value = '';
    if (files === null) return;
    const file = files.item(0);
    if (file === null) return;

    if (file.type !== 'image/png' && file.type !== 'image/jpeg') {
      setStatusMsg({ type: 'error', text: `${label} must be a PNG or JPEG image.` });
      return;
    }
    if (file.size < 1 || file.size > MAX_BRANDING_IMAGE_BYTES) {
      setStatusMsg({ type: 'error', text: `${label} must be between 1 byte and 256 KiB.` });
      return;
    }

    const reader = new FileReader();
    reader.onerror = () => {
      setStatusMsg({ type: 'error', text: `Could not read the selected ${label.toLowerCase()} file.` });
    };
    reader.onload = () => {
      const dataUrl = reader.result;
      if (typeof dataUrl !== 'string' || !dataUrl.startsWith(`data:${file.type};base64,`)) {
        setStatusMsg({ type: 'error', text: `Could not read the selected ${label.toLowerCase()} file.` });
        return;
      }

      setSettings((current) => {
        if (current === null) return current;
        return field === 'companyLogo'
          ? { ...current, companyLogo: dataUrl }
          : { ...current, technicianSignatureImage: dataUrl };
      });
      setStatusMsg({ type: 'success', text: `${label} selected. Save Settings to persist the change.` });
    };
    reader.readAsDataURL(file);
  };

  const handleBrandingImageRemove = (
    field: keyof Pick<Settings, 'companyLogo' | 'technicianSignatureImage'>,
    label: string,
  ) => {
    setSettings((current) => {
      if (current === null) return current;
      return field === 'companyLogo'
        ? { ...current, companyLogo: undefined }
        : { ...current, technicianSignatureImage: undefined };
    });
    setStatusMsg({ type: 'success', text: `${label} will be removed when you save settings.` });
  };

  useEffect(() => {
    let isMounted = true;
    const loadSettings = async () => {
      try {
        setLoading(true);
        const [settingsData, storageData, backupData] = await Promise.all([
          api.getSettings(),
          api.getStorage(),
          api.getBackupStatus(),
        ]);
        if (isMounted) {
          setSettings(settingsData);
          setStorage(storageData);
          setBackupStatus(backupData);
        }
      } catch (err: unknown) {
        if (isMounted) {
          setStatusMsg({
            type: 'error',
            text: err instanceof Error ? err.message : 'Failed to load configuration',
          });
        }
      } finally {
        if (isMounted) {
          setLoading(false);
        }
      }
    };

    loadSettings();
    return () => {
      isMounted = false;
    };
  }, []);

  useEffect(() => {
    let active = true;
    const refreshBackupStatus = async () => {
      try {
        const status = await api.getBackupStatus();
        if (active) setBackupStatus(status);
      } catch {
        // Keep the last known status visible if a background refresh fails.
      }
    };
    const interval = window.setInterval(refreshBackupStatus, 30_000);
    return () => {
      active = false;
      window.clearInterval(interval);
    };
  }, []);

  const handleCopy = (key: string, text: string) => {
    navigator.clipboard.writeText(text);
    setCopiedKey(key);
    setTimeout(() => {
      setCopiedKey(null);
    }, 2000);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!settings) return;

    try {
      setSaving(true);
      setStatusMsg(null);
      const updated = await api.updateSettings(settings);
      setSettings(updated);
      setBackupStatus(await api.getBackupStatus());
      setStatusMsg({ type: 'success', text: 'Settings updated successfully.' });
    } catch (err: unknown) {
      setStatusMsg({
        type: 'error',
        text: err instanceof Error ? err.message : 'Failed to update settings',
      });
    } finally {
      setSaving(false);
    }
  };

  const handleRunBackup = async () => {
    try {
      setRunningBackup(true);
      setStatusMsg(null);
      const status = await api.runBackup();
      setBackupStatus(status);
      setStatusMsg({ type: 'success', text: 'Backup created and verified successfully.' });
    } catch (err: unknown) {
      try { setBackupStatus(await api.getBackupStatus()); } catch { /* retain the last known status */ }
      setStatusMsg({ type: 'error', text: err instanceof Error ? err.message : 'Backup failed.' });
    } finally {
      setRunningBackup(false);
    }
  };

  const formatBackupTime = (value?: string) => value
    ? new Date(value).toLocaleString()
    : 'Never';

  const handleExportFullProfile = async () => {
    try {
      setExportingProfile(true);
      setStatusMsg(null);
      const blob = await api.exportFullBackup();
      downloadBlob(blob, "jobcard-full-backup-" + getTodayISO() + ".zip");
      setStatusMsg({ type: "success", text: "Full-profile backup exported. The archive includes the database, attachments, client files and templates." });
    } catch (err: unknown) {
      setStatusMsg({ type: "error", text: err instanceof Error ? err.message : "Full-profile export failed." });
    } finally {
      setExportingProfile(false);
    }
  };

  const handleImportProfile = async () => {
    if (!importFile) {
      setStatusMsg({ type: "error", text: "Choose a JobCard backup ZIP or SQLite database first." });
      return;
    }
    if (!importDestination.trim()) {
      setStatusMsg({ type: "error", text: "Choose a new, unused destination folder for the imported profile." });
      return;
    }
    const confirmed = window.confirm("Import this file into a NEW profile folder? The existing active profile and source file will remain untouched. Existing folders will never be overwritten.");
    if (!confirmed) return;
    try {
      setImportingProfile(true);
      setStatusMsg(null);
      const result = await api.importData(importFile, importDestination.trim());
      setImportedProfile(result);
      const schemaText = result.sourceVersion !== undefined ? " | Schema " + result.sourceVersion + " -> " + result.targetVersion : "";
      setStatusMsg({ type: "success", text: result.message + " Data: " + result.dataDir + " | Clients: " + result.clientsDir + " | Templates: " + result.templatesDir + schemaText + ". Use the activation button below to switch to the imported profile. The previous profile remains available on disk." });
      setImportFile(null);
      const input = document.getElementById("jobcard-import-file") as HTMLInputElement | null;
      if (input) input.value = "";
    } catch (err: unknown) {
      setStatusMsg({ type: "error", text: err instanceof Error ? err.message : "Import failed. The active profile was not changed." });
    } finally {
      setImportingProfile(false);
    }
  };
  const handleActivateImportedProfile = async () => {
    if (!importedProfile) return;
    if (!window.confirm("Switch JobCard to the verified imported profile and restart now? The current profile will remain on disk and can be selected again later.")) return;
    try {
      setActivatingProfile(true);
      setStatusMsg({ type: "success", text: "Switching to the imported profile. JobCard will restart shortly." });
      await api.activateImportedProfile(importedProfile.destination);
    } catch (err: unknown) {
      setActivatingProfile(false);
      setStatusMsg({ type: "error", text: err instanceof Error ? err.message : "Could not activate the imported profile. The current profile remains active." });
    }
  };
  const handleMoveDataLocation = async () => {
    if (!moveDestination.trim()) {
      setStatusMsg({ type: "error", text: "Enter a new absolute folder path for the JobCard data directory." });
      return;
    }
    if (!window.confirm("Move the complete JobCard data folder to this location? JobCard will create and verify a full-profile safety backup, close the database, move the data, and restart. Client and template folders inside the data directory move with it.")) return;
    try {
      setMovingData(true);
      setStatusMsg({ type: "success", text: "Preparing a verified backup and moving the data folder. JobCard will restart shortly." });
      await api.moveDataLocation(moveDestination.trim());
    } catch (err: unknown) {
      setMovingData(false);
      setStatusMsg({ type: "error", text: err instanceof Error ? err.message : "Data-folder move failed. The current data location remains active." });
    }
  };
  const handlePickFolder = async (kind: "data" | "clients" | "templates" | "backups" | "import") => {
    const initial = kind === "data" ? moveDestination || storage?.dataDir || ""
      : kind === "clients" ? clientsDestination || storage?.clientsDir || ""
      : kind === "templates" ? templatesDestination || storage?.templatesDir || ""
      : kind === "backups" ? settings?.backupDirectory || ""
      : importDestination.includes("\\") ? importDestination.slice(0, importDestination.lastIndexOf("\\")) : "";
    try {
      const selected = await api.pickStorageFolder(initial, kind);
      if (!selected) return;
      if (kind === "data") setMoveDestination(selected);
      else if (kind === "clients") setClientsDestination(selected);
      else if (kind === "templates") setTemplatesDestination(selected);
      else if (kind === "backups") setSettings(current => current ? { ...current, backupDirectory: selected } : current);
      else {
        const stamp = new Date().toISOString().replace(/[:.]/g, "-");
        setImportDestination(`${selected}\\JobCard-Imported-${stamp}`);
      }
    } catch (err: unknown) {
      setStatusMsg({ type: "error", text: err instanceof Error ? err.message : "Could not open the native folder picker." });
    }
  };
  const handleMoveSeparateFolder = async (kind: "clients" | "templates", destination: string) => {
    if (!destination.trim()) return;
    const label = kind === "clients" ? "client files" : "templates";
    if (!window.confirm(`Move the existing ${label} folder to ${destination}? A verified backup will be created first and JobCard will restart.`)) return;
    try {
      setMovingData(true);
      setStatusMsg({ type: "success", text: `Moving ${label} and restarting JobCard...` });
      await api.moveDataLocation(destination.trim(), kind);
    } catch (err: unknown) {
      setMovingData(false);
      setStatusMsg({ type: "error", text: err instanceof Error ? err.message : `Could not move ${label}.` });
    }
  };
  const handleDownloadRegister = async () => {
    try {
      setDownloading(true);
      const blob = await api.exportRegisterSpreadsheet();
      downloadBlob(blob, `jobcard-register-${getTodayISO()}.xlsx`);
    } catch (err: unknown) {
      setStatusMsg({ type: 'error', text: err instanceof Error ? err.message : 'Spreadsheet export failed' });
    } finally {
      setDownloading(false);
    }
  };

  if (loading || !settings) {
    return (
      <div className="flex items-center justify-center min-h-[400px]">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-slate-900" />
      </div>
    );
  }

  return (
    <div className="max-w-4xl mx-auto px-4 sm:px-6 py-6 space-y-6">
      <div className="pb-4 border-b border-slate-200">
        <h1 className="text-xl sm:text-2xl font-black text-slate-900 tracking-tight">
          Application Settings
        </h1>
        <p className="text-xs text-slate-500 mt-0.5">
          Configure business identity, banking payment details, and inspect local storage directories.
        </p>
      </div>

      {statusMsg && (
        <div
          role={statusMsg.type === 'error' ? 'alert' : 'status'}
          aria-atomic="true"
          className={`flex items-center gap-2 p-3 text-xs rounded-md ${
            statusMsg.type === 'error'
              ? 'bg-rose-50 text-rose-800 border border-rose-200'
              : 'bg-emerald-50 text-emerald-800 border border-emerald-200'
          }`}
        >
          {statusMsg.type === 'error' ? (
            <AlertCircle className="w-4 h-4 shrink-0" />
          ) : (
            <CheckCircle2 className="w-4 h-4 shrink-0" />
          )}
          <span>{statusMsg.text}</span>
        </div>
      )}

      <form onSubmit={handleSave} className="space-y-6">
        {/* Business Profile */}
        <div className="bg-white border border-slate-200 rounded-lg p-5 shadow-xs space-y-4">
          <div className="flex items-center gap-2 pb-2 border-b border-slate-100">
            <Building2 className="w-4 h-4 text-indigo-600" />
            <h2 className="text-sm font-bold text-slate-800">Business Identity & Contact</h2>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
            <div>
              <label htmlFor="settings-business-name" className="block font-semibold text-slate-700 mb-1">
                Business Name <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-business-name"
                type="text"
                required
                value={settings.businessName}
                onChange={(e) => setSettings({ ...settings, businessName: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              />
            </div>
            <div>
              <label htmlFor="settings-person" className="block font-semibold text-slate-700 mb-1">
                Proprietor / Contact Person <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-person"
                type="text"
                required
                value={settings.person}
                onChange={(e) => setSettings({ ...settings, person: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              />
            </div>
            <div>
              <label htmlFor="settings-phone" className="block font-semibold text-slate-700 mb-1">
                Phone Number <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-phone"
                type="text"
                required
                value={settings.phone}
                onChange={(e) => setSettings({ ...settings, phone: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs font-mono"
              />
            </div>
            <div>
              <label htmlFor="settings-email" className="block font-semibold text-slate-700 mb-1">
                Email Address <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-email"
                type="email"
                required
                value={settings.email}
                onChange={(e) => setSettings({ ...settings, email: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              />
            </div>
            <div className="sm:col-span-2">
              <label htmlFor="settings-location" className="block font-semibold text-slate-700 mb-1">
                Business Location / City <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-location"
                type="text"
                required
                value={settings.location}
                onChange={(e) => setSettings({ ...settings, location: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              />
            </div>
          </div>
        </div>

        {/* Branding Assets */}
        <div className="bg-white border border-slate-200 rounded-lg p-5 shadow-xs space-y-4">
          <div className="flex items-center gap-2 pb-2 border-b border-slate-100">
            <Building2 className="w-4 h-4 text-indigo-600" />
            <h2 className="text-sm font-bold text-slate-800">Client Document Branding</h2>
          </div>
          <p className="text-xs text-slate-500">
            Add images used in job cards, quotations, and invoices. PNG and JPEG files up to 256 KiB each are supported, with dimensions up to 4096 ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â 4096 pixels and 16 megapixels.
          </p>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
            {([
              { field: 'companyLogo', label: 'Company Logo', id: 'company-logo' },
              { field: 'technicianSignatureImage', label: 'Technician Signature', id: 'technician-signature' },
            ] as const).map(({ field, label, id }) => (
              <div key={field} className="space-y-2">
                <label htmlFor={id} className="block font-semibold text-slate-700">{label}</label>
                <input
                  id={id}
                  type="file"
                  accept="image/png,image/jpeg"
                  aria-label={label}
                  onChange={(event) => { handleBrandingImageSelect(event, field, label); }}
                  className="block w-full text-xs text-slate-600 file:mr-3 file:rounded-md file:border file:border-slate-300 file:bg-slate-50 file:px-3 file:py-1.5 file:text-xs file:font-semibold"
                />
                {settings[field] ? (
                  <div className="flex items-center gap-3">
                    <img
                      src={settings[field]}
                      alt={`${label} preview`}
                      className="max-h-20 max-w-48 rounded border border-slate-200 object-contain"
                    />
                    <button
                      type="button"
                      onClick={() => handleBrandingImageRemove(field, label)}
                      className="text-rose-700 hover:text-rose-900 font-semibold"
                    >
                      Remove
                    </button>
                  </div>
                ) : null}
              </div>
            ))}
          </div>
        </div>

        {/* Banking Details */}
        <div className="bg-white border border-slate-200 rounded-lg p-5 shadow-xs space-y-4">
          <div className="flex items-center gap-2 pb-2 border-b border-slate-100">
            <Landmark className="w-4 h-4 text-emerald-600" />
            <h2 className="text-sm font-bold text-slate-800">Banking & Settlement Details</h2>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
            <div>
              <label htmlFor="settings-bank-name" className="block font-semibold text-slate-700 mb-1">
                Bank Name <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-bank-name"
                type="text"
                required
                value={settings.bankName}
                onChange={(e) => setSettings({ ...settings, bankName: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              />
            </div>
            <div>
              <label htmlFor="settings-account-holder" className="block font-semibold text-slate-700 mb-1">
                Account Holder <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-account-holder"
                type="text"
                required
                value={settings.accountHolder}
                onChange={(e) => setSettings({ ...settings, accountHolder: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              />
            </div>
            <div>
              <label htmlFor="settings-account-number" className="block font-semibold text-slate-700 mb-1">
                Account Number <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-account-number"
                type="text"
                required
                value={settings.accountNumber}
                onChange={(e) => setSettings({ ...settings, accountNumber: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs font-mono"
              />
            </div>
            <div>
              <label htmlFor="settings-branch-code" className="block font-semibold text-slate-700 mb-1">
                Branch Code <span className="text-rose-500">*</span>
              </label>
              <input
                id="settings-branch-code"
                type="text"
                required
                value={settings.branchCode}
                onChange={(e) => setSettings({ ...settings, branchCode: e.target.value })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs font-mono"
              />
            </div>
          </div>
        </div>

        {/* Invoice & Quotation Defaults */}
        <div className="bg-white border border-slate-200 rounded-lg p-5 shadow-xs space-y-4">
          <div className="flex items-center gap-2 pb-2 border-b border-slate-100">
            <FileCheck2 className="w-4 h-4 text-blue-600" />
            <h2 className="text-sm font-bold text-slate-800">Tax & Default Document Terms</h2>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 text-xs">
            <div>
              <label htmlFor="settings-tax-rate" className="block font-semibold text-slate-700 mb-1">
                VAT Tax Rate
              </label>
              <select
                id="settings-tax-rate"
                value={settings.taxRate}
                onChange={(e) => setSettings({ ...settings, taxRate: parseFloat(e.target.value) })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              >
                <option value="0">0% (Non-VAT Vendor)</option>
                <option value="0.15">15% (Standard South Africa VAT)</option>
              </select>
              <span className="text-[10px] text-slate-500 mt-1 block">
                Non-VAT vendors display "VAT (Non-VAT Vendor): R0.00"
              </span>
            </div>
            <div>
              <label htmlFor="settings-default-terms" className="block font-semibold text-slate-700 mb-1">
                Default Payment Terms (Days)
              </label>
              <input
                id="settings-default-terms"
                type="number"
                min="1"
                required
                value={settings.defaultTermsDays}
                onChange={(e) => setSettings({ ...settings, defaultTermsDays: parseInt(e.target.value, 10) || 7 })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              />
            </div>
            <div>
              <label htmlFor="settings-quote-validity" className="block font-semibold text-slate-700 mb-1">
                Quote Validity (Days)
              </label>
              <input
                id="settings-quote-validity"
                type="number"
                min="1"
                required
                value={settings.quoteValidityDays}
                onChange={(e) => setSettings({ ...settings, quoteValidityDays: parseInt(e.target.value, 10) || 14 })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs"
              />
            </div>
          </div>
        </div>

        {/* Automated Backup & Recovery */}
        <div className="bg-white border border-slate-200 rounded-lg p-5 shadow-xs space-y-4">
          <div className="flex items-center gap-2 pb-2 border-b border-slate-100">
            <Database className="w-4 h-4 text-indigo-600" />
            <h2 className="text-sm font-bold text-slate-800">Automatic Backups & Recovery</h2>
          </div>
          <p className="text-xs text-slate-500">
            Backups contain the database, client files, and document templates. Choose a separate folder, ideally on another physical drive or trusted backup volume. Cloud-sync folders may provide off-device copies, but their sharing and retention settings are outside JobCard's control.
          </p>
          <label className="flex items-center gap-2 text-xs font-semibold text-slate-800">
            <input
              type="checkbox"
              checked={settings.backupEnabled}
              onChange={(e) => setSettings({ ...settings, backupEnabled: e.target.checked })}
              className="rounded border-slate-300"
            />
            Enable automatic backups
          </label>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 text-xs">
            <div className="sm:col-span-3">
              <label htmlFor="backup-directory" className="block font-semibold text-slate-700 mb-1">
                Backup folder (absolute path)
              </label>
              <div className="flex gap-2">
                <input
                  id="backup-directory"
                  type="text"
                  value={settings.backupDirectory}
                  onChange={(e) => setSettings({ ...settings, backupDirectory: e.target.value })}
                  placeholder="e.g. D:\\JobCard Backups"
                  className="min-w-0 flex-1 px-3 py-2 bg-slate-50 border border-slate-300 rounded-md focus:bg-white text-xs font-mono"
                />
                <button type="button" onClick={() => handlePickFolder("backups")} className="inline-flex shrink-0 items-center gap-1 px-3 py-2 border border-slate-300 rounded-md text-xs font-semibold hover:bg-slate-50"><FolderOpen className="w-3.5 h-3.5" />Browse</button>
              </div>
              <p className="mt-1 text-[10px] text-slate-500">
                Must be outside the application data and client-file folders. The app will also reject a destination inside the templates folder.
              </p>
            </div>
            <div>
              <label htmlFor="backup-interval" className="block font-semibold text-slate-700 mb-1">Run every (days)</label>
              <input
                id="backup-interval"
                type="number"
                min="1"
                max="365"
                value={settings.backupIntervalDays}
                onChange={(e) => setSettings({ ...settings, backupIntervalDays: Number(e.target.value) })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md text-xs"
              />
            </div>
            <div>
              <label htmlFor="backup-retention" className="block font-semibold text-slate-700 mb-1">Keep verified backups</label>
              <input
                id="backup-retention"
                type="number"
                min="1"
                max="100"
                value={settings.backupRetentionCount}
                onChange={(e) => setSettings({ ...settings, backupRetentionCount: Number(e.target.value) })}
                className="w-full px-3 py-2 bg-slate-50 border border-slate-300 rounded-md text-xs"
              />
            </div>
          </div>
          <div className="rounded-md border border-slate-200 bg-slate-50 p-3 space-y-2 text-xs">
            <div className="flex items-center justify-between gap-3">
              <span className="font-semibold text-slate-700">Automatic schedule</span>
              <span className={backupStatus?.enabled ? 'text-emerald-700 font-semibold' : 'text-slate-500'}>
                {backupStatus?.enabled ? 'Enabled' : 'Disabled'}
              </span>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 text-slate-600">
              <div>Last successful backup: <strong>{formatBackupTime(backupStatus?.lastSuccessAt)}</strong></div>
              <div>Next scheduled run: <strong>{backupStatus?.enabled ? formatBackupTime(backupStatus.nextRunAt) : 'Not scheduled'}</strong></div>
              <div>Verified archives retained: <strong>{backupStatus?.retainedCount ?? 0}</strong></div>
              <div>Most recent archive: <strong className="font-mono">{backupStatus?.lastBackup || 'None'}</strong></div>
            </div>
            {backupStatus?.lastError && (
              <p role="alert" className="text-rose-700">{backupStatus.lastError}</p>
            )}
            <div className="pt-2 border-t border-slate-200 flex flex-wrap items-center justify-between gap-3">
              <span className="text-[10px] text-slate-500">
                Manual backup is available once a separate destination folder is configured.
              </span>
              <button
                type="button"
                onClick={handleRunBackup}
                disabled={runningBackup || backupStatus?.running || !settings.backupDirectory.trim()}
                className="inline-flex items-center gap-2 px-3 py-2 rounded-md bg-slate-900 text-white font-semibold disabled:opacity-50"
              >
                <RefreshCw className={`w-3.5 h-3.5 ${runningBackup ? 'animate-spin' : ''}`} />
                {runningBackup ? 'Creating backup...' : 'Create backup now'}
              </button>
            </div>
          </div>
        </div>

        {/* Save Settings Button */}
        <div className="flex justify-end">
          <button
            type="submit"
            disabled={saving}
            className="flex items-center gap-2 px-5 py-2 text-xs font-bold text-white bg-slate-900 hover:bg-slate-800 rounded-md shadow-xs transition-colors"
          >
            <Save className="w-4 h-4" />
            <span>{saving ? 'Saving Changes...' : 'Save Settings'}</span>
          </button>
        </div>
      </form>

      {/* Data Import / Export */}
      <section className="bg-white border border-slate-200 rounded-lg p-5 shadow-xs space-y-4">
        <div className="flex items-center gap-2 pb-2 border-b border-slate-100"><Database className="w-4 h-4 text-indigo-600" /><h2 className="text-sm font-bold text-slate-800">Import & Export Business Data</h2></div>
        <p className="text-xs text-slate-600">Export a portable full-profile archive containing your SQLite database, attachments, private documents, client files and templates. Import accepts this verified archive or an existing JobCard SQLite database. Older database schemas are upgraded through the registered migrations in an isolated new profile. Before selecting a standalone SQLite file, close the old JobCard version cleanly so SQLite can checkpoint its WAL. A database-only file does not include attachments, client files or templates, so use the ZIP for a complete move.</p>
        <div className="flex flex-wrap items-center gap-3"><button type="button" onClick={handleExportFullProfile} disabled={exportingProfile} className="inline-flex items-center gap-2 px-3 py-2 rounded-md bg-slate-900 text-white text-xs font-semibold disabled:opacity-50"><Download className="w-4 h-4" />{exportingProfile ? "Preparing full backup..." : "Export full profile (.zip)"}</button><span className="text-[10px] text-slate-500">Archive is verified before download.</span></div>
        <div className="border-t border-slate-100 pt-4 space-y-3">
          <h3 className="text-xs font-bold text-slate-800">Import into a new profile</h3>
          <div><label htmlFor="jobcard-import-file" className="block text-xs font-semibold text-slate-700 mb-1">Existing JobCard backup ZIP or SQLite database</label><input id="jobcard-import-file" type="file" accept=".zip,.sqlite,.db,application/zip,application/vnd.sqlite3" onChange={(event) => setImportFile(event.currentTarget.files?.[0] ?? null)} className="block w-full text-xs text-slate-700 file:mr-3 file:rounded-md file:border file:border-slate-300 file:bg-slate-50 file:px-3 file:py-1.5 file:text-xs" /></div>
          <div><label htmlFor="jobcard-import-destination" className="block text-xs font-semibold text-slate-700 mb-1">New destination profile folder (must not already exist)</label><div className="flex gap-2"><input id="jobcard-import-destination" type="text" value={importDestination} onChange={(event) => setImportDestination(event.target.value)} placeholder="e.g. D:\JobCard Imported Profile" className="min-w-0 flex-1 px-3 py-2 bg-slate-50 border border-slate-300 rounded-md text-xs font-mono" /><button type="button" onClick={() => handlePickFolder("import")} className="inline-flex shrink-0 items-center gap-1 px-3 py-2 border border-slate-300 rounded-md text-xs font-semibold hover:bg-slate-50"><FolderOpen className="w-3.5 h-3.5" />Browse</button></div><p className="mt-1 text-[10px] text-slate-500">Browse chooses the parent folder and fills a new, uniquely named child folder. You can edit the generated destination before importing.</p></div>
          <div className="flex flex-wrap items-center justify-between gap-3"><p className="text-[10px] text-slate-500">Import never merges databases or overwrites the active profile. A separate profile is created and verified first.</p><button type="button" onClick={handleImportProfile} disabled={importingProfile || !importFile || !importDestination.trim()} className="px-3 py-2 rounded-md bg-indigo-700 text-white text-xs font-semibold disabled:opacity-50">{importingProfile ? "Verifying and importing..." : "Import & verify profile"}</button></div>
        </div>
      </section>
      {importedProfile && (
        <div className="rounded-md border border-emerald-200 bg-emerald-50 p-3 space-y-2">
          <p className="text-xs font-semibold text-emerald-900">Imported profile verified and ready to use.</p>
          <p className="text-[10px] text-emerald-800 font-mono break-all">{importedProfile.destination}</p>
          <button type="button" onClick={handleActivateImportedProfile} disabled={activatingProfile} className="px-3 py-2 rounded-md bg-emerald-700 text-white text-xs font-semibold disabled:opacity-50">{activatingProfile ? "Restarting JobCard..." : "Use this profile and restart"}</button>
        </div>
      )}      {/* Data Location Card */}
      {storage && (
        <div className="bg-white border border-slate-200 rounded-lg p-5 shadow-xs space-y-4">
          <div className="flex items-center justify-between pb-2 border-b border-slate-100">
            <div className="flex items-center gap-2">
              <FolderOpen className="w-4 h-4 text-amber-600" />
              <h2 className="text-sm font-bold text-slate-800">Data Storage Location</h2>
            </div>
            <button
              type="button"
              onClick={handleDownloadRegister}
              disabled={downloading}
              className="flex items-center gap-1.5 px-3 py-1.5 text-xs font-semibold text-slate-700 bg-white border border-slate-300 rounded-md hover:bg-slate-50 shadow-xs"
            >
              <Download className="w-3.5 h-3.5 text-emerald-600" />
              <span>{downloading ? 'Downloading...' : 'Download Register (.xlsx)'}</span>
            </button>
          </div>

          <p className="text-xs text-slate-500 leading-relaxed">
            The SQLite database and application attachments live under the data directory. Move the complete folder here to another drive or location. JobCard creates and verifies a full-profile safety backup, closes SQLite, checks cross-volume copies file-by-file with SHA-256, updates the saved location and restarts. Client files and templates configured inside the data directory move with it; separate external directories keep their configured locations.
          </p>

          <div className="rounded-md border border-slate-200 bg-slate-50 p-3 space-y-2">
            <label htmlFor="jobcard-data-move-destination" className="block text-xs font-semibold text-slate-700">Move data directory to</label>
            <div className="flex gap-2"><input id="jobcard-data-move-destination" type="text" value={moveDestination} onChange={(event) => setMoveDestination(event.target.value)} placeholder="e.g. D:\JobCard Data" className="min-w-0 flex-1 px-3 py-2 bg-white border border-slate-300 rounded-md text-xs font-mono" /><button type="button" onClick={() => handlePickFolder("data")} className="inline-flex shrink-0 items-center gap-1 px-3 py-2 border border-slate-300 rounded-md text-xs font-semibold hover:bg-white"><FolderOpen className="w-3.5 h-3.5" />Browse</button></div>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <p className="text-[10px] text-slate-500">Choose a new or empty folder. The existing location is retained if backup or move validation fails.</p>
              <button type="button" onClick={handleMoveDataLocation} disabled={movingData || !moveDestination.trim()} className="px-3 py-2 rounded-md bg-amber-700 text-white text-xs font-semibold disabled:opacity-50">{movingData ? "Backing up and moving..." : "Move data & restart"}</button>
            </div>
          </div>          <div className="rounded-md border border-slate-200 p-3 space-y-3">
            <h3 className="text-xs font-bold text-slate-800">Independent storage locations</h3>
            <p className="text-[10px] text-slate-500">These folders can live on different drives. Existing files are moved, checksum-verified and the saved launcher configuration is updated before restart.</p>
            <div className="space-y-1">
              <label className="block text-xs font-semibold text-slate-700">Client files destination</label>
              <div className="flex gap-2"><input value={clientsDestination} onChange={e => setClientsDestination(e.target.value)} placeholder="e.g. D:\JobCard\Clients" className="min-w-0 flex-1 px-3 py-2 border border-slate-300 rounded-md text-xs font-mono" /><button type="button" onClick={() => handlePickFolder("clients")} className="px-3 py-2 rounded-md border border-slate-300 text-xs">Browse</button><button type="button" onClick={() => handleMoveSeparateFolder("clients", clientsDestination)} disabled={movingData || !clientsDestination.trim()} className="px-3 py-2 rounded-md bg-amber-700 text-white text-xs font-semibold disabled:opacity-50">Move & restart</button></div>
            </div>
            <div className="space-y-1">
              <label className="block text-xs font-semibold text-slate-700">Templates destination</label>
              <div className="flex gap-2"><input value={templatesDestination} onChange={e => setTemplatesDestination(e.target.value)} placeholder="e.g. D:\JobCard\Templates" className="min-w-0 flex-1 px-3 py-2 border border-slate-300 rounded-md text-xs font-mono" /><button type="button" onClick={() => handlePickFolder("templates")} className="px-3 py-2 rounded-md border border-slate-300 text-xs">Browse</button><button type="button" onClick={() => handleMoveSeparateFolder("templates", templatesDestination)} disabled={movingData || !templatesDestination.trim()} className="px-3 py-2 rounded-md bg-amber-700 text-white text-xs font-semibold disabled:opacity-50">Move & restart</button></div>
            </div>
          </div>
          <div className="space-y-2.5 text-xs font-mono">
            <div className="p-2.5 bg-slate-50 rounded border border-slate-200 flex items-center justify-between">
              <div className="truncate mr-2">
                <span className="text-[10px] text-slate-500 block uppercase font-sans font-semibold">
                  Application Data Directory
                </span>
                <span className="text-slate-800 font-bold text-[11px] truncate">{storage.dataDir}</span>
              </div>
              <button
                type="button"
                onClick={() => handleCopy('dataDir', storage.dataDir)}
                className="p-1.5 text-slate-500 hover:text-slate-900 rounded shrink-0 bg-white border border-slate-200"
                title="Copy to clipboard"
              >
                {copiedKey === 'dataDir' ? <Check className="w-3.5 h-3.5 text-emerald-600" /> : <Copy className="w-3.5 h-3.5" />}
              </button>
            </div>

            <div className="p-2.5 bg-slate-50 rounded border border-slate-200 flex items-center justify-between">
              <div className="truncate mr-2">
                <span className="text-[10px] text-slate-500 block uppercase font-sans font-semibold">
                  SQLite Database Path
                </span>
                <span className="text-slate-800 font-bold text-[11px] truncate">{storage.dbPath}</span>
              </div>
              <button
                type="button"
                onClick={() => handleCopy('dbPath', storage.dbPath)}
                className="p-1.5 text-slate-500 hover:text-slate-900 rounded shrink-0 bg-white border border-slate-200"
                title="Copy to clipboard"
              >
                {copiedKey === 'dbPath' ? <Check className="w-3.5 h-3.5 text-emerald-600" /> : <Copy className="w-3.5 h-3.5" />}
              </button>
            </div>

            <div className="p-2.5 bg-slate-50 rounded border border-slate-200 flex items-center justify-between">
              <div className="truncate mr-2">
                <span className="text-[10px] text-slate-500 block uppercase font-sans font-semibold">
                  Client Documents Export Directory
                </span>
                <span className="text-slate-800 font-bold text-[11px] truncate">{storage.clientsDir}</span>
              </div>
              <button
                type="button"
                onClick={() => handleCopy('clientsDir', storage.clientsDir)}
                className="p-1.5 text-slate-500 hover:text-slate-900 rounded shrink-0 bg-white border border-slate-200"
                title="Copy to clipboard"
              >
                {copiedKey === 'clientsDir' ? <Check className="w-3.5 h-3.5 text-emerald-600" /> : <Copy className="w-3.5 h-3.5" />}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
