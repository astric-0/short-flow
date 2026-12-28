package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"short-flow/internal/ai"
	assetsync "short-flow/internal/assets"
	"short-flow/internal/cache"
	"short-flow/internal/clips"
	"short-flow/internal/drive"
	"short-flow/internal/editor"
	"short-flow/internal/logs"
	"short-flow/internal/media"
	"short-flow/internal/notes"
	"short-flow/internal/obs"
	"short-flow/internal/pipeline"
	"short-flow/internal/skillsync"
	"short-flow/internal/skillstudio"
	"short-flow/internal/store"
	"short-flow/internal/studio"
	"short-flow/internal/tasks"
	"short-flow/internal/updater"
	"short-flow/internal/window"
	studioserver "short-flow/studio-server"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var AppVersion = "0.12.1"

// BrandBrainState packages structured Brand Profile, format presets, raw markdown, and recent learnings.
type BrandBrainState struct {
	Profile     store.BrandProfile    `json:"profile"`
	RawMarkdown string                `json:"rawMarkdown"`
	Presets     []store.StylePreset   `json:"presets"`
	Learnings   []store.LearningEntry `json:"learnings"`
	Skill       store.SkillStatus     `json:"skill"`
}

// AgentActivityEvent streams live NDJSON progress steps from an active local AI agent run.
type AgentActivityEvent struct {
	ShortID        string `json:"shortId"`
	StepType       string `json:"stepType"`
	ToolName       string `json:"toolName,omitempty"`
	Detail         string `json:"detail"`
	ConversationID string `json:"conversationId,omitempty"`
	Timestamp      string `json:"timestamp"`
}

// BootstrapState is the initial snapshot loaded by the React UI on startup.
type BootstrapState struct {
	Version        string              `json:"version"`
	BaseDir        string              `json:"baseDir"`
	Settings       store.Settings      `json:"settings"`
	Agents         []store.AgentStatus `json:"agents"`
	AgentsFilePath string              `json:"agentsFilePath"`
	OAuth          store.OAuthStatus   `json:"oauth"`
	Skill          store.SkillStatus   `json:"skill"`
	BrandBrain     BrandBrainState     `json:"brandBrain"`
	OBS            obs.ScanState       `json:"obs"`
	Assets         assetsync.ScanState `json:"assets"`
	Notes          notes.ScanState     `json:"notes"`
	Clips          clips.ScanState     `json:"clips"`
	ClipDownloads  clips.DownloadState `json:"clipDownloads"`
	Whisper        clips.WhisperStatus `json:"whisper"`
	SkillsSync     skillsync.ScanState `json:"skillsSync"`
	Update         updater.UpdateInfo  `json:"update"`
	Tasks           []tasks.Task            `json:"tasks"`
	Pipeline        pipeline.Snapshot       `json:"pipeline"`
	StudioWorkflows   []studio.WorkflowPreset `json:"studioWorkflows"`
	StudioSessions    []studio.Session        `json:"studioSessions"`
	StudioPermissions []string                `json:"studioPermissions,omitempty"`
	SkillStudio       skillstudio.StudioState `json:"skillStudio"`
	CacheBytes        int64                   `json:"cacheBytes"`
	LogsDir        string              `json:"logsDir"`
}

// LocalFileInfo describes a local file selected for Google Drive upload.
type LocalFileInfo struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
}

// App is the Wails-bound backend controller for ShortFlow.
type App struct {
	ctx         context.Context
	baseDir     string
	settings    *store.SettingsStore
	agents      *store.AgentStore
	oauth       *store.OAuthStore
	skill       *store.SkillStore
	cache       *cache.Manager
	media       *media.Server
	obs         *obs.Manager
	assets      *assetsync.Manager
	notesMgr     *notes.Manager
	clipsMgr     *clips.Manager
	downloadsMgr *clips.DownloadManager
	skillsMgr    *skillsync.Manager
	skillStudio *skillstudio.Manager
	studio      *studio.Manager
	photopea    *studio.PhotopeaManager
	editorSvc   *editor.Service
	hfStudio    *editor.StudioManager
	updater     *updater.Manager
	pipeline    *pipeline.Service
	tasks       *tasks.Tracker
	logs        *logs.Logger
	lookPath    func(string) (string, error)
	pickDir       func(title, defaultDir string) (string, error)
	pickFile      func(title string) (string, error)
	pickFiles     func(title string) ([]string, error)
	saveFile      func(title, defaultDir, defaultFilename string, filters []runtime.FileFilter) (string, error)
	openPath      func(path string) error
	openBrowser   func(url string) error
	driveClient   func(ctx context.Context) (drive.Client, error)
	agentRunner   ai.Runner
	emitEvents    func(event string, payload any)
	exportMu       sync.Mutex
	exportCancels  map[string]context.CancelFunc
	clipWorkMu     sync.Mutex
	wavLocks       map[string]*sync.Mutex
	captionLocks   map[string]*sync.Mutex
	projectSaveMu  sync.Mutex
	captionMu      sync.Mutex
	captionRunSeq  int64
	captionCancels map[string]captionCancelEntry
}

type captionCancelEntry struct {
	runID  int64
	cancel context.CancelFunc
}

type appDeps struct {
	baseDir       string
	agentSkillDir string
	lookPath      func(string) (string, error)
	pickDir       func(title, defaultDir string) (string, error)
	pickFile      func(title string) (string, error)
	pickFiles     func(title string) ([]string, error)
	saveFile      func(title, defaultDir, defaultFilename string, filters []runtime.FileFilter) (string, error)
	openPath      func(path string) error
	openBrowser   func(url string) error
	driveClient   func(ctx context.Context) (drive.Client, error)
	agentRunner   ai.Runner
	emitEvents    func(event string, payload any)
}

