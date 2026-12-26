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
  Activity,
  ChevronDown,
  ChevronRight,
  FileAudio,
  File as FileIcon,
  Loader2,
  MessageSquare,
  Paperclip,
  Play,
  RefreshCw,
  RotateCcw,
  Send,
  Sliders,
  Sparkles,
  Square,
  Subtitles,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../../api';
import type {
  ClipCaptionLine,
  EditorChatMessage,
  EditorChatOption,
  EditorClipItem,
  EditorNote,
  EditorProject,
  EditorStyleProfile,
} from '../../types';
import type { EditorLayout } from './useEditorLayout';
import { basename, fmtTime, isImagePath, type EditorPulseEvent, type PlayerTab, type RightTab } from './helpers';

function fmtTimeTenths(sec: number): string {
  const s = Math.max(0, Number.isFinite(sec) ? sec : 0);
  const mins = Math.floor(s / 60);
  const rem = s - mins * 60;
  const whole = Math.floor(rem);
  const tenths = Math.floor((rem - whole) * 10);
  return `${String(mins).padStart(2, '0')}:${String(whole).padStart(2, '0')}.${tenths}`;
}

interface LiveContextPillProps {
  activeClipLabel?: string;
  activeClipId?: string;
  fallbackTime: number;
  fallbackDuration: number;
  dismissed: boolean;
  onSetDismissed: (dismissed: boolean) => void;
}

