import { useEffect, useRef, useState, type ReactNode } from 'react';
import {
  CheckCircle2,
  Download,
  MoreHorizontal,
  RefreshCw,
  Search,
  Square,
  Trash2,
  Upload,
} from 'lucide-react';
import type { TaskItem } from '../types';

export interface SyncPageHeaderProps {
  icon: ReactNode;
  title: string;
  subtitle: string;
  driveScanned?: boolean;
  refreshing?: boolean;
  rescanDisabled?: boolean;
  rescanTitle?: string;
  onRescan: () => void;
  secondaryActions?: ReactNode;
  runningTask?: TaskItem;
  onCancelTask?: (id: string) => void;
  pullCount?: number | string;
  pullDisabled?: boolean;
  pullTitle?: string;
  onPull?: () => void;
  pushCount?: number | string;
  pushDisabled?: boolean;
  pushTitle?: string;
  onPush: () => void;
  pushIcon?: ReactNode;
  extraPrimary?: ReactNode;
}

export function SyncPageHeader({
  icon,
  title,
  subtitle,
  driveScanned,
  refreshing,
  rescanDisabled,
  rescanTitle,
  onRescan,
  secondaryActions,
  runningTask,
  onCancelTask,
  pullCount,
  pullDisabled,
  pullTitle,
  onPull,
  pushCount,
  pushDisabled,
  pushTitle,
  onPush,
  pushIcon,
  extraPrimary,
}: SyncPageHeaderProps) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex items-center gap-2.5 min-w-0">
        <div
          className="w-9 h-9 rounded-xl flex items-center justify-center shrink-0"
          style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
        >
          {icon}
        </div>
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-sm font-semibold">{title}</h1>
            <span
              className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${
                driveScanned
                  ? 'bg-emerald-500/15 text-emerald-400'
                  : 'bg-amber-500/15 text-amber-400'
              }`}
            >
              {driveScanned ? 'Live Local ↔ Drive' : 'Offline Local Scan'}
            </span>
            {refreshing && (
              <span className="text-[10px] px-2 py-0.5 rounded-full bg-sky-500/15 text-sky-300 animate-pulse">
                Checking Drive...
              </span>
            )}
          </div>
          <p className="text-[11px] truncate" style={{ color: 'var(--text-muted)' }}>
            {subtitle}
          </p>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          disabled={rescanDisabled}
          onClick={onRescan}
          title={rescanTitle || 'Rescan: Refresh local files and Google Drive sync state'}
          className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 disabled:opacity-45"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <RefreshCw size={12} className={refreshing ? 'animate-spin' : ''} />
        </button>

        {secondaryActions}

        {runningTask && onCancelTask ? (
          <button
            type="button"
            onClick={() => onCancelTask(runningTask.id)}
            title="Stop Task: Cancel the active sync or AI task"
            className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-rose-600 text-white text-[11px] font-semibold hover:opacity-90"
          >
            <Square size={11} />
            <span>({runningTask.progress >= 0 ? `${runningTask.progress}%` : '...'})</span>
          </button>
        ) : (
          <>
            {pullCount !== undefined && onPull && (
              <button
                type="button"
                disabled={pullDisabled}
                onClick={onPull}
                title={pullTitle || 'Pull Drive: Download missing or updated files from Google Drive'}
                className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 text-sky-300 text-[11px] font-semibold hover:opacity-90 disabled:opacity-45"
              >
                <Download size={12} />
                <span className="tabular-nums">({pullCount})</span>
              </button>
            )}

            <button
              type="button"
              disabled={pushDisabled}
              onClick={onPush}
              title={pushTitle || 'Push Local: Upload local changes to Google Drive'}
              className={`flex items-center gap-1 px-2.5 py-1.5 rounded-lg text-[11px] font-semibold hover:opacity-90 disabled:opacity-45 ${
                extraPrimary ? 'border' : 'text-white'
              }`}
              style={
                extraPrimary
                  ? { background: 'var(--bg-card)', borderColor: 'var(--border-main)' }
                  : { background: 'var(--accent)' }
              }
            >
              {pushIcon ?? <Upload size={12} />}
              {pushCount !== undefined && <span className="tabular-nums">({pushCount})</span>}
            </button>

            {extraPrimary}
          </>
        )}
      </div>
    </div>
  );
}

export interface SyncRowMenuItem {
  label: string;
  icon?: ReactNode;
  onClick: () => void;
  disabled?: boolean;
  danger?: boolean;
  hidden?: boolean;
}

export function SyncRowMenu({
  items,
  disabled,
  title = 'More actions',
}: {
  items: SyncRowMenuItem[];
  disabled?: boolean;
  title?: string;
}) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const visibleItems = items.filter((it) => !it.hidden);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    window.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  }, [open]);

  if (visibleItems.length === 0) return null;

  return (
    <div ref={rootRef} className="relative shrink-0" onClick={(e) => e.stopPropagation()}>
      <button
        type="button"
        disabled={disabled}
        onClick={() => setOpen((v) => !v)}
        title={title}
        className="p-1.5 rounded-lg hover:bg-white/[0.08] disabled:opacity-40 transition-colors"
        style={{ color: 'var(--text-muted)' }}
      >
        <MoreHorizontal size={14} />
      </button>

      {open && (
        <div
          className="absolute right-0 top-full mt-1 z-50 min-w-[195px] rounded-xl border p-1 shadow-2xl space-y-0.5 text-[11px]"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          {visibleItems.map((it) => (
            <button
              key={it.label}
              type="button"
              disabled={it.disabled}
              onClick={() => {
                setOpen(false);
                it.onClick();
              }}
              className={`w-full flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-left hover:bg-white/[0.06] disabled:opacity-40 transition-colors ${
                it.danger ? 'text-rose-300' : ''
              }`}
            >
              {it.icon && <span className="shrink-0 opacity-85">{it.icon}</span>}
              <span className="truncate">{it.label}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

export interface SyncFilterOption<T extends string> {
  id: T;
  label: string;
}

export function SyncFilterBar<T extends string>({
  options,
  activeFilter,
  onSelectFilter,
  search,
  onSearchChange,
  searchPlaceholder,
  trailingExtra,
}: {
  options: SyncFilterOption<T>[];
  activeFilter: T;
  onSelectFilter: (next: T) => void;
  search: string;
  onSearchChange: (next: string) => void;
  searchPlaceholder: string;
  trailingExtra?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
        {options.map((tab) => (
          <button
            key={tab.id}
            type="button"
            onClick={() => onSelectFilter(tab.id)}
            className="px-2.5 py-1 rounded-full border transition-colors"
            style={{
              background: activeFilter === tab.id ? 'var(--accent-soft)' : 'var(--bg-card)',
              borderColor: activeFilter === tab.id ? 'var(--accent)' : 'var(--border-main)',
              color: activeFilter === tab.id ? 'var(--accent)' : 'var(--text-main)',
            }}
          >
            {tab.label}
          </button>
        ))}
      </div>

      <div className="flex flex-wrap items-center gap-2 w-full sm:w-auto">
        {trailingExtra}
        <div className="relative flex-1 sm:w-64">
          <Search
            size={12}
            className="absolute left-2.5 top-1/2 -translate-y-1/2"
            style={{ color: 'var(--text-muted)' }}
          />
          <input
            type="text"
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder={searchPlaceholder}
            className="w-full pl-7 pr-3 py-1.5 rounded-lg border outline-none text-[11px]"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          />
        </div>
      </div>
    </div>
  );
}

export function SyncBatchToolbar({
  selectedCount,
  itemNoun = 'item(s)',
  busy,
  canPull,
  canPush,
  canTrash,
  onClear,
  onPullSelected,
  onPushSelected,
  onTrashSelected,
  extraActions,
}: {
  selectedCount: number;
  itemNoun?: string;
  busy: boolean;
  canPull: boolean;
  canPush: boolean;
  canTrash: boolean;
  onClear: () => void;
  onPullSelected: () => void;
  onPushSelected: () => void;
  onTrashSelected: () => void;
  extraActions?: ReactNode;
}) {
  if (selectedCount <= 0) return null;

  return (
    <div
      className="rounded-xl border px-4 py-2.5 flex flex-wrap items-center justify-between gap-2"
      style={{ background: 'var(--accent-soft)', borderColor: 'var(--accent)' }}
    >
      <div className="flex items-center gap-2 font-semibold">
        <CheckCircle2 size={14} style={{ color: 'var(--accent)' }} />
        <span>
          {selectedCount} {itemNoun} selected
        </span>
        <button
          type="button"
          onClick={onClear}
          className="text-[11px] underline font-normal opacity-80 hover:opacity-100"
        >
          Clear
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        {extraActions}
        {canPull && (
          <button
            type="button"
            disabled={busy}
            onClick={onPullSelected}
            className="flex items-center gap-1 px-2.5 py-1 rounded-lg border border-sky-500/40 bg-sky-500/15 text-sky-300 text-[11px]"
          >
            <Download size={11} /> Pull Selected
          </button>
        )}
        {canPush && (
          <button
            type="button"
            disabled={busy}
            onClick={onPushSelected}
            className="flex items-center gap-1 px-2.5 py-1 rounded-lg text-white text-[11px]"
            style={{ background: 'var(--accent)' }}
          >
            <Upload size={11} /> Push Selected
          </button>
        )}
        {canTrash && (
          <button
            type="button"
            disabled={busy}
            onClick={onTrashSelected}
            className="flex items-center gap-1 px-2.5 py-1 rounded-lg border border-rose-500/40 bg-rose-500/15 text-rose-300 text-[11px]"
          >
            <Trash2 size={11} /> Trash Selected
          </button>
        )}
      </div>
    </div>
  );
}
