import React, { useState } from 'react';
import {
  ArrowLeft,
  Check,
  ChevronDown,
  ChevronRight,
  Clapperboard,
  Copy,
  FolderPlus,
  Layers,
  Music2,
  Pause,
  Play,
  Plus,
  ScanSearch,
  Sparkles,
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
  EditorEditScope,
  EditorIntelProgressEvent,
  EditorProject,
  StudioLocalBrowseResult,
  StudioTurnAttachment,
} from '../../types';
import {
  AspectRatioIcon,
  basename,
  EDIT_SCOPE_ITEMS,
  EDIT_SCOPE_PRESETS,
  formatScopeSummary,
  type LeftTab,
  type PlayerTab,
  type RightTab,
} from './helpers';
import type { AudioAuditionController } from './useAudioAudition';

export interface EditorMediaBinProps {
  projects: EditorProject[];
  activeProject: EditorProject | null;
  activeRatio: { w: number; h: number; label: string };
  activeSceneId: string;
  selectedClipId: string;
  assets?: AssetsScanState;
  draftAssets: AssetItem[];
  bgm: EditorBGMConfig;
  audition: AudioAuditionController;
  scope: EditorEditScope;
  onUpdateScope: (next: EditorEditScope) => Promise<void>;
  humorLevel: number;
  onSetHumorLevel: (level: number) => Promise<void>;
  pulseState: EditorDirectorState;
  chatBusy: boolean;
  rightTab: RightTab;
  noteAttachPath: string;
  chatRefs: { path: string; name: string }[];
  stagedDecision: Record<string, 'approved' | 'swapped'>;
  intelStageByClip: Record<string, EditorIntelProgressEvent>;
  loadProjectDetails: (projectId: string, preferredVersion?: number) => Promise<void>;
  onBackToProjects?: () => void;
  onOpenNewProject: () => void;
  onOpenRatioModal: () => void;
  setActiveSceneId: React.Dispatch<React.SetStateAction<string>>;
  setSelectedClipId: React.Dispatch<React.SetStateAction<string>>;
  setPlayerTab: React.Dispatch<React.SetStateAction<PlayerTab>>;
  handleRemoveClip: (sceneId: string, clipId: string) => Promise<void>;
  handleAnalyzeIntel: (force?: boolean) => Promise<void>;
  handleAddLocalClips: () => Promise<void>;
  openImportModal: () => Promise<void>;
  handlePickBGM: () => Promise<void>;
  handleSaveBGM: (next: EditorBGMConfig) => Promise<void>;
  onAskAIForBGM: () => Promise<void>;
  onCopyBGMCredit: (text: string) => Promise<void>;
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
  projects,
  activeProject,
  activeRatio,
  activeSceneId,
  selectedClipId,
  assets,
  draftAssets,
  bgm,
  audition,
  scope,
  onUpdateScope,
  humorLevel,
  onSetHumorLevel,
  pulseState,
  chatBusy,
  rightTab,
  noteAttachPath,
  chatRefs,
  stagedDecision,
  intelStageByClip,
  loadProjectDetails,
  onBackToProjects,
  onOpenNewProject,
  onOpenRatioModal,
  setActiveSceneId,
  setSelectedClipId,
  setPlayerTab,
  handleRemoveClip,
  handleAnalyzeIntel,
  handleAddLocalClips,
  openImportModal,
  handlePickBGM,
  handleSaveBGM,
  onAskAIForBGM,
  onCopyBGMCredit,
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
  const [stagedOpen, setStagedOpen] = useState(false);
  const [scopeOpen, setScopeOpen] = useState(true);

  const allClips = (activeProject?.scenes ?? []).flatMap((sc) =>
    (sc.clips ?? []).map((clip) => ({ sceneId: sc.id, sceneTitle: sc.title, clip }))
  );
  const pendingEv = Object.values(intelStageByClip).find((ev) => ev.status === 'pending');
  const errEv = Object.values(intelStageByClip).find((ev) => ev.status === 'error');
  const readyCount = allClips.filter((x) => x.clip.intelStatus === 'ready').length;
  const anyPending = Boolean(pendingEv) || allClips.some((x) => x.clip.intelStatus === 'pending');

