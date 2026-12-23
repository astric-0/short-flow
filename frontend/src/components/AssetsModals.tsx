import React, { useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Circle,
  CopyCheck,
  FolderInput,
  FolderPlus,
  Image as ImageIcon,
  Loader2,
  Sparkles,
  Square,
  X,
} from 'lucide-react';
import { api, onWailsEvent } from '../api';
import { FilePreviewDrawer } from './FilePreviewDrawer';
import type {
  AssetItem,
  AssetPreviewData,
  OrganizeApplyItem,
  OrganizeDraftPlan,
  OrganizeDraftProposal,
  OrganizeProgress,
} from '../types';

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
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={() => !busy && onClose()}
    >
      <form
        onSubmit={submit}
        onClick={(e) => e.stopPropagation()}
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
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={() => !busy && onClose()}
    >
      <form
        onSubmit={submit}
        onClick={(e) => e.stopPropagation()}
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

export function OrganizeDraftsModal({
  open,
  draftsCount,
  categories,
  driveConnected,
  onClose,
  onAnalyze,
  onApply,
}: {
  open: boolean;
  draftsCount: number;
  categories: string[];
  driveConnected: boolean;
  onClose: () => void;
  onAnalyze: (userHint: string) => Promise<OrganizeDraftPlan>;
  onApply: (items: OrganizeApplyItem[], syncAfterMove: boolean) => Promise<void>;
}) {
  const [hint, setHint] = useState('');
  const [analyzing, setAnalyzing] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [applying, setApplying] = useState(false);
  const [plan, setPlan] = useState<OrganizeDraftPlan | null>(null);
  const [rows, setRows] = useState<OrganizeDraftProposal[]>([]);
  const [progress, setProgress] = useState<OrganizeProgress | null>(null);
  const [elapsedTicker, setElapsedTicker] = useState(0);
  const [syncAfterMove, setSyncAfterMove] = useState(driveConnected);
  const [errMsg, setErrMsg] = useState('');

  const catLowerSet = useMemo(() => {
    const s = new Set<string>();
    for (const c of [...(plan?.existingCategories ?? []), ...categories]) {
      const t = c.trim().toLowerCase();
      if (t) s.add(t);
    }
    return s;
  }, [plan?.existingCategories, categories]);

  useEffect(() => {
    if (!open) return;
    const unsub = onWailsEvent<OrganizeProgress>('shortflow:assets-organizer-progress', (p) => {
      if (p) setProgress(p);
    });
    return () => {
      if (typeof unsub === 'function') unsub();
    };
  }, [open]);

  useEffect(() => {
    if (!analyzing) {
      setElapsedTicker(0);
      return;
    }
    const id = window.setInterval(() => setElapsedTicker((n) => n + 1), 1000);
    return () => window.clearInterval(id);
  }, [analyzing]);

  const handleCancelAnalyze = async () => {
    setCancelling(true);
    try {
      await api.cancelAssetDraftAnalysis();
      if (progress?.taskId) {
        await api.cancelTask(progress.taskId);
      }
    } catch {
      // ignore cancel errors
    } finally {
      setCancelling(false);
    }
  };

  const runAnalyze = async (customHint = hint) => {
    setAnalyzing(true);
    setCancelling(false);
    setPlan(null);
    setRows([]);
    setProgress({
      stage: 'scanning',
      message: 'Starting Draft & Drive inspection...',
      doneCount: 0,
      totalCount: draftsCount,
      elapsedSec: 0,
      items: [],
    });
    setErrMsg('');
    try {
      const res = await onAnalyze(customHint);
      setPlan(res);
      setRows(res.proposals ?? []);
    } catch (err: any) {
      const msg = err?.message || String(err);
      if (msg.toLowerCase().includes('canceled') || msg.toLowerCase().includes('cancelled')) {
        setErrMsg('Inspection cancelled — no files were moved or modified.');
      } else {
        setErrMsg(msg);
      }
    } finally {
      setAnalyzing(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    setPlan(null);
    setRows([]);
    setProgress(null);
    setErrMsg('');
    setSyncAfterMove(driveConnected);
    if (draftsCount > 0) {
      runAnalyze('');
    }
  }, [open]);

  if (!open) return null;

  const activeCount = rows.filter((r) => r.action === 'move' || r.action === 'trash_duplicate').length;
  const newFoldersCount = new Set(
    rows
      .filter((r) => r.action === 'move')
      .map((r) => sanitizeCategoryInput(r.targetCategory).normalized)
      .filter((c) => c && !catLowerSet.has(c.toLowerCase()))
  ).size;

  const handleConfirm = async () => {
    if (applying || activeCount === 0) return;
    for (const r of rows) {
      if (r.action === 'move') {
        const check = sanitizeCategoryInput(r.targetCategory);
        if (!check.valid || check.normalized.toLowerCase().startsWith('drafts')) {
          setErrMsg(`Invalid target category "${r.targetCategory}" for ${r.fileName}`);
          return;
        }
      }
    }
    setApplying(true);
    setErrMsg('');
    try {
      await onApply(
        rows.map((r) => ({
          itemKey: r.itemKey,
          action: r.action,
          targetCategory: sanitizeCategoryInput(r.targetCategory).normalized || r.targetCategory,
          newFileName: r.newFileName.trim() || r.fileName,
        })),
        syncAfterMove && driveConnected
      );
      onClose();
    } catch (err: any) {
      setErrMsg(err?.message || String(err));
    } finally {
      setApplying(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 bg-black/70 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={() => {
        if (!analyzing && !applying) onClose();
      }}
    >
      <div
        className="sf-modal-enter w-full max-w-4xl max-h-[88vh] flex flex-col rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div
          className="px-4 py-3 border-b flex items-center justify-between gap-2 shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          <div className="flex items-center gap-2">
            <Sparkles size={15} style={{ color: 'var(--accent)' }} />
            <div>
              <div className="font-semibold text-sm">Organize Drafts (AI)</div>
              <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                Visual classification · SHA-256 duplicate check · creates missing folders across Local &amp; Drive
              </div>
            </div>
          </div>
          <button
            type="button"
            disabled={applying}
            onClick={() => {
              if (analyzing) {
                handleCancelAnalyze();
              } else {
                onClose();
              }
            }}
            className="p-1 rounded-lg hover:bg-white/10 cursor-pointer disabled:opacity-40"
            title={analyzing ? 'Cancel inspection' : 'Close'}
          >
            <X size={15} />
          </button>
        </div>

        {/* Hint & Re-Analyze Bar */}
        <div
          className="px-4 py-2.5 border-b flex flex-wrap items-center gap-2 shrink-0"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <input
            type="text"
            disabled={analyzing || applying}
            value={hint}
            onChange={(e) => setHint(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !analyzing && !applying) runAnalyze();
            }}
            placeholder="Optional AI rule (e.g. group Clove renders into Characters/Valorant, trash exact duplicates)..."
            className="flex-1 min-w-[240px] rounded-lg border px-2.5 py-1.5 text-[11px] outline-none"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          />
          <button
            type="button"
            disabled={analyzing || applying || draftsCount === 0}
            onClick={() => runAnalyze()}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-90 cursor-pointer disabled:opacity-45"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            {analyzing ? <Loader2 size={12} className="animate-spin" /> : <Sparkles size={12} />}
            <span>{analyzing ? 'Inspecting Drafts...' : plan ? 'Re-Analyze' : 'Analyze Drafts'}</span>
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-3 select-text">
          {errMsg && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-[11px] text-rose-300 flex items-center gap-2">
              <AlertTriangle size={13} className="shrink-0" />
              <span>{errMsg}</span>
            </div>
          )}

          {plan?.warnings && plan.warnings.length > 0 && (
            <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-[10px] text-amber-200 space-y-0.5">
              {plan.warnings.map((w, i) => (
                <div key={i}>• {w}</div>
              ))}
            </div>
          )}

          {analyzing && (
            <div
              className="rounded-xl border p-4 space-y-3"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2 min-w-0">
                  <Loader2 size={16} className="animate-spin shrink-0" style={{ color: 'var(--accent)' }} />
                  <div className="min-w-0">
                    <div className="font-semibold text-xs truncate">
                      {progress?.message || 'Inspecting drafts, checking duplicates, and classifying...'}
                    </div>
                    <div className="text-[10px] flex items-center gap-2 flex-wrap" style={{ color: 'var(--text-muted)' }}>
                      <span className="uppercase font-medium">
                        {progress?.stage || 'working'}
                      </span>
                      {(progress?.batchTotal ?? 0) > 0 && (
                        <span>
                          · Batch {progress?.batchIndex}/{progress?.batchTotal}
                        </span>
                      )}
                      {progress?.currentItem && (
                        <span className="truncate">
                          · Checking: <span className="text-white/85">{progress.currentItem}</span>
                        </span>
                      )}
                      <span>· {Math.max(elapsedTicker, progress?.elapsedSec ?? 0)}s elapsed</span>
                    </div>
                  </div>
                </div>

                <div className="flex items-center gap-2 shrink-0">
                  {(progress?.totalCount ?? 0) > 0 && (
                    <span className="text-[11px] font-mono px-2 py-0.5 rounded-full border" style={{ borderColor: 'var(--border-main)' }}>
                      {progress?.doneCount ?? 0}/{progress?.totalCount}
                    </span>
                  )}
                  <button
                    type="button"
                    disabled={cancelling}
                    onClick={handleCancelAnalyze}
                    className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-rose-500/45 bg-rose-500/15 text-rose-300 text-[11px] font-medium hover:bg-rose-500/25 cursor-pointer disabled:opacity-45"
                  >
                    <Square size={10} />
                    <span>{cancelling ? 'Stopping...' : 'Cancel'}</span>
                  </button>
                </div>
              </div>

              {(progress?.totalCount ?? 0) > 0 && (
                <div className="w-full h-1.5 rounded-full overflow-hidden bg-white/10">
                  <div
                    className="h-full transition-all duration-300"
                    style={{
                      width: `${Math.min(100, Math.round(((progress?.doneCount ?? 0) * 100) / Math.max(1, progress?.totalCount ?? 1)))}%`,
                      background: 'var(--accent)',
                    }}
                  />
                </div>
              )}

              {progress?.items && progress.items.length > 0 && (
                <div
                  className="rounded-lg border divide-y max-h-72 overflow-y-auto"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  {progress.items.map((it) => (
                    <div key={it.itemKey} className="px-3 py-1.5 flex items-center justify-between gap-2 text-[11px]">
                      <div className="flex items-center gap-2 min-w-0">
                        {it.status === 'done' ? (
                          <CheckCircle2 size={12} className="text-emerald-400 shrink-0" />
                        ) : it.status === 'duplicate' ? (
                          <CopyCheck size={12} className="text-amber-300 shrink-0" />
                        ) : it.status === 'checking' ? (
                          <Loader2 size={12} className="animate-spin text-sky-300 shrink-0" />
                        ) : (
                          <Circle size={11} className="opacity-35 shrink-0" />
                        )}
                        <span className="font-medium truncate">{it.fileName}</span>
                      </div>
                      <span
                        className={`text-[10px] truncate max-w-[55%] ${
                          it.status === 'done'
                            ? 'text-emerald-300/90'
                            : it.status === 'duplicate'
                              ? 'text-amber-300'
                              : it.status === 'checking'
                                ? 'text-sky-300'
                                : 'opacity-55'
                        }`}
                        title={it.detail}
                      >
                        {it.detail || 'Queued'}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}

          {!analyzing && plan && (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                <span className="font-medium">{plan.summary || `${rows.length} draft item(s) reviewed.`}</span>
                {newFoldersCount > 0 && (
                  <span className="text-[10px] px-2 py-0.5 rounded-full border border-amber-400/40 bg-amber-500/15 text-amber-200">
                    Will create {newFoldersCount} new category folder(s)
                  </span>
                )}
              </div>

              {rows.length === 0 ? (
                <div className="py-8 text-center text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  No pending files found inside drafts/ or Assets root.
                </div>
              ) : (
                <div className="space-y-2">
                  {rows.map((row, idx) => {
                    const catCheck = sanitizeCategoryInput(row.targetCategory);
                    const isNewCat =
                      row.action === 'move' &&
                      catCheck.valid &&
                      !catLowerSet.has(catCheck.normalized.toLowerCase());
                    return (
                      <div
                        key={row.itemKey}
                        className="rounded-xl border p-2.5 grid grid-cols-1 md:grid-cols-[56px_1.2fr_1.4fr] gap-3 items-start"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                      >
                        {/* Thumbnail */}
                        <div
                          className="w-14 h-14 rounded-lg border overflow-hidden flex items-center justify-center bg-black/30 shrink-0"
                          style={{ borderColor: 'var(--border-main)' }}
                        >
                          {row.previewUrl ? (
                            <img src={row.previewUrl} alt={row.fileName} className="w-full h-full object-cover" />
                          ) : (
                            <ImageIcon size={18} className="opacity-55" />
                          )}
                        </div>

                        {/* Original + Description + Duplicate */}
                        <div className="min-w-0 space-y-1">
                          <div className="flex items-center gap-1.5 flex-wrap">
                            <span className="font-semibold truncate">{row.fileName}</span>
                            {row.width ? (
                              <span className="text-[9px] px-1.5 py-0.5 rounded bg-white/10 opacity-75">
                                {row.width}×{row.height}
                              </span>
                            ) : null}
                            {row.isDuplicate && (
                              <span className="inline-flex items-center gap-1 text-[9px] px-1.5 py-0.5 rounded-full border border-rose-500/40 bg-rose-500/15 text-rose-300">
                                <CopyCheck size={9} /> Exact Duplicate
                              </span>
                            )}
                          </div>
                          <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                            {row.description || 'No description'}
                          </div>
                          <div className="text-[10px] opacity-75">
                            {row.isDuplicate && row.duplicateOf ? `Matches: ${row.duplicateOf}` : row.reason}
                          </div>
                        </div>

                        {/* Editable Action / Target Folder / Filename */}
                        <div className="space-y-1.5">
                          <div className="grid grid-cols-2 gap-1.5">
                            <div>
                              <label className="text-[9px] block mb-0.5" style={{ color: 'var(--text-muted)' }}>
                                Action
                              </label>
                              <select
                                disabled={applying}
                                value={row.action}
                                onChange={(e) => {
                                  const nextAct = e.target.value;
                                  setRows((prev) =>
                                    prev.map((x, i) => (i === idx ? { ...x, action: nextAct } : x))
                                  );
                                }}
                                className="w-full rounded-md border px-2 py-1 text-[10px] outline-none"
                                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                              >
                                <option value="move">Move &amp; Rename</option>
                                <option value="skip">Skip (Keep in Drafts)</option>
                                <option value="trash_duplicate">Move to Trash (Duplicate)</option>
                              </select>
                            </div>

                            <div>
                              <div className="flex items-center justify-between gap-1 mb-0.5">
                                <label className="text-[9px]" style={{ color: 'var(--text-muted)' }}>
                                  Target Folder
                                </label>
                                {isNewCat && (
                                  <span className="text-[8px] px-1.5 py-0 rounded-full bg-amber-500/20 text-amber-300 font-medium">
                                    + New Folder
                                  </span>
                                )}
                              </div>
                              <input
                                type="text"
                                list="sf-asset-organizer-cats"
                                disabled={applying || row.action !== 'move'}
                                value={row.targetCategory}
                                onChange={(e) => {
                                  const val = e.target.value;
                                  setRows((prev) =>
                                    prev.map((x, i) => (i === idx ? { ...x, targetCategory: val } : x))
                                  );
                                }}
                                placeholder="e.g. Characters/Valorant"
                                className="w-full rounded-md border px-2 py-1 text-[10px] outline-none disabled:opacity-50"
                                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                              />
                            </div>
                          </div>

                          <div>
                            <label className="text-[9px] block mb-0.5" style={{ color: 'var(--text-muted)' }}>
                              New Filename
                            </label>
                            <input
                              type="text"
                              disabled={applying || row.action !== 'move'}
                              value={row.newFileName}
                              onChange={(e) => {
                                const val = e.target.value;
                                setRows((prev) =>
                                  prev.map((x, i) => (i === idx ? { ...x, newFileName: val } : x))
                                );
                              }}
                              className="w-full rounded-md border px-2 py-1 text-[10px] font-mono outline-none disabled:opacity-50"
                              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                            />
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}

              <datalist id="sf-asset-organizer-cats">
                {Array.from(new Set([...(plan?.existingCategories ?? []), ...categories])).map((c) => (
                  <option key={c} value={c} />
                ))}
              </datalist>
            </>
          )}
        </div>

        {/* Footer */}
        <div
          className="px-4 py-3 border-t flex flex-wrap items-center justify-between gap-2 shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          <label className="flex items-center gap-2 text-[11px] cursor-pointer">
            <input
              type="checkbox"
              disabled={!driveConnected || applying}
              checked={syncAfterMove && driveConnected}
              onChange={(e) => setSyncAfterMove(e.target.checked)}
            />
            <span>Mirror sync moved assets across Local &amp; Google Drive</span>
          </label>

          <div className="flex items-center gap-2">
            {analyzing ? (
              <button
                type="button"
                disabled={cancelling}
                onClick={handleCancelAnalyze}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-rose-500/45 bg-rose-500/15 text-rose-300 text-[11px] font-medium hover:bg-rose-500/25 cursor-pointer disabled:opacity-45"
              >
                <Square size={11} />
                <span>{cancelling ? 'Cancelling...' : 'Cancel Inspection'}</span>
              </button>
            ) : (
              <button
                type="button"
                disabled={applying}
                onClick={onClose}
                className="px-3 py-1.5 rounded-lg border text-[11px] hover:opacity-85 cursor-pointer disabled:opacity-45"
                style={{ borderColor: 'var(--border-main)' }}
              >
                Cancel
              </button>
            )}
            <button
              type="button"
              disabled={analyzing || applying || activeCount === 0}
              onClick={handleConfirm}
              className="px-3.5 py-1.5 rounded-lg text-[11px] font-semibold text-white hover:opacity-90 cursor-pointer disabled:opacity-45 inline-flex items-center gap-1.5"
              style={{ background: 'var(--accent)' }}
            >
              {applying ? <Loader2 size={12} className="animate-spin" /> : <FolderInput size={12} />}
              <span>{applying ? 'Applying...' : `Approve & Move (${activeCount})`}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
