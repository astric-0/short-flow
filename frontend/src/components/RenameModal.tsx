import React, { useEffect, useState } from 'react';
import { AlertTriangle, Pencil, Save, X } from 'lucide-react';
import type { ShortState, VersionInfo } from '../types';

interface RenameModalProps {
  open: boolean;
  stageKey: 'drafts' | 'to_be_uploaded' | 'uploaded';
  item?: ShortState;
  activeVersion?: VersionInfo;
  onClose: () => void;
  onSave: (opts: {
    stageKey: string;
    oldShortId: string;
    displayName: string;
    newSlug: string;
    version?: number;
    newFileName?: string;
  }) => Promise<void>;
}

export function RenameModal({
  open,
  stageKey,
  item,
  activeVersion,
  onClose,
  onSave,
}: RenameModalProps) {
  const [displayName, setDisplayName] = useState('');
  const [slug, setSlug] = useState('');
  const [fileName, setFileName] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open || !item) return;
    setDisplayName(item.displayName || '');
    setSlug(item.shortId || '');
    setFileName(activeVersion?.fileName || '');
    setError('');
  }, [open, item, activeVersion]);

  if (!open || !item) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSaving(true);
    try {
      await onSave({
        stageKey,
        oldShortId: item.shortId,
        displayName,
        newSlug: slug,
        version: activeVersion?.version,
        newFileName: fileName,
      });
      onClose();
    } catch (err: any) {
      setError(err?.message || String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={() => !saving && onClose()}
    >
      <form
        onSubmit={handleSubmit}
        onClick={(e) => e.stopPropagation()}
        className="sf-modal-enter w-full max-w-md rounded-2xl border shadow-2xl overflow-hidden"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center gap-2">
            <Pencil size={14} style={{ color: 'var(--accent)' }} />
            <span className="text-sm font-semibold">Rename Short &amp; File</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-3 text-xs">
          {error && (
            <div className="flex items-start gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-rose-300">
              <AlertTriangle size={14} className="shrink-0 mt-0.5" />
              <span>{error}</span>
            </div>
          )}

          <div>
            <label className="block font-medium mb-1">
              Friendly Display Title (shown in UI &amp; search)
            </label>
            <input
              type="text"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              placeholder="e.g. Gym Protein Myth — Hook A"
              className="w-full px-3 py-2 rounded-lg border outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          <div>
            <label className="block font-medium mb-1">
              Drive Folder Slug (updates Drive folder &amp; local cache)
            </label>
            <input
              type="text"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
              placeholder="gym-protein-myth"
              className="w-full px-3 py-2 rounded-lg border font-mono outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          {activeVersion && (
            <div>
              <label className="block font-medium mb-1">
                Active Cut Filename (v{activeVersion.version} — preserves version in state.json)
              </label>
              <input
                type="text"
                value={fileName}
                onChange={(e) => setFileName(e.target.value)}
                className="w-full px-3 py-2 rounded-lg border font-mono outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>
          )}
        </div>

        <div
          className="flex items-center justify-end gap-2 px-4 py-3 border-t text-xs"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <button
            type="button"
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={saving}
            className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-white font-medium hover:opacity-90 disabled:opacity-50"
            style={{ background: 'var(--accent)' }}
          >
            <Save size={13} /> {saving ? 'Saving...' : 'Save Changes'}
          </button>
        </div>
      </form>
    </div>
  );
}
