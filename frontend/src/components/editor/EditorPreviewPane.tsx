import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Download,
  ExternalLink,
  Eye,
  EyeOff,
  Film,
  Loader2,
  Maximize2,
  Minimize2,
  Play,
  RefreshCw,
  Subtitles,
  Upload,
} from 'lucide-react';
import { api } from '../../api';
import { useVideoScrubKeys } from '../../hooks/useVideoScrubKeys';
import type {
  ClipCaptionLine,
  EditorClipItem,
  EditorDraftStatus,
  EditorDriftStatus,
  EditorExportDefaults,
  EditorNote,
  EditorProject,
} from '../../types';
import { AspectRatioIcon, fmtTime, type PlayerTab } from './helpers';

export interface EditorPreviewPaneProps {
  isActive?: boolean;
  activeProject: EditorProject | null;
  activeClip?: EditorClipItem;
  activeVersion: number;
  activeRatio: { w: number; h: number; label: string };
  isPortrait: boolean;
  expanded: boolean;
  onToggleExpanded: () => void;
  driftStatus: EditorDriftStatus | null;
  rendering: boolean;
  exporting: boolean;
  exportDefaults: EditorExportDefaults | null;
  handleRender: (forceRebuild?: boolean) => Promise<void>;
  handleOpenInDrift: () => Promise<void>;
  handlePullFromDrift: () => Promise<void>;
  onOpenExportModal: () => void;
  playerTab: PlayerTab;
  setPlayerTab: React.Dispatch<React.SetStateAction<PlayerTab>>;
  draftPreviewUrl: string;
  draftStatus?: EditorDraftStatus | null;
  setDraftPreviewUrl: React.Dispatch<React.SetStateAction<string>>;
  setDraftStatus?: React.Dispatch<React.SetStateAction<EditorDraftStatus | null>>;
  clipPreviewUrl: string;
  clipPreviewErr: string;
  clipCaptions: ClipCaptionLine[];
  notes: EditorNote[];
  videoRef: React.RefObject<HTMLVideoElement | null>;
  videoDuration: number;
  setVideoDuration: React.Dispatch<React.SetStateAction<number>>;
  currentTime: number;
  setCurrentTime: React.Dispatch<React.SetStateAction<number>>;
  safeTop: number;
  safeBottom: number;
  safeRight: number;
  pushPulseEvent: (detail: string, doing?: string) => void;
  setErrorMsg: React.Dispatch<React.SetStateAction<string>>;
}

