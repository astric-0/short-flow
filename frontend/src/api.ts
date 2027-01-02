import type {
  AgentPromptInfo,
  AgentStatus,
  AIBrief,
  AssetPreviewData,
  AssetsActionResult,
  AssetsFreeUpResult,
  AssetsScanState,
  BootstrapState,
  BrandBrainState,
  BrandProfile,
  CacheClearResult,
  ClipCaptionLine,
  ClipDownloadState,
  ClipItem,
  ClipProject,
  ClipsActionResult,
  ClipScoutTurnResult,
  ClipsScanState,
  ClipToolPaths,
  DriveItem,
  EditorBGMConfig,
  EditorBGMHistoryItem,
  EditorBriefTurnResult,
  EditorChatMessage,
  EditorClipItem,
  EditorDirectorState,
  EditorDraftStatus,
  EditorDriftStatus,
  EditorExportDefaults,
  EditorExportOptions,
  EditorExportResult,
  EditorFormatMode,
  EditorFreeArchiveTrack,
  EditorImportableClip,
  EditorLearningEntry,
  EditorLiveContext,
  EditorNote,
  EditorProject,
  EditorStyleProfile,
  WhisperStatus,
  YtDlpAuthConfig,
  FeedbackNote,
  FeedbackResult,
  LocalFileInfo,
  MetaData,
  NoteCard,
  NotesActionResult,
  NotesCreateRequest,
  NotesSaveRequest,
  NotesScanState,
  NoteSectionPin,
  NoteStatus,
  NoteTrashTarget,
  OrganizeApplyItem,
  OrganizeApplyResult,
  OrganizeDraftPlan,
  OAuthStatus,
  OBSActionResult,
  OBSConflictResolution,
  OBSFolderPin,
  OBSFreeUpResult,
  OBSMigrationInfo,
  OBSScanState,
  OBSTrashTarget,
  PipelineSnapshot,
  PlaybackResult,
  SaveSkillStudioRequest,
  SaveSkillStudioResult,
  Settings,
  SkillAnalyzeResult,
  SkillAuthorDraft,
  SkillAuthorRequest,
  SkillExecuteInstallRequest,
  SkillExportResult,
  SkillInstallPlan,
  SkillInstallPlanRequest,
  SkillPreviewData,
  SkillStudioConvoRequest,
  SkillStudioState,
  SkillsActionResult,
  SkillSourceConfig,
  SkillsScanState,
  SkillStatus,
  StudioBlueprintArchetype,
  StudioBlueprintInput,
  StudioCreativeBrief,
  StudioLocalBrowseResult,
  StudioPhotopeaStatus,
  StudioSession,
  StudioSubmitTurnRequest,
  StudioTurnAttachment,
  StudioWorkflowPreset,
  UpdateInfo,
} from './types';

function getApp(): any {
  return (window as any)?.go?.main?.App;
}

export function onWailsEvent<T>(event: string, handler: (payload: T) => void): () => void {
  const rt = (window as any)?.runtime;
  if (rt?.EventsOn) {
    return rt.EventsOn(event, handler);
  }
  return () => {};
}

