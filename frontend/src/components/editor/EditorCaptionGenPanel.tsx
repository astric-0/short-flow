import React from 'react';
import { Loader2, Sparkles, Square, Subtitles } from 'lucide-react';
import type { EditorClipItem, EditorEditScope } from '../../types';
import { CAPTION_MODE_OPTIONS } from './helpers';

export interface EditorCaptionCheckboxesProps {
  scope: EditorEditScope;
  isAIRequiredDisabled: boolean;
  generatingCaptions: boolean;
  genExpressive: boolean;
  setGenExpressive: (v: boolean) => void;
  genComments: boolean;
  setGenComments: (v: boolean) => void;
}

export function EditorCaptionCheckboxes({
  scope,
  isAIRequiredDisabled,
  generatingCaptions,
  genExpressive,
  setGenExpressive,
  genComments,
  setGenComments,
}: EditorCaptionCheckboxesProps) {
  const exprDisabled = isAIRequiredDisabled || !scope.captions;
  const commentsDisabled = isAIRequiredDisabled || !scope.comments;
  return (
    <div className="space-y-1">
      <div className="flex items-center gap-3 flex-wrap text-[10px]">
        <label className={`inline-flex items-center gap-1.5 ${exprDisabled ? 'opacity-50' : 'cursor-pointer'}`}>
          <input
            type="checkbox"
            checked={!exprDisabled && genExpressive}
            disabled={exprDisabled || generatingCaptions}
            onChange={(e) => setGenExpressive(e.target.checked)}
            className="accent-[var(--accent)]"
          />
          <span>Generate Expressive Captions</span>
        </label>
        <label className={`inline-flex items-center gap-1.5 ${commentsDisabled ? 'opacity-50' : 'cursor-pointer'}`}>
          <input
            type="checkbox"
            checked={!commentsDisabled && genComments}
            disabled={commentsDisabled || generatingCaptions}
            onChange={(e) => setGenComments(e.target.checked)}
            className="accent-[var(--accent)]"
          />
          <span>Generate Editor&apos;s Comments</span>
        </label>
      </div>
      {(isAIRequiredDisabled || !scope.comments || !scope.captions) && (
        <div className="text-[9px]" style={{ color: 'var(--text-muted)' }}>
          {isAIRequiredDisabled
            ? "AI mode required for expressive emotion hotspots & editor's comments."
            : !scope.comments && !scope.captions
              ? "Captions & Editor's Comments are off in Edit Scope."
              : !scope.comments
                ? "Editor's Comments are off in Edit Scope — enable Comments to generate them."
                : 'Captions are off in Edit Scope — enable CC to generate expressive styles.'}
        </div>
      )}
    </div>
  );
}

export interface EditorCaptionEmptyStateProps {
  activeClip?: EditorClipItem;
  scope: EditorEditScope;
  genMode: string;
  setGenMode: (m: string) => void;
  genLang: string;
  setGenLang: (l: string) => void;
  whisperMissing: boolean;
  isAIRequiredDisabled: boolean;
  generatingCaptions: boolean;
  isCaptionBusy: boolean;
  cancelingCaptions: boolean;
  busyPctLabel: string;
  progressDetail?: string;
  genExpressive: boolean;
  setGenExpressive: (v: boolean) => void;
  genComments: boolean;
  setGenComments: (v: boolean) => void;
  onCancel: () => Promise<void>;
  onGenerate: () => void;
}

export function EditorCaptionEmptyState({
  activeClip,
  scope,
  genMode,
  setGenMode,
  genLang,
  setGenLang,
  whisperMissing,
  isAIRequiredDisabled,
  generatingCaptions,
  isCaptionBusy,
  cancelingCaptions,
  busyPctLabel,
  progressDetail,
  genExpressive,
  setGenExpressive,
  genComments,
  setGenComments,
  onCancel,
  onGenerate,
}: EditorCaptionEmptyStateProps) {
  return (
    <div className="rounded-lg border p-3 space-y-2.5 text-[11px]" style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}>
      <div className="space-y-0.5">
        <div className="font-semibold flex items-center gap-1.5">
          <Subtitles size={13} style={{ color: 'var(--accent)' }} />
          <span>Generate Captions, Expressions &amp; Comments</span>
        </div>
        <p className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
          Listen to clip audio + inspect moment clips so bland lines stay Static while emotional hotspots get Spider-Verse-inspired typography and contextual comments.
        </p>
      </div>
      {!activeClip ? (
        <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>Select or add a local video clip first.</div>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-1.5 text-[10px]">
            <label className="space-y-0.5">
              <span className="block text-[9px] uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>Mode</span>
              <select
                value={genMode}
                onChange={(e) => setGenMode(e.target.value)}
                disabled={generatingCaptions}
                className="w-full px-1.5 py-1 rounded border text-[10px] outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {CAPTION_MODE_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value} disabled={opt.value === 'whisper_only' && whisperMissing}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="space-y-0.5">
              <span className="block text-[9px] uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>Language</span>
              <select
                value={genLang}
                onChange={(e) => setGenLang(e.target.value)}
                disabled={generatingCaptions}
                className="w-full px-1.5 py-1 rounded border text-[10px] outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <option value="hinglish">Hinglish / Auto</option>
                <option value="en">English</option>
                <option value="hi">Hindi</option>
              </select>
            </label>
          </div>
          <EditorCaptionCheckboxes
            scope={scope}
            isAIRequiredDisabled={isAIRequiredDisabled}
            generatingCaptions={generatingCaptions}
            genExpressive={genExpressive}
            setGenExpressive={setGenExpressive}
            genComments={genComments}
            setGenComments={setGenComments}
          />
          {isCaptionBusy ? (
            <div className="flex items-center gap-1.5">
              <div className="flex-1 py-1.5 px-2.5 rounded-md border text-[11px] font-medium inline-flex items-center gap-1.5 min-w-0" style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}>
                <Loader2 size={12} className="animate-spin shrink-0" style={{ color: 'var(--accent)' }} />
                <span className="truncate">{busyPctLabel}{progressDetail || 'Generating Captions…'}</span>
              </div>
              <button
                type="button"
                disabled={cancelingCaptions}
                onClick={() => void onCancel()}
                className="py-1.5 px-2.5 rounded-md border text-[11px] font-semibold inline-flex items-center gap-1 text-rose-300 border-rose-500/40 bg-rose-500/10 cursor-pointer shrink-0"
              >
                <Square size={10} className="fill-current" />
                <span>{cancelingCaptions ? 'Canceling…' : 'Cancel'}</span>
              </button>
            </div>
          ) : (
            <button
              type="button"
              disabled={isCaptionBusy || !activeClip?.sourcePath}
              onClick={onGenerate}
              className="w-full py-1.5 px-2.5 rounded-md text-[11px] font-semibold inline-flex items-center justify-center gap-1.5 disabled:opacity-45 cursor-pointer"
              style={{ background: 'var(--accent)', color: '#111' }}
            >
              <Sparkles size={12} />
              <span>Generate Captions</span>
            </button>
          )}
        </>
      )}
    </div>
  );
}