export function EditorPreviewPane({
  isActive = true,
  activeProject,
  activeClip,
  activeVersion,
  activeRatio,
  isPortrait,
  expanded,
  onToggleExpanded,
  driftStatus,
  rendering,
  exporting,
  exportDefaults,
  handleRender,
  handleOpenInDrift,
  handlePullFromDrift,
  onOpenExportModal,
  playerTab,
  setPlayerTab,
  draftPreviewUrl,
  draftStatus,
  setDraftPreviewUrl,
  setDraftStatus,
  clipPreviewUrl,
  clipPreviewErr,
  clipCaptions,
  notes,
  videoRef,
  videoDuration,
  setVideoDuration,
  currentTime,
  setCurrentTime,
  safeTop,
  safeBottom,
  safeRight,
  pushPulseEvent,
  setErrorMsg,
}: EditorPreviewPaneProps) {
  const [ccEnabled, setCcEnabled] = useState(true);
  const [safeZoneOn, setSafeZoneOn] = useState(true);
  const [viewportSize, setViewportSize] = useState<{ w: number; h: number }>({ w: 0, h: 0 });
  const viewportRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const el = viewportRef.current;
    if (!el) return;
    const update = () => {
      setViewportSize({ w: el.clientWidth, h: el.clientHeight });
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [expanded]);

  const activePreviewUrl = playerTab === 'draft' ? draftPreviewUrl : clipPreviewUrl;
  useVideoScrubKeys(videoRef, isActive && Boolean(activePreviewUrl));

  const activeCaptionLine = useMemo<ClipCaptionLine | undefined>(() => {
    if (!ccEnabled || playerTab !== 'clip' || clipCaptions.length === 0) return undefined;
    const t = currentTime;
    return clipCaptions.find((ln) => t >= ln.startSec && ln.endSec >= t);
  }, [ccEnabled, playerTab, clipCaptions, currentTime]);

  const activeCuesAtPlayhead = useMemo(() => {
    if (notes.length === 0) return [];
    return notes.filter((n) => {
      if (!['gif', 'cutaway', 'meme', 'zoom', 'sfx', 'hook', 'overlay'].includes(n.kind)) {
        return false;
      }
      const dur = n.durationSec && n.durationSec > 0 ? n.durationSec : 2.0;
      return currentTime >= n.timestampSec && currentTime <= n.timestampSec + dur;
    });
  }, [notes, currentTime]);

  const fittedFrame = useMemo(() => {
    const pad = 12;
    const availW = Math.max(0, viewportSize.w - pad);
    const availH = Math.max(0, viewportSize.h - pad);
    if (availW <= 0 || availH <= 0) return null;
    const target = activeRatio.w / activeRatio.h;
    let width = availW;
    let height = width / target;
    if (height > availH) {
      height = availH;
      width = height * target;
    }
    return { width: Math.floor(width), height: Math.floor(height) };
  }, [viewportSize.w, viewportSize.h, activeRatio.w, activeRatio.h]);

  return (
    <div
      className="h-full flex flex-col min-w-0 min-h-0 overflow-hidden"
      style={{ background: 'var(--bg-sidebar)' }}
    >
      {/* Compact Header */}
      <div
        className="px-2.5 py-1.5 border-b flex items-center justify-between gap-1.5 shrink-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
      >
        <div className="flex items-center gap-1.5 min-w-0">
          <div
            className="inline-flex items-center rounded-md border px-2 py-0.5 text-[10px] font-medium gap-1.5"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            title={driftStatus?.detail || 'CutWire Drift GPU Engine'}
          >
            <span
              className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                driftStatus?.installed ? 'bg-emerald-400' : 'bg-amber-400'
              }`}
            />
            <span className="truncate max-w-[125px]">
              {driftStatus?.installed
                ? `Drift ${driftStatus.version || ''} · ${driftStatus.preferredCodec || 'GPU'}`
                : 'Drift missing'}
            </span>
          </div>

          <button
            type="button"
            onClick={onToggleExpanded}
            className="p-1 rounded border hover:opacity-85 cursor-pointer shrink-0"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            title={expanded ? 'Restore 3-pane view' : 'Expand Monitor'}
          >
            {expanded ? <Minimize2 size={11} /> : <Maximize2 size={11} />}
          </button>
        </div>

        <div className="flex items-center gap-1 shrink-0">
          <button
            type="button"
            disabled={!activeProject || !driftStatus?.installed || rendering}
            onClick={() => void handleOpenInDrift()}
            className="h-6 px-2 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            title={`Open versions/v${activeVersion}.drift in CutWire Drift`}
          >
            <ExternalLink size={10} /> Drift
          </button>

          {draftStatus?.driftPath && (
            <button
              type="button"
              disabled={!activeProject || !driftStatus?.installed || rendering}
              onClick={() => void handlePullFromDrift()}
              className="h-6 px-1.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              title="Pull comment edits back from vN.drift into Blueprint"
            >
              <Download size={10} /> Pull
            </button>
          )}

          <button
            type="button"
            disabled={!activeProject || ((exportDefaults?.clipCount ?? 0) === 0 && !draftStatus?.driftPath) || !driftStatus?.installed || rendering || exporting}
            onClick={() => void handleRender(false)}
            className="h-6 px-2 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            title={
              draftStatus?.editedManually
                ? `Render manually edited v${activeVersion}.drift via GPU`
                : `Compile & GPU render draft v${activeVersion} in Drift`
            }
          >
            {rendering ? <Loader2 size={10} className="animate-spin" /> : <Play size={10} />}
            {draftStatus?.editedManually ? `Render v${activeVersion}` : `Build v${activeVersion}`}
          </button>

          {draftStatus?.editedManually && (
            <button
              type="button"
              disabled={!activeProject || rendering || exporting}
              onClick={() => void handleRender(true)}
              className="h-6 px-1.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
              style={{
                background: 'rgba(251,191,36,0.12)',
                borderColor: 'rgba(251,191,36,0.45)',
                color: '#fcd34d',
              }}
              title="Discard manual .drift edits and rebuild vN.drift cleanly from ShortFlow Blueprint"
            >
              <RefreshCw size={10} />
            </button>
          )}

          <button
            type="button"
            disabled={!activeProject || !exportDefaults?.canExport || rendering || exporting}
            onClick={onOpenExportModal}
            className="h-6 px-2.5 rounded text-[10px] font-semibold inline-flex items-center gap-1 hover:opacity-90 disabled:opacity-45 cursor-pointer"
            style={{ background: 'var(--accent)', color: '#111' }}
            title={
              !activeProject
                ? 'Select a project first'
                : !exportDefaults?.canExport
                  ? exportDefaults?.disabledReason || 'Add a clip or build a draft before exporting'
                  : 'Export final MP4 & .srt captions'
            }
          >
            <Upload size={10} /> Export
          </button>
        </div>
      </div>

      <div className="flex-1 flex flex-col min-w-0 min-h-0 p-2 gap-1.5 overflow-hidden">
        {/* Single Slim Control Row */}
        <div className="flex items-center justify-between gap-1.5 shrink-0">
          <div
            className="inline-flex items-center rounded-md border p-0.5 gap-0.5 text-[10px]"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <button
              type="button"
              onClick={async () => {
                setPlayerTab('draft');
                if (activeProject) {
                  const [url, dStatus] = await Promise.all([
                    api.editorGetDraftPreviewURL(activeProject.id, activeVersion),
                    api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null),
                  ]);
                  setDraftPreviewUrl(url || '');
                  setDraftStatus?.(dStatus);
                }
              }}
              className={`px-2 py-0.5 rounded font-medium inline-flex items-center gap-1 cursor-pointer ${
                playerTab === 'draft' ? 'font-semibold' : 'opacity-70 hover:opacity-100'
              }`}
              style={
                playerTab === 'draft'
                  ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
                  : undefined
              }
            >
              <Film size={10} /> Draft v{activeVersion}
            </button>
            <button
              type="button"
              onClick={() => setPlayerTab('clip')}
              className={`px-2 py-0.5 rounded font-medium inline-flex items-center gap-1 cursor-pointer ${
                playerTab === 'clip' ? 'font-semibold' : 'opacity-70 hover:opacity-100'
              }`}
              style={
                playerTab === 'clip'
                  ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
                  : undefined
              }
            >
              <Play size={10} /> Source
              {activeClip ? `: ${activeClip.label.slice(0, 14)}` : ''}
            </button>
          </div>

          <div className="flex items-center gap-1 shrink-0">
            {draftStatus?.editedManually && (
              <span
                className="px-1.5 py-0.5 rounded border text-[9px] font-medium"
                style={{
                  borderColor: 'rgba(52,211,153,0.4)',
                  background: 'rgba(52,211,153,0.1)',
                  color: '#6ee7b7',
                }}
                title="vN.drift was edited manually in Drift and will be preserved on Render/Export"
              >
                Edited in Drift
              </span>
            )}
            {playerTab === 'draft' && draftStatus?.stale && (
              <button
                type="button"
                disabled={rendering || !activeProject}
                onClick={() => void handleRender(false)}
                className="px-1.5 py-0.5 rounded border text-[9px] font-medium cursor-pointer disabled:opacity-40"
                style={{
                  borderColor: 'rgba(251,191,36,0.45)',
                  background: 'rgba(251,191,36,0.12)',
                  color: '#fcd34d',
                }}
                title={draftStatus.reason || 'Draft is behind recent edits — click to re-render'}
              >
                Draft stale — Re-render
              </button>
            )}
            {playerTab === 'clip' && clipCaptions.length > 0 && (
              <button
                type="button"
                onClick={() => setCcEnabled((v) => !v)}
                className="p-1 rounded border cursor-pointer"
                style={{
                  background: ccEnabled ? 'var(--accent-soft)' : 'var(--bg-card)',
                  borderColor: ccEnabled ? 'var(--accent)' : 'var(--border-main)',
                  color: ccEnabled ? 'var(--accent)' : 'var(--text-muted)',
                }}
                title={`Toggle synced captions (${clipCaptions.length})`}
                aria-label="Toggle captions"
              >
                <Subtitles size={12} />
              </button>
            )}
            <button
              type="button"
              onClick={() => setSafeZoneOn((v) => !v)}
              className="p-1 rounded border cursor-pointer"
              style={{
                background: safeZoneOn ? 'var(--accent-soft)' : 'var(--bg-card)',
                borderColor: safeZoneOn ? 'var(--accent)' : 'var(--border-main)',
                color: safeZoneOn ? 'var(--accent)' : 'var(--text-muted)',
              }}
              title="Toggle Safe-Zone guides"
              aria-label="Toggle safe zones"
            >
              {safeZoneOn ? <Eye size={12} /> : <EyeOff size={12} />}
            </button>
          </div>
        </div>

        {/* Aspect-Ratio Fitted Video Viewport */}
        <div
          ref={viewportRef}
          className="flex-1 min-h-0 rounded-xl border flex items-center justify-center overflow-hidden relative p-1.5"
          style={{ background: '#09090b', borderColor: 'var(--border-main)' }}
        >
          <div
            className="relative flex items-center justify-center rounded-lg overflow-hidden"
            style={
              fittedFrame
                ? {
                    width: fittedFrame.width,
                    height: fittedFrame.height,
                    background: '#000',
                    boxShadow: '0 0 0 1px rgba(255,255,255,0.12)',
                  }
                : {
                    aspectRatio: `${activeRatio.w} / ${activeRatio.h}`,
                    maxWidth: '100%',
                    maxHeight: '100%',
                    background: '#000',
                  }
            }
          >
            {activePreviewUrl ? (
              <>
                <video
                  key={activePreviewUrl}
                  ref={videoRef}
                  src={activePreviewUrl}
                  controls
                  onLoadedMetadata={(e) => {
                    setVideoDuration(e.currentTarget.duration || 0);
                    setCurrentTime(e.currentTarget.currentTime || 0);
                  }}
                  onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime || 0)}
                  onSeeked={(e) => setCurrentTime(e.currentTarget.currentTime || 0)}
                  onError={(e) => {
                    const code = e.currentTarget.error?.code;
                    const msg =
                      e.currentTarget.error?.message ||
                      `Media decode error (code ${code ?? 'unknown'})`;
                    setErrorMsg(`Video playback failed: ${msg}`);
                    pushPulseEvent(`Video playback error: ${msg}`, 'Playback error');
                  }}
                  className="w-full h-full object-contain"
                />
                {activeCuesAtPlayhead.length > 0 && (
                  <div className="pointer-events-none absolute top-2 left-2 right-2 flex flex-wrap gap-1">
                    {activeCuesAtPlayhead.slice(0, 3).map((cue) => (
                      <span
                        key={cue.id}
                        className="px-1.5 py-0.5 rounded bg-black/75 border border-white/20 text-[9px] font-medium text-white shadow"
                      >
                        <span className="uppercase opacity-75 mr-1">{cue.kind}</span>
                        {cue.text || 'Cue'}
                      </span>
                    ))}
                  </div>
                )}
                {activeCaptionLine && (
                  <div className="pointer-events-none absolute inset-x-3 bottom-12 flex justify-center">
                    <div className="px-2.5 py-1 rounded-md bg-black/75 text-white text-xs font-bold text-center shadow-lg max-w-[92%]">
                      {activeCaptionLine.text}
                    </div>
                  </div>
                )}
              </>
            ) : (
              <div className="text-center space-y-1.5 p-3" style={{ color: 'var(--text-muted)' }}>
                <div className="flex justify-center opacity-60">
                  <AspectRatioIcon w={activeRatio.w} h={activeRatio.h} size={24} dashed />
                </div>
                <div className="text-[10px] font-mono opacity-80">{activeRatio.label}</div>
                <div className="text-[10px] max-w-[220px]">
                  {playerTab === 'draft'
                    ? activeProject
                      ? `No rendered draft for v${activeVersion} yet. Switch to Source or click Build v${activeVersion}.`
                      : 'Create a project to begin editing.'
                    : clipPreviewErr
                      ? clipPreviewErr
                      : 'Select or import a clip to preview it.'}
                </div>
              </div>
            )}

            {safeZoneOn && isPortrait && (
              <div className="pointer-events-none absolute inset-0 rounded-lg overflow-hidden">
                <div
                  className="absolute top-0 left-0 right-0 bg-rose-500/20 border-b border-dashed border-rose-400/70"
                  style={{ height: `${safeTop}%` }}
                />
                <div
                  className="absolute bottom-0 left-0 right-0 bg-rose-500/20 border-t border-dashed border-rose-400/70"
                  style={{ height: `${safeBottom}%` }}
                />
                <div
                  className="absolute right-0 bg-amber-500/15 border-l border-dashed border-amber-400/70"
                  style={{
                    top: `${safeTop}%`,
                    bottom: `${safeBottom}%`,
                    width: `${safeRight}%`,
                  }}
                />
              </div>
            )}
          </div>
        </div>

        {/* Note Timeline Markers */}
        {notes.length > 0 && videoDuration > 0 && (
          <div
            className="relative h-3 rounded border shrink-0"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            {notes.map((n) => {
              const pct = Math.max(0, Math.min(100, (n.timestampSec / videoDuration) * 100));
              return (
                <button
                  key={n.id}
                  type="button"
                  onClick={() => {
                    if (videoRef.current) videoRef.current.currentTime = n.timestampSec;
                  }}
                  title={`@${fmtTime(n.timestampSec)} [${n.author}/${n.kind}] ${n.text}`}
                  className={`absolute top-0.5 w-2 h-2 rounded-sm -translate-x-1/2 ${
                    n.author === 'ai' ? 'bg-purple-400' : 'bg-amber-400'
                  }`}
                  style={{ left: `${pct}%` }}
                />
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
