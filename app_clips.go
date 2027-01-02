package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/clips"
	"short-flow/internal/tasks"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) currentClipsConfig() clips.Config {
	cfg := a.settings.Get()
	return clips.Config{
		LocalDir:        cfg.ClipsLocalDir,
		DriveFolderID:   cfg.ClipsDriveFolderID,
		DriveFolderName: cfg.ClipsDriveFolderName,
	}
}

func (a *App) emitClips(state clips.ScanState) {
	a.emit("shortflow:clips", state)
}

func (a *App) emitClipProject(proj clips.Project) {
	a.emit("shortflow:clips-project", proj)
}

// GetClipsScanState returns the local Clips Studio projects scan state.
func (a *App) GetClipsScanState() clips.ScanState {
	if a.clipsMgr == nil {
		return clips.ScanState{Projects: []clips.ProjectSummary{}}
	}
	return a.clipsMgr.ScanLocal(a.currentClipsConfig())
}

// ScanClipsWithDrive scans local Clips Studio projects and merges mapped Google Drive state.
func (a *App) ScanClipsWithDrive() clips.ScanState {
	if a.clipsMgr == nil {
		return clips.ScanState{Projects: []clips.ProjectSummary{}}
	}
	cfg := a.currentClipsConfig()
	cli, err := a.driveClient(a.baseCtx())
	var state clips.ScanState
	if err != nil || cli == nil {
		state = a.clipsMgr.ScanLocal(cfg)
	} else {
		state = a.clipsMgr.ScanWithDrive(a.baseCtx(), cli, cfg)
	}
	a.emitClips(state)
	return state
}

// PickClipsLocalDir opens a native folder picker for the Clips Projects parent folder.
func (a *App) PickClipsLocalDir() (clips.ScanState, error) {
	if a.pickDir == nil {
		return a.GetClipsScanState(), errors.New("directory picker unavailable")
	}
	cur := a.settings.Get()
	dir, err := a.pickDir("Choose Clips Projects Parent Folder", cur.ClipsLocalDir)
	if err != nil || strings.TrimSpace(dir) == "" {
		return a.GetClipsScanState(), err
	}
	cur.ClipsLocalDir = filepath.Clean(dir)
	if _, err := a.settings.Save(cur); err != nil {
		return a.GetClipsScanState(), err
	}
	st := a.ScanClipsWithDrive()
	a.emit("shortflow:settings", a.settings.Get())
	return st, nil
}

// SaveClipsConfig updates the Clips Projects local root and/or mapped Google Drive folder.
func (a *App) SaveClipsConfig(localDir, driveFolderID, driveFolderName string) (clips.ScanState, error) {
	cur := a.settings.Get()
	if strings.TrimSpace(localDir) != "" {
		cur.ClipsLocalDir = filepath.Clean(localDir)
	}
	cur.ClipsDriveFolderID = strings.TrimSpace(driveFolderID)
	cur.ClipsDriveFolderName = strings.TrimSpace(driveFolderName)
	if _, err := a.settings.Save(cur); err != nil {
		return a.GetClipsScanState(), err
	}
	st := a.ScanClipsWithDrive()
	a.emit("shortflow:settings", a.settings.Get())
	return st, nil
}

// CreateClipProject creates a new project folder and returns the initialized Project.
func (a *App) CreateClipProject(title, goal string) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, err := a.clipsMgr.CreateProject(a.currentClipsConfig(), title, goal)
	if err != nil {
		return proj, err
	}
	a.emitClips(a.GetClipsScanState())
	a.emitClipProject(proj)
	return proj, nil
}

// LoadClipProject loads a previous project with its full chat log, videos, clips, and local MP4 preview URLs.
func (a *App) LoadClipProject(idOrFolder string) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	return a.clipsMgr.LoadProject(a.currentClipsConfig(), idOrFolder)
}

