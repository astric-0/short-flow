import React, { useState } from 'react';
import { Check, Copy, Download, ExternalLink, Loader2, Music2, Pause, Play, Trash2 } from 'lucide-react';
import type {
  EditorBGMConfig,
  EditorBGMHistoryItem,
  EditorBGMSuggestion,
  EditorEditScope,
  EditorProject,
} from '../../types';
import { basename, fmtTime } from './helpers';
import type { AudioAuditionController } from './useAudioAudition';

export interface EditorMusicTabProps {
  activeProject: EditorProject | null;
  scope: EditorEditScope;
  bgm: EditorBGMConfig;
  bgmHistory: EditorBGMHistoryItem[];
  audition: AudioAuditionController;
  onUpdateScope: (next: EditorEditScope) => Promise<void>;
  onSaveBGM: (cfg: EditorBGMConfig) => Promise<void>;
  onApplyBGMSuggestion: (bg: EditorBGMSuggestion) => Promise<void>;
  onDownloadFreeBGM: (bg: EditorBGMSuggestion) => Promise<void>;
  onRemoveBGMHistoryItem: (id: string) => Promise<void>;
  onCopyBGMCredit: (text: string) => Promise<void>;
  onOpenYouTubeAudioLibrary: (bg: EditorBGMSuggestion) => Promise<void>;
}

export function EditorMusicTab({
  activeProject,
  scope,
  bgm,
  bgmHistory,
  audition,
  onUpdateScope,
  onSaveBGM,
  onApplyBGMSuggestion,
  onDownloadFreeBGM,
  onRemoveBGMHistoryItem,
  onCopyBGMCredit,
  onOpenYouTubeAudioLibrary,
}: EditorMusicTabProps) {
  const [downloadingBgmId, setDownloadingBgmId] = useState<string | null>(null);

  return (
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
        <div
          className="text-[11px] p-2 rounded-lg border"
          style={{ color: 'var(--text-muted)', borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
        >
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
                    <div
                      className="w-7 h-7 rounded-md border flex items-center justify-center shrink-0"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--accent)' }}
                    >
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
  );
}
