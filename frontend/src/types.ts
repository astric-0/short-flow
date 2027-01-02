export type ThemeMode = 'light' | 'dark' | 'black' | 'purple';

export type NavSection =
  | 'obs'
  | 'assets'
  | 'notes'
  | 'clips'
  | 'editor'
  | 'skills'
  | 'studio'
  | 'skill_studio'
  | 'setup'
  | 'drafts'
  | 'to_be_uploaded'
  | 'uploaded';

export type ShortStage =
  | 'draft_needs_review'
  | 'draft_changes_requested'
  | 'to_be_uploaded'
  | 'uploaded';

export type AIStatus = 'none' | 'pending' | 'running' | 'done' | 'failed' | 'ready';

export interface Settings {
  theme: ThemeMode;
  driveRootFolderId: string;
  driveRootFolderName: string;
  initialEditor: string;
  cacheDir: string;
  maxCacheGb: number;
  activeAgentId: string;
  agentEffort?: string;
  agentModels: Record<string, string>;
  extraContextDirs?: string[];
  obsLocalDir?: string;
  obsDriveFolderId?: string;
  obsDriveFolderName?: string;
  obsOrganizeLocal?: boolean;
  assetsLocalDir?: string;
  assetsDriveFolderId?: string;
  assetsDriveFolderName?: string;
  notesLocalDir?: string;
  notesDriveFolderId?: string;
  notesDriveFolderName?: string;
  clipsLocalDir?: string;
  clipsDriveFolderId?: string;
  clipsDriveFolderName?: string;
  whisperBinaryPath?: string;
  driftBinaryPath?: string;
  whisperModelName?: string;
  whisperCaptionMode?: string;
  ytDlpCookiesBrowser?: string;
  ytDlpCookiesFile?: string;
  skillsDriveFolderId?: string;
  skillsDriveFolderName?: string;
  skillsIncludeEnv?: boolean;
  skillsAutoManifest?: boolean;
  skillsSources?: SkillSourceConfig[];
  autoCheckUpdates: boolean;
  sidebarCollapsed: boolean;
}

export interface AgentStatus {
  id: string;
  name: string;
  description: string;
  protocol: string;
  command: string;
  aliases?: string[];
  args: string[];
  runCommand?: string;
  runArgs?: string[];
  available: boolean;
  resolvedCommand?: string;
}

export interface OAuthStatus {
  hasClientSecret: boolean;
  hasToken: boolean;
  needsReconnect?: boolean;
  authError?: string;
  clientIdPreview?: string;
  clientSecretPath: string;
  tokenPath: string;
}

export interface SkillStatus {
  coreSkillPath: string;
  auditSkillPath: string;
  maintainerSkillPath?: string;
  agentSkillPath: string;
  agentSkillInstalled: boolean;
  channelProfilePath: string;
  learningsPath: string;
  learningsCount: number;
}

export interface SkillSourceConfig {
  id: string;
  label: string;
  agentType: string;
  localDir: string;
  enabled: boolean;
  builtIn: boolean;
}

export interface SkillsConfig {
  driveFolderId: string;
  driveFolderName: string;
  pipelineRootId?: string;
  includeEnv: boolean;
  autoManifest: boolean;
  sources: SkillSourceConfig[];
}

export interface SkillCLIDependency {
  command: string;
  required: boolean;
  installed: boolean;
  resolvedPath?: string;
  installHint?: string;
  notes?: string;
}

export interface SkillCustomDependency {
  id: string;
  name: string;
  localPath: string;
  driveRelPath: string;
  kind: 'file' | 'dir' | string;
  restoreTarget?: string;
  notes?: string;
  skillKeys?: string[];
  localExists: boolean;
  driveExists: boolean;
  localBytes: number;
  driveBytes: number;
  fileCount: number;
  driveFolderId?: string;
  driveUrl?: string;
  status: OBSItemStatus | 'google_doc';
}

export interface SkillFileItem {
  key: string;
  skillKey: string;
  relPath: string;
  fileName: string;
  previewKind: string;
  mimeType: string;
  localPath?: string;
  localExists: boolean;
  driveExists: boolean;
  localSizeBytes: number;
  driveSizeBytes: number;
  sizeBytes: number;
  modifiedAt: string;
  modifiedUnix: number;
  status: OBSItemStatus | 'google_doc';
  driveFolderId?: string;
  driveFileId?: string;
  driveUrl?: string;
  thumbnailUrl?: string;
  syncedAt?: string;
}

export interface SkillEntry {
  key: string;
  sourceId: string;
  sourceLabel: string;
  agentType: string;
  skillName: string;
  description?: string;
  summary?: string;
  localDir?: string;
  localExists: boolean;
  driveFolderId?: string;
  driveUrl?: string;
  pin: OBSFolderPin;
  folderStatus: OBSFolderStatus;
  outOfSyncCount: number;
  localOnlyCount: number;
  driveOnlyCount: number;
  modifiedCount: number;
  conflictCount: number;
  syncedCount: number;
  freeableLocalCount: number;
  freeableLocalBytes: number;
  freeableDriveCount: number;
  freeableDriveBytes: number;
  hasSkillMd: boolean;
  cliDeps: SkillCLIDependency[];
  missingCliCount: number;
  customDepIds?: string[];
  customDeps?: SkillCustomDependency[];
  warnings?: string[];
  analyzedAt?: string;
  files: SkillFileItem[];
}

export interface SkillSourceState {
  id: string;
  label: string;
  agentType: string;
  localDir: string;
  localExists: boolean;
  enabled: boolean;
  builtIn: boolean;
  driveFolderId?: string;
  driveUrl?: string;
  skillCount: number;
  outOfSyncCount: number;
}

export interface SkillsScanState {
  config: SkillsConfig;
  driveScanned?: boolean;
  driveRootWarning?: string;
  driveFolderUrl?: string;
  sources: SkillSourceState[];
  skills: SkillEntry[];
  customDeps: SkillCustomDependency[];
  totalSkillsCount: number;
  pushLocalCount?: number;
  pullDriveCount?: number;
  outOfSyncCount: number;
  syncedCount: number;
  missingCliSkillsCount: number;
  customDepsOutOfSync: number;
  lastScannedAt?: string;
  scanError?: string;
}

export interface SkillsConflictItem {
  key: string;
  skillKey: string;
  relPath: string;
  fileName: string;
  localSizeBytes: number;
  driveSizeBytes: number;
  driveFileId: string;
  reason: string;
}

export interface SkillsActionResult {
  state: SkillsScanState;
  needsConfirm?: boolean;
  confirmReason?: string;
  message?: string;
  conflicts?: SkillsConflictItem[];
  warnings?: string[];
}

export interface SkillPreviewData {
  skillKey: string;
  skillName: string;
  sourceLabel: string;
  agentType: string;
  description?: string;
  summary?: string;
  fileKey: string;
  fileName: string;
  previewKind: string;
  text?: string;
  localPath?: string;
  driveUrl?: string;
  sizeBytes: number;
  cliDeps: SkillCLIDependency[];
  customDeps: SkillCustomDependency[];
  warnings?: string[];
}

