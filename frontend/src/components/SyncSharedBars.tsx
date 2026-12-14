import React from 'react';
import {
  CheckCircle2,
  Download,
  Search,
  Trash2,
  Upload,
} from 'lucide-react';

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
}: {
  options: SyncFilterOption<T>[];
  activeFilter: T;
  onSelectFilter: (next: T) => void;
  search: string;
  onSearchChange: (next: string) => void;
  searchPlaceholder: string;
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

      <div className="relative w-full sm:w-64">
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
  extraActions?: React.ReactNode;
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
