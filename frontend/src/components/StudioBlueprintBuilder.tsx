import { useState, type CSSProperties, type DragEvent } from 'react';
import {
  AlertTriangle,
  ArrowRight,
  Check,
  ChevronDown,
  ChevronRight,
  Columns2,
  ImagePlus,
  LayoutTemplate,
  Lock,
  Plus,
  RotateCcw,
  Sparkles,
  Square,
  Swords,
  Trash2,
  Unlock,
  UserSquare2,
  Wand2,
  X,
} from 'lucide-react';
import type {
  StudioBlueprintInput,
  StudioBlueprintItem,
  StudioTurnAttachment,
} from '../types';
import {
  ROLE_OPTIONS,
  defaultModeForRole,
  getRoleMeta,
  inferRoleAndMode,
  isCompositeOutputFilename,
} from './studioRoles';

const STYLE_PILLS: { id: string; label: string; tip: string; icon: typeof Sparkles }[] = [
  { id: 'auto', label: 'Auto', tip: 'Let the agent pick the strongest composition style', icon: Wand2 },
  { id: 'big-face-hook', label: 'Face + Text', tip: 'Close-up expressive subject + bold 2-4 word hook', icon: UserSquare2 },
  { id: 'split-before-after', label: 'Split', tip: 'Two contrasting before/after states side-by-side', icon: Columns2 },
  { id: 'object-spotlight', label: 'Spotlight', tip: 'Centered hero item/weapon with glow & short hook', icon: Sparkles },
  { id: 'vs-tier', label: 'VS', tip: 'Head-to-head matchup or ranked comparison', icon: Swords },
  { id: 'clean-irl', label: 'Minimal', tip: 'Uncluttered single frame with subtle tag or no text', icon: Square },
];

