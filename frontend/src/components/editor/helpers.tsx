import React from 'react';

export type LeftTab = 'clips' | 'assets';
export type RightTab = 'chat' | 'notes' | 'captions' | 'tweaks';
export type PlayerTab = 'draft' | 'clip' | 'studio';

export interface EditorPulseEvent {
  id: string;
  detail: string;
  timestamp: string;
}

export const ASPECT_PRESETS: { id: string; label: string; sub: string; w: number; h: number }[] = [
  { id: '16:9', label: '16:9', sub: 'Landscape', w: 16, h: 9 },
  { id: '9:16', label: '9:16', sub: 'Short / Reel', w: 9, h: 16 },
  { id: '4:3', label: '4:3', sub: 'Classic', w: 4, h: 3 },
  { id: '3:4', label: '3:4', sub: 'Portrait', w: 3, h: 4 },
  { id: '1:1', label: '1:1', sub: 'Square', w: 1, h: 1 },
];

export const BORROW_SLOTS = [
  { id: 'pacing', label: 'Pacing' },
  { id: 'caption_timing', label: 'Caption timing' },
  { id: 'caption_look', label: 'Caption look' },
  { id: 'memes_sfx', label: 'Memes / SFX' },
  { id: 'framing', label: 'Framing' },
];

export function parseAspectRatio(fmt?: string): { w: number; h: number; label: string } {
  const raw = (fmt || '9:16').trim().toLowerCase().replace('x', ':');
  const parts = raw.split(':');
  if (parts.length === 2) {
    const w = Number(parts[0]);
    const h = Number(parts[1]);
    if (Number.isFinite(w) && Number.isFinite(h) && w > 0 && h > 0) {
      return { w, h, label: `${parts[0].trim()}:${parts[1].trim()}` };
    }
  }
  return { w: 9, h: 16, label: '9:16' };
}

export function AspectRatioIcon({
  w,
  h,
  size = 18,
  dashed = false,
}: {
  w: number;
  h: number;
  size?: number;
  dashed?: boolean;
}) {
  const safeW = w > 0 ? w : 1;
  const safeH = h > 0 ? h : 1;
  const boxW = safeW >= safeH ? size : Math.max(6, Math.round((size * safeW) / safeH));
  const boxH = safeH >= safeW ? size : Math.max(6, Math.round((size * safeH) / safeW));
  return (
    <span
      className="inline-flex items-center justify-center shrink-0"
      style={{ width: size, height: size }}
    >
      <span
        className={`rounded-[3px] border-[1.5px] ${dashed ? 'border-dashed' : ''}`}
        style={{ width: boxW, height: boxH, borderColor: 'currentColor' }}
      />
    </span>
  );
}

const IMAGE_EXT_RE = /\.(png|jpe?g|gif|webp|bmp|svg)$/i;

export function isImagePath(p?: string): boolean {
  return Boolean(p && IMAGE_EXT_RE.test(p));
}

export function basename(p: string): string {
  const parts = p.split(/[\\/]/);
  return parts[parts.length - 1] || p;
}

export function fmtTime(sec: number): string {
  const s = Math.max(0, Math.floor(sec || 0));
  const m = Math.floor(s / 60);
  const rem = s % 60;
  return `${String(m).padStart(2, '0')}:${String(rem).padStart(2, '0')}`;
}

export function fmtSizeMB(bytes?: number): string {
  if (!bytes || bytes <= 0) return '';
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
