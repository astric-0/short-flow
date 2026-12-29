import { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  FolderOpen,
  Plus,
  RefreshCw,
  Save,
  Sparkles,
  Square,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../api';
import { formatBytes } from './OBSModals';
import { WhisperSettingsCard } from './WhisperSettingsCard';
import type {
  AgentActivityEvent,
  AgentStatus,
  BrandBrainState,
  BrandProfile,
  CacheClearResult,
  Settings,
  SkillStatus,
  TaskItem,
  ThemeMode,
  UpdateInfo,
} from '../types';

interface SettingsModalProps {
  open: boolean;
  version?: string;
  update?: UpdateInfo;
  checkingUpdate?: boolean;
  settings: Settings;
  cacheBytes: number;
  agents: AgentStatus[];
  skill: SkillStatus;
  brandBrain?: BrandBrainState;
  tasks: TaskItem[];
  auditActivity: AgentActivityEvent[];
  onClose: () => void;
  onSaveSettings: (next: Settings) => Promise<void>;
  onPickCacheDir: () => Promise<void>;
  onOpenCacheDir: () => Promise<void>;
  onClearCache?: (scope: 'uploaded_and_previews' | 'all') => Promise<CacheClearResult>;
  onPickExtraContextDir: () => Promise<void>;
  onRemoveExtraContextDir: (dir: string) => Promise<void>;
  onReloadAgents: () => Promise<void>;
  onOpenAgentsFile: () => Promise<void>;
  onOpenLogsDir: () => Promise<void>;
  onOpenSkillDir: () => Promise<void>;
  onInstallSkill: () => Promise<void>;
  onSaveBrandProfile: (profile: BrandProfile, rawOverride: string) => Promise<void>;
  onSaveRawMarkdown: (markdown: string) => Promise<void>;
  onRunChannelAudit: (channelHint: string, effortOverride: string) => Promise<void>;
  onCancelTask: (taskId: string) => void;
  onCheckUpdates?: () => Promise<void>;
  onOpenUpdateModal?: () => void;
}

const DEFAULT_PROFILE: BrandProfile = {
  nicheAndAudience: '',
  titleTargetChars: 60,
  includeShortsTag: true,
  winningExamples: [],
  avoidAndCta: '',
  analyticsNotes: '',
};

function splitLines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);
}

