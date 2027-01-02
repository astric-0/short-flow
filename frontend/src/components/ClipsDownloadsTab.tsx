import { useEffect, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  Download,
  ExternalLink,
  FolderOpen,
  KeyRound,
  Loader2,
  Play,
  Plus,
  RotateCcw,
  Square,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../api';
import { fmtTime, parseTimeInput } from './YouTubeClipPlayer';
import type { ClipDownloadState, ClipToolPaths, YtDlpAuthConfig } from '../types';

const QUALITY_OPTIONS: { value: string; label: string }[] = [
  { value: 'best', label: 'Best (4K+)' },
  { value: '2160', label: '4K (2160p)' },
  { value: '1440', label: '1440p' },
  { value: '1080', label: '1080p' },
  { value: '720', label: '720p' },
];

function formatQualityLabel(q?: string): string {
  switch ((q || '').toLowerCase()) {
    case '2160':
      return '4K';
    case '1440':
      return '1440p';
    case '1080':
      return '1080p';
    case '720':
      return '720p';
    default:
      return 'Best';
  }
}

interface QueueDraftRow {
  id: string;
  url: string;
  title: string;
  startText: string;
  endText: string;
}

function newDraftRow(prefillUrl = ''): QueueDraftRow {
  return {
    id: `row-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
    url: prefillUrl,
    title: '',
    startText: '',
    endText: '',
  };
}

interface ClipsDownloadsTabProps {
  state: ClipDownloadState;
  onUpdateState: (next: ClipDownloadState) => void;
}

const STATUS_BADGE: Record<string, { label: string; cls: string }> = {
  queued: { label: 'Queued', cls: 'bg-white/[0.08] text-white/80 border-white/15' },
  downloading: { label: 'Downloading', cls: 'bg-sky-500/15 text-sky-300 border-sky-400/40' },
  completed: { label: 'Saved', cls: 'bg-emerald-500/15 text-emerald-300 border-emerald-400/40' },
  failed: { label: 'Failed', cls: 'bg-rose-500/15 text-rose-300 border-rose-400/40' },
  canceled: { label: 'Canceled', cls: 'bg-amber-500/15 text-amber-300 border-amber-400/40' },
};

export function ClipsDownloadsTab({ state, onUpdateState }: ClipsDownloadsTabProps) {
  const [addOpen, setAddOpen] = useState(false);
  const [addMode, setAddMode] = useState<'structured' | 'batch'>('structured');
  const [rows, setRows] = useState<QueueDraftRow[]>([newDraftRow()]);
  const [batchText, setBatchText] = useState('');
  const [paddingSec, setPaddingSec] = useState(1);
  const [parseErrors, setParseErrors] = useState<string[]>([]);
  const [filter, setFilter] = useState<'all' | 'active' | 'completed' | 'failed'>('all');
  const [auth, setAuth] = useState<YtDlpAuthConfig>({ browser: '', cookieFile: '' });
  const [tools, setTools] = useState<ClipToolPaths | null>(null);

  useEffect(() => {
    api.getYtDlpAuth().then(setAuth).catch(() => {});
    api.getClipMediaTools().then(setTools).catch(() => {});
  }, []);

  useEffect(() => {
    if (!addOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setAddOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [addOpen]);

  const buildPayloadLines = (): { lines: string; errors: string[]; count: number } => {
    if (addMode === 'batch') {
      const nonEmpty = batchText
        .split(/\r?\n/)
        .map((s) => s.trim())
        .filter((s) => s && !s.startsWith('#'));
      return { lines: batchText, errors: [], count: nonEmpty.length };
    }
    const out: string[] = [];
    const errs: string[] = [];
    for (let i = 0; i < rows.length; i++) {
      const r = rows[i];
      const u = r.url.trim();
      if (!u) continue;
      const hasStart = Boolean(r.startText.trim());
      const hasEnd = Boolean(r.endText.trim());
      let rangePart = '';
      if (hasStart || hasEnd) {
        const sSec = parseTimeInput(r.startText);
        const eSec = parseTimeInput(r.endText);
        if (sSec === null || eSec === null || eSec <= sSec) {
          errs.push(`Row ${i + 1}: enter a valid Start and End (MM:SS or H:MM:SS) with End > Start.`);
          continue;
        }
        rangePart = ` ${fmtTime(sSec)}-${fmtTime(eSec)}`;
      }
      const titlePart = r.title.trim() ? ` | ${r.title.trim()}` : '';
      out.push(`${u}${rangePart}${titlePart}`);
    }
    return { lines: out.join('\n'), errors: errs, count: out.length };
  };

  const handleSubmitQueue = async () => {
    const built = buildPayloadLines();
    if (built.errors.length > 0) {
      setParseErrors(built.errors);
      return;
    }
    if (!built.lines.trim()) return;
    setParseErrors([]);
    const res = await api.enqueueStandaloneClipDownloads(built.lines, state.defaultOutDir, paddingSec);
    if (res?.state) onUpdateState(res.state);
    if (res?.errors?.length) {
      setParseErrors(res.errors);
    } else {
      setBatchText('');
      setRows([newDraftRow()]);
      setAddOpen(false);
    }
  };

  const filteredItems = (state.items ?? []).filter((it) => {
    if (filter === 'active') return it.status === 'queued' || it.status === 'downloading';
    if (filter === 'completed') return it.status === 'completed';
    if (filter === 'failed') return it.status === 'failed' || it.status === 'canceled';
    return true;
  });

  return (
    <div className="flex-1 min-h-0 flex flex-col overflow-hidden text-xs" style={{ background: 'var(--bg-app)' }}>
      {/* Top Controls: Batch Standalone Add + Parallel Settings */}
      <div
        className="p-3 border-b space-y-2.5 shrink-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2 text-[11px]">
            <span className="font-semibold flex items-center gap-1.5">
              <Download size={13} style={{ color: 'var(--accent)' }} />
              Download Queue
            </span>
            <span className="px-1.5 py-0.5 rounded bg-sky-500/15 text-sky-300 text-[10px]">
              {state.runningCount} running
            </span>
            <span className="px-1.5 py-0.5 rounded bg-white/[0.08] text-[10px]">
              {state.queuedCount} queued
            </span>
            <span className="px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300 text-[10px]">
              {state.completedCount} saved
            </span>
            {state.failedCount > 0 && (
              <span className="px-1.5 py-0.5 rounded bg-rose-500/15 text-rose-300 text-[10px]">
                {state.failedCount} failed
              </span>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2 text-[10px]">
            <label className="flex items-center gap-1.5" title="Optional YouTube cookies for yt-dlp to prevent HTTP 429 / sign-in errors">
              <KeyRound size={11} style={{ color: 'var(--text-muted)' }} />
              <select
                value={auth.cookieFile ? '__file__' : auth.browser}
                onChange={async (e) => {
                  const v = e.target.value;
                  if (v === '__file__') {
                    const next = await api.pickYtDlpCookieFile();
                    setAuth(next);
                  } else {
                    const next = await api.saveYtDlpAuth(v, '');
                    setAuth(next);
                  }
                }}
                className="px-1.5 py-0.5 rounded border text-[10px]"
                style={{ background: 'var(--bg-app)', borderColor: auth.cookieFile || auth.browser ? 'var(--accent)' : 'var(--border-main)' }}
              >
                <option value="">No Cookies</option>
                <option value="firefox">Firefox Cookies</option>
                <option value="chrome">Chrome Cookies (close first)</option>
                <option value="edge">Edge Cookies (close first)</option>
                <option value="brave">Brave Cookies (close first)</option>
                <option value="__file__">
                  {auth.cookieFile ? `cookies.txt ✓` : 'Pick cookies.txt…'}
                </option>
              </select>
            </label>

            <label className="flex items-center gap-1.5" title="Preferred video resolution for queued clips & videos (Best by default)">
              <span style={{ color: 'var(--text-muted)' }}>Quality:</span>
              <select
                value={state.defaultQuality || 'best'}
                onChange={async (e) => {
                  const st = await api.setClipDownloadDefaultQuality(e.target.value);
                  onUpdateState(st);
                }}
                className="px-1.5 py-0.5 rounded border font-semibold"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {QUALITY_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>{opt.label}</option>
                ))}
              </select>
            </label>

            <label className="flex items-center gap-1.5" title="How many downloads run automatically in parallel (1 recommended to avoid YouTube 429s)">
              <span style={{ color: 'var(--text-muted)' }}>Parallel:</span>
              <select
                value={state.maxParallel || 1}
                onChange={async (e) => {
                  const st = await api.setClipDownloadMaxParallel(Number(e.target.value) || 1);
                  onUpdateState(st);
                }}
                className="px-1.5 py-0.5 rounded border font-semibold"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {[1, 2, 3].map((n) => (
                  <option key={n} value={n}>{n} at once</option>
                ))}
              </select>
            </label>

            <label className="flex items-center gap-1.5" title="Concurrent DASH/HLS fragment connections per download (1–3; lower reduces YouTube 429s)">
              <span style={{ color: 'var(--text-muted)' }}>Fragments:</span>
              <select
                value={state.defaultFragments || 2}
                onChange={async (e) => {
                  const st = await api.setClipDownloadDefaultFragments(Number(e.target.value) || 2);
                  onUpdateState(st);
                }}
                className="px-1.5 py-0.5 rounded border font-semibold"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {[1, 2, 3].map((n) => (
                  <option key={n} value={n}>{n}</option>
                ))}
              </select>
            </label>

            <button
              type="button"
              onClick={async () => {
                const st = await api.pickClipDownloadDefaultDir();
                onUpdateState(st);
              }}
              className="px-2 py-1 rounded border hover:bg-white/10 flex items-center gap-1 cursor-pointer max-w-[220px]"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              title={`Standalone output folder: ${state.defaultOutDir}`}
            >
              <FolderOpen size={11} className="shrink-0" />
              <span className="truncate">{state.defaultOutDir || 'Choose Folder'}</span>
            </button>

            {state.failedCount > 0 && (
              <button
                type="button"
                onClick={async () => onUpdateState(await api.retryFailedClipDownloads())}
                className="px-2 py-1 rounded border border-amber-500/40 bg-amber-500/10 text-amber-200 hover:bg-amber-500/20 flex items-center gap-1 cursor-pointer"
              >
                <RotateCcw size={10} /> Retry Failed
              </button>
            )}

            <button
              type="button"
              onClick={async () => onUpdateState(await api.clearCompletedClipDownloads())}
              className="px-2 py-1 rounded border hover:bg-white/10 flex items-center gap-1 cursor-pointer"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              title="Clears saved/canceled rows from this list only — never deletes downloaded MP4 files"
            >
              <Trash2 size={10} /> Clear Done
            </button>
            <button
              type="button"
              onClick={() => {
                setParseErrors([]);
                setAddOpen(true);
              }}
              className="px-2.5 py-1 rounded-lg text-white font-semibold flex items-center gap-1 cursor-pointer hover:opacity-90"
              style={{ background: 'var(--accent)' }}
              title="Add one or multiple standalone videos/clips to the download queue"
            >
              <Plus size={11} /> Add to Queue
            </button>
          </div>
        </div>

        <div className="flex items-center gap-1 text-[10px]">
          {(['all', 'active', 'completed', 'failed'] as const).map((f) => (
            <button
              key={f}
              type="button"
              onClick={() => setFilter(f)}
              className={`px-2 py-0.5 rounded-full border capitalize cursor-pointer ${
                filter === f ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-70 hover:opacity-100'
              }`}
              style={filter !== f ? { borderColor: 'var(--border-main)' } : undefined}
            >
              {f}
            </button>
          ))}
        </div>

        {tools && (!tools.ytDlp || !tools.ffmpeg || !tools.jsRuntime) && (
          <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 text-[10px] text-amber-200 flex items-start gap-2">
            <AlertTriangle size={13} className="shrink-0 mt-0.5 text-amber-300" />
            <div className="space-y-0.5 min-w-0">
              <div className="font-semibold">Missing download dependencies — downloads will fail instead of falling back to 360p:</div>
              <div className="flex flex-wrap gap-x-3 gap-y-0.5 opacity-90">
                {!tools.ytDlp && <span>• <code>yt-dlp</code> (<code>winget install yt-dlp.yt-dlp</code>)</span>}
                {!tools.ffmpeg && <span>• <code>ffmpeg</code> for HD merge/cuts (<code>winget install Gyan.FFmpeg</code>)</span>}
                {!tools.jsRuntime && <span>• JS runtime for EJS (<code>winget install DenoLand.Deno</code> or Node.js)</span>}
              </div>
            </div>
          </div>
        )}
      </div>

      {/* Queue List */}
      <div className="flex-1 overflow-y-auto p-3 space-y-2">
        {filteredItems.length === 0 ? (
          <div className="h-full flex flex-col items-center justify-center opacity-60 text-center space-y-1.5 p-6">
            <Download size={28} />
            <div className="text-xs font-medium">Download queue is empty</div>
            <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              Queue clips from any project or paste one or more YouTube links/ranges above.
            </div>
          </div>
        ) : (
          filteredItems.map((it) => {
            const badge = STATUS_BADGE[it.status] ?? STATUS_BADGE.queued;
            const hasRange = (it.endSec ?? 0) > (it.startSec ?? 0);
            const pct = it.progress >= 0 ? Math.min(100, Math.max(0, it.progress)) : -1;
            return (
              <div
                key={it.id}
                className="rounded-xl border p-2.5 space-y-1.5"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0 flex-1 space-y-0.5">
                    <div className="flex items-center gap-1.5 flex-wrap">
                      {it.status === 'downloading' && <Loader2 size={12} className="animate-spin text-sky-300 shrink-0" />}
                      {it.status === 'completed' && <CheckCircle2 size={12} className="text-emerald-400 shrink-0" />}
                      {it.status === 'queued' && <Clock size={12} className="opacity-65 shrink-0" />}
                      <span className="font-semibold text-[11px] truncate">{it.title}</span>
                      <span className={`text-[9px] px-1.5 py-0 rounded-full border ${badge.cls}`}>
                        {badge.label}
                      </span>
                      <span className="text-[9px] px-1.5 py-0 rounded-full bg-white/[0.06] opacity-80">
                        {it.projectTitle || 'Standalone'}
                      </span>
                      <span className="text-[9px] px-1.5 py-0 rounded-full bg-white/[0.06] opacity-80">
                        {formatQualityLabel(it.quality || state.defaultQuality)}
                      </span>
                      {it.forcedStart && it.status === 'downloading' && (
                        <span className="text-[9px] px-1.5 py-0 rounded-full bg-purple-500/15 text-purple-300">
                          Started Now
                        </span>
                      )}
                    </div>
                    <div className="text-[10px] font-mono opacity-65 flex flex-wrap items-center gap-2">
                      <span>{hasRange ? `${fmtTime(it.startSec!)}–${fmtTime(it.endSec!)}` : 'Full Video'}</span>
                      <span>·</span>
                      <span className="truncate max-w-[280px]" title={it.outDir}>{it.outDir}</span>
                      {it.speed && <span className="text-sky-300">{it.speed}</span>}
                      {it.eta && <span>ETA {it.eta}</span>}
                    </div>
                  </div>

                  <div className="flex items-center gap-1 shrink-0 text-[10px]">
                    {it.status === 'queued' && (
                      <button
                        type="button"
                        onClick={async () => onUpdateState(await api.startClipDownloadNow(it.id))}
                        className="px-2 py-1 rounded border border-sky-400/50 bg-sky-500/15 text-sky-200 font-medium flex items-center gap-1 cursor-pointer hover:bg-sky-500/25"
                        title="Start this download immediately even if parallel slots are full"
                      >
                        <Play size={9} /> Start Now
                      </button>
                    )}
                    {(it.status === 'queued' || it.status === 'downloading') && (
                      <button
                        type="button"
                        onClick={async () => onUpdateState(await api.cancelClipDownload(it.id))}
                        className="px-2 py-1 rounded border border-rose-500/40 bg-rose-500/15 text-rose-200 flex items-center gap-1 cursor-pointer"
                      >
                        <Square size={8} /> Cancel
                      </button>
                    )}
                    {(it.status === 'failed' || it.status === 'canceled') && (
                      <>
                        <button
                          type="button"
                          onClick={async () => onUpdateState(await api.startClipDownloadNow(it.id))}
                          className="px-2 py-1 rounded border border-sky-400/50 bg-sky-500/15 text-sky-200 flex items-center gap-1 cursor-pointer"
                        >
                          <Play size={9} /> Start Now
                        </button>
                        <button
                          type="button"
                          onClick={async () => onUpdateState(await api.retryClipDownload(it.id))}
                          className="p-1 rounded border hover:bg-white/10 cursor-pointer"
                          style={{ borderColor: 'var(--border-main)' }}
                          title="Re-queue download"
                        >
                          <RotateCcw size={10} />
                        </button>
                      </>
                    )}
                    {it.status === 'completed' && (
                      <button
                        type="button"
                        onClick={() => api.openClipDownloadFolder(it.id, true)}
                        className="px-2 py-1 rounded border border-emerald-500/40 bg-emerald-500/10 text-emerald-300 flex items-center gap-1 cursor-pointer"
                      >
                        <ExternalLink size={10} /> Play
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={() => api.openClipDownloadFolder(it.id, false)}
                      className="p-1 rounded border hover:bg-white/10 cursor-pointer"
                      style={{ borderColor: 'var(--border-main)' }}
                      title="Open output folder in Explorer"
                    >
                      <FolderOpen size={10} />
                    </button>
                    {it.status !== 'downloading' && (
                      <button
                        type="button"
                        onClick={async () => onUpdateState(await api.removeClipDownloadItem(it.id))}
                        className="p-1 rounded border hover:bg-rose-500/20 text-rose-300/80 cursor-pointer"
                        style={{ borderColor: 'var(--border-main)' }}
                        title="Remove from queue list (keeps downloaded file)"
                      >
                        <X size={10} />
                      </button>
                    )}
                  </div>
                </div>

                {/* Progress bar */}
                {it.status === 'downloading' && (
                  <div className="space-y-0.5">
                    <div className="w-full h-1.5 rounded-full overflow-hidden bg-white/10">
                      <div
                        className={`h-full rounded-full transition-all ${pct < 0 ? 'w-1/3 animate-pulse' : ''}`}
                        style={{
                          width: pct >= 0 ? `${pct}%` : undefined,
                          background: 'var(--accent)',
                        }}
                      />
                    </div>
                    <div className="text-[9px] truncate opacity-70 font-mono">
                      {pct >= 0 ? `${pct}% · ` : ''}{it.detail}
                    </div>
                  </div>
                )}

                {it.error && (
                  <div className="text-[10px] text-rose-300 bg-rose-500/10 border border-rose-500/30 rounded px-2 py-1 break-words">
                    {it.error}
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
      {/* Add to Download Queue Modal (Structured Multi-Clip + Paste Batch) */}
      {addOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/70 backdrop-blur-xs flex items-center justify-center p-4"
          onClick={() => setAddOpen(false)}
        >
          <form
            onSubmit={(e) => {
              e.preventDefault();
              handleSubmitQueue();
            }}
            onClick={(e) => e.stopPropagation()}
            className="sf-modal-enter w-full max-w-2xl max-h-[86vh] rounded-2xl border shadow-2xl overflow-hidden flex flex-col text-xs"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div
              className="px-4 py-3 border-b flex items-center justify-between"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
            >
              <div className="flex items-center gap-2">
                <Download size={15} style={{ color: 'var(--accent)' }} />
                <span className="text-sm font-semibold">Add Clips / Videos to Download Queue</span>
              </div>
              <button type="button" onClick={() => setAddOpen(false)} className="p-1 rounded hover:bg-white/10 cursor-pointer">
                <X size={15} />
              </button>
            </div>

            <div className="p-4 space-y-3 overflow-y-auto flex-1">
              <div className="flex items-center gap-1.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => {
                    setParseErrors([]);
                    setAddMode('structured');
                  }}
                  className={`px-2.5 py-1 rounded-lg border font-medium cursor-pointer ${
                    addMode === 'structured' ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-70 hover:opacity-100'
                  }`}
                  style={addMode !== 'structured' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                >
                  Multiple Clips Form
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setParseErrors([]);
                    setAddMode('batch');
                  }}
                  className={`px-2.5 py-1 rounded-lg border font-medium cursor-pointer ${
                    addMode === 'batch' ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-70 hover:opacity-100'
                  }`}
                  style={addMode !== 'batch' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                >
                  Paste Batch Lines
                </button>
              </div>

              {addMode === 'structured' ? (
                <div className="space-y-2.5">
                  {rows.map((r, idx) => {
                    const hasRange = Boolean(r.startText.trim() || r.endText.trim());
                    const sSec = hasRange ? parseTimeInput(r.startText) : null;
                    const eSec = hasRange ? parseTimeInput(r.endText) : null;
                    const validRange = !hasRange || (sSec !== null && eSec !== null && eSec > sSec);
                    return (
                      <div
                        key={r.id}
                        className="rounded-xl border p-3 space-y-2"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                      >
                        <div className="flex items-center justify-between gap-2 text-[10px]">
                          <span className="font-semibold opacity-75">Item #{idx + 1}</span>
                          <div className="flex items-center gap-2">
                            {hasRange && (
                              <span className={`font-mono ${validRange ? 'text-emerald-300' : 'text-rose-300'}`}>
                                {validRange ? fmtTime(eSec! - sSec!) : 'Invalid range'}
                              </span>
                            )}
                            {rows.length > 1 && (
                              <button
                                type="button"
                                onClick={() => setRows((prev) => prev.filter((x) => x.id !== r.id))}
                                className="p-0.5 rounded hover:bg-rose-500/20 text-rose-300 cursor-pointer"
                                title="Remove row"
                              >
                                <X size={12} />
                              </button>
                            )}
                          </div>
                        </div>

                        <input
                          type="text"
                          value={r.url}
                          onChange={(e) =>
                            setRows((prev) => prev.map((x) => (x.id === r.id ? { ...x, url: e.target.value } : x)))
                          }
                          placeholder="https://www.youtube.com/watch?v=..."
                          className="w-full px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                        />

                        <div className="grid grid-cols-1 sm:grid-cols-[1fr_100px_100px] gap-2">
                          <input
                            type="text"
                            value={r.title}
                            onChange={(e) =>
                              setRows((prev) => prev.map((x) => (x.id === r.id ? { ...x, title: e.target.value } : x)))
                            }
                            placeholder="Clip title (optional)"
                            className="px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                          />
                          <input
                            type="text"
                            value={r.startText}
                            onChange={(e) =>
                              setRows((prev) => prev.map((x) => (x.id === r.id ? { ...x, startText: e.target.value } : x)))
                            }
                            placeholder="Start 14:22"
                            className="px-2 py-1.5 rounded-lg border font-mono outline-none text-[11px]"
                            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                          />
                          <input
                            type="text"
                            value={r.endText}
                            onChange={(e) =>
                              setRows((prev) => prev.map((x) => (x.id === r.id ? { ...x, endText: e.target.value } : x)))
                            }
                            placeholder="End 14:58"
                            className="px-2 py-1.5 rounded-lg border font-mono outline-none text-[11px]"
                            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                          />
                        </div>
                      </div>
                    );
                  })}

                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      onClick={() => setRows((prev) => [...prev, newDraftRow()])}
                      className="px-2.5 py-1 rounded-lg border text-[11px] flex items-center gap-1 hover:bg-white/10 cursor-pointer"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      <Plus size={11} /> Add Another Clip
                    </button>
                    {rows[0]?.url.trim() && (
                      <button
                        type="button"
                        onClick={() => setRows((prev) => [...prev, newDraftRow(prev[0].url.trim())])}
                        className="px-2.5 py-1 rounded-lg border border-sky-400/40 bg-sky-500/10 text-sky-200 text-[11px] flex items-center gap-1 hover:bg-sky-500/20 cursor-pointer"
                      >
                        <Plus size={11} /> Another Clip (Same URL)
                      </button>
                    )}
                  </div>
                  <p className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    Leave Start &amp; End blank to download the full video.
                  </p>
                </div>
              ) : (
                <div className="space-y-1.5">
                  <span className="text-[10px] block" style={{ color: 'var(--text-muted)' }}>
                    One per line: <code>URL</code> · <code>URL 14:22-14:58</code> · <code>URL 1:05:10-1:06:00 | Title</code>
                  </span>
                  <textarea
                    rows={6}
                    value={batchText}
                    onChange={(e) => setBatchText(e.target.value)}
                    placeholder={"https://youtu.be/dQw4w9WgXcQ 00:30-01:05 | Intro Hook\nhttps://www.youtube.com/watch?v=VlSrzIZJ1hA 1:51:15-1:51:54 | Clutch Round"}
                    className="w-full px-3 py-2 rounded-xl border outline-none font-mono text-[11px] resize-y"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>
              )}

              {parseErrors.length > 0 && (
                <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 p-2.5 text-[10px] text-amber-200 space-y-0.5">
                  {parseErrors.map((e, i) => (
                    <div key={i}>• {e}</div>
                  ))}
                </div>
              )}
            </div>

            <div
              className="px-4 py-3 border-t flex flex-wrap items-center justify-between gap-2"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
            >
              <div className="flex items-center gap-2 text-[10px]">
                <label className="flex items-center gap-1" title="Extra buffer seconds before and after clip cuts">
                  <span style={{ color: 'var(--text-muted)' }}>Pad ±</span>
                  <input
                    type="number"
                    min={0}
                    max={10}
                    value={paddingSec}
                    onChange={(e) => setPaddingSec(Number(e.target.value) || 0)}
                    className="w-10 px-1 py-0.5 rounded border text-center"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                  <span>s</span>
                </label>
                <span className="truncate max-w-[200px]" style={{ color: 'var(--text-muted)' }} title={state.defaultOutDir}>
                  → {state.defaultOutDir || 'Default folder'}
                </span>
              </div>

              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setAddOpen(false)}
                  className="px-3 py-1.5 rounded-lg border cursor-pointer"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  className="px-3.5 py-1.5 rounded-lg text-white font-semibold cursor-pointer hover:opacity-90 flex items-center gap-1"
                  style={{ background: 'var(--accent)' }}
                >
                  <Plus size={12} /> Add to Queue
                </button>
              </div>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
