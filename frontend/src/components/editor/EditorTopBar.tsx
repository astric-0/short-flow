import React, { useState } from 'react';
import {
  ChevronDown,
  Layers,
  Loader2,
  Play,
  Plus,
  Scissors,
  Sparkles,
  Upload,
  X,
} from 'lucide-react';
import type {
  EditorFormatMode,
  EditorKinocutStatus,
  EditorProject,
  EditorStyleProfile,
} from '../../types';
import { ASPECT_PRESETS, AspectRatioIcon, BORROW_SLOTS } from './helpers';

export interface EditorTopBarProps {
  projects: EditorProject[];
  activeProject: EditorProject | null;
  activeRatio: { w: number; h: number; label: string };
  activeVersion: number;
  versionNumbers: number[];
  baseStyle?: EditorStyleProfile;
  styles: EditorStyleProfile[];
  referenceStyles: EditorStyleProfile[];
  kinocut: EditorKinocutStatus | null;
  rendering: boolean;
  workspaceMode: 'editor' | 'hyperframes';
  hfLaunching: boolean;
  onToggleWorkspaceMode: (mode: 'editor' | 'hyperframes') => void;
  statusMsg: string;
  errorMsg: string;
  loadProjectDetails: (projectId: string, preferredVersion?: number) => Promise<void>;
  saveProject: (next: EditorProject, msg?: string) => Promise<void>;
  handleSwitchVersion: (ver: number) => Promise<void>;
  handleRender: (resume: boolean) => Promise<void>;
  toggleBorrowSlot: (ref: EditorStyleProfile, slotId: string) => Promise<void>;
  onOpenNewProject: () => void;
  onOpenExport: () => void;
  setStatusMsg: React.Dispatch<React.SetStateAction<string>>;
  setErrorMsg: React.Dispatch<React.SetStateAction<string>>;
}