export function SettingsModal({
  open,
  version,
  update,
  checkingUpdate,
  settings,
  cacheBytes,
  agents,
  skill,
  brandBrain,
  tasks,
  auditActivity,
  onClose,
  onSaveSettings,
  onPickCacheDir,
  onOpenCacheDir,
  onClearCache,
  onPickExtraContextDir,
  onRemoveExtraContextDir,
  onReloadAgents,
  onOpenAgentsFile,
  onOpenLogsDir,
  onOpenSkillDir,
  onInstallSkill,
  onSaveBrandProfile,
  onSaveRawMarkdown,
  onRunChannelAudit,
  onCancelTask,
  onCheckUpdates,
  onOpenUpdateModal,
}: SettingsModalProps) {
  const [tab, setTab] = useState<'general' | 'channel'>('general');
  const [draft, setDraft] = useState<Settings>(settings);

  const [profile, setProfile] = useState<BrandProfile>(brandBrain?.profile ?? DEFAULT_PROFILE);
  const [winningText, setWinningText] = useState('');
  const [rawOpen, setRawOpen] = useState(false);
  const [rawEdited, setRawEdited] = useState(false);
  const [rawMD, setRawMD] = useState(brandBrain?.rawMarkdown ?? '');
  const [channelHint, setChannelHint] = useState('');

  const [saving, setSaving] = useState(false);
  const [clearingCache, setClearingCache] = useState(false);
  const [cacheMenuOpen, setCacheMenuOpen] = useState(false);
  const [auditing, setAuditing] = useState(false);
  const [msg, setMsg] = useState('');
  const [errMsg, setErrMsg] = useState('');

  useEffect(() => {
    if (open) {
      setDraft(settings);
      setMsg('');
      setErrMsg('');
    }
  }, [open]);

  useEffect(() => {
    if (!open) return;
    setDraft((prev) => ({
      ...prev,
      cacheDir: settings.cacheDir,
      extraContextDirs: settings.extraContextDirs,
    }));
  }, [open, settings.cacheDir, settings.extraContextDirs]);

  useEffect(() => {
    const p = brandBrain?.profile ?? DEFAULT_PROFILE;
    setProfile(p);
    setWinningText((p.winningExamples ?? []).join('\n'));
    setRawMD(brandBrain?.rawMarkdown ?? '');
    setRawEdited(false);
  }, [brandBrain, open]);

  const runningAuditTask = useMemo(
    () => (tasks ?? []).find((t) => t.kind === 'agent' && t.status === 'running' && t.shortId === '__channel_audit__'),
    [tasks]
  );
  const isAuditing = auditing || Boolean(runningAuditTask);

  if (!open) return null;

  const activeAgent = agents.find((a) => a.id === draft.activeAgentId);

  const handleSaveAll = async () => {
    setSaving(true);
    setMsg('');
    setErrMsg('');
    try {
      await onSaveSettings(draft);
      if (rawEdited) {
        await onSaveRawMarkdown(rawMD);
      } else {
        await onSaveBrandProfile(
          {
            ...profile,
            winningExamples: splitLines(winningText),
          },
          ''
        );
      }
      setMsg('Saved Settings & Channel DNA cleanly.');
    } catch (err: any) {
      setErrMsg(err?.message || String(err));
    } finally {
      setSaving(false);
    }
  };

  const handleAnalyzeChannel = async () => {
    setErrMsg('');
    setMsg('');
    setAuditing(true);
    try {
      await onRunChannelAudit(channelHint.trim(), draft.agentEffort || '');
      setMsg('Channel audit complete — 4 Channel DNA fields updated.');
    } catch (err: any) {
      setErrMsg(err?.message || String(err));
    } finally {
      setAuditing(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={onClose}
    >
      <div
        className="sf-modal-enter w-full max-w-2xl max-h-[88vh] rounded-2xl border shadow-2xl flex flex-col overflow-hidden"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <span className="text-sm font-semibold">ShortFlow Settings</span>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        {/* Clean 2-Tab Strip */}
        <div
          className="flex items-center gap-1.5 px-4 py-2 border-b text-xs"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          <button
            type="button"
            onClick={() => setTab('general')}
            className="px-3 py-1.5 rounded-lg border font-medium transition-colors"
            style={{
              background: tab === 'general' ? 'var(--bg-card)' : 'transparent',
              borderColor: tab === 'general' ? 'var(--border-main)' : 'transparent',
              color: tab === 'general' ? 'var(--text-main)' : 'var(--text-muted)',
            }}
          >
            General &amp; Agent
          </button>
          <button
            type="button"
            onClick={() => setTab('channel')}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border font-medium transition-colors"
            style={{
              background: tab === 'channel' ? 'var(--bg-card)' : 'transparent',
              borderColor: tab === 'channel' ? 'var(--border-main)' : 'transparent',
              color: tab === 'channel' ? 'var(--text-main)' : 'var(--text-muted)',
            }}
          >
            <Sparkles size={12} style={{ color: 'var(--accent)' }} />
            Channel &amp; AI
          </button>
        </div>

        <div className="p-4 overflow-y-auto space-y-4 text-xs flex-1">
          {tab === 'general' && (
            <div className="space-y-4">
              {/* Appearance & Cache Limit */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block font-medium mb-1">Theme</label>
                  <select
                    value={draft.theme}
                    onChange={(e) => setDraft({ ...draft, theme: e.target.value as ThemeMode })}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    <option value="dark">Slate Dark</option>
                    <option value="black">Pure Black (OLED)</option>
                    <option value="purple">Purple (Cosmic Pink)</option>
                    <option value="light">Warm Light</option>
                  </select>
                </div>

                <div>
                  <label className="block font-medium mb-1">Max Video Cache (GB)</label>
                  <input
                    type="number"
                    min={1}
                    max={200}
                    value={draft.maxCacheGb}
                    onChange={(e) => setDraft({ ...draft, maxCacheGb: Number(e.target.value) || 10 })}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>
              </div>

              {/* Drive Root & Default Editor */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block font-medium mb-1">Drive Root Folder Name</label>
                  <input
                    type="text"
                    value={draft.driveRootFolderName}
                    onChange={(e) => setDraft({ ...draft, driveRootFolderName: e.target.value })}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                <div>
                  <label className="block font-medium mb-1">Default Editor Lane</label>
                  <input
                    type="text"
                    value={draft.initialEditor}
                    onChange={(e) => setDraft({ ...draft, initialEditor: e.target.value })}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>
              </div>

              {/* Local Cache Directory */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <label className="font-medium">Local Cache Folder</label>
                  <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    Used: <strong>{formatBytes(cacheBytes)}</strong> / {draft.maxCacheGb} GB limit
                  </span>
                </div>
                <div className="w-full h-1.5 rounded-full overflow-hidden bg-white/10">
                  <div
                    className="h-full transition-all"
                    style={{
                      width: `${Math.min(100, Math.round((cacheBytes / Math.max(1, draft.maxCacheGb * 1024 * 1024 * 1024)) * 100))}%`,
                      background: 'var(--accent)',
                    }}
                  />
                </div>
                <div className="flex items-center gap-2">
                  <input
                    type="text"
                    readOnly
                    value={settings.cacheDir}
                    className="flex-1 px-2.5 py-1.5 rounded-lg border outline-none opacity-80"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    onClick={onPickCacheDir}
                    className="px-3 py-1.5 rounded-lg border hover:opacity-85 shrink-0"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    Choose...
                  </button>
                  <button
                    type="button"
                    onClick={onOpenCacheDir}
                    className="px-2.5 py-1.5 rounded-lg border hover:opacity-85 shrink-0"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    title="Open Cache Folder"
                  >
                    <FolderOpen size={13} />
                  </button>
                  {onClearCache && (
                    <button
                      type="button"
                      disabled={clearingCache || cacheBytes === 0}
                      onClick={() => setCacheMenuOpen((v) => !v)}
                      className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-rose-300 hover:opacity-85 disabled:opacity-40 shrink-0"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      title="Free local cache space recoverably (moves media to Windows Recycle Bin; keeps AI metadata & active runs)"
                    >
                      <Trash2 size={12} /> Clear...
                    </button>
                  )}
                </div>

                {cacheMenuOpen && onClearCache && (
                  <div
                    className="rounded-xl border p-2.5 flex flex-wrap items-center justify-between gap-2 text-[11px]"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    <span style={{ color: 'var(--text-muted)' }}>
                      Moves cached media to Recycle Bin (keeps active AI/downloads &amp; <code>meta.json</code>):
                    </span>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        disabled={clearingCache}
                        onClick={async () => {
                          setClearingCache(true);
                          setErrMsg('');
                          setMsg('');
                          try {
                            const r = await onClearCache('uploaded_and_previews');
                            setCacheMenuOpen(false);
                            setMsg(
                              r.removedCount > 0
                                ? `Freed ${formatBytes(r.freedBytes)} (${r.removedCount} Uploaded/Preview file(s) moved to Recycle Bin).`
                                : 'No Uploaded or Asset Preview cache files to clear.'
                            );
                          } catch (e: any) {
                            setErrMsg(e?.message || String(e));
                          } finally {
                            setClearingCache(false);
                          }
                        }}
                        className="px-2.5 py-1 rounded border border-amber-500/40 bg-amber-500/10 text-amber-300 hover:opacity-90 disabled:opacity-45"
                      >
                        Uploaded &amp; Previews
                      </button>
                      <button
                        type="button"
                        disabled={clearingCache}
                        onClick={async () => {
                          setClearingCache(true);
                          setErrMsg('');
                          setMsg('');
                          try {
                            const r = await onClearCache('all');
                            setCacheMenuOpen(false);
                            setMsg(
                              `Freed ${formatBytes(r.freedBytes)} (${r.removedCount} cached file(s) moved to Recycle Bin${r.skippedCount > 0 ? `, ${r.skippedCount} active skipped` : ''}).`
                            );
                          } catch (e: any) {
                            setErrMsg(e?.message || String(e));
                          } finally {
                            setClearingCache(false);
                          }
                        }}
                        className="px-2.5 py-1 rounded border border-rose-500/40 bg-rose-500/15 text-rose-300 hover:opacity-90 disabled:opacity-45"
                      >
                        All Cached Media
                      </button>
                      <button
                        type="button"
                        disabled={clearingCache}
                        onClick={() => setCacheMenuOpen(false)}
                        className="px-2 py-1 rounded border hover:opacity-85"
                        style={{ borderColor: 'var(--border-main)' }}
                      >
                        Cancel
                      </button>
                    </div>
                  </div>
                )}
              </div>

              {/* Local AI Agent + Reasoning Effort */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <label className="font-medium">Local AI Agent (`agents.json`)</label>
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      onClick={onReloadAgents}
                      className="flex items-center gap-1 px-2 py-1 rounded border hover:opacity-85"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      <RefreshCw size={11} /> Refresh
                    </button>
                    <button
                      type="button"
                      onClick={onOpenAgentsFile}
                      className="flex items-center gap-1 px-2 py-1 rounded border hover:opacity-85"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      <FolderOpen size={11} /> Edit agents.json
                    </button>
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-[11px] mb-1" style={{ color: 'var(--text-muted)' }}>
                      Active Agent
                    </label>
                    <select
                      value={draft.activeAgentId}
                      onChange={(e) => setDraft({ ...draft, activeAgentId: e.target.value })}
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    >
                      {agents.map((ag) => (
                        <option key={ag.id} value={ag.id}>
                          {ag.name} — {ag.available ? 'Available' : 'Missing on PATH'}
                        </option>
                      ))}
                    </select>
                  </div>

                  <div>
                    <label className="block text-[11px] mb-1" style={{ color: 'var(--text-muted)' }}>
                      Reasoning Effort (speed vs depth)
                    </label>
                    <select
                      value={draft.agentEffort || ''}
                      onChange={(e) => setDraft({ ...draft, agentEffort: e.target.value })}
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    >
                      <option value="">Auto (Default)</option>
                      <option value="low">Low (Fastest runs)</option>
                      <option value="medium">Medium (Balanced)</option>
                      <option value="high">High (Deep analysis)</option>
                      <option value="xhigh">X-High</option>
                    </select>
                  </div>
                </div>
              </div>

              {/* Extra Context Dirs (--add-dir) */}
              <div
                className="rounded-xl border p-3 space-y-2"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div>
                    <div className="font-medium">Extra Context Folders (<code>--add-dir</code>)</div>
                    <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      Optional docs, scripts, or analytics folders exposed to {activeAgent?.id || 'agy'}.
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={onPickExtraContextDir}
                    className="flex items-center gap-1 px-2.5 py-1 rounded-lg border hover:opacity-85 shrink-0"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <Plus size={11} /> Add Folder
                  </button>
                </div>

                {(settings.extraContextDirs ?? []).length > 0 && (
                  <div className="space-y-1">
                    {(settings.extraContextDirs ?? []).map((dir) => (
                      <div
                        key={dir}
                        className="flex items-center justify-between gap-2 px-2.5 py-1 rounded border font-mono text-[11px]"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                      >
                        <span className="truncate">{dir}</span>
                        <button
                          type="button"
                          onClick={() => onRemoveExtraContextDir(dir)}
                          className="text-rose-400 hover:opacity-80 shrink-0"
                          title="Detach folder"
                        >
                          <Trash2 size={11} />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                <div className="flex flex-wrap items-center gap-2.5">
                  <label className="flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={draft.autoCheckUpdates}
                      onChange={(e) => setDraft({ ...draft, autoCheckUpdates: e.target.checked })}
                    />
                    <span>Auto-check GitHub Releases for updates</span>
                  </label>
                  <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    (v{version || update?.currentVersion || '—'})
                  </span>
                  {onCheckUpdates && (
                    <button
                      type="button"
                      disabled={Boolean(checkingUpdate)}
                      onClick={onCheckUpdates}
                      className="flex items-center gap-1 px-2 py-0.5 rounded border text-[11px] hover:opacity-85 disabled:opacity-50"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      <RefreshCw size={10} className={checkingUpdate ? 'animate-spin' : ''} />
                      Check Now
                    </button>
                  )}
                  {update?.checkedAt && (
                    update.updateAvailable && onOpenUpdateModal ? (
                      <button
                        type="button"
                        onClick={onOpenUpdateModal}
                        className="text-[11px] font-medium text-emerald-400 underline"
                      >
                        {update.tagName || `v${update.latestVersion}`} available
                      </button>
                    ) : !update.error ? (
                      <span className="text-[11px] text-emerald-400">Up to date</span>
                    ) : (
                      <span className="text-[11px] text-rose-400" title={update.error}>
                        Check failed
                      </span>
                    )
                  )}
                </div>

                <button
                  type="button"
                  onClick={onOpenLogsDir}
                  className="flex items-center gap-1 px-2.5 py-1 rounded border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                >
                  <FolderOpen size={11} /> Logs Folder
                </button>
              </div>

              {/* CutWire Drift Binary Path Override */}
              <div
                className="rounded-xl border p-3 space-y-2"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div>
                    <div className="font-medium">CutWire Drift Engine (AI Editor GPU Renderer)</div>
                    <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      Optional path to <code>drift.exe</code> if not auto-detected in PATH or standard Program Files.
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={async () => {
                      try {
                        const chosen = await api.editorPickDriftBinary();
                        if (chosen) setDraft((d) => ({ ...d, driftBinaryPath: chosen }));
                      } catch (err: any) {
                        setErrMsg(err?.message || String(err));
                      }
                    }}
                    className="flex items-center gap-1 px-2.5 py-1 rounded-lg border hover:opacity-85 shrink-0 cursor-pointer"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <FolderOpen size={11} /> Browse drift.exe
                  </button>
                </div>
                <div className="flex items-center gap-1.5">
                  <input
                    value={draft.driftBinaryPath ?? ''}
                    onChange={(e) => setDraft({ ...draft, driftBinaryPath: e.target.value })}
                    placeholder="Auto-detect (C:\Program Files\Drift\drift.exe)"
                    className="flex-1 px-2.5 py-1 rounded-lg border font-mono text-[11px] outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                  {draft.driftBinaryPath && (
                    <button
                      type="button"
                      onClick={() => setDraft({ ...draft, driftBinaryPath: '' })}
                      className="px-2 py-1 rounded-lg border text-[11px] hover:opacity-85 cursor-pointer"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      Auto
                    </button>
                  )}
                </div>
              </div>

              <WhisperSettingsCard tasks={tasks} onCancelTask={onCancelTask} />
            </div>
          )}

          {tab === 'channel' && (
            <div className="space-y-3.5">
              {/* Auto-Fill From Channel Analytics */}
              <div
                className="rounded-xl border p-3 space-y-2.5"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <div className="font-semibold flex items-center gap-1.5">
                      <Sparkles size={13} style={{ color: 'var(--accent)' }} />
                      Auto-Fill From YouTube Analytics
                    </div>
                    <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      Runs <code>short-flow-channel-audit</code> via {activeAgent?.id || 'agy'} to fill the 4 fields below automatically.
                    </div>
                  </div>

                  {!isAuditing ? (
                    <button
                      type="button"
                      disabled={saving}
                      onClick={handleAnalyzeChannel}
                      className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-50"
                      style={{ background: 'var(--accent)' }}
                    >
                      <Sparkles size={12} /> Analyze Channel
                    </button>
                  ) : (
                    <button
                      type="button"
                      onClick={() => runningAuditTask && onCancelTask(runningAuditTask.id)}
                      className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-rose-600 text-white font-semibold hover:opacity-90"
                    >
                      <Square size={11} /> Stop Audit
                    </button>
                  )}
                </div>

                <input
                  type="text"
                  value={channelHint}
                  onChange={(e) => setChannelHint(e.target.value)}
                  disabled={isAuditing}
                  placeholder="Optional: YouTube @handle, channel URL, or focus note..."
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                />

                {(isAuditing || auditActivity.length > 0) && (
                  <div className="flex items-center gap-2 text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    <Activity
                      size={12}
                      className={isAuditing ? 'animate-pulse shrink-0' : 'shrink-0'}
                      style={{ color: isAuditing ? 'var(--accent)' : 'var(--text-muted)' }}
                    />
                    <span className="truncate">
                      {runningAuditTask?.detail ||
                        auditActivity[auditActivity.length - 1]?.detail ||
                        'Audit complete'}
                    </span>
                  </div>
                )}
              </div>

              {/* 4 Compact Auto-Filled Fields */}
              <div>
                <label className="block font-medium mb-1">1. Niche, Target Viewer &amp; Voice</label>
                <textarea
                  rows={2}
                  value={profile.nicheAndAudience}
                  onChange={(e) => {
                    setRawEdited(false);
                    setProfile({ ...profile, nicheAndAudience: e.target.value });
                  }}
                  placeholder="Who watches your Shorts and how titles/descriptions should sound..."
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </div>

              <div>
                <label className="block font-medium mb-1">2. Winning Shorts Title Examples (one per line)</label>
                <textarea
                  rows={3}
                  value={winningText}
                  onChange={(e) => {
                    setRawEdited(false);
                    setWinningText(e.target.value);
                  }}
                  placeholder="Auto-filled from your top performers, or paste 3-5 favorite Shorts titles..."
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </div>

              <div>
                <label className="block font-medium mb-1">3. Words to Avoid &amp; Description CTA Rules</label>
                <textarea
                  rows={2}
                  value={profile.avoidAndCta}
                  onChange={(e) => {
                    setRawEdited(false);
                    setProfile({ ...profile, avoidAndCta: e.target.value });
                  }}
                  placeholder="Banned clickbait words, formatting notes, and short description/hashtag rules..."
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </div>

              <div>
                <label className="block font-medium mb-1">4. YouTube Analytics Takeaways</label>
                <textarea
                  rows={2}
                  value={profile.analyticsNotes}
                  onChange={(e) => {
                    setRawEdited(false);
                    setProfile({ ...profile, analyticsNotes: e.target.value });
                  }}
                  placeholder="Retention, swipe-away, and title-length insights filled by Channel Audit..."
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </div>

              {/* Compact Shorts Length / #Shorts + Skill Refresh */}
              <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
                <div className="flex flex-wrap items-center gap-3">
                  <label className="flex items-center gap-1.5">
                    <span>Title sweet spot:</span>
                    <input
                      type="number"
                      min={30}
                      max={100}
                      value={profile.titleTargetChars}
                      onChange={(e) => {
                        setRawEdited(false);
                        setProfile({
                          ...profile,
                          titleTargetChars: Number(e.target.value) || 60,
                        });
                      }}
                      className="w-16 px-2 py-1 rounded border outline-none text-center"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </label>
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={profile.includeShortsTag}
                      onChange={(e) => {
                        setRawEdited(false);
                        setProfile({ ...profile, includeShortsTag: e.target.checked });
                      }}
                    />
                    <span>Include <code>#Shorts</code></span>
                  </label>
                </div>

                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={onInstallSkill}
                    className="flex items-center gap-1 px-2.5 py-1 rounded-lg border hover:opacity-85"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    <Sparkles size={11} style={{ color: 'var(--accent)' }} />
                    {skill.agentSkillInstalled ? 'Refresh Core Skills' : 'Install Core Skills'}
                  </button>
                  <button
                    type="button"
                    onClick={onOpenSkillDir}
                    className="flex items-center gap-1 px-2 py-1 rounded-lg border hover:opacity-85"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    title="Open Skill Folder"
                  >
                    <FolderOpen size={11} />
                  </button>
                </div>
              </div>

              {/* Collapsible Raw Markdown Peek */}
              <div
                className="rounded-xl border p-2.5 space-y-2"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <button
                  type="button"
                  onClick={() => setRawOpen((o) => !o)}
                  className="w-full flex items-center justify-between text-[11px]"
                  style={{ color: 'var(--text-muted)' }}
                >
                  <span>
                    Raw <code>channel-profile.md</code> ({skill.learningsCount} logged learnings)
                  </span>
                  {rawOpen ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
                </button>
                {rawOpen && (
                  <textarea
                    rows={6}
                    value={rawMD}
                    onChange={(e) => {
                      setRawEdited(true);
                      setRawMD(e.target.value);
                    }}
                    className="w-full p-2 rounded-lg border font-mono text-[11px] outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                )}
              </div>
            </div>
          )}
        </div>

        {/* Footer */}
        <div
          className="flex items-center justify-between px-4 py-3 border-t text-xs"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <span className="text-[11px] flex items-center gap-1.5 min-w-0">
            {errMsg && <span className="text-rose-400 truncate">{errMsg}</span>}
            {!errMsg && msg && (
              <>
                <CheckCircle2 size={13} className="text-emerald-400 shrink-0" />
                <span className="truncate" style={{ color: 'var(--text-muted)' }}>
                  {msg}
                </span>
              </>
            )}
          </span>
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              onClick={onClose}
              className="px-3 py-1.5 rounded-lg border hover:opacity-85"
              style={{ borderColor: 'var(--border-main)' }}
            >
              Close
            </button>
            <button
              type="button"
              disabled={saving}
              onClick={handleSaveAll}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-white font-medium hover:opacity-90 disabled:opacity-50"
              style={{ background: 'var(--accent)' }}
            >
              <Save size={13} /> Save
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
