import React, { useEffect, useRef, useState } from 'react';
import { usePlayerStore } from '@hyperframes/studio';

function renderInlineMarkdown(text: string, keyPrefix: string): React.ReactNode[] {
  const nodes: React.ReactNode[] = [];
  const pattern = /(`[^`]+`|\*\*[^*]+\*\*|\*[^*\n]+\*)/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let idx = 0;
  while ((m = pattern.exec(text)) !== null) {
    if (m.index > last) {
      nodes.push(text.slice(last, m.index));
    }
    const tok = m[0];
    if (tok.startsWith('`') && tok.endsWith('`')) {
      nodes.push(
        <code
          key={`${keyPrefix}-${idx++}`}
          className="px-1 py-0.5 rounded font-mono text-[10px]"
          style={{ background: 'rgba(255,255,255,0.08)' }}
        >
          {tok.slice(1, -1)}
        </code>
      );
    } else if (tok.startsWith('**') && tok.endsWith('**')) {
      nodes.push(
        <strong key={`${keyPrefix}-${idx++}`} className="font-semibold">
          {tok.slice(2, -2)}
        </strong>
      );
    } else if (tok.startsWith('*') && tok.endsWith('*')) {
      nodes.push(
        <em key={`${keyPrefix}-${idx++}`} className="italic opacity-90">
          {tok.slice(1, -1)}
        </em>
      );
    }
    last = m.index + tok.length;
  }
  if (last < text.length) nodes.push(text.slice(last));
  return nodes;
}

function ChatMarkdown({ text }: { text: string }) {
  const blocks = text.split(/(```[\s\S]*?```)/g);
  return (
    <div className="space-y-1 break-words leading-relaxed">
      {blocks.map((block, bi) => {
        if (block.startsWith('```') && block.endsWith('```')) {
          const inner = block.replace(/^```[^\n]*\n?/, '').replace(/```$/, '');
          return (
            <pre
              key={`cb-${bi}`}
              className="p-2 rounded-md font-mono text-[10px] overflow-x-auto border"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              <code>{inner}</code>
            </pre>
          );
        }
        const lines = block.split('\n');
        return (
          <div key={`tb-${bi}`} className="space-y-0.5">
            {lines.map((rawLine, li) => {
              const line = rawLine.trimEnd();
              if (!line.trim()) return <div key={`sp-${bi}-${li}`} className="h-1" />;
              const heading = /^(#{1,3})\s+(.*)$/.exec(line);
              if (heading) {
                return (
                  <div key={`h-${bi}-${li}`} className="font-semibold text-[11px] pt-0.5">
                    {renderInlineMarkdown(heading[2], `h-${bi}-${li}`)}
                  </div>
                );
              }
              const bullet = /^\s*[-*]\s+(.*)$/.exec(line);
              if (bullet) {
                return (
                  <div key={`bl-${bi}-${li}`} className="flex items-start gap-1.5 pl-1">
                    <span className="opacity-60 shrink-0">•</span>
                    <span className="min-w-0">{renderInlineMarkdown(bullet[1], `bl-${bi}-${li}`)}</span>
                  </div>
                );
              }
              const numbered = /^\s*(\d+)\.\s+(.*)$/.exec(line);
              if (numbered) {
                return (
                  <div key={`nl-${bi}-${li}`} className="flex items-start gap-1.5 pl-1">
                    <span className="opacity-70 shrink-0 font-mono text-[10px] mt-[1px]">
                      {numbered[1]}.
                    </span>
                    <span className="min-w-0">{renderInlineMarkdown(numbered[2], `nl-${bi}-${li}`)}</span>
                  </div>
                );
              }
              return (
                <div key={`ln-${bi}-${li}`}>
                  {renderInlineMarkdown(line, `ln-${bi}-${li}`)}
                </div>
              );
            })}
          </div>
        );
      })}
    </div>
  );
}
import {
  ArrowDown,
  ArrowUp,
  Check,
  Copy,
  Download,
  ExternalLink,
  FolderOpen,
  Layers,
  Loader2,
  MessageSquare,
  Music2,
  Paperclip,
  Pause,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  Send,
  Sliders,
  Sparkles,
  Square,
  Subtitles,
  Trash2,
  X,
} from 'lucide-react';
import type {
  ClipCaptionLine,
  EditorBGMConfig,
  EditorBGMHistoryItem,
  EditorBGMSuggestion,
  EditorCaptionProgressEvent,
  EditorChatMessage,
  EditorChatOption,
  EditorClipItem,
  EditorCueSuggestion,
  EditorEditScope,
  EditorNote,
  EditorProject,
  EditorStyleProfile,
  WhisperStatus,
} from '../../types';
import {
  allowsNote,
  basename,
  CAPTION_MODE_OPTIONS,
  EDIT_SCOPE_ITEMS,
  fmtTime,
  formatScopeSummary,
  type PlayerTab,
  type RightTab,
} from './helpers';
import { EditorBlueprintBoard } from './EditorBlueprintBoard';
import type { AudioAuditionController } from './useAudioAudition';

function fmtTimeTenths(sec: number): string {
  const s = Math.max(0, Number.isFinite(sec) ? sec : 0);
  const mins = Math.floor(s / 60);
  const rem = s - mins * 60;
  const whole = Math.floor(rem);
  const tenths = Math.floor((rem - whole) * 10);
  return `${String(mins).padStart(2, '0')}:${String(whole).padStart(2, '0')}.${tenths}`;
}

interface LiveContextPillProps {
  workspaceMode: 'editor' | 'hyperframes';
  playerTab: PlayerTab;
  activeVersion: number;
  activeClipLabel?: string;
  activeClipId?: string;
  fallbackTime: number;
  fallbackDuration: number;
  dismissed: boolean;
  onSetDismissed: (dismissed: boolean) => void;
}

const LiveContextPill = React.memo(function LiveContextPill({
  workspaceMode,
  playerTab,
  activeVersion,
  activeClipLabel,
  activeClipId,
  fallbackTime,
  fallbackDuration,
  dismissed,
  onSetDismissed,
}: LiveContextPillProps) {
  const studioTime = usePlayerStore((s) => s.currentTime);
  const studioDuration = usePlayerStore((s) => s.duration);
  const studioSelectedId = usePlayerStore((s) => s.selectedElementId);
  const prevStudioSelRef = useRef<string | null>(studioSelectedId);

  // Auto-reset dismissal when Studio timeline selection changes.
  useEffect(() => {
    if (prevStudioSelRef.current !== studioSelectedId) {
      prevStudioSelRef.current = studioSelectedId;
      if (studioSelectedId) onSetDismissed(false);
    }
  }, [studioSelectedId, onSetDismissed]);

  const usingStudio =
    workspaceMode === 'hyperframes' && (studioDuration > 0 || Boolean(studioSelectedId));
  const timeSec = usingStudio ? studioTime : fallbackTime;
  const durationSec = usingStudio ? studioDuration : fallbackDuration;
  const selLabel = usingStudio
    ? studioSelectedId
    : playerTab === 'draft'
      ? `Draft v${activeVersion}`
      : activeClipLabel || activeClipId;
  const hasContext = timeSec > 0 || durationSec > 0 || Boolean(selLabel);

  if (!hasContext) return null;

  if (dismissed) {
    return (
      <div
        className="px-2 py-1 border-t flex items-center justify-start shrink-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
      >
        <button
          type="button"
          onClick={() => onSetDismissed(false)}
          className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[10px] hover:opacity-85"
          style={{
            background: 'var(--bg-card)',
            borderColor: 'var(--border-main)',
            color: 'var(--text-muted)',
          }}
          title="Re-attach live playhead and selection context to the next message"
        >
          + Context
        </button>
      </div>
    );
  }

  return (
    <div
      className="px-2 py-1 border-t flex flex-wrap gap-1 shrink-0"
      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
    >
      <span
        className="inline-flex items-center gap-1.5 px-1.5 py-0.5 rounded border text-[10px] max-w-full"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        title="Live Studio context sent with your next message"
      >
        <span className="font-mono shrink-0" style={{ color: 'var(--accent)' }}>
          {fmtTimeTenths(timeSec)}
        </span>
        {selLabel && (
          <>
            <span className="opacity-50 shrink-0">·</span>
            <span className="truncate max-w-[160px]" style={{ color: 'var(--text-main)' }}>
              {selLabel}
            </span>
          </>
        )}
        <button
          type="button"
          onClick={() => onSetDismissed(true)}
          className="hover:text-rose-400 shrink-0 ml-0.5"
          title="Dismiss live context for general questions"
          aria-label="Dismiss live context"
        >
          <X size={10} />
        </button>
      </span>
    </div>
  );
});

export interface EditorRightPaneProps {
  rightTab: RightTab;
  setRightTab: React.Dispatch<React.SetStateAction<RightTab>>;
  workspaceMode: 'editor' | 'hyperframes';
  playerTab: PlayerTab;
  activeProject: EditorProject | null;
  scope: EditorEditScope;
  onUpdateScope: (next: EditorEditScope) => Promise<void>;
  activeClip?: EditorClipItem;
  activeVersion: number;
  versionNumbers: number[];
  baseStyle?: EditorStyleProfile;
  notes: EditorNote[];
  noteText: string;
  setNoteText: React.Dispatch<React.SetStateAction<string>>;
  noteKind: string;
  setNoteKind: React.Dispatch<React.SetStateAction<string>>;
  noteAttachPath: string;
  setNoteAttachPath: React.Dispatch<React.SetStateAction<string>>;
  noteThumbs: Record<string, string>;
  clipCaptions: ClipCaptionLine[];
  captionProgress?: EditorCaptionProgressEvent | null;
  whisperStatus?: WhisperStatus | null;
  currentTime: number;
  videoDuration: number;
  videoRef: React.RefObject<HTMLVideoElement | null>;
  setPlayerTab: React.Dispatch<React.SetStateAction<PlayerTab>>;
  chatMsgs: EditorChatMessage[];
  chatInput: string;
  setChatInput: React.Dispatch<React.SetStateAction<string>>;
  chatBusy: boolean;
  chatRefs: { path: string; name: string }[];
  setChatRefs: React.Dispatch<React.SetStateAction<{ path: string; name: string }[]>>;
  liveContextDismissed: boolean;
  setLiveContextDismissed: React.Dispatch<React.SetStateAction<boolean>>;
  chatEndRef: React.RefObject<HTMLDivElement | null>;
  handleSwitchVersion: (ver: number) => Promise<void>;
  onOpenStyleMix: () => void;
  bgm: EditorBGMConfig;
  bgmHistory: EditorBGMHistoryItem[];
  audition: AudioAuditionController;
  onSeekTo: (sec: number) => void;
  onUpdateCue: (note: EditorNote) => Promise<void>;
  onToggleLock: (noteId: string, locked: boolean) => Promise<void>;
  onOpenSwapModal: (cue: EditorNote) => void;
  onSaveBGM: (cfg: EditorBGMConfig) => Promise<void>;
  onApplyBGMSuggestion: (bg: EditorBGMSuggestion) => Promise<void>;
  onDownloadFreeBGM: (bg: EditorBGMSuggestion) => Promise<void>;
  onRemoveBGMHistoryItem: (id: string) => Promise<void>;
  onCopyBGMCredit: (text: string) => Promise<void>;
  onAttachLocalBGMForSuggestion: (bg: EditorBGMSuggestion) => Promise<void>;
  onOpenYouTubeAudioLibrary: (bg: EditorBGMSuggestion) => Promise<void>;
  onAddCueSuggestion: (cs: EditorCueSuggestion) => Promise<void>;
  onSaveClipCaptions: (lines: ClipCaptionLine[]) => Promise<void>;
  onRealignClipCaptions: (language: string) => Promise<void>;
  onGenerateClipCaptions: (mode: string, language: string, resume?: boolean) => Promise<void>;
  onCancelClipCaptions: () => Promise<void>;
  onTriageClipCaptions: (mode: string, language: string) => Promise<void>;
  auditionLineKey: string;
  onAuditionCaptionRange: (lineKey: string, startSec: number, endSec: number) => void;
  handleAddNote: () => Promise<void>;
  handleDeleteNote: (noteId: string) => Promise<void>;
  handlePickNoteAttachment: () => Promise<void>;
  handleChatTurn: (text: string, opt?: EditorChatOption) => Promise<void>;
  handleClearChat: () => Promise<void>;
  handleUpdateClipTrim: (clipId: string, field: 'trimStartSec' | 'trimEndSec', val: number) => Promise<void>;
  handleSaveBaseStyleTweak: (patch: { yPositionPct?: number; bgmDuckDb?: number }) => Promise<void>;
  onOpenPath: (path: string) => Promise<void>;
}

export function EditorRightPane({
  rightTab,
  setRightTab,
  workspaceMode,
  playerTab,
  activeProject,
  scope,
  onUpdateScope,
  activeClip,
  activeVersion,
  versionNumbers,
  baseStyle,
  notes,
  noteText,
  setNoteText,
  noteKind,
  setNoteKind,
  noteAttachPath,
  setNoteAttachPath,
  noteThumbs,
  clipCaptions,
  captionProgress,
  whisperStatus,
  currentTime,
  videoDuration,
  videoRef,
  setPlayerTab,
  chatMsgs,
  chatInput,
  setChatInput,
  chatBusy,
  chatRefs,
  setChatRefs,
  liveContextDismissed,
  setLiveContextDismissed,
  chatEndRef,
  handleSwitchVersion,
  onOpenStyleMix,
  bgm,
  bgmHistory,
  audition,
  onSeekTo,
  onUpdateCue,
  onToggleLock,
  onOpenSwapModal,
  onSaveBGM,
  onApplyBGMSuggestion,
  onDownloadFreeBGM,
  onRemoveBGMHistoryItem,
  onCopyBGMCredit,
  onAttachLocalBGMForSuggestion,
  onOpenYouTubeAudioLibrary,
  onAddCueSuggestion,
  onSaveClipCaptions,
  onRealignClipCaptions,
  onGenerateClipCaptions,
  onCancelClipCaptions,
  onTriageClipCaptions,
  auditionLineKey,
  onAuditionCaptionRange,
  handleAddNote,
  handleDeleteNote,
  handlePickNoteAttachment,
  handleChatTurn,
  handleClearChat,
  handleUpdateClipTrim,
  handleSaveBaseStyleTweak,
  onOpenPath,
}: EditorRightPaneProps) {
  const hasUserTurn = chatMsgs.some((m) => m.role === 'user');
  const [downloadingBgmId, setDownloadingBgmId] = useState<string | null>(null);
  const [draftCaptions, setDraftCaptions] = useState<ClipCaptionLine[]>(clipCaptions);
  const [captionsDirty, setCaptionsDirty] = useState(false);
  const [savingCaptions, setSavingCaptions] = useState(false);
  const [cancelingCaptions, setCancelingCaptions] = useState(false);
  const [ccDoneFade, setCcDoneFade] = useState(false);
  const [genPanelOpen, setGenPanelOpen] = useState(false);
  const [genMode, setGenMode] = useState<string>('ai_only');
  const [genLang, setGenLang] = useState<string>('hinglish');
  const [ccFilter, setCcFilter] = useState<'all' | 'unclear'>('all');
  const [ccElapsedSec, setCcElapsedSec] = useState<number>(0);
  const [ccSearchOpen, setCcSearchOpen] = useState(false);
  const [ccSearchQuery, setCcSearchQuery] = useState('');
  const [ccReplaceQuery, setCcReplaceQuery] = useState('');
  const [ccCaseSensitive, setCcCaseSensitive] = useState(false);
  const [ccWholeWord, setCcWholeWord] = useState(false);
  const [ccMatchesOnly, setCcMatchesOnly] = useState(false);
  const [ccMatchCursor, setCcMatchCursor] = useState(0);
  const [ccReplaceUndo, setCcReplaceUndo] = useState<ClipCaptionLine[] | null>(null);
  const lastClipIdRef = useRef<string | undefined>(activeClip?.id);
  const prevGenModeSetRef = useRef(false);
  const ccSearchInputRef = useRef<HTMLInputElement | null>(null);
  const ccLineRefs = useRef<Record<string, HTMLDivElement | null>>({});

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
  const effectiveCcFilter: 'all' | 'unclear' =
    ccFilter === 'unclear' && unclearCount > 0 ? 'unclear' : 'all';

  useEffect(() => {
    if (!isCaptionBusy) {
      setCancelingCaptions(false);
    }
    if (ccPhase === 'done') {
      setCcDoneFade(true);
      setGenPanelOpen(false);
      setCaptionsDirty(false);
      const t = window.setTimeout(() => setCcDoneFade(false), 850);
      return () => window.clearTimeout(t);
    }
    if (ccPhase === 'error' || ccPhase === 'canceled') {
      setCcDoneFade(false);
    }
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
    const ccStep = captionProgress?.stepIndex ?? 0;
    const ccTotal = captionProgress?.totalSteps ?? 0;
    if (pctVal > 0) {
      ccBarWidthPct = Math.min(99, Math.max(3, Math.round(pctVal)));
    } else if (ccTotal > 0 && ccStep > 0) {
      ccBarWidthPct = Math.min(96, Math.max(8, Math.round((ccStep / Math.max(ccTotal, ccStep + 1)) * 100)));
    } else {
      ccBarIndeterminate = true;
      ccBarWidthPct = 42;
    }
  }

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

  useEffect(() => {
    if (whisperStatus && !prevGenModeSetRef.current) {
      prevGenModeSetRef.current = true;
      setGenMode('ai_only');
    }
  }, [whisperStatus]);

  useEffect(() => {
    const clipChanged = lastClipIdRef.current !== activeClip?.id;
    lastClipIdRef.current = activeClip?.id;
    if (clipChanged) {
      setDraftCaptions(clipCaptions);
      setCaptionsDirty(false);
      setGenPanelOpen(false);
      setCcSearchOpen(false);
      setCcSearchQuery('');
      setCcReplaceQuery('');
      setCcMatchesOnly(false);
      setCcMatchCursor(0);
      setCcReplaceUndo(null);
      setCcFilter('all');
      return;
    }
    // Guard active manual edits from being overwritten by background intel reloads on the same clip.
    if (!captionsDirty) {
      setDraftCaptions(clipCaptions);
    }
  }, [clipCaptions, activeClip?.id, captionsDirty]);

  const buildCcRegex = (globalFlag: boolean): RegExp | null => {
    if (!ccSearchQuery) return null;
    const escaped = ccSearchQuery.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    const pattern = ccWholeWord ? `(?<![A-Za-z0-9_])${escaped}(?![A-Za-z0-9_])` : escaped;
    const flags = `${globalFlag ? 'g' : ''}${ccCaseSensitive ? '' : 'i'}`;
    return new RegExp(pattern, flags);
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

  const handleCcReplaceNext = () => {
    if (ccMatches.length === 0) return;
    const singleRe = buildCcRegex(false);
    if (!singleRe) return;
    const target = ccMatches[safeMatchCursor];
    if (!target) return;
    setCcReplaceUndo(draftCaptions);
    setDraftCaptions((prev) =>
      prev.map((ln, idx) =>
        idx === target.lineIdx ? { ...ln, text: ln.text.replace(singleRe, () => ccReplaceQuery) } : ln
      )
    );
    setCaptionsDirty(true);
  };

  const handleCcReplaceAll = () => {
    const testRe = buildCcRegex(false);
    const globalRe = buildCcRegex(true);
    if (!testRe || !globalRe || ccTotalMatchCount === 0) return;
    setCcReplaceUndo(draftCaptions);
    setDraftCaptions((prev) =>
      prev.map((ln) =>
        testRe.test(ln.text)
          ? { ...ln, text: ln.text.replace(globalRe, () => ccReplaceQuery) }
          : ln
      )
    );
    setCaptionsDirty(true);
    setCcMatchCursor(0);
  };

  const hasMultilingualWhisper = Boolean(
    whisperStatus?.installed &&
      (whisperStatus.installedModels ?? []).some((m) => !m.toLowerCase().endsWith('.en'))
  );
  const whisperMissing = Boolean(whisperStatus && !whisperStatus.installed);
  const showHinglishEnWarning =
    (genLang === 'hinglish' || genLang === 'auto' || genLang === 'hi') &&
    genMode !== 'ai_only' &&
    Boolean(whisperStatus?.installed) &&
    !hasMultilingualWhisper;

  const runGenerateCaptions = async (resume = false) => {
    if (!activeClip || isCaptionBusy) return;
    if (
      !resume &&
      captionsDirty &&
      draftCaptions.length > 0 &&
      !window.confirm('Discard your unsaved manual caption edits and regenerate captions?')
    ) {
      return;
    }
    if (resume && captionsDirty) {
      setSavingCaptions(true);
      try {
        await onSaveClipCaptions(draftCaptions);
        setCaptionsDirty(false);
      } finally {
        setSavingCaptions(false);
      }
    }
    await onGenerateClipCaptions(genMode, genLang, resume);
    setCaptionsDirty(false);
    setGenPanelOpen(false);
  };

  const activeBlueprintCount = notes.filter((n) => allowsNote(n, scope)).length;
  const offBlueprintCount = notes.length - activeBlueprintCount;
  const lastCapEndSec = draftCaptions.length > 0 ? draftCaptions[draftCaptions.length - 1].endSec : 0;
  const canResumeCaptions = Boolean(
    activeClip &&
      draftCaptions.length > 0 &&
      activeClip.durationSec > 0 &&
      lastCapEndSec < activeClip.durationSec - 15.0 &&
      !isCaptionBusy
  );
  const ccBusyPctLabel =
    (captionProgress?.percent ?? 0) > 0
      ? `${Math.round(captionProgress!.percent!)}% · ${fmtTime(ccElapsedSec)} · `
      : ccElapsedSec > 0
        ? `${fmtTime(ccElapsedSec)} · `
        : '';

  const runTriageCaptions = async (mode: 'fix_unclear' | 'polish_text') => {
    if (!activeClip || isCaptionBusy || savingCaptions || draftCaptions.length === 0) return;
    if (captionsDirty) {
      setSavingCaptions(true);
      try {
        await onSaveClipCaptions(draftCaptions);
        setCaptionsDirty(false);
      } finally {
        setSavingCaptions(false);
      }
    }
    await onTriageClipCaptions(mode, genLang);
  };

  const chatAllScopeOn = EDIT_SCOPE_ITEMS.every((it) => scope[it.key]);
  const chatPlaceholder = chatAllScopeOn
    ? 'Tell AI Director what to cut...'
    : `Scope: ${formatScopeSummary(scope)} — describe the vibe or paste notes...`;

  return (
  <div
    className="flex-1 min-w-[240px] flex flex-col min-h-0 overflow-hidden"
    style={{ background: 'var(--bg-app)' }}
  >
    {/* Compact Center Pane Header (AI Studio parity) */}
    <div
      className="px-2.5 py-1.5 border-b flex items-center justify-between gap-1.5 shrink-0"
      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
    >
      <div
        className="inline-flex items-center rounded-md border p-0.5 gap-0.5"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
      >
        {(
          [
            { id: 'chat', label: 'Chat', icon: <MessageSquare size={10} /> },
            {
              id: 'notes',
              label:
                offBlueprintCount > 0
                  ? `Blueprint (${activeBlueprintCount} · ${offBlueprintCount} off)`
                  : `Blueprint (${notes.length})`,
              icon: <Paperclip size={10} />,
            },
            { id: 'captions', label: `CC (${draftCaptions.length})`, icon: <Subtitles size={10} /> },
            { id: 'music', label: `Music (${bgmHistory.length})`, icon: <Music2 size={10} /> },
            { id: 'tweaks', label: 'Tweaks', icon: <Sliders size={10} /> },
          ] as const
        ).map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setRightTab(t.id)}
            className={`px-2 py-0.5 rounded text-[10px] font-medium inline-flex items-center gap-1 cursor-pointer ${
              rightTab === t.id ? 'font-semibold' : 'opacity-70 hover:opacity-100'
            }`}
            style={
              rightTab === t.id
                ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
                : undefined
            }
          >
            {t.icon}
            <span>{t.label}</span>
          </button>
        ))}
      </div>

      <div className="flex items-center gap-1 shrink-0">
        {activeProject && (
          <select
            value={activeVersion}
            onChange={(e) => void handleSwitchVersion(Number(e.target.value))}
            className="h-6 px-1.5 rounded border text-[10px] font-mono font-medium outline-none cursor-pointer"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            title="Active edit version"
          >
            {versionNumbers.map((ver) => (
              <option key={ver} value={ver}>
                v{ver}
              </option>
            ))}
          </select>
        )}

        <button
          type="button"
          disabled={!activeProject}
          onClick={onOpenStyleMix}
          className="h-6 px-2 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          title="Channel DNA & Reference Style Mix"
        >
          <Layers size={10} style={{ color: 'var(--accent)' }} />
          <span className="truncate max-w-[90px]">
            {baseStyle?.label || 'DNA'}
            {(activeProject?.styleMix?.imports?.length ?? 0) > 0
              ? ` +${activeProject?.styleMix?.imports?.length}`
              : ''}
          </span>
        </button>

        <button
          type="button"
          disabled={!activeProject || chatBusy}
          onClick={() =>
            handleChatTurn('Resolve 3-layer context', {
              id: 'act-resolve',
              label: 'Resolve Context',
              value: 'resolve_context',
              kind: 'action',
            })
          }
          className="p-1 rounded hover:bg-white/[0.08] disabled:opacity-40 cursor-pointer"
          title="Resolve 3-Layer Director Context into chat"
        >
          <RefreshCw size={11} style={{ color: 'var(--text-muted)' }} />
        </button>

        <button
          type="button"
          disabled={!activeProject || chatBusy}
          onClick={handleClearChat}
          className="p-1 rounded hover:bg-white/[0.08] disabled:opacity-40 cursor-pointer"
          title="Reset Brief Chat"
        >
          <RotateCcw size={11} style={{ color: 'var(--text-muted)' }} />
        </button>
      </div>
    </div>

    {rightTab === 'notes' ? (
      <EditorBlueprintBoard
        activeProject={activeProject}
        scope={scope}
        onUpdateScope={onUpdateScope}
        notes={notes}
        noteText={noteText}
        setNoteText={setNoteText}
        noteKind={noteKind}
        setNoteKind={setNoteKind}
        noteAttachPath={noteAttachPath}
        setNoteAttachPath={setNoteAttachPath}
        noteThumbs={noteThumbs}
        currentTime={currentTime}
        audition={audition}
        onSeekTo={onSeekTo}
        handleAddNote={handleAddNote}
        handlePickNoteAttachment={handlePickNoteAttachment}
        onUpdateCue={onUpdateCue}
        onDeleteCue={handleDeleteNote}
        onToggleLock={onToggleLock}
        onOpenSwapModal={onOpenSwapModal}
      />
    ) : rightTab === 'captions' ? (
      <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
        {!scope.captions && (
          <div
            className="px-2.5 py-1.5 border-b flex items-center justify-between gap-2 text-[10px] shrink-0"
            style={{ borderColor: 'rgba(245, 158, 11, 0.45)', background: 'rgba(245, 158, 11, 0.08)' }}
          >
            <span className="text-amber-200">
              Captions are off in Edit Scope (saved lines preserved, omitted from AI &amp; render).
            </span>
            <button
              type="button"
              disabled={!activeProject}
              onClick={() => void onUpdateScope({ ...scope, captions: true })}
              className="px-2 py-0.5 rounded border text-[9px] font-semibold border-amber-400/55 bg-amber-500/20 text-amber-200 hover:bg-amber-500/30 cursor-pointer shrink-0"
            >
              Enable CC
            </button>
          </div>
        )}
        <div
          className="relative px-2.5 py-1.5 border-b flex items-center justify-between gap-2 shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          <span
            className="text-[10px] truncate min-w-0"
            style={{ color: isCaptionBusy ? 'var(--accent)' : 'var(--text-muted)' }}
            title={isCaptionBusy ? `${ccBusyPctLabel}${captionProgress?.detail || ''}` : undefined}
          >
            {isCaptionBusy
              ? `${ccBusyPctLabel}${captionProgress?.detail || 'Working…'}`
              : captionsDirty
                ? 'Unsaved caption edits'
                : `${draftCaptions.length} caption line(s)`}
          </span>
          <div className="flex items-center gap-1 flex-wrap shrink-0">
            {isCaptionBusy && (
              <button
                type="button"
                disabled={cancelingCaptions || !activeClip}
                onClick={async () => {
                  setCancelingCaptions(true);
                  try {
                    await onCancelClipCaptions();
                  } finally {
                    setCancelingCaptions(false);
                  }
                }}
                className="px-1.5 py-0.5 rounded border text-[9px] inline-flex items-center gap-1 text-rose-300 border-rose-500/40 bg-rose-500/10 hover:bg-rose-500/20 disabled:opacity-45 cursor-pointer"
                title="Cancel active caption job immediately"
              >
                <Square size={8} className="fill-current" />
                {cancelingCaptions ? 'Canceling…' : 'Cancel'}
              </button>
            )}
            {canResumeCaptions && (
              <button
                type="button"
                disabled={isCaptionBusy || savingCaptions || !activeClip}
                onClick={() => void runGenerateCaptions(true)}
                className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 border-emerald-500/45 bg-emerald-500/15 text-emerald-200 hover:bg-emerald-500/25 disabled:opacity-40 cursor-pointer"
                title={`Continue captioning remaining audio from ${fmtTime(lastCapEndSec)} without altering existing lines`}
              >
                <Play size={9} />
                Continue from {fmtTime(lastCapEndSec)}
              </button>
            )}
            {draftCaptions.length > 0 && (
              <>
                <button
                  type="button"
                  disabled={isCaptionBusy || savingCaptions || !activeClip}
                  onClick={() => {
                    const next = !ccSearchOpen;
                    setCcSearchOpen(next);
                    if (next) {
                      window.requestAnimationFrame(() => ccSearchInputRef.current?.focus());
                    }
                  }}
                  className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer hover:opacity-85"
                  style={{
                    borderColor: ccSearchOpen ? 'var(--accent)' : 'var(--border-main)',
                    background: ccSearchOpen ? 'var(--accent-soft)' : 'var(--bg-card)',
                    color: ccSearchOpen ? 'var(--accent)' : 'var(--text-main)',
                  }}
                  title="Search and replace text across captions"
                >
                  <Search size={10} />
                  Find
                </button>
                <button
                  type="button"
                  disabled={isCaptionBusy || savingCaptions || !activeClip}
                  onClick={() => setGenPanelOpen((v) => !v)}
                  className="px-1.5 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer hover:opacity-85"
                  style={{
                    borderColor: genPanelOpen ? 'var(--accent)' : 'var(--border-main)',
                    background: genPanelOpen ? 'var(--accent-soft)' : 'var(--bg-card)',
                    color: genPanelOpen ? 'var(--accent)' : 'var(--text-main)',
                  }}
                  title="Regenerate captions directly from clip audio"
                >
                  {generatingCaptions ? <Loader2 size={10} className="animate-spin" /> : <RefreshCw size={10} />}
                  {generatingCaptions ? 'Generating…' : 'Regenerate'}
                </button>
                <button
                  type="button"
                  disabled={isCaptionBusy || savingCaptions || !activeClip}
                  onClick={() => nudgeDraftCaptions(-0.1)}
                  className="px-1.5 py-0.5 rounded border font-mono text-[9px] disabled:opacity-40 cursor-pointer hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-muted)' }}
                  title="Nudge all caption timings 100ms earlier"
                >
                  −100ms
                </button>
                <button
                  type="button"
                  disabled={isCaptionBusy || savingCaptions || !activeClip}
                  onClick={() => nudgeDraftCaptions(0.1)}
                  className="px-1.5 py-0.5 rounded border font-mono text-[9px] disabled:opacity-40 cursor-pointer hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-muted)' }}
                  title="Nudge all caption timings 100ms later"
                >
                  +100ms
                </button>
                <button
                  type="button"
                  disabled={isCaptionBusy || savingCaptions || !activeClip}
                  onClick={() => void onRealignClipCaptions(genLang)}
                  className="px-2 py-0.5 rounded border text-[10px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-main)' }}
                  title="Align captions & kinetic word timings onto real speech using Whisper + Silero VAD"
                >
                  {realigningCaptions ? <Loader2 size={10} className="animate-spin" /> : <Sparkles size={10} />}
                  {realigningCaptions ? 'Syncing…' : 'Sync Timings'}
                </button>
                <button
                  type="button"
                  disabled={!captionsDirty || savingCaptions || isCaptionBusy || !activeClip}
                  onClick={async () => {
                    setSavingCaptions(true);
                    try {
                      await onSaveClipCaptions(draftCaptions);
                      setCaptionsDirty(false);
                    } finally {
                      setSavingCaptions(false);
                    }
                  }}
                  className="px-2 py-0.5 rounded text-[10px] font-semibold inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer"
                  style={{ background: 'var(--accent)', color: '#111' }}
                >
                  {savingCaptions ? <Loader2 size={10} className="animate-spin" /> : <Save size={10} />}
                  {savingCaptions ? 'Saving…' : 'Save & Sync'}
                </button>
              </>
            )}
          </div>
          {/* 2px hairline divider progress bar scoped strictly to CC tab */}
          <div
            className={`pointer-events-none absolute inset-x-0 bottom-0 h-[2px] overflow-hidden transition-opacity duration-300 ${
              ccBarVisible ? 'opacity-100' : 'opacity-0'
            }`}
          >
            <div
              className={`h-full transition-all duration-300 ease-out ${isCaptionBusy || ccBarIndeterminate ? 'animate-pulse' : ''}`}
              style={{
                width: `${ccBarWidthPct}%`,
                background: ccPhase === 'done' ? '#34d399' : 'var(--accent)',
              }}
            />
          </div>
        </div>
        {ccSearchOpen && draftCaptions.length > 0 && (
          <div
            className="px-2.5 py-2 border-b space-y-1.5 text-[10px] shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
          >
            <div className="flex items-center gap-1 flex-wrap">
              <div className="relative flex-1 min-w-[120px] flex items-center">
                <Search
                  size={10}
                  className="absolute left-1.5 pointer-events-none"
                  style={{ color: 'var(--text-muted)' }}
                />
                <input
                  ref={ccSearchInputRef}
                  type="text"
                  value={ccSearchQuery}
                  onChange={(e) => {
                    setCcSearchQuery(e.target.value);
                    setCcMatchCursor(0);
                  }}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      focusCcMatch(safeMatchCursor + (e.shiftKey ? -1 : 1));
                    } else if (e.key === 'Escape') {
                      setCcSearchOpen(false);
                    }
                  }}
                  placeholder="Find in captions..."
                  className="w-full pl-5 pr-1.5 py-1 rounded border text-[10px] outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </div>
              <button
                type="button"
                onClick={() => {
                  setCcCaseSensitive((v) => !v);
                  setCcMatchCursor(0);
                }}
                className="px-1.5 py-1 rounded border font-mono text-[9px] font-semibold cursor-pointer"
                style={{
                  borderColor: ccCaseSensitive ? 'var(--accent)' : 'var(--border-main)',
                  background: ccCaseSensitive ? 'var(--accent-soft)' : 'var(--bg-app)',
                  color: ccCaseSensitive ? 'var(--accent)' : 'var(--text-muted)',
                }}
                title="Match case"
              >
                Aa
              </button>
              <button
                type="button"
                onClick={() => {
                  setCcWholeWord((v) => !v);
                  setCcMatchCursor(0);
                }}
                className="px-1.5 py-1 rounded border font-mono text-[9px] font-semibold cursor-pointer"
                style={{
                  borderColor: ccWholeWord ? 'var(--accent)' : 'var(--border-main)',
                  background: ccWholeWord ? 'var(--accent-soft)' : 'var(--bg-app)',
                  color: ccWholeWord ? 'var(--accent)' : 'var(--text-muted)',
                }}
                title="Whole word match"
              >
                W
              </button>
              <span
                className="px-1 font-mono text-[9px] shrink-0"
                style={{ color: 'var(--text-muted)' }}
                title={
                  ccSearchQuery
                    ? `${ccTotalMatchCount} match(es) across ${ccMatches.length} line(s)`
                    : 'Enter search text'
                }
              >
                {ccSearchQuery ? `${ccMatches.length > 0 ? safeMatchCursor + 1 : 0}/${ccMatches.length} (${ccTotalMatchCount})` : '0/0'}
              </span>
              <button
                type="button"
                disabled={ccMatches.length === 0}
                onClick={() => focusCcMatch(safeMatchCursor - 1)}
                className="p-1 rounded border disabled:opacity-40 cursor-pointer hover:opacity-85"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-main)' }}
                title="Previous match (Shift+Enter)"
              >
                <ArrowUp size={10} />
              </button>
              <button
                type="button"
                disabled={ccMatches.length === 0}
                onClick={() => focusCcMatch(safeMatchCursor + 1)}
                className="p-1 rounded border disabled:opacity-40 cursor-pointer hover:opacity-85"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-main)' }}
                title="Next match (Enter)"
              >
                <ArrowDown size={10} />
              </button>
              <button
                type="button"
                onClick={() => setCcSearchOpen(false)}
                className="p-1 rounded border cursor-pointer hover:opacity-85"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
                title="Collapse Search & Replace"
              >
                <X size={10} />
              </button>
            </div>
            <div className="flex items-center gap-1 flex-wrap">
              <input
                type="text"
                value={ccReplaceQuery}
                onChange={(e) => setCcReplaceQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && ccMatches.length > 0) {
                    e.preventDefault();
                    handleCcReplaceNext();
                  }
                }}
                placeholder="Replace with..."
                className="flex-1 min-w-[120px] px-1.5 py-1 rounded border text-[10px] outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <button
                type="button"
                onClick={() => setCcMatchesOnly((v) => !v)}
                className="px-1.5 py-1 rounded border text-[9px] font-medium cursor-pointer"
                style={{
                  borderColor: ccMatchesOnly ? 'var(--accent)' : 'var(--border-main)',
                  background: ccMatchesOnly ? 'var(--accent-soft)' : 'var(--bg-app)',
                  color: ccMatchesOnly ? 'var(--accent)' : 'var(--text-muted)',
                }}
                title="Show only lines matching search"
              >
                Matches Only
              </button>
              <button
                type="button"
                disabled={ccMatches.length === 0 || isCaptionBusy || savingCaptions}
                onClick={handleCcReplaceNext}
                className="px-2 py-1 rounded border text-[10px] font-medium disabled:opacity-40 cursor-pointer hover:opacity-85"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)', color: 'var(--text-main)' }}
                title="Replace current highlighted match"
              >
                Replace
              </button>
              <button
                type="button"
                disabled={ccTotalMatchCount === 0 || isCaptionBusy || savingCaptions}
                onClick={handleCcReplaceAll}
                className="px-2 py-1 rounded text-[10px] font-semibold disabled:opacity-40 cursor-pointer"
                style={{ background: 'var(--accent)', color: '#111' }}
                title="Replace all matches across all lines (click Save & Sync to persist)"
              >
                Replace All{ccTotalMatchCount > 0 ? ` (${ccTotalMatchCount})` : ''}
              </button>
              {ccReplaceUndo && (
                <button
                  type="button"
                  disabled={isCaptionBusy || savingCaptions}
                  onClick={() => {
                    setDraftCaptions(ccReplaceUndo);
                    setCcReplaceUndo(null);
                    setCaptionsDirty(true);
                  }}
                  className="px-1.5 py-1 rounded border text-[9px] font-medium inline-flex items-center gap-0.5 cursor-pointer hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
                  title="Undo last replace"
                >
                  <RotateCcw size={9} />
                  Undo
                </button>
              )}
            </div>
          </div>
        )}
        {genPanelOpen && draftCaptions.length > 0 && (
          <div
            className="px-2.5 py-2 border-b space-y-1.5 text-[10px] shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
          >
            <div className="flex items-center gap-1.5 flex-wrap">
              <select
                value={genMode}
                onChange={(e) => setGenMode(e.target.value)}
                disabled={generatingCaptions}
                className="px-1.5 py-1 rounded border text-[10px] outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {CAPTION_MODE_OPTIONS.map((opt) => (
                  <option
                    key={opt.value}
                    value={opt.value}
                    disabled={opt.value === 'whisper_only' && whisperMissing}
                  >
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
            {captionsDirty && (
              <div className="text-[9px] text-amber-300">
                Unsaved edits will be overwritten if you regenerate.
              </div>
            )}
            {showHinglishEnWarning && (
              <div className="text-[9px]" style={{ color: 'var(--text-muted)' }}>
                English-only Whisper installed — AI Audio or multilingual &apos;small&apos; works best for Hinglish.
              </div>
            )}
          </div>
        )}
        {draftCaptions.length > 0 && (
          <div
            className="px-2.5 py-1 border-b flex items-center justify-between gap-1.5 flex-wrap shrink-0 text-[10px]"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
          >
            <div
              className="inline-flex items-center rounded border p-0.5 gap-0.5"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              <button
                type="button"
                onClick={() => setCcFilter('all')}
                className={`px-1.5 py-0.5 rounded text-[9px] font-medium cursor-pointer ${
                  effectiveCcFilter === 'all' ? 'font-semibold' : 'opacity-70 hover:opacity-100'
                }`}
                style={
                  effectiveCcFilter === 'all'
                    ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
                    : undefined
                }
              >
                All ({draftCaptions.length})
              </button>
              {unclearCount > 0 && (
                <button
                  type="button"
                  onClick={() => setCcFilter('unclear')}
                  className={`px-1.5 py-0.5 rounded text-[9px] font-medium cursor-pointer ${
                    effectiveCcFilter === 'unclear'
                      ? 'font-semibold bg-amber-500/20 text-amber-300'
                      : 'text-amber-300/80 hover:text-amber-200'
                  }`}
                  title="Filter to unclear caption lines needing review or audio repair"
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
                  onClick={() => void runTriageCaptions('fix_unclear')}
                  className="px-1.5 py-0.5 rounded border text-[9px] font-medium inline-flex items-center gap-1 border-amber-500/45 bg-amber-500/15 text-amber-200 hover:bg-amber-500/25 disabled:opacity-40 cursor-pointer"
                  title="Re-transcribe ONLY the unclear segments cleanly using stitched +-0.5s audio windows"
                >
                  {triagingFixUnclear ? <Loader2 size={9} className="animate-spin" /> : <Sparkles size={9} />}
                  {triagingFixUnclear ? 'Fixing…' : `Fix ${unclearCount} Unclear`}
                </button>
              )}
              <button
                type="button"
                disabled={isCaptionBusy || savingCaptions || !activeClip}
                onClick={() => void runTriageCaptions('polish_text')}
                className="px-1.5 py-0.5 rounded border text-[9px] font-medium inline-flex items-center gap-1 disabled:opacity-40 cursor-pointer hover:opacity-85"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-main)' }}
                title="Fast text-only AI spelling & Romanized Hinglish cleanup (zero audio upload)"
              >
                {triagingPolish ? <Loader2 size={9} className="animate-spin" /> : <Sparkles size={9} />}
                {triagingPolish ? 'Polishing…' : 'Polish Hinglish'}
              </button>
            </div>
          </div>
        )}
        <div className={`flex-1 overflow-y-auto p-2 space-y-1.5 ${!scope.captions ? 'opacity-65' : ''}`}>
          {draftCaptions.length === 0 ? (
            <div
              className="rounded-lg border p-3 space-y-2.5 text-[11px]"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <div className="space-y-0.5">
                <div className="font-semibold flex items-center gap-1.5">
                  <Subtitles size={13} style={{ color: 'var(--accent)' }} />
                  <span>Generate Captions Directly in AI Editor</span>
                </div>
                <p className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                  Extract speech-synced, Hinglish-clean captions directly from this clip&apos;s audio — no Clips Studio required.
                </p>
              </div>
              {!activeClip ? (
                <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                  Select or add a local video clip first.
                </div>
              ) : (
                <>
                  <div className="grid grid-cols-2 gap-1.5 text-[10px]">
                    <label className="space-y-0.5">
                      <span className="block text-[9px] uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                        Mode
                      </span>
                      <select
                        value={genMode}
                        onChange={(e) => setGenMode(e.target.value)}
                        disabled={generatingCaptions}
                        className="w-full px-1.5 py-1 rounded border text-[10px] outline-none"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      >
                        {CAPTION_MODE_OPTIONS.map((opt) => (
                          <option
                            key={opt.value}
                            value={opt.value}
                            disabled={opt.value === 'whisper_only' && whisperMissing}
                          >
                            {opt.label}
                          </option>
                        ))}
                      </select>
                    </label>
                    <label className="space-y-0.5">
                      <span className="block text-[9px] uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                        Language
                      </span>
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
                  {whisperMissing && (
                    <div className="text-[9px]" style={{ color: 'var(--text-muted)' }}>
                      Whisper not installed — <strong>AI Audio</strong> works now, or install Whisper in Settings.
                    </div>
                  )}
                  {showHinglishEnWarning && (
                    <div className="text-[9px]" style={{ color: 'var(--text-muted)' }}>
                      English-only Whisper installed — AI Audio or multilingual &apos;small&apos; works best for Hinglish.
                    </div>
                  )}
                  {isCaptionBusy ? (
                    <div className="flex items-center gap-1.5">
                      <div
                        className="flex-1 py-1.5 px-2.5 rounded-md border text-[11px] font-medium inline-flex items-center gap-1.5 min-w-0"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      >
                        <Loader2 size={12} className="animate-spin shrink-0" style={{ color: 'var(--accent)' }} />
                        <span className="truncate">{ccBusyPctLabel}{captionProgress?.detail || 'Generating Captions…'}</span>
                      </div>
                      <button
                        type="button"
                        disabled={cancelingCaptions}
                        onClick={async () => {
                          setCancelingCaptions(true);
                          try {
                            await onCancelClipCaptions();
                          } finally {
                            setCancelingCaptions(false);
                          }
                        }}
                        className="py-1.5 px-2.5 rounded-md border text-[11px] font-semibold inline-flex items-center gap-1 text-rose-300 border-rose-500/40 bg-rose-500/10 hover:bg-rose-500/20 disabled:opacity-45 cursor-pointer shrink-0"
                      >
                        <Square size={10} className="fill-current" />
                        <span>{cancelingCaptions ? 'Canceling…' : 'Cancel'}</span>
                      </button>
                    </div>
                  ) : (
                    <button
                      type="button"
                      disabled={isCaptionBusy || !activeClip?.sourcePath}
                      onClick={() => void runGenerateCaptions()}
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
          ) : (
            draftCaptions.map((ln, idx) => {
              if (effectiveCcFilter === 'unclear' && !ln.unclear) return null;
              const lineKey = ln.id || String(idx);
              const isSearchMatch = Boolean(ccMatchTestRegex && ccMatchTestRegex.test(ln.text));
              if (ccSearchOpen && ccMatchesOnly && ccMatchTestRegex && !isSearchMatch) return null;
              const active = currentTime >= ln.startSec && currentTime <= ln.endSec;
              const isUnclear = Boolean(ln.unclear);
              const isFocusedMatch = ccSearchOpen && activeMatchLineKey === lineKey;
              const playingThisLine = auditionLineKey === lineKey;
              return (
                <div
                  key={lineKey}
                  ref={(el) => {
                    ccLineRefs.current[lineKey] = el;
                  }}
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
                            : 'var(--border-main)',
                  }}
                >
                  <div className="flex items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => onAuditionCaptionRange(lineKey, ln.startSec, ln.endSec)}
                      className="p-0.5 rounded border hover:opacity-85 shrink-0 cursor-pointer"
                      style={{
                        background: playingThisLine ? 'var(--accent-soft)' : 'var(--bg-app)',
                        borderColor: playingThisLine ? 'var(--accent)' : 'var(--border-main)',
                        color: playingThisLine ? 'var(--accent)' : 'var(--text-muted)',
                      }}
                      title={playingThisLine ? 'Pause line audition' : `Play [${fmtTime(ln.startSec)}..${fmtTime(ln.endSec)}]`}
                    >
                      {playingThisLine ? <Pause size={9} /> : <Play size={9} />}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setPlayerTab('clip');
                        if (videoRef.current) videoRef.current.currentTime = ln.startSec;
                      }}
                      className="font-mono text-[10px] shrink-0 hover:underline cursor-pointer"
                      style={{ color: 'var(--accent)' }}
                      title="Seek player to caption start"
                    >
                      {fmtTime(ln.startSec)}
                    </button>
                    <input
                      type="number"
                      step={0.1}
                      value={ln.startSec}
                      onChange={(e) => {
                        const val = Number(e.target.value);
                        setDraftCaptions((prev) =>
                          prev.map((x, i) => (i === idx ? { ...x, startSec: Number.isFinite(val) ? val : x.startSec } : x))
                        );
                        setCaptionsDirty(true);
                      }}
                      className="w-12 px-1 py-0.5 rounded border font-mono text-[9px] outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      title="Start (s)"
                    />
                    <span className="text-[9px]" style={{ color: 'var(--text-muted)' }}>–</span>
                    <input
                      type="number"
                      step={0.1}
                      value={ln.endSec}
                      onChange={(e) => {
                        const val = Number(e.target.value);
                        setDraftCaptions((prev) =>
                          prev.map((x, i) => (i === idx ? { ...x, endSec: Number.isFinite(val) ? val : x.endSec } : x))
                        );
                        setCaptionsDirty(true);
                      }}
                      className="w-12 px-1 py-0.5 rounded border font-mono text-[9px] outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      title="End (s)"
                    />
                    <select
                      value={ln.effect || ''}
                      onChange={(e) => {
                        const val = e.target.value;
                        setDraftCaptions((prev) =>
                          prev.map((x, i) => (i === idx ? { ...x, effect: val } : x))
                        );
                        setCaptionsDirty(true);
                      }}
                      className="px-1 py-0.5 rounded border text-[9px] outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                      title="Kinetic caption effect"
                    >
                      <option value="">auto</option>
                      <option value="standard">standard</option>
                      <option value="countdown">countdown</option>
                      <option value="repeat_scatter">repeat</option>
                      <option value="scream_escalate">scream</option>
                      <option value="slam">slam</option>
                      <option value="whisper">whisper</option>
                    </select>
                    <button
                      type="button"
                      onClick={() => {
                        setDraftCaptions((prev) =>
                          prev.map((x, i) => (i === idx ? { ...x, unclear: !x.unclear } : x))
                        );
                        setCaptionsDirty(true);
                      }}
                      className={`ml-auto px-1.5 py-0.5 rounded border text-[9px] font-medium cursor-pointer ${
                        isUnclear
                          ? 'border-amber-400/55 bg-amber-500/20 text-amber-300'
                          : 'opacity-55 hover:opacity-100'
                      }`}
                      style={
                        isUnclear
                          ? undefined
                          : { borderColor: 'var(--border-main)', color: 'var(--text-muted)' }
                      }
                      title={
                        isUnclear
                          ? 'Marked unclear for audio repair (click to clear flag)'
                          : 'Flag line as unclear for surgical audio repair'
                      }
                    >
                      {isUnclear ? '? Unclear' : '?'}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setDraftCaptions((prev) => prev.filter((_, i) => i !== idx));
                        setCaptionsDirty(true);
                      }}
                      className="p-0.5 hover:text-rose-400 cursor-pointer"
                      title="Delete caption line"
                    >
                      <X size={11} />
                    </button>
                  </div>
                  <input
                    type="text"
                    value={ln.text}
                    onChange={(e) => {
                      const val = e.target.value;
                      setDraftCaptions((prev) =>
                        prev.map((x, i) => (i === idx ? { ...x, text: val, unclear: false } : x))
                      );
                      setCaptionsDirty(true);
                    }}
                    className="w-full px-1.5 py-1 rounded border text-[11px] outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>
              );
            })
          )}
        </div>
      </div>
    ) : rightTab === 'music' ? (
      <div className="flex-1 overflow-y-auto p-2.5 space-y-2">
        {!scope.bgm && (
          <div
            className="rounded-lg border px-2.5 py-1.5 flex items-center justify-between gap-2 text-[10px]"
            style={{ borderColor: 'rgba(245, 158, 11, 0.45)', background: 'rgba(245, 158, 11, 0.08)' }}
          >
            <span className="text-amber-200">
              BGM is off in Edit Scope (bgm.json preserved, muted in render &amp; AI).
            </span>
            <button
              type="button"
              disabled={!activeProject}
              onClick={() => void onUpdateScope({ ...scope, bgm: true })}
              className="px-2 py-0.5 rounded border text-[9px] font-semibold border-amber-400/55 bg-amber-500/20 text-amber-200 hover:bg-amber-500/30 cursor-pointer shrink-0"
            >
              Enable BGM
            </button>
          </div>
        )}
        {bgm.enabled && bgm.path && (
          <div
            className="rounded-lg border px-2.5 py-2 space-y-1.5 text-[10px]"
            style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--accent)' }}
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5 min-w-0 font-semibold">
                <Music2 size={11} style={{ color: 'var(--accent)' }} className="shrink-0" />
                <span className="truncate">{bgm.name || basename(bgm.path)}</span>
              </div>
              <button
                type="button"
                onClick={() => void onSaveBGM({ ...bgm, autoDuck: !(bgm.autoDuck ?? true) })}
                className="px-1.5 py-0.5 rounded border text-[9px] font-medium cursor-pointer"
                style={{
                  background: (bgm.autoDuck ?? true) ? 'var(--accent-soft)' : 'var(--bg-card)',
                  borderColor: (bgm.autoDuck ?? true) ? 'var(--accent)' : 'var(--border-main)',
                  color: (bgm.autoDuck ?? true) ? 'var(--accent)' : 'var(--text-muted)',
                }}
                title="Auto-duck BGM under speech and mute on audible cutaways/punchlines"
              >
                Duck: {(bgm.autoDuck ?? true) ? 'On' : 'Off'}
              </button>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-[9px] font-mono shrink-0" style={{ color: 'var(--text-muted)' }}>
                {bgm.volumeDb} dB
              </span>
              <input
                type="range"
                min={-36}
                max={0}
                step={1}
                value={bgm.volumeDb}
                onChange={(e) => void onSaveBGM({ ...bgm, volumeDb: Number(e.target.value) })}
                className="flex-1 min-w-0"
              />
            </div>
          </div>
        )}
        {bgmHistory.length === 0 ? (
          <div className="text-[11px] p-2 rounded-lg border" style={{ color: 'var(--text-muted)', borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}>
            No BGM tracks discovered for this project yet. Ask the AI Director for BGM suggestions or click the sparkle button in the BGM bar.
          </div>
        ) : (
          bgmHistory.map((bg) => {
            const hasLocal = Boolean(bg.assetPath);
            const isIncompetech = !hasLocal && bg.source === 'incompetech' && Boolean(bg.previewUrl || bg.downloadUrl);
            const audioSource = hasLocal ? bg.assetPath! : isIncompetech ? bg.previewUrl || '' : '';
            const canPlay = Boolean(audioSource);
            const isActiveBGM =
              hasLocal &&
              bgm.enabled &&
              (bgm.path || '').toLowerCase() === (bg.assetPath || '').toLowerCase();
            const isThisAudio = canPlay && audition.playingPath === audioSource;
            const isPlayingThis = isThisAudio && audition.isPlaying;
            const isLoadingThis = isThisAudio && audition.loading;
            const isDownloading = downloadingBgmId === bg.id;
            const totalDur = audition.duration || bg.durationSec || 0;

            return (
              <div
                key={bg.id}
                className="rounded-lg border p-2 space-y-1.5 text-[10px]"
                style={{
                  background: isActiveBGM ? 'var(--accent-soft)' : 'var(--bg-card)',
                  borderColor: isActiveBGM ? 'var(--accent)' : 'var(--border-main)',
                }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5 min-w-0">
                    {canPlay ? (
                      <button
                        type="button"
                        onClick={() => void audition.toggle(audioSource)}
                        className="w-7 h-7 rounded-md border flex items-center justify-center shrink-0 cursor-pointer"
                        style={{
                          background: isPlayingThis ? 'var(--accent-soft)' : 'var(--bg-app)',
                          borderColor: isPlayingThis ? 'var(--accent)' : 'var(--border-main)',
                          color: isPlayingThis ? 'var(--accent)' : 'inherit',
                        }}
                        title={isPlayingThis ? 'Pause' : 'Play preview'}
                      >
                        {isLoadingThis ? <Loader2 size={11} className="animate-spin" /> : isPlayingThis ? <Pause size={11} /> : <Play size={11} />}
                      </button>
                    ) : (
                      <div className="w-7 h-7 rounded-md border flex items-center justify-center shrink-0" style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--accent)' }}>
                        <Music2 size={11} />
                      </div>
                    )}
                    <div className="min-w-0">
                      <div className="font-semibold text-[11px] truncate">
                        {bg.title}{bg.artist ? ` — ${bg.artist}` : ''}
                      </div>
                      <div className="truncate" style={{ color: 'var(--text-muted)' }}>
                        {bg.mood ? `${bg.mood} · ` : ''}{bg.reason || (hasLocal ? 'Local Vault' : bg.source)}
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-1 shrink-0">
                    {bg.attributionText && (
                      <button
                        type="button"
                        onClick={() => void onCopyBGMCredit(bg.attributionText!)}
                        className="px-1.5 py-1 rounded border text-[10px] inline-flex items-center gap-1 hover:opacity-85 cursor-pointer"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                        title="Copy CC BY 4.0 attribution"
                      >
                        <Copy size={10} />
                      </button>
                    )}
                    {hasLocal ? (
                      <button
                        type="button"
                        disabled={!scope.bgm}
                        onClick={() => void onApplyBGMSuggestion(bg)}
                        className="px-2 py-1 rounded text-[10px] font-semibold inline-flex items-center gap-1 cursor-pointer disabled:opacity-40"
                        style={{
                          background: isActiveBGM ? 'rgba(52,211,153,0.18)' : 'var(--accent)',
                          color: isActiveBGM ? '#6ee7b7' : '#111',
                        }}
                      >
                        {isActiveBGM ? <><Check size={10} /> Active</> : 'Use'}
                      </button>
                    ) : isIncompetech ? (
                      <button
                        type="button"
                        disabled={isDownloading || !scope.bgm}
                        onClick={() => {
                          setDownloadingBgmId(bg.id);
                          void onDownloadFreeBGM(bg).finally(() => setDownloadingBgmId((c) => (c === bg.id ? null : c)));
                        }}
                        className="px-2 py-1 rounded text-[10px] font-semibold inline-flex items-center gap-1 disabled:opacity-60 cursor-pointer"
                        style={{ background: 'var(--accent)', color: '#111' }}
                      >
                        {isDownloading ? <Loader2 size={10} className="animate-spin" /> : <Download size={10} />}
                        {isDownloading ? 'Saving…' : 'Download & Use'}
                      </button>
                    ) : (
                      <button
                        type="button"
                        onClick={() => void onOpenYouTubeAudioLibrary(bg)}
                        className="px-2 py-1 rounded border text-[10px] inline-flex items-center gap-1 cursor-pointer"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      >
                        <ExternalLink size={10} /> YT Studio
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={() => void onRemoveBGMHistoryItem(bg.id)}
                      className="p-1 hover:text-rose-400 cursor-pointer"
                      title="Remove from Music History"
                    >
                      <Trash2 size={11} />
                    </button>
                  </div>
                </div>
                {canPlay && isThisAudio && (
                  <div className="flex items-center gap-2 pt-0.5">
                    <input
                      type="range"
                      min={0}
                      max={totalDur || 100}
                      step={0.1}
                      value={audition.currentTime}
                      onChange={(e) => audition.seek(Number(e.target.value))}
                      className="flex-1 h-1"
                    />
                    <span className="font-mono text-[9px] shrink-0" style={{ color: 'var(--text-muted)' }}>
                      {fmtTime(audition.currentTime)} / {fmtTime(totalDur)}
                    </span>
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
    ) : rightTab === 'chat' ? (
      <div className="flex-1 flex flex-col min-h-0">

        {/* Compact Live Brief pill */}
        {activeProject?.brief && (
          <div
            className="px-2.5 py-1.5 border-b text-[10px] shrink-0 flex items-start gap-1.5"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <Sparkles size={10} className="shrink-0 mt-0.5" style={{ color: 'var(--accent)' }} />
            <span
              className="line-clamp-2 whitespace-pre-wrap"
              style={{ color: 'var(--text-muted)' }}
              title={activeProject.brief}
            >
              {activeProject.brief}
            </span>
          </div>
        )}

        {/* Chat Thread with Option Chips */}
        <div className="flex-1 overflow-y-auto p-2.5 space-y-2.5">
          {!activeProject ? (
            <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              Create or select a project to start shaping your edit brief.
            </div>
          ) : (
            chatMsgs.map((msg) => (
              <div
                key={msg.id}
                className={`flex flex-col ${
                  msg.role === 'user' ? 'items-end' : 'items-start'
                } gap-1.5`}
              >
                <div
                  className={`rounded-xl px-2.5 py-2 text-[11px] max-w-[95%] border ${
                    msg.tag === 'context_resolved' ? 'font-mono text-[10px] whitespace-pre-wrap' : ''
                  }`}
                  style={{
                    background:
                      msg.role === 'user' ? 'var(--accent-soft)' : 'var(--bg-card)',
                    borderColor:
                      msg.role === 'user' ? 'var(--accent)' : 'var(--border-main)',
                  }}
                >
                  {msg.tag === 'context_resolved' ? (
                    msg.text
                  ) : (
                    <ChatMarkdown text={msg.text} />
                  )}
                </div>
                {msg.bgmSuggestions && msg.bgmSuggestions.length > 0 && (
                  <button
                    type="button"
                    onClick={() => setRightTab('music')}
                    className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-[10px] font-medium hover:opacity-85 cursor-pointer"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
                  >
                    <Music2 size={10} />
                    <span>{msg.bgmSuggestions.length} BGM track{msg.bgmSuggestions.length === 1 ? '' : 's'} saved to Music →</span>
                  </button>
                )}

                {msg.cueSuggestions && msg.cueSuggestions.length > 0 && (
                  <div className="flex flex-wrap gap-1.5 max-w-[95%]">
                    {msg.cueSuggestions.map((cs) => {
                      const alreadyAdded = notes.some(
                        (n) =>
                          n.kind === cs.kind &&
                          Math.abs(n.timestampSec - cs.timestampSec) < 0.25 &&
                          ((cs.assetPath && n.assetPath === cs.assetPath) || n.text === cs.title)
                      );
                      const isSfx = cs.kind === 'sfx' && Boolean(cs.assetPath);
                      const playingSfx = isSfx && audition.playingPath === cs.assetPath && audition.isPlaying;
                      return (
                        <div
                          key={cs.id}
                          className="rounded-lg border px-2 py-1 flex items-center gap-1.5 text-[10px]"
                          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                          title={cs.reason || cs.title}
                        >
                          {isSfx && (
                            <button
                              type="button"
                              onClick={() => void audition.toggle(cs.assetPath!)}
                              className="p-0.5 rounded hover:bg-white/[0.08] cursor-pointer"
                              style={{ color: playingSfx ? 'var(--accent)' : 'var(--text-muted)' }}
                            >
                              {playingSfx ? <Pause size={10} /> : <Play size={10} />}
                            </button>
                          )}
                          <span className="font-mono text-[9px]" style={{ color: 'var(--accent)' }}>
                            {fmtTime(cs.timestampSec)}
                          </span>
                          <span className="font-medium truncate max-w-[140px]">{cs.title}</span>
                          <button
                            type="button"
                            disabled={alreadyAdded}
                            onClick={() => void onAddCueSuggestion(cs)}
                            className="px-1.5 py-0.5 rounded text-[9px] font-semibold inline-flex items-center gap-0.5 disabled:opacity-60 cursor-pointer"
                            style={{
                              background: alreadyAdded ? 'rgba(52,211,153,0.18)' : 'var(--accent-soft)',
                              color: alreadyAdded ? '#6ee7b7' : 'var(--accent)',
                            }}
                          >
                            {alreadyAdded ? (
                              <>
                                <Check size={9} /> Added
                              </>
                            ) : (
                              <>
                                <Plus size={9} /> Blueprint
                              </>
                            )}
                          </button>
                        </div>
                      );
                    })}
                  </div>
                )}

                {msg.options &&
                  msg.options.length > 0 &&
                  !(hasUserTurn && msg.tag === 'brief_start') && (
                  <div className="flex flex-wrap gap-1.5 max-w-[95%]">
                    {msg.options.map((opt) => (
                      <button
                        key={opt.id}
                        type="button"
                        disabled={chatBusy}
                        onClick={() => handleChatTurn(opt.label, opt)}
                        className="px-2 py-1 rounded-full border text-[10px] font-medium hover:opacity-85 disabled:opacity-40"
                        style={{
                          background: opt.recommended
                            ? 'var(--accent-soft)'
                            : 'var(--bg-app)',
                          borderColor: opt.recommended
                            ? 'var(--accent)'
                            : 'var(--border-main)',
                          color: opt.recommended ? 'var(--accent)' : 'inherit',
                        }}
                      >
                        {opt.label}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            ))
          )}
          {chatBusy && (
            <div className="flex items-start">
              <div
                className="rounded-xl px-2.5 py-1.5 text-[11px] border flex items-center gap-1.5"
                style={{
                  background: 'var(--bg-card)',
                  borderColor: 'var(--border-main)',
                  color: 'var(--text-muted)',
                }}
              >
                <Loader2 size={11} className="animate-spin" style={{ color: 'var(--accent)' }} />
                <span>Thinking…</span>
              </div>
            </div>
          )}
          <div ref={chatEndRef} />
        </div>

        {/* Chat Reference Chips from Assets Explorer */}
        {chatRefs.length > 0 && (
          <div
            className="px-2 py-1 border-t flex flex-wrap gap-1 shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            {chatRefs.map((r) => (
              <span
                key={r.path}
                className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[9px]"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
              >
                <span className="truncate max-w-[120px]">{r.name}</span>
                <button
                  type="button"
                  onClick={() => setChatRefs((prev) => prev.filter((x) => x.path !== r.path))}
                  className="hover:text-rose-400"
                >
                  <X size={9} />
                </button>
              </span>
            ))}
          </div>
        )}

        {/* Interactive Edit Scope Strip */}
        {activeProject && (
          <div
            className="px-2 py-1 border-t flex items-center gap-1 overflow-x-auto shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
            title="Active Edit Scope — click any badge to toggle"
          >
            <span className="text-[9px] font-semibold uppercase tracking-wider shrink-0 mr-0.5" style={{ color: 'var(--text-muted)' }}>
              Scope
            </span>
            {EDIT_SCOPE_ITEMS.map((it) => {
              const on = scope[it.key];
              return (
                <button
                  key={it.key}
                  type="button"
                  disabled={chatBusy}
                  onClick={() => void onUpdateScope({ ...scope, [it.key]: !on })}
                  className={`px-1.5 py-0.5 rounded border text-[9px] shrink-0 cursor-pointer disabled:opacity-45 ${
                    on ? 'font-medium' : 'opacity-45 line-through'
                  }`}
                  style={
                    on
                      ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                      : { background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }
                  }
                >
                  {it.shortLabel}
                </button>
              );
            })}
          </div>
        )}

        {/* Live Studio / Preview Context Pill */}
        {activeProject && (
          <LiveContextPill
            workspaceMode={workspaceMode}
            playerTab={playerTab}
            activeVersion={activeVersion}
            activeClipLabel={activeClip?.label}
            activeClipId={activeClip?.id}
            fallbackTime={currentTime}
            fallbackDuration={videoDuration}
            dismissed={liveContextDismissed}
            onSetDismissed={setLiveContextDismissed}
          />
        )}

        {/* Chat Composer */}
        <div
          className="p-2 border-t flex items-center gap-1.5 shrink-0"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <button
            type="button"
            disabled={!activeProject || chatBusy}
            onClick={() =>
              handleChatTurn(
                `Start editing the video now. Analyze my clips/captions, place AI timeline markers, write versions/v${activeVersion}.workflow.json, and render the draft if Kinocut is installed.`,
                {
                  id: 'act-edit-now',
                  label: 'Edit Now',
                  value: 'start_edit',
                  kind: 'start_edit',
                }
              )
            }
            className="px-2 py-1.5 rounded-lg border text-[10px] font-semibold flex items-center gap-1 shrink-0 hover:opacity-90 disabled:opacity-40"
            style={{
              background: 'var(--accent-soft)',
              borderColor: 'var(--accent)',
              color: 'var(--accent)',
            }}
            title="Jump straight into editing & building the workflow spec"
          >
            <Play size={10} /> Edit
          </button>
          <input
            type="text"
            value={chatInput}
            disabled={!activeProject || chatBusy}
            onChange={(e) => setChatInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && chatInput.trim()) handleChatTurn(chatInput);
            }}
            placeholder={chatPlaceholder}
            className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border text-[11px] outline-none"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          />
          <button
            type="button"
            disabled={!activeProject || chatBusy || !chatInput.trim()}
            onClick={() => handleChatTurn(chatInput)}
            className="p-1.5 rounded-lg disabled:opacity-40"
            style={{ background: 'var(--accent)', color: '#111' }}
          >
            {chatBusy ? <Loader2 size={13} className="animate-spin" /> : <Send size={13} />}
          </button>
        </div>
      </div>
    ) : (
      <div className="flex-1 overflow-y-auto p-3 space-y-3 text-xs">
        <div
          className="rounded-lg border p-2.5 space-y-2"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <div className="font-semibold text-[11px]">
            Selected Clip Trim {activeClip ? `(${activeClip.label})` : ''}
          </div>
          {activeClip ? (
            <>
              <label className="block space-y-1">
                <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  Trim Start: {activeClip.trimStartSec.toFixed(1)}s
                </span>
                <input
                  type="range"
                  min={0}
                  max={Math.max(30, activeClip.durationSec || 60)}
                  step={0.1}
                  value={activeClip.trimStartSec}
                  onChange={(e) =>
                    handleUpdateClipTrim(activeClip.id, 'trimStartSec', Number(e.target.value))
                  }
                  className="w-full"
                />
              </label>
              <label className="block space-y-1">
                <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  Trim End:{' '}
                  {activeClip.trimEndSec === 0
                    ? 'Full'
                    : `${activeClip.trimEndSec.toFixed(1)}s`}
                </span>
                <input
                  type="range"
                  min={0}
                  max={Math.max(30, activeClip.durationSec || 60)}
                  step={0.1}
                  value={activeClip.trimEndSec}
                  onChange={(e) =>
                    handleUpdateClipTrim(activeClip.id, 'trimEndSec', Number(e.target.value))
                  }
                  className="w-full"
                />
              </label>
            </>
          ) : (
            <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              Select a clip card in the storyboard below to adjust trim.
            </div>
          )}
        </div>

        {baseStyle && (
          <div
            className="rounded-lg border p-2.5 space-y-2.5"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="font-semibold text-[11px]">Channel DNA Quick Tweaks</div>
            <label className="block space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Caption Y-Position: {baseStyle.constants.captions.yPositionPct}%
              </span>
              <input
                type="range"
                min={20}
                max={85}
                step={1}
                value={baseStyle.constants.captions.yPositionPct}
                onChange={(e) =>
                  handleSaveBaseStyleTweak({ yPositionPct: Number(e.target.value) })
                }
                className="w-full"
              />
            </label>
            <label className="block space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                BGM Ducking Volume: {baseStyle.constants.audio.bgmDuckDb} dB
              </span>
              <input
                type="range"
                min={-30}
                max={-4}
                step={1}
                value={baseStyle.constants.audio.bgmDuckDb}
                onChange={(e) =>
                  handleSaveBaseStyleTweak({ bgmDuckDb: Number(e.target.value) })
                }
                className="w-full"
              />
            </label>
          </div>
        )}
      </div>
    )}
  </div>
  );
}
