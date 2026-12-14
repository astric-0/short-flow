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
  }, [videoRef, enabled]);
}
