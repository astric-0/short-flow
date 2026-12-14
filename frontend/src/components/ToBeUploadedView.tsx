import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  Bot,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  ClipboardCopy,
  Download,
  ExternalLink,
  FileSearch,
  FolderOpen,
  HardDrive,
  Pencil,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  Sparkles,
  Square,
  Upload,
} from 'lucide-react';
import { RenameModal } from './RenameModal';
import { useVideoScrubKeys } from '../hooks/useVideoScrubKeys';
import type {
  AgentActivityEvent,
  AgentStatus,
  MetaData,
  PlaybackResult,
  ShortState,
  TaskItem,
} from '../types';

interface ToBeUploadedViewProps {
  items: ShortState[];
  tasks: TaskItem[];
  activeAgent?: AgentStatus;
  defaultEffort: string;
  activityLog: AgentActivityEvent[];
  selectedShortId: string;
  onSelectShortId: (id: string) => void;
  onSyncDrive: () => Promise<void>;
  onEnsurePlayable: (stage: string, shortId: string, version: number) => Promise<PlaybackResult>;
  onRunAgent: (
    shortId: string,
    hintOrFeedback: string,
    effortOverride: string,
    forceFresh: boolean
  ) => Promise<void>;
  onCopyPrompt: (shortId: string, hintOrFeedback: string) => Promise<string>;
  onDetectMeta: (shortId: string) => Promise<void>;
  onCancelTask: (taskId: string) => void;
  onSaveMeta: (shortId: string, meta: MetaData, markReady: boolean) => Promise<void>;
  onReturnToDrafts: (shortId: string, reason: string) => Promise<void>;
  onMarkUploaded: (shortId: string, youtubeUrl: string) => Promise<void>;
  onRenameShortAndFile: (opts: {
    stageKey: string;
    oldShortId: string;
    displayName: string;
    newSlug: string;
    version?: number;
    newFileName?: string;
  }) => Promise<void>;
  onOpenPath: (path: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
}

const AI_BADGE: Record<string, { label: string; cls: string }> = {
  pending: { label: 'Needs AI', cls: 'bg-amber-500/15 text-amber-400' },
  running: { label: 'Running...', cls: 'bg-sky-500/15 text-sky-400' },
  done: { label: 'Review AI', cls: 'bg-violet-500/15 text-violet-300' },
  failed: { label: 'Failed', cls: 'bg-rose-500/15 text-rose-400' },
  ready: { label: 'Ready', cls: 'bg-emerald-500/15 text-emerald-400' },
};

export function ToBeUploadedView({
  items,
  tasks,
  activeAgent,
  defaultEffort,
  activityLog,
  selectedShortId,
  onSelectShortId,
  onSyncDrive,
  onEnsurePlayable,
  onRunAgent,
  onCopyPrompt,
  onDetectMeta,
  onCancelTask,
  onSaveMeta,
  onReturnToDrafts,
  onMarkUploaded,
  onRenameShortAndFile,
  onOpenPath,
  onOpenExternalUrl,
}: ToBeUploadedViewProps) {
  const [filter, setFilter] = useState<'all' | 'pending' | 'done' | 'ready'>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [renameOpen, setRenameOpen] = useState(false);

  const [returnOpen, setReturnOpen] = useState(false);
  const [returnReason, setReturnReason] = useState('');

  const [playback, setPlayback] = useState<PlaybackResult | null>(null);
  const [loadingVideo, setLoadingVideo] = useState(false);
  const [videoErr, setVideoErr] = useState('');

  const [draftMeta, setDraftMeta] = useState<MetaData | null>(null);
  const [tagsInput, setTagsInput] = useState('');
  const [tagsOpen, setTagsOpen] = useState(false);
  const [hintInput, setHintInput] = useState('');
  const [youtubeUrl, setYoutubeUrl] = useState('');
  const [rationaleOpen, setRationaleOpen] = useState(true);
  const [stepsOpen, setStepsOpen] = useState(false);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [copiedKey, setCopiedKey] = useState('');
  const videoRef = useRef<HTMLVideoElement | null>(null);

  const safeItems = items ?? [];
  useVideoScrubKeys(videoRef, Boolean(playback && !loadingVideo && !videoErr));
  const filteredItems = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return safeItems.filter((it) => {
      if (filter === 'pending' && it.aiStatus !== 'pending' && it.aiStatus !== 'failed') {
        return false;
      }
      if (filter === 'done' && it.aiStatus !== 'done' && it.aiStatus !== 'running') {
        return false;
      }
      if (filter === 'ready' && it.aiStatus !== 'ready') {
        return false;
      }
      if (!q) return true;
      if (it.shortId.toLowerCase().includes(q)) return true;
      if ((it.displayName || '').toLowerCase().includes(q)) return true;
      if ((it.meta?.title || '').toLowerCase().includes(q)) return true;
      if ((it.meta?.tags ?? []).some((t) => t.toLowerCase().includes(q))) return true;
      if ((it.versions ?? []).some((v) => v.fileName.toLowerCase().includes(q))) return true;
      return false;
    });
  }, [safeItems, filter, searchQuery]);

  const activeItem = useMemo(() => {
    return (
      safeItems.find((i) => i.shortId === selectedShortId) ??
      filteredItems[0] ??
      safeItems[0]
    );
  }, [safeItems, filteredItems, selectedShortId]);

  useEffect(() => {
    if (activeItem && activeItem.shortId !== selectedShortId) {
      onSelectShortId(activeItem.shortId);
    }
  }, [activeItem, selectedShortId, onSelectShortId]);

  useEffect(() => {
    if (!activeItem?.meta) {
      setDraftMeta(null);
      setTagsInput('');
      return;
    }
    setDraftMeta({
      ...activeItem.meta,
      titles: [...(activeItem.meta.titles ?? [])],
      tags: [...(activeItem.meta.tags ?? [])],
      regenerationFeedback: [...(activeItem.meta.regenerationFeedback ?? [])],
    });
    setTagsInput((activeItem.meta.tags ?? []).join(', '));
  }, [activeItem?.shortId, activeItem?.meta]);

  useEffect(() => {
    setError('');
    setNotice('');
    setHintInput('');
    setYoutubeUrl('');
    setReturnOpen(false);
    setReturnReason('');
    setTagsOpen(false);
  }, [activeItem?.shortId]);

  useEffect(() => {
    if (!activeItem) {
      setPlayback(null);
      return;
    }
    let cancelled = false;
    setLoadingVideo(true);
    setVideoErr('');
    setPlayback(null);
    onEnsurePlayable('to_be_uploaded', activeItem.shortId, activeItem.latestVersion || 1)
      .then((res) => {
        if (!cancelled) setPlayback(res);
      })
      .catch((e: any) => {
        if (!cancelled) setVideoErr(e?.message || String(e));
      })
      .finally(() => {
        if (!cancelled) setLoadingVideo(false);
      });
    return () => {
      cancelled = true;
    };
  }, [activeItem?.shortId, activeItem?.latestVersion, onEnsurePlayable]);

  const runningAgentTask = useMemo(() => {
    if (!activeItem) return undefined;
    return (tasks ?? []).find(
      (t) => t.kind === 'agent' && t.status === 'running' && t.shortId === activeItem.shortId
    );
  }, [tasks, activeItem]);

  const isRunning = activeItem?.aiStatus === 'running' || Boolean(runningAgentTask);

  const shortActivity = useMemo(
    () => (activityLog ?? []).filter((a) => a.shortId === activeItem?.shortId),
    [activityLog, activeItem?.shortId]
  );

  const copyWithFeedback = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      setTimeout(() => setCopiedKey((prev) => (prev === key ? '' : prev)), 1800);
    } catch {
      setError('Clipboard write failed.');
    }
  };

  const buildMetaPayload = (): MetaData | null => {
    if (!draftMeta) return null;
    const parsedTags = tagsInput
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    return {
      ...draftMeta,
      tags: parsedTags,
    };
  };

  const handleSave = async (markReady: boolean) => {
    const payload = buildMetaPayload();
    if (!activeItem || !payload) return;
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await onSaveMeta(activeItem.shortId, payload, markReady);
      setNotice(
        markReady
          ? 'Saved metadata, synced Drive, logged to learnings.jsonl, and marked Ready.'
          : 'Saved metadata edits to Drive.'
      );
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleRunAgent = async (forceFresh = false) => {
    if (!activeItem) return;
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await onRunAgent(activeItem.shortId, hintInput.trim(), defaultEffort || '', forceFresh);
      setHintInput('');
      setNotice('Agent finished packaging meta.json and synced to Drive.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleConfirmReturnToDrafts = async () => {
    if (!activeItem) return;
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await onReturnToDrafts(activeItem.shortId, returnReason.trim());
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  if (safeItems.length === 0) {
    return (
      <div className="h-full flex items-center justify-center p-8">
        <div
          className="max-w-md rounded-2xl border p-6 text-center space-y-2.5"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <div
            className="w-10 h-10 rounded-xl mx-auto flex items-center justify-center"
            style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
          >
            <Sparkles size={20} />
          </div>
          <h2 className="text-base font-semibold">To Be Uploaded</h2>
          <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
            Approve a cut in Drafts to promote it here cleanly, then run{' '}
            <code>{activeAgent?.id || 'agy'}</code> to generate Shorts titles, description, and
            YouTube Studio copy helpers.
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="h-full flex min-h-0">
      {/* Left Queue Pane */}
      <div
        className="w-72 border-r flex flex-col shrink-0 min-h-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
      >
        <div className="p-3 border-b space-y-2" style={{ borderColor: 'var(--border-main)' }}>
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold">To Be Uploaded ({safeItems.length})</span>
            <button
              type="button"
              onClick={onSyncDrive}
              className="flex items-center gap-1 text-[11px] px-2 py-1 rounded border hover:opacity-85"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <RefreshCw size={11} /> Sync
            </button>
          </div>

          <div className="relative">
            <Search
              size={12}
              className="absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none"
              style={{ color: 'var(--text-muted)' }}
            />
            <input
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Search titles, slugs..."
              className="w-full pl-7 pr-2.5 py-1 rounded-lg border text-[11px] outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          <div className="flex items-center gap-1 text-[10px]">
            {(
              [
                ['all', 'All'],
                ['pending', 'Needs AI'],
                ['done', 'Review'],
                ['ready', 'Ready'],
              ] as const
            ).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                onClick={() => setFilter(k)}
                className="flex-1 py-1 rounded border font-medium"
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
        </div>

        <div className="flex-1 overflow-y-auto p-2.5 space-y-2">
          {filteredItems.map((item) => {
            const selected = activeItem?.shortId === item.shortId;
            const v = item.versions?.[0];
            const badge = AI_BADGE[item.aiStatus] ?? AI_BADGE.pending;
            return (
              <button
                key={item.shortId}
                type="button"
                onClick={() => onSelectShortId(item.shortId)}
                className="w-full text-left rounded-xl border p-2.5 space-y-1 transition-colors"
                style={{
                  background: selected ? 'var(--bg-card)' : 'var(--bg-app)',
                  borderColor: selected ? 'var(--accent)' : 'var(--border-main)',
                }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <div className="text-xs font-semibold truncate">
                      {item.displayName || item.shortId}
                    </div>
                    {item.displayName && (
                      <div
                        className="text-[10px] font-mono truncate"
                        style={{ color: 'var(--text-muted)' }}
                      >
                        {item.shortId}
                      </div>
                    )}
                  </div>
                  <span
                    className={`text-[10px] px-1.5 py-0.5 rounded-full font-medium shrink-0 ${badge.cls}`}
                  >
                    {badge.label}
                  </span>
                </div>
                {item.meta?.title && (
                  <div className="text-[11px] truncate" style={{ color: 'var(--text-main)' }}>
                    {item.meta.title}
                  </div>
                )}
                <div
                  className="flex items-center justify-between text-[10px]"
                  style={{ color: 'var(--text-muted)' }}
                >
                  <span className="truncate">{v?.fileName || item.shortId}</span>
                  {v?.cached && (
                    <span className="text-emerald-400 flex items-center gap-0.5 shrink-0">
                      <HardDrive size={10} /> Cached
                    </span>
                  )}
                </div>
              </button>
            );
          })}
        </div>
      </div>

      {/* Main Split: Video Preview + Calm Shorts Cockpit */}
      {activeItem && (
        <div className="flex-1 flex flex-col lg:flex-row min-w-0 min-h-0">
          {/* Center Video + Minimal Agent Controls */}
          <div className="flex-1 flex flex-col p-4 min-w-0 min-h-0">
            <div className="flex flex-wrap items-center justify-between pb-2.5 gap-2">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <h2 className="text-sm font-semibold truncate">
                    {activeItem.displayName || activeItem.shortId}
                  </h2>
                  {activeItem.displayName && (
                    <span
                      className="text-[10px] font-mono px-1.5 py-0.5 rounded border truncate"
                      style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                    >
                      {activeItem.shortId}
                    </span>
                  )}
                  <button
                    type="button"
                    onClick={() => setRenameOpen(true)}
                    className="p-1.5 rounded-lg border hover:opacity-85 shrink-0"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Rename Short: Change display title, folder slug, or filename"
                  >
                    <Pencil size={12} />
                  </button>
                </div>
                <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  Approved v{activeItem.approvedVersion || 1} ({activeItem.editor || 'editor'})
                  {activeItem.lastConversationId ? ' · Session resumable' : ''}
                </div>
              </div>

              <div className="flex items-center gap-1.5 shrink-0">
                <button
                  type="button"
                  disabled={busy || isRunning}
                  onClick={() => setReturnOpen((o) => !o)}
                  className="p-1.5 rounded-lg border hover:opacity-85 disabled:opacity-50"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  title="Send to Drafts: Return this Short back to Drafts for further video edits"
                >
                  <ArrowLeft size={12} />
                </button>
                {playback?.localPath && (
                  <button
                    type="button"
                    onClick={() => onOpenPath(playback.localPath)}
                    className="p-1.5 rounded-lg border hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Show in Explorer: Open cached file to drag into YouTube Studio"
                  >
                    <FolderOpen size={12} />
                  </button>
                )}
                {activeItem.driveFolderUrl && (
                  <button
                    type="button"
                    onClick={() => onOpenExternalUrl(activeItem.driveFolderUrl!)}
                    className="p-1.5 rounded-lg border hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Open Drive Folder: View promoted Short folder in Google Drive"
                  >
                    <ExternalLink size={12} />
                  </button>
                )}
              </div>
            </div>

            {/* Inline Send Back to Drafts Confirm */}
            {returnOpen && (
              <div
                className="mb-2.5 rounded-xl border p-2.5 flex flex-wrap items-center gap-2 text-xs"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
              >
                <input
                  type="text"
                  value={returnReason}
                  onChange={(e) => setReturnReason(e.target.value)}
                  placeholder="Optional editor note (e.g. tighten 0:10 cut)..."
                  className="flex-1 min-w-[200px] px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
                <button
                  type="button"
                  disabled={busy}
                  onClick={handleConfirmReturnToDrafts}
                  className="px-3 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-50"
                  style={{ background: 'var(--accent)' }}
                >
                  Confirm Move to Drafts
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setReturnOpen(false);
                    setReturnReason('');
                  }}
                  className="px-2.5 py-1.5 rounded-lg border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  Cancel
                </button>
              </div>
            )}

            <div
              className="flex-1 rounded-2xl border flex items-center justify-center overflow-hidden min-h-[240px]"
              style={{ background: '#050508', borderColor: 'var(--border-main)' }}
            >
              {loadingVideo && (
                <div className="text-center space-y-2 text-xs" style={{ color: 'var(--text-muted)' }}>
                  <Download size={20} className="mx-auto animate-bounce" style={{ color: 'var(--accent)' }} />
                  <div>Caching promoted cut...</div>
                </div>
              )}
              {!loadingVideo && videoErr && <div className="text-xs text-rose-300 p-4">{videoErr}</div>}
              {!loadingVideo && !videoErr && playback && (
                <video
                  ref={videoRef}
                  key={playback.url}
                  src={playback.url}
                  controls
                  playsInline
                  className="max-h-full max-w-full rounded-xl"
                />
              )}
            </div>

            {/* Single Clean Steering Line + Run Controls */}
            <div className="pt-3 space-y-2 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <input
                  type="text"
                  value={hintInput}
                  onChange={(e) => setHintInput(e.target.value)}
                  disabled={isRunning}
                  placeholder={
                    draftMeta
                      ? 'Refinement note (e.g. shorter titles, punchier hook)...'
                      : 'Optional hint before running (e.g. focus on the pause cut)...'
                  }
                  className="flex-1 min-w-[200px] px-3 py-2 rounded-lg border outline-none text-[11px]"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                />

                {!isRunning ? (
                  <>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => handleRunAgent(false)}
                      className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-50"
                      style={{ background: 'var(--accent)' }}
                    >
                      <Sparkles size={13} />
                      {draftMeta
                        ? activeItem.lastConversationId
                          ? 'Refine / Re-run'
                          : `Re-run ${activeAgent?.id || 'agy'}`
                        : `Run Agent (${activeAgent?.id || 'agy'})`}
                    </button>

                    {activeItem.lastConversationId && (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => handleRunAgent(true)}
                        className="flex items-center gap-1 px-2.5 py-2 rounded-lg border hover:opacity-85 disabled:opacity-50"
                        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                        title="Start a clean analysis ignoring prior conversation session"
                      >
                        <RotateCcw size={12} /> Fresh
                      </button>
                    )}
                  </>
                ) : (
                  <button
                    type="button"
                    onClick={() => runningAgentTask && onCancelTask(runningAgentTask.id)}
                    className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-rose-600 text-white font-semibold hover:opacity-90"
                  >
                    <Square size={12} /> Stop Agent
                  </button>
                )}

                <button
                  type="button"
                  disabled={busy}
                  onClick={async () => {
                    setError('');
                    try {
                      const prompt = await onCopyPrompt(activeItem.shortId, hintInput.trim());
                      await copyWithFeedback('prompt', prompt);
                      setNotice('Prepared context.json & copied full prompt for your manual terminal.');
                    } catch (e: any) {
                      setError(e?.message || String(e));
                    }
                  }}
                  className="flex items-center gap-1.5 px-2.5 py-2 rounded-lg border hover:opacity-85"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  title="Prepare context.json and copy prompt for an open agent terminal"
                >
                  {copiedKey === 'prompt' ? (
                    <Check size={13} className="text-emerald-400" />
                  ) : (
                    <ClipboardCopy size={13} />
                  )}
                  {copiedKey === 'prompt' ? 'Copied' : 'Copy Prompt'}
                </button>

                <button
                  type="button"
                  disabled={busy}
                  onClick={async () => {
                    setError('');
                    setNotice('');
                    setBusy(true);
                    try {
                      await onDetectMeta(activeItem.shortId);
                      setNotice('Imported meta.json from bundle folder and synced to Drive.');
                    } catch (e: any) {
                      setError(e?.message || String(e));
                    } finally {
                      setBusy(false);
                    }
                  }}
                  className="flex items-center gap-1.5 px-2.5 py-2 rounded-lg border hover:opacity-85"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  title="Pick up meta.json written manually in the bundle folder"
                >
                  <FileSearch size={13} /> Detect
                </button>
              </div>

              {(isRunning || shortActivity.length > 0) && (
                <div
                  className="rounded-xl border px-3 py-2 text-[11px]"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2 min-w-0">
                      <Activity
                        size={12}
                        className={isRunning ? 'animate-pulse shrink-0' : 'shrink-0'}
                        style={{ color: isRunning ? 'var(--accent)' : 'var(--text-muted)' }}
                      />
                      <span className="truncate font-medium">
                        {runningAgentTask?.detail ||
                          shortActivity[shortActivity.length - 1]?.detail ||
                          'Ready'}
                      </span>
                    </div>
                    {shortActivity.length > 0 && (
                      <button
                        type="button"
                        onClick={() => setStepsOpen((o) => !o)}
                        className="text-[10px] px-1.5 py-0.5 rounded border shrink-0 hover:opacity-85"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                      >
                        {stepsOpen ? 'Hide Steps' : `Steps (${shortActivity.length})`}
                      </button>
                    )}
                  </div>

                  {stepsOpen && shortActivity.length > 0 && (
                    <div
                      className="mt-2 pt-1.5 border-t max-h-24 overflow-y-auto space-y-1 font-mono text-[10px]"
                      style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                    >
                      {shortActivity.map((ev, i) => (
                        <div key={i} className="flex items-center justify-between gap-2">
                          <span className="truncate">
                            [{ev.stepType || 'step'}] {ev.detail}
                          </span>
                          <span className="shrink-0 opacity-75">
                            {ev.timestamp ? new Date(ev.timestamp).toLocaleTimeString() : ''}
                          </span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>

          {/* Right Shorts Review & Studio Copy Panel */}
          <div
            className="w-full lg:w-[420px] border-t lg:border-t-0 lg:border-l p-4 space-y-3 overflow-y-auto shrink-0 text-xs"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
          >
            {error && (
              <div className="flex items-start gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-[11px] text-rose-300">
                <AlertTriangle size={14} className="shrink-0 mt-0.5" />
                <span>{error}</span>
              </div>
            )}

            {activeItem.aiStatus === 'failed' && activeItem.aiError && !error && (
              <div className="flex items-start gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-[11px] text-rose-300">
                <AlertTriangle size={14} className="shrink-0 mt-0.5" />
                <span>Last agent run failed: {activeItem.aiError}</span>
              </div>
            )}

            {notice && (
              <div className="flex items-start gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-2.5 text-[11px] text-emerald-300">
                <CheckCircle2 size={14} className="shrink-0 mt-0.5" />
                <span>{notice}</span>
              </div>
            )}

            {!draftMeta ? (
              <div
                className="rounded-xl border p-4 space-y-2"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <div className="font-semibold flex items-center gap-1.5">
                  <Bot size={14} style={{ color: 'var(--accent)' }} />
                  Awaiting AI Metadata (`meta.json`)
                </div>
                <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                  Click <strong>Run Agent</strong> to inspect the clip natively and generate 3
                  mobile-sized Shorts title hooks, concise keyword description, and a pinned comment.
                </p>
              </div>
            ) : (
              <div className="space-y-3">
                {/* 3 Clickable Title Cards */}
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    <span className="font-semibold">Title Options ({draftMeta.titles.length})</span>
                    <span>≤60 ideal for mobile feed</span>
                  </div>
                  {draftMeta.titles.map((t, idx) => {
                    const selected = draftMeta.selectedTitleIndex === idx;
                    const len = t.length;
                    return (
                      <button
                        key={idx}
                        type="button"
                        onClick={() =>
                          setDraftMeta({
                            ...draftMeta,
                            selectedTitleIndex: idx,
                            title: t,
                          })
                        }
                        className="w-full text-left rounded-xl border p-2.5 flex items-start justify-between gap-2 transition-colors"
                        style={{
                          background: selected ? 'var(--accent-soft)' : 'var(--bg-card)',
                          borderColor: selected ? 'var(--accent)' : 'var(--border-main)',
                        }}
                      >
                        <span className="font-medium leading-snug">{t}</span>
                        <span
                          className={`text-[10px] font-mono shrink-0 ${
                            len > 100
                              ? 'text-rose-400'
                              : len > 60
                                ? 'text-amber-400'
                                : 'text-emerald-400'
                          }`}
                        >
                          {len}/100
                        </span>
                      </button>
                    );
                  })}
                </div>

                {/* Final Editable Title + Copy */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between">
                    <label className="font-medium">
                      Final Title ({draftMeta.title.length}/100)
                    </label>
                    <button
                      type="button"
                      onClick={() => copyWithFeedback('title', draftMeta.title)}
                      className="flex items-center gap-1 px-2 py-0.5 rounded border text-[11px] hover:opacity-85"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      {copiedKey === 'title' ? <Check size={11} className="text-emerald-400" /> : <ClipboardCopy size={11} />}
                      {copiedKey === 'title' ? 'Copied' : 'Copy Title'}
                    </button>
                  </div>
                  <input
                    type="text"
                    value={draftMeta.title}
                    onChange={(e) => setDraftMeta({ ...draftMeta, title: e.target.value })}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                {/* Shorts Description (Keywords + Hashtags) + Copy */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between">
                    <label className="font-medium">Description (Keywords &amp; Hashtags)</label>
                    <button
                      type="button"
                      onClick={() => copyWithFeedback('desc', draftMeta.description)}
                      className="flex items-center gap-1 px-2 py-0.5 rounded border text-[11px] hover:opacity-85"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      {copiedKey === 'desc' ? <Check size={11} className="text-emerald-400" /> : <ClipboardCopy size={11} />}
                      {copiedKey === 'desc' ? 'Copied' : 'Copy Description'}
                    </button>
                  </div>
                  <textarea
                    rows={3}
                    value={draftMeta.description}
                    onChange={(e) => setDraftMeta({ ...draftMeta, description: e.target.value })}
                    className="w-full p-2.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                {/* Pinned Comment + Copy */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between">
                    <label className="font-medium">Pinned Comment</label>
                    <button
                      type="button"
                      onClick={() => copyWithFeedback('comment', draftMeta.pinnedComment)}
                      className="flex items-center gap-1 px-2 py-0.5 rounded border text-[11px] hover:opacity-85"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      {copiedKey === 'comment' ? <Check size={11} className="text-emerald-400" /> : <ClipboardCopy size={11} />}
                      {copiedKey === 'comment' ? 'Copied' : 'Copy Comment'}
                    </button>
                  </div>
                  <input
                    type="text"
                    value={draftMeta.pinnedComment}
                    onChange={(e) => setDraftMeta({ ...draftMeta, pinnedComment: e.target.value })}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                {/* Optional Collapsible Studio Tags */}
                <div
                  className="rounded-xl border p-2.5 space-y-1.5"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <button
                    type="button"
                    onClick={() => setTagsOpen((o) => !o)}
                    className="w-full flex items-center justify-between text-[11px] font-medium"
                  >
                    <span>
                      Studio Tags ({draftMeta.tags.length}) ·{' '}
                      <span style={{ color: 'var(--text-muted)' }}>Optional for Shorts</span>
                    </span>
                    {tagsOpen ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
                  </button>
                  {tagsOpen && (
                    <div className="space-y-1.5 pt-1">
                      <div className="flex justify-end">
                        <button
                          type="button"
                          onClick={() => copyWithFeedback('tags', tagsInput)}
                          className="flex items-center gap-1 px-2 py-0.5 rounded border text-[10px] hover:opacity-85"
                          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                        >
                          {copiedKey === 'tags' ? <Check size={10} className="text-emerald-400" /> : <ClipboardCopy size={10} />}
                          {copiedKey === 'tags' ? 'Copied' : 'Copy Tags'}
                        </button>
                      </div>
                      <input
                        type="text"
                        value={tagsInput}
                        onChange={(e) => setTagsInput(e.target.value)}
                        className="w-full px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      />
                    </div>
                  )}
                </div>

                {/* Analytics Rationale */}
                {draftMeta.analyticsRationale && (
                  <div
                    className="rounded-xl border p-2.5 space-y-1"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <button
                      type="button"
                      onClick={() => setRationaleOpen((o) => !o)}
                      className="w-full flex items-center justify-between font-semibold text-[11px]"
                    >
                      <span>YT Analytics Rationale ({draftMeta.agentId || 'agent'})</span>
                      {rationaleOpen ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
                    </button>
                    {rationaleOpen && (
                      <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                        {draftMeta.analyticsRationale}
                      </p>
                    )}
                  </div>
                )}

                {/* Save / Mark Ready */}
                <div className="grid grid-cols-2 gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => handleSave(false)}
                    className="flex items-center justify-center gap-1 py-2 rounded-lg border font-medium hover:opacity-85 disabled:opacity-50"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <Save size={13} /> Save Edits
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => handleSave(true)}
                    className="flex items-center justify-center gap-1 py-2 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-50"
                    style={{ background: 'var(--accent)' }}
                  >
                    <CheckCircle2 size={13} /> Mark Ready
                  </button>
                </div>

                {/* Mark as Uploaded -> Archive to Uploaded/ */}
                <div
                  className="pt-2 border-t space-y-2"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  <div className="text-[11px] font-semibold" style={{ color: 'var(--text-muted)' }}>
                    Published on YouTube Studio?
                  </div>
                  <div className="flex items-center gap-1.5">
                    <input
                      type="text"
                      value={youtubeUrl}
                      onChange={(e) => setYoutubeUrl(e.target.value)}
                      placeholder="Optional YouTube Shorts URL..."
                      className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    />
                    <button
                      type="button"
                      disabled={busy}
                      onClick={async () => {
                        setError('');
                        setBusy(true);
                        try {
                          await onMarkUploaded(activeItem.shortId, youtubeUrl);
                        } catch (e: any) {
                          setError(e?.message || String(e));
                        } finally {
                          setBusy(false);
                        }
                      }}
                      className="flex items-center gap-1 px-3 py-1.5 rounded-lg border font-semibold hover:opacity-85 disabled:opacity-50 shrink-0"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
                    >
                      <Upload size={12} /> Mark Uploaded
                    </button>
                  </div>
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      <RenameModal
        open={renameOpen}
        stageKey="to_be_uploaded"
        item={activeItem}
        activeVersion={activeItem?.versions?.[0]}
        onClose={() => setRenameOpen(false)}
        onSave={onRenameShortAndFile}
      />
    </div>
  );
}
