import React from 'react';
import {
  FolderOpen,
  Layers,
  MessageSquare,
  Music2,
  Paperclip,
  RefreshCw,
  RotateCcw,
  Sliders,
  Subtitles,
} from 'lucide-react';
import type {
  ClipCaptionLine,
  EditorBGMConfig,
  EditorBGMHistoryItem,
  EditorBGMSuggestion,
  EditorCaptionBaseline,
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
import { allowsNote, EDIT_SCOPE_ITEMS, formatScopeSummary, type PlayerTab, type RightTab } from './helpers';
import { EditorBlueprintBoard } from './EditorBlueprintBoard';
import { EditorCaptionTab } from './EditorCaptionTab';
import { EditorChatTab } from './EditorChatTab';
import { EditorMusicTab } from './EditorMusicTab';
import { EditorTweaksTab } from './EditorTweaksTab';
import type { AudioAuditionController } from './useAudioAudition';

export interface EditorRightPaneProps {
  rightTab: RightTab;
  setRightTab: React.Dispatch<React.SetStateAction<RightTab>>;
  playerTab: PlayerTab;
  activeProject: EditorProject | null;
  scope: EditorEditScope;
  onUpdateScope: (next: EditorEditScope) => Promise<void>;
  onUpdateCaptionBaseline: (next: EditorCaptionBaseline) => Promise<void>;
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
  playerTab,
  activeProject,
  scope,
  onUpdateScope,
  onUpdateCaptionBaseline,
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
  onGenerateCommentsForClip,
  onRegenerateLineExpression,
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
  const [draftCaptions, setDraftCaptions] = React.useState<ClipCaptionLine[]>(clipCaptions);
  const [captionsDirty, setCaptionsDirty] = React.useState(false);
  const lastClipIdRef = React.useRef<string | undefined>(activeClip?.id);

  React.useEffect(() => {
    const clipChanged = lastClipIdRef.current !== activeClip?.id;
    lastClipIdRef.current = activeClip?.id;
    if (clipChanged) {
      setDraftCaptions(clipCaptions);
      setCaptionsDirty(false);
      return;
    }
    if (!captionsDirty) {
      setDraftCaptions(clipCaptions);
    }
  }, [clipCaptions, activeClip?.id, captionsDirty]);

  const activeBlueprintCount = notes.filter((n) => allowsNote(n, scope)).length;
  const offBlueprintCount = notes.length - activeBlueprintCount;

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

    <div className="relative flex-1 min-h-0 overflow-hidden">
    <div
      aria-hidden={rightTab !== 'notes'}
      className={
        rightTab === 'notes'
          ? 'absolute inset-0 flex flex-col min-h-0 overflow-hidden'
          : 'absolute inset-0 flex flex-col min-h-0 overflow-hidden invisible pointer-events-none'
      }
    >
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
    </div>
    <div
      aria-hidden={rightTab !== 'captions'}
      className={
        rightTab === 'captions'
          ? 'absolute inset-0 flex flex-col min-h-0 overflow-hidden'
          : 'absolute inset-0 flex flex-col min-h-0 overflow-hidden invisible pointer-events-none'
      }
    >
      <EditorCaptionTab
        activeProject={activeProject}
        scope={scope}
        onUpdateScope={onUpdateScope}
        onUpdateCaptionBaseline={onUpdateCaptionBaseline}
        activeClip={activeClip}
        baseStyle={baseStyle}
        clipCaptions={clipCaptions}
        captionProgress={captionProgress}
        whisperStatus={whisperStatus}
        currentTime={currentTime}
        videoRef={videoRef}
        setPlayerTab={setPlayerTab}
        draftCaptions={draftCaptions}
        setDraftCaptions={setDraftCaptions}
        captionsDirty={captionsDirty}
        setCaptionsDirty={setCaptionsDirty}
        onSaveClipCaptions={onSaveClipCaptions}
        onRealignClipCaptions={onRealignClipCaptions}
        onGenerateClipCaptions={onGenerateClipCaptions}
        onGenerateCommentsForClip={onGenerateCommentsForClip}
        onRegenerateLineExpression={onRegenerateLineExpression}
        onCancelClipCaptions={onCancelClipCaptions}
        onTriageClipCaptions={onTriageClipCaptions}
        auditionLineKey={auditionLineKey}
        onAuditionCaptionRange={onAuditionCaptionRange}
      />
    </div>
    <div
      aria-hidden={rightTab !== 'music'}
      className={
        rightTab === 'music'
          ? 'absolute inset-0 flex flex-col min-h-0 overflow-hidden'
          : 'absolute inset-0 flex flex-col min-h-0 overflow-hidden invisible pointer-events-none'
      }
    >
      <EditorMusicTab
        activeProject={activeProject}
        scope={scope}
        bgm={bgm}
        bgmHistory={bgmHistory}
        audition={audition}
        onUpdateScope={onUpdateScope}
        onSaveBGM={onSaveBGM}
        onApplyBGMSuggestion={onApplyBGMSuggestion}
        onDownloadFreeBGM={onDownloadFreeBGM}
        onRemoveBGMHistoryItem={onRemoveBGMHistoryItem}
        onCopyBGMCredit={onCopyBGMCredit}
        onOpenYouTubeAudioLibrary={onOpenYouTubeAudioLibrary}
      />
    </div>
    <div
      aria-hidden={rightTab !== 'chat'}
      className={
        rightTab === 'chat'
          ? 'absolute inset-0 flex flex-col min-h-0 overflow-hidden'
          : 'absolute inset-0 flex flex-col min-h-0 overflow-hidden invisible pointer-events-none'
      }
    >
      <EditorChatTab
        activeProject={activeProject}
        scope={scope}
        onUpdateScope={onUpdateScope}
        notes={notes}
        chatMsgs={chatMsgs}
        chatInput={chatInput}
        setChatInput={setChatInput}
        chatBusy={chatBusy}
        chatRefs={chatRefs}
        setChatRefs={setChatRefs}
        liveContextDismissed={liveContextDismissed}
        setLiveContextDismissed={setLiveContextDismissed}
        chatEndRef={chatEndRef}
        playerTab={playerTab}
        activeVersion={activeVersion}
        activeClip={activeClip}
        currentTime={currentTime}
        videoDuration={videoDuration}
        audition={audition}
        setRightTab={setRightTab}
        onAddCueSuggestion={onAddCueSuggestion}
        handleChatTurn={handleChatTurn}
      />
    </div>
    <div
      aria-hidden={rightTab !== 'tweaks'}
      className={
        rightTab === 'tweaks'
          ? 'absolute inset-0 flex flex-col min-h-0 overflow-hidden'
          : 'absolute inset-0 flex flex-col min-h-0 overflow-hidden invisible pointer-events-none'
      }
    >
      <EditorTweaksTab
        activeClip={activeClip}
        baseStyle={baseStyle}
        handleUpdateClipTrim={handleUpdateClipTrim}
        handleSaveBaseStyleTweak={handleSaveBaseStyleTweak}
      />
    </div>
    </div>
  </div>
  );
}
