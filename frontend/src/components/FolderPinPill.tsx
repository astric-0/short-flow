import React from 'react';
import type { OBSFolderPin } from '../types';

interface FolderPinPillProps {
  effectivePin: OBSFolderPin;
  inheritedFrom?: string;
  disabled?: boolean;
  onChange: (nextPin: OBSFolderPin) => void;
}

const MODES: { id: '' | 'drive_only' | 'local_only'; label: string; tip: string }[] = [
  { id: '', label: '2-Way', tip: '2-Way Sync: monitor and sync differences across Local & Google Drive' },
  { id: 'drive_only', label: 'Drive Only', tip: 'Drive Only: silence missing-local warnings and allow freeing local space' },
  { id: 'local_only', label: 'Local Only', tip: 'Local Only: collapse folder and block uploads to Google Drive' },
];

export function FolderPinPill({
  effectivePin,
  inheritedFrom,
  disabled,
  onChange,
}: FolderPinPillProps) {
  const normalized: '' | 'drive_only' | 'local_only' =
    effectivePin === 'drive_only' || effectivePin === 'local_only' ? effectivePin : '';
  const isInherited = Boolean(inheritedFrom);

  return (
    <div
      className="inline-flex rounded-lg border overflow-hidden text-[10px]"
      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
      title={
        isInherited
          ? `Inherited from ${inheritedFrom} — click any segment to override just this folder`
          : 'Folder sync mode: 2-Way Sync, Drive Only, or Local Only'
      }
    >
      {MODES.map((mode) => {
        const active = normalized === mode.id;
        let bg = 'transparent';
        let color = 'var(--text-muted)';
        if (active) {
          if (mode.id === 'drive_only') {
            bg = isInherited ? 'rgba(56, 189, 248, 0.10)' : 'rgba(56, 189, 248, 0.18)';
            color = '#7dd3fc';
          } else if (mode.id === 'local_only') {
            bg = isInherited ? 'rgba(192, 132, 252, 0.10)' : 'rgba(192, 132, 252, 0.18)';
            color = '#d8b4fe';
          } else {
            bg = 'var(--accent-soft)';
            color = 'var(--accent)';
          }
        }
        return (
          <button
            key={mode.label}
            type="button"
            disabled={disabled}
            onClick={() => {
              if (!isInherited && normalized === mode.id) return;
              onChange(mode.id);
            }}
            title={mode.tip}
            className="px-2 py-0.5 font-medium transition-colors disabled:opacity-45"
            style={{ background: bg, color }}
          >
            {mode.label}
          </button>
        );
      })}
    </div>
  );
}