// DeleteClipProject moves a project recoverably to Recycle Bin and/or Drive Trash.
func (a *App) DeleteClipProject(idOrFolder string, target clips.TrashTarget) clips.ActionResult {
	if a.clipsMgr == nil {
		return clips.ActionResult{Action: "delete", Failed: 1, Message: "Clips manager is not initialized"}
	}
	cli, _ := a.driveClient(a.baseCtx())
	res := a.clipsMgr.DeleteProject(a.baseCtx(), cli, a.currentClipsConfig(), idOrFolder, target)
	a.emitClips(res.State)
	return res
}

// PushClipProject uploads session.json, videos/*, and captions/* to Drive (strictly excluding cache/).
func (a *App) PushClipProject(idOrFolder string) clips.ActionResult {
	if a.clipsMgr == nil {
		return clips.ActionResult{Action: "push", Failed: 1, Message: "Clips manager is not initialized"}
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil || cli == nil {
		return clips.ActionResult{Action: "push", Failed: 1, Message: "Connect Google Drive first"}
	}
	res := a.clipsMgr.PushProject(a.baseCtx(), cli, a.currentClipsConfig(), idOrFolder)
	a.emitClips(res.State)
	return res
}

// PullClipProject pulls a project's session.json, videos/*, and captions/* from Drive (excluding cache/).
func (a *App) PullClipProject(folderName string) clips.ActionResult {
	if a.clipsMgr == nil {
		return clips.ActionResult{Action: "pull", Failed: 1, Message: "Clips manager is not initialized"}
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil || cli == nil {
		return clips.ActionResult{Action: "pull", Failed: 1, Message: "Connect Google Drive first"}
	}
	res := a.clipsMgr.PullProject(a.baseCtx(), cli, a.currentClipsConfig(), folderName)
	a.emitClips(res.State)
	return res
}

// AddClipVideo queues a YouTube link into the active project and flags it for Left Pane AI awareness.
func (a *App) AddClipVideo(projectID, rawURL, customTitle string) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, _, err := a.clipsMgr.AddVideo(a.currentClipsConfig(), projectID, rawURL, customTitle)
	if err != nil {
		return proj, err
	}
	a.emitClipProject(proj)
	a.emitClips(a.GetClipsScanState())
	return proj, nil
}

// RemoveClipVideo removes a video (and optionally its clips) from a project.
func (a *App) RemoveClipVideo(projectID, videoID string, removeClips bool) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, err := a.clipsMgr.RemoveVideo(a.currentClipsConfig(), projectID, videoID, removeClips)
	if err != nil {
		return proj, err
	}
	a.emitClipProject(proj)
	a.emitClips(a.GetClipsScanState())
	return proj, nil
}

// IngestClipVideo fetches metadata, subtitles, and comments for a queued YouTube video with live task progress + cancel.
func (a *App) IngestClipVideo(projectID, videoID, commentMode string, maxComments int) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	cfg := a.settings.Get()
	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindSync, "Ingesting YouTube video "+videoID, "Starting yt-dlp...", projectID, "clips", -1, true)
	proj, _, err := a.clipsMgr.IngestYouTubeVideo(taskCtx, a.currentClipsConfig(), projectID, videoID, clips.IngestOptions{
		CommentMode: commentMode,
		MaxComments: maxComments,
		Auth: clips.YtDlpAuthConfig{
			Browser:    cfg.YtDlpCookiesBrowser,
			CookieFile: cfg.YtDlpCookiesFile,
		},
		OnProgress: func(msg string) {
			a.tasks.UpdateProgress(taskID, -1, msg)
		},
	}, a.lookPath)
	if err != nil {
		a.tasks.Fail(taskID, err)
		return proj, err
	}
	a.tasks.Complete(taskID, "Done")
	a.emitClipProject(proj)
	a.emitClips(a.GetClipsScanState())
	return proj, nil
}

