import React from 'react';
import {
  Archive,
  Bot,
  Boxes,
  CheckCircle2,
  Clapperboard,
  Film,
  Layers,
  PanelLeftClose,
  PanelLeftOpen,
  Scissors,
  SlidersHorizontal,
  Sparkles,
  StickyNote,
  Video,
  Wand2,
  Wrench,
} from 'lucide-react';
import type {
  AgentStatus,
  AssetsScanState,
  NavSection,
  NotesScanState,
  OAuthStatus,
  OBSScanState,
  PipelineSnapshot,
  SkillsScanState,
  SkillStatus,
} from '../types';

interface SidebarProps {
  collapsed: boolean;
  onToggleCollapse: () => void;
  activeSection: NavSection;
  onSelectSection: (s: NavSection) => void;
  onOpenSettings: () => void;
  oauth: OAuthStatus;
  skill: SkillStatus;
  activeAgent?: AgentStatus;
  pipeline: PipelineSnapshot;
  obs?: OBSScanState;
  assets?: AssetsScanState;
  notes?: NotesScanState;
  skillsSync?: SkillsScanState;
}

interface SidebarNavItem {
  id: NavSection;
  label: string;
  badge?: string | number;
  hasAlert?: boolean;
  icon: React.ReactNode;
}

export function Sidebar({
  collapsed,
  onToggleCollapse,
  activeSection,
  onSelectSection,
  onOpenSettings,
  oauth,
  skill,
  activeAgent,
  pipeline,
  obs,
  assets,
  notes,
  skillsSync,
}: SidebarProps) {
  const obsPending = obs?.outOfSyncCount ?? 0;
  const assetsPending = assets?.outOfSyncCount ?? 0;
  const notesPending = notes?.outOfSyncCount ?? 0;
  const skillsPending = (skillsSync?.outOfSyncCount ?? 0) + (skillsSync?.customDepsOutOfSync ?? 0);
  const draftsCount = (pipeline?.drafts?.length ?? 0) + (pipeline?.looseDrafts?.length ?? 0);
  const toBeUploadedCount = pipeline?.toBeUploaded?.length ?? 0;
  const uploadedCount = pipeline?.uploaded?.length ?? 0;

  const syncItems: SidebarNavItem[] = [
    {
      id: 'obs',
      label: 'OBS Clips',
      badge: obsPending,
      hasAlert: obsPending > 0,
      icon: <Video size={16} />,
    },
    {
      id: 'assets',
      label: 'Assets',
      badge: assetsPending,
      hasAlert: assetsPending > 0,
      icon: <Layers size={16} />,
    },
    {
      id: 'notes',
      label: 'Notes',
      badge: notesPending,
      hasAlert: notesPending > 0,
      icon: <StickyNote size={16} />,
    },
    {
      id: 'skills',
      label: 'Skills',
      badge: skillsPending,
      hasAlert: skillsPending > 0,
      icon: <Boxes size={16} />,
    },
  ];

  const pipelineItems: SidebarNavItem[] = [
    {
      id: 'drafts',
      label: 'Drafts',
      badge: draftsCount,
      hasAlert: (pipeline?.looseDrafts?.length ?? 0) > 0,
      icon: <Film size={16} />,
    },
    {
      id: 'to_be_uploaded',
      label: 'To Be Uploaded',
      badge: toBeUploadedCount,
      icon: <Sparkles size={16} />,
    },
    {
      id: 'uploaded',
      label: 'Uploaded',
      badge: uploadedCount,
      icon: <Archive size={16} />,
    },
  ];

  const studioItems: SidebarNavItem[] = [
    {
      id: 'studio',
      label: 'AI Studio',
      badge: 'Live',
      icon: <Bot size={16} />,
    },
    {
      id: 'clips',
      label: 'Clips Studio',
      icon: <Clapperboard size={16} />,
    },
    {
      id: 'editor',
      label: 'AI Editor',
      badge: 'v1',
      icon: <Scissors size={16} />,
    },
    {
      id: 'skill_studio',
      label: 'Skill Studio',
      icon: <Wand2 size={16} />,
    },
  ];

  const setupItem: SidebarNavItem = {
    id: 'setup',
    label: 'Setup & Drive',
    badge: oauth.needsReconnect
      ? 'Expired'
      : oauth.hasToken
        ? 'Ready'
        : oauth.hasClientSecret
          ? 'Auth'
          : 'Setup',
    hasAlert: !oauth.hasToken || Boolean(oauth.needsReconnect),
    icon: <Wrench size={16} />,
  };

  const driveConnected = Boolean(oauth.hasClientSecret && oauth.hasToken && !oauth.needsReconnect);

  const renderNavButton = (item: SidebarNavItem) => {
    const active = activeSection === item.id;
    const numericCount = typeof item.badge === 'number' ? item.badge : 0;
    return (
      <button
        key={item.id}
        type="button"
        onClick={() => onSelectSection(item.id)}
        title={
          collapsed
            ? `${item.label}${item.badge !== undefined ? ` (${item.badge})` : ''}`
            : `Switch to ${item.label}`
        }
        className={`relative w-full flex items-center ${
          collapsed ? 'justify-center h-9 px-0' : 'justify-between gap-2 px-2.5 py-2'
        } rounded-lg text-xs transition-colors border text-left`}
        style={{
          background: active ? 'var(--bg-card)' : 'transparent',
          borderColor: active ? 'var(--border-main)' : 'transparent',
        }}
      >
        <span
          className={`flex items-center font-medium min-w-0 ${
            collapsed ? 'justify-center' : 'gap-2'
          }`}
        >
          <span
            className="shrink-0 flex items-center justify-center"
            style={{ color: active ? 'var(--accent)' : 'var(--text-muted)' }}
          >
            {item.icon}
          </span>
          {!collapsed && <span className="truncate">{item.label}</span>}
        </span>

        {!collapsed && item.badge !== undefined && (
          <span
            className={`text-[10px] px-1.5 py-0.5 rounded shrink-0 ${
              item.hasAlert ? 'font-semibold' : ''
            }`}
            style={{
              background: item.hasAlert ? 'var(--accent-soft)' : 'var(--bg-muted)',
              color: item.hasAlert ? 'var(--accent)' : 'var(--text-muted)',
            }}
          >
            {item.badge}
          </span>
        )}

        {collapsed && (numericCount > 0 || item.hasAlert) && (
          <span
            className="absolute top-1.5 right-1.5 w-2 h-2 rounded-full"
            style={{
              background: item.hasAlert ? 'var(--accent)' : '#34d399',
            }}
          />
        )}
      </button>
    );
  };

  return (
    <aside
      className={`${
        collapsed ? 'w-16 px-2 py-2.5' : 'w-60 p-3'
      } border-r flex flex-col justify-between shrink-0 transition-all duration-150`}
      style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
    >
      {/* Top: Grouped Vertical Pill Navigation */}
      <div className="space-y-2.5">
        <div
          className={`flex items-center ${
            collapsed ? 'justify-center' : 'justify-between px-1.5'
          }`}
        >
          {!collapsed && (
            <span
              className="text-[10px] font-semibold uppercase tracking-wider"
              style={{ color: 'var(--text-muted)' }}
            >
              Sync &amp; Backups
            </span>
          )}
          <button
            type="button"
            onClick={onToggleCollapse}
            className="p-1.5 rounded-lg border hover:opacity-80 transition-opacity"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            title={collapsed ? 'Expand sidebar' : 'Minimize sidebar to icons'}
          >
            {collapsed ? <PanelLeftOpen size={14} /> : <PanelLeftClose size={14} />}
          </button>
        </div>

        <div
          className="rounded-xl border p-1 space-y-0.5"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          title={collapsed ? 'Sync & Backups (OBS Clips, Assets, Skills)' : undefined}
        >
          {syncItems.map(renderNavButton)}
        </div>

        <div className="space-y-1">
          {!collapsed && (
            <div
              className="px-1.5 text-[10px] font-semibold uppercase tracking-wider"
              style={{ color: 'var(--text-muted)' }}
            >
              Shorts Pipeline
            </div>
          )}
          <div
            className="rounded-xl border p-1 space-y-0.5"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            title={collapsed ? 'Shorts Pipeline (Drafts, To Be Uploaded, Uploaded)' : undefined}
          >
            {pipelineItems.map(renderNavButton)}
          </div>
        </div>

        <div className="space-y-1">
          {!collapsed && (
            <div
              className="px-1.5 text-[10px] font-semibold uppercase tracking-wider"
              style={{ color: 'var(--text-muted)' }}
            >
              Interactive Agent
            </div>
          )}
          <div
            className="rounded-xl border p-1 space-y-0.5"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            title={collapsed ? 'AI Studio & Skill Studio' : undefined}
          >
            {studioItems.map(renderNavButton)}
          </div>
        </div>
      </div>

      {/* Bottom Left: Setup & Drive, Settings, and Readiness Status */}
      <div className="space-y-2 pt-2 border-t" style={{ borderColor: 'var(--border-main)' }}>
        <div className="space-y-1">
          {renderNavButton(setupItem)}

          <button
            type="button"
            onClick={onOpenSettings}
            title={collapsed ? 'Settings' : undefined}
            className={`w-full flex items-center ${
              collapsed ? 'justify-center h-9 px-0' : 'gap-2 px-2.5 py-2'
            } rounded-lg text-xs transition-colors border text-left hover:opacity-85`}
            style={{
              background: 'transparent',
              borderColor: 'transparent',
            }}
          >
            <span style={{ color: 'var(--text-muted)' }}>
              <SlidersHorizontal size={16} />
            </span>
            {!collapsed && <span className="font-medium truncate">Settings</span>}
          </button>
        </div>

        {collapsed ? (
          <div
            className="flex flex-col items-center gap-2 py-2.5 rounded-xl border"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            title={`Drive: ${driveConnected ? 'Connected' : 'Pending'} | Agent: ${
              activeAgent?.available ? 'Ready' : 'Missing'
            } | Skill: ${skill.agentSkillInstalled ? 'Installed' : 'Pending'}`}
          >
            <span
              className={`w-2.5 h-2.5 rounded-full ${
                driveConnected
                  ? 'bg-emerald-400'
                  : oauth.hasClientSecret
                    ? 'bg-amber-400'
                    : 'bg-zinc-500'
              }`}
            />
            <span
              className={`w-2.5 h-2.5 rounded-full ${
                activeAgent?.available ? 'bg-emerald-400' : 'bg-amber-400'
              }`}
            />
            <span
              className={`w-2.5 h-2.5 rounded-full ${
                skill.agentSkillInstalled ? 'bg-emerald-400' : 'bg-amber-400'
              }`}
            />
          </div>
        ) : (
          <div
            className="rounded-xl border p-3 text-[11px] space-y-2"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="font-semibold flex items-center justify-between">
              <span>Status</span>
              <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                Studio
              </span>
            </div>

            <div className="flex items-center justify-between">
              <span style={{ color: 'var(--text-muted)' }}>Google Drive</span>
              <span
                className={
                  driveConnected
                    ? 'text-emerald-400 font-medium'
                    : oauth.needsReconnect || oauth.hasClientSecret
                      ? 'text-amber-400 font-medium'
                      : 'text-zinc-400'
                }
              >
                {driveConnected
                  ? 'Connected'
                  : oauth.needsReconnect
                    ? 'Expired'
                    : oauth.hasClientSecret
                      ? 'Sign in needed'
                      : 'No secret'}
              </span>
            </div>

            <div className="flex items-center justify-between">
              <span style={{ color: 'var(--text-muted)' }}>Agent ({activeAgent?.id || 'agy'})</span>
              <span className={activeAgent?.available ? 'text-emerald-400 font-medium' : 'text-amber-400'}>
                {activeAgent?.available ? 'On PATH' : 'Not found'}
              </span>
            </div>

            <div className="flex items-center justify-between">
              <span style={{ color: 'var(--text-muted)' }}>Core Skill</span>
              <span
                className={
                  skill.agentSkillInstalled
                    ? 'text-emerald-400 font-medium flex items-center gap-1'
                    : 'text-amber-400'
                }
              >
                {skill.agentSkillInstalled ? (
                  <>
                    <CheckCircle2 size={11} /> Installed
                  </>
                ) : (
                  'Pending'
                )}
              </span>
            </div>
          </div>
        )}
      </div>
    </aside>
  );
}
