import {
  AlertTriangle,
  ArrowUpCircle,
  CheckCircle2,
  ExternalLink,
  RefreshCw,
  ShieldCheck,
  Square,
  X,
} from 'lucide-react';
import { formatBytes } from './OBSModals';
import type { TaskItem, UpdateInfo } from '../types';

interface UpdateModalProps {
  open: boolean;
  update?: UpdateInfo;
  tasks: TaskItem[];
  checking: boolean;
  applying: boolean;
  error: string;
  onClose: () => void;
  onCheckNow: () => Promise<void>;
  onApplyUpdate: () => Promise<void>;
  onCancelTask: (taskId: string) => void;
  onOpenExternalUrl: (url: string) => void;
}

export function UpdateModal({
  open,
  update,
  tasks,
  checking,
  applying,
  error,
  onClose,
  onCheckNow,
  onApplyUpdate,
  onCancelTask,
  onOpenExternalUrl,
}: UpdateModalProps) {
  if (!open) return null;

  const runningUpdate = (tasks ?? []).find((t) => t.status === 'running' && t.kind === 'update');
  const available = Boolean(update?.updateAvailable);

  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={() => !runningUpdate && onClose()}
    >
      <div
        className="sf-modal-enter w-full max-w-lg rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center gap-2 font-semibold text-sm">
            <ArrowUpCircle size={16} style={{ color: 'var(--accent)' }} />
            <span>ShortFlow Updates</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-3">
          <div
            className="rounded-xl border p-3 flex flex-wrap items-center justify-between gap-2"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            <div>
              <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Installed: <strong>v{update?.currentVersion || '—'}</strong>
                {update?.latestVersion ? (
                  <>
                    {' · '}Latest: <strong>v{update.latestVersion}</strong>
                  </>
                ) : null}
              </div>
              {available ? (
                <div className="font-semibold text-emerald-400 mt-0.5">
                  {update?.releaseName || update?.tagName} ready to install
                </div>
              ) : update?.latestVersion && !update?.error && !error ? (
                <div className="font-medium flex items-center gap-1.5 mt-0.5">
                  <CheckCircle2 size={13} className="text-emerald-400" />
                  <span>You are on the latest release</span>
                </div>
              ) : (
                <div className="text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                  {update?.error || error ? 'Update check failed' : 'Click Check Now to query GitHub Releases'}
                </div>
              )}
            </div>

            {update?.assetSize ? (
              <div className="text-right text-[11px]" style={{ color: 'var(--text-muted)' }}>
                <div>{update.assetName}</div>
                <div>{formatBytes(update.assetSize)}</div>
              </div>
            ) : null}
          </div>

          {available && (
            <div className="space-y-1.5">
              <div className="text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                Release Notes
              </div>
              <pre
                className="rounded-xl border p-3 text-[11px] whitespace-pre-wrap break-words max-h-56 overflow-y-auto font-sans"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {update?.releaseNotes || 'No changelog provided for this release.'}
              </pre>
            </div>
          )}

          {update?.sha256Url && available && (
            <div className="flex items-center gap-1.5 text-[11px] text-emerald-400">
              <ShieldCheck size={13} />
              <span>SHA-256 checksum &amp; Windows PE signature verified before swap</span>
            </div>
          )}

          {(update?.exePath || update?.updatesDir) && (
            <div
              className="rounded-xl border p-2.5 space-y-1 text-[10px]"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
            >
              {update?.exePath && (
                <div className="flex items-start justify-between gap-2">
                  <span className="shrink-0 font-medium">App binary:</span>
                  <span className="font-mono break-all text-right select-all" style={{ color: 'var(--text-main)' }}>
                    {update.exePath}
                  </span>
                </div>
              )}
              {update?.updatesDir && (
                <div className="flex items-start justify-between gap-2">
                  <span className="shrink-0 font-medium">Update staging &amp; logs:</span>
                  <span className="font-mono break-all text-right select-all" style={{ color: 'var(--text-main)' }}>
                    {update.updatesDir}
                  </span>
                </div>
              )}
            </div>
          )}

          {available && !update?.canSelfUpdate && (
            <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-2.5 text-[11px] text-amber-300 flex items-start gap-2">
              <AlertTriangle size={14} className="shrink-0 mt-0.5" />
              <span>
                In-place restart requires running the compiled <code>short-flow.exe</code> binary on Windows.
                You can still download the release from GitHub directly.
              </span>
            </div>
          )}

          {runningUpdate && (
            <div
              className="rounded-xl border p-3 space-y-2"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--accent)' }}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="font-medium truncate">{runningUpdate.title}</span>
                <button
                  type="button"
                  onClick={() => onCancelTask(runningUpdate.id)}
                  className="flex items-center gap-1 px-2 py-0.5 rounded bg-rose-600 text-white text-[10px]"
                >
                  <Square size={9} /> Cancel
                </button>
              </div>
              <div className="w-full h-1.5 rounded-full overflow-hidden bg-white/10">
                <div
                  className="h-full transition-all"
                  style={{
                    width: `${Math.max(0, Math.min(100, runningUpdate.progress))}%`,
                    background: 'var(--accent)',
                  }}
                />
              </div>
              <div className="flex justify-between text-[10px]" style={{ color: 'var(--text-muted)' }}>
                <span>{runningUpdate.detail}</span>
                <span>{runningUpdate.progress >= 0 ? `${runningUpdate.progress}%` : '...'}</span>
              </div>
            </div>
          )}

          {(error || update?.error) && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-[11px] text-rose-300">
              {error || update?.error}
            </div>
          )}
        </div>

        <div
          className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 border-t"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={checking || applying}
              onClick={onCheckNow}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border hover:opacity-85 disabled:opacity-45"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              <RefreshCw size={12} className={checking ? 'animate-spin' : ''} />
              Check Now
            </button>
            {update?.releaseUrl && (
              <button
                type="button"
                onClick={() => onOpenExternalUrl(update.releaseUrl)}
                className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border hover:opacity-85"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                <ExternalLink size={12} /> Release Page
              </button>
            )}
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={applying}
              onClick={onClose}
              className="px-3 py-1.5 rounded-lg border hover:opacity-85"
              style={{ borderColor: 'var(--border-main)' }}
            >
              Close
            </button>
            {available && (
              <button
                type="button"
                disabled={applying || checking || !update?.canSelfUpdate}
                onClick={onApplyUpdate}
                className="flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
                style={{ background: 'var(--accent)' }}
              >
                <ArrowUpCircle size={13} />
                {applying ? 'Installing & Restarting...' : 'Update & Restart'}
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
