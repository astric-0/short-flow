import { useEffect, useRef, useState } from 'react';
import {
  Download,
  ExternalLink,
  Repeat,
  RotateCcw,
  SkipBack,
  SkipForward,
  Video as VideoIcon,
} from 'lucide-react';
import { useVideoScrubKeys } from '../hooks/useVideoScrubKeys';

declare global {
  interface Window {
    YT?: any;
    onYouTubeIframeAPIReady?: () => void;
    __sfYTReadyPromise?: Promise<any>;
  }
}

function loadYouTubeAPI(): Promise<any> {
  if (window.YT?.Player) return Promise.resolve(window.YT);
  if (window.__sfYTReadyPromise) return window.__sfYTReadyPromise;
  window.__sfYTReadyPromise = new Promise((resolve) => {
    const prev = window.onYouTubeIframeAPIReady;
    window.onYouTubeIframeAPIReady = () => {
      if (typeof prev === 'function') prev();
      resolve(window.YT);
    };
    const existing = document.querySelector('script[src*="youtube.com/iframe_api"]');
    if (!existing) {
      const s = document.createElement('script');
      s.src = 'https://www.youtube.com/iframe_api';
      s.async = true;
      document.head.appendChild(s);
    }
  });
  return window.__sfYTReadyPromise;
}

