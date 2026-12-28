import { useEffect, useMemo, useState } from 'react';
import { FolderOpen, Loader2, Music2, Pause, Play, RefreshCw, Search, Sparkles, X } from 'lucide-react';
import { api } from '../../api';
import type { EditorNote } from '../../types';
import type { AudioAuditionController } from './useAudioAudition';

export interface VaultAssetItem {
  relPath: string;
  localPath: string;
  category: string;
  kind: 'gif' | 'video' | 'image' | 'sfx' | 'bgm' | string;
  durationSec?: number;
  width?: number;
  height?: number;
  hasAudio?: boolean;
  thumbPath?: string;
  meaning?: string;
  bestUsedWhen?: string;
  tags?: string[];
}

export interface EditorAssetSwapModalProps {
  open: boolean;
  cue: EditorNote | null;
  onClose: () => void;
  onSelectAsset: (localPath: string) => Promise<void>;
  audition: AudioAuditionController;
}

export function EditorAssetSwapModal({
  open,
  cue,
  onClose,
  onSelectAsset,
  audition,
}: EditorAssetSwapModalProps) {
  const [items, setItems] = useState<VaultAssetItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [labeling, setLabeling] = useState(false);
  const [query, setQuery] = useState('');
  const [kindFilter, setKindFilter] = useState<'all' | 'gif' | 'video' | 'image' | 'sfx'>('all');
  const [thumbUrls, setThumbUrls] = useState<Record<string, string>>({});

  const loadVault = async (force = false) => {
    setLoading(true);
    try {
      const list = await api.editorGetAssetVault(force);
      const arr = Array.isArray(list) ? (list as VaultAssetItem[]) : [];
      setItems(arr);
      const urls: Record<string, string> = {};
      for (const it of arr.slice(0, 60)) {
        const previewTarget = it.thumbPath || (it.kind === 'gif' || it.kind === 'image' ? it.localPath : '');
        if (!previewTarget) continue;
        try {
          urls[it.localPath] = await api.editorRegisterLocalMedia(previewTarget);
        } catch {
          // ignore preview errors
        }
      }
      setThumbUrls(urls);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    setQuery(cue?.suggestedQuery || '');
    setKindFilter(cue?.kind === 'sfx' ? 'sfx' : 'all');
    void loadVault(false);
  }, [open, cue?.id]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return items.filter((it) => {
      if (kindFilter !== 'all' && it.kind !== kindFilter) return false;
      if (!q) return true;
      const hay = `${it.relPath} ${it.meaning || ''} ${it.bestUsedWhen || ''} ${(it.tags || []).join(' ')}`.toLowerCase();
      return hay.includes(q);
    });
  }, [items, kindFilter, query]);

  if (!open || !cue) return null;

  const handlePickLocal = async () => {
    const picked = await api.editorPickNoteAttachment();
    if (picked) {
      audition.stop();
      await onSelectAsset(picked);
      onClose();
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
      onClick={() => {
        audition.stop();
        onClose();
      }}
    >
      <div
        className="w-full max-w-xl max-h-[80vh] rounded-xl border shadow-2xl overflow-hidden flex flex-col"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div
          className="px-3.5 py-2 border-b flex items-center justify-between gap-2 shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          <div className="min-w-0">
            <div className="text-xs font-semibold truncate">
              {cue.assetPath ? 'Swap Asset' : 'Attach Asset'} · {cue.text || cue.kind}
            </div>
            {cue.suggestedQuery && (
              <div className="text-[10px] text-amber-300 truncate">
                AI suggested: &ldquo;{cue.suggestedQuery}&rdquo;
              </div>
            )}
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            {items.some((it) => !it.meaning && Boolean(it.thumbPath)) && (
              <button
                type="button"
                disabled={labeling || loading}
                onClick={async () => {
                  setLabeling(true);
                  try {
                    await api.editorLabelAssetVault();
                    await loadVault(false);
                  } finally {
                    setLabeling(false);
                  }
                }}
                className="px-2 py-1 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-50 cursor-pointer"
                style={{ background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
                title="Inspect unlabeled Vault thumbnails with AI to populate meanings & peak offsets"
              >
                {labeling ? <Loader2 size={10} className="animate-spin" /> : <Sparkles size={10} />}
                {labeling
                  ? 'Labeling…'
                  : `${items.filter((it) => !it.meaning && Boolean(it.thumbPath)).length} unlabeled · Label with AI`}
              </button>
            )}
            <button
              type="button"
              onClick={() => void loadVault(true)}
              className="p-1 rounded hover:bg-white/[0.08] cursor-pointer"
              title="Rescan Asset Vault"
            >
              <RefreshCw size={12} className={loading ? 'animate-spin' : ''} />
            </button>
            <button
              type="button"
              onClick={() => {
                audition.stop();
                onClose();
              }}
              className="p-1 rounded hover:bg-white/[0.08] cursor-pointer"
            >
              <X size={13} />
            </button>
          </div>
        </div>

        <div
          className="px-3 py-2 border-b flex flex-wrap items-center gap-1.5 shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
        >
          <div
            className="flex-1 min-w-[160px] flex items-center gap-1.5 px-2 py-1 rounded border"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <Search size={11} style={{ color: 'var(--text-muted)' }} />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search Vault (name, meaning, tags)..."
              className="flex-1 bg-transparent text-[11px] outline-none"
            />
          </div>

          <div className="flex items-center gap-1">
            {(['all', 'gif', 'video', 'image', 'sfx'] as const).map((k) => (
              <button
                key={k}
                type="button"
                onClick={() => setKindFilter(k)}
                className="px-2 py-1 rounded border text-[10px] uppercase cursor-pointer"
                style={{
                  background: kindFilter === k ? 'var(--accent-soft)' : 'var(--bg-card)',
                  borderColor: kindFilter === k ? 'var(--accent)' : 'var(--border-main)',
                  color: kindFilter === k ? 'var(--accent)' : 'var(--text-muted)',
                }}
              >
                {k}
              </button>
            ))}
          </div>

          <button
            type="button"
            onClick={() => void handlePickLocal()}
            className="px-2 py-1 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 cursor-pointer"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <FolderOpen size={11} /> Browse…
          </button>
        </div>

        <div className="flex-1 min-h-0 overflow-y-auto p-3 space-y-1.5">
          {filtered.length === 0 ? (
            <div className="text-center py-8 text-[11px]" style={{ color: 'var(--text-muted)' }}>
              {loading ? 'Scanning Asset Vault...' : 'No matching assets in Vault. Use Browse… to pick any local file.'}
            </div>
          ) : (
            filtered.map((it) => {
              const isAudio = it.kind === 'sfx' || it.kind === 'bgm';
              const activePlay = isAudio && audition.playingPath === it.localPath && audition.isPlaying;
              const thumb = thumbUrls[it.localPath];
              return (
                <div
                  key={it.localPath}
                  className="rounded-lg border p-2 flex items-center gap-2.5 hover:opacity-95"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  {isAudio ? (
                    <button
                      type="button"
                      onClick={() => void audition.toggle(it.localPath)}
                      className="w-9 h-9 rounded-md border flex items-center justify-center shrink-0 cursor-pointer"
                      style={{
                        background: activePlay ? 'var(--accent-soft)' : 'var(--bg-card)',
                        borderColor: activePlay ? 'var(--accent)' : 'var(--border-main)',
                        color: activePlay ? 'var(--accent)' : 'inherit',
                      }}
                      title={activePlay ? 'Pause preview' : 'Play preview'}
                    >
                      {activePlay ? <Pause size={13} /> : <Play size={13} />}
                    </button>
                  ) : thumb ? (
                    <img
                      src={thumb}
                      alt={it.relPath}
                      className="w-9 h-9 rounded-md object-cover border shrink-0"
                      style={{ borderColor: 'var(--border-main)' }}
                    />
                  ) : (
                    <div
                      className="w-9 h-9 rounded-md border flex items-center justify-center shrink-0 text-[9px] uppercase"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                    >
                      <Music2 size={12} />
                    </div>
                  )}

                  <div className="flex-1 min-w-0">
                    <div className="text-[11px] font-medium truncate" title={it.relPath}>
                      {it.relPath}
                    </div>
                    <div className="text-[10px] truncate" style={{ color: 'var(--text-muted)' }}>
                      {it.meaning || it.bestUsedWhen || `${it.kind.toUpperCase()}${it.durationSec ? ` · ${it.durationSec.toFixed(1)}s` : ''}`}
                    </div>
                  </div>

                  <button
                    type="button"
                    onClick={async () => {
                      audition.stop();
                      await onSelectAsset(it.localPath);
                      onClose();
                    }}
                    className="px-2.5 py-1 rounded text-[10px] font-semibold shrink-0 cursor-pointer hover:opacity-90"
                    style={{ background: 'var(--accent)', color: '#111' }}
                  >
                    Use
                  </button>
                </div>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
}
