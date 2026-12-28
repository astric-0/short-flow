import React from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Clapperboard,
  FolderOpen,
  Loader2,
  RotateCcw,
  Subtitles,
  X,
} from 'lucide-react';
import { api } from '../../api';
import type {
  ClipsScanState,
  EditorEditScope,
  EditorFormatMode,
  EditorImportableClip,
} from '../../types';
import { ASPECT_PRESETS, AspectRatioIcon, EDIT_SCOPE_ITEMS, EDIT_SCOPE_PRESETS, fmtSizeMB } from './helpers';

export interface SelectiveClipsImportModalProps {
  importModalOpen: boolean;
  setImportModalOpen: React.Dispatch<React.SetStateAction<boolean>>;
  clipsScan?: ClipsScanState;
  importProjectId: string;
  importLoading: boolean;
  importClips: EditorImportableClip[];
  importSelected: Record<string, boolean>;
  setImportSelected: React.Dispatch<React.SetStateAction<Record<string, boolean>>>;
  importErr: string;
  readyImportCount: number;
  inspectImportProject: (clipsProjectId: string) => Promise<void>;
  handleConfirmImportClips: () => Promise<void>;
}

export function SelectiveClipsImportModal({
  importModalOpen,
  setImportModalOpen,
  clipsScan,
  importProjectId,
  importLoading,
  importClips,
  importSelected,
  setImportSelected,
  importErr,
  readyImportCount,
  inspectImportProject,
  handleConfirmImportClips,
}: SelectiveClipsImportModalProps) {
  return (
    <>
  {/* Selective Clips Studio Import Modal */}
  {importModalOpen && (
    <div className="fixed inset-0 bg-black/65 z-50 flex items-center justify-center p-4">
      <div
        className="w-full max-w-2xl max-h-[82vh] rounded-2xl border p-4 flex flex-col gap-3"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between shrink-0">
          <div className="flex items-center gap-2">
            <Clapperboard size={15} style={{ color: 'var(--accent)' }} />
            <h3 className="text-sm font-semibold">Import Clips from Clips Studio</h3>
          </div>
          <button type="button" onClick={() => setImportModalOpen(false)}>
            <X size={15} />
          </button>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <select
            value={importProjectId}
            onChange={(e) => {
              if (e.target.value) inspectImportProject(e.target.value);
            }}
            className="flex-1 px-2.5 py-1.5 rounded-lg border text-xs outline-none"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            {(clipsScan?.projects ?? []).length === 0 && (
              <option value="">No Clips Studio projects found</option>
            )}
            {(clipsScan?.projects ?? []).map((cp) => (
              <option key={cp.id} value={cp.id}>
                {cp.title} ({cp.clipCount} clips)
              </option>
            ))}
          </select>
          <button
            type="button"
            onClick={() => {
              const sel: Record<string, boolean> = {};
              for (const c of importClips) if (c.localExists) sel[c.id] = true;
              setImportSelected(sel);
            }}
            className="px-2.5 py-1.5 rounded-lg border text-[11px]"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            Select Ready
          </button>
          <button
            type="button"
            onClick={() => setImportSelected({})}
            className="px-2.5 py-1.5 rounded-lg border text-[11px]"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            Clear
          </button>
        </div>

        <div className="flex-1 overflow-y-auto space-y-1.5 min-h-[160px] pr-1">
          {importLoading ? (
            <div className="flex items-center justify-center py-10 text-xs gap-2" style={{ color: 'var(--text-muted)' }}>
              <Loader2 size={14} className="animate-spin" /> Checking local video files...
            </div>
          ) : importErr ? (
            <div className="text-xs text-rose-300 p-3">{importErr}</div>
          ) : importClips.length === 0 ? (
            <div className="text-xs p-3" style={{ color: 'var(--text-muted)' }}>
              No clips inside this Clips Studio project.
            </div>
          ) : (
            importClips.map((c) => {
              const checked = Boolean(importSelected[c.id]);
              return (
                <label
                  key={c.id}
                  className={`rounded-lg border p-2.5 flex items-start gap-2.5 ${
                    c.localExists ? 'cursor-pointer' : 'opacity-65 cursor-not-allowed'
                  }`}
                  style={{
                    background: 'var(--bg-app)',
                    borderColor:
                      checked && c.localExists ? 'var(--accent)' : 'var(--border-main)',
                  }}
                >
                  <input
                    type="checkbox"
                    disabled={!c.localExists}
                    checked={checked && c.localExists}
                    onChange={(e) =>
                      setImportSelected((prev) => ({ ...prev, [c.id]: e.target.checked }))
                    }
                    className="mt-0.5"
                  />
                  <div className="flex-1 min-w-0 space-y-1">
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-medium truncate">{c.title}</span>
                      <span className="text-[10px] font-mono shrink-0" style={{ color: 'var(--accent)' }}>
                        {c.durationSec > 0 ? `${c.durationSec.toFixed(1)}s` : '—'}
                      </span>
                    </div>
                    <div className="flex items-center gap-2 flex-wrap text-[10px]">
                      {c.localExists ? (
                        <span className="px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300 flex items-center gap-1">
                          <CheckCircle2 size={10} /> Local ready{' '}
                          {fmtSizeMB(c.sizeBytes) ? `(${fmtSizeMB(c.sizeBytes)})` : ''}
                        </span>
                      ) : (
                        <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 flex items-center gap-1">
                          <AlertTriangle size={10} /> Video not downloaded locally
                        </span>
                      )}
                      {c.captionCount > 0 && (
                        <span className="px-1.5 py-0.5 rounded bg-purple-500/15 text-purple-300 flex items-center gap-1">
                          <Subtitles size={10} /> {c.captionCount} caption lines
                        </span>
                      )}
                    </div>
                    {c.localPath && (
                      <div
                        className="text-[10px] font-mono truncate"
                        style={{ color: 'var(--text-muted)' }}
                        title={c.localPath}
                      >
                        {c.localPath}
                      </div>
                    )}
                  </div>
                </label>
              );
            })
          )}
        </div>

        <div className="flex items-center justify-between pt-2 border-t shrink-0" style={{ borderColor: 'var(--border-main)' }}>
          <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            Only clips with local video files can be imported.
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setImportModalOpen(false)}
              className="px-3 py-1.5 rounded-lg border text-xs"
              style={{ borderColor: 'var(--border-main)' }}
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={readyImportCount === 0}
              onClick={handleConfirmImportClips}
              className="px-3 py-1.5 rounded-lg text-xs font-semibold disabled:opacity-40"
              style={{ background: 'var(--accent)', color: '#111' }}
            >
              Import Selected ({readyImportCount})
            </button>
          </div>
        </div>
      </div>
    </div>
  )}
    </>
  );
}

