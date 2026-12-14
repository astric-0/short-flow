import { useMemo, useState } from 'react';
import {
  AlertTriangle,
  Archive,
  Boxes,
  ChevronDown,
  ChevronRight,
  Cloud,
  Download,
  ExternalLink,
  Eye,
  FolderOpen,
  FolderPlus,
  HardDrive,
  Link2,
  PackageCheck,
  Plus,
  RefreshCw,
  Search,
  Sparkles,
  Square,
  Terminal,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import { DriveFolderBrowser, type DriveBreadcrumb } from './DriveFolderBrowser';
import { FolderPinPill } from './FolderPinPill';
import {
  formatBytes,
  OBSConfirmPromptModal,
  OBSConflictModal,
  OBSTrashModal,
  type ConfirmPromptState,
  type ConflictModalState,
  type SyncItemLike,
} from './OBSModals';
import {
  LinkCustomDepModal,
  SkillInstallModal,
  SkillPreviewDrawer,
} from './SkillsModals';
import type {
  AgentActivityEvent,
  DriveItem,
  OBSConflictResolution,
  OBSFolderPin,
  OBSTrashTarget,
  SkillAnalyzeResult,
  SkillCustomDependency,
  SkillEntry,
  SkillExecuteInstallRequest,
  SkillExportResult,
  SkillInstallPlan,
  SkillInstallPlanRequest,
  SkillPreviewData,
  SkillSourceConfig,
  SkillsActionResult,
  SkillsScanState,
  TaskItem,
} from '../types';

interface SkillsSyncViewProps {
  scan: SkillsScanState;
  driveConnected: boolean;
  scanning?: boolean;
  tasks: TaskItem[];
  maintainerActivity?: AgentActivityEvent[];
  onSaveConfig: (
    driveFolderId: string,
    driveFolderName: string,
    includeEnv: boolean,
    autoManifest: boolean,
    sources: SkillSourceConfig[] | null
  ) => Promise<void>;
  onCreatePrivateDriveFolder: (folderName: string) => Promise<DriveItem>;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateDriveFolder: (parentId: string, name: string) => Promise<DriveItem>;
  onPickLocalPath: (mode: 'file' | 'dir', title: string, defaultDir: string) => Promise<string>;
  onPickSkillSourceDir: (sourceId: string, customLabel: string) => Promise<void>;
  onRemoveCustomSource: (sourceId: string) => Promise<void>;
  onRefreshScan: () => Promise<void>;
  onPushSkills: (
    skillKeys: string[],
    resolutions: Record<string, OBSConflictResolution> | null
  ) => Promise<SkillsActionResult>;
  onPullSkills: (confirmOverwrite: boolean, skillKeys: string[]) => Promise<SkillsActionResult>;
  onSetSkillPin: (
    skillKey: string,
    pin: OBSFolderPin,
    confirmCleanup: boolean
  ) => Promise<SkillsActionResult>;
  onTrashFiles: (fileKeys: string[], target: OBSTrashTarget) => Promise<SkillsActionResult>;
  onPreparePreview: (skillKey: string, relFilePath: string) => Promise<SkillPreviewData>;
  onExportSkillPack: (skillKey: string) => Promise<SkillExportResult>;
  onLinkCustomDep: (
    skillKey: string,
    name: string,
    localPath: string,
    restoreTarget: string,
    notes: string
  ) => Promise<void>;
  onUnlinkCustomDep: (skillKey: string, depId: string) => Promise<void>;
  onPushCustomDeps: (depIDs: string[]) => Promise<SkillsActionResult>;
  onPullCustomDep: (
    depId: string,
    restoreTarget: string,
    confirmOverwrite: boolean
  ) => Promise<SkillsActionResult>;
  onAnalyzeDependencies: (targetSkillKey: string) => Promise<SkillAnalyzeResult>;
  onPrepareInstallPlan: (req: SkillInstallPlanRequest) => Promise<SkillInstallPlan>;
  onExecuteInstallPlan: (req: SkillExecuteInstallRequest) => Promise<SkillsActionResult>;
  onCancelTask: (taskId: string) => Promise<void>;
  onOpenLocalPath: (target: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onJumpToSetup: () => void;
}

export function SkillsSyncView({
  scan,
  driveConnected,
  scanning,
  tasks,
  maintainerActivity = [],
  onSaveConfig,
  onCreatePrivateDriveFolder,
  onBrowseFolders,
  onCreateDriveFolder,
  onPickLocalPath,
  onPickSkillSourceDir,
  onRemoveCustomSource,
  onRefreshScan,
  onPushSkills,
  onPullSkills,
  onSetSkillPin,
  onTrashFiles,
  onPreparePreview,
  onExportSkillPack,
  onLinkCustomDep,
  onUnlinkCustomDep,
  onPushCustomDeps,
  onPullCustomDep,
  onAnalyzeDependencies,
  onPrepareInstallPlan,
  onExecuteInstallPlan,
  onCancelTask,
  onOpenLocalPath,
  onOpenExternalUrl,
  onJumpToSetup,
}: SkillsSyncViewProps) {
  const cfg = scan.config;
  const isMapped = Boolean(cfg?.driveFolderId);

  const [mappingOpenOverride, setMappingOpenOverride] = useState<boolean | null>(null);
  const mappingOpen = mappingOpenOverride ?? !isMapped;
  const [sourcesOpen, setSourcesOpen] = useState(false);

  const [pickerOpen, setPickerOpen] = useState(false);
  const [breadcrumbs, setBreadcrumbs] = useState<DriveBreadcrumb[]>([{ id: 'root', name: 'My Drive' }]);

  const [busyMsg, setBusyMsg] = useState('');
  const [statusMsg, setStatusMsg] = useState('');
  const [errMsg, setErrMsg] = useState('');

  const [search, setSearch] = useState('');
  const [filterStatus, setFilterStatus] = useState<'all' | 'out_of_sync' | 'missing_cli'>('all');
  const [filterSource, setFilterSource] = useState<string>('all');
  const [expandedSkills, setExpandedSkills] = useState<Record<string, boolean>>({});

  const [preview, setPreview] = useState<SkillPreviewData | null>(null);
  const [installSkill, setInstallSkill] = useState<SkillEntry | null>(null);
  const [linkDepSkill, setLinkDepSkill] = useState<SkillEntry | null>(null);

  const [confirmPrompt, setConfirmPrompt] = useState<ConfirmPromptState | null>(null);
  const [conflictModal, setConflictModal] = useState<ConflictModalState | null>(null);
  const [trashModal, setTrashModal] = useState<SyncItemLike | null>(null);
  const [pickerErr, setPickerErr] = useState('');

  const [customSourceName, setCustomSourceName] = useState('');

  const activeTask = useMemo(
    () => (tasks ?? []).find((t) => t.status === 'running' && t.stage === 'skills'),
    [tasks]
  );
  const isBusy = Boolean(busyMsg) || Boolean(activeTask);
  const latestActivity =
    maintainerActivity.length > 0 ? maintainerActivity[maintainerActivity.length - 1] : null;

  const filteredSkills = useMemo(() => {
    const q = search.trim().toLowerCase();
    return (scan.skills ?? []).filter((sk) => {
      if (filterSource !== 'all' && sk.sourceId !== filterSource) return false;
      if (filterStatus === 'out_of_sync' && sk.folderStatus !== 'out_of_sync') return false;
      if (filterStatus === 'missing_cli' && sk.missingCliCount === 0) return false;
      if (!q) return true;
      return (
        sk.skillName.toLowerCase().includes(q) ||
        (sk.description || '').toLowerCase().includes(q) ||
        (sk.sourceLabel || '').toLowerCase().includes(q) ||
        sk.cliDeps.some((d) => d.command.toLowerCase().includes(q))
      );
    });
  }, [scan.skills, search, filterSource, filterStatus]);

  const runAction = async <T,>(label: string, fn: () => Promise<T>): Promise<T | undefined> => {
    setBusyMsg(label);
    setErrMsg('');
    setStatusMsg('');
    try {
      return await fn();
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
      return undefined;
    } finally {
      setBusyMsg('');
    }
  };

  const handleQuickPrivateFolder = async () => {
    await runAction('Creating private ShortFlow-Skills-Backup folder...', async () => {
      const fld = await onCreatePrivateDriveFolder('ShortFlow-Skills-Backup');
      await onSaveConfig(fld.id, fld.name, cfg.includeEnv, cfg.autoManifest, null);
      setStatusMsg(`Mapped to private Drive folder "${fld.name}".`);
    });
  };

  const handleToggleConfigFlag = async (flag: 'includeEnv' | 'autoManifest', val: boolean) => {
    await runAction('Updating Skill Sync preferences...', async () => {
      await onSaveConfig(
        cfg.driveFolderId,
        cfg.driveFolderName,
        flag === 'includeEnv' ? val : cfg.includeEnv,
        flag === 'autoManifest' ? val : cfg.autoManifest,
        null
      );
    });
  };

  const handleToggleSource = async (sourceId: string, enabled: boolean) => {
    const updated = (cfg.sources ?? []).map((s) =>
      s.id === sourceId ? { ...s, enabled } : s
    );
    await runAction('Updating skill source...', async () => {
      await onSaveConfig(cfg.driveFolderId, cfg.driveFolderName, cfg.includeEnv, cfg.autoManifest, updated);
    });
  };

  const handlePush = async (skillKeys: string[]) => {
    const res = await runAction('Pushing skills to Drive...', () => onPushSkills(skillKeys, null));
    if (!res) return;
    if (res.conflicts && res.conflicts.length > 0) {
      setConflictModal({
        sourceAction: 'push_skills',
        itemKeys: skillKeys,
        conflicts: res.conflicts.map((c) => ({
          key: c.key,
          fileName: `${c.skillKey}/${c.relPath}`,
          localSizeBytes: c.localSizeBytes,
          driveSizeBytes: c.driveSizeBytes,
          driveFileId: c.driveFileId,
          reason: c.reason,
        })),
      });
      return;
    }
    if (res.message) setStatusMsg(res.message);
  };

  const handlePull = async (skillKeys: string[], confirmOverwrite = false) => {
    const res = await runAction('Pulling skills from Drive...', () =>
      onPullSkills(confirmOverwrite, skillKeys)
    );
    if (!res) return;
    if (res.needsConfirm && !confirmOverwrite) {
      setConfirmPrompt({
        title: 'Confirm Overwrite Local Skill Files',
        message: res.confirmReason || 'Overwrite modified local skill files with Drive versions?',
        confirmLabel: 'Move Old to Recycle Bin & Pull',
        onConfirm: async () => {
          setConfirmPrompt(null);
          await handlePull(skillKeys, true);
        },
      });
      return;
    }
    if (res.message) setStatusMsg(res.message);
  };

  const handlePinChange = async (sk: SkillEntry, pin: OBSFolderPin) => {
    const res = await runAction(`Setting ${sk.skillName} mode...`, () =>
      onSetSkillPin(sk.key, pin, false)
    );
    if (!res) return;
    if (res.needsConfirm) {
      setConfirmPrompt({
        title: `Confirm ${pin === 'drive_only' ? 'Drive Only' : 'Local Only'}`,
        message: res.confirmReason || 'Confirm cleanup of synced copies?',
        confirmLabel: 'Confirm & Clean Up',
        onConfirm: async () => {
          setConfirmPrompt(null);
          const done = await runAction(`Applying ${pin}...`, () =>
            onSetSkillPin(sk.key, pin, true)
          );
          if (done?.message) setStatusMsg(done.message);
        },
      });
      return;
    }
    if (res.message) setStatusMsg(res.message);
  };

  const handleAnalyze = async (targetKey: string) => {
    const res = await runAction(
      targetKey === 'unindexed'
        ? 'Running Maintainer AI dependency scan...'
        : `Analyzing ${targetKey} dependencies...`,
      () => onAnalyzeDependencies(targetKey)
    );
    if (res) {
      setStatusMsg(
        res.summary || `Analyzed ${res.analyzedCount} skill(s) via short-flow-skill-maintainer.`
      );
    }
  };

  const handleExport = async (sk: SkillEntry) => {
    const res = await runAction(`Exporting ${sk.skillName} pack...`, () =>
      onExportSkillPack(sk.key)
    );
    if (res?.outputPath) {
      setStatusMsg(`Exported portable pack (${res.fileCount} files) → ${res.outputPath}`);
    }
  };

  const handlePullDep = async (dep: SkillCustomDependency, confirm = false) => {
    const res = await runAction(`Restoring ${dep.name}...`, () =>
      onPullCustomDep(dep.id, dep.restoreTarget || dep.localPath, confirm)
    );
    if (!res) return;
    if (res.needsConfirm && !confirm) {
      setConfirmPrompt({
        title: 'Overwrite Custom Dependency',
        message: res.confirmReason || `Replace existing ${dep.restoreTarget || dep.localPath}?`,
        confirmLabel: 'Move to Recycle Bin & Restore',
        onConfirm: async () => {
          setConfirmPrompt(null);
          await handlePullDep(dep, true);
        },
      });
      return;
    }
    if (res.message) setStatusMsg(res.message);
  };

  const handleOpenPreview = async (sk: SkillEntry, relFilePath = '') => {
    const data = await runAction('Loading skill preview...', () =>
      onPreparePreview(sk.key, relFilePath)
    );
    if (data) setPreview(data);
  };

  return (
    <div className="sf-view-enter max-w-6xl mx-auto p-5 space-y-4 text-xs">
      {scanning && <div className="sf-net-bar" />}
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold flex items-center gap-2">
            <Boxes size={18} style={{ color: 'var(--accent)' }} />
            <span>Skills Sync &amp; AI Maintainer</span>
            <span
              className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${
                scan.driveScanned
                  ? 'bg-emerald-500/15 text-emerald-400'
                  : 'bg-amber-500/15 text-amber-400'
              }`}
            >
              {scan.driveScanned ? 'Live Local ↔ Drive' : 'Offline Local Scan'}
            </span>
          </h1>
          <p className="text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
            Sync custom AI agent skills (Antigravity, Claude, Gemini, Copilot, .agents) &amp; Brand Brain to private Drive, inspect dependencies, export packs, or AI-port across agents.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={isBusy || scanning}
            onClick={() => runAction('Scanning local & Drive skills...', onRefreshScan)}
            className="px-3 py-1.5 rounded-lg border flex items-center gap-1.5 hover:opacity-85 disabled:opacity-45"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <RefreshCw size={12} className={scanning ? 'animate-spin' : ''} />
            Rescan
          </button>

          <button
            type="button"
            disabled={!driveConnected || !isMapped || isBusy || (scan.pushLocalCount ?? 0) === 0}
            onClick={() => handlePush([])}
            className="px-3 py-1.5 rounded-lg border flex items-center gap-1.5 hover:opacity-85 disabled:opacity-45"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            title="Upload local/modified skill files and custom dependencies to Drive"
          >
            <Upload size={12} /> ↑ Push ({scan.pushLocalCount ?? 0})
          </button>

          <button
            type="button"
            disabled={!driveConnected || !isMapped || isBusy || (scan.pullDriveCount ?? 0) === 0}
            onClick={() => handlePull([], false)}
            className="px-3 py-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 text-sky-300 flex items-center gap-1.5 hover:opacity-85 disabled:opacity-45"
            title="Download Drive updates to local agent directories"
          >
            <Download size={12} /> ↓ Pull ({scan.pullDriveCount ?? 0})
          </button>

          <button
            type="button"
            disabled={isBusy}
            onClick={() => handleAnalyze('unindexed')}
            className="px-3 py-1.5 rounded-lg text-white font-semibold flex items-center gap-1.5 hover:opacity-90 disabled:opacity-45"
            style={{ background: 'var(--accent)' }}
            title="Run bundled short-flow-skill-maintainer skill on unanalyzed skills"
          >
            <Sparkles size={12} /> AI Analyze Unindexed
          </button>
        </div>
      </div>

      {/* Private Drive Warning if nested in shared ShortFlow root */}
      {scan.driveRootWarning && (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 flex items-start justify-between gap-3 text-[11px] text-amber-300">
          <div className="flex items-start gap-2">
            <AlertTriangle size={15} className="shrink-0 mt-0.5" />
            <span>{scan.driveRootWarning}</span>
          </div>
          {driveConnected && (
            <button
              type="button"
              onClick={handleQuickPrivateFolder}
              className="shrink-0 px-2.5 py-1 rounded bg-amber-500 text-black font-semibold hover:opacity-90"
            >
              Switch to Private Root
            </button>
          )}
        </div>
      )}

      {/* Collapsible Private Drive Mapping Card */}
      <div
        className="rounded-2xl border overflow-hidden"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          role="button"
          tabIndex={0}
          onClick={() => setMappingOpenOverride(!mappingOpen)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              setMappingOpenOverride(!mappingOpen);
            }
          }}
          className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 cursor-pointer select-none hover:opacity-95"
          style={{
            background: mappingOpen ? 'var(--bg-sidebar)' : 'transparent',
            borderBottom: mappingOpen ? '1px solid var(--border-main)' : 'none',
          }}
        >
          <div className="flex items-center gap-2 text-[11px] min-w-0">
            {mappingOpen ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            <span className="font-semibold">Private Skills Backup Drive Mapping</span>
            {isMapped ? (
              <span className="truncate" style={{ color: 'var(--text-muted)' }}>
                → <strong>{cfg.driveFolderName || cfg.driveFolderId}</strong> ·{' '}
                {scan.sources.filter((s) => s.enabled).length} active source(s)
              </span>
            ) : (
              <span className="text-amber-400">Choose a private Google Drive backup folder</span>
            )}
          </div>
          <div className="flex items-center gap-2 text-[11px]" style={{ color: 'var(--text-muted)' }}>
            <span>{scan.syncedCount} synced</span>
            {scan.outOfSyncCount > 0 && (
              <span className="text-amber-400 font-semibold">{scan.outOfSyncCount} pending</span>
            )}
          </div>
        </div>

        {mappingOpen && (
          <div className="p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-2">
                <Cloud size={14} style={{ color: 'var(--accent)' }} />
                <span>
                  Drive Folder:{' '}
                  <strong>{cfg.driveFolderName || cfg.driveFolderId || 'Not configured'}</strong>
                </span>
                {scan.driveFolderUrl && (
                  <button
                    type="button"
                    onClick={() => onOpenExternalUrl(scan.driveFolderUrl!)}
                    className="p-1 rounded border hover:opacity-80"
                    style={{ borderColor: 'var(--border-main)' }}
                    title="Open in Google Drive"
                  >
                    <ExternalLink size={11} />
                  </button>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2">
                {driveConnected ? (
                  <>
                    <button
                      type="button"
                      onClick={handleQuickPrivateFolder}
                      className="px-2.5 py-1 rounded-lg border flex items-center gap-1 hover:opacity-85"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      <FolderPlus size={12} /> Use Private "ShortFlow-Skills-Backup"
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setBreadcrumbs([{ id: 'root', name: 'My Drive' }]);
                        setPickerOpen(true);
                      }}
                      className="px-2.5 py-1 rounded-lg border hover:opacity-85"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      Browse Drive Folders…
                    </button>
                  </>
                ) : (
                  <button
                    type="button"
                    onClick={onJumpToSetup}
                    className="px-2.5 py-1 rounded-lg bg-amber-500 text-black font-semibold"
                  >
                    Connect Google Drive in Setup
                  </button>
                )}
              </div>
            </div>

            <div className="flex flex-wrap gap-4 pt-1 text-[11px]">
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={Boolean(cfg.includeEnv)}
                  onChange={(e) => handleToggleConfigFlag('includeEnv', e.target.checked)}
                />
                <span>
                  Include <code>.env*</code> &amp; <code>local.md</code> (Private backup only — still skips <code>.venv</code>/<code>node_modules</code>)
                </span>
              </label>

              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={Boolean(cfg.autoManifest)}
                  onChange={(e) => handleToggleConfigFlag('autoManifest', e.target.checked)}
                />
                <span>
                  Keep <code>skills-manifest.json</code> &amp; <code>AGENTS.md</code> catalog on Drive
                </span>
              </label>
            </div>
          </div>
        )}
      </div>

      {/* Multi-Agent Sources & Brand Brain Config Card */}
      <div
        className="rounded-2xl border overflow-hidden"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          role="button"
          tabIndex={0}
          onClick={() => setSourcesOpen(!sourcesOpen)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              setSourcesOpen(!sourcesOpen);
            }
          }}
          className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 cursor-pointer select-none hover:opacity-95"
          style={{
            background: sourcesOpen ? 'var(--bg-sidebar)' : 'transparent',
            borderBottom: sourcesOpen ? '1px solid var(--border-main)' : 'none',
          }}
        >
          <div className="flex items-center gap-2 text-[11px]">
            {sourcesOpen ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            <span className="font-semibold">Agent Skill Sources &amp; Brand Brain</span>
            <span style={{ color: 'var(--text-muted)' }}>
              ({scan.sources.filter((s) => s.enabled).length} of {scan.sources.length} enabled)
            </span>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {scan.sources.map((s) => (
              <span
                key={s.id}
                className="text-[10px] px-1.5 py-0.5 rounded border"
                style={{
                  borderColor: s.enabled ? 'var(--accent)' : 'var(--border-main)',
                  background: s.enabled ? 'var(--accent-soft)' : 'transparent',
                  color: s.enabled ? 'var(--accent)' : 'var(--text-muted)',
                  opacity: s.enabled ? 1 : 0.65,
                }}
              >
                {s.label}: {s.skillCount}
              </span>
            ))}
          </div>
        </div>

        {sourcesOpen && (
          <div className="p-4 space-y-3">
            <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
              {scan.sources.map((s) => (
                <div
                  key={s.id}
                  className="rounded-xl border p-2.5 flex items-start justify-between gap-2"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <div className="min-w-0 flex-1 space-y-1">
                    <label className="flex items-center gap-2 font-medium cursor-pointer">
                      <input
                        type="checkbox"
                        checked={s.enabled}
                        onChange={(e) => handleToggleSource(s.id, e.target.checked)}
                      />
                      <span className="truncate">{s.label}</span>
                      <span
                        className="text-[10px] px-1.5 py-0.5 rounded"
                        style={{ background: 'var(--bg-card)', color: 'var(--text-muted)' }}
                      >
                        {s.agentType}
                      </span>
                    </label>
                    <div
                      className="text-[10px] font-mono truncate"
                      style={{ color: s.localExists ? 'var(--text-muted)' : '#fbbf24' }}
                      title={s.localDir}
                    >
                      {s.localDir || 'No local path set'} {!s.localExists && s.localDir ? '(not created yet)' : ''}
                    </div>
                  </div>
                  <div className="flex items-center gap-1 shrink-0">
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() =>
                        runAction(`Updating ${s.label} folder...`, () =>
                          onPickSkillSourceDir(s.id, s.label)
                        )
                      }
                      className="px-2 py-1 rounded border text-[10px] hover:opacity-80 disabled:opacity-45"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                    >
                      Folder…
                    </button>
                    {s.localExists && (
                      <button
                        type="button"
                        onClick={() => onOpenLocalPath(s.localDir)}
                        className="p-1 rounded border hover:opacity-80"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                        title="Open in Explorer"
                      >
                        <FolderOpen size={11} />
                      </button>
                    )}
                    {!s.builtIn && (
                      <button
                        type="button"
                        onClick={() =>
                          runAction(`Removing source ${s.label}...`, () => onRemoveCustomSource(s.id))
                        }
                        className="px-2 py-1 rounded border text-[10px] text-rose-300 border-rose-500/40"
                        title="Remove custom source from list (keeps disk files)"
                      >
                        Unlink
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>

            <div className="flex flex-wrap items-center gap-2 pt-1">
              <input
                type="text"
                value={customSourceName}
                onChange={(e) => setCustomSourceName(e.target.value)}
                placeholder="Custom agent / folder label (e.g. Skill-Kit, Cursor, Repo .github/skills)"
                className="flex-1 min-w-[240px] px-2.5 py-1.5 rounded-lg border text-[11px]"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <button
                type="button"
                disabled={isBusy}
                onClick={async () => {
                  const res = await runAction('Adding custom skills folder...', () =>
                    onPickSkillSourceDir('__new__', customSourceName.trim())
                  );
                  if (res !== undefined) {
                    setCustomSourceName('');
                  }
                }}
                className="px-3 py-1.5 rounded-lg border flex items-center gap-1 hover:opacity-85 disabled:opacity-45"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                <Plus size={12} /> Add Custom Skills Folder…
              </button>
            </div>
          </div>
        )}
      </div>

      {/* Live Progress / Error / Status Banners */}
      {activeTask && (
        <div
          className="rounded-xl border p-2.5 flex items-center justify-between gap-2"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
        >
          <div className="min-w-0">
            <div className="font-medium truncate">{activeTask.title}</div>
            <div className="text-[10px] truncate" style={{ color: 'var(--text-muted)' }}>
              {latestActivity?.detail || activeTask.detail}
            </div>
          </div>
          <button
            type="button"
            onClick={() => onCancelTask(activeTask.id)}
            className="px-2 py-1 rounded bg-rose-600 text-white text-[10px] flex items-center gap-1 shrink-0"
          >
            <Square size={9} /> Cancel
          </button>
        </div>
      )}

      {(busyMsg || statusMsg || errMsg || scan.scanError) && (
        <div className="space-y-1.5">
          {busyMsg && (
            <div
              className="rounded-xl border px-3 py-2 flex items-center gap-2"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
            >
              <RefreshCw size={12} className="animate-spin" style={{ color: 'var(--accent)' }} />
              <span>{busyMsg}</span>
            </div>
          )}
          {statusMsg && (
            <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-emerald-300">
              {statusMsg}
            </div>
          )}
          {(errMsg || scan.scanError) && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-rose-300">
              {errMsg || scan.scanError}
            </div>
          )}
        </div>
      )}

      {/* Search & Filters */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="relative flex-1 min-w-[200px] max-w-md">
          <Search
            size={13}
            className="absolute left-2.5 top-1/2 -translate-y-1/2"
            style={{ color: 'var(--text-muted)' }}
          />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Filter skills, CLI deps, or descriptions..."
            className="w-full pl-8 pr-3 py-1.5 rounded-lg border text-xs"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          />
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <select
            value={filterSource}
            onChange={(e) => setFilterSource(e.target.value)}
            className="px-2.5 py-1.5 rounded-lg border text-[11px]"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <option value="all">All Sources ({scan.totalSkillsCount})</option>
            {scan.sources.map((s) => (
              <option key={s.id} value={s.id}>
                {s.label} ({s.skillCount})
              </option>
            ))}
          </select>

          {(['all', 'out_of_sync', 'missing_cli'] as const).map((f) => {
            const active = filterStatus === f;
            const lbl =
              f === 'all'
                ? 'All'
                : f === 'out_of_sync'
                  ? `Out of Sync (${scan.outOfSyncCount})`
                  : `Missing CLI (${scan.missingCliSkillsCount})`;
            return (
              <button
                key={f}
                type="button"
                onClick={() => setFilterStatus(f)}
                className="px-2.5 py-1 rounded-lg border text-[11px]"
                style={{
                  background: active ? 'var(--accent-soft)' : 'var(--bg-card)',
                  borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                  color: active ? 'var(--accent)' : 'var(--text-main)',
                }}
              >
                {lbl}
              </button>
            );
          })}
        </div>
      </div>

      {/* Skills Accordion List */}
      <div className="space-y-2">
        {filteredSkills.length === 0 ? (
          <div
            className="rounded-2xl border p-8 text-center"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
          >
            No skills match your active sources or filter. Enable agent folders above or click Rescan.
          </div>
        ) : (
          filteredSkills.map((sk) => {
            const expanded = Boolean(expandedSkills[sk.key]);
            const canPush = sk.localOnlyCount + sk.modifiedCount + sk.conflictCount > 0;
            const canPull =
              Boolean(sk.localDir) &&
              sk.driveOnlyCount + sk.modifiedCount + sk.conflictCount > 0;

            return (
              <div
                key={sk.key}
                className="rounded-2xl border overflow-hidden"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                {/* Skill Row Header */}
                <div className="px-4 py-3 flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-start gap-2.5 min-w-0 flex-1">
                    <button
                      type="button"
                      onClick={() =>
                        setExpandedSkills((prev) => ({ ...prev, [sk.key]: !expanded }))
                      }
                      className="p-0.5 rounded hover:opacity-75 mt-0.5"
                    >
                      {expanded ? <ChevronDown size={15} /> : <ChevronRight size={15} />}
                    </button>

                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-semibold text-[13px]">{sk.skillName}</span>
                        <span
                          className="text-[10px] px-1.5 py-0.5 rounded border"
                          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
                        >
                          {sk.sourceLabel || sk.sourceId}
                        </span>
                        {sk.folderStatus === 'synced' && (
                          <span className="text-[10px] px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300">
                            Synced ({sk.syncedCount})
                          </span>
                        )}
                        {sk.folderStatus === 'out_of_sync' && (
                          <span className="text-[10px] px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 font-medium">
                            {sk.outOfSyncCount} pending
                          </span>
                        )}
                        {sk.cliDeps.map((d, idx) => (
                          <span
                            key={`${d.command}-${idx}`}
                            title={d.installed ? `Installed: ${d.resolvedPath}` : d.installHint || 'Not found on PATH'}
                            className={`text-[10px] px-1.5 py-0.5 rounded border inline-flex items-center gap-1 ${
                              d.installed
                                ? 'border-emerald-500/35 bg-emerald-500/10 text-emerald-300'
                                : 'border-amber-500/40 bg-amber-500/10 text-amber-300'
                            }`}
                          >
                            <Terminal size={9} />
                            {d.command}
                            {d.installed ? ' ✓' : ' !'}
                          </span>
                        ))}
                        {(sk.customDeps?.length ?? 0) > 0 && (
                          <span className="text-[10px] px-1.5 py-0.5 rounded border border-sky-500/40 bg-sky-500/10 text-sky-300 inline-flex items-center gap-1">
                            <Link2 size={9} />
                            {sk.customDeps!.length} custom dep(s)
                          </span>
                        )}
                      </div>

                      {(sk.summary || sk.description) && (
                        <div
                          className="text-[11px] mt-0.5 line-clamp-1"
                          style={{ color: 'var(--text-muted)' }}
                        >
                          {sk.summary || sk.description}
                        </div>
                      )}
                    </div>
                  </div>

                  {/* Actions */}
                  <div className="flex flex-wrap items-center gap-1.5 shrink-0">
                    <FolderPinPill
                      effectivePin={sk.pin}
                      disabled={isBusy}
                      onChange={(pin) => handlePinChange(sk, pin)}
                    />

                    <button
                      type="button"
                      onClick={() => handleOpenPreview(sk)}
                      className="px-2 py-1 rounded-lg border flex items-center gap-1 hover:opacity-85"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                      title="Preview SKILL.md, files & dependencies"
                    >
                      <Eye size={11} /> Preview
                    </button>

                    {sk.agentType !== 'brand' && (
                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => handleAnalyze(sk.key)}
                        className="px-2 py-1 rounded-lg border flex items-center gap-1 hover:opacity-85 disabled:opacity-45"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                        title="Run Maintainer AI to inspect CLI & custom dependencies"
                      >
                        <Sparkles size={11} /> AI Deps
                      </button>
                    )}

                    {driveConnected && isMapped && canPush && sk.pin !== 'local_only' && (
                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => handlePush([sk.key])}
                        className="px-2 py-1 rounded-lg border flex items-center gap-1 text-emerald-300 border-emerald-500/40 hover:opacity-85 disabled:opacity-45"
                      >
                        <Upload size={11} /> Push
                      </button>
                    )}

                    {driveConnected && isMapped && canPull && sk.pin !== 'drive_only' && (
                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => handlePull([sk.key], false)}
                        className="px-2 py-1 rounded-lg border flex items-center gap-1 text-sky-300 border-sky-500/40 hover:opacity-85 disabled:opacity-45"
                      >
                        <Download size={11} /> Pull
                      </button>
                    )}

                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() => handleExport(sk)}
                      className="px-2 py-1 rounded-lg border flex items-center gap-1 hover:opacity-85 disabled:opacity-45"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                      title="Export portable .zip Skill Pack (files + custom deps + manifest)"
                    >
                      <Archive size={11} /> Export
                    </button>

                    {sk.agentType !== 'brand' && (
                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => setInstallSkill(sk)}
                        className="px-2.5 py-1 rounded-lg text-white font-semibold flex items-center gap-1 hover:opacity-90 disabled:opacity-45"
                        style={{ background: 'var(--accent)' }}
                        title="Install onto this system or port to another AI agent via Maintainer AI"
                      >
                        <PackageCheck size={11} /> Install…
                      </button>
                    )}
                  </div>
                </div>

                {/* Expanded Files & Dependencies Detail */}
                {expanded && (
                  <div
                    className="border-t px-4 py-3 space-y-3"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                      <div className="flex flex-wrap items-center gap-2" style={{ color: 'var(--text-muted)' }}>
                        {sk.localDir && (
                          sk.localExists ? (
                            <button
                              type="button"
                              onClick={() => onOpenLocalPath(sk.localDir!)}
                              className="flex items-center gap-1 hover:underline"
                            >
                              <HardDrive size={11} /> {sk.localDir}
                            </button>
                          ) : (
                            <span className="flex items-center gap-1 opacity-70">
                              <HardDrive size={11} /> {sk.localDir} (not on disk yet)
                            </span>
                          )
                        )}
                        {sk.pin !== 'local_only' && sk.driveUrl && (
                          <button
                            type="button"
                            onClick={() => onOpenExternalUrl(sk.driveUrl!)}
                            className="flex items-center gap-1 hover:underline"
                          >
                            <Cloud size={11} /> Open Drive Folder
                          </button>
                        )}
                      </div>

                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => setLinkDepSkill(sk)}
                        className="px-2 py-1 rounded border flex items-center gap-1 hover:opacity-85 disabled:opacity-45"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                      >
                        <Link2 size={11} /> Link Custom Dependency…
                      </button>
                    </div>

                    {/* Linked Custom Deps inside Skill */}
                    {(sk.customDeps?.length ?? 0) > 0 && (
                      <div className="space-y-1">
                        <div className="text-[10px] font-semibold uppercase tracking-wide" style={{ color: 'var(--text-muted)' }}>
                          Linked Custom Dependencies
                        </div>
                        <div className="space-y-1">
                          {sk.customDeps!.map((cd) => (
                            <div
                              key={cd.id}
                              className="flex flex-wrap items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg border text-[11px]"
                              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                            >
                              <div className="min-w-0">
                                <span className="font-medium">{cd.name}</span>{' '}
                                <span className="font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                                  {cd.localPath || cd.restoreTarget}
                                </span>
                                {cd.notes && (
                                  <span className="ml-2 text-[10px]" style={{ color: 'var(--text-muted)' }}>
                                    — {cd.notes}
                                  </span>
                                )}
                              </div>
                              <div className="flex items-center gap-1.5">
                                <span className="text-[10px] opacity-80">{cd.status}</span>
                                {driveConnected && isMapped && cd.localExists && (
                                  <button
                                    type="button"
                                    disabled={isBusy}
                                    onClick={() =>
                                      runAction(`Backing up ${cd.name}...`, () => onPushCustomDeps([cd.id]))
                                    }
                                    className="px-1.5 py-0.5 rounded border text-[10px] disabled:opacity-45"
                                    style={{ borderColor: 'var(--border-main)' }}
                                  >
                                    Backup
                                  </button>
                                )}
                                {driveConnected && isMapped && cd.driveExists && (
                                  <button
                                    type="button"
                                    disabled={isBusy}
                                    onClick={() => handlePullDep(cd)}
                                    className="px-1.5 py-0.5 rounded border text-[10px] disabled:opacity-45"
                                    style={{ borderColor: 'var(--border-main)' }}
                                  >
                                    Restore
                                  </button>
                                )}
                                <button
                                  type="button"
                                  disabled={isBusy}
                                  onClick={() =>
                                    runAction(`Unlinking ${cd.name}...`, () => onUnlinkCustomDep(sk.key, cd.id))
                                  }
                                  className="px-1.5 py-0.5 rounded border text-[10px] text-rose-300 border-rose-500/40 disabled:opacity-45"
                                >
                                  Unlink
                                </button>
                              </div>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}

                    {/* Skill Files */}
                    <div className="space-y-1">
                      <div className="text-[10px] font-semibold uppercase tracking-wide" style={{ color: 'var(--text-muted)' }}>
                        Files ({sk.files.length})
                      </div>
                      <div className="divide-y rounded-xl border overflow-hidden" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}>
                        {sk.files.map((f) => (
                          <div
                            key={f.key}
                            className="px-3 py-1.5 flex items-center justify-between gap-2 text-[11px]"
                          >
                            <div className="min-w-0 flex items-center gap-2">
                              <span className="font-mono truncate">{f.relPath}</span>
                              <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                                {formatBytes(f.sizeBytes)}
                              </span>
                            </div>
                            <div className="flex items-center gap-2 shrink-0">
                              <span
                                className={`text-[10px] px-1.5 py-0.5 rounded ${
                                  f.status === 'synced'
                                    ? 'bg-emerald-500/15 text-emerald-300'
                                    : f.status === 'local_only'
                                      ? 'bg-amber-500/15 text-amber-300'
                                      : f.status === 'drive_only'
                                        ? 'bg-sky-500/15 text-sky-300'
                                        : 'bg-rose-500/15 text-rose-300'
                                }`}
                              >
                                {f.status}
                              </span>
                              <button
                                type="button"
                                onClick={() => handleOpenPreview(sk, f.relPath)}
                                className="p-1 rounded hover:opacity-75"
                                title="Preview file"
                              >
                                <Eye size={12} />
                              </button>
                              {(f.localExists || (f.driveExists && driveConnected)) && (
                                <button
                                  type="button"
                                  onClick={() =>
                                    setTrashModal({
                                      key: f.key,
                                      fileName: f.relPath,
                                      localExists: f.localExists,
                                      driveExists: f.driveExists,
                                      sizeBytes: f.sizeBytes,
                                    })
                                  }
                                  className="p-1 rounded text-rose-300 hover:opacity-75"
                                  title="Move to Trash"
                                >
                                  <Trash2 size={12} />
                                </button>
                              )}
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>

      {/* Custom Dependencies Backup Panel */}
      {(scan.customDeps?.length ?? 0) > 0 && (
        <div
          className="rounded-2xl border p-4 space-y-2.5"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="font-semibold text-[13px] flex items-center gap-1.5">
                <Link2 size={14} style={{ color: 'var(--accent)' }} />
                <span>Custom Script &amp; Folder Dependencies (_custom-deps/)</span>
              </div>
              <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                External commands and helper folders linked to your skills (e.g. C:\Commands scripts).
              </div>
            </div>
            {driveConnected && isMapped && (
              <button
                type="button"
                disabled={isBusy}
                onClick={() =>
                  runAction('Backing up all custom dependencies...', () => onPushCustomDeps([]))
                }
                className="px-3 py-1.5 rounded-lg border flex items-center gap-1.5 hover:opacity-85 disabled:opacity-45"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                <Upload size={12} /> Backup All Custom Deps
              </button>
            )}
          </div>

          <div className="space-y-1.5">
            {scan.customDeps.map((cd) => (
              <div
                key={cd.id}
                className="rounded-xl border px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-[11px]"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-2 font-medium">
                    <span>{cd.name}</span>
                    <span className="text-[10px] opacity-75">({cd.kind})</span>
                    <span
                      className={`text-[10px] px-1.5 py-0.5 rounded ${
                        cd.status === 'synced'
                          ? 'bg-emerald-500/15 text-emerald-300'
                          : 'bg-amber-500/15 text-amber-300'
                      }`}
                    >
                      {cd.status}
                    </span>
                  </div>
                  <div className="text-[10px] font-mono truncate" style={{ color: 'var(--text-muted)' }}>
                    Local: {cd.localPath || cd.restoreTarget || '—'}
                    {cd.skillKeys && cd.skillKeys.length > 0 && (
                      <> · Linked: {cd.skillKeys.join(', ')}</>
                    )}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  {cd.localExists && (
                    <button
                      type="button"
                      onClick={() => onOpenLocalPath(cd.localPath)}
                      className="p-1 rounded border hover:opacity-80"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                    >
                      <FolderOpen size={11} />
                    </button>
                  )}
                  {driveConnected && isMapped && cd.localExists && (
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() =>
                        runAction(`Backing up ${cd.name}...`, () => onPushCustomDeps([cd.id]))
                      }
                      className="px-2 py-1 rounded border text-[10px] hover:opacity-85 disabled:opacity-45"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                    >
                      Push
                    </button>
                  )}
                  {driveConnected && isMapped && cd.driveExists && (
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() => handlePullDep(cd)}
                      className="px-2 py-1 rounded border text-[10px] hover:opacity-85 disabled:opacity-45"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                    >
                      Restore to PC
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Drive Folder Browser Modal */}
      {pickerOpen && (
        <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
          <div
            className="sf-modal-enter w-full max-w-xl rounded-2xl border shadow-2xl overflow-hidden flex flex-col"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div
              className="flex items-center justify-between px-4 py-3 border-b"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-sm font-semibold">Select Private Drive Folder for Skills Backup</span>
              <button
                type="button"
                onClick={() => setPickerOpen(false)}
                className="p-1 rounded hover:opacity-75"
              >
                <X size={15} />
              </button>
            </div>

            <div className="p-4 space-y-3 text-xs">
              {pickerErr && (
                <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2 text-[11px] text-rose-300">
                  {pickerErr}
                </div>
              )}

              <DriveFolderBrowser
                breadcrumbs={breadcrumbs}
                onBreadcrumbsChange={setBreadcrumbs}
                onBrowseFolders={onBrowseFolders}
                onCreateFolder={onCreateDriveFolder}
                active={pickerOpen}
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
                  onClick={() => setPickerOpen(false)}
                  className="px-3 py-1.5 rounded-lg border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  Cancel
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    const cur = breadcrumbs[breadcrumbs.length - 1];
                    const fullLabel = breadcrumbs.map((b) => b.name).join(' / ');
                    setPickerOpen(false);
                    await runAction('Saving Skills backup Drive folder...', async () => {
                      await onSaveConfig(cur.id, fullLabel, cfg.includeEnv, cfg.autoManifest, null);
                      setStatusMsg(`Skills backup mapped to "${fullLabel}".`);
                    });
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

      {/* Skill Preview Drawer */}
      <SkillPreviewDrawer
        preview={preview}
        skill={scan.skills.find((s) => s.key === preview?.skillKey)}
        onClose={() => setPreview(null)}
        onSelectFile={(skKey, rel) =>
          runAction('Loading file preview...', () => onPreparePreview(skKey, rel)).then(
            (d) => d && setPreview(d)
          )
        }
        onOpenLocalPath={onOpenLocalPath}
        onOpenExternalUrl={onOpenExternalUrl}
      />

      {/* Cross-Agent AI Install / Port Modal */}
      <SkillInstallModal
        skill={installSkill}
        sources={scan.sources}
        maintainerActivity={maintainerActivity}
        onClose={() => setInstallSkill(null)}
        onPreparePlan={onPrepareInstallPlan}
        onExecutePlan={async (req) => {
          const res = await onExecuteInstallPlan(req);
          if (res?.message) setStatusMsg(res.message);
          return res;
        }}
        onBrowseDir={(title, defDir) => onPickLocalPath('dir', title, defDir)}
      />

      {/* Link Custom Dependency Modal */}
      <LinkCustomDepModal
        skill={linkDepSkill}
        onClose={() => setLinkDepSkill(null)}
        onPickPath={onPickLocalPath}
        onLink={async (skKey, name, lp, rt, notes) => {
          await onLinkCustomDep(skKey, name, lp, rt, notes);
          setStatusMsg(`Linked custom dependency "${name || lp}" to ${skKey}.`);
        }}
      />

      {/* Shared Confirm / Conflict / Trash Modals */}
      {confirmPrompt && (
        <OBSConfirmPromptModal
          prompt={confirmPrompt}
          busy={isBusy}
          onClose={() => setConfirmPrompt(null)}
        />
      )}

      {conflictModal && (
        <OBSConflictModal
          modal={conflictModal}
          busy={isBusy}
          onClose={() => setConflictModal(null)}
          onResolve={async (resolutions) => {
            const keys = conflictModal.itemKeys ?? [];
            setConflictModal(null);
            const res = await runAction('Applying conflict resolutions...', () =>
              onPushSkills(keys, resolutions)
            );
            if (res?.message) setStatusMsg(res.message);
          }}
        />
      )}

      {trashModal && (
        <OBSTrashModal
          item={trashModal}
          busy={isBusy}
          onClose={() => setTrashModal(null)}
          onConfirm={async (key, target) => {
            setTrashModal(null);
            const res = await runAction('Moving file to Trash...', () => onTrashFiles([key], target));
            if (res?.message) setStatusMsg(res.message);
          }}
        />
      )}
    </div>
  );
}
