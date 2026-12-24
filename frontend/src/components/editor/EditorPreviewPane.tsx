import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Eye, EyeOff, Film, Loader2, Play, Sparkles, Subtitles } from 'lucide-react';
import { api } from '../../api';
import { useVideoScrubKeys } from '../../hooks/useVideoScrubKeys';
import type {
  ClipCaptionLine,
  EditorClipItem,
  EditorHyperFramesStatus,
  EditorNote,
  EditorProject,
} from '../../types';
import { AspectRatioIcon, fmtTime, type PlayerTab } from './helpers';

export interface EditorPreviewPaneProps {
  activeProject: EditorProject | null;
  activeClip?: EditorClipItem;
  activeVersion: number;
  activeRatio: { w: number; h: number; label: string };
  isPortrait: boolean;
  playerTab: PlayerTab;
  setPlayerTab: React.Dispatch<React.SetStateAction<PlayerTab>>;
  draftPreviewUrl: string;
  setDraftPreviewUrl: React.Dispatch<React.SetStateAction<string>>;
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
  hfStatus: EditorHyperFramesStatus | null;
  hfLaunching: boolean;
  onLaunchHyperFrames: () => Promise<void>;
  onRenderHyperFrames: () => Promise<void>;
  pushPulseEvent: (detail: string, doing?: string) => void;
  setErrorMsg: React.Dispatch<React.SetStateAction<string>>;
}

