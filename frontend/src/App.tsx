import React, { useCallback, useEffect, useState } from 'react';
import { api, onWailsEvent } from './api';
import { BrandBrainModal } from './components/BrandBrainModal';
import { DraftsView } from './components/DraftsView';
import { OnboardingView } from './components/OnboardingView';
import { SettingsModal } from './components/SettingsModal';
import { Sidebar } from './components/Sidebar';
import { StagePreviewView } from './components/StagePreviewView';
import { TitleBar } from './components/TitleBar';
import { ToBeUploadedView } from './components/ToBeUploadedView';
import { UploadModal } from './components/UploadModal';
import type {
  AgentActivityEvent,
  AIBrief,
  BootstrapState,
  BrandBrainState,
  BrandProfile,
  FeedbackNote,
  MetaData,
  NavSection,
  PipelineSnapshot,
  Settings,
  SkillStatus,
  StylePreset,
  TaskItem,
  ThemeMode,
} from './types';

const THEME_ORDER: ThemeMode[] = ['dark', 'black', 'purple', 'light'];

function normalizePipeline(p?: Partial<PipelineSnapshot> | null): PipelineSnapshot {
  return {
    layout: p?.layout ?? {
      rootId: '',
      rootName: '',
      dumpId: '',
      draftsId: '',
      editorIds: {},
      toBeUploadedId: '',
      archiveId: '',
      archiveDraftsId: '',
      uploadedId: '',
    },
    drafts: Array.isArray(p?.drafts) ? p.drafts : [],
    toBeUploaded: Array.isArray(p?.toBeUploaded) ? p.toBeUploaded : [],
    uploaded: Array.isArray(p?.uploaded) ? p.uploaded : [],
    looseDrafts: Array.isArray(p?.looseDrafts) ? p.looseDrafts : [],
    lastSyncedAt: p?.lastSyncedAt,
  };
}