export function EditorTopBar({
  projects,
  activeProject,
  activeRatio,
  activeVersion,
  versionNumbers,
  baseStyle,
  styles,
  referenceStyles,
  kinocut,
  rendering,
  workspaceMode,
  hfLaunching,
  onToggleWorkspaceMode,
  statusMsg,
  errorMsg,
  loadProjectDetails,
  saveProject,
  handleSwitchVersion,
  handleRender,
  toggleBorrowSlot,
  onOpenNewProject,
  onOpenExport,
  setStatusMsg,
  setErrorMsg,
}: EditorTopBarProps) {
  const [ratioMenuOpen, setRatioMenuOpen] = useState(false);
  const [topCustomW, setTopCustomW] = useState('4');
  const [topCustomH, setTopCustomH] = useState('5');
  const [styleMixOpen, setStyleMixOpen] = useState(false);

  return (
    <>
  {/* Top Bar */}
  <div
    className="px-3 py-2 border-b flex items-center justify-between gap-2 shrink-0 flex-wrap"
    style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
  >
    <div className="flex items-center gap-2 min-w-0">
      <div
        className="w-7 h-7 rounded-lg flex items-center justify-center shrink-0"
        style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
      >
        <Scissors size={14} />
      </div>
      <select
        value={activeProject?.id ?? ''}
        onChange={(e) => {
          if (e.target.value) loadProjectDetails(e.target.value);
        }}
        className="px-2.5 py-1.5 rounded-lg border text-xs font-medium max-w-[190px] outline-none"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        {projects.length === 0 && <option value="">No projects yet</option>}
        {projects.map((p) => (
          <option key={p.id} value={p.id}>
            {p.title}
          </option>
        ))}
      </select>

      <button
        type="button"
        onClick={() => {
          onOpenNewProject();
        }}
        className="px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1 hover:opacity-85"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <Plus size={12} /> New
      </button>

      {/* Aspect Ratio Switcher */}
      <div className="relative">
        <button
          type="button"
          disabled={!activeProject}
          onClick={() => setRatioMenuOpen((v) => !v)}
          className="px-2 py-1 rounded-lg border text-[11px] font-medium flex items-center gap-1.5 hover:opacity-85 disabled:opacity-45"
          style={{
            background: 'var(--bg-card)',
            borderColor: ratioMenuOpen ? 'var(--accent)' : 'var(--border-main)',
          }}
          title="Change project aspect ratio"
        >
          <AspectRatioIcon w={activeRatio.w} h={activeRatio.h} size={14} />
          <span>{activeRatio.label}</span>
          <ChevronDown size={11} style={{ color: 'var(--text-muted)' }} />
        </button>

        {ratioMenuOpen && activeProject && (
          <div
            className="absolute left-0 mt-1.5 w-64 rounded-xl border p-2.5 z-40 shadow-xl space-y-2"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="grid grid-cols-3 gap-1.5">
              {ASPECT_PRESETS.map((pr) => {
                const active = activeRatio.label === pr.id;
                return (
                  <button
                    key={pr.id}
                    type="button"
                    onClick={() => {
                      saveProject({ ...activeProject, format: pr.id }, `Aspect ratio set to ${pr.id}`);
                      setRatioMenuOpen(false);
                    }}
                    className="p-1.5 rounded-lg border flex flex-col items-center gap-1 text-[10px] hover:opacity-90"
                    style={{
                      background: active ? 'var(--accent-soft)' : 'var(--bg-app)',
                      borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      color: active ? 'var(--accent)' : 'inherit',
                    }}
                  >
                    <AspectRatioIcon w={pr.w} h={pr.h} size={18} />
                    <span className="font-semibold">{pr.label}</span>
                  </button>
                );
              })}
            </div>
            <div
              className="pt-2 border-t flex items-center gap-1.5"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                Custom
              </span>
              <input
                type="number"
                min={1}
                value={topCustomW}
                onChange={(e) => setTopCustomW(e.target.value)}
                className="w-12 px-1.5 py-0.5 rounded border text-[11px] outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <span className="text-[10px]">:</span>
              <input
                type="number"
                min={1}
                value={topCustomH}
                onChange={(e) => setTopCustomH(e.target.value)}
                className="w-12 px-1.5 py-0.5 rounded border text-[11px] outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <button
                type="button"
                onClick={() => {
                  const w = Number(topCustomW);
                  const h = Number(topCustomH);
                  if (w > 0 && h > 0) {
                    const fmt = `${topCustomW.trim()}:${topCustomH.trim()}`;
                    saveProject({ ...activeProject, format: fmt }, `Aspect ratio set to ${fmt}`);
                    setRatioMenuOpen(false);
                  }
                }}
                className="ml-auto px-2 py-0.5 rounded text-[10px] font-semibold"
                style={{ background: 'var(--accent)', color: '#111' }}
              >
                Set
              </button>
            </div>
          </div>
        )}
      </div>

      {/* Version Switcher */}
      <div className="flex items-center gap-1">
        {versionNumbers.map((ver) => (
          <button
            key={ver}
            type="button"
            disabled={!activeProject}
            onClick={() => handleSwitchVersion(ver)}
            className="px-2 py-1 rounded-md border text-[11px] font-medium"
            style={{
              background: activeVersion === ver ? 'var(--bg-card)' : 'transparent',
              borderColor: activeVersion === ver ? 'var(--accent)' : 'var(--border-main)',
              color: activeVersion === ver ? 'var(--accent)' : 'var(--text-muted)',
            }}
          >
            v{ver}
          </button>
        ))}
      </div>
    </div>

    <div className="flex items-center gap-2 shrink-0">
      {/* Style Mix Pill */}
      <div className="relative">
        <button
          type="button"
          onClick={() => setStyleMixOpen((v) => !v)}
          className="px-2.5 py-1.5 rounded-full border text-[11px] font-medium flex items-center gap-1.5 hover:opacity-85"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <Layers size={12} style={{ color: 'var(--accent)' }} />
          <span>
            {baseStyle?.label || 'Channel DNA'}
            {(activeProject?.styleMix?.imports?.length ?? 0) > 0
              ? ` + ${activeProject?.styleMix?.imports?.length} ref`
              : ''}
          </span>
        </button>

        {styleMixOpen && (
          <div
            className="absolute right-0 mt-1.5 w-80 rounded-xl border p-3 z-40 shadow-xl space-y-2.5"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold">Style Mix</span>
              <button type="button" onClick={() => setStyleMixOpen(false)}>
                <X size={13} />
              </button>
            </div>
            <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              Base DNA is always kept. Reference creators are read-only overlays for borrowed
              slots only.
            </div>
            <select
              value={activeProject?.styleMix?.base || 'channel-dna'}
              onChange={(e) => {
                if (activeProject) {
                  saveProject({
                    ...activeProject,
                    styleMix: { ...activeProject.styleMix, base: e.target.value },
                  });
                }
              }}
              className="w-full px-2 py-1 rounded border text-xs outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              {styles
                .filter((s) => s.source === 'self')
                .map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.label}
                  </option>
                ))}
            </select>
            <div className="space-y-2 pt-1 border-t" style={{ borderColor: 'var(--border-main)' }}>
              <div
                className="text-[10px] uppercase tracking-wider font-semibold"
                style={{ color: 'var(--text-muted)' }}
              >
                Reference Overlays ({referenceStyles.length})
              </div>
              {referenceStyles.length === 0 ? (
                <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  No ref-*.json profiles yet. Use shortflow-ai-editor to scan a creator.
                </div>
              ) : (
                referenceStyles.map((ref) => {
                  const imp = activeProject?.styleMix?.imports?.find(
                    (i) => i.profileId === ref.id
                  );
                  return (
                    <div
                      key={ref.id}
                      className="rounded-lg border p-2 space-y-1.5"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    >
                      <div className="text-[11px] font-medium">{ref.label}</div>
                      <div className="flex flex-wrap gap-1">
                        {BORROW_SLOTS.map((slot) => {
                          const on = Boolean(imp?.borrow?.includes(slot.id));
                          return (
                            <button
                              key={slot.id}
                              type="button"
                              onClick={() => toggleBorrowSlot(ref, slot.id)}
                              className="px-1.5 py-0.5 rounded border text-[10px]"
                              style={{
                                background: on ? 'var(--accent-soft)' : 'transparent',
                                borderColor: on ? 'var(--accent)' : 'var(--border-main)',
                                color: on ? 'var(--accent)' : 'var(--text-muted)',
                              }}
                            >
                              {slot.label}
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </div>
        )}
      </div>

      <button
        type="button"
        onClick={() => onToggleWorkspaceMode(workspaceMode === 'hyperframes' ? 'editor' : 'hyperframes')}
        className="px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1.5 hover:opacity-90"
        style={{
          background: workspaceMode === 'hyperframes' ? 'var(--accent-soft)' : 'var(--bg-card)',
          borderColor: workspaceMode === 'hyperframes' ? 'var(--accent)' : 'var(--border-main)',
          color: workspaceMode === 'hyperframes' ? 'var(--accent)' : 'inherit',
        }}
        title={
          workspaceMode === 'hyperframes'
            ? 'Return to 3-pane AI Editor'
            : 'Open HyperFrames Studio in full workspace tab'
        }
      >
        {hfLaunching ? <Loader2 size={12} className="animate-spin" /> : <Sparkles size={12} />}
        {workspaceMode === 'hyperframes' ? 'AI Editor' : 'HyperFrames Studio'}
      </button>

      <button
        type="button"
        disabled={!activeProject || rendering}
        onClick={() => handleRender(false)}
        className="px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1 hover:opacity-85 disabled:opacity-50"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        title={
          kinocut?.installed
            ? `Kinocut ready: ${kinocut.command}`
            : kinocut?.detail || 'Kinocut not detected on PATH'
        }
      >
        {rendering ? <Loader2 size={12} className="animate-spin" /> : <Play size={12} />}
        Render v{activeVersion}
      </button>

      <span
        className={`w-2 h-2 rounded-full ${kinocut?.installed ? 'bg-emerald-400' : 'bg-amber-400'}`}
        title={
          kinocut?.installed
            ? `Kinocut ${kinocut.version || ''} ready`
            : kinocut?.detail || 'Kinocut not installed'
        }
      />

      <button
        type="button"
        onClick={onOpenExport}
        className="px-2.5 py-1.5 rounded-lg text-xs font-semibold flex items-center gap-1.5 hover:opacity-90"
        style={{ background: 'var(--accent)', color: '#111' }}
      >
        <Upload size={12} /> Final Export
      </button>
    </div>
  </div>

  {/* Status / error strip */}
  {(errorMsg || statusMsg) && (
    <div
      className="px-3 py-1 text-[11px] border-b flex items-center justify-between gap-2 shrink-0"
      style={{
        background: errorMsg ? 'rgba(244,63,94,0.12)' : 'var(--bg-card)',
        borderColor: 'var(--border-main)',
        color: errorMsg ? '#fda4af' : 'var(--text-muted)',
      }}
    >
      <span className="truncate">{errorMsg || statusMsg}</span>
      <button
        type="button"
        onClick={() => {
          setErrorMsg('');
          setStatusMsg('');
        }}
      >
        <X size={12} />
      </button>
    </div>
  )}
    </>
  );
}
