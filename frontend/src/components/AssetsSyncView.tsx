import { useMemo, useState } from 'react';
import {
  AlertTriangle,
  CheckSquare,
  ChevronDown,
  ChevronRight,
  Clock,
  Cloud,
  CloudOff,
  Download,
  Edit3,
  ExternalLink,
  Eye,
  FileCode2,
  Folder,
  FolderInput,
  FolderOpen,
  FolderPlus,
  HardDrive,
  Image as ImageIcon,
  Layers,
  Music,
  Pin,
  Sparkles,
  Trash2,
  Type as TypeIcon,
  Upload,
  Video,
} from 'lucide-react';
import {
  AssetPreviewDrawer,
  MoveCategoryModal,
  NewCategoryModal,
  OrganizeDraftsModal,
} from './AssetsModals';
import { buildAssetFolderTree, type AssetTreeNode } from '../utils/assetTree';
import { FolderMappingCard } from './FolderMappingCard';
import { FolderPinPill } from './FolderPinPill';
import { SyncBatchToolbar, SyncFilterBar, SyncPageHeader, SyncRowMenu } from './SyncSharedBars';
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
  AssetFolderGroup,
  AssetItem,
  AssetPreviewData,
  AssetsActionResult,
  AssetsFreeUpResult,
  AssetsScanState,
  DriveItem,
  OBSConflictResolution,
  OBSFolderPin,
  OBSMigrationInfo,
  OBSTrashTarget,
  OrganizeApplyItem,
  OrganizeApplyResult,
  OrganizeDraftPlan,
  TaskItem,
} from '../types';

interface AssetsSyncViewProps {
  scan: AssetsScanState;
  driveConnected: boolean;
  scanning?: boolean;
  tasks: TaskItem[];
  onPickLocalDir: () => Promise<void>;
  onGetMigrationInfo: (oldDriveFolderId: string) => Promise<OBSMigrationInfo>;
  onSaveConfig: (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string,
    migratePins: boolean
  ) => Promise<void>;
  onRefreshScan: () => Promise<void>;
  onPushLocal: (
    itemKeys: string[],
    resolutions: Record<string, OBSConflictResolution> | null
  ) => Promise<AssetsActionResult>;
  onPullDrive: (confirmOverwrite: boolean, itemKeys: string[]) => Promise<AssetsActionResult>;
  onCreateCategory: (relPath: string) => Promise<void>;
  onMoveToCategory: (
    itemKeys: string[],
    targetRelDir: string,
    conflictMode: OBSConflictResolution,
    syncAfterMove: boolean
  ) => Promise<AssetsActionResult>;
  onRenameItem: (itemKey: string, newName: string) => Promise<AssetsActionResult>;
  onTrashItems: (itemKeys: string[], target: OBSTrashTarget) => Promise<AssetsActionResult>;
  onSetFolderPin: (
    relPath: string,
    pin: OBSFolderPin,
    confirm: boolean
  ) => Promise<AssetsActionResult>;
  onFreeUpSyncedLocal: (relPath: string, autoPinDriveOnly: boolean) => Promise<AssetsFreeUpResult>;
  onTrashSyncedDrive: (relPath: string, autoPinLocalOnly: boolean) => Promise<AssetsFreeUpResult>;
  onPreparePreview: (itemKey: string) => Promise<AssetPreviewData>;
  onAnalyzeDrafts: (userHint: string) => Promise<OrganizeDraftPlan>;
  onApplyDraftOrganization: (
    items: OrganizeApplyItem[],
    syncAfterMove: boolean
  ) => Promise<OrganizeApplyResult>;
  onCancelTask: (taskId: string) => void;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateFolder: (parentId: string, name: string) => Promise<DriveItem>;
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
  active: { label: 'Writing...', cls: 'bg-orange-500/20 text-orange-300 animate-pulse' },
  google_doc: { label: 'Google Doc', cls: 'bg-teal-500/15 text-teal-300' },
};

const FOLDER_BADGE: Record<string, { label: string; cls: string }> = {
  out_of_sync: { label: 'Out of Sync', cls: 'bg-amber-500/15 text-amber-400' },
  drive_only: { label: 'Pinned: Drive Only', cls: 'bg-sky-500/15 text-sky-400' },
  local_only: { label: 'Pinned: Local Only', cls: 'bg-purple-500/15 text-purple-300' },
  synced: { label: 'Synced', cls: 'bg-emerald-500/15 text-emerald-400' },
};

type AssetsFilterTab =
  | 'all'
  | 'out_of_sync'
  | 'drive_only'
  | 'local_only'
  | 'drafts_new'
  | 'synced';

function previewIcon(kind: string) {
  if (kind === 'image') return <ImageIcon size={13} className="text-pink-400 shrink-0" />;
  if (kind === 'video') return <Video size={13} className="text-indigo-400 shrink-0" />;
  if (kind === 'audio') return <Music size={13} className="text-emerald-400 shrink-0" />;
  if (kind === 'font') return <TypeIcon size={13} className="text-amber-300 shrink-0" />;
  if (kind === 'text' || kind === 'pdf' || kind === 'zip') {
    return <FileCode2 size={13} className="text-sky-300 shrink-0" />;
  }
  return <Layers size={13} style={{ color: 'var(--text-muted)' }} className="shrink-0" />;
}

function AssetRowThumb({ item, onClick }: { item: AssetItem; onClick: () => void }) {
  const [failed, setFailed] = useState(false);
  const src = !failed ? item.thumbnailUrl : '';
  if (src) {
    return (
      <button
        type="button"
        onClick={onClick}
        className="w-7 h-7 rounded-md overflow-hidden border shrink-0 bg-black/25 hover:opacity-85 cursor-pointer flex items-center justify-center"
        style={{ borderColor: 'var(--border-main)' }}
        title={item.isGoogleDoc ? `Open "${item.fileName}" in browser` : `Preview ${item.fileName}`}
      >
        <img
          src={src}
          alt={item.fileName}
          loading="lazy"
          onError={() => setFailed(true)}
          className="w-full h-full object-cover"
        />
      </button>
    );
  }
  return (
    <button
      type="button"
      onClick={onClick}
      className="w-7 h-7 rounded-md border shrink-0 bg-white/[0.03] hover:bg-white/[0.08] cursor-pointer flex items-center justify-center"
      style={{ borderColor: 'var(--border-main)' }}
      title={item.isGoogleDoc ? `Open "${item.fileName}" in browser` : `Preview ${item.fileName}`}
    >
      {previewIcon(item.previewKind)}
    </button>
  );
}