export function App() {
  const [boot, setBoot] = useState<BootstrapState | null>(null);
  const [section, setSection] = useState<NavSection>('setup');
  const [selectedShortId, setSelectedShortId] = useState('');
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [brandBrainOpen, setBrandBrainOpen] = useState(false);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [profileText, setProfileText] = useState('');
  const [activityByShort, setActivityByShort] = useState<Record<string, AgentActivityEvent[]>>({});
  const [loadError, setLoadError] = useState('');
  const [syncing, setSyncing] = useState(false);

  const refreshBootstrap = useCallback(async () => {
    try {
      const state = await api.getBootstrapState();
      const normalized: BootstrapState = {
        ...state,
        agents: Array.isArray(state.agents) ? state.agents : [],
        tasks: Array.isArray(state.tasks) ? state.tasks : [],
        pipeline: normalizePipeline(state.pipeline),
      };
      setBoot(normalized);
      const prof = await api.readChannelProfile();
      setProfileText(prof);
      if (normalized.oauth.hasToken && normalized.pipeline.drafts.length > 0) {
        setSection((prev) => (prev === 'setup' ? 'drafts' : prev));
      }
    } catch (err: any) {
      setLoadError(err?.message || String(err));
    }
  }, []);

  useEffect(() => {
    refreshBootstrap();
    const unsubTasks = onWailsEvent<TaskItem[]>('shortflow:tasks', (tasks) => {
      setBoot((prev) => (prev ? { ...prev, tasks: Array.isArray(tasks) ? tasks : [] } : prev));
    });
    const unsubPipe = onWailsEvent<PipelineSnapshot>('shortflow:pipeline', (pipeline) => {
      setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
    });
    const unsubSkill = onWailsEvent<SkillStatus>('shortflow:skill', (skill) => {
      setBoot((prev) => (prev ? { ...prev, skill } : prev));
    });
    const unsubBrand = onWailsEvent<BrandBrainState>('shortflow:brandbrain', (brandBrain) => {
      setProfileText(brandBrain.rawMarkdown || '');
      setBoot((prev) =>
        prev ? { ...prev, brandBrain, skill: brandBrain.skill ?? prev.skill } : prev
      );
    });
    const unsubActivity = onWailsEvent<AgentActivityEvent>('shortflow:agent-activity', (ev) => {
      if (!ev?.shortId) return;
      setActivityByShort((prev) => {
        const list = prev[ev.shortId] ?? [];
        const next = [...list, ev].slice(-40);
        return { ...prev, [ev.shortId]: next };
      });
    });
    return () => {
      if (typeof unsubTasks === 'function') unsubTasks();
      if (typeof unsubPipe === 'function') unsubPipe();
      if (typeof unsubSkill === 'function') unsubSkill();
      if (typeof unsubBrand === 'function') unsubBrand();
      if (typeof unsubActivity === 'function') unsubActivity();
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

  const handleEnsurePlayable = useCallback(
    async (stage: string, shortId: string, version: number) => {
      return api.ensureVideoPlayable(stage, shortId, version);
    },
    []
  );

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
  const driveConnected = boot.oauth.hasClientSecret && boot.oauth.hasToken;

  const handleSaveSettings = async (next: Settings) => {
    const saved = await api.saveSettings(next);
    setBoot((prev) => (prev ? { ...prev, settings: saved } : prev));
  };

  const handleToggleSidebar = async () => {
    const saved = await api.setSidebarCollapsed(!boot.settings.sidebarCollapsed);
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

  const handleConnectDrive = async () => {
    const nextState = await api.connectGoogleDrive();
    setBoot(nextState);
  };

  const handleSelectDriveRoot = async (folderId: string, folderName: string) => {
    const nextState = await api.selectDriveRoot(folderId, folderName);
    setBoot(nextState);
  };

  const handleSyncDrive = async () => {
    setSyncing(true);
    try {
      const pipeline = await api.syncDrive();
      setBoot((prev) => (prev ? { ...prev, pipeline } : prev));
    } finally {
      setSyncing(false);
    }
  };

  const handleWrapLoose = async (looseFileId: string, editor: string, desiredSlug: string) => {
    const pipeline = await api.wrapLooseDraft(looseFileId, editor, desiredSlug);
    setBoot((prev) => (prev ? { ...prev, pipeline } : prev));
  };

  const handleAttachLoose = async (looseFileId: string, targetShortId: string) => {
    const pipeline = await api.attachLooseDraft(looseFileId, targetShortId);
    setBoot((prev) => (prev ? { ...prev, pipeline } : prev));
  };

  const handleRequestChanges = async (
    shortId: string,
    version: number,
    summary: string,
    notes: FeedbackNote[]
  ) => {
    return api.requestChanges(shortId, version, summary, notes);
  };

  const handleApproveDraft = async (shortId: string, winningVersion: number) => {
    const pipeline = await api.approveDraft(shortId, winningVersion);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
    setSection('to_be_uploaded');
    setSelectedShortId(shortId);
  };

  const handleUploadNewShort = async (editor: string, slug: string, localPath: string) => {
    const pipeline = await api.uploadNewShortDraft(editor, slug, localPath);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleUploadNextVersion = async (shortId: string, localPath: string) => {
    const pipeline = await api.uploadNextDraftVersion(shortId, localPath);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handlePickAndUploadNextVersion = async (shortId: string) => {
    const picked = await api.pickLocalFilesForUpload();
    if (!picked || picked.length === 0) return;
    await handleUploadNextVersion(shortId, picked[0].path);
  };

  const handleRenameShortAndFile = async (opts: {
    stageKey: string;
    oldShortId: string;
    displayName: string;
    newSlug: string;
    version?: number;
    newFileName?: string;
  }) => {
    const pickList = (snap: PipelineSnapshot) =>
      opts.stageKey === 'to_be_uploaded'
        ? snap.toBeUploaded
        : opts.stageKey === 'uploaded'
          ? snap.uploaded
          : snap.drafts;

    const prevFolderId = pickList(boot.pipeline).find(
      (s) => s.shortId === opts.oldShortId
    )?.driveFolderId;

    let pipeline = await api.renameShort(
      opts.stageKey,
      opts.oldShortId,
      opts.displayName,
      opts.newSlug
    );
    const list = pickList(pipeline);
    const normalizedSlug = opts.newSlug
      .toLowerCase()
      .trim()
      .replace(/[_\s]+/g, '-')
      .replace(/[^a-z0-9-]+/g, '-')
      .replace(/^-+|-+$/g, '');
    const renamed =
      (prevFolderId ? list.find((s) => s.driveFolderId === prevFolderId) : undefined) ??
      list.find((s) => s.shortId === normalizedSlug) ??
      list.find((s) => s.shortId === opts.oldShortId);
    const activeSlug = renamed?.shortId || opts.oldShortId;
    if (opts.version && opts.newFileName && opts.newFileName.trim() !== '') {
      pipeline = await api.renameVideoFile(
        opts.stageKey,
        activeSlug,
        opts.version,
        opts.newFileName.trim()
      );
    }
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
    setSelectedShortId(activeSlug);
  };

  const handleSplitVideoToShort = async (
    sourceShortId: string,
    version: number,
    newSlug: string
  ) => {
    const pipeline = await api.splitVideoToNewShort(sourceShortId, version, newSlug);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
    if (newSlug.trim()) setSelectedShortId(newSlug.trim());
  };

  const handleSplitBatchFolder = async (sourceShortId: string) => {
    const pipeline = await api.splitBatchFolderByName(sourceShortId);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleConfirmSingleShort = async (shortId: string) => {
    const pipeline = await api.confirmSingleShort(shortId);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleSaveBrief = async (shortId: string, brief: AIBrief) => {
    const pipeline = await api.saveShortBrief(shortId, brief);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleRunAgent = async (
    shortId: string,
    regenNote: string,
    brief: AIBrief,
    effortOverride: string,
    forceFresh: boolean
  ) => {
    setActivityByShort((prev) => ({ ...prev, [shortId]: [] }));
    const pipeline = await api.runAgentPackaging(
      shortId,
      regenNote,
      brief,
      effortOverride,
      forceFresh
    );
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleCopyPrompt = async (shortId: string, regenNote: string) => {
    const info = await api.prepareAgentPrompt(shortId, regenNote);
    return info.prompt;
  };

  const handleDetectMeta = async (shortId: string) => {
    const pipeline = await api.detectExternalMeta(shortId);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleSaveMeta = async (
    shortId: string,
    meta: MetaData,
    markReady: boolean,
    reasonTags: string[]
  ) => {
    const pipeline = await api.saveShortMetadata(shortId, meta, markReady, reasonTags);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleSaveBrandProfile = async (profile: BrandProfile, rawOverride: string) => {
    const brandBrain = await api.saveBrandProfile(profile, rawOverride);
    setProfileText(brandBrain.rawMarkdown || '');
    setBoot((prev) => (prev ? { ...prev, brandBrain, skill: brandBrain.skill } : prev));
  };

  const handleSaveStylePresets = async (presets: StylePreset[]) => {
    const brandBrain = await api.saveStylePresets(presets);
    setBoot((prev) => (prev ? { ...prev, brandBrain, skill: brandBrain.skill } : prev));
  };

  const handlePickExtraContextDir = async () => {
    const saved = await api.pickExtraContextDir();
    setBoot((prev) => (prev ? { ...prev, settings: saved } : prev));
  };

  const handleRemoveExtraContextDir = async (dir: string) => {
    const nextDirs = (boot.settings.extraContextDirs ?? []).filter((d) => d !== dir);
    await handleSaveSettings({ ...boot.settings, extraContextDirs: nextDirs });
  };

  const handleMarkUploaded = async (shortId: string, youtubeUrl: string) => {
    const pipeline = await api.markAsUploaded(shortId, youtubeUrl);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
    setSection('uploaded');
    setSelectedShortId(shortId);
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
        lastSyncedAt={boot.pipeline.lastSyncedAt}
        activeAgent={activeAgent}
        tasks={boot.tasks}
        syncing={syncing}
        onSyncDrive={handleSyncDrive}
        onOpenUpload={() => setUploadOpen(true)}
        onCycleTheme={handleCycleTheme}
        onOpenSettings={() => setSettingsOpen(true)}
        onJumpToSetup={() => setSection('setup')}
        onJumpToTask={(targetSection, shortId) => {
          setSection(targetSection);
          if (shortId) setSelectedShortId(shortId);
        }}
        onCancelTask={(id) => api.cancelTask(id)}
        onMinimize={() => api.minimizeWindow()}
        onToggleMaximize={() => api.toggleMaximizeWindow()}
        onClose={() => api.closeWindow()}
      />

      <div className="flex flex-1 min-h-0">
        <Sidebar
          collapsed={Boolean(boot.settings.sidebarCollapsed)}
          onToggleCollapse={handleToggleSidebar}
          activeSection={section}
          onSelectSection={setSection}
          onOpenBrandBrain={() => setBrandBrainOpen(true)}
          onOpenSettings={() => setSettingsOpen(true)}
          oauth={boot.oauth}
          skill={boot.skill}
          activeAgent={activeAgent}
          pipeline={boot.pipeline}
        />

        <main className="flex-1 min-w-0 min-h-0 overflow-y-auto">
          {section === 'setup' && (
            <OnboardingView
              settings={boot.settings}
              oauth={boot.oauth}
              skill={boot.skill}
              agents={boot.agents}
              pipeline={boot.pipeline}
              onImportSecretDialog={handleImportSecretDialog}
              onImportSecretDrop={handleImportSecretDrop}
              onConnectDrive={handleConnectDrive}
              onListDriveFolders={() => api.listDriveFolders()}
              onSelectDriveRoot={handleSelectDriveRoot}
              onSyncDrive={handleSyncDrive}
              onInstallSkill={handleInstallSkill}
              onOpenSkillDir={() => api.openSkillDir()}
              onOpenExternalUrl={(url) => api.openExternalUrl(url)}
              onOpenSettings={() => setSettingsOpen(true)}
            />
          )}

          {section === 'drafts' && (
            <DraftsView
              pipeline={boot.pipeline}
              driveConnected={driveConnected}
              selectedShortId={selectedShortId}
              onSelectShortId={setSelectedShortId}
              onSyncDrive={handleSyncDrive}
              onWrapLoose={handleWrapLoose}
              onAttachLoose={handleAttachLoose}
              onEnsurePlayable={handleEnsurePlayable}
              onRequestChanges={handleRequestChanges}
              onApproveDraft={handleApproveDraft}
              onUploadNextVersion={handlePickAndUploadNextVersion}
              onRenameShortAndFile={handleRenameShortAndFile}
              onSplitVideoToShort={handleSplitVideoToShort}
              onSplitBatchFolder={handleSplitBatchFolder}
              onConfirmSingleShort={handleConfirmSingleShort}
              onOpenPath={(p) => api.openPath(p)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
              onJumpToSetup={() => setSection('setup')}
            />
          )}

          {section === 'to_be_uploaded' && (
            <ToBeUploadedView
              items={boot.pipeline.toBeUploaded}
              tasks={boot.tasks}
              activeAgent={activeAgent}
              presets={boot.brandBrain?.presets ?? []}
              defaultEffort={boot.settings.agentEffort || ''}
              activityLog={activityByShort[selectedShortId] ?? []}
              selectedShortId={selectedShortId}
              onSelectShortId={setSelectedShortId}
              onSyncDrive={handleSyncDrive}
              onEnsurePlayable={handleEnsurePlayable}
              onSaveBrief={handleSaveBrief}
              onRunAgent={handleRunAgent}
              onCopyPrompt={handleCopyPrompt}
              onDetectMeta={handleDetectMeta}
              onCancelTask={(id) => api.cancelTask(id)}
              onSaveMeta={handleSaveMeta}
              onMarkUploaded={handleMarkUploaded}
              onRenameShortAndFile={handleRenameShortAndFile}
              onOpenBrandBrain={() => setBrandBrainOpen(true)}
              onOpenPath={(p) => api.openPath(p)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
            />
          )}

          {section === 'uploaded' && (
            <StagePreviewView
              stageKey="uploaded"
              title="Uploaded Archive"
              items={boot.pipeline.uploaded}
              selectedShortId={selectedShortId}
              onSelectShortId={setSelectedShortId}
              onEnsurePlayable={handleEnsurePlayable}
              onRenameShortAndFile={handleRenameShortAndFile}
              onOpenPath={(p) => api.openPath(p)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
            />
          )}
        </main>
      </div>

      <UploadModal
        open={uploadOpen}
        pipeline={boot.pipeline}
        defaultEditor={boot.settings.initialEditor}
        onClose={() => setUploadOpen(false)}
        onPickFiles={() => api.pickLocalFilesForUpload()}
        onBrowseFolders={(parentId) => api.browseDriveFolders(parentId)}
        onCreateFolder={(parentId, name) => api.createDriveFolder(parentId, name)}
        onUploadToFolder={(folderId, label, paths, syncAfter) =>
          api.uploadFilesToDrive(folderId, label, paths, syncAfter)
        }
        onUploadNewShort={handleUploadNewShort}
        onUploadNextVersion={handleUploadNextVersion}
      />

      <SettingsModal
        open={settingsOpen}
        settings={boot.settings}
        cacheBytes={boot.cacheBytes}
        agents={boot.agents}
        skill={boot.skill}
        initialProfileText={profileText}
        onClose={() => setSettingsOpen(false)}
        onSaveSettings={handleSaveSettings}
        onPickCacheDir={handlePickCacheDir}
        onOpenCacheDir={() => api.openCacheDir()}
        onReloadAgents={handleReloadAgents}
        onOpenAgentsFile={() => api.openAgentsFile()}
        onOpenLogsDir={() => api.openLogsDir()}
        onInstallSkill={handleInstallSkill}
        onSaveProfile={handleSaveProfile}
        onOpenBrandBrain={() => setBrandBrainOpen(true)}
      />

      {boot.brandBrain && (
        <BrandBrainModal
          open={brandBrainOpen}
          brandBrain={boot.brandBrain}
          extraContextDirs={boot.settings.extraContextDirs ?? []}
          onClose={() => setBrandBrainOpen(false)}
          onSaveProfile={handleSaveBrandProfile}
          onSaveRawMarkdown={handleSaveProfile}
          onSavePresets={handleSaveStylePresets}
          onPickExtraContextDir={handlePickExtraContextDir}
          onRemoveExtraContextDir={handleRemoveExtraContextDir}
          onInstallSkill={handleInstallSkill}
          onOpenSkillDir={() => api.openSkillDir()}
        />
      )}
    </div>
  );
}
