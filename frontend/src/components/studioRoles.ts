import type { StudioBlueprintItem, StudioOutputItem } from '../types';

export type CanonicalBlueprintRole =
  | 'auto'
  | 'hero'
  | 'background'
  | 'logo'
  | 'text_plate'
  | 'font_style'
  | 'badge'
  | 'signature'
  | 'scrim'
  | 'overlay'
  | 'layout_reference'
  | 'mood_reference';

export interface RoleMeta {
  value: string;
  label: string;
  badgeCls: string;
}

export const ROLE_META: Record<CanonicalBlueprintRole, RoleMeta> = {
  auto: {
    value: 'auto',
    label: 'Auto (AI Detect)',
    badgeCls: 'bg-slate-500/20 text-slate-200 border border-slate-400/35',
  },
  hero: {
    value: 'hero',
    label: 'Hero / Subject',
    badgeCls: 'bg-purple-500/20 text-purple-200 border border-purple-400/35',
  },
  background: {
    value: 'background',
    label: 'Background / Scene',
    badgeCls: 'bg-sky-500/20 text-sky-200 border border-sky-400/35',
  },
  logo: {
    value: 'logo',
    label: 'Logo',
    badgeCls: 'bg-rose-500/20 text-rose-200 border border-rose-400/35',
  },
  text_plate: {
    value: 'text_plate',
    label: 'Text Plate',
    badgeCls: 'bg-orange-500/20 text-orange-200 border border-orange-400/35',
  },
  font_style: {
    value: 'font_style',
    label: 'Font / Typography',
    badgeCls: 'bg-amber-500/20 text-amber-200 border border-amber-400/35',
  },
  badge: {
    value: 'badge',
    label: 'Badge / Pill',
    badgeCls: 'bg-pink-500/20 text-pink-200 border border-pink-400/35',
  },
  signature: {
    value: 'signature',
    label: 'Signature / Bar',
    badgeCls: 'bg-emerald-500/20 text-emerald-200 border border-emerald-400/35',
  },
  scrim: {
    value: 'scrim',
    label: 'Scrim / Glow',
    badgeCls: 'bg-indigo-500/20 text-indigo-200 border border-indigo-400/35',
  },
  overlay: {
    value: 'overlay',
    label: 'Overlay / Prop',
    badgeCls: 'bg-teal-500/20 text-teal-200 border border-teal-400/35',
  },
  layout_reference: {
    value: 'layout_reference',
    label: 'Layout / Sketch',
    badgeCls: 'bg-fuchsia-500/15 text-fuchsia-200 border border-dashed border-fuchsia-400/40',
  },
  mood_reference: {
    value: 'mood_reference',
    label: 'Color / Mood Ref',
    badgeCls: 'bg-cyan-500/15 text-cyan-200 border border-dashed border-cyan-400/40',
  },
};

export const ROLE_OPTIONS: { value: StudioBlueprintItem['role']; label: string }[] = [
  { value: 'auto', label: ROLE_META.auto.label },
  { value: 'hero', label: ROLE_META.hero.label },
  { value: 'background', label: ROLE_META.background.label },
  { value: 'logo', label: ROLE_META.logo.label },
  { value: 'text_plate', label: ROLE_META.text_plate.label },
  { value: 'font_style', label: ROLE_META.font_style.label },
  { value: 'badge', label: ROLE_META.badge.label },
  { value: 'signature', label: ROLE_META.signature.label },
  { value: 'scrim', label: ROLE_META.scrim.label },
  { value: 'overlay', label: ROLE_META.overlay.label },
  { value: 'layout_reference', label: ROLE_META.layout_reference.label },
  { value: 'mood_reference', label: ROLE_META.mood_reference.label },
];

export function normalizeRoleKey(role?: string): string {
  const r = (role || '').trim().toLowerCase();
  if (!r) return 'auto';
  if (r === 'other') return 'overlay';
  return r;
}

export function getRoleMeta(role?: string): RoleMeta {
  const key = normalizeRoleKey(role);
  if (key in ROLE_META) {
    return ROLE_META[key as CanonicalBlueprintRole];
  }
  if (key.endsWith('_reference')) {
    const base = key.replace(/_reference$/, '');
    const baseMeta = base in ROLE_META ? ROLE_META[base as CanonicalBlueprintRole] : null;
    if (baseMeta) {
      return {
        value: key,
        label: `${baseMeta.label} Ref`,
        badgeCls: `${baseMeta.badgeCls} border-dashed`,
      };
    }
  }
  return {
    value: key,
    label: key.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase()),
    badgeCls: 'bg-white/10 text-white/80 border border-white/15',
  };
}

