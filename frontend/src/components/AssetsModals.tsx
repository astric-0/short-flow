import React, { useEffect, useMemo, useState } from 'react';
import {
  Archive,
  Download,
  ExternalLink,
  FileCode2,
  FileText,
  FolderInput,
  FolderPlus,
  Image as ImageIcon,
  Music,
  RefreshCw,
  Type as TypeIcon,
  Upload,
  Video as VideoIcon,
  X,
} from 'lucide-react';
import { formatBytes } from './OBSModals';
import type { AssetItem, AssetPreviewData } from '../types';

function sanitizeCategoryInput(raw: string): { valid: boolean; normalized: string; err: string } {
  const cleaned = raw
    .trim()
    .replace(/\\+/g, '/')
    .replace(/\/+/g, '/')
    .replace(/^\/+|\/+$/g, '');
  if (!cleaned) {
    return { valid: false, normalized: '', err: 'Enter a folder or category path (e.g. SFX/Whooshes).' };
  }
  const parts = cleaned.split('/');
  for (const seg of parts) {
    const t = seg.trim();
    if (!t || t === '.' || t === '..') {
      return { valid: false, normalized: '', err: 'Invalid path segment (. or .. is not allowed).' };
    }
    if (/[<>:"|?*]/.test(t) || t.endsWith('.')) {
      return { valid: false, normalized: '', err: `Segment "${t}" contains invalid Windows folder characters.` };
    }
  }
  return { valid: true, normalized: parts.map((p) => p.trim()).join('/'), err: '' };
}

export function MoveCategoryModal({
  items,
  categories,
  busy,
  driveConnected,
  onClose,
  onConfirm,
}: {
  items: AssetItem[];
  categories: string[];
  busy: boolean;
  driveConnected: boolean;
  onClose: () => void;
  onConfirm: (targetRelDir: string, syncAfterMove: boolean) => Promise<void>;
}) {
  const [targetDir, setTargetDir] = useState('');
  const [syncAfterMove, setSyncAfterMove] = useState(driveConnected);
  const [submitErr, setSubmitErr] = useState('');

  const commonSourceDir = useMemo(() => {
    if (items.length === 0) return '';
    const first = (items[0].relDir || '').toLowerCase();
    return items.every((it) => (it.relDir || '').toLowerCase() === first) ? first : '';
  }, [items]);

  useEffect(() => {
    if (items.length === 0) return;
    setSubmitErr('');
    setSyncAfterMove(driveConnected);
    const firstOther = categories.find(
      (c) => c.toLowerCase() !== 'drafts' && c.toLowerCase() !== commonSourceDir
    );
    setTargetDir(firstOther || 'General');
  }, [items, categories, driveConnected, commonSourceDir]);

  if (items.length === 0) return null;

  const check = sanitizeCategoryInput(targetDir);
  const quickChoices = Array.from(
    new Set([...categories.filter((c) => c.toLowerCase() !== 'drafts'), 'drafts'])
  ).filter((c) => c.toLowerCase() !== commonSourceDir);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!check.valid || busy) return;
    setSubmitErr('');
    try {
      await onConfirm(check.normalized, syncAfterMove && driveConnected);
      onClose();
    } catch (err: any) {
      setSubmitErr(err?.message || String(err));
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <form
        onSubmit={submit}
        className="sf-modal-enter w-full max-w-lg rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center gap-2 font-semibold text-sm">
            <FolderInput size={15} style={{ color: 'var(--accent)' }} />
            <span>
              {items.length === 1 ? 'Move Asset to Category' : `Move ${items.length} Assets to Category`}
            </span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-3">
          <div
            className="rounded-xl border px-3 py-2 text-[11px] max-h-24 overflow-y-auto"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            {items.slice(0, 8).map((it) => (
              <div key={it.key} className="truncate">
                <span style={{ color: 'var(--text-muted)' }}>
                  {it.relDir ? `${it.relDir}/` : '(root)/'}
                </span>
                <span className="font-medium">{it.fileName}</span>
              </div>
            ))}
            {items.length > 8 && (
              <div className="text-[10px] mt-1" style={{ color: 'var(--text-muted)' }}>
                + {items.length - 8} more item(s)
              </div>
            )}
          </div>

          {quickChoices.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                Existing Folders &amp; Drafts
              </div>
              <div className="flex flex-wrap gap-1.5 max-h-32 overflow-y-auto">
                {quickChoices.map((cat) => {
                  const selected = check.normalized.toLowerCase() === cat.toLowerCase();
                  return (
                    <button
                      key={cat}
                      type="button"
                      onClick={() => {
                        setTargetDir(cat);
                        setSubmitErr('');
                      }}
                      className="px-2.5 py-1 rounded-full border text-[11px] transition-colors"
                      style={{
                        background: selected ? 'var(--accent-soft)' : 'var(--bg-app)',
                        borderColor: selected ? 'var(--accent)' : 'var(--border-main)',
                        color: selected ? 'var(--accent)' : 'var(--text-main)',
                      }}
                    >
                      {cat}
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          <div className="space-y-1">
            <label className="font-medium block">Destination Category Path (supports nested slashes)</label>
            <input
              type="text"
              autoFocus
              value={targetDir}
              onChange={(e) => {
                setTargetDir(e.target.value);
                setSubmitErr('');
              }}
              placeholder="e.g. SFX/Transitions/Whooshes"
              className="w-full px-3 py-2 rounded-lg border outline-none text-xs"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
            {!check.valid && targetDir.trim() !== '' && (
              <p className="text-[11px] text-rose-400">{check.err}</p>
            )}
            {submitErr && <p className="text-[11px] text-rose-400">{submitErr}</p>}
          </div>

          <label className="flex items-center gap-2 cursor-pointer text-[11px]">
            <input
              type="checkbox"
              disabled={!driveConnected}
              checked={syncAfterMove && driveConnected}
              onChange={(e) => setSyncAfterMove(e.target.checked)}
            />
            <span>
              Also sync both Local &amp; Google Drive immediately after moving
            </span>
          </label>
        </div>

        <div
          className="flex items-center justify-end gap-2 px-4 py-3 border-t"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={!check.valid || busy}
            className="px-3.5 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
            style={{ background: 'var(--accent)' }}
          >
            {busy ? 'Moving...' : `Move to "${check.normalized || '...'}"`}
          </button>
        </div>
      </form>
    </div>
  );
}

export function NewCategoryModal({
  open,
  busy,
  onClose,
  onConfirm,
}: {
  open: boolean;
  busy: boolean;
  onClose: () => void;
  onConfirm: (relPath: string) => Promise<void>;
}) {
  const [pathInput, setPathInput] = useState('');
  const [submitErr, setSubmitErr] = useState('');

  useEffect(() => {
    if (open) {
      setPathInput('');
      setSubmitErr('');
    }
  }, [open]);

  if (!open) return null;
  const check = sanitizeCategoryInput(pathInput);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!check.valid || busy) return;
    setSubmitErr('');
    try {
      await onConfirm(check.normalized);
      onClose();
    } catch (err: any) {
      setSubmitErr(err?.message || String(err));
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <form
        onSubmit={submit}
        className="sf-modal-enter w-full max-w-md rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center gap-2 font-semibold text-sm">
            <FolderPlus size={15} style={{ color: 'var(--accent)' }} />
            <span>Create Nested Category Folder</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-3">
          <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            Creates the folder cleanly in your Local Assets directory (and on Google Drive if connected).
            Use slashes for nested subcategories.
          </p>
          <div className="space-y-1">
            <label className="font-medium block">Category Path</label>
            <input
              type="text"
              autoFocus
              value={pathInput}
              onChange={(e) => {
                setPathInput(e.target.value);
                setSubmitErr('');
              }}
              placeholder="e.g. Avatars/Happy or SFX/Transitions/Risers"
              className="w-full px-3 py-2 rounded-lg border outline-none text-xs"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
            {!check.valid && pathInput.trim() !== '' && (
              <p className="text-[11px] text-rose-400">{check.err}</p>
            )}
            {submitErr && <p className="text-[11px] text-rose-400">{submitErr}</p>}
          </div>
        </div>

        <div
          className="flex items-center justify-end gap-2 px-4 py-3 border-t"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={!check.valid || busy}
            className="px-3.5 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
            style={{ background: 'var(--accent)' }}
          >
            {busy ? 'Creating...' : 'Create Category'}
          </button>
        </div>
      </form>
    </div>
  );
}

export function AssetPreviewDrawer({
  item,
  preview,
  loading,
  error,
  busy,
  onClose,
  onOpenLocal,
  onOpenDrive,
  onCategorize,
  onPull,
  onPush,
}: {
  item: AssetItem | null;
  preview: AssetPreviewData | null;
  loading: boolean;
  error: string;
  busy: boolean;
  onClose: () => void;
  onOpenLocal: (p: string) => void;
  onOpenDrive: (url: string) => void;
  onCategorize?: (it: AssetItem) => void;
  onPull?: (it: AssetItem) => void;
  onPush?: (it: AssetItem) => void;
}) {
  const [fontSample, setFontSample] = useState('The quick brown fox jumps over the lazy dog 0123456789');

  const fontFamilyName = useMemo(() => {
    if (!preview || preview.previewKind !== 'font') return '';
    const slug = (preview.key || preview.fileName).replace(/[^a-zA-Z0-9]/g, '_');
    return `sf_font_${slug}`;
  }, [preview]);

  useEffect(() => {
    if (!preview || preview.previewKind !== 'font' || !preview.url || !fontFamilyName) return;
    const styleEl = document.createElement('style');
    styleEl.textContent = `@font-face { font-family: '${fontFamilyName}'; src: url('${preview.url}'); font-display: swap; }`;
    document.head.appendChild(styleEl);
    return () => {
      if (styleEl.parentNode) styleEl.parentNode.removeChild(styleEl);
    };
  }, [preview, fontFamilyName]);

  if (!item) return null;

  const kind = preview?.previewKind || item.previewKind;
  const localPath = preview?.localPath || (item.localExists ? item.localPath : '') || '';
  const driveUrl = preview?.driveUrl || item.driveUrl || '';

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex justify-end">
      <div
        className="sf-drawer-enter w-full max-w-2xl h-full border-l shadow-2xl flex flex-col text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        {/* Header */}
        <div
          className="flex items-center justify-between gap-3 px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="min-w-0">
            <div className="flex items-center gap-2 font-semibold text-sm truncate">
              {kind === 'image' && <ImageIcon size={15} className="text-pink-400 shrink-0" />}
              {kind === 'video' && <VideoIcon size={15} className="text-indigo-400 shrink-0" />}
              {kind === 'audio' && <Music size={15} className="text-emerald-400 shrink-0" />}
              {kind === 'font' && <TypeIcon size={15} className="text-amber-300 shrink-0" />}
              {kind === 'text' && <FileCode2 size={15} className="text-sky-300 shrink-0" />}
              {kind === 'zip' && <Archive size={15} className="text-orange-300 shrink-0" />}
              {(kind === 'pdf' || kind === 'binary' || kind === 'google_doc') && (
                <FileText size={15} className="shrink-0" style={{ color: 'var(--accent)' }} />
              )}
              <span className="truncate">{item.fileName}</span>
            </div>
            <div className="text-[11px] flex flex-wrap items-center gap-2 mt-0.5" style={{ color: 'var(--text-muted)' }}>
              <span>{item.relDir ? item.relDir : '(Assets root)'}</span>
              <span>·</span>
              <span>{preview?.mimeType || item.mimeType}</span>
              {item.sizeBytes > 0 && (
                <>
                  <span>·</span>
                  <span>{formatBytes(item.sizeBytes)}</span>
                </>
              )}
            </div>
          </div>

          <button type="button" onClick={onClose} className="p-1.5 rounded-lg hover:opacity-75">
            <X size={16} />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-4">
          {loading && (
            <div className="h-64 flex flex-col items-center justify-center gap-2" style={{ color: 'var(--text-muted)' }}>
              <RefreshCw size={20} className="animate-spin" />
              <span>Preparing asset preview...</span>
            </div>
          )}

          {!loading && error && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-rose-300">
              {error}
            </div>
          )}

          {!loading && !error && preview && (
            <>
              {preview.previewKind === 'image' && preview.url && (
                <div
                  className="rounded-xl border p-3 flex items-center justify-center min-h-[260px]"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <img
                    src={preview.url}
                    alt={preview.fileName}
                    className="max-h-[440px] max-w-full rounded-lg object-contain"
                  />
                </div>
              )}

              {preview.previewKind === 'video' && preview.url && (
                <video
                  src={preview.url}
                  controls
                  className="w-full max-h-[440px] rounded-xl bg-black border"
                  style={{ borderColor: 'var(--border-main)' }}
                />
              )}

              {preview.previewKind === 'audio' && preview.url && (
                <div
                  className="rounded-xl border p-5 space-y-3"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <div className="flex items-center gap-2 font-medium text-xs">
                    <Music size={16} className="text-emerald-400" />
                    <span>{preview.fileName}</span>
                  </div>
                  <audio src={preview.url} controls className="w-full" />
                </div>
              )}

              {preview.previewKind === 'font' && preview.url && (
                <div
                  className="rounded-xl border p-4 space-y-4"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <div>
                    <label className="text-[11px] block mb-1" style={{ color: 'var(--text-muted)' }}>
                      Live Font Tester
                    </label>
                    <input
                      type="text"
                      value={fontSample}
                      onChange={(e) => setFontSample(e.target.value)}
                      className="w-full px-3 py-1.5 rounded-lg border outline-none text-xs"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    />
                  </div>
                  <div className="space-y-3" style={{ fontFamily: `'${fontFamilyName}', sans-serif` }}>
                    <div className="text-3xl leading-snug break-words">{fontSample}</div>
                    <div className="text-xl leading-snug break-words">{fontSample}</div>
                    <div className="text-sm leading-snug break-words" style={{ color: 'var(--text-muted)' }}>
                      ABCDEFGHIJKLMNOPQRSTUVWXYZ · abcdefghijklmnopqrstuvwxyz · 0123456789 !@#$%^&amp;*()
                    </div>
                  </div>
                </div>
              )}

              {preview.previewKind === 'text' && (
                <pre
                  className="p-3 rounded-xl border text-[11px] font-mono whitespace-pre-wrap break-words max-h-[460px] overflow-y-auto"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  {preview.text || '(empty file)'}
                </pre>
              )}

              {preview.previewKind === 'pdf' && preview.url && (
                <iframe
                  src={preview.url}
                  title={preview.fileName}
                  className="w-full h-[480px] rounded-xl border bg-white"
                  style={{ borderColor: 'var(--border-main)' }}
                />
              )}

              {preview.previewKind === 'zip' && (
                <div
                  className="rounded-xl border p-3 space-y-2"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <div className="font-semibold">
                    Archive Contents ({preview.zipEntries?.length ?? 0} entries shown)
                  </div>
                  <div className="max-h-96 overflow-y-auto space-y-1 font-mono text-[11px]">
                    {(preview.zipEntries ?? []).map((entry, idx) => (
                      <div key={`${entry}-${idx}`} className="truncate">
                        {entry}
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {(preview.previewKind === 'binary' || preview.previewKind === 'google_doc') && (
                <div
                  className="rounded-xl border p-5 text-center space-y-3"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <FileText size={28} className="mx-auto opacity-75" style={{ color: 'var(--accent)' }} />
                  <div className="font-semibold text-sm">
                    {preview.previewKind === 'google_doc'
                      ? 'Google Workspace Document'
                      : 'External App / Binary Asset'}
                  </div>
                  <p className="text-[11px] max-w-md mx-auto" style={{ color: 'var(--text-muted)' }}>
                    {preview.previewKind === 'google_doc'
                      ? 'Native Google Docs/Sheets/Slides live only in Google Drive. Open in your browser to view or edit.'
                      : 'Project files like .psd, .aep, .prproj, or executables cannot be rendered natively in WebView. Open in their default app or inspect on Drive.'}
                  </p>
                </div>
              )}
            </>
          )}
        </div>

        {/* Footer Actions */}
        <div
          className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 border-t"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex flex-wrap items-center gap-2">
            {localPath && (
              <button
                type="button"
                onClick={() => onOpenLocal(localPath)}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border hover:opacity-85"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <ExternalLink size={12} /> Open in Default App
              </button>
            )}
            {driveUrl && (
              <button
                type="button"
                onClick={() => onOpenDrive(driveUrl)}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-sky-300 hover:opacity-85"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <ExternalLink size={12} /> Open in Drive
              </button>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {item.canCategorize && onCategorize && (
              <button
                type="button"
                disabled={busy}
                onClick={() => onCategorize(item)}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border hover:opacity-85"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <FolderInput size={12} /> Move to Category
              </button>
            )}
            {item.canDownload && onPull && (
              <button
                type="button"
                disabled={busy}
                onClick={() => onPull(item)}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-sky-600/20 text-sky-300 border border-sky-500/40 hover:opacity-90"
              >
                <Download size={12} /> Pull from Drive
              </button>
            )}
            {item.canUpload && onPush && (
              <button
                type="button"
                disabled={busy}
                onClick={() => onPush(item)}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-white font-semibold hover:opacity-90"
                style={{ background: 'var(--accent)' }}
              >
                <Upload size={12} /> Push to Drive
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
