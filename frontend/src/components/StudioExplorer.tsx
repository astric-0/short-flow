import { useEffect, useMemo, useState } from 'react';
import {
  ArrowUp,
  ChevronDown,
  ChevronRight,
  Cloud,
  File,
  FileImage,
  Folder,
  FolderOpen,
  HardDrive,
  Layers,
  LayoutGrid,
  List,
  Loader2,
  Plus,
  RefreshCw,
  Search,
  Tag,
  X,
} from 'lucide-react';
import { buildAssetFolderTree, type AssetTreeNode } from '../utils/assetTree';
import { api } from '../api';
import { MarkdownPreviewPane } from './MarkdownRenderer';
import type {
  AssetFolderGroup,
  AssetItem,
  AssetsScanState,
  StudioLocalBrowseResult,
  StudioLocalFileEntry,
  StudioTurnAttachment,
} from '../types';

interface StudioExplorerProps {
  assets: AssetsScanState;
  onRefreshMergedAssets: () => Promise<void>;
  onBrowseLocalFolder: (dirPath: string) => Promise<StudioLocalBrowseResult>;
  onPickLocalFolder: (defaultDir: string) => Promise<StudioLocalBrowseResult>;
  onHydrateAsset: (itemKey: string) => Promise<StudioTurnAttachment>;
  onResolveLocalURL: (localPath: string) => Promise<string>;
  onResolveBatchURLs: (paths: string[]) => Promise<Record<string, string>>;
  onAttachToTurn: (att: StudioTurnAttachment) => void;
  onOpenPath: (target: string) => Promise<void>;
  attachedKeysOrPaths: Set<string>;
  addToBlueprint?: boolean;
  onToggleAddToBlueprint?: (next: boolean) => void;
}

const VIEW_MODE_KEY = 'shortflow.studio.explorer.viewMode.v1';

function loadViewMode(): 'list' | 'grid' {
  try {
    return localStorage.getItem(VIEW_MODE_KEY) === 'grid' ? 'grid' : 'list';
  } catch {
    return 'list';
  }
}

const SOURCE_BADGE: Record<string, { label: string; cls: string }> = {
  synced: { label: 'Synced', cls: 'bg-emerald-500/15 text-emerald-300' },
  local_only: { label: 'Local', cls: 'bg-amber-500/15 text-amber-300' },
  drive_only: { label: 'Drive', cls: 'bg-sky-500/15 text-sky-300' },
  modified: { label: 'Modified', cls: 'bg-amber-500/15 text-amber-300' },
  conflict: { label: 'Conflict', cls: 'bg-rose-500/15 text-rose-300' },
};

function resolveFinalRole(presetRole: string, asReference: boolean): string {
  if (presetRole === 'layout_reference') {
    return 'layout_reference';
  }
  if (presetRole === 'other') {
    return asReference ? 'reference' : 'other';
  }
  return asReference ? `${presetRole}_reference` : presetRole;
}

const ROLE_PRESETS: { role: string; label: string; alwaysRef?: boolean }[] = [
  { role: 'hero', label: 'Hero Character' },
  { role: 'background', label: 'Background' },
  { role: 'font_style', label: 'Font Style' },
  { role: 'badge', label: 'Badge / Logo' },
  { role: 'signature', label: 'Signature' },
  { role: 'layout_reference', label: 'Layout / Sketch', alwaysRef: true },
  { role: 'other', label: 'Other' },
];

function inferFolderHighlight(
  relDir: string,
  isDrafts: boolean
): { highlightedRole: string | null; folderLabel: string } {
  const clean = (relDir || '').trim();
  const lower = clean.toLowerCase();
  if (isDrafts || !lower || lower === 'draft' || lower === 'drafts' || lower.startsWith('draft/')) {
    return { highlightedRole: null, folderLabel: '' };
  }
  const top = clean.split(/[\\/]/)[0] || clean;
  if (lower.includes('mascot') || lower.includes('character')) {
    return { highlightedRole: 'hero', folderLabel: top };
  }
  if (lower.includes('background')) {
    return { highlightedRole: 'background', folderLabel: top };
  }
  if (lower.includes('font')) {
    return { highlightedRole: 'font_style', folderLabel: top };
  }
  if (lower.includes('logo') || lower.includes('badge') || lower.includes('sticker') || lower.includes('emote')) {
    return { highlightedRole: 'badge', folderLabel: top };
  }
  if (lower.includes('signature')) {
    return { highlightedRole: 'signature', folderLabel: top };
  }
  return { highlightedRole: null, folderLabel: top };
}