export interface SkillExportResult {
  skillKey: string;
  outputPath: string;
  fileCount: number;
  sizeBytes: number;
}

export interface SkillAnalyzeResult {
  state: SkillsScanState;
  analyzedCount: number;
  summary?: string;
  warnings?: string[];
}

export interface SkillInstallPlanRequest {
  sourceSkillKey: string;
  targetSourceId: string;
  mode: 'ai_port' | 'direct';
}

export interface SkillInstallStagedFile {
  relPath: string;
  action: string;
  note?: string;
  sizeBytes: number;
}

export interface SkillInstallCustomDepChoice {
  id: string;
  name: string;
  kind: string;
  stagedPath?: string;
  restoreTarget: string;
  available: boolean;
  selected: boolean;
  targetExists: boolean;
  notes?: string;
}

export interface SkillInstallPlan {
  planId: string;
  sourceSkillKey: string;
  skillName: string;
  fromAgentType: string;
  toSourceId: string;
  toAgentType: string;
  mode: string;
  targetDir: string;
  targetExists: boolean;
  stagedDir: string;
  needsAdaptation: boolean;
  adaptationSummary: string;
  skillMdPreview?: string;
  stagedFiles: SkillInstallStagedFile[];
  customDeps: SkillInstallCustomDepChoice[];
  cliDeps: SkillCLIDependency[];
  warnings?: string[];
  createdAt: string;
}

export interface SkillExecuteInstallRequest {
  planId: string;
  overwriteTarget: boolean;
  selectedCustomDepIds: string[];
  customDepTargets?: Record<string, string>;
}

export type TaskKind = 'sync' | 'cache' | 'upload' | 'agent' | 'update';
export type TaskStatus = 'running' | 'done' | 'failed' | 'canceled';

export interface TaskItem {
  id: string;
  kind: TaskKind;
  title: string;
  detail: string;
  shortId?: string;
  stage?: string;
  progress: number;
  status: TaskStatus;
  cancellable: boolean;
  error?: string;
  startedAt: string;
  endedAt?: string;
}

export interface DriveItem {
  id: string;
  name: string;
  mimeType: string;
  sizeBytes: number;
  modifiedTime: string;
  createdTime: string;
  parents?: string[];
  webViewLink?: string;
}

export interface RootLayout {
  rootId: string;
  rootName: string;
  dumpId: string;
  draftsId: string;
  editorIds: Record<string, string>;
  toBeUploadedId: string;
  archiveId: string;
  archiveDraftsId: string;
  uploadedId: string;
}

export interface VersionInfo {
  version: number;
  fileName: string;
  driveFileId: string;
  sizeBytes: number;
  modifiedTime: string;
  uploadedAt: string;
  cached: boolean;
}

export interface FeedbackNote {
  timestampSec: number;
  timestampLabel: string;
  text: string;
}

export interface FeedbackRound {
  version: number;
  createdAt: string;
  summary: string;
  notes: FeedbackNote[];
}

export interface MetaData {
  schemaVersion: number;
  shortId: string;
  selectedTitleIndex: number;
  titles: string[];
  title: string;
  description: string;
  tags: string[];
  pinnedComment: string;
  analyticsRationale: string;
  agentId: string;
  generatedAt: string;
  clientEdited: boolean;
  regenerationFeedback: string[];
}

export interface AgentPromptInfo {
  shortId: string;
  bundleDir: string;
  videoPath: string;
  contextPath: string;
  outputPath: string;
  prompt: string;
  cliHint: string;
}

export interface AIBrief {
  presetId?: string;
  angleNotes?: string;
  scriptNotes?: string;
  styleChips: string[];
}

export interface BrandProfile {
  nicheAndAudience: string;
  voiceAndTone?: string;
  titleTargetChars: number;
  hookStyles?: string[];
  includeShortsTag: boolean;
  descriptionTemplate?: string;
  bannedPhrases?: string[];
  winningExamples: string[];
  avoidExamples?: string[];
  avoidAndCta?: string;
  analyticsNotes: string;
}

export interface StylePreset {
  id: string;
  name: string;
  description: string;
  hookStyles: string[];
  instructions: string;
}

export interface LearningEntry {
  timestamp: string;
  shortId: string;
  agentId?: string;
  presetId?: string;
  aiSuggestedTitles?: string[];
  finalTitle: string;
  chosenIndex: number;
  clientEdited: boolean;
  reasonTags?: string[];
  regenerationFeedback?: string[];
  finalTags?: string[];
  action: string;
}

export interface BrandBrainState {
  profile: BrandProfile;
  rawMarkdown: string;
  presets: StylePreset[];
  learnings: LearningEntry[];
  skill: SkillStatus;
}

export interface AgentActivityEvent {
  shortId: string;
  stepType: string;
  toolName?: string;
  detail: string;
  conversationId?: string;
  timestamp: string;
}

export interface ShortState {
  schemaVersion: number;
  shortId: string;
  displayName?: string;
  editor: string;
  stage: ShortStage;
  aiStatus: AIStatus;
  latestVersion: number;
  approvedVersion: number;
  versions: VersionInfo[];
  feedbackRounds: FeedbackRound[];
  singleShortConfirmed?: boolean;
  hasDistinctGroups?: boolean;
  aiBrief?: AIBrief;
  lastConversationId?: string;
  meta?: MetaData;
  aiError?: string;
  driveFolderId?: string;
  driveFolderUrl?: string;
  youtubeUrl?: string;
  publishedAt?: string;
  updatedAt: string;
}

export interface LooseFile {
  driveFileId: string;
  name: string;
  editor: string;
  parentId: string;
  sizeBytes: number;
  modifiedTime: string;
  webViewLink?: string;
}

export interface PipelineSnapshot {
  layout: RootLayout;
  drafts: ShortState[];
  toBeUploaded: ShortState[];
  uploaded: ShortState[];
  looseDrafts: LooseFile[];
  lastSyncedAt?: string;
}

export interface PlaybackResult {
  url: string;
  localPath: string;
  cacheHit: boolean;
  fileName: string;
  sizeBytes: number;
}

export interface FeedbackResult {
  state: ShortState;
  copyMessage: string;
}

export interface LocalFileInfo {
  path: string;
  name: string;
  sizeBytes: number;
}

export type OBSItemStatus =
  | 'synced'
  | 'local_only'
  | 'drive_only'
  | 'modified'
  | 'conflict'
  | 'active';

export type OBSFolderPin = '' | '2way' | 'drive_only' | 'local_only';

export type OBSFolderStatus = 'synced' | 'out_of_sync' | 'drive_only' | 'local_only';

export type OBSConflictResolution = '' | 'replace' | 'keep_both' | 'skip';

export type OBSTrashTarget = 'local' | 'drive' | 'both';