export interface NewProjectModalProps {
  newProjOpen: boolean;
  setNewProjOpen: React.Dispatch<React.SetStateAction<boolean>>;
  newProjTitle: string;
  setNewProjTitle: React.Dispatch<React.SetStateAction<string>>;
  newProjFormat: EditorFormatMode;
  setNewProjFormat: React.Dispatch<React.SetStateAction<EditorFormatMode>>;
  newProjCustomMode: boolean;
  setNewProjCustomMode: React.Dispatch<React.SetStateAction<boolean>>;
  newProjCustomW: string;
  setNewProjCustomW: React.Dispatch<React.SetStateAction<string>>;
  newProjCustomH: string;
  setNewProjCustomH: React.Dispatch<React.SetStateAction<string>>;
  newProjBrief: string;
  setNewProjBrief: React.Dispatch<React.SetStateAction<string>>;
  defaultProjectsDir: string;
  newProjLocation: string;
  setNewProjLocation: React.Dispatch<React.SetStateAction<string>>;
  newProjScope: EditorEditScope;
  setNewProjScope: React.Dispatch<React.SetStateAction<EditorEditScope>>;
  setErrorMsg: React.Dispatch<React.SetStateAction<string>>;
  handleCreateProject: () => Promise<void>;
}

export function NewProjectModal({
  newProjOpen,
  setNewProjOpen,
  newProjTitle,
  setNewProjTitle,
  newProjFormat,
  setNewProjFormat,
  newProjCustomMode,
  setNewProjCustomMode,
  newProjCustomW,
  setNewProjCustomW,
  newProjCustomH,
  setNewProjCustomH,
  newProjBrief,
  setNewProjBrief,
  defaultProjectsDir,
  newProjLocation,
  setNewProjLocation,
  newProjScope,
  setNewProjScope,
  setErrorMsg,
  handleCreateProject,
}: NewProjectModalProps) {
  return (
    <>
  {/* New Project Modal */}
  {newProjOpen && (
    <div className="fixed inset-0 bg-black/60 z-50 flex items-center justify-center p-4">
      <div
        className="w-full max-w-md rounded-2xl border p-4 space-y-3"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold">New AI Editor Project</h3>
          <button type="button" onClick={() => setNewProjOpen(false)}>
            <X size={14} />
          </button>
        </div>
        <div className="space-y-2">
          <input
            type="text"
            value={newProjTitle}
            onChange={(e) => setNewProjTitle(e.target.value)}
            placeholder="Project title (e.g., Valorant Clutch Fail)"
            className="w-full px-3 py-1.5 rounded-lg border text-xs outline-none"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          />
          <div className="space-y-1">
            <div className="text-[10px] uppercase tracking-wider font-semibold" style={{ color: 'var(--text-muted)' }}>
              Project Location
            </div>
            <div className="flex items-center gap-1.5">
              <div
                className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border text-[11px] font-mono truncate flex items-center gap-1.5"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                title={newProjLocation || defaultProjectsDir}
              >
                <FolderOpen size={12} className="shrink-0" />
                <span className="truncate">{newProjLocation || defaultProjectsDir || 'Default location'}</span>
              </div>
              <button
                type="button"
                onClick={async () => {
                  try {
                    const chosen = await api.editorPickProjectDir(
                      newProjLocation || defaultProjectsDir
                    );
                    if (chosen) setNewProjLocation(chosen);
                  } catch (err: any) {
                    setErrorMsg(err?.message || String(err));
                  }
                }}
                className="px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 shrink-0"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                Browse
              </button>
              {defaultProjectsDir && newProjLocation && newProjLocation !== defaultProjectsDir && (
                <button
                  type="button"
                  onClick={() => setNewProjLocation(defaultProjectsDir)}
                  className="p-1.5 rounded-lg border hover:opacity-85 shrink-0"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  title="Reset to default projects folder"
                >
                  <RotateCcw size={12} />
                </button>
              )}
            </div>
          </div>
          <div className="space-y-2">
            <div className="text-[10px] uppercase tracking-wider font-semibold" style={{ color: 'var(--text-muted)' }}>
              Aspect Ratio
            </div>
            <div className="grid grid-cols-3 gap-1.5">
              {ASPECT_PRESETS.map((pr) => {
                const active = !newProjCustomMode && newProjFormat === pr.id;
                return (
                  <button
                    key={pr.id}
                    type="button"
                    onClick={() => {
                      setNewProjCustomMode(false);
                      setNewProjFormat(pr.id);
                    }}
                    className="px-2 py-2 rounded-lg border flex flex-col items-center gap-1 text-[11px] hover:opacity-90"
                    style={{
                      background: active ? 'var(--accent-soft)' : 'var(--bg-app)',
                      borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      color: active ? 'var(--accent)' : 'var(--text-muted)',
                    }}
                  >
                    <AspectRatioIcon w={pr.w} h={pr.h} size={20} />
                    <span className="font-semibold leading-none">{pr.label}</span>
                    <span className="text-[9px] opacity-75 leading-none">{pr.sub}</span>
                  </button>
                );
              })}
              <button
                type="button"
                onClick={() => setNewProjCustomMode(true)}
                className="px-2 py-2 rounded-lg border flex flex-col items-center gap-1 text-[11px] hover:opacity-90"
                style={{
                  background: newProjCustomMode ? 'var(--accent-soft)' : 'var(--bg-app)',
                  borderColor: newProjCustomMode ? 'var(--accent)' : 'var(--border-main)',
                  color: newProjCustomMode ? 'var(--accent)' : 'var(--text-muted)',
                }}
              >
                <AspectRatioIcon
                  w={Number(newProjCustomW) || 1}
                  h={Number(newProjCustomH) || 1}
                  size={20}
                  dashed
                />
                <span className="font-semibold leading-none">Custom</span>
                <span className="text-[9px] opacity-75 leading-none">W : H</span>
              </button>
            </div>
            {newProjCustomMode && (
              <div className="flex items-center gap-2 pt-1 text-xs">
                <span style={{ color: 'var(--text-muted)' }}>Ratio:</span>
                <input
                  type="number"
                  min={1}
                  value={newProjCustomW}
                  onChange={(e) => setNewProjCustomW(e.target.value)}
                  placeholder="W"
                  className="w-20 px-2 py-1 rounded border text-xs outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
                <span>:</span>
                <input
                  type="number"
                  min={1}
                  value={newProjCustomH}
                  onChange={(e) => setNewProjCustomH(e.target.value)}
                  placeholder="H"
                  className="w-20 px-2 py-1 rounded border text-xs outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
                <span className="ml-auto flex items-center gap-1.5 text-[10px]" style={{ color: 'var(--text-muted)' }}>
                  <AspectRatioIcon
                    w={Number(newProjCustomW) || 1}
                    h={Number(newProjCustomH) || 1}
                    size={18}
                  />
                  {newProjCustomW}:{newProjCustomH}
                </span>
              </div>
            )}
          </div>
          <div className="space-y-1.5">
            <div className="text-[10px] uppercase tracking-wider font-semibold" style={{ color: 'var(--text-muted)' }}>
              Edit Scope
            </div>
            <div className="flex flex-wrap gap-1">
              {EDIT_SCOPE_PRESETS.map((pr) => {
                const match = EDIT_SCOPE_ITEMS.every((it) => newProjScope[it.key] === pr.scope[it.key]);
                return (
                  <button
                    key={pr.id}
                    type="button"
                    onClick={() => setNewProjScope({ ...pr.scope })}
                    className={`px-2 py-0.5 rounded-full border text-[10px] cursor-pointer ${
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
            <div className="grid grid-cols-4 gap-1 text-[10px]">
              {EDIT_SCOPE_ITEMS.map((it) => (
                <label
                  key={it.key}
                  className="inline-flex items-center gap-1 px-1.5 py-1 rounded border cursor-pointer select-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <input
                    type="checkbox"
                    checked={newProjScope[it.key]}
                    onChange={(e) =>
                      setNewProjScope((prev) => ({ ...prev, [it.key]: e.target.checked }))
                    }
                  />
                  <span className="truncate">{it.shortLabel}</span>
                </label>
              ))}
            </div>
          </div>
          <textarea
            rows={4}
            value={newProjBrief}
            onChange={(e) => setNewProjBrief(e.target.value)}
            placeholder="Optional initial brief..."
            className="w-full px-3 py-2 rounded-lg border text-xs outline-none resize-none"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          />
        </div>
        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={() => setNewProjOpen(false)}
            className="px-3 py-1.5 rounded-lg border text-xs"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={!newProjTitle.trim()}
            onClick={handleCreateProject}
            className="px-3 py-1.5 rounded-lg text-xs font-semibold disabled:opacity-40"
            style={{ background: 'var(--accent)', color: '#111' }}
          >
            Create Project
          </button>
        </div>
      </div>
    </div>
  )}
    </>
  );
}
