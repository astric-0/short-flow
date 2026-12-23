import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Archive,
  Download,
  ExternalLink,
  FileCode2,
  FileText,
  FolderInput,
  Image as ImageIcon,
  Music,
  RefreshCw,
  Type as TypeIcon,
  Upload,
  Video as VideoIcon,
  X,
} from 'lucide-react';
import { formatBytes } from './OBSModals';
import { MarkdownPreviewPane } from './MarkdownRenderer';
import { useVideoScrubKeys } from '../hooks/useVideoScrubKeys';

export interface PreviewableItem {
  key: string;
  fileName: string;
  previewKind?: string;
  mimeType?: string;
  subtitle?: string;
  sizeBytes: number;
  localExists: boolean;
  localPath?: string;
  driveUrl?: string;
  canDownload?: boolean;
  canUpload?: boolean;
  canCategorize?: boolean;
}

export interface FilePreviewPayload {
  key: string;
  fileName: string;
  previewKind: string;
  mimeType: string;
  url?: string;
  text?: string;
  zipEntries?: string[];
  localPath?: string;
  driveUrl?: string;
  sizeBytes: number;
}

export function FilePreviewDrawer({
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
  item: PreviewableItem | null;
  preview: FilePreviewPayload | null;
  loading: boolean;
  error: string;
  busy: boolean;
  onClose: () => void;
  onOpenLocal: (p: string) => void;
  onOpenDrive: (url: string) => void;
  onCategorize?: () => void;
  onPull?: () => void;
  onPush?: () => void;
}) {
  const [fontSample, setFontSample] = useState('The quick brown fox jumps over the lazy dog 0123456789');
  const [videoErr, setVideoErr] = useState(false);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  useVideoScrubKeys(
    videoRef,
    Boolean(item && preview?.previewKind === 'video' && preview?.url && !videoErr)
  );

  const fontFamilyName = useMemo(() => {
    if (!preview || preview.previewKind !== 'font') return '';
    const slug = (preview.key || preview.fileName).replace(/[^a-zA-Z0-9]/g, '_');
    return `sf_font_${slug}`;
  }, [preview]);

  useEffect(() => {
    setVideoErr(false);
  }, [preview?.key, preview?.url]);

  useEffect(() => {
    if (!item) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [item, onClose]);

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

  const kind = preview?.previewKind || item.previewKind || 'binary';
  const localPath = preview?.localPath || (item.localExists ? item.localPath : '') || '';
  const driveUrl = preview?.driveUrl || item.driveUrl || '';

  return (
    <div
      className="fixed inset-0 z-50 bg-black/70 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={onClose}
    >
      <div
        className="sf-modal-enter w-full max-w-4xl max-h-[88vh] rounded-2xl border shadow-2xl overflow-hidden flex flex-col text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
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
              {item.subtitle && <span>{item.subtitle}</span>}
              {(preview?.mimeType || item.mimeType) && (
                <>
                  {item.subtitle && <span>·</span>}
                  <span>{preview?.mimeType || item.mimeType}</span>
                </>
              )}
              {item.sizeBytes > 0 && (
                <>
                  <span>·</span>
                  <span>{formatBytes(item.sizeBytes)}</span>
                </>
              )}
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            className="p-1.5 rounded-lg hover:bg-white/10 cursor-pointer shrink-0"
            title="Close (Esc)"
          >
            <X size={16} />
          </button>
        </div>

        <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-4">
          {loading && (
            <div className="h-64 flex flex-col items-center justify-center gap-2" style={{ color: 'var(--text-muted)' }}>
              <RefreshCw size={20} className="animate-spin" />
              <span>Preparing file preview...</span>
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
                videoErr ? (
                  <div
                    className="rounded-xl border p-5 text-center space-y-2"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    <VideoIcon size={24} className="mx-auto text-indigo-400" />
                    <div className="font-semibold">Codec or Container Unsupported in Embedded Player</div>
                    <p className="text-[11px] max-w-md mx-auto" style={{ color: 'var(--text-muted)' }}>
                      WebView2 couldn&apos;t decode this video container directly (common with some MKV/HEVC tracks). Use <strong>Open in Default App</strong> below to watch locally.
                    </p>
                  </div>
                ) : (
                  <video
                    ref={videoRef}
                    src={preview.url}
                    controls
                    onError={() => setVideoErr(true)}
                    className="w-full max-h-[440px] rounded-xl bg-black border"
                    style={{ borderColor: 'var(--border-main)' }}
                  />
                )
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
                <MarkdownPreviewPane
                  content={preview.text || ''}
                  fileName={preview.fileName}
                  mimeType={preview.mimeType}
                  maxHeightClass="max-h-[60vh]"
                  onOpenExternalUrl={onOpenDrive}
                />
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
                onClick={onCategorize}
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
                onClick={onPull}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-sky-600/20 text-sky-300 border border-sky-500/40 hover:opacity-90"
              >
                <Download size={12} /> Pull from Drive
              </button>
            )}
            {item.canUpload && onPush && (
              <button
                type="button"
                disabled={busy}
                onClick={onPush}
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