// UpsertClipItem creates or updates a clip record inside the project.
func (a *App) UpsertClipItem(projectID string, clip clips.ClipItem) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, _, err := a.clipsMgr.UpsertClip(a.currentClipsConfig(), projectID, clip)
	if err != nil {
		return proj, err
	}
	a.emitClipProject(proj)
	a.emitClips(a.GetClipsScanState())
	return proj, nil
}

// RemoveClipItem removes a clip from the project.
func (a *App) RemoveClipItem(projectID, clipID string, trashFiles bool) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, err := a.clipsMgr.RemoveClip(a.currentClipsConfig(), projectID, clipID, trashFiles)
	if err != nil {
		return proj, err
	}
	a.emitClipProject(proj)
	a.emitClips(a.GetClipsScanState())
	return proj, nil
}

// ReorderClipItems updates storyboard ordering across clips in a project.
func (a *App) ReorderClipItems(projectID string, orderedIDs []string) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, err := a.clipsMgr.ReorderClips(a.currentClipsConfig(), projectID, orderedIDs)
	if err != nil {
		return proj, err
	}
	a.emitClipProject(proj)
	return proj, nil
}

// DownloadClipVideos downloads one or multiple clips into the project's videos/ folder with live progress + cancel.
func (a *App) DownloadClipVideos(projectID string, clipIDs []string, paddingSec float64) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	if len(clipIDs) == 0 {
		return a.LoadClipProject(projectID)
	}
	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindSync, fmt.Sprintf("Downloading %d clip(s)", len(clipIDs)), "Preparing yt-dlp...", projectID, "clips", 0, true)
	auth := a.GetYtDlpAuth()
	quality := clips.QualityBest
	if a.downloadsMgr != nil {
		quality = a.downloadsMgr.State().DefaultQuality
	}
	var lastProj clips.Project
	var lastErr error
	for i, cid := range clipIDs {
		if taskCtx.Err() != nil {
			lastErr = errors.New("canceled by user")
			break
		}
		pctBase := i * 100 / len(clipIDs)
		p, _, err := a.clipsMgr.DownloadClip(taskCtx, a.currentClipsConfig(), projectID, cid, paddingSec, quality, auth, a.lookPath, func(msg string) {
			a.tasks.UpdateProgress(taskID, pctBase, fmt.Sprintf("[%d/%d] %s", i+1, len(clipIDs), msg))
		})
		if err != nil {
			lastErr = err
			continue
		}
		lastProj = p
		a.emitClipProject(p)
	}
	if lastErr != nil && lastProj.ID == "" {
		a.tasks.Fail(taskID, lastErr)
		return lastProj, lastErr
	}
	a.tasks.Complete(taskID, "Downloads finished")
	if lastProj.ID == "" {
		lastProj, _ = a.LoadClipProject(projectID)
	}
	a.emitClips(a.GetClipsScanState())
	return lastProj, lastErr
}

// SaveClipCaptions saves edited pure dialogue lines (zero emojis in text), rewrites captions/*.md, and optionally exports .srt.
func (a *App) SaveClipCaptions(projectID, clipID string, lines []clips.CaptionLine, status clips.CaptionStatus, writeSRT bool) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, _, err := a.clipsMgr.SaveClipCaptions(a.currentClipsConfig(), projectID, clipID, lines, status, writeSRT)
	if err != nil {
		return proj, err
	}
	a.emitClipProject(proj)
	a.emitClips(a.GetClipsScanState())
	return proj, nil
}

// SetClipCaptionStatus toggles a clip's caption status ("none" | "whisper" | "ready" | "used").
func (a *App) SetClipCaptionStatus(projectID, clipID string, status clips.CaptionStatus) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, err := a.clipsMgr.SetCaptionStatus(a.currentClipsConfig(), projectID, clipID, status)
	if err != nil {
		return proj, err
	}
	a.emitClipProject(proj)
	a.emitClips(a.GetClipsScanState())
	return proj, nil
}