export interface OBSClipItem {
  key: string;
  sessionDate: string;
  fileName: string;
  kind: string; // "video" | "notes"
  sourcePath?: string;
  rootPath?: string;
  organizedPath?: string;
  atRoot: boolean;
  localExists: boolean;
  driveExists: boolean;
  isActiveWriter: boolean;
  localSizeBytes: number;
  driveSizeBytes: number;
  sizeBytes: number;
  modifiedAt: string;
  modifiedUnix: number;
  status: OBSItemStatus;
  driveFolderId?: string;
  driveFileId?: string;
  driveUrl?: string;
  thumbnailUrl?: string;
  syncedAt?: string;
  noteError?: string;
  canUpload: boolean;
  canDownload: boolean;
  canRename: boolean;
  canTrash: boolean;
}

export interface OBSSessionGroup {
  sessionDate: string;
  driveFolderId?: string;
  driveUrl?: string;
  pin: OBSFolderPin;
  folderStatus: OBSFolderStatus;
  autoExpanded: boolean;
  outOfSyncCount: number;
  localOnlyCount: number;
  driveOnlyCount: number;
  modifiedCount: number;
  conflictCount: number;
  activeCount: number;
  syncedCount: number;
  openRootCount: number;
  freeableLocalCount: number;
  freeableLocalBytes: number;
  freeableDriveCount: number;
  freeableDriveBytes: number;
  items: OBSClipItem[];
}

export interface OBSScanState {
  localDir: string;
  driveFolderId: string;
  driveFolderName: string;
  organizeLocal: boolean;
  driveScanned: boolean;
  currentSessionDate: string;
  lastSyncedAt?: string;
  openRootCount: number;
  pushLocalCount?: number;
  pullDriveCount?: number;
  outOfSyncCount: number;
  localOnlyCount: number;
  driveOnlyCount: number;
  modifiedCount: number;
  conflictCount: number;
  activeCount: number;
  syncedCount: number;
  freeableLocalCount: number;
  freeableLocalBytes: number;
  scanError?: string;
  sessions: OBSSessionGroup[];
}

export interface OBSConflictItem {
  key: string;
  sessionDate: string;
  fileName: string;
  localSizeBytes: number;
  driveSizeBytes: number;
  driveFileId: string;
  reason: string;
}

export interface OBSActionResult {
  state: OBSScanState;
  needsConfirm?: boolean;
  confirmReason?: 'drive_collision' | 'overwrite_local' | 'pin_drive_only_unbacked' | 'pin_local_only_remote' | string;
  message?: string;
  conflicts?: OBSConflictItem[];
  warnings?: string[];
}

export interface OBSMigrationInfo {
  oldDriveFolderId: string;
  entryCount: number;
  pinCount: number;
  hasData: boolean;
}

export interface OBSFreeUpResult {
  state: OBSScanState;
  freedCount: number;
  freedBytes: number;
  pinnedDates?: string[];
  warnings?: string[];
}

export interface AssetItem {
  key: string;
  relDir: string;
  fileName: string;
  previewKind: 'image' | 'video' | 'audio' | 'font' | 'text' | 'pdf' | 'zip' | 'binary' | 'google_doc' | string;
  mimeType: string;
  localPath?: string;
  localExists: boolean;
  driveExists: boolean;
  isGoogleDoc?: boolean;
  isActiveWriter: boolean;
  localSizeBytes: number;
  driveSizeBytes: number;
  sizeBytes: number;
  modifiedAt: string;
  modifiedUnix: number;
  status: 'synced' | 'local_only' | 'drive_only' | 'modified' | 'conflict' | 'active' | 'google_doc' | string;
  driveFolderId?: string;
  driveFileId?: string;
  driveUrl?: string;
  thumbnailUrl?: string;
  syncedAt?: string;
  noteError?: string;
  canUpload: boolean;
  canDownload: boolean;
  canRename: boolean;
  canTrash: boolean;
  canCategorize: boolean;
}

export interface AssetFolderGroup {
  relPath: string;
  displayName: string;
  depth: number;
  isDrafts: boolean;
  isRoot: boolean;
  localExists?: boolean;
  driveFolderId?: string;
  driveUrl?: string;
  pin: OBSFolderPin;
  effectivePin: OBSFolderPin;
  inheritedFrom?: string;
  folderStatus: OBSFolderStatus;
  autoExpanded: boolean;
  outOfSyncCount: number;
  localOnlyCount: number;
  driveOnlyCount: number;
  modifiedCount: number;
  conflictCount: number;
  activeCount: number;
  syncedCount: number;
  freeableLocalCount: number;
  freeableLocalBytes: number;
  freeableDriveCount: number;
  freeableDriveBytes: number;
  items: AssetItem[];
}

export interface AssetsScanState {
  localDir: string;
  driveFolderId: string;
  driveFolderName: string;
  driveScanned: boolean;
  lastSyncedAt?: string;
  pushLocalCount: number;
  pullDriveCount: number;
  outOfSyncCount: number;
  localOnlyCount: number;
  driveOnlyCount: number;
  modifiedCount: number;
  conflictCount: number;
  activeCount: number;
  syncedCount: number;
  draftsCount: number;
  draftsNewDriveCount: number;
  freeableLocalCount: number;
  freeableLocalBytes: number;
  categories: string[];
  scanError?: string;
  drafts: AssetFolderGroup[];
  folders: AssetFolderGroup[];
}

export interface AssetConflictItem {
  key: string;
  relDir: string;
  fileName: string;
  localSizeBytes: number;
  driveSizeBytes: number;
  driveFileId: string;
  reason: string;
}

export interface AssetsActionResult {
  state: AssetsScanState;
  needsConfirm?: boolean;
  confirmReason?: string;
  message?: string;
  conflicts?: AssetConflictItem[];
  warnings?: string[];
}

export interface AssetsFreeUpResult {
  state: AssetsScanState;
  freedCount: number;
  freedBytes: number;
  pinnedPaths?: string[];
  warnings?: string[];
}

export interface AssetPreviewData {
  key: string;
  fileName: string;
  previewKind: string;
  mimeType: string;
  url?: string;
  text?: string;
  zipEntries?: string[];
  localPath?: string;
  driveUrl?: string;
  sizeBytes: number;
}

export interface OrganizeDraftProposal {
  itemKey: string;
  fileName: string;
  relDir: string;
  status: string;
  localPath?: string;
  previewUrl?: string;
  width?: number;
  height?: number;
  sizeBytes: number;
  isDuplicate: boolean;
  duplicateOf?: string;
  action: 'move' | 'skip' | 'trash_duplicate' | string;
  description: string;
  targetCategory: string;
  createFolder: boolean;
  newFileName: string;
  reason: string;
}

export interface OrganizeDraftPlan {
  summary: string;
  existingCategories: string[];
  proposals: OrganizeDraftProposal[];
  warnings?: string[];
}

export interface OrganizeApplyItem {
  itemKey: string;
  action: string;
  targetCategory: string;
  newFileName: string;
}

