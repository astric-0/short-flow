export type ThemeMode = 'light' | 'dark' | 'black' | 'purple';

export type NavSection = 'setup' | 'drafts' | 'to_be_uploaded' | 'uploaded';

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

export type TaskKind = 'sync' | 'cache' | 'agent' | 'update';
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

export interface BootstrapState {
  version: string;
  baseDir: string;
  settings: Settings;
  agents: AgentStatus[];
  agentsFilePath: string;
  oauth: OAuthStatus;
  skill: SkillStatus;
  tasks: TaskItem[];
  logsDir: string;
}
