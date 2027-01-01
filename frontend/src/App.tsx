import { useCallback, useEffect, useState } from 'react';
import { api, onWailsEvent } from './api';
import { AssetsSyncView } from './components/AssetsSyncView';
import { ClipsStudioView } from './components/ClipsStudioView';
import { DraftsView } from './components/DraftsView';
import { EditorView } from './components/EditorView';
import { NotesView } from './components/NotesView';
import { OBSSyncView } from './components/OBSSyncView';
import { OnboardingView } from './components/OnboardingView';
import { SettingsModal } from './components/SettingsModal';
import { Sidebar } from './components/Sidebar';
import { SkillsSyncView } from './components/SkillsSyncView';
import { SkillStudioView } from './components/SkillStudioView';
import { StagePreviewView } from './components/StagePreviewView';
import { StudioView } from './components/StudioView';
import { StudioPhotopeaHost, type PhotopeaSlotRect } from './components/StudioPhotopeaHost';
import { TitleBar } from './components/TitleBar';
import { ToBeUploadedView } from './components/ToBeUploadedView';
import { UpdateModal } from './components/UpdateModal';
import { UploadModal } from './components/UploadModal';
import type {
  AgentActivityEvent,
  AssetsScanState,
  BootstrapState,
  BrandBrainState,
  BrandProfile,
  ClipsScanState,
  FeedbackNote,
  LocalFileInfo,
  MetaData,
  NavSection,
  NoteCard,
  NotesScanState,
  OAuthStatus,
  OBSConflictResolution,
  OBSFolderPin,
  OBSScanState,
  OBSTrashTarget,
  PhotopeaActivityEntry,
  PhotopeaBridgeState,
  PipelineSnapshot,
  Settings,
  SkillsScanState,
  SkillStatus,
  SkillStudioState,
  StudioPhotopeaStatus,
  StudioSession,
  StudioWorkflowPreset,
  TaskItem,
  ThemeMode,
  UpdateInfo,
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
  const [editorMounted, setEditorMounted] = useState(false);
  useEffect(() => {
    if (section === 'editor') setEditorMounted(true);
  }, [section]);
  const [selectedShortId, setSelectedShortId] = useState('');
  const [activeStudioSessionId, setActiveStudioSessionId] = useState('');
  const [ppMounted, setPpMounted] = useState(false);
  const [ppStatus, setPpStatus] = useState<StudioPhotopeaStatus | null>(null);
  const [ppBridgeState, setPpBridgeState] = useState<PhotopeaBridgeState>('unloaded');
  const [ppReady, setPpReady] = useState(false);
  const [ppActivity, setPpActivity] = useState<PhotopeaActivityEntry[]>([]);
  const [ppSlotRect, setPpSlotRect] = useState<PhotopeaSlotRect | null>(null);
  const [ppVisible, setPpVisible] = useState(false);
  const [ppReconnectSeq, setPpReconnectSeq] = useState(0);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [uploadInitFiles, setUploadInitFiles] = useState<LocalFileInfo[] | undefined>(undefined);
  const [uploadInitTarget, setUploadInitTarget] = useState<'dump' | 'to_be_uploaded' | undefined>(undefined);
  const [updateOpen, setUpdateOpen] = useState(false);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [applyingUpdate, setApplyingUpdate] = useState(false);
  const [updateError, setUpdateError] = useState('');
  const [activityByShort, setActivityByShort] = useState<Record<string, AgentActivityEvent[]>>({});
  const [loadError, setLoadError] = useState('');
  const [syncing, setSyncing] = useState(false);
  const [connectingDrive, setConnectingDrive] = useState(false);
  const [obsScanning, setObsScanning] = useState(false);
  const [assetsScanning, setAssetsScanning] = useState(false);
  const [notesScanning, setNotesScanning] = useState(false);
  const [skillsScanning, setSkillsScanning] = useState(false);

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
    const unsubOBS = onWailsEvent<OBSScanState>('shortflow:obs', (obs) => {
      setBoot((prev) =>
        prev
          ? {
              ...prev,
              obs,
              settings: {
                ...prev.settings,
                obsLocalDir: obs.localDir,
                obsDriveFolderId: obs.driveFolderId,
                obsDriveFolderName: obs.driveFolderName,
                obsOrganizeLocal: obs.organizeLocal,
              },
            }
          : prev
      );
    });
    const unsubAssets = onWailsEvent<AssetsScanState>('shortflow:assets', (assets) => {
      setBoot((prev) =>
        prev
          ? {
              ...prev,
              assets,
              settings: {
                ...prev.settings,
                assetsLocalDir: assets.localDir,
                assetsDriveFolderId: assets.driveFolderId,
                assetsDriveFolderName: assets.driveFolderName,
              },
            }
          : prev
      );
    });
    const unsubNotes = onWailsEvent<NotesScanState>('shortflow:notes', (notes) => {
      setBoot((prev) =>
        prev
          ? {
              ...prev,
              notes,
              settings: {
                ...prev.settings,
                notesLocalDir: notes.localDir,
                notesDriveFolderId: notes.driveFolderId,
                notesDriveFolderName: notes.driveFolderName,
              },
            }
          : prev
      );
    });
    const unsubClips = onWailsEvent<ClipsScanState>('shortflow:clips', (clips) => {
      setBoot((prev) =>
        prev
          ? {
              ...prev,
              clips,
              settings: {
                ...prev.settings,
                clipsLocalDir: clips.localDir,
                clipsDriveFolderId: clips.driveFolderId,
                clipsDriveFolderName: clips.driveFolderName,
              },
            }
          : prev
      );
    });
    const unsubSkills = onWailsEvent<SkillsScanState>('shortflow:skills', (skillsSync) => {
      if (!skillsSync?.config) return;
      setBoot((prev) =>
        prev
          ? {
              ...prev,
              skillsSync,
              settings: {
                ...prev.settings,
                skillsDriveFolderId: skillsSync.config.driveFolderId,
                skillsDriveFolderName: skillsSync.config.driveFolderName,
                skillsIncludeEnv: skillsSync.config.includeEnv,
                skillsAutoManifest: skillsSync.config.autoManifest,
                skillsSources: skillsSync.config.sources,
              },
            }
          : prev
      );
    });
    const unsubUpdate = onWailsEvent<UpdateInfo>('shortflow:update', (update) => {
      setBoot((prev) => (prev ? { ...prev, update } : prev));
    });
    const unsubCache = onWailsEvent<number>('shortflow:cache', (cacheBytes) => {
      setBoot((prev) => (prev ? { ...prev, cacheBytes: Number(cacheBytes) || 0 } : prev));
    });
    const unsubOAuth = onWailsEvent<OAuthStatus>('shortflow:oauth', (oauth) => {
      setBoot((prev) => (prev ? { ...prev, oauth } : prev));
    });
    const unsubStudio = onWailsEvent<StudioSession>('shortflow:studio-session', (sess) => {
      if (!sess?.id) return;
      setBoot((prev) => {
        if (!prev) return prev;
        const list = prev.studioSessions ?? [];
        const idx = list.findIndex((s) => s.id === sess.id);
        const next = idx >= 0 ? list.map((s, i) => (i === idx ? sess : s)) : [sess, ...list];
        next.sort((a, b) => (b.updatedAt || '').localeCompare(a.updatedAt || ''));
        return { ...prev, studioSessions: next };
      });
    });
    const unsubSkillStudio = onWailsEvent<SkillStudioState>('shortflow:skillstudio', (skillStudio) => {
      if (!skillStudio) return;
      setBoot((prev) => (prev ? { ...prev, skillStudio } : prev));
    });
    const unsubStudioWorkflows = onWailsEvent<StudioWorkflowPreset[]>(
      'shortflow:studio-workflows',
      (studioWorkflows) => {
        if (!Array.isArray(studioWorkflows)) return;
        setBoot((prev) => (prev ? { ...prev, studioWorkflows } : prev));
      }
    );
    const unsubPhotopeaWake = onWailsEvent<{ wake?: boolean }>(
      'shortflow:studio-photopea-wake',
      () => {
        void api.startStudioPhotopea().then((st) => {
          setPpStatus(st);
          setPpMounted(true);
        });
      }
    );
    return () => {
      if (typeof unsubTasks === 'function') unsubTasks();
      if (typeof unsubPipe === 'function') unsubPipe();
      if (typeof unsubSkill === 'function') unsubSkill();
      if (typeof unsubBrand === 'function') unsubBrand();
      if (typeof unsubActivity === 'function') unsubActivity();
      if (typeof unsubOBS === 'function') unsubOBS();
      if (typeof unsubAssets === 'function') unsubAssets();
      if (typeof unsubNotes === 'function') unsubNotes();
      if (typeof unsubClips === 'function') unsubClips();
      if (typeof unsubSkills === 'function') unsubSkills();
      if (typeof unsubUpdate === 'function') unsubUpdate();
      if (typeof unsubCache === 'function') unsubCache();
      if (typeof unsubOAuth === 'function') unsubOAuth();
      if (typeof unsubStudio === 'function') unsubStudio();
      if (typeof unsubSkillStudio === 'function') unsubSkillStudio();
      if (typeof unsubStudioWorkflows === 'function') unsubStudioWorkflows();
      if (typeof unsubPhotopeaWake === 'function') unsubPhotopeaWake();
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

  const hasBootDrive = Boolean(
    boot?.oauth.hasClientSecret && boot?.oauth.hasToken && !boot?.oauth.needsReconnect
  );
  const hasSkillsDriveScanned = Boolean(boot?.skillsSync?.driveScanned);
  useEffect(() => {
    if (section === 'obs' && hasBootDrive) {
      setObsScanning(true);
      api
        .scanOBSWithDrive()
        .catch(() => {})
        .finally(() => setObsScanning(false));
    }
    if (section === 'assets' && hasBootDrive) {
      setAssetsScanning(true);
      api
        .scanAssetsWithDrive()
        .catch(() => {})
        .finally(() => setAssetsScanning(false));
    }
    if (section === 'skills' && hasBootDrive && !hasSkillsDriveScanned) {
      setSkillsScanning(true);
      api
        .scanSkillsWithDrive()
        .catch(() => {})
        .finally(() => setSkillsScanning(false));
    }
  }, [section, hasBootDrive, hasSkillsDriveScanned]);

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
  const driveConnected = Boolean(
    boot.oauth.hasClientSecret && boot.oauth.hasToken && !boot.oauth.needsReconnect
  );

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
    setConnectingDrive(true);
    try {
      const nextState = await api.connectGoogleDrive();
      setBoot(nextState);
      if (section === 'obs') {
        api.scanOBSWithDrive().catch(() => {});
      } else if (section === 'assets') {
        api.scanAssetsWithDrive().catch(() => {});
      } else if (section === 'notes') {
        api.scanNotesWithDrive().catch(() => {});
      } else if (section === 'skills') {
        api.scanSkillsWithDrive().catch(() => {});
      }
    } finally {
      setConnectingDrive(false);
    }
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

  const handleRunAgent = async (
    shortId: string,
    hintOrFeedback: string,
    effortOverride: string,
    forceFresh: boolean
  ) => {
    setActivityByShort((prev) => ({ ...prev, [shortId]: [] }));
    const pipeline = await api.runAgentPackaging(
      shortId,
      hintOrFeedback,
      null,
      effortOverride,
      forceFresh
    );
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleCopyPrompt = async (shortId: string, hintOrFeedback: string) => {
    const info = await api.prepareAgentPrompt(shortId, hintOrFeedback);
    return info.prompt;
  };

  const handleDetectMeta = async (shortId: string) => {
    const pipeline = await api.detectExternalMeta(shortId);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleSaveMeta = async (shortId: string, meta: MetaData, markReady: boolean) => {
    const pipeline = await api.saveShortMetadata(shortId, meta, markReady, []);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
  };

  const handleReturnToDrafts = async (shortId: string, reason: string) => {
    const pipeline = await api.returnToDrafts(shortId, reason);
    setBoot((prev) => (prev ? { ...prev, pipeline: normalizePipeline(pipeline) } : prev));
    setSection('drafts');
    setSelectedShortId(shortId);
  };

  const handleSaveBrandProfile = async (profile: BrandProfile, rawOverride: string) => {
    const brandBrain = await api.saveBrandProfile(profile, rawOverride);
    setBoot((prev) => (prev ? { ...prev, brandBrain, skill: brandBrain.skill } : prev));
  };

  const handleRunChannelAudit = async (channelHint: string, effortOverride: string) => {
    setActivityByShort((prev) => ({ ...prev, __channel_audit__: [] }));
    const brandBrain = await api.runChannelAudit(channelHint, effortOverride);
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
  };

  const applyOBSScan = (obs: OBSScanState) => {
    setBoot((prev) =>
      prev
        ? {
            ...prev,
            obs,
            settings: {
              ...prev.settings,
              obsLocalDir: obs.localDir,
              obsDriveFolderId: obs.driveFolderId,
              obsDriveFolderName: obs.driveFolderName,
              obsOrganizeLocal: obs.organizeLocal,
            },
          }
        : prev
    );
  };

  const handlePickOBSLocalDir = async () => {
    applyOBSScan(await api.pickOBSLocalDir());
  };

  const handleSaveOBSConfig = async (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string,
    organizeLocal: boolean,
    migratePins: boolean
  ) => {
    applyOBSScan(await api.saveOBSConfig(localDir, driveFolderId, driveFolderName, organizeLocal, migratePins));
  };

  const handleRefreshOBSScan = async () => {
    applyOBSScan(await api.scanOBSWithDrive());
  };

  const applyOBSActionResult = <T extends { state?: OBSScanState }>(res: T): T => {
    if (res?.state) applyOBSScan(res.state);
    return res;
  };

  const handleSyncOBSClips = async (resolutions: Record<string, OBSConflictResolution> | null) =>
    applyOBSActionResult(await api.syncOBSClips(resolutions));

  const handleUploadOBSItem = async (itemKey: string, conflictMode: OBSConflictResolution) =>
    applyOBSActionResult(await api.uploadOBSItem(itemKey, conflictMode));

  const handleUploadOBSFolder = async (sessionDate: string, conflictMode: OBSConflictResolution) =>
    applyOBSActionResult(await api.uploadOBSFolder(sessionDate, conflictMode));

  const handleDownloadOBSItem = async (itemKey: string, confirmOverwrite: boolean) =>
    applyOBSActionResult(await api.downloadOBSItem(itemKey, confirmOverwrite));

  const handleDownloadOBSFolder = async (sessionDate: string, confirmOverwrite: boolean) =>
    applyOBSActionResult(await api.downloadOBSFolder(sessionDate, confirmOverwrite));

  const handleRenameOBSItem = async (itemKey: string, newName: string) =>
    applyOBSActionResult(await api.renameOBSItem(itemKey, newName));

  const handleTrashOBSItem = async (itemKey: string, target: OBSTrashTarget) =>
    applyOBSActionResult(await api.trashOBSItem(itemKey, target));

  const handleSetOBSFolderPin = async (sessionDate: string, pin: OBSFolderPin, confirm: boolean) =>
    applyOBSActionResult(await api.setOBSFolderPin(sessionDate, pin, confirm));

  const handleFreeUpOBSSyncedLocal = async (sessionDate: string, autoPinDriveOnly: boolean) =>
    applyOBSActionResult(await api.freeUpOBSSyncedLocal(sessionDate, autoPinDriveOnly));

  const handleTrashOBSSyncedDrive = async (sessionDate: string, autoPinLocalOnly: boolean) =>
    applyOBSActionResult(await api.trashOBSSyncedDrive(sessionDate, autoPinLocalOnly));

  const applyAssetsScan = (assets: AssetsScanState) => {
    setBoot((prev) =>
      prev
        ? {
            ...prev,
            assets,
            settings: {
              ...prev.settings,
              assetsLocalDir: assets.localDir,
              assetsDriveFolderId: assets.driveFolderId,
              assetsDriveFolderName: assets.driveFolderName,
            },
          }
        : prev
    );
  };

  const applyAssetsActionResult = <T extends { state?: AssetsScanState }>(res: T): T => {
    if (res?.state) applyAssetsScan(res.state);
    return res;
  };

  const applyNotesScan = (notes: NotesScanState) => {
    setBoot((prev) =>
      prev
        ? {
            ...prev,
            notes,
            settings: {
              ...prev.settings,
              notesLocalDir: notes.localDir,
              notesDriveFolderId: notes.driveFolderId,
              notesDriveFolderName: notes.driveFolderName,
            },
          }
        : prev
    );
  };

  const handleRefreshNotesScan = async () => {
    setNotesScanning(true);
    try {
      applyNotesScan(await api.scanNotesWithDrive());
    } finally {
      setNotesScanning(false);
    }
  };

  const handleOpenNoteInStudio = async (note: NoteCard) => {
    const wf = note.section.toLowerCase() === 'streams' ? 'go-live-prep' : 'adhoc';
    const created = await api.createStudioSession(wf, note.title, '');
    setBoot((prev) =>
      prev
        ? {
            ...prev,
            studioSessions: [created, ...(prev.studioSessions ?? []).filter((s) => s.id !== created.id)],
          }
        : prev
    );
    setActiveStudioSessionId(created.id);
    setSection('studio');
  };

  const handlePickAssetsLocalDir = async () => {
    applyAssetsScan(await api.pickAssetsLocalDir());
  };

  const handleSaveAssetsConfig = async (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string,
    migratePins: boolean
  ) => {
    applyAssetsScan(await api.saveAssetsConfig(localDir, driveFolderId, driveFolderName, migratePins));
  };

  const handleRefreshAssetsScan = async () => {
    applyAssetsScan(await api.scanAssetsWithDrive());
  };

  const handleCreateAssetsCategory = async (relPath: string) => {
    applyAssetsScan(await api.createAssetsCategory(relPath));
  };

  const applySkillsScan = (skillsSync: SkillsScanState) => {
    if (!skillsSync?.config) return;
    setBoot((prev) =>
      prev
        ? {
            ...prev,
            skillsSync,
            settings: {
              ...prev.settings,
              skillsDriveFolderId: skillsSync.config.driveFolderId,
              skillsDriveFolderName: skillsSync.config.driveFolderName,
              skillsIncludeEnv: skillsSync.config.includeEnv,
              skillsAutoManifest: skillsSync.config.autoManifest,
              skillsSources: skillsSync.config.sources,
            },
          }
        : prev
    );
  };

  const applySkillsActionResult = <T extends { state?: SkillsScanState }>(res: T): T => {
    if (res?.state) applySkillsScan(res.state);
    return res;
  };

  const handleCheckForUpdates = async () => {
    setUpdateError('');
    setCheckingUpdate(true);
    try {
      const info = await api.checkForUpdates();
      setBoot((prev) => (prev ? { ...prev, update: info } : prev));
      if (info.updateAvailable) {
        setUpdateOpen(true);
      }
    } catch (e: any) {
      setUpdateError(e?.message || String(e));
    } finally {
      setCheckingUpdate(false);
    }
  };

  const handleApplySelfUpdate = async () => {
    setUpdateError('');
    setApplyingUpdate(true);
    try {
      const info = await api.applySelfUpdate();
      setBoot((prev) => (prev ? { ...prev, update: info } : prev));
    } catch (e: any) {
      setUpdateError(e?.message || String(e));
      setApplyingUpdate(false);
    }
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
        update={boot.update}
        tasks={boot.tasks}
        syncing={syncing}
        connectingDrive={connectingDrive}
        onSyncDrive={handleSyncDrive}
        onReconnectDrive={() => {
          handleConnectDrive().catch(() => {});
        }}
        onOpenUpload={() => {
          setUploadInitFiles(undefined);
          setUploadInitTarget(undefined);
          setUploadOpen(true);
        }}
        onCycleTheme={handleCycleTheme}
        onOpenSettings={() => setSettingsOpen(true)}
        onOpenUpdate={() => setUpdateOpen(true)}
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
          onOpenSettings={() => setSettingsOpen(true)}
          oauth={boot.oauth}
          skill={boot.skill}
          activeAgent={activeAgent}
          pipeline={boot.pipeline}
          obs={boot.obs}
          assets={boot.assets}
          notes={boot.notes}
          skillsSync={boot.skillsSync}
        />

        <div className="relative flex-1 min-w-0 min-h-0 flex flex-col">
        {section !== 'editor' && (
        <main className="flex-1 min-w-0 min-h-0 overflow-y-auto">
          <div key={section} className="h-full sf-view-enter">
          {section === 'obs' && (
            <OBSSyncView
              scan={boot.obs}
              pipeline={boot.pipeline}
              driveConnected={driveConnected}
              scanning={obsScanning}
              tasks={boot.tasks}
              onPickLocalDir={handlePickOBSLocalDir}
              onGetMigrationInfo={(oldId) => api.getOBSMigrationInfo(oldId)}
              onSaveConfig={handleSaveOBSConfig}
              onRefreshScan={handleRefreshOBSScan}
              onSyncOpenClips={handleSyncOBSClips}
              onUploadItem={handleUploadOBSItem}
              onUploadFolder={handleUploadOBSFolder}
              onDownloadItem={handleDownloadOBSItem}
              onDownloadFolder={handleDownloadOBSFolder}
              onPushItems={async (keys, res) =>
                applyOBSActionResult(await api.pushOBSItems(keys, res))
              }
              onPullItems={async (confirm, keys) =>
                applyOBSActionResult(await api.pullOBSItems(confirm, keys))
              }
              onTrashItems={async (keys, target) =>
                applyOBSActionResult(await api.trashOBSItems(keys, target))
              }
              onPreparePreview={(key) => api.prepareOBSPreview(key)}
              onRenameItem={handleRenameOBSItem}
              onTrashItem={handleTrashOBSItem}
              onSetFolderPin={handleSetOBSFolderPin}
              onFreeUpSyncedLocal={handleFreeUpOBSSyncedLocal}
              onTrashSyncedDrive={handleTrashOBSSyncedDrive}
              onCancelTask={(id) => api.cancelTask(id)}
              onBrowseFolders={(parentId) => api.browseDriveFolders(parentId)}
              onCreateFolder={(parentId, name) => api.createDriveFolder(parentId, name)}
              onOpenPath={(p) => api.openPath(p)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
              onJumpToSetup={() => setSection('setup')}
            />
          )}

          {section === 'assets' && (
            <AssetsSyncView
              scan={boot.assets}
              driveConnected={driveConnected}
              scanning={assetsScanning}
              tasks={boot.tasks}
              onPickLocalDir={handlePickAssetsLocalDir}
              onGetMigrationInfo={(oldId) => api.getAssetsMigrationInfo(oldId)}
              onSaveConfig={handleSaveAssetsConfig}
              onRefreshScan={handleRefreshAssetsScan}
              onPushLocal={async (keys, res) =>
                applyAssetsActionResult(await api.pushAssetsLocal(keys, res))
              }
              onPullDrive={async (confirm, keys) =>
                applyAssetsActionResult(await api.pullAssetsDrive(confirm, keys))
              }
              onCreateCategory={handleCreateAssetsCategory}
              onMoveToCategory={async (keys, targetDir, conflictMode, syncAfterMove) =>
                applyAssetsActionResult(
                  await api.moveAssetsToCategory(keys, targetDir, conflictMode, syncAfterMove)
                )
              }
              onRenameItem={async (key, newName) =>
                applyAssetsActionResult(await api.renameAssetItem(key, newName))
              }
              onTrashItems={async (keys, target) =>
                applyAssetsActionResult(await api.trashAssetItems(keys, target))
              }
              onSetFolderPin={async (relPath, pin, confirm) =>
                applyAssetsActionResult(await api.setAssetsFolderPin(relPath, pin, confirm))
              }
              onFreeUpSyncedLocal={async (relPath, autoPin) =>
                applyAssetsActionResult(await api.freeUpAssetsSyncedLocal(relPath, autoPin))
              }
              onTrashSyncedDrive={async (relPath, autoPin) =>
                applyAssetsActionResult(await api.trashAssetsSyncedDrive(relPath, autoPin))
              }
              onPreparePreview={(key) => api.prepareAssetPreview(key)}
              onAnalyzeDrafts={(hint) => api.analyzeAssetDrafts(hint)}
              onApplyDraftOrganization={async (items, syncAfterMove) => {
                const res = await api.applyAssetDraftOrganization(items, syncAfterMove);
                if (res?.state) applyAssetsScan(res.state);
                return res;
              }}
              onCancelTask={(id) => api.cancelTask(id)}
              onBrowseFolders={(parentId) => api.browseDriveFolders(parentId)}
              onCreateFolder={(parentId, name) => api.createDriveFolder(parentId, name)}
              onOpenPath={(p) => api.openPath(p)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
              onJumpToSetup={() => setSection('setup')}
            />
          )}

          {section === 'notes' && (
            <NotesView
              scan={
                boot.notes ?? {
                  localDir: boot.settings.notesLocalDir || '',
                  localExists: false,
                  driveConnected: false,
                  scannedAt: '',
                  sections: [],
                  notes: [],
                  totalNotes: 0,
                  usedCount: 0,
                  outOfSyncCount: 0,
                  localOnlyCount: 0,
                  driveOnlyCount: 0,
                  modifiedCount: 0,
                }
              }
              driveConnected={driveConnected}
              scanning={notesScanning}
              onRefreshScan={handleRefreshNotesScan}
              onPickLocalDir={async () => applyNotesScan(await api.pickNotesLocalDir())}
              onSaveConfig={async (localDir, driveId, driveName) =>
                applyNotesScan(await api.saveNotesConfig(localDir, driveId, driveName))
              }
              onConnectDriveFolder={async (name) =>
                applyNotesScan(await api.connectNotesDriveFolder(name))
              }
              onCreateSection={async (name) => applyNotesScan(await api.createNotesSection(name))}
              onSetSectionPin={async (sec, pin) =>
                applyNotesScan(await api.setNotesSectionPin(sec, pin))
              }
              onSetNotePin={async (id, pin, cleanup) => {
                const res = await api.setNotePin(id, pin, cleanup);
                if (res?.state) applyNotesScan(res.state);
                return res;
              }}
              onBrowseFolders={(parentId) => api.browseDriveFolders(parentId)}
              onCreateDriveFolder={(parentId, name) => api.createDriveFolder(parentId, name)}
              onCreateNote={async (req) => {
                const card = await api.createNote(req);
                applyNotesScan(await api.getNotesScanState());
                return card;
              }}
              onSaveNote={async (req) => {
                const card = await api.saveNote(req);
                applyNotesScan(await api.getNotesScanState());
                return card;
              }}
              onSetNoteStatus={async (id, st) => {
                const card = await api.setNoteStatus(id, st);
                applyNotesScan(await api.getNotesScanState());
                return card;
              }}
              onPickAttachImages={async (id) => {
                const card = await api.pickAndAttachNoteImages(id);
                applyNotesScan(await api.getNotesScanState());
                return card;
              }}
              onSavePastedImage={async (id, fn, b64) => {
                const card = await api.saveNotePastedImage(id, fn, b64);
                applyNotesScan(await api.getNotesScanState());
                return card;
              }}
              onRemoveImage={async (id, fn) => {
                const card = await api.removeNoteImage(id, fn);
                applyNotesScan(await api.getNotesScanState());
                return card;
              }}
              onSetCoverImage={async (id, fn) => {
                const card = await api.setNoteCoverImage(id, fn);
                applyNotesScan(await api.getNotesScanState());
                return card;
              }}
              onDeleteNote={async (id, target) => {
                const res = await api.deleteNote(id, target);
                if (res?.state) applyNotesScan(res.state);
                return res;
              }}
              onPushNotes={async (ids) => {
                const res = await api.pushNotes(ids);
                if (res?.state) applyNotesScan(res.state);
                return res;
              }}
              onPullNotes={async (ids, confirm) => {
                const res = await api.pullNotes(ids, confirm);
                if (res?.state) applyNotesScan(res.state);
                return res;
              }}
              onOpenInStudio={handleOpenNoteInStudio}
              onOpenPath={(p) => api.openPath(p)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
              onJumpToSetup={() => setSection('setup')}
            />
          )}

          {section === 'clips' && (
            <ClipsStudioView
              scan={
                boot.clips ?? {
                  localDir: boot.settings.clipsLocalDir || '',
                  driveFolderId: boot.settings.clipsDriveFolderId || '',
                  driveFolderName: boot.settings.clipsDriveFolderName || '',
                  driveConnected,
                  totalProjects: 0,
                  outOfSyncCount: 0,
                  projects: [],
                }
              }
              driveConnected={driveConnected}
              tasks={boot.tasks}
              onRefreshScan={async () => {
                const st = await api.scanClipsWithDrive();
                setBoot((prev) => (prev ? { ...prev, clips: st } : prev));
              }}
              onPickLocalDir={async () => {
                const st = await api.pickClipsLocalDir();
                setBoot((prev) => (prev ? { ...prev, clips: st } : prev));
              }}
              onSaveConfig={async (localDir, driveId, driveName) => {
                const st = await api.saveClipsConfig(localDir, driveId, driveName);
                setBoot((prev) => (prev ? { ...prev, clips: st } : prev));
              }}
              onBrowseFolders={(parentId) => api.browseDriveFolders(parentId)}
              onCreateDriveFolder={(parentId, name) => api.createDriveFolder(parentId, name)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
              onCancelTask={(id) => api.cancelTask(id)}
              onJumpToSetup={() => setSection('setup')}
            />
          )}

          {/* AI Editor is kept mounted outside <div key={section}> below once visited */}

          {section === 'skills' && boot.skillsSync && (
            <SkillsSyncView
              scan={boot.skillsSync}
              driveConnected={driveConnected}
              scanning={skillsScanning}
              tasks={boot.tasks}
              maintainerActivity={activityByShort.__skill_maintainer__ ?? []}
              onSaveConfig={async (driveFolderId, driveFolderName, includeEnv, autoManifest, sources) =>
                applySkillsScan(
                  await api.saveSkillsConfig(
                    driveFolderId,
                    driveFolderName,
                    includeEnv,
                    autoManifest,
                    sources
                  )
                )
              }
              onCreatePrivateDriveFolder={(name) => api.createPrivateSkillsDriveFolder(name)}
              onBrowseFolders={(parentId) => api.browseDriveFolders(parentId)}
              onCreateDriveFolder={(parentId, name) => api.createDriveFolder(parentId, name)}
              onPickLocalPath={(mode, title, defDir) => api.pickLocalPath(mode, title, defDir)}
              onPickSkillSourceDir={async (sourceId, label) =>
                applySkillsScan(await api.pickSkillSourceDir(sourceId, label))
              }
              onRemoveCustomSource={async (sourceId) =>
                applySkillsScan(await api.removeCustomSkillSource(sourceId))
              }
              onRefreshScan={async () => applySkillsScan(await api.scanSkillsWithDrive())}
              onPushSkills={async (keys, res) =>
                applySkillsActionResult(await api.pushSkills(keys, res))
              }
              onPullSkills={async (confirm, keys) =>
                applySkillsActionResult(await api.pullSkills(confirm, keys))
              }
              onSetSkillPin={async (skillKey, pin, confirm) =>
                applySkillsActionResult(await api.setSkillPin(skillKey, pin, confirm))
              }
              onTrashFiles={async (keys, target) =>
                applySkillsActionResult(await api.trashSkillFiles(keys, target))
              }
              onPreparePreview={(skillKey, relPath) =>
                api.prepareSkillPreview(skillKey, relPath)
              }
              onExportSkillPack={(skillKey) => api.exportSkillPack(skillKey)}
              onLinkCustomDep={async (skillKey, name, lp, rt, notes) =>
                applySkillsScan(await api.linkSkillCustomDep(skillKey, name, lp, rt, notes))
              }
              onUnlinkCustomDep={async (skillKey, depId) =>
                applySkillsScan(await api.unlinkSkillCustomDep(skillKey, depId))
              }
              onRelocateCustomDep={async (depId, newPath) =>
                applySkillsScan(await api.relocateSkillCustomDep(depId, newPath))
              }
              onPushCustomDeps={async (depIds) =>
                applySkillsActionResult(await api.pushCustomDeps(depIds))
              }
              onPullCustomDep={async (depId, restoreTarget, confirm) =>
                applySkillsActionResult(await api.pullCustomDep(depId, restoreTarget, confirm))
              }
              onAnalyzeDependencies={async (targetSkillKey) => {
                const res = await api.analyzeSkillDependencies(targetSkillKey);
                if (res?.state) applySkillsScan(res.state);
                return res;
              }}
              onPrepareInstallPlan={(req) => api.prepareSkillInstallPlan(req)}
              onExecuteInstallPlan={async (req) =>
                applySkillsActionResult(await api.executeSkillInstallPlan(req))
              }
              onCancelTask={async (id) => {
                await api.cancelTask(id);
              }}
              onOpenLocalPath={(p) => api.openPath(p)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
              onJumpToSetup={() => setSection('setup')}
            />
          )}

          {section === 'studio' && (
            <StudioView
              workflows={boot.studioWorkflows ?? []}
              sessions={boot.studioSessions ?? []}
              activeSessionId={activeStudioSessionId}
              onSelectSessionId={setActiveStudioSessionId}
              assets={boot.assets}
              activeAgentName={activeAgent?.name || boot.settings.activeAgentId}
              globalPermissions={boot.studioPermissions ?? []}
              onCreateSession={async (wfId, title, prompt) => {
                const created = await api.createStudioSession(wfId, title, prompt);
                setBoot((prev) =>
                  prev
                    ? { ...prev, studioSessions: [created, ...(prev.studioSessions ?? []).filter((s) => s.id !== created.id)] }
                    : prev
                );
                return created;
              }}
              onRenameSession={(sid, newTitle) => api.renameStudioSession(sid, newTitle)}
              onSubmitTurn={(req) => api.runStudioTurn(req)}
              onStopRun={(sid) => api.stopStudioRun(sid)}
              onJumpCheckpoint={(sid, cid) => api.jumpStudioCheckpoint(sid, cid)}
              onRestartPhase={(sid, pid) => api.restartStudioPhase(sid, pid)}
              onRespondPermission={async (sid, rule, decision, retry) => {
                const updated = await api.respondStudioPermission(sid, rule, decision, retry);
                if (decision === 'always') {
                  const perms = await api.listStudioGlobalPermissions();
                  setBoot((prev) => (prev ? { ...prev, studioPermissions: perms ?? [] } : prev));
                }
                return updated;
              }}
              onRevokeGlobalPermission={async (rule) => {
                const perms = await api.revokeStudioGlobalPermission(rule);
                setBoot((prev) => (prev ? { ...prev, studioPermissions: perms ?? [] } : prev));
              }}
              onRefreshMergedAssets={handleRefreshAssetsScan}
              onBrowseLocalFolder={(dir) => api.browseStudioLocalFolder(dir)}
              onPickLocalFolder={(defDir) => api.pickStudioLocalFolder(defDir)}
              onHydrateAsset={(key) => api.hydrateStudioAsset(key)}
              onResolveLocalURL={(lp) => api.resolveStudioLocalFileUrl(lp)}
              onResolveBatchURLs={(paths) => api.resolveStudioAssetThumbnails(paths)}
              onRemoveRightPaneItem={(sid, kind, itemId, del) =>
                api.removeStudioRightPaneItem(sid, kind, itemId, del)
              }
              onToggleRightPaneItemLock={(sid, kind, itemId, locked) =>
                api.toggleStudioRightPaneItemLock(sid, kind, itemId, locked)
              }
              onUpdateBlueprint={(sid, bp, brief) => api.updateStudioBlueprint(sid, bp, brief)}
              onSaveToNotes={async (sid, sec) => {
                await api.saveStudioSessionToNote(sid, sec);
                applyNotesScan(await api.getNotesScanState());
              }}
              onOpenPath={(p) => api.openPath(p)}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
              photopeaStatus={ppStatus}
              photopeaBridgeState={ppBridgeState}
              photopeaReady={ppReady}
              photopeaActivity={ppActivity}
              onEnsurePhotopeaMounted={() => {
                setPpMounted(true);
                void api.startStudioPhotopea().then((st) => setPpStatus(st));
              }}
              onUnloadPhotopea={() => {
                setPpMounted(false);
                setPpVisible(false);
              }}
              onReconnectPhotopea={() => {
                setPpMounted(true);
                void api.startStudioPhotopea().then((st) => {
                  setPpStatus(st);
                  setPpReconnectSeq((n) => n + 1);
                });
              }}
              onPopOutPhotopea={() => {
                void api.startStudioPhotopea().then((st) => {
                  setPpStatus(st);
                  if (st.url) void api.openExternalUrl(st.url);
                });
              }}
              onPhotopeaSlotChange={(vis, rect) => {
                setPpVisible(vis);
                setPpSlotRect(rect);
              }}
            />
          )}

          {section === 'skill_studio' && (
            <SkillStudioView
              state={
                boot.skillStudio ?? {
                  layouts: [],
                  skills: [],
                  totalStudioSessions: boot.studioSessions?.length ?? 0,
                }
              }
              activeAgentName={activeAgent?.name || boot.settings.activeAgentId}
              onRefresh={async () => {
                const [skillStudio, studioWorkflows] = await Promise.all([
                  api.getSkillStudioState(),
                  api.listStudioWorkflows(),
                ]);
                setBoot((prev) =>
                  prev ? { ...prev, skillStudio, studioWorkflows } : prev
                );
              }}
              onSaveSkill={(req) => api.saveSkillStudioSkill(req)}
              onResetBuiltin={(key, syncToAgent) =>
                api.resetSkillStudioBuiltin(key, syncToAgent)
              }
              onDeleteCustom={(slugOrKey) => api.deleteSkillStudioCustom(slugOrKey)}
              onSyncToAgent={(key) => api.syncSkillStudioToAgent(key)}
              onSendMessage={(req) => api.sendSkillStudioMessage(req)}
              onClearThread={(tk) => api.clearSkillStudioThread(tk)}
              onMarkDraftApplied={(tk, mid) => api.markSkillStudioDraftApplied(tk, mid)}
              onTestInStudio={async (workflowId, title) => {
                const created = await api.createStudioSession(workflowId, title, '');
                setBoot((prev) =>
                  prev
                    ? {
                        ...prev,
                        studioSessions: [
                          created,
                          ...(prev.studioSessions ?? []).filter((s) => s.id !== created.id),
                        ],
                      }
                    : prev
                );
                setActiveStudioSessionId(created.id);
                setSection('studio');
              }}
              onOpenSkillDir={() => api.openSkillDir()}
              onOpenExternalUrl={(u) => api.openExternalUrl(u)}
            />
          )}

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
              defaultEffort={boot.settings.agentEffort || ''}
              activityLog={activityByShort[selectedShortId] ?? []}
              selectedShortId={selectedShortId}
              onSelectShortId={setSelectedShortId}
              onSyncDrive={handleSyncDrive}
              onEnsurePlayable={handleEnsurePlayable}
              onRunAgent={handleRunAgent}
              onCopyPrompt={handleCopyPrompt}
              onDetectMeta={handleDetectMeta}
              onCancelTask={(id) => api.cancelTask(id)}
              onSaveMeta={handleSaveMeta}
              onReturnToDrafts={handleReturnToDrafts}
              onMarkUploaded={handleMarkUploaded}
              onRenameShortAndFile={handleRenameShortAndFile}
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
          </div>
        </main>
        )}

        {(editorMounted || section === 'editor') && (
          <div
            aria-hidden={section !== 'editor'}
            className={
              section === 'editor'
                ? 'flex-1 min-w-0 min-h-0 overflow-hidden sf-view-enter'
                : 'invisible pointer-events-none absolute inset-0 overflow-hidden'
            }
          >
            <EditorView
              isActive={section === 'editor'}
              assets={boot.assets}
              clipsScan={boot.clips}
              onRefreshMergedAssets={async () => {
                applyAssetsScan(await api.scanAssetsWithDrive());
              }}
              onBrowseLocalFolder={(dirPath) => api.browseStudioLocalFolder(dirPath)}
              onPickLocalFolder={(defaultDir) => api.pickStudioLocalFolder(defaultDir)}
              onHydrateAsset={(key) => api.hydrateStudioAsset(key)}
              onResolveLocalURL={(p) => api.resolveStudioLocalFileUrl(p)}
              onResolveBatchURLs={(paths) => api.resolveStudioAssetThumbnails(paths)}
              onOpenPath={(p) => api.openPath(p)}
              onOpenExport={(files) => {
                setUploadInitFiles(files);
                setUploadInitTarget('to_be_uploaded');
                setUploadOpen(true);
              }}
            />
          </div>
        )}
        </div>
      </div>

      <UploadModal
        open={uploadOpen}
        pipeline={boot.pipeline}
        defaultEditor={boot.settings.initialEditor}
        initialFiles={uploadInitFiles}
        initialTarget={uploadInitTarget}
        onClose={() => {
          setUploadOpen(false);
          setUploadInitFiles(undefined);
          setUploadInitTarget(undefined);
        }}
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
        version={boot.version}
        update={boot.update}
        checkingUpdate={checkingUpdate}
        settings={boot.settings}
        cacheBytes={boot.cacheBytes}
        agents={boot.agents}
        skill={boot.skill}
        brandBrain={boot.brandBrain}
        tasks={boot.tasks}
        auditActivity={activityByShort.__channel_audit__ ?? []}
        onClose={() => setSettingsOpen(false)}
        onSaveSettings={handleSaveSettings}
        onPickCacheDir={handlePickCacheDir}
        onOpenCacheDir={() => api.openCacheDir()}
        onClearCache={async (scope) => {
          const res = await api.clearCache(scope);
          setBoot((prev) =>
            prev ? { ...prev, cacheBytes: res.remaining?.totalBytes ?? 0 } : prev
          );
          return res;
        }}
        onPickExtraContextDir={handlePickExtraContextDir}
        onRemoveExtraContextDir={handleRemoveExtraContextDir}
        onReloadAgents={handleReloadAgents}
        onOpenAgentsFile={() => api.openAgentsFile()}
        onOpenLogsDir={() => api.openLogsDir()}
        onOpenSkillDir={() => api.openSkillDir()}
        onInstallSkill={handleInstallSkill}
        onSaveBrandProfile={handleSaveBrandProfile}
        onSaveRawMarkdown={handleSaveProfile}
        onRunChannelAudit={handleRunChannelAudit}
        onCancelTask={(id) => api.cancelTask(id)}
        onCheckUpdates={handleCheckForUpdates}
        onOpenUpdateModal={() => {
          setSettingsOpen(false);
          setUpdateOpen(true);
        }}
      />

      <UpdateModal
        open={updateOpen}
        update={boot.update}
        tasks={boot.tasks}
        checking={checkingUpdate}
        applying={applyingUpdate}
        error={updateError}
        onClose={() => setUpdateOpen(false)}
        onCheckNow={handleCheckForUpdates}
        onApplyUpdate={handleApplySelfUpdate}
        onCancelTask={(id) => api.cancelTask(id)}
        onOpenExternalUrl={(u) => api.openExternalUrl(u)}
      />

      <StudioPhotopeaHost
        mounted={ppMounted}
        visible={section === 'studio' && ppVisible}
        wsUrl={ppStatus?.wsUrl || ''}
        slotRect={ppSlotRect}
        reconnectSeq={ppReconnectSeq}
        onStateChange={(st, ready) => {
          setPpBridgeState(st);
          setPpReady(ready);
        }}
        onActivity={(entry) => {
          setPpActivity((prev) => {
            const idx = prev.findIndex((a) => a.id === entry.id);
            if (idx >= 0) {
              return prev.map((a, i) => (i === idx ? entry : a));
            }
            return [...prev, entry].slice(-40);
          });
        }}
      />
    </div>
  );
}