export interface OrganizeApplyResult {
  state: AssetsScanState;
  movedCount: number;
  trashedCount: number;
  skippedCount: number;
  createdFolders?: string[];
  message: string;
  warnings?: string[];
}

export interface OrganizeProgressItem {
  itemKey: string;
  fileName: string;
  status: 'pending' | 'checking' | 'done' | 'duplicate' | string;
  detail?: string;
}

export interface OrganizeProgress {
  taskId?: string;
  stage: 'scanning' | 'hashing' | 'analyzing' | 'complete' | 'cancelled' | 'error' | string;
  message: string;
  currentItem?: string;
  currentTool?: string;
  doneCount: number;
  totalCount: number;
  batchIndex?: number;
  batchTotal?: number;
  elapsedSec: number;
  items?: OrganizeProgressItem[];
}

export interface CacheStats {
  totalBytes: number;
  fileCount: number;
  uploadedBytes: number;
  previewBytes: number;
  draftsBytes: number;
  toBeUploadedBytes: number;
  maxBytes: number;
}

export interface CacheClearResult {
  scope: 'uploaded_and_previews' | 'all' | string;
  removedCount: number;
  freedBytes: number;
  skippedCount: number;
  remaining: CacheStats;
}

export interface UpdateInfo {
  currentVersion: string;
  latestVersion: string;
  tagName: string;
  releaseName: string;
  releaseNotes: string;
  releaseUrl: string;
  publishedAt: string;
  assetName: string;
  assetUrl: string;
  assetSize: number;
  sha256Url?: string;
  updateAvailable: boolean;
  canSelfUpdate: boolean;
  exePath?: string;
  updatesDir?: string;
  checkedAt: string;
  error?: string;
}

export type StudioSessionStatus =
  | 'idle'
  | 'running'
  | 'waiting_input'
  | 'completed'
  | 'stopped'
  | 'error';

export interface StudioWorkflowPreset {
  id: string;
  name: string;
  description: string;
  defaultSkill?: string;
  badge?: string;
}

export interface StudioSubPhaseNode {
  id: string;
  title: string;
  status: 'pending' | 'active' | 'completed' | 'skipped' | string;
  note?: string;
}

export interface StudioPhaseNode {
  id: string;
  title: string;
  status: 'pending' | 'active' | 'completed' | 'skipped' | string;
  summary?: string;
  subPhases?: StudioSubPhaseNode[];
}

export interface StudioPulseEvent {
  kind: string;
  detail: string;
  toolName?: string;
  timestamp: string;
}

export interface StudioPermissionRequest {
  rule: string;
  toolName?: string;
  serverName?: string;
  mcpToolName?: string;
  reason: string;
  status: 'pending' | 'allowed_session' | 'allowed_always' | 'denied' | string;
  requestedAt: string;
}

export interface StudioPulseState {
  understanding: string;
  doing: string;
  next: string;
  currentTool?: string;
  updatedAt?: string;
  recentEvents?: StudioPulseEvent[];
}

export interface StudioQuestionOption {
  id: string;
  label: string;
  hint?: string;
  recommended?: boolean;
}

export interface StudioQuestionItem {
  id: string;
  prompt: string;
  detail?: string;
  kind: 'single' | 'multi' | 'text' | string;
  multiSelect?: boolean;
  allowWriteIn: boolean;
  placeholder?: string;
  options?: StudioQuestionOption[];
}

export interface StudioSelectedAssetItem {
  id: string;
  phaseId?: string;
  name: string;
  key?: string;
  localPath: string;
  driveFileId?: string;
  role: string;
  purpose: string;
  previewUrl?: string;
  source?: string;
  locked?: boolean;
}

export interface StudioBlueprintLayer {
  order: number;
  phaseId?: string;
  name: string;
  role: string;
  text?: string;
  sourcePath?: string;
  previewUrl?: string;
  fontSpec?: string;
  treatment?: string;
  locked?: boolean;
}

export interface StudioOutputItem {
  id: string;
  phaseId?: string;
  kind: 'copy' | 'markdown' | 'image' | 'file' | string;
  title: string;
  subtitle?: string;
  content?: string;
  localPath?: string;
  previewUrl?: string;
  badge?: string;
  locked?: boolean;
}

export interface StudioUIAction {
  id: string;
  phaseId?: string;
  label: string;
  kind: 'open_photopea' | 'open_path' | 'open_url' | 'approve_gate' | 'restart_phase' | 'custom' | string;
  target?: string;
  description?: string;
}

export interface StudioRightPaneState {
  title: string;
  subtitle?: string;
  linkedPhaseIds?: string[];
  joinedTabTitle?: string;
  selectedAssets?: StudioSelectedAssetItem[];
  blueprintLayers?: StudioBlueprintLayer[];
  outputs?: StudioOutputItem[];
  actions?: StudioUIAction[];
}

export interface StudioTurnAttachment {
  key?: string;
  name: string;
  localPath: string;
  relDir?: string;
  source: string;
  role?: string;
  category?: string;
  previewKind?: string;
  previewUrl?: string;
}

export interface StudioAnswerSubmission {
  questionId: string;
  prompt?: string;
  optionIds?: string[];
  optionTexts?: string[];
  writeIn?: string;
}

export interface StudioBlueprintSlotSpec {
  key: string;
  label: string;
  placeholder: string;
  acceptsAsset: boolean;
  defaultRole?: string;
}

export interface StudioBlueprintArchetype {
  id: string;
  name: string;
  description: string;
  aspect: string;
  slots: StudioBlueprintSlotSpec[];
}

export interface StudioBlueprintItemResult {
  itemId: string;
  status: 'pending' | 'adapted' | 'generated' | 'used_as_is' | 'flagged' | string;
  resultPath?: string;
  resultPreviewUrl?: string;
  summary?: string;
  origin?: 'user' | 'ai' | string;
  sourcePath?: string;
  sourceName?: string;
  role?: string;
  mode?: string;
  purpose?: string;
  parentItemId?: string;
}

export interface StudioBlueprintItem {
  id: string;
  sourcePath: string;
  sourceName: string;
  sourcePreviewUrl?: string;
  role:
    | 'auto'
    | 'hero'
    | 'background'
    | 'logo'
    | 'text_plate'
    | 'font_style'
    | 'badge'
    | 'signature'
    | 'scrim'
    | 'overlay'
    | 'layout_reference'
    | 'mood_reference'
    | string;
  mode: string;
  tweaks?: string[];
  customText?: string;
  placement?: string;
  note?: string;
  purpose?: string;
  origin?: 'user' | 'ai' | string;
  createdByTurn?: number;
  parentItemId?: string;
  locked?: boolean;
  result?: StudioBlueprintItemResult;
}

export interface StudioBlueprintInput {
  compositionStyle?: string;
  items?: StudioBlueprintItem[];
}

