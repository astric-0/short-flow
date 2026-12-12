export type ThemeMode = 'light' | 'dark' | 'black' | 'purple';

export type NavSection = 'setup' | 'drafts' | 'to_be_uploaded' | 'uploaded';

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
  agentModels: Record<string, string>;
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
  available: boolean;
  resolvedCommand?: string;
}

export interface OAuthStatus {
  hasClientSecret: boolean;
  hasToken: boolean;
  clientIdPreview?: string;
  clientSecretPath: string;
  tokenPath: string;
}

export interface SkillStatus {
  coreSkillPath: string;
  agentSkillPath: string;
  agentSkillInstalled: boolean;
  channelProfilePath: string;
  learningsPath: string;
  learningsCount: number;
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

export interface BootstrapState {
  version: string;
  baseDir: string;
  settings: Settings;
  agents: AgentStatus[];
  agentsFilePath: string;
  oauth: OAuthStatus;
  skill: SkillStatus;
  tasks: TaskItem[];
  pipeline: PipelineSnapshot;
  cacheBytes: number;
  logsDir: string;
}
