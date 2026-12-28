import React from 'react';
import type { EditorEditScope, EditorNote, EditorProject } from '../../types';

export type LeftTab = 'clips' | 'assets';
export type RightTab = 'chat' | 'notes' | 'captions' | 'music' | 'tweaks';
export type PlayerTab = 'draft' | 'clip' | 'studio';

export const DEFAULT_EDIT_SCOPE: EditorEditScope = {
  cuts: true,
  captions: true,
  comments: true,
  memes: true,
  zooms: true,
  sfx: true,
  bgm: true,
};

export const EDIT_SCOPE_ITEMS: { key: keyof EditorEditScope; label: string; shortLabel: string }[] = [
  { key: 'cuts', label: 'Cuts / Trims', shortLabel: 'Cuts' },
  { key: 'captions', label: 'Captions (CC)', shortLabel: 'CC' },
  { key: 'comments', label: 'Comments', shortLabel: 'Comments' },
  { key: 'memes', label: 'Memes / GIFs', shortLabel: 'Memes' },
  { key: 'zooms', label: 'Zooms', shortLabel: 'Zooms' },
  { key: 'sfx', label: 'SFX', shortLabel: 'SFX' },
  { key: 'bgm', label: 'BGM', shortLabel: 'BGM' },
];

export const EDIT_SCOPE_PRESETS: { id: string; label: string; scope: EditorEditScope }[] = [
  {
    id: 'full',
    label: 'Full',
    scope: { ...DEFAULT_EDIT_SCOPE },
  },
  {
    id: 'cc_comments',
    label: 'CC + Comments',
    scope: { cuts: false, captions: true, comments: true, memes: false, zooms: false, sfx: false, bgm: false },
  },
  {
    id: 'cc_only',
    label: 'CC Only',
    scope: { cuts: false, captions: true, comments: false, memes: false, zooms: false, sfx: false, bgm: false },
  },
  {
    id: 'memes',
    label: 'Memes',
    scope: { cuts: false, captions: true, comments: false, memes: true, zooms: false, sfx: true, bgm: false },
  },
  {
    id: 'comments',
    label: 'Comments',
    scope: { cuts: false, captions: false, comments: true, memes: false, zooms: false, sfx: false, bgm: false },
  },
];

export function resolveEditScope(p?: EditorProject | null): EditorEditScope {
  if (!p?.scope) return { ...DEFAULT_EDIT_SCOPE };
  return {
    cuts: Boolean(p.scope.cuts),
    captions: Boolean(p.scope.captions),
    comments: Boolean(p.scope.comments),
    memes: Boolean(p.scope.memes),
    zooms: Boolean(p.scope.zooms),
    sfx: Boolean(p.scope.sfx),
    bgm: Boolean(p.scope.bgm),
  };
}

export function formatScopeSummary(scope: EditorEditScope): string {
  const allOn = EDIT_SCOPE_ITEMS.every((it) => scope[it.key]);
  if (allOn) return 'Full Edit';
  const active = EDIT_SCOPE_ITEMS.filter((it) => scope[it.key]).map((it) => it.shortLabel);
  if (active.length === 0) return 'Custom (None ON)';
  return active.join(' · ') + (scope.cuts ? '' : ' (Uncut)');
}

export function allowsNoteKind(kind: string, scope: EditorEditScope, assetPath?: string): boolean {
  const k = (kind || '').trim().toLowerCase();
  switch (k) {
    case 'gif':
    case 'cutaway':
    case 'meme':
      return scope.memes;
    case 'comment':
      return scope.comments;
    case 'zoom':
      return scope.zooms;
    case 'sfx':
      return scope.sfx;
    case 'cut':
      return scope.cuts;
    case 'caption':
      return scope.captions;
    case 'cut_bgm':
      return scope.bgm;
    case 'overlay':
      return (assetPath || '').trim() !== '' ? scope.memes : scope.memes || scope.comments;
    default:
      return true;
  }
}

export function allowsNote(n: EditorNote, scope: EditorEditScope): boolean {
  return allowsNoteKind(n.kind, scope, n.assetPath);
}

export function scopeKeyForNote(n: EditorNote): { key: keyof EditorEditScope; label: string } | null {
  const k = (n.kind || '').trim().toLowerCase();
  switch (k) {
    case 'gif':
    case 'cutaway':
    case 'meme':
      return { key: 'memes', label: 'Memes' };
    case 'comment':
      return { key: 'comments', label: 'Comments' };
    case 'zoom':
      return { key: 'zooms', label: 'Zooms' };
    case 'sfx':
      return { key: 'sfx', label: 'SFX' };
    case 'cut':
      return { key: 'cuts', label: 'Cuts' };
    case 'caption':
      return { key: 'captions', label: 'CC' };
    case 'cut_bgm':
      return { key: 'bgm', label: 'BGM' };
    case 'overlay':
      return (n.assetPath || '').trim() !== ''
        ? { key: 'memes', label: 'Memes' }
        : { key: 'comments', label: 'Comments' };
    default:
      return null;
  }
}

export const CAPTION_MODE_OPTIONS: { value: string; label: string }[] = [
  { value: 'ai_only', label: 'AI Audio (Hinglish)' },
  { value: 'whisper_ai', label: 'Whisper + Text Polish' },
  { value: 'whisper_only', label: 'Whisper + VAD (Fast · 0 Tokens)' },
];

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
