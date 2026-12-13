import React, { useMemo, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  Cloud,
  CloudOff,
  Download,
  Edit3,
  ExternalLink,
  FileText,
  Film,
  FolderOpen,
  HardDrive,
  Pin,
  RefreshCw,
  Search,
  Square,
  Trash2,
  Upload,
  Video,
  X,
} from 'lucide-react';
import { DriveFolderBrowser, type DriveBreadcrumb } from './DriveFolderBrowser';
import {
  formatBytes,
  OBSConfirmPromptModal,
  OBSConflictModal,
  OBSMigrationModal,
  OBSRenameModal,
  OBSTrashModal,
  type ConfirmPromptState,
  type ConflictModalState,
  type MigrationModalState,
} from './OBSModals';
import type {
  DriveItem,
  OBSActionResult,
  OBSClipItem,
  OBSConflictResolution,
  OBSFolderPin,
  OBSFreeUpResult,
  OBSMigrationInfo,
  OBSScanState,
  OBSSessionGroup,
  OBSTrashTarget,
  PipelineSnapshot,
  TaskItem,
} from '../types';

interface OBSSyncViewProps {
  scan: OBSScanState;
  pipeline: PipelineSnapshot;
  driveConnected: boolean;
  tasks: TaskItem[];
  onPickLocalDir: () => Promise<void>;
  onGetMigrationInfo: (oldDriveFolderId: string) => Promise<OBSMigrationInfo>;
  onSaveConfig: (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string,
    organizeLocal: boolean,
    migratePins: boolean
  ) => Promise<void>;
  onRefreshScan: () => Promise<void>;
  onSyncOpenClips: (resolutions: Record<string, OBSConflictResolution> | null) => Promise<OBSActionResult>;
  onUploadItem: (itemKey: string, conflictMode: OBSConflictResolution) => Promise<OBSActionResult>;
  onUploadFolder: (sessionDate: string, conflictMode: OBSConflictResolution) => Promise<OBSActionResult>;
  onDownloadItem: (itemKey: string, confirmOverwrite: boolean) => Promise<OBSActionResult>;
  onDownloadFolder: (sessionDate: string, confirmOverwrite: boolean) => Promise<OBSActionResult>;
  onRenameItem: (itemKey: string, newName: string) => Promise<OBSActionResult>;
  onTrashItem: (itemKey: string, target: OBSTrashTarget) => Promise<OBSActionResult>;
  onSetFolderPin: (sessionDate: string, pin: OBSFolderPin, confirm: boolean) => Promise<OBSActionResult>;
  onFreeUpSyncedLocal: (sessionDate: string, autoPinDriveOnly: boolean) => Promise<OBSFreeUpResult>;
  onTrashSyncedDrive: (sessionDate: string, autoPinLocalOnly: boolean) => Promise<OBSFreeUpResult>;
  onCancelTask: (taskId: string) => void;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateFolder: (parentId: string, name: string) => Promise<DriveItem>;
  onReadNotePreview: (filePath: string, driveFileId: string) => Promise<string>;
  onOpenPath: (path: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onJumpToSetup: () => void;
}

const ITEM_STATUS_BADGE: Record<string, { label: string; cls: string }> = {
  synced: { label: 'Synced', cls: 'bg-emerald-500/15 text-emerald-400' },
  local_only: { label: 'Local Only', cls: 'bg-amber-500/15 text-amber-400' },
  drive_only: { label: 'Drive Only', cls: 'bg-sky-500/15 text-sky-400' },
  modified: { label: 'Modified', cls: 'bg-indigo-500/15 text-indigo-300' },
  conflict: { label: 'Conflict', cls: 'bg-rose-500/15 text-rose-400' },
  active: { label: 'OBS Writing', cls: 'bg-orange-500/20 text-orange-300 animate-pulse' },
};

const FOLDER_BADGE: Record<string, { label: string; cls: string }> = {
  out_of_sync: { label: 'Out of Sync', cls: 'bg-amber-500/15 text-amber-400' },
  drive_only: { label: 'Pinned: Drive Only', cls: 'bg-sky-500/15 text-sky-400' },
  local_only: { label: 'Pinned: Local Only', cls: 'bg-purple-500/15 text-purple-300' },
  synced: { label: 'Synced', cls: 'bg-emerald-500/15 text-emerald-400' },
};

type FilterTab = 'all' | 'out_of_sync' | 'local_only' | 'drive_only' | 'synced';

export function OBSSyncView({
  scan,
  pipeline,
  driveConnected,
  tasks,
  onPickLocalDir,
  onGetMigrationInfo,
  onSaveConfig,
  onRefreshScan,
  onSyncOpenClips,
  onUploadItem,
  onUploadFolder,
  onDownloadItem,
  onDownloadFolder,
  onRenameItem,
  onTrashItem,
  onSetFolderPin,
  onFreeUpSyncedLocal,
  onTrashSyncedDrive,
  onCancelTask,
  onBrowseFolders,
  onCreateFolder,
  onReadNotePreview,
  onOpenPath,
  onOpenExternalUrl,
  onJumpToSetup,
}: OBSSyncViewProps) {
  const [filter, setFilter] = useState<FilterTab>('all');
  const [search, setSearch] = useState('');
  const [expandedOverrides, setExpandedOverrides] = useState<Record<string, boolean>>({});
  const [mappingOpenOverride, setMappingOpenOverride] = useState<boolean | null>(null);
  const [rescanning, setRescanning] = useState(false);

  const [drivePickerOpen, setDrivePickerOpen] = useState(false);
  const [breadcrumbs, setBreadcrumbs] = useState<DriveBreadcrumb[]>([
    { id: 'root', name: 'My Drive' },
  ]);
  const [pickerErr, setPickerErr] = useState('');

  const [previewItem, setPreviewItem] = useState<OBSClipItem | null>(null);
  const [previewText, setPreviewText] = useState('');
  const [loadingPreview, setLoadingPreview] = useState(false);

  const [renameTarget, setRenameTarget] = useState<OBSClipItem | null>(null);
  const [trashTarget, setTrashTarget] = useState<OBSClipItem | null>(null);
  const [conflictModal, setConflictModal] = useState<ConflictModalState | null>(null);
  const [confirmPrompt, setConfirmPrompt] = useState<ConfirmPromptState | null>(null);
  const [migrationModal, setMigrationModal] = useState<MigrationModalState | null>(null);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const runningOBSTask = useMemo(
    () => (tasks ?? []).find((t) => t.status === 'running' && t.stage === 'obs'),
    [tasks]
  );

  const filteredSessions = useMemo(() => {
    const q = search.trim().toLowerCase();
    return (scan?.sessions ?? [])
      .map((grp) => {
        if (filter === 'out_of_sync' && grp.folderStatus !== 'out_of_sync') {
          return { ...grp, items: [] };
        }
        const items = (grp.items ?? []).filter((it) => {
          if (filter === 'out_of_sync' && it.status === 'synced') return false;
          if (filter === 'local_only' && it.status !== 'local_only') return false;
          if (filter === 'drive_only' && it.status !== 'drive_only') return false;
          if (filter === 'synced' && it.status !== 'synced') return false;
          if (!q) return true;
          return (
            it.fileName.toLowerCase().includes(q) ||
            it.sessionDate.toLowerCase().includes(q)
          );
        });
        return { ...grp, items };
      })
      .filter((grp) => grp.items.length > 0);
  }, [scan?.sessions, filter, search]);

  const applyActionFeedback = (res: OBSActionResult, defaultNotice: string) => {
    if (res.warnings && res.warnings.length > 0) {
      setNotice(res.warnings.join(' · '));
    } else if (defaultNotice && !res.needsConfirm) {
      setNotice(defaultNotice);
    }
  };

  const handleToggleOrganize = async (nextOrganize: boolean) => {
    setError('');
    setNotice('');
    try {
      await onSaveConfig(
        scan.localDir || '',
        scan.driveFolderId || '',
        scan.driveFolderName || '',
        nextOrganize,
        false
      );
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const handleSelectDriveFolder = async (folderId: string, folderLabel: string) => {
    setError('');
    setNotice('');
    try {
      if (scan.driveFolderId && scan.driveFolderId !== folderId) {
        const info = await onGetMigrationInfo(scan.driveFolderId);
        if (info.hasData && info.pinCount > 0) {
          setDrivePickerOpen(false);
          setMigrationModal({ newFolderId: folderId, newFolderName: folderLabel, info });
          return;
        }
      }
      await onSaveConfig(
        scan.localDir || '',
        folderId,
        folderLabel,
        scan.organizeLocal ?? true,
        false
      );
      setDrivePickerOpen(false);
      setExpandedOverrides({});
      setNotice(`Mapped Drive destination to "${folderLabel}".`);
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const handleRescan = async () => {
    setError('');
    setNotice('');
    setRescanning(true);
    try {
      await onRefreshScan();
      setNotice('Live Local + Google Drive rescan complete.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setRescanning(false);
    }
  };

  const handleSyncOpenClips = async (resolutions: Record<string, OBSConflictResolution> | null = null) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onSyncOpenClips(resolutions);
      if (res.needsConfirm && res.confirmReason === 'drive_collision' && res.conflicts?.length) {
        setConflictModal({
          sourceAction: 'sync_open',
          conflicts: res.conflicts,
        });
      }
      applyActionFeedback(res, 'Open OBS clips synced cleanly.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleUploadItem = async (
    itemKey: string,
    conflictMode: OBSConflictResolution = ''
  ) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onUploadItem(itemKey, conflictMode);
      if (res.needsConfirm && res.confirmReason === 'drive_collision' && res.conflicts?.length) {
        setConflictModal({
          sourceAction: 'upload_item',
          itemKey,
          conflicts: res.conflicts,
        });
      }
      applyActionFeedback(res, 'Uploaded file to Google Drive.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleUploadFolder = async (
    sessionDate: string,
    conflictMode: OBSConflictResolution = ''
  ) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onUploadFolder(sessionDate, conflictMode);
      if (res.needsConfirm && res.confirmReason === 'drive_collision' && res.conflicts?.length) {
        setConflictModal({
          sourceAction: 'upload_folder',
          sessionDate,
          conflicts: res.conflicts,
        });
      }
      applyActionFeedback(res, `Uploaded missing files in ${sessionDate}.`);
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleDownloadItem = async (it: OBSClipItem, confirmed = false) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onDownloadItem(it.key, confirmed);
      if (res.needsConfirm && res.confirmReason === 'overwrite_local') {
        setConfirmPrompt({
          title: 'Confirm Overwrite Local File',
          message:
            res.message ||
            `Move local "${it.fileName}" to Windows Recycle Bin and download Drive copy?`,
          confirmLabel: 'Move Local to Recycle Bin & Download',
          onConfirm: async () => {
            setConfirmPrompt(null);
            await handleDownloadItem(it, true);
          },
        });
        return;
      }
      applyActionFeedback(res, `Downloaded "${it.fileName}" locally.`);
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleDownloadFolder = async (sessionDate: string, confirmed = false) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onDownloadFolder(sessionDate, confirmed);
      if (res.needsConfirm && res.confirmReason === 'overwrite_local') {
        setConfirmPrompt({
          title: `Overwrite Local Files in ${sessionDate}?`,
          message:
            res.message ||
            `Some files in ${sessionDate} already exist locally. Move old local copies to Windows Recycle Bin and download from Drive?`,
          confirmLabel: 'Move Old to Recycle Bin & Download',
          onConfirm: async () => {
            setConfirmPrompt(null);
            await handleDownloadFolder(sessionDate, true);
          },
        });
        return;
      }
      applyActionFeedback(res, `Downloaded missing files in ${sessionDate}.`);
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const applyFreeUpFeedback = (res: OBSFreeUpResult, actionText: string) => {
    const parts: string[] = [];
    if (res.freedCount > 0) {
      parts.push(`${actionText}: ${res.freedCount} file(s) (${formatBytes(res.freedBytes)})`);
    } else {
      parts.push('No verified synced files were moved.');
    }
    if (res.pinnedDates && res.pinnedDates.length > 0) {
      parts.push(`Auto-pinned ${res.pinnedDates.join(', ')}`);
    }
    if (res.warnings && res.warnings.length > 0) {
      parts.push(res.warnings.join(' · '));
    }
    setNotice(parts.join(' · '));
  };

  const runFreeUpLocal = async (sessionDate: string, autoPinDriveOnly: boolean) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onFreeUpSyncedLocal(sessionDate, autoPinDriveOnly);
      applyFreeUpFeedback(res, 'Moved synced local copies to Recycle Bin (kept on Drive)');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const runTrashDrive = async (sessionDate: string, autoPinLocalOnly: boolean) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onTrashSyncedDrive(sessionDate, autoPinLocalOnly);
      applyFreeUpFeedback(res, 'Moved synced Drive copies to Drive Trash (kept locally)');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const promptFreeUpLocal = (grp?: OBSSessionGroup) => {
    const count = grp ? grp.freeableLocalCount : scan.freeableLocalCount ?? 0;
    const bytes = grp ? grp.freeableLocalBytes : scan.freeableLocalBytes ?? 0;
    if (count <= 0) return;
    const alreadyPinned = grp ? grp.pin === 'drive_only' : false;
    setConfirmPrompt({
      title: grp ? `Free Local Space in ${grp.sessionDate}?` : 'Free Up All Synced Local Space?',
      message: grp
        ? `Moves ${count} verified-synced local file(s) (${formatBytes(bytes)}) in ${grp.sessionDate} to Windows Recycle Bin while keeping Google Drive copies intact.`
        : `Google Photos-style cleanup: moves ${count} verified-synced local file(s) (${formatBytes(bytes)}) to Windows Recycle Bin while keeping Google Drive copies intact. Folders pinned Local Only and today's live .txt logs are automatically skipped.`,
      confirmLabel: `Recycle ${count} Local Copy(ies) (${formatBytes(bytes)})`,
      checkboxLabel: alreadyPinned
        ? undefined
        : 'Also mark cleaned folder(s) as Drive Only so they stay collapsed without Out of Sync alerts',
      checkboxDefault: !alreadyPinned,
      onConfirm: async (checked) => {
        setConfirmPrompt(null);
        await runFreeUpLocal(grp?.sessionDate ?? '', alreadyPinned ? false : checked);
      },
    });
  };

  const promptTrashDrive = (grp: OBSSessionGroup) => {
    if ((grp.freeableDriveCount ?? 0) <= 0) return;
    const alreadyPinned = grp.pin === 'local_only';
    setConfirmPrompt({
      title: `Trash Synced Drive Copies in ${grp.sessionDate}?`,
      message: `Moves ${grp.freeableDriveCount} verified-synced Drive file(s) (${formatBytes(grp.freeableDriveBytes)}) in ${grp.sessionDate} to Google Drive Trash while keeping your local files intact. Only files verified to exist locally with matching size/content are affected.`,
      confirmLabel: `Trash ${grp.freeableDriveCount} Drive Copy(ies)`,
      danger: true,
      checkboxLabel: alreadyPinned
        ? undefined
        : 'Also mark this folder as Local Only to hide upload alerts',
      checkboxDefault: !alreadyPinned,
      onConfirm: async (checked) => {
        setConfirmPrompt(null);
        await runTrashDrive(grp.sessionDate, alreadyPinned ? false : checked);
      },
    });
  };

  const handlePinFolderClick = async (grp: OBSSessionGroup, pin: OBSFolderPin) => {
    setError('');
    setNotice('');
    if (pin === 'drive_only') {
      const unbacked =
        (grp.localOnlyCount ?? 0) +
        (grp.modifiedCount ?? 0) +
        (grp.conflictCount ?? 0) +
        (grp.activeCount ?? 0);
      const freeCount = grp.freeableLocalCount ?? 0;
      if (unbacked > 0 || freeCount > 0) {
        const parts: string[] = [];
        if (unbacked > 0) {
          parts.push(
            `${unbacked} unuploaded/modified local file(s) remain in ${grp.sessionDate} (next Sync Open Clips will upload loose root videos then move them to Recycle Bin).`
          );
        } else {
          parts.push(`Folder ${grp.sessionDate} will collapse and silence Out of Sync alerts.`);
        }
        setConfirmPrompt({
          title: `Mark ${grp.sessionDate} Drive Only?`,
          message: parts.join(' '),
          confirmLabel: 'Confirm Drive Only',
          checkboxLabel:
            freeCount > 0
              ? `Also move ${freeCount} already-synced local file(s) (${formatBytes(grp.freeableLocalBytes)}) to Windows Recycle Bin`
              : undefined,
          checkboxDefault: freeCount > 0,
          onConfirm: async (alsoFreeLocal) => {
            setConfirmPrompt(null);
            setBusy(true);
            try {
              if (alsoFreeLocal && freeCount > 0) {
                const fRes = await onFreeUpSyncedLocal(grp.sessionDate, false);
                await onSetFolderPin(grp.sessionDate, 'drive_only', true);
                applyFreeUpFeedback(fRes, `Pinned ${grp.sessionDate} Drive Only & freed local`);
              } else {
                const res = await onSetFolderPin(grp.sessionDate, 'drive_only', true);
                applyActionFeedback(res, `Pinned ${grp.sessionDate} as Drive Only.`);
              }
              setExpandedOverrides((prev) => ({ ...prev, [grp.sessionDate]: false }));
            } catch (e: any) {
              setError(e?.message || String(e));
            } finally {
              setBusy(false);
            }
          },
        });
        return;
      }
    }

    if (pin === 'local_only') {
      const remoteOnly = grp.driveOnlyCount ?? 0;
      const trashDriveCount = grp.freeableDriveCount ?? 0;
      if (remoteOnly > 0 || trashDriveCount > 0) {
        const parts: string[] = [];
        if (remoteOnly > 0) {
          parts.push(`${remoteOnly} Drive-only file(s) exist in ${grp.sessionDate} missing locally.`);
        }
        parts.push(
          `Marking Local Only collapses ${grp.sessionDate} and hides upload icons until marked for syncing.`
        );
        setConfirmPrompt({
          title: `Mark ${grp.sessionDate} Local Only?`,
          message: parts.join(' '),
          confirmLabel: 'Confirm Local Only',
          danger: trashDriveCount > 0,
          checkboxLabel:
            trashDriveCount > 0
              ? `Also move ${trashDriveCount} synced Drive copy(ies) (${formatBytes(grp.freeableDriveBytes)}) to Google Drive Trash (keep Local Only)`
              : undefined,
          checkboxDefault: false,
          onConfirm: async (alsoTrashDrive) => {
            setConfirmPrompt(null);
            setBusy(true);
            try {
              if (alsoTrashDrive && trashDriveCount > 0) {
                const tRes = await onTrashSyncedDrive(grp.sessionDate, false);
                await onSetFolderPin(grp.sessionDate, 'local_only', true);
                applyFreeUpFeedback(tRes, `Pinned ${grp.sessionDate} Local Only & trashed Drive copies`);
              } else {
                const res = await onSetFolderPin(grp.sessionDate, 'local_only', true);
                applyActionFeedback(res, `Pinned ${grp.sessionDate} as Local Only.`);
              }
              setExpandedOverrides((prev) => ({ ...prev, [grp.sessionDate]: false }));
            } catch (e: any) {
              setError(e?.message || String(e));
            } finally {
              setBusy(false);
            }
          },
        });
        return;
      }
    }

    setBusy(true);
    try {
      const res = await onSetFolderPin(grp.sessionDate, pin, true);
      setExpandedOverrides((prev) => ({ ...prev, [grp.sessionDate]: pin === '' }));
      applyActionFeedback(
        res,
        pin === ''
          ? `Marked ${grp.sessionDate} for normal syncing.`
          : `Pinned ${grp.sessionDate} as ${pin === 'drive_only' ? 'Drive Only' : 'Local Only'}.`
      );
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleOpenPreview = async (it: OBSClipItem) => {
    setPreviewItem(it);
    setLoadingPreview(true);
    setPreviewText('');
    try {
      const content = await onReadNotePreview(it.sourcePath || '', it.driveFileId || '');
      setPreviewText(content);
    } catch (e: any) {
      setPreviewText(`Unable to read preview: ${e?.message || String(e)}`);
    } finally {
      setLoadingPreview(false);
    }
  };

  const handleOpenLocalPath = async (targetPath: string) => {
    setError('');
    try {
      await onOpenPath(targetPath);
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const toggleGroupExpand = (grp: OBSSessionGroup) => {
    const cur = expandedOverrides[grp.sessionDate] ?? grp.autoExpanded;
    setExpandedOverrides((prev) => ({ ...prev, [grp.sessionDate]: !cur }));
  };

  const openRootCount = scan.openRootCount ?? 0;
  const isMapped = Boolean(scan.localDir && scan.driveFolderId);
  const mappingExpanded = mappingOpenOverride ?? !isMapped;

  return (
    <div className="h-full flex flex-col p-5 gap-4 overflow-y-auto text-xs">
      {/* Header + Sync Action */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <div
            className="w-9 h-9 rounded-xl flex items-center justify-center shrink-0"
            style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
          >
            <Video size={18} />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-sm font-semibold">OBS Replay Buffer Sync</h1>
              <span
                className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${
                  scan.driveScanned
                    ? 'bg-emerald-500/15 text-emerald-400'
                    : 'bg-amber-500/15 text-amber-400'
                }`}
              >
                {scan.driveScanned ? 'Live Local ↔ Drive' : 'Offline Local Scan'}
              </span>
            </div>
            <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              2-way manual Local ↔ Drive diff manager · 4:00 AM stream day rollover · safe active-writer guard
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={busy || rescanning || Boolean(runningOBSTask)}
            onClick={handleRescan}
            className="flex items-center gap-1.5 px-3 py-2 rounded-lg border hover:opacity-85 disabled:opacity-45"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <RefreshCw size={13} className={rescanning ? 'animate-spin' : ''} /> Rescan
          </button>

          {(scan.freeableLocalCount ?? 0) > 0 && (
            <button
              type="button"
              disabled={busy || !driveConnected || Boolean(runningOBSTask)}
              onClick={() => promptFreeUpLocal()}
              className="flex items-center gap-1.5 px-3 py-2 rounded-lg border hover:opacity-85 disabled:opacity-45 text-sky-300"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              title="Move verified-synced local copies to Windows Recycle Bin while keeping Google Drive copies (skips Local Only folders and today's live .txt)"
            >
              <Trash2 size={13} />
              Free Up Local ({formatBytes(scan.freeableLocalBytes ?? 0)})
            </button>
          )}

          {!runningOBSTask ? (
            <button
              type="button"
              disabled={busy || !driveConnected || !scan.localDir || !scan.driveFolderId || openRootCount === 0}
              onClick={() => handleSyncOpenClips(null)}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
              style={{ background: 'var(--accent)' }}
              title="Processes only loose unorganized files sitting at your OBS root folder"
            >
              <Upload size={13} />
              {openRootCount > 0 ? `Sync Open Clips (${openRootCount})` : 'Sync Open Clips (0)'}
            </button>
          ) : (
            <button
              type="button"
              onClick={() => onCancelTask(runningOBSTask.id)}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg bg-rose-600 text-white font-semibold hover:opacity-90"
            >
              <Square size={12} /> Stop ({runningOBSTask.progress >= 0 ? `${runningOBSTask.progress}%` : '...'})
            </button>
          )}
        </div>
      </div>

      {/* Collapsible Folder <-> Drive Mapping Setup Card */}
      <div
        className="rounded-2xl border overflow-hidden"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          role="button"
          tabIndex={0}
          onClick={() => setMappingOpenOverride(!mappingExpanded)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              setMappingOpenOverride(!mappingExpanded);
            }
          }}
          className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 cursor-pointer select-none hover:opacity-95"
          style={{
            background: mappingExpanded ? 'var(--bg-sidebar)' : 'transparent',
            borderBottom: mappingExpanded ? '1px solid var(--border-main)' : 'none',
          }}
        >
          <div className="flex items-center gap-2 min-w-0 flex-1 text-[11px]">
            {mappingExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            <span className="font-semibold shrink-0">Folder ↔ Drive Mapping</span>
            {isMapped ? (
              <span className="truncate flex items-center gap-1.5" style={{ color: 'var(--text-muted)' }}>
                <span className="truncate max-w-[220px]" title={scan.localDir}>
                  {scan.localDir}
                </span>
                <span>↔</span>
                <span className="truncate max-w-[220px]" title={scan.driveFolderName || scan.driveFolderId}>
                  {scan.driveFolderName || scan.driveFolderId}
                </span>
              </span>
            ) : (
              <span className="text-amber-400">Setup needed — choose local & Drive folders</span>
            )}
          </div>

          <div
            className="flex items-center gap-1.5 shrink-0 text-[11px]"
            onClick={(e) => e.stopPropagation()}
          >
            {scan.localDir && (
              <button
                type="button"
                onClick={() => handleOpenLocalPath(scan.localDir)}
                className="p-1 rounded border hover:opacity-85"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                title="Open Local OBS Folder"
              >
                <FolderOpen size={12} />
              </button>
            )}
            {scan.driveFolderId && (
              <button
                type="button"
                onClick={() =>
                  onOpenExternalUrl(`https://drive.google.com/drive/folders/${scan.driveFolderId}`)
                }
                className="p-1 rounded border hover:opacity-85"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                title="Open Mapped Folder in Google Drive"
              >
                <ExternalLink size={12} />
              </button>
            )}
            <button
              type="button"
              onClick={() => setMappingOpenOverride(!mappingExpanded)}
              className="px-2 py-0.5 rounded border hover:opacity-85 text-[10px]"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
            >
              {mappingExpanded ? 'Collapse' : 'Edit Mapping'}
            </button>
          </div>
        </div>

        {mappingExpanded && (
          <div className="p-4 space-y-3">
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <label className="font-medium block">Local OBS Clips Folder</label>
                <div className="flex items-center gap-2">
                  <input
                    type="text"
                    readOnly
                    value={scan.localDir || ''}
                    placeholder="Choose local OBS replay/clips folder (e.g. C:\obs-clips)..."
                    className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    onClick={onPickLocalDir}
                    className="px-3 py-1.5 rounded-lg border hover:opacity-85 shrink-0"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    Choose...
                  </button>
                  {scan.localDir && (
                    <button
                      type="button"
                      onClick={() => handleOpenLocalPath(scan.localDir)}
                      className="p-1.5 rounded-lg border hover:opacity-85 shrink-0"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      title="Open Local Folder"
                    >
                      <FolderOpen size={13} />
                    </button>
                  )}
                </div>
              </div>

              <div className="space-y-1.5">
                <label className="font-medium block">Destination Google Drive Folder</label>
                <div className="flex items-center gap-2">
                  <div
                    className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border flex items-center gap-2 text-[11px] truncate"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    <Cloud size={13} style={{ color: 'var(--accent)' }} className="shrink-0" />
                    <span className="truncate">
                      {scan.driveFolderName || (scan.driveFolderId ? scan.driveFolderId : 'Select a Google Drive folder...')}
                    </span>
                  </div>
                  {!driveConnected ? (
                    <button
                      type="button"
                      onClick={onJumpToSetup}
                      className="px-3 py-1.5 rounded-lg border font-medium hover:opacity-85 shrink-0"
                      style={{ borderColor: 'var(--accent)', color: 'var(--accent)' }}
                    >
                      Connect Drive
                    </button>
                  ) : (
                    <>
                      <button
                        type="button"
                        onClick={() => {
                          setPickerErr('');
                          setDrivePickerOpen(true);
                        }}
                        className="px-3 py-1.5 rounded-lg border hover:opacity-85 shrink-0"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      >
                        Map Drive Folder...
                      </button>
                      {scan.driveFolderId && (
                        <button
                          type="button"
                          onClick={() =>
                            onOpenExternalUrl(`https://drive.google.com/drive/folders/${scan.driveFolderId}`)
                          }
                          className="p-1.5 rounded-lg border hover:opacity-85 shrink-0"
                          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                          title="Open Mapped Folder in Google Drive"
                        >
                          <ExternalLink size={13} />
                        </button>
                      )}
                    </>
                  )}
                </div>
              </div>
            </div>

            <div
              className="pt-2.5 border-t flex flex-wrap items-center justify-between gap-3"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={scan.organizeLocal ?? true}
                  onChange={(e) => handleToggleOrganize(e.target.checked)}
                />
                <span>
                  Organize open files into <code>&lt;YYYY-MM-DD&gt;/</code> folders
                </span>
                <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  (Moves settled clips; copies today&apos;s live <code>.txt</code> safely so OBS continues writing)
                </span>
              </label>
            </div>
          </div>
        )}
      </div>

      {/* Live Status Summary Strip */}
      <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
        {openRootCount > 0 && (
          <span className="px-2 py-0.5 rounded-full bg-amber-500/15 text-amber-400">
            Open Root: {openRootCount}
          </span>
        )}
        {(scan.localOnlyCount ?? 0) > 0 && (
          <span className="px-2 py-0.5 rounded-full bg-amber-500/15 text-amber-400">
            Local Only: {scan.localOnlyCount}
          </span>
        )}
        {(scan.driveOnlyCount ?? 0) > 0 && (
          <span className="px-2 py-0.5 rounded-full bg-sky-500/15 text-sky-400">
            Drive Only: {scan.driveOnlyCount}
          </span>
        )}
        {(scan.modifiedCount ?? 0) + (scan.conflictCount ?? 0) > 0 && (
          <span className="px-2 py-0.5 rounded-full bg-rose-500/15 text-rose-400">
            Modified/Conflict: {(scan.modifiedCount ?? 0) + (scan.conflictCount ?? 0)}
          </span>
        )}
        <span className="px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-400">
          Synced: {scan.syncedCount ?? 0}
        </span>
      </div>

      {/* Warnings, Errors & Progress */}
      {(scan.activeCount ?? 0) > 0 && (
        <div className="flex items-start gap-2 rounded-xl border border-orange-500/40 bg-orange-500/10 p-3 text-[11px] text-orange-300">
          <AlertTriangle size={14} className="shrink-0 mt-0.5" />
          <span>
            {scan.activeCount} file(s) appear to be actively written by OBS right now — automatically skipped from sync, rename, and trash until writing finishes.
          </span>
        </div>
      )}
      {(error || scan.scanError) && (
        <div className="flex items-start gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-[11px] text-rose-300">
          <AlertTriangle size={14} className="shrink-0 mt-0.5" />
          <span>{error || scan.scanError}</span>
        </div>
      )}
      {notice && (
        <div className="flex items-start gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-[11px] text-emerald-300">
          <CheckCircle2 size={14} className="shrink-0 mt-0.5" />
          <span>{notice}</span>
        </div>
      )}
      {runningOBSTask?.detail && (
        <div
          className="flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-[11px]"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
        >
          <span className="truncate font-medium">{runningOBSTask.detail}</span>
          {runningOBSTask.progress >= 0 && (
            <span className="font-mono shrink-0">{runningOBSTask.progress}%</span>
          )}
        </div>
      )}

      {/* Filter Bar & Merged Session List */}
      {(scan.localDir || scan.driveFolderId) && (
        <div className="flex flex-col lg:flex-row gap-4 flex-1 min-h-0">
          <div className="flex-1 flex flex-col gap-3 min-w-0">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-1">
                {(
                  [
                    ['all', 'All Files'],
                    ['out_of_sync', `Out of Sync (${scan.outOfSyncCount ?? 0})`],
                    ['local_only', `Local Only (${scan.localOnlyCount ?? 0})`],
                    ['drive_only', `Drive Only (${scan.driveOnlyCount ?? 0})`],
                    ['synced', `Synced (${scan.syncedCount ?? 0})`],
                  ] as const
                ).map(([k, lbl]) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setFilter(k)}
                    className="px-2.5 py-1 rounded-lg border font-medium text-[11px]"
                    style={{
                      background: filter === k ? 'var(--bg-card)' : 'transparent',
                      borderColor: filter === k ? 'var(--border-main)' : 'transparent',
                      color: filter === k ? 'var(--text-main)' : 'var(--text-muted)',
                    }}
                  >
                    {lbl}
                  </button>
                ))}
              </div>

              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => {
                    const next: Record<string, boolean> = {};
                    const allOpen = filteredSessions.every(
                      (g) => expandedOverrides[g.sessionDate] ?? g.autoExpanded
                    );
                    filteredSessions.forEach((g) => {
                      next[g.sessionDate] = !allOpen;
                    });
                    setExpandedOverrides(next);
                  }}
                  className="px-2.5 py-1 rounded-lg border text-[11px] hover:opacity-85"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  Toggle All
                </button>
                <div className="relative w-52">
                  <Search
                    size={12}
                    className="absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none"
                    style={{ color: 'var(--text-muted)' }}
                  />
                  <input
                    type="text"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="Search clips or dates..."
                    className="w-full pl-7 pr-2.5 py-1 rounded-lg border text-[11px] outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                </div>
              </div>
            </div>

            {filteredSessions.length === 0 ? (
              <div
                className="rounded-2xl border p-8 text-center text-xs"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                No matching OBS video clips or time-range notes found across Local or Google Drive.
              </div>
            ) : (
              <div className="space-y-2.5">
                {filteredSessions.map((grp) => {
                  const isExpanded = expandedOverrides[grp.sessionDate] ?? grp.autoExpanded;
                  const fBadge = FOLDER_BADGE[grp.folderStatus] ?? FOLDER_BADGE.synced;
                  const canUploadFolder =
                    grp.pin !== 'local_only' && grp.items.some((it) => it.canUpload);
                  const canDownloadFolder = grp.items.some((it) => it.canDownload);

                  return (
                    <div
                      key={grp.sessionDate}
                      className="rounded-2xl border overflow-hidden"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      {/* Collapsible Session Header */}
                      <div
                        role="button"
                        tabIndex={0}
                        onClick={() => toggleGroupExpand(grp)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter' || e.key === ' ') {
                            e.preventDefault();
                            toggleGroupExpand(grp);
                          }
                        }}
                        className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 cursor-pointer select-none hover:opacity-95"
                        style={{
                          background: 'var(--bg-sidebar)',
                          borderBottom: isExpanded ? '1px solid var(--border-main)' : 'none',
                        }}
                      >
                        <div className="flex flex-wrap items-center gap-2 min-w-0">
                          {isExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                          {grp.folderStatus === 'out_of_sync' ? (
                            <AlertTriangle size={13} className="text-amber-400 shrink-0" />
                          ) : grp.folderStatus === 'drive_only' ? (
                            <Cloud size={13} className="text-sky-400 shrink-0" />
                          ) : grp.folderStatus === 'local_only' ? (
                            <HardDrive size={13} className="text-purple-300 shrink-0" />
                          ) : (
                            <Clock size={13} className="text-emerald-400 shrink-0" />
                          )}
                          <span className="font-semibold">{grp.sessionDate}</span>
                          <span className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${fBadge.cls}`}>
                            {fBadge.label}
                          </span>
                          {grp.sessionDate === scan.currentSessionDate && (
                            <span
                              className="text-[10px] px-1.5 py-0.5 rounded-full"
                              style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
                            >
                              Active Session
                            </span>
                          )}
                          <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                            {grp.items.length} item(s) · {grp.syncedCount} synced
                            {grp.localOnlyCount > 0 ? ` · ${grp.localOnlyCount} local` : ''}
                            {grp.driveOnlyCount > 0 ? ` · ${grp.driveOnlyCount} drive` : ''}
                          </span>
                        </div>

                        {/* Folder Level Controls */}
                        <div
                          className="flex flex-wrap items-center gap-1.5 text-[11px]"
                          onClick={(e) => e.stopPropagation()}
                        >
                          {canUploadFolder && (
                            <button
                              type="button"
                              disabled={busy || !driveConnected}
                              onClick={() => handleUploadFolder(grp.sessionDate)}
                              className="flex items-center gap-1 px-2 py-0.5 rounded border hover:opacity-85 disabled:opacity-45"
                              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                              title="Upload local-only/modified files in this folder"
                            >
                              <Upload size={10} /> Upload
                            </button>
                          )}
                          {canDownloadFolder && (
                            <button
                              type="button"
                              disabled={busy || !driveConnected}
                              onClick={() => handleDownloadFolder(grp.sessionDate, false)}
                              className="flex items-center gap-1 px-2 py-0.5 rounded border hover:opacity-85 disabled:opacity-45"
                              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                              title="Download missing Drive files locally"
                            >
                              <Download size={10} /> Download
                            </button>
                          )}

                          {grp.pin !== 'local_only' && (grp.freeableLocalCount ?? 0) > 0 && (
                            <button
                              type="button"
                              disabled={busy || !driveConnected}
                              onClick={() => promptFreeUpLocal(grp)}
                              className="flex items-center gap-1 px-2 py-0.5 rounded border text-sky-300 hover:opacity-85 disabled:opacity-45"
                              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                              title="Recycle synced local copies in this folder (keep on Drive)"
                            >
                              <Trash2 size={10} /> Free Local ({grp.freeableLocalCount})
                            </button>
                          )}
                          {grp.pin !== 'drive_only' && (grp.freeableDriveCount ?? 0) > 0 && (
                            <button
                              type="button"
                              disabled={busy || !driveConnected}
                              onClick={() => promptTrashDrive(grp)}
                              className="flex items-center gap-1 px-2 py-0.5 rounded border text-purple-300 hover:opacity-85 disabled:opacity-45"
                              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                              title="Move synced Drive copies in this folder to Drive Trash (keep Local Only)"
                            >
                              <CloudOff size={10} /> Trash Drive ({grp.freeableDriveCount})
                            </button>
                          )}

                          {grp.pin === '' ? (
                            <>
                              <button
                                type="button"
                                disabled={busy}
                                onClick={() => handlePinFolderClick(grp, 'drive_only')}
                                className="flex items-center gap-1 px-2 py-0.5 rounded border hover:opacity-85"
                                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                                title="Mark Drive Only: auto-collapse and optionally recycle synced local copies"
                              >
                                <Pin size={10} /> Drive Only
                              </button>
                              <button
                                type="button"
                                disabled={busy}
                                onClick={() => handlePinFolderClick(grp, 'local_only')}
                                className="flex items-center gap-1 px-2 py-0.5 rounded border hover:opacity-85"
                                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                                title="Mark Local Only: auto-collapse, hide uploads, and optionally trash Drive copies"
                              >
                                <Pin size={10} /> Local Only
                              </button>
                            </>
                          ) : (
                            <button
                              type="button"
                              disabled={busy}
                              onClick={() => handlePinFolderClick(grp, '')}
                              className="flex items-center gap-1 px-2 py-0.5 rounded border font-medium hover:opacity-85"
                              style={{
                                borderColor: 'var(--accent)',
                                background: 'var(--accent-soft)',
                                color: 'var(--accent)',
                              }}
                              title="Restore normal Local ↔ Drive sync notifications and upload controls"
                            >
                              <Pin size={10} /> Mark for Syncing
                            </button>
                          )}

                          {grp.driveUrl && (
                            <button
                              type="button"
                              onClick={() => onOpenExternalUrl(grp.driveUrl!)}
                              className="flex items-center gap-1 px-2 py-0.5 rounded border hover:opacity-85"
                              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                              title="Open Day Folder in Google Drive"
                            >
                              <ExternalLink size={10} /> Drive
                            </button>
                          )}
                        </div>
                      </div>

                      {/* Expanded Merged Files List */}
                      {isExpanded && (
                        <div className="divide-y" style={{ borderColor: 'var(--border-main)' }}>
                          {grp.items.map((it) => {
                            const badge = ITEM_STATUS_BADGE[it.status] ?? ITEM_STATUS_BADGE.local_only;
                            return (
                              <div
                                key={it.key}
                                className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2"
                                style={{ borderColor: 'var(--border-main)' }}
                              >
                                <div className="flex items-center gap-2.5 min-w-0 flex-1">
                                  {it.kind === 'notes' ? (
                                    <FileText size={14} className="text-sky-400 shrink-0" />
                                  ) : (
                                    <Film size={14} style={{ color: 'var(--accent)' }} className="shrink-0" />
                                  )}
                                  <div className="min-w-0">
                                    <div className="font-medium truncate">{it.fileName}</div>
                                    <div className="text-[10px] truncate" style={{ color: 'var(--text-muted)' }}>
                                      {it.localExists && it.driveExists
                                        ? `Local: ${formatBytes(it.localSizeBytes)} · Drive: ${formatBytes(it.driveSizeBytes)}${
                                            it.atRoot && it.kind === 'notes' && it.sessionDate >= scan.currentSessionDate
                                              ? ` · root kept open for OBS (copy in ${it.sessionDate}/)`
                                              : ''
                                          }`
                                        : it.localExists
                                        ? `Local: ${formatBytes(it.localSizeBytes)}${
                                            it.atRoot
                                              ? it.kind === 'notes' && it.sessionDate >= scan.currentSessionDate
                                                ? ` · At Root (will copy to ${it.sessionDate}/ & keep root for OBS)`
                                                : ` · At Root (will move to ${it.sessionDate}/)`
                                              : ` · ${it.sessionDate}/`
                                          } · Not on Drive`
                                        : `Drive: ${formatBytes(it.driveSizeBytes)} · Not on Local`}
                                      {it.noteError ? ` · ${it.noteError}` : ''}
                                    </div>
                                  </div>
                                </div>

                                <div className="flex items-center gap-1.5 shrink-0">
                                  <span
                                    className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] border ${
                                      it.localExists
                                        ? 'border-emerald-500/30 text-emerald-400 bg-emerald-500/10'
                                        : 'border-rose-500/30 text-rose-400/80 bg-rose-500/10 line-through'
                                    }`}
                                    title={it.localExists ? 'Present on Local disk' : 'Missing locally (not on PC)'}
                                  >
                                    <HardDrive size={10} />
                                  </span>
                                  <span
                                    className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] border ${
                                      it.driveExists
                                        ? 'border-sky-500/30 text-sky-400 bg-sky-500/10'
                                        : 'border-amber-500/30 text-amber-400 bg-amber-500/10'
                                    }`}
                                    title={it.driveExists ? 'Present on Google Drive' : 'Missing on Google Drive'}
                                  >
                                    {it.driveExists ? <Cloud size={10} /> : <CloudOff size={10} />}
                                  </span>
                                  <span className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${badge.cls}`}>
                                    {badge.label}
                                  </span>

                                  {it.kind === 'notes' && (
                                    <button
                                      type="button"
                                      onClick={() => handleOpenPreview(it)}
                                      className="px-2 py-0.5 rounded border text-[10px] hover:opacity-85"
                                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                                    >
                                      Read Ranges
                                    </button>
                                  )}

                                  {it.canUpload && (
                                    <button
                                      type="button"
                                      disabled={busy || !driveConnected}
                                      onClick={() => handleUploadItem(it.key)}
                                      className="p-1 rounded border text-amber-300 hover:opacity-85 disabled:opacity-45"
                                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                                      title="Upload to Google Drive"
                                    >
                                      <Upload size={11} />
                                    </button>
                                  )}

                                  {it.canDownload && (
                                    <button
                                      type="button"
                                      disabled={busy || !driveConnected}
                                      onClick={() => handleDownloadItem(it, false)}
                                      className="p-1 rounded border text-sky-300 hover:opacity-85 disabled:opacity-45"
                                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                                      title="Download from Google Drive to Local Folder"
                                    >
                                      <Download size={11} />
                                    </button>
                                  )}

                                  {it.canRename && (
                                    <button
                                      type="button"
                                      disabled={busy}
                                      onClick={() => setRenameTarget(it)}
                                      className="p-1 rounded border hover:opacity-85 disabled:opacity-45"
                                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                                      title="Rename file across Local & Drive"
                                    >
                                      <Edit3 size={11} />
                                    </button>
                                  )}

                                  {it.canTrash && (
                                    <button
                                      type="button"
                                      disabled={busy}
                                      onClick={() => setTrashTarget(it)}
                                      className="p-1 rounded border text-rose-400 hover:opacity-85 disabled:opacity-45"
                                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                                      title="Move to Recycle Bin / Google Drive Trash"
                                    >
                                      <Trash2 size={11} />
                                    </button>
                                  )}

                                  {it.localExists && it.sourcePath && (
                                    <button
                                      type="button"
                                      onClick={() => handleOpenLocalPath(it.sourcePath!)}
                                      className="p-1 rounded border hover:opacity-85"
                                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                                      title="Show local file in Explorer"
                                    >
                                      <FolderOpen size={11} />
                                    </button>
                                  )}
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* Inline Time-Range Text Preview Drawer */}
          {previewItem && (
            <div
              className="w-full lg:w-80 rounded-2xl border p-3.5 flex flex-col gap-2 shrink-0 self-start"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <div className="flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="font-semibold truncate">{previewItem.fileName}</div>
                  <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    {previewItem.sessionDate} · Time-Range Markers
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setPreviewItem(null)}
                  className="p-1 rounded hover:opacity-75"
                >
                  <X size={13} />
                </button>
              </div>
              <pre
                className="p-2.5 rounded-xl border text-[11px] whitespace-pre-wrap break-words max-h-96 overflow-y-auto font-mono"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {loadingPreview ? 'Reading time-range file...' : previewText || '(empty file)'}
              </pre>
            </div>
          )}
        </div>
      )}

      {/* Remote Drive Folder Browser Modal */}
      {drivePickerOpen && (
        <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
          <div
            className="w-full max-w-xl rounded-2xl border shadow-2xl overflow-hidden flex flex-col"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div
              className="flex items-center justify-between px-4 py-3 border-b"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-sm font-semibold">Select Google Drive Destination Folder</span>
              <button
                type="button"
                onClick={() => setDrivePickerOpen(false)}
                className="p-1 rounded hover:opacity-75"
              >
                <X size={15} />
              </button>
            </div>

            <div className="p-4 space-y-3 text-xs">
              {pipeline?.layout?.dumpId && (
                <button
                  type="button"
                  onClick={() =>
                    handleSelectDriveFolder(
                      pipeline.layout.dumpId,
                      `${pipeline.layout.rootName || 'ShortFlow'} / dump`
                    )
                  }
                  className="w-full flex items-center justify-between px-3 py-2 rounded-xl border hover:opacity-85"
                  style={{
                    background: 'var(--accent-soft)',
                    borderColor: 'var(--accent)',
                    color: 'var(--accent)',
                  }}
                >
                  <span className="font-semibold">
                    Quick Pick: {pipeline.layout.rootName || 'ShortFlow'} / dump/
                  </span>
                  <HardDrive size={13} />
                </button>
              )}

              {pickerErr && (
                <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2 text-[11px] text-rose-300">
                  {pickerErr}
                </div>
              )}

              <DriveFolderBrowser
                breadcrumbs={breadcrumbs}
                onBreadcrumbsChange={setBreadcrumbs}
                onBrowseFolders={onBrowseFolders}
                onCreateFolder={onCreateFolder}
                active={drivePickerOpen}
                onError={setPickerErr}
              />
            </div>

            <div
              className="flex items-center justify-between px-4 py-3 border-t text-xs"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-[11px] truncate" style={{ color: 'var(--text-muted)' }}>
                Target: {breadcrumbs.map((b) => b.name).join(' / ')}
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setDrivePickerOpen(false)}
                  className="px-3 py-1.5 rounded-lg border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  Cancel
                </button>
                <button
                  type="button"
                  onClick={() => {
                    const cur = breadcrumbs[breadcrumbs.length - 1];
                    const fullLabel = breadcrumbs.map((b) => b.name).join(' / ');
                    handleSelectDriveFolder(cur.id, fullLabel);
                  }}
                  className="px-3.5 py-1.5 rounded-lg text-white font-semibold hover:opacity-90"
                  style={{ background: 'var(--accent)' }}
                >
                  Use This Folder
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Double-Check Validation & Action Modals */}
      <OBSRenameModal
        item={renameTarget}
        busy={busy}
        onClose={() => setRenameTarget(null)}
        onConfirm={async (key, newName) => {
          setBusy(true);
          try {
            const res = await onRenameItem(key, newName);
            applyActionFeedback(res, `Renamed file to "${newName}" cleanly.`);
          } finally {
            setBusy(false);
          }
        }}
      />

      <OBSTrashModal
        item={trashTarget}
        busy={busy}
        onClose={() => setTrashTarget(null)}
        onConfirm={async (key, target) => {
          setBusy(true);
          try {
            const res = await onTrashItem(key, target);
            applyActionFeedback(res, 'Moved file to Trash recoverably.');
          } finally {
            setBusy(false);
          }
        }}
      />

      <OBSConflictModal
        modal={conflictModal}
        busy={busy}
        onClose={() => setConflictModal(null)}
        onResolve={async (choices) => {
          const cur = conflictModal;
          setConflictModal(null);
          if (!cur) return;
          if (cur.sourceAction === 'sync_open') {
            await handleSyncOpenClips(choices);
          } else if (cur.sourceAction === 'upload_item' && cur.itemKey) {
            await handleUploadItem(cur.itemKey, choices[cur.itemKey] || 'skip');
          } else if (cur.sourceAction === 'upload_folder') {
            setBusy(true);
            try {
              for (const [key, res] of Object.entries(choices)) {
                if (res && res !== 'skip') {
                  await onUploadItem(key, res);
                }
              }
              setNotice('Applied collision resolutions for folder.');
            } catch (e: any) {
              setError(e?.message || String(e));
            } finally {
              setBusy(false);
            }
          }
        }}
      />

      <OBSConfirmPromptModal
        prompt={confirmPrompt}
        busy={busy}
        onClose={() => setConfirmPrompt(null)}
      />

      <OBSMigrationModal
        modal={migrationModal}
        busy={busy}
        onClose={() => setMigrationModal(null)}
        onChoose={async (migratePins) => {
          const cur = migrationModal;
          setMigrationModal(null);
          if (!cur) return;
          setBusy(true);
          try {
            await onSaveConfig(
              scan.localDir || '',
              cur.newFolderId,
              cur.newFolderName,
              scan.organizeLocal ?? true,
              migratePins
            );
            setExpandedOverrides({});
            setNotice(
              migratePins
                ? `Switched Drive folder to "${cur.newFolderName}" and migrated folder pins.`
                : `Switched Drive folder to "${cur.newFolderName}" with fresh pins.`
            );
          } catch (e: any) {
            setError(e?.message || String(e));
          } finally {
            setBusy(false);
          }
        }}
      />
    </div>
  );
}