export interface StudioCreativeBrief {
  energy?: '' | 'clean' | 'bold' | 'high-click' | string;
  thumbText?: '' | 'short' | 'none' | string;
}

export interface StudioSubmitTurnRequest {
  sessionId: string;
  writeIn: string;
  answers?: StudioAnswerSubmission[];
  attachments?: StudioTurnAttachment[];
  blueprint?: StudioBlueprintInput | null;
  brief?: StudioCreativeBrief | null;
}

export interface StudioCheckpoint {
  id: string;
  branchId: string;
  index: number;
  createdAt: string;
  phaseId?: string;
  subPhaseId?: string;
  turnSummary: string;
  userWriteIn?: string;
  submittedAnswers?: StudioAnswerSubmission[];
  attachments?: StudioTurnAttachment[];
  pulseSnapshot: StudioPulseState;
  phasesSnapshot?: StudioPhaseNode[];
  questionsSnapshot?: StudioQuestionItem[];
  rightPaneSnapshot: StudioRightPaneState;
  contextSnapshot?: Record<string, unknown>;
}

export interface StudioSession {
  id: string;
  title: string;
  workflowId: string;
  createdAt: string;
  updatedAt: string;
  status: StudioSessionStatus | string;
  activeBranchId: string;
  phases?: StudioPhaseNode[];
  activePhaseId?: string;
  activeSubPhaseId?: string;
  turnSummary?: string;
  pulse: StudioPulseState;
  pendingQuestions?: StudioQuestionItem[];
  rightPane: StudioRightPaneState;
  blueprint?: StudioBlueprintInput | null;
  brief?: StudioCreativeBrief | null;
  context?: Record<string, unknown>;
  excludedAssets?: string[];
  checkpoints?: StudioCheckpoint[];
  allowedPermissions?: string[];
  pendingPermissions?: StudioPermissionRequest[];
  lastError?: string;
}

export interface StudioPhotopeaStatus {
  running: boolean;
  canvasReady: boolean;
  port?: number;
  url?: string;
  wsUrl?: string;
  shimConfigured: boolean;
  shimPath?: string;
  error?: string;
}

export interface PhotopeaActivityEntry {
  id: string;
  op: string;
  detail: string;
  status: 'running' | 'done' | 'error' | string;
  startedAt: string;
  durationMs: number;
  error?: string;
}

export type PhotopeaBridgeState =
  | 'unloaded'
  | 'connecting'
  | 'connected'
  | 'disconnected'
  | 'replaced';

export interface StudioLocalFileEntry {
  name: string;
  path: string;
  isDir: boolean;
  sizeBytes: number;
  modifiedAt: string;
  previewKind: string;
  previewUrl?: string;
}

export interface StudioLocalBrowseResult {
  dir: string;
  parentDir?: string;
  entries: StudioLocalFileEntry[];
  error?: string;
}

export type NoteStatus = 'draft' | 'ready' | 'used';
export type NoteSyncStatus = 'synced' | 'local_only' | 'drive_only' | 'modified' | 'conflict';
export type NoteSectionPin = '' | '2way' | 'drive_only' | 'local_only';
export type NoteTrashTarget = 'local' | 'drive' | 'both';

export interface NoteCopyBlock {
  label: string;
  value: string;
}

export interface NoteImage {
  fileName: string;
  localPath?: string;
  previewUrl?: string;
  sizeBytes: number;
  modifiedAt?: string;
  driveFileId?: string;
  localExists: boolean;
  driveExists: boolean;
  status: NoteSyncStatus;
  isCover: boolean;
}

export interface NoteSection {
  name: string;
  displayName: string;
  isDefault: boolean;
  localExists: boolean;
  driveFolderId?: string;
  driveUrl?: string;
  pin: NoteSectionPin;
  noteCount: number;
  outOfSyncCount: number;
}

export interface NoteCard {
  id: string;
  section: string;
  folderName: string;
  localDir?: string;
  noteFilePath?: string;
  driveFolderId?: string;
  driveUrl?: string;
  title: string;
  context?: string;
  status: NoteStatus;
  dateTime: string;
  createdAt?: string;
  updatedAt?: string;
  coverImage?: string;
  coverUrl?: string;
  images?: NoteImage[];
  bodyMarkdown: string;
  snippet?: string;
  copyBlocks?: NoteCopyBlock[];
  sessionId?: string;
  pin: NoteSectionPin;
  effectivePin: NoteSectionPin;
  inheritedFrom?: string;
  syncStatus: NoteSyncStatus;
  outOfSyncFiles: number;
  hasLocal: boolean;
  hasDrive: boolean;
}

export interface NotesScanState {
  localDir: string;
  localExists: boolean;
  driveFolderId?: string;
  driveFolderName?: string;
  driveConnected: boolean;
  driveUrl?: string;
  scannedAt: string;
  lastSyncedAt?: string;
  sections: NoteSection[];
  notes: NoteCard[];
  totalNotes: number;
  usedCount: number;
  outOfSyncCount: number;
  localOnlyCount: number;
  driveOnlyCount: number;
  modifiedCount: number;
  error?: string;
}

export interface NotesCreateRequest {
  section: string;
  title: string;
  context?: string;
  status?: NoteStatus;
  bodyMarkdown?: string;
  sessionId?: string;
  dateTime?: string;
  attachImagePaths?: string[];
}

export interface NotesSaveRequest {
  id: string;
  title: string;
  context?: string;
  status: NoteStatus;
  coverImage?: string;
  bodyMarkdown: string;
  sessionId?: string;
}

export interface NotesActionResult {
  action: string;
  succeeded: number;
  skipped: number;
  failed: number;
  message: string;
  details?: string[];
  state: NotesScanState;
}

export interface AILayoutSpec {
  id: string;
  name: string;
  description: string;
  bestFor: string[];
  protocolSkillKey?: string;
  available: boolean;
}

export interface CustomWorkflowPhase {
  id: string;
  title: string;
}

export interface CustomWorkflowOption {
  id: string;
  label: string;
  hint?: string;
  recommended?: boolean;
}

export interface CustomWorkflowSpec {
  id: string;
  slug: string;
  name: string;
  description: string;
  badge?: string;
  layoutId: string;
  starterPrompt?: string;
  starterPlaceholder?: string;
  starterOptions?: CustomWorkflowOption[];
  phases?: CustomWorkflowPhase[];
  createdAt?: string;
  updatedAt?: string;
}

export type SkillStudioKind = 'builtin' | 'custom' | 'external';

export interface SkillRecommendation {
  id: string;
  title: string;
  rationale: string;
  suggestedAction: 'update_skill' | 'create_skill' | 'extend_existing' | string;
  targetSkillKey?: string;
  draftPrompt: string;
}

export interface SessionFinding {
  sessionId: string;
  sessionTitle: string;
  signalType: 'frustration' | 'flow_change' | 'removal' | 'stop' | 'error' | 'repeat_pattern' | string;
  evidence: string;
  recommendation: string;
}

