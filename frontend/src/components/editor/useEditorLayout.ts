import React, { useCallback, useEffect, useState } from 'react';

const LEGACY_LAYOUT_KEY = 'shortflow.editor.layout.v3';
const LANDSCAPE_KEY = 'shortflow.editor.layout.v4.landscape';
const PORTRAIT_KEY = 'shortflow.editor.layout.v4.portrait';

export type EditorLayoutProfile = 'landscape' | 'portrait';

export interface EditorLayout {
  leftW: number;
  rightW: number;
  pulseH: number;
  storyboardH: number;
  notesH: number;
  storyboardCollapsed: boolean;
}

const MIN_LEFT_W = 180;
const MIN_CENTER_W = 240;
const MIN_RIGHT_W = 260;

function getViewportWidth(): number {
  if (typeof window === 'undefined') return 1440;
  return Math.max(900, window.innerWidth || 1440);
}

function defaultLayoutFor(profile: EditorLayoutProfile, winW = getViewportWidth()): EditorLayout {
  if (profile === 'landscape') {
    const targetRight = Math.min(760, Math.max(360, Math.round(winW * 0.48)));
    return clampLayoutToViewport(
      {
        leftW: 245,
        rightW: targetRight,
        pulseH: 108,
        storyboardH: 104,
        notesH: 142,
        storyboardCollapsed: true,
      },
      winW
    );
  }
  return clampLayoutToViewport(
    {
      leftW: 265,
      rightW: 370,
      pulseH: 108,
      storyboardH: 104,
      notesH: 142,
      storyboardCollapsed: true,
    },
    winW
  );
}

export function clampLayoutToViewport(l: EditorLayout, winW = getViewportWidth()): EditorLayout {
  const safeW = Math.max(900, winW);
  const maxLeftCap = Math.max(MIN_LEFT_W, Math.min(480, Math.floor(safeW * 0.42)));
  let leftW = Math.max(MIN_LEFT_W, Math.min(maxLeftCap, Number(l.leftW) || 265));
  const maxRight = Math.max(
    MIN_RIGHT_W,
    Math.min(Math.floor(safeW * 0.72), safeW - leftW - MIN_CENTER_W - 12)
  );
  const rightW = Math.max(MIN_RIGHT_W, Math.min(maxRight, Number(l.rightW) || 370));
  const maxLeftAfter = Math.max(MIN_LEFT_W, Math.min(maxLeftCap, safeW - rightW - MIN_CENTER_W - 12));
  leftW = Math.max(MIN_LEFT_W, Math.min(maxLeftAfter, leftW));
  return {
    leftW,
    rightW,
    pulseH: Math.max(72, Math.min(360, Number(l.pulseH) || 108)),
    storyboardH: Math.max(80, Math.min(360, Number(l.storyboardH) || 104)),
    notesH: Math.max(90, Math.min(320, Number(l.notesH) || 142)),
    storyboardCollapsed: l.storyboardCollapsed === undefined ? true : Boolean(l.storyboardCollapsed),
  };
}

function loadProfileLayout(profile: EditorLayoutProfile): EditorLayout {
  const key = profile === 'landscape' ? LANDSCAPE_KEY : PORTRAIT_KEY;
  try {
    const raw = localStorage.getItem(key);
    if (raw) {
      return clampLayoutToViewport(JSON.parse(raw));
    }
    if (profile === 'portrait') {
      const legacyRaw = localStorage.getItem(LEGACY_LAYOUT_KEY);
      if (legacyRaw) {
        return clampLayoutToViewport(JSON.parse(legacyRaw));
      }
    }
  } catch {
    // ignore storage errors
  }
  return defaultLayoutFor(profile);
}

export function useEditorLayout(profile: EditorLayoutProfile = 'portrait') {
  const [layouts, setLayouts] = useState<{ landscape: EditorLayout; portrait: EditorLayout }>(() => ({
    landscape: loadProfileLayout('landscape'),
    portrait: loadProfileLayout('portrait'),
  }));

  useEffect(() => {
    try {
      localStorage.setItem(LANDSCAPE_KEY, JSON.stringify(layouts.landscape));
      localStorage.setItem(PORTRAIT_KEY, JSON.stringify(layouts.portrait));
    } catch {
      // ignore storage errors
    }
  }, [layouts]);

  useEffect(() => {
    const onResize = () => {
      const winW = getViewportWidth();
      setLayouts((prev) => ({
        landscape: clampLayoutToViewport(prev.landscape, winW),
        portrait: clampLayoutToViewport(prev.portrait, winW),
      }));
    };
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  const layout = layouts[profile];

  const setLayout: React.Dispatch<React.SetStateAction<EditorLayout>> = useCallback(
    (updater) => {
      const winW = getViewportWidth();
      setLayouts((prev) => {
        const cur = prev[profile];
        const nextRaw = typeof updater === 'function' ? updater(cur) : updater;
        return {
          ...prev,
          [profile]: clampLayoutToViewport(nextRaw, winW),
        };
      });
    },
    [profile]
  );

  const resetSplit = useCallback(
    (which: 'left' | 'right' | 'pulse' | 'storyboard' | 'notes') => {
      const def = defaultLayoutFor(profile, getViewportWidth());
      setLayout((cur) => {
        if (which === 'left') return { ...cur, leftW: def.leftW };
        if (which === 'right') return { ...cur, rightW: def.rightW };
        if (which === 'pulse') return { ...cur, pulseH: def.pulseH };
        if (which === 'storyboard') return { ...cur, storyboardH: def.storyboardH };
        return { ...cur, notesH: def.notesH };
      });
    },
    [profile, setLayout]
  );

  const startResize = (
    which: 'left' | 'right' | 'pulse' | 'storyboard' | 'notes',
    e: React.MouseEvent
  ) => {
    e.preventDefault();
    const startX = e.clientX;
    const startY = e.clientY;
    const init = layouts[profile];

    const onMove = (ev: MouseEvent) => {
      const winW = getViewportWidth();
      if (which === 'left') {
        const next = init.leftW + (ev.clientX - startX);
        setLayouts((prev) => ({
          ...prev,
          [profile]: clampLayoutToViewport({ ...prev[profile], leftW: next }, winW),
        }));
      } else if (which === 'right') {
        const next = init.rightW + (startX - ev.clientX);
        setLayouts((prev) => ({
          ...prev,
          [profile]: clampLayoutToViewport({ ...prev[profile], rightW: next }, winW),
        }));
      } else if (which === 'pulse') {
        const next = init.pulseH + (startY - ev.clientY);
        setLayouts((prev) => ({
          ...prev,
          [profile]: clampLayoutToViewport({ ...prev[profile], pulseH: next }, winW),
        }));
      } else if (which === 'storyboard') {
        const next = init.storyboardH + (startY - ev.clientY);
        setLayouts((prev) => ({
          ...prev,
          [profile]: clampLayoutToViewport({ ...prev[profile], storyboardH: next }, winW),
        }));
      } else {
        const next = init.notesH + (startY - ev.clientY);
        setLayouts((prev) => ({
          ...prev,
          [profile]: clampLayoutToViewport({ ...prev[profile], notesH: next }, winW),
        }));
      }
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  return { layout, setLayout, startResize, resetSplit };
}
