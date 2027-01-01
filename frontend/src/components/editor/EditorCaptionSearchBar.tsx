import React from 'react';
import { ArrowDown, ArrowUp, RotateCcw, X } from 'lucide-react';

export interface EditorCaptionSearchBarProps {
  searchInputRef: React.RefObject<HTMLInputElement | null>;
  searchQuery: string;
  setSearchQuery: (q: string) => void;
  replaceQuery: string;
  setReplaceQuery: (q: string) => void;
  caseSensitive: boolean;
  setCaseSensitive: (fn: (v: boolean) => boolean) => void;
  wholeWord: boolean;
  setWholeWord: (fn: (v: boolean) => boolean) => void;
  matchesOnly: boolean;
  setMatchesOnly: (fn: (v: boolean) => boolean) => void;
  matchCount: number;
  totalMatchCount: number;
  safeMatchCursor: number;
  hasUndo: boolean;
  onResetCursor: () => void;
  onFocusMatch: (idx: number) => void;
  onReplaceNext: () => void;
  onReplaceAll: () => void;
  onUndo: () => void;
  onClose: () => void;
}

export function EditorCaptionSearchBar({
  searchInputRef,
  searchQuery,
  setSearchQuery,
  replaceQuery,
  setReplaceQuery,
  caseSensitive,
  setCaseSensitive,
  wholeWord,
  setWholeWord,
  matchesOnly,
  setMatchesOnly,
  matchCount,
  totalMatchCount,
  safeMatchCursor,
  hasUndo,
  onResetCursor,
  onFocusMatch,
  onReplaceNext,
  onReplaceAll,
  onUndo,
  onClose,
}: EditorCaptionSearchBarProps) {
  return (
    <div
      className="px-2.5 py-1.5 border-b space-y-1 text-[10px] shrink-0"
      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
    >
      <div className="flex items-center gap-1 flex-wrap">
        <input
          ref={searchInputRef}
          type="text"
          value={searchQuery}
          onChange={(e) => {
            setSearchQuery(e.target.value);
            onResetCursor();
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              onFocusMatch(safeMatchCursor + (e.shiftKey ? -1 : 1));
            } else if (e.key === 'Escape') {
              onClose();
            }
          }}
          placeholder="Find in captions..."
          className="flex-1 min-w-[110px] px-1.5 py-0.5 rounded border text-[10px] outline-none"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
        />
        <button
          type="button"
          onClick={() => {
            setCaseSensitive((v) => !v);
            onResetCursor();
          }}
          className="px-1.5 py-0.5 rounded border font-mono text-[9px] cursor-pointer"
          style={{
            borderColor: caseSensitive ? 'var(--accent)' : 'var(--border-main)',
            color: caseSensitive ? 'var(--accent)' : 'var(--text-muted)',
          }}
        >
          Aa
        </button>
        <button
          type="button"
          onClick={() => {
            setWholeWord((v) => !v);
            onResetCursor();
          }}
          className="px-1.5 py-0.5 rounded border font-mono text-[9px] cursor-pointer"
          style={{
            borderColor: wholeWord ? 'var(--accent)' : 'var(--border-main)',
            color: wholeWord ? 'var(--accent)' : 'var(--text-muted)',
          }}
        >
          W
        </button>
        <span className="font-mono text-[9px]" style={{ color: 'var(--text-muted)' }}>
          {searchQuery ? `${matchCount > 0 ? safeMatchCursor + 1 : 0}/${matchCount}` : '0/0'}
        </span>
        <button
          type="button"
          disabled={matchCount === 0}
          onClick={() => onFocusMatch(safeMatchCursor - 1)}
          className="p-0.5 rounded border disabled:opacity-40 cursor-pointer"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <ArrowUp size={10} />
        </button>
        <button
          type="button"
          disabled={matchCount === 0}
          onClick={() => onFocusMatch(safeMatchCursor + 1)}
          className="p-0.5 rounded border disabled:opacity-40 cursor-pointer"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <ArrowDown size={10} />
        </button>
        <button
          type="button"
          onClick={onClose}
          className="p-0.5 rounded border cursor-pointer"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <X size={10} />
        </button>
      </div>
      <div className="flex items-center gap-1 flex-wrap">
        <input
          type="text"
          value={replaceQuery}
          onChange={(e) => setReplaceQuery(e.target.value)}
          placeholder="Replace with..."
          className="flex-1 min-w-[110px] px-1.5 py-0.5 rounded border text-[10px] outline-none"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
        />
        <button
          type="button"
          onClick={() => setMatchesOnly((v) => !v)}
          className="px-1.5 py-0.5 rounded border text-[9px] cursor-pointer"
          style={{
            borderColor: matchesOnly ? 'var(--accent)' : 'var(--border-main)',
            color: matchesOnly ? 'var(--accent)' : 'var(--text-muted)',
          }}
        >
          Matches Only
        </button>
        <button
          type="button"
          disabled={matchCount === 0}
          onClick={onReplaceNext}
          className="px-1.5 py-0.5 rounded border text-[10px] font-medium disabled:opacity-40 cursor-pointer"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-main)' }}
        >
          Replace
        </button>
        <button
          type="button"
          disabled={totalMatchCount === 0}
          onClick={onReplaceAll}
          className="px-2 py-0.5 rounded text-[10px] font-semibold disabled:opacity-40 cursor-pointer"
          style={{ background: 'var(--accent)', color: '#111' }}
        >
          Replace All ({totalMatchCount})
        </button>
        {hasUndo && (
          <button
            type="button"
            onClick={onUndo}
            className="px-1.5 py-0.5 rounded border text-[9px] inline-flex items-center gap-0.5 cursor-pointer"
            style={{ borderColor: 'var(--border-main)' }}
          >
            <RotateCcw size={9} /> Undo
          </button>
        )}
      </div>
    </div>
  );
}
