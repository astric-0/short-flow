import { useEffect, useRef, useState } from 'react';
import {
  Activity,
  ArrowUpCircle,
  Bot,
  CheckCircle2,
  Cloud,
  Contrast,
  Download,
  Minus,
  Moon,
  RefreshCw,
  Sparkles,
  Square,
  Sun,
  Upload,
  X,
  XCircle,
} from 'lucide-react';
import appIcon from '../assets/appicon.png';
import type { AgentStatus, NavSection, OAuthStatus, TaskItem, ThemeMode, UpdateInfo } from '../types';

interface TitleBarProps {
  version: string;
  theme: ThemeMode;
  oauth: OAuthStatus;
  driveRootName: string;
  lastSyncedAt?: string;
  activeAgent?: AgentStatus;
  update?: UpdateInfo;
  tasks: TaskItem[];
  syncing: boolean;
  connectingDrive?: boolean;
  onSyncDrive: () => void;
  onReconnectDrive?: () => void;
  onOpenUpload: () => void;
  onCycleTheme: () => void;
  onOpenSettings: () => void;
  onOpenUpdate: () => void;
  onJumpToSetup: () => void;
  onJumpToTask: (section: NavSection, shortId?: string) => void;
  onCancelTask: (id: string) => void;
  onMinimize: () => void;
  onToggleMaximize: () => void;
  onClose: () => void;
}

