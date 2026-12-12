import type {
  AgentStatus,
  BootstrapState,
  OAuthStatus,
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
  pickCacheDir: (): Promise<Settings> => getApp().PickCacheDir(),
  importClientSecretDialog: (): Promise<OAuthStatus> => getApp().ImportClientSecretDialog(),
  importClientSecretJSON: (raw: string): Promise<OAuthStatus> =>
    getApp().ImportClientSecretJSON(raw),
  listAgents: (): Promise<AgentStatus[]> => getApp().ListAgents(),
  reloadAgents: (): Promise<AgentStatus[]> => getApp().ReloadAgents(),
  installCoreSkill: (): Promise<SkillStatus> => getApp().InstallCoreSkill(),
  readChannelProfile: (): Promise<string> => getApp().ReadChannelProfile(),
  saveChannelProfile: (content: string): Promise<void> => getApp().SaveChannelProfile(content),
  openAgentsFile: (): Promise<void> => getApp().OpenAgentsFile(),
  openSkillDir: (): Promise<void> => getApp().OpenSkillDir(),
  openLogsDir: (): Promise<void> => getApp().OpenLogsDir(),
  listTasks: (): Promise<TaskItem[]> => getApp().ListTasks(),
  cancelTask: (id: string): Promise<boolean> => getApp().CancelTask(id),
  minimizeWindow: (): Promise<void> => getApp().MinimizeWindow(),
  toggleMaximizeWindow: (): Promise<void> => getApp().ToggleMaximizeWindow(),
  closeWindow: (): Promise<void> => getApp().CloseWindow(),
};
