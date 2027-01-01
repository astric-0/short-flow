import React, { useEffect, useRef, useState } from 'react';
import {
  Loader2,
  MessageSquarePlus,
  Play,
  Plus,
  RefreshCw,
  Save,
  Search,
  Sparkles,
  Square,
} from 'lucide-react';
import type {
  ClipCaptionLine,
  EditorCaptionBaseline,
  EditorCaptionProgressEvent,
  EditorClipItem,
  EditorEditScope,
  EditorProject,
  EditorStyleProfile,
  WhisperStatus,
} from '../../types';
import { CAPTION_MODE_OPTIONS, fmtTime, type PlayerTab } from './helpers';
import { EditorCaptionBaselineBar } from './EditorCaptionBaselineBar';
import { EditorCaptionCheckboxes, EditorCaptionEmptyState } from './EditorCaptionGenPanel';
import { EditorCaptionLineCard } from './EditorCaptionLineCard';
import { EditorCaptionSearchBar } from './EditorCaptionSearchBar';

export interface EditorCaptionTabProps {
  activeProject: EditorProject | null;
  scope: EditorEditScope;
  onUpdateScope: (next: EditorEditScope) => Promise<void>;
  onUpdateCaptionBaseline: (next: EditorCaptionBaseline) => Promise<void>;
  activeClip?: EditorClipItem;
  baseStyle?: EditorStyleProfile | null;
  clipCaptions: ClipCaptionLine[];
  captionProgress?: EditorCaptionProgressEvent | null;
  whisperStatus?: WhisperStatus | null;
  currentTime: number;
  videoRef: React.RefObject<HTMLVideoElement | null>;
  setPlayerTab: React.Dispatch<React.SetStateAction<PlayerTab>>;
  draftCaptions: ClipCaptionLine[];
  setDraftCaptions: React.Dispatch<React.SetStateAction<ClipCaptionLine[]>>;
  captionsDirty: boolean;
  setCaptionsDirty: React.Dispatch<React.SetStateAction<boolean>>;
  onSaveClipCaptions: (lines: ClipCaptionLine[]) => Promise<boolean>;
  onRealignClipCaptions: (language: string) => Promise<void>;
  onGenerateClipCaptions: (
    mode: string,
    language: string,
    resume?: boolean,
    expressive?: boolean,
    generateComments?: boolean
  ) => Promise<void>;
  onGenerateCommentsForClip: () => Promise<void>;
  onRegenerateLineExpression: (lineId: string) => Promise<void>;
  onCancelClipCaptions: () => Promise<void>;
  onTriageClipCaptions: (mode: string, language: string) => Promise<void>;
  auditionLineKey: string;
  onAuditionCaptionRange: (lineKey: string, startSec: number, endSec: number) => void;
}