export const api = {
  getBootstrapState: (): Promise<BootstrapState> => getApp().GetBootstrapState(),
  saveSettings: (next: Settings): Promise<Settings> => getApp().SaveSettings(next),
  setSidebarCollapsed: (collapsed: boolean): Promise<Settings> =>
    getApp().SetSidebarCollapsed(collapsed),
  pickCacheDir: (): Promise<Settings> => getApp().PickCacheDir(),
  clearCache: (scope: 'uploaded_and_previews' | 'all'): Promise<CacheClearResult> =>
    getApp().ClearCache(scope),
  pickExtraContextDir: (): Promise<Settings> => getApp().PickExtraContextDir(),
  importClientSecretDialog: (): Promise<OAuthStatus> => getApp().ImportClientSecretDialog(),
  importClientSecretJSON: (raw: string): Promise<OAuthStatus> =>
    getApp().ImportClientSecretJSON(raw),
  connectGoogleDrive: (): Promise<BootstrapState> => getApp().ConnectGoogleDrive(),
  listDriveFolders: (): Promise<DriveItem[]> => getApp().ListDriveFolders(),
  browseDriveFolders: (parentId: string): Promise<DriveItem[]> =>
    getApp().BrowseDriveFolders(parentId),
  createDriveFolder: (parentId: string, name: string): Promise<DriveItem> =>
    getApp().CreateDriveFolder(parentId, name),
  pickLocalFilesForUpload: (): Promise<LocalFileInfo[]> => getApp().PickLocalFilesForUpload(),
  uploadFilesToDrive: (
    parentFolderId: string,
    folderLabel: string,
    localPaths: string[],
    syncAfter: boolean
  ): Promise<DriveItem[]> =>
    getApp().UploadFilesToDrive(parentFolderId, folderLabel, localPaths, syncAfter),
  uploadNewShortDraft: (
    editor: string,
    slug: string,
    localPath: string
  ): Promise<PipelineSnapshot> => getApp().UploadNewShortDraft(editor, slug, localPath),
  uploadNextDraftVersion: (shortId: string, localPath: string): Promise<PipelineSnapshot> =>
    getApp().UploadNextDraftVersion(shortId, localPath),
  selectDriveRoot: (folderId: string, folderName: string): Promise<BootstrapState> =>
    getApp().SelectDriveRoot(folderId, folderName),
  syncDrive: (): Promise<PipelineSnapshot> => getApp().SyncDrive(),
  wrapLooseDraft: (
    looseFileId: string,
    editor: string,
    desiredSlug: string
  ): Promise<PipelineSnapshot> => getApp().WrapLooseDraft(looseFileId, editor, desiredSlug),
  attachLooseDraft: (looseFileId: string, targetShortId: string): Promise<PipelineSnapshot> =>
    getApp().AttachLooseDraft(looseFileId, targetShortId),
  ensureVideoPlayable: (
    stage: string,
    shortId: string,
    version: number
  ): Promise<PlaybackResult> => getApp().EnsureVideoPlayable(stage, shortId, version),
  requestChanges: (
    shortId: string,
    version: number,
    summary: string,
    notes: FeedbackNote[]
  ): Promise<FeedbackResult> => getApp().RequestChanges(shortId, version, summary, notes),
  approveDraft: (shortId: string, winningVersion: number): Promise<PipelineSnapshot> =>
    getApp().ApproveDraft(shortId, winningVersion),
  returnToDrafts: (shortId: string, reason: string): Promise<PipelineSnapshot> =>
    getApp().ReturnToDrafts(shortId, reason),
  renameShort: (
    stage: string,
    shortId: string,
    displayName: string,
    newSlug: string
  ): Promise<PipelineSnapshot> => getApp().RenameShort(stage, shortId, displayName, newSlug),
  renameVideoFile: (
    stage: string,
    shortId: string,
    version: number,
    newFileName: string
  ): Promise<PipelineSnapshot> =>
    getApp().RenameVideoFile(stage, shortId, version, newFileName),
  splitVideoToNewShort: (
    sourceShortId: string,
    version: number,
    newSlug: string
  ): Promise<PipelineSnapshot> =>
    getApp().SplitVideoToNewShort(sourceShortId, version, newSlug),
  splitBatchFolderByName: (sourceShortId: string): Promise<PipelineSnapshot> =>
    getApp().SplitBatchFolderByName(sourceShortId),
  confirmSingleShort: (shortId: string): Promise<PipelineSnapshot> =>
    getApp().ConfirmSingleShort(shortId),
  prepareAgentPrompt: (shortId: string, regenerationNote: string): Promise<AgentPromptInfo> =>
    getApp().PrepareAgentPrompt(shortId, regenerationNote),
  runAgentPackaging: (
    shortId: string,
    regenerationNote: string,
    brief: AIBrief | null,
    effortOverride: string,
    forceFresh: boolean
  ): Promise<PipelineSnapshot> =>
    getApp().RunAgentPackaging(shortId, regenerationNote, brief, effortOverride, forceFresh),
  detectExternalMeta: (shortId: string): Promise<PipelineSnapshot> =>
    getApp().DetectExternalMeta(shortId),
  saveShortMetadata: (
    shortId: string,
    meta: MetaData,
    markReady: boolean,
    reasonTags: string[]
  ): Promise<PipelineSnapshot> =>
    getApp().SaveShortMetadata(shortId, meta, markReady, reasonTags),
  markAsUploaded: (shortId: string, youtubeUrl: string): Promise<PipelineSnapshot> =>
    getApp().MarkAsUploaded(shortId, youtubeUrl),
  reloadAgents: (): Promise<AgentStatus[]> => getApp().ReloadAgents(),
  installCoreSkill: (): Promise<SkillStatus> => getApp().InstallCoreSkill(),
  saveChannelProfile: (content: string): Promise<void> => getApp().SaveChannelProfile(content),
  saveBrandProfile: (profile: BrandProfile, rawOverride: string): Promise<BrandBrainState> =>
    getApp().SaveBrandProfile(profile, rawOverride),
  runChannelAudit: (channelHint: string, effortOverride: string): Promise<BrandBrainState> =>
    getApp().RunChannelAudit(channelHint, effortOverride),
  openAgentsFile: (): Promise<void> => getApp().OpenAgentsFile(),
  openSkillDir: (): Promise<void> => getApp().OpenSkillDir(),
  openLogsDir: (): Promise<void> => getApp().OpenLogsDir(),
  openCacheDir: (): Promise<void> => getApp().OpenCacheDir(),
  openPath: (target: string): Promise<void> => getApp().OpenPath(target),
  revealInExplorer: (target: string): Promise<void> => getApp().RevealInExplorer(target),
  scanOBSWithDrive: (): Promise<OBSScanState> => getApp().ScanOBSWithDrive(),
  pickOBSLocalDir: (): Promise<OBSScanState> => getApp().PickOBSLocalDir(),
  getOBSMigrationInfo: (oldDriveFolderId: string): Promise<OBSMigrationInfo> =>
    getApp().GetOBSMigrationInfo(oldDriveFolderId),
  saveOBSConfig: (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string,
    organizeLocal: boolean,
    migratePins: boolean
  ): Promise<OBSScanState> =>
    getApp().SaveOBSConfig(localDir, driveFolderId, driveFolderName, organizeLocal, migratePins),
  syncOBSClips: (resolutions: Record<string, OBSConflictResolution> | null): Promise<OBSActionResult> =>
    getApp().SyncOBSClips(resolutions),
  uploadOBSItem: (itemKey: string, conflictMode: OBSConflictResolution): Promise<OBSActionResult> =>
    getApp().UploadOBSItem(itemKey, conflictMode),
  uploadOBSFolder: (sessionDate: string, conflictMode: OBSConflictResolution): Promise<OBSActionResult> =>
    getApp().UploadOBSFolder(sessionDate, conflictMode),
  downloadOBSItem: (itemKey: string, confirmOverwrite: boolean): Promise<OBSActionResult> =>
    getApp().DownloadOBSItem(itemKey, confirmOverwrite),
  downloadOBSFolder: (sessionDate: string, confirmOverwrite: boolean): Promise<OBSActionResult> =>
    getApp().DownloadOBSFolder(sessionDate, confirmOverwrite),
  renameOBSItem: (itemKey: string, newName: string): Promise<OBSActionResult> =>
    getApp().RenameOBSItem(itemKey, newName),
  trashOBSItem: (itemKey: string, target: OBSTrashTarget): Promise<OBSActionResult> =>
    getApp().TrashOBSItem(itemKey, target),
  setOBSFolderPin: (sessionDate: string, pin: OBSFolderPin, confirm: boolean): Promise<OBSActionResult> =>
    getApp().SetOBSFolderPin(sessionDate, pin, confirm),
  freeUpOBSSyncedLocal: (sessionDate: string, autoPinDriveOnly: boolean): Promise<OBSFreeUpResult> =>
    getApp().FreeUpOBSSyncedLocal(sessionDate, autoPinDriveOnly),
  trashOBSSyncedDrive: (sessionDate: string, autoPinLocalOnly: boolean): Promise<OBSFreeUpResult> =>
    getApp().TrashOBSSyncedDrive(sessionDate, autoPinLocalOnly),
  pushOBSItems: (
    itemKeys: string[],
    resolutions: Record<string, OBSConflictResolution> | null
  ): Promise<OBSActionResult> => getApp().PushOBSItems(itemKeys, resolutions),
  pullOBSItems: (confirmOverwrite: boolean, itemKeys: string[]): Promise<OBSActionResult> =>
    getApp().PullOBSItems(confirmOverwrite, itemKeys),
  trashOBSItems: (itemKeys: string[], target: OBSTrashTarget): Promise<OBSActionResult> =>
    getApp().TrashOBSItems(itemKeys, target),
  prepareOBSPreview: (itemKey: string): Promise<AssetPreviewData> =>
    getApp().PrepareOBSPreview(itemKey),
  scanAssetsWithDrive: (): Promise<AssetsScanState> => getApp().ScanAssetsWithDrive(),
  pickAssetsLocalDir: (): Promise<AssetsScanState> => getApp().PickAssetsLocalDir(),
  getAssetsMigrationInfo: (oldDriveFolderId: string): Promise<OBSMigrationInfo> =>
    getApp().GetAssetsMigrationInfo(oldDriveFolderId),
  saveAssetsConfig: (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string,
    migratePins: boolean
  ): Promise<AssetsScanState> =>
    getApp().SaveAssetsConfig(localDir, driveFolderId, driveFolderName, migratePins),
  pushAssetsLocal: (
    itemKeys: string[],
    resolutions: Record<string, OBSConflictResolution> | null
  ): Promise<AssetsActionResult> => getApp().PushAssetsLocal(itemKeys, resolutions),
  pullAssetsDrive: (confirmOverwrite: boolean, itemKeys: string[]): Promise<AssetsActionResult> =>
    getApp().PullAssetsDrive(confirmOverwrite, itemKeys),
  createAssetsCategory: (relPath: string): Promise<AssetsScanState> =>
    getApp().CreateAssetsCategory(relPath),
  moveAssetsToCategory: (
    itemKeys: string[],
    targetRelDir: string,
    conflictMode: OBSConflictResolution,
    syncAfterMove: boolean
  ): Promise<AssetsActionResult> =>
    getApp().MoveAssetsToCategory(itemKeys, targetRelDir, conflictMode, syncAfterMove),
  renameAssetItem: (itemKey: string, newName: string): Promise<AssetsActionResult> =>
    getApp().RenameAssetItem(itemKey, newName),
  trashAssetItems: (itemKeys: string[], target: OBSTrashTarget): Promise<AssetsActionResult> =>
    getApp().TrashAssetItems(itemKeys, target),
  setAssetsFolderPin: (
    relPath: string,
    pin: OBSFolderPin,
    confirm: boolean
  ): Promise<AssetsActionResult> => getApp().SetAssetsFolderPin(relPath, pin, confirm),
  freeUpAssetsSyncedLocal: (relPath: string, autoPinDriveOnly: boolean): Promise<AssetsFreeUpResult> =>
    getApp().FreeUpAssetsSyncedLocal(relPath, autoPinDriveOnly),
  trashAssetsSyncedDrive: (relPath: string, autoPinLocalOnly: boolean): Promise<AssetsFreeUpResult> =>
    getApp().TrashAssetsSyncedDrive(relPath, autoPinLocalOnly),
  prepareAssetPreview: (itemKey: string): Promise<AssetPreviewData> =>
    getApp().PrepareAssetPreview(itemKey),
  analyzeAssetDrafts: (userHint: string): Promise<OrganizeDraftPlan> =>
    getApp().AnalyzeAssetDrafts(userHint),
  cancelAssetDraftAnalysis: (): Promise<boolean> =>
    getApp().CancelAssetDraftAnalysis(),
  applyAssetDraftOrganization: (
    items: OrganizeApplyItem[],
    syncAfterMove: boolean
  ): Promise<OrganizeApplyResult> =>
    getApp().ApplyAssetDraftOrganization(items, syncAfterMove),
  scanSkillsWithDrive: (): Promise<SkillsScanState> => getApp().ScanSkillsWithDrive(),
  saveSkillsConfig: (
    driveFolderId: string,
    driveFolderName: string,
    includeEnv: boolean,
    autoManifest: boolean,
    sources: SkillSourceConfig[] | null
  ): Promise<SkillsScanState> =>
    getApp().SaveSkillsConfig(driveFolderId, driveFolderName, includeEnv, autoManifest, sources),
  createPrivateSkillsDriveFolder: (folderName: string): Promise<DriveItem> =>
    getApp().CreatePrivateSkillsDriveFolder(folderName),
  pickLocalPath: (mode: 'file' | 'dir', title: string, defaultDir: string): Promise<string> =>
    getApp().PickLocalPath(mode, title, defaultDir),
  pickSkillSourceDir: (sourceId: string, customLabel: string): Promise<SkillsScanState> =>
    getApp().PickSkillSourceDir(sourceId, customLabel),
  removeCustomSkillSource: (sourceId: string): Promise<SkillsScanState> =>
    getApp().RemoveCustomSkillSource(sourceId),
  pushSkills: (
    skillKeys: string[],
    resolutions: Record<string, OBSConflictResolution> | null
  ): Promise<SkillsActionResult> => getApp().PushSkills(skillKeys, resolutions),
  pullSkills: (confirmOverwrite: boolean, skillKeys: string[]): Promise<SkillsActionResult> =>
    getApp().PullSkills(confirmOverwrite, skillKeys),
  setSkillPin: (
    skillKey: string,
    pin: OBSFolderPin,
    confirmCleanup: boolean
  ): Promise<SkillsActionResult> => getApp().SetSkillPin(skillKey, pin, confirmCleanup),
  trashSkillFiles: (fileKeys: string[], target: OBSTrashTarget): Promise<SkillsActionResult> =>
    getApp().TrashSkillFiles(fileKeys, target),
  prepareSkillPreview: (skillKey: string, relFilePath: string): Promise<SkillPreviewData> =>
    getApp().PrepareSkillPreview(skillKey, relFilePath),
  exportSkillPack: (skillKey: string): Promise<SkillExportResult> =>
    getApp().ExportSkillPack(skillKey),
  linkSkillCustomDep: (
    skillKey: string,
    name: string,
    localPath: string,
    restoreTarget: string,
    notes: string
  ): Promise<SkillsScanState> =>
    getApp().LinkSkillCustomDep(skillKey, name, localPath, restoreTarget, notes),
  unlinkSkillCustomDep: (skillKey: string, depId: string): Promise<SkillsScanState> =>
    getApp().UnlinkSkillCustomDep(skillKey, depId),
  relocateSkillCustomDep: (depId: string, newLocalPath: string): Promise<SkillsScanState> =>
    getApp().RelocateSkillCustomDep(depId, newLocalPath),
  pushCustomDeps: (depIds: string[]): Promise<SkillsActionResult> =>
    getApp().PushCustomDeps(depIds),
  pullCustomDep: (
    depId: string,
    restoreTarget: string,
    confirmOverwrite: boolean
  ): Promise<SkillsActionResult> =>
    getApp().PullCustomDep(depId, restoreTarget, confirmOverwrite),
  analyzeSkillDependencies: (targetSkillKey: string): Promise<SkillAnalyzeResult> =>
    getApp().AnalyzeSkillDependencies(targetSkillKey),
  prepareSkillInstallPlan: (req: SkillInstallPlanRequest): Promise<SkillInstallPlan> =>
    getApp().PrepareSkillInstallPlan(req),
  executeSkillInstallPlan: (req: SkillExecuteInstallRequest): Promise<SkillsActionResult> =>
    getApp().ExecuteSkillInstallPlan(req),
  openExternalUrl: (url: string): Promise<void> => getApp().OpenExternalURL(url),
  listStudioWorkflows: (): Promise<StudioWorkflowPreset[]> => getApp().ListStudioWorkflows(),
  listStudioSessions: (): Promise<StudioSession[]> => getApp().ListStudioSessions(),
  getStudioSession: (sessionId: string): Promise<StudioSession> => getApp().GetStudioSession(sessionId),
  createStudioSession: (
    workflowId: string,
    title: string,
    initialPrompt: string
  ): Promise<StudioSession> => getApp().CreateStudioSession(workflowId, title, initialPrompt),
  runStudioTurn: (req: StudioSubmitTurnRequest): Promise<StudioSession> =>
    getApp().RunStudioTurn(req),
  stopStudioRun: (sessionId: string): Promise<StudioSession> => getApp().StopStudioRun(sessionId),
  jumpStudioCheckpoint: (sessionId: string, checkpointId: string): Promise<StudioSession> =>
    getApp().JumpStudioCheckpoint(sessionId, checkpointId),
  restartStudioPhase: (sessionId: string, phaseId: string): Promise<StudioSession> =>
    getApp().RestartStudioPhase(sessionId, phaseId),
  browseStudioLocalFolder: (dirPath: string): Promise<StudioLocalBrowseResult> =>
    getApp().BrowseStudioLocalFolder(dirPath),
  pickStudioLocalFolder: (defaultDir: string): Promise<StudioLocalBrowseResult> =>
    getApp().PickStudioLocalFolder(defaultDir),
  hydrateStudioAsset: (itemKey: string): Promise<StudioTurnAttachment> =>
    getApp().HydrateStudioAsset(itemKey),
  resolveStudioLocalFileUrl: (localPath: string): Promise<string> =>
    getApp().ResolveStudioLocalFileURL(localPath),
  resolveStudioAssetThumbnails: (paths: string[]): Promise<Record<string, string>> =>
    getApp().ResolveStudioAssetThumbnails(paths),
  renameStudioSession: (sessionId: string, newTitle: string): Promise<StudioSession> =>
    getApp().RenameStudioSession(sessionId, newTitle),
  listStudioGlobalPermissions: (): Promise<string[]> =>
    getApp().ListStudioGlobalPermissions(),
  revokeStudioGlobalPermission: (rule: string): Promise<string[]> =>
    getApp().RevokeStudioGlobalPermission(rule),
  respondStudioPermission: (
    sessionId: string,
    rule: string,
    decision: 'session' | 'always' | 'deny',
    retryLastTurn: boolean
  ): Promise<StudioSession> =>
    getApp().RespondStudioPermission(sessionId, rule, decision, retryLastTurn),
  removeStudioRightPaneItem: (
    sessionId: string,
    kind: 'asset' | 'layer' | 'output' | 'blueprint',
    itemId: string,
    deleteLocalFile: boolean
  ): Promise<StudioSession> =>
    getApp().RemoveStudioRightPaneItem(sessionId, kind, itemId, deleteLocalFile),
  toggleStudioRightPaneItemLock: (
    sessionId: string,
    kind: 'asset' | 'layer' | 'output' | 'blueprint',
    itemId: string,
    locked: boolean
  ): Promise<StudioSession> =>
    getApp().ToggleStudioRightPaneItemLock(sessionId, kind, itemId, locked),
  getStudioPhotopeaStatus: (): Promise<StudioPhotopeaStatus> =>
    getApp().GetStudioPhotopeaStatus(),
  startStudioPhotopea: (): Promise<StudioPhotopeaStatus> =>
    getApp().StartStudioPhotopea(),
  stopStudioPhotopea: (): Promise<void> =>
    getApp().StopStudioPhotopea(),
  ensureStudioPhotopeaMCPConfig: (): Promise<boolean> =>
    getApp().EnsureStudioPhotopeaMCPConfig(),
  listStudioBlueprints: (): Promise<StudioBlueprintArchetype[]> =>
    getApp().ListStudioBlueprints(),
  updateStudioBlueprint: (
    sessionId: string,
    bp: StudioBlueprintInput | null,
    brief: StudioCreativeBrief | null
  ): Promise<StudioSession> =>
    getApp().UpdateStudioBlueprint(sessionId, bp, brief),
  getNotesScanState: (): Promise<NotesScanState> => getApp().GetNotesScanState(),
  scanNotesWithDrive: (): Promise<NotesScanState> => getApp().ScanNotesWithDrive(),
  pickNotesLocalDir: (): Promise<NotesScanState> => getApp().PickNotesLocalDir(),
  saveNotesConfig: (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string
  ): Promise<NotesScanState> => getApp().SaveNotesConfig(localDir, driveFolderId, driveFolderName),
  connectNotesDriveFolder: (folderName: string): Promise<NotesScanState> =>
    getApp().ConnectNotesDriveFolder(folderName),
  createNotesSection: (name: string): Promise<NotesScanState> => getApp().CreateNotesSection(name),
  setNotesSectionPin: (section: string, pin: NoteSectionPin): Promise<NotesScanState> =>
    getApp().SetNotesSectionPin(section, pin),
  setNotePin: (
    noteId: string,
    pin: NoteSectionPin,
    cleanupOppositeSide: boolean
  ): Promise<NotesActionResult> => getApp().SetNotePin(noteId, pin, cleanupOppositeSide),
  createNote: (req: NotesCreateRequest): Promise<NoteCard> => getApp().CreateNote(req),
  saveNote: (req: NotesSaveRequest): Promise<NoteCard> => getApp().SaveNote(req),
  setNoteStatus: (noteId: string, status: NoteStatus): Promise<NoteCard> =>
    getApp().SetNoteStatus(noteId, status),
  pickAndAttachNoteImages: (noteId: string): Promise<NoteCard> =>
    getApp().PickAndAttachNoteImages(noteId),
  attachNoteImages: (noteId: string, paths: string[]): Promise<NoteCard> =>
    getApp().AttachNoteImages(noteId, paths),
  saveNotePastedImage: (noteId: string, fileName: string, base64Data: string): Promise<NoteCard> =>
    getApp().SaveNotePastedImage(noteId, fileName, base64Data),
  removeNoteImage: (noteId: string, fileName: string): Promise<NoteCard> =>
    getApp().RemoveNoteImage(noteId, fileName),
  setNoteCoverImage: (noteId: string, fileName: string): Promise<NoteCard> =>
    getApp().SetNoteCoverImage(noteId, fileName),
  deleteNote: (noteId: string, target: NoteTrashTarget): Promise<NotesActionResult> =>
    getApp().DeleteNote(noteId, target),
  pushNotes: (noteIds: string[]): Promise<NotesActionResult> => getApp().PushNotes(noteIds),
  pullNotes: (noteIds: string[], confirmOverwrite: boolean): Promise<NotesActionResult> =>
    getApp().PullNotes(noteIds, confirmOverwrite),
  saveStudioSessionToNote: (sessionId: string, section: string): Promise<NoteCard> =>
    getApp().SaveStudioSessionToNote(sessionId, section),
  getClipsScanState: (): Promise<ClipsScanState> => getApp().GetClipsScanState(),
  scanClipsWithDrive: (): Promise<ClipsScanState> => getApp().ScanClipsWithDrive(),
  pickClipsLocalDir: (): Promise<ClipsScanState> => getApp().PickClipsLocalDir(),
  saveClipsConfig: (
    localDir: string,
    driveFolderId: string,
    driveFolderName: string
  ): Promise<ClipsScanState> => getApp().SaveClipsConfig(localDir, driveFolderId, driveFolderName),
  createClipProject: (title: string, goal: string): Promise<ClipProject> =>
    getApp().CreateClipProject(title, goal),
  loadClipProject: (idOrFolder: string): Promise<ClipProject> =>
    getApp().LoadClipProject(idOrFolder),
  deleteClipProject: (idOrFolder: string, target: NoteTrashTarget): Promise<ClipsActionResult> =>
    getApp().DeleteClipProject(idOrFolder, target),
  pushClipProject: (idOrFolder: string): Promise<ClipsActionResult> =>
    getApp().PushClipProject(idOrFolder),
  pullClipProject: (folderName: string): Promise<ClipsActionResult> =>
    getApp().PullClipProject(folderName),
  addClipVideo: (projectId: string, rawUrl: string, customTitle: string): Promise<ClipProject> =>
    getApp().AddClipVideo(projectId, rawUrl, customTitle),
  removeClipVideo: (
    projectId: string,
    videoId: string,
    removeClips: boolean
  ): Promise<ClipProject> => getApp().RemoveClipVideo(projectId, videoId, removeClips),
  ingestClipVideo: (
    projectId: string,
    videoId: string,
    commentMode: string,
    maxComments: number
  ): Promise<ClipProject> => getApp().IngestClipVideo(projectId, videoId, commentMode, maxComments),
  upsertClipItem: (projectId: string, clip: ClipItem): Promise<ClipProject> =>
    getApp().UpsertClipItem(projectId, clip),
  removeClipItem: (
    projectId: string,
    clipId: string,
    trashFiles: boolean
  ): Promise<ClipProject> => getApp().RemoveClipItem(projectId, clipId, trashFiles),
  reorderClipItems: (projectId: string, orderedIds: string[]): Promise<ClipProject> =>
    getApp().ReorderClipItems(projectId, orderedIds),
  downloadClipVideos: (
    projectId: string,
    clipIds: string[],
    paddingSec: number
  ): Promise<ClipProject> => getApp().DownloadClipVideos(projectId, clipIds, paddingSec),
  saveClipCaptions: (
    projectId: string,
    clipId: string,
    lines: ClipCaptionLine[],
    status: string,
    writeSrt: boolean
  ): Promise<ClipProject> => getApp().SaveClipCaptions(projectId, clipId, lines, status, writeSrt),
  setClipCaptionStatus: (
    projectId: string,
    clipId: string,
    status: string
  ): Promise<ClipProject> => getApp().SetClipCaptionStatus(projectId, clipId, status),
  renameClipSpeaker: (
    projectId: string,
    clipId: string,
    oldName: string,
    newName: string
  ): Promise<ClipProject> => getApp().RenameClipSpeaker(projectId, clipId, oldName, newName),
  runClipScoutTurn: (
    projectId: string,
    message: string,
    focusVideoId: string
  ): Promise<ClipScoutTurnResult> => getApp().RunClipScoutTurn(projectId, message, focusVideoId),
  generateClipCaptions: (
    projectId: string,
    clipId: string,
    writeSrt: boolean
  ): Promise<ClipProject> => getApp().GenerateClipCaptions(projectId, clipId, writeSrt),
  generateBatchClipCaptions: (
    projectId: string,
    clipIds: string[],
    writeSrt: boolean
  ): Promise<ClipProject> => getApp().GenerateBatchClipCaptions(projectId, clipIds, writeSrt),
  getClipMediaTools: (): Promise<ClipToolPaths> => getApp().GetClipMediaTools(),
  getWhisperStatus: (): Promise<WhisperStatus> => getApp().GetWhisperStatus(),
  saveWhisperSettings: (
    activeModel: string,
    captionMode: string,
    customBinary: string
  ): Promise<WhisperStatus> => getApp().SaveWhisperSettings(activeModel, captionMode, customBinary),
  installWhisperBinary: (): Promise<WhisperStatus> => getApp().InstallWhisperBinary(),
  downloadWhisperModel: (modelName: string): Promise<WhisperStatus> =>
    getApp().DownloadWhisperModel(modelName),
  openClipProjectFolder: (projectId: string, sub: string): Promise<void> =>
    getApp().OpenClipProjectFolder(projectId, sub),
  getClipDownloads: (): Promise<ClipDownloadState> => getApp().GetClipDownloads(),
  enqueueStandaloneClipDownloads: (
    rawLines: string,
    outDir: string,
    paddingSec: number
  ): Promise<{ state: ClipDownloadState; errors?: string[] }> =>
    getApp().EnqueueStandaloneClipDownloads(rawLines, outDir, paddingSec),
  enqueueProjectClipDownloads: (
    projectId: string,
    clipIds: string[],
    paddingSec: number
  ): Promise<ClipDownloadState> =>
    getApp().EnqueueProjectClipDownloads(projectId, clipIds, paddingSec),
  startClipDownloadNow: (id: string): Promise<ClipDownloadState> =>
    getApp().StartClipDownloadNow(id),
  cancelClipDownload: (id: string): Promise<ClipDownloadState> =>
    getApp().CancelClipDownload(id),
  retryClipDownload: (id: string): Promise<ClipDownloadState> =>
    getApp().RetryClipDownload(id),
  retryFailedClipDownloads: (): Promise<ClipDownloadState> =>
    getApp().RetryFailedClipDownloads(),
  setClipDownloadMaxParallel: (n: number): Promise<ClipDownloadState> =>
    getApp().SetClipDownloadMaxParallel(n),
  setClipDownloadDefaultFragments: (n: number): Promise<ClipDownloadState> =>
    getApp().SetClipDownloadDefaultFragments(n),
  setClipDownloadDefaultQuality: (quality: string): Promise<ClipDownloadState> =>
    getApp().SetClipDownloadDefaultQuality(quality),
  pickClipDownloadDefaultDir: (): Promise<ClipDownloadState> =>
    getApp().PickClipDownloadDefaultDir(),
  clearCompletedClipDownloads: (): Promise<ClipDownloadState> =>
    getApp().ClearCompletedClipDownloads(),
  removeClipDownloadItem: (id: string): Promise<ClipDownloadState> =>
    getApp().RemoveClipDownloadItem(id),
  openClipDownloadFolder: (id: string, openFile: boolean): Promise<void> =>
    getApp().OpenClipDownloadFolder(id, openFile),
  getYtDlpAuth: (): Promise<YtDlpAuthConfig> => getApp().GetYtDlpAuth(),
  saveYtDlpAuth: (browser: string, cookieFile: string): Promise<YtDlpAuthConfig> =>
    getApp().SaveYtDlpAuth(browser, cookieFile),
  pickYtDlpCookieFile: (): Promise<YtDlpAuthConfig> => getApp().PickYtDlpCookieFile(),
  getSkillStudioState: (): Promise<SkillStudioState> => getApp().GetSkillStudioState(),
  saveSkillStudioSkill: (req: SaveSkillStudioRequest): Promise<SaveSkillStudioResult> =>
    getApp().SaveSkillStudioSkill(req),
  resetSkillStudioBuiltin: (key: string, syncToAgent: boolean): Promise<SkillStudioState> =>
    getApp().ResetSkillStudioBuiltin(key, syncToAgent),
  deleteSkillStudioCustom: (slugOrKey: string): Promise<SkillStudioState> =>
    getApp().DeleteSkillStudioCustom(slugOrKey),
  syncSkillStudioToAgent: (key: string): Promise<SkillStudioState> =>
    getApp().SyncSkillStudioToAgent(key),
  sendSkillStudioMessage: (req: SkillStudioConvoRequest): Promise<SkillStudioState> =>
    getApp().SendSkillStudioMessage(req),
  clearSkillStudioThread: (threadKey: string): Promise<SkillStudioState> =>
    getApp().ClearSkillStudioThread(threadKey),
  markSkillStudioDraftApplied: (threadKey: string, messageId: string): Promise<SkillStudioState> =>
    getApp().MarkSkillStudioDraftApplied(threadKey, messageId),
  draftSkillWithAI: (req: SkillAuthorRequest): Promise<SkillAuthorDraft> =>
    getApp().DraftSkillWithAI(req),
  editorGetDriftStatus: (): Promise<EditorDriftStatus> => getApp().EditorGetDriftStatus(),
  editorPickDriftBinary: (): Promise<string> => getApp().EditorPickDriftBinary(),
  editorOpenInDrift: (projectId: string, version: number): Promise<void> =>
    getApp().EditorOpenInDrift(projectId, version),
  editorPullFromDrift: (projectId: string, version: number): Promise<number> =>
    getApp().EditorPullFromDrift(projectId, version),
  editorOpenProjectFolder: (): Promise<EditorProject | null> =>
    (getApp() as any).EditorOpenProjectFolder(),
  editorImportDriftFile: (): Promise<EditorProject | null> =>
    (getApp() as any).EditorImportDriftFile(),
  editorListProjects: (): Promise<EditorProject[]> => getApp().EditorListProjects(),
  editorCreateProject: (
    title: string,
    format: EditorFormatMode,
    brief: string
  ): Promise<EditorProject> => getApp().EditorCreateProject(title, format, brief),
  editorCreateProjectAt: (
    title: string,
    format: EditorFormatMode,
    brief: string,
    parentDir: string
  ): Promise<EditorProject> => getApp().EditorCreateProjectAt(title, format, brief, parentDir),
  editorGetDefaultProjectsDir: (): Promise<string> => getApp().EditorGetDefaultProjectsDir(),
  editorPickProjectDir: (defaultDir: string): Promise<string> =>
    getApp().EditorPickProjectDir(defaultDir),
  editorLoadProject: (projectId: string): Promise<EditorProject> =>
    getApp().EditorLoadProject(projectId),
  editorSaveProject: (project: EditorProject): Promise<void> =>
    getApp().EditorSaveProject(project),
  editorReorderClips: (
    projectId: string,
    sceneId: string,
    orderedClipIds: string[]
  ): Promise<EditorProject> => getApp().EditorReorderClips(projectId, sceneId, orderedClipIds),
  editorLoadNotes: (projectId: string): Promise<EditorNote[]> =>
    getApp().EditorLoadNotes(projectId),
  editorAddNote: (projectId: string, note: Partial<EditorNote>): Promise<EditorNote[]> =>
    getApp().EditorAddNote(projectId, note),
  editorListStyles: (): Promise<EditorStyleProfile[]> => getApp().EditorListStyles(),
  editorSaveStyle: (profile: EditorStyleProfile): Promise<void> =>
    getApp().EditorSaveStyle(profile),
  editorSetHumorLevel: (level: number): Promise<EditorStyleProfile> =>
    getApp().EditorSetHumorLevel(level),
  editorResolveBrief: (projectId: string): Promise<string> =>
    getApp().EditorResolveBrief(projectId),
  editorResolveDirectorContext: (projectId: string): Promise<string> =>
    getApp().EditorResolveDirectorContext(projectId),
  editorRecordLearning: (entry: EditorLearningEntry): Promise<void> =>
    getApp().EditorRecordLearning(entry),
  editorGetDraftStatus: (projectId: string, version: number): Promise<EditorDraftStatus> =>
    getApp().EditorGetDraftStatus(projectId, version),
  editorGetDraftPreviewURL: (projectId: string, version: number): Promise<string> =>
    getApp().EditorGetDraftPreviewURL(projectId, version),
  editorRenderVersion: (
    projectId: string,
    version: number,
    forceRebuild = false
  ): Promise<string> => getApp().EditorRenderVersion(projectId, version, forceRebuild),
  editorPickLocalClips: (): Promise<EditorClipItem[]> => getApp().EditorPickLocalClips(),
  editorAnalyzeProjectIntel: (projectId: string, force = false): Promise<void> =>
    getApp().EditorAnalyzeProjectIntel(projectId, force),
  editorGetClipIntel: (projectId: string, clipId: string): Promise<any> =>
    getApp().EditorGetClipIntel(projectId, clipId),
  editorGetExportDefaults: (projectId: string, version: number): Promise<EditorExportDefaults> =>
    getApp().EditorGetExportDefaults(projectId, version),
  editorPickExportPath: (projectId: string, currentPath: string): Promise<string> =>
    getApp().EditorPickExportPath(projectId, currentPath),
  editorExportVideo: (projectId: string, opts: EditorExportOptions): Promise<EditorExportResult> =>
    getApp().EditorExportVideo(projectId, opts as any),
  editorCancelExport: (projectId: string): Promise<void> =>
    getApp().EditorCancelExport(projectId),
  editorGetProjectDir: (projectId: string): Promise<string> =>
    getApp().EditorGetProjectDir(projectId),
  editorRegisterLocalMedia: (localPath: string): Promise<string> =>
    getApp().EditorRegisterLocalMedia(localPath),
  editorRemoveClip: (
    projectId: string,
    sceneId: string,
    clipId: string
  ): Promise<EditorProject> => getApp().EditorRemoveClip(projectId, sceneId, clipId),
  editorInspectClipsProject: (clipsProjectId: string): Promise<EditorImportableClip[]> =>
    getApp().EditorInspectClipsProject(clipsProjectId),
  editorSaveClipCaptions: (
    projectId: string,
    clipId: string,
    lines: ClipCaptionLine[]
  ): Promise<void> => getApp().EditorSaveClipCaptions(projectId, clipId, lines),
  editorLoadClipCaptions: (projectId: string, clipId: string): Promise<ClipCaptionLine[]> =>
    getApp().EditorLoadClipCaptions(projectId, clipId),
  editorRealignClipCaptions: (
    projectId: string,
    clipId: string,
    language = 'hinglish'
  ): Promise<ClipCaptionLine[]> => getApp().EditorRealignClipCaptions(projectId, clipId, language),
  editorGenerateClipCaptions: (
    projectId: string,
    clipId: string,
    mode: string,
    language: string,
    resume = false
  ): Promise<ClipCaptionLine[]> =>
    getApp().EditorGenerateClipCaptions(projectId, clipId, mode, language, resume),
  editorGenerateClipCaptionsEx: (
    projectId: string,
    clipId: string,
    mode: string,
    language: string,
    resume = false,
    expressive = true,
    generateComments = true
  ): Promise<ClipCaptionLine[]> =>
    getApp().EditorGenerateClipCaptionsEx(
      projectId,
      clipId,
      mode,
      language,
      resume,
      expressive,
      generateComments
    ),
  editorGenerateCommentsForClip: (
    projectId: string,
    clipId: string
  ): Promise<EditorNote[]> =>
    getApp().EditorGenerateCommentsForClip(projectId, clipId),
  editorRegenerateLineExpression: (
    projectId: string,
    clipId: string,
    lineId: string
  ): Promise<ClipCaptionLine[]> =>
    getApp().EditorRegenerateLineExpression(projectId, clipId, lineId),
  editorCancelClipCaptions: (projectId: string, clipId: string): Promise<void> =>
    getApp().EditorCancelClipCaptions(projectId, clipId),
  editorTriageClipCaptions: (
    projectId: string,
    clipId: string,
    mode: string,
    language: string
  ): Promise<ClipCaptionLine[]> =>
    getApp().EditorTriageClipCaptions(projectId, clipId, mode, language),
  editorLoadChat: (projectId: string): Promise<EditorChatMessage[]> =>
    getApp().EditorLoadChat(projectId),
  editorSendBriefTurn: (
    projectId: string,
    userText: string,
    optionKind: string,
    optionValue: string,
    liveContext?: EditorLiveContext | null
  ): Promise<EditorBriefTurnResult> =>
    getApp().EditorSendBriefTurn(projectId, userText, optionKind, optionValue, liveContext ?? null),
  editorClearChat: (projectId: string): Promise<EditorChatMessage[]> =>
    getApp().EditorClearChat(projectId),
  editorLoadDirectorState: (projectId: string): Promise<EditorDirectorState> =>
    getApp().EditorLoadDirectorState(projectId),
  editorDeleteNote: (projectId: string, noteId: string, tombstone = true): Promise<EditorNote[]> =>
    getApp().EditorDeleteNote(projectId, noteId, tombstone),
  editorUpdateNote: (projectId: string, note: EditorNote): Promise<EditorNote[]> =>
    getApp().EditorUpdateNote(projectId, note as any),
  editorToggleNoteLock: (projectId: string, noteId: string, locked: boolean): Promise<EditorNote[]> =>
    getApp().EditorToggleNoteLock(projectId, noteId, locked),
  editorGetAssetVault: (force = false): Promise<any[]> =>
    getApp().EditorGetAssetVault(force),
  editorLabelAssetVault: (): Promise<number> =>
    getApp().EditorLabelAssetVault(),
  editorPickNoteAttachment: (): Promise<string> => getApp().EditorPickNoteAttachment(),
  editorGetBGM: (projectId: string): Promise<EditorBGMConfig> =>
    getApp().EditorGetBGM(projectId),
  editorSaveBGM: (projectId: string, cfg: EditorBGMConfig): Promise<void> =>
    getApp().EditorSaveBGM(projectId, cfg),
  editorPickBGM: (): Promise<string> => getApp().EditorPickBGM(),
  editorSearchFreeBGM: (query: string, mood = ''): Promise<EditorFreeArchiveTrack[]> =>
    getApp().EditorSearchFreeBGM(query, mood),
  editorDownloadFreeBGM: (
    projectId: string,
    trackUrl: string,
    title: string,
    artist: string,
    attributionText: string,
    volumeDb = -18,
  ): Promise<string> =>
    getApp().EditorDownloadFreeBGM(projectId, trackUrl, title, artist, attributionText, volumeDb),
  editorLoadBGMHistory: (projectId: string): Promise<EditorBGMHistoryItem[]> =>
    getApp().EditorLoadBGMHistory(projectId),
  editorRemoveBGMHistoryItem: (projectId: string, id: string): Promise<EditorBGMHistoryItem[]> =>
    getApp().EditorRemoveBGMHistoryItem(projectId, id),
  cancelTask: (id: string): Promise<boolean> => getApp().CancelTask(id),
  checkForUpdates: (): Promise<UpdateInfo> => getApp().CheckForUpdates(),
  applySelfUpdate: (): Promise<UpdateInfo> => getApp().ApplySelfUpdate(),
  minimizeWindow: (): Promise<void> => getApp().MinimizeWindow(),
  toggleMaximizeWindow: (): Promise<void> => getApp().ToggleMaximizeWindow(),
  closeWindow: (): Promise<void> => getApp().CloseWindow(),
};
