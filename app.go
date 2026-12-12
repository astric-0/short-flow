package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"short-flow/internal/logs"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"short-flow/internal/window"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const AppVersion = "0.1.0-dev"

// BootstrapState is the initial snapshot loaded by the React UI on startup.
type BootstrapState struct {
	Version        string              `json:"version"`
	BaseDir        string              `json:"baseDir"`
	Settings       store.Settings      `json:"settings"`
	Agents         []store.AgentStatus `json:"agents"`
	AgentsFilePath string              `json:"agentsFilePath"`
	OAuth          store.OAuthStatus   `json:"oauth"`
	Skill          store.SkillStatus   `json:"skill"`
	Tasks          []tasks.Task        `json:"tasks"`
	LogsDir        string              `json:"logsDir"`
}

// App is the Wails-bound backend controller for ShortFlow.
type App struct {
	ctx        context.Context
	baseDir    string
	settings   *store.SettingsStore
	agents     *store.AgentStore
	oauth      *store.OAuthStore
	skill      *store.SkillStore
	tasks      *tasks.Tracker
	logs       *logs.Logger
	lookPath   func(string) (string, error)
	pickDir    func(title, defaultDir string) (string, error)
	pickFile   func(title string) (string, error)
	openPath   func(path string) error
	emitEvents func(event string, payload any)
}

type appDeps struct {
	baseDir       string
	agentSkillDir string
	lookPath      func(string) (string, error)
	pickDir       func(title, defaultDir string) (string, error)
	pickFile      func(title string) (string, error)
	openPath      func(path string) error
	emitEvents    func(event string, payload any)
}

// NewApp initializes stores, skills, and task tracking under the default user data directory.
func NewApp() (*App, error) {
	baseDir, err := store.DefaultBaseDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user app dir: %w", err)
	}
	agentSkillDir, _ := store.DefaultAgentSkillDir()
	return newAppWithDeps(appDeps{
		baseDir:       baseDir,
		agentSkillDir: agentSkillDir,
		lookPath:      exec.LookPath,
		openPath:      window.OpenPath,
	})
}

func newAppWithDeps(d appDeps) (*App, error) {
	if d.baseDir == "" {
		return nil, errors.New("baseDir cannot be empty")
	}
	if err := os.MkdirAll(d.baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create app dir %s: %w", d.baseDir, err)
	}
	settingsStore, err := store.NewSettingsStore(d.baseDir)
	if err != nil {
		return nil, err
	}
	agentStore, err := store.NewAgentStore(d.baseDir)
	if err != nil {
		return nil, err
	}
	oauthStore := store.NewOAuthStore(d.baseDir)
	skillStore := store.NewSkillStore(d.baseDir, d.agentSkillDir)
	if _, err := skillStore.EnsureFiles(); err != nil {
		return nil, err
	}

	logger := logs.New(filepath.Join(d.baseDir, "logs"))
	a := &App{
		baseDir:    d.baseDir,
		settings:   settingsStore,
		agents:     agentStore,
		oauth:      oauthStore,
		skill:      skillStore,
		logs:       logger,
		lookPath:   d.lookPath,
		pickDir:    d.pickDir,
		pickFile:   d.pickFile,
		openPath:   d.openPath,
		emitEvents: d.emitEvents,
	}
	if a.lookPath == nil {
		a.lookPath = exec.LookPath
	}
	if a.openPath == nil {
		a.openPath = window.OpenPath
	}
	a.tasks = tasks.NewTracker(func(snapshot []tasks.Task) {
		a.emit("shortflow:tasks", snapshot)
	})
	logger.Info("ShortFlow %s initialized at %s", AppVersion, d.baseDir)
	return a, nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if a.pickDir == nil {
		a.pickDir = func(title, defaultDir string) (string, error) {
			return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
				Title:            title,
				DefaultDirectory: defaultDir,
			})
		}
	}
	if a.pickFile == nil {
		a.pickFile = func(title string) (string, error) {
			return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
				Title: title,
				Filters: []runtime.FileFilter{
					{DisplayName: "Google OAuth JSON (*.json)", Pattern: "*.json"},
				},
			})
		}
	}
	if a.emitEvents == nil {
		a.emitEvents = func(event string, payload any) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, event, payload)
			}
		}
	}
}

func (a *App) shutdown(ctx context.Context) {
	a.logs.Info("ShortFlow shutting down")
}

func (a *App) emit(event string, payload any) {
	if a.emitEvents != nil {
		a.emitEvents(event, payload)
	}
}

// GetBootstrapState returns settings, agent availability, OAuth/Skill status, and active tasks.
func (a *App) GetBootstrapState() BootstrapState {
	return BootstrapState{
		Version:        AppVersion,
		BaseDir:        a.baseDir,
		Settings:       a.settings.Get(),
		Agents:         a.agents.ListStatuses(a.lookPath),
		AgentsFilePath: a.agents.Path(),
		OAuth:          a.oauth.Status(),
		Skill:          a.skill.Status(),
		Tasks:          a.tasks.List(),
		LogsDir:        a.logs.Dir(),
	}
}