export function EditorPreviewPane({
  activeProject,
  activeClip,
  activeVersion,
  activeRatio,
  isPortrait,
  playerTab,
  setPlayerTab,
  draftPreviewUrl,
  setDraftPreviewUrl,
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
  hfStatus,
  hfLaunching,
  onLaunchHyperFrames,
  onRenderHyperFrames,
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
  }, []);

  const activePreviewUrl = playerTab === 'draft' ? draftPreviewUrl : clipPreviewUrl;
  useVideoScrubKeys(videoRef, Boolean(activePreviewUrl));

  const activeCaptionLine = useMemo<ClipCaptionLine | undefined>(() => {
    if (!ccEnabled || playerTab !== 'clip' || clipCaptions.length === 0) return undefined;
    const t = currentTime;
    return clipCaptions.find((ln) => t >= ln.startSec && t <= ln.endSec);
  }, [ccEnabled, playerTab, clipCaptions, currentTime]);

  const fittedFrame = useMemo(() => {
    const pad = 16;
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
  <div className="flex-1 flex flex-col min-w-0 min-h-0 p-2.5 gap-2 overflow-hidden">
    <div className="flex items-center justify-between gap-2 shrink-0 flex-wrap">
      <div
        className="flex items-center rounded-lg border p-0.5 text-[11px]"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <button
          type="button"
          onClick={async () => {
            setPlayerTab('draft');
            if (activeProject) {
              const url = await api.editorGetDraftPreviewURL(activeProject.id, activeVersion);
              setDraftPreviewUrl(url || '');
            }
          }}
          className="px-2.5 py-1 rounded font-medium flex items-center gap-1"
          style={{
            background: playerTab === 'draft' ? 'var(--accent-soft)' : 'transparent',
            color: playerTab === 'draft' ? 'var(--accent)' : 'var(--text-muted)',
          }}
        >
          <Film size={11} /> Draft v{activeVersion}
        </button>
        <button
          type="button"
          onClick={() => setPlayerTab('clip')}
          className="px-2.5 py-1 rounded font-medium flex items-center gap-1"
          style={{
            background: playerTab === 'clip' ? 'var(--accent-soft)' : 'transparent',
            color: playerTab === 'clip' ? 'var(--accent)' : 'var(--text-muted)',
          }}
        >
          <Play size={11} /> Source Clip
          {activeClip ? `: ${activeClip.label.slice(0, 18)}` : ''}
        </button>
        <button
          type="button"
          onClick={() => {
            setPlayerTab('studio');
            if (activeProject && !hfStatus?.previewUrl && !hfLaunching) {
              void onLaunchHyperFrames();
            }
          }}
          className="px-2.5 py-1 rounded-md font-medium flex items-center gap-1 transition-colors"
          style={{
            background: playerTab === 'studio' ? 'var(--accent-soft)' : 'transparent',
            color: playerTab === 'studio' ? 'var(--accent)' : 'var(--text-secondary)',
          }}
          title="Open live HyperFrames Studio (Timeline, Captions, Point-and-Edit)"
        >
          <Sparkles size={11} />
          HyperFrames Studio
        </button>
      </div>

      <div className="flex items-center gap-1.5">
        {playerTab === 'clip' && clipCaptions.length > 0 && (
          <button
            type="button"
            onClick={() => setCcEnabled((v) => !v)}
            className="px-2 py-1 rounded-lg border text-[11px] flex items-center gap-1"
            style={{
              background: ccEnabled ? 'var(--accent-soft)' : 'var(--bg-card)',
              borderColor: ccEnabled ? 'var(--accent)' : 'var(--border-main)',
              color: ccEnabled ? 'var(--accent)' : 'var(--text-muted)',
            }}
            title="Toggle synced Clips Studio captions overlay"
          >
            <Subtitles size={12} /> CC ({clipCaptions.length})
          </button>
        )}
        <button
          type="button"
          onClick={() => setSafeZoneOn((v) => !v)}
          className="px-2 py-1 rounded-lg border text-[11px] flex items-center gap-1"
          style={{
            background: safeZoneOn ? 'var(--accent-soft)' : 'var(--bg-card)',
            borderColor: safeZoneOn ? 'var(--accent)' : 'var(--border-main)',
            color: safeZoneOn ? 'var(--accent)' : 'var(--text-muted)',
          }}
        >
          {safeZoneOn ? <Eye size={12} /> : <EyeOff size={12} />}
          Safe-Zone
        </button>
      </div>
    </div>

    {/* Video Viewport (Exact Aspect-Ratio Fit — Full Center Height) */}
    <div
      ref={viewportRef}
      className="flex-1 min-h-0 rounded-xl border flex items-center justify-center overflow-hidden relative p-2"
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
        {playerTab === 'studio' ? (
          hfStatus?.previewUrl ? (
            <div className="relative w-full h-full flex flex-col">
              <div
                className="px-2.5 py-1 border-b flex items-center justify-between text-[11px] shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
              >
                <span className="text-emerald-400 font-medium truncate">
                  HyperFrames Studio Live — Click any caption/overlay to edit directly
                </span>
                <div className="flex items-center gap-1.5 shrink-0">
                  <button
                    type="button"
                    onClick={() => void onRenderHyperFrames()}
                    className="px-2 py-0.5 rounded border hover:opacity-90"
                    style={{ borderColor: 'var(--border-main)', color: 'var(--accent)' }}
                  >
                    Render MP4
                  </button>
                  <button
                    type="button"
                    onClick={() => void onLaunchHyperFrames()}
                    className="px-2 py-0.5 rounded border hover:opacity-90"
                    style={{ borderColor: 'var(--border-main)', color: 'var(--text-secondary)' }}
                  >
                    Reconnect
                  </button>
                </div>
              </div>
              <div className="relative flex-1 min-h-0">
                <iframe
                  src={hfStatus.previewUrl}
                  title="HyperFrames Studio"
                  className="w-full h-full border-0 bg-black"
                  allow="clipboard-read; clipboard-write"
                />
                {safeZoneOn && isPortrait && (
                  <div className="pointer-events-none absolute inset-0">
                    <div
                      className="absolute left-0 right-0 bottom-0 bg-rose-500/10 border-t border-dashed border-rose-400/50"
                      style={{ height: `${safeBottom}%` }}
                    />
                    <div
                      className="absolute top-0 bottom-0 right-0 bg-amber-500/10 border-l border-dashed border-amber-400/50"
                      style={{ width: `${safeRight}%` }}
                    />
                  </div>
                )}
              </div>
            </div>
          ) : (
            <div className="text-center px-6 max-w-md space-y-2.5">
              <div className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>
                {hfLaunching ? 'Launching HyperFrames Studio...' : 'HyperFrames Studio'}
              </div>
              <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
                {hfStatus?.detail ||
                  'Launch the local HyperFrames Studio server for live multi-track timeline scrubbing, word-locked captions, and point-and-edit overlays.'}
              </p>
              <button
                type="button"
                disabled={!activeProject || hfLaunching}
                onClick={() => void onLaunchHyperFrames()}
                className="px-3 py-1.5 rounded-lg text-xs font-medium inline-flex items-center gap-1.5 disabled:opacity-50"
                style={{ background: 'var(--accent)', color: '#0f172a' }}
              >
                {hfLaunching ? <Loader2 size={12} className="animate-spin" /> : <Sparkles size={12} />}
                {hfLaunching ? 'Starting Studio...' : 'Launch HyperFrames Studio'}
              </button>
            </div>
          )
        ) : activePreviewUrl ? (
          <>
            <video
              key={activePreviewUrl}
              ref={videoRef}
              src={activePreviewUrl}
              controls
              onLoadedMetadata={(e) => setVideoDuration(e.currentTarget.duration || 0)}
              onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime || 0)}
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
            {activeCaptionLine && (
              <div className="pointer-events-none absolute inset-x-3 bottom-12 flex justify-center">
                <div className="px-2.5 py-1 rounded-md bg-black/75 text-white text-xs font-bold text-center shadow-lg max-w-[92%]">
                  {activeCaptionLine.text}
                </div>
              </div>
            )}
          </>
        ) : (
          <div className="text-center space-y-2 p-4" style={{ color: 'var(--text-muted)' }}>
            <div className="flex justify-center opacity-60">
              <AspectRatioIcon w={activeRatio.w} h={activeRatio.h} size={28} dashed />
            </div>
            <div className="text-[11px] font-mono opacity-80">{activeRatio.label}</div>
            <div className="text-[11px] max-w-[240px]">
              {playerTab === 'draft'
                ? activeProject
                  ? `No rendered draft for v${activeVersion} yet. Switch to Source Clip or run Edit / Render.`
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
        className="relative h-3.5 rounded border shrink-0"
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
  );
}