export function defaultModeForRole(role: string): string {
  switch (normalizeRoleKey(role)) {
    case 'badge':
    case 'signature':
    case 'logo':
    case 'text_plate':
    case 'scrim':
    case 'overlay':
      return 'exact';
    case 'font_style':
      return 'ai_render_style';
    case 'layout_reference':
      return 'explore';
    case 'mood_reference':
      return 'inspo';
    default:
      return 'adapt';
  }
}

/**
 * Single shared role/mode classifier used by both Left Explorer attachment routing
 * and Blueprint dropzone ingestion. Defaults unmatched filenames to "auto" so the
 * AI classifies them accurately instead of mislabeling ambiguous files as "background".
 */
export function inferRoleAndMode(
  relPath: string,
  name: string,
  explicitRole?: string
): { role: StudioBlueprintItem['role']; mode: string } {
  const explicit = normalizeRoleKey(explicitRole);
  if (explicitRole && explicit !== 'auto') {
    if (explicit === 'layout_reference') {
      return { role: 'layout_reference', mode: 'explore' };
    }
    if (explicit === 'reference' || explicit === 'mood_reference') {
      return { role: 'mood_reference', mode: 'inspo' };
    }
    if (explicit === 'font_style_reference' || explicit === 'font_style') {
      return { role: 'font_style', mode: 'ai_render_style' };
    }
    if (explicit.endsWith('_reference')) {
      const base = explicit.replace(/_reference$/, '');
      if (base in ROLE_META) {
        return { role: base as StudioBlueprintItem['role'], mode: 'inspo' };
      }
      return { role: 'auto', mode: 'inspo' };
    }
    if (explicit in ROLE_META) {
      return {
        role: explicit as StudioBlueprintItem['role'],
        mode: defaultModeForRole(explicit),
      };
    }
  }

  const hay = `${relPath} ${name}`.toLowerCase();
  if (hay.includes('sketch') || hay.includes('wireframe') || hay.includes('layout')) {
    return { role: 'layout_reference', mode: 'explore' };
  }
  if (hay.includes('mood') || hay.includes('palette') || hay.includes('grade')) {
    return { role: 'mood_reference', mode: 'inspo' };
  }
  if (hay.includes('text_plate') || hay.includes('title_plate') || hay.includes('plate')) {
    return { role: 'text_plate', mode: 'exact' };
  }
  if (hay.includes('font') || hay.includes('typo')) {
    return { role: 'font_style', mode: 'ai_render_style' };
  }
  if (hay.includes('signature') || hay.includes('watermark') || hay.includes('bottom_')) {
    return { role: 'signature', mode: 'exact' };
  }
  if (hay.includes('scrim') || hay.includes('mist') || hay.includes('haze') || hay.includes('glow')) {
    return { role: 'scrim', mode: 'exact' };
  }
  if (hay.includes('logo')) {
    return { role: 'logo', mode: 'exact' };
  }
  if (hay.includes('badge') || hay.includes('sticker') || hay.includes('emote')) {
    return { role: 'badge', mode: 'exact' };
  }
  if (hay.includes('overlay')) {
    return { role: 'overlay', mode: 'exact' };
  }
  if (hay.includes('mascot') || hay.includes('character') || hay.includes('hero')) {
    return { role: 'hero', mode: 'adapt' };
  }
  if (/\b(bg|background|scene)\b/.test(hay) || hay.includes('_bg') || hay.includes('bg_')) {
    return { role: 'background', mode: 'adapt' };
  }
  return { role: 'auto', mode: 'adapt' };
}

export function isCompositeOutputFilename(p?: string): boolean {
  if (!p) return false;
  const parts = p.trim().split(/[\\/]/);
  const base = (parts[parts.length - 1] || '').toLowerCase();
  if (!base) return false;
  return (
    base.includes('_1920x1080.') ||
    base.includes('_1080x1920.') ||
    base.includes('_thumb_') ||
    base.includes('thumb_preview') ||
    base.includes('_qa_grid.')
  );
}

export function isCompositeOutputItem(o: StudioOutputItem): boolean {
  if ((o.kind || '').toLowerCase() !== 'image') return false;
  const id = (o.id || '').trim().toLowerCase();
  if (id.startsWith('p2-thumb-') || id.includes('-thumb-')) return true;
  return isCompositeOutputFilename(o.localPath);
}
