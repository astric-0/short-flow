import { useEffect, useMemo, useState } from 'react';
import {
  ChevronDown,
  ChevronRight,
  Film,
  Image as ImageIcon,
  Lock,
  MessageSquare,
  Paperclip,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Scissors,
  Trash2,
  Unlock,
  Volume2,
  X,
  ZoomIn,
} from 'lucide-react';
import type { EditorEditScope, EditorNote, EditorProject } from '../../types';
import { allowsNote, allowsNoteKind, basename, DEFAULT_EDIT_SCOPE, fmtTime, scopeKeyForNote } from './helpers';
import type { AudioAuditionController } from './useAudioAudition';

export interface EditorBlueprintBoardProps {
  activeProject: EditorProject | null;
  scope?: EditorEditScope;
  onUpdateScope?: (next: EditorEditScope) => Promise<void>;
  notes: EditorNote[];
  noteText: string;
  setNoteText: React.Dispatch<React.SetStateAction<string>>;
  noteKind: string;
  setNoteKind: React.Dispatch<React.SetStateAction<string>>;
  noteAttachPath: string;
  setNoteAttachPath: React.Dispatch<React.SetStateAction<string>>;
  noteThumbs: Record<string, string>;
  currentTime: number;
  audition: AudioAuditionController;
  onSeekTo: (sec: number) => void;
  handleAddNote: () => Promise<void>;
  handlePickNoteAttachment: () => Promise<void>;
  onUpdateCue: (note: EditorNote) => Promise<void>;
  onDeleteCue: (noteId: string) => Promise<void>;
  onToggleLock: (noteId: string, locked: boolean) => Promise<void>;
  onOpenSwapModal: (cue: EditorNote) => void;
}

type CueFilter = 'all' | 'visual' | 'audio' | 'cuts' | 'needs_asset' | 'off_scope';

function isVisualCue(kind: string): boolean {
  return ['gif', 'meme', 'overlay', 'cutaway', 'hook', 'comment'].includes(kind);
}

function isMediaRequiredKind(kind: string): boolean {
  return ['gif', 'meme', 'overlay', 'cutaway', 'sfx'].includes(kind);
}

function cueKindBadge(n: EditorNote): { label: string; cls: string } {
  switch (n.kind) {
    case 'gif':
      return { label: 'GIF', cls: 'bg-fuchsia-500/20 text-fuchsia-200 border-fuchsia-400/35' };
    case 'cutaway':
      return { label: 'Cutaway', cls: 'bg-sky-500/20 text-sky-200 border-sky-400/35' };
    case 'meme':
      return { label: 'Meme', cls: 'bg-purple-500/20 text-purple-200 border-purple-400/35' };
    case 'comment':
      return { label: 'Comment', cls: 'bg-rose-500/20 text-rose-200 border-rose-400/35' };
    case 'zoom':
      return {
        label: `Zoom ${(n.zoomScale || 1.18).toFixed(2)}x`,
        cls: 'bg-amber-500/20 text-amber-200 border-amber-400/35',
      };
    case 'sfx':
      return { label: 'SFX', cls: 'bg-emerald-500/20 text-emerald-200 border-emerald-400/35' };
    case 'cut':
      return { label: 'Cut', cls: 'bg-rose-500/20 text-rose-200 border-rose-400/35' };
    case 'hook':
      return { label: 'Hook', cls: 'bg-cyan-500/20 text-cyan-200 border-cyan-400/35' };
    default:
      return { label: n.kind || 'Note', cls: 'bg-zinc-500/20 text-zinc-200 border-zinc-400/35' };
  }
}

