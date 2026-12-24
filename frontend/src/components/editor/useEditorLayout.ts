import React, { useEffect, useState } from 'react';

const LAYOUT_KEY = 'shortflow.editor.layout.v2';

export interface EditorLayout {
  leftW: number;
  rightW: number;
  storyboardH: number;
  notesH: number;
  storyboardCollapsed: boolean;
}

function loadLayout(): EditorLayout {
  try {
    const raw = localStorage.getItem(LAYOUT_KEY);
    if (raw) {
      const p = JSON.parse(raw);
      return {
        leftW: Math.max(180, Math.min(440, Number(p.leftW) || 260)),
        rightW: Math.max(240, Math.min(540, Number(p.rightW) || 330)),
        storyboardH: Math.max(84, Math.min(320, Number(p.storyboardH) || 112)),
        notesH: Math.max(96, Math.min(320, Number(p.notesH) || 142)),
        storyboardCollapsed: Boolean(p.storyboardCollapsed),
      };
    }
  } catch {
    // ignore storage errors
  }
  return { leftW: 260, rightW: 330, storyboardH: 112, notesH: 142, storyboardCollapsed: false };
}

export function useEditorLayout() {
  const [layout, setLayout] = useState<EditorLayout>(loadLayout);

  useEffect(() => {
    try {
      localStorage.setItem(LAYOUT_KEY, JSON.stringify(layout));
    } catch {
      // ignore storage errors
    }
  }, [layout]);

  const startResize = (
    which: 'left' | 'right' | 'storyboard' | 'notes',
    e: React.MouseEvent
  ) => {
    e.preventDefault();
    const startX = e.clientX;
    const startY = e.clientY;
    const init = layout;

    const onMove = (ev: MouseEvent) => {
      if (which === 'left') {
        const next = Math.max(180, Math.min(440, init.leftW + (ev.clientX - startX)));
        setLayout((cur) => ({ ...cur, leftW: next }));
      } else if (which === 'right') {
        const next = Math.max(240, Math.min(540, init.rightW + (startX - ev.clientX)));
        setLayout((cur) => ({ ...cur, rightW: next }));
      } else if (which === 'storyboard') {
        const next = Math.max(84, Math.min(320, init.storyboardH + (startY - ev.clientY)));
        setLayout((cur) => ({ ...cur, storyboardH: next }));
      } else {
        const next = Math.max(90, Math.min(300, init.notesH + (startY - ev.clientY)));
        setLayout((cur) => ({ ...cur, notesH: next }));
      }
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  return { layout, setLayout, startResize };
}