export function AssetsSyncView({
  scan,
  driveConnected,
  scanning = false,
  tasks,
  onPickLocalDir,
  onGetMigrationInfo,
  onSaveConfig,
  onRefreshScan,
  onPushLocal,
  onPullDrive,
  onCreateCategory,
  onMoveToCategory,
  onRenameItem,
  onTrashItems,
  onSetFolderPin,
  onFreeUpSyncedLocal,
  onTrashSyncedDrive,
  onPreparePreview,
  onAnalyzeDrafts,
  onApplyDraftOrganization,
  onCancelTask,
  onBrowseFolders,
  onCreateFolder,
  onOpenPath,
  onOpenExternalUrl,
  onJumpToSetup,
}: AssetsSyncViewProps) {
  const [filter, setFilter] = useState<AssetsFilterTab>('all');
  const [search, setSearch] = useState('');
  const [expandedOverrides, setExpandedOverrides] = useState<Record<string, boolean>>({});
  const [selectedMap, setSelectedMap] = useState<Record<string, boolean>>({});
  const [rescanning, setRescanning] = useState(false);

  const [previewItem, setPreviewItem] = useState<AssetItem | null>(null);
  const [previewData, setPreviewData] = useState<AssetPreviewData | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [previewError, setPreviewError] = useState('');

  const [moveTargets, setMoveTargets] = useState<AssetItem[]>([]);
  const [organizeOpen, setOrganizeOpen] = useState(false);
  const [newCategoryOpen, setNewCategoryOpen] = useState(false);
  const [renameTarget, setRenameTarget] = useState<AssetItem | null>(null);
  const [trashSingle, setTrashSingle] = useState<AssetItem | null>(null);
  const [trashBatch, setTrashBatch] = useState<AssetItem[] | null>(null);
  const [conflictModal, setConflictModal] = useState<ConflictModalState | null>(null);
  const [confirmPrompt, setConfirmPrompt] = useState<ConfirmPromptState | null>(null);
  const [migrationModal, setMigrationModal] = useState<MigrationModalState | null>(null);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const totalDraftOrRootCount = useMemo(
    () => (scan.drafts ?? []).reduce((sum, g) => sum + (g.items?.length ?? 0), 0),
    [scan.drafts]
  );

  const runningAssetsTask = useMemo(
    () => (tasks ?? []).find((t) => t.status === 'running' && t.stage === 'assets'),
    [tasks]
  );

  const allItemsByKey = useMemo(() => {
    const m: Record<string, AssetItem> = {};
    for (const grp of [...(scan?.drafts ?? []), ...(scan?.folders ?? [])]) {
      for (const it of grp.items ?? []) {
        m[it.key] = it;
      }
    }
    return m;
  }, [scan?.drafts, scan?.folders]);

  const selectedItems = useMemo(
    () =>
      Object.entries(selectedMap)
        .filter(([, checked]) => checked)
        .map(([k]) => allItemsByKey[k])
        .filter(Boolean),
    [selectedMap, allItemsByKey]
  );

  const filterGroups = (groups: AssetFolderGroup[]) => {
    const q = search.trim().toLowerCase();
    const mapped = (groups ?? []).map((grp) => {
      if (filter === 'out_of_sync' && grp.folderStatus !== 'out_of_sync') {
        return { grp: { ...grp, items: [] }, keepEmpty: false };
      }
      if (filter === 'drafts_new' && !grp.isDrafts && !grp.isRoot) {
        return { grp: { ...grp, items: [] }, keepEmpty: false };
      }
      const matchedFolder = !q || grp.relPath.toLowerCase().includes(q) || grp.displayName.toLowerCase().includes(q);
      const items = (grp.items ?? []).filter((it) => {
        if (filter === 'out_of_sync' && it.status === 'synced') return false;
        if (filter === 'local_only' && it.status !== 'local_only') return false;
        if (filter === 'drive_only' && it.status !== 'drive_only') return false;
        if (filter === 'drafts_new' && it.status !== 'drive_only' && !grp.isRoot) return false;
        if (filter === 'synced' && it.status !== 'synced') return false;
        if (!q) return true;
        return matchedFolder || it.fileName.toLowerCase().includes(q) || it.relDir.toLowerCase().includes(q);
      });
      const keepEmpty =
        items.length === 0 &&
        (filter === 'all' || filter === 'synced') &&
        !grp.isRoot &&
        matchedFolder &&
        (grp.items?.length ?? 0) === 0;
      return { grp: { ...grp, items }, keepEmpty };
    });

    const visiblePaths = new Set<string>();
    for (const entry of mapped) {
      if (entry.grp.items.length > 0 || entry.keepEmpty) {
        const lower = (entry.grp.relPath || '').toLowerCase();
        visiblePaths.add(lower);
        const parts = lower.split('/');
        for (let i = 1; i < parts.length; i++) {
          visiblePaths.add(parts.slice(0, i).join('/'));
        }
      }
    }

    return mapped
      .filter((entry) => visiblePaths.has((entry.grp.relPath || '').toLowerCase()))
      .map((entry) => entry.grp);
  };

  const filteredDrafts = useMemo(
    () => filterGroups(scan?.drafts ?? []),
    [scan?.drafts, filter, search]
  );
  const filteredFolders = useMemo(
    () => filterGroups(scan?.folders ?? []),
    [scan?.folders, filter, search]
  );
  const filteredCategoryTree = useMemo(
    () => buildAssetFolderTree(filteredFolders),
    [filteredFolders]
  );

  const applyActionFeedback = (res: AssetsActionResult, defaultNotice: string) => {
    if (res.warnings && res.warnings.length > 0) {
      setNotice(res.warnings.join(' · '));
    } else if (defaultNotice && !res.needsConfirm) {
      setNotice(defaultNotice);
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

  const handleSelectDriveFolder = async (folderId: string, folderLabel: string) => {
    setError('');
    setNotice('');
    try {
      if (scan.driveFolderId && scan.driveFolderId !== folderId) {
        const info = await onGetMigrationInfo(scan.driveFolderId);
        if (info.hasData && info.pinCount > 0) {
          setMigrationModal({ newFolderId: folderId, newFolderName: folderLabel, info });
          return;
        }
      }
      await onSaveConfig(scan.localDir || '', folderId, folderLabel, false);
      setExpandedOverrides({});
      setSelectedMap({});
      setNotice(`Mapped Assets Drive destination to "${folderLabel}".`);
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
      setNotice('Live Local + Google Drive assets rescan complete.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setRescanning(false);
    }
  };

  const handlePush = async (
    itemKeys: string[],
    resolutions: Record<string, OBSConflictResolution> | null = null,
    label = ''
  ) => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onPushLocal(itemKeys, resolutions);
      if (res.needsConfirm && res.confirmReason === 'drive_collision' && res.conflicts?.length) {
        setConflictModal({
          sourceAction: 'push_local',
          itemKeys,
          conflicts: res.conflicts,
        });
        return;
      }
      applyActionFeedback(res, label || 'Pushed local asset changes to Google Drive.');
      setSelectedMap({});
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handlePull = async (itemKeys: string[], confirmOverwrite = false, label = '') => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      const res = await onPullDrive(confirmOverwrite, itemKeys);
      if (res.needsConfirm) {
        setConfirmPrompt({
          title: 'Pull from Google Drive (Overwrite Newer/Modified Local Files?)',
          message:
            res.message ||
            'Google Drive is treated as the Source of Truth. Confirming overwrites local modified or conflicted copies cleanly via atomic download.',
          confirmLabel: 'Overwrite & Pull from Drive',
          danger: true,
          onConfirm: async () => {
            setConfirmPrompt(null);
            await handlePull(itemKeys, true, label);
          },
        });
        return;
      }
      applyActionFeedback(res, label || 'Pulled remote assets from Google Drive.');
      setSelectedMap({});
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleOpenPreview = async (it: AssetItem) => {
    setPreviewItem(it);
    setPreviewData(null);
    setPreviewError('');
    setPreviewLoading(true);
    try {
      const data = await onPreparePreview(it.key);
      setPreviewData(data);
    } catch (e: any) {
      setPreviewError(e?.message || String(e));
    } finally {
      setPreviewLoading(false);
    }
  };

  const handleChangePin = async (grp: AssetFolderGroup, nextPin: OBSFolderPin) => {
    const normalizedEff: '' | 'drive_only' | 'local_only' =
      grp.effectivePin === 'drive_only' || grp.effectivePin === 'local_only'
        ? grp.effectivePin
        : '';
    if (!grp.inheritedFrom && nextPin === normalizedEff) return;

    setError('');
    setNotice('');

    if (nextPin === 'drive_only') {
      const unbacked =
        (grp.localOnlyCount ?? 0) +
        (grp.modifiedCount ?? 0) +
        (grp.conflictCount ?? 0) +
        (grp.activeCount ?? 0);
      const freeCount = grp.freeableLocalCount ?? 0;
      if (unbacked > 0 || freeCount > 0) {
        const parts: string[] = [];
        if (unbacked > 0) {
          parts.push(`${unbacked} unuploaded/modified local asset(s) exist in "${grp.relPath}".`);
        }
        parts.push(`Marking "${grp.relPath}" Drive Only collapses it and silences alerts (cascades to subfolders).`);
        setConfirmPrompt({
          title: `Mark "${grp.relPath}" Drive Only?`,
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
                const fRes = await onFreeUpSyncedLocal(grp.relPath, false);
                await onSetFolderPin(grp.relPath, 'drive_only', true);
                const msg =
                  fRes.freedCount > 0
                    ? `Pinned "${grp.relPath}" Drive Only & freed ${formatBytes(fRes.freedBytes)} (${fRes.freedCount} file(s)).`
                    : `Pinned "${grp.relPath}" as Drive Only.`;
                setNotice(fRes.warnings?.length ? `${msg} ${fRes.warnings.join(' · ')}` : msg);
              } else {
                const res = await onSetFolderPin(grp.relPath, 'drive_only', true);
                applyActionFeedback(res, `Pinned "${grp.relPath}" as Drive Only.`);
              }
              setExpandedOverrides((prev) => ({ ...prev, [grp.relPath]: false }));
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

    if (nextPin === 'local_only') {
      const remoteOnly = grp.driveOnlyCount ?? 0;
      const trashDriveCount = grp.freeableDriveCount ?? 0;
      if (remoteOnly > 0 || trashDriveCount > 0) {
        const parts: string[] = [];
        if (remoteOnly > 0) {
          parts.push(`${remoteOnly} Drive-only asset(s) exist in "${grp.relPath}" missing locally.`);
        }
        parts.push(
          `Marking "${grp.relPath}" Local Only collapses it and hides upload controls until changed back to 2-Way.`
        );
        setConfirmPrompt({
          title: `Mark "${grp.relPath}" Local Only?`,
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
                const tRes = await onTrashSyncedDrive(grp.relPath, false);
                await onSetFolderPin(grp.relPath, 'local_only', true);
                const msg =
                  tRes.freedCount > 0
                    ? `Pinned "${grp.relPath}" Local Only & trashed ${tRes.freedCount} Drive copy(ies) (${formatBytes(tRes.freedBytes)}).`
                    : `Pinned "${grp.relPath}" as Local Only.`;
                setNotice(tRes.warnings?.length ? `${msg} ${tRes.warnings.join(' · ')}` : msg);
              } else {
                const res = await onSetFolderPin(grp.relPath, 'local_only', true);
                applyActionFeedback(res, `Pinned "${grp.relPath}" as Local Only.`);
              }
              setExpandedOverrides((prev) => ({ ...prev, [grp.relPath]: false }));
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
      const res = await onSetFolderPin(grp.relPath, nextPin, true);
      setExpandedOverrides((prev) => ({ ...prev, [grp.relPath]: false }));
      applyActionFeedback(
        res,
        nextPin === ''
          ? `Category "${grp.relPath}" set to 2-Way Sync.`
          : `Category "${grp.relPath}" set to ${nextPin === 'drive_only' ? 'Drive Only' : 'Local Only'}.`
      );
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const promptFreeUpLocal = (relPath = '') => {
    const scopeLabel = relPath ? `category "${relPath}"` : 'ALL eligible synced categories';
    setConfirmPrompt({
      title: 'Free Up Local Disk Space?',
      message: `Verified-synced local files in ${scopeLabel} will be moved to your Windows Recycle Bin while keeping their Google Drive copies intact. Items inside Local Only folders are never removed.`,
      confirmLabel: 'Move Verified Local Copies to Recycle Bin',
      checkboxLabel: 'Also pin emptied category folders to Drive Only (stops future Missing Local warnings)',
      checkboxDefault: true,
      onConfirm: async (autoPin) => {
        setConfirmPrompt(null);
        setBusy(true);
        setError('');
        try {
          const res = await onFreeUpSyncedLocal(relPath, autoPin);
          const base =
            res.freedCount > 0
              ? `Freed ${formatBytes(res.freedBytes)} across ${res.freedCount} verified synced file(s).`
              : 'No eligible synced local files needed cleanup.';
          setNotice(res.warnings?.length ? `${base} ${res.warnings.join(' · ')}` : base);
        } catch (e: any) {
          setError(e?.message || String(e));
        } finally {
          setBusy(false);
        }
      },
    });
  };

  const promptTrashSyncedDrive = (relPath: string) => {
    setConfirmPrompt({
      title: `Delete Drive Copies in "${relPath}"?`,
      message: `Every verified-synced file inside "${relPath}" (and its subfolders) will be moved to Google Drive Trash while keeping your local copies intact.`,
      confirmLabel: 'Trash Verified Drive Copies',
      danger: true,
      checkboxLabel: 'Also pin this category to Local Only (keeps local copies quiet without re-uploading)',
      checkboxDefault: true,
      onConfirm: async (autoPin) => {
        setConfirmPrompt(null);
        setBusy(true);
        setError('');
        try {
          const res = await onTrashSyncedDrive(relPath, autoPin);
          const base =
            res.freedCount > 0
              ? `Moved ${res.freedCount} Google Drive copy(s) (${formatBytes(res.freedBytes)}) to Trash.`
              : 'No eligible Drive copies needed removal.';
          setNotice(res.warnings?.length ? `${base} ${res.warnings.join(' · ')}` : base);
        } catch (e: any) {
          setError(e?.message || String(e));
        } finally {
          setBusy(false);
        }
      },
    });
  };

  const toggleGroupExpand = (grp: AssetFolderGroup, defaultExpanded = false) => {
    const cur = expandedOverrides[grp.relPath] ?? defaultExpanded;
    setExpandedOverrides((prev) => ({ ...prev, [grp.relPath]: !cur }));
  };

  const toggleSelectKey = (key: string) => {
    setSelectedMap((prev) => ({ ...prev, [key]: !prev[key] }));
  };

  const renderGroup = (
    grp: AssetFolderGroup,
    isGatewaySection: boolean,
    treeNode?: AssetTreeNode
  ) => {
    const children = treeNode?.children ?? [];
    const subtreeOutOfSync = treeNode ? treeNode.subtreeOutOfSyncCount : grp.outOfSyncCount;
    const defaultExpanded = Boolean(search.trim());
    const isExpanded = expandedOverrides[grp.relPath] ?? defaultExpanded;
    const effectiveStatus =
      children.length > 0 && subtreeOutOfSync > 0 && grp.folderStatus === 'synced'
        ? 'out_of_sync'
        : grp.folderStatus;
    const fBadge = FOLDER_BADGE[effectiveStatus] || FOLDER_BADGE.synced;
    const canPin = !grp.isDrafts && !grp.isRoot;
    const pushKeys = treeNode ? treeNode.subtreePushKeys : grp.items.filter((i) => i.canUpload).map((i) => i.key);
    const pullKeys = treeNode ? treeNode.subtreePullKeys : grp.items.filter((i) => i.canDownload).map((i) => i.key);
    const groupItemKeys = grp.items.filter((i) => !i.isActiveWriter).map((i) => i.key);
    const allGroupSelected =
      groupItemKeys.length > 0 && groupItemKeys.every((k) => Boolean(selectedMap[k]));
    const totalFilesCount = treeNode ? treeNode.subtreeFileCount : grp.items.length;
    const totalFolderCount = treeNode ? treeNode.subtreeFolderCount : 0;
    const titleLabel = grp.isDrafts
      ? 'drafts/ · Shared Review Inbox'
      : grp.isRoot
        ? 'Unsorted Root Drops'
        : treeNode
          ? treeNode.segmentName
          : grp.relPath;

    return (
      <div
        key={grp.relPath}
        className="rounded-2xl border"
        style={{
          background: isGatewaySection || !treeNode || grp.depth === 0 ? 'var(--bg-card)' : 'var(--bg-sidebar)',
          borderColor:
            grp.isDrafts && (grp.driveOnlyCount > 0 || grp.outOfSyncCount > 0)
              ? 'var(--accent)'
              : 'var(--border-main)',
        }}
      >
        <div
          role="button"
          tabIndex={0}
          onClick={() => toggleGroupExpand(grp, defaultExpanded)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              toggleGroupExpand(grp, defaultExpanded);
            }
          }}
          className={`flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 cursor-pointer select-none hover:opacity-95 ${
            isExpanded ? 'rounded-t-2xl' : 'rounded-2xl'
          }`}
          style={{
            background: 'var(--bg-sidebar)',
            borderBottom: isExpanded ? '1px solid var(--border-main)' : 'none',
          }}
        >
          <div className="flex items-center gap-2 min-w-0">
            {isExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            <Folder
              size={14}
              style={{
                color: grp.isDrafts
                  ? '#f59e0b'
                  : grp.isRoot
                  ? '#ec4899'
                  : 'var(--accent)',
              }}
              className="shrink-0"
            />
            <span className="font-semibold text-[13px] truncate" title={grp.relPath}>
              {titleLabel}
            </span>
            <span className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${fBadge.cls}`}>
              {fBadge.label}
            </span>
            {grp.inheritedFrom && grp.pin === '' && (
              <span
                className="text-[10px] px-2 py-0.5 rounded-full border"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                <Pin size={9} className="inline mr-1" />
                Inherited from {grp.inheritedFrom}
              </span>
            )}
            {grp.pin === '2way' && (
              <span
                className="text-[10px] px-2 py-0.5 rounded-full border"
                style={{ borderColor: 'var(--accent)', color: 'var(--accent)' }}
              >
                <Pin size={9} className="inline mr-1" />
                Override: 2-Way
              </span>
            )}
            <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              {totalFolderCount > 0 ? `${totalFolderCount} subfolder${totalFolderCount === 1 ? '' : 's'} · ` : ''}
              {totalFilesCount} file{totalFilesCount === 1 ? '' : 's'}
            </span>
          </div>

          <div
            className="flex flex-wrap items-center gap-1.5"
            onClick={(e) => e.stopPropagation()}
          >
            {groupItemKeys.length > 0 && (
              <button
                type="button"
                onClick={() => {
                  setSelectedMap((prev) => {
                    const next = { ...prev };
                    for (const k of groupItemKeys) next[k] = !allGroupSelected;
                    return next;
                  });
                }}
                title={
                  allGroupSelected
                    ? 'Unselect All: Clear batch selection in this category'
                    : 'Select All: Select all items in this category'
                }
                className="flex items-center gap-1 px-2 py-1 rounded-lg hover:bg-white/[0.08] text-[10px] transition-colors"
                style={{ color: allGroupSelected ? 'var(--accent)' : 'var(--text-muted)' }}
              >
                <CheckSquare size={11} />
                <span className="tabular-nums">({groupItemKeys.length})</span>
              </button>
            )}

            {grp.effectivePin !== 'drive_only' && pullKeys.length > 0 && driveConnected && (
              <button
                type="button"
                disabled={busy}
                onClick={() =>
                  handlePull(pullKeys, false, `Pulled ${pullKeys.length} file(s) from "${grp.relPath}".`)
                }
                title="Pull Category: Download missing or updated Drive files in this category"
                className="flex items-center gap-1 px-2 py-1 rounded-lg border border-sky-500/40 bg-sky-500/10 text-sky-300 text-[10px] font-medium hover:opacity-90"
              >
                <Download size={10} />
                <span className="tabular-nums">({pullKeys.length})</span>
              </button>
            )}

            {grp.effectivePin !== 'local_only' &&
              pushKeys.length > 0 &&
              driveConnected &&
              scan.driveFolderId && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() =>
                    handlePush(pushKeys, null, `Pushed ${pushKeys.length} file(s) from "${grp.relPath}".`)
                  }
                  title="Push Category: Upload local changes in this category to Google Drive"
                  className="flex items-center gap-1 px-2 py-1 rounded-lg text-white text-[10px] font-medium hover:opacity-90"
                  style={{ background: 'var(--accent)' }}
                >
                  <Upload size={10} />
                  <span className="tabular-nums">({pushKeys.length})</span>
                </button>
              )}

            {canPin && (
              <FolderPinPill
                effectivePin={grp.effectivePin}
                inheritedFrom={grp.inheritedFrom}
                disabled={busy}
                onChange={(nextPin) => handleChangePin(grp, nextPin)}
              />
            )}

            <SyncRowMenu
              disabled={busy}
              title="Category Actions: Free local space, trash Drive copies, or open folders"
              items={[
                {
                  label: `Free Local (${formatBytes(grp.freeableLocalBytes)})`,
                  icon: <Trash2 size={12} className="text-sky-300" />,
                  disabled: busy || !driveConnected,
                  hidden: !canPin || grp.effectivePin === 'local_only' || grp.freeableLocalCount === 0,
                  onClick: () => promptFreeUpLocal(grp.relPath),
                },
                {
                  label: `Trash Drive (${grp.freeableDriveCount})`,
                  icon: <Trash2 size={12} className="text-rose-300" />,
                  disabled: busy || !driveConnected,
                  danger: true,
                  hidden: !canPin || grp.effectivePin === 'drive_only' || grp.freeableDriveCount === 0,
                  onClick: () => promptTrashSyncedDrive(grp.relPath),
                },
                {
                  label: 'Open Category in Explorer',
                  icon: <FolderOpen size={12} />,
                  hidden:
                    grp.relPath === '.' ||
                    !scan.localDir ||
                    !(grp.localExists ?? grp.items.some((i) => i.localExists)),
                  onClick: () =>
                    handleOpenLocalPath(`${scan.localDir}\\${grp.relPath.replace(/\//g, '\\')}`),
                },
                {
                  label: 'Open Folder in Drive',
                  icon: <ExternalLink size={12} />,
                  hidden: grp.effectivePin === 'local_only' || !grp.driveUrl,
                  onClick: () => onOpenExternalUrl(grp.driveUrl!),
                },
              ]}
            />
          </div>
        </div>

        {isExpanded && (
          <div className="rounded-b-2xl overflow-hidden">
            {grp.items.length === 0 && children.length === 0 ? (
              <div className="px-4 py-3 text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Empty category folder — move or drop assets here anytime.
              </div>
            ) : (
              <>
                {grp.items.length > 0 && (
                  <div className="divide-y" style={{ borderColor: 'var(--border-main)' }}>
                    {grp.items.map((it) => {
                const badge = ITEM_STATUS_BADGE[it.status] || ITEM_STATUS_BADGE.synced;
                const checked = Boolean(selectedMap[it.key]);
                return (
                  <div
                    key={it.key}
                    className="flex flex-wrap items-center justify-between gap-2 px-4 py-2 hover:bg-white/[0.02]"
                  >
                    <div className="flex items-center gap-2.5 min-w-0 flex-1">
                      <input
                        type="checkbox"
                        checked={checked}
                        disabled={it.isActiveWriter}
                        onChange={() => toggleSelectKey(it.key)}
                        className="shrink-0 cursor-pointer"
                      />
                      <AssetRowThumb
                        item={it}
                        onClick={() =>
                          it.isGoogleDoc && it.driveUrl
                            ? onOpenExternalUrl(it.driveUrl)
                            : handleOpenPreview(it)
                        }
                      />
                      <button
                        type="button"
                        onClick={() =>
                          it.isGoogleDoc && it.driveUrl
                            ? onOpenExternalUrl(it.driveUrl)
                            : handleOpenPreview(it)
                        }
                        className="font-medium text-left truncate hover:underline"
                        title={
                          it.isGoogleDoc
                            ? `Open Google Doc "${it.fileName}" in browser`
                            : `Preview ${it.fileName}`
                        }
                      >
                        {it.fileName}
                      </button>

                      <span className={`text-[10px] px-2 py-0.5 rounded-full font-medium shrink-0 ${badge.cls}`}>
                        {badge.label}
                      </span>

                      <span className="inline-flex items-center gap-1 text-[10px] shrink-0" style={{ color: 'var(--text-muted)' }}>
                        {it.localExists ? (
                          <span className="text-emerald-400" title="Present on Local">
                            <HardDrive size={11} />
                          </span>
                        ) : (
                          <span className="opacity-35" title="Not on Local">
                            <HardDrive size={11} />
                          </span>
                        )}
                        {it.driveExists ? (
                          <span className="text-sky-400" title="Present on Google Drive">
                            <Cloud size={11} />
                          </span>
                        ) : (
                          <span className="opacity-35" title="Not on Google Drive">
                            <CloudOff size={11} />
                          </span>
                        )}
                      </span>

                      {it.sizeBytes > 0 && (
                        <span className="text-[10px] shrink-0" style={{ color: 'var(--text-muted)' }}>
                          {formatBytes(it.sizeBytes)}
                        </span>
                      )}

                      {it.modifiedAt && (
                        <span className="text-[10px] hidden xl:inline shrink-0" style={{ color: 'var(--text-muted)' }}>
                          {new Date(it.modifiedAt).toLocaleString()}
                        </span>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-1 shrink-0">
                      {it.isGoogleDoc ? (
                        it.driveUrl && (
                          <button
                            type="button"
                            onClick={() => onOpenExternalUrl(it.driveUrl!)}
                            className="flex items-center gap-1 px-2 py-1 rounded-lg text-[10px] text-teal-300 hover:bg-white/[0.08] transition-colors"
                            title="Open Google Workspace document in browser"
                          >
                            <ExternalLink size={11} /> Open Doc
                          </button>
                        )
                      ) : (
                        <button
                          type="button"
                          onClick={() => handleOpenPreview(it)}
                          className="p-1.5 rounded-lg hover:bg-white/[0.08] transition-colors"
                          style={{ color: 'var(--text-muted)' }}
                          title="Preview Asset"
                        >
                          <Eye size={12} />
                        </button>
                      )}

                      {it.canCategorize && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => setMoveTargets([it])}
                          className="flex items-center gap-1 px-2 py-1 rounded-lg border text-[10px] hover:opacity-85"
                          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                          title="Move to Category"
                        >
                          <FolderInput size={11} /> Categorize
                        </button>
                      )}

                      {it.canDownload && driveConnected && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() =>
                            handlePull([it.key], false, `Pulled "${it.fileName}" from Google Drive.`)
                          }
                          className="flex items-center gap-1 px-2 py-1 rounded-lg border border-sky-500/40 bg-sky-500/10 text-sky-300 text-[10px] hover:opacity-90"
                        >
                          <Download size={10} /> Pull
                        </button>
                      )}

                      {it.canUpload && driveConnected && scan.driveFolderId && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() =>
                            handlePush([it.key], null, `Pushed "${it.fileName}" to Google Drive.`)
                          }
                          className="flex items-center gap-1 px-2 py-1 rounded-lg text-white text-[10px] hover:opacity-90"
                          style={{ background: 'var(--accent)' }}
                        >
                          <Upload size={10} /> Push
                        </button>
                      )}

                      {it.localExists && it.localPath && (
                        <button
                          type="button"
                          onClick={() => handleOpenLocalPath(it.localPath!)}
                          className="p-1.5 rounded-lg hover:bg-white/[0.08] transition-colors"
                          style={{ color: 'var(--text-muted)' }}
                          title="Open File with Default App"
                        >
                          <FolderOpen size={12} />
                        </button>
                      )}

                      {!it.isGoogleDoc &&
                        it.driveExists &&
                        it.driveUrl &&
                        grp.effectivePin !== 'local_only' && (
                          <button
                            type="button"
                            onClick={() => onOpenExternalUrl(it.driveUrl!)}
                            className="p-1.5 rounded-lg text-sky-300 hover:bg-white/[0.08] transition-colors"
                            title="Open File in Google Drive"
                          >
                            <ExternalLink size={12} />
                          </button>
                        )}

                      {it.canRename && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => setRenameTarget(it)}
                          className="p-1.5 rounded-lg hover:bg-white/[0.08] transition-colors"
                          style={{ color: 'var(--text-muted)' }}
                          title="Rename File (2-Way Atomic)"
                        >
                          <Edit3 size={12} />
                        </button>
                      )}

                      {it.canTrash && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => setTrashSingle(it)}
                          className="p-1.5 rounded-lg text-rose-400 hover:bg-white/[0.08] transition-colors"
                          title="Move to Recycle Bin / Drive Trash"
                        >
                          <Trash2 size={12} />
                        </button>
                      )}
                    </div>
                  </div>
                    );
                  })}
                  </div>
                )}

                {children.length > 0 && (
                  <div
                    className={`p-2.5 space-y-2 ${grp.items.length > 0 ? 'border-t' : ''}`}
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    {children.map((ch) => renderGroup(ch.group, false, ch))}
                  </div>
                )}
              </>
            )}
          </div>
        )}
      </div>
    );
  };

  const isRefreshing = scanning || rescanning;

  return (
    <div className="h-full overflow-y-auto text-xs">
      {isRefreshing && <div className="sf-net-bar sticky top-0 z-20" />}
      <div className="p-5 space-y-4">
      {/* Header + Top Controls */}
      <SyncPageHeader
        icon={<Layers size={18} />}
        title="Assets Library Sync"
        subtitle="Nested category tree · drafts/ team gateway · Drive Source of Truth on Pull · universal preview"
        driveScanned={scan.driveScanned}
        refreshing={isRefreshing}
        rescanDisabled={busy || isRefreshing || Boolean(runningAssetsTask)}
        rescanTitle="Rescan: Refresh local asset tree and Google Drive folders"
        onRescan={handleRescan}
        runningTask={runningAssetsTask}
        onCancelTask={onCancelTask}
        pullCount={scan.pullDriveCount ?? 0}
        pullDisabled={
          busy ||
          !driveConnected ||
          !scan.localDir ||
          !scan.driveFolderId ||
          (scan.pullDriveCount ?? 0) === 0
        }
        pullTitle="Pull Drive: Download missing or updated assets (Drive Source of Truth)"
        onPull={() =>
          handlePull([], false, 'Pulled Drive changes cleanly (Google Drive Source of Truth).')
        }
        pushCount={scan.pushLocalCount ?? 0}
        pushDisabled={
          busy ||
          !driveConnected ||
          !scan.localDir ||
          !scan.driveFolderId ||
          (scan.pushLocalCount ?? 0) === 0
        }
        pushTitle="Push Local: Upload local-only or modified assets to Google Drive"
        onPush={() => handlePush([], null, 'Pushed local assets to Google Drive.')}
        secondaryActions={
          <>
            {(scan.freeableLocalCount ?? 0) > 0 && (
              <button
                type="button"
                disabled={busy || !driveConnected || Boolean(runningAssetsTask)}
                onClick={() => promptFreeUpLocal('')}
                title="Free Up Local: Move verified-synced local category copies to Recycle Bin while keeping Google Drive copies"
                className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 disabled:opacity-45 text-sky-300"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <Trash2 size={12} />
                <span className="tabular-nums">({formatBytes(scan.freeableLocalBytes ?? 0)})</span>
              </button>
            )}

            <button
              type="button"
              disabled={busy || !scan.localDir || totalDraftOrRootCount === 0 || Boolean(runningAssetsTask)}
              onClick={() => setOrganizeOpen(true)}
              title="Organize Drafts (AI): Inspect drafts, detect duplicates, create categories, rename & move across Local and Drive"
              className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-90 disabled:opacity-45 border-amber-400/40 bg-amber-500/15 text-amber-200 cursor-pointer"
            >
              <Sparkles size={12} />
              <span>Organize Drafts</span>
              {totalDraftOrRootCount > 0 && (
                <span className="tabular-nums opacity-90">({totalDraftOrRootCount})</span>
              )}
            </button>

            <button
              type="button"
              disabled={busy || !scan.localDir || Boolean(runningAssetsTask)}
              onClick={() => setNewCategoryOpen(true)}
              title="New Category: Create a new category or nested subfolder"
              className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 disabled:opacity-45"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <FolderPlus size={12} />
            </button>

            <FolderMappingCard
              mode="button"
              title="Assets Folder ↔ Drive Mapping"
              localLabel="Local Assets Root Folder"
              localPlaceholder="Choose your local Assets root folder (contains drafts/ + categories)..."
              localDir={scan.localDir || ''}
              driveFolderId={scan.driveFolderId || ''}
              driveFolderName={scan.driveFolderName || ''}
              driveConnected={driveConnected}
              onPickLocalDir={onPickLocalDir}
              onSelectDriveFolder={handleSelectDriveFolder}
              onBrowseFolders={onBrowseFolders}
              onCreateFolder={onCreateFolder}
              onOpenLocalPath={handleOpenLocalPath}
              onOpenExternalUrl={onOpenExternalUrl}
              onJumpToSetup={onJumpToSetup}
            />
          </>
        }
      />

      {/* Filter Pills + Search */}
      <SyncFilterBar
        options={[
          { id: 'all', label: 'All Folders' },
          { id: 'out_of_sync', label: `Out of Sync (${scan.outOfSyncCount ?? 0})` },
          { id: 'drive_only', label: `Drive Only (${scan.driveOnlyCount ?? 0})` },
          { id: 'local_only', label: `Local Only (${scan.localOnlyCount ?? 0})` },
          { id: 'drafts_new', label: `New in Drafts (${scan.draftsNewDriveCount ?? 0})` },
          { id: 'synced', label: `Synced (${scan.syncedCount ?? 0})` },
        ]}
        activeFilter={filter}
        onSelectFilter={setFilter}
        search={search}
        onSearchChange={setSearch}
        searchPlaceholder="Filter by file or category..."
      />

      {/* Multi-Select Batch Toolbar */}
      <SyncBatchToolbar
        selectedCount={selectedItems.length}
        itemNoun="asset(s)"
        busy={busy}
        canPull={selectedItems.some((i) => i.canDownload) && driveConnected}
        canPush={selectedItems.some((i) => i.canUpload) && driveConnected && Boolean(scan.driveFolderId)}
        canTrash={selectedItems.some((i) => i.canTrash)}
        onClear={() => setSelectedMap({})}
        onPullSelected={() =>
          handlePull(
            selectedItems.filter((i) => i.canDownload).map((i) => i.key),
            false,
            'Pulled selected assets from Google Drive.'
          )
        }
        onPushSelected={() =>
          handlePush(
            selectedItems.filter((i) => i.canUpload).map((i) => i.key),
            null,
            'Pushed selected assets to Google Drive.'
          )
        }
        onTrashSelected={() => setTrashBatch(selectedItems.filter((i) => i.canTrash))}
        extraActions={
          selectedItems.some((i) => i.canCategorize) ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => setMoveTargets(selectedItems.filter((i) => i.canCategorize))}
              className="flex items-center gap-1 px-2.5 py-1 rounded-lg border text-[11px] hover:opacity-90"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <FolderInput size={11} /> Move to Category
            </button>
          ) : undefined
        }
      />

      {/* Alerts / Notices / Running Task */}
      {runningAssetsTask && (
        <div
          className="rounded-xl border px-3 py-2 flex items-center gap-2 text-[11px]"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
        >
          <Clock size={13} className="animate-spin shrink-0" style={{ color: 'var(--accent)' }} />
          <span className="truncate font-medium">{runningAssetsTask.title}</span>
          {runningAssetsTask.detail && (
            <span className="truncate" style={{ color: 'var(--text-muted)' }}>
              — {runningAssetsTask.detail}
            </span>
          )}
        </div>
      )}

      {scan.scanError && (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-[11px] text-amber-300 flex items-center gap-2">
          <AlertTriangle size={14} className="shrink-0" />
          <span>Drive scan warning: {scan.scanError}</span>
        </div>
      )}

      {error && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-[11px] text-rose-300">
          {error}
        </div>
      )}

      {notice && (
        <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-[11px] text-emerald-300">
          {notice}
        </div>
      )}

      {/* Empty Setup State */}
      {!scan.localDir ? (
        <div
          className="rounded-2xl border p-8 text-center space-y-3"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <Layers size={28} className="mx-auto opacity-70" style={{ color: 'var(--accent)' }} />
          <div className="font-semibold text-sm">Configure Your Assets Library Folder</div>
          <p className="text-[11px] max-w-md mx-auto" style={{ color: 'var(--text-muted)' }}>
            Choose a local folder for your brand assets (SFX, Avatars, Overlays, Fonts, LUTs) and map it
            to a Google Drive folder. A shared <code>drafts/</code> gateway folder lets editors drop
            new assets directly for your preview and categorization.
          </p>
        </div>
      ) : (
        <div className="space-y-5">
          {/* Pinned Gateway Section */}
          {filteredDrafts.length > 0 && (
            <div className="space-y-2">
              <div className="flex items-center justify-between px-1 gap-2">
                <h2 className="text-xs font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                  Drafts Gateway &amp; Unsorted Root
                </h2>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    disabled={busy || !scan.localDir || Boolean(runningAssetsTask)}
                    onClick={() => setOrganizeOpen(true)}
                    className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md border border-amber-400/40 bg-amber-500/10 text-amber-200 text-[10px] font-medium hover:bg-amber-500/20 cursor-pointer disabled:opacity-45"
                  >
                    <Sparkles size={10} />
                    <span>Organize with AI</span>
                  </button>
                  <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    Synced items inside drafts/ stay quiet until categorized
                  </span>
                </div>
              </div>
              <div className="space-y-2.5">
                {filteredDrafts.map((grp) => renderGroup(grp, true))}
              </div>
            </div>
          )}

          {/* Nested Categories Tree */}
          <div className="space-y-2">
            <div className="flex items-center justify-between px-1">
              <h2 className="text-xs font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                Asset Categories ({filteredFolders.length})
              </h2>
              <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Nested folder structure mirrors between Local &amp; Google Drive
              </span>
            </div>

            {filteredCategoryTree.length === 0 ? (
              <div
                className="rounded-2xl border p-6 text-center text-[11px]"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                No category folders match this filter yet. Click <strong>New Category</strong> or move items from Drafts.
              </div>
            ) : (
              <div className="space-y-2.5">
                {filteredCategoryTree.map((node) => renderGroup(node.group, false, node))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Preview Drawer & Modals */}
      <AssetPreviewDrawer
        item={previewItem}
        preview={previewData}
        loading={previewLoading}
        error={previewError}
        busy={busy}
        onClose={() => {
          setPreviewItem(null);
          setPreviewData(null);
          setPreviewError('');
        }}
        onOpenLocal={handleOpenLocalPath}
        onOpenDrive={(url) => onOpenExternalUrl(url)}
        onCategorize={(it) => setMoveTargets([it])}
        onPull={(it) => handlePull([it.key], false, `Pulled "${it.fileName}" from Google Drive.`)}
        onPush={(it) => handlePush([it.key], null, `Pushed "${it.fileName}" to Google Drive.`)}
      />

      <MoveCategoryModal
        items={moveTargets}
        categories={scan.categories ?? []}
        busy={busy}
        driveConnected={driveConnected && Boolean(scan.driveFolderId)}
        onClose={() => setMoveTargets([])}
        onConfirm={async (targetRelDir, syncAfterMove) => {
          const itemKeys = moveTargets.map((i) => i.key);
          setBusy(true);
          try {
            const res = await onMoveToCategory(itemKeys, targetRelDir, '', syncAfterMove);
            if (res.needsConfirm && res.confirmReason === 'drive_collision' && res.conflicts?.length) {
              setConflictModal({
                sourceAction: 'move_category',
                itemKeys,
                targetRelDir,
                syncAfterMove,
                conflicts: res.conflicts,
              });
              return;
            }
            applyActionFeedback(res, `Moved ${itemKeys.length} asset(s) to "${targetRelDir}".`);
            setSelectedMap({});
          } finally {
            setBusy(false);
          }
        }}
      />

      <NewCategoryModal
        open={newCategoryOpen}
        busy={busy}
        onClose={() => setNewCategoryOpen(false)}
        onConfirm={async (relPath) => {
          setBusy(true);
          try {
            await onCreateCategory(relPath);
            setNotice(`Created category folder "${relPath}".`);
          } finally {
            setBusy(false);
          }
        }}
      />

      <OrganizeDraftsModal
        open={organizeOpen}
        draftsCount={totalDraftOrRootCount}
        categories={scan.categories ?? []}
        driveConnected={driveConnected && Boolean(scan.driveFolderId)}
        onClose={() => setOrganizeOpen(false)}
        onAnalyze={(hint) => onAnalyzeDrafts(hint)}
        onApply={async (items, syncAfterMove) => {
          setBusy(true);
          try {
            const res = await onApplyDraftOrganization(items, syncAfterMove);
            setNotice(res.message || `Organized ${res.movedCount} draft(s).`);
            if (res.warnings?.length) {
              setError(res.warnings.join(' · '));
            }
          } finally {
            setBusy(false);
          }
        }}
      />

      <OBSRenameModal
        item={renameTarget}
        busy={busy}
        titleLabel="Rename Asset"
        onClose={() => setRenameTarget(null)}
        onConfirm={async (key, newName) => {
          setBusy(true);
          try {
            const res = await onRenameItem(key, newName);
            applyActionFeedback(res, `Renamed asset to "${newName}" cleanly.`);
          } finally {
            setBusy(false);
          }
        }}
      />

      <OBSTrashModal
        item={trashSingle}
        items={trashBatch || undefined}
        busy={busy}
        onClose={() => {
          setTrashSingle(null);
          setTrashBatch(null);
        }}
        onConfirm={async (key, target) => {
          setBusy(true);
          try {
            const res = await onTrashItems([key], target);
            applyActionFeedback(res, 'Moved asset to Trash recoverably.');
            setSelectedMap({});
          } finally {
            setBusy(false);
          }
        }}
        onConfirmBatch={async (keys, target) => {
          setBusy(true);
          try {
            const res = await onTrashItems(keys, target);
            applyActionFeedback(res, `Moved ${keys.length} asset(s) to Trash recoverably.`);
            setSelectedMap({});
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
          if (cur.sourceAction === 'push_local') {
            await handlePush(cur.itemKeys ?? [], choices);
          } else if (cur.sourceAction === 'move_category' && cur.targetRelDir) {
            setBusy(true);
            try {
              const firstMode =
                Object.values(choices).find((v) => v && v !== 'skip') || 'skip';
              if (firstMode !== 'skip') {
                const res = await onMoveToCategory(
                  cur.itemKeys ?? [],
                  cur.targetRelDir,
                  firstMode,
                  Boolean(cur.syncAfterMove)
                );
                applyActionFeedback(
                  res,
                  `Moved asset(s) to "${cur.targetRelDir}" with ${firstMode}.`
                );
              }
              setSelectedMap({});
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
            await onSaveConfig(scan.localDir || '', cur.newFolderId, cur.newFolderName, migratePins);
            setExpandedOverrides({});
            setSelectedMap({});
            setNotice(
              migratePins
                ? `Switched Assets Drive folder to "${cur.newFolderName}" and migrated folder pins.`
                : `Switched Assets Drive folder to "${cur.newFolderName}" with fresh pins.`
            );
          } catch (e: any) {
            setError(e?.message || String(e));
          } finally {
            setBusy(false);
          }
        }}
      />
      </div>
    </div>
  );
}