export function EditorBlueprintBoard({
  activeProject,
  scope = DEFAULT_EDIT_SCOPE,
  onUpdateScope,
  notes,
  noteText,
  setNoteText,
  noteKind,
  setNoteKind,
  noteAttachPath,
  setNoteAttachPath,
  noteThumbs,
  currentTime,
  audition,
  onSeekTo,
  handleAddNote,
  handlePickNoteAttachment,
  onUpdateCue,
  onDeleteCue,
  onToggleLock,
  onOpenSwapModal,
}: EditorBlueprintBoardProps) {
  const [filter, setFilter] = useState<CueFilter>('all');
  const [expandedId, setExpandedId] = useState<string>('');
  const [draftEdit, setDraftEdit] = useState<EditorNote | null>(null);

  const sorted = useMemo(
    () => [...notes].sort((a, b) => a.timestampSec - b.timestampSec),
    [notes]
  );

  const offCount = useMemo(
    () => sorted.filter((n) => !allowsNote(n, scope)).length,
    [sorted, scope]
  );

  useEffect(() => {
    if (!expandedId) return;
    const cur = sorted.find((n) => n.id === expandedId);
    if (cur && !allowsNote(cur, scope)) {
      setExpandedId('');
      setDraftEdit(null);
    }
  }, [expandedId, sorted, scope]);

  const filtered = useMemo(() => {
    return sorted.filter((n) => {
      if (filter === 'visual') return isVisualCue(n.kind) || n.kind === 'zoom';
      if (filter === 'audio') return n.kind === 'sfx';
      if (filter === 'cuts') return n.kind === 'cut';
      if (filter === 'needs_asset') return allowsNote(n, scope) && isMediaRequiredKind(n.kind) && !n.assetPath;
      if (filter === 'off_scope') return !allowsNote(n, scope);
      return true;
    });
  }, [sorted, filter, scope]);

  const toggleExpand = (n: EditorNote) => {
    if (expandedId === n.id) {
      setExpandedId('');
      setDraftEdit(null);
    } else {
      setExpandedId(n.id);
      setDraftEdit({ ...n });
    }
  };

  return (
    <div className="flex-1 flex flex-col min-h-0">
      {/* Add Cue / Note at Playhead */}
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
            {[
              { value: 'feedback', label: 'Note' },
              { value: 'comment', label: 'Comment' },
              { value: 'gif', label: 'GIF' },
              { value: 'cutaway', label: 'Cutaway' },
              { value: 'meme', label: 'Meme' },
              { value: 'zoom', label: 'Zoom' },
              { value: 'sfx', label: 'SFX' },
              { value: 'cut', label: 'Cut' },
              { value: 'hook', label: 'Hook' },
            ].map((opt) => {
              const allowed = allowsNoteKind(opt.value, scope);
              return (
                <option key={opt.value} value={opt.value} disabled={!allowed}>
                  {allowed ? opt.label : `${opt.label} (Off in Scope)`}
                </option>
              );
            })}
          </select>
          <input
            type="text"
            value={noteText}
            onChange={(e) => setNoteText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void handleAddNote();
            }}
            placeholder={`Add cue @ ${fmtTime(currentTime)}...`}
            className="flex-1 min-w-0 px-2 py-1 rounded border text-[11px] outline-none"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          />
          <button
            type="button"
            disabled={!activeProject}
            onClick={handlePickNoteAttachment}
            className="p-1.5 rounded border hover:opacity-85 disabled:opacity-40 shrink-0 cursor-pointer"
            style={{
              background: noteAttachPath ? 'var(--accent-soft)' : 'var(--bg-card)',
              borderColor: noteAttachPath ? 'var(--accent)' : 'var(--border-main)',
            }}
            title="Attach GIF, image, audio, or video"
          >
            <Paperclip size={11} />
          </button>
          <button
            type="button"
            disabled={!activeProject || (!noteText.trim() && !noteAttachPath)}
            onClick={handleAddNote}
            className="px-2 py-1 rounded text-[10px] font-semibold flex items-center gap-0.5 disabled:opacity-40 shrink-0 cursor-pointer"
            style={{ background: 'var(--accent)', color: '#111' }}
          >
            <Plus size={11} /> Add
          </button>
        </div>
        {noteAttachPath && (
          <div
            className="flex items-center justify-between gap-1 px-2 py-0.5 rounded border text-[9px]"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
          >
            <span className="truncate">Attached: {basename(noteAttachPath)}</span>
            <button
              type="button"
              onClick={() => setNoteAttachPath('')}
              className="hover:text-rose-400 shrink-0"
            >
              <X size={10} />
            </button>
          </div>
        )}
      </div>

      {/* Filter Pills when > 3 cues */}
      {notes.length > 3 && (
        <div
          className="px-2 py-1 border-b flex items-center gap-1 overflow-x-auto shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          {(
            [
              { id: 'all', label: `All (${notes.length})` },
              { id: 'visual', label: 'Visual' },
              { id: 'audio', label: 'Audio' },
              { id: 'cuts', label: 'Cuts' },
              { id: 'needs_asset', label: 'Needs Asset' },
              ...(offCount > 0 ? [{ id: 'off_scope' as const, label: `Off in Scope (${offCount})` }] : []),
            ] as readonly { id: CueFilter; label: string }[]
          ).map((f) => (
            <button
              key={f.id}
              type="button"
              onClick={() => setFilter(f.id)}
              className="px-2 py-0.5 rounded border text-[9px] font-medium shrink-0 cursor-pointer"
              style={{
                background: filter === f.id ? 'var(--accent-soft)' : 'transparent',
                borderColor: filter === f.id ? 'var(--accent)' : 'var(--border-main)',
                color: filter === f.id ? 'var(--accent)' : 'var(--text-muted)',
              }}
            >
              {f.label}
            </button>
          ))}
        </div>
      )}

      {/* Cue Cards */}
      <div className="flex-1 min-h-0 overflow-y-auto p-2 space-y-1.5">
        {filtered.length === 0 ? (
          <div className="text-[11px] p-2" style={{ color: 'var(--text-muted)' }}>
            {notes.length === 0
              ? 'No timeline cues yet. Ask AI Director to add GIFs/SFX/zooms or add one above.'
              : 'No cues match this filter.'}
          </div>
        ) : (
          filtered.map((n) => {
            const isExp = expandedId === n.id;
            const badge = cueKindBadge(n);
            const thumb = n.assetPath ? noteThumbs[n.assetPath] : '';
            const offScope = !allowsNote(n, scope);
            const scopeRef = offScope ? scopeKeyForNote(n) : null;
            const needsAsset = !offScope && isMediaRequiredKind(n.kind) && !n.assetPath;
            const isAudio = n.kind === 'sfx' && Boolean(n.assetPath);
            const isPlayingThis = isAudio && audition.playingPath === n.assetPath && audition.isPlaying;

            return (
              <div
                key={n.id}
                className={`rounded-lg border overflow-hidden ${offScope ? 'opacity-50' : ''}`}
                style={{
                  background: 'var(--bg-card)',
                  borderColor: !offScope && n.locked ? 'rgba(52,211,153,0.45)' : 'var(--border-main)',
                }}
              >
                {/* Collapsed Single-Line Row */}
                <div className="p-1.5 flex items-center gap-2">
                  {/* 36x36 Thumbnail or Kind Icon */}
                  {thumb && isVisualCue(n.kind) ? (
                    <img
                      src={thumb}
                      alt={n.text}
                      className="w-9 h-9 rounded object-cover border shrink-0"
                      style={{ borderColor: 'var(--border-main)' }}
                    />
                  ) : (
                    <div
                      className="w-9 h-9 rounded border flex items-center justify-center shrink-0"
                      style={{
                        background: 'var(--bg-app)',
                        borderColor: 'var(--border-main)',
                        color: 'var(--accent)',
                      }}
                    >
                      {n.kind === 'sfx' ? (
                        <Volume2 size={13} />
                      ) : n.kind === 'zoom' ? (
                        <ZoomIn size={13} />
                      ) : n.kind === 'cut' ? (
                        <Scissors size={13} />
                      ) : n.kind === 'cutaway' ? (
                        <Film size={13} />
                      ) : isVisualCue(n.kind) ? (
                        <ImageIcon size={13} />
                      ) : (
                        <MessageSquare size={13} />
                      )}
                    </div>
                  )}

                  {/* Center Info */}
                  <div className="flex-1 min-w-0 space-y-0.5">
                    <div className="flex items-center gap-1 flex-wrap">
                      <button
                        type="button"
                        onClick={() => onSeekTo(n.timestampSec)}
                        className="px-1.5 py-0.5 rounded bg-black/30 text-[9px] font-mono hover:opacity-85 cursor-pointer"
                        style={{ color: 'var(--accent)' }}
                        title="Seek player to this beat"
                      >
                        {fmtTime(n.timestampSec)}
                        {n.durationSec ? ` (+${n.durationSec.toFixed(1)}s)` : ''}
                      </button>
                      <span className={`px-1.5 py-0.5 rounded border text-[9px] font-medium ${badge.cls}`}>
                        {badge.label}
                      </span>
                      {offScope && (
                        <span
                          className="px-1 py-0.5 rounded border text-[8px] opacity-80"
                          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
                          title="Disabled in current Edit Scope (kept safely on disk, omitted from AI & render)"
                        >
                          Off in Scope
                        </span>
                      )}
                      {n.placement && isVisualCue(n.kind) && (
                        <span
                          className="px-1 py-0.5 rounded border text-[8px] uppercase"
                          style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                        >
                          {n.placement}
                        </span>
                      )}
                      {n.scalePct && n.scalePct !== 100 && (
                        <span
                          className="px-1 py-0.5 rounded border text-[8px] font-mono"
                          style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                        >
                          {n.scalePct}%
                        </span>
                      )}
                      {needsAsset && (
                        <span
                          className="px-1.5 py-0.5 rounded border border-amber-400/50 bg-amber-500/15 text-amber-200 text-[9px] font-medium"
                          title={n.suggestedQuery || 'Click Attach to pick an asset'}
                        >
                          Needs Asset
                        </span>
                      )}
                    </div>
                    <div className={`text-[11px] font-medium truncate ${offScope ? 'line-through' : ''}`} title={n.reason || n.text}>
                      {n.label || n.text || n.reason || basename(n.assetPath || '') || n.kind}
                    </div>
                    {n.kind === 'comment' && n.label && n.text && (
                      <div className="text-[9px] truncate" style={{ color: 'var(--text-muted)' }}>
                        On screen: {n.text}
                      </div>
                    )}
                  </div>

                  {/* Right-Edge Actions */}
                  <div className="flex items-center gap-0.5 shrink-0">
                    {offScope && scopeRef && onUpdateScope && (
                      <button
                        type="button"
                        onClick={() => void onUpdateScope({ ...scope, [scopeRef.key]: true })}
                        className="px-1.5 py-0.5 rounded border text-[9px] font-semibold border-amber-400/50 bg-amber-500/15 text-amber-200 hover:bg-amber-500/25 cursor-pointer"
                        title={`Re-enable ${scopeRef.label} in Edit Scope`}
                      >
                        Enable {scopeRef.label}
                      </button>
                    )}
                    {isAudio && (
                      <button
                        type="button"
                        disabled={offScope}
                        onClick={() => void audition.toggle(n.assetPath!)}
                        className="p-1 rounded hover:bg-white/[0.08] cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed"
                        style={{ color: isPlayingThis ? 'var(--accent)' : 'var(--text-muted)' }}
                        title={offScope ? 'Enable SFX in Edit Scope' : isPlayingThis ? 'Pause SFX' : 'Audition SFX'}
                      >
                        {isPlayingThis ? <Pause size={11} /> : <Play size={11} />}
                      </button>
                    )}
                    {n.kind === 'gif' && (
                      <label
                        className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[9px] select-none ${
                          offScope ? 'opacity-40 cursor-not-allowed' : 'cursor-pointer'
                        }`}
                        style={{
                          background: n.removeBg ? 'var(--accent-soft)' : 'var(--bg-card)',
                          borderColor: n.removeBg ? 'var(--accent)' : 'var(--border-main)',
                          color: n.removeBg ? 'var(--accent)' : 'var(--text-muted)',
                        }}
                        title="Remove solid background from GIF (cached WebM alpha cutout)"
                      >
                        <input
                          type="checkbox"
                          disabled={offScope}
                          checked={Boolean(n.removeBg)}
                          onChange={(e) => void onUpdateCue({ ...n, removeBg: e.target.checked })}
                          className="accent-current w-2.5 h-2.5"
                        />
                        <span>Remove BG</span>
                      </label>
                    )}
                    {isMediaRequiredKind(n.kind) && (
                      <button
                        type="button"
                        disabled={offScope}
                        onClick={() => onOpenSwapModal(n)}
                        className={`px-1.5 py-0.5 rounded border text-[9px] font-medium inline-flex items-center gap-0.5 cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed ${
                          needsAsset
                            ? 'border-amber-400/60 bg-amber-500/20 text-amber-200'
                            : 'hover:opacity-85'
                        }`}
                        style={!needsAsset ? { borderColor: 'var(--border-main)', color: 'var(--text-muted)' } : undefined}
                        title={offScope ? 'Category disabled in Edit Scope' : needsAsset ? 'Attach asset from Vault' : 'Swap asset'}
                      >
                        <RefreshCw size={9} />
                        {needsAsset ? 'Attach' : 'Swap'}
                      </button>
                    )}
                    <button
                      type="button"
                      disabled={offScope}
                      onClick={() => void onToggleLock(n.id, !n.locked)}
                      className="p-1 rounded hover:bg-white/[0.08] cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed"
                      style={{ color: n.locked ? '#34d399' : 'var(--text-muted)' }}
                      title={offScope ? 'Category disabled in Edit Scope' : n.locked ? 'Unlock cue (AI may edit)' : 'Lock cue (preserve across AI turns)'}
                    >
                      {n.locked ? <Lock size={11} /> : <Unlock size={11} />}
                    </button>
                    <button
                      type="button"
                      disabled={offScope}
                      onClick={() => toggleExpand(n)}
                      className="p-1 rounded hover:bg-white/[0.08] cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed"
                      style={{ color: 'var(--text-muted)' }}
                      title={offScope ? 'Category disabled in Edit Scope' : 'Edit cue details'}
                    >
                      {isExp ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
                    </button>
                    <button
                      type="button"
                      onClick={() => void onDeleteCue(n.id)}
                      className="p-1 rounded hover:text-rose-400 cursor-pointer"
                      style={{ color: 'var(--text-muted)' }}
                      title="Remove cue (tombstones AI asset)"
                    >
                      <Trash2 size={11} />
                    </button>
                  </div>
                </div>

                {/* Expanded Inline Editor */}
                {isExp && draftEdit && (
                  <div
                    className="px-2.5 py-2 border-t space-y-2 text-[10px]"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    <div className="grid grid-cols-2 gap-2">
                      <label className="space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>Start (sec)</span>
                        <input
                          type="number"
                          step={0.1}
                          min={0}
                          value={draftEdit.timestampSec}
                          onChange={(e) =>
                            setDraftEdit({ ...draftEdit, timestampSec: Number(e.target.value) })
                          }
                          className="w-full px-1.5 py-1 rounded border outline-none font-mono"
                          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                        />
                      </label>
                      <label className="space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>Duration (sec)</span>
                        <input
                          type="number"
                          step={0.1}
                          min={0.3}
                          max={10}
                          value={draftEdit.durationSec ?? 2.0}
                          onChange={(e) =>
                            setDraftEdit({ ...draftEdit, durationSec: Number(e.target.value) })
                          }
                          className="w-full px-1.5 py-1 rounded border outline-none font-mono"
                          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                        />
                      </label>
                    </div>

                    {draftEdit.kind === 'comment' ? (
                      <div className="grid grid-cols-2 gap-2">
                        <label className="space-y-0.5">
                          <span style={{ color: 'var(--text-muted)' }}>Placement</span>
                          <select
                            value={draftEdit.placement || ''}
                            onChange={(e) =>
                              setDraftEdit({ ...draftEdit, placement: e.target.value })
                            }
                            className="w-full px-1.5 py-1 rounded border outline-none"
                            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                          >
                            <option value="">Auto (non-overlapping)</option>
                            <option value="top-left">Top-Left</option>
                            <option value="top-right">Top-Right</option>
                            <option value="center-top">Center-Top</option>
                            <option value="upper-mid-left">Upper-Mid Left (41%)</option>
                            <option value="upper-mid-right">Upper-Mid Right (41%)</option>
                          </select>
                        </label>
                        <label className="space-y-0.5">
                          <span style={{ color: 'var(--text-muted)' }}>Effect</span>
                          <select
                            value={draftEdit.effect || 'standard'}
                            onChange={(e) =>
                              setDraftEdit({ ...draftEdit, effect: e.target.value })
                            }
                            className="w-full px-1.5 py-1 rounded border outline-none"
                            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                          >
                            <option value="standard">Standard</option>
                            <option value="slam">Slam</option>
                            <option value="whisper">Whisper</option>
                          </select>
                        </label>
                      </div>
                    ) : isVisualCue(draftEdit.kind) ? (
                      <label className="block space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>Placement</span>
                        <select
                          value={draftEdit.placement || (draftEdit.kind === 'cutaway' ? 'full' : 'top-right')}
                          onChange={(e) =>
                            setDraftEdit({ ...draftEdit, placement: e.target.value })
                          }
                          className="w-full px-1.5 py-1 rounded border outline-none"
                          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                        >
                          <option value="top-right">Top-Right</option>
                          <option value="top-left">Top-Left</option>
                          <option value="center-top">Center-Top</option>
                          <option value="full">Full Screen</option>
                        </select>
                      </label>
                    ) : null}

                    {(['gif', 'meme', 'overlay', 'note'].includes(draftEdit.kind) ||
                      (draftEdit.kind === 'cutaway' && (draftEdit.placement || 'full') !== 'full')) && (
                      <div className="space-y-1">
                        <label className="block space-y-0.5">
                          <span style={{ color: 'var(--text-muted)' }}>
                            Size: {draftEdit.scalePct && draftEdit.scalePct > 0 ? draftEdit.scalePct : 100}%
                          </span>
                          <input
                            type="range"
                            min={40}
                            max={160}
                            step={5}
                            value={draftEdit.scalePct && draftEdit.scalePct > 0 ? draftEdit.scalePct : 100}
                            onChange={(e) =>
                              setDraftEdit({ ...draftEdit, scalePct: Number(e.target.value) })
                            }
                            className="w-full"
                          />
                        </label>
                        {['gif', 'meme', 'overlay'].includes(draftEdit.kind) && (
                          <label className="inline-flex items-center gap-1.5 cursor-pointer select-none">
                            <input
                              type="checkbox"
                              checked={Boolean(draftEdit.removeBg)}
                              onChange={(e) =>
                                setDraftEdit({ ...draftEdit, removeBg: e.target.checked })
                              }
                            />
                            <span style={{ color: 'var(--text-muted)' }}>Remove solid background</span>
                          </label>
                        )}
                      </div>
                    )}

                    {draftEdit.kind === 'comment' && (
                      <label className="block space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>
                          Size: {draftEdit.scalePct && draftEdit.scalePct > 0 ? draftEdit.scalePct : 100}%
                        </span>
                        <input
                          type="range"
                          min={60}
                          max={150}
                          step={5}
                          value={draftEdit.scalePct && draftEdit.scalePct > 0 ? draftEdit.scalePct : 100}
                          onChange={(e) =>
                            setDraftEdit({ ...draftEdit, scalePct: Number(e.target.value) })
                          }
                          className="w-full"
                        />
                      </label>
                    )}

                    {(draftEdit.kind === 'sfx' || draftEdit.kind === 'cutaway') && (
                      <div className="space-y-1">
                        <div className="flex items-center justify-between gap-2">
                          <span style={{ color: 'var(--text-muted)' }}>
                            Loudness:{' '}
                            {draftEdit.muted
                              ? 'Muted'
                              : `${Math.round(((draftEdit.volume ?? (draftEdit.kind === 'sfx' ? 0.85 : 0.9)) || 0) * 100)}%`}
                          </span>
                          <label className="inline-flex items-center gap-1 cursor-pointer select-none">
                            <input
                              type="checkbox"
                              checked={Boolean(
                                draftEdit.muted ?? (draftEdit.kind === 'cutaway' && (draftEdit.placement || 'full') !== 'full')
                              )}
                              onChange={(e) =>
                                setDraftEdit({ ...draftEdit, muted: e.target.checked })
                              }
                            />
                            <span style={{ color: 'var(--text-muted)' }}>Mute</span>
                          </label>
                        </div>
                        <input
                          type="range"
                          min={5}
                          max={100}
                          step={5}
                          disabled={Boolean(
                            draftEdit.muted ?? (draftEdit.kind === 'cutaway' && (draftEdit.placement || 'full') !== 'full')
                          )}
                          value={Math.round(((draftEdit.volume ?? (draftEdit.kind === 'sfx' ? 0.85 : 0.9)) || 0) * 100)}
                          onChange={(e) =>
                            setDraftEdit({ ...draftEdit, volume: Number(e.target.value) / 100 })
                          }
                          className="w-full disabled:opacity-40"
                        />
                      </div>
                    )}

                    {draftEdit.kind === 'zoom' && (
                      <label className="block space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>
                          Zoom Scale: {(draftEdit.zoomScale || 1.18).toFixed(2)}x
                        </span>
                        <input
                          type="range"
                          min={1.05}
                          max={1.45}
                          step={0.01}
                          value={draftEdit.zoomScale || 1.18}
                          onChange={(e) =>
                            setDraftEdit({ ...draftEdit, zoomScale: Number(e.target.value) })
                          }
                          className="w-full"
                        />
                      </label>
                    )}

                    <label className="block space-y-0.5">
                      <span style={{ color: 'var(--text-muted)' }}>Label (Blueprint only)</span>
                      <input
                        type="text"
                        placeholder={draftEdit.text || 'Short card title...'}
                        value={draftEdit.label || ''}
                        onChange={(e) => setDraftEdit({ ...draftEdit, label: e.target.value })}
                        className="w-full px-1.5 py-1 rounded border outline-none"
                        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      />
                    </label>

                    {['comment', 'note', 'hook', 'feedback', 'cut', 'caption', ''].includes(draftEdit.kind) && (
                      <label className="block space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>
                          {draftEdit.kind === 'comment'
                            ? 'On-Screen Comment Text'
                            : draftEdit.kind === 'note' || draftEdit.kind === 'hook'
                              ? 'On-Screen Text'
                              : 'Text'}
                        </span>
                        <input
                          type="text"
                          value={draftEdit.text}
                          onChange={(e) => setDraftEdit({ ...draftEdit, text: e.target.value })}
                          className="w-full px-1.5 py-1 rounded border outline-none"
                          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                        />
                      </label>
                    )}

                    <label className="block space-y-0.5">
                      <span style={{ color: 'var(--text-muted)' }}>Director Note (internal)</span>
                      <input
                        type="text"
                        placeholder="Creative intent / beat note..."
                        value={draftEdit.reason || ''}
                        onChange={(e) => setDraftEdit({ ...draftEdit, reason: e.target.value })}
                        className="w-full px-1.5 py-1 rounded border outline-none"
                        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      />
                    </label>

                    <div className="flex justify-end gap-1.5">
                      <button
                        type="button"
                        onClick={() => {
                          setExpandedId('');
                          setDraftEdit(null);
                        }}
                        className="px-2 py-1 rounded border cursor-pointer"
                        style={{ borderColor: 'var(--border-main)' }}
                      >
                        Cancel
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          await onUpdateCue(draftEdit);
                          setExpandedId('');
                          setDraftEdit(null);
                        }}
                        className="px-2.5 py-1 rounded font-semibold cursor-pointer"
                        style={{ background: 'var(--accent)', color: '#111' }}
                      >
                        Save Cue
                      </button>
                    </div>
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
    </div>
  );
}
