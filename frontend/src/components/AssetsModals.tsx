import React, { useEffect, useMemo, useState } from 'react';
import {
  FolderInput,
  FolderPlus,
  X,
} from 'lucide-react';
import { FilePreviewDrawer } from './FilePreviewDrawer';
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
  return (
    <FilePreviewDrawer
      item={
        item
          ? {
              key: item.key,
              fileName: item.fileName,
              previewKind: item.previewKind,
              mimeType: item.mimeType,
              subtitle: item.relDir ? item.relDir : '(Assets root)',
              sizeBytes: item.sizeBytes,
              localExists: item.localExists,
              localPath: item.localPath,
              driveUrl: item.driveUrl,
              canDownload: item.canDownload,
              canUpload: item.canUpload,
              canCategorize: item.canCategorize,
            }
          : null
      }
      preview={preview}
      loading={loading}
      error={error}
      busy={busy}
      onClose={onClose}
      onOpenLocal={onOpenLocal}
      onOpenDrive={onOpenDrive}
      onCategorize={item && onCategorize ? () => onCategorize(item) : undefined}
      onPull={item && onPull ? () => onPull(item) : undefined}
      onPush={item && onPush ? () => onPush(item) : undefined}
    />
  );
}