// RenameClipSpeaker renames a speaker tag globally across one clip (or the entire project if clipID == "").
func (a *App) RenameClipSpeaker(projectID, clipID, oldName, newName string) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	proj, err := a.clipsMgr.RenameSpeakerGlobal(a.currentClipsConfig(), projectID, clipID, oldName, newName)
	if err != nil {
		return proj, err
	}
	a.emitClipProject(proj)
	return proj, nil
}

// RunClipScoutTurn runs one interactive Clip Scout AI turn and persists the updated project + conversation ID.
func (a *App) RunClipScoutTurn(projectID, message, focusVideoID string) (clips.ScoutTurnResult, error) {
	if a.clipsMgr == nil {
		return clips.ScoutTurnResult{}, errors.New("Clips manager is not initialized")
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return clips.ScoutTurnResult{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindAgent, "Clip Scout analyzing...", "Thinking...", projectID, "clips", -1, true)
	res, err := a.clipsMgr.RunScoutTurn(taskCtx, a.currentClipsConfig(), projectID, message, focusVideoID, a.agentRunner, ag, cfg.AgentModels[ag.ID], cfg.AgentEffort, func(ev ai.ProgressEvent) {
		if ev.Detail != "" {
			a.tasks.UpdateProgress(taskID, -1, ev.Detail)
		}
	})
	if err != nil {
		a.tasks.Fail(taskID, err)
		return res, err
	}
	a.tasks.Complete(taskID, "Clip Scout updated project")
	a.emitClipProject(res.Project)
	a.emitClips(a.GetClipsScanState())
	return res, nil
}

// GenerateClipCaptions runs Local Whisper (if configured) + AI cleanup for one clip.
func (a *App) GenerateClipCaptions(projectID, clipID string, writeSRT bool) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	cfg := a.settings.Get()
	ag, _ := a.agents.Find(cfg.ActiveAgentID)
	wStatus := a.GetWhisperStatus()
	auth := a.GetYtDlpAuth()
	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindAgent, "Generating clip captions...", "Preparing audio...", clipID, "clips", -1, true)
	proj, _, err := a.clipsMgr.GenerateClipCaptions(taskCtx, a.currentClipsConfig(), projectID, clipID, wStatus, a.agentRunner, ag, cfg.AgentModels[ag.ID], cfg.AgentEffort, writeSRT, auth, a.lookPath, func(msg string) {
		a.tasks.UpdateProgress(taskID, -1, msg)
	})
	if err != nil {
		a.tasks.Fail(taskID, err)
		return proj, err
	}
	a.tasks.Complete(taskID, "Captions saved")
	a.emitClipProject(proj)
	a.emitClips(a.GetClipsScanState())
	return proj, nil
}

// GenerateBatchClipCaptions sequentially generates captions for multiple selected or all clips with live progress + cancel.
func (a *App) GenerateBatchClipCaptions(projectID string, clipIDs []string, writeSRT bool) (clips.Project, error) {
	if a.clipsMgr == nil {
		return clips.Project{}, errors.New("Clips manager is not initialized")
	}
	if len(clipIDs) == 0 {
		return a.LoadClipProject(projectID)
	}
	cfg := a.settings.Get()
	ag, _ := a.agents.Find(cfg.ActiveAgentID)
	wStatus := a.GetWhisperStatus()
	auth := a.GetYtDlpAuth()
	taskID, taskCtx := a.tasks.Start(
		a.baseCtx(),
		tasks.KindAgent,
		fmt.Sprintf("Generating captions for %d clip(s)", len(clipIDs)),
		"Starting batch...",
		projectID,
		"clips",
		0,
		true,
	)
	var lastProj clips.Project
	var lastErr error
	doneCount := 0
	for i, cid := range clipIDs {
		if taskCtx.Err() != nil {
			lastErr = errors.New("canceled by user")
			break
		}
		pctBase := i * 100 / len(clipIDs)
		p, _, err := a.clipsMgr.GenerateClipCaptions(
			taskCtx,
			a.currentClipsConfig(),
			projectID,
			cid,
			wStatus,
			a.agentRunner,
			ag,
			cfg.AgentModels[ag.ID],
			cfg.AgentEffort,
			writeSRT,
			auth,
			a.lookPath,
			func(msg string) {
				a.tasks.UpdateProgress(taskID, pctBase, fmt.Sprintf("[%d/%d] %s", i+1, len(clipIDs), msg))
			},
		)
		if err != nil {
			lastErr = err
			continue
		}
		doneCount++
		lastProj = p
		a.emitClipProject(p)
	}
	if doneCount == 0 && lastErr != nil {
		a.tasks.Fail(taskID, lastErr)
		return lastProj, lastErr
	}
	a.tasks.Complete(taskID, fmt.Sprintf("Generated captions for %d/%d clip(s)", doneCount, len(clipIDs)))
	if lastProj.ID == "" {
		lastProj, _ = a.LoadClipProject(projectID)
	}
	a.emitClips(a.GetClipsScanState())
	return lastProj, lastErr
}

