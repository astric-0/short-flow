import { useEffect, type RefObject } from 'react';

/**
 * Attaches Space (play/pause) and ArrowLeft/ArrowRight (±5s seek) keyboard shortcuts
 * to a video element while ignoring keystrokes inside form inputs.
 */
export function useVideoScrubKeys(
  videoRef: RefObject<HTMLVideoElement | null>,
  enabled = true
) {
  useEffect(() => {
    if (!enabled) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.repeat || e.isComposing || e.ctrlKey || e.metaKey || e.altKey) return;
      const el = e.target as HTMLElement | null;
      const tag = el?.tagName?.toLowerCase();
      if (
        tag === 'input' ||
        tag === 'textarea' ||
        tag === 'select' ||
        tag === 'button' ||
        el?.isContentEditable
      ) {
        return;
      }
      const vid = videoRef.current;
      if (!vid) return;
      if (e.code === 'Space') {
        // Intercept in capture phase so focused native <video controls> doesn't double-toggle play/pause.
        e.preventDefault();
        e.stopPropagation();
        if (vid.paused) void vid.play();
        else vid.pause();
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault();
        e.stopPropagation();
        vid.currentTime = Math.max(0, vid.currentTime - 5);
      } else if (e.key === 'ArrowRight') {
        e.preventDefault();
        e.stopPropagation();
        vid.currentTime = Math.min(vid.duration || vid.currentTime + 5, vid.currentTime + 5);
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [videoRef, enabled]);
}
