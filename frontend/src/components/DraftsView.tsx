import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  ClipboardCopy,
  Download,
  ExternalLink,
  Film,
  FolderOpen,
  FolderPlus,
  HardDrive,
  MessageSquarePlus,
  Pencil,
  Plus,
  RefreshCw,
  Scissors,
  Search,
  Send,
  Trash2,
  Upload,
} from 'lucide-react';
import { RenameModal } from './RenameModal';
import type {
  FeedbackNote,
  FeedbackResult,
  LooseFile,
  PipelineSnapshot,
  PlaybackResult,
  ShortState,
} from '../types';

interface DraftsViewProps {
  pipeline: PipelineSnapshot;
  driveConnected: boolean;
  selectedShortId: string;
  onSelectShortId: (id: string) => void;
  onSyncDrive: () => Promise<void>;
  onWrapLoose: (looseFileId: string, editor: string, desiredSlug: string) => Promise<void>;
  onAttachLoose: (looseFileId: string, targetShortId: string) => Promise<void>;
  onEnsurePlayable: (stage: string, shortId: string, version: number) => Promise<PlaybackResult>;
  onRequestChanges: (
    shortId: string,
    version: number,
    summary: string,
    notes: FeedbackNote[]
  ) => Promise<FeedbackResult>;
  onApproveDraft: (shortId: string, winningVersion: number) => Promise<void>;
  onUploadNextVersion: (shortId: string) => Promise<void>;
  onRenameShortAndFile: (opts: {
    stageKey: string;
    oldShortId: string;
    displayName: string;
    newSlug: string;
    version?: number;
    newFileName?: string;
  }) => Promise<void>;
  onSplitVideoToShort: (sourceShortId: string, version: number, newSlug: string) => Promise<void>;
  onSplitBatchFolder: (sourceShortId: string) => Promise<void>;
  onConfirmSingleShort: (shortId: string) => Promise<void>;
  onOpenPath: (path: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onJumpToSetup: () => void;
}

function formatSec(sec: number): string {
  const s = Math.max(0, Math.floor(sec));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const rem = s % 60;
  if (h > 0) return `${h}:${String(m).padStart(2, '0')}:${String(rem).padStart(2, '0')}`;
  return `${m}:${String(rem).padStart(2, '0')}`;
}

function formatSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '';
  const mb = bytes / (1024 * 1024);
  return `${mb.toFixed(1)} MB`;
}