export function TitleBar({
  version,
  theme,
  oauth,
  driveRootName,
  lastSyncedAt,
  activeAgent,
  update,
  tasks,
  syncing,
  connectingDrive = false,
  onSyncDrive,
  onReconnectDrive,
  onOpenUpload,
  onCycleTheme,
  onOpenSettings,
  onOpenUpdate,
  onJumpToSetup,
  onJumpToTask,
  onCancelTask,
  onMinimize,
  onToggleMaximize,
  onClose,
}: TitleBarProps) {
  const [popoverOpen, setPopoverOpen] = useState(false);
  const [dismissedDoneIds, setDismissedDoneIds] = useState<Record<string, boolean>>({});
  const popoverRef = useRef<HTMLDivElement | null>(null);

  const safeTasks = tasks ?? [];
  const running = safeTasks.filter((t) => t.status === 'running');
  const failed = safeTasks.filter((t) => t.status === 'failed');
  const visibleDone = safeTasks.filter((t) => t.status === 'done' && !dismissedDoneIds[t.id]);
  const lead = running[0] ?? failed[0] ?? visibleDone[0];

  useEffect(() => {
    const doneTasks = (tasks ?? []).filter((t) => t.status === 'done' && !dismissedDoneIds[t.id]);
    if (doneTasks.length === 0) return;
    const timers = doneTasks.map((t) =>
      window.setTimeout(() => {
        setDismissedDoneIds((prev) => (prev[t.id] ? prev : { ...prev, [t.id]: true }));
      }, 4000)
    );
    return () => {
      for (const id of timers) window.clearTimeout(id);
    };
  }, [tasks, dismissedDoneIds]);

  useEffect(() => {
    if (!popoverOpen) return;
    const onDown = (e: MouseEvent) => {
      if (popoverRef.current && !popoverRef.current.contains(e.target as Node)) {
        setPopoverOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setPopoverOpen(false);
    };
    window.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  }, [popoverOpen]);

  const driveConnected = Boolean(oauth.hasClientSecret && oauth.hasToken && !oauth.needsReconnect);

  const renderTaskIcon = (task: TaskItem) => {
    if (task.status === 'failed') {
      return <XCircle size={13} className="text-rose-400 shrink-0" />;
    }
    if (task.status === 'done') {
      return <CheckCircle2 size={13} className="text-emerald-400 shrink-0" />;
    }
    switch (task.kind) {
      case 'cache':
        return <Download size={13} className="text-sky-400 animate-pulse shrink-0" />;
      case 'upload':
        return <Upload size={13} className="text-emerald-400 animate-pulse shrink-0" />;
      case 'agent':
        return <Sparkles size={13} className="text-amber-400 animate-pulse shrink-0" />;
      case 'sync':
        return <RefreshCw size={13} className="text-emerald-400 animate-spin shrink-0" />;
      default:
        return <Activity size={13} className="text-rose-400 animate-pulse shrink-0" />;
    }
  };

  const renderThemeIcon = () => {
    if (theme === 'light') return <Sun size={13} />;
    if (theme === 'black') return <Contrast size={13} />;
    if (theme === 'purple') return <Sparkles size={13} className="text-pink-400" />;
    return <Moon size={13} />;
  };

  const mapTaskStage = (stage?: string): NavSection => {
    if (stage === 'obs') return 'obs';
    if (stage === 'assets') return 'assets';
    if (stage === 'skills') return 'skills';
    if (stage === 'to_be_uploaded') return 'to_be_uploaded';
    if (stage === 'uploaded') return 'uploaded';
    return 'drafts';
  };

  return (
    <header
      className="drag-region relative flex items-center justify-between gap-3 h-11 px-3 border-b shrink-0"
      style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
    >
      {/* Left: Brand & Drive status */}
      <div className="no-drag flex items-center gap-2.5 min-w-0">
        <img
          src={appIcon}
          alt="ShortFlow"
          className="w-6 h-6 rounded-md shrink-0 select-none"
        />
        <div className="flex items-center gap-1.5 min-w-0">
          <span className="text-xs font-semibold tracking-tight">ShortFlow</span>
          <button
            type="button"
            onClick={onOpenUpdate}
            className="text-[10px] px-1.5 py-0.5 rounded border opacity-75 hover:opacity-100 transition-opacity"
            style={{ borderColor: 'var(--border-main)' }}
            title={`App Version (v${version}): Click to check for updates or view release info`}
          >
            v{version}
          </button>
        </div>

        {oauth.needsReconnect && onReconnectDrive ? (
          <button
            type="button"
            disabled={connectingDrive}
            onClick={onReconnectDrive}
            className="flex items-center gap-1.5 text-[11px] px-2 py-1 rounded-lg border border-amber-500/50 bg-amber-500/15 text-amber-300 font-medium hover:opacity-90 disabled:opacity-50"
            title={
              oauth.authError
                ? `Reconnect Drive: ${oauth.authError}`
                : 'Reconnect Drive: Google Drive authorization expired — click to sign in again'
            }
          >
            <RefreshCw size={12} className={connectingDrive ? 'animate-spin shrink-0' : 'shrink-0'} />
            <span className="w-1.5 h-1.5 rounded-full bg-amber-400 shrink-0" />
          </button>
        ) : (
          <button
            type="button"
            onClick={onJumpToSetup}
            className="hidden sm:flex items-center gap-1.5 text-[11px] px-2 py-1 rounded-lg border hover:opacity-85 transition-opacity"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            title={`Google Drive: ${
              driveConnected
                ? `Connected to ${driveRootName} (click for Setup & Drive)`
                : oauth.hasClientSecret
                  ? 'Sign in needed (click to connect Drive)'
                  : 'Setup needed (click to import client_secret.json)'
            }`}
          >
            <span
              className={`w-2 h-2 rounded-full ${
                driveConnected
                  ? 'bg-emerald-400'
                  : oauth.hasClientSecret
                    ? 'bg-amber-400'
                    : 'bg-zinc-400'
              }`}
            />
            <Cloud size={12} style={{ color: 'var(--text-muted)' }} />
            <span className="truncate max-w-[120px]">
              {driveConnected
                ? driveRootName
                : oauth.hasClientSecret
                  ? 'Connect'
                  : 'Setup'}
            </span>
          </button>
        )}
      </div>

      {/* Center: Seamless Live Activity Pill */}
      <div className="no-drag relative flex items-center justify-center min-w-0" ref={popoverRef}>
        <button
          type="button"
          onClick={() => setPopoverOpen((o) => !o)}
          className="flex items-center gap-2 px-3 py-1 rounded-full border text-[11px] transition-colors max-w-[360px]"
          style={{
            background: running.length > 0 ? 'var(--accent-soft)' : 'var(--bg-card)',
            borderColor: running.length > 0 ? 'var(--accent)' : 'var(--border-main)',
          }}
          title="Background Tasks: View active Drive syncs, video downloads, and AI runs"
        >
          {lead ? (
            <>
              {renderTaskIcon(lead)}
              <span className="truncate font-medium">
                {lead.status === 'done' ? lead.detail || lead.title : lead.title}
              </span>
              {lead.progress >= 0 && lead.status === 'running' && (
                <span className="text-[10px] font-mono opacity-80 shrink-0">
                  {lead.progress}%
                </span>
              )}
              {running.length > 1 && (
                <span
                  className="text-[10px] px-1.5 rounded-full font-semibold shrink-0"
                  style={{ background: 'var(--bg-muted)' }}
                >
                  +{running.length - 1}
                </span>
              )}
            </>
          ) : (
            <>
              <Activity size={12} style={{ color: 'var(--text-muted)' }} />
              <span style={{ color: 'var(--text-muted)' }} className="truncate">
                {driveConnected
                  ? lastSyncedAt
                    ? 'Drive synced · Idle'
                    : 'Drive ready · Click Sync'
                  : oauth.hasClientSecret
                    ? 'Ready to connect Drive'
                    : 'Complete Drive setup'}
              </span>
            </>
          )}
        </button>

        {popoverOpen && (
          <div
            className="absolute top-full mt-2 w-80 rounded-xl border shadow-2xl p-2.5 z-50 text-xs"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div
              className="flex items-center justify-between pb-2 mb-2 border-b"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="font-semibold">Background Tasks</span>
              <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                {running.length} active
              </span>
            </div>

            {safeTasks.length === 0 ? (
              <div className="py-5 text-center text-[11px]" style={{ color: 'var(--text-muted)' }}>
                No background downloads, Drive syncs, or agent runs yet.
              </div>
            ) : (
              <div className="space-y-1.5 max-h-64 overflow-y-auto pr-0.5">
                {safeTasks.map((t) => (
                  <div
                    key={t.id}
                    className="p-2 rounded-lg border"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <button
                        type="button"
                        onClick={() => {
                          if (t.stage === 'settings') {
                            onOpenSettings();
                            setPopoverOpen(false);
                            return;
                          }
                          if (t.shortId || t.stage === 'obs' || t.stage === 'assets' || t.stage === 'skills') {
                            onJumpToTask(mapTaskStage(t.stage), t.shortId);
                            setPopoverOpen(false);
                          }
                        }}
                        className="flex items-center gap-1.5 min-w-0 text-left hover:opacity-80"
                      >
                        {renderTaskIcon(t)}
                        <span className="font-medium truncate">{t.title}</span>
                      </button>
                      {t.status === 'running' && t.cancellable && (
                        <button
                          type="button"
                          onClick={() => onCancelTask(t.id)}
                          className="p-1 rounded-lg hover:bg-white/[0.08] text-rose-400 shrink-0 transition-colors"
                          title="Cancel Task: Stop this background operation"
                        >
                          <X size={11} />
                        </button>
                      )}
                    </div>
                    {(t.detail || t.error) && (
                      <div
                        className="mt-1 text-[11px] truncate"
                        style={{ color: t.error ? '#f87171' : 'var(--text-muted)' }}
                      >
                        {t.error || t.detail}
                      </div>
                    )}
                    {t.status === 'running' && t.progress >= 0 && (
                      <div
                        className="mt-1.5 h-1 rounded-full overflow-hidden"
                        style={{ background: 'var(--bg-muted)' }}
                      >
                        <div
                          className="h-full transition-all"
                          style={{ width: `${t.progress}%`, background: 'var(--accent)' }}
                        />
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </div>

      {/* Right: Upload + Sync + Agent + Theme + Settings + Window Chrome */}
      <div className="no-drag flex items-center gap-1 shrink-0">
        {driveConnected && (
          <>
            <button
              type="button"
              onClick={onOpenUpload}
              className="flex items-center justify-center px-2.5 py-1.5 rounded-lg text-[11px] font-medium text-white hover:opacity-90"
              style={{ background: 'var(--accent)' }}
              title="Upload: Upload local videos or assets to any Google Drive folder"
            >
              <Upload size={12} />
            </button>

            <button
              type="button"
              disabled={syncing}
              onClick={onSyncDrive}
              className="flex items-center justify-center px-2.5 py-1.5 rounded-lg border text-[11px] hover:opacity-85 disabled:opacity-50"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              title="Sync Pipeline: Refresh Shorts, Drafts, and To Be Uploaded folders from Google Drive"
            >
              <RefreshCw size={12} className={syncing ? 'animate-spin' : ''} />
            </button>
          </>
        )}

        <button
          type="button"
          onClick={onOpenSettings}
          className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border text-[11px] hover:opacity-85"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          title={`Active AI Agent: ${activeAgent?.id || 'agy'} (${
            activeAgent?.available ? 'ready on PATH' : 'not found'
          }) — click to configure`}
        >
          <Bot size={12} style={{ color: 'var(--accent)' }} />
          <span
            className={`w-1.5 h-1.5 rounded-full ${
              activeAgent?.available ? 'bg-emerald-400' : 'bg-amber-400'
            }`}
          />
        </button>

        {update?.updateAvailable && (
          <button
            type="button"
            onClick={onOpenUpdate}
            className="flex items-center gap-1 px-2 py-1.5 rounded-lg border text-[11px] font-medium text-emerald-300 bg-emerald-500/15 border-emerald-500/40 hover:opacity-90"
            title={`App Update (${update.tagName || `v${update.latestVersion}`}): Click to review and install new release`}
          >
            <ArrowUpCircle size={12} />
            <span className="tabular-nums">({update.tagName || `v${update.latestVersion}`})</span>
          </button>
        )}

        <button
          type="button"
          onClick={onCycleTheme}
          className="p-1.5 rounded-lg hover:bg-white/[0.08] transition-colors"
          title={`Theme (${theme}): Click to cycle Dark / Black / Purple / Light`}
        >
          {renderThemeIcon()}
        </button>

        <span className="mx-1 h-4 w-px" style={{ background: 'var(--border-main)' }} />

        <button
          type="button"
          onClick={onMinimize}
          className="p-1.5 rounded-lg hover:bg-white/[0.08] transition-colors"
          title="Minimize: Minimize window to taskbar"
        >
          <Minus size={13} />
        </button>
        <button
          type="button"
          onClick={onToggleMaximize}
          className="p-1.5 rounded-lg hover:bg-white/[0.08] transition-colors"
          title="Maximize / Restore: Toggle full window size"
        >
          <Square size={11} />
        </button>
        <button
          type="button"
          onClick={onClose}
          className="p-1.5 rounded-lg hover:bg-rose-500/20 hover:text-rose-400 transition-colors"
          title="Close: Exit ShortFlow"
        >
          <X size={13} />
        </button>
      </div>
    </header>
  );
}