// GetClipMediaTools reports installed yt-dlp, ffmpeg, and ffprobe paths.
func (a *App) GetClipMediaTools() clips.ToolPaths {
	return clips.DetectMediaTools(a.lookPath)
}

// GetWhisperStatus reports local whisper.cpp binary and GGML model availability.
func (a *App) GetWhisperStatus() clips.WhisperStatus {
	cfg := a.settings.Get()
	return clips.DetectWhisper(a.baseDir, cfg.WhisperBinaryPath, cfg.WhisperModelName, cfg.WhisperCaptionMode, a.lookPath)
}

// SaveWhisperSettings updates active model and caption mode ("whisper_ai" | "whisper_only" | "ai_only").
func (a *App) SaveWhisperSettings(activeModel, captionMode, customBinary string) (clips.WhisperStatus, error) {
	cur := a.settings.Get()
	if strings.TrimSpace(activeModel) != "" {
		cur.WhisperModelName = strings.TrimSpace(activeModel)
	}
	if strings.TrimSpace(captionMode) != "" {
		cur.WhisperCaptionMode = strings.TrimSpace(captionMode)
	}
	cur.WhisperBinaryPath = strings.TrimSpace(customBinary)
	if _, err := a.settings.Save(cur); err != nil {
		return a.GetWhisperStatus(), err
	}
	a.emit("shortflow:settings", a.settings.Get())
	return a.GetWhisperStatus(), nil
}

// InstallWhisperBinary downloads the official Windows whisper.cpp archive into ShortFlow's managed tools dir.
func (a *App) InstallWhisperBinary() (clips.WhisperStatus, error) {
	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindCache, "Installing whisper.cpp", "Checking latest release...", "binary", "whisper", -1, true)
	exePath, err := clips.InstallWhisperBinary(taskCtx, a.baseDir, func(msg string) {
		a.tasks.UpdateProgress(taskID, -1, msg)
	})
	if err != nil {
		a.tasks.Fail(taskID, err)
		return a.GetWhisperStatus(), err
	}
	cur := a.settings.Get()
	cur.WhisperBinaryPath = exePath
	_, _ = a.settings.Save(cur)
	a.tasks.Complete(taskID, "whisper.cpp installed")
	a.emit("shortflow:settings", a.settings.Get())
	return a.GetWhisperStatus(), nil
}

// DownloadWhisperModel downloads a GGML .bin model into ShortFlow's managed Whisper models directory.
func (a *App) DownloadWhisperModel(modelName string) (clips.WhisperStatus, error) {
	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindCache, "Downloading Whisper model "+modelName, "Starting download...", modelName, "whisper", -1, true)
	if _, err := clips.DownloadWhisperModel(taskCtx, a.baseDir, modelName, func(msg string) {
		a.tasks.UpdateProgress(taskID, -1, msg)
	}); err != nil {
		a.tasks.Fail(taskID, err)
		return a.GetWhisperStatus(), err
	}
	cur := a.settings.Get()
	cur.WhisperModelName = modelName
	_, _ = a.settings.Save(cur)
	a.tasks.Complete(taskID, "Model "+modelName+" ready")
	a.emit("shortflow:settings", a.settings.Get())
	return a.GetWhisperStatus(), nil
}

