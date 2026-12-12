import React from 'react';
import {
  Archive,
  CheckCircle2,
  Film,
  Sparkles,
  Wrench,
} from 'lucide-react';
import type { AgentStatus, NavSection, OAuthStatus, SkillStatus } from '../types';

interface SidebarProps {
  activeSection: NavSection;
  onSelectSection: (s: NavSection) => void;
  oauth: OAuthStatus;
  skill: SkillStatus;
  activeAgent?: AgentStatus;
}

export function Sidebar({
  activeSection,
  onSelectSection,
  oauth,
  skill,
  activeAgent,
}: SidebarProps) {
  const navItems: { id: NavSection; label: string; hint: string; icon: React.ReactNode }[] = [
    {
      id: 'setup',
      label: 'Setup & Drive',
      hint: oauth.hasClientSecret ? 'OAuth loaded' : 'Action needed',
      icon: <Wrench size={15} />,
    },
    {
      id: 'drafts',
      label: 'Drafts',
      hint: 'SHOW-2 / 3',
      icon: <Film size={15} />,
    },
    {
      id: 'to_be_uploaded',
      label: 'To Be Uploaded',
      hint: 'SHOW-4',
      icon: <Sparkles size={15} />,
    },
    {
      id: 'uploaded',
      label: 'Uploaded',
      hint: 'Archive',
      icon: <Archive size={15} />,
    },
  ];

  return (
    <aside
      className="w-60 border-r flex flex-col justify-between p-3 shrink-0"
      style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
    >
      <div className="space-y-1">
        <div
          className="px-2 pb-1.5 text-[10px] font-semibold uppercase tracking-wider"
          style={{ color: 'var(--text-muted)' }}
        >
          Pipeline Stages
        </div>
        {navItems.map((item) => {
          const active = activeSection === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => onSelectSection(item.id)}
              className="w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg text-xs transition-colors border text-left"
              style={{
                background: active ? 'var(--bg-card)' : 'transparent',
                borderColor: active ? 'var(--border-main)' : 'transparent',
              }}
            >
              <span className="flex items-center gap-2 font-medium">
                <span style={{ color: active ? 'var(--accent)' : 'var(--text-muted)' }}>
                  {item.icon}
                </span>
                {item.label}
              </span>
              <span
                className="text-[10px] px-1.5 py-0.5 rounded"
                style={{ background: 'var(--bg-muted)', color: 'var(--text-muted)' }}
              >
                {item.hint}
              </span>
            </button>
          );
        })}
      </div>

      {/* Bottom local readiness summary */}
      <div
        className="rounded-xl border p-3 text-[11px] space-y-2"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="font-semibold flex items-center justify-between">
          <span>Local Readiness</span>
          <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
            SHOW-1
          </span>
        </div>

        <div className="flex items-center justify-between">
          <span style={{ color: 'var(--text-muted)' }}>OAuth JSON</span>
          <span className={oauth.hasClientSecret ? 'text-emerald-400 font-medium' : 'text-amber-400'}>
            {oauth.hasClientSecret ? 'Imported' : 'Missing'}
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
          <span className={skill.agentSkillInstalled ? 'text-emerald-400 font-medium flex items-center gap-1' : 'text-amber-400'}>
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
    </aside>
  );
}
