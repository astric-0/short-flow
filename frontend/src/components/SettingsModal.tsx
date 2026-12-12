import React, { useEffect, useState } from 'react';
import {
  CheckCircle2,
  FolderOpen,
  RefreshCw,
  Save,
  Sparkles,
  X,
} from 'lucide-react';
import type { AgentStatus, Settings, SkillStatus, ThemeMode } from '../types';

interface SettingsModalProps {
  open: boolean;
  settings: Settings;
  cacheBytes: number;
  agents: AgentStatus[];
  skill: SkillStatus;
  initialProfileText: string;
  onClose: () => void;
  onSaveSettings: (next: Settings) => Promise<void>;
  onPickCacheDir: () => Promise<void>;
  onOpenCacheDir: () => Promise<void>;
  onReloadAgents: () => Promise<void>;
  onOpenAgentsFile: () => Promise<void>;
  onOpenLogsDir: () => Promise<void>;
  onInstallSkill: () => Promise<void>;
  onSaveProfile: (content: string) => Promise<void>;
  onOpenBrandBrain: () => void;
}

export function SettingsModal({
  open,
  settings,
  cacheBytes,
  agents,
  skill,
  initialProfileText,
  onClose,
  onSaveSettings,
  onPickCacheDir,
  onOpenCacheDir,
  onReloadAgents,
  onOpenAgentsFile,
  onOpenLogsDir,
  onInstallSkill,
  onSaveProfile,
  onOpenBrandBrain,
}: SettingsModalProps) {
  const [draft, setDraft] = useState<Settings>(settings);
  const [profile, setProfile] = useState<string>(initialProfileText);
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState('');

  useEffect(() => {
    setDraft(settings);
  }, [settings]);

  useEffect(() => {
    setProfile(initialProfileText);
  }, [initialProfileText]);

  if (!open) return null;

  const handleSaveAll = async () => {
    setSaving(true);
    setMsg('');
    try {
      await onSaveSettings(draft);
      await onSaveProfile(profile);
      setMsg('Settings & Channel Profile saved.');
    } catch (err: any) {
      setMsg(err?.message || String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <div
        className="w-full max-w-2xl max-h-[86vh] rounded-2xl border shadow-2xl flex flex-col overflow-hidden"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <span className="text-sm font-semibold">ShortFlow Settings</span>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 overflow-y-auto space-y-5 text-xs">
          {/* Appearance & Updates */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block font-medium mb-1">Theme</label>
              <select
                value={draft.theme}
                onChange={(e) => setDraft({ ...draft, theme: e.target.value as ThemeMode })}
                className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <option value="dark">Slate Dark</option>
                <option value="black">Pure Black (OLED)</option>
                <option value="purple">Purple (Cosmic Pink)</option>
                <option value="light">Warm Light</option>
              </select>
            </div>

            <div>
              <label className="block font-medium mb-1">Max Video Cache (GB)</label>
              <input
                type="number"
                min={1}
                max={200}
                value={draft.maxCacheGb}
                onChange={(e) => setDraft({ ...draft, maxCacheGb: Number(e.target.value) || 10 })}
                className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>
          </div>

          {/* Drive Root & Initial Editor */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block font-medium mb-1">Drive Root Folder Name</label>
              <input
                type="text"
                value={draft.driveRootFolderName}
                onChange={(e) => setDraft({ ...draft, driveRootFolderName: e.target.value })}
                className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>

            <div>
              <label className="block font-medium mb-1">Default Editor Lane</label>
              <input
                type="text"
                value={draft.initialEditor}
                onChange={(e) => setDraft({ ...draft, initialEditor: e.target.value })}
                className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>
          </div>

          {/* Local Cache Directory */}
          <div>
            <div className="flex items-center justify-between mb-1">
              <label className="font-medium">Local Video Cache Folder</label>
              <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Currently used: {(cacheBytes / (1024 * 1024)).toFixed(1)} MB
              </span>
            </div>
            <div className="flex items-center gap-2">
              <input
                type="text"
                readOnly
                value={settings.cacheDir}
                className="flex-1 px-2.5 py-1.5 rounded-lg border outline-none opacity-80"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <button
                type="button"
                onClick={onPickCacheDir}
                className="px-3 py-1.5 rounded-lg border hover:opacity-85 shrink-0"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                Choose...
              </button>
              <button
                type="button"
                onClick={onOpenCacheDir}
                className="px-2.5 py-1.5 rounded-lg border hover:opacity-85 shrink-0"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                title="Open Cache Folder"
              >
                <FolderOpen size={13} />
              </button>
            </div>
          </div>

          {/* Agent Config */}
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <label className="font-medium">Local AI Agent (`agents.json`)</label>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={onReloadAgents}
                  className="flex items-center gap-1 px-2 py-1 rounded border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                >
                  <RefreshCw size={11} /> Refresh
                </button>
                <button
                  type="button"
                  onClick={onOpenAgentsFile}
                  className="flex items-center gap-1 px-2 py-1 rounded border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                >
                  <FolderOpen size={11} /> Edit agents.json
                </button>
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="block text-[11px] font-medium mb-1" style={{ color: 'var(--text-muted)' }}>
                  Active Agent
                </label>
                <select
                  value={draft.activeAgentId}
                  onChange={(e) => setDraft({ ...draft, activeAgentId: e.target.value })}
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  {agents.map((ag) => (
                    <option key={ag.id} value={ag.id}>
                      {ag.name} — {ag.available ? 'Available' : 'Missing on PATH'}
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label className="block text-[11px] font-medium mb-1" style={{ color: 'var(--text-muted)' }}>
                  Reasoning Effort (<code>--effort</code>, speed vs depth)
                </label>
                <select
                  value={draft.agentEffort || ''}
                  onChange={(e) => setDraft({ ...draft, agentEffort: e.target.value })}
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <option value="">Agent Default (Auto)</option>
                  <option value="low">Low (Fastest turns)</option>
                  <option value="medium">Medium (Balanced)</option>
                  <option value="high">High (Deep analysis)</option>
                  <option value="xhigh">X-High (Maximum depth)</option>
                </select>
              </div>
            </div>
          </div>

          {/* Client-Owned Channel Profile + Core Skill Install */}
          <div className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <label className="font-medium">Client Channel Profile (`channel-profile.md`)</label>
                <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  Preserved across all app &amp; Skill updates ({skill.learningsCount} logged learnings)
                </div>
              </div>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => {
                    onClose();
                    onOpenBrandBrain();
                  }}
                  className="flex items-center gap-1 px-2.5 py-1 rounded-lg border hover:opacity-85"
                  style={{ borderColor: 'var(--accent)', background: 'var(--accent-soft)', color: 'var(--accent)' }}
                >
                  Open Brand Brain Builder
                </button>
                <button
                  type="button"
                  onClick={onInstallSkill}
                  className="flex items-center gap-1 px-2.5 py-1 rounded-lg border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                >
                  <Sparkles size={11} style={{ color: 'var(--accent)' }} />
                  {skill.agentSkillInstalled ? 'Refresh Core SKILL.md' : 'Install Core SKILL.md'}
                </button>
              </div>
            </div>

            <textarea
              rows={7}
              value={profile}
              onChange={(e) => setProfile(e.target.value)}
              className="w-full p-2.5 rounded-lg border font-mono text-[11px] outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          <div className="flex items-center justify-between pt-1">
            <label className="flex items-center gap-2 cursor-pointer">
              <input
                type="checkbox"
                checked={draft.autoCheckUpdates}
                onChange={(e) => setDraft({ ...draft, autoCheckUpdates: e.target.checked })}
              />
              <span>Auto-check GitHub Releases for updates</span>
            </label>

            <button
              type="button"
              onClick={onOpenLogsDir}
              className="flex items-center gap-1 px-2.5 py-1 rounded border hover:opacity-85"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              <FolderOpen size={11} /> Logs Folder
            </button>
          </div>
        </div>

        <div
          className="flex items-center justify-between px-4 py-3 border-t text-xs"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <span className="text-[11px] flex items-center gap-1.5" style={{ color: 'var(--text-muted)' }}>
            {msg && (
              <>
                <CheckCircle2 size={13} className="text-emerald-400" />
                <span>{msg}</span>
              </>
            )}
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="px-3 py-1.5 rounded-lg border hover:opacity-85"
              style={{ borderColor: 'var(--border-main)' }}
            >
              Close
            </button>
            <button
              type="button"
              disabled={saving}
              onClick={handleSaveAll}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-white font-medium hover:opacity-90 disabled:opacity-50"
              style={{ background: 'var(--accent)' }}
            >
              <Save size={13} /> Save
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
