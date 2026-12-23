import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  FolderOpen,
  Play,
  Plus,
  Save,
  Search,
  Sparkles,
  Trash2,
} from 'lucide-react';
import { fmtTime, YouTubeClipPlayer } from './YouTubeClipPlayer';
import type {
  ClipCaptionLine,
  ClipItem,
  ClipProject,
  ClipsScanState,
} from '../types';

interface ClipsCaptionsTabProps {
  scan: ClipsScanState;
  activeProject: ClipProject | null;
  activeClipId: string;
  busy: boolean;
  onSelectProjectAndClip: (projectId: string, clipId: string) => Promise<void>;
  onSaveCaptions: (
    clipId: string,
    lines: ClipCaptionLine[],
    status: string,
    writeSrt: boolean
  ) => Promise<void>;
  onSetCaptionStatus: (clipId: string, status: string) => Promise<void>;
  onGenerateCaptions: (clipId: string, writeSrt: boolean) => Promise<void>;
  onGenerateBatchCaptions: (projectId: string, clipIds: string[], writeSrt: boolean) => Promise<void>;
  onRenameSpeaker: (clipId: string, oldName: string, newName: string) => Promise<void>;
  onOpenFolder: (projectId: string, sub: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onDownloadClip: (clipId: string) => Promise<void>;
}

const VERIFY_BADGE: Record<string, { label: string; cls: string }> = {
  verified: { label: 'Verified', cls: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30' },
  sarcasm_or_meme: { label: 'Sarcasm / Meme', cls: 'bg-purple-500/15 text-purple-300 border-purple-500/30' },
  false_claim: { label: 'False Claim', cls: 'bg-rose-500/15 text-rose-300 border-rose-500/30' },
  unverified: { label: 'Unverified', cls: 'bg-amber-500/15 text-amber-300 border-amber-500/30' },
};

export function ClipsCaptionsTab({
  scan,
  activeProject,
  activeClipId,
  busy,
  onSelectProjectAndClip,
  onSaveCaptions,
  onSetCaptionStatus,
  onGenerateCaptions,
  onGenerateBatchCaptions,
  onRenameSpeaker,
  onOpenFolder,
  onOpenExternalUrl,
  onDownloadClip,
}: ClipsCaptionsTabProps) {
  // All project groups collapsed by default matching Assets Sync / Merged Assets convention.
  const [expandedProjects, setExpandedProjects] = useState<Record<string, boolean>>({});
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState<'all' | 'ready' | 'used'>('all');

  const [lines, setLines] = useState<ClipCaptionLine[]>([]);
  const [dirty, setDirty] = useState(false);
  const [writeSrt, setWriteSrt] = useState(true);
  const [copyWithTime, setCopyWithTime] = useState(false);
  const [copyWithSpeaker, setCopyWithSpeaker] = useState(false);
  const [copiedKey, setCopiedKey] = useState('');
  const [playheadSec, setPlayheadSec] = useState(0);
  const [playSourceMode, setPlaySourceMode] = useState<'local' | 'youtube'>('local');
  const [seekSignal, setSeekSignal] = useState<{
    sec: number;
    nonce: number;
    mode?: 'local' | 'youtube';
  } | null>(null);
  const [renameFrom, setRenameFrom] = useState('');
  const [renameTo, setRenameTo] = useState('');
  const [showContext, setShowContext] = useState(false);
  const [selectedClipIds, setSelectedClipIds] = useState<Record<string, boolean>>({});
  const [railW, setRailW] = useState(240);
  const [playerW, setPlayerW] = useState(400);
  const containerRef = useRef<HTMLDivElement | null>(null);

  const startResize = (which: 'rail' | 'player', e: React.MouseEvent) => {
    e.preventDefault();
    const startX = e.clientX;
    const initRail = railW;
    const initPlayer = playerW;
    const onMove = (ev: MouseEvent) => {
      const dx = ev.clientX - startX;
      if (which === 'rail') {
        setRailW(Math.max(180, Math.min(360, initRail + dx)));
      } else {
        setPlayerW(Math.max(280, Math.min(580, initPlayer - dx)));
      }
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  const activeClip: ClipItem | null = useMemo(
    () => (activeProject?.clips ?? []).find((c) => c.id === activeClipId) ?? activeProject?.clips?.[0] ?? null,
    [activeProject, activeClipId]
  );

  const activeVideo = useMemo(
    () => (activeProject?.videos ?? []).find((v) => v.id === activeClip?.videoId) ?? null,
    [activeProject, activeClip]
  );

  useEffect(() => {
    setLines(activeClip?.lines ? activeClip.lines.map((l) => ({ ...l, emojis: [...(l.emojis ?? [])] })) : []);
    setDirty(false);
    setPlayheadSec(0);
    setSeekSignal(null);
  }, [activeClip?.id, activeClip?.updatedAt]);

  const uniqueSpeakers = useMemo(() => {
    const s = new Set<string>();
    for (const l of lines) {
      if (l.speaker.trim()) s.add(l.speaker.trim());
    }
    return Array.from(s);
  }, [lines]);

  const copyRaw = (key: string, text: string) => {
    navigator.clipboard?.writeText(text).catch(() => {});
    setCopiedKey(key);
    window.setTimeout(() => setCopiedKey((cur) => (cur === key ? '' : cur)), 1400);
  };

  const copyAllPureDialogue = () => {
    const out = lines
      .filter((l) => l.text.trim())
      .map((l) => {
        const prefix = [
          copyWithTime ? `[${fmtTime(l.startSec)}]` : '',
          copyWithSpeaker && l.speaker ? `${l.speaker}:` : '',
        ]
          .filter(Boolean)
          .join(' ');
        return prefix ? `${prefix} ${l.text.trim()}` : l.text.trim();
      })
      .join('\n');
    copyRaw('all-dialogue', out);
  };

  const allClipEmojis = useMemo(() => {
    const seen = new Set<string>();
    const out: string[] = [];
    for (const l of lines) {
      for (const em of l.emojis ?? []) {
        const clean = em.trim();
        if (clean && !seen.has(clean)) {
          seen.add(clean);
          out.push(clean);
        }
      }
    }
    return out;
  }, [lines]);

  const checkedRailClips = Object.keys(selectedClipIds).filter((k) => selectedClipIds[k]);

  const seekToLine = (line: ClipCaptionLine) => {
    if (activeClip?.videoPreviewUrl) {
      setSeekSignal({ sec: line.startSec, nonce: Date.now(), mode: 'local' });
    } else if (activeClip) {
      setSeekSignal({ sec: activeClip.startSec + line.startSec, nonce: Date.now(), mode: 'youtube' });
    }
  };

  const activeLineIndex = useMemo(() => {
    if (!activeClip || lines.length === 0) return -1;
    const rel = playSourceMode === 'local' ? playheadSec : playheadSec - activeClip.startSec;
    return lines.findIndex((l) => rel >= l.startSec && rel < (l.endSec > l.startSec ? l.endSec : l.startSec + 2));
  }, [lines, playheadSec, playSourceMode, activeClip]);

  const filteredProjects = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (scan.projects ?? [])
      .map((p) => {
        const matchedClips = (p.clips ?? []).filter((c) => {
          if (statusFilter === 'ready' && c.captionStatus !== 'ready' && c.captionStatus !== 'whisper') {
            return false;
          }
          if (statusFilter === 'used' && c.captionStatus !== 'used') return false;
          if (!q) return true;
          return (
            c.title.toLowerCase().includes(q) ||
            p.title.toLowerCase().includes(q)
          );
        });
        return { project: p, clips: matchedClips };
      })
      .filter(({ project, clips }) => {
        if (!q && statusFilter === 'all') return true;
        return clips.length > 0 || (q && project.title.toLowerCase().includes(q));
      });
  }, [scan.projects, query, statusFilter]);

  const vBadge = activeClip ? VERIFY_BADGE[activeClip.verification] ?? VERIFY_BADGE.unverified : null;

  return (
    <div ref={containerRef} className="flex-1 min-h-0 flex overflow-hidden text-xs">
      {/* LEFT: Collapsible Projects & Clips Rail */}
      <aside
        className="border-r flex flex-col min-h-0 overflow-hidden shrink-0"
        style={{ width: railW, borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
      >
        <div className="p-2.5 border-b space-y-2 shrink-0" style={{ borderColor: 'var(--border-main)' }}>
          <div className="relative">
            <Search size={12} className="absolute left-2 top-1/2 -translate-y-1/2 opacity-50" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search sessions or clips..."
              className="w-full pl-7 pr-2 py-1 rounded-lg border outline-none text-[11px]"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>
          <div className="flex items-center gap-1 text-[10px]">
            {(['all', 'ready', 'used'] as const).map((f) => (
              <button
                key={f}
                type="button"
                onClick={() => setStatusFilter(f)}
                className={`px-2 py-0.5 rounded-full border capitalize cursor-pointer ${
                  statusFilter === f
                    ? 'border-sky-400/60 bg-sky-500/15 text-sky-200'
                    : 'opacity-70 hover:opacity-100'
                }`}
                style={statusFilter !== f ? { borderColor: 'var(--border-main)' } : undefined}
              >
                {f}
              </button>
            ))}
          </div>
          {(checkedRailClips.length > 0 || (activeProject?.clips?.length ?? 0) > 0) && (
            <div className="flex flex-wrap items-center gap-1 text-[10px]">
              {checkedRailClips.length > 0 && activeProject && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={async () => {
                    await onGenerateBatchCaptions(activeProject.id, checkedRailClips, writeSrt);
                    setSelectedClipIds({});
                  }}
                  className="flex-1 px-2 py-1 rounded-lg text-white font-semibold flex items-center justify-center gap-1 cursor-pointer disabled:opacity-45"
                  style={{ background: 'var(--accent)' }}
                  title="Generate captions for checked clips"
                >
                  <Sparkles size={10} /> Gen Selected ({checkedRailClips.length})
                </button>
              )}
              {activeProject && (activeProject.clips?.length ?? 0) > 0 && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    const missing = (activeProject.clips ?? [])
                      .filter((c) => !c.lines || c.lines.length === 0)
                      .map((c) => c.id);
                    const ids = missing.length > 0 ? missing : (activeProject.clips ?? []).map((c) => c.id);
                    onGenerateBatchCaptions(activeProject.id, ids, writeSrt);
                  }}
                  className="px-2 py-1 rounded-lg border font-medium flex items-center gap-1 hover:bg-white/10 cursor-pointer disabled:opacity-45"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  title="Generate captions for all clips missing captions (or all clips if already generated)"
                >
                  <Sparkles size={10} /> Gen All
                </button>
              )}
            </div>
          )}
        </div>

        <div className="flex-1 overflow-y-auto p-1.5 space-y-1">
          {filteredProjects.length === 0 ? (
            <div className="p-4 text-center text-[11px] opacity-65">
              No clip sessions match this filter.
            </div>
          ) : (
            filteredProjects.map(({ project, clips }) => {
              const isOpen = Boolean(expandedProjects[project.id]) || Boolean(query.trim());
              return (
                <div
                  key={project.id}
                  className="rounded-xl border overflow-hidden"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <button
                    type="button"
                    onClick={() =>
                      setExpandedProjects((prev) => ({ ...prev, [project.id]: !prev[project.id] }))
                    }
                    className="w-full px-2.5 py-2 flex items-center justify-between gap-1.5 text-left hover:bg-white/[0.04] cursor-pointer"
                  >
                    <span className="flex items-center gap-1.5 min-w-0 font-semibold text-[11px]">
                      {isOpen ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                      <span className="truncate">{project.title}</span>
                    </span>
                    <span className="text-[9px] opacity-65 shrink-0 tabular-nums">
                      {project.usedCaptionCount}/{project.clipCount}
                    </span>
                  </button>
                  {isOpen && (
                    <div className="divide-y border-t" style={{ borderColor: 'var(--border-main)' }}>
                      {clips.length === 0 ? (
                        <div className="px-3 py-2 text-[10px] opacity-60">No clips yet</div>
                      ) : (
                        clips.map((c) => {
                          const isActive = activeProject?.id === project.id && activeClip?.id === c.id;
                          const isChecked = activeProject?.id === project.id && Boolean(selectedClipIds[c.id]);
                          return (
                            <div
                              key={c.id}
                              onClick={() => onSelectProjectAndClip(project.id, c.id)}
                              className={`w-full px-2 py-1.5 text-left flex items-center justify-between gap-1.5 cursor-pointer hover:bg-white/[0.05] ${
                                isActive ? 'bg-sky-500/15 text-sky-200' : ''
                              }`}
                            >
                              {activeProject?.id === project.id && (
                                <input
                                  type="checkbox"
                                  checked={isChecked}
                                  onClick={(e) => e.stopPropagation()}
                                  onChange={() =>
                                    setSelectedClipIds((prev) => ({ ...prev, [c.id]: !prev[c.id] }))
                                  }
                                  className="shrink-0 cursor-pointer"
                                />
                              )}
                              <span className="min-w-0 flex-1">
                                <div className={`text-[10px] font-medium truncate ${c.captionStatus === 'used' ? 'line-through opacity-60' : ''}`}>
                                  {c.title}
                                </div>
                                <div className="text-[9px] opacity-60 font-mono">
                                  {fmtTime(c.startSec)}–{fmtTime(c.endSec)} · {c.lineCount}L
                                </div>
                              </span>
                              {c.captionStatus === 'used' && (
                                <Check size={11} className="text-emerald-400 shrink-0" />
                              )}
                            </div>
                          );
                        })
                      )}
                    </div>
                  )}
                </div>
              );
            })
          )}
        </div>
      </aside>

      <div
        onMouseDown={(e) => startResize('rail', e)}
        className="w-1 shrink-0 cursor-col-resize hover:bg-sky-400/50 transition-colors"
        title="Drag to resize Projects rail"
      />

      {/* CENTER: Pure Dialogue & Separate Emoji Editor */}
      <section className="flex-1 min-w-[280px] flex flex-col min-h-0 overflow-hidden" style={{ background: 'var(--bg-app)' }}>
        {!activeProject || !activeClip ? (
          <div className="flex-1 flex items-center justify-center p-6 text-center opacity-70">
            Select a clip from the left rail to read, edit, copy dialogue or emojis, and watch alongside.
          </div>
        ) : (
          <>
            <div
              className="px-3 py-2 border-b space-y-1.5 shrink-0"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="min-w-0 flex items-center gap-1.5 flex-wrap">
                  <h2 className="text-xs font-semibold truncate">{activeClip.title}</h2>
                  {activeVideo && (
                    <span className="text-[10px] opacity-65 truncate max-w-[200px]" title={activeVideo.title}>
                      · {activeVideo.title}
                    </span>
                  )}
                  <span className="font-mono text-[10px] px-1.5 py-0.5 rounded bg-white/[0.06]">
                    {fmtTime(activeClip.startSec)}–{fmtTime(activeClip.endSec)}
                  </span>
                  {vBadge && (
                    <span className={`text-[10px] px-2 py-0.5 rounded-full border ${vBadge.cls}`}>
                      {vBadge.label}
                    </span>
                  )}
                </div>

                <div className="flex flex-wrap items-center gap-1.5">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() =>
                      onSetCaptionStatus(
                        activeClip.id,
                        activeClip.captionStatus === 'used' ? 'ready' : 'used'
                      )
                    }
                    className={`px-2 py-1 rounded-lg border text-[10px] font-medium cursor-pointer flex items-center gap-1 ${
                      activeClip.captionStatus === 'used'
                        ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
                        : ''
                    }`}
                    style={activeClip.captionStatus !== 'used' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                  >
                    <Check size={10} />
                    <span>{activeClip.captionStatus === 'used' ? 'Used' : 'Mark Used'}</span>
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => onGenerateCaptions(activeClip.id, writeSrt)}
                    className="px-2.5 py-1 rounded-lg text-white text-[10px] font-semibold flex items-center gap-1 cursor-pointer hover:opacity-90 disabled:opacity-45"
                    style={{ background: 'var(--accent)' }}
                    title="Run local Whisper (if installed) + AI speaker labeling & emoji suggestions"
                  >
                    <Sparkles size={11} />
                    <span>Generate Captions</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => onOpenFolder(activeProject.id, 'captions')}
                    className="p-1.5 rounded-lg border hover:opacity-85 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    title="Open captions/ folder in Explorer"
                  >
                    <FolderOpen size={12} />
                  </button>
                </div>
              </div>

              {/* Copy pure dialogue controls + speaker rename */}
              <div className="flex flex-wrap items-center justify-between gap-2 text-[10px]">
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    onClick={copyAllPureDialogue}
                    className="px-2.5 py-1 rounded-lg border font-medium flex items-center gap-1 cursor-pointer hover:opacity-85"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    title="Copies ONLY pure dialogue text — zero emojis included"
                  >
                    {copiedKey === 'all-dialogue' ? (
                      <Check size={11} className="text-emerald-400" />
                    ) : (
                      <Copy size={11} />
                    )}
                    <span>{copiedKey === 'all-dialogue' ? 'Copied!' : 'Copy Dialogue'}</span>
                  </button>
                  {allClipEmojis.length > 0 && (
                    <button
                      type="button"
                      onClick={() => copyRaw('all-emojis', allClipEmojis.join(' '))}
                      className="px-2 py-1 rounded-lg border font-medium flex items-center gap-1 cursor-pointer hover:opacity-85"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                      title="Instantly copy all unique suggested emojis (separate from dialogue)"
                    >
                      {copiedKey === 'all-emojis' ? (
                        <Check size={11} className="text-emerald-400" />
                      ) : (
                        <Copy size={11} />
                      )}
                      <span>{copiedKey === 'all-emojis' ? 'Copied!' : 'Copy Emojis'}</span>
                    </button>
                  )}
                  <label className="flex items-center gap-1 cursor-pointer opacity-80">
                    <input
                      type="checkbox"
                      checked={copyWithTime}
                      onChange={(e) => setCopyWithTime(e.target.checked)}
                    />
                    <span>Timestamps</span>
                  </label>
                  <label className="flex items-center gap-1 cursor-pointer opacity-80">
                    <input
                      type="checkbox"
                      checked={copyWithSpeaker}
                      onChange={(e) => setCopyWithSpeaker(e.target.checked)}
                    />
                    <span>Speakers</span>
                  </label>
                  <label className="flex items-center gap-1 cursor-pointer opacity-80">
                    <input
                      type="checkbox"
                      checked={writeSrt}
                      onChange={(e) => setWriteSrt(e.target.checked)}
                    />
                    <span>Export .srt</span>
                  </label>
                </div>

                {uniqueSpeakers.length > 0 && (
                  <div className="flex items-center gap-1">
                    <select
                      value={renameFrom}
                      onChange={(e) => setRenameFrom(e.target.value)}
                      className="px-1.5 py-0.5 rounded border text-[10px]"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    >
                      <option value="">Rename speaker…</option>
                      {uniqueSpeakers.map((sp) => (
                        <option key={sp} value={sp}>
                          {sp}
                        </option>
                      ))}
                    </select>
                    {renameFrom && (
                      <>
                        <input
                          type="text"
                          value={renameTo}
                          onChange={(e) => setRenameTo(e.target.value)}
                          placeholder="e.g. Kai"
                          className="w-20 px-1.5 py-0.5 rounded border text-[10px]"
                          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                        />
                        <button
                          type="button"
                          disabled={busy || !renameTo.trim()}
                          onClick={async () => {
                            await onRenameSpeaker(activeClip.id, renameFrom, renameTo.trim());
                            setRenameFrom('');
                            setRenameTo('');
                          }}
                          className="px-2 py-0.5 rounded bg-sky-500/20 border border-sky-400/40 text-sky-200 cursor-pointer"
                        >
                          Apply
                        </button>
                      </>
                    )}
                  </div>
                )}
              </div>
            </div>

            {/* Dialogue & Separate Emoji Table */}
            <div className="flex-1 overflow-y-auto p-2 space-y-1.5">
              {lines.length === 0 ? (
                <div
                  className="rounded-xl border p-6 text-center space-y-2 opacity-80"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <div className="font-medium">No captions generated yet</div>
                  <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    Click <strong>Generate Captions</strong> to run local Whisper + AI speaker labeling, or add dialogue lines manually below.
                  </p>
                </div>
              ) : (
                <div
                  className="rounded-xl border overflow-hidden"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <table className="w-full text-left border-collapse text-[11px]">
                    <thead style={{ background: 'var(--bg-sidebar)', color: 'var(--text-muted)' }}>
                      <tr>
                        <th className="px-2 py-1.5 w-16">Time</th>
                        <th className="px-2 py-1.5 w-24">Speaker</th>
                        <th className="px-2 py-1.5">Dialogue (pure text)</th>
                        <th className="px-2 py-1.5 w-32">Emojis (separate)</th>
                        <th className="px-1.5 py-1.5 w-8" />
                      </tr>
                    </thead>
                    <tbody className="divide-y" style={{ borderColor: 'var(--border-main)' }}>
                      {lines.map((l, idx) => {
                        const isActive = idx === activeLineIndex;
                        return (
                          <tr
                            key={l.id || idx}
                            className={isActive ? 'bg-sky-500/12' : 'hover:bg-white/[0.02]'}
                          >
                            <td className="px-2 py-1.5 align-top">
                              <button
                                type="button"
                                onClick={() => seekToLine(l)}
                                className="inline-flex items-center gap-1 font-mono text-[10px] text-sky-300 hover:underline cursor-pointer"
                                title="Seek video to this dialogue line"
                              >
                                <Play size={9} />
                                {fmtTime(l.startSec)}
                              </button>
                            </td>
                            <td className="px-2 py-1.5 align-top">
                              <input
                                type="text"
                                value={l.speaker}
                                onChange={(e) => {
                                  const next = [...lines];
                                  next[idx] = { ...next[idx], speaker: e.target.value };
                                  setLines(next);
                                  setDirty(true);
                                }}
                                className="w-full px-1.5 py-0.5 rounded border text-[10px] font-medium"
                                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                              />
                            </td>
                            <td className="px-2 py-1.5 align-top">
                              <div className="flex items-start gap-1">
                                <textarea
                                  rows={1}
                                  value={l.text}
                                  onChange={(e) => {
                                    const next = [...lines];
                                    next[idx] = { ...next[idx], text: e.target.value };
                                    setLines(next);
                                    setDirty(true);
                                  }}
                                  className={`flex-1 min-w-0 px-1.5 py-0.5 rounded border text-[11px] resize-y ${
                                    l.unclear ? 'text-amber-300 border-amber-500/40' : ''
                                  }`}
                                  style={{ background: 'var(--bg-app)', borderColor: l.unclear ? undefined : 'var(--border-main)' }}
                                />
                                <button
                                  type="button"
                                  onClick={() => copyRaw(`line-${idx}`, l.text)}
                                  className="p-1 rounded border hover:bg-white/10 shrink-0 cursor-pointer"
                                  style={{ borderColor: 'var(--border-main)' }}
                                  title="Copy ONLY dialogue text (no emojis)"
                                >
                                  {copiedKey === `line-${idx}` ? (
                                    <Check size={10} className="text-emerald-400" />
                                  ) : (
                                    <Copy size={10} />
                                  )}
                                </button>
                              </div>
                            </td>
                            <td className="px-2 py-1.5 align-top">
                              <div className="flex flex-wrap items-center gap-1">
                                {(l.emojis ?? []).map((em, ei) => (
                                  <button
                                    key={`${em}-${ei}`}
                                    type="button"
                                    onClick={() => copyRaw(`em-${idx}-${ei}`, em)}
                                    className={`px-1.5 py-0.5 rounded border text-xs cursor-pointer hover:border-sky-400 ${
                                      copiedKey === `em-${idx}-${ei}` ? 'border-emerald-400 bg-emerald-500/20' : ''
                                    }`}
                                    style={
                                      copiedKey !== `em-${idx}-${ei}`
                                        ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' }
                                        : undefined
                                    }
                                    title="Click to copy ONLY this emoji"
                                  >
                                    {copiedKey === `em-${idx}-${ei}` ? <Check size={11} className="text-emerald-400" /> : em}
                                  </button>
                                ))}
                                {(l.emojis?.length ?? 0) >= 2 && (
                                  <button
                                    type="button"
                                    onClick={() => copyRaw(`em-row-${idx}`, (l.emojis ?? []).join(' '))}
                                    className="p-0.5 rounded border hover:bg-white/10 cursor-pointer"
                                    style={{ borderColor: 'var(--border-main)' }}
                                    title="Copy all emojis for this line"
                                  >
                                    {copiedKey === `em-row-${idx}` ? <Check size={9} className="text-emerald-400" /> : <Copy size={9} />}
                                  </button>
                                )}
                              </div>
                            </td>
                            <td className="px-1.5 py-1.5 align-top">
                              <button
                                type="button"
                                onClick={() => {
                                  setLines(lines.filter((_, i) => i !== idx));
                                  setDirty(true);
                                }}
                                className="p-1 rounded hover:bg-rose-500/20 text-rose-300/70 hover:text-rose-300 cursor-pointer"
                                title="Remove line"
                              >
                                <Trash2 size={10} />
                              </button>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}

              <div className="flex items-center justify-between gap-2 pt-1">
                <button
                  type="button"
                  onClick={() => {
                    const lastEnd = lines.length > 0 ? lines[lines.length - 1].endSec : 0;
                    setLines([
                      ...lines,
                      {
                        id: `line-${Date.now()}`,
                        startSec: lastEnd,
                        endSec: lastEnd + 2.5,
                        speaker: 'You',
                        text: '',
                        emojis: [],
                      },
                    ]);
                    setDirty(true);
                  }}
                  className="px-2.5 py-1 rounded-lg border text-[11px] flex items-center gap-1 cursor-pointer hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <Plus size={11} /> Add Line
                </button>
                <button
                  type="button"
                  disabled={busy || !dirty}
                  onClick={() =>
                    onSaveCaptions(activeClip.id, lines, activeClip.captionStatus === 'none' ? 'ready' : activeClip.captionStatus, writeSrt)
                  }
                  className="px-3 py-1 rounded-lg text-white text-[11px] font-semibold flex items-center gap-1 cursor-pointer hover:opacity-90 disabled:opacity-45"
                  style={{ background: 'var(--accent)' }}
                >
                  <Save size={11} /> Save Captions{dirty ? ' *' : ''}
                </button>
              </div>
            </div>
          </>
        )}
      </section>

      <div
        onMouseDown={(e) => startResize('player', e)}
        className="w-1 shrink-0 cursor-col-resize hover:bg-sky-400/50 transition-colors"
        title="Drag to resize video player pane"
      />

      {/* RIGHT: Synced Video Player + Live Caption Overlay */}
      <aside
        className="border-l p-2 flex flex-col min-h-0 gap-2 overflow-y-auto shrink-0"
        style={{ width: playerW, borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
      >
        <div className="shrink-0">
          <YouTubeClipPlayer
            clipKey={activeClip?.id || ''}
            videoId={activeClip?.videoId || ''}
            videoTitle={activeVideo?.title}
            youtubeUrl={activeVideo?.url}
            localVideoUrl={activeClip?.videoPreviewUrl}
            startSec={activeClip?.startSec ?? 0}
            endSec={activeClip?.endSec ?? 30}
            seekSignal={seekSignal}
            preferLocal={Boolean(activeClip?.videoPreviewUrl)}
            embedAllowed={activeVideo?.embedAllowed ?? true}
            onTimeUpdate={(sec, mode) => {
              setPlayheadSec(sec);
              setPlaySourceMode(mode);
            }}
            onDownloadFallback={
              activeClip ? () => onDownloadClip(activeClip.id) : undefined
            }
            onOpenExternal={onOpenExternalUrl}
          />
        </div>

        {/* Live active line readout */}
        <div
          className="rounded-xl border p-3 space-y-1 text-[11px]"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
        >
          <div className="text-[9px] uppercase tracking-wider font-semibold" style={{ color: 'var(--text-muted)' }}>
            Active Line at Playhead
          </div>
          {activeLineIndex >= 0 && lines[activeLineIndex] ? (
            <div className="space-y-1">
              <div className="font-semibold text-sky-300 text-[10px]">
                {lines[activeLineIndex].speaker} · {fmtTime(lines[activeLineIndex].startSec)}
              </div>
              <div className="leading-relaxed">{lines[activeLineIndex].text}</div>
            </div>
          ) : (
            <div className="opacity-55 text-[10px]">Play video or click a line timestamp to preview here.</div>
          )}
        </div>

        {activeClip && (activeClip.reason || activeClip.verificationNote) && (
          <div
            className="rounded-xl border overflow-hidden text-[10px]"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
          >
            <button
              type="button"
              onClick={() => setShowContext((v) => !v)}
              className="w-full px-2.5 py-1.5 flex items-center justify-between font-semibold uppercase tracking-wider cursor-pointer hover:bg-white/[0.04]"
              style={{ color: 'var(--text-muted)' }}
            >
              <span>Context &amp; Check</span>
              {showContext ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
            </button>
            {showContext && (
              <div className="px-2.5 pb-2.5 pt-1 space-y-1.5 border-t leading-relaxed" style={{ borderColor: 'var(--border-main)' }}>
                {activeClip.reason && <p>{activeClip.reason}</p>}
                {activeClip.verificationNote && (
                  <p style={{ color: 'var(--text-muted)' }}>{activeClip.verificationNote}</p>
                )}
              </div>
            )}
          </div>
        )}
      </aside>
    </div>
  );
}
