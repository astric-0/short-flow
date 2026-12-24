import React, { useState } from 'react';
import {
  Check,
  Clapperboard,
  FolderPlus,
  Layers,
  Music2,
  Trash2,
  X,
} from 'lucide-react';
import { StudioExplorer } from '../StudioExplorer';
import type {
  AssetItem,
  AssetsScanState,
  EditorBGMConfig,
  EditorChatOption,
  EditorDirectorState,
  EditorProject,
  StudioLocalBrowseResult,
  StudioTurnAttachment,
} from '../../types';
import type { EditorLayout } from './useEditorLayout';
import { basename, type LeftTab, type RightTab } from './helpers';

export interface EditorMediaBinProps {
  layout: EditorLayout;
  activeProject: EditorProject | null;
  assets?: AssetsScanState;
  draftAssets: AssetItem[];
  bgm: EditorBGMConfig;
  pulseState: EditorDirectorState;
  chatBusy: boolean;
  rightTab: RightTab;
  noteAttachPath: string;
  chatRefs: { path: string; name: string }[];
  stagedDecision: Record<string, 'approved' | 'swapped'>;
  handleAddLocalClips: () => Promise<void>;
  openImportModal: () => Promise<void>;
  handlePickBGM: () => Promise<void>;
  handleSaveBGM: (next: EditorBGMConfig) => Promise<void>;
  handleChatTurn: (text: string, opt?: EditorChatOption) => Promise<void>;
  handleStagedAction: (item: AssetItem, action: 'approved' | 'swapped') => Promise<void>;
  handleAttachFromExplorer: (att: StudioTurnAttachment) => void;
  onRefreshMergedAssets: () => Promise<void>;
  onBrowseLocalFolder: (dirPath: string) => Promise<StudioLocalBrowseResult>;
  onPickLocalFolder: (defaultDir: string) => Promise<StudioLocalBrowseResult>;
  onHydrateAsset: (itemKey: string) => Promise<StudioTurnAttachment>;
  onResolveLocalURL: (localPath: string) => Promise<string>;
  onResolveBatchURLs: (paths: string[]) => Promise<Record<string, string>>;
  onOpenPath: (path: string) => Promise<void>;
}

