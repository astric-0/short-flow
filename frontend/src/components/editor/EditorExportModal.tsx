import { useEffect, useMemo, useState } from 'react';
import {
  Check,
  CheckCircle2,
  Copy,
  FolderOpen,
  Loader2,
  Play,
  Sparkles,
  Subtitles,
  Upload,
  X,
} from 'lucide-react';
import { api, onWailsEvent } from '../../api';
import type {
  EditorBGMConfig,
  EditorExportDefaults,
  EditorExportEngine,
  EditorExportPreset,
  EditorExportProgressEvent,
  EditorExportQuality,
  EditorExportResult,
  EditorProject,
  LocalFileInfo,
} from '../../types';

export interface EditorExportModalProps {
  open: boolean;
  onClose: () => void;
  activeProject: EditorProject | null;
  activeVersion: number;
  defaults: EditorExportDefaults | null;
  bgm?: EditorBGMConfig;
  exporting: boolean;
  setExporting: (v: boolean) => void;
  onOpenDriveUpload: (files: LocalFileInfo[]) => void;
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 MB';
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function resolvePreviewDims(aspect: string, preset: EditorExportPreset): string {
  if (preset === 'source') return 'Source resolution & FPS (fast copy)';
  const fps = preset === '1080p30' ? 30 : 60;
  const shortSide = preset === '1440p60' ? 1440 : 1080;
  const parts = (aspect || '9:16').split(':');
  const w = Number(parts[0]);
  const h = Number(parts[1]);
  if (w > 0 && h > 0) {
    if (w === h) return `${shortSide}×${shortSide} @ ${fps}fps`;
    if (h > w) {
      let ch = Math.round((shortSide * h) / w);
      if (ch % 2 !== 0) ch++;
      return `${shortSide}×${ch} @ ${fps}fps`;
    }
    let cw = Math.round((shortSide * w) / h);
    if (cw % 2 !== 0) cw++;
    return `${cw}×${shortSide} @ ${fps}fps`;
  }
  return `${shortSide}p @ ${fps}fps`;
}

export function EditorExportModal({
  open,
  onClose,
  activeProject,
  activeVersion,
  defaults,
  bgm,
  exporting,
  setExporting,
  onOpenDriveUpload,
}: EditorExportModalProps) {
  const [copiedCredits, setCopiedCredits] = useState(false);

  const bgmCreditsText = useMemo(() => {
    if (!bgm?.enabled) return '';
    const seen = new Set<string>();
    const list: string[] = [];
    const add = (raw?: string) => {
      const clean = (raw || '').trim();
      if (clean && !seen.has(clean)) {
        seen.add(clean);
        list.push(clean);
      }
    };
    add(bgm.attributionText);
    for (const seg of bgm.segments ?? []) {
      add(seg.attributionText);
    }
    return list.join('\n\n');
  }, [bgm]);
  const [engine, setEngine] = useState<EditorExportEngine>('drift');
  const [preset, setPreset] = useState<EditorExportPreset>('1080p30');
  const [quality, setQuality] = useState<EditorExportQuality>('balanced');
  const [outputPath, setOutputPath] = useState('');
  const [exportSrt, setExportSrt] = useState(true);
  const [progress, setProgress] = useState<EditorExportProgressEvent | null>(null);
  const [result, setResult] = useState<EditorExportResult | null>(null);
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    if (!open || !defaults) return;
    setResult(null);
    setErrorMsg('');
    setProgress(null);
    setOutputPath(defaults.defaultOutputPath);
    setExportSrt(defaults.hasCaptions);
    setEngine(defaults.clipCount > 0 || defaults.hasDriftProject ? 'drift' : 'draft_copy');
    setPreset('1080p30');
    setQuality('balanced');
  }, [open, defaults]);

  useEffect(() => {
    if (!open || !activeProject) return;
    return onWailsEvent<EditorExportProgressEvent>('editor:export-progress', (ev) => {
      if (!ev || ev.projectId !== activeProject.id) return;
      setProgress(ev);
    });
  }, [open, activeProject?.id]);

  const dimsLabel = useMemo(
    () => resolvePreviewDims(defaults?.aspect || '9:16', preset),
    [defaults?.aspect, preset]
  );

  if (!open || !activeProject) return null;

  const handleBrowse = async () => {
    try {
      const chosen = await api.editorPickExportPath(activeProject.id, outputPath);
      if (chosen) setOutputPath(chosen);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleStartExport = async () => {
    setErrorMsg('');
    setResult(null);
    setExporting(true);
    setProgress({
      projectId: activeProject.id,
      stage: 'Starting export...',
      percent: 5,
      status: 'running',
    });
    try {
      const res = await api.editorExportVideo(activeProject.id, {
        engine,
        version: activeVersion,
        outputPath,
        preset,
        quality,
        exportSrt: Boolean(exportSrt && defaults?.hasCaptions),
      });
      setResult(res);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    } finally {
      setExporting(false);
    }
  };

  const handleCancel = async () => {
    try {
      await api.editorCancelExport(activeProject.id);
    } catch {
      // ignore cancel errors
    }
  };

  const handleUploadToDrive = () => {
    if (!result) return;
    const cleanFiles: LocalFileInfo[] = [
      {
        path: result.outputPath,
        name: result.outputPath.split(/[\\/]/).pop() || 'export.mp4',
        sizeBytes: result.fileSizeBytes || 0,
      },
    ];
    if (result.srtPath) {
      cleanFiles.push({
        path: result.srtPath,
        name: result.srtPath.split(/[\\/]/).pop() || 'captions.srt',
        sizeBytes: 1024,
      });
    }
    onClose();
    onOpenDriveUpload(cleanFiles);
  };

  const presetOptions: { id: EditorExportPreset; label: string }[] = [
    { id: '1080p30', label: '1080p · 30fps' },
    { id: '1080p60', label: '1080p · 60fps' },
    { id: '1440p60', label: '1440p · 60fps' },
    ...(engine === 'draft_copy' ? [{ id: 'source' as const, label: 'Source · Fast Copy' }] : []),
  ];

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
      onClick={() => {
        if (!exporting) onClose();
      }}
    >
      <div
        className="w-full max-w-lg rounded-xl border shadow-2xl overflow-hidden flex flex-col"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div
          className="px-4 py-2.5 border-b flex items-center justify-between gap-2"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          <div className="flex items-center gap-2 min-w-0">
            <Sparkles size={14} style={{ color: 'var(--accent)' }} />
            <span className="text-xs font-semibold truncate">Export Video</span>
            <span
              className="text-[10px] px-1.5 py-0.5 rounded border font-mono"
              style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
            >
              {defaults?.aspect || activeProject.format} · v{activeVersion}
            </span>
          </div>
          <button
            type="button"
            disabled={exporting}
            onClick={onClose}
            className="p-1 rounded hover:bg-white/[0.08] disabled:opacity-40 cursor-pointer"
          >
            <X size={14} />
          </button>
        </div>

        <div className="p-4 space-y-3.5 text-xs">
          {/* Engine Selector */}
          <div className="space-y-1">
            <div className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
              Export Engine
            </div>
            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                disabled={exporting}
                onClick={() => {
                  setEngine('drift');
                  if (preset === 'source') setPreset('1080p30');
                }}
                className="p-2 rounded-lg border text-left space-y-0.5 cursor-pointer disabled:opacity-50"
                style={{
                  background: engine === 'drift' ? 'var(--accent-soft)' : 'var(--bg-app)',
                  borderColor: engine === 'drift' ? 'var(--accent)' : 'var(--border-main)',
                }}
              >
                <div className="text-[11px] font-semibold flex items-center justify-between gap-1">
                  <span>Drift GPU Export</span>
                  {defaults?.preferredCodec && (
                    <span className="text-[9px] font-mono px-1 py-0.2 rounded border" style={{ borderColor: 'var(--border-main)', color: 'var(--accent)' }}>
                      {defaults.preferredCodec}
                    </span>
                  )}
                </div>
                <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                  {defaults?.editedManually
                    ? `Uses manually edited v${activeVersion}.drift`
                    : 'Cuts, captions, cutouts, comments & BGM'}
                </div>
              </button>

              <button
                type="button"
                disabled={exporting || !defaults?.hasDraft}
                onClick={() => setEngine('draft_copy')}
                className="p-2 rounded-lg border text-left space-y-0.5 cursor-pointer disabled:opacity-40"
                style={{
                  background: engine === 'draft_copy' ? 'var(--accent-soft)' : 'var(--bg-app)',
                  borderColor: engine === 'draft_copy' ? 'var(--accent)' : 'var(--border-main)',
                }}
                title={
                  defaults?.hasDraft
                    ? `Draft v${activeVersion} (${formatBytes(defaults.draftSizeBytes || 0)})`
                    : `No rendered Draft v${activeVersion} on disk yet`
                }
              >
                <div className="text-[11px] font-semibold">Draft v{activeVersion} (Fast Copy)</div>
                <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                  {defaults?.hasDraft
                    ? `Ready (${formatBytes(defaults.draftSizeBytes || 0)})`
                    : 'Not built yet — click Build first'}
                </div>
              </button>
            </div>
          </div>

          {/* Preset & Quality */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between">
              <span className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                Resolution & FPS
              </span>
              <span className="text-[10px] font-mono" style={{ color: 'var(--accent)' }}>
                {dimsLabel}
              </span>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {presetOptions.map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  disabled={exporting}
                  onClick={() => setPreset(opt.id)}
                  className="px-2.5 py-1 rounded-md border text-[11px] font-medium cursor-pointer disabled:opacity-50"
                  style={{
                    background: preset === opt.id ? 'var(--accent-soft)' : 'var(--bg-app)',
                    borderColor: preset === opt.id ? 'var(--accent)' : 'var(--border-main)',
                    color: preset === opt.id ? 'var(--accent)' : 'var(--text-main)',
                  }}
                >
                  {opt.label}
                </button>
              ))}
            </div>

            {preset !== 'source' && (
              <div className="flex items-center justify-between pt-1">
                <span className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                  Quality
                </span>
                <div
                  className="inline-flex rounded-md border p-0.5 gap-0.5"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                >
                  {(['fast', 'balanced', 'high'] as const).map((q) => (
                    <button
                      key={q}
                      type="button"
                      disabled={exporting}
                      onClick={() => setQuality(q)}
                      className={`px-2 py-0.5 rounded text-[10px] capitalize cursor-pointer ${
                        quality === q ? 'font-semibold' : 'opacity-70 hover:opacity-100'
                      }`}
                      style={
                        quality === q
                          ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
                          : undefined
                      }
                    >
                      {q}
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          {/* Destination Path */}
          <div className="space-y-1">
            <div className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
              Save To
            </div>
            <div className="flex items-center gap-1.5">
              <input
                type="text"
                disabled={exporting}
                value={outputPath}
                onChange={(e) => setOutputPath(e.target.value)}
                className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border text-[11px] font-mono outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <button
                type="button"
                disabled={exporting}
                onClick={() => void handleBrowse()}
                className="px-2.5 py-1.5 rounded-lg border text-[11px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 shrink-0 cursor-pointer"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <FolderOpen size={12} /> Save As…
              </button>
            </div>
          </div>

          {/* Sidecar SRT Checkbox */}
          <label
            className={`flex items-center gap-2 text-[11px] ${
              defaults?.hasCaptions ? 'cursor-pointer' : 'opacity-45 cursor-not-allowed'
            }`}
          >
            <input
              type="checkbox"
              disabled={exporting || !defaults?.hasCaptions}
              checked={Boolean(exportSrt && defaults?.hasCaptions)}
              onChange={(e) => setExportSrt(e.target.checked)}
            />
            <Subtitles size={12} style={{ color: 'var(--accent)' }} />
            <span>
              Export <code>.srt</code> captions alongside MP4
              {!defaults?.hasCaptions ? ' (no captions found yet)' : ''}
            </span>
          </label>

          {/* Progress */}
          {exporting && progress && (
            <div
              className="rounded-lg border p-2.5 space-y-1.5"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              <div className="flex items-center justify-between text-[11px]">
                <span className="flex items-center gap-1.5 font-medium">
                  <Loader2 size={12} className="animate-spin" style={{ color: 'var(--accent)' }} />
                  {progress.stage}
                </span>
                {progress.percent > 0 && (
                  <span className="font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    {progress.percent}%
                  </span>
                )}
              </div>
              {progress.line && (
                <div className="text-[10px] font-mono truncate" style={{ color: 'var(--text-muted)' }}>
                  {progress.line}
                </div>
              )}
            </div>
          )}

          {/* Error */}
          {errorMsg && (
            <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-[11px] text-rose-200">
              {errorMsg}
            </div>
          )}

          {/* Done */}
          {result && (
            <div
              className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 space-y-2"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="flex items-center gap-1.5 text-[11px] font-semibold text-emerald-300">
                  <CheckCircle2 size={14} /> Exported ({formatBytes(result.fileSizeBytes)})
                </span>
                <span className="text-[10px] font-mono text-emerald-200/80">
                  {result.width}×{result.height} @ {result.fps}fps
                </span>
              </div>
              <div className="text-[10px] font-mono truncate text-emerald-100/90" title={result.outputPath}>
                {result.outputPath}
              </div>
              {result.srtPath && (
                <div className="text-[10px] font-mono truncate text-emerald-200/80" title={result.srtPath}>
                  + {result.srtPath} ({result.srtLineCount} lines)
                </div>
              )}
              <div className="flex flex-wrap items-center gap-1.5 pt-1">
                <button
                  type="button"
                  onClick={() => void api.revealInExplorer(result.outputPath)}
                  className="px-2.5 py-1 rounded-md border text-[11px] font-medium inline-flex items-center gap-1 hover:opacity-90 cursor-pointer"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <FolderOpen size={11} /> Reveal in Explorer
                </button>
                <button
                  type="button"
                  onClick={() => void api.openPath(result.outputPath)}
                  className="px-2.5 py-1 rounded-md border text-[11px] font-medium inline-flex items-center gap-1 hover:opacity-90 cursor-pointer"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <Play size={11} /> Play
                </button>
                {bgmCreditsText && (
                  <button
                    type="button"
                    onClick={() => {
                      void navigator.clipboard?.writeText(bgmCreditsText).catch(() => {});
                      setCopiedCredits(true);
                      window.setTimeout(() => setCopiedCredits(false), 2000);
                    }}
                    className="px-2.5 py-1 rounded-md border text-[11px] font-medium inline-flex items-center gap-1 hover:opacity-90 cursor-pointer"
                    style={{
                      background: copiedCredits ? 'rgba(52,211,153,0.16)' : 'var(--bg-card)',
                      borderColor: copiedCredits ? '#34d399' : 'var(--border-main)',
                      color: copiedCredits ? '#6ee7b7' : 'inherit',
                    }}
                    title="Copy deduplicated CC BY 4.0 music attribution for YouTube description"
                  >
                    {copiedCredits ? <Check size={11} /> : <Copy size={11} />}
                    {copiedCredits ? 'Credits Copied' : 'Copy YouTube Credits'}
                  </button>
                )}
                <button
                  type="button"
                  onClick={handleUploadToDrive}
                  className="ml-auto px-2.5 py-1 rounded-md text-[11px] font-semibold inline-flex items-center gap-1 hover:opacity-90 cursor-pointer"
                  style={{ background: 'var(--accent)', color: '#111' }}
                >
                  <Upload size={11} /> Upload to Drive
                </button>
              </div>
            </div>
          )}
        </div>

        {/* Footer */}
        <div
          className="px-4 py-2.5 border-t flex items-center justify-end gap-2"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          {exporting ? (
            <button
              type="button"
              onClick={() => void handleCancel()}
              className="px-3 py-1.5 rounded-lg border border-rose-500/40 bg-rose-500/15 text-rose-200 text-xs font-medium hover:bg-rose-500/25 cursor-pointer"
            >
              Cancel Export
            </button>
          ) : (
            <>
              <button
                type="button"
                onClick={onClose}
                className="px-3 py-1.5 rounded-lg border text-xs hover:opacity-85 cursor-pointer"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                Close
              </button>
              <button
                type="button"
                disabled={!outputPath.trim()}
                onClick={() => void handleStartExport()}
                className="px-3.5 py-1.5 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 hover:opacity-90 disabled:opacity-45 cursor-pointer"
                style={{ background: 'var(--accent)', color: '#111' }}
              >
                <Upload size={12} /> {result ? 'Export Again' : 'Start Export'}
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