export type SkillStudioConvoMode = 'chat' | 'draft' | 'session_audit' | 'discover_sessions';

export interface SkillStudioConvoMessage {
  id: string;
  role: 'user' | 'assistant' | string;
  mode: SkillStudioConvoMode | string;
  text: string;
  timestamp: string;
  recommendations?: SkillRecommendation[];
  sessionFindings?: SessionFinding[];
  draft?: SkillAuthorDraft;
  draftApplied?: boolean;
}

export interface SkillStudioConvoThread {
  threadKey: string;
  skillKey?: string;
  headConversationId?: string;
  messages: SkillStudioConvoMessage[];
  updatedAt?: string;
}

export interface SkillStudioRecord {
  key: string;
  kind: SkillStudioKind;
  slug: string;
  name: string;
  description: string;
  filePath: string;
  agentDirName?: string;
  agentInstalledPath?: string;
  agentSynced: boolean;
  isCustomized: boolean;
  markdown: string;
  builtinDefaultMarkdown?: string;
  sessionCount: number;
  workflow?: CustomWorkflowSpec;
}

export interface SkillStudioState {
  layouts: AILayoutSpec[];
  skills: SkillStudioRecord[];
  threads?: Record<string, SkillStudioConvoThread>;
  totalStudioSessions: number;
  agentSkillsRoot?: string;
}

export interface SaveSkillStudioRequest {
  key?: string;
  kind: SkillStudioKind;
  slug: string;
  name: string;
  description: string;
  badge?: string;
  layoutId: string;
  starterPrompt?: string;
  starterPlaceholder?: string;
  starterOptions?: CustomWorkflowOption[];
  phases?: CustomWorkflowPhase[];
  markdown: string;
  syncToAgent: boolean;
}

export interface SaveSkillStudioResult {
  state: SkillStudioState;
  savedKey: string;
}

export interface SkillStudioConvoRequest {
  threadKey: string;
  skillKey?: string;
  mode: SkillStudioConvoMode;
  message: string;
  currentMarkdown?: string;
  preferredLayoutId?: string;
}

export interface SkillAuthorRequest {
  skillKey?: string;
  goalPrompt: string;
  currentMarkdown?: string;
  preferredLayoutId?: string;
}

export interface SkillAuthorDraft {
  slug: string;
  name: string;
  description: string;
  recommendedLayoutId: string;
  layoutRationale: string;
  badge?: string;
  starterPrompt?: string;
  starterPlaceholder?: string;
  starterOptions?: CustomWorkflowOption[];
  phases?: CustomWorkflowPhase[];
  markdown: string;
  summary: string;
}

export interface ClipVideoSource {
  id: string;
  url: string;
  title: string;
  channel?: string;
  durationSec?: number;
  thumbnailUrl?: string;
  publishedAt?: string;
  embedAllowed: boolean;
  ingestStatus: 'pending' | 'ingesting' | 'ready' | 'error' | string;
  ingestError?: string;
  hasTranscript: boolean;
  hasComments: boolean;
  commentsCount?: number;
  hasAudioPeaks: boolean;
  summary?: string;
  addedAt: string;
  analyzedAt?: string;
}

export interface ClipWordTiming {
  word: string;
  startSec: number;
  endSec: number;
  confidence?: number;
}

export interface CaptionExpression {
  emotion?: string;
  rationale?: string;
  fontFamily?: string;
  fontWeight?: number;
  italic?: boolean;
  textCase?: string;
  pixelSize?: number;
  letterSpacing?: number;
  lineHeight?: number;
  color?: string;
  outlineColor?: string;
  outlineWidth?: number;
  shadowStyle?: string;
  shadowColor?: string;
  accentRule?: string;
  accentColor?: string;
  highlightPill?: boolean;
  highlightColor?: string;
  rotation?: number;
  scalePeak?: number;
  opacity?: number;
  yOffsetPct?: number;
  animIn?: string;
  animOut?: string;
  multiline?: boolean;
}

export interface ClipCaptionLine {
  id: string;
  startSec: number;
  endSec: number;
  speaker: string;
  text: string;
  unclear?: boolean;
  emojis?: string[];
  confidence?: number;
  words?: ClipWordTiming[];
  effect?: string;
  placement?: string;
  emotion?: string;
  multiline?: boolean;
  staticColor?: string;
  staticAccentColor?: string;
  expression?: CaptionExpression | null;
}

export interface ClipItem {
  id: string;
  videoId: string;
  title: string;
  startSec: number;
  endSec: number;
  order: number;
  tags?: string[];
  reason?: string;
  source: 'ai' | 'manual' | string;
  status: 'candidate' | 'kept' | 'downloaded' | string;
  captionStatus: 'none' | 'whisper' | 'ready' | 'used' | string;
  verification: 'unverified' | 'verified' | 'sarcasm_or_meme' | 'false_claim' | string;
  verificationNote?: string;
  commentRefs?: string[];
  videoFileName?: string;
  videoPreviewUrl?: string;
  srtFileName?: string;
  captionFileName?: string;
  speakerAliases?: Record<string, string>;
  lines?: ClipCaptionLine[];
  createdAt: string;
  updatedAt: string;
}

export interface ClipChatMessage {
  id: string;
  role: 'user' | 'assistant' | 'system' | string;
  text: string;
  timestamp: string;
  eventTag?: string;
}

export interface ClipScoutPulse {
  understanding?: string;
  doing?: string;
  next?: string;
}

export interface ClipScoutOption {
  id: string;
  label: string;
  hint?: string;
  recommended?: boolean;
}

export interface ClipScoutQuestion {
  id: string;
  prompt: string;
  multiSelect?: boolean;
  options?: ClipScoutOption[];
}

export interface ClipProject {
  id: string;
  folderName: string;
  localDir?: string;
  title: string;
  goal?: string;
  createdAt: string;
  updatedAt: string;
  driveFolderId?: string;
  driveUrl?: string;
  syncStatus: 'synced' | 'local_only' | 'drive_only' | 'modified' | 'conflict' | string;
  hasLocal: boolean;
  hasDrive: boolean;
  headConversationId?: string;
  pendingEvents?: string[];
  pulse?: ClipScoutPulse;
  pendingQuestions?: ClipScoutQuestion[];
  chatLog?: ClipChatMessage[];
  videos?: ClipVideoSource[];
  clips?: ClipItem[];
  speakerAliases?: Record<string, string>;
  contentIdeas?: string[];
}

export interface ClipRef {
  id: string;
  videoId: string;
  title: string;
  startSec: number;
  endSec: number;
  status: string;
  captionStatus: string;
  lineCount: number;
}

export interface ClipProjectSummary {
  id: string;
  folderName: string;
  localDir?: string;
  title: string;
  goal?: string;
  createdAt: string;
  updatedAt: string;
  videoCount: number;
  clipCount: number;
  downloadedCount: number;
  readyCaptionCount: number;
  usedCaptionCount: number;
  driveFolderId?: string;
  driveUrl?: string;
  syncStatus: string;
  hasLocal: boolean;
  hasDrive: boolean;
  clips?: ClipRef[];
}