const LiveContextPill = React.memo(function LiveContextPill({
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

  const usingStudio = studioDuration > 0 || Boolean(studioSelectedId);
  const timeSec = usingStudio ? studioTime : fallbackTime;
  const durationSec = usingStudio ? studioDuration : fallbackDuration;
  const selLabel = usingStudio ? studioSelectedId : activeClipLabel || activeClipId;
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
  layout: EditorLayout;
  rightTab: RightTab;
  setRightTab: React.Dispatch<React.SetStateAction<RightTab>>;
  activeProject: EditorProject | null;
  activeClip?: EditorClipItem;
  activeVersion: number;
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
  currentTime: number;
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
  pulseRunning: boolean;
  pulseDoing: string;
  pulseUnderstanding: string;
  pulseNext: string;
  pulseEvents: EditorPulseEvent[];
  pulseTraceOpen: boolean;
  setPulseTraceOpen: React.Dispatch<React.SetStateAction<boolean>>;
  activeTaskId: string;
  errorMsg: string;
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
  layout,
  rightTab,
  setRightTab,
  activeProject,
  activeClip,
  activeVersion,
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
  currentTime,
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
  pulseRunning,
  pulseDoing,
  pulseUnderstanding,
  pulseNext,
  pulseEvents,
  pulseTraceOpen,
  setPulseTraceOpen,
  activeTaskId,
  errorMsg,
  handleAddNote,
  handleDeleteNote,
  handlePickNoteAttachment,
  handleChatTurn,
  handleClearChat,
  handleUpdateClipTrim,
  handleSaveBaseStyleTweak,
  onOpenPath,
}: EditorRightPaneProps) {
  const [pulseOpen, setPulseOpen] = useState(false);

  return (
  <div
    className="flex flex-col shrink-0 min-h-0 overflow-hidden"
    style={{ width: layout.rightW, background: 'var(--bg-sidebar)' }}
  >
    <div
      className="p-1 border-b grid grid-cols-4 gap-0.5 shrink-0"
      style={{ borderColor: 'var(--border-main)' }}
    >
      {(
        [
          { id: 'chat', label: 'Chat', icon: <MessageSquare size={10} /> },
          { id: 'notes', label: `Notes (${notes.length})`, icon: <Paperclip size={10} /> },
          { id: 'captions', label: `CC (${clipCaptions.length})`, icon: <Subtitles size={10} /> },
          { id: 'tweaks', label: 'Tweaks', icon: <Sliders size={10} /> },
        ] as const
      ).map((t) => (
        <button
          key={t.id}
          type="button"
          onClick={() => setRightTab(t.id)}
          className="px-1 py-1.5 rounded-md text-[10px] font-medium flex items-center justify-center gap-1 truncate"
          style={{
            background: rightTab === t.id ? 'var(--bg-card)' : 'transparent',
            color: rightTab === t.id ? 'var(--accent)' : 'var(--text-muted)',
          }}
        >
          {t.icon}
          <span className="truncate">{t.label}</span>
        </button>
      ))}
    </div>

    {rightTab === 'notes' ? (
      <div className="flex-1 flex flex-col min-h-0">
        <div
          className="p-2 border-b space-y-1.5 shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
        >
          <div className="flex items-center gap-1">
            <select
              value={noteKind}
              onChange={(e) => setNoteKind(e.target.value)}
              className="px-1.5 py-1 rounded border text-[10px] outline-none shrink-0"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <option value="feedback">feedback</option>
              <option value="meme">meme</option>
              <option value="caption">caption</option>
              <option value="sfx">sfx</option>
              <option value="cut">cut</option>
            </select>
            <button
              type="button"
              disabled={!activeProject}
              onClick={handlePickNoteAttachment}
              title="Attach GIF, image, audio, or file to this note"
              className="px-1.5 py-1 rounded border text-[10px] flex items-center gap-1 hover:opacity-85 disabled:opacity-40 shrink-0"
              style={{
                background: noteAttachPath ? 'var(--accent-soft)' : 'var(--bg-card)',
                borderColor: noteAttachPath ? 'var(--accent)' : 'var(--border-main)',
                color: noteAttachPath ? 'var(--accent)' : 'var(--text-muted)',
              }}
            >
              <Paperclip size={11} /> File
            </button>
            <span className="ml-auto text-[10px] font-mono" style={{ color: 'var(--accent)' }}>
              @{fmtTime(currentTime)}
            </span>
          </div>
          {noteAttachPath && (
            <div
              className="px-2 py-1 rounded border flex items-center gap-2 text-[10px]"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              {isImagePath(noteAttachPath) && noteThumbs[noteAttachPath] ? (
                <img
                  src={noteThumbs[noteAttachPath]}
                  alt={basename(noteAttachPath)}
                  className="w-6 h-6 rounded object-cover border shrink-0"
                  style={{ borderColor: 'var(--border-main)' }}
                />
              ) : (
                <FileIcon size={12} className="shrink-0" style={{ color: 'var(--accent)' }} />
              )}
              <span className="truncate flex-1" title={noteAttachPath}>
                {basename(noteAttachPath)}
              </span>
              <button
                type="button"
                onClick={() => setNoteAttachPath('')}
                className="hover:text-rose-400"
              >
                <X size={11} />
              </button>
            </div>
          )}
          <div className="flex items-center gap-1">
            <input
              type="text"
              value={noteText}
              disabled={!activeProject}
              onChange={(e) => setNoteText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') handleAddNote();
              }}
              placeholder={`Add note at ${fmtTime(currentTime)}...`}
              className="flex-1 min-w-0 px-2 py-1 rounded border text-[11px] outline-none"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            />
            <button
              type="button"
              disabled={!activeProject || (!noteText.trim() && !noteAttachPath)}
              onClick={handleAddNote}
              className="px-2.5 py-1 rounded text-[10px] font-semibold disabled:opacity-40 shrink-0"
              style={{ background: 'var(--accent)', color: '#111' }}
            >
              + Add
            </button>
          </div>
        </div>
        <div className="flex-1 overflow-y-auto p-2 space-y-1.5">
          {notes.length === 0 ? (
            <div className="text-[11px] p-1" style={{ color: 'var(--text-muted)' }}>
              No timestamped notes yet. Attach GIFs/files from the picker or the Assets tab.
            </div>
          ) : (
            notes.map((n) => (
              <div
                key={n.id}
                className="w-full px-2 py-1.5 rounded-lg border text-[11px] flex items-start gap-2"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <button
                  type="button"
                  onClick={() => {
                    if (videoRef.current) videoRef.current.currentTime = n.timestampSec;
                  }}
                  className="flex-1 min-w-0 text-left space-y-1 hover:opacity-85"
                >
                  <div className="flex items-center gap-1.5">
                    <span
                      className="font-mono text-[10px] shrink-0"
                      style={{ color: 'var(--accent)' }}
                    >
                      {fmtTime(n.timestampSec)}
                    </span>
                    <span
                      className={`text-[9px] uppercase px-1 rounded shrink-0 ${
                        n.author === 'ai'
                          ? 'bg-purple-500/20 text-purple-300'
                          : 'bg-amber-500/20 text-amber-300'
                      }`}
                    >
                      {n.author}/{n.kind}
                    </span>
                  </div>
                  <div className="flex items-center gap-2 min-w-0">
                    {n.assetPath && (
                      <span
                        onClick={(e) => {
                          e.stopPropagation();
                          onOpenPath(n.assetPath!);
                        }}
                        title={`Open attachment: ${n.assetPath}`}
                        className="shrink-0 cursor-pointer"
                      >
                        {isImagePath(n.assetPath) && noteThumbs[n.assetPath] ? (
                          <img
                            src={noteThumbs[n.assetPath]}
                            alt={basename(n.assetPath)}
                            className="w-8 h-8 rounded object-cover border"
                            style={{ borderColor: 'var(--border-main)' }}
                          />
                        ) : /\.(mp3|wav|m4a|ogg)$/i.test(n.assetPath) ? (
                          <span
                            className="w-8 h-8 rounded border flex items-center justify-center"
                            style={{
                              borderColor: 'var(--border-main)',
                              background: 'var(--bg-app)',
                            }}
                          >
                            <FileAudio size={13} style={{ color: 'var(--accent)' }} />
                          </span>
                        ) : (
                          <span
                            className="px-1.5 py-0.5 rounded border text-[9px] flex items-center gap-1"
                            style={{
                              borderColor: 'var(--border-main)',
                              background: 'var(--bg-app)',
                            }}
                          >
                            <FileIcon size={10} /> {basename(n.assetPath).slice(0, 12)}
                          </span>
                        )}
                      </span>
                    )}
                    <span className="break-words text-[11px]">{n.text}</span>
                  </div>
                </button>
                <button
                  type="button"
                  onClick={() => handleDeleteNote(n.id)}
                  title="Remove note"
                  className="p-0.5 rounded opacity-60 hover:opacity-100 hover:text-rose-400 shrink-0"
                >
                  <Trash2 size={11} />
                </button>
              </div>
            ))
          )}
        </div>
      </div>
    ) : rightTab === 'captions' ? (
      <div className="flex-1 overflow-y-auto p-2 space-y-1">
        {clipCaptions.length === 0 ? (
          <div className="text-[11px] p-1" style={{ color: 'var(--text-muted)' }}>
            No Clips Studio captions attached to this clip. Create captions in Clips Studio
            before importing.
          </div>
        ) : (
          clipCaptions.map((ln) => {
            const active = currentTime >= ln.startSec && currentTime <= ln.endSec;
            return (
              <button
                key={ln.id}
                type="button"
                onClick={() => {
                  setPlayerTab('clip');
                  if (videoRef.current) videoRef.current.currentTime = ln.startSec;
                }}
                className="w-full text-left px-2 py-1.5 rounded-lg text-[11px] flex items-start gap-2 hover:opacity-85 border"
                style={{
                  background: active ? 'var(--accent-soft)' : 'var(--bg-card)',
                  borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                }}
              >
                <span
                  className="font-mono text-[10px] shrink-0 mt-0.5"
                  style={{ color: 'var(--accent)' }}
                >
                  {fmtTime(ln.startSec)}
                </span>
                <span className="min-w-0 break-words">
                  {ln.speaker && (
                    <span className="text-[10px] mr-1 font-semibold" style={{ color: 'var(--text-muted)' }}>
                      {ln.speaker}:
                    </span>
                  )}
                  {ln.text}
                </span>
              </button>
            );
          })
        )}
      </div>
    ) : rightTab === 'chat' ? (
      <div className="flex-1 flex flex-col min-h-0">
        {/* AI Studio-style Pulse Box */}
        <div
          className="border-b shrink-0 text-[10px]"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
        >
          <div className="px-2.5 py-1.5 flex items-center justify-between gap-1.5">
            <button
              type="button"
              onClick={() => setPulseOpen((v) => !v)}
              className="inline-flex items-center gap-1.5 font-semibold hover:opacity-85"
            >
              <span
                className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                  pulseRunning
                    ? 'bg-amber-400 animate-pulse'
                    : errorMsg
                      ? 'bg-rose-400'
                      : 'bg-sky-400'
                }`}
              />
              <Activity size={11} style={{ color: 'var(--accent)' }} />
              <span>AI Pulse</span>
              {pulseOpen ? <ChevronDown size={10} /> : <ChevronRight size={10} />}
            </button>
            <div className="flex items-center gap-1">
              {pulseEvents.length > 0 && (
                <button
                  type="button"
                  onClick={() => setPulseTraceOpen((v) => !v)}
                  className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                  title="Toggle live activity trace"
                >
                  {pulseTraceOpen ? <ChevronDown size={9} /> : <ChevronRight size={9} />}
                  {pulseEvents.length}
                </button>
              )}
              {pulseRunning && activeTaskId && (
                <button
                  type="button"
                  onClick={() => api.cancelTask(activeTaskId)}
                  className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border border-rose-500/40 bg-rose-500/15 text-rose-300 text-[9px] font-medium hover:opacity-85"
                  title="Stop AI Director turn"
                >
                  <Square size={8} /> Stop
                </button>
              )}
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
                className="px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                title="Resolve 3-Layer Director Context into chat"
              >
                <RefreshCw size={10} />
              </button>
              <button
                type="button"
                disabled={!activeProject}
                onClick={handleClearChat}
                className="px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                title="Reset Brief Chat"
              >
                <RotateCcw size={10} />
              </button>
            </div>
          </div>

          {pulseOpen && (
            <div className="px-2.5 pb-2 space-y-1.5 border-t pt-1.5" style={{ borderColor: 'var(--border-main)' }}>
              <div>
                <div className="text-[9px] uppercase tracking-wider font-semibold opacity-65">
                  Understands
                </div>
                <div className="leading-snug opacity-90">{pulseUnderstanding}</div>
              </div>
              <div>
                <div className="text-[9px] uppercase tracking-wider font-semibold opacity-65">
                  Doing
                </div>
                <div
                  className="leading-snug font-medium"
                  style={{ color: pulseRunning ? 'var(--accent)' : 'inherit' }}
                >
                  {pulseDoing}
                </div>
              </div>
              <div>
                <div className="text-[9px] uppercase tracking-wider font-semibold opacity-65">
                  Next
                </div>
                <div className="leading-snug opacity-80">{pulseNext}</div>
              </div>
              {pulseTraceOpen && pulseEvents.length > 0 && (
                <div
                  className="pt-1.5 border-t space-y-1 max-h-24 overflow-y-auto font-mono text-[9px]"
                  style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                >
                  {pulseEvents
                    .slice()
                    .reverse()
                    .map((ev) => (
                      <div key={ev.id} className="flex items-start justify-between gap-1.5">
                        <span className="break-words">{ev.detail}</span>
                        <span className="shrink-0 opacity-65">
                          {new Date(ev.timestamp).toLocaleTimeString([], {
                            hour: '2-digit',
                            minute: '2-digit',
                            second: '2-digit',
                          })}
                        </span>
                      </div>
                    ))}
                </div>
              )}
            </div>
          )}
        </div>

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
                {msg.options && msg.options.length > 0 && (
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

        {/* Live Studio / Preview Context Pill */}
        {activeProject && (
          <LiveContextPill
            activeClipLabel={activeClip?.label}
            activeClipId={activeClip?.id}
            fallbackTime={currentTime}
            fallbackDuration={videoRef.current && Number.isFinite(videoRef.current.duration) ? videoRef.current.duration : 0}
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
            placeholder="Tell AI Director what to cut..."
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
