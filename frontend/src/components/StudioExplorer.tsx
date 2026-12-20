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
  Loader2,
  Plus,
  RefreshCw,
  Search,
  Tag,
  X,
} from 'lucide-react';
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
}

const SOURCE_BADGE: Record<string, { label: string; cls: string }> = {
  synced: { label: 'Synced', cls: 'bg-emerald-500/15 text-emerald-300' },
  local_only: { label: 'Local', cls: 'bg-amber-500/15 text-amber-300' },
  drive_only: { label: 'Drive', cls: 'bg-sky-500/15 text-sky-300' },
  modified: { label: 'Modified', cls: 'bg-amber-500/15 text-amber-300' },
  conflict: { label: 'Conflict', cls: 'bg-rose-500/15 text-rose-300' },
};

const ROLE_PRESETS: { role: string; label: string }[] = [
  { role: 'hero', label: 'Hero Character' },
  { role: 'background', label: 'Background' },
  { role: 'font_style', label: 'Font Style' },
  { role: 'badge', label: 'Badge / Logo' },
  { role: 'signature', label: 'Signature' },
  { role: 'reference', label: 'Reference' },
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
  if (lower.includes('reference') || lower.includes('finished_thumb')) {
    return { highlightedRole: 'reference', folderLabel: top };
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
}: StudioExplorerProps) {
  const [mode, setMode] = useState<'merged' | 'local'>('merged');
  const [query, setQuery] = useState('');
  const [collapsedDirs, setCollapsedDirs] = useState<Record<string, boolean>>({});
  const [hydratingKey, setHydratingKey] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [localView, setLocalView] = useState<StudioLocalBrowseResult | null>(null);
  const [localBusy, setLocalBusy] = useState(false);
  const [thumbUrls, setThumbUrls] = useState<Record<string, string>>({});
  const [roleMenuId, setRoleMenuId] = useState<string>('');
  const [previewModal, setPreviewModal] = useState<{
    name: string;
    path: string;
    url: string;
    attachItem?: AssetItem;
    attachLocal?: StudioLocalFileEntry;
  } | null>(null);
  const [errMsg, setErrMsg] = useState('');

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
        if (it.localExists && it.localPath && it.previewKind === 'image') {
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
    return all
      .map((g) => ({
        ...g,
        items: (g.items ?? []).filter(
          (it) =>
            it.fileName.toLowerCase().includes(q) ||
            it.relDir.toLowerCase().includes(q) ||
            it.key.toLowerCase().includes(q)
        ),
      }))
      .filter((g) => g.items.length > 0);
  }, [assets, query]);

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
    let previewUrl = entry.previewUrl || '';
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
    if (item.previewKind !== 'image') {
      if (item.localPath) await onOpenPath(item.localPath);
      return;
    }
    let url = item.localPath ? thumbUrls[item.localPath] || '' : '';
    let localPath = item.localPath || '';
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
    let url = entry.previewUrl || '';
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
    relDir: string,
    isDrafts: boolean,
    onPick: (role: string, category?: string) => void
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
        className="mt-1 mb-1 ml-6 mr-1 rounded-lg border p-1.5 space-y-1 shadow-lg"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between text-[9px] px-1" style={{ color: 'var(--text-muted)' }}>
          <span>Add as composition role</span>
          {folderLabel && !highlightedRole && (
            <button
              type="button"
              onClick={() => onPick('other', folderLabel)}
              className="px-1.5 py-0.5 rounded bg-white/10 text-white/85 hover:bg-white/20 cursor-pointer"
            >
              Folder: {folderLabel}
            </button>
          )}
        </div>
        <div className="grid grid-cols-2 gap-1">
          {ordered.map((p) => {
            const isMatch = highlightedRole === p.role;
            return (
              <button
                key={p.role}
                type="button"
                onClick={() => onPick(p.role, folderLabel || undefined)}
                className={`px-2 py-1 rounded text-left text-[10px] border transition-colors cursor-pointer flex items-center justify-between gap-1 ${
                  isMatch
                    ? 'border-sky-400/60 bg-sky-500/15 text-sky-200 font-semibold col-span-2'
                    : 'hover:bg-white/[0.06]'
                }`}
                style={!isMatch ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
              >
                <span className="truncate">{p.label}</span>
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

  return (
    <div className="h-full flex flex-col min-h-0" style={{ background: 'var(--bg-sidebar)' }}>
      {/* Explorer Header + Mode Switch */}
      <div
        className="px-2.5 py-2 border-b space-y-2 shrink-0"
        style={{ borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between gap-1.5">
          <div className="flex items-center gap-1.5 min-w-0">
            <Layers size={13} style={{ color: 'var(--accent)' }} className="shrink-0" />
            <span className="text-[11px] font-semibold truncate">
              {mode === 'merged' ? 'Merged Assets' : 'Local PC Folder'}
            </span>
            {mode === 'merged' && (
              <span
                className="text-[9px] px-1.5 py-0.5 rounded-full bg-emerald-500/15 text-emerald-300 shrink-0"
                title="Merged View: Combines Local PC & Google Drive assets in one tree"
              >
                Local+Drive
              </span>
            )}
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
              className="px-1.5 py-0.5 rounded-md border text-[10px] hover:opacity-85 cursor-pointer flex items-center gap-1"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
              title="Pick Local Folder: Switch to another directory on this PC"
            >
              <FolderOpen size={10} /> Browse
            </button>
          )}
        </div>

        {/* Mode Pill + Search */}
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={() => setMode('merged')}
            className={`flex-1 py-1 px-2 rounded-lg text-[10px] font-medium border transition-colors cursor-pointer flex items-center justify-center gap-1 ${
              mode === 'merged' ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300' : 'opacity-70 hover:opacity-100'
            }`}
            style={mode !== 'merged' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
            title="Merged View: Default Local + Google Drive view of organised assets"
          >
            <Cloud size={10} /> Merged
          </button>
          <button
            type="button"
            onClick={() => setMode('local')}
            className={`flex-1 py-1 px-2 rounded-lg text-[10px] font-medium border transition-colors cursor-pointer flex items-center justify-center gap-1 ${
              mode === 'local' ? 'border-amber-500/40 bg-amber-500/10 text-amber-300' : 'opacity-70 hover:opacity-100'
            }`}
            style={mode !== 'local' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
            title="Local Folder: Browse any folder directly on your PC"
          >
            <HardDrive size={10} /> Local PC
          </button>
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

      {/* Tree / File List */}
      <div className="flex-1 min-h-0 overflow-y-auto p-2 space-y-1.5 text-[11px]">
        {mode === 'merged' ? (
          mergedGroups.length === 0 ? (
            <div className="text-[11px] p-3 text-center opacity-70">
              {assets?.localDir || assets?.driveFolderId
                ? 'No matching assets found.'
                : 'Map your Assets folder in Sync -> Assets to browse Local + Drive files here.'}
            </div>
          ) : (
            mergedGroups.map((grp) => {
              const groupKey = grp.relPath || 'root';
              const isCollapsed = Boolean(collapsedDirs[groupKey]) && !query.trim();
              return (
                <div
                  key={groupKey}
                  className="rounded-lg border overflow-hidden"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                >
                  <button
                    type="button"
                    onClick={() =>
                      setCollapsedDirs((prev) => ({ ...prev, [groupKey]: !prev[groupKey] }))
                    }
                    className="w-full px-2 py-1.5 flex items-center justify-between gap-1 text-left hover:bg-white/[0.04] cursor-pointer"
                  >
                    <span className="flex items-center gap-1.5 min-w-0 font-medium">
                      {isCollapsed ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                      <Folder size={11} style={{ color: 'var(--accent)' }} className="shrink-0" />
                      <span className="truncate">{grp.displayName || grp.relPath || 'Root'}</span>
                    </span>
                    <span className="text-[9px] opacity-65 shrink-0">{grp.items.length}</span>
                  </button>
                  {!isCollapsed && (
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
                        const thumbUrl = it.localPath ? thumbUrls[it.localPath] : '';
                        return (
                          <div key={it.key} className="py-1 px-2 hover:bg-white/[0.04] group">
                            <div
                              draggable
                              onDragStart={(e) => {
                                e.dataTransfer.setData(
                                  'application/x-shortflow-asset',
                                  JSON.stringify({ kind: 'merged', key: it.key })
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
                                  onClick={() =>
                                    setRoleMenuId((cur) => (cur === it.key ? '' : it.key))
                                  }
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
                            {renderRolePopover(it.key, it.relDir || grp.relPath, grp.isDrafts, (role, cat) =>
                              handleAttachMerged(it, role, cat)
                            )}
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              );
            })
          )
        ) : localBusy ? (
          <div className="flex items-center justify-center gap-1.5 p-4 text-[11px] opacity-70">
            <Loader2 size={12} className="animate-spin" /> Loading folder...
          </div>
        ) : filteredLocalEntries.length === 0 ? (
          <div className="text-[11px] p-3 text-center opacity-70">Folder is empty.</div>
        ) : (
          <div
            className="rounded-lg border divide-y overflow-hidden"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            {filteredLocalEntries.map((ent) => {
              const attached = attachedKeysOrPaths.has(ent.path);
              return (
                <div key={ent.path} className="px-2 py-1.5 hover:bg-white/[0.04] group">
                  <div
                    draggable={!ent.isDir}
                    onDragStart={(e) => {
                      if (!ent.isDir) {
                        e.dataTransfer.setData(
                          'application/x-shortflow-asset',
                          JSON.stringify({ kind: 'local', entry: ent })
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
                          {ent.previewUrl ? (
                            <img
                              src={ent.previewUrl}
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
                            onClick={() =>
                              setRoleMenuId((cur) => (cur === ent.path ? '' : ent.path))
                            }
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
                    renderRolePopover(ent.path, '', true, (role) =>
                      handleAttachLocalEntry(ent, role)
                    )}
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
            <div className="p-3 bg-black/50 flex items-center justify-center max-h-[78vh]">
              <img
                src={previewModal.url}
                alt={previewModal.name}
                className="max-w-full max-h-[72vh] object-contain"
              />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