export interface ClipsScanState {
  localDir: string;
  driveFolderId: string;
  driveFolderName: string;
  driveConnected: boolean;
  lastSyncedAt?: string;
  totalProjects: number;
  outOfSyncCount: number;
  error?: string;
  projects: ClipProjectSummary[];
}

export interface ClipsActionResult {
  action: string;
  succeeded: number;
  skipped: number;
  failed: number;
  message: string;
  details?: string[];
  state: ClipsScanState;
}

export interface ClipScoutTurnResult {
  project: ClipProject;
  assistantReply: string;
  followUpPrompts?: string[];
  clipsChanged: number;
}

export interface ClipToolPaths {
  ytDlp: string;
  ffmpeg: string;
  ffprobe: string;
  jsRuntime?: string;
  jsRuntimePath?: string;
}

export interface WhisperModelSpec {
  name: string;
  label: string;
  sizeLabel: string;
  downloadUrl: string;
  fileName: string;
  notes: string;
}

export interface WhisperStatus {
  installed: boolean;
  binaryPath?: string;
  source?: string;
  modelsDir: string;
  installedModels: string[];
  activeModel: string;
  captionMode: 'whisper_ai' | 'whisper_only' | 'ai_only' | string;
  catalog: WhisperModelSpec[];
}

export interface YtDlpAuthConfig {
  browser: string;
  cookieFile: string;
}

export interface ClipDownloadItem {
  id: string;
  sourceType: 'project_clip' | 'standalone' | string;
  projectId?: string;
  projectTitle?: string;
  clipId?: string;
  videoId: string;
  url: string;
  title: string;
  startSec?: number;
  endSec?: number;
  paddingSec?: number;
  quality?: string;
  concurrentFragments?: number;
  outDir: string;
  outputFile?: string;
  outputPath?: string;
  status: 'queued' | 'downloading' | 'completed' | 'failed' | 'canceled' | string;
  progress: number;
  speed?: string;
  eta?: string;
  detail?: string;
  error?: string;
  forcedStart?: boolean;
  createdAt: string;
  startedAt?: string;
  endedAt?: string;
}

export interface ClipDownloadState {
  maxParallel: number;
  defaultFragments?: number;
  defaultOutDir: string;
  defaultQuality?: string;
  runningCount: number;
  queuedCount: number;
  completedCount: number;
  failedCount: number;
  items: ClipDownloadItem[];
}

export interface BootstrapState {
  version: string;
  baseDir: string;
  settings: Settings;
  agents: AgentStatus[];
  agentsFilePath: string;
  oauth: OAuthStatus;
  skill: SkillStatus;
  brandBrain: BrandBrainState;
  obs: OBSScanState;
  assets: AssetsScanState;
  notes?: NotesScanState;
  clips?: ClipsScanState;
  clipDownloads?: ClipDownloadState;
  whisper?: WhisperStatus;
  skillsSync?: SkillsScanState;
  update?: UpdateInfo;
  tasks: TaskItem[];
  pipeline: PipelineSnapshot;
  studioWorkflows?: StudioWorkflowPreset[];
  studioSessions?: StudioSession[];
  studioPermissions?: string[];
  skillStudio?: SkillStudioState;
  cacheBytes: number;
  logsDir: string;
}

export type EditorFormatMode = '16:9' | '9:16' | '4:3' | '3:4' | '1:1' | (string & {});

export interface EditorClipItem {
  id: string;
  sourcePath: string;
  sourceOrigin: string;
  label: string;
  trimStartSec: number;
  trimEndSec: number;
  durationSec: number;
  transcript: string;
  framingPreset: string;
  width?: number;
  height?: number;
  fps?: number;
  hasAudio?: boolean;
  intelStatus?: '' | 'pending' | 'ready' | 'error';
}

export interface EditorIntelProgressEvent {
  projectId: string;
  clipId: string;
  stage: string;
  status: 'pending' | 'ready' | 'error';
  error?: string;
}

export type EditorExportPreset = '1080p30' | '1080p60' | '1440p60' | 'source';
export type EditorExportQuality = 'fast' | 'balanced' | 'high';
export type EditorExportEngine = 'drift' | 'draft_copy';

export interface EditorExportOptions {
  engine: EditorExportEngine;
  version: number;
  outputPath: string;
  preset: EditorExportPreset;
  quality: EditorExportQuality;
  exportSrt: boolean;
}

export interface EditorExportDefaults {
  defaultOutputPath: string;
  hasDraft: boolean;
  draftPath?: string;
  draftSizeBytes?: number;
  hasDriftProject: boolean;
  driftPath?: string;
  editedManually: boolean;
  preferredCodec?: string;
  hasCaptions: boolean;
  canExport: boolean;
  disabledReason?: string;
  aspect: string;
  clipCount: number;
}

export interface EditorExportResult {
  outputPath: string;
  fileSizeBytes: number;
  width: number;
  height: number;
  fps: number;
  preset: EditorExportPreset;
  quality: EditorExportQuality;
  srtPath?: string;
  srtLineCount?: number;
  engine: EditorExportEngine;
}

export interface EditorExportProgressEvent {
  projectId: string;
  stage: string;
  percent: number;
  line?: string;
  status: 'running' | 'done' | 'error' | 'canceled';
  outputPath?: string;
  srtPath?: string;
  fileSize?: number;
  error?: string;
}

export interface EditorScene {
  id: string;
  title: string;
  clips: EditorClipItem[];
}

export interface EditorNote {
  id: string;
  clipId?: string;
  timestampSec: number;
  durationSec?: number;
  author: string;
  kind: string;
  label?: string;
  text: string;
  assetPath?: string;
  placement?: string;
  scalePct?: number;
  effect?: string;
  removeBg?: boolean;
  origin?: string;
  locked?: boolean;
  zoomScale?: number;
  volume?: number;
  muted?: boolean;
  reason?: string;
  suggestedQuery?: string;
  resolved: boolean;
  createdAt: string;
}

export interface EditorVersionRecord {
  version: number;
  specFile: string;
  draftMp4: string;
  receiptFile: string;
  summary: string;
  createdAt: string;
}

export interface EditorSafeZone {
  topPct: number;
  bottomPct: number;
  rightPct: number;
}

export interface EditorCaptionStyle {
  font: string;
  wordsPerChunk: [number, number];
  yPositionPct: number;
  highlightRule: string;
  primaryColor: string;
  accentColor: string;
  strokePx: number;
  timingOffsetMs: number;
  animationStyle?: string;
}

export interface EditorAudioDefaults {
  targetLufs: number;
  bgmDuckDb: number;
  cutMusicOnPunchline: boolean;
  sfxPalette?: string;
}

export interface EditorStyleConstants {
  aspectRatio: string;
  framingPreset: string;
  safeZone: EditorSafeZone;
  captions: EditorCaptionStyle;
  audio: EditorAudioDefaults;
}