// NewApp initializes stores, cache, media Range server, pipeline service, and task tracker.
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
	skillStatus, err := skillStore.EnsureFiles()
	if err != nil {
		return nil, err
	}
	if skillStatus.AgentSkillInstalled {
		_, _ = skillStore.InstallCoreToAgentDir()
	}

	mediaSrv, err := media.Start()
	if err != nil {
		return nil, fmt.Errorf("start local media server: %w", err)
	}
	initSettings := settingsStore.Get()
	cacheMgr := cache.NewManager(initSettings.CacheDir)
	cacheMgr.SetMaxBytes(int64(initSettings.MaxCacheGB) * 1024 * 1024 * 1024)
	cacheMgr.SetOnEvict(func(p string) {
		mediaSrv.UnregisterByPath(p)
	})
	logger := logs.New(filepath.Join(d.baseDir, "logs"))

	a := &App{
		baseDir:     d.baseDir,
		settings:    settingsStore,
		agents:      agentStore,
		oauth:       oauthStore,
		skill:       skillStore,
		cache:       cacheMgr,
		media:       mediaSrv,
		logs:        logger,
		lookPath:    d.lookPath,
		pickDir:       d.pickDir,
		pickFile:      d.pickFile,
		pickFiles:     d.pickFiles,
		saveFile:      d.saveFile,
		openPath:      d.openPath,
		openBrowser:   d.openBrowser,
		driveClient:   d.driveClient,
		agentRunner:   d.agentRunner,
		emitEvents:    d.emitEvents,
		exportCancels: make(map[string]context.CancelFunc),
	}
	mediaSrv.SetDriveThumbnailHandler(func(ctx context.Context, fileID, hintURL, version string) ([]byte, string, error) {
		cacheRoot := a.settings.Get().CacheDir
		thumbsDir := ""
		if strings.TrimSpace(cacheRoot) != "" {
			thumbsDir = filepath.Join(cacheRoot, "thumbs")
			safeName := fileID
			if version != "" {
				safeName += "_" + version
			}
			safeName = strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(safeName)
			dataPath := filepath.Join(thumbsDir, safeName+".bin")
			metaPath := filepath.Join(thumbsDir, safeName+".mime")
			if raw, err := os.ReadFile(dataPath); err == nil && len(raw) > 0 {
				ct, _ := os.ReadFile(metaPath)
				return raw, strings.TrimSpace(string(ct)), nil
			}
		}
		cli, err := a.driveClient(ctx)
		if err != nil {
			return nil, "", err
		}
		fetcher, ok := cli.(drive.ThumbnailFetcher)
		if !ok {
			return nil, "", errors.New("drive client does not support thumbnails")
		}
		data, ct, err := fetcher.FetchThumbnail(ctx, fileID, hintURL)
		if err != nil {
			return nil, "", err
		}
		if thumbsDir != "" && len(data) > 0 {
			if err := os.MkdirAll(thumbsDir, 0o755); err == nil {
				safeName := fileID
				if version != "" {
					safeName += "_" + version
				}
				safeName = strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(safeName)
				_ = os.WriteFile(filepath.Join(thumbsDir, safeName+".bin"), data, 0o644)
				_ = os.WriteFile(filepath.Join(thumbsDir, safeName+".mime"), []byte(ct), 0o644)
			}
		}
		return data, ct, nil
	})
	if a.lookPath == nil {
		a.lookPath = exec.LookPath
	}
	if a.openPath == nil {
		a.openPath = window.OpenPath
	}
	if a.agentRunner == nil {
		a.agentRunner = ai.NewCLIRunner(a.lookPath, logger)
	}
	if a.driveClient == nil {
		a.driveClient = func(ctx context.Context) (drive.Client, error) {
			return drive.NewClientFromStoreWithHook(ctx, a.oauth, func(st store.OAuthStatus) {
				a.emit("shortflow:oauth", st)
			})
		}
	}
	a.tasks = tasks.NewTracker(func(snapshot []tasks.Task) {
		a.emit("shortflow:tasks", snapshot)
	})
	cacheMgr.SetProtectedFunc(func() map[string]bool {
		prot := make(map[string]bool)
		for _, t := range a.tasks.List() {
			if t.Status != tasks.StatusRunning {
				continue
			}
			if t.ShortID != "" {
				prot[t.ShortID] = true
			}
			if t.Stage == "assets" {
				prot["assets_preview"] = true
			}
			if t.Stage == "obs" {
				prot["obs_preview"] = true
			}
		}
		return prot
	})
	cacheMgr.SetOnChange(func(totalBytes int64) {
		a.emit("shortflow:cache", totalBytes)
	})
	pipeSvc, err := pipeline.NewService(d.baseDir, cacheMgr, mediaSrv, a.tasks)
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	pipeSvc.ConfigureAI(skillStore, a.agentRunner, func(snap pipeline.Snapshot) {
		a.emit("shortflow:pipeline", snap)
	})
	a.pipeline = pipeSvc

	obsMgr, err := obs.NewManager(d.baseDir, a.tasks, logger)
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	obsMgr.ConfigureMedia(cacheMgr, mediaSrv)
	a.obs = obsMgr

	assetsMgr, err := assetsync.NewManager(d.baseDir, cacheMgr, mediaSrv, a.tasks, logger)
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	assetsMgr.ConfigureAI(skillStore, a.agentRunner)
	a.assets = assetsMgr

	notesMgr, err := notes.NewManager(d.baseDir, mediaSrv, logger)
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	_ = notesMgr.EnsureDefaultSections(initSettings.NotesLocalDir)
	a.notesMgr = notesMgr

	clipsMgr, err := clips.NewManager(d.baseDir, mediaSrv, logger)
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	a.clipsMgr = clipsMgr

	defaultDLDir := filepath.Join(initSettings.ClipsLocalDir, "standalone-downloads")
	downloadsMgr, err := clips.NewDownloadManager(
		d.baseDir,
		defaultDLDir,
		a.lookPath,
		func(st clips.DownloadState) {
			a.emit("shortflow:clip-downloads", st)
		},
		func(projectID, clipID, fileName string) {
			if p, mErr := a.clipsMgr.MarkClipDownloaded(a.currentClipsConfig(), projectID, clipID, fileName); mErr == nil {
				a.emitClipProject(p)
				a.emitClips(a.GetClipsScanState())
			}
		},
	)
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	downloadsMgr.SetAuthProvider(func() clips.YtDlpAuthConfig {
		cur := a.settings.Get()
		return clips.YtDlpAuthConfig{
			Browser:    cur.YtDlpCookiesBrowser,
			CookieFile: cur.YtDlpCookiesFile,
		}
	})
	a.downloadsMgr = downloadsMgr

	skillsSyncMgr, err := skillsync.NewManager(d.baseDir, a.tasks, logger, a.lookPath)
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	a.skillsMgr = skillsSyncMgr

	studioMgr, err := studio.NewManager(d.baseDir, a.agentRunner, skillStore, mediaSrv, logger, func(sess studio.Session) {
		a.emit("shortflow:studio-session", sess)
	})
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	ppMgr := studio.NewPhotopeaManager(d.baseDir, "", func() {
		a.emit("shortflow:studio-photopea-wake", map[string]any{"wake": true})
	})
	studioMgr.SetPhotopeaManager(ppMgr)
	a.studio = studioMgr
	a.photopea = ppMgr
	a.ensureHFStudio()
	_, _ = studioserver.EnsureExtracted(d.baseDir)
	mediaSrv.SetQAGridHandler(func(rawPath string) (string, error) {
		clean := filepath.Clean(rawPath)
		cfg := a.settings.Get()
		allowedRoots := []string{d.baseDir, cfg.AssetsLocalDir, cfg.NotesLocalDir, cfg.CacheDir}
		allowedRoots = append(allowedRoots, cfg.ExtraContextDirs...)
		if !isPathWithinAnyRoot(clean, allowedRoots) {
			return "", fmt.Errorf("path %q is outside allowed ShortFlow directories", clean)
		}
		ext := strings.ToLower(filepath.Ext(clean))
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
			return "", fmt.Errorf("unsupported image type %q (expected .png, .jpg, or .jpeg)", ext)
		}
		dst := studio.QAGridOutputPath(clean)
		if err := studio.RenderQAGrid(clean, dst); err != nil {
			return "", err
		}
		return dst, nil
	})

	skillStudioMgr, err := skillstudio.NewManager(d.baseDir, skillStore, a.agentRunner, logger)
	if err != nil {
		_ = mediaSrv.Close()
		return nil, err
	}
	skillStudioMgr.SetSessionsFunc(studioMgr.ListSessions)
	a.skillStudio = skillStudioMgr

	a.editorSvc = editor.NewService(
		filepath.Join(d.baseDir, "editor_projects"),
		filepath.Join(d.baseDir, "skill"),
	)

	a.updater = updater.NewManager(updater.ManagerConfig{
		BaseDir:        d.baseDir,
		CurrentVersion: AppVersion,
		Tracker:        a.tasks,
		Logger:         logger,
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
	if a.pickFiles == nil {
		a.pickFiles = func(title string) ([]string, error) {
			return runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
				Title: title,
				Filters: []runtime.FileFilter{
					{DisplayName: "Video & Media Files", Pattern: "*.mp4;*.mov;*.mkv;*.webm;*.m4v;*.wav;*.mp3;*.png;*.jpg;*.jpeg"},
					{DisplayName: "All Files (*.*)", Pattern: "*.*"},
				},
			})
		}
	}
	if a.saveFile == nil {
		a.saveFile = func(title, defaultDir, defaultFilename string, filters []runtime.FileFilter) (string, error) {
			return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
				Title:            title,
				DefaultDirectory: defaultDir,
				DefaultFilename:  defaultFilename,
				Filters:          filters,
			})
		}
	}
	if a.openBrowser == nil {
		a.openBrowser = func(url string) error {
			if a.ctx == nil {
				return errors.New("app context unavailable")
			}
			runtime.BrowserOpenURL(a.ctx, url)
			return nil
		}
	}
	if a.emitEvents == nil {
		a.emitEvents = func(event string, payload any) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, event, payload)
			}
		}
	}
	if a.updater != nil {
		a.updater.SetQuitFunc(func() {
			if a.ctx != nil {
				runtime.Quit(a.ctx)
			}
		})
		if a.settings.Get().AutoCheckUpdates {
			go func() {
				time.Sleep(2500 * time.Millisecond)
				_, _ = a.CheckForUpdates()
			}()
		}
	}
}

