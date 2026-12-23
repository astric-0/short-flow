import { useEffect, useMemo, useState, type CSSProperties } from 'react';
import {
  AlertTriangle,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  ExternalLink,
  FileText,
  FolderOpen,
  Image as ImageIcon,
  Layers,
  Sparkles,
  StickyNote,
  Trash2,
  Wand2,
  X,
} from 'lucide-react';
import type {
  StudioBlueprintLayer,
  StudioPhaseNode,
  StudioRightPaneState,
  StudioUIAction,
} from '../types';

interface StudioRightPaneProps {
  phases?: StudioPhaseNode[];
  activePhaseId?: string;
  thumbnailText?: string;
  rightPane: StudioRightPaneState;
  onOpenPath: (target: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onQuickPrompt: (text: string) => void;
  onRestartPhase: (phaseId: string) => Promise<void>;
  onSaveToNotes?: () => Promise<void>;
  onRemoveItem: (
    kind: 'asset' | 'layer' | 'output',
    itemId: string,
    deleteLocalFile: boolean
  ) => Promise<void>;
}

const ROLE_STYLES: Record<string, string> = {
  hero: 'bg-purple-500/20 text-purple-300',
  background: 'bg-sky-500/20 text-sky-300',
  font_style: 'bg-amber-500/20 text-amber-300',
  badge: 'bg-rose-500/20 text-rose-300',
  signature: 'bg-emerald-500/20 text-emerald-300',
  reference: 'bg-indigo-500/20 text-indigo-300',
};

const loadedGoogleFonts = new Set<string>();

function cleanFontQuery(fontSpec: string): string {
  return fontSpec
    .split(/[+/,]/)[0]
    .replace(/-(Regular|Bold|Black|Heavy|ExtraBold|SemiBold|Medium|Light|Italic)$/i, '')
    .replace(/-style.*$/i, '')
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .trim();
}

function ensureGoogleFontLoaded(fontFamily: string) {
  const clean = fontFamily.trim();
  if (!clean || clean.length > 48 || typeof document === 'undefined') return;
  if (/^(bold|sans|serif|condensed|brush|display|script|impact)/i.test(clean)) return;
  if (loadedGoogleFonts.has(clean)) return;
  loadedGoogleFonts.add(clean);
  const link = document.createElement('link');
  link.rel = 'stylesheet';
  link.href = `https://fonts.googleapis.com/css2?family=${encodeURIComponent(clean)}:wght@400;700;900&display=swap`;
  document.head.appendChild(link);
}

function getSpecimenStyle(fontSpec: string): CSSProperties {
  const family = cleanFontQuery(fontSpec);
  const lower = fontSpec.toLowerCase();
  const baseStack =
    lower.includes('pacifico') ||
    lower.includes('script') ||
    lower.includes('brush') ||
    lower.includes('marker') ||
    lower.includes('caveat') ||
    lower.includes('kaushan')
      ? 'cursive, sans-serif'
      : lower.includes('cinzel') || lower.includes('playfair') || lower.includes('serif') || lower.includes('slab')
        ? 'Georgia, serif'
        : lower.includes('anton') ||
            lower.includes('bebas') ||
            lower.includes('impact') ||
            lower.includes('condensed') ||
            lower.includes('bangers') ||
            lower.includes('black')
          ? 'Impact, "Arial Black", sans-serif'
          : 'system-ui, sans-serif';

  const familyPrefix = family ? `"${family}", ` : '';
  const style: CSSProperties = {
    fontFamily: `${familyPrefix}${baseStack}`,
    fontWeight: lower.includes('pacifico') || lower.includes('script') ? 400 : 800,
    letterSpacing: lower.includes('anton') || lower.includes('bebas') || lower.includes('cinzel') ? '0.05em' : '0.01em',
  };
  if (lower.includes('pacifico') || lower.includes('kaushan') || lower.includes('kicker')) {
    style.fontStyle = 'italic';
  }
  return style;
}

function resolveLayerSentence(layer: StudioBlueprintLayer, fallbackThumbText?: string): string {
  if (layer.text && layer.text.trim()) return layer.text.trim();
  const tr = layer.treatment || '';
  const quoted = tr.match(/['"]([^'"]{2,48})['"]/);
  if (quoted && quoted[1]) return quoted[1].trim();
  const nameCleaned = layer.name
    .replace(/^(Headline|Typography|Text|Kicker|Title|Caption|Badge)[_-]?/i, '')
    .replace(/_/g, ' ')
    .trim();
  if (nameCleaned && nameCleaned.length <= 36 && !/^layer/i.test(nameCleaned)) {
    return nameCleaned;
  }
  if (fallbackThumbText && fallbackThumbText.trim()) return fallbackThumbText.trim();
  return 'Sample Headline';
}

export function StudioRightPane({
  phases = [],
  activePhaseId = '',
  thumbnailText = '',
  rightPane,
  onOpenPath,
  onOpenExternalUrl,
  onQuickPrompt,
  onRestartPhase,
  onSaveToNotes,
  onRemoveItem,
}: StudioRightPaneProps) {
  const [copiedId, setCopiedId] = useState('');
  const [savingNote, setSavingNote] = useState(false);
  const [savedNoteMsg, setSavedNoteMsg] = useState('');
  const [zoomImg, setZoomImg] = useState<{ title: string; url: string; path?: string } | null>(null);
  const [selectedTab, setSelectedTab] = useState<string>('all');
  const [collapsedSections, setCollapsedSections] = useState<Record<string, boolean>>({});
  const [deleteTarget, setDeleteTarget] = useState<{
    kind: 'asset' | 'layer' | 'output';
    id: string;
    title: string;
    localPath?: string;
  } | null>(null);
  const [deleting, setDeleting] = useState(false);

  const linkedIds = rightPane?.linkedPhaseIds ?? [];
  const hasJoined = linkedIds.length > 1;
  const joinedKey = hasJoined ? `joined:${linkedIds.join('+')}` : '';

  useEffect(() => {
    if (!zoomImg && !deleteTarget) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (zoomImg) {
        setZoomImg(null);
      } else if (deleteTarget && !deleting) {
        setDeleteTarget(null);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [zoomImg, deleteTarget, deleting]);

  useEffect(() => {
    if (joinedKey) {
      setSelectedTab(joinedKey);
      return;
    }
    if (activePhaseId) {
      setSelectedTab(activePhaseId);
      return;
    }
    if (phases.length > 0) {
      setSelectedTab(phases[0].id);
      return;
    }
    setSelectedTab('all');
  }, [activePhaseId, joinedKey, phases.length]);

  const allAssets = rightPane?.selectedAssets ?? [];
  const allLayers = rightPane?.blueprintLayers ?? [];
  const allOutputs = rightPane?.outputs ?? [];
  const allActions = rightPane?.actions ?? [];

  useEffect(() => {
    for (const l of allLayers) {
      if (l.fontSpec) {
        ensureGoogleFontLoaded(cleanFontQuery(l.fontSpec));
      }
    }
  }, [allLayers]);

  const matchesTab = (itemPhaseId?: string): boolean => {
    if (selectedTab === 'all' || phases.length === 0) return true;
    const effPhase = itemPhaseId || activePhaseId || phases[0]?.id || '';
    if (hasJoined && selectedTab === joinedKey) {
      return linkedIds.includes(effPhase);
    }
    return effPhase === selectedTab;
  };

  const countForPhase = (pid: string): number => {
    const fallback = activePhaseId || phases[0]?.id || '';
    const m = (p?: string) => (p || fallback) === pid;
    return (
      allAssets.filter((x) => m(x.phaseId)).length +
      allLayers.filter((x) => m(x.phaseId)).length +
      allOutputs.filter((x) => m(x.phaseId)).length
    );
  };

  const selectedAssets = useMemo(() => allAssets.filter((x) => matchesTab(x.phaseId)), [allAssets, selectedTab, activePhaseId, joinedKey]);
  const layers = useMemo(() => allLayers.filter((x) => matchesTab(x.phaseId)), [allLayers, selectedTab, activePhaseId, joinedKey]);
  const outputs = useMemo(() => allOutputs.filter((x) => matchesTab(x.phaseId)), [allOutputs, selectedTab, activePhaseId, joinedKey]);
  const actions = useMemo(() => allActions.filter((x) => matchesTab(x.phaseId)), [allActions, selectedTab, activePhaseId, joinedKey]);

  const toggleSection = (key: string) =>
    setCollapsedSections((prev) => ({ ...prev, [key]: !prev[key] }));

  const copyText = async (id: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      setTimeout(() => setCopiedId((prev) => (prev === id ? '' : prev)), 1600);
    } catch {
      // ignore clipboard denial
    }
  };

  const handleAction = async (act: StudioUIAction) => {
    if (act.kind === 'open_path' && act.target) {
      await onOpenPath(act.target);
      return;
    }
    if ((act.kind === 'open_url' || act.kind === 'open_photopea') && act.target) {
      await onOpenExternalUrl(act.target);
      return;
    }
    if (act.kind === 'restart_phase' && act.target) {
      await onRestartPhase(act.target);
      return;
    }
    onQuickPrompt(act.target || act.label);
  };

  const confirmDelete = async (deleteFile: boolean) => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await onRemoveItem(deleteTarget.kind, deleteTarget.id, deleteFile);
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  };

  const isEmpty =
    selectedAssets.length === 0 &&
    layers.length === 0 &&
    outputs.length === 0 &&
    actions.length === 0;

  return (
    <div className="h-full flex flex-col min-h-0" style={{ background: 'var(--bg-sidebar)' }}>
      {/* Header */}
      <div
        className="px-3.5 py-2.5 border-b space-y-2 shrink-0"
        style={{ borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <div className="flex items-center gap-1.5">
              <Wand2 size={13} style={{ color: 'var(--accent)' }} />
              <h3 className="text-xs font-semibold truncate">
                {rightPane?.title || 'Dynamic Blueprint & Outputs'}
              </h3>
            </div>
            {rightPane?.subtitle && (
              <p className="text-[10px] mt-0.5 truncate" style={{ color: 'var(--text-muted)' }}>
                {rightPane.subtitle}
              </p>
            )}
          </div>
          {onSaveToNotes && !isEmpty && (
            <button
              type="button"
              disabled={savingNote}
              onClick={async () => {
                setSavingNote(true);
                setSavedNoteMsg('');
                try {
                  await onSaveToNotes();
                  setSavedNoteMsg('Saved');
                  setTimeout(() => setSavedNoteMsg(''), 2500);
                } finally {
                  setSavingNote(false);
                }
              }}
              className="inline-flex items-center gap-1 px-2 py-1 rounded-lg border text-[10px] font-medium hover:border-sky-400/50 cursor-pointer shrink-0 disabled:opacity-45"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              title="Save Package to Notes: Export current outputs and generated images into a ShortFlow Note folder"
            >
              <StickyNote size={11} style={{ color: 'var(--accent)' }} />
              <span>{savingNote ? 'Saving...' : savedNoteMsg || 'Save Note'}</span>
            </button>
          )}
        </div>

        {/* Phase-Linked Dynamic Tabs */}
        {phases.length > 0 && (
          <div className="flex items-center gap-1 overflow-x-auto pb-0.5">
            {hasJoined && (
              <button
                type="button"
                onClick={() => setSelectedTab(joinedKey)}
                className={`px-2 py-1 rounded-md border text-[10px] font-medium shrink-0 cursor-pointer ${
                  selectedTab === joinedKey
                    ? 'border-purple-400/60 bg-purple-500/15 text-purple-200'
                    : 'opacity-70 hover:opacity-100'
                }`}
                style={selectedTab !== joinedKey ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                title="Joined Multi-Phase View: Combined items linked by the active question"
              >
                {rightPane.joinedTabTitle || 'Linked Phases'}
              </button>
            )}

            {phases.map((ph, idx) => {
              const cnt = countForPhase(ph.id);
              const active = selectedTab === ph.id;
              return (
                <button
                  key={ph.id}
                  type="button"
                  onClick={() => setSelectedTab(ph.id)}
                  className={`px-2 py-1 rounded-md border text-[10px] font-medium shrink-0 cursor-pointer flex items-center gap-1 ${
                    active ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-75 hover:opacity-100'
                  }`}
                  style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                  title={`Phase ${idx + 1}: ${ph.title}`}
                >
                  <span className="truncate max-w-[110px]">
                    {idx + 1}. {ph.title}
                  </span>
                  {cnt > 0 && <span className="text-[9px] opacity-75">({cnt})</span>}
                </button>
              );
            })}

            <button
              type="button"
              onClick={() => setSelectedTab('all')}
              className={`px-2 py-1 rounded-md border text-[10px] shrink-0 cursor-pointer ${
                selectedTab === 'all' ? 'border-sky-400/60 bg-sky-500/15 text-sky-200 font-medium' : 'opacity-70 hover:opacity-100'
              }`}
              style={selectedTab !== 'all' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
              title="All Phases: Show all selected assets, blueprint layers, and outputs"
            >
              All
            </button>
          </div>
        )}
      </div>

      <div className="flex-1 min-h-0 overflow-y-auto p-3 space-y-3.5 text-xs">
        {isEmpty && (
          <div
            className="rounded-xl border p-4 text-[11px] space-y-1.5"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
          >
            <div className="font-medium text-white/80">
              {selectedTab === 'all' ? 'Live Canvas Awaits' : 'No Items in This Phase Yet'}
            </div>
            <p className="leading-relaxed">
              As the agent works through this phase, selected assets (with reasons), layer
              blueprints with thumbnails, image previews, and copy-ready deliverables appear here.
            </p>
          </div>
        )}

        {/* Safe UI Actions */}
        {actions.length > 0 && (
          <div className="flex flex-wrap gap-1.5">
            {actions.map((act) => (
              <button
                key={act.id}
                type="button"
                onClick={() => handleAction(act)}
                className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                title={`${act.label}: ${act.description || act.target || 'Run Studio action'}`}
              >
                {act.kind === 'open_photopea' ? (
                  <Sparkles size={11} style={{ color: 'var(--accent)' }} />
                ) : act.kind === 'open_url' ? (
                  <ExternalLink size={11} />
                ) : (
                  <FolderOpen size={11} />
                )}
                {act.label}
              </button>
            ))}
          </div>
        )}

        {/* Selected Assets & Educational Purpose (Collapsible) */}
        {selectedAssets.length > 0 && (
          <div className="space-y-1.5">
            <button
              type="button"
              onClick={() => toggleSection('assets')}
              className="w-full flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider cursor-pointer hover:opacity-85 py-0.5"
              style={{ color: 'var(--text-muted)' }}
            >
              <span className="flex items-center gap-1.5">
                {collapsedSections.assets ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                <ImageIcon size={11} /> Selected Assets &amp; Role ({selectedAssets.length})
              </span>
            </button>
            {!collapsedSections.assets && (
              <div className="space-y-2">
                {selectedAssets.map((a) => {
                  const roleCls = ROLE_STYLES[a.role] ?? 'bg-white/10 text-white/80';
                  return (
                    <div
                      key={a.id}
                      className="rounded-xl border p-2.5 flex items-start gap-2.5"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      {a.previewUrl ? (
                        <button
                          type="button"
                          onClick={() =>
                            setZoomImg({ title: `${a.role}: ${a.name}`, url: a.previewUrl!, path: a.localPath })
                          }
                          className="w-14 h-14 rounded-lg border overflow-hidden shrink-0 cursor-pointer hover:opacity-90"
                          style={{ borderColor: 'var(--border-main)' }}
                          title="Preview Asset: Click to inspect full size"
                        >
                          <img src={a.previewUrl} alt={a.name} className="w-full h-full object-cover" />
                        </button>
                      ) : (
                        <div
                          className="w-14 h-14 rounded-lg border flex items-center justify-center shrink-0 opacity-60"
                          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                        >
                          <ImageIcon size={16} />
                        </div>
                      )}
                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex items-center justify-between gap-1.5">
                          <span className="font-medium text-[11px] truncate" title={a.localPath}>
                            {a.name}
                          </span>
                          <div className="flex items-center gap-1 shrink-0">
                            <span className={`text-[9px] px-1.5 py-0.5 rounded-full uppercase font-semibold ${roleCls}`}>
                              {a.role.replace('_', ' ')}
                            </span>
                            <button
                              type="button"
                              onClick={() =>
                                setDeleteTarget({
                                  kind: 'asset',
                                  id: a.id,
                                  title: a.name,
                                  localPath: a.localPath,
                                })
                              }
                              className="p-0.5 rounded hover:bg-rose-500/20 text-rose-300/80 hover:text-rose-200 cursor-pointer"
                              title="Remove or Delete: Unlink from blueprint or move file to Recycle Bin"
                            >
                              <Trash2 size={10} />
                            </button>
                          </div>
                        </div>
                        <p className="text-[11px] leading-snug" style={{ color: 'var(--text-muted)' }}>
                          {a.purpose || 'Selected for composition.'}
                        </p>
                        {a.localPath && (
                          <div className="flex items-center justify-between gap-2 pt-0.5">
                            <span className="text-[9px] font-mono truncate opacity-65">{a.localPath}</span>
                            <button
                              type="button"
                              onClick={() => onOpenPath(a.localPath)}
                              className="inline-flex items-center gap-0.5 text-[9px] hover:underline shrink-0 cursor-pointer"
                              style={{ color: 'var(--accent)' }}
                              title="Open Asset: Open this file or show in Explorer"
                            >
                              <FolderOpen size={9} /> Open
                            </button>
                          </div>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}

        {/* Visual Blueprint Layer Stack (Collapsible + Thumbnails + Actual Font Text Specimen + Delete) */}
        {layers.length > 0 && (
          <div className="space-y-1.5">
            <button
              type="button"
              onClick={() => toggleSection('layers')}
              className="w-full flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider cursor-pointer hover:opacity-85 py-0.5"
              style={{ color: 'var(--text-muted)' }}
            >
              <span className="flex items-center gap-1.5">
                {collapsedSections.layers ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                <Layers size={11} /> Blueprint Layer Stack ({layers.length})
              </span>
            </button>
            {!collapsedSections.layers && (
              <div
                className="rounded-xl border divide-y overflow-hidden"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                {layers.map((l) => {
                  const layerKey = `${l.order}-${l.name}`;
                  const sentence = l.fontSpec ? resolveLayerSentence(l, thumbnailText) : '';
                  return (
                    <div key={layerKey} className="p-2.5 flex items-start gap-2.5 text-[11px]">
                      {l.previewUrl ? (
                        <button
                          type="button"
                          onClick={() =>
                            setZoomImg({
                              title: `Layer ${l.order}: ${l.name}`,
                              url: l.previewUrl!,
                              path: l.sourcePath,
                            })
                          }
                          className="w-11 h-11 rounded-lg border overflow-hidden shrink-0 cursor-pointer hover:opacity-90"
                          style={{ borderColor: 'var(--border-main)' }}
                          title="Preview Layer Asset: Click to zoom"
                        >
                          <img src={l.previewUrl} alt={l.name} className="w-full h-full object-cover" />
                        </button>
                      ) : l.sourcePath ? (
                        <div
                          className="w-11 h-11 rounded-lg border flex items-center justify-center shrink-0 opacity-60"
                          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                        >
                          <ImageIcon size={14} />
                        </div>
                      ) : null}

                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-semibold truncate">
                            {l.order}. {l.name}
                          </span>
                          <div className="flex items-center gap-1 shrink-0">
                            {l.role && (
                              <span
                                className="text-[9px] px-1.5 py-0.5 rounded border"
                                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                              >
                                {l.role}
                              </span>
                            )}
                            {l.sourcePath && (
                              <button
                                type="button"
                                onClick={() => onOpenPath(l.sourcePath!)}
                                className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 cursor-pointer"
                                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--accent)' }}
                                title="Open Layer Source: Open existing asset used by this layer"
                              >
                                <FolderOpen size={9} /> Open
                              </button>
                            )}
                            <button
                              type="button"
                              onClick={() =>
                                setDeleteTarget({
                                  kind: 'layer',
                                  id: layerKey,
                                  title: l.name,
                                  localPath: l.sourcePath,
                                })
                              }
                              className="p-0.5 rounded hover:bg-rose-500/20 text-rose-300/80 hover:text-rose-200 cursor-pointer"
                              title="Remove or Delete: Remove layer from blueprint or delete source file"
                            >
                              <Trash2 size={10} />
                            </button>
                          </div>
                        </div>

                        {l.fontSpec && (
                          <div
                            className="rounded-lg border px-2.5 py-1.5 flex items-center justify-between gap-2"
                            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                          >
                            <div className="min-w-0 space-y-0.5">
                              <div className="text-[14px] leading-tight text-amber-200 break-words" style={getSpecimenStyle(l.fontSpec)}>
                                {sentence}
                              </div>
                              <div className="text-[9px] font-mono opacity-75 truncate">{l.fontSpec}</div>
                            </div>
                            <button
                              type="button"
                              onClick={() =>
                                onOpenExternalUrl(
                                  `https://fonts.google.com/?query=${encodeURIComponent(cleanFontQuery(l.fontSpec!))}`
                                )
                              }
                              className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 cursor-pointer shrink-0"
                              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                              title={`Preview ${l.fontSpec}: Open font specimen externally in browser`}
                            >
                              <ExternalLink size={9} /> Preview
                            </button>
                          </div>
                        )}

                        {l.treatment && (
                          <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                            {l.treatment}
                          </div>
                        )}
                        {l.sourcePath && (
                          <div className="text-[9px] font-mono truncate opacity-65" title={l.sourcePath}>
                            {l.sourcePath}
                          </div>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}

        {/* Deliverables & Previews (Collapsible) */}
        {outputs.length > 0 && (
          <div className="space-y-1.5">
            <button
              type="button"
              onClick={() => toggleSection('outputs')}
              className="w-full flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider cursor-pointer hover:opacity-85 py-0.5"
              style={{ color: 'var(--text-muted)' }}
            >
              <span className="flex items-center gap-1.5">
                {collapsedSections.outputs ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                <FileText size={11} /> Deliverables &amp; Previews ({outputs.length})
              </span>
            </button>
            {!collapsedSections.outputs && (
              <div className="space-y-2">
                {outputs.map((out) => (
                  <div
                    key={out.id}
                    className="rounded-xl border p-2.5 space-y-1.5"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="min-w-0">
                        <div className="font-semibold text-[11px] flex items-center gap-1.5">
                          <span className="truncate">{out.title}</span>
                          {out.badge && (
                            <span className="text-[9px] px-1.5 py-0.5 rounded bg-white/10 uppercase">
                              {out.badge}
                            </span>
                          )}
                        </div>
                        {out.subtitle && (
                          <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                            {out.subtitle}
                          </div>
                        )}
                      </div>
                      <div className="flex items-center gap-1 shrink-0">
                        {out.content && (
                          <button
                            type="button"
                            onClick={() => copyText(out.id, out.content!)}
                            className="inline-flex items-center gap-1 px-2 py-0.5 rounded border text-[10px] hover:opacity-85 cursor-pointer"
                            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                            title={`Copy ${out.title}: Copy text to clipboard`}
                          >
                            {copiedId === out.id ? (
                              <Check size={10} className="text-emerald-400" />
                            ) : (
                              <Copy size={10} />
                            )}
                            {copiedId === out.id ? 'Copied' : 'Copy'}
                          </button>
                        )}
                        {out.localPath && (
                          <button
                            type="button"
                            onClick={() => onOpenPath(out.localPath!)}
                            className="p-1 rounded border hover:opacity-85 cursor-pointer"
                            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                            title="Open File: Open in Windows default app / Explorer"
                          >
                            <FolderOpen size={10} />
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() =>
                            setDeleteTarget({
                              kind: 'output',
                              id: out.id,
                              title: out.title,
                              localPath: out.localPath,
                            })
                          }
                          className="p-1 rounded hover:bg-rose-500/20 text-rose-300/80 hover:text-rose-200 cursor-pointer"
                          title="Remove or Delete: Remove card or trash generated file"
                        >
                          <Trash2 size={10} />
                        </button>
                      </div>
                    </div>

                    {out.previewUrl && (
                      <button
                        type="button"
                        onClick={() =>
                          setZoomImg({ title: out.title, url: out.previewUrl!, path: out.localPath })
                        }
                        className="w-full rounded-lg border overflow-hidden cursor-pointer hover:opacity-95"
                        style={{ borderColor: 'var(--border-main)' }}
                        title="Expand Preview: Click to view full image"
                      >
                        <img
                          key={`${out.id}:${out.previewUrl}`}
                          src={out.previewUrl}
                          alt={out.title}
                          className="w-full max-h-52 object-contain bg-black/40"
                        />
                      </button>
                    )}

                    {out.content && (
                      <pre
                        className="rounded-lg border p-2 text-[10px] whitespace-pre-wrap break-words font-mono max-h-48 overflow-y-auto"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                      >
                        {out.content}
                      </pre>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </div>

      {/* Delete / Remove Confirmation Modal */}
      {deleteTarget && (
        <div
          className="fixed inset-0 z-50 bg-black/75 backdrop-blur-xs flex items-center justify-center p-4"
          onClick={() => !deleting && setDeleteTarget(null)}
        >
          <div
            className="w-full max-w-md rounded-2xl border p-4 space-y-3 shadow-2xl"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start gap-2.5">
              <AlertTriangle size={16} className="text-amber-400 shrink-0 mt-0.5" />
              <div className="min-w-0 space-y-1">
                <h4 className="text-xs font-semibold truncate">Remove &ldquo;{deleteTarget.title}&rdquo;?</h4>
                <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                  Choose whether to remove this item only from the active Blueprint / Right Pane,
                  or also delete the file on disk (sent to Windows Recycle Bin).
                </p>
                {deleteTarget.localPath && (
                  <div className="text-[9px] font-mono break-all opacity-75">
                    {deleteTarget.localPath}
                  </div>
                )}
              </div>
            </div>
            <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
              <button
                type="button"
                disabled={deleting}
                onClick={() => setDeleteTarget(null)}
                className="px-2.5 py-1.5 rounded-lg border text-[11px] hover:opacity-85 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={deleting}
                onClick={() => confirmDelete(false)}
                className="px-2.5 py-1.5 rounded-lg border border-sky-500/40 bg-sky-500/15 text-sky-200 text-[11px] font-medium hover:opacity-85 cursor-pointer"
              >
                Remove from Blueprint
              </button>
              {deleteTarget.localPath && (
                <button
                  type="button"
                  disabled={deleting}
                  onClick={() => confirmDelete(true)}
                  className="px-2.5 py-1.5 rounded-lg border border-rose-500/45 bg-rose-500/20 text-rose-200 text-[11px] font-medium hover:opacity-85 cursor-pointer"
                >
                  Delete File (Recycle Bin)
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Simple Lightbox Preview Modal */}
      {zoomImg && (
        <div
          className="fixed inset-0 z-50 bg-black/80 backdrop-blur-xs flex items-center justify-center p-6"
          onClick={() => setZoomImg(null)}
        >
          <div
            className="w-full max-w-4xl rounded-2xl border overflow-hidden shadow-2xl"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div
              className="px-4 py-2.5 border-b flex items-center justify-between gap-2"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-xs font-semibold truncate">{zoomImg.title}</span>
              <div className="flex items-center gap-2">
                {zoomImg.path && (
                  <button
                    type="button"
                    onClick={() => onOpenPath(zoomImg.path!)}
                    className="px-2.5 py-1 rounded-lg border text-[11px] hover:opacity-85 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    Open Externally
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => setZoomImg(null)}
                  className="p-1 rounded-lg hover:bg-white/10 cursor-pointer"
                >
                  <X size={14} />
                </button>
              </div>
            </div>
            <div className="p-3 bg-black/50 flex items-center justify-center max-h-[80vh]">
              <img src={zoomImg.url} alt={zoomImg.title} className="max-w-full max-h-[74vh] object-contain" />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
