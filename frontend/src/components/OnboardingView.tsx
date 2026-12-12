import React, { useState } from 'react';
import {
  AlertTriangle,
  Bot,
  CheckCircle2,
  Cloud,
  FileKey2,
  FolderOpen,
  Sparkles,
  Upload,
} from 'lucide-react';
import type { AgentStatus, OAuthStatus, Settings, SkillStatus } from '../types';

interface OnboardingViewProps {
  settings: Settings;
  oauth: OAuthStatus;
  skill: SkillStatus;
  agents: AgentStatus[];
  onImportSecretDialog: () => Promise<void>;
  onImportSecretDrop: (raw: string) => Promise<void>;
  onInstallSkill: () => Promise<void>;
  onOpenSkillDir: () => Promise<void>;
  onOpenSettings: () => void;
}

export function OnboardingView({
  settings,
  oauth,
  skill,
  agents,
  onImportSecretDialog,
  onImportSecretDrop,
  onInstallSkill,
  onOpenSkillDir,
  onOpenSettings,
}: OnboardingViewProps) {
  const [dragging, setDragging] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const activeAgent = agents.find((a) => a.id === settings.activeAgentId) ?? agents[0];

  const handleBrowseSecret = async () => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await onImportSecretDialog();
      setNotice('Desktop client_secret.json validated and saved locally.');
    } catch (err: any) {
      setError(err?.message || String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleDrop = async (e: React.DragEvent) => {
    e.preventDefault();
    setDragging(false);
    setError('');
    setNotice('');
    const file = e.dataTransfer.files?.[0];
    if (!file) return;
    setBusy(true);
    try {
      const text = await file.text();
      await onImportSecretDrop(text);
      setNotice(`Imported ${file.name} locally.`);
    } catch (err: any) {
      setError(err?.message || String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleInstallSkill = async () => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await onInstallSkill();
      setNotice('Core SKILL.md installed without overwriting channel-profile.md.');
    } catch (err: any) {
      setError(err?.message || String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="max-w-4xl mx-auto p-6 space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">ShortFlow Client Onboarding</h1>
        <p className="text-xs mt-1" style={{ color: 'var(--text-muted)' }}>
          One-time local setup: import Google Cloud Desktop OAuth credentials, prepare your Drive pipeline root ({settings.driveRootFolderName}), and install the two-layer packaging Skill.
        </p>
      </div>

      {error && (
        <div className="flex items-start gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          <AlertTriangle size={15} className="shrink-0 mt-0.5" />
          <span>{error}</span>
        </div>
      )}

      {notice && (
        <div className="flex items-start gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">
          <CheckCircle2 size={15} className="shrink-0 mt-0.5" />
          <span>{notice}</span>
        </div>
      )}

      {/* Step 1: Google Cloud client_secret.json */}
      <section
        className="rounded-xl border p-4 space-y-3"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <FileKey2 size={16} style={{ color: 'var(--accent)' }} />
            <h2 className="text-sm font-semibold">1. Import Google Desktop OAuth (`client_secret.json`)</h2>
          </div>
          <span
            className={`text-[11px] px-2 py-0.5 rounded-full font-medium ${
              oauth.hasClientSecret
                ? 'bg-emerald-500/15 text-emerald-400'
                : 'bg-amber-500/15 text-amber-400'
            }`}
          >
            {oauth.hasClientSecret ? `Ready (${oauth.clientIdPreview})` : 'Required'}
          </span>
        </div>

        <div
          className="rounded-lg border p-3 text-[11px] space-y-1"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
        >
          <div className="font-medium" style={{ color: 'var(--text-main)' }}>
            Google Cloud Console checklist (prevents 7-day token expiry):
          </div>
          <div>1. Enable <strong>Google Drive API</strong> in your Google Cloud project.</div>
          <div>
            2. Set OAuth consent screen publishing status to <strong>In production</strong> (personal Gmail) or <strong>Internal</strong> (Google Workspace) — <em>Testing mode expires refresh tokens after 7 days</em>.
          </div>
          <div>3. Create an OAuth Client ID of type <strong>Desktop app</strong> and import the downloaded JSON below (stored locally, never synced to Drive).</div>
        </div>

        <div
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={handleDrop}
          className="rounded-xl border-2 border-dashed p-5 text-center transition-colors"
          style={{
            borderColor: dragging ? 'var(--accent)' : 'var(--border-main)',
            background: dragging ? 'var(--accent-soft)' : 'var(--bg-app)',
          }}
        >
          <Upload size={18} className="mx-auto mb-2" style={{ color: 'var(--text-muted)' }} />
          <div className="text-xs font-medium">
            Drop `client_secret.json` here or browse from disk
          </div>
          <div className="text-[11px] mt-1 mb-3" style={{ color: 'var(--text-muted)' }}>
            Saved to: {oauth.clientSecretPath}
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={handleBrowseSecret}
            className="px-3 py-1.5 rounded-lg text-xs font-medium text-white hover:opacity-90 disabled:opacity-50"
            style={{ background: 'var(--accent)' }}
          >
            {oauth.hasClientSecret ? 'Replace client_secret.json' : 'Browse client_secret.json'}
          </button>
        </div>
      </section>

      {/* Step 2: Drive Connection & Root Layout (SHOW-2) */}
      <section
        className="rounded-xl border p-4 space-y-2.5"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Cloud size={16} style={{ color: 'var(--accent)' }} />
            <h2 className="text-sm font-semibold">2. Connect Google Drive & Initialize Folders</h2>
          </div>
          <span
            className="text-[11px] px-2 py-0.5 rounded-full"
            style={{ background: 'var(--bg-muted)', color: 'var(--text-muted)' }}
          >
            Next slice: SHOW-2
          </span>
        </div>
        <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
          Once Drive OAuth loopback lands in <code>SHOW-2</code>, connecting your account will bootstrap{' '}
          <code>{settings.driveRootFolderName}/</code> with{' '}
          <code>dump/</code>, <code>drafts/{settings.initialEditor}/</code>, <code>ToBeUploaded/</code>, <code>_archive/</code>, and <code>Uploaded/</code>.
        </p>
        <div className="flex items-center gap-2 pt-1">
          <button
            type="button"
            onClick={onOpenSettings}
            className="px-3 py-1.5 rounded-lg border text-xs hover:opacity-85"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            Configure Root Name & Initial Editor ({settings.initialEditor})
          </button>
        </div>
      </section>

      {/* Step 3: Local Agent & Two-Layer Skill */}
      <section
        className="rounded-xl border p-4 space-y-3"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Bot size={16} style={{ color: 'var(--accent)' }} />
            <h2 className="text-sm font-semibold">3. Local Agent & Compounding Skill</h2>
          </div>
          <span
            className={`text-[11px] px-2 py-0.5 rounded-full font-medium ${
              skill.agentSkillInstalled
                ? 'bg-emerald-500/15 text-emerald-400'
                : 'bg-amber-500/15 text-amber-400'
            }`}
          >
            {skill.agentSkillInstalled ? 'Core Skill Installed' : 'Not installed in agent dir'}
          </span>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs">
          <div className="rounded-lg border p-3" style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}>
            <div className="font-medium mb-1">Active Agent: {activeAgent?.name || settings.activeAgentId}</div>
            <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              {activeAgent?.available
                ? `Detected on PATH: ${activeAgent.resolvedCommand}`
                : `Command '${activeAgent?.command || settings.activeAgentId}' not detected on PATH`}
            </div>
          </div>

          <div className="rounded-lg border p-3" style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}>
            <div className="font-medium mb-1">Two-Layer Skill Memory</div>
            <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
              Core <code>SKILL.md</code> updates cleanly; <code>channel-profile.md</code> &amp; <code>learnings.jsonl</code> ({skill.learningsCount} entries) stay preserved.
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={handleInstallSkill}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium text-white hover:opacity-90 disabled:opacity-50"
            style={{ background: 'var(--accent)' }}
          >
            <Sparkles size={13} />
            {skill.agentSkillInstalled ? 'Refresh Core SKILL.md' : 'Install Core SKILL.md for agy'}
          </button>

          <button
            type="button"
            onClick={onOpenSkillDir}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-xs hover:opacity-85"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            <FolderOpen size={13} /> Open Local Skill Folder
          </button>
        </div>
      </section>
    </div>
  );
}
