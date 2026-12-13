import React, { useEffect, useState } from 'react';
import {
  ChevronRight,
  Folder,
  FolderPlus,
  HardDrive,
  RefreshCw,
} from 'lucide-react';
import type { DriveItem } from '../types';

export interface DriveBreadcrumb {
  id: string;
  name: string;
}

interface DriveFolderBrowserProps {
  breadcrumbs: DriveBreadcrumb[];
  onBreadcrumbsChange: (next: DriveBreadcrumb[]) => void;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateFolder: (parentId: string, name: string) => Promise<DriveItem>;
  active?: boolean;
  onError?: (msg: string) => void;
  emptyHint?: string;
}

export function DriveFolderBrowser({
  breadcrumbs,
  onBreadcrumbsChange,
  onBrowseFolders,
  onCreateFolder,
  active = true,
  onError,
  emptyHint,
}: DriveFolderBrowserProps) {
  const [folders, setFolders] = useState<DriveItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');

  const cur = breadcrumbs[breadcrumbs.length - 1] ?? { id: 'root', name: 'My Drive' };

  const loadFolder = async (folderId: string) => {
    setLoading(true);
    onError?.('');
    try {
      const items = await onBrowseFolders(folderId);
      setFolders(Array.isArray(items) ? items : []);
    } catch (err: any) {
      onError?.(err?.message || String(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (active) {
      loadFolder(cur.id);
    }
  }, [active, cur.id]);

  const handleCreateSubfolder = async () => {
    const trimmed = newFolderName.trim();
    if (!trimmed) return;
    onError?.('');
    try {
      const created = await onCreateFolder(cur.id, trimmed);
      setNewFolderName('');
      onBreadcrumbsChange([...breadcrumbs, { id: created.id, name: created.name }]);
    } catch (err: any) {
      onError?.(err?.message || String(err));
    }
  };

  return (
    <div
      className="rounded-xl border p-3 space-y-2.5"
      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
    >
      {/* Breadcrumb bar */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1 text-[11px]">
          {breadcrumbs.map((bc, idx) => (
            <React.Fragment key={bc.id}>
              {idx > 0 && <ChevronRight size={12} style={{ color: 'var(--text-muted)' }} />}
              <button
                type="button"
                onClick={() => onBreadcrumbsChange(breadcrumbs.slice(0, idx + 1))}
                className={`px-1.5 py-0.5 rounded hover:opacity-80 ${
                  idx === breadcrumbs.length - 1 ? 'font-semibold' : ''
                }`}
                style={{
                  background:
                    idx === breadcrumbs.length - 1 ? 'var(--bg-card)' : 'transparent',
                }}
              >
                {idx === 0 ? (
                  <span className="flex items-center gap-1">
                    <HardDrive size={11} /> {bc.name}
                  </span>
                ) : (
                  bc.name
                )}
              </button>
            </React.Fragment>
          ))}
        </div>

        <button
          type="button"
          disabled={loading}
          onClick={() => loadFolder(cur.id)}
          className="p-1 rounded border hover:opacity-85"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          title="Refresh folders"
        >
          <RefreshCw size={11} className={loading ? 'animate-spin' : ''} />
        </button>
      </div>

      {/* Folder list */}
      <div
        className="max-h-44 overflow-y-auto rounded-lg border divide-y"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        {loading ? (
          <div className="p-4 text-center text-[11px]" style={{ color: 'var(--text-muted)' }}>
            Loading Google Drive folders...
          </div>
        ) : folders.length === 0 ? (
          <div className="p-4 text-center text-[11px]" style={{ color: 'var(--text-muted)' }}>
            {emptyHint ?? (
              <>
                No subfolders here — target folder will be <strong>{cur.name}</strong>.
              </>
            )}
          </div>
        ) : (
          folders.map((folder) => (
            <button
              key={folder.id}
              type="button"
              onClick={() => onBreadcrumbsChange([...breadcrumbs, { id: folder.id, name: folder.name }])}
              className="w-full flex items-center justify-between px-3 py-2 text-left hover:opacity-80"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="flex items-center gap-2 truncate">
                <Folder size={13} style={{ color: 'var(--accent)' }} />
                <span className="truncate">{folder.name}</span>
              </span>
              <ChevronRight size={12} style={{ color: 'var(--text-muted)' }} />
            </button>
          ))
        )}
      </div>

      {/* Create new subfolder inside current folder */}
      <div className="flex items-center gap-2">
        <input
          type="text"
          value={newFolderName}
          onChange={(e) => setNewFolderName(e.target.value)}
          placeholder={`New subfolder inside "${cur.name}"...`}
          className="flex-1 px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        />
        <button
          type="button"
          disabled={!newFolderName.trim() || loading}
          onClick={handleCreateSubfolder}
          className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] hover:opacity-85 disabled:opacity-45"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <FolderPlus size={12} /> Create Folder
        </button>
      </div>
    </div>
  );
}
