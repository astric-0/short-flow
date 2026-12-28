import { useEffect, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import { DriveFolderBrowser, type DriveBreadcrumb } from './DriveFolderBrowser';
import type { DriveItem, LocalFileInfo, PipelineSnapshot } from '../types';

interface UploadModalProps {
  open: boolean;
  pipeline: PipelineSnapshot;
  defaultEditor: string;
  initialFiles?: LocalFileInfo[];
  initialTarget?: PipelineTarget;
  onClose: () => void;
  onPickFiles: () => Promise<LocalFileInfo[]>;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateFolder: (parentId: string, name: string) => Promise<DriveItem>;
  onUploadToFolder: (
    parentFolderId: string,
    folderLabel: string,
    localPaths: string[],
    syncAfter: boolean
  ) => Promise<DriveItem[]>;
  onUploadNewShort: (editor: string, slug: string, localPath: string) => Promise<void>;
  onUploadNextVersion: (shortId: string, localPath: string) => Promise<void>;
}

type DestMode = 'pipeline' | 'browse';
type PipelineTarget = 'dump' | 'new_short' | 'next_version' | 'to_be_uploaded' | 'uploaded';

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 MB';
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function UploadModal({
  open,
  pipeline,
  defaultEditor,
  initialFiles,
  initialTarget,
  onClose,
  onPickFiles,
  onBrowseFolders,
  onCreateFolder,
  onUploadToFolder,
  onUploadNewShort,
  onUploadNextVersion,
}: UploadModalProps) {
  const [files, setFiles] = useState<LocalFileInfo[]>([]);
  const [mode, setMode] = useState<DestMode>('pipeline');
  const [pipeTarget, setPipeTarget] = useState<PipelineTarget>('dump');
  const [newSlug, setNewSlug] = useState('');
  const [selectedEditor, setSelectedEditor] = useState(defaultEditor || 'editor-1');
  const [selectedShortId, setSelectedShortId] = useState('');

  const [breadcrumbs, setBreadcrumbs] = useState<DriveBreadcrumb[]>([
    { id: 'root', name: 'My Drive' },
  ]);

  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const drafts = pipeline?.drafts ?? [];
  const editors = Object.keys(pipeline?.layout?.editorIds ?? {});
  const editorOptions = editors.length > 0 ? editors : [defaultEditor || 'editor-1'];

  useEffect(() => {
    if (!open) return;
    setError('');
    setNotice('');
    setFiles(initialFiles && initialFiles.length > 0 ? initialFiles : []);
    setPipeTarget(initialTarget || 'dump');
    if (!selectedShortId && drafts.length > 0) {
      setSelectedShortId(drafts[0].shortId);
    }
    if (!selectedEditor && editorOptions.length > 0) {
      setSelectedEditor(editorOptions[0]);
    }
  }, [open, initialFiles, initialTarget]);

  if (!open) return null;

  const handleChooseFiles = async () => {
    setError('');
    setNotice('');
    try {
      const picked = await onPickFiles();
      if (!picked || picked.length === 0) return;
      setFiles((prev) => {
        const seen = new Set(prev.map((f) => f.path));
        const next = [...prev];
        for (const p of picked) {
          if (!seen.has(p.path)) next.push(p);
        }
        return next;
      });
      if (!newSlug && picked[0]?.name) {
        setNewSlug(picked[0].name.replace(/\.[^.]+$/, ''));
      }
    } catch (err: any) {
      setError(err?.message || String(err));
    }
  };

  const handleStartUpload = async () => {
    if (files.length === 0) {
      setError('Pick at least one local file to upload.');
      return;
    }
    setError('');
    setNotice('');
    setUploading(true);
    try {
      const paths = files.map((f) => f.path);
      if (mode === 'browse') {
        const cur = breadcrumbs[breadcrumbs.length - 1];
        const uploaded = await onUploadToFolder(cur.id, cur.name, paths, false);
        setNotice(`Uploaded ${uploaded.length} file(s) to "${cur.name}".`);
        setFiles([]);
        return;
      }

      const layout = pipeline.layout;
      switch (pipeTarget) {
        case 'dump': {
          if (!layout.dumpId) throw new Error('Sync Google Drive once before uploading to dump/.');
          const uploaded = await onUploadToFolder(layout.dumpId, 'dump', paths, false);
          setNotice(`Uploaded ${uploaded.length} file(s) to dump/.`);
          setFiles([]);
          break;
        }
        case 'to_be_uploaded': {
          if (!layout.toBeUploadedId) throw new Error('Sync Google Drive first.');
          const uploaded = await onUploadToFolder(layout.toBeUploadedId, 'ToBeUploaded', paths, true);
          setNotice(`Uploaded ${uploaded.length} file(s) to ToBeUploaded/.`);
          setFiles([]);
          break;
        }
        case 'uploaded': {
          if (!layout.uploadedId) throw new Error('Sync Google Drive first.');
          const uploaded = await onUploadToFolder(layout.uploadedId, 'Uploaded', paths, true);
          setNotice(`Uploaded ${uploaded.length} file(s) to Uploaded/.`);
          setFiles([]);
          break;
        }
        case 'new_short': {
          if (paths.length > 1) {
            throw new Error('Select a single video file when creating a new Short bundle (v1).');
          }
          await onUploadNewShort(selectedEditor, newSlug, paths[0]);
          setNotice(`Uploaded new Short draft (${selectedEditor}) and cached locally.`);
          setFiles([]);
          setNewSlug('');
          break;
        }
        case 'next_version': {
          if (paths.length > 1) {
            throw new Error('Select a single video file when uploading the next cut version.');
          }
          if (!selectedShortId) throw new Error('Select an active draft.');
          await onUploadNextVersion(selectedShortId, paths[0]);
          setNotice(`Uploaded next version to "${selectedShortId}".`);
          setFiles([]);
          break;
        }
      }
    } catch (err: any) {
      setError(err?.message || String(err));
    } finally {
      setUploading(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <div
        className="sf-modal-enter w-full max-w-2xl max-h-[88vh] rounded-2xl border shadow-2xl flex flex-col overflow-hidden"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center gap-2">
            <Upload size={15} style={{ color: 'var(--accent)' }} />
            <span className="text-sm font-semibold">Upload Files to Google Drive</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 overflow-y-auto space-y-4 text-xs">
          {error && (
            <div className="flex items-start gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-rose-300">
              <AlertTriangle size={14} className="shrink-0 mt-0.5" />
              <span>{error}</span>
            </div>
          )}

          {notice && (
            <div className="flex items-start gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-2.5 text-emerald-300">
              <CheckCircle2 size={14} className="shrink-0 mt-0.5" />
              <span>{notice}</span>
            </div>
          )}

          {/* File Selection */}
          <div
            className="rounded-xl border p-3 space-y-2.5"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center justify-between">
              <span className="font-semibold">1. Local Files ({files.length})</span>
              <button
                type="button"
                disabled={uploading}
                onClick={handleChooseFiles}
                className="px-3 py-1.5 rounded-lg text-white font-medium hover:opacity-90 disabled:opacity-50"
                style={{ background: 'var(--accent)' }}
              >
                Choose Files...
              </button>
            </div>

            {files.length === 0 ? (
              <div className="text-[11px] py-3 text-center" style={{ color: 'var(--text-muted)' }}>
                Pick videos, audio, or raw assets from your PC. Live progress streams in the title bar.
              </div>
            ) : (
              <div className="space-y-1.5 max-h-32 overflow-y-auto">
                {files.map((f) => (
                  <div
                    key={f.path}
                    className="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg border"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <div className="min-w-0">
                      <div className="font-medium truncate">{f.name}</div>
                      <div className="text-[10px] truncate" style={{ color: 'var(--text-muted)' }}>
                        {formatBytes(f.sizeBytes)} · {f.path}
                      </div>
                    </div>
                    <button
                      type="button"
                      disabled={uploading}
                      onClick={() => setFiles((prev) => prev.filter((item) => item.path !== f.path))}
                      className="p-1 opacity-65 hover:opacity-100 shrink-0"
                    >
                      <Trash2 size={12} />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Destination Tabs */}
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <span className="font-semibold">2. Destination Folder</span>
              <div className="flex items-center gap-1 text-[11px]">
                <button
                  type="button"
                  onClick={() => setMode('pipeline')}
                  className="px-2.5 py-1 rounded-lg border font-medium"
                  style={{
                    background: mode === 'pipeline' ? 'var(--accent-soft)' : 'var(--bg-app)',
                    borderColor: mode === 'pipeline' ? 'var(--accent)' : 'var(--border-main)',
                  }}
                >
                  ShortFlow Targets
                </button>
                <button
                  type="button"
                  onClick={() => setMode('browse')}
                  className="px-2.5 py-1 rounded-lg border font-medium"
                  style={{
                    background: mode === 'browse' ? 'var(--accent-soft)' : 'var(--bg-app)',
                    borderColor: mode === 'browse' ? 'var(--accent)' : 'var(--border-main)',
                  }}
                >
                  Any Drive Folder
                </button>
              </div>
            </div>

            {mode === 'pipeline' ? (
              <div
                className="rounded-xl border p-3 space-y-3"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <select
                  value={pipeTarget}
                  onChange={(e) => setPipeTarget(e.target.value as PipelineTarget)}
                  className="w-full px-2.5 py-2 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <option value="dump">dump/ — Raw clips &amp; footage drop</option>
                  <option value="new_short">drafts/&lt;editor&gt;/ — Create New Short (v1)</option>
                  {drafts.length > 0 && (
                    <option value="next_version">drafts/&lt;editor&gt;/&lt;short&gt;/ — Upload Next Version (vN+1)</option>
                  )}
                  <option value="to_be_uploaded">ToBeUploaded/ — Promoted queue folder</option>
                  <option value="uploaded">Uploaded/ — Archive folder</option>
                </select>

                {pipeTarget === 'new_short' && (
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                    <div>
                      <label className="block text-[11px] mb-1" style={{ color: 'var(--text-muted)' }}>
                        Editor Lane
                      </label>
                      <select
                        value={selectedEditor}
                        onChange={(e) => setSelectedEditor(e.target.value)}
                        className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      >
                        {editorOptions.map((ed) => (
                          <option key={ed} value={ed}>
                            {ed}
                          </option>
                        ))}
                      </select>
                    </div>
                    <div>
                      <label className="block text-[11px] mb-1" style={{ color: 'var(--text-muted)' }}>
                        Short Slug
                      </label>
                      <input
                        type="text"
                        value={newSlug}
                        onChange={(e) => setNewSlug(e.target.value)}
                        placeholder="morning-routine-hook"
                        className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      />
                    </div>
                  </div>
                )}

                {pipeTarget === 'next_version' && drafts.length > 0 && (
                  <div>
                    <label className="block text-[11px] mb-1" style={{ color: 'var(--text-muted)' }}>
                      Target Short
                    </label>
                    <select
                      value={selectedShortId}
                      onChange={(e) => setSelectedShortId(e.target.value)}
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      {drafts.map((d) => (
                        <option key={d.shortId} value={d.shortId}>
                          {d.shortId} ({d.editor} · will upload v{d.latestVersion + 1})
                        </option>
                      ))}
                    </select>
                  </div>
                )}
              </div>
            ) : (
              <DriveFolderBrowser
                breadcrumbs={breadcrumbs}
                onBreadcrumbsChange={setBreadcrumbs}
                onBrowseFolders={onBrowseFolders}
                onCreateFolder={onCreateFolder}
                active={open && mode === 'browse'}
                onError={setError}
                emptyHint={`No subfolders here — files will upload straight into "${breadcrumbs[breadcrumbs.length - 1]?.name || 'My Drive'}".`}
              />
            )}
          </div>
        </div>

        <div
          className="flex items-center justify-between px-4 py-3 border-t text-xs"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            {mode === 'browse'
              ? `Target: ${breadcrumbs.map((b) => b.name).join(' / ')}`
              : `Target: ShortFlow (${pipeTarget})`}
          </span>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="px-3 py-1.5 rounded-lg border hover:opacity-85"
              style={{ borderColor: 'var(--border-main)' }}
            >
              Close
            </button>
            <button
              type="button"
              disabled={uploading || files.length === 0}
              onClick={handleStartUpload}
              className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-white font-medium hover:opacity-90 disabled:opacity-45"
              style={{ background: 'var(--accent)' }}
            >
              <Upload size={13} /> {uploading ? 'Uploading...' : 'Start Upload'}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