// SaveSettings updates user preferences atomically.
func (a *App) SaveSettings(next store.Settings) (store.Settings, error) {
	saved, err := a.settings.Save(next)
	if err != nil {
		a.logs.Error("save settings failed: %v", err)
		return store.Settings{}, err
	}
	return saved, nil
}

// PickCacheDir opens a native folder picker and updates Settings.CacheDir.
func (a *App) PickCacheDir() (store.Settings, error) {
	if a.pickDir == nil {
		return store.Settings{}, errors.New("directory picker unavailable")
	}
	cur := a.settings.Get().CacheDir
	chosen, err := a.pickDir("Select ShortFlow Local Video Cache Folder", cur)
	if err != nil {
		return store.Settings{}, err
	}
	if chosen == "" {
		return a.settings.Get(), nil
	}
	return a.settings.SetCacheDir(chosen)
}

// ImportClientSecretDialog prompts the user to select a Google Desktop OAuth JSON file.
func (a *App) ImportClientSecretDialog() (store.OAuthStatus, error) {
	if a.pickFile == nil {
		return store.OAuthStatus{}, errors.New("file picker unavailable")
	}
	chosen, err := a.pickFile("Select Google Cloud Desktop OAuth client_secret.json")
	if err != nil {
		return store.OAuthStatus{}, err
	}
	if chosen == "" {
		return a.oauth.Status(), nil
	}
	raw, err := os.ReadFile(chosen)
	if err != nil {
		return store.OAuthStatus{}, fmt.Errorf("read %s: %w", chosen, err)
	}
	return a.ImportClientSecretJSON(string(raw))
}

// ImportClientSecretJSON validates and saves a pasted/dropped Google Desktop OAuth JSON payload.
func (a *App) ImportClientSecretJSON(raw string) (store.OAuthStatus, error) {
	st, err := a.oauth.ImportClientSecret([]byte(raw))
	if err != nil {
		a.logs.Warn("import client_secret failed: %v", err)
		return store.OAuthStatus{}, err
	}
	a.logs.Info("imported Google Desktop client_secret.json (%s)", st.ClientIDPreview)
	return st, nil
}

// ListAgents re-checks local PATH availability for configured agents.
func (a *App) ListAgents() []store.AgentStatus {
	return a.agents.ListStatuses(a.lookPath)
}

// ReloadAgents reloads agents.json from disk and returns updated PATH statuses.
func (a *App) ReloadAgents() ([]store.AgentStatus, error) {
	if err := a.agents.Reload(); err != nil {
		return nil, err
	}
	return a.agents.ListStatuses(a.lookPath), nil
}

// InstallCoreSkill writes or updates SKILL.md inside the user's Antigravity skills folder without touching client files.
func (a *App) InstallCoreSkill() (store.SkillStatus, error) {
	st, err := a.skill.InstallCoreToAgentDir()
	if err != nil {
		a.logs.Error("install core skill failed: %v", err)
		return store.SkillStatus{}, err
	}
	a.logs.Info("installed core SKILL.md to %s", st.AgentSkillPath)
	return st, nil
}

// ReadChannelProfile returns the client-owned channel-profile.md text.
func (a *App) ReadChannelProfile() (string, error) {
	return a.skill.ReadChannelProfile()
}

// SaveChannelProfile persists edits to the client-owned channel-profile.md.
func (a *App) SaveChannelProfile(content string) error {
	return a.skill.SaveChannelProfile(content)
}

// OpenAgentsFile opens agents.json in Windows Explorer.
func (a *App) OpenAgentsFile() error {
	return a.openPath(a.agents.Path())
}

// OpenSkillDir opens the ShortFlow skill folder in Windows Explorer.
func (a *App) OpenSkillDir() error {
	return a.openPath(filepath.Dir(a.skill.Status().CoreSkillPath))
}

// OpenLogsDir opens the diagnostic log directory in Windows Explorer.
func (a *App) OpenLogsDir() error {
	_ = os.MkdirAll(a.logs.Dir(), 0o755)
	return a.openPath(a.logs.Dir())
}

// ListTasks returns the current background task snapshot for the title bar.
func (a *App) ListTasks() []tasks.Task {
	return a.tasks.List()
}

// CancelTask cancels a running cancellable background task.
func (a *App) CancelTask(id string) bool {
	return a.tasks.Cancel(id)
}

// MinimizeWindow minimizes the frameless window.
func (a *App) MinimizeWindow() {
	if a.ctx != nil {
		runtime.WindowMinimise(a.ctx)
	}
}

// ToggleMaximizeWindow maximizes or restores the frameless window.
func (a *App) ToggleMaximizeWindow() {
	if a.ctx != nil {
		runtime.WindowToggleMaximise(a.ctx)
	}
}

// CloseWindow closes ShortFlow cleanly.
func (a *App) CloseWindow() {
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

// ShowAndFocus restores and focuses the existing ShortFlow window on second-instance launch.
func (a *App) ShowAndFocus() {
	if a.ctx != nil {
		runtime.WindowUnminimise(a.ctx)
		runtime.Show(a.ctx)
	}
	window.FocusCurrentProcessWindow()
}