export function StudioExplorer({
  assets,
  onRefreshMergedAssets,
  onBrowseLocalFolder,
  onPickLocalFolder,
  onHydrateAsset,
  onResolveLocalURL,
  onResolveBatchURLs,
  onAttachToTurn,
  onOpenPath,
  attachedKeysOrPaths,
  addToBlueprint = true,
  onToggleAddToBlueprint,
}: StudioExplorerProps) {
  const [mode, setMode] = useState<'merged' | 'local'>('merged');
  const [viewMode, setViewMode] = useState<'list' | 'grid'>(loadViewMode);
  const [query, setQuery] = useState('');
  const [expandedDirs, setExpandedDirs] = useState<Record<string, boolean>>({});
  const [hydratingKey, setHydratingKey] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [localView, setLocalView] = useState<StudioLocalBrowseResult | null>(null);
  const [localBusy, setLocalBusy] = useState(false);
  const [thumbUrls, setThumbUrls] = useState<Record<string, string>>({});
  const [brokenThumbs, setBrokenThumbs] = useState<Record<string, boolean>>({});
  const [roleMenuId, setRoleMenuId] = useState<string>('');
  const [asReference, setAsReference] = useState<boolean>(true);
  const [previewModal, setPreviewModal] = useState<{
    name: string;
    path: string;
    url?: string;
    text?: string;
    mimeType?: string;
    attachItem?: AssetItem;
    attachLocal?: StudioLocalFileEntry;
  } | null>(null);
  const [errMsg, setErrMsg] = useState('');

  useEffect(() => {
    if (!previewModal && !roleMenuId) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (previewModal) {
        setPreviewModal(null);
      } else if (roleMenuId) {
        setRoleMenuId('');
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [previewModal, roleMenuId]);

  useEffect(() => {
    try {
      localStorage.setItem(VIEW_MODE_KEY, viewMode);
    } catch {
      // ignore storage errors
    }
  }, [viewMode]);

  useEffect(() => {
    if (mode === 'local' && !localView) {
      loadLocal(assets?.localDir || '');
    }
  }, [mode]);

  useEffect(() => {
    const all: AssetFolderGroup[] = [...(assets?.drafts ?? []), ...(assets?.folders ?? [])];
    const paths: string[] = [];
    for (const grp of all) {
      for (const it of grp.items ?? []) {
        if (!it.thumbnailUrl && it.localExists && it.localPath && it.previewKind === 'image') {
          paths.push(it.localPath);
        }
      }
    }
    if (paths.length === 0) return;
    let cancelled = false;
    onResolveBatchURLs(paths)
      .then((res) => {
        if (!cancelled && res) setThumbUrls((prev) => ({ ...prev, ...res }));
      })
      .catch(() => {
        // non-fatal
      });
    return () => {
      cancelled = true;
    };
  }, [assets, onResolveBatchURLs]);

  useEffect(() => {
    if (mode !== 'local' || !localView?.entries?.length) return;
    const paths = localView.entries
      .filter((e) => !e.isDir && e.previewKind === 'image' && !e.previewUrl && !thumbUrls[e.path])
      .map((e) => e.path);
    if (paths.length === 0) return;
    let cancelled = false;
    onResolveBatchURLs(paths)
      .then((res) => {
        if (!cancelled && res) setThumbUrls((prev) => ({ ...prev, ...res }));
      })
      .catch(() => {
        // non-fatal
      });
    return () => {
      cancelled = true;
    };
  }, [mode, localView, onResolveBatchURLs]);

  const toggleRoleMenu = (id: string, relDir = '', isDrafts = false) => {
    setRoleMenuId((cur) => {
      if (cur === id) return '';
      const { highlightedRole } = inferFolderHighlight(relDir, isDrafts);
      // Direct asset folders (Mascot, Background, Font, Logo, Signature) default to direct use; others default to reference.
      setAsReference(!highlightedRole);
      return id;
    });
  };

  const loadLocal = async (dirPath: string) => {
    setLocalBusy(true);
    setErrMsg('');
    try {
      const res = await onBrowseLocalFolder(dirPath);
      setLocalView(res);
      if (res.error) setErrMsg(res.error);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setLocalBusy(false);
    }
  };

  const mergedGroups = useMemo(() => {
    const all: AssetFolderGroup[] = [...(assets?.drafts ?? []), ...(assets?.folders ?? [])];
    const q = query.trim().toLowerCase();
    if (!q) return all;
    const filtered = all.map((g) => ({
      ...g,
      items: (g.items ?? []).filter(
        (it) =>
          it.fileName.toLowerCase().includes(q) ||
          it.relDir.toLowerCase().includes(q) ||
          it.key.toLowerCase().includes(q)
      ),
    }));
    const keepPaths = new Set<string>();
    for (const g of filtered) {
      if (g.items.length > 0) {
        const lower = (g.relPath || '').toLowerCase();
        keepPaths.add(lower);
        const parts = lower.split('/');
        for (let i = 1; i < parts.length; i++) {
          keepPaths.add(parts.slice(0, i).join('/'));
        }
      }
    }
    return filtered.filter((g) => keepPaths.has((g.relPath || '').toLowerCase()));
  }, [assets, query]);

  const mergedTree = useMemo(() => buildAssetFolderTree(mergedGroups), [mergedGroups]);

  const filteredLocalEntries = useMemo(() => {
    const entries = localView?.entries ?? [];
    const q = query.trim().toLowerCase();
    if (!q) return entries;
    return entries.filter((e) => e.name.toLowerCase().includes(q));
  }, [localView, query]);

  const handleAttachMerged = async (item: AssetItem, role?: string, category?: string) => {
    setRoleMenuId('');
    setHydratingKey(item.key);
    setErrMsg('');
    try {
      const att = await onHydrateAsset(item.key);
      if (att.previewUrl && att.localPath) {
        setThumbUrls((prev) => ({ ...prev, [att.localPath]: att.previewUrl! }));
      }
      onAttachToTurn({
        ...att,
        role: role || att.role,
        category: category || item.relDir || att.category,
      });
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setHydratingKey('');
    }
  };

  const handleAttachLocalEntry = async (entry: StudioLocalFileEntry, role?: string) => {
    if (entry.isDir) return;
    setRoleMenuId('');
    setErrMsg('');
    let previewUrl = entry.previewUrl || thumbUrls[entry.path] || '';
    if (!previewUrl && entry.previewKind === 'image') {
      try {
        previewUrl = await onResolveLocalURL(entry.path);
      } catch {
        // non-fatal
      }
    }
    onAttachToTurn({
      name: entry.name,
      localPath: entry.path,
      source: 'local',
      role,
      previewKind: entry.previewKind,
      previewUrl,
    });
  };

  const openMergedPreview = async (item: AssetItem) => {
    if (item.previewKind === 'text') {
      setHydratingKey(item.key);
      setErrMsg('');
      try {
        const data = await api.prepareAssetPreview(item.key);
        setPreviewModal({
          name: item.fileName,
          path: data.localPath || item.localPath || '',
          text: data.text ?? '',
          mimeType: data.mimeType || item.mimeType,
          attachItem: item,
        });
      } catch (e: any) {
        setErrMsg(e?.message || String(e));
      } finally {
        setHydratingKey('');
      }
      return;
    }
    if (item.previewKind !== 'image') {
      if (item.localPath) await onOpenPath(item.localPath);
      return;
    }
    let url = item.localPath ? thumbUrls[item.localPath] || '' : '';
    let localPath = item.localPath || '';
    if (!url && item.thumbnailUrl && !brokenThumbs[item.thumbnailUrl] && !item.localExists) {
      url = item.thumbnailUrl;
    }
    if (!url) {
      setHydratingKey(item.key);
      setErrMsg('');
      try {
        const att = await onHydrateAsset(item.key);
        url = att.previewUrl || '';
        localPath = att.localPath || localPath;
        if (url && localPath) {
          setThumbUrls((prev) => ({ ...prev, [localPath]: url }));
        }
      } catch (e: any) {
        setErrMsg(e?.message || String(e));
        return;
      } finally {
        setHydratingKey('');
      }
    }
    if (url) {
      setPreviewModal({ name: item.fileName, path: localPath, url, attachItem: item });
    } else if (localPath) {
      await onOpenPath(localPath);
    }
  };

  const openLocalPreview = async (entry: StudioLocalFileEntry) => {
    if (entry.previewKind !== 'image') {
      await onOpenPath(entry.path);
      return;
    }
    let url = entry.previewUrl || thumbUrls[entry.path] || '';
    if (!url) {
      try {
        url = await onResolveLocalURL(entry.path);
      } catch {
        // non-fatal
      }
    }
    if (url) {
      setPreviewModal({ name: entry.name, path: entry.path, url, attachLocal: entry });
    } else {
      await onOpenPath(entry.path);
    }
  };

  const renderRolePopover = (
    itemId: string,
    targetName: string,
    relDir: string,
    isDrafts: boolean,
    onPick: (role: string, category?: string) => void,
    fullWidth = false
  ) => {
    if (roleMenuId !== itemId) return null;
    const { highlightedRole, folderLabel } = inferFolderHighlight(relDir, isDrafts);
    const ordered = highlightedRole
      ? [
          ...ROLE_PRESETS.filter((p) => p.role === highlightedRole),
          ...ROLE_PRESETS.filter((p) => p.role !== highlightedRole),
        ]
      : ROLE_PRESETS;

    return (
      <div
        className={`mt-1 mb-1 rounded-lg border p-2 space-y-1.5 shadow-lg ${
          fullWidth ? 'col-span-full' : 'ml-6 mr-1'
        }`}
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between gap-2 text-[9px]" style={{ color: 'var(--text-muted)' }}>
          <span className="truncate font-medium">Add &ldquo;{targetName}&rdquo; as role</span>
          <button
            type="button"
            onClick={() => setRoleMenuId('')}
            className="opacity-65 hover:opacity-100 cursor-pointer shrink-0"
            title="Close"
          >
            <X size={10} />
          </button>
        </div>

        <label
          className={`flex items-center justify-between gap-2 rounded-md border px-2 py-1 text-[10px] cursor-pointer transition-colors ${
            asReference
              ? 'border-amber-400/45 bg-amber-500/10 text-amber-200'
              : 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
          }`}
        >
          <span className="flex items-center gap-1.5">
            <input
              type="checkbox"
              checked={asReference}
              onChange={(e) => setAsReference(e.target.checked)}
              className="accent-amber-400 cursor-pointer"
            />
            <span className="font-medium">Reference only</span>
          </span>
          <span className="text-[8px] opacity-85 shrink-0">
            {asReference ? 'Inspiration for role' : 'Use directly'}
          </span>
        </label>

        {folderLabel && !highlightedRole && (
          <div className="flex justify-end">
            <button
              type="button"
              onClick={() => onPick(asReference ? 'reference' : 'other', folderLabel)}
              className="px-1.5 py-0.5 rounded bg-white/10 text-[9px] text-white/85 hover:bg-white/20 cursor-pointer"
            >
              Folder: {folderLabel}
            </button>
          </div>
        )}

        <div className="grid grid-cols-2 gap-1">
          {ordered.map((p) => {
            const isMatch = highlightedRole === p.role;
            const roleStr = resolveFinalRole(p.role, p.alwaysRef ? true : asReference);
            const displayLabel = p.alwaysRef ? `${p.label} (Ref)` : asReference ? `${p.label} (Ref)` : p.label;
            return (
              <button
                key={p.role}
                type="button"
                onClick={() => onPick(roleStr, folderLabel || undefined)}
                className={`px-2 py-1 rounded text-left text-[10px] border transition-colors cursor-pointer flex items-center justify-between gap-1 ${
                  isMatch
                    ? 'border-sky-400/60 bg-sky-500/15 text-sky-200 font-semibold col-span-2'
                    : 'hover:bg-white/[0.06]'
                }`}
                style={!isMatch ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
              >
                <span className="truncate">{displayLabel}</span>
                {isMatch && folderLabel && (
                  <span className="text-[8px] px-1.5 py-0.5 rounded-full bg-sky-500/25 text-sky-200 shrink-0">
                    {folderLabel}
                  </span>
                )}
              </button>
            );
          })}
        </div>
      </div>
    );
  };

  const activeGridTarget = useMemo(() => {
    if (viewMode !== 'grid' || !roleMenuId) return null;
    if (mode === 'merged') {
      for (const grp of mergedGroups) {
        const it = grp.items.find((x) => x.key === roleMenuId);
        if (it) {
          return {
            id: it.key,
            name: it.fileName,
            relDir: it.relDir || grp.relPath,
            isDrafts: grp.isDrafts,
            onPick: (role: string, cat?: string) => handleAttachMerged(it, role, cat),
          };
        }
      }
      return null;
    }
    const ent = filteredLocalEntries.find((e) => !e.isDir && e.path === roleMenuId);
    if (!ent) return null;
    return {
      id: ent.path,
      name: ent.name,
      relDir: '',
      isDrafts: true,
      onPick: (role: string) => handleAttachLocalEntry(ent, role),
    };
  }, [viewMode, roleMenuId, mode, mergedGroups, filteredLocalEntries]);

  const renderMergedTreeNode = (node: AssetTreeNode) => {
    const grp = node.group;
    const groupKey = grp.relPath || 'root';
    const isCollapsed = !expandedDirs[groupKey] && !query.trim();
    const label = grp.isDrafts ? 'drafts/' : grp.isRoot ? 'Root' : node.segmentName || grp.displayName || grp.relPath;
    if (node.subtreeFileCount === 0 && node.children.length === 0 && grp.isRoot) {
      return null;
    }

    return (
      <div
        key={groupKey}
        className="rounded-lg border overflow-hidden"
        style={{
          borderColor: 'var(--border-main)',
          background: grp.depth > 0 ? 'var(--bg-card)' : 'var(--bg-app)',
        }}
      >
        <button
          type="button"
          onClick={() =>
            setExpandedDirs((prev) => ({ ...prev, [groupKey]: !prev[groupKey] }))
          }
          className="w-full px-2 py-1.5 flex items-center justify-between gap-1 text-left hover:bg-white/[0.04] cursor-pointer"
          title={grp.relPath}
        >
          <span className="flex items-center gap-1.5 min-w-0 font-medium">
            {isCollapsed ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
            <Folder size={11} style={{ color: 'var(--accent)' }} className="shrink-0" />
            <span className="truncate">{label}</span>
          </span>
          <span className="text-[9px] opacity-65 shrink-0">{node.subtreeFileCount}</span>
        </button>

        {!isCollapsed && (
          <>
            {grp.items.length > 0 && viewMode === 'list' && (
              <div className="divide-y border-t" style={{ borderColor: 'var(--border-main)' }}>
                {grp.items.map((it) => {
                  const badge = SOURCE_BADGE[it.status] ?? {
                    label: it.status,
                    cls: 'bg-white/10 text-white/70',
                  };
                  const attached =
                    attachedKeysOrPaths.has(it.key) ||
                    (it.localPath ? attachedKeysOrPaths.has(it.localPath) : false);
                  const busy = hydratingKey === it.key;
                  const rawThumb = it.thumbnailUrl || (it.localPath ? thumbUrls[it.localPath] : '') || '';
                  const thumbUrl = rawThumb && !brokenThumbs[rawThumb] ? rawThumb : '';
                  return (
                    <div key={it.key} className="py-1 px-2 hover:bg-white/[0.04] group">
                      <div
                        draggable
                        onDragStart={(e) => {
                          e.dataTransfer.setData(
                            'application/x-shortflow-asset',
                            JSON.stringify({
                              kind: 'merged',
                              key: it.key,
                              name: it.fileName,
                              localPath: it.localPath || '',
                              relPath: it.relDir || grp.relPath || '',
                              source: it.status || 'synced',
                              category: grp.displayName || it.relDir || '',
                              previewUrl: thumbUrl || it.thumbnailUrl || '',
                            })
                          );
                        }}
                        className="flex items-center justify-between gap-1.5"
                        title={`${it.fileName} (${badge.label}) — drag, click +, or pick role with tag icon`}
                      >
                        <div className="flex items-center gap-1.5 min-w-0 flex-1">
                          <button
                            type="button"
                            onClick={() => openMergedPreview(it)}
                            className="shrink-0 cursor-pointer hover:opacity-85 text-left"
                            title="Preview internally in ShortFlow"
                          >
                            {thumbUrl ? (
                              <img
                                src={thumbUrl}
                                alt={it.fileName}
                                loading="lazy"
                                onError={() =>
                                  setBrokenThumbs((prev) => ({ ...prev, [thumbUrl]: true }))
                                }
                                className="w-6 h-6 rounded object-cover border"
                                style={{ borderColor: 'var(--border-main)' }}
                              />
                            ) : it.previewKind === 'image' ? (
                              <div
                                className="w-6 h-6 rounded border flex items-center justify-center bg-white/[0.03]"
                                style={{ borderColor: 'var(--border-main)' }}
                              >
                                <FileImage size={11} className="text-sky-300" />
                              </div>
                            ) : (
                              <div
                                className="w-6 h-6 rounded border flex items-center justify-center bg-white/[0.03]"
                                style={{ borderColor: 'var(--border-main)' }}
                              >
                                <File size={11} className="opacity-65" />
                              </div>
                            )}
                          </button>
                          <button
                            type="button"
                            onClick={() => openMergedPreview(it)}
                            className="min-w-0 text-left cursor-pointer hover:underline flex-1"
                            title="Click to preview internally"
                          >
                            <div className="truncate text-[10px] font-medium">{it.fileName}</div>
                            <span className={`inline-block text-[8px] px-1.5 py-0 rounded-full ${badge.cls}`}>
                              {badge.label}
                            </span>
                          </button>
                        </div>
                        <div className="flex items-center gap-1 shrink-0">
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => toggleRoleMenu(it.key, it.relDir || grp.relPath, grp.isDrafts)}
                            className={`p-1 rounded border cursor-pointer transition-opacity ${
                              roleMenuId === it.key
                                ? 'border-sky-400 bg-sky-500/15 text-sky-200'
                                : 'opacity-70 group-hover:opacity-100 hover:bg-white/[0.08]'
                            }`}
                            style={roleMenuId !== it.key ? { borderColor: 'var(--border-main)' } : undefined}
                            title="Add As Role: Choose composition role (Hero, Background, Font, etc.)"
                          >
                            <Tag size={10} />
                          </button>
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => handleAttachMerged(it)}
                            className={`p-1 rounded border cursor-pointer transition-opacity ${
                              attached
                                ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
                                : 'opacity-75 group-hover:opacity-100 hover:bg-white/[0.08]'
                            }`}
                            style={!attached ? { borderColor: 'var(--border-main)' } : undefined}
                            title={
                              it.status === 'drive_only'
                                ? 'Attach Asset: Download from Drive and include in this turn'
                                : 'Attach Asset: Include in this turn'
                            }
                          >
                            {busy ? <Loader2 size={10} className="animate-spin" /> : <Plus size={10} />}
                          </button>
                        </div>
                      </div>
                      {renderRolePopover(
                        it.key,
                        it.fileName,
                        it.relDir || grp.relPath,
                        grp.isDrafts,
                        (role, cat) => handleAttachMerged(it, role, cat)
                      )}
                    </div>
                  );
                })}
              </div>
            )}

            {grp.items.length > 0 && viewMode === 'grid' && (
              <div
                className="p-1.5 border-t grid grid-cols-[repeat(auto-fill,minmax(84px,1fr))] gap-1.5"
                style={{ borderColor: 'var(--border-main)' }}
              >
                {grp.items.map((it) => {
                  const badge = SOURCE_BADGE[it.status] ?? {
                    label: it.status,
                    cls: 'bg-white/10 text-white/70',
                  };
                  const attached =
                    attachedKeysOrPaths.has(it.key) ||
                    (it.localPath ? attachedKeysOrPaths.has(it.localPath) : false);
                  const busy = hydratingKey === it.key;
                  const rawThumb = it.thumbnailUrl || (it.localPath ? thumbUrls[it.localPath] : '') || '';
                  const thumbUrl = rawThumb && !brokenThumbs[rawThumb] ? rawThumb : '';
                  const roleOpen = roleMenuId === it.key;
                  return (
                    <div
                      key={it.key}
                      draggable
                      onDragStart={(e) => {
                        e.dataTransfer.setData(
                          'application/x-shortflow-asset',
                          JSON.stringify({
                            kind: 'merged',
                            key: it.key,
                            name: it.fileName,
                            localPath: it.localPath || '',
                            relPath: it.relDir || grp.relPath || '',
                            source: it.status || 'synced',
                            category: grp.displayName || it.relDir || '',
                            previewUrl: thumbUrl || it.thumbnailUrl || '',
                          })
                        );
                      }}
                      className={`rounded-lg border p-1 flex flex-col gap-1 group transition-colors ${
                        roleOpen ? 'border-sky-400/70 bg-sky-500/10' : 'hover:bg-white/[0.04]'
                      }`}
                      style={!roleOpen ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                      title={`${it.fileName} (${badge.label})`}
                    >
                      <div className="relative aspect-square w-full rounded overflow-hidden bg-black/30">
                        <button
                          type="button"
                          onClick={() => openMergedPreview(it)}
                          className="w-full h-full flex items-center justify-center cursor-pointer"
                          title="Click to preview internally"
                        >
                          {thumbUrl ? (
                            <img
                              src={thumbUrl}
                              alt={it.fileName}
                              loading="lazy"
                              onError={() =>
                                setBrokenThumbs((prev) => ({ ...prev, [thumbUrl]: true }))
                              }
                              className="w-full h-full object-cover"
                            />
                          ) : it.previewKind === 'image' ? (
                            <FileImage size={18} className="text-sky-300" />
                          ) : (
                            <File size={18} className="opacity-65" />
                          )}
                        </button>
                        <span
                          className={`absolute top-1 left-1 text-[7px] px-1 py-0 rounded-full backdrop-blur-xs ${badge.cls}`}
                        >
                          {badge.label}
                        </span>
                      </div>
                      <div className="text-[9px] font-medium truncate" title={it.fileName}>
                        {it.fileName}
                      </div>
                      <div className="flex items-center justify-between gap-1">
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => toggleRoleMenu(it.key, it.relDir || grp.relPath, grp.isDrafts)}
                          className={`flex-1 py-0.5 px-1 rounded border cursor-pointer flex items-center justify-center gap-0.5 text-[8px] font-medium ${
                            roleOpen
                              ? 'border-sky-400 bg-sky-500/15 text-sky-200'
                              : 'opacity-80 hover:opacity-100 hover:bg-white/[0.08]'
                          }`}
                          style={!roleOpen ? { borderColor: 'var(--border-main)' } : undefined}
                          title="Add As Role"
                        >
                          <Tag size={8} />
                          <span>Add as</span>
                        </button>
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => handleAttachMerged(it)}
                          className={`py-0.5 px-1.5 rounded border cursor-pointer flex items-center justify-center ${
                            attached
                              ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
                              : 'opacity-80 hover:opacity-100 hover:bg-white/[0.08]'
                          }`}
                          style={!attached ? { borderColor: 'var(--border-main)' } : undefined}
                          title="Attach Asset"
                        >
                          {busy ? <Loader2 size={9} className="animate-spin" /> : <Plus size={9} />}
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}

            {node.children.length > 0 && (
              <div
                className="p-1.5 space-y-1 border-t"
                style={{ borderColor: 'var(--border-main)' }}
              >
                {node.children.map((ch) => renderMergedTreeNode(ch))}
              </div>
            )}
          </>
        )}
      </div>
    );
  };

  return (
    <div className="h-full flex flex-col min-h-0 relative" style={{ background: 'var(--bg-sidebar)' }}>
      {/* Explorer Header + Mode Switch */}
      <div
        className="px-2 py-1.5 border-b space-y-1.5 shrink-0"
        style={{ borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between gap-1.5">
          <div className="flex items-center gap-1.5 min-w-0">
            <Layers size={13} style={{ color: 'var(--accent)' }} className="shrink-0" />
            <span className="text-[11px] font-semibold truncate">
              {mode === 'merged' ? 'Assets' : 'Local PC'}
            </span>
          </div>
          <div className="flex items-center gap-1 shrink-0">
            {/* Compact Merged / Local Icon Switch (mirrors List / Grid toggle) */}
            <div
              className="flex items-center rounded-md border overflow-hidden"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              <button
                type="button"
                onClick={() => setMode('merged')}
                className={`p-1 cursor-pointer transition-colors ${
                  mode === 'merged' ? 'bg-emerald-500/20 text-emerald-300' : 'opacity-65 hover:opacity-100'
                }`}
                title="Merged View: Local PC + Google Drive organised assets"
              >
                <Cloud size={11} />
              </button>
              <button
                type="button"
                onClick={() => setMode('local')}
                className={`p-1 cursor-pointer transition-colors ${
                  mode === 'local' ? 'bg-amber-500/20 text-amber-300' : 'opacity-65 hover:opacity-100'
                }`}
                title="Local Folder: Browse any folder directly on your PC"
              >
                <HardDrive size={11} />
              </button>
            </div>

            <div
              className="flex items-center rounded-md border overflow-hidden"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              <button
                type="button"
                onClick={() => setViewMode('list')}
                className={`p-1 cursor-pointer transition-colors ${
                  viewMode === 'list' ? 'bg-sky-500/20 text-sky-300' : 'opacity-65 hover:opacity-100'
                }`}
                title="List View: Compact rows"
              >
                <List size={11} />
              </button>
              <button
                type="button"
                onClick={() => setViewMode('grid')}
                className={`p-1 cursor-pointer transition-colors ${
                  viewMode === 'grid' ? 'bg-sky-500/20 text-sky-300' : 'opacity-65 hover:opacity-100'
                }`}
                title="Icon View: Visual thumbnail grid"
              >
                <LayoutGrid size={11} />
              </button>
            </div>

            {mode === 'merged' ? (
              <button
                type="button"
                onClick={async () => {
                  setRefreshing(true);
                  try {
                    await onRefreshMergedAssets();
                  } finally {
                    setRefreshing(false);
                  }
                }}
                className="p-1 rounded-md hover:bg-white/[0.08] cursor-pointer"
                style={{ color: 'var(--text-muted)' }}
                title="Refresh Assets: Rescan merged Local & Drive assets"
              >
                <RefreshCw size={11} className={refreshing ? 'animate-spin' : ''} />
              </button>
            ) : (
              <button
                type="button"
                onClick={async () => {
                  setLocalBusy(true);
                  try {
                    const res = await onPickLocalFolder(localView?.dir || assets?.localDir || '');
                    if (res?.dir) setLocalView(res);
                  } finally {
                    setLocalBusy(false);
                  }
                }}
                className="p-1 rounded-md border hover:opacity-85 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                title="Pick Local Folder: Switch to another directory on this PC"
              >
                <FolderOpen size={11} />
              </button>
            )}
          </div>
        </div>

        <div className="relative">
          <Search
            size={11}
            className="absolute left-2 top-1/2 -translate-y-1/2 pointer-events-none"
            style={{ color: 'var(--text-muted)' }}
          />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={mode === 'merged' ? 'Filter assets...' : 'Filter folder...'}
            className="w-full rounded-lg border pl-6 pr-2 py-1 text-[11px] outline-none"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          />
        </div>

        {onToggleAddToBlueprint && (
          <label
            className={`flex items-center justify-between gap-2 rounded-lg border px-2 py-1 text-[10px] cursor-pointer transition-colors ${
              addToBlueprint
                ? 'border-fuchsia-400/45 bg-fuchsia-500/10 text-fuchsia-200'
                : 'opacity-80 hover:opacity-100'
            }`}
            style={!addToBlueprint ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
            title="When checked, attaching an image sends it straight to the Blueprint Board (non-images still attach to Center)"
          >
            <span className="flex items-center gap-1.5 font-medium">
              <input
                type="checkbox"
                checked={addToBlueprint}
                onChange={(e) => onToggleAddToBlueprint(e.target.checked)}
                className="accent-fuchsia-400 cursor-pointer"
              />
              <span>Add images to Blueprint</span>
            </span>
            <span className="text-[8px] opacity-80 shrink-0">
              {addToBlueprint ? 'Direct' : 'Center'}
            </span>
          </label>
        )}

        {mode === 'local' && localView && (
          <div className="flex items-center gap-1 text-[10px]">
            {localView.parentDir && (
              <button
                type="button"
                onClick={() => loadLocal(localView.parentDir!)}
                className="p-1 rounded border hover:opacity-85 cursor-pointer shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                title="Parent Folder: Go up one directory"
              >
                <ArrowUp size={10} />
              </button>
            )}
            <span className="truncate font-mono opacity-80" title={localView.dir}>
              {localView.dir}
            </span>
          </div>
        )}

        {errMsg && (
          <div className="text-[10px] text-rose-300 bg-rose-500/10 border border-rose-500/30 rounded px-2 py-1">
            {errMsg}
          </div>
        )}
      </div>

      {/* Pinned Role Picker Bar for Icon View (always immediately visible regardless of scroll position) */}
      {activeGridTarget && (
        <div
          className="px-2 py-1.5 border-b shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
        >
          {renderRolePopover(
            activeGridTarget.id,
            activeGridTarget.name,
            activeGridTarget.relDir,
            activeGridTarget.isDrafts,
            activeGridTarget.onPick,
            true
          )}
        </div>
      )}

      {/* Tree / Grid Area */}
      <div className="flex-1 min-h-0 overflow-y-auto p-1.5 space-y-1 text-[11px]">
        {mode === 'merged' ? (
          mergedTree.length === 0 ? (
            <div className="text-[11px] p-3 text-center opacity-70">
              {assets?.localDir || assets?.driveFolderId
                ? 'No matching assets found.'
                : 'Map your Assets folder in Sync -> Assets to browse Local + Drive files here.'}
            </div>
          ) : (
            mergedTree.map((node) => renderMergedTreeNode(node))
          )
        ) : localBusy ? (
          <div className="flex items-center justify-center gap-1.5 p-4 text-[11px] opacity-70">
            <Loader2 size={12} className="animate-spin" /> Loading folder...
          </div>
        ) : filteredLocalEntries.length === 0 ? (
          <div className="text-[11px] p-3 text-center opacity-70">Folder is empty.</div>
        ) : viewMode === 'list' ? (
          <div
            className="rounded-lg border divide-y overflow-hidden"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            {filteredLocalEntries.map((ent) => {
              const attached = attachedKeysOrPaths.has(ent.path);
              const thumbUrl = ent.previewUrl || thumbUrls[ent.path] || '';
              return (
                <div key={ent.path} className="px-2 py-1.5 hover:bg-white/[0.04] group">
                  <div
                    draggable={!ent.isDir}
                    onDragStart={(e) => {
                      if (!ent.isDir) {
                        e.dataTransfer.setData(
                          'application/x-shortflow-asset',
                          JSON.stringify({
                            kind: 'local',
                            entry: ent,
                            name: ent.name,
                            localPath: ent.path,
                            relPath: '',
                            source: 'local',
                            category: '',
                            previewUrl: thumbUrl,
                          })
                        );
                      }
                    }}
                    className="flex items-center justify-between gap-1.5"
                  >
                    {ent.isDir ? (
                      <button
                        type="button"
                        onClick={() => loadLocal(ent.path)}
                        className="flex items-center gap-1.5 min-w-0 text-left flex-1 cursor-pointer"
                      >
                        <Folder size={11} style={{ color: 'var(--accent)' }} className="shrink-0" />
                        <span className="truncate text-[10px] font-medium">{ent.name}</span>
                      </button>
                    ) : (
                      <>
                        <button
                          type="button"
                          onClick={() => openLocalPreview(ent)}
                          className="flex items-center gap-1.5 min-w-0 flex-1 text-left cursor-pointer hover:underline"
                          title="Click to preview internally"
                        >
                          {thumbUrl ? (
                            <img
                              src={thumbUrl}
                              alt={ent.name}
                              className="w-6 h-6 rounded object-cover shrink-0 border"
                              style={{ borderColor: 'var(--border-main)' }}
                            />
                          ) : ent.previewKind === 'image' ? (
                            <FileImage size={12} className="shrink-0 text-sky-300" />
                          ) : (
                            <File size={12} className="shrink-0 opacity-65" />
                          )}
                          <span className="truncate text-[10px]" title={ent.path}>
                            {ent.name}
                          </span>
                        </button>
                        <div className="flex items-center gap-1 shrink-0">
                          <button
                            type="button"
                            onClick={() => toggleRoleMenu(ent.path)}
                            className={`p-1 rounded border cursor-pointer transition-opacity ${
                              roleMenuId === ent.path
                                ? 'border-sky-400 bg-sky-500/15 text-sky-200'
                                : 'opacity-70 group-hover:opacity-100 hover:bg-white/[0.08]'
                            }`}
                            style={roleMenuId !== ent.path ? { borderColor: 'var(--border-main)' } : undefined}
                            title="Add As Role: Choose composition role"
                          >
                            <Tag size={10} />
                          </button>
                          <button
                            type="button"
                            onClick={() => handleAttachLocalEntry(ent)}
                            className={`p-1 rounded border cursor-pointer ${
                              attached
                                ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
                                : 'opacity-75 group-hover:opacity-100 hover:bg-white/[0.08]'
                            }`}
                            style={!attached ? { borderColor: 'var(--border-main)' } : undefined}
                            title="Attach File: Include this local file in the current turn"
                          >
                            <Plus size={10} />
                          </button>
                        </div>
                      </>
                    )}
                  </div>
                  {!ent.isDir &&
                    renderRolePopover(ent.path, ent.name, '', true, (role) =>
                      handleAttachLocalEntry(ent, role)
                    )}
                </div>
              );
            })}
          </div>
        ) : (
          <div className="grid grid-cols-[repeat(auto-fill,minmax(84px,1fr))] gap-1.5">
            {filteredLocalEntries.map((ent) => {
              if (ent.isDir) {
                return (
                  <button
                    key={ent.path}
                    type="button"
                    onClick={() => loadLocal(ent.path)}
                    className="rounded-lg border p-1.5 flex flex-col items-center justify-center gap-1 hover:bg-white/[0.05] cursor-pointer aspect-square"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    title={ent.name}
                  >
                    <Folder size={20} style={{ color: 'var(--accent)' }} />
                    <span className="text-[9px] font-medium truncate w-full text-center">{ent.name}</span>
                  </button>
                );
              }
              const attached = attachedKeysOrPaths.has(ent.path);
              const thumbUrl = ent.previewUrl || thumbUrls[ent.path] || '';
              const roleOpen = roleMenuId === ent.path;
              return (
                <div
                  key={ent.path}
                  draggable
                  onDragStart={(e) => {
                    e.dataTransfer.setData(
                      'application/x-shortflow-asset',
                      JSON.stringify({
                        kind: 'local',
                        entry: ent,
                        name: ent.name,
                        localPath: ent.path,
                        relPath: '',
                        source: 'local',
                        category: '',
                        previewUrl: thumbUrl,
                      })
                    );
                  }}
                  className={`rounded-lg border p-1 flex flex-col gap-1 transition-colors ${
                    roleOpen ? 'border-sky-400/70 bg-sky-500/10' : 'hover:bg-white/[0.04]'
                  }`}
                  style={!roleOpen ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                  title={ent.name}
                >
                  <button
                    type="button"
                    onClick={() => openLocalPreview(ent)}
                    className="aspect-square w-full rounded overflow-hidden bg-black/30 flex items-center justify-center cursor-pointer"
                    title="Click to preview internally"
                  >
                    {thumbUrl ? (
                      <img src={thumbUrl} alt={ent.name} className="w-full h-full object-cover" />
                    ) : ent.previewKind === 'image' ? (
                      <FileImage size={18} className="text-sky-300" />
                    ) : (
                      <File size={18} className="opacity-65" />
                    )}
                  </button>
                  <div className="text-[9px] font-medium truncate" title={ent.name}>
                    {ent.name}
                  </div>
                  <div className="flex items-center justify-between gap-1">
                    <button
                      type="button"
                      onClick={() => toggleRoleMenu(ent.path)}
                      className={`flex-1 py-0.5 px-1 rounded border cursor-pointer flex items-center justify-center gap-0.5 text-[8px] font-medium ${
                        roleOpen
                          ? 'border-sky-400 bg-sky-500/15 text-sky-200'
                          : 'opacity-80 hover:opacity-100 hover:bg-white/[0.08]'
                      }`}
                      style={!roleOpen ? { borderColor: 'var(--border-main)' } : undefined}
                      title="Add As Role"
                    >
                      <Tag size={8} />
                      <span>Add as</span>
                    </button>
                    <button
                      type="button"
                      onClick={() => handleAttachLocalEntry(ent)}
                      className={`py-0.5 px-1.5 rounded border cursor-pointer flex items-center justify-center ${
                        attached
                          ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
                          : 'opacity-80 hover:opacity-100 hover:bg-white/[0.08]'
                      }`}
                      style={!attached ? { borderColor: 'var(--border-main)' } : undefined}
                      title="Attach File"
                    >
                      <Plus size={9} />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Internal Preview Lightbox Modal */}
      {previewModal && (
        <div
          className="fixed inset-0 z-50 bg-black/80 backdrop-blur-xs flex items-center justify-center p-6"
          onClick={() => setPreviewModal(null)}
        >
          <div
            className="w-full max-w-3xl rounded-2xl border overflow-hidden shadow-2xl"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div
              className="px-4 py-2.5 border-b flex items-center justify-between gap-2"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-xs font-semibold truncate">{previewModal.name}</span>
              <div className="flex items-center gap-1.5 shrink-0">
                <button
                  type="button"
                  onClick={() => {
                    if (previewModal.attachItem) {
                      handleAttachMerged(previewModal.attachItem);
                    } else if (previewModal.attachLocal) {
                      handleAttachLocalEntry(previewModal.attachLocal);
                    }
                    setPreviewModal(null);
                  }}
                  className="px-2.5 py-1 rounded-lg border text-[11px] font-medium text-white cursor-pointer"
                  style={{ background: 'var(--accent)', borderColor: 'transparent' }}
                >
                  Attach to Turn
                </button>
                {previewModal.path && (
                  <button
                    type="button"
                    onClick={() => onOpenPath(previewModal.path)}
                    className="px-2.5 py-1 rounded-lg border text-[11px] hover:opacity-85 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    Open Externally
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => setPreviewModal(null)}
                  className="p-1 rounded-lg hover:bg-white/10 cursor-pointer"
                >
                  <X size={14} />
                </button>
              </div>
            </div>
            {previewModal.text !== undefined ? (
              <div className="p-3 bg-black/20">
                <MarkdownPreviewPane
                  content={previewModal.text}
                  fileName={previewModal.name}
                  mimeType={previewModal.mimeType}
                  maxHeightClass="max-h-[70vh]"
                />
              </div>
            ) : (
              <div className="p-3 bg-black/50 flex items-center justify-center max-h-[78vh]">
                <img
                  src={previewModal.url}
                  alt={previewModal.name}
                  className="max-w-full max-h-[72vh] object-contain"
                />
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
