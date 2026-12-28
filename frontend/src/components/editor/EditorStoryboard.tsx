import React from 'react';
import { ChevronDown, ChevronRight, GripVertical, Plus, Trash2 } from 'lucide-react';
import type { EditorProject } from '../../types';
import type { EditorLayout } from './useEditorLayout';
import type { PlayerTab } from './helpers';

export interface EditorStoryboardProps {
  layout: EditorLayout;
  setLayout: React.Dispatch<React.SetStateAction<EditorLayout>>;
  activeProject: EditorProject | null;
  activeSceneId: string;
  setActiveSceneId: React.Dispatch<React.SetStateAction<string>>;
  selectedClipId: string;
  setSelectedClipId: React.Dispatch<React.SetStateAction<string>>;
  totalClipCount: number;
  setPlayerTab: React.Dispatch<React.SetStateAction<PlayerTab>>;
  setDragState: React.Dispatch<React.SetStateAction<{ sceneId: string; clipId: string } | null>>;
  handleAddScene: () => Promise<void>;
  handleDropClip: (sceneId: string, targetClipId: string) => Promise<void>;
  handleRemoveClip: (sceneId: string, clipId: string) => Promise<void>;
}

export function EditorStoryboard({
  layout,
  setLayout,
  activeProject,
  activeSceneId,
  setActiveSceneId,
  selectedClipId,
  setSelectedClipId,
  totalClipCount,
  setPlayerTab,
  setDragState,
  handleAddScene,
  handleDropClip,
  handleRemoveClip,
}: EditorStoryboardProps) {
  return (
  <div
    className={`px-2.5 flex flex-col shrink-0 min-h-0 ${
      layout.storyboardCollapsed ? 'py-1 border-t' : 'py-1.5 gap-1'
    }`}
    style={{
      height: layout.storyboardCollapsed ? undefined : layout.storyboardH,
      background: 'var(--bg-sidebar)',
      borderColor: 'var(--border-main)',
    }}
  >
    <div className="flex items-center justify-between shrink-0">
      <button
        type="button"
        onClick={() =>
          setLayout((cur) => ({ ...cur, storyboardCollapsed: !cur.storyboardCollapsed }))
        }
        className="text-[10px] font-semibold uppercase tracking-wider flex items-center gap-1 hover:opacity-85"
        style={{ color: 'var(--text-muted)' }}
        title={layout.storyboardCollapsed ? 'Expand Storyboard' : 'Collapse Storyboard'}
      >
        {layout.storyboardCollapsed ? <ChevronRight size={12} /> : <ChevronDown size={12} />}
        Storyboard ({totalClipCount})
        {!layout.storyboardCollapsed && (
          <span className="normal-case font-normal opacity-75">
            · click to play · drag to reorder
          </span>
        )}
      </button>
      {!layout.storyboardCollapsed && activeProject && activeProject.format === '16:9' && (
        <button
          type="button"
          onClick={handleAddScene}
          className="px-2 py-0.5 rounded border text-[10px] flex items-center gap-1"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <Plus size={10} /> Add Chapter
        </button>
      )}
    </div>

    {!layout.storyboardCollapsed && (
    <div className="flex-1 flex gap-2 overflow-x-auto pb-0.5 min-h-0">
      {(activeProject?.scenes ?? []).map((scene) => (
        <div
          key={scene.id}
          onClick={() => setActiveSceneId(scene.id)}
          className="rounded-lg border px-2 py-1.5 flex flex-col gap-1 shrink-0 min-w-[200px]"
          style={{
            background: 'var(--bg-app)',
            borderColor: activeSceneId === scene.id ? 'var(--accent)' : 'var(--border-main)',
          }}
        >
          <div className="text-[10px] font-semibold flex items-center justify-between gap-2 shrink-0">
            <span>{scene.title}</span>
            <span className="font-normal" style={{ color: 'var(--text-muted)' }}>
              {scene.clips?.length ?? 0}
            </span>
          </div>
          <div className="flex gap-1.5 overflow-x-auto items-center">
            {(scene.clips ?? []).length === 0 ? (
              <div className="text-[10px] px-1 py-1" style={{ color: 'var(--text-muted)' }}>
                Empty — add clips from Media Bin.
              </div>
            ) : (
              (scene.clips ?? []).map((clip) => {
                const selected = clip.id === selectedClipId;
                return (
                  <div
                    key={clip.id}
                    draggable
                    onDragStart={() => setDragState({ sceneId: scene.id, clipId: clip.id })}
                    onDragOver={(e) => e.preventDefault()}
                    onDrop={() => handleDropClip(scene.id, clip.id)}
                    onClick={(e) => {
                      e.stopPropagation();
                      setSelectedClipId(clip.id);
                      setActiveSceneId(scene.id);
                      setPlayerTab('clip');
                    }}
                    className="group relative w-44 rounded-md border px-2 py-1 cursor-grab active:cursor-grabbing shrink-0"
                    style={{
                      background: 'var(--bg-card)',
                      borderColor: selected ? 'var(--accent)' : 'var(--border-main)',
                    }}
                  >
                    <div className="flex items-center justify-between gap-1">
                      <span className="flex items-center gap-1 min-w-0">
                        <GripVertical
                          size={10}
                          className="shrink-0"
                          style={{ color: 'var(--text-muted)' }}
                        />
                        <span className="text-[11px] font-medium truncate">{clip.label}</span>
                      </span>
                      <span className="flex items-center gap-1 shrink-0">
                        {clip.intelStatus && (
                          <span
                            className={`w-1.5 h-1.5 rounded-full ${
                              clip.intelStatus === 'ready'
                                ? 'bg-emerald-400'
                                : clip.intelStatus === 'pending'
                                  ? 'bg-amber-400 animate-pulse'
                                  : 'bg-rose-400'
                            }`}
                            title={`Video Intel: ${clip.intelStatus}`}
                          />
                        )}
                        <span className="text-[9px] font-mono" style={{ color: 'var(--accent)' }}>
                          {clip.durationSec > 0 ? `${clip.durationSec.toFixed(1)}s` : '—'}
                        </span>
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            handleRemoveClip(scene.id, clip.id);
                          }}
                          title="Remove clip from storyboard"
                          className="p-0.5 rounded opacity-60 hover:opacity-100 hover:text-rose-400"
                        >
                          <Trash2 size={10} />
                        </button>
                      </span>
                    </div>
                    <div className="text-[9px] truncate" style={{ color: 'var(--text-muted)' }}>
                      {clip.transcript ||
                        (clip.sourceOrigin === 'clips_studio' ? 'Clips Studio' : 'Local')}
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </div>
      ))}
    </div>
    )}
  </div>
  );
}
