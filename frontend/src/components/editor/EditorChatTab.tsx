import React from 'react';
import { Check, Loader2, Music2, Pause, Play, Plus, Send, Sparkles, X } from 'lucide-react';
import type {
  EditorChatMessage,
  EditorChatOption,
  EditorClipItem,
  EditorCueSuggestion,
  EditorEditScope,
  EditorNote,
  EditorProject,
} from '../../types';
import { EDIT_SCOPE_ITEMS, fmtTime, formatScopeSummary, type PlayerTab, type RightTab } from './helpers';
import type { AudioAuditionController } from './useAudioAudition';

function renderInlineMarkdown(text: string, keyPrefix: string): React.ReactNode[] {
  const nodes: React.ReactNode[] = [];
  const pattern = /(`[^`]+`|\*\*[^*]+\*\*|\*[^*\n]+\*)/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let idx = 0;
  while ((m = pattern.exec(text)) !== null) {
    if (m.index > last) nodes.push(text.slice(last, m.index));
    const tok = m[0];
    if (tok.startsWith('`') && tok.endsWith('`')) {
      nodes.push(
        <code key={`${keyPrefix}-${idx++}`} className="px-1 py-0.5 rounded font-mono text-[10px]" style={{ background: 'rgba(255,255,255,0.08)' }}>
          {tok.slice(1, -1)}
        </code>
      );
    } else if (tok.startsWith('**') && tok.endsWith('**')) {
      nodes.push(<strong key={`${keyPrefix}-${idx++}`} className="font-semibold">{tok.slice(2, -2)}</strong>);
    } else if (tok.startsWith('*') && tok.endsWith('*')) {
      nodes.push(<em key={`${keyPrefix}-${idx++}`} className="italic opacity-90">{tok.slice(1, -1)}</em>);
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
            <pre key={`cb-${bi}`} className="p-2 rounded-md font-mono text-[10px] overflow-x-auto border" style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}>
              <code>{inner}</code>
            </pre>
          );
        }
        return (
          <div key={`tb-${bi}`} className="space-y-0.5">
            {block.split('\n').map((rawLine, li) => {
              const line = rawLine.trimEnd();
              if (!line.trim()) return <div key={`sp-${bi}-${li}`} className="h-1" />;
              const heading = /^(#{1,3})\s+(.*)$/.exec(line);
              if (heading) return <div key={`h-${bi}-${li}`} className="font-semibold text-[11px] pt-0.5">{renderInlineMarkdown(heading[2], `h-${bi}-${li}`)}</div>;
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
                    <span className="opacity-70 shrink-0 font-mono text-[10px] mt-[1px]">{numbered[1]}.</span>
                    <span className="min-w-0">{renderInlineMarkdown(numbered[2], `nl-${bi}-${li}`)}</span>
                  </div>
                );
              }
              return <div key={`ln-${bi}-${li}`}>{renderInlineMarkdown(line, `ln-${bi}-${li}`)}</div>;
            })}
          </div>
        );
      })}
    </div>
  );
}

function fmtTimeTenths(sec: number): string {
  const s = Math.max(0, Number.isFinite(sec) ? sec : 0);
  const mins = Math.floor(s / 60);
  const rem = s - mins * 60;
  const whole = Math.floor(rem);
  const tenths = Math.floor((rem - whole) * 10);
  return `${String(mins).padStart(2, '0')}:${String(whole).padStart(2, '0')}.${tenths}`;
}

const LiveContextPill = React.memo(function LiveContextPill({
  playerTab,
  activeVersion,
  activeClipLabel,
  activeClipId,
  fallbackTime,
  fallbackDuration,
  dismissed,
  onSetDismissed,
}: {
  playerTab: PlayerTab;
  activeVersion: number;
  activeClipLabel?: string;
  activeClipId?: string;
  fallbackTime: number;
  fallbackDuration: number;
  dismissed: boolean;
  onSetDismissed: (dismissed: boolean) => void;
}) {
  const selLabel = playerTab === 'draft' ? `Draft v${activeVersion}` : activeClipLabel || activeClipId;
  if (!(fallbackTime > 0 || fallbackDuration > 0 || Boolean(selLabel))) return null;
  if (dismissed) {
    return (
      <div className="px-2 py-1 border-t flex items-center justify-start shrink-0" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}>
        <button
          type="button"
          onClick={() => onSetDismissed(false)}
          className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[10px] hover:opacity-85"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
          title="Re-attach live playhead and selection context to the next message"
        >
          + Context
        </button>
      </div>
    );
  }
  return (
    <div className="px-2 py-1 border-t flex flex-wrap gap-1 shrink-0" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}>
      <span className="inline-flex items-center gap-1.5 px-1.5 py-0.5 rounded border text-[10px] max-w-full" style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }} title="Live Studio context sent with your next message">
        <span className="font-mono shrink-0" style={{ color: 'var(--accent)' }}>{fmtTimeTenths(fallbackTime)}</span>
        {selLabel && (
          <>
            <span className="opacity-50 shrink-0">·</span>
            <span className="truncate max-w-[160px]" style={{ color: 'var(--text-main)' }}>{selLabel}</span>
          </>
        )}
        <button type="button" onClick={() => onSetDismissed(true)} className="hover:text-rose-400 shrink-0 ml-0.5" title="Dismiss live context for general questions" aria-label="Dismiss live context">
          <X size={10} />
        </button>
      </span>
    </div>
  );
});

export interface EditorChatTabProps {
  activeProject: EditorProject | null;
  scope: EditorEditScope;
  onUpdateScope: (next: EditorEditScope) => Promise<void>;
  notes: EditorNote[];
  chatMsgs: EditorChatMessage[];
  chatInput: string;
  setChatInput: React.Dispatch<React.SetStateAction<string>>;
  chatBusy: boolean;
  chatRefs: { path: string; name: string }[];
  setChatRefs: React.Dispatch<React.SetStateAction<{ path: string; name: string }[]>>;
  liveContextDismissed: boolean;
  setLiveContextDismissed: React.Dispatch<React.SetStateAction<boolean>>;
  chatEndRef: React.RefObject<HTMLDivElement | null>;
  playerTab: PlayerTab;
  activeVersion: number;
  activeClip?: EditorClipItem;
  currentTime: number;
  videoDuration: number;
  audition: AudioAuditionController;
  setRightTab: React.Dispatch<React.SetStateAction<RightTab>>;
  onAddCueSuggestion: (cs: EditorCueSuggestion) => Promise<void>;
  handleChatTurn: (text: string, opt?: EditorChatOption) => Promise<void>;
}

export function EditorChatTab({
  activeProject,
  scope,
  onUpdateScope,
  notes,
  chatMsgs,
  chatInput,
  setChatInput,
  chatBusy,
  chatRefs,
  setChatRefs,
  liveContextDismissed,
  setLiveContextDismissed,
  chatEndRef,
  playerTab,
  activeVersion,
  activeClip,
  currentTime,
  videoDuration,
  audition,
  setRightTab,
  onAddCueSuggestion,
  handleChatTurn,
}: EditorChatTabProps) {
  const hasUserTurn = chatMsgs.some((m) => m.role === 'user');
  const chatAllScopeOn = EDIT_SCOPE_ITEMS.every((it) => scope[it.key]);
  const chatPlaceholder = chatAllScopeOn
    ? 'Tell AI Director what to cut...'
    : `Scope: ${formatScopeSummary(scope)} — describe the vibe or paste notes...`;

  return (
    <div className="flex-1 flex flex-col min-h-0">
      {activeProject?.brief && (
        <div className="px-2.5 py-1.5 border-b text-[10px] shrink-0 flex items-start gap-1.5" style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}>
          <Sparkles size={10} className="shrink-0 mt-0.5" style={{ color: 'var(--accent)' }} />
          <span className="line-clamp-2 whitespace-pre-wrap" style={{ color: 'var(--text-muted)' }} title={activeProject.brief}>
            {activeProject.brief}
          </span>
        </div>
      )}

      <div className="flex-1 overflow-y-auto p-2.5 space-y-2.5">
        {!activeProject ? (
          <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>Create or select a project to start shaping your edit brief.</div>
        ) : (
          chatMsgs.map((msg) => (
            <div key={msg.id} className={`flex flex-col ${msg.role === 'user' ? 'items-end' : 'items-start'} gap-1.5`}>
              <div
                className={`rounded-xl px-2.5 py-2 text-[11px] max-w-[95%] border ${msg.tag === 'context_resolved' ? 'font-mono text-[10px] whitespace-pre-wrap' : ''}`}
                style={{
                  background: msg.role === 'user' ? 'var(--accent-soft)' : 'var(--bg-card)',
                  borderColor: msg.role === 'user' ? 'var(--accent)' : 'var(--border-main)',
                }}
              >
                {msg.tag === 'context_resolved' ? msg.text : <ChatMarkdown text={msg.text} />}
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
                      <div key={cs.id} className="rounded-lg border px-2 py-1 flex items-center gap-1.5 text-[10px]" style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }} title={cs.reason || cs.title}>
                        {isSfx && (
                          <button type="button" onClick={() => void audition.toggle(cs.assetPath!)} className="p-0.5 rounded hover:bg-white/[0.08] cursor-pointer" style={{ color: playingSfx ? 'var(--accent)' : 'var(--text-muted)' }}>
                            {playingSfx ? <Pause size={10} /> : <Play size={10} />}
                          </button>
                        )}
                        <span className="font-mono text-[9px]" style={{ color: 'var(--accent)' }}>{fmtTime(cs.timestampSec)}</span>
                        <span className="font-medium truncate max-w-[140px]">{cs.title}</span>
                        <button
                          type="button"
                          disabled={alreadyAdded}
                          onClick={() => void onAddCueSuggestion(cs)}
                          className="px-1.5 py-0.5 rounded text-[9px] font-semibold inline-flex items-center gap-0.5 disabled:opacity-60 cursor-pointer"
                          style={{ background: alreadyAdded ? 'rgba(52,211,153,0.18)' : 'var(--accent-soft)', color: alreadyAdded ? '#6ee7b7' : 'var(--accent)' }}
                        >
                          {alreadyAdded ? <><Check size={9} /> Added</> : <><Plus size={9} /> Blueprint</>}
                        </button>
                      </div>
                    );
                  })}
                </div>
              )}

              {msg.options && msg.options.length > 0 && !(hasUserTurn && msg.tag === 'brief_start') && (
                <div className="flex flex-wrap gap-1.5 max-w-[95%]">
                  {msg.options.map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      disabled={chatBusy}
                      onClick={() => handleChatTurn(opt.label, opt)}
                      className="px-2 py-1 rounded-full border text-[10px] font-medium hover:opacity-85 disabled:opacity-40"
                      style={{
                        background: opt.recommended ? 'var(--accent-soft)' : 'var(--bg-app)',
                        borderColor: opt.recommended ? 'var(--accent)' : 'var(--border-main)',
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
            <div className="rounded-xl px-2.5 py-1.5 text-[11px] border flex items-center gap-1.5" style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}>
              <Loader2 size={11} className="animate-spin" style={{ color: 'var(--accent)' }} />
              <span>Thinking…</span>
            </div>
          </div>
        )}
        <div ref={chatEndRef} />
      </div>

      {chatRefs.length > 0 && (
        <div className="px-2 py-1 border-t flex flex-wrap gap-1 shrink-0" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}>
          {chatRefs.map((r) => (
            <span key={r.path} className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[9px]" style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}>
              <span className="truncate max-w-[120px]">{r.name}</span>
              <button type="button" onClick={() => setChatRefs((prev) => prev.filter((x) => x.path !== r.path))} className="hover:text-rose-400">
                <X size={9} />
              </button>
            </span>
          ))}
        </div>
      )}

      {activeProject && (
        <div className="px-2 py-1 border-t flex items-center gap-1 overflow-x-auto shrink-0" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }} title="Active Edit Scope — click any badge to toggle">
          <span className="text-[9px] font-semibold uppercase tracking-wider shrink-0 mr-0.5" style={{ color: 'var(--text-muted)' }}>Scope</span>
          {EDIT_SCOPE_ITEMS.map((it) => {
            const on = scope[it.key];
            return (
              <button
                key={it.key}
                type="button"
                disabled={chatBusy}
                onClick={() => void onUpdateScope({ ...scope, [it.key]: !on })}
                className={`px-1.5 py-0.5 rounded border text-[9px] shrink-0 cursor-pointer disabled:opacity-45 ${on ? 'font-medium' : 'opacity-45 line-through'}`}
                style={on ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' } : { background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                {it.shortLabel}
              </button>
            );
          })}
        </div>
      )}

      {activeProject && (
        <LiveContextPill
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

      <div className="p-2 border-t flex items-center gap-1.5 shrink-0" style={{ borderColor: 'var(--border-main)' }}>
        <button
          type="button"
          disabled={!activeProject || chatBusy}
          onClick={() =>
            handleChatTurn(
              `Start editing the video now. Analyze my clips/captions, place AI timeline markers, set keepRanges if cutting, and build v${activeVersion} in Drift.`,
              { id: 'act-edit-now', label: 'Edit Now', value: 'start_edit', kind: 'start_edit' }
            )
          }
          className="px-2 py-1.5 rounded-lg border text-[10px] font-semibold flex items-center gap-1 shrink-0 hover:opacity-90 disabled:opacity-40"
          style={{ background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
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
  );
}
