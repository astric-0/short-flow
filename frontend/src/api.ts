import type {
  AgentPromptInfo,
  AgentStatus,
  BootstrapState,
  DriveItem,
  FeedbackNote,
  FeedbackResult,
  LocalFileInfo,
  MetaData,
  OAuthStatus,
  PipelineSnapshot,
  PlaybackResult,
  Settings,
  SkillStatus,
  TaskItem,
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
  runAgentPackaging: (shortId: string, regenerationNote: string): Promise<PipelineSnapshot> =>
    getApp().RunAgentPackaging(shortId, regenerationNote),
  detectExternalMeta: (shortId: string): Promise<PipelineSnapshot> =>
    getApp().DetectExternalMeta(shortId),
  saveShortMetadata: (
    shortId: string,
    meta: MetaData,
    markReady: boolean
  ): Promise<PipelineSnapshot> => getApp().SaveShortMetadata(shortId, meta, markReady),
  markAsUploaded: (shortId: string, youtubeUrl: string): Promise<PipelineSnapshot> =>
    getApp().MarkAsUploaded(shortId, youtubeUrl),
  listAgents: (): Promise<AgentStatus[]> => getApp().ListAgents(),
  reloadAgents: (): Promise<AgentStatus[]> => getApp().ReloadAgents(),
  installCoreSkill: (): Promise<SkillStatus> => getApp().InstallCoreSkill(),
  readChannelProfile: (): Promise<string> => getApp().ReadChannelProfile(),
  saveChannelProfile: (content: string): Promise<void> => getApp().SaveChannelProfile(content),
  openAgentsFile: (): Promise<void> => getApp().OpenAgentsFile(),
  openSkillDir: (): Promise<void> => getApp().OpenSkillDir(),
  openLogsDir: (): Promise<void> => getApp().OpenLogsDir(),
  openCacheDir: (): Promise<void> => getApp().OpenCacheDir(),
  openPath: (target: string): Promise<void> => getApp().OpenPath(target),
  openExternalUrl: (url: string): Promise<void> => getApp().OpenExternalURL(url),
  listTasks: (): Promise<TaskItem[]> => getApp().ListTasks(),
  cancelTask: (id: string): Promise<boolean> => getApp().CancelTask(id),
  minimizeWindow: (): Promise<void> => getApp().MinimizeWindow(),
  toggleMaximizeWindow: (): Promise<void> => getApp().ToggleMaximizeWindow(),
  closeWindow: (): Promise<void> => getApp().CloseWindow(),
};