// OpenClipProjectFolder opens a project's local folder (or videos/captions subfolder) in Explorer.
func (a *App) OpenClipProjectFolder(projectID, sub string) error {
	if a.clipsMgr == nil {
		return errors.New("Clips manager is not initialized")
	}
	proj, err := a.clipsMgr.LoadProject(a.currentClipsConfig(), projectID)
	if err != nil {
		return err
	}
	target := proj.LocalDir
	if s := strings.TrimSpace(sub); s == "videos" || s == "captions" || s == "cache" {
		target = filepath.Join(proj.LocalDir, s)
	}
	if _, err := os.Stat(target); err != nil {
		return err
	}
	return a.openPath(target)
}

func emptyClipDownloadState() clips.DownloadState {
	return clips.DownloadState{
		MaxParallel:      clips.DefaultMaxParallel,
		DefaultFragments: clips.DefaultConcurrentFragments,
		DefaultQuality:   clips.QualityBest,
		Items:            []clips.DownloadItem{},
	}
}

// GetClipDownloads returns the live Download Manager queue and parallel settings.
func (a *App) GetClipDownloads() clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.State()
}

// EnqueueStandaloneResult packages the updated queue state plus any invalid input line messages.
type EnqueueStandaloneResult struct {
	State  clips.DownloadState `json:"state"`
	Errors []string            `json:"errors,omitempty"`
}

// EnqueueStandaloneClipDownloads adds one or more independent YouTube URLs/ranges (newline-separated) into the queue.
func (a *App) EnqueueStandaloneClipDownloads(rawLines, outDir string, paddingSec float64) EnqueueStandaloneResult {
	if a.downloadsMgr == nil {
		return EnqueueStandaloneResult{
			State:  emptyClipDownloadState(),
			Errors: []string{"Download manager unavailable"},
		}
	}
	st, errs := a.downloadsMgr.EnqueueStandalone(rawLines, outDir, paddingSec)
	return EnqueueStandaloneResult{State: st, Errors: errs}
}

// EnqueueProjectClipDownloads adds one or more clips from a Clips Studio project into the shared parallel queue.
func (a *App) EnqueueProjectClipDownloads(projectID string, clipIDs []string, paddingSec float64) (clips.DownloadState, error) {
	if a.downloadsMgr == nil || a.clipsMgr == nil {
		return emptyClipDownloadState(), errors.New("Download manager unavailable")
	}
	proj, err := a.clipsMgr.LoadProject(a.currentClipsConfig(), projectID)
	if err != nil {
		return a.downloadsMgr.State(), err
	}
	return a.downloadsMgr.EnqueueProjectClips(proj, clipIDs, paddingSec), nil
}

// StartClipDownloadNow bypasses maxParallel and starts a queued/failed/canceled item immediately.
func (a *App) StartClipDownloadNow(id string) clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.StartNow(id)
}

// CancelClipDownload stops an active or queued download cleanly.
func (a *App) CancelClipDownload(id string) clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.Cancel(id)
}

// RetryClipDownload re-queues one failed or canceled download.
func (a *App) RetryClipDownload(id string) clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.Retry(id)
}

// RetryFailedClipDownloads re-queues all failed downloads.
func (a *App) RetryFailedClipDownloads() clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.RetryFailed()
}

// SetClipDownloadMaxParallel updates the max concurrent download slots (1..3).
func (a *App) SetClipDownloadMaxParallel(n int) clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.SetMaxParallel(n)
}