export function EditorMediaBin({
  layout,
  activeProject,
  assets,
  draftAssets,
  bgm,
  pulseState,
  chatBusy,
  rightTab,
  noteAttachPath,
  chatRefs,
  stagedDecision,
  handleAddLocalClips,
  openImportModal,
  handlePickBGM,
  handleSaveBGM,
  handleChatTurn,
  handleStagedAction,
  handleAttachFromExplorer,
  onRefreshMergedAssets,
  onBrowseLocalFolder,
  onPickLocalFolder,
  onHydrateAsset,
  onResolveLocalURL,
  onResolveBatchURLs,
  onOpenPath,
}: EditorMediaBinProps) {
  const [leftTab, setLeftTab] = useState<LeftTab>('clips');

  return (
  <div
    className="flex flex-col shrink-0 min-h-0 overflow-hidden"
    style={{ width: layout.leftW, background: 'var(--bg-sidebar)' }}
  >
    <div
      className="p-1.5 border-b grid grid-cols-2 gap-1 shrink-0"
      style={{ borderColor: 'var(--border-main)' }}
    >
      <button
        type="button"
        onClick={() => setLeftTab('clips')}
        className="px-2 py-1 rounded-lg text-[11px] font-medium flex items-center justify-center gap-1"
        style={{
          background: leftTab === 'clips' ? 'var(--bg-card)' : 'transparent',
          color: leftTab === 'clips' ? 'var(--accent)' : 'var(--text-muted)',
        }}
      >
        <Clapperboard size={11} /> Media Bin
      </button>
      <button
        type="button"
        onClick={() => setLeftTab('assets')}
        className="px-2 py-1 rounded-lg text-[11px] font-medium flex items-center justify-center gap-1"
        style={{
          background: leftTab === 'assets' ? 'var(--bg-card)' : 'transparent',
          color: leftTab === 'assets' ? 'var(--accent)' : 'var(--text-muted)',
        }}
      >
        <Layers size={11} /> Assets
      </button>
    </div>

    {leftTab === 'assets' && assets ? (
      <div className="flex-1 min-h-0 overflow-hidden flex flex-col">
        <div
          className="px-2 py-1 text-[10px] border-b shrink-0"
          style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)', background: 'var(--bg-app)' }}
        >
          Click <strong>+</strong> to attach to{' '}
          {rightTab === 'notes' ? 'pending Note' : 'Director Chat'}.
        </div>
        <div className="flex-1 min-h-0 overflow-hidden">
          <StudioExplorer
            assets={assets}
            onRefreshMergedAssets={onRefreshMergedAssets}
            onBrowseLocalFolder={onBrowseLocalFolder}
            onPickLocalFolder={onPickLocalFolder}
            onHydrateAsset={onHydrateAsset}
            onResolveLocalURL={onResolveLocalURL}
            onResolveBatchURLs={onResolveBatchURLs}
            onAttachToTurn={handleAttachFromExplorer}
            onOpenPath={onOpenPath}
            attachedKeysOrPaths={
              new Set<string>([
                ...(noteAttachPath ? [noteAttachPath] : []),
                ...chatRefs.map((r) => r.path),
              ])
            }
          />
        </div>
      </div>
    ) : (
      <>
        <div className="p-2.5 border-b space-y-1.5" style={{ borderColor: 'var(--border-main)' }}>
          <button
            type="button"
            onClick={handleAddLocalClips}
            className="w-full px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1.5 hover:opacity-85"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <FolderPlus size={13} /> Add Local Clips
          </button>
          <button
            type="button"
            onClick={openImportModal}
            className="w-full px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1.5 hover:opacity-85"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <Clapperboard size={13} /> Import from Clips Studio
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-2.5 space-y-3">
          {/* Background Music Card */}
          <div
            className="rounded-lg border p-2 space-y-1.5"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center justify-between gap-1">
              <span className="text-[10px] font-semibold uppercase tracking-wider flex items-center gap-1">
                <Music2 size={11} style={{ color: 'var(--accent)' }} /> Background Music
              </span>
              <button
                type="button"
                disabled={!activeProject}
                onClick={handlePickBGM}
                className="px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 disabled:opacity-40"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                {bgm.path ? 'Swap' : '+ Pick'}
              </button>
            </div>
            {bgm.path ? (
              <div className="space-y-1 text-[10px]">
                <div className="flex items-center justify-between gap-1">
                  <span className="truncate font-medium" title={bgm.path}>
                    {bgm.name || basename(bgm.path)}
                  </span>
                  <button
                    type="button"
                    onClick={() => handleSaveBGM({ volumeDb: bgm.volumeDb, enabled: false })}
                    className="p-0.5 hover:text-rose-400"
                    title="Remove background music"
                  >
                    <Trash2 size={10} />
                  </button>
                </div>
                <label className="flex items-center gap-2 text-[9px]" style={{ color: 'var(--text-muted)' }}>
                  <span>{bgm.volumeDb} dB</span>
                  <input
                    type="range"
                    min={-36}
                    max={0}
                    step={1}
                    value={bgm.volumeDb}
                    onChange={(e) => handleSaveBGM({ ...bgm, volumeDb: Number(e.target.value) })}
                    className="flex-1"
                  />
                </label>
              </div>
            ) : (
              <div className="space-y-1">
                <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                  {pulseState.bgmRecommendation || 'No music track attached yet.'}
                </div>
                <button
                  type="button"
                  disabled={!activeProject || chatBusy}
                  onClick={() =>
                    handleChatTurn(
                      'Recommend 2 license-safe background music options (genre, BPM, mood, and where to drop to silence) that match these clips and my format.'
                    )
                  }
                  className="text-[9px] underline hover:opacity-80 disabled:opacity-40"
                  style={{ color: 'var(--accent)' }}
                >
                  Ask AI to recommend BGM
                </button>
              </div>
            )}
          </div>

          {/* AI Staged Assets */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between">
              <span
                className="text-[10px] font-semibold uppercase tracking-wider"
                style={{ color: 'var(--text-muted)' }}
              >
                AI Staged (assets/drafts)
              </span>
              <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                {draftAssets.length}
              </span>
            </div>
            {draftAssets.length === 0 ? (
              <div
                className="rounded-lg border p-2 text-[10px]"
                style={{
                  background: 'var(--bg-app)',
                  borderColor: 'var(--border-main)',
                  color: 'var(--text-muted)',
                }}
              >
                No staged memes/GIFs/SFX in <code>assets/drafts/</code> yet.
              </div>
            ) : (
              draftAssets.map((item) => {
                const dec = stagedDecision[item.key];
                return (
                  <div
                    key={item.key}
                    className="rounded-lg border p-2 space-y-1.5"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <div className="text-[11px] font-medium truncate" title={item.fileName}>
                      {item.fileName}
                    </div>
                    <div className="flex items-center justify-between gap-1">
                      <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                        {item.previewKind}
                      </span>
                      <div className="flex items-center gap-1">
                        <button
                          type="button"
                          onClick={() => handleStagedAction(item, 'approved')}
                          className="px-1.5 py-0.5 rounded border text-[10px] flex items-center gap-0.5"
                          style={{
                            borderColor: dec === 'approved' ? '#34d399' : 'var(--border-main)',
                            color: dec === 'approved' ? '#34d399' : 'var(--text-muted)',
                          }}
                        >
                          <Check size={10} /> Keep
                        </button>
                        <button
                          type="button"
                          onClick={() => handleStagedAction(item, 'swapped')}
                          className="px-1.5 py-0.5 rounded border text-[10px] flex items-center gap-0.5"
                          style={{
                            borderColor: dec === 'swapped' ? '#fb7185' : 'var(--border-main)',
                            color: dec === 'swapped' ? '#fb7185' : 'var(--text-muted)',
                          }}
                        >
                          <X size={10} /> Swap
                        </button>
                      </div>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </div>
      </>
    )}
  </div>
  );
}