export function EditorCaptionTab({
  activeProject,
  scope,
  onUpdateScope,
  onUpdateCaptionBaseline,
  activeClip,
  baseStyle,
  captionProgress,
  whisperStatus,
  currentTime,
  videoRef,
  setPlayerTab,
  draftCaptions,
  setDraftCaptions,
  captionsDirty,
  setCaptionsDirty,
  onSaveClipCaptions,
  onRealignClipCaptions,
  onGenerateClipCaptions,
  onGenerateCommentsForClip,
  onRegenerateLineExpression,
  onCancelClipCaptions,
  onTriageClipCaptions,
  auditionLineKey,
  onAuditionCaptionRange,
}: EditorCaptionTabProps) {
  const [savingCaptions, setSavingCaptions] = useState(false);
  const [cancelingCaptions, setCancelingCaptions] = useState(false);
  const [ccDoneFade, setCcDoneFade] = useState(false);
  const [genPanelOpen, setGenPanelOpen] = useState(false);
  const [genMode, setGenMode] = useState<string>('ai_only');
  const [genLang, setGenLang] = useState<string>('hinglish');
  const [genExpressive, setGenExpressive] = useState(true);
  const [genComments, setGenComments] = useState(true);
  const [commentBusy, setCommentBusy] = useState(false);
  const [reexprLineId, setReexprLineId] = useState<string | null>(null);
  const [ccFilter, setCcFilter] = useState<'all' | 'unclear' | 'expressive'>('all');
  const [ccElapsedSec, setCcElapsedSec] = useState<number>(0);
  const [ccSearchOpen, setCcSearchOpen] = useState(false);
  const [ccSearchQuery, setCcSearchQuery] = useState('');
  const [ccReplaceQuery, setCcReplaceQuery] = useState('');
  const [ccCaseSensitive, setCcCaseSensitive] = useState(false);
  const [ccWholeWord, setCcWholeWord] = useState(false);
  const [ccMatchesOnly, setCcMatchesOnly] = useState(false);
  const [ccMatchCursor, setCcMatchCursor] = useState(0);
  const [ccReplaceUndo, setCcReplaceUndo] = useState<ClipCaptionLine[] | null>(null);
  const ccSearchInputRef = useRef<HTMLInputElement | null>(null);
  const ccLineRefs = useRef<Record<string, HTMLDivElement | null>>({});

  useEffect(() => {
    setCcReplaceUndo(null);
    setCcSearchOpen(false);
    setCcSearchQuery('');
    setCcReplaceQuery('');
    setCcMatchesOnly(false);
    setCcMatchCursor(0);
    setCcFilter('all');
    setGenPanelOpen(false);
  }, [activeClip?.id]);

  const baseline: EditorCaptionBaseline = {
    font: activeProject?.captionBaseline?.font || baseStyle?.constants?.captions?.font || 'Montserrat ExtraBold',
    primaryColor: activeProject?.captionBaseline?.primaryColor || baseStyle?.constants?.captions?.primaryColor || '#FFFFFF',
    accentColor: activeProject?.captionBaseline?.accentColor || baseStyle?.constants?.captions?.accentColor || '#FFE14D',
    highlightRule: activeProject?.captionBaseline?.highlightRule || 'karaoke',
    highlightPill: Boolean(activeProject?.captionBaseline?.highlightPill),
    teammateColor: activeProject?.captionBaseline?.teammateColor || '#E2E8F0',
    teammateSide: activeProject?.captionBaseline?.teammateSide || 'sides',
    mainYPositionPct: activeProject?.captionBaseline?.mainYPositionPct,
  };

  const ccPhase = captionProgress?.phase || '';
  const isCaptionBusy = ccPhase === 'analyzing' || ccPhase === 'planning';
  const realigningCaptions = isCaptionBusy && captionProgress?.action === 'sync';
  const triagingFixUnclear = isCaptionBusy && captionProgress?.action === 'fix_unclear';
  const triagingPolish = isCaptionBusy && captionProgress?.action === 'polish_text';
  const generatingCaptions =
    isCaptionBusy &&
    captionProgress?.action !== 'sync' &&
    captionProgress?.action !== 'fix_unclear' &&
    captionProgress?.action !== 'polish_text';

  const unclearCount = draftCaptions.filter((ln) => ln.unclear).length;
  const expressiveCount = draftCaptions.filter((ln) => Boolean(ln.expression)).length;
  const effectiveCcFilter =
    ccFilter === 'unclear' && unclearCount === 0
      ? 'all'
      : ccFilter === 'expressive' && expressiveCount === 0
        ? 'all'
        : ccFilter;

  const isAIRequiredDisabled = genMode === 'whisper_only';
  const whisperMissing = Boolean(whisperStatus && !whisperStatus.installed);
  const hasMultilingualWhisper = Boolean(
    whisperStatus?.installed &&
      (whisperStatus.installedModels ?? []).some((m) => !m.toLowerCase().endsWith('.en'))
  );
  const showHinglishEnWarning =
    (genLang === 'hinglish' || genLang === 'auto' || genLang === 'hi') &&
    genMode !== 'ai_only' &&
    Boolean(whisperStatus?.installed) &&
    !hasMultilingualWhisper;

  useEffect(() => {
    if (!isCaptionBusy) setCancelingCaptions(false);
    if (ccPhase === 'done') {
      setCcDoneFade(true);
      setGenPanelOpen(false);
      const t = window.setTimeout(() => setCcDoneFade(false), 850);
      return () => window.clearTimeout(t);
    }
    if (ccPhase === 'error' || ccPhase === 'canceled') setCcDoneFade(false);
    return undefined;
  }, [ccPhase, isCaptionBusy, captionProgress?.timestamp]);

  useEffect(() => {
    if (!isCaptionBusy) {
      setCcElapsedSec(0);
      return undefined;
    }
    const startMs = captionProgress?.startedAt
      ? Date.parse(captionProgress.startedAt) || Date.now()
      : Date.now();
    const tick = () => setCcElapsedSec(Math.max(0, Math.floor((Date.now() - startMs) / 1000)));
    tick();
    const id = window.setInterval(tick, 1000);
    return () => window.clearInterval(id);
  }, [isCaptionBusy, captionProgress?.startedAt]);

  let ccBarWidthPct = 0;
  let ccBarVisible = false;
  let ccBarIndeterminate = false;
  if (ccPhase === 'done' && ccDoneFade) {
    ccBarVisible = true;
    ccBarWidthPct = 100;
  } else if (isCaptionBusy) {
    ccBarVisible = true;
    const pctVal = captionProgress?.percent ?? 0;
    if (pctVal > 0) ccBarWidthPct = Math.min(99, Math.max(3, Math.round(pctVal)));
    else {
      ccBarIndeterminate = true;
      ccBarWidthPct = 42;
    }
  }

  const ccBusyPctLabel =
    (captionProgress?.percent ?? 0) > 0
      ? `${Math.round(captionProgress!.percent!)}% · ${fmtTime(ccElapsedSec)} · `
      : ccElapsedSec > 0
        ? `${fmtTime(ccElapsedSec)} · `
        : '';

  const buildCcRegex = (globalFlag: boolean): RegExp | null => {
    if (!ccSearchQuery) return null;
    const escaped = ccSearchQuery.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    const pattern = ccWholeWord ? `(?<![A-Za-z0-9_])${escaped}(?![A-Za-z0-9_])` : escaped;
    return new RegExp(pattern, `${globalFlag ? 'g' : ''}${ccCaseSensitive ? '' : 'i'}`);
  };
  const ccSearchRegex = buildCcRegex(true);
  const ccMatchTestRegex = buildCcRegex(false);
  const ccMatches: { lineIdx: number; lineKey: string; count: number }[] = [];
  let ccTotalMatchCount = 0;
  if (ccSearchRegex) {
    draftCaptions.forEach((ln, idx) => {
      const m = ln.text.match(ccSearchRegex);
      if (m && m.length > 0) {
        ccMatches.push({ lineIdx: idx, lineKey: ln.id || String(idx), count: m.length });
        ccTotalMatchCount += m.length;
      }
    });
  }
  const safeMatchCursor =
    ccMatches.length > 0 ? ((ccMatchCursor % ccMatches.length) + ccMatches.length) % ccMatches.length : 0;
  const activeMatchLineKey = ccMatches[safeMatchCursor]?.lineKey ?? null;

  const focusCcMatch = (nextIdx: number) => {
    if (ccMatches.length === 0) return;
    const norm = ((nextIdx % ccMatches.length) + ccMatches.length) % ccMatches.length;
    setCcMatchCursor(norm);
    const targetKey = ccMatches[norm]?.lineKey;
    if (targetKey) {
      window.requestAnimationFrame(() => {
        ccLineRefs.current[targetKey]?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
      });
    }
  };

  const nudgeDraftCaptions = (dSec: number) => {
    setDraftCaptions((prev) =>
      prev.map((ln) => {
        const ns = Math.max(0, Math.round((ln.startSec + dSec) * 100) / 100);
        const dur = Math.max(0.1, ln.endSec - ln.startSec);
        const ne = Math.round((ns + dur) * 100) / 100;
        return {
          ...ln,
          startSec: ns,
          endSec: ne,
          words: (ln.words ?? []).map((w) => {
            const ws = Math.max(ns, Math.round((w.startSec + dSec) * 1000) / 1000);
            const wDur = Math.max(0.02, w.endSec - w.startSec);
            return { ...w, startSec: ws, endSec: Math.min(ne, Math.round((ws + wDur) * 1000) / 1000) };
          }),
        };
      })
    );
    setCaptionsDirty(true);
  };

  const handleAddCaptionLine = () => {
    if (!activeClip) return;
    const startSec = Math.max(0, Math.round(currentTime * 100) / 100);
    const maxEnd = activeClip.durationSec > 0 ? activeClip.durationSec : startSec + 2.0;
    const endSec = Math.min(maxEnd, Math.round((startSec + 2.0) * 100) / 100);
    const newId = `line-m-${Date.now()}`;
    const newLine: ClipCaptionLine = {
      id: newId,
      startSec,
      endSec: endSec > startSec + 0.1 ? endSec : startSec + 1.5,
      speaker: 'You',
      text: 'New caption line',
    };
    setDraftCaptions((prev) => [...prev, newLine].sort((a, b) => a.startSec - b.startSec));
    setCaptionsDirty(true);
    window.requestAnimationFrame(() => {
      ccLineRefs.current[newId]?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    });
  };

  const ensureSavedBeforeAction = async (): Promise<boolean> => {
    if (!captionsDirty) return true;
    setSavingCaptions(true);
    try {
      const saved = await onSaveClipCaptions(draftCaptions);
      if (saved) setCaptionsDirty(false);
      return saved;
    } finally {
      setSavingCaptions(false);
    }
  };

  const handleSplitLine = (idx: number) => {
    const ln = draftCaptions[idx];
    if (!ln) return;
    const words = ln.text.trim().split(/\s+/).filter(Boolean);
    if (words.length < 2) return;
    const midWord = Math.max(1, Math.ceil(words.length / 2));
    const existingWords = ln.words ?? [];
    let midTime =
      existingWords.length >= 2 && midWord < existingWords.length
        ? Math.round(existingWords[midWord - 1].endSec * 100) / 100
        : Math.round(((ln.startSec + ln.endSec) / 2) * 100) / 100;
    midTime = Math.max(ln.startSec + 0.05, Math.min(ln.endSec - 0.05, midTime));
    const secondStart = Math.max(midTime, Math.min(ln.endSec - 0.04, Math.round((midTime + 0.02) * 100) / 100));
    const partA = words.slice(0, midWord).join(' ');
    const partB = words.slice(midWord).join(' ');
    const wordsA = existingWords.length === words.length ? existingWords.slice(0, midWord) : undefined;
    const wordsB = existingWords.length === words.length ? existingWords.slice(midWord) : undefined;
    const first: ClipCaptionLine = { ...ln, id: `${ln.id}-a`, endSec: midTime, text: partA, words: wordsA, multiline: false };
    const second: ClipCaptionLine = {
      ...ln,
      id: `${ln.id}-b`,
      startSec: secondStart,
      text: partB,
      words: wordsB,
      multiline: false,
    };
    setDraftCaptions((prev) => [...prev.slice(0, idx), first, second, ...prev.slice(idx + 1)]);
    setCaptionsDirty(true);
  };

  const runGenerateCaptions = async (resume = false) => {
    if (!activeClip || isCaptionBusy) return;
    if (!resume && captionsDirty && draftCaptions.length > 0 && !window.confirm('Discard unsaved manual edits and regenerate captions?')) {
      return;
    }
    if (resume && captionsDirty) {
      const saved = await onSaveClipCaptions(draftCaptions);
      if (!saved) return;
      setCaptionsDirty(false);
    }
    const useExpr = !isAIRequiredDisabled && scope.captions && genExpressive;
    const useCmts = !isAIRequiredDisabled && scope.comments && genComments;
    await onGenerateClipCaptions(genMode, genLang, resume, useExpr, useCmts);
    setCaptionsDirty(false);
    setGenPanelOpen(false);
  };

  const lastCapEndSec = draftCaptions.length > 0 ? draftCaptions[draftCaptions.length - 1].endSec : 0;
  const canResumeCaptions = Boolean(
    activeClip && draftCaptions.length > 0 && activeClip.durationSec > 0 && lastCapEndSec < activeClip.durationSec - 15.0 && !isCaptionBusy
  );

  const renderCheckboxes = () => (
    <EditorCaptionCheckboxes
      scope={scope}
      isAIRequiredDisabled={isAIRequiredDisabled}
      generatingCaptions={generatingCaptions}
      genExpressive={genExpressive}
      setGenExpressive={setGenExpressive}
      genComments={genComments}
      setGenComments={setGenComments}
    />
  );

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
      {!scope.captions && (
        <div
          className="px-2.5 py-1.5 border-b flex items-center justify-between gap-2 text-[10px] shrink-0"
          style={{ borderColor: 'rgba(245, 158, 11, 0.45)', background: 'rgba(245, 158, 11, 0.08)' }}
        >
          <span className="text-amber-200">Captions are off in Edit Scope (saved lines preserved, omitted from render).</span>
          <button
            type="button"
            disabled={!activeProject}
            onClick={() => void onUpdateScope({ ...scope, captions: true })}
            className="px-2 py-0.5 rounded border text-[9px] font-semibold border-amber-400/55 bg-amber-500/20 text-amber-200 cursor-pointer shrink-0"
          >
            Enable CC
          </button>
        </div>
      )}
      {!scope.comments && (
        <div
          className="px-2.5 py-1 border-b flex items-center justify-between gap-2 text-[10px] shrink-0"
          style={{ borderColor: 'rgba(245, 158, 11, 0.35)', background: 'rgba(245, 158, 11, 0.06)' }}
        >
          <span className="text-amber-200/90">Editor&apos;s Comments are off in Edit Scope (AI comment generation disabled).</span>
          <button
            type="button"
            disabled={!activeProject}
            onClick={() => void onUpdateScope({ ...scope, comments: true })}
            className="px-2 py-0.5 rounded border text-[9px] font-semibold border-amber-400/55 bg-amber-500/20 text-amber-200 cursor-pointer shrink-0"
          >
            Enable Comments
          </button>
        </div>
      )}

      {/* Top Static Baseline Global Strip */}
      {activeProject && (
        <EditorCaptionBaselineBar baseline={baseline} onUpdate={onUpdateCaptionBaseline} />
      )}

      {/* Main Toolbar */}
      <div
        className="relative px-2.5 py-1.5 border-b flex items-center justify-between gap-1.5 shrink-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
      >
        <span
          className="text-[10px] truncate min-w-0"
          style={{ color: isCaptionBusy ? 'var(--accent)' : 'var(--text-muted)' }}
        >
          {isCaptionBusy
            ? `${ccBusyPctLabel}${captionProgress?.detail || 'Working…'}`
            : captionsDirty
              ? 'Unsaved edits'
              : `${draftCaptions.length} line(s)`}
        </span>

        <div className="flex items-center gap-1 flex-wrap shrink-0">
          {isCaptionBusy && (
            <button
              type="button"
              disabled={cancelingCaptions || !activeClip}
              onClick={async () => {
                setCancelingCaptions(true);
                try { await onCancelClipCaptions(); } finally { setCancelingCaptions(false); }
              }}
              className="px-1.5 py-0.5 rounded border text-[9px] inline-flex items-center gap-1 text-rose-300 border-rose-500/40 bg-rose-500/10 cursor-pointer"
            >
              <Square size={8} className="fill-current" />
              {cancelingCaptions ? 'Canceling…' : 'Cancel'}
            </button>
          )}
          {activeClip && (
            <button
              type="button"
              disabled={isCaptionBusy || savingCaptions}
              onClick={handleAddCaptionLine}
              className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer hover:opacity-85"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-main)' }}
              title={`Add missed caption line at ${fmtTime(currentTime)}`}
            >
              <Plus size={10} /> Add
            </button>
          )}
          {canResumeCaptions && (
            <button
              type="button"
              disabled={isCaptionBusy || savingCaptions || !activeClip}
              onClick={() => void runGenerateCaptions(true)}
              className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 border-emerald-500/45 bg-emerald-500/15 text-emerald-200 cursor-pointer"
            >
              <Play size={9} /> Continue {fmtTime(lastCapEndSec)}
            </button>
          )}
          {draftCaptions.length > 0 && (
            <>
              <button
                type="button"
                disabled={!scope.comments || isCaptionBusy || savingCaptions || commentBusy || !activeClip}
                onClick={async () => {
                  if (!scope.comments) return;
                  if (!(await ensureSavedBeforeAction())) return;
                  setCommentBusy(true);
                  try { await onGenerateCommentsForClip(); } finally { setCommentBusy(false); }
                }}
                className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer hover:opacity-85"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-main)' }}
                title={
                  !scope.comments
                    ? "Editor's Comments are disabled in Edit Scope — enable Comments to generate"
                    : "Generate Editor's Comments independently from captions + audio + peak moments"
                }
              >
                {commentBusy ? <Loader2 size={10} className="animate-spin" /> : <MessageSquarePlus size={10} />}
                Comments
              </button>
              <button
                type="button"
                disabled={isCaptionBusy || savingCaptions || !activeClip}
                onClick={() => {
                  const next = !ccSearchOpen;
                  setCcSearchOpen(next);
                  if (next) window.requestAnimationFrame(() => ccSearchInputRef.current?.focus());
                }}
                className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer"
                style={{
                  borderColor: ccSearchOpen ? 'var(--accent)' : 'var(--border-main)',
                  background: ccSearchOpen ? 'var(--accent-soft)' : 'var(--bg-card)',
                  color: ccSearchOpen ? 'var(--accent)' : 'var(--text-main)',
                }}
              >
                <Search size={10} /> Find
              </button>
              <button
                type="button"
                disabled={isCaptionBusy || savingCaptions || !activeClip}
                onClick={() => setGenPanelOpen((v) => !v)}
                className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer"
                style={{
                  borderColor: genPanelOpen ? 'var(--accent)' : 'var(--border-main)',
                  background: genPanelOpen ? 'var(--accent-soft)' : 'var(--bg-card)',
                  color: genPanelOpen ? 'var(--accent)' : 'var(--text-main)',
                }}
              >
                {generatingCaptions ? <Loader2 size={10} className="animate-spin" /> : <RefreshCw size={10} />}
                Regen
              </button>
              <button
                type="button"
                disabled={isCaptionBusy || savingCaptions || !activeClip}
                onClick={() => nudgeDraftCaptions(-0.1)}
                className="px-1 py-0.5 rounded border font-mono text-[9px] disabled:opacity-40 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-muted)' }}
              >
                −100ms
              </button>
              <button
                type="button"
                disabled={isCaptionBusy || savingCaptions || !activeClip}
                onClick={() => nudgeDraftCaptions(0.1)}
                className="px-1 py-0.5 rounded border font-mono text-[9px] disabled:opacity-40 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-muted)' }}
              >
                +100ms
              </button>
              <button
                type="button"
                disabled={isCaptionBusy || savingCaptions || !activeClip}
                onClick={async () => {
                  if (!(await ensureSavedBeforeAction())) return;
                  await onRealignClipCaptions(genLang);
                }}
                className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-main)' }}
              >
                {realigningCaptions ? <Loader2 size={10} className="animate-spin" /> : <Sparkles size={10} />}
                Sync
              </button>
              <button
                type="button"
                disabled={!captionsDirty || savingCaptions || isCaptionBusy || !activeClip}
                onClick={async () => {
                  setSavingCaptions(true);
                  try {
                    const saved = await onSaveClipCaptions(draftCaptions);
                    if (saved) setCaptionsDirty(false);
                  } finally {
                    setSavingCaptions(false);
                  }
                }}
                className="px-2 py-0.5 rounded text-[10px] font-semibold inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer"
                style={{ background: 'var(--accent)', color: '#111' }}
              >
                {savingCaptions ? <Loader2 size={10} className="animate-spin" /> : <Save size={10} />}
                Save
              </button>
            </>
          )}
        </div>

        <div className={`pointer-events-none absolute inset-x-0 bottom-0 h-[2px] overflow-hidden ${ccBarVisible ? 'opacity-100' : 'opacity-0'}`}>
          <div
            className={`h-full transition-all duration-300 ${isCaptionBusy || ccBarIndeterminate ? 'animate-pulse' : ''}`}
            style={{ width: `${ccBarWidthPct}%`, background: ccPhase === 'done' ? '#34d399' : 'var(--accent)' }}
          />
        </div>
      </div>

      {/* Search & Replace */}
      {ccSearchOpen && draftCaptions.length > 0 && (
        <EditorCaptionSearchBar
          searchInputRef={ccSearchInputRef}
          searchQuery={ccSearchQuery}
          setSearchQuery={setCcSearchQuery}
          replaceQuery={ccReplaceQuery}
          setReplaceQuery={setCcReplaceQuery}
          caseSensitive={ccCaseSensitive}
          setCaseSensitive={setCcCaseSensitive}
          wholeWord={ccWholeWord}
          setWholeWord={setCcWholeWord}
          matchesOnly={ccMatchesOnly}
          setMatchesOnly={setCcMatchesOnly}
          matchCount={ccMatches.length}
          totalMatchCount={ccTotalMatchCount}
          safeMatchCursor={safeMatchCursor}
          hasUndo={Boolean(ccReplaceUndo)}
          onResetCursor={() => setCcMatchCursor(0)}
          onFocusMatch={focusCcMatch}
          onReplaceNext={() => {
            const singleRe = buildCcRegex(false);
            if (!singleRe || ccMatches.length === 0) return;
            const target = ccMatches[safeMatchCursor];
            if (!target) return;
            setCcReplaceUndo(draftCaptions);
            setDraftCaptions((prev) =>
              prev.map((ln, idx) =>
                idx === target.lineIdx ? { ...ln, text: ln.text.replace(singleRe, () => ccReplaceQuery) } : ln
              )
            );
            setCaptionsDirty(true);
            focusCcMatch(safeMatchCursor + 1);
          }}
          onReplaceAll={() => {
            const testRe = buildCcRegex(false);
            const globalRe = buildCcRegex(true);
            if (!testRe || !globalRe) return;
            setCcReplaceUndo(draftCaptions);
            setDraftCaptions((prev) => prev.map((ln) => (testRe.test(ln.text) ? { ...ln, text: ln.text.replace(globalRe, () => ccReplaceQuery) } : ln)));
            setCaptionsDirty(true);
          }}
          onUndo={() => {
            if (!ccReplaceUndo) return;
            setDraftCaptions(ccReplaceUndo);
            setCcReplaceUndo(null);
            setCaptionsDirty(true);
          }}
          onClose={() => setCcSearchOpen(false)}
        />
      )}

      {/* Regenerate Panel */}
      {genPanelOpen && draftCaptions.length > 0 && (
        <div className="px-2.5 py-2 border-b space-y-1.5 text-[10px] shrink-0" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}>
          <div className="flex items-center gap-1.5 flex-wrap">
            <select
              value={genMode}
              onChange={(e) => setGenMode(e.target.value)}
              disabled={generatingCaptions}
              className="px-1.5 py-1 rounded border text-[10px] outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              {CAPTION_MODE_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value} disabled={opt.value === 'whisper_only' && whisperMissing}>
                  {opt.label}
                </option>
              ))}
            </select>
            <select
              value={genLang}
              onChange={(e) => setGenLang(e.target.value)}
              disabled={generatingCaptions}
              className="px-1.5 py-1 rounded border text-[10px] outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              <option value="hinglish">Hinglish / Auto</option>
              <option value="en">English</option>
              <option value="hi">Hindi</option>
            </select>
            <button
              type="button"
              disabled={generatingCaptions || !activeClip}
              onClick={() => void runGenerateCaptions()}
              className="ml-auto px-2 py-1 rounded text-[10px] font-semibold inline-flex items-center gap-1 disabled:opacity-45 cursor-pointer"
              style={{ background: 'var(--accent)', color: '#111' }}
            >
              {generatingCaptions ? <Loader2 size={10} className="animate-spin" /> : <Sparkles size={10} />}
              {generatingCaptions ? 'Generating…' : 'Run Generate'}
            </button>
          </div>
          {renderCheckboxes()}
          {showHinglishEnWarning && (
            <div className="text-[9px]" style={{ color: 'var(--text-muted)' }}>
              English-only Whisper installed — AI Audio or multilingual &apos;small&apos; works best for Hinglish.
            </div>
          )}
        </div>
      )}

      {/* Filter & Triage Bar */}
      {draftCaptions.length > 0 && (
        <div className="px-2.5 py-1 border-b flex items-center justify-between gap-1.5 flex-wrap shrink-0 text-[10px]" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}>
          <div className="inline-flex items-center rounded border p-0.5 gap-0.5" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}>
            <button
              type="button"
              onClick={() => setCcFilter('all')}
              className="px-1.5 py-0.5 rounded text-[9px] font-medium cursor-pointer"
              style={effectiveCcFilter === 'all' ? { background: 'var(--accent-soft)', color: 'var(--accent)' } : { color: 'var(--text-muted)' }}
            >
              All ({draftCaptions.length})
            </button>
            {expressiveCount > 0 && (
              <button
                type="button"
                onClick={() => setCcFilter('expressive')}
                className={`px-1.5 py-0.5 rounded text-[9px] font-medium cursor-pointer ${effectiveCcFilter === 'expressive' ? 'bg-purple-500/20 text-purple-200' : 'text-purple-300/80'}`}
              >
                Expressive ({expressiveCount})
              </button>
            )}
            {unclearCount > 0 && (
              <button
                type="button"
                onClick={() => setCcFilter('unclear')}
                className={`px-1.5 py-0.5 rounded text-[9px] font-medium cursor-pointer ${effectiveCcFilter === 'unclear' ? 'bg-amber-500/20 text-amber-300' : 'text-amber-300/80'}`}
              >
                Unclear ({unclearCount})
              </button>
            )}
          </div>
          <div className="flex items-center gap-1 ml-auto">
            {unclearCount > 0 && (
              <button
                type="button"
                disabled={isCaptionBusy || savingCaptions || !activeClip}
                onClick={async () => {
                  if (!(await ensureSavedBeforeAction())) return;
                  await onTriageClipCaptions('fix_unclear', genLang);
                }}
                className="px-1.5 py-0.5 rounded border text-[9px] font-medium inline-flex items-center gap-1 border-amber-500/45 bg-amber-500/15 text-amber-200 cursor-pointer"
              >
                {triagingFixUnclear ? <Loader2 size={9} className="animate-spin" /> : <Sparkles size={9} />}
                Fix {unclearCount} Unclear
              </button>
            )}
            <button
              type="button"
              disabled={isCaptionBusy || savingCaptions || !activeClip}
              onClick={async () => {
                if (!(await ensureSavedBeforeAction())) return;
                await onTriageClipCaptions('polish_text', genLang);
              }}
              className="px-1.5 py-0.5 rounded border text-[9px] font-medium inline-flex items-center gap-1 cursor-pointer"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-main)' }}
            >
              {triagingPolish ? <Loader2 size={9} className="animate-spin" /> : <Sparkles size={9} />}
              Polish Hinglish
            </button>
          </div>
        </div>
      )}

      {/* Line List or Empty State */}
      <div className={`flex-1 overflow-y-auto p-2 space-y-1.5 ${!scope.captions ? 'opacity-65' : ''}`}>
        {draftCaptions.length === 0 ? (
          <EditorCaptionEmptyState
            activeClip={activeClip}
            scope={scope}
            genMode={genMode}
            setGenMode={setGenMode}
            genLang={genLang}
            setGenLang={setGenLang}
            whisperMissing={whisperMissing}
            isAIRequiredDisabled={isAIRequiredDisabled}
            generatingCaptions={generatingCaptions}
            isCaptionBusy={isCaptionBusy}
            cancelingCaptions={cancelingCaptions}
            busyPctLabel={ccBusyPctLabel}
            progressDetail={captionProgress?.detail}
            genExpressive={genExpressive}
            setGenExpressive={setGenExpressive}
            genComments={genComments}
            setGenComments={setGenComments}
            onCancel={async () => {
              setCancelingCaptions(true);
              try { await onCancelClipCaptions(); } finally { setCancelingCaptions(false); }
            }}
            onGenerate={() => void runGenerateCaptions(false)}
          />
        ) : (
          draftCaptions.map((ln, idx) => {
            if (effectiveCcFilter === 'unclear' && !ln.unclear) return null;
            if (effectiveCcFilter === 'expressive' && !ln.expression) return null;
            const lineKey = ln.id || String(idx);
            const isSearchMatch = Boolean(ccMatchTestRegex && ccMatchTestRegex.test(ln.text));
            if (ccSearchOpen && ccMatchesOnly && ccMatchTestRegex && !isSearchMatch) return null;
            const active = currentTime >= ln.startSec && currentTime <= ln.endSec;
            const isFocusedMatch = ccSearchOpen && activeMatchLineKey === lineKey;
            return (
              <EditorCaptionLineCard
                key={lineKey}
                line={ln}
                idx={idx}
                lineKey={lineKey}
                active={active}
                isFocusedMatch={isFocusedMatch}
                isSearchMatch={isSearchMatch}
                ccSearchOpen={ccSearchOpen}
                playingThisLine={auditionLineKey === lineKey}
                reexpressingThisLine={reexprLineId === ln.id}
                isCaptionBusy={isCaptionBusy}
                captionsEnabled={scope.captions}
                baselinePrimary={baseline.primaryColor || '#FFFFFF'}
                baselineAccent={baseline.accentColor || '#FFE14D'}
                lineRef={(el) => { ccLineRefs.current[lineKey] = el; }}
                onAudition={() => onAuditionCaptionRange(lineKey, ln.startSec, ln.endSec)}
                onSeek={() => {
                  setPlayerTab('clip');
                  if (videoRef.current) videoRef.current.currentTime = ln.startSec;
                }}
                onChangeLine={(patch) => {
                  setDraftCaptions((prev) => prev.map((x, i) => (i === idx ? { ...x, ...patch } : x)));
                  setCaptionsDirty(true);
                }}
                onSplitLine={() => handleSplitLine(idx)}
                onReexpressLine={async () => {
                  if (!activeClip || isCaptionBusy) return;
                  if (captionsDirty) {
                    const saved = await onSaveClipCaptions(draftCaptions);
                    if (!saved) return;
                    setCaptionsDirty(false);
                  }
                  setReexprLineId(ln.id);
                  try { await onRegenerateLineExpression(ln.id); } finally { setReexprLineId(null); }
                }}
                onDeleteLine={() => {
                  setDraftCaptions((prev) => prev.filter((_, i) => i !== idx));
                  setCaptionsDirty(true);
                }}
              />
            );
          })
        )}
      </div>
    </div>
  );
}
