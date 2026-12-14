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
  CacheStats,
  DriveItem,
  FeedbackNote,
  FeedbackResult,
  LocalFileInfo,
  MetaData,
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
  Settings,
  SkillAnalyzeResult,
  SkillExecuteInstallRequest,
  SkillExportResult,
  SkillInstallPlan,
  SkillInstallPlanRequest,
  SkillPreviewData,
  SkillsActionResult,
  SkillSourceConfig,
  SkillsScanState,
  SkillStatus,
  StylePreset,
  TaskItem,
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
  getCacheStats: (): Promise<CacheStats> => getApp().GetCacheStats(),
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
  saveShortBrief: (shortId: string, brief: AIBrief): Promise<PipelineSnapshot> =>
    getApp().SaveShortBrief(shortId, brief),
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
  listAgents: (): Promise<AgentStatus[]> => getApp().ListAgents(),
  reloadAgents: (): Promise<AgentStatus[]> => getApp().ReloadAgents(),
  installCoreSkill: (): Promise<SkillStatus> => getApp().InstallCoreSkill(),
  readChannelProfile: (): Promise<string> => getApp().ReadChannelProfile(),
  saveChannelProfile: (content: string): Promise<void> => getApp().SaveChannelProfile(content),
  readBrandBrain: (): Promise<BrandBrainState> => getApp().ReadBrandBrain(),
  saveBrandProfile: (profile: BrandProfile, rawOverride: string): Promise<BrandBrainState> =>
    getApp().SaveBrandProfile(profile, rawOverride),
  saveStylePresets: (presets: StylePreset[]): Promise<BrandBrainState> =>
    getApp().SaveStylePresets(presets),
  runChannelAudit: (channelHint: string, effortOverride: string): Promise<BrandBrainState> =>
    getApp().RunChannelAudit(channelHint, effortOverride),
  openAgentsFile: (): Promise<void> => getApp().OpenAgentsFile(),
  openSkillDir: (): Promise<void> => getApp().OpenSkillDir(),
  openLogsDir: (): Promise<void> => getApp().OpenLogsDir(),
  openCacheDir: (): Promise<void> => getApp().OpenCacheDir(),
  openPath: (target: string): Promise<void> => getApp().OpenPath(target),
  getOBSScanState: (): Promise<OBSScanState> => getApp().GetOBSScanState(),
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
  readOBSNotePreview: (filePath: string, driveFileId: string): Promise<string> =>
    getApp().ReadOBSNotePreview(filePath, driveFileId),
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
  getAssetsScanState: (): Promise<AssetsScanState> => getApp().GetAssetsScanState(),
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
  getSkillsScanState: (): Promise<SkillsScanState> => getApp().GetSkillsScanState(),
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
  listTasks: (): Promise<TaskItem[]> => getApp().ListTasks(),
  cancelTask: (id: string): Promise<boolean> => getApp().CancelTask(id),
  getUpdateState: (): Promise<UpdateInfo> => getApp().GetUpdateState(),
  checkForUpdates: (): Promise<UpdateInfo> => getApp().CheckForUpdates(),
  applySelfUpdate: (): Promise<UpdateInfo> => getApp().ApplySelfUpdate(),
  minimizeWindow: (): Promise<void> => getApp().MinimizeWindow(),
  toggleMaximizeWindow: (): Promise<void> => getApp().ToggleMaximizeWindow(),
  closeWindow: (): Promise<void> => getApp().CloseWindow(),
};
