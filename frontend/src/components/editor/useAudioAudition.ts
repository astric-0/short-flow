import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../../api';

export interface AudioAuditionController {
  playingPath: string;
  isPlaying: boolean;
  loading: boolean;
  error: string;
  currentTime: number;
  duration: number;
  toggle: (source: string) => Promise<void>;
  seek: (sec: number) => void;
  stop: () => void;
}

export function useAudioAudition(projectId?: string): AudioAuditionController {
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const urlCacheRef = useRef<Record<string, string>>({});
  const [playingPath, setPlayingPath] = useState('');
  const [isPlaying, setIsPlaying] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);

  const stop = useCallback(() => {
    const el = audioRef.current;
    if (el) {
      el.pause();
      el.currentTime = 0;
    }
    setIsPlaying(false);
    setLoading(false);
    setError('');
    setCurrentTime(0);
  }, []);

  useEffect(() => {
    stop();
    setPlayingPath('');
    setDuration(0);
  }, [projectId, stop]);

  useEffect(() => {
    return () => {
      if (audioRef.current) {
        audioRef.current.pause();
        audioRef.current = null;
      }
    };
  }, []);

  const ensureAudio = useCallback(() => {
    if (!audioRef.current) {
      const el = new Audio();
      el.onloadedmetadata = () => {
        setDuration(el.duration || 0);
        setLoading(false);
      };
      el.oncanplay = () => setLoading(false);
      el.ontimeupdate = () => setCurrentTime(el.currentTime || 0);
      el.onended = () => {
        setIsPlaying(false);
        setLoading(false);
        setCurrentTime(0);
      };
      el.onerror = () => {
        setIsPlaying(false);
        setLoading(false);
        setError('Could not load audio stream');
      };
      audioRef.current = el;
    }
    return audioRef.current;
  }, []);

  const toggle = useCallback(
    async (source: string) => {
      const clean = (source || '').trim();
      if (!clean) return;
      const el = ensureAudio();
      setError('');
      if (playingPath === clean) {
        if (el.paused) {
          setLoading(true);
          try {
            await el.play();
            setIsPlaying(true);
            setLoading(false);
          } catch {
            setIsPlaying(false);
            setLoading(false);
            setError('Playback failed');
          }
        } else {
          el.pause();
          setIsPlaying(false);
          setLoading(false);
        }
        return;
      }
      el.pause();
      setLoading(true);
      try {
        let url = clean;
        if (!/^https?:\/\//i.test(clean)) {
          url = urlCacheRef.current[clean];
          if (!url) {
            url = await api.editorRegisterLocalMedia(clean);
            urlCacheRef.current[clean] = url;
          }
        }
        el.src = url;
        el.currentTime = 0;
        setPlayingPath(clean);
        setCurrentTime(0);
        setDuration(0);
        await el.play();
        setIsPlaying(true);
        setLoading(false);
      } catch (e: any) {
        setIsPlaying(false);
        setLoading(false);
        setError(e?.message || 'Could not play audio');
      }
    },
    [ensureAudio, playingPath]
  );

  const seek = useCallback((sec: number) => {
    const el = audioRef.current;
    if (!el || !Number.isFinite(sec)) return;
    el.currentTime = Math.max(0, sec);
    setCurrentTime(el.currentTime);
  }, []);

  return {
    playingPath,
    isPlaying,
    loading,
    error,
    currentTime,
    duration,
    toggle,
    seek,
    stop,
  };
}