func (a *App) shutdown(ctx context.Context) {
	a.logs.Info("ShortFlow shutting down")
	if a.photopea != nil {
		a.photopea.Stop()
	}
	if a.hfStudio != nil {
		a.hfStudio.Stop()
	}
	if a.media != nil {
		_ = a.media.Close()
	}
}

func (a *App) emit(event string, payload any) {
	if a.emitEvents != nil {
		a.emitEvents(event, payload)
	}
}

func (a *App) baseCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// GetBootstrapState returns settings, agent availability, OAuth/Skill/BrandBrain status, pipeline snapshot, and active tasks.
func (a *App) GetBootstrapState() BootstrapState {
	cacheBytes, _ := a.cache.TotalBytes()
	bb, _ := a.ReadBrandBrain()
	return BootstrapState{
		Version:        AppVersion,
		BaseDir:        a.baseDir,
		Settings:       a.settings.Get(),
		Agents:         a.agents.ListStatuses(a.lookPath),
		AgentsFilePath: a.agents.Path(),
		OAuth:          a.oauth.Status(),
		Skill:          a.skill.Status(),
		BrandBrain:     bb,
		OBS:            a.GetOBSScanState(),
		Assets:         a.GetAssetsScanState(),
		Notes:          a.GetNotesScanState(),
		Clips:          a.GetClipsScanState(),
		ClipDownloads:  a.GetClipDownloads(),
		Whisper:        a.GetWhisperStatus(),
		SkillsSync:      a.GetSkillsScanState(),
		Update:          a.GetUpdateState(),
		Tasks:           a.tasks.List(),
		Pipeline:        a.pipeline.Snapshot(),
		StudioWorkflows:   a.ListStudioWorkflows(),
		StudioSessions:    a.ListStudioSessions(),
		StudioPermissions: a.ListStudioGlobalPermissions(),
		SkillStudio:       a.GetSkillStudioState(),
		CacheBytes:        cacheBytes,
		LogsDir:        a.logs.Dir(),
	}
}

// SaveSettings updates user preferences atomically and enforces updated MaxCacheGB cleanly.
func (a *App) SaveSettings(next store.Settings) (store.Settings, error) {
	saved, err := a.settings.Save(next)
	if err != nil {
		a.logs.Error("save settings failed: %v", err)
		return store.Settings{}, err
	}
	if a.cache != nil {
		a.cache.SetMaxBytes(int64(saved.MaxCacheGB) * 1024 * 1024 * 1024)
		if res, eErr := a.cache.EnforceLimit(); eErr == nil && res.RemovedCount > 0 {
			a.logs.Info("enforced MaxCacheGB (%d GB): freed %d file(s)", saved.MaxCacheGB, res.RemovedCount)
			a.pipeline.RefreshCacheFlags()
		}
		if total, tErr := a.cache.TotalBytes(); tErr == nil {
			a.emit("shortflow:cache", total)
		}
	}
	return saved, nil
}

// SetSidebarCollapsed toggles and persists the icon-only sidebar preference.
func (a *App) SetSidebarCollapsed(collapsed bool) (store.Settings, error) {
	cur := a.settings.Get()
	cur.SidebarCollapsed = collapsed
	return a.SaveSettings(cur)
}

// PickCacheDir opens a native folder picker and updates Settings.CacheDir and the cache manager.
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
	saved, err := a.settings.SetCacheDir(chosen)
	if err != nil {
		return store.Settings{}, err
	}
	a.cache.SetBaseDir(saved.CacheDir)
	a.pipeline.RefreshCacheFlags()
	return saved, nil
}

// GetCacheStats returns detailed local cache storage usage across Shorts stages & asset previews.
func (a *App) GetCacheStats() (cache.Stats, error) {
	if a.cache == nil {
		return cache.Stats{}, errors.New("cache unavailable")
	}
	return a.cache.Stats()
}

// ClearCache safely moves cached media matching scope ("uploaded_and_previews" or "all") to Windows Recycle Bin
// while preserving AI metadata (context.json, meta.json) and active running tasks.
func (a *App) ClearCache(scope string) (cache.ClearResult, error) {
	if a.cache == nil {
		return cache.ClearResult{}, errors.New("cache unavailable")
	}
	res, err := a.cache.Clear(cache.ClearScope(scope))
	if err != nil {
		return cache.ClearResult{}, err
	}
	a.pipeline.RefreshCacheFlags()
	a.logs.Info("cleared cache (%s): freed %d byte(s) across %d file(s)", res.Scope, res.FreedBytes, res.RemovedCount)
	return res, nil
}

// PickExtraContextDir prompts for an additional local folder to expose via --add-dir during AI runs.
func (a *App) PickExtraContextDir() (store.Settings, error) {
	if a.pickDir == nil {
		return store.Settings{}, errors.New("directory picker unavailable")
	}
	chosen, err := a.pickDir("Select Additional Reference Folder for AI Context", "")
	if err != nil {
		return store.Settings{}, err
	}
	if chosen == "" {
		return a.settings.Get(), nil
	}
	cur := a.settings.Get()
	cur.ExtraContextDirs = append(cur.ExtraContextDirs, chosen)
	return a.SaveSettings(cur)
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

// ConnectGoogleDrive runs browser PKCE OAuth using client_secret.json, bootstraps Drive folders, and syncs.
func (a *App) ConnectGoogleDrive() (BootstrapState, error) {
	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindSync, "Connecting Google Drive", "Finish sign-in in browser...", "", "", -1, true)
	authCtx, cancelTimeout := context.WithTimeout(taskCtx, 3*time.Minute)
	defer cancelTimeout()

	st, err := drive.ConnectWithBrowser(authCtx, a.oauth, a.openBrowser)
	if err != nil {
		a.tasks.Fail(taskID, err)
		a.logs.Error("ConnectGoogleDrive failed: %v", err)
		return BootstrapState{}, err
	}
	a.emit("shortflow:oauth", st)
	a.tasks.Complete(taskID, "Google Drive connected")

	if _, err := a.SyncDrive(); err != nil {
		return BootstrapState{}, err
	}
	return a.GetBootstrapState(), nil
}

// ListDriveFolders returns top-level folders in the client's Google Drive for optional root selection.
func (a *App) ListDriveFolders() ([]drive.Item, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return nil, err
	}
	return cli.ListTopFolders(a.baseCtx())
}

// BrowseDriveFolders lists subfolders inside parentID ("root" for My Drive root) for arbitrary upload targets.
func (a *App) BrowseDriveFolders(parentID string) ([]drive.Item, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return nil, err
	}
	return cli.ListSubfolders(a.baseCtx(), parentID)
}

// CreateDriveFolder creates (or returns existing) folder under parentID in Google Drive.
func (a *App) CreateDriveFolder(parentID, name string) (drive.Item, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return drive.Item{}, err
	}
	return cli.EnsureFolder(a.baseCtx(), parentID, name)
}