// SetClipDownloadDefaultFragments updates the concurrent fragment count per download (1..3).
func (a *App) SetClipDownloadDefaultFragments(n int) clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.SetDefaultFragments(n)
}

// SetClipDownloadDefaultQuality updates the preferred download resolution ("best" | "2160" | "1440" | "1080" | "720").
func (a *App) SetClipDownloadDefaultQuality(quality string) clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.SetDefaultQuality(quality)
}

// PickClipDownloadDefaultDir selects the default output folder for standalone downloads.
func (a *App) PickClipDownloadDefaultDir() (clips.DownloadState, error) {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState(), errors.New("Download manager unavailable")
	}
	if a.pickDir == nil {
		return a.downloadsMgr.State(), errors.New("directory picker unavailable")
	}
	cur := a.downloadsMgr.State().DefaultOutDir
	dir, err := a.pickDir("Choose Standalone Clip Downloads Folder", cur)
	if err != nil || strings.TrimSpace(dir) == "" {
		return a.downloadsMgr.State(), err
	}
	return a.downloadsMgr.SetDefaultOutDir(dir), nil
}

// ClearCompletedClipDownloads clears completed/canceled entries from the queue UI (never deletes files on disk).
func (a *App) ClearCompletedClipDownloads() clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.ClearFinished()
}

// RemoveClipDownloadItem removes one non-running entry from the queue UI (never deletes files on disk).
func (a *App) RemoveClipDownloadItem(id string) clips.DownloadState {
	if a.downloadsMgr == nil {
		return emptyClipDownloadState()
	}
	return a.downloadsMgr.RemoveItem(id)
}

// GetYtDlpAuth returns the configured browser/cookies.txt setting for yt-dlp.
func (a *App) GetYtDlpAuth() clips.YtDlpAuthConfig {
	cur := a.settings.Get()
	return clips.YtDlpAuthConfig{
		Browser:    cur.YtDlpCookiesBrowser,
		CookieFile: cur.YtDlpCookiesFile,
	}
}

// SaveYtDlpAuth saves the browser/cookies.txt authentication preference for yt-dlp.
func (a *App) SaveYtDlpAuth(browser, cookieFile string) clips.YtDlpAuthConfig {
	cur := a.settings.Get()
	cur.YtDlpCookiesBrowser = strings.TrimSpace(browser)
	cur.YtDlpCookiesFile = strings.TrimSpace(cookieFile)
	_, _ = a.settings.Save(cur)
	a.emit("shortflow:settings", a.settings.Get())
	return a.GetYtDlpAuth()
}

// PickYtDlpCookieFile opens a native file picker for an exported Netscape cookies.txt file.
func (a *App) PickYtDlpCookieFile() (clips.YtDlpAuthConfig, error) {
	if a.ctx == nil {
		return a.GetYtDlpAuth(), errors.New("window context unavailable")
	}
	chosen, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select YouTube cookies.txt File",
		Filters: []runtime.FileFilter{
			{DisplayName: "Cookies Text Files (*.txt)", Pattern: "*.txt"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil || strings.TrimSpace(chosen) == "" {
		return a.GetYtDlpAuth(), err
	}
	return a.SaveYtDlpAuth("", chosen), nil
}

// OpenClipDownloadFolder opens the target folder (or file) for a download item in Explorer.
func (a *App) OpenClipDownloadFolder(id string, openFile bool) error {
	if a.downloadsMgr == nil {
		return errors.New("Download manager unavailable")
	}
	for _, it := range a.downloadsMgr.State().Items {
		if it.ID != id {
			continue
		}
		target := it.OutDir
		if openFile && it.OutputPath != "" {
			target = it.OutputPath
		}
		if target == "" {
			return errors.New("no output folder recorded")
		}
		if _, err := os.Stat(target); err != nil {
			return err
		}
		return a.openPath(target)
	}
	return errors.New("download item not found")
}
