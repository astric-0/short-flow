import React from 'react';
import type { EditorClipItem, EditorStyleProfile } from '../../types';

export interface EditorTweaksTabProps {
  activeClip?: EditorClipItem;
  baseStyle?: EditorStyleProfile;
  handleUpdateClipTrim: (clipId: string, field: 'trimStartSec' | 'trimEndSec', val: number) => Promise<void>;
  handleSaveBaseStyleTweak: (patch: { yPositionPct?: number; bgmDuckDb?: number }) => Promise<void>;
}

export function EditorTweaksTab({
  activeClip,
  baseStyle,
  handleUpdateClipTrim,
  handleSaveBaseStyleTweak,
}: EditorTweaksTabProps) {
  return (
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
                onChange={(e) => handleUpdateClipTrim(activeClip.id, 'trimStartSec', Number(e.target.value))}
                className="w-full"
              />
            </label>
            <label className="block space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Trim End: {activeClip.trimEndSec === 0 ? 'Full' : `${activeClip.trimEndSec.toFixed(1)}s`}
              </span>
              <input
                type="range"
                min={0}
                max={Math.max(30, activeClip.durationSec || 60)}
                step={0.1}
                value={activeClip.trimEndSec}
                onChange={(e) => handleUpdateClipTrim(activeClip.id, 'trimEndSec', Number(e.target.value))}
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
              onChange={(e) => handleSaveBaseStyleTweak({ yPositionPct: Number(e.target.value) })}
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
              onChange={(e) => handleSaveBaseStyleTweak({ bgmDuckDb: Number(e.target.value) })}
              className="w-full"
            />
          </label>
        </div>
      )}
    </div>
  );
}