export interface EditorStylePacing {
  targetDurationSec: [number, number];
  avgCutIntervalSec: number;
  deadAirCutMs: number;
  preserveAwkwardSilence: boolean;
  hookPattern: string;
  endingStyle?: string;
  humorLevel?: number;
}

export interface EditorVibePreset {
  memeStyle: string;
  sfxIntensity: string;
  captionBurst: string;
}

export interface EditorStyleProfile {
  version: number;
  id: string;
  source: string;
  label: string;
  sourceUrls?: string[];
  updatedAt: string;
  constants: EditorStyleConstants;
  pacing: EditorStylePacing;
  vibeRules?: Record<string, EditorVibePreset>;
}

export interface EditorStyleImport {
  profileId: string;
  label: string;
  borrow: string[];
  weight: number;
  note?: string;
}

export interface EditorStyleMix {
  base: string;
  imports?: EditorStyleImport[];
}

export interface EditorEditScope {
  cuts: boolean;
  captions: boolean;
  comments: boolean;
  memes: boolean;
  zooms: boolean;
  sfx: boolean;
  bgm: boolean;
}

export interface EditorCaptionBaseline {
  font?: string;
  primaryColor?: string;
  accentColor?: string;
  highlightRule?: string; // 'karaoke' | 'firstWord' | 'none'
  highlightPill?: boolean;
  mainYPositionPct?: number;
  teammateColor?: string;
  teammateSide?: string; // 'sides' | 'off'
}

export interface EditorProject {
  id: string;
  title: string;
  slug: string;
  format: EditorFormatMode;
  brief: string;
  vibe: string;
  scope?: EditorEditScope;
  captionBaseline?: EditorCaptionBaseline;
  scenes: EditorScene[];
  styleMix: EditorStyleMix;
  activeVersion: number;
  versions: EditorVersionRecord[];
  createdAt: string;
  updatedAt: string;
}

export interface EditorLearningEntry {
  ts?: string;
  project: string;
  origin: string;
  vibe: string;
  beat: string;
  kind: string;
  asset?: string;
  action: string;
  swappedFrom?: string;
  retentionDeltaPct?: number;
}

export interface EditorDriftStatus {
  installed: boolean;
  binaryPath?: string;
  source?: string;
  version?: string;
  codecs?: string[];
  preferredCodec?: string;
  detail?: string;
}

export interface EditorImportableClip {
  id: string;
  title: string;
  videoId: string;
  startSec: number;
  endSec: number;
  durationSec: number;
  reason?: string;
  videoFileName?: string;
  localPath?: string;
  localExists: boolean;
  sizeBytes?: number;
  captionStatus?: string;
  captionCount: number;
  lines?: ClipCaptionLine[];
}

export interface EditorChatOption {
  id: string;
  label: string;
  value: string;
  kind: string;
  recommended?: boolean;
}

export interface EditorBGMSuggestion {
  id: string;
  title: string;
  artist?: string;
  source: 'local' | 'incompetech' | 'youtube_audio_library' | string;
  assetPath?: string;
  previewUrl?: string;
  downloadUrl?: string;
  license?: string;
  attributionText?: string;
  durationSec?: number;
  mood?: string;
  reason?: string;
  startOffsetSec?: number;
  volumeDb?: number;
  searchQuery?: string;
}

export interface EditorFreeArchiveTrack {
  id: string;
  title: string;
  artist: string;
  length?: string;
  durationSec: number;
  genre?: string;
  instruments?: string;
  bpm?: number;
  feel?: string;
  description?: string;
  mp3Url: string;
  license: string;
  attributionText: string;
}

export interface EditorCueSuggestion {
  id: string;
  kind: 'gif' | 'meme' | 'cutaway' | 'sfx' | string;
  title: string;
  assetPath?: string;
  timestampSec: number;
  durationSec?: number;
  placement?: string;
  reason?: string;
  suggestedQuery?: string;
}

export interface EditorChatMessage {
  id: string;
  role: 'user' | 'assistant' | 'system' | string;
  text: string;
  options?: EditorChatOption[];
  bgmSuggestions?: EditorBGMSuggestion[];
  cueSuggestions?: EditorCueSuggestion[];
  timestamp: string;
  tag?: string;
}

export interface EditorBGMHistoryItem {
  id: string;
  title: string;
  artist?: string;
  source: 'local' | 'incompetech' | 'youtube_audio_library' | string;
  assetPath?: string;
  previewUrl?: string;
  downloadUrl?: string;
  license?: string;
  attributionText?: string;
  durationSec?: number;
  bpm?: number;
  mood?: string;
  reason?: string;
  volumeDb?: number;
  searchQuery?: string;
  addedAt?: string;
}

export interface EditorBGMSegment {
  startSec: number;
  endSec: number;
  path: string;
  name?: string;
  volumeDb: number;
  startOffsetSec?: number;
  license?: string;
  attributionText?: string;
  artist?: string;
  source?: string;
}

export interface EditorBGMConfig {
  path?: string;
  name?: string;
  volumeDb: number;
  enabled: boolean;
  notes?: string;
  license?: string;
  attributionText?: string;
  artist?: string;
  source?: string;
  autoDuck?: boolean;
  duckDepthDb?: number;
  cutOnPunchline?: boolean;
  startOffsetSec?: number;
  integratedLufs?: number;
  segments?: EditorBGMSegment[];
}

export interface EditorDirectorState {
  understanding?: string;
  doing?: string;
  next?: string;
  bgmRecommendation?: string;
}

export interface EditorDraftStatus {
  driftPath?: string;
  driftModTime?: string;
  draftPath?: string;
  draftModTime?: string;
  stale: boolean;
  editedManually: boolean;
  reason?: string;
}

export interface EditorCaptionProgressEvent {
  projectId: string;
  clipId: string;
  action: 'generate' | 'sync' | 'polish_text' | 'fix_unclear' | string;
  phase: 'analyzing' | 'planning' | 'done' | 'error' | 'canceled' | string;
  stage?: string;
  percent?: number;
  startedAt?: string;
  detail: string;
  stepIndex?: number;
  totalSteps?: number;
  lineCount?: number;
  lines?: ClipCaptionLine[];
  error?: string;
  timestamp: string;
}

export interface EditorProgressEvent {
  projectId: string;
  taskId?: string;
  stepType: string;
  toolName?: string;
  detail: string;
  understanding?: string;
  doing?: string;
  next?: string;
  stepIndex?: number;
  totalSteps?: number;
  phase?: string;
  timestamp: string;
}

export interface EditorBriefTurnResult {
  messages: EditorChatMessage[];
  project: EditorProject;
  notes?: EditorNote[];
  renderedUrl?: string;
  taskId?: string;
  pulse?: EditorDirectorState;
}

export interface EditorLiveContext {
  playheadSec?: number;
  durationSec?: number;
  selectedTimelineClipId?: string;
}
