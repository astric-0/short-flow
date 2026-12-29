import { useMemo, useState } from 'react';
import {
  ArrowRight,
  Clapperboard,
  Clock,
  FileVideo,
  Film,
  FolderOpen,
  Plus,
  RefreshCw,
  Search,
  Sparkles,
} from 'lucide-react';
import type { EditorDriftStatus, EditorProject } from '../../types';
import { AspectRatioIcon, parseAspectRatio } from './helpers';

export interface EditorProjectHubProps {
  projects: EditorProject[];
  driftStatus: EditorDriftStatus | null;
  loading?: boolean;
  errorMsg?: string;
  onOpenProject: (projectId: string) => void;
  onNewProject: () => void;
  onOpenProjectFolder: () => void;
  onImportDriftFile: () => void;
  onRefresh: () => void;
}

function formatUpdatedAt(iso?: string): string {
  if (!iso) return 'Just now';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const diffMin = Math.floor((Date.now() - d.getTime()) / 60000);
  if (diffMin < 1) return 'Just now';
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr}h ago`;
  const diffDays = Math.floor(diffHr / 24);
  if (diffDays < 7) return `${diffDays}d ago`;
  return d.toLocaleDateString();
}

export function EditorProjectHub({
  projects,
  driftStatus,
  loading = false,
  errorMsg,
  onOpenProject,
  onNewProject,
  onOpenProjectFolder,
  onImportDriftFile,
  onRefresh,
}: EditorProjectHubProps) {
  const [query, setQuery] = useState('');

  const filteredProjects = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return projects;
    return projects.filter(
      (p) =>
        p.title.toLowerCase().includes(q) ||
        (p.brief || '').toLowerCase().includes(q) ||
        (p.vibe || '').toLowerCase().includes(q)
    );
  }, [projects, query]);

  return (
    <div
      className="h-full w-full overflow-y-auto select-text"
      style={{ background: 'var(--bg-app)', color: 'var(--text-main)' }}
    >
      <div className="max-w-5xl mx-auto px-6 py-7 space-y-6">
        {/* Header & Drift Engine Badge */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="space-y-1">
            <div className="flex items-center gap-2">
              <div
                className="w-7 h-7 rounded-lg flex items-center justify-center shrink-0"
                style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
              >
                <Sparkles size={15} />
              </div>
              <h1 className="text-base font-bold tracking-tight">AI Editor Studio</h1>
            </div>
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
              Start a new edit, open an existing ShortFlow workspace, or open a CutWire <code>.drift</code> timeline.
            </p>
          </div>

          <div className="flex items-center gap-2">
            <div
              className="px-2.5 py-1.5 rounded-lg border text-[11px] flex items-center gap-2"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              title={driftStatus?.detail || 'CutWire Drift status'}
            >
              <span
                className={`w-2 h-2 rounded-full shrink-0 ${
                  driftStatus?.installed ? 'bg-emerald-400' : 'bg-amber-400'
                }`}
              />
              {driftStatus?.installed ? (
                <span className="font-medium">
                  Drift {driftStatus.version || ''} ·{' '}
                  <span className="font-mono text-[10px]" style={{ color: 'var(--accent)' }}>
                    {driftStatus.preferredCodec || 'GPU'}
                  </span>
                </span>
              ) : (
                <span style={{ color: 'var(--text-muted)' }}>
                  Drift not detected (set in Settings)
                </span>
              )}
            </div>

            <button
              type="button"
              onClick={onRefresh}
              className="p-2 rounded-lg border hover:opacity-85 cursor-pointer"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              title="Refresh project list"
            >
              <RefreshCw size={13} className={loading ? 'animate-spin' : ''} />
            </button>
          </div>
        </div>

        {errorMsg && (
          <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {errorMsg}
          </div>
        )}

        {/* Primary Action Tiles */}
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <button
            type="button"
            onClick={onNewProject}
            className="group rounded-xl border p-4 text-left transition-all hover:opacity-95 cursor-pointer flex flex-col justify-between gap-3"
            style={{
              background: 'var(--accent-soft)',
              borderColor: 'var(--accent)',
            }}
          >
            <div className="flex items-center justify-between">
              <div
                className="w-8 h-8 rounded-lg flex items-center justify-center"
                style={{ background: 'var(--accent)', color: '#111' }}
              >
                <Plus size={16} />
              </div>
              <ArrowRight
                size={14}
                className="opacity-60 group-hover:translate-x-0.5 transition-transform"
                style={{ color: 'var(--accent)' }}
              />
            </div>
            <div>
              <div className="text-xs font-semibold" style={{ color: 'var(--text-main)' }}>
                New Project
              </div>
              <div className="text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                Set aspect ratio, vibe, Edit Scope &amp; add clips
              </div>
            </div>
          </button>

          <button
            type="button"
            onClick={onOpenProjectFolder}
            className="group rounded-xl border p-4 text-left transition-all hover:opacity-95 cursor-pointer flex flex-col justify-between gap-3"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center justify-between">
              <div
                className="w-8 h-8 rounded-lg flex items-center justify-center border"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <FolderOpen size={15} style={{ color: 'var(--accent)' }} />
              </div>
              <ArrowRight
                size={14}
                className="opacity-40 group-hover:translate-x-0.5 transition-transform"
              />
            </div>
            <div>
              <div className="text-xs font-semibold">Open Project Folder</div>
              <div className="text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                Browse for an existing folder with <code>project.json</code>
              </div>
            </div>
          </button>

          <button
            type="button"
            onClick={onImportDriftFile}
            className="group rounded-xl border p-4 text-left transition-all hover:opacity-95 cursor-pointer flex flex-col justify-between gap-3"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center justify-between">
              <div
                className="w-8 h-8 rounded-lg flex items-center justify-center border"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <FileVideo size={15} style={{ color: 'var(--accent)' }} />
              </div>
              <ArrowRight
                size={14}
                className="opacity-40 group-hover:translate-x-0.5 transition-transform"
              />
            </div>
            <div>
              <div className="text-xs font-semibold">Open .drift Project</div>
              <div className="text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                Load an existing CutWire <code>.drift</code> file directly
              </div>
            </div>
          </button>
        </div>

        {/* Recent Projects Grid */}
        <div className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Clock size={13} style={{ color: 'var(--text-muted)' }} />
              <h2 className="text-xs font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                Recent Projects ({projects.length})
              </h2>
            </div>

            {projects.length > 3 && (
              <div className="relative w-56">
                <Search
                  size={12}
                  className="absolute left-2.5 top-1/2 -translate-y-1/2 opacity-50"
                />
                <input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Filter projects..."
                  className="w-full pl-7 pr-2.5 py-1 rounded-lg border text-[11px] outline-none"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                />
              </div>
            )}
          </div>

          {filteredProjects.length === 0 ? (
            <div
              className="rounded-xl border p-8 text-center space-y-2"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <Clapperboard size={26} className="mx-auto opacity-45" />
              <div className="text-xs font-medium">
                {projects.length === 0
                  ? 'No AI Editor projects yet'
                  : 'No projects match your filter'}
              </div>
              <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                {projects.length === 0
                  ? 'Create a New Project above or import an existing folder / .drift file.'
                  : 'Clear the search box to see all recent projects.'}
              </div>
            </div>
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
              {filteredProjects.map((p) => {
                const ratio = parseAspectRatio(p.format);
                const clipCount = (p.scenes ?? []).reduce(
                  (acc, sc) => acc + (sc.clips?.length ?? 0),
                  0
                );
                const ver = p.activeVersion > 0 ? p.activeVersion : 1;
                return (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() => onOpenProject(p.id)}
                    className="group rounded-xl border p-3.5 text-left transition-all hover:opacity-95 cursor-pointer flex flex-col justify-between gap-2.5"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <div className="space-y-1.5 min-w-0">
                      <div className="flex items-center justify-between gap-2">
                        <span
                          className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[10px] font-mono shrink-0"
                          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                        >
                          <AspectRatioIcon w={ratio.w} h={ratio.h} size={10} />
                          {ratio.label}
                        </span>
                        <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                          {formatUpdatedAt(p.updatedAt)}
                        </span>
                      </div>

                      <div className="text-xs font-semibold truncate group-hover:underline">
                        {p.title}
                      </div>

                      <div
                        className="text-[11px] line-clamp-2 min-h-[2rem]"
                        style={{ color: 'var(--text-muted)' }}
                      >
                        {p.brief || 'No brief set — open project to plan edits with AI Director.'}
                      </div>
                    </div>

                    <div
                      className="pt-2 border-t flex items-center justify-between gap-2 text-[10px]"
                      style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                    >
                      <div className="flex items-center gap-1.5 min-w-0">
                        <span className="inline-flex items-center gap-0.5">
                          <Film size={10} /> {clipCount} clip{clipCount === 1 ? '' : 's'}
                        </span>
                        <span>·</span>
                        <span className="font-mono">v{ver}</span>
                        {p.vibe && (
                          <>
                            <span>·</span>
                            <span className="truncate">{p.vibe}</span>
                          </>
                        )}
                      </div>
                      <ArrowRight
                        size={11}
                        className="opacity-45 group-hover:opacity-100 group-hover:translate-x-0.5 transition-all shrink-0"
                        style={{ color: 'var(--accent)' }}
                      />
                    </div>
                  </button>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
