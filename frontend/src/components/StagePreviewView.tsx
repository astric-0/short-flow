import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Archive,
  Download,
  ExternalLink,
  FolderOpen,
  HardDrive,
  Pencil,
  Search,
  Sparkles,
} from 'lucide-react';
import { RenameModal } from './RenameModal';
import { useVideoScrubKeys } from '../hooks/useVideoScrubKeys';
import type { PlaybackResult, ShortState } from '../types';

interface StagePreviewViewProps {
  stageKey: 'to_be_uploaded' | 'uploaded';
  title: string;
  items: ShortState[];
  selectedShortId: string;
  onSelectShortId: (id: string) => void;
  onEnsurePlayable: (stage: string, shortId: string, version: number) => Promise<PlaybackResult>;
  onRenameShortAndFile: (opts: {
    stageKey: string;
    oldShortId: string;
    displayName: string;
    newSlug: string;
    version?: number;
    newFileName?: string;
  }) => Promise<void>;
  onOpenPath: (path: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
}

export function StagePreviewView({
  stageKey,
  title,
  items,
  selectedShortId,
  onSelectShortId,
  onEnsurePlayable,
  onRenameShortAndFile,
  onOpenPath,
  onOpenExternalUrl,
}: StagePreviewViewProps) {
  const [searchQuery, setSearchQuery] = useState('');
  const [renameOpen, setRenameOpen] = useState(false);
  const [playback, setPlayback] = useState<PlaybackResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState('');
  const videoRef = useRef<HTMLVideoElement | null>(null);
  useVideoScrubKeys(videoRef, Boolean(playback && !loading && !err));

  const filteredItems = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return items;
    return items.filter((item) => {
      if (item.shortId.toLowerCase().includes(q)) return true;
      if ((item.displayName || '').toLowerCase().includes(q)) return true;
      if (item.editor.toLowerCase().includes(q)) return true;
      if ((item.versions ?? []).some((v) => v.fileName.toLowerCase().includes(q))) return true;
      return false;
    });
  }, [items, searchQuery]);

  const activeItem = useMemo(() => {
    return (
      items.find((i) => i.shortId === selectedShortId) ??
      filteredItems[0] ??
      items[0]
    );
  }, [items, filteredItems, selectedShortId]);

  useEffect(() => {
    if (activeItem && activeItem.shortId !== selectedShortId) {
      onSelectShortId(activeItem.shortId);
    }
  }, [activeItem, selectedShortId, onSelectShortId]);

  useEffect(() => {
    if (!activeItem) {
      setPlayback(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setErr('');
    setPlayback(null);
    onEnsurePlayable(stageKey, activeItem.shortId, activeItem.latestVersion || 1)
      .then((res) => {
        if (!cancelled) setPlayback(res);
      })
      .catch((e: any) => {
        if (!cancelled) setErr(e?.message || String(e));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [stageKey, activeItem?.shortId, activeItem?.latestVersion, onEnsurePlayable]);

  if (items.length === 0) {
    return (
      <div className="h-full flex items-center justify-center p-8">
        <div
          className="max-w-md rounded-2xl border p-6 text-center space-y-2.5"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <div
            className="w-10 h-10 rounded-xl mx-auto flex items-center justify-center"
            style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
          >
            {stageKey === 'to_be_uploaded' ? <Sparkles size={20} /> : <Archive size={20} />}
          </div>
          <h2 className="text-base font-semibold">{title}</h2>
          <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
            {stageKey === 'to_be_uploaded'
              ? 'Approve a cut in Drafts to promote it here cleanly. AI packaging (SHOW-4) will attach to this queue next.'
              : 'Shorts marked as published will be archived here cleanly.'}
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="h-full flex min-h-0">
      <div
        className="w-72 border-r flex flex-col shrink-0 min-h-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
      >
        <div className="p-2.5 border-b space-y-2" style={{ borderColor: 'var(--border-main)' }}>
          <div className="text-xs font-semibold px-0.5">
            {title} ({items.length})
          </div>
          <div className="relative">
            <Search
              size={12}
              className="absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none"
              style={{ color: 'var(--text-muted)' }}
            />
            <input
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Search titles, slugs, filenames..."
              className="w-full pl-7 pr-2.5 py-1 rounded-lg border text-[11px] outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-2.5 space-y-2">
          {filteredItems.map((item) => {
            const selected = activeItem?.shortId === item.shortId;
            const v = item.versions[0];
            return (
              <button
                key={item.shortId}
                type="button"
                onClick={() => onSelectShortId(item.shortId)}
                className="w-full text-left rounded-xl border p-2.5 space-y-1 transition-colors"
                style={{
                  background: selected ? 'var(--bg-card)' : 'var(--bg-app)',
                  borderColor: selected ? 'var(--accent)' : 'var(--border-main)',
                }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <div className="text-xs font-semibold truncate">
                      {item.displayName || item.shortId}
                    </div>
                    {item.displayName && (
                      <div className="text-[10px] font-mono truncate" style={{ color: 'var(--text-muted)' }}>
                        {item.shortId}
                      </div>
                    )}
                  </div>
                  <span
                    className="text-[10px] px-1.5 py-0.5 rounded-full shrink-0"
                    style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
                  >
                    {stageKey === 'to_be_uploaded' ? `AI: ${item.aiStatus}` : 'Published'}
                  </span>
                </div>
                <div
                  className="flex items-center justify-between text-[11px]"
                  style={{ color: 'var(--text-muted)' }}
                >
                  <span className="truncate">{v?.fileName || item.shortId}</span>
                  {v?.cached && (
                    <span className="text-emerald-400 flex items-center gap-0.5 shrink-0">
                      <HardDrive size={10} /> Cached
                    </span>
                  )}
                </div>
              </button>
            );
          })}
        </div>
      </div>

      {activeItem && (
        <div className="flex-1 flex flex-col lg:flex-row min-w-0 min-h-0">
          <div className="flex-1 flex flex-col p-4 min-w-0 min-h-0">
            <div className="flex items-center justify-between pb-3 gap-2">
              <div className="flex items-center gap-2 min-w-0">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <h2 className="text-sm font-semibold truncate">
                      {activeItem.displayName || activeItem.shortId}
                    </h2>
                    {activeItem.displayName && (
                      <span
                        className="text-[10px] font-mono px-1.5 py-0.5 rounded border truncate"
                        style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                      >
                        {activeItem.shortId}
                      </span>
                    )}
                    <button
                      type="button"
                      onClick={() => setRenameOpen(true)}
                      className="p-1.5 rounded-lg border hover:opacity-85 shrink-0"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      title="Rename Short: Change display title, folder slug, or video filename"
                    >
                      <Pencil size={12} />
                    </button>
                  </div>
                  <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    Promoted from {activeItem.editor || 'editor'} (approved v{activeItem.approvedVersion || 1})
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-1.5 shrink-0">
                {playback?.localPath && (
                  <button
                    type="button"
                    onClick={() => onOpenPath(playback.localPath)}
                    className="p-1.5 rounded-lg border hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Show in Explorer: Reveal cached video file in Windows Explorer"
                  >
                    <FolderOpen size={12} />
                  </button>
                )}
                {activeItem.driveFolderUrl && (
                  <button
                    type="button"
                    onClick={() => onOpenExternalUrl(activeItem.driveFolderUrl!)}
                    className="p-1.5 rounded-lg border hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Open Drive Folder: View archived Short folder in Google Drive"
                  >
                    <ExternalLink size={12} />
                  </button>
                )}
              </div>
            </div>

            <div
              className="flex-1 rounded-2xl border flex items-center justify-center overflow-hidden min-h-[280px]"
              style={{ background: '#050508', borderColor: 'var(--border-main)' }}
            >
              {loading && (
                <div className="text-center space-y-2 text-xs" style={{ color: 'var(--text-muted)' }}>
                  <Download size={20} className="mx-auto animate-bounce" style={{ color: 'var(--accent)' }} />
                  <div>Caching promoted cut...</div>
                </div>
              )}
              {!loading && err && <div className="text-xs text-rose-300 p-4">{err}</div>}
              {!loading && !err && playback && (
                <video
                  ref={videoRef}
                  key={playback.url}
                  src={playback.url}
                  controls
                  playsInline
                  className="max-h-full max-w-full rounded-xl"
                />
              )}
            </div>
          </div>

          <div
            className="w-full lg:w-88 border-t lg:border-t-0 lg:border-l p-4 space-y-3 overflow-y-auto shrink-0 text-xs"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
          >
            <div
              className="rounded-xl border p-3 space-y-2"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <div className="font-semibold flex items-center justify-between gap-2">
                <span className="flex items-center gap-1.5">
                  <Sparkles size={13} style={{ color: 'var(--accent)' }} />
                  {activeItem.youtubeUrl ? 'Published on YouTube' : 'Archived Short'}
                </span>
                {activeItem.publishedAt && (
                  <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    {activeItem.publishedAt.slice(0, 10)}
                  </span>
                )}
              </div>
              {activeItem.youtubeUrl && (
                <button
                  type="button"
                  onClick={() => onOpenExternalUrl(activeItem.youtubeUrl!)}
                  className="w-full flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg border text-[11px] hover:opacity-85"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <span className="truncate">{activeItem.youtubeUrl}</span>
                  <ExternalLink size={12} className="shrink-0" />
                </button>
              )}
              {activeItem.meta && (
                <div className="space-y-1 pt-1 text-[11px]">
                  <div className="font-semibold">{activeItem.meta.title}</div>
                  {activeItem.meta.description && (
                    <div className="whitespace-pre-wrap" style={{ color: 'var(--text-muted)' }}>
                      {activeItem.meta.description}
                    </div>
                  )}
                  {(activeItem.meta.tags?.length ?? 0) > 0 && (
                    <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                      Tags: {activeItem.meta.tags.join(', ')}
                    </div>
                  )}
                </div>
              )}
            </div>

            {(activeItem.feedbackRounds?.length ?? 0) > 0 && (
              <div className="space-y-1.5">
                <div className="text-[11px] font-semibold" style={{ color: 'var(--text-muted)' }}>
                  Carried Edit Feedback Context
                </div>
                {(activeItem.feedbackRounds ?? []).map((r, i) => (
                  <div
                    key={i}
                    className="rounded-lg border p-2.5 text-[11px] space-y-1"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <div className="font-medium">v{r.version}</div>
                    {r.summary && <div>{r.summary}</div>}
                    {(r.notes ?? []).map((n, ni) => (
                      <div key={ni} style={{ color: 'var(--text-muted)' }}>
                        <code>{n.timestampLabel}</code> — {n.text}
                      </div>
                    ))}
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      <RenameModal
        open={renameOpen}
        stageKey={stageKey}
        item={activeItem}
        activeVersion={activeItem?.versions?.[0]}
        onClose={() => setRenameOpen(false)}
        onSave={onRenameShortAndFile}
      />
    </div>
  );
}
