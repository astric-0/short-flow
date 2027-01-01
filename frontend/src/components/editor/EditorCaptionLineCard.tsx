import React from 'react';
import {
  Loader2,
  Pause,
  Play,
  RotateCcw,
  Scissors,
  Sparkles,
  WrapText,
  X,
} from 'lucide-react';
import type { ClipCaptionLine } from '../../types';
import { fmtTime } from './helpers';

export interface EditorCaptionLineCardProps {
  line: ClipCaptionLine;
  idx: number;
  lineKey: string;
  active: boolean;
  isFocusedMatch: boolean;
  isSearchMatch: boolean;
  ccSearchOpen: boolean;
  playingThisLine: boolean;
  reexpressingThisLine: boolean;
  isCaptionBusy: boolean;
  captionsEnabled?: boolean;
  baselinePrimary: string;
  baselineAccent: string;
  lineRef: (el: HTMLDivElement | null) => void;
  onAudition: () => void;
  onSeek: () => void;
  onChangeLine: (patch: Partial<ClipCaptionLine>) => void;
  onSplitLine: () => void;
  onReexpressLine: () => void;
  onDeleteLine: () => void;
}

const SPEAKER_OPTIONS = ['You', 'TM1', 'TM2'];

export function EditorCaptionLineCard({
  line,
  lineKey,
  active,
  isFocusedMatch,
  isSearchMatch,
  ccSearchOpen,
  playingThisLine,
  reexpressingThisLine,
  isCaptionBusy,
  captionsEnabled = true,
  baselinePrimary,
  baselineAccent,
  lineRef,
  onAudition,
  onSeek,
  onChangeLine,
  onSplitLine,
  onReexpressLine,
  onDeleteLine,
}: EditorCaptionLineCardProps) {
  const isUnclear = Boolean(line.unclear);
  const isExpressive = Boolean(line.expression);
  const isMultiline = Boolean(line.multiline || line.expression?.multiline || line.text.includes('\n'));
  const speakerVal = line.speaker || 'You';
  const speakerChoices = SPEAKER_OPTIONS.includes(speakerVal)
    ? SPEAKER_OPTIONS
    : [...SPEAKER_OPTIONS, speakerVal];

  const canSplit = line.text.trim().split(/\s+/).filter(Boolean).length >= 2;

  return (
    <div
      ref={lineRef}
      key={lineKey}
      className="rounded-lg px-2 py-1.5 text-[11px] border space-y-1"
      style={{
        background: active
          ? 'var(--accent-soft)'
          : isFocusedMatch
            ? 'rgba(56, 189, 248, 0.08)'
            : isUnclear
              ? 'rgba(245, 158, 11, 0.08)'
              : 'var(--bg-card)',
        borderColor:
          active || isFocusedMatch
            ? 'var(--accent)'
            : isSearchMatch && ccSearchOpen
              ? 'rgba(56, 189, 248, 0.5)'
              : isUnclear
                ? 'rgba(245, 158, 11, 0.55)'
                : isExpressive
                  ? 'rgba(168, 85, 247, 0.45)'
                  : 'var(--border-main)',
      }}
    >
      {/* Row 1: Audition, Timings, Speaker, Mode Badge, Unclear & Delete */}
      <div className="flex items-center gap-1 flex-wrap">
        <button
          type="button"
          onClick={onAudition}
          className="p-0.5 rounded border hover:opacity-85 shrink-0 cursor-pointer"
          style={{
            background: playingThisLine ? 'var(--accent-soft)' : 'var(--bg-app)',
            borderColor: playingThisLine ? 'var(--accent)' : 'var(--border-main)',
            color: playingThisLine ? 'var(--accent)' : 'var(--text-muted)',
          }}
          title={playingThisLine ? 'Pause line audition' : `Play [${fmtTime(line.startSec)}..${fmtTime(line.endSec)}]`}
        >
          {playingThisLine ? <Pause size={9} /> : <Play size={9} />}
        </button>

        <button
          type="button"
          onClick={onSeek}
          className="font-mono text-[10px] shrink-0 hover:underline cursor-pointer"
          style={{ color: 'var(--accent)' }}
          title="Seek player to caption start"
        >
          {fmtTime(line.startSec)}
        </button>

        <input
          type="number"
          step={0.1}
          value={line.startSec}
          onChange={(e) => {
            const val = Number(e.target.value);
            if (Number.isFinite(val)) onChangeLine({ startSec: Math.max(0, val) });
          }}
          className="w-11 px-1 py-0.5 rounded border font-mono text-[9px] outline-none"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          title="Start (s)"
        />
        <span className="text-[9px]" style={{ color: 'var(--text-muted)' }}>–</span>
        <input
          type="number"
          step={0.1}
          value={line.endSec}
          onChange={(e) => {
            const val = Number(e.target.value);
            if (Number.isFinite(val)) onChangeLine({ endSec: Math.max(line.startSec + 0.1, val) });
          }}
          className="w-11 px-1 py-0.5 rounded border font-mono text-[9px] outline-none"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          title="End (s)"
        />

        <select
          value={speakerVal}
          onChange={(e) => onChangeLine({ speaker: e.target.value })}
          className="px-1 py-0.5 rounded border text-[9px] font-medium outline-none"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-main)' }}
          title="Speaker lane (You = center, TM1/TM2 = sides)"
        >
          {speakerChoices.map((sp) => (
            <option key={sp} value={sp}>{sp}</option>
          ))}
        </select>

        {isExpressive ? (
          <span
            className="px-1.5 py-0.5 rounded border text-[9px] font-semibold bg-purple-500/15 border-purple-400/45 text-purple-200 truncate max-w-[110px]"
            title={line.expression?.rationale || 'Dynamic comic/editorial expression'}
          >
            {line.emotion || line.expression?.emotion || 'expressive'}
          </span>
        ) : (
          <span
            className="px-1.5 py-0.5 rounded border text-[9px]"
            style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)', background: 'var(--bg-app)' }}
            title="Uses project Static Baseline"
          >
            static
          </span>
        )}

        <div className="ml-auto flex items-center gap-1">
          <button
            type="button"
            onClick={() => onChangeLine({ unclear: !isUnclear })}
            className={`px-1.5 py-0.5 rounded border text-[9px] font-medium cursor-pointer ${
              isUnclear
                ? 'border-amber-400/55 bg-amber-500/20 text-amber-300'
                : 'opacity-55 hover:opacity-100'
            }`}
            style={
              isUnclear
                ? undefined
                : { borderColor: 'var(--border-main)', color: 'var(--text-muted)' }
            }
            title={isUnclear ? 'Marked unclear (click to clear)' : 'Flag line as unclear'}
          >
            {isUnclear ? '? Unclear' : '?'}
          </button>
          <button
            type="button"
            onClick={onDeleteLine}
            className="p-0.5 hover:text-rose-400 cursor-pointer"
            title="Delete caption line"
          >
            <X size={11} />
          </button>
        </div>
      </div>

      {/* Row 2: Text Editor (single-line input or multiline textarea) */}
      {isMultiline ? (
        <textarea
          rows={2}
          value={line.text}
          onChange={(e) => onChangeLine({ text: e.target.value, unclear: false, multiline: true })}
          placeholder="Line 1&#10;Line 2"
          className="w-full px-1.5 py-1 rounded border text-[11px] outline-none resize-none leading-snug"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
        />
      ) : (
        <input
          type="text"
          value={line.text}
          onChange={(e) => onChangeLine({ text: e.target.value, unclear: false })}
          className="w-full px-1.5 py-1 rounded border text-[11px] outline-none"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
        />
      )}

      {/* Row 3: Static vs Dynamic Re-express, Per-Line Static Colors, Multiline, Split */}
      <div className="flex items-center gap-1.5 flex-wrap text-[9px]">
        {isExpressive ? (
          <button
            type="button"
            disabled={isCaptionBusy}
            onClick={() => onChangeLine({ expression: null, emotion: '', effect: '' })}
            className="px-1.5 py-0.5 rounded border inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-40 cursor-pointer"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
            title="Revert this line back to Static Baseline"
          >
            <RotateCcw size={9} /> Use Static
          </button>
        ) : (
          <div className="inline-flex items-center gap-1">
            <label className="inline-flex items-center gap-0.5 cursor-pointer" title="Per-line Static text color override">
              <span style={{ color: 'var(--text-muted)' }}>Text</span>
              <input
                type="color"
                value={line.staticColor || baselinePrimary}
                onChange={(e) => onChangeLine({ staticColor: e.target.value })}
                className="w-4 h-4 p-0 border-0 rounded cursor-pointer bg-transparent"
              />
            </label>
            <label className="inline-flex items-center gap-0.5 cursor-pointer" title="Per-line Static highlight color override">
              <span style={{ color: 'var(--text-muted)' }}>Hi</span>
              <input
                type="color"
                value={line.staticAccentColor || baselineAccent}
                onChange={(e) => onChangeLine({ staticAccentColor: e.target.value })}
                className="w-4 h-4 p-0 border-0 rounded cursor-pointer bg-transparent"
              />
            </label>
            {(line.staticColor || line.staticAccentColor) && (
              <button
                type="button"
                onClick={() => onChangeLine({ staticColor: '', staticAccentColor: '' })}
                className="px-1 py-0.5 rounded border opacity-75 hover:opacity-100 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                title="Reset per-line colors to global Static Baseline"
              >
                Reset
              </button>
            )}
          </div>
        )}

        <button
          type="button"
          disabled={!captionsEnabled || isCaptionBusy || reexpressingThisLine}
          onClick={onReexpressLine}
          className="px-1.5 py-0.5 rounded border inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-40 cursor-pointer"
          style={{
            borderColor: 'rgba(168, 85, 247, 0.45)',
            background: 'rgba(168, 85, 247, 0.12)',
            color: '#e9d5ff',
          }}
          title={
            !captionsEnabled
              ? 'Captions are off in Edit Scope — enable CC to generate expressions'
              : 'Pull moment clip around this line & generate a fresh Spider-Verse-inspired expression'
          }
        >
          {reexpressingThisLine ? <Loader2 size={9} className="animate-spin" /> : <Sparkles size={9} />}
          {reexpressingThisLine ? 'Styling…' : isExpressive ? 'Re-express' : 'Make Expressive'}
        </button>

        <button
          type="button"
          onClick={() => {
            if (!isMultiline && !line.text.includes('\n')) {
              const words = line.text.trim().split(/\s+/);
              const nextTxt =
                words.length >= 2
                  ? `${words.slice(0, Math.ceil(words.length / 2)).join(' ')}\n${words.slice(Math.ceil(words.length / 2)).join(' ')}`
                  : line.text;
              onChangeLine({ multiline: true, text: nextTxt });
            } else {
              onChangeLine({
                multiline: false,
                text: line.text.replace(/\n+/g, ' '),
                expression: line.expression ? { ...line.expression, multiline: false } : line.expression,
              });
            }
          }}
          className="px-1.5 py-0.5 rounded border inline-flex items-center gap-1 hover:opacity-85 cursor-pointer"
          style={{
            borderColor: isMultiline ? 'var(--accent)' : 'var(--border-main)',
            background: isMultiline ? 'var(--accent-soft)' : 'var(--bg-app)',
            color: isMultiline ? 'var(--accent)' : 'var(--text-muted)',
          }}
          title="Toggle multiline caption break"
        >
          <WrapText size={9} /> Multiline
        </button>

        <button
          type="button"
          disabled={!canSplit}
          onClick={onSplitLine}
          className="px-1.5 py-0.5 rounded border inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-40 cursor-pointer"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
          title={canSplit ? 'Split into two separate timed caption lines' : 'Need at least 2 words to split'}
        >
          <Scissors size={9} /> Split
        </button>
      </div>
    </div>
  );
}