// PickLocalFilesForUpload opens a multi-file native dialog and returns metadata for selected local files.
func (a *App) PickLocalFilesForUpload() ([]LocalFileInfo, error) {
	if a.pickFiles == nil {
		return nil, errors.New("file picker unavailable")
	}
	paths, err := a.pickFiles("Select Files to Upload to Google Drive")
	if err != nil {
		return nil, err
	}
	out := make([]LocalFileInfo, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		info, statErr := os.Stat(p)
		if statErr != nil || info.IsDir() {
			continue
		}
		out = append(out, LocalFileInfo{
			Path:      p,
			Name:      filepath.Base(p),
			SizeBytes: info.Size(),
		})
	}
	return out, nil
}

// UploadFilesToDrive uploads one or more local files into any Drive folder ID and optionally refreshes pipeline sync.
func (a *App) UploadFilesToDrive(parentFolderID, folderLabel string, localPaths []string, syncAfter bool) ([]drive.Item, error) {
	if len(localPaths) == 0 {
		return nil, errors.New("select at least one local file to upload")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return nil, err
	}
	uploaded := make([]drive.Item, 0, len(localPaths))
	for _, p := range localPaths {
		it, upErr := a.pipeline.UploadFileToFolder(a.baseCtx(), cli, parentFolderID, folderLabel, p, "")
		if upErr != nil {
			a.logs.Error("UploadFilesToDrive(%s) failed: %v", p, upErr)
			return uploaded, upErr
		}
		uploaded = append(uploaded, it)
	}
	if syncAfter {
		if _, err := a.SyncDrive(); err != nil {
			return uploaded, err
		}
	}
	return uploaded, nil
}

