import React from 'react';
import type { EditorCaptionBaseline } from '../../types';

export interface EditorCaptionBaselineBarProps {
  baseline: EditorCaptionBaseline;
  onUpdate: (next: EditorCaptionBaseline) => Promise<void>;
}

const BASELINE_FONTS = ['Montserrat ExtraBold', 'Montserrat', 'Inter', 'Anton', 'Oswald'];

export function EditorCaptionBaselineBar({ baseline, onUpdate }: EditorCaptionBaselineBarProps) {
  const activeFont = (baseline.font || '').trim();
  const fontOptions = activeFont && !BASELINE_FONTS.includes(activeFont)
    ? [activeFont, ...BASELINE_FONTS]
    : BASELINE_FONTS;
  return (
    <div
      className="px-2.5 py-1 border-b flex items-center gap-2 flex-wrap text-[9px] shrink-0"
      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
      title="Global Static Baseline for normal captions (non-expressive lines)"
    >
      <span className="font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
        Static:
      </span>
      <select
        value={activeFont || 'Montserrat ExtraBold'}
        onChange={(e) => void onUpdate({ ...baseline, font: e.target.value })}
        className="px-1 py-0.5 rounded border text-[9px] outline-none"
        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
        title="Static caption font"
      >
        {fontOptions.map((f) => (
          <option key={f} value={f}>{f}</option>
        ))}
      </select>
      <label className="inline-flex items-center gap-1 cursor-pointer" title="Static main text color">
        <span style={{ color: 'var(--text-muted)' }}>Text</span>
        <input
          type="color"
          value={baseline.primaryColor}
          onChange={(e) => void onUpdate({ ...baseline, primaryColor: e.target.value })}
          className="w-4 h-4 p-0 border-0 rounded cursor-pointer bg-transparent"
        />
      </label>
      <label className="inline-flex items-center gap-1 cursor-pointer" title="Static highlight word color">
        <span style={{ color: 'var(--text-muted)' }}>Hi</span>
        <input
          type="color"
          value={baseline.accentColor}
          onChange={(e) => void onUpdate({ ...baseline, accentColor: e.target.value })}
          className="w-4 h-4 p-0 border-0 rounded cursor-pointer bg-transparent"
        />
      </label>
      <select
        value={baseline.highlightRule}
        onChange={(e) => void onUpdate({ ...baseline, highlightRule: e.target.value })}
        className="px-1 py-0.5 rounded border text-[9px] outline-none"
        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
        title="Active word highlight style (no popup)"
      >
        <option value="karaoke">Word Color</option>
        <option value="firstWord">First Word</option>
        <option value="none">No Highlight</option>
      </select>
      <label className="inline-flex items-center gap-1 cursor-pointer" title="Highlight active word with solid pill">
        <input
          type="checkbox"
          checked={Boolean(baseline.highlightPill)}
          onChange={(e) => void onUpdate({ ...baseline, highlightPill: e.target.checked })}
          className="accent-[var(--accent)]"
        />
        <span>Pill</span>
      </label>
      <select
        value={baseline.teammateSide}
        onChange={(e) => void onUpdate({ ...baseline, teammateSide: e.target.value })}
        className="px-1 py-0.5 rounded border text-[9px] outline-none ml-auto"
        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
        title="Teammate captions lane"
      >
        <option value="sides">TM Sides</option>
        <option value="off">Hide TM</option>
      </select>
      <label className="inline-flex items-center gap-1 cursor-pointer" title="Teammate caption color">
        <input
          type="color"
          value={baseline.teammateColor}
          onChange={(e) => void onUpdate({ ...baseline, teammateColor: e.target.value })}
          className="w-4 h-4 p-0 border-0 rounded cursor-pointer bg-transparent"
        />
      </label>
    </div>
  );
}