export function DraftsView({
  pipeline,
  driveConnected,
  selectedShortId,
  onSelectShortId,
  onSyncDrive,
  onWrapLoose,
  onAttachLoose,
  onEnsurePlayable,
  onRequestChanges,
  onApproveDraft,
  onUploadNextVersion,
  onRenameShortAndFile,
  onSplitVideoToShort,
  onSplitBatchFolder,
  onConfirmSingleShort,
  onOpenPath,
  onOpenExternalUrl,
  onJumpToSetup,
}: DraftsViewProps) {
  const [filter, setFilter] = useState<'all' | 'needs_review' | 'changes_requested'>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [renameOpen, setRenameOpen] = useState(false);
  const [splitPromptOpen, setSplitPromptOpen] = useState(false);
  const [splitSlug, setSplitSlug] = useState('');
  const [selectedVersion, setSelectedVersion] = useState<number>(0);
  const [playback, setPlayback] = useState<PlaybackResult | null>(null);
  const [loadingVideo, setLoadingVideo] = useState(false);
  const [videoError, setVideoError] = useState('');
  const [currentTime, setCurrentTime] = useState(0);

  const [summary, setSummary] = useState('');
  const [notes, setNotes] = useState<FeedbackNote[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [actionError, setActionError] = useState('');
  const [copyMessage, setCopyMessage] = useState('');
  const [copied, setCopied] = useState(false);
  const [confirmApprove, setConfirmApprove] = useState(false);

  const [looseActionBusy, setLooseActionBusy] = useState('');
  const [looseSlugs, setLooseSlugs] = useState<Record<string, string>>({});
  const [looseTargets, setLooseTargets] = useState<Record<string, string>>({});

  const videoRef = useRef<HTMLVideoElement | null>(null);

  const draftsList = pipeline?.drafts ?? [];
  const looseList = pipeline?.looseDrafts ?? [];

  const filteredDrafts = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return draftsList.filter((d) => {
      if (filter === 'needs_review' && d.stage !== 'draft_needs_review') return false;
      if (filter === 'changes_requested' && d.stage !== 'draft_changes_requested') return false;
      if (!q) return true;
      if (d.shortId.toLowerCase().includes(q)) return true;
      if ((d.displayName || '').toLowerCase().includes(q)) return true;
      if (d.editor.toLowerCase().includes(q)) return true;
      if ((d.versions ?? []).some((v) => v.fileName.toLowerCase().includes(q))) return true;
      if (
        (d.feedbackRounds ?? []).some(
          (r) =>
            r.summary.toLowerCase().includes(q) ||
            (r.notes ?? []).some((n) => n.text.toLowerCase().includes(q))
        )
      ) {
        return true;
      }
      return false;
    });
  }, [draftsList, filter, searchQuery]);

  const activeDraft: ShortState | undefined = useMemo(() => {
    return (
      draftsList.find((d) => d.shortId === selectedShortId) ??
      filteredDrafts[0] ??
      draftsList[0]
    );
  }, [draftsList, filteredDrafts, selectedShortId]);

  useEffect(() => {
    if (activeDraft && activeDraft.shortId !== selectedShortId) {
      onSelectShortId(activeDraft.shortId);
    }
  }, [activeDraft, selectedShortId, onSelectShortId]);

  useEffect(() => {
    if (!activeDraft) {
      setSelectedVersion(0);
      setPlayback(null);
      return;
    }
    setSelectedVersion(activeDraft.latestVersion);
    setSummary('');
    setNotes([]);
    setCopyMessage('');
    setCopied(false);
    setActionError('');
    setConfirmApprove(false);
    setSplitPromptOpen(false);
    setSplitSlug('');
  }, [activeDraft?.shortId]);

  useEffect(() => {
    if (!activeDraft || selectedVersion <= 0) {
      setPlayback(null);
      return;
    }
    let cancelled = false;
    setLoadingVideo(true);
    setVideoError('');
    setPlayback(null);

    onEnsurePlayable('drafts', activeDraft.shortId, selectedVersion)
      .then((res) => {
        if (!cancelled) {
          setPlayback(res);
          setCurrentTime(0);
        }
      })
      .catch((err: any) => {
        if (!cancelled) setVideoError(err?.message || String(err));
      })
      .finally(() => {
        if (!cancelled) setLoadingVideo(false);
      });

    return () => {
      cancelled = true;
    };
  }, [activeDraft?.shortId, selectedVersion, onEnsurePlayable]);

  // Keyboard shortcuts for review scrubbing when not typing inside inputs.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName?.toLowerCase();
      if (tag === 'input' || tag === 'textarea' || tag === 'select') return;
      const vid = videoRef.current;
      if (!vid) return;
      if (e.code === 'Space') {
        e.preventDefault();
        if (vid.paused) vid.play();
        else vid.pause();
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault();
        vid.currentTime = Math.max(0, vid.currentTime - 5);
      } else if (e.key === 'ArrowRight') {
        e.preventDefault();
        vid.currentTime = Math.min(vid.duration || vid.currentTime + 5, vid.currentTime + 5);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const handleAddTimestampNote = () => {
    const sec = Math.floor(videoRef.current?.currentTime ?? currentTime);
    setNotes((prev) => [
      ...prev,
      { timestampSec: sec, timestampLabel: formatSec(sec), text: '' },
    ]);
  };

  const handleCopyText = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  };

  const handleSubmitChanges = async () => {
    if (!activeDraft) return;
    setActionError('');
    setSubmitting(true);
    try {
      const res = await onRequestChanges(
        activeDraft.shortId,
        selectedVersion || activeDraft.latestVersion,
        summary,
        notes
      );
      setCopyMessage(res.copyMessage);
      setSummary('');
      setNotes([]);
      await handleCopyText(res.copyMessage);
    } catch (err: any) {
      setActionError(err?.message || String(err));
    } finally {
      setSubmitting(false);
    }
  };

  const handleApprove = async () => {
    if (!activeDraft) return;
    setActionError('');
    setSubmitting(true);
    try {
      await onApproveDraft(activeDraft.shortId, selectedVersion || activeDraft.latestVersion);
      setConfirmApprove(false);
    } catch (err: any) {
      setActionError(err?.message || String(err));
    } finally {
      setSubmitting(false);
    }
  };

  const renderLooseCard = (lf: LooseFile) => {
    const defaultSlug = lf.name.replace(/\.[^.]+$/, '');
    const slugVal = looseSlugs[lf.driveFileId] ?? defaultSlug;
    const attachTarget = looseTargets[lf.driveFileId] ?? (draftsList[0]?.shortId || '');
    const isBusy = looseActionBusy === lf.driveFileId;

    return (
      <div
        key={lf.driveFileId}
        className="rounded-xl border p-2.5 space-y-2 text-[11px]"
        style={{ background: 'var(--accent-soft)', borderColor: 'var(--accent)' }}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="font-semibold truncate">{lf.name}</span>
          <span className="opacity-75 shrink-0">{lf.editor}</span>
        </div>

        <div className="flex items-center gap-1.5">
          <input
            type="text"
            value={slugVal}
            onChange={(e) =>
              setLooseSlugs((p) => ({ ...p, [lf.driveFileId]: e.target.value }))
            }
            placeholder="short-slug"
            className="flex-1 min-w-0 px-2 py-1 rounded border text-[11px] outline-none"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          />
          <button
            type="button"
            disabled={isBusy}
            onClick={async () => {
              setLooseActionBusy(lf.driveFileId);
              setActionError('');
              try {
                await onWrapLoose(lf.driveFileId, lf.editor, slugVal);
              } catch (err: any) {
                setActionError(err?.message || String(err));
              } finally {
                setLooseActionBusy('');
              }
            }}
            className="flex items-center gap-1 px-2 py-1 rounded text-white font-medium hover:opacity-90 disabled:opacity-50 shrink-0"
            style={{ background: 'var(--accent)' }}
            title="Wrap into a new <slug>/v1.mp4 Short folder"
          >
            <FolderPlus size={12} /> New Short
          </button>
        </div>

        {draftsList.length > 0 && (
          <div className="flex items-center gap-1.5">
            <select
              value={attachTarget}
              onChange={(e) =>
                setLooseTargets((p) => ({ ...p, [lf.driveFileId]: e.target.value }))
              }
              className="flex-1 min-w-0 px-2 py-1 rounded border text-[11px] outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              {draftsList.map((d) => (
                <option key={d.shortId} value={d.shortId}>
                  Attach as v{d.latestVersion + 1} → {d.shortId}
                </option>
              ))}
            </select>
            <button
              type="button"
              disabled={isBusy || !attachTarget}
              onClick={async () => {
                setLooseActionBusy(lf.driveFileId);
                setActionError('');
                try {
                  await onAttachLoose(lf.driveFileId, attachTarget);
                } catch (err: any) {
                  setActionError(err?.message || String(err));
                } finally {
                  setLooseActionBusy('');
                }
              }}
              className="px-2 py-1 rounded border hover:opacity-85 disabled:opacity-50 shrink-0"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              Attach
            </button>
          </div>
        )}
      </div>
    );
  };

  if (!driveConnected && draftsList.length === 0 && looseList.length === 0) {
    return (
      <div className="h-full flex items-center justify-center p-8">
        <div
          className="max-w-md rounded-2xl border p-6 text-center space-y-3"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <Film size={24} className="mx-auto" style={{ color: 'var(--accent)' }} />
          <h2 className="text-base font-semibold">Connect Google Drive to Review Drafts</h2>
          <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
            Once Drive is connected, editor cuts uploaded into <code>drafts/&lt;editor&gt;/</code> sync here with instant on-demand playback and timestamp feedback.
          </p>
          <button
            type="button"
            onClick={onJumpToSetup}
            className="px-4 py-2 rounded-lg text-xs font-medium text-white hover:opacity-90"
            style={{ background: 'var(--accent)' }}
          >
            Go to Setup &amp; Drive
          </button>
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
        <div
          className="p-3 border-b space-y-2"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold">Drafts ({draftsList.length})</span>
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
              placeholder="Search titles, slugs, filenames..."
              className="w-full pl-7 pr-2.5 py-1 rounded-lg border text-[11px] outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          <div className="flex items-center gap-1 text-[10px]">
            {(
              [
                ['all', 'All'],
                ['needs_review', 'Needs Review'],
                ['changes_requested', 'Changes'],
              ] as const
            ).map(([key, lbl]) => (
              <button
                key={key}
                type="button"
                onClick={() => setFilter(key)}
                className="flex-1 py-1 rounded border font-medium transition-colors"
                style={{
                  background: filter === key ? 'var(--bg-card)' : 'transparent',
                  borderColor: filter === key ? 'var(--border-main)' : 'transparent',
                  color: filter === key ? 'var(--text-main)' : 'var(--text-muted)',
                }}
              >
                {lbl}
              </button>
            ))}
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-2.5 space-y-2">
          {looseList.length > 0 && (
            <div className="space-y-1.5 pb-1">
              <div className="text-[10px] font-semibold uppercase tracking-wider px-1" style={{ color: 'var(--accent)' }}>
                Loose Videos ({looseList.length})
              </div>
              {looseList.map(renderLooseCard)}
            </div>
          )}

          {filteredDrafts.length === 0 ? (
            <div className="py-10 px-3 text-center text-xs" style={{ color: 'var(--text-muted)' }}>
              No drafts in this filter. Drop cuts into Drive <code>drafts/</code> and click Sync.
            </div>
          ) : (
            filteredDrafts.map((d) => {
              const selected = activeDraft?.shortId === d.shortId;
              const latest = d.versions[d.versions.length - 1];
              const isNeedsReview = d.stage === 'draft_needs_review';
              return (
                <button
                  key={d.shortId}
                  type="button"
                  onClick={() => onSelectShortId(d.shortId)}
                  className="w-full text-left rounded-xl border p-2.5 space-y-1.5 transition-colors"
                  style={{
                    background: selected ? 'var(--bg-card)' : 'var(--bg-app)',
                    borderColor: selected ? 'var(--accent)' : 'var(--border-main)',
                  }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="min-w-0">
                      <div className="text-xs font-semibold truncate">
                        {d.displayName || d.shortId}
                      </div>
                      {d.displayName && (
                        <div className="text-[10px] font-mono truncate" style={{ color: 'var(--text-muted)' }}>
                          {d.shortId}
                        </div>
                      )}
                    </div>
                    <span
                      className={`text-[10px] px-1.5 py-0.5 rounded-full font-medium shrink-0 ${
                        isNeedsReview
                          ? 'bg-amber-500/15 text-amber-400'
                          : 'bg-violet-500/15 text-violet-300'
                      }`}
                    >
                      {isNeedsReview ? 'Needs Review' : 'Changes'}
                    </span>
                  </div>
                  <div
                    className="flex items-center justify-between text-[11px]"
                    style={{ color: 'var(--text-muted)' }}
                  >
                    <span>
                      {d.editor} · v{d.latestVersion}
                    </span>
                    <span className="flex items-center gap-1">
                      {latest?.cached && (
                        <span className="text-emerald-400 flex items-center gap-0.5" title="Cached locally">
                          <HardDrive size={10} /> Cached
                        </span>
                      )}
                      {latest?.sizeBytes ? <span>{formatSize(latest.sizeBytes)}</span> : null}
                    </span>
                  </div>
                </button>
              );
            })
          )}
        </div>
      </div>

      {/* Main Player + Revision Panel */}
      {!activeDraft ? (
        <div className="flex-1 flex items-center justify-center p-6 text-xs" style={{ color: 'var(--text-muted)' }}>
          Select a draft on the left to stream and review it.
        </div>
      ) : (
        <div className="flex-1 flex flex-col lg:flex-row min-w-0 min-h-0">
          {/* Center Video Player Column */}
          <div className="flex-1 flex flex-col p-4 min-w-0 min-h-0">
            <div className="flex flex-wrap items-center justify-between gap-2 pb-3">
              <div className="flex items-center gap-2 min-w-0">
                <h2 className="text-sm font-semibold truncate">
                  {activeDraft.displayName || activeDraft.shortId}
                </h2>
                {activeDraft.displayName && (
                  <span
                    className="text-[10px] font-mono px-1.5 py-0.5 rounded border truncate max-w-[160px]"
                    style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                  >
                    {activeDraft.shortId}
                  </span>
                )}
                <button
                  type="button"
                  onClick={() => setRenameOpen(true)}
                  className="p-1 rounded border hover:opacity-85 shrink-0"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  title="Rename Short title, folder slug, or video filename"
                >
                  <Pencil size={12} />
                </button>
                <span
                  className="text-[11px] px-2 py-0.5 rounded-full border shrink-0"
                  style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                >
                  {activeDraft.editor}
                </span>
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                {activeDraft.versions.map((v) => {
                  const active = v.version === selectedVersion;
                  return (
                    <button
                      key={v.version}
                      type="button"
                      onClick={() => setSelectedVersion(v.version)}
                      className="flex items-center gap-1 px-2.5 py-1 rounded-lg border text-xs font-medium"
                      style={{
                        background: active ? 'var(--accent-soft)' : 'var(--bg-card)',
                        borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      }}
                      title={v.fileName}
                    >
                      <span>v{v.version}</span>
                      {v.cached && <span className="w-1.5 h-1.5 rounded-full bg-emerald-400" />}
                    </button>
                  );
                })}

                {activeDraft.versions.length > 1 && (
                  <button
                    type="button"
                    onClick={() => {
                      const cur = activeDraft.versions.find((v) => v.version === selectedVersion);
                      setSplitSlug(
                        (cur?.fileName || '').replace(/\.[^.]+$/, '').replace(/[_-]?v\d+$/i, '')
                      );
                      setSplitPromptOpen((o) => !o);
                    }}
                    className="flex items-center gap-1 px-2 py-1 rounded-lg border text-xs hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Split this cut out into its own separate Short folder"
                  >
                    <Scissors size={12} />
                  </button>
                )}

                <button
                  type="button"
                  disabled={submitting}
                  onClick={async () => {
                    setActionError('');
                    setSubmitting(true);
                    try {
                      await onUploadNextVersion(activeDraft.shortId);
                    } catch (err: any) {
                      setActionError(err?.message || String(err));
                    } finally {
                      setSubmitting(false);
                    }
                  }}
                  className="flex items-center gap-1 px-2.5 py-1 rounded-lg border text-xs font-medium hover:opacity-85 disabled:opacity-50"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  title="Upload a local cut directly as the next version"
                >
                  <Upload size={12} /> + v{(activeDraft.latestVersion || 0) + 1}
                </button>

                {playback?.localPath && (
                  <button
                    type="button"
                    onClick={() => onOpenPath(playback.localPath)}
                    className="p-1.5 rounded-lg border hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Reveal cached video file in Explorer"
                  >
                    <FolderOpen size={13} />
                  </button>
                )}

                {activeDraft.driveFolderUrl && (
                  <button
                    type="button"
                    onClick={() => onOpenExternalUrl(activeDraft.driveFolderUrl!)}
                    className="p-1.5 rounded-lg border hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Open Short folder in Google Drive"
                  >
                    <ExternalLink size={13} />
                  </button>
                )}
              </div>
            </div>

            {/* Batch multi-Short folder warning or manual split prompt */}
            {activeDraft.hasDistinctGroups && !activeDraft.singleShortConfirmed && (
              <div
                className="mb-2.5 rounded-xl border p-2.5 flex flex-wrap items-center justify-between gap-2 text-xs"
                style={{ background: 'var(--accent-soft)', borderColor: 'var(--accent)' }}
              >
                <div>
                  <span className="font-semibold">Multiple distinct video names detected in this folder.</span>{' '}
                  <span style={{ color: 'var(--text-muted)' }}>
                    Are these different Shorts or versions of one Short?
                  </span>
                </div>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={submitting}
                    onClick={async () => {
                      setActionError('');
                      setSubmitting(true);
                      try {
                        await onSplitBatchFolder(activeDraft.shortId);
                      } catch (err: any) {
                        setActionError(err?.message || String(err));
                      } finally {
                        setSubmitting(false);
                      }
                    }}
                    className="px-2.5 py-1 rounded-lg text-white font-medium hover:opacity-90"
                    style={{ background: 'var(--accent)' }}
                  >
                    Group &amp; Split into Separate Shorts
                  </button>
                  <button
                    type="button"
                    disabled={submitting}
                    onClick={async () => {
                      setActionError('');
                      setSubmitting(true);
                      try {
                        await onConfirmSingleShort(activeDraft.shortId);
                      } catch (err: any) {
                        setActionError(err?.message || String(err));
                      } finally {
                        setSubmitting(false);
                      }
                    }}
                    className="px-2.5 py-1 rounded-lg border hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    Keep as 1 Short
                  </button>
                </div>
              </div>
            )}

            {splitPromptOpen && (
              <div
                className="mb-2.5 rounded-xl border p-2.5 flex flex-wrap items-center gap-2 text-xs"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
              >
                <span className="font-medium">Extract v{selectedVersion} to new Short slug:</span>
                <input
                  type="text"
                  value={splitSlug}
                  onChange={(e) => setSplitSlug(e.target.value)}
                  placeholder="new-short-slug"
                  className="flex-1 min-w-[140px] px-2.5 py-1 rounded-lg border font-mono outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
                <button
                  type="button"
                  disabled={submitting}
                  onClick={async () => {
                    setActionError('');
                    setSubmitting(true);
                    try {
                      await onSplitVideoToShort(activeDraft.shortId, selectedVersion, splitSlug);
                      setSplitPromptOpen(false);
                    } catch (err: any) {
                      setActionError(err?.message || String(err));
                    } finally {
                      setSubmitting(false);
                    }
                  }}
                  className="px-2.5 py-1 rounded-lg text-white font-medium hover:opacity-90"
                  style={{ background: 'var(--accent)' }}
                >
                  Split Cut
                </button>
                <button
                  type="button"
                  onClick={() => setSplitPromptOpen(false)}
                  className="px-2 py-1 rounded-lg border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  Cancel
                </button>
              </div>
            )}

            {/* Video Container */}
            <div
              className="flex-1 rounded-2xl border flex items-center justify-center overflow-hidden relative min-h-[280px]"
              style={{ background: '#050508', borderColor: 'var(--border-main)' }}
            >
              {loadingVideo && (
                <div className="text-center space-y-2 p-4 text-xs" style={{ color: 'var(--text-muted)' }}>
                  <Download size={22} className="mx-auto animate-bounce" style={{ color: 'var(--accent)' }} />
                  <div>Caching v{selectedVersion} from Google Drive...</div>
                  <div className="text-[11px] opacity-75">Live progress is shown in the title bar</div>
                </div>
              )}

              {!loadingVideo && videoError && (
                <div className="max-w-sm text-center space-y-2 p-4 text-xs text-rose-300">
                  <AlertTriangle size={20} className="mx-auto" />
                  <div>{videoError}</div>
                </div>
              )}

              {!loadingVideo && !videoError && playback && (
                <video
                  ref={videoRef}
                  key={playback.url}
                  src={playback.url}
                  controls
                  playsInline
                  onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
                  className="max-h-full max-w-full rounded-xl"
                />
              )}
            </div>

            <div
              className="flex items-center justify-between pt-2 text-[11px]"
              style={{ color: 'var(--text-muted)' }}
            >
              <span>
                Shortcuts: <code>Space</code> Play/Pause · <code>← / →</code> ±5s · Current:{' '}
                <strong style={{ color: 'var(--text-main)' }}>{formatSec(currentTime)}</strong>
              </span>
              {playback && (
                <span>
                  {playback.fileName} · {playback.cacheHit ? 'Loaded from SSD cache' : 'Freshly cached'}
                </span>
              )}
            </div>
          </div>

          {/* Right Feedback & Promotion Rail */}
          <div
            className="w-full lg:w-96 border-t lg:border-t-0 lg:border-l flex flex-col p-4 space-y-3 overflow-y-auto shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
          >
            <div className="flex items-center justify-between">
              <h3 className="text-xs font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                Review &amp; Feedback (v{selectedVersion})
              </h3>
              <button
                type="button"
                onClick={handleAddTimestampNote}
                className="flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium text-white hover:opacity-90"
                style={{ background: 'var(--accent)' }}
              >
                <MessageSquarePlus size={13} /> + Note at {formatSec(currentTime)}
              </button>
            </div>

            {actionError && (
              <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2.5 text-[11px] text-rose-300">
                {actionError}
              </div>
            )}

            {copyMessage && (
              <div
                className="rounded-xl border p-2.5 space-y-2 text-[11px]"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
              >
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-emerald-400 flex items-center gap-1">
                    <CheckCircle2 size={13} /> Saved `feedback.md` to Drive
                  </span>
                  <button
                    type="button"
                    onClick={() => handleCopyText(copyMessage)}
                    className="flex items-center gap-1 px-2 py-0.5 rounded border font-medium hover:opacity-85"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    {copied ? <Check size={11} className="text-emerald-400" /> : <ClipboardCopy size={11} />}
                    {copied ? 'Copied!' : 'Copy Feedback Message'}
                  </button>
                </div>
                <pre
                  className="whitespace-pre-wrap text-[10px] p-2 rounded border max-h-28 overflow-y-auto"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                >
                  {copyMessage}
                </pre>
              </div>
            )}

            {/* Timestamped notes composer */}
            <div className="space-y-2">
              {notes.map((n, idx) => (
                <div
                  key={idx}
                  className="flex items-start gap-1.5 rounded-lg border p-2"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <button
                    type="button"
                    onClick={() => {
                      if (videoRef.current) videoRef.current.currentTime = n.timestampSec;
                    }}
                    className="px-1.5 py-0.5 rounded text-[11px] font-mono shrink-0"
                    style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
                    title="Jump video to this timestamp"
                  >
                    {n.timestampLabel}
                  </button>
                  <input
                    type="text"
                    value={n.text}
                    placeholder="What should the editor change here?"
                    onChange={(e) =>
                      setNotes((prev) =>
                        prev.map((item, i) => (i === idx ? { ...item, text: e.target.value } : item))
                      )
                    }
                    className="flex-1 min-w-0 bg-transparent text-xs outline-none"
                  />
                  <button
                    type="button"
                    onClick={() => setNotes((prev) => prev.filter((_, i) => i !== idx))}
                    className="p-1 opacity-60 hover:opacity-100"
                    title="Remove note"
                  >
                    <Trash2 size={12} />
                  </button>
                </div>
              ))}

              <textarea
                rows={3}
                value={summary}
                onChange={(e) => setSummary(e.target.value)}
                placeholder="Optional summary feedback for the editor..."
                className="w-full rounded-xl border p-2.5 text-xs outline-none"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              />

              <div className="flex flex-col gap-2">
                <button
                  type="button"
                  disabled={submitting || (summary.trim() === '' && notes.every((n) => !n.text.trim()))}
                  onClick={handleSubmitChanges}
                  className="w-full flex items-center justify-center gap-1.5 py-2 rounded-lg border text-xs font-medium hover:opacity-85 disabled:opacity-45"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <Send size={13} /> Request Changes (Drive + Copy Msg)
                </button>

                {!confirmApprove ? (
                  <button
                    type="button"
                    disabled={submitting}
                    onClick={() => setConfirmApprove(true)}
                    className="w-full flex items-center justify-center gap-1.5 py-2 rounded-lg text-xs font-semibold text-white hover:opacity-90 disabled:opacity-50"
                    style={{ background: 'var(--accent)' }}
                  >
                    <Plus size={13} /> Approve v{selectedVersion} &amp; Move to ToBeUploaded
                  </button>
                ) : (
                  <div
                    className="rounded-xl border p-2.5 space-y-2 text-xs"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
                  >
                    <div className="font-medium">
                      Promote <code>v{selectedVersion}</code> to <code>ToBeUploaded/{activeDraft.shortId}/</code> and archive old draft cuts?
                    </div>
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        disabled={submitting}
                        onClick={handleApprove}
                        className="flex-1 py-1.5 rounded-lg text-white font-semibold hover:opacity-90"
                        style={{ background: 'var(--accent)' }}
                      >
                        {submitting ? 'Promoting...' : 'Confirm Promote'}
                      </button>
                      <button
                        type="button"
                        disabled={submitting}
                        onClick={() => setConfirmApprove(false)}
                        className="px-3 py-1.5 rounded-lg border hover:opacity-85"
                        style={{ borderColor: 'var(--border-main)' }}
                      >
                        Cancel
                      </button>
                    </div>
                  </div>
                )}
              </div>
            </div>

            {/* Past feedback history */}
            {(activeDraft.feedbackRounds?.length ?? 0) > 0 && (
              <div className="pt-2 border-t space-y-2" style={{ borderColor: 'var(--border-main)' }}>
                <div className="text-[11px] font-semibold" style={{ color: 'var(--text-muted)' }}>
                  Revision History ({activeDraft.feedbackRounds?.length ?? 0})
                </div>
                {[...(activeDraft.feedbackRounds ?? [])].reverse().map((r, idx) => (
                  <div
                    key={idx}
                    className="rounded-lg border p-2.5 text-[11px] space-y-1"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <div className="flex items-center justify-between font-medium">
                      <span>Round on v{r.version}</span>
                      <span style={{ color: 'var(--text-muted)' }}>
                        {r.createdAt.slice(0, 10)}
                      </span>
                    </div>
                    {r.summary && <div style={{ color: 'var(--text-main)' }}>{r.summary}</div>}
                    {(r.notes ?? []).map((n, ni) => (
                      <div key={ni} style={{ color: 'var(--text-muted)' }}>
                        <code>{n.timestampLabel}</code> — {n.text}
                      </div>
                    ))}
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
      <RenameModal
        open={renameOpen}
        stageKey="drafts"
        item={activeDraft}
        activeVersion={activeDraft?.versions?.find((v) => v.version === selectedVersion)}
        onClose={() => setRenameOpen(false)}
        onSave={onRenameShortAndFile}
      />
    </div>
  );
}
