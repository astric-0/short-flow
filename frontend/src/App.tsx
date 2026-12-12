import React, { useCallback, useEffect, useState } from 'react';
import { Archive, Film, Sparkles } from 'lucide-react';
import { api, onWailsEvent } from './api';
import { OnboardingView } from './components/OnboardingView';
import { SettingsModal } from './components/SettingsModal';
import { Sidebar } from './components/Sidebar';
import { TitleBar } from './components/TitleBar';
import type { BootstrapState, NavSection, Settings, TaskItem, ThemeMode } from './types';

const THEME_ORDER: ThemeMode[] = ['dark', 'black', 'purple', 'light'];

export function App() {
  const [boot, setBoot] = useState<BootstrapState | null>(null);
  const [section, setSection] = useState<NavSection>('setup');
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [profileText, setProfileText] = useState('');
  const [loadError, setLoadError] = useState('');

  const refreshBootstrap = useCallback(async () => {
    try {
      const state = await api.getBootstrapState();
      setBoot(state);
      const prof = await api.readChannelProfile();
      setProfileText(prof);
    } catch (err: any) {
      setLoadError(err?.message || String(err));
    }
  }, []);

  useEffect(() => {
    refreshBootstrap();
    const unsub = onWailsEvent<TaskItem[]>('shortflow:tasks', (tasks) => {
      setBoot((prev) => (prev ? { ...prev, tasks } : prev));
    });
    return () => {
      if (typeof unsub === 'function') unsub();
    };
  }, [refreshBootstrap]);

  useEffect(() => {
    const theme = boot?.settings.theme || 'dark';
    const root = document.documentElement;
    root.classList.remove('dark', 'black', 'purple', 'light');
    if (theme === 'dark') root.classList.add('dark');
    if (theme === 'black') root.classList.add('black');
    if (theme === 'purple') root.classList.add('purple');
  }, [boot?.settings.theme]);

  if (loadError) {
    return (
      <div className="h-screen flex items-center justify-center p-6 text-xs text-rose-400">
        Failed to initialize ShortFlow backend: {loadError}
      </div>
    );
  }

  if (!boot) {
    return (
      <div className="h-screen flex items-center justify-center text-xs" style={{ color: 'var(--text-muted)' }}>
        Loading ShortFlow...
      </div>
    );
  }

  const activeAgent =
    boot.agents.find((a) => a.id === boot.settings.activeAgentId) ?? boot.agents[0];

  const handleSaveSettings = async (next: Settings) => {
    const saved = await api.saveSettings(next);
    setBoot((prev) => (prev ? { ...prev, settings: saved } : prev));
  };

  const handleCycleTheme = async () => {
    const cur = boot.settings.theme || 'dark';
    const idx = THEME_ORDER.indexOf(cur);
    const nextTheme = THEME_ORDER[(idx + 1) % THEME_ORDER.length];
    await handleSaveSettings({ ...boot.settings, theme: nextTheme });
  };

  const handleImportSecretDialog = async () => {
    const oauth = await api.importClientSecretDialog();
    setBoot((prev) => (prev ? { ...prev, oauth } : prev));
  };

  const handleImportSecretDrop = async (raw: string) => {
    const oauth = await api.importClientSecretJSON(raw);
    setBoot((prev) => (prev ? { ...prev, oauth } : prev));
  };

  const handleInstallSkill = async () => {
    const skill = await api.installCoreSkill();
    setBoot((prev) => (prev ? { ...prev, skill } : prev));
  };

  const handlePickCacheDir = async () => {
    const saved = await api.pickCacheDir();
    setBoot((prev) => (prev ? { ...prev, settings: saved } : prev));
  };

  const handleReloadAgents = async () => {
    const agents = await api.reloadAgents();
    setBoot((prev) => (prev ? { ...prev, agents } : prev));
  };

  const handleSaveProfile = async (content: string) => {
    await api.saveChannelProfile(content);
    setProfileText(content);
  };

  const renderStagePlaceholder = (
    icon: React.ReactNode,
    title: string,
    issue: string,
    summary: string
  ) => (
    <div className="h-full flex items-center justify-center p-8">
      <div
        className="max-w-lg rounded-2xl border p-6 text-center space-y-3"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          className="w-10 h-10 rounded-xl mx-auto flex items-center justify-center"
          style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
        >
          {icon}
        </div>
        <div className="flex items-center justify-center gap-2">
          <h2 className="text-base font-semibold">{title}</h2>
          <span
            className="text-[10px] px-2 py-0.5 rounded-full font-medium"
            style={{ background: 'var(--bg-muted)', color: 'var(--text-muted)' }}
          >
            {issue}
          </span>
        </div>
        <p className="text-xs leading-relaxed" style={{ color: 'var(--text-muted)' }}>
          {summary}
        </p>
      </div>
    </div>
  );

  return (
    <div
      className="flex flex-col h-screen overflow-hidden border"
      style={{ borderColor: 'var(--border-main)' }}
    >
      <TitleBar
        version={boot.version}
        theme={boot.settings.theme}
        oauth={boot.oauth}
        driveRootName={boot.settings.driveRootFolderName}
        activeAgent={activeAgent}
        tasks={boot.tasks}
        onCycleTheme={handleCycleTheme}
        onOpenSettings={() => setSettingsOpen(true)}
        onJumpToSetup={() => setSection('setup')}
        onCancelTask={(id) => api.cancelTask(id)}
        onMinimize={() => api.minimizeWindow()}
        onToggleMaximize={() => api.toggleMaximizeWindow()}
        onClose={() => api.closeWindow()}
      />

      <div className="flex flex-1 min-h-0">
        <Sidebar
          activeSection={section}
          onSelectSection={setSection}
          oauth={boot.oauth}
          skill={boot.skill}
          activeAgent={activeAgent}
        />

        <main className="flex-1 min-w-0 overflow-y-auto">
          {section === 'setup' && (
            <OnboardingView
              settings={boot.settings}
              oauth={boot.oauth}
              skill={boot.skill}
              agents={boot.agents}
              onImportSecretDialog={handleImportSecretDialog}
              onImportSecretDrop={handleImportSecretDrop}
              onInstallSkill={handleInstallSkill}
              onOpenSkillDir={() => api.openSkillDir()}
              onOpenSettings={() => setSettingsOpen(true)}
            />
          )}

          {section === 'drafts' &&
            renderStagePlaceholder(
              <Film size={20} />,
              'Drafts Review Queue',
              'Next: SHOW-2 & SHOW-3',
              'Once Google Drive sync and the 127.0.0.1 HTTP 206 player are wired, editor cuts from drafts/<editor>/<short>/ appear here with on-demand caching, timestamped feedback notes, Copy Feedback Message, and Approve promotion.'
            )}

          {section === 'to_be_uploaded' &&
            renderStagePlaceholder(
              <Sparkles size={20} />,
              'To Be Uploaded & AI Packaging',
              'Next: SHOW-4',
              'Approved cuts land here cleanly renamed (<YYYY-MM-DD>_<slug>.mp4). You will be able to trigger agy/your local agent, review 3 title choices + YT-Analytics rationale, edit inline, and copy metadata straight into YouTube Studio.'
            )}

          {section === 'uploaded' &&
            renderStagePlaceholder(
              <Archive size={20} />,
              'Uploaded Shorts Archive',
              'Next: SHOW-4',
              'Shorts marked as uploaded move to Uploaded/ on Drive, purge local video cache copies to save disk space, and keep your learnings.jsonl history intact.'
            )}
        </main>
      </div>

      <SettingsModal
        open={settingsOpen}
        settings={boot.settings}
        agents={boot.agents}
        skill={boot.skill}
        initialProfileText={profileText}
        onClose={() => setSettingsOpen(false)}
        onSaveSettings={handleSaveSettings}
        onPickCacheDir={handlePickCacheDir}
        onReloadAgents={handleReloadAgents}
        onOpenAgentsFile={() => api.openAgentsFile()}
        onOpenLogsDir={() => api.openLogsDir()}
        onInstallSkill={handleInstallSkill}
        onSaveProfile={handleSaveProfile}
      />
    </div>
  );
}