export function fmtTime(sec: number): string {
  const safe = Number.isFinite(sec) && sec > 0 ? Math.floor(sec) : 0;
  const h = Math.floor(safe / 3600);
  const m = Math.floor((safe % 3600) / 60);
  const s = safe % 60;
  if (h > 0) return `${h}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

/** Parses H:MM:SS, MM:SS, or raw seconds into a non-negative number of seconds (null if invalid). */
export function parseTimeInput(raw: string): number | null {
  const clean = (raw || '').trim();
  if (!clean) return null;
  if (/^\d+(\.\d+)?$/.test(clean)) {
    const n = Number(clean);
    return Number.isFinite(n) && n >= 0 ? n : null;
  }
  const parts = clean.split(':').map((p) => p.trim());
  if (parts.length < 2 || parts.length > 3) return null;
  const nums = parts.map((p) => (/^\d+(\.\d+)?$/.test(p) ? Number(p) : NaN));
  if (nums.some((n) => !Number.isFinite(n) || n < 0)) return null;
  if (nums.length === 2) {
    return nums[0] * 60 + nums[1];
  }
  return nums[0] * 3600 + nums[1] * 60 + nums[2];
}

interface YouTubeClipPlayerProps {
  clipKey?: string;
  videoId: string;
  videoTitle?: string;
  youtubeUrl?: string;
  localVideoUrl?: string;
  startSec: number;
  endSec: number;
  seekSignal?: { sec: number; nonce: number; mode?: 'local' | 'youtube'; autoplay?: boolean } | null;
  preferLocal?: boolean;
  embedAllowed?: boolean;
  onTimeUpdate?: (sec: number, sourceMode: 'local' | 'youtube') => void;
  onMarkIn?: (sec: number) => void;
  onMarkOut?: (sec: number) => void;
  onDownloadFallback?: () => void;
  onOpenExternal?: (url: string) => void;
}

export function YouTubeClipPlayer({
  clipKey,
  videoId,
  videoTitle,
  youtubeUrl,
  localVideoUrl,
  startSec,
  endSec,
  seekSignal,
  preferLocal = false,
  embedAllowed = true,
  onTimeUpdate,
  onMarkIn,
  onMarkOut,
  onDownloadFallback,
  onOpenExternal,
}: YouTubeClipPlayerProps) {
  const [sourceMode, setSourceMode] = useState<'local' | 'youtube'>(
    preferLocal && localVideoUrl ? 'local' : 'youtube'
  );
  // Default loop OFF on full YouTube VOD so users can freely scrub anywhere without being dragged back!
  const [loopClip, setLoopClip] = useState(false);
  const [embedErr, setEmbedErr] = useState<number | null>(null);
  const [curTime, setCurTime] = useState(0);

  const localRef = useRef<HTMLVideoElement | null>(null);
  const ytHostRef = useRef<HTMLDivElement | null>(null);
  const ytPlayerRef = useRef<any>(null);
  const ytReadyRef = useRef(false);
  const pendingSeekRef = useRef<{ sec: number; autoplay: boolean } | null>(null);
  const prevVideoIdRef = useRef<string>('');
  const prevClipKeyRef = useRef<string>('');
  const lastNonceRef = useRef<number | null>(seekSignal?.nonce ?? null);
  const userSeekingRef = useRef(false);

  useVideoScrubKeys(localRef, sourceMode === 'local' && Boolean(localVideoUrl));

  // Keep source mode valid, clear stale pending seeks, and stop any previous local video when switching clips.
  useEffect(() => {
    pendingSeekRef.current = null;
    if (localRef.current) {
      localRef.current.pause();
    }
    const nextMode: 'local' | 'youtube' =
      preferLocal && localVideoUrl ? 'local' : localVideoUrl && sourceMode === 'local' ? 'local' : 'youtube';
    setSourceMode(nextMode);
    setLoopClip(nextMode === 'local');
    setCurTime(0);
    setEmbedErr(null);
  }, [clipKey, localVideoUrl, preferLocal]);

  // Mount/recreate YouTube IFrame Player only when videoId/mode/embedAllowed actually changes.
  useEffect(() => {
    if (sourceMode !== 'youtube' || !videoId || !embedAllowed) return;
    let cancelled = false;
    let player: any = null;
    ytReadyRef.current = false;

    const initialStart = pendingSeekRef.current
      ? Math.max(0, Math.floor(pendingSeekRef.current.sec))
      : Math.max(0, Math.floor(startSec || 0));

    loadYouTubeAPI().then((YT) => {
      if (cancelled || !ytHostRef.current) return;
      ytHostRef.current.innerHTML = '';
      const slot = document.createElement('div');
      ytHostRef.current.appendChild(slot);
      player = new YT.Player(slot, {
        width: '100%',
        height: '100%',
        videoId,
        playerVars: {
          autoplay: pendingSeekRef.current?.autoplay ? 1 : 0,
          rel: 0,
          modestbranding: 1,
          start: initialStart,
        },
        events: {
          onReady: () => {
            if (cancelled) return;
            ytReadyRef.current = true;
            if (pendingSeekRef.current) {
              const { sec, autoplay } = pendingSeekRef.current;
              pendingSeekRef.current = null;
              const target = Math.max(0, sec);
              if (autoplay) {
                player.seekTo(target, true);
                player.playVideo?.();
              } else if (typeof player.cueVideoById === 'function') {
                // Use cueVideoById when autoplay is false because seekTo auto-plays unstarted/cued YT players.
                player.cueVideoById({ videoId, startSeconds: target });
              }
              setCurTime(target);
            }
          },
          onError: (ev: any) => {
            if (!cancelled) setEmbedErr(Number(ev?.data) || 150);
          },
        },
      });
      ytPlayerRef.current = player;
      prevVideoIdRef.current = videoId;
    });

    return () => {
      cancelled = true;
      ytReadyRef.current = false;
      ytPlayerRef.current = null;
      try {
        player?.destroy?.();
      } catch {
        // ignore teardown errors
      }
    };
  }, [sourceMode, videoId, embedAllowed]);

  // When switching clip on the SAME YouTube videoId, use cueVideoById (guaranteed paused — unlike seekTo which auto-plays!).
  useEffect(() => {
    const cKey = clipKey || `${videoId}:${startSec}:${endSec}`;
    if (prevClipKeyRef.current === cKey) return;
    prevClipKeyRef.current = cKey;
    if (sourceMode === 'youtube' && videoId && prevVideoIdRef.current === videoId && ytReadyRef.current && ytPlayerRef.current) {
      try {
        if (typeof ytPlayerRef.current.cueVideoById === 'function') {
          ytPlayerRef.current.cueVideoById({
            videoId,
            startSeconds: Math.max(0, startSec),
          });
        } else {
          ytPlayerRef.current.pauseVideo?.();
        }
        setCurTime(Math.max(0, startSec));
      } catch {
        // ignore transient player state
      }
    }
  }, [clipKey, videoId, startSec, endSec, sourceMode]);

  // Poll YouTube player playhead — ONLY loop back if user explicitly enabled Loop AND is near endSec.
  useEffect(() => {
    if (sourceMode !== 'youtube' || !videoId || !embedAllowed || embedErr) return;
    const timer = window.setInterval(() => {
      const p = ytPlayerRef.current;
      if (!p || !ytReadyRef.current || typeof p.getCurrentTime !== 'function') return;
      try {
        const st = typeof p.getPlayerState === 'function' ? p.getPlayerState() : undefined;
        const cuedState = window.YT?.PlayerState?.CUED ?? 5;
        const unstartedState = window.YT?.PlayerState?.UNSTARTED ?? -1;
        if (st === cuedState || st === unstartedState) return;
        const t = Number(p.getCurrentTime()) || 0;
        setCurTime(t);
        onTimeUpdate?.(t, 'youtube');
        // Never fight the user when they scrub freely far past endSec!
        if (loopClip && !userSeekingRef.current && endSec > startSec && t >= endSec && t <= endSec + 2.5) {
          p.seekTo(startSec, true);
        }
      } catch {
        // player not ready
      }
    }, 350);
    return () => window.clearInterval(timer);
  }, [sourceMode, videoId, embedAllowed, embedErr, loopClip, startSec, endSec, onTimeUpdate]);

  // Handle explicit seek requests cleanly — ignore stale seekSignal carried across tab mounts.
  useEffect(() => {
    if (!seekSignal) {
      lastNonceRef.current = null;
      return;
    }
    if (lastNonceRef.current === seekSignal.nonce) return;
    lastNonceRef.current = seekSignal.nonce;
    const target = Math.max(0, seekSignal.sec);
    const autoplay = seekSignal.autoplay !== false;
    const targetMode =
      seekSignal.mode === 'local' && localVideoUrl
        ? 'local'
        : seekSignal.mode === 'youtube'
          ? 'youtube'
          : sourceMode;

    if (targetMode !== sourceMode) {
      pendingSeekRef.current = { sec: target, autoplay };
      setSourceMode(targetMode);
      return;
    }

    if (targetMode === 'local') {
      if (localRef.current && localRef.current.readyState >= 1) {
        localRef.current.currentTime = target;
        if (autoplay) localRef.current.play().catch(() => {});
        else localRef.current.pause();
        setCurTime(target);
      } else {
        pendingSeekRef.current = { sec: target, autoplay };
      }
    } else if (
      ytReadyRef.current &&
      ytPlayerRef.current &&
      (ytPlayerRef.current.seekTo || ytPlayerRef.current.cueVideoById)
    ) {
      userSeekingRef.current = true;
      if (autoplay) {
        ytPlayerRef.current.seekTo?.(target, true);
        ytPlayerRef.current.playVideo?.();
      } else if (typeof ytPlayerRef.current.cueVideoById === 'function') {
        ytPlayerRef.current.cueVideoById({ videoId, startSeconds: target });
      } else {
        ytPlayerRef.current.pauseVideo?.();
      }
      setCurTime(target);
      window.setTimeout(() => {
        userSeekingRef.current = false;
      }, 900);
    } else {
      pendingSeekRef.current = { sec: target, autoplay };
    }
  }, [seekSignal?.nonce]);

  const nudge = (delta: number) => {
    userSeekingRef.current = true;
    if (sourceMode === 'local' && localRef.current) {
      const next = Math.max(0, localRef.current.currentTime + delta);
      localRef.current.currentTime = next;
      setCurTime(next);
    } else if (sourceMode === 'youtube' && ytPlayerRef.current?.getCurrentTime) {
      const next = Math.max(0, Number(ytPlayerRef.current.getCurrentTime()) + delta);
      ytPlayerRef.current.seekTo(next, true);
      setCurTime(next);
    }
    window.setTimeout(() => {
      userSeekingRef.current = false;
    }, 600);
  };

  const jumpBeforeClip = () => {
    const target = Math.max(0, startSec - 10);
    setLoopClip(false);
    if (sourceMode !== 'youtube') {
      pendingSeekRef.current = { sec: target, autoplay: true };
      setSourceMode('youtube');
      return;
    }
    if (ytReadyRef.current && ytPlayerRef.current?.seekTo) {
      ytPlayerRef.current.seekTo(target, true);
      ytPlayerRef.current.playVideo?.();
      setCurTime(target);
    } else {
      pendingSeekRef.current = { sec: target, autoplay: true };
    }
  };

  const url =
    youtubeUrl || (videoId ? `https://www.youtube.com/watch?v=${videoId}&t=${Math.floor(startSec)}s` : '');

  return (
    <div className="flex flex-col gap-1.5 text-[11px]">
      {videoTitle && (
        <div
          className="text-[10px] font-medium truncate opacity-85"
          title={videoTitle}
        >
          {videoTitle}
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-1 shrink-0">
        <div className="flex items-center gap-1">
          {localVideoUrl && (
            <button
              type="button"
              onClick={() => {
                setSourceMode('local');
                setLoopClip(true);
              }}
              className={`px-1.5 py-0.5 rounded border text-[10px] font-medium cursor-pointer ${
                sourceMode === 'local'
                  ? 'border-sky-400/60 bg-sky-500/15 text-sky-200'
                  : 'opacity-70 hover:opacity-100'
              }`}
              style={sourceMode !== 'local' ? { borderColor: 'var(--border-main)' } : undefined}
            >
              MP4
            </button>
          )}
          <button
            type="button"
            onClick={() => {
              setSourceMode('youtube');
              setLoopClip(false);
            }}
            className={`px-1.5 py-0.5 rounded border text-[10px] font-medium cursor-pointer ${
              sourceMode === 'youtube'
                ? 'border-sky-400/60 bg-sky-500/15 text-sky-200'
                : 'opacity-70 hover:opacity-100'
            }`}
            style={sourceMode !== 'youtube' ? { borderColor: 'var(--border-main)' } : undefined}
          >
            YouTube
          </button>
          <span className="font-mono text-[10px] px-1 opacity-75">{fmtTime(curTime)}</span>
        </div>

        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={() => nudge(-1)}
            className="p-0.5 rounded border hover:bg-white/10 cursor-pointer"
            style={{ borderColor: 'var(--border-main)' }}
            title="Back 1 second"
          >
            <SkipBack size={10} />
          </button>
          <button
            type="button"
            onClick={() => setLoopClip((v) => !v)}
            className={`p-0.5 rounded border cursor-pointer ${
              loopClip ? 'border-emerald-400/60 bg-emerald-500/15 text-emerald-300' : 'opacity-60 hover:opacity-100'
            }`}
            style={!loopClip ? { borderColor: 'var(--border-main)' } : undefined}
            title={loopClip ? 'Loop clip ON (click to scrub freely)' : 'Loop clip OFF (click to loop start–end)'}
          >
            <Repeat size={10} />
          </button>
          <button
            type="button"
            onClick={() => nudge(1)}
            className="p-0.5 rounded border hover:bg-white/10 cursor-pointer"
            style={{ borderColor: 'var(--border-main)' }}
            title="Forward 1 second"
          >
            <SkipForward size={10} />
          </button>
          {videoId && (
            <button
              type="button"
              onClick={jumpBeforeClip}
              className="px-1.5 py-0.5 rounded border text-[9px] hover:bg-white/10 cursor-pointer flex items-center gap-0.5"
              style={{ borderColor: 'var(--border-main)' }}
              title="Jump 10 seconds before clip start on full YouTube VOD"
            >
              <RotateCcw size={9} /> -10s
            </button>
          )}
          {onMarkIn && (
            <button
              type="button"
              onClick={() => onMarkIn(curTime)}
              className="px-1.5 py-0.5 rounded border text-[9px] hover:bg-white/10 cursor-pointer"
              style={{ borderColor: 'var(--border-main)' }}
              title="Set clip start to current playhead"
            >
              In
            </button>
          )}
          {onMarkOut && (
            <button
              type="button"
              onClick={() => onMarkOut(curTime)}
              className="px-1.5 py-0.5 rounded border text-[9px] hover:bg-white/10 cursor-pointer"
              style={{ borderColor: 'var(--border-main)' }}
              title="Set clip end to current playhead"
            >
              Out
            </button>
          )}
        </div>
      </div>

      <div
        className="aspect-video w-full rounded-lg border overflow-hidden bg-black relative flex items-center justify-center shrink-0"
        style={{ borderColor: 'var(--border-main)' }}
      >
        {sourceMode === 'local' && localVideoUrl ? (
          <video
            key={localVideoUrl}
            ref={localRef}
            src={localVideoUrl}
            controls
            loop={loopClip}
            onLoadedMetadata={(e) => {
              if (pendingSeekRef.current) {
                const { sec, autoplay } = pendingSeekRef.current;
                pendingSeekRef.current = null;
                const target = Math.max(0, sec);
                e.currentTarget.currentTime = target;
                if (autoplay) e.currentTarget.play().catch(() => {});
                setCurTime(target);
              }
            }}
            onTimeUpdate={(e) => {
              const t = e.currentTarget.currentTime;
              setCurTime(t);
              onTimeUpdate?.(t, 'local');
            }}
            className="w-full h-full object-contain"
          />
        ) : !videoId ? (
          <div className="text-center space-y-1 opacity-65 p-3">
            <VideoIcon size={22} className="mx-auto" />
            <div className="text-[11px]">Select or add a YouTube video</div>
          </div>
        ) : !embedAllowed || embedErr ? (
          <div className="text-center space-y-2 p-3 max-w-xs">
            <div className="text-[11px] font-semibold text-amber-300">
              Embed Unavailable {embedErr ? `(${embedErr})` : ''}
            </div>
            <div className="flex flex-wrap justify-center gap-1.5">
              {onDownloadFallback && (
                <button
                  type="button"
                  onClick={onDownloadFallback}
                  className="px-2 py-1 rounded text-white text-[10px] font-medium flex items-center gap-1 cursor-pointer"
                  style={{ background: 'var(--accent)' }}
                >
                  <Download size={10} /> Save MP4
                </button>
              )}
              {url && onOpenExternal && (
                <button
                  type="button"
                  onClick={() => onOpenExternal(url)}
                  className="px-2 py-1 rounded border text-[10px] flex items-center gap-1 cursor-pointer"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <ExternalLink size={10} /> Open YT
                </button>
              )}
            </div>
          </div>
        ) : (
          <div ref={ytHostRef} className="w-full h-full" />
        )}
      </div>
    </div>
  );
}
