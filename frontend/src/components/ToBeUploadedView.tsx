import React, { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  BookOpen,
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
  Tag,
  Upload,
} from 'lucide-react';
import { RenameModal } from './RenameModal';
import type {
  AgentActivityEvent,
  AgentStatus,
  AIBrief,
  MetaData,
  PlaybackResult,
  ShortState,
  StylePreset,
  TaskItem,
} from '../types';

const STYLE_CHIP_OPTIONS = [
  'Curiosity Gap',
  'Direct How-To',
  'Story / Tension',
  'Hot Take',
  'Minimal / Ambient',
];

const REASON_TAG_OPTIONS = [
  'Spot on',
  'Too clickbaity',
  'Wrong angle',
  'Too wordy',
  'Off-brand',
];

interface ToBeUploadedViewProps {
  items: ShortState[];
  tasks: TaskItem[];
  activeAgent?: AgentStatus;
  presets: StylePreset[];
  defaultEffort: string;
  activityLog: AgentActivityEvent[];
  selectedShortId: string;
  onSelectShortId: (id: string) => void;
  onSyncDrive: () => Promise<void>;
  onEnsurePlayable: (stage: string, shortId: string, version: number) => Promise<PlaybackResult>;
  onSaveBrief: (shortId: string, brief: AIBrief) => Promise<void>;
  onRunAgent: (
    shortId: string,
    regenerationNote: string,
    brief: AIBrief,
    effortOverride: string,
    forceFresh: boolean
  ) => Promise<void>;
  onCopyPrompt: (shortId: string, regenerationNote: string) => Promise<string>;
  onDetectMeta: (shortId: string) => Promise<void>;
  onCancelTask: (taskId: string) => void;
  onSaveMeta: (
    shortId: string,
    meta: MetaData,
    markReady: boolean,
    reasonTags: string[]
  ) => Promise<void>;
  onMarkUploaded: (shortId: string, youtubeUrl: string) => Promise<void>;
  onRenameShortAndFile: (opts: {
    stageKey: string;
    oldShortId: string;
    displayName: string;
    newSlug: string;
    version?: number;
    newFileName?: string;
  }) => Promise<void>;
  onOpenBrandBrain: () => void;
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
  presets,
  defaultEffort,
  activityLog,
  selectedShortId,
  onSelectShortId,
  onSyncDrive,
  onEnsurePlayable,
  onSaveBrief,
  onRunAgent,
  onCopyPrompt,
  onDetectMeta,
  onCancelTask,
  onSaveMeta,
  onMarkUploaded,
  onRenameShortAndFile,
  onOpenBrandBrain,
  onOpenPath,
  onOpenExternalUrl,
}: ToBeUploadedViewProps) {
  const [filter, setFilter] = useState<'all' | 'pending' | 'done' | 'ready'>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [renameOpen, setRenameOpen] = useState(false);

  const [playback, setPlayback] = useState<PlaybackResult | null>(null);
  const [loadingVideo, setLoadingVideo] = useState(false);
  const [videoErr, setVideoErr] = useState('');

  const [draftMeta, setDraftMeta] = useState<MetaData | null>(null);
  const [tagsInput, setTagsInput] = useState('');
  const [regenInput, setRegenInput] = useState('');
  const [youtubeUrl, setYoutubeUrl] = useState('');
  const [rationaleOpen, setRationaleOpen] = useState(true);

  const [brief, setBrief] = useState<AIBrief>({
    presetId: 'default',
    angleNotes: '',
    scriptNotes: '',
    styleChips: [],
  });
  const [briefOpen, setBriefOpen] = useState(true);
  const [effort, setEffort] = useState(defaultEffort || '');
  const [stepsOpen, setStepsOpen] = useState(false);
  const [reasonTags, setReasonTags] = useState<string[]>([]);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [copiedKey, setCopiedKey] = useState('');

  const safeItems = items ?? [];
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
    setRegenInput('');
    setYoutubeUrl('');
    setReasonTags([]);
    const curBrief = activeItem?.aiBrief;
    setBrief({
      presetId: curBrief?.presetId || 'default',
      angleNotes: curBrief?.angleNotes || '',
      scriptNotes: curBrief?.scriptNotes || '',
      styleChips: [...(curBrief?.styleChips ?? [])],
    });
    setBriefOpen(!activeItem?.meta);
  }, [activeItem?.shortId]);

  useEffect(() => {
    setEffort(defaultEffort || '');
  }, [defaultEffort]);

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
      await onSaveMeta(activeItem.shortId, payload, markReady, reasonTags);
      setReasonTags([]);
      setNotice(
        markReady
          ? 'Saved metadata, synced Drive, logged to learnings.jsonl, and marked Ready.'
          : 'Saved metadata edits & feedback reasons.'
      );
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleSaveBrief = async () => {
    if (!activeItem) return;
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await onSaveBrief(activeItem.shortId, brief);
      setNotice('Saved AI Brief for this Short.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleRunAgent = async (regenNote: string, forceFresh = false) => {
    if (!activeItem) return;
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await onRunAgent(activeItem.shortId, regenNote, brief, effort, forceFresh);
      setRegenInput('');
      setNotice('Agent finished packaging meta.json and synced to Drive.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const toggleStyleChip = (chip: string) => {
    setBrief((prev) => {
      const cur = prev.styleChips ?? [];
      const exists = cur.includes(chip);
      return {
        ...prev,
        styleChips: exists ? cur.filter((c) => c !== chip) : [...cur, chip],
      };
    });
  };

  const toggleReasonTag = (tag: string) => {
    setReasonTags((prev) =>
      prev.includes(tag) ? prev.filter((t) => t !== tag) : [...prev, tag]
    );
  };

  const shortActivity = useMemo(
    () => (activityLog ?? []).filter((a) => a.shortId === activeItem?.shortId),
    [activityLog, activeItem?.shortId]
  );
  const safePresets = presets ?? [];
  const activePreset = safePresets.find((p) => p.id === brief.presetId);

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
            <code>{activeAgent?.id || 'agy'}</code> to generate titles, descriptions, tags, and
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
              placeholder="Search titles, slugs, tags..."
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
                  <span className={`text-[10px] px-1.5 py-0.5 rounded-full font-medium shrink-0 ${badge.cls}`}>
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

      {/* Main Split: Video Preview + AI Packaging Editor */}
      {activeItem && (
        <div className="flex-1 flex flex-col lg:flex-row min-w-0 min-h-0">
          {/* Center Video + Agent Controls */}
          <div className="flex-1 flex flex-col p-4 min-w-0 min-h-0">
            <div className="flex flex-wrap items-center justify-between pb-3 gap-2">
              <div className="flex items-center gap-2 min-w-0">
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
                      className="p-1 rounded border hover:opacity-85 shrink-0"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      title="Rename Short title, folder slug, or filename"
                    >
                      <Pencil size={12} />
                    </button>
                  </div>
                  <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    Approved v{activeItem.approvedVersion || 1} ({activeItem.editor || 'editor'})
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-1.5 shrink-0">
                <button
                  type="button"
                  onClick={onOpenBrandBrain}
                  className="flex items-center gap-1 px-2.5 py-1 rounded-lg border text-xs hover:opacity-85"
                  style={{
                    background: 'var(--accent-soft)',
                    borderColor: 'var(--accent)',
                    color: 'var(--accent)',
                  }}
                  title="Edit Channel DNA, Reference Titles, Format Presets & Learnings"
                >
                  <BookOpen size={13} /> Brand Brain
                </button>
                {playback?.localPath && (
                  <button
                    type="button"
                    onClick={() => onOpenPath(playback.localPath)}
                    className="flex items-center gap-1 px-2.5 py-1 rounded-lg border text-xs hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Open cached file in Explorer to drag into YouTube Studio"
                  >
                    <FolderOpen size={13} /> Open File
                  </button>
                )}
                {activeItem.driveFolderUrl && (
                  <button
                    type="button"
                    onClick={() => onOpenExternalUrl(activeItem.driveFolderUrl!)}
                    className="flex items-center gap-1 px-2.5 py-1 rounded-lg border text-xs hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <ExternalLink size={13} /> Drive
                  </button>
                )}
              </div>
            </div>

            <div
              className="flex-1 rounded-2xl border flex items-center justify-center overflow-hidden min-h-[190px]"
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
                  key={playback.url}
                  src={playback.url}
                  controls
                  playsInline
                  className="max-h-full max-w-full rounded-xl"
                />
              )}
            </div>

            {/* Collapsible Pre-Run Creative Brief (Steers Run 1 & Refinements) */}
            <div
              className="mt-2.5 rounded-xl border text-xs"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <div className="flex items-center justify-between px-3 py-2">
                <button
                  type="button"
                  onClick={() => setBriefOpen((o) => !o)}
                  className="flex items-center gap-1.5 font-semibold text-left"
                >
                  {briefOpen ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
                  <span>AI Brief &amp; Preset</span>
                  {activePreset && activePreset.id !== 'default' && (
                    <span
                      className="text-[10px] px-1.5 py-0.5 rounded-full font-normal"
                      style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
                    >
                      {activePreset.name}
                    </span>
                  )}
                  {activeItem.lastConversationId && (
                    <span className="text-[10px] px-1.5 py-0.5 rounded-full bg-emerald-500/15 text-emerald-400 font-normal">
                      Session Resumable
                    </span>
                  )}
                </button>
                {briefOpen && (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={handleSaveBrief}
                    className="flex items-center gap-1 px-2 py-0.5 rounded border text-[11px] hover:opacity-85 disabled:opacity-50"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    <Save size={10} /> Save Brief
                  </button>
                )}
              </div>

              {briefOpen && (
                <div
                  className="px-3 pb-3 pt-1.5 border-t space-y-2"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                    <select
                      value={brief.presetId || 'default'}
                      onChange={(e) => setBrief({ ...brief, presetId: e.target.value })}
                      className="px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      title={activePreset?.description || 'Choose packaging format preset'}
                    >
                      {safePresets.length === 0 ? (
                        <option value="default">Channel Default</option>
                      ) : (
                        safePresets.map((p) => (
                          <option key={p.id} value={p.id}>
                            Format: {p.name}
                          </option>
                        ))
                      )}
                    </select>

                    <input
                      type="text"
                      value={brief.angleNotes || ''}
                      onChange={(e) => setBrief({ ...brief, angleNotes: e.target.value })}
                      placeholder="Angle / Hook goal (e.g. Focus on the 0:14 pause cut)..."
                      className="px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </div>

                  <div className="flex flex-wrap items-center gap-1">
                    {STYLE_CHIP_OPTIONS.map((chip) => {
                      const active = (brief.styleChips ?? []).includes(chip);
                      return (
                        <button
                          key={chip}
                          type="button"
                          onClick={() => toggleStyleChip(chip)}
                          className="px-2 py-0.5 rounded-full border text-[10px] transition-colors"
                          style={{
                            background: active ? 'var(--accent-soft)' : 'var(--bg-app)',
                            borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                            color: active ? 'var(--accent)' : 'var(--text-muted)',
                          }}
                        >
                          {chip}
                        </button>
                      );
                    })}
                  </div>

                  <textarea
                    rows={2}
                    value={brief.scriptNotes || ''}
                    onChange={(e) => setBrief({ ...brief, scriptNotes: e.target.value })}
                    placeholder="Optional script, spoken key quote, guest handle, or sponsor link..."
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>
              )}
            </div>

            {/* Agent Trigger Bar */}
            <div className="pt-2.5 flex flex-wrap items-center gap-2 text-xs">
              {!isRunning ? (
                <>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => handleRunAgent('')}
                    className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-50"
                    style={{ background: 'var(--accent)' }}
                  >
                    <Sparkles size={13} />
                    {draftMeta
                      ? activeItem.lastConversationId
                        ? `Re-run / Refine (${activeAgent?.id || 'agy'})`
                        : `Re-run ${activeAgent?.id || 'agy'}`
                      : `Run Agent (${activeAgent?.id || 'agy'})`}
                  </button>

                  <select
                    value={effort}
                    onChange={(e) => setEffort(e.target.value)}
                    className="px-2 py-2 rounded-lg border outline-none text-[11px]"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Reasoning Effort (--effort): Low is fastest, High is deepest"
                  >
                    <option value="">Effort: Default</option>
                    <option value="low">Effort: Low (Fast)</option>
                    <option value="medium">Effort: Medium</option>
                    <option value="high">Effort: High</option>
                    <option value="xhigh">Effort: X-High</option>
                  </select>

                  {activeItem.lastConversationId && (
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => handleRunAgent('', true)}
                      className="flex items-center gap-1 px-2.5 py-2 rounded-lg border hover:opacity-85 disabled:opacity-50"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      title="Start a brand-new session ignoring prior conversation memory"
                    >
                      <RotateCcw size={12} /> Fresh Pass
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
                    await onSaveBrief(activeItem.shortId, brief);
                    const prompt = await onCopyPrompt(activeItem.shortId, regenInput);
                    await copyWithFeedback('prompt', prompt);
                    setNotice('Saved AI Brief, prepared context.json & copied full prompt.');
                  } catch (e: any) {
                    setError(e?.message || String(e));
                  }
                }}
                className="flex items-center gap-1.5 px-3 py-2 rounded-lg border hover:opacity-85"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                title="Write context.json and copy prompt for an existing terminal session"
              >
                {copiedKey === 'prompt' ? (
                  <Check size={13} className="text-emerald-400" />
                ) : (
                  <ClipboardCopy size={13} />
                )}
                {copiedKey === 'prompt' ? 'Prompt Copied' : 'Copy Prompt'}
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
                className="flex items-center gap-1.5 px-3 py-2 rounded-lg border hover:opacity-85"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                title="Pick up meta.json written manually by an open agy terminal"
              >
                <FileSearch size={13} /> Detect meta.json
              </button>
            </div>

            {/* Live Streamed Progress & Expandable Steps Feed */}
            {(isRunning || shortActivity.length > 0) && (
              <div
                className="mt-2 rounded-xl border px-3 py-2 text-[11px]"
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
                        'Waiting for agent steps...'}
                    </span>
                  </div>
                  {shortActivity.length > 0 && (
                    <button
                      type="button"
                      onClick={() => setStepsOpen((o) => !o)}
                      className="text-[10px] px-1.5 py-0.5 rounded border shrink-0 hover:opacity-85"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      {stepsOpen ? 'Hide Steps' : `Live Steps (${shortActivity.length})`}
                    </button>
                  )}
                </div>

                {stepsOpen && shortActivity.length > 0 && (
                  <div
                    className="mt-2 pt-1.5 border-t max-h-28 overflow-y-auto space-y-1 font-mono text-[10px]"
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

          {/* Right AI Review & YouTube Studio Copy Cockpit */}
          <div
            className="w-full lg:w-[430px] border-t lg:border-t-0 lg:border-l p-4 space-y-3 overflow-y-auto shrink-0 text-xs"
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
                  Click <strong>Run Agent</strong> to inspect the cached video natively, check your
                  YouTube Analytics + <code>learnings.jsonl</code>, and generate 3 title choices,
                  description, tags, and a pinned comment.
                </p>
              </div>
            ) : (
              <div className="space-y-3">
                {/* 3 Clickable Title Cards */}
                <div className="space-y-1.5">
                  <div className="text-[11px] font-semibold" style={{ color: 'var(--text-muted)' }}>
                    Title Options ({draftMeta.titles.length})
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
                              : len > 70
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

                {/* Description + Copy */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between">
                    <label className="font-medium">Description</label>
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
                    rows={4}
                    value={draftMeta.description}
                    onChange={(e) => setDraftMeta({ ...draftMeta, description: e.target.value })}
                    className="w-full p-2.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                {/* Tags + Copy */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between">
                    <label className="font-medium">Tags (comma-separated)</label>
                    <button
                      type="button"
                      onClick={() => copyWithFeedback('tags', tagsInput)}
                      className="flex items-center gap-1 px-2 py-0.5 rounded border text-[11px] hover:opacity-85"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      {copiedKey === 'tags' ? <Check size={11} className="text-emerald-400" /> : <ClipboardCopy size={11} />}
                      {copiedKey === 'tags' ? 'Copied' : 'Copy Tags'}
                    </button>
                  </div>
                  <input
                    type="text"
                    value={tagsInput}
                    onChange={(e) => setTagsInput(e.target.value)}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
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

                {/* Regenerate with Feedback */}
                <div className="flex items-center gap-1.5">
                  <input
                    type="text"
                    value={regenInput}
                    onChange={(e) => setRegenInput(e.target.value)}
                    placeholder="Feedback to regenerate (e.g. punchier hook)..."
                    className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    disabled={busy || isRunning || !regenInput.trim()}
                    onClick={() => handleRunAgent(regenInput)}
                    className="px-2.5 py-1.5 rounded-lg border font-medium hover:opacity-85 disabled:opacity-45 shrink-0"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    Regenerate
                  </button>
                </div>

                {/* Feedback Reason Pills (logged into learnings.jsonl) */}
                <div className="space-y-1">
                  <div className="flex items-center gap-1 text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    <Tag size={10} /> Why did you pick / edit this? (Optional — teaches future runs)
                  </div>
                  <div className="flex flex-wrap gap-1">
                    {REASON_TAG_OPTIONS.map((tag) => {
                      const active = reasonTags.includes(tag);
                      return (
                        <button
                          key={tag}
                          type="button"
                          onClick={() => toggleReasonTag(tag)}
                          className="px-2 py-0.5 rounded-full border text-[10px] transition-colors"
                          style={{
                            background: active ? 'var(--accent-soft)' : 'var(--bg-card)',
                            borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                            color: active ? 'var(--accent)' : 'var(--text-muted)',
                          }}
                        >
                          {tag}
                        </button>
                      );
                    })}
                  </div>
                </div>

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