const MODE_OPTIONS: Record<string, { value: string; label: string }[]> = {
  auto: [
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  hero: [
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  background: [
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  logo: [
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  text_plate: [
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  badge: [
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  signature: [
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  scrim: [
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'adapt', label: 'Use & Adapt' },
  ],
  overlay: [
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  font_style: [
    { value: 'ai_render_style', label: 'AI Render Exact Style' },
    { value: 'photopea_editable', label: 'Photopea Editable Text' },
  ],
  layout_reference: [
    { value: 'strict', label: 'Strict Layout' },
    { value: 'explore', label: 'Loose Layout' },
  ],
  mood_reference: [{ value: 'inspo', label: 'Style Only' }],
};

const QUICK_CHIPS: Record<string, { key: string; label: string }[]> = {
  hero: [
    { key: 'match_bg_colors', label: 'Match BG Colors' },
    { key: 'flip', label: 'Flip' },
    { key: 'remove_bg', label: 'Remove BG' },
    { key: 'add_rim_light', label: 'Add Rim Light' },
    { key: 'zoom_closer', label: 'Zoom Closer' },
    { key: 'keep_full_props', label: 'Keep Full Weapon/Props' },
  ],
  background: [
    { key: 'flip', label: 'Flip' },
    { key: 'clean_text_hud', label: 'Clean Text/HUD' },
    { key: 'soft_blur', label: 'Soft Blur' },
    { key: 'darken_contrast', label: 'Darken for Contrast' },
    { key: 'keep_focal_clear', label: 'Keep Focal Clear' },
    { key: 'extend_outpaint', label: 'Extend / Outpaint' },
  ],
  font_style: [
    { key: 'match_colors', label: 'Match Colors' },
    { key: 'match_texture_3d', label: 'Match Texture/3D' },
    { key: 'high_contrast', label: 'High Contrast' },
    { key: 'match_tilt', label: 'Match Tilt' },
  ],
  layout_reference: [
    { key: 'match_text_pos', label: 'Match Text Pos' },
    { key: 'match_hero_size', label: 'Match Hero Size' },
    { key: 'match_spacing', label: 'Match Spacing' },
  ],
  badge: [
    { key: 'remove_bg', label: 'Remove BG' },
    { key: 'subtle_glow', label: 'Subtle Glow' },
    { key: 'small_corner', label: 'Small Corner' },
  ],
  logo: [
    { key: 'remove_bg', label: 'Remove BG' },
    { key: 'subtle_glow', label: 'Subtle Glow' },
    { key: 'high_contrast', label: 'High Contrast' },
  ],
  text_plate: [
    { key: 'remove_bg', label: 'Remove BG' },
    { key: 'subtle_glow', label: 'Subtle Glow' },
    { key: 'high_contrast', label: 'High Contrast' },
  ],
  scrim: [
    { key: 'subtle_opacity', label: 'Subtle Opacity' },
    { key: 'soft_blur', label: 'Soft Blur' },
  ],
  overlay: [
    { key: 'remove_bg', label: 'Remove BG' },
    { key: 'subtle_opacity', label: 'Subtle Opacity' },
  ],
  signature: [
    { key: 'bottom_center', label: 'Bottom Center' },
    { key: 'subtle_opacity', label: 'Subtle Opacity' },
  ],
  mood_reference: [
    { key: 'color_palette', label: 'Color Palette' },
    { key: 'lighting_atmosphere', label: 'Lighting/Atmosphere' },
    { key: 'art_style', label: 'Art Style' },
  ],
};

const RESULT_BADGE: Record<string, { label: string; cls: string }> = {
  pending: { label: 'Pending', cls: 'bg-slate-500/20 text-slate-300 border-slate-400/30' },
  adapted: { label: 'Adapted', cls: 'bg-sky-500/20 text-sky-200 border-sky-400/40' },
  generated: { label: 'Generated', cls: 'bg-violet-500/20 text-violet-200 border-violet-400/40' },
  used_as_is: { label: 'Used As-Is', cls: 'bg-emerald-500/20 text-emerald-200 border-emerald-400/40' },
  flagged: { label: 'Flagged', cls: 'bg-amber-500/20 text-amber-200 border-amber-400/45' },
};

const CHECKERBOARD_STYLE: CSSProperties = {
  backgroundColor: '#12141a',
  backgroundImage:
    'linear-gradient(45deg, rgba(255,255,255,0.08) 25%, transparent 25%), linear-gradient(-45deg, rgba(255,255,255,0.08) 25%, transparent 25%), linear-gradient(45deg, transparent 75%, rgba(255,255,255,0.08) 75%), linear-gradient(-45deg, transparent 75%, rgba(255,255,255,0.08) 75%)',
  backgroundSize: '12px 12px',
  backgroundPosition: '0 0, 0 6px, 6px -6px, -6px 0',
};

function normalizeComparePath(p?: string): string {
  return (p || '').trim().replace(/\//g, '\\').toLowerCase();
}

function hasDistinctIsolatedResult(item: StudioBlueprintItem, compositePaths: string[]): boolean {
  const res = item.result;
  if (!res || !res.resultPath || !res.resultPreviewUrl) return false;
  if (res.status !== 'adapted' && res.status !== 'generated') return false;
  if (isCompositeOutputFilename(res.resultPath)) return false;
  const rp = normalizeComparePath(res.resultPath);
  if (!rp) return false;
  const sp = normalizeComparePath(item.sourcePath);
  if (sp && rp === sp) return false;
  for (const cp of compositePaths) {
    if (cp && normalizeComparePath(cp) === rp) return false;
  }
  return true;
}

function makeItemId(): string {
  return `bp-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
}

interface StudioBlueprintBuilderProps {
  blueprint: StudioBlueprintInput | null;
  stagedAttachments?: StudioTurnAttachment[];
  compositeOutputPaths?: string[];
  hideEmptyAddFromAttached?: boolean;
  onChangeBlueprint: (next: StudioBlueprintInput | null) => void;
  onHydrateAsset?: (itemKey: string) => Promise<StudioTurnAttachment>;
  onResolveLocalURL?: (localPath: string) => Promise<string>;
  onRedoItem?: (item: StudioBlueprintItem) => void;
  onRequestDeleteItem?: (item: StudioBlueprintItem) => void;
}

export function StudioBlueprintBuilder({
  blueprint,
  stagedAttachments = [],
  compositeOutputPaths = [],
  hideEmptyAddFromAttached = false,
  onChangeBlueprint,
  onHydrateAsset,
  onResolveLocalURL,
  onRedoItem,
  onRequestDeleteItem,
}: StudioBlueprintBuilderProps) {
  const [dropActive, setDropActive] = useState(false);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [compareItem, setCompareItem] = useState<StudioBlueprintItem | null>(null);
  const [previewImg, setPreviewImg] = useState<{ title: string; url: string; path?: string } | null>(null);
  const [expandedIds, setExpandedIds] = useState<Record<string, boolean>>({});

  const style = blueprint?.compositionStyle || 'auto';
  const items = blueprint?.items ?? [];

  const toggleExpand = (id: string) =>
    setExpandedIds((prev) => ({ ...prev, [id]: !prev[id] }));

  const updateBoard = (nextStyle: string, nextItems: StudioBlueprintItem[]) => {
    if (nextStyle === 'auto' && nextItems.length === 0) {
      onChangeBlueprint(null);
      return;
    }
    onChangeBlueprint({ compositionStyle: nextStyle, items: nextItems });
  };

  const addItem = (
    sourcePath: string,
    sourceName: string,
    sourcePreviewUrl: string,
    relPath: string
  ) => {
    if (!sourcePath && !sourceName) return;
    const { role, mode } = inferRoleAndMode(relPath, sourceName);
    const nextItem: StudioBlueprintItem = {
      id: makeItemId(),
      sourcePath,
      sourceName,
      sourcePreviewUrl,
      role,
      mode,
      tweaks: [],
      placement: role === 'hero' || role === 'badge' ? 'auto' : '',
    };
    setExpandedIds({ [nextItem.id]: true });
    updateBoard(style, [...items, nextItem]);
  };

  const patchItem = (id: string, patch: Partial<StudioBlueprintItem>) => {
    const configKeys: (keyof StudioBlueprintItem)[] = [
      'role',
      'mode',
      'tweaks',
      'customText',
      'placement',
      'note',
    ];
    const hasConfigChange = configKeys.some((k) => k in patch);
    const nextItems = items.map((it) => {
      if (it.id !== id) return it;
      const updated = { ...it, ...patch };
      if (!it.locked && hasConfigChange && it.result) {
        updated.result = { itemId: it.id, status: 'pending' };
      }
      return updated;
    });
    updateBoard(style, nextItems);
  };

  const toggleTweak = (it: StudioBlueprintItem, tweakKey: string) => {
    const cur = it.tweaks ?? [];
    const next = cur.includes(tweakKey) ? cur.filter((x) => x !== tweakKey) : [...cur, tweakKey];
    patchItem(it.id, { tweaks: next });
  };

  const handleDrop = async (e: DragEvent) => {
    e.preventDefault();
    setDropActive(false);
    const raw = e.dataTransfer.getData('application/x-shortflow-asset');
    if (!raw) return;
    try {
      const data = JSON.parse(raw);
      if (data.kind === 'merged' && data.key) {
        if (onHydrateAsset) {
          const att = await onHydrateAsset(data.key);
          addItem(att.localPath, att.name, att.previewUrl || data.previewUrl || '', data.relPath || att.relDir || '');
          return;
        }
        addItem(data.localPath || '', data.name || data.key, data.previewUrl || '', data.relPath || '');
      } else if (data.kind === 'local') {
        const entry = data.entry;
        const lp = data.localPath || entry?.path || '';
        const name = data.name || entry?.name || lp;
        let previewUrl = data.previewUrl || entry?.previewUrl || '';
        if (!previewUrl && lp && entry?.previewKind === 'image' && onResolveLocalURL) {
          previewUrl = await onResolveLocalURL(lp);
        }
        addItem(lp, name, previewUrl, data.relPath || '');
      }
    } catch {
      // ignore invalid drag payload
    }
  };

  return (
    <div className="space-y-2 text-[11px]">
      {/* 1. Compact 1-Row Composition Style Strip */}
      <div className="space-y-1">
        <div className="flex items-center justify-between gap-2">
          <span className="inline-flex items-center gap-1 text-[9px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
            <LayoutTemplate size={10} /> Style
          </span>
          {(items.length > 0 || style !== 'auto') && (
            <button
              type="button"
              onClick={() => onChangeBlueprint(null)}
              className="text-[9px] text-rose-300/85 hover:text-rose-200 cursor-pointer"
              title="Clear all items and reset style to Auto"
            >
              Clear Board
            </button>
          )}
        </div>
        <div className="flex flex-wrap gap-1">
          {STYLE_PILLS.map((sp) => {
            const Icon = sp.icon;
            const active = style === sp.id;
            return (
              <button
                key={sp.id}
                type="button"
                title={sp.tip}
                onClick={() => updateBoard(sp.id, items)}
                className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full border text-[9px] cursor-pointer transition-colors ${
                  active
                    ? 'border-sky-400/65 bg-sky-500/20 text-sky-200 font-semibold'
                    : 'opacity-75 hover:opacity-100'
                }`}
                style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
              >
                <Icon size={9} />
                {sp.label}
              </button>
            );
          })}
        </div>
      </div>

      {/* 2. Single Unlimited Multi-Image Dropzone */}
      <div
        onDragOver={(e) => {
          e.preventDefault();
          setDropActive(true);
        }}
        onDragLeave={() => setDropActive(false)}
        onDrop={handleDrop}
        className={`rounded-lg border border-dashed p-2 text-center space-y-1.5 transition-colors ${
          dropActive
            ? 'border-sky-400 bg-sky-500/15'
            : 'border-white/20 bg-white/[0.02] hover:border-sky-400/45'
        }`}
      >
        <div className="flex items-center justify-center gap-1.5 text-[10px]" style={{ color: 'var(--text-muted)' }}>
          <ImagePlus size={13} style={{ color: 'var(--accent)' }} className="shrink-0" />
          <span>Drop files here or use + in Left Explorer</span>
        </div>

        {!(hideEmptyAddFromAttached && stagedAttachments.length === 0) && (
          <div className="flex items-center justify-center gap-1.5">
            <button
              type="button"
              onClick={() => setPickerOpen((o) => !o)}
              className="inline-flex items-center gap-1 px-2 py-0.5 rounded border text-[9px] font-medium hover:opacity-85 cursor-pointer"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            >
              <Plus size={9} /> Add from Attached ({stagedAttachments.length})
            </button>
          </div>
        )}

        {pickerOpen && !(hideEmptyAddFromAttached && stagedAttachments.length === 0) && (
          <div
            className="rounded-lg border p-1.5 text-left space-y-1 max-h-36 overflow-y-auto"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
          >
            {stagedAttachments.length === 0 ? (
              <div className="text-[9px] px-1 py-0.5" style={{ color: 'var(--text-muted)' }}>
                No staged attachments yet — click <strong>+</strong> on any file in Left Explorer first.
              </div>
            ) : (
              stagedAttachments.map((att) => (
                <button
                  key={att.key || att.localPath}
                  type="button"
                  onClick={() => {
                    addItem(att.localPath, att.name, att.previewUrl || '', att.relDir || att.category || '');
                    setPickerOpen(false);
                  }}
                  className="w-full flex items-center gap-2 px-1.5 py-1 rounded hover:bg-white/10 text-[10px] cursor-pointer"
                >
                  {att.previewUrl && (
                    <img src={att.previewUrl} alt={att.name} className="w-5 h-5 rounded object-cover shrink-0" />
                  )}
                  <span className="truncate flex-1">{att.name}</span>
                  <Plus size={10} className="opacity-70 shrink-0" />
                </button>
              ))
            )}
          </div>
        )}
      </div>

      {/* 3. Collapsible Role-Aware Cards */}
      {items.length > 0 && (
        <div className="space-y-1.5">
          {items.map((it) => {
            const modes = MODE_OPTIONS[it.role] ?? MODE_OPTIONS.background;
            const chips = it.mode === 'exact' ? [] : QUICK_CHIPS[it.role] ?? [];
            const res = it.result;
            const isRefItem =
              it.mode === 'inspo' ||
              it.role === 'layout_reference' ||
              it.role === 'mood_reference';
            const resBadge = res
              ? isRefItem
                ? res.status === 'pending'
                  ? RESULT_BADGE.pending
                  : { label: 'Reference', cls: 'bg-slate-500/20 text-slate-200 border-slate-400/35' }
                : RESULT_BADGE[res.status] ?? RESULT_BADGE.pending
              : null;
            const isExpanded = Boolean(expandedIds[it.id]);
            const roleMeta = getRoleMeta(it.role);
            const modeLabel = modes.find((m) => m.value === it.mode)?.label || it.mode;
            const isAIOrigin = it.origin === 'ai';

            return (
              <div
                key={it.id}
                className={`rounded-lg border p-2 space-y-1.5 ${
                  it.locked ? 'border-amber-400/50 bg-amber-500/[0.06]' : ''
                }`}
                style={!it.locked ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
              >
                {/* Compact Header (Always Visible): Expand + Mini Thumb + Name + Role + Mode + Placement + Status + Lock + Trash */}
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => toggleExpand(it.id)}
                    className="p-0.5 rounded hover:bg-white/10 cursor-pointer shrink-0 opacity-75"
                    title={isExpanded ? 'Collapse card' : 'Expand role, mode, tweaks & note'}
                  >
                    {isExpanded ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
                  </button>

                  {it.sourcePreviewUrl ? (
                    <button
                      type="button"
                      onClick={() =>
                        setPreviewImg({
                          title: it.sourceName,
                          url: it.sourcePreviewUrl!,
                          path: it.sourcePath,
                        })
                      }
                      className="w-7 h-7 rounded border overflow-hidden shrink-0 cursor-pointer hover:opacity-85"
                      style={{ borderColor: 'var(--border-main)' }}
                      title="Click to preview image"
                    >
                      <img src={it.sourcePreviewUrl} alt={it.sourceName} className="w-full h-full object-cover" />
                    </button>
                  ) : (
                    <div
                      onClick={() => toggleExpand(it.id)}
                      className="w-7 h-7 rounded border flex items-center justify-center shrink-0 opacity-60 cursor-pointer"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                    >
                      <ImagePlus size={12} />
                    </div>
                  )}

                  <button
                    type="button"
                    onClick={() => toggleExpand(it.id)}
                    className="min-w-0 flex-1 text-left cursor-pointer space-y-0.5"
                    title={it.sourcePath}
                  >
                    <div className="text-[10px] font-semibold truncate">{it.sourceName}</div>
                    <div className="flex flex-wrap items-center gap-1 text-[8px]">
                      <span className={`px-1 py-0 rounded font-medium ${roleMeta.badgeCls}`}>
                        {roleMeta.label}
                      </span>
                      <span className="px-1 py-0 rounded bg-sky-500/15 text-sky-200 font-medium">
                        {modeLabel}
                      </span>
                      {isAIOrigin && (
                        <span className="px-1 py-0 rounded bg-violet-500/20 text-violet-200 border border-violet-400/35 font-semibold uppercase">
                          AI
                        </span>
                      )}
                      {it.placement && it.placement !== 'auto' && (
                        <span className="px-1 py-0 rounded bg-purple-500/15 text-purple-200 capitalize">
                          {it.placement.replace(/_/g, '-')}
                        </span>
                      )}
                      {it.customText && (
                        <span className="truncate max-w-[90px] text-amber-200 font-medium">
                          &ldquo;{it.customText}&rdquo;
                        </span>
                      )}
                      {resBadge && (
                        <span className={`px-1 py-0 rounded-full border ${resBadge.cls}`}>
                          {resBadge.label}
                        </span>
                      )}
                    </div>
                  </button>

                  <div className="flex items-center gap-0.5 shrink-0">
                    <button
                      type="button"
                      onClick={() => patchItem(it.id, { locked: !it.locked })}
                      className={`p-1 rounded cursor-pointer ${
                        it.locked
                          ? 'bg-amber-500/20 text-amber-300'
                          : 'opacity-55 hover:opacity-100 hover:bg-white/10'
                      }`}
                      title={it.locked ? 'Unlock item' : 'Lock item across Turn 2+ tweaks'}
                    >
                      {it.locked ? <Lock size={10} /> : <Unlock size={10} />}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        if (onRequestDeleteItem) {
                          onRequestDeleteItem(it);
                        } else {
                          updateBoard(style, items.filter((x) => x.id !== it.id));
                        }
                      }}
                      className="p-1 rounded hover:bg-rose-500/20 text-rose-300/80 cursor-pointer"
                      title="Remove from Blueprint board"
                    >
                      <Trash2 size={10} />
                    </button>
                  </div>
                </div>

                {isExpanded && (
                  <div className="space-y-1.5 pt-1 border-t" style={{ borderColor: 'var(--border-main)' }}>
                    <select
                      value={it.role}
                      disabled={it.locked}
                      onChange={(e) => {
                        const nextRole = e.target.value as StudioBlueprintItem['role'];
                        patchItem(it.id, {
                          role: nextRole,
                          mode: defaultModeForRole(nextRole),
                          tweaks: [],
                          placement: nextRole === 'hero' || nextRole === 'badge' || nextRole === 'logo' ? 'auto' : '',
                        });
                      }}
                      className="w-full rounded border px-1.5 py-0.5 text-[10px] outline-none disabled:opacity-50"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                    >
                      {ROLE_OPTIONS.map((ro) => (
                        <option key={ro.value} value={ro.value}>
                          {ro.label}
                        </option>
                      ))}
                    </select>

                {/* Role-Aware Mode Pills */}
                <div className="flex flex-wrap items-center gap-1">
                  {modes.map((m) => {
                    const active = it.mode === m.value;
                    return (
                      <button
                        key={m.value}
                        type="button"
                        disabled={it.locked || it.role === 'mood_reference'}
                        onClick={() => patchItem(it.id, { mode: m.value })}
                        className={`px-2 py-0.5 rounded-full border text-[9px] cursor-pointer disabled:cursor-default ${
                          active
                            ? 'border-sky-400/60 bg-sky-500/20 text-sky-200 font-semibold'
                            : 'opacity-70 hover:opacity-100'
                        }`}
                        style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                      >
                        {m.label}
                      </button>
                    );
                  })}
                  {it.role === 'layout_reference' && (
                    <span className="text-[9px] opacity-65 ml-1">
                      Composition &amp; spacing only — never copies pixels
                    </span>
                  )}
                  {it.role === 'mood_reference' && (
                    <span className="text-[9px] opacity-65 ml-1">
                      Palette &amp; lighting only — never copies subject
                    </span>
                  )}
                </div>

                {/* Role-Specific Controls */}
                {it.role === 'font_style' && (
                  <input
                    type="text"
                    disabled={it.locked}
                    value={it.customText || ''}
                    onChange={(e) => patchItem(it.id, { customText: e.target.value })}
                    placeholder="New text (e.g. RANK PUSH) — leave blank for AI"
                    className="w-full rounded border px-2 py-1 text-[10px] outline-none disabled:opacity-50"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                  />
                )}

                {it.role === 'hero' && (
                  <div className="flex items-center gap-1 text-[9px]">
                    <span className="opacity-65 mr-0.5">Place:</span>
                    {(['auto', 'left', 'center', 'right'] as const).map((pl) => (
                      <button
                        key={pl}
                        type="button"
                        disabled={it.locked}
                        onClick={() => patchItem(it.id, { placement: pl })}
                        className={`px-1.5 py-0.5 rounded border capitalize cursor-pointer ${
                          (it.placement || 'auto') === pl
                            ? 'border-purple-400/60 bg-purple-500/20 text-purple-200 font-semibold'
                            : 'opacity-70 hover:opacity-100'
                        }`}
                        style={(it.placement || 'auto') !== pl ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                      >
                        {pl}
                      </button>
                    ))}
                  </div>
                )}

                {(it.role === 'badge' || it.role === 'logo') && (
                  <div className="flex items-center gap-1 text-[9px]">
                    <span className="opacity-65 mr-0.5">Corner:</span>
                    {[
                      { val: 'auto', lbl: 'Auto' },
                      { val: 'top_left', lbl: 'Top-Left' },
                      { val: 'top_right', lbl: 'Top-Right' },
                    ].map(({ val, lbl }) => (
                      <button
                        key={val}
                        type="button"
                        disabled={it.locked}
                        onClick={() => patchItem(it.id, { placement: val })}
                        className={`px-1.5 py-0.5 rounded border cursor-pointer ${
                          (it.placement || 'auto') === val
                            ? 'border-rose-400/60 bg-rose-500/20 text-rose-200 font-semibold'
                            : 'opacity-70 hover:opacity-100'
                        }`}
                        style={(it.placement || 'auto') !== val ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                      >
                        {lbl}
                      </button>
                    ))}
                  </div>
                )}

                {/* Compact 1-Tap Quick Chips */}
                {chips.length > 0 && (
                  <div className="flex flex-wrap gap-1">
                    {chips.map((ch) => {
                      const active = (it.tweaks ?? []).includes(ch.key);
                      return (
                        <button
                          key={ch.key}
                          type="button"
                          disabled={it.locked}
                          onClick={() => toggleTweak(it, ch.key)}
                          className={`px-1.5 py-0.5 rounded border text-[9px] cursor-pointer transition-colors ${
                            active
                              ? 'border-emerald-400/60 bg-emerald-500/15 text-emerald-200 font-medium'
                              : 'opacity-70 hover:opacity-100'
                          }`}
                          style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                        >
                          {ch.label}
                        </button>
                      );
                    })}
                  </div>
                )}

                {/* Inline Per-Card Tiny Note */}
                <input
                  type="text"
                  disabled={it.locked}
                  value={it.note || ''}
                  onChange={(e) => patchItem(it.id, { note: e.target.value })}
                  placeholder="Tiny note (e.g. push dragon left, keep weapon clear)..."
                  className="w-full rounded border px-2 py-1 text-[10px] outline-none disabled:opacity-50"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                />

                {/* AI Rationale (distinct from user Note) */}
                {it.purpose && (!res?.summary || it.purpose !== res.summary) && (
                  <div className="text-[9px] px-1.5 py-1 rounded border leading-snug" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-muted)' }}>
                    <span className="font-semibold text-violet-200">AI Purpose: </span>
                    {it.purpose}
                  </div>
                )}

                {/* Live Input -> AI Result Comparison Strip / AI Asset Preview (Expanded Only) */}
                {res && resBadge && (() => {
                  const hasIsolated = hasDistinctIsolatedResult(it, compositeOutputPaths);
                  if (hasIsolated) {
                    return (
                      <div
                        className="rounded-lg border p-2 space-y-1.5"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <button
                            type="button"
                            onClick={() => setCompareItem(it)}
                            className="flex items-center gap-2 cursor-pointer hover:opacity-90 text-left"
                            title="Click to compare Before / After full size"
                          >
                            <div className="space-y-0.5 text-center">
                              <div className="text-[8px] opacity-65">Your Input</div>
                              {it.sourcePreviewUrl ? (
                                <img
                                  src={it.sourcePreviewUrl}
                                  alt="Your Input"
                                  className="w-12 h-9 rounded object-cover border"
                                  style={{ borderColor: 'var(--border-main)' }}
                                />
                              ) : (
                                <div className="w-12 h-9 rounded border flex items-center justify-center opacity-50" style={{ borderColor: 'var(--border-main)' }}>
                                  <ImagePlus size={10} />
                                </div>
                              )}
                            </div>
                            <ArrowRight size={11} className="opacity-55 shrink-0 mt-3" />
                            <div className="space-y-0.5 text-center">
                              <div className="text-[8px] text-sky-300 font-medium">AI Result (isolated)</div>
                              <div
                                className="w-12 h-9 rounded overflow-hidden border border-sky-400/50"
                                style={CHECKERBOARD_STYLE}
                              >
                                <img src={res.resultPreviewUrl} alt="AI Result" className="w-full h-full object-contain" />
                              </div>
                            </div>
                          </button>

                          <div className="flex items-center gap-1 shrink-0">
                            <button
                              type="button"
                              onClick={() => patchItem(it.id, { locked: !it.locked })}
                              className={`inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] cursor-pointer ${
                                it.locked
                                  ? 'border-amber-400/50 bg-amber-500/20 text-amber-200'
                                  : 'opacity-75 hover:opacity-100'
                              }`}
                              style={!it.locked ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                              title={it.locked ? 'Unlock item' : 'Lock item'}
                            >
                              {it.locked ? <Lock size={8} /> : <Unlock size={8} />}
                              {it.locked ? 'Locked' : 'Lock'}
                            </button>
                            {onRedoItem && !it.locked && (
                              <button
                                type="button"
                                onClick={() => onRedoItem(it)}
                                className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 cursor-pointer"
                                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                                title="Redo only this item in composer"
                              >
                                <RotateCcw size={8} /> Redo
                              </button>
                            )}
                          </div>
                        </div>
                        {res.summary && (
                          <div className="text-[9px] leading-snug" style={{ color: 'var(--text-muted)' }}>
                            {res.summary}
                          </div>
                        )}
                      </div>
                    );
                  }

                  // Standalone AI-created asset: show single clean checkerboard preview (no fake empty "Before").
                  if (isAIOrigin && it.sourcePreviewUrl) {
                    return (
                      <div
                        className="rounded-lg border p-2 space-y-1.5"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <button
                            type="button"
                            onClick={() =>
                              setPreviewImg({
                                title: `AI Asset — ${it.sourceName}`,
                                url: it.sourcePreviewUrl!,
                                path: it.sourcePath,
                              })
                            }
                            className="flex items-center gap-2 cursor-pointer hover:opacity-90 text-left min-w-0"
                            title="Click to preview AI asset full size"
                          >
                            <div
                              className="w-14 h-10 rounded overflow-hidden border border-violet-400/50 shrink-0"
                              style={CHECKERBOARD_STYLE}
                            >
                              <img src={it.sourcePreviewUrl} alt={it.sourceName} className="w-full h-full object-contain" />
                            </div>
                            <div className="min-w-0 space-y-0.5">
                              <div className="text-[8px] text-violet-200 font-semibold uppercase">AI-Created Asset</div>
                              <div className="text-[9px] truncate" style={{ color: 'var(--text-muted)' }}>
                                {it.purpose || res.summary || 'Generated for this composition'}
                              </div>
                            </div>
                          </button>
                          {onRedoItem && !it.locked && (
                            <button
                              type="button"
                              onClick={() => onRedoItem(it)}
                              className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 cursor-pointer shrink-0"
                              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                              title="Redo only this item in composer"
                            >
                              <RotateCcw size={8} /> Redo
                            </button>
                          )}
                        </div>
                      </div>
                    );
                  }

                  const isReferenceOnly =
                    it.mode === 'inspo' ||
                    it.role === 'layout_reference' ||
                    it.role === 'mood_reference';
                  const isPending = res.status === 'pending';
                  const isFlagged = res.status === 'flagged';

                  const statusPrefix = isPending
                    ? 'Pending next turn'
                    : isReferenceOnly
                      ? 'Reference only — no pixels placed'
                      : isFlagged
                        ? 'Flagged'
                        : res.status === 'adapted'
                          ? 'Used & adapted in Photopea'
                          : 'Used directly in Photopea';

                  const toneCls = isFlagged
                    ? 'border-amber-400/40 bg-amber-500/[0.06]'
                    : '';
                  const labelCls = isFlagged
                    ? 'text-amber-200'
                    : isPending || isReferenceOnly
                      ? 'text-slate-200'
                      : 'text-emerald-200';

                  return (
                    <div
                      className={`rounded-lg border px-2 py-1.5 flex items-center justify-between gap-2 ${toneCls}`}
                      style={
                        !isFlagged
                          ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' }
                          : undefined
                      }
                    >
                      <div className="flex items-start gap-1.5 min-w-0 text-[9px] leading-snug" style={{ color: 'var(--text-muted)' }}>
                        {isFlagged ? (
                          <AlertTriangle size={11} className="text-amber-300 shrink-0 mt-0.5" />
                        ) : isPending || isReferenceOnly ? (
                          <Sparkles size={11} className="text-slate-300 shrink-0 mt-0.5" />
                        ) : (
                          <Check size={11} className="text-emerald-300 shrink-0 mt-0.5" />
                        )}
                        <span className="min-w-0 break-words">
                          <strong className={labelCls}>
                            {statusPrefix}
                          </strong>
                          {res.summary ? ` — ${res.summary}` : ''}
                        </span>
                      </div>

                      {onRedoItem && !it.locked && (
                        <button
                          type="button"
                          onClick={() => onRedoItem(it)}
                          className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 cursor-pointer shrink-0"
                          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                          title="Redo only this item in composer"
                        >
                          <RotateCcw size={8} /> Redo
                        </button>
                      )}
                    </div>
                  );
                })()}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      {/* Single Image Preview Lightbox */}
      {previewImg && (
        <div
          className="fixed inset-0 z-50 bg-black/80 backdrop-blur-xs flex items-center justify-center p-6"
          onClick={() => setPreviewImg(null)}
        >
          <div
            className="w-full max-w-3xl rounded-2xl border overflow-hidden shadow-2xl"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="px-4 py-2.5 border-b flex items-center justify-between gap-2" style={{ borderColor: 'var(--border-main)' }}>
              <span className="text-xs font-semibold truncate">{previewImg.title}</span>
              <button type="button" onClick={() => setPreviewImg(null)} className="p-1 rounded hover:bg-white/10 cursor-pointer">
                <X size={14} />
              </button>
            </div>
            <div className="p-3 bg-black/50 flex items-center justify-center max-h-[78vh]">
              <img src={previewImg.url} alt={previewImg.title} className="max-w-full max-h-[72vh] object-contain" />
            </div>
            {previewImg.path && (
              <div className="px-4 py-1.5 border-t text-[10px] font-mono truncate opacity-75" style={{ borderColor: 'var(--border-main)' }}>
                {previewImg.path}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Before / After Comparison Lightbox */}
      {compareItem && compareItem.result && (
        <div
          className="fixed inset-0 z-50 bg-black/80 backdrop-blur-xs flex items-center justify-center p-6"
          onClick={() => setCompareItem(null)}
        >
          <div
            className="w-full max-w-4xl rounded-2xl border overflow-hidden shadow-2xl"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="px-4 py-2.5 border-b flex items-center justify-between gap-2" style={{ borderColor: 'var(--border-main)' }}>
              <span className="text-xs font-semibold truncate">
                Before / After — {compareItem.sourceName}
              </span>
              <button type="button" onClick={() => setCompareItem(null)} className="p-1 rounded hover:bg-white/10 cursor-pointer">
                <X size={14} />
              </button>
            </div>
            <div className="p-4 grid grid-cols-1 sm:grid-cols-2 gap-3 bg-black/40">
              <div className="space-y-1">
                <div className="text-[10px] font-semibold opacity-75">Your Input</div>
                {compareItem.sourcePreviewUrl ? (
                  <img src={compareItem.sourcePreviewUrl} alt="Your Input" className="w-full max-h-[55vh] object-contain rounded-lg border border-white/10" />
                ) : (
                  <div className="text-[10px] opacity-60">No preview</div>
                )}
              </div>
              <div className="space-y-1">
                <div className="text-[10px] font-semibold opacity-75">AI Result ({compareItem.result.status})</div>
                {compareItem.result.resultPreviewUrl ? (
                  <div
                    className="w-full rounded-lg border border-white/10 overflow-hidden flex items-center justify-center"
                    style={CHECKERBOARD_STYLE}
                  >
                    <img src={compareItem.result.resultPreviewUrl} alt="AI Result" className="w-full max-h-[55vh] object-contain" />
                  </div>
                ) : (
                  <div className="text-[10px] opacity-60">No preview</div>
                )}
              </div>
            </div>
            {compareItem.result.summary && (
              <div className="px-4 py-2.5 border-t text-xs" style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}>
                {compareItem.result.summary}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
