import React, { useMemo, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  Cloud,
  ExternalLink,
  FileText,
  Film,
  FolderOpen,
  HardDrive,
  RefreshCw,
  Search,
  Square,
  Upload,
  Video,
  X,
} from 'lucide-react';
import { DriveFolderBrowser, type DriveBreadcrumb } from './DriveFolderBrowser';
import type {
  DriveItem,
  OBSClipItem,
  OBSScanState,
  PipelineSnapshot,
  TaskItem,
} from '../types';

interface OBSSyncViewProps {
  scan: OBSScanState;
  pipeline: PipelineSnapshot;
  driveConnected: boolean;
  tasks: TaskItem[];
  onPickLocalDir: () => Promise<void>;
  onSaveConfig: (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string,
    organizeLocal: boolean
  ) => Promise<void>;
  onRefreshScan: () => Promise<void>;
  onSyncNow: () => Promise<void>;
  onCancelTask: (taskId: string) => void;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateFolder: (parentId: string, name: string) => Promise<DriveItem>;
  onReadNotePreview: (filePath: string) => Promise<string>;
  onOpenPath: (path: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onJumpToSetup: () => void;
}

const STATUS_BADGE: Record<string, { label: string; cls: string }> = {
  pending: { label: 'Pending', cls: 'bg-amber-500/15 text-amber-400' },
  updated: { label: 'Updated', cls: 'bg-sky-500/15 text-sky-400' },
  synced: { label: 'Synced', cls: 'bg-emerald-500/15 text-emerald-400' },
  locked: { label: 'Locked / Busy', cls: 'bg-rose-500/15 text-rose-400' },
};

function formatMB(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function OBSSyncView({
  scan,
  pipeline,
  driveConnected,
  tasks,
  onPickLocalDir,
  onSaveConfig,
  onRefreshScan,
  onSyncNow,
  onCancelTask,
  onBrowseFolders,
  onCreateFolder,
  onReadNotePreview,
  onOpenPath,
  onOpenExternalUrl,
  onJumpToSetup,
}: OBSSyncViewProps) {
  const [filter, setFilter] = useState<'all' | 'unsynced' | 'synced'>('all');
  const [search, setSearch] = useState('');
  const [drivePickerOpen, setDrivePickerOpen] = useState(false);
  const [breadcrumbs, setBreadcrumbs] = useState<DriveBreadcrumb[]>([
    { id: 'root', name: 'My Drive' },
  ]);
  const [pickerErr, setPickerErr] = useState('');

  const [previewItem, setPreviewItem] = useState<OBSClipItem | null>(null);
  const [previewText, setPreviewText] = useState('');
  const [loadingPreview, setLoadingPreview] = useState(false);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const runningSyncTask = useMemo(
    () => (tasks ?? []).find((t) => t.kind === 'upload' && t.status === 'running' && t.stage === 'obs'),
    [tasks]
  );

  const unsyncedTotal = (scan?.pendingCount ?? 0) + (scan?.updatedCount ?? 0);

  const filteredSessions = useMemo(() => {
    const q = search.trim().toLowerCase();
    return (scan?.sessions ?? [])
      .map((grp) => {
        const items = (grp.items ?? []).filter((it) => {
          if (filter === 'unsynced' && it.status === 'synced') return false;
          if (filter === 'synced' && it.status !== 'synced') return false;
          if (!q) return true;
          return (
            it.fileName.toLowerCase().includes(q) ||
            it.sessionDate.toLowerCase().includes(q)
          );
        });
        return { ...grp, items };
      })
      .filter((grp) => grp.items.length > 0);
  }, [scan?.sessions, filter, search]);

  const handleToggleOrganize = async (nextOrganize: boolean) => {
    setError('');
    setNotice('');
    try {
      await onSaveConfig(
        scan.localDir || '',
        scan.driveFolderId || '',
        scan.driveFolderName || '',
        nextOrganize
      );
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const handleSelectDriveFolder = async (folderId: string, folderLabel: string) => {
    setError('');
    setNotice('');
    try {
      await onSaveConfig(
        scan.localDir || '',
        folderId,
        folderLabel,
        scan.organizeLocal ?? true
      );
      setDrivePickerOpen(false);
      setNotice(`Mapped Drive destination to "${folderLabel}".`);
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const handleSync = async () => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await onSyncNow();
      setNotice('OBS clips & time-range logs synced to Google Drive.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleOpenPreview = async (it: OBSClipItem) => {
    setPreviewItem(it);
    setLoadingPreview(true);
    setPreviewText('');
    try {
      const content = await onReadNotePreview(it.sourcePath);
      setPreviewText(content);
    } catch (e: any) {
      setPreviewText(`Unable to read preview: ${e?.message || String(e)}`);
    } finally {
      setLoadingPreview(false);
    }
  };

  return (
    <div className="h-full flex flex-col p-5 gap-4 overflow-y-auto text-xs">
      {/* Header + Sync Action */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <div
            className="w-9 h-9 rounded-xl flex items-center justify-center shrink-0"
            style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
          >
            <Video size={18} />
          </div>
          <div>
            <h1 className="text-sm font-semibold">OBS Replay Buffer Sync</h1>
            <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              Maps your local OBS drop folder to Google Drive, grouped by stream day (4:00 AM session rollover)
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={busy || Boolean(runningSyncTask) || !scan.localDir}
            onClick={async () => {
              setError('');
              setNotice('');
              await onRefreshScan();
            }}
            className="flex items-center gap-1.5 px-3 py-2 rounded-lg border hover:opacity-85 disabled:opacity-45"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <RefreshCw size={13} /> Rescan
          </button>

          {!runningSyncTask ? (
            <button
              type="button"
              disabled={busy || !driveConnected || !scan.localDir || !scan.driveFolderId}
              onClick={handleSync}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
              style={{ background: 'var(--accent)' }}
            >
              <Upload size={13} />
              {unsyncedTotal > 0 ? `Sync Unsynced (${unsyncedTotal})` : 'Sync Clips'}
            </button>
          ) : (
            <button
              type="button"
              onClick={() => onCancelTask(runningSyncTask.id)}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg bg-rose-600 text-white font-semibold hover:opacity-90"
            >
              <Square size={12} /> Stop Sync ({runningSyncTask.progress >= 0 ? `${runningSyncTask.progress}%` : '...'})
            </button>
          )}
        </div>
      </div>

      {/* Mapping Setup Bar */}
      <div
        className="rounded-2xl border p-4 space-y-3"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
          {/* Local OBS Folder */}
          <div className="space-y-1.5">
            <label className="font-medium block">Local OBS Clips Folder</label>
            <div className="flex items-center gap-2">
              <input
                type="text"
                readOnly
                value={scan.localDir || ''}
                placeholder="Choose local OBS replay/clips folder (e.g. C:\obs-clips)..."
                className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border outline-none text-[11px]"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <button
                type="button"
                onClick={onPickLocalDir}
                className="px-3 py-1.5 rounded-lg border hover:opacity-85 shrink-0"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                Choose...
              </button>
              {scan.localDir && (
                <button
                  type="button"
                  onClick={() => onOpenPath(scan.localDir)}
                  className="p-1.5 rounded-lg border hover:opacity-85 shrink-0"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  title="Open Local Folder"
                >
                  <FolderOpen size={13} />
                </button>
              )}
            </div>
          </div>

          {/* Remote Drive Folder */}
          <div className="space-y-1.5">
            <label className="font-medium block">Destination Google Drive Folder</label>
            <div className="flex items-center gap-2">
              <div
                className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border flex items-center gap-2 text-[11px] truncate"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <Cloud size={13} style={{ color: 'var(--accent)' }} className="shrink-0" />
                <span className="truncate">
                  {scan.driveFolderName || (scan.driveFolderId ? scan.driveFolderId : 'Select a Google Drive folder...')}
                </span>
              </div>
              {!driveConnected ? (
                <button
                  type="button"
                  onClick={onJumpToSetup}
                  className="px-3 py-1.5 rounded-lg border font-medium hover:opacity-85 shrink-0"
                  style={{ borderColor: 'var(--accent)', color: 'var(--accent)' }}
                >
                  Connect Drive
                </button>
              ) : (
                <>
                  <button
                    type="button"
                    onClick={() => {
                      setPickerErr('');
                      setDrivePickerOpen(true);
                    }}
                    className="px-3 py-1.5 rounded-lg border hover:opacity-85 shrink-0"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    Map Drive Folder...
                  </button>
                  {scan.driveFolderId && (
                    <button
                      type="button"
                      onClick={() =>
                        onOpenExternalUrl(`https://drive.google.com/drive/folders/${scan.driveFolderId}`)
                      }
                      className="p-1.5 rounded-lg border hover:opacity-85 shrink-0"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      title="Open Mapped Folder in Google Drive"
                    >
                      <ExternalLink size={13} />
                    </button>
                  )}
                </>
              )}
            </div>
          </div>
        </div>

        {/* Toggle + Counters */}
        <div
          className="pt-2.5 border-t flex flex-wrap items-center justify-between gap-3"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <label className="flex items-center gap-2 cursor-pointer">
            <input
              type="checkbox"
              checked={scan.organizeLocal ?? true}
              onChange={(e) => handleToggleOrganize(e.target.checked)}
            />
            <span>
              Organize local files into <code>&lt;YYYY-MM-DD&gt;/</code> folders
            </span>
            <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              (Moves settled clips; copies today&apos;s live <code>.txt</code> safely so OBS stays uninterrupted)
            </span>
          </label>

          <div className="flex flex-wrap items-center gap-2 text-[11px]">
            <span className="px-2 py-0.5 rounded-full bg-amber-500/15 text-amber-400">
              Pending: {scan.pendingCount ?? 0}
            </span>
            {(scan.updatedCount ?? 0) > 0 && (
              <span className="px-2 py-0.5 rounded-full bg-sky-500/15 text-sky-400">
                Updated: {scan.updatedCount}
              </span>
            )}
            <span className="px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-400">
              Synced: {scan.syncedCount ?? 0}
            </span>
            {(scan.lockedCount ?? 0) > 0 && (
              <span className="px-2 py-0.5 rounded-full bg-rose-500/15 text-rose-400">
                Busy: {scan.lockedCount}
              </span>
            )}
          </div>
        </div>
      </div>

      {/* Notices & Errors */}
      {(error || scan.scanError) && (
        <div className="flex items-start gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-[11px] text-rose-300">
          <AlertTriangle size={14} className="shrink-0 mt-0.5" />
          <span>{error || scan.scanError}</span>
        </div>
      )}
      {notice && (
        <div className="flex items-start gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-[11px] text-emerald-300">
          <CheckCircle2 size={14} className="shrink-0 mt-0.5" />
          <span>{notice}</span>
        </div>
      )}
      {runningSyncTask?.detail && (
        <div
          className="flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-[11px]"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
        >
          <span className="truncate font-medium">{runningSyncTask.detail}</span>
          {runningSyncTask.progress >= 0 && (
            <span className="font-mono shrink-0">{runningSyncTask.progress}%</span>
          )}
        </div>
      )}

      {/* Filter + Session List + Optional Inline .txt Preview */}
      {scan.localDir && (
        <div className="flex flex-col lg:flex-row gap-4 flex-1 min-h-0">
          <div className="flex-1 flex flex-col gap-3 min-w-0">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-1">
                {(
                  [
                    ['all', 'All Files'],
                    ['unsynced', `Unsynced (${unsyncedTotal + (scan.lockedCount ?? 0)})`],
                    ['synced', `Synced (${scan.syncedCount ?? 0})`],
                  ] as const
                ).map(([k, lbl]) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setFilter(k)}
                    className="px-3 py-1 rounded-lg border font-medium text-[11px]"
                    style={{
                      background: filter === k ? 'var(--bg-card)' : 'transparent',
                      borderColor: filter === k ? 'var(--border-main)' : 'transparent',
                      color: filter === k ? 'var(--text-main)' : 'var(--text-muted)',
                    }}
                  >
                    {lbl}
                  </button>
                ))}
              </div>

              <div className="relative w-56">
                <Search
                  size={12}
                  className="absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none"
                  style={{ color: 'var(--text-muted)' }}
                />
                <input
                  type="text"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Search clips or dates..."
                  className="w-full pl-7 pr-2.5 py-1 rounded-lg border text-[11px] outline-none"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                />
              </div>
            </div>

            {filteredSessions.length === 0 ? (
              <div
                className="rounded-2xl border p-8 text-center text-xs"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                No matching OBS video clips (<code>.mkv</code>, <code>.mp4</code>) or time-range notes (<code>.txt</code>) found in <code>{scan.localDir}</code>.
              </div>
            ) : (
              <div className="space-y-3">
                {filteredSessions.map((grp) => (
                  <div
                    key={grp.sessionDate}
                    className="rounded-2xl border overflow-hidden"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <div
                      className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 border-b"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
                    >
                      <div className="flex items-center gap-2">
                        <Clock size={13} style={{ color: 'var(--accent)' }} />
                        <span className="font-semibold">{grp.sessionDate}</span>
                        {grp.sessionDate === scan.currentSessionDate && (
                          <span
                            className="text-[10px] px-1.5 py-0.5 rounded-full"
                            style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
                          >
                            Active Session
                          </span>
                        )}
                      </div>

                      <div className="flex items-center gap-2 text-[11px]">
                        <span style={{ color: 'var(--text-muted)' }}>
                          {grp.items.length} file(s) · {grp.syncedCount} synced
                        </span>
                        {grp.driveUrl && (
                          <button
                            type="button"
                            onClick={() => onOpenExternalUrl(grp.driveUrl!)}
                            className="flex items-center gap-1 px-2 py-0.5 rounded border hover:opacity-85"
                            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                          >
                            <ExternalLink size={10} /> Open Day Folder
                          </button>
                        )}
                      </div>
                    </div>

                    <div className="divide-y" style={{ borderColor: 'var(--border-main)' }}>
                      {grp.items.map((it) => {
                        const badge = STATUS_BADGE[it.status] ?? STATUS_BADGE.pending;
                        return (
                          <div
                            key={it.key}
                            className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2"
                            style={{ borderColor: 'var(--border-main)' }}
                          >
                            <div className="flex items-center gap-2.5 min-w-0">
                              {it.kind === 'notes' ? (
                                <FileText size={14} className="text-sky-400 shrink-0" />
                              ) : (
                                <Film size={14} style={{ color: 'var(--accent)' }} className="shrink-0" />
                              )}
                              <div className="min-w-0">
                                <div className="font-medium truncate">{it.fileName}</div>
                                <div className="text-[10px] truncate" style={{ color: 'var(--text-muted)' }}>
                                  {formatMB(it.sizeBytes)}
                                  {it.atRoot && scan.organizeLocal
                                    ? it.kind === 'notes' && it.sessionDate >= scan.currentSessionDate
                                      ? ` · stays at root + copies to ${it.sessionDate}/`
                                      : ` · will move into ${it.sessionDate}/`
                                    : ` · ${it.sessionDate}/`}
                                  {it.noteError ? ` · ${it.noteError}` : ''}
                                </div>
                              </div>
                            </div>

                            <div className="flex items-center gap-1.5 shrink-0">
                              <span className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${badge.cls}`}>
                                {badge.label}
                              </span>
                              {it.kind === 'notes' && (
                                <button
                                  type="button"
                                  onClick={() => handleOpenPreview(it)}
                                  className="px-2 py-0.5 rounded border text-[10px] hover:opacity-85"
                                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                                >
                                  Read Ranges
                                </button>
                              )}
                              <button
                                type="button"
                                onClick={() => onOpenPath(it.sourcePath)}
                                className="p-1 rounded border hover:opacity-85"
                                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                                title="Show file in Explorer"
                              >
                                <FolderOpen size={11} />
                              </button>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Inline Time-Range Text Preview Drawer */}
          {previewItem && (
            <div
              className="w-full lg:w-80 rounded-2xl border p-3.5 flex flex-col gap-2 shrink-0 self-start"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <div className="flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="font-semibold truncate">{previewItem.fileName}</div>
                  <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    {previewItem.sessionDate} · Time-Range Markers
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setPreviewItem(null)}
                  className="p-1 rounded hover:opacity-75"
                >
                  <X size={13} />
                </button>
              </div>
              <pre
                className="p-2.5 rounded-xl border text-[11px] whitespace-pre-wrap break-words max-h-96 overflow-y-auto font-mono"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {loadingPreview ? 'Reading time-range file...' : previewText || '(empty file)'}
              </pre>
            </div>
          )}
        </div>
      )}

      {/* Remote Drive Folder Browser Modal */}
      {drivePickerOpen && (
        <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
          <div
            className="w-full max-w-xl rounded-2xl border shadow-2xl overflow-hidden flex flex-col"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div
              className="flex items-center justify-between px-4 py-3 border-b"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-sm font-semibold">Select Google Drive Destination Folder</span>
              <button
                type="button"
                onClick={() => setDrivePickerOpen(false)}
                className="p-1 rounded hover:opacity-75"
              >
                <X size={15} />
              </button>
            </div>

            <div className="p-4 space-y-3 text-xs">
              {pipeline?.layout?.dumpId && (
                <button
                  type="button"
                  onClick={() =>
                    handleSelectDriveFolder(
                      pipeline.layout.dumpId,
                      `${pipeline.layout.rootName || 'ShortFlow'} / dump`
                    )
                  }
                  className="w-full flex items-center justify-between px-3 py-2 rounded-xl border hover:opacity-85"
                  style={{
                    background: 'var(--accent-soft)',
                    borderColor: 'var(--accent)',
                    color: 'var(--accent)',
                  }}
                >
                  <span className="font-semibold">
                    Quick Pick: {pipeline.layout.rootName || 'ShortFlow'} / dump/
                  </span>
                  <HardDrive size={13} />
                </button>
              )}

              {pickerErr && (
                <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2 text-[11px] text-rose-300">
                  {pickerErr}
                </div>
              )}

              <DriveFolderBrowser
                breadcrumbs={breadcrumbs}
                onBreadcrumbsChange={setBreadcrumbs}
                onBrowseFolders={onBrowseFolders}
                onCreateFolder={onCreateFolder}
                active={drivePickerOpen}
                onError={setPickerErr}
              />
            </div>

            <div
              className="flex items-center justify-between px-4 py-3 border-t text-xs"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-[11px] truncate" style={{ color: 'var(--text-muted)' }}>
                Target: {breadcrumbs.map((b) => b.name).join(' / ')}
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setDrivePickerOpen(false)}
                  className="px-3 py-1.5 rounded-lg border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  Cancel
                </button>
                <button
                  type="button"
                  onClick={() => {
                    const cur = breadcrumbs[breadcrumbs.length - 1];
                    const fullLabel = breadcrumbs.map((b) => b.name).join(' / ');
                    handleSelectDriveFolder(cur.id, fullLabel);
                  }}
                  className="px-3 py-1.5 rounded-lg text-white font-semibold hover:opacity-90"
                  style={{ background: 'var(--accent)' }}
                >
                  Use This Folder
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
