import { useState, type DragEvent } from 'react';
import {
  AlertTriangle,
  ArrowRight,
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

const STYLE_PILLS: { id: string; label: string; tip: string; icon: typeof Sparkles }[] = [
  { id: 'auto', label: 'Auto', tip: 'Let the agent pick the strongest composition style', icon: Wand2 },
  { id: 'big-face-hook', label: 'Face + Text', tip: 'Close-up expressive subject + bold 2-4 word hook', icon: UserSquare2 },
  { id: 'split-before-after', label: 'Split', tip: 'Two contrasting before/after states side-by-side', icon: Columns2 },
  { id: 'object-spotlight', label: 'Spotlight', tip: 'Centered hero item/weapon with glow & short hook', icon: Sparkles },
  { id: 'vs-tier', label: 'VS', tip: 'Head-to-head matchup or ranked comparison', icon: Swords },
  { id: 'clean-irl', label: 'Minimal', tip: 'Uncluttered single frame with subtle tag or no text', icon: Square },
];

const ROLE_OPTIONS: { value: StudioBlueprintItem['role']; label: string }[] = [
  { value: 'hero', label: 'Hero / Subject' },
  { value: 'background', label: 'Background / Scene' },
  { value: 'font_style', label: 'Font / Typography' },
  { value: 'layout_reference', label: 'Layout / Sketch' },
  { value: 'badge', label: 'Badge / Logo' },
  { value: 'signature', label: 'Signature / Bar' },
  { value: 'mood_reference', label: 'Color / Mood Ref' },
];

const MODE_OPTIONS: Record<string, { value: string; label: string }[]> = {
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
  badge: [
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'exact', label: 'Keep As-Is' },
    { value: 'inspo', label: 'Inspo Only' },
  ],
  signature: [
    { value: 'adapt', label: 'Use & Adapt' },
    { value: 'exact', label: 'Keep As-Is' },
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

function defaultModeForRole(role: string): string {
  switch (role) {
    case 'badge':
    case 'signature':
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

function inferRoleAndMode(relPath: string, name: string): { role: StudioBlueprintItem['role']; mode: string } {
  const hay = `${relPath} ${name}`.toLowerCase();
  if (hay.includes('mascot') || hay.includes('character') || hay.includes('hero')) {
    return { role: 'hero', mode: 'adapt' };
  }
  if (hay.includes('font') || hay.includes('typo')) {
    return { role: 'font_style', mode: 'ai_render_style' };
  }
  if (hay.includes('signature') || hay.includes('watermark') || hay.includes('bottom_')) {
    return { role: 'signature', mode: 'exact' };
  }
  if (hay.includes('logo') || hay.includes('badge') || hay.includes('sticker') || hay.includes('emote')) {
    return { role: 'badge', mode: 'exact' };
  }
  if (hay.includes('sketch') || hay.includes('wireframe') || hay.includes('layout')) {
    return { role: 'layout_reference', mode: 'explore' };
  }
  if (hay.includes('mood') || hay.includes('palette') || hay.includes('grade')) {
    return { role: 'mood_reference', mode: 'inspo' };
  }
  return { role: 'background', mode: 'adapt' };
}

function makeItemId(): string {
  return `bp-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
}

interface StudioBlueprintBuilderProps {
  blueprint: StudioBlueprintInput | null;
  stagedAttachments?: StudioTurnAttachment[];
  onChangeBlueprint: (next: StudioBlueprintInput | null) => void;
  onHydrateAsset?: (itemKey: string) => Promise<StudioTurnAttachment>;
  onResolveLocalURL?: (localPath: string) => Promise<string>;
  onRedoItem?: (item: StudioBlueprintItem) => void;
}

export function StudioBlueprintBuilder({
  blueprint,
  stagedAttachments = [],
  onChangeBlueprint,
  onHydrateAsset,
  onResolveLocalURL,
  onRedoItem,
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
    const nextItems = items.map((it) => (it.id === id ? { ...it, ...patch } : it));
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

        {pickerOpen && (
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
            const resBadge = res ? RESULT_BADGE[res.status] ?? RESULT_BADGE.pending : null;
            const isExpanded = Boolean(expandedIds[it.id]);
            const roleLabel = ROLE_OPTIONS.find((r) => r.value === it.role)?.label || it.role;
            const modeLabel = modes.find((m) => m.value === it.mode)?.label || it.mode;
            const hasDistinctResult = Boolean(
              res?.resultPreviewUrl &&
                (res.status === 'used_as_is' ||
                  (res.resultPath &&
                    res.resultPath.toLowerCase() !== (it.sourcePath || '').toLowerCase()))
            );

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
                      <span
                        className="px-1 py-0 rounded border font-medium"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                      >
                        {roleLabel}
                      </span>
                      <span className="px-1 py-0 rounded bg-sky-500/15 text-sky-200 font-medium">
                        {modeLabel}
                      </span>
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
                      onClick={() => updateBoard(style, items.filter((x) => x.id !== it.id))}
                      className="p-1 rounded hover:bg-rose-500/20 text-rose-300/80 cursor-pointer"
                      title="Remove from Blueprint board"
                    >
                      <Trash2 size={10} />
                    </button>
                  </div>
                </div>

                {!isExpanded && hasDistinctResult && res && (
                  <div className="flex items-center justify-between gap-2 pt-1 border-t" style={{ borderColor: 'var(--border-main)' }}>
                    <button
                      type="button"
                      onClick={() => setCompareItem(it)}
                      className="flex items-center gap-1.5 text-[9px] cursor-pointer hover:opacity-85"
                      title="Click to compare Before / After full size"
                    >
                      {it.sourcePreviewUrl && (
                        <img
                          src={it.sourcePreviewUrl}
                          alt="Before"
                          className="w-8 h-6 rounded object-cover border"
                          style={{ borderColor: 'var(--border-main)' }}
                        />
                      )}
                      <ArrowRight size={10} className="opacity-55" />
                      <img
                        src={res.resultPreviewUrl}
                        alt="After"
                        className="w-8 h-6 rounded object-cover border border-sky-400/50"
                      />
                      <span className="opacity-75">Before / After</span>
                    </button>
                    {onRedoItem && !it.locked && (
                      <button
                        type="button"
                        onClick={() => onRedoItem(it)}
                        className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 cursor-pointer shrink-0"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                        title="Redo only this item in composer"
                      >
                        <RotateCcw size={8} /> Redo
                      </button>
                    )}
                  </div>
                )}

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
                          placement: nextRole === 'hero' || nextRole === 'badge' ? 'auto' : '',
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

                {it.role === 'badge' && (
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

                {/* Live Input -> AI Result Comparison Strip */}
                {res && resBadge && (() => {
                  const hasDistinctResult =
                    Boolean(res.resultPreviewUrl) &&
                    (res.status === 'used_as_is' ||
                      (Boolean(res.resultPath) &&
                        res.resultPath!.toLowerCase() !== (it.sourcePath || '').toLowerCase()));
                  return (
                  <div
                    className="rounded-lg border p-2 space-y-1.5"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5">
                        {it.sourcePreviewUrl && (
                          <img
                            src={it.sourcePreviewUrl}
                            alt="Your Input"
                            className="w-8 h-8 rounded object-cover border"
                            style={{ borderColor: 'var(--border-main)' }}
                            title="Your Input"
                          />
                        )}
                        <ArrowRight size={11} className="opacity-50" />
                        <span className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full border text-[8px] uppercase font-semibold ${resBadge.cls}`}>
                          {res.status === 'flagged' && <AlertTriangle size={8} />}
                          {resBadge.label}
                        </span>
                        {hasDistinctResult && (
                          <>
                            <ArrowRight size={11} className="opacity-50" />
                            <button
                              type="button"
                              onClick={() => setCompareItem(it)}
                              className="w-8 h-8 rounded overflow-hidden border cursor-pointer hover:opacity-90"
                              style={{ borderColor: 'var(--border-main)' }}
                              title="Click to compare Before / After full size"
                            >
                              <img src={res.resultPreviewUrl} alt="AI Result" className="w-full h-full object-cover" />
                            </button>
                          </>
                        )}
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
                    {res.summary && (
                      <div className="text-[9px] leading-snug" style={{ color: 'var(--text-muted)' }}>
                        {res.summary}
                      </div>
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
                  <img src={compareItem.result.resultPreviewUrl} alt="AI Result" className="w-full max-h-[55vh] object-contain rounded-lg border border-white/10" />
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