  return (
    <div
      className="h-full flex flex-col min-h-0 overflow-hidden"
      style={{ background: 'var(--bg-sidebar)' }}
    >
      {/* Row 1 Header: Back to Projects + Project Switcher + New (+) + Aspect Ratio */}
      <div
        className="px-2 py-1.5 border-b flex items-center gap-1 shrink-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
      >
        {onBackToProjects && (
          <button
            type="button"
            onClick={onBackToProjects}
            className="p-1.5 rounded-md border hover:opacity-85 shrink-0 cursor-pointer"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            title="Back to AI Editor Projects"
          >
            <ArrowLeft size={12} />
          </button>
        )}

        <select
          value={activeProject?.id ?? ''}
          onChange={(e) => {
            if (e.target.value) void loadProjectDetails(e.target.value);
          }}
          className="flex-1 min-w-0 px-2 py-1 rounded-md border text-[11px] font-medium outline-none"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          title="Switch AI Editor project"
        >
          {projects.length === 0 && <option value="">No projects</option>}
          {projects.map((p) => (
            <option key={p.id} value={p.id}>
              {p.title}
            </option>
          ))}
        </select>

        <button
          type="button"
          onClick={onOpenNewProject}
          className="p-1.5 rounded-md border hover:opacity-85 shrink-0 cursor-pointer"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          title="New AI Editor Project"
        >
          <Plus size={12} />
        </button>

        <button
          type="button"
          disabled={!activeProject}
          onClick={onOpenRatioModal}
          className="px-1.5 py-1 rounded-md border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 shrink-0 cursor-pointer"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          title="Change project aspect ratio"
        >
          <AspectRatioIcon w={activeRatio.w} h={activeRatio.h} size={12} />
          <span>{activeRatio.label}</span>
        </button>
      </div>

      {/* Row 2: Media | Assets Segmented Toggle */}
      <div
        className="px-2 py-1 border-b flex items-center justify-between gap-1.5 shrink-0"
        style={{ borderColor: 'var(--border-main)' }}
      >
        <div
          className="inline-flex w-full rounded-md border p-0.5 gap-0.5"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
        >
          <button
            type="button"
            onClick={() => setLeftTab('clips')}
            className={`flex-1 px-2 py-0.5 rounded text-[10px] font-medium inline-flex items-center justify-center gap-1 cursor-pointer ${
              leftTab === 'clips' ? 'font-semibold' : 'opacity-70 hover:opacity-100'
            }`}
            style={
              leftTab === 'clips'
                ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
                : undefined
            }
          >
            <Clapperboard size={10} /> Media
          </button>
          <button
            type="button"
            onClick={() => setLeftTab('assets')}
            className={`flex-1 px-2 py-0.5 rounded text-[10px] font-medium inline-flex items-center justify-center gap-1 cursor-pointer ${
              leftTab === 'assets' ? 'font-semibold' : 'opacity-70 hover:opacity-100'
            }`}
            style={
              leftTab === 'assets'
                ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
                : undefined
            }
          >
            <Layers size={10} /> Assets
          </button>
        </div>
      </div>

      {leftTab === 'assets' && assets ? (
        <div className="flex-1 min-h-0 overflow-hidden flex flex-col">
          <div
            className="px-2 py-1 text-[10px] border-b shrink-0"
            style={{
              borderColor: 'var(--border-main)',
              color: 'var(--text-muted)',
              background: 'var(--bg-app)',
            }}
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
          {/* Compact 1-Row Icon-First Toolbar */}
          <div
            className="px-2 py-1.5 border-b flex items-center gap-1 shrink-0"
            style={{ borderColor: 'var(--border-main)' }}
          >
            <button
              type="button"
              disabled={!activeProject}
              onClick={handleAddLocalClips}
              className="px-2 py-1 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              title="Add local video clips"
            >
              <FolderPlus size={11} /> Local
            </button>
            <button
              type="button"
              disabled={!activeProject}
              onClick={openImportModal}
              className="px-2 py-1 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              title="Import clips from Clips Studio"
            >
              <Clapperboard size={11} /> Clips
            </button>
            <button
              type="button"
              disabled={!activeProject || allClips.length === 0 || anyPending}
              onClick={() => void handleAnalyzeIntel(true)}
              className="ml-auto px-1.5 py-1 rounded border text-[10px] font-medium inline-flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              title={
                errEv?.error ||
                (anyPending
                  ? `Analyzing (${pendingEv?.stage || '...'})`
                  : 'Analyze Video Intel (silences, peaks, Whisper, contact sheets)')
              }
            >
              <span
                className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                  errEv
                    ? 'bg-rose-400'
                    : anyPending
                      ? 'bg-amber-400 animate-pulse'
                      : readyCount > 0 && readyCount === allClips.length
                        ? 'bg-emerald-400'
                        : 'bg-zinc-500'
                }`}
              />
              <ScanSearch size={11} />
              <span className="truncate max-w-[60px]">
                {anyPending ? pendingEv?.stage || '...' : 'Analyze'}
              </span>
            </button>
          </div>

          {/* Scrollable Media Body (min-h-0 prevents BGM clipping) */}
          <div className="flex-1 min-h-0 overflow-y-auto p-2 space-y-2.5">
            {/* Collapsible Top Edit Scope Control Tower */}
            <div
              className="rounded-lg border p-2 space-y-1.5"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <button
                type="button"
                onClick={() => setScopeOpen((v) => !v)}
                className="w-full flex items-center justify-between gap-1 text-[10px] cursor-pointer"
              >
                <span className="font-semibold flex items-center gap-1">
                  {scopeOpen ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
                  Edit Scope
                </span>
                <span
                  className="px-1.5 py-0.5 rounded text-[9px] font-medium truncate max-w-[140px]"
                  style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
                  title={formatScopeSummary(scope)}
                >
                  {formatScopeSummary(scope)}
                </span>
              </button>
              {scopeOpen && (
                <div className="space-y-1.5 pt-0.5">
                  <div className="flex flex-wrap gap-1">
                    {EDIT_SCOPE_PRESETS.map((pr) => {
                      const match = EDIT_SCOPE_ITEMS.every((it) => scope[it.key] === pr.scope[it.key]);
                      return (
                        <button
                          key={pr.id}
                          type="button"
                          disabled={!activeProject}
                          onClick={() => void onUpdateScope({ ...pr.scope })}
                          className={`px-1.5 py-0.5 rounded-full border text-[9px] cursor-pointer disabled:opacity-45 ${
                            match ? 'font-semibold' : 'opacity-75 hover:opacity-100'
                          }`}
                          style={
                            match
                              ? { background: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }
                              : { background: 'var(--bg-app)', borderColor: 'var(--border-main)' }
                          }
                        >
                          {pr.label}
                        </button>
                      );
                    })}
                  </div>
                  <div className="grid grid-cols-2 gap-1 text-[10px]">
                    {EDIT_SCOPE_ITEMS.map((it) => (
                      <label
                        key={it.key}
                        className="flex items-center gap-1.5 px-1.5 py-0.5 rounded border cursor-pointer select-none"
                        style={{
                          background: scope[it.key] ? 'var(--bg-app)' : 'transparent',
                          borderColor: scope[it.key] ? 'var(--border-main)' : 'rgba(255,255,255,0.06)',
                          opacity: scope[it.key] ? 1 : 0.65,
                        }}
                      >
                        <input
                          type="checkbox"
                          disabled={!activeProject}
                          checked={scope[it.key]}
                          onChange={(e) =>
                            void onUpdateScope({ ...scope, [it.key]: e.target.checked })
                          }
                        />
                        <span className="truncate">{it.label}</span>
                      </label>
                    ))}
                  </div>
                </div>
              )}
            </div>

            {/* Compact Clip List */}
            <div className="space-y-1">
              {allClips.length === 0 ? (
                <div
                  className="rounded-lg border p-2 text-[10px]"
                  style={{
                    background: 'var(--bg-app)',
                    borderColor: 'var(--border-main)',
                    color: 'var(--text-muted)',
                  }}
                >
                  No clips yet. Use <strong>+ Local</strong> or <strong>+ Clips</strong> above.
                </div>
              ) : (
                allClips.map(({ sceneId, clip }) => {
                  const selected = clip.id === selectedClipId && sceneId === activeSceneId;
                  return (
                    <div
                      key={clip.id}
                      onClick={() => {
                        setActiveSceneId(sceneId);
                        setSelectedClipId(clip.id);
                        setPlayerTab('clip');
                      }}
                      className="group rounded-md border px-2 py-1.5 flex items-center justify-between gap-1.5 cursor-pointer hover:opacity-95"
                      style={{
                        background: selected ? 'var(--accent-soft)' : 'var(--bg-card)',
                        borderColor: selected ? 'var(--accent)' : 'var(--border-main)',
                      }}
                    >
                      <div className="flex items-center gap-1.5 min-w-0">
                        <span
                          className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                            clip.intelStatus === 'ready'
                              ? 'bg-emerald-400'
                              : clip.intelStatus === 'pending'
                                ? 'bg-amber-400 animate-pulse'
                                : clip.intelStatus === 'error'
                                  ? 'bg-rose-400'
                                  : 'bg-zinc-500/60'
                          }`}
                          title={`Video Intel: ${clip.intelStatus || 'pending'}`}
                        />
                        <span className="text-[11px] font-medium truncate" title={clip.label}>
                          {clip.label}
                        </span>
                      </div>
                      <div className="flex items-center gap-1 shrink-0">
                        <span className="text-[9px] font-mono" style={{ color: 'var(--text-muted)' }}>
                          {clip.durationSec > 0 ? `${clip.durationSec.toFixed(1)}s` : '—'}
                        </span>
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            void handleRemoveClip(sceneId, clip.id);
                          }}
                          className="p-0.5 rounded opacity-50 group-hover:opacity-100 hover:text-rose-400"
                          title="Remove clip"
                        >
                          <Trash2 size={10} />
                        </button>
                      </div>
                    </div>
                  );
                })
              )}
            </div>

            {/* Slim 1-Row BGM Bar (non-destructively hidden when BGM unchecked in Edit Scope) */}
            {scope.bgm && (
            <div
              className="rounded-lg border px-2 py-1.5 space-y-1"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              <div className="flex items-center justify-between gap-1">
                <span className="text-[10px] font-medium flex items-center gap-1 min-w-0">
                  {bgm.path ? (
                    <button
                      type="button"
                      onClick={() => void audition.toggle(bgm.path!)}
                      className="p-0.5 rounded border hover:opacity-85 shrink-0 cursor-pointer"
                      style={{
                        background: audition.playingPath === bgm.path && audition.isPlaying ? 'var(--accent-soft)' : 'var(--bg-card)',
                        borderColor: audition.playingPath === bgm.path && audition.isPlaying ? 'var(--accent)' : 'var(--border-main)',
                        color: 'var(--accent)',
                      }}
                      title={audition.playingPath === bgm.path && audition.isPlaying ? 'Pause BGM' : 'Play BGM'}
                    >
                      {audition.playingPath === bgm.path && audition.isPlaying ? <Pause size={9} /> : <Play size={9} />}
                    </button>
                  ) : (
                    <Music2 size={11} style={{ color: 'var(--accent)' }} className="shrink-0" />
                  )}
                  <span className="truncate" title={bgm.path || pulseState.bgmRecommendation || 'No BGM'}>
                    {bgm.path ? bgm.name || basename(bgm.path) : 'No BGM'}
                  </span>
                </span>
                <div className="flex items-center gap-1 shrink-0">
                  {!bgm.path && (
                    <button
                      type="button"
                      disabled={!activeProject || chatBusy}
                      onClick={() => void onAskAIForBGM()}
                      className="p-1 rounded border hover:opacity-85 disabled:opacity-40 cursor-pointer"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--accent)' }}
                      title="Ask AI to recommend BGM"
                    >
                      <Sparkles size={10} />
                    </button>
                  )}
                  <button
                    type="button"
                    disabled={!activeProject}
                    onClick={handlePickBGM}
                    className="px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 disabled:opacity-40 cursor-pointer"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    {bgm.path ? 'Swap' : '+ Pick'}
                  </button>
                  {bgm.path && bgm.attributionText && (
                    <button
                      type="button"
                      onClick={() => void onCopyBGMCredit(bgm.attributionText!)}
                      className="p-0.5 hover:opacity-85 cursor-pointer"
                      style={{ color: 'var(--accent)' }}
                      title="Copy CC BY 4.0 attribution for video description"
                    >
                      <Copy size={10} />
                    </button>
                  )}
                  {bgm.path && (
                    <button
                      type="button"
                      onClick={() => void handleSaveBGM({ volumeDb: bgm.volumeDb, enabled: false })}
                      className="p-0.5 hover:text-rose-400 cursor-pointer"
                      title="Remove background music"
                    >
                      <Trash2 size={10} />
                    </button>
                  )}
                </div>
              </div>
              {bgm.path && (
                <div className="flex items-center gap-1.5 text-[9px]" style={{ color: 'var(--text-muted)' }}>
                  <span className="font-mono shrink-0">{bgm.volumeDb} dB</span>
                  <input
                    type="range"
                    min={-36}
                    max={0}
                    step={1}
                    value={bgm.volumeDb}
                    onChange={(e) => void handleSaveBGM({ ...bgm, volumeDb: Number(e.target.value) })}
                    className="flex-1 min-w-0"
                  />
                  <button
                    type="button"
                    onClick={() =>
                      void handleSaveBGM({ ...bgm, autoDuck: !(bgm.autoDuck ?? true) })
                    }
                    className="px-1.5 py-0.5 rounded border text-[9px] font-medium shrink-0 cursor-pointer"
                    style={{
                      background: (bgm.autoDuck ?? true) ? 'var(--accent-soft)' : 'var(--bg-card)',
                      borderColor: (bgm.autoDuck ?? true) ? 'var(--accent)' : 'var(--border-main)',
                      color: (bgm.autoDuck ?? true) ? 'var(--accent)' : 'var(--text-muted)',
                    }}
                    title="Auto-duck BGM under speech and mute on audible cutaways/punchlines"
                  >
                    Duck
                  </button>
                  {(bgm.segments?.length ?? 0) > 1 && (
                    <span
                      className="px-1.5 py-0.5 rounded border text-[9px] font-mono shrink-0"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      title="Multi-act BGM segments configured"
                    >
                      {bgm.segments!.length} Acts
                    </span>
                  )}
                </div>
              )}
            </div>
            )}

            {/* Humor Dial (Channel DNA · non-destructively hidden when Comments unchecked) */}
            {scope.comments && (
            <div
              className="rounded-lg border p-2 space-y-1"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              <div className="flex items-center justify-between text-[10px]">
                <span className="font-medium flex items-center gap-1">
                  <Sparkles size={10} style={{ color: 'var(--accent)' }} />
                  Humor Dial
                </span>
                <span className="text-[9px]" style={{ color: 'var(--text-muted)' }}>
                  {['Chill', 'Witty', 'Sarcastic', 'Roast'][Math.max(0, Math.min(3, (humorLevel || 2) - 1))]}
                </span>
              </div>
              <div
                className="grid grid-cols-4 rounded-md border p-0.5 gap-0.5"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                {[
                  { id: 1, label: 'Chill' },
                  { id: 2, label: 'Witty' },
                  { id: 3, label: 'Sarcastic' },
                  { id: 4, label: 'Roast' },
                ].map((tier) => {
                  const active = (humorLevel || 2) === tier.id;
                  return (
                    <button
                      key={tier.id}
                      type="button"
                      onClick={() => void onSetHumorLevel(tier.id)}
                      className={`py-0.5 rounded text-[9px] cursor-pointer ${
                        active ? 'font-semibold' : 'opacity-70 hover:opacity-100'
                      }`}
                      style={
                        active
                          ? { background: 'var(--accent-soft)', color: 'var(--accent)' }
                          : undefined
                      }
                      title={`Set AI Director humor tier to ${tier.label}`}
                    >
                      {tier.label}
                    </button>
                  );
                })}
              </div>
            </div>
            )}

            {/* Editor-Scoped AI Staged Assets (hidden when empty, collapsed by default) */}
            {draftAssets.length > 0 && (
              <div className="space-y-1">
                <button
                  type="button"
                  onClick={() => setStagedOpen((v) => !v)}
                  className="w-full flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider hover:opacity-85"
                  style={{ color: 'var(--text-muted)' }}
                >
                  <span className="flex items-center gap-1">
                    {stagedOpen ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
                    AI Staged ({draftAssets.length})
                  </span>
                </button>
                {stagedOpen &&
                  draftAssets.map((item) => {
                    const dec = stagedDecision[item.key];
                    return (
                      <div
                        key={item.key}
                        className="rounded-lg border p-1.5 space-y-1"
                        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      >
                        <div className="text-[10px] font-medium truncate" title={item.fileName}>
                          {item.fileName}
                        </div>
                        <div className="flex items-center justify-between gap-1">
                          <span className="text-[9px]" style={{ color: 'var(--text-muted)' }}>
                            {item.previewKind}
                          </span>
                          <div className="flex items-center gap-1">
                            <button
                              type="button"
                              onClick={() => void handleStagedAction(item, 'approved')}
                              className="px-1.5 py-0.5 rounded border text-[9px] flex items-center gap-0.5"
                              style={{
                                borderColor: dec === 'approved' ? '#34d399' : 'var(--border-main)',
                                color: dec === 'approved' ? '#34d399' : 'var(--text-muted)',
                              }}
                            >
                              <Check size={9} /> Keep
                            </button>
                            <button
                              type="button"
                              onClick={() => void handleStagedAction(item, 'swapped')}
                              className="px-1.5 py-0.5 rounded border text-[9px] flex items-center gap-0.5"
                              style={{
                                borderColor: dec === 'swapped' ? '#fb7185' : 'var(--border-main)',
                                color: dec === 'swapped' ? '#fb7185' : 'var(--text-muted)',
                              }}
                            >
                              <X size={9} /> Swap
                            </button>
                          </div>
                        </div>
                      </div>
                    );
                  })}
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
}