// UploadNewShortDraft uploads a local video directly into drafts/<editor>/<slug>/v1.<ext>.
func (a *App) UploadNewShortDraft(editor, slug, localPath string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	cfg := a.settings.Get()
	if editor == "" {
		editor = cfg.InitialEditor
	}
	snap, err := a.pipeline.UploadNewShortDraft(a.baseCtx(), cli, cfg.DriveRootFolderID, cfg.DriveRootFolderName, editor, slug, localPath)
	if err != nil {
		a.logs.Error("UploadNewShortDraft(%s) failed: %v", localPath, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// UploadNextDraftVersion uploads a local video directly into an existing Short as v(N+1).
func (a *App) UploadNextDraftVersion(shortID, localPath string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.UploadNextDraftVersion(a.baseCtx(), cli, shortID, localPath)
	if err != nil {
		a.logs.Error("UploadNextDraftVersion(%s) failed: %v", shortID, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// SelectDriveRoot binds an existing or named Drive root folder, creates pipeline folders, and syncs.
func (a *App) SelectDriveRoot(folderID, folderName string) (BootstrapState, error) {
	cur := a.settings.Get()
	cur.DriveRootFolderID = folderID
	if folderName != "" {
		cur.DriveRootFolderName = folderName
	}
	if _, err := a.settings.Save(cur); err != nil {
		return BootstrapState{}, err
	}
	if _, err := a.SyncDrive(); err != nil {
		return BootstrapState{}, err
	}
	return a.GetBootstrapState(), nil
}

// SyncDrive reconciles Google Drive folders, new draft cuts, loose files, and promoted items.
func (a *App) SyncDrive() (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	cfg := a.settings.Get()
	snap, err := a.pipeline.SyncAll(a.baseCtx(), cli, cfg.DriveRootFolderID, cfg.DriveRootFolderName, cfg.InitialEditor)
	if err != nil {
		a.logs.Error("SyncDrive failed: %v", err)
		return pipeline.Snapshot{}, err
	}
	if snap.Layout.RootID != "" && (cfg.DriveRootFolderID != snap.Layout.RootID || cfg.DriveRootFolderName != snap.Layout.RootName) {
		cfg.DriveRootFolderID = snap.Layout.RootID
		cfg.DriveRootFolderName = snap.Layout.RootName
		_, _ = a.settings.Save(cfg)
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// WrapLooseDraft converts a loose video in drafts/<editor>/ into a clean <slug>/v1.mp4 bundle.
func (a *App) WrapLooseDraft(looseFileID, editor, desiredSlug string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.WrapLooseAsNewShort(a.baseCtx(), cli, looseFileID, editor, desiredSlug)
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// AttachLooseDraft moves a loose video into an existing Short folder as v(N+1).
func (a *App) AttachLooseDraft(looseFileID, targetShortID string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.AttachLooseToShort(a.baseCtx(), cli, looseFileID, targetShortID)
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// EnsureVideoPlayable downloads a video cut on demand (if uncached) and returns its 127.0.0.1 Range URL.
func (a *App) EnsureVideoPlayable(stage, shortID string, version int) (pipeline.PlaybackResult, error) {
	var cli drive.Client
	if a.oauth.Status().HasToken || a.driveClient != nil {
		if c, err := a.driveClient(a.baseCtx()); err == nil {
			cli = c
		}
	}
	res, err := a.pipeline.EnsureVideoPlayable(a.baseCtx(), cli, stage, shortID, version)
	if err != nil {
		a.logs.Warn("EnsureVideoPlayable(%s/%s v%d) failed: %v", stage, shortID, version, err)
		return pipeline.PlaybackResult{}, err
	}
	a.emit("shortflow:pipeline", a.pipeline.Snapshot())
	return res, nil
}

// RequestChanges records timestamped feedback on Drive (state.json + feedback.md) and returns a copyable message.
func (a *App) RequestChanges(shortID string, version int, summary string, notes []pipeline.FeedbackNote) (pipeline.FeedbackResult, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.FeedbackResult{}, err
	}
	res, err := a.pipeline.RequestChanges(a.baseCtx(), cli, shortID, version, summary, notes)
	if err != nil {
		a.logs.Error("RequestChanges(%s) failed: %v", shortID, err)
		return pipeline.FeedbackResult{}, err
	}
	a.emit("shortflow:pipeline", a.pipeline.Snapshot())
	return res, nil
}

// ApproveDraft promotes winningVersion into ToBeUploaded/<slug>/<date>_<slug>.mp4 and archives old drafts.
func (a *App) ApproveDraft(shortID string, winningVersion int) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.ApproveDraft(a.baseCtx(), cli, shortID, winningVersion)
	if err != nil {
		a.logs.Error("ApproveDraft(%s v%d) failed: %v", shortID, winningVersion, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// ReturnToDrafts moves a promoted Short from ToBeUploaded back into Drafts cleanly without deleting Drive files.
func (a *App) ReturnToDrafts(shortID, reason string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.ReturnToDrafts(a.baseCtx(), cli, shortID, reason)
	if err != nil {
		a.logs.Error("ReturnToDrafts(%s) failed: %v", shortID, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// RenameShort updates a Short's friendly displayName and/or renames its Drive folder slug & local cache.
func (a *App) RenameShort(stage, shortID, displayName, newSlug string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.RenameShort(a.baseCtx(), cli, stage, shortID, displayName, newSlug)
	if err != nil {
		a.logs.Error("RenameShort(%s/%s) failed: %v", stage, shortID, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// RenameVideoFile renames an individual cut in Drive, state.json, and local cache while keeping version index.
func (a *App) RenameVideoFile(stage, shortID string, version int, newFileName string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.RenameVideoFile(a.baseCtx(), cli, stage, shortID, version, newFileName)
	if err != nil {
		a.logs.Error("RenameVideoFile(%s/%s v%d) failed: %v", stage, shortID, version, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// SplitVideoToNewShort extracts a single cut out of a multi-file Draft folder into its own Short bundle.
func (a *App) SplitVideoToNewShort(sourceShortID string, version int, newSlug string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.SplitVideoToNewShort(a.baseCtx(), cli, sourceShortID, version, newSlug)
	if err != nil {
		a.logs.Error("SplitVideoToNewShort(%s v%d) failed: %v", sourceShortID, version, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// SplitBatchFolderByName groups multi-Short batch folder cuts by filename stem into separate Short folders.
func (a *App) SplitBatchFolderByName(sourceShortID string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.SplitBatchFolderByName(a.baseCtx(), cli, sourceShortID)
	if err != nil {
		a.logs.Error("SplitBatchFolderByName(%s) failed: %v", sourceShortID, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// ConfirmSingleShort marks a multi-file folder as intentionally belonging to one Short.
func (a *App) ConfirmSingleShort(shortID string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.ConfirmSingleShort(a.baseCtx(), cli, shortID)
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}


// PrepareAgentPrompt caches the video if needed, writes context.json, and returns a manual copy-ready prompt.
func (a *App) PrepareAgentPrompt(shortID, regenerationNote string) (pipeline.AgentPromptInfo, error) {
	var cli drive.Client
	if c, err := a.driveClient(a.baseCtx()); err == nil {
		cli = c
	}
	return a.pipeline.PrepareAgentPrompt(a.baseCtx(), cli, shortID, regenerationNote, a.settings.Get().ExtraContextDirs)
}

// RunAgentPackaging triggers the configured local agent on a ToBeUploaded Short and syncs meta.json to Drive.
func (a *App) RunAgentPackaging(
	shortID, regenerationNote string,
	brief *pipeline.AIBrief,
	effortOverride string,
	forceFresh bool,
) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return pipeline.Snapshot{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	model := cfg.AgentModels[ag.ID]
	effort := effortOverride
	if effort == "" {
		effort = cfg.AgentEffort
	}
	snap, err := a.pipeline.RunAgentPackaging(a.baseCtx(), cli, ag, model, shortID, pipeline.RunAgentOptions{
		Effort:           effort,
		ExtraContextDirs: cfg.ExtraContextDirs,
		Brief:            brief,
		RegenerationNote: regenerationNote,
		ForceFresh:       forceFresh,
		OnActivity: func(ev ai.ProgressEvent) {
			a.emit("shortflow:agent-activity", AgentActivityEvent{
				ShortID:        shortID,
				StepType:       ev.StepType,
				ToolName:       ev.ToolName,
				Detail:         ev.Detail,
				ConversationID: ev.ConversationID,
				Timestamp:      time.Now().UTC().Format(time.RFC3339),
			})
		},
	})
	if err != nil {
		a.logs.Error("RunAgentPackaging(%s) failed: %v", shortID, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	a.emit("shortflow:skill", a.skill.Status())
	if bb, bErr := a.ReadBrandBrain(); bErr == nil {
		a.emit("shortflow:brandbrain", bb)
	}
	return snap, nil
}

// DetectExternalMeta imports a meta.json written externally by a manual agent session and syncs it to Drive.
func (a *App) DetectExternalMeta(shortID string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, found, err := a.pipeline.ImportExternalBundleMeta(a.baseCtx(), cli, shortID)
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	if !found {
		return snap, errors.New("no meta.json found in the local bundle folder yet")
	}
	a.emit("shortflow:pipeline", snap)
	return snap, nil
}

// SaveShortMetadata persists client edits/title choice, syncs to Drive, and logs learnings.
func (a *App) SaveShortMetadata(shortID string, meta ai.MetaData, markReady bool, reasonTags []string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.SaveShortMetadata(a.baseCtx(), cli, shortID, meta, markReady, reasonTags)
	if err != nil {
		a.logs.Error("SaveShortMetadata(%s) failed: %v", shortID, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	a.emit("shortflow:skill", a.skill.Status())
	if bb, bErr := a.ReadBrandBrain(); bErr == nil {
		a.emit("shortflow:brandbrain", bb)
	}
	return snap, nil
}

// MarkAsUploaded updates YouTube URL/publish timestamp, moves the Drive bundle to Uploaded/, and archives cache.
func (a *App) MarkAsUploaded(shortID, youtubeURL string) (pipeline.Snapshot, error) {
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return pipeline.Snapshot{}, err
	}
	snap, err := a.pipeline.MarkAsUploaded(a.baseCtx(), cli, shortID, youtubeURL)
	if err != nil {
		a.logs.Error("MarkAsUploaded(%s) failed: %v", shortID, err)
		return pipeline.Snapshot{}, err
	}
	a.emit("shortflow:pipeline", snap)
	a.emit("shortflow:skill", a.skill.Status())
	if bb, bErr := a.ReadBrandBrain(); bErr == nil {
		a.emit("shortflow:brandbrain", bb)
	}
	return snap, nil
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
	if err := a.skill.SaveChannelProfile(content); err != nil {
		return err
	}
	if bb, bErr := a.ReadBrandBrain(); bErr == nil {
		a.emit("shortflow:brandbrain", bb)
	}
	return nil
}

// ReadBrandBrain returns the structured Brand Profile, format presets, raw markdown, and recent learnings.
func (a *App) ReadBrandBrain() (BrandBrainState, error) {
	profile, err := a.skill.ReadBrandProfile()
	if err != nil {
		return BrandBrainState{}, err
	}
	rawMD, err := a.skill.ReadChannelProfile()
	if err != nil {
		return BrandBrainState{}, err
	}
	presets, err := a.skill.ReadStylePresets()
	if err != nil {
		return BrandBrainState{}, err
	}
	learnings, err := a.skill.ReadRecentLearnings(30)
	if err != nil {
		learnings = []store.LearningEntry{}
	}
	if presets == nil {
		presets = []store.StylePreset{}
	}
	return BrandBrainState{
		Profile:     profile,
		RawMarkdown: rawMD,
		Presets:     presets,
		Learnings:   learnings,
		Skill:       a.skill.Status(),
	}, nil
}

// SaveBrandProfile saves structured Brand Brain settings and compiles channel-profile.md (or writes rawOverride).
func (a *App) SaveBrandProfile(profile store.BrandProfile, rawOverride string) (BrandBrainState, error) {
	if _, _, err := a.skill.SaveBrandProfile(profile, rawOverride); err != nil {
		return BrandBrainState{}, err
	}
	bb, err := a.ReadBrandBrain()
	if err != nil {
		return BrandBrainState{}, err
	}
	a.emit("shortflow:brandbrain", bb)
	return bb, nil
}


// RunChannelAudit runs the embedded channel-audit skill via agy to auto-fill the 4 compact Channel DNA fields.
func (a *App) RunChannelAudit(channelHint, effortOverride string) (BrandBrainState, error) {
	var cli drive.Client
	if c, err := a.driveClient(a.baseCtx()); err == nil {
		cli = c
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return BrandBrainState{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	model := cfg.AgentModels[ag.ID]
	effort := effortOverride
	if effort == "" {
		effort = cfg.AgentEffort
	}
	_, _, err := a.pipeline.RunChannelAudit(a.baseCtx(), cli, ag, model, effort, channelHint, cfg.ExtraContextDirs, func(ev ai.ProgressEvent) {
		a.emit("shortflow:agent-activity", AgentActivityEvent{
			ShortID:        "__channel_audit__",
			StepType:       ev.StepType,
			ToolName:       ev.ToolName,
			Detail:         ev.Detail,
			ConversationID: ev.ConversationID,
			Timestamp:      time.Now().UTC().Format(time.RFC3339),
		})
	})
	if err != nil {
		a.logs.Error("RunChannelAudit failed: %v", err)
		return BrandBrainState{}, err
	}
	bb, err := a.ReadBrandBrain()
	if err != nil {
		return BrandBrainState{}, err
	}
	a.emit("shortflow:brandbrain", bb)
	a.emit("shortflow:skill", a.skill.Status())
	return bb, nil
}

func (a *App) currentOBSConfig() obs.Config {
	cfg := a.settings.Get()
	return obs.Config{
		LocalDir:        cfg.OBSLocalDir,
		DriveFolderID:   cfg.OBSDriveFolderID,
		DriveFolderName: cfg.OBSDriveFolderName,
		OrganizeLocal:   cfg.OBSOrganizeLocal,
	}
}

// GetOBSScanState scans the configured local OBS drop folder quickly offline and reports status.
func (a *App) GetOBSScanState() obs.ScanState {
	if a.obs == nil {
		return obs.ScanState{Sessions: []obs.SessionGroup{}}
	}
	return a.obs.Scan(a.currentOBSConfig())
}

// ScanOBSWithDrive queries live Google Drive date folders and merges them with local OBS clips and notes.
func (a *App) ScanOBSWithDrive() obs.ScanState {
	if a.obs == nil {
		return obs.ScanState{Sessions: []obs.SessionGroup{}}
	}
	cfg := a.currentOBSConfig()
	cli, err := a.driveClient(a.baseCtx())
	var state obs.ScanState
	if err != nil || cli == nil {
		state = a.obs.Scan(cfg)
		if err != nil && cfg.DriveFolderID != "" {
			state.ScanError = err.Error()
		}
	} else {
		state = a.obs.ScanWithDrive(a.baseCtx(), cli, cfg)
	}
	a.emit("shortflow:obs", state)
	return state
}

// PickOBSLocalDir prompts for the local OBS clips folder, saves it in Settings, and returns a fresh scan.
func (a *App) PickOBSLocalDir() (obs.ScanState, error) {
	if a.pickDir == nil {
		return obs.ScanState{}, errors.New("directory picker unavailable")
	}
	cur := a.settings.Get().OBSLocalDir
	chosen, err := a.pickDir("Select Local OBS Replay / Clips Folder", cur)
	if err != nil {
		return obs.ScanState{}, err
	}
	if chosen == "" {
		return a.GetOBSScanState(), nil
	}
	cfg := a.settings.Get()
	cfg.OBSLocalDir = chosen
	if _, err := a.settings.Save(cfg); err != nil {
		return obs.ScanState{}, err
	}
	return a.ScanOBSWithDrive(), nil
}

// GetOBSMigrationInfo reports whether an older mapped Drive folder has ledger history or folder pins.
func (a *App) GetOBSMigrationInfo(oldDriveFolderID string) obs.MigrationInfo {
	if a.obs == nil {
		return obs.MigrationInfo{}
	}
	return a.obs.GetMigrationInfo(oldDriveFolderID)
}

// SaveOBSConfig updates the local <-> Drive OBS folder mapping, optionally migrating folder pins.
func (a *App) SaveOBSConfig(localDir, driveFolderID, driveFolderName string, organizeLocal bool, migratePins bool) (obs.ScanState, error) {
	cfg := a.settings.Get()
	oldDriveID := cfg.OBSDriveFolderID
	if migratePins && a.obs != nil && strings.TrimSpace(oldDriveID) != "" && strings.TrimSpace(driveFolderID) != "" && oldDriveID != driveFolderID {
		if err := a.obs.MigrateDriveRoot(oldDriveID, driveFolderID, true); err != nil {
			return obs.ScanState{}, err
		}
	}
	cfg.OBSLocalDir = localDir
	cfg.OBSDriveFolderID = driveFolderID
	cfg.OBSDriveFolderName = driveFolderName
	cfg.OBSOrganizeLocal = organizeLocal
	if _, err := a.settings.Save(cfg); err != nil {
		return obs.ScanState{}, err
	}
	return a.ScanOBSWithDrive(), nil
}

// SyncOBSClips organizes and syncs ONLY loose open root OBS clips and notes cleanly.
func (a *App) SyncOBSClips(resolutions map[string]obs.ConflictResolution) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.ActionResult{}, err
	}
	res, err := a.obs.SyncOpenClips(a.baseCtx(), cli, a.currentOBSConfig(), resolutions, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if err != nil {
		a.logs.Error("SyncOBSClips failed: %v", err)
		return res, err
	}
	a.emit("shortflow:obs", res.State)
	return res, nil
}

// UploadOBSItem validates live state and uploads one specific OBS clip or note to Drive.
func (a *App) UploadOBSItem(itemKey string, conflictMode obs.ConflictResolution) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.ActionResult{}, err
	}
	res, err := a.obs.UploadItem(a.baseCtx(), cli, a.currentOBSConfig(), itemKey, conflictMode, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// UploadOBSFolder uploads all eligible unbacked files inside one session date folder.
func (a *App) UploadOBSFolder(sessionDate string, conflictMode obs.ConflictResolution) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.ActionResult{}, err
	}
	res, err := a.obs.UploadFolder(a.baseCtx(), cli, a.currentOBSConfig(), sessionDate, conflictMode, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// DownloadOBSItem downloads a Drive file to <OBSLocalDir>/<YYYY-MM-DD>/ with overwrite confirmation.
func (a *App) DownloadOBSItem(itemKey string, confirmOverwrite bool) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.ActionResult{}, err
	}
	res, err := a.obs.DownloadItem(a.baseCtx(), cli, a.currentOBSConfig(), itemKey, confirmOverwrite, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// DownloadOBSFolder downloads all missing/selected Drive files in a session folder locally.
func (a *App) DownloadOBSFolder(sessionDate string, confirmOverwrite bool) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.ActionResult{}, err
	}
	res, err := a.obs.DownloadFolder(a.baseCtx(), cli, a.currentOBSConfig(), sessionDate, confirmOverwrite, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// RenameOBSItem validates collisions on both Local & Drive and renames in sync with automatic rollback.
func (a *App) RenameOBSItem(itemKey string, newName string) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.obs.RenameItem(a.baseCtx(), cli, a.currentOBSConfig(), itemKey, newName, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// TrashOBSItem moves the chosen side(s) (local Recycle Bin, Drive Trash, or both) recoverably.
func (a *App) TrashOBSItem(itemKey string, target obs.TrashTarget) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.obs.TrashItem(a.baseCtx(), cli, a.currentOBSConfig(), itemKey, target, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// PushOBSItems uploads selected OBS items (or all pending session items when itemKeys is empty).
func (a *App) PushOBSItems(itemKeys []string, resolutions map[string]obs.ConflictResolution) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.ActionResult{}, err
	}
	res, err := a.obs.PushItems(a.baseCtx(), cli, a.currentOBSConfig(), itemKeys, resolutions, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// PullOBSItems downloads selected OBS items (or all pending Drive updates when itemKeys is empty).
func (a *App) PullOBSItems(confirmOverwrite bool, itemKeys []string) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.ActionResult{}, err
	}
	res, err := a.obs.PullItems(a.baseCtx(), cli, a.currentOBSConfig(), confirmOverwrite, itemKeys, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// TrashOBSItems batch-trashes selected OBS items from local Recycle Bin and/or Google Drive Trash.
func (a *App) TrashOBSItems(itemKeys []string, target obs.TrashTarget) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.obs.TrashItems(a.baseCtx(), cli, a.currentOBSConfig(), itemKeys, target, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// PrepareOBSPreview loads inline time-range text or loopback video stream URL for any local or Drive-only OBS item.
func (a *App) PrepareOBSPreview(itemKey string) (obs.PreviewData, error) {
	if a.obs == nil {
		return obs.PreviewData{}, errors.New("OBS manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	return a.obs.PreparePreview(a.baseCtx(), cli, a.currentOBSConfig(), itemKey)
}

// SetOBSFolderPin pins a session folder as Drive Only, Local Only, or standard Syncing after checks.
func (a *App) SetOBSFolderPin(sessionDate string, pin obs.FolderPin, confirm bool) (obs.ActionResult, error) {
	if a.obs == nil {
		return obs.ActionResult{}, errors.New("OBS manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.obs.SetFolderPin(a.baseCtx(), cli, a.currentOBSConfig(), sessionDate, pin, confirm, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// FreeUpOBSSyncedLocal moves verified-synced local OBS copies to Windows Recycle Bin while keeping Drive copies.
func (a *App) FreeUpOBSSyncedLocal(sessionDate string, autoPinDriveOnly bool) (obs.FreeUpResult, error) {
	if a.obs == nil {
		return obs.FreeUpResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.FreeUpResult{}, err
	}
	res, err := a.obs.FreeUpSyncedLocal(a.baseCtx(), cli, a.currentOBSConfig(), sessionDate, autoPinDriveOnly, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}

// TrashOBSSyncedDrive moves verified-synced Drive copies in one folder to Drive Trash while keeping local copies.
func (a *App) TrashOBSSyncedDrive(sessionDate string, autoPinLocalOnly bool) (obs.FreeUpResult, error) {
	if a.obs == nil {
		return obs.FreeUpResult{}, errors.New("OBS manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return obs.FreeUpResult{}, err
	}
	res, err := a.obs.TrashSyncedDrive(a.baseCtx(), cli, a.currentOBSConfig(), sessionDate, autoPinLocalOnly, func(progress obs.ScanState) {
		a.emit("shortflow:obs", progress)
	})
	if res.State.LocalDir != "" || res.State.DriveFolderID != "" {
		a.emit("shortflow:obs", res.State)
	}
	return res, err
}


func (a *App) currentAssetsConfig() assetsync.Config {
	cfg := a.settings.Get()
	return assetsync.Config{
		LocalDir:        cfg.AssetsLocalDir,
		DriveFolderID:   cfg.AssetsDriveFolderID,
		DriveFolderName: cfg.AssetsDriveFolderName,
	}
}

func (a *App) emitAssetsScan(state assetsync.ScanState) {
	if state.LocalDir != "" || state.DriveFolderID != "" {
		a.emit("shortflow:assets", state)
	}
}

// GetAssetsScanState quickly scans the configured local Assets folder offline.
func (a *App) GetAssetsScanState() assetsync.ScanState {
	if a.assets == nil {
		return assetsync.ScanState{Categories: []string{}, Drafts: []assetsync.FolderGroup{}, Folders: []assetsync.FolderGroup{}}
	}
	return a.assets.Scan(a.currentAssetsConfig())
}

// ScanAssetsWithDrive queries live Google Drive Assets recursively and merges with Local Assets.
func (a *App) ScanAssetsWithDrive() assetsync.ScanState {
	if a.assets == nil {
		return assetsync.ScanState{Categories: []string{}, Drafts: []assetsync.FolderGroup{}, Folders: []assetsync.FolderGroup{}}
	}
	cfg := a.currentAssetsConfig()
	cli, err := a.driveClient(a.baseCtx())
	var state assetsync.ScanState
	if err != nil || cli == nil {
		state = a.assets.Scan(cfg)
		if err != nil && cfg.DriveFolderID != "" {
			state.ScanError = err.Error()
		}
	} else {
		state = a.assets.ScanWithDrive(a.baseCtx(), cli, cfg)
	}
	a.emit("shortflow:assets", state)
	return state
}

// PickAssetsLocalDir opens the folder picker for Local Assets and refreshes live diff state.
func (a *App) PickAssetsLocalDir() (assetsync.ScanState, error) {
	if a.pickDir == nil {
		return assetsync.ScanState{}, errors.New("directory picker unavailable")
	}
	chosen, err := a.pickDir("Select Local Assets Folder", a.settings.Get().AssetsLocalDir)
	if err != nil {
		return assetsync.ScanState{}, err
	}
	if chosen == "" {
		return a.GetAssetsScanState(), nil
	}
	cfg := a.settings.Get()
	cfg.AssetsLocalDir = chosen
	if _, err := a.settings.Save(cfg); err != nil {
		return assetsync.ScanState{}, err
	}
	return a.ScanAssetsWithDrive(), nil
}

// GetAssetsMigrationInfo reports stored ledger records and folder pins for oldDriveFolderID.
func (a *App) GetAssetsMigrationInfo(oldDriveFolderID string) assetsync.MigrationInfo {
	if a.assets == nil {
		return assetsync.MigrationInfo{}
	}
	return a.assets.GetMigrationInfo(oldDriveFolderID)
}

// SaveAssetsConfig updates the local <-> Drive Assets folder mapping, optionally migrating pins.
func (a *App) SaveAssetsConfig(localDir, driveFolderID, driveFolderName string, migratePins bool) (assetsync.ScanState, error) {
	cfg := a.settings.Get()
	oldDriveID := cfg.AssetsDriveFolderID
	if migratePins && a.assets != nil && strings.TrimSpace(oldDriveID) != "" && strings.TrimSpace(driveFolderID) != "" && oldDriveID != driveFolderID {
		if err := a.assets.MigrateDriveRoot(oldDriveID, driveFolderID, true); err != nil {
			return assetsync.ScanState{}, err
		}
	}
	cfg.AssetsLocalDir = localDir
	cfg.AssetsDriveFolderID = driveFolderID
	cfg.AssetsDriveFolderName = driveFolderName
	if _, err := a.settings.Save(cfg); err != nil {
		return assetsync.ScanState{}, err
	}
	return a.ScanAssetsWithDrive(), nil
}

// PushAssetsLocal uploads eligible local assets (selected keys or all pending) to Google Drive.
func (a *App) PushAssetsLocal(itemKeys []string, resolutions map[string]assetsync.ConflictResolution) (assetsync.ActionResult, error) {
	if a.assets == nil {
		return assetsync.ActionResult{}, errors.New("Assets manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return assetsync.ActionResult{}, err
	}
	res, err := a.assets.PushLocal(a.baseCtx(), cli, a.currentAssetsConfig(), itemKeys, resolutions, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// PullAssetsDrive downloads Drive assets (selected keys or all new/changed Drive items) to Local Assets.
func (a *App) PullAssetsDrive(confirmOverwrite bool, itemKeys []string) (assetsync.ActionResult, error) {
	if a.assets == nil {
		return assetsync.ActionResult{}, errors.New("Assets manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return assetsync.ActionResult{}, err
	}
	res, err := a.assets.PullDrive(a.baseCtx(), cli, a.currentAssetsConfig(), confirmOverwrite, itemKeys, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// CreateAssetsCategory creates a nested category folder locally and on Google Drive when connected.
func (a *App) CreateAssetsCategory(relPath string) (assetsync.ScanState, error) {
	if a.assets == nil {
		return assetsync.ScanState{}, errors.New("Assets manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	state, err := a.assets.CreateCategoryFolder(a.baseCtx(), cli, a.currentAssetsConfig(), relPath)
	a.emitAssetsScan(state)
	return state, err
}

// MoveAssetsToCategory categorizes one or more assets from Drafts/Root/any folder into targetRelDir.
func (a *App) MoveAssetsToCategory(itemKeys []string, targetRelDir string, conflictMode assetsync.ConflictResolution, syncAfterMove bool) (assetsync.ActionResult, error) {
	if a.assets == nil {
		return assetsync.ActionResult{}, errors.New("Assets manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.assets.MoveItemsToCategory(a.baseCtx(), cli, a.currentAssetsConfig(), itemKeys, targetRelDir, conflictMode, syncAfterMove, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// RenameAssetItem renames an asset across Local & Drive with collision checks and rollback.
func (a *App) RenameAssetItem(itemKey string, newName string) (assetsync.ActionResult, error) {
	if a.assets == nil {
		return assetsync.ActionResult{}, errors.New("Assets manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.assets.RenameItem(a.baseCtx(), cli, a.currentAssetsConfig(), itemKey, newName, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// TrashAssetItems moves selected asset(s) to Recycle Bin and/or Google Drive Trash recoverably.
func (a *App) TrashAssetItems(itemKeys []string, target assetsync.TrashTarget) (assetsync.ActionResult, error) {
	if a.assets == nil {
		return assetsync.ActionResult{}, errors.New("Assets manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.assets.TrashItems(a.baseCtx(), cli, a.currentAssetsConfig(), itemKeys, target, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// SetAssetsFolderPin pins a category folder ("", "drive_only", "local_only") cascading to nested children.
func (a *App) SetAssetsFolderPin(relPath string, pin assetsync.FolderPin, confirm bool) (assetsync.ActionResult, error) {
	if a.assets == nil {
		return assetsync.ActionResult{}, errors.New("Assets manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.assets.SetFolderPin(a.baseCtx(), cli, a.currentAssetsConfig(), relPath, pin, confirm, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// FreeUpAssetsSyncedLocal moves verified-synced local asset copies to Windows Recycle Bin while preserving Drive.
func (a *App) FreeUpAssetsSyncedLocal(relPath string, autoPinDriveOnly bool) (assetsync.FreeUpResult, error) {
	if a.assets == nil {
		return assetsync.FreeUpResult{}, errors.New("Assets manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return assetsync.FreeUpResult{}, err
	}
	res, err := a.assets.FreeUpSyncedLocal(a.baseCtx(), cli, a.currentAssetsConfig(), relPath, autoPinDriveOnly, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// TrashAssetsSyncedDrive moves verified-synced Drive asset copies in one category to Drive Trash while keeping Local.
func (a *App) TrashAssetsSyncedDrive(relPath string, autoPinLocalOnly bool) (assetsync.FreeUpResult, error) {
	if a.assets == nil {
		return assetsync.FreeUpResult{}, errors.New("Assets manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return assetsync.FreeUpResult{}, err
	}
	res, err := a.assets.TrashSyncedDrive(a.baseCtx(), cli, a.currentAssetsConfig(), relPath, autoPinLocalOnly, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// PrepareAssetPreview loads inline preview text/zip entries or caches remote media into loopback HTTP serving.
func (a *App) PrepareAssetPreview(itemKey string) (assetsync.PreviewData, error) {
	if a.assets == nil {
		return assetsync.PreviewData{}, errors.New("Assets manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	return a.assets.PreparePreview(a.baseCtx(), cli, a.currentAssetsConfig(), itemKey)
}

// AnalyzeAssetDrafts inspects drafts/ & unsorted root items via AI with live progress streaming and cancellation.
func (a *App) AnalyzeAssetDrafts(userHint string) (assetsync.OrganizeDraftPlan, error) {
	if a.assets == nil {
		return assetsync.OrganizeDraftPlan{}, errors.New("Assets manager is not initialized")
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return assetsync.OrganizeDraftPlan{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	cli, _ := a.driveClient(a.baseCtx())
	return a.assets.AnalyzeDraftsWithAI(
		a.baseCtx(),
		cli,
		a.currentAssetsConfig(),
		userHint,
		ag,
		cfg.AgentModels[ag.ID],
		cfg.AgentEffort,
		func(p assetsync.OrganizeProgress) {
			a.emit("shortflow:assets-organizer-progress", p)
		},
	)
}

// CancelAssetDraftAnalysis immediately cancels any in-flight AI draft inspection.
func (a *App) CancelAssetDraftAnalysis() bool {
	if a.assets == nil {
		return false
	}
	return a.assets.CancelDraftAnalysis()
}

// ApplyAssetDraftOrganization moves, renames, creates missing category folders, and optionally syncs approved draft assets.
func (a *App) ApplyAssetDraftOrganization(items []assetsync.OrganizeApplyItem, syncAfterMove bool) (assetsync.OrganizeApplyResult, error) {
	if a.assets == nil {
		return assetsync.OrganizeApplyResult{}, errors.New("Assets manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.assets.ApplyOrganizePlan(a.baseCtx(), cli, a.currentAssetsConfig(), items, syncAfterMove, func(s assetsync.ScanState) {
		a.emit("shortflow:assets", s)
	})
	a.emitAssetsScan(res.State)
	return res, err
}

// OpenAgentsFile opens agents.json in Windows Explorer.
func (a *App) OpenAgentsFile() error {
	return a.openPath(a.agents.Path())
}

// OpenSkillDir opens the ShortFlow skill folder in Windows Explorer.
func (a *App) OpenSkillDir() error {
	return a.openPath(a.skill.BaseDir())
}

// OpenLogsDir opens the diagnostic log directory in Windows Explorer.
func (a *App) OpenLogsDir() error {
	_ = os.MkdirAll(a.logs.Dir(), 0o755)
	return a.openPath(a.logs.Dir())
}

// OpenCacheDir opens the local video cache directory in Windows Explorer.
func (a *App) OpenCacheDir() error {
	dir := a.settings.Get().CacheDir
	_ = os.MkdirAll(dir, 0o755)
	return a.openPath(dir)
}

// OpenPath opens/highlights a local cached file or directory in Explorer.
func (a *App) OpenPath(target string) error {
	return a.openPath(target)
}

// RevealInExplorer highlights a file in Windows Explorer (or opens its folder elsewhere).
func (a *App) RevealInExplorer(target string) error {
	clean := filepath.Clean(strings.TrimSpace(target))
	if clean == "" || clean == "." {
		return errors.New("target path is empty")
	}
	abs, err := filepath.Abs(clean)
	if err != nil {
		abs = clean
	}
	if goruntime.GOOS == "windows" {
		if info, sErr := os.Stat(abs); sErr == nil && !info.IsDir() {
			cmd := exec.Command("explorer.exe", "/select,"+abs)
			return cmd.Start()
		}
	}
	return a.openPath(abs)
}

// OpenExternalURL opens a Google Drive folder or external link in the user's default browser.
func (a *App) OpenExternalURL(url string) error {
	if a.openBrowser == nil {
		return errors.New("browser launcher unavailable")
	}
	return a.openBrowser(url)
}

// ListTasks returns the current background task snapshot for the title bar.
func (a *App) ListTasks() []tasks.Task {
	return a.tasks.List()
}

// GetUpdateState returns the latest cached GitHub Releases update check result.
func (a *App) GetUpdateState() updater.UpdateInfo {
	if a.updater == nil {
		return updater.UpdateInfo{CurrentVersion: updater.NormalizeVersion(AppVersion)}
	}
	return a.updater.LastInfo()
}

// CheckForUpdates queries GitHub Releases for a newer ShortFlow binary and emits shortflow:update.
func (a *App) CheckForUpdates() (updater.UpdateInfo, error) {
	if a.updater == nil {
		return updater.UpdateInfo{CurrentVersion: updater.NormalizeVersion(AppVersion)}, errors.New("updater unavailable")
	}
	info, err := a.updater.Check(a.baseCtx())
	a.emit("shortflow:update", info)
	return info, err
}

// ApplySelfUpdate downloads the latest GitHub release executable, verifies it, and restarts ShortFlow cleanly.
func (a *App) ApplySelfUpdate() (updater.UpdateInfo, error) {
	if a.updater == nil {
		return updater.UpdateInfo{CurrentVersion: updater.NormalizeVersion(AppVersion)}, errors.New("updater unavailable")
	}
	info, err := a.updater.DownloadAndApply(a.baseCtx())
	a.emit("shortflow:update", info)
	return info, err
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
