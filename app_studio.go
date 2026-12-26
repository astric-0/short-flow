package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"short-flow/internal/notes"
	"short-flow/internal/studio"
	"strings"
)

// ListStudioWorkflows returns built-in AI Studio workflow starters (including Ad-Hoc Brainstorm).
func (a *App) ListStudioWorkflows() []studio.WorkflowPreset {
	if a.studio == nil {
		return nil
	}
	return a.studio.ListWorkflows()
}

// ListStudioSessions returns persisted Studio sessions sorted newest-first.
func (a *App) ListStudioSessions() []studio.Session {
	if a.studio == nil {
		return nil
	}
	return a.studio.ListSessions()
}

// GetStudioSession returns one Studio session by ID with refreshed loopback preview URLs.
func (a *App) GetStudioSession(sessionID string) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.GetSession(sessionID)
}

// CreateStudioSession initializes a fresh interactive AI Studio session.
func (a *App) CreateStudioSession(workflowID, title, initialPrompt string) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.CreateSession(workflowID, title, initialPrompt)
}

// RunStudioTurn submits answers/write-in/attachments to the active agent and streams live updates back.
func (a *App) RunStudioTurn(req studio.SubmitTurnRequest) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return studio.Session{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	model := cfg.AgentModels[ag.ID]
	var recentNotes []notes.NoteSummary
	if a.notesMgr != nil {
		recentNotes = a.notesMgr.SummariesForAI(a.currentNotesConfig(), 15)
	}
	params := studio.AgentRunParams{
		Agent:              ag,
		Model:              model,
		Effort:             cfg.AgentEffort,
		AssetsRootDir:      cfg.AssetsLocalDir,
		NotesRootDir:       cfg.NotesLocalDir,
		RecentNotes:        recentNotes,
		ChannelProfilePath: a.skill.Status().ChannelProfilePath,
		ExtraDirs:          cfg.ExtraContextDirs,
		HydrateAsset: func(ctx context.Context, itemKey string) (studio.TurnAttachment, error) {
			return a.hydrateStudioAssetWithCtx(ctx, itemKey)
		},
	}
	sess, err := a.studio.SubmitTurn(a.baseCtx(), req, params)
	if a.notesMgr != nil {
		a.emitNotes(a.GetNotesScanState())
	}
	return sess, err
}

// StopStudioRun immediately cancels an active agent turn in AI Studio.
func (a *App) StopStudioRun(sessionID string) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.StopRun(sessionID)
}

// JumpStudioCheckpoint rewinds an interactive session back to a prior step cleanly on a new branch.
func (a *App) JumpStudioCheckpoint(sessionID, checkpointID string) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.JumpToCheckpoint(sessionID, checkpointID)
}

// RestartStudioPhase resets a phase cleanly so the user can re-run or tweak it from its starting point.
func (a *App) RestartStudioPhase(sessionID, phaseID string) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.RestartPhase(sessionID, phaseID)
}

// BrowseStudioLocalFolder lists one local directory for the Studio Left Explorer's local-browse mode.
func (a *App) BrowseStudioLocalFolder(dirPath string) studio.LocalBrowseResult {
	if a.studio == nil {
		return studio.LocalBrowseResult{Dir: dirPath, Error: "AI Studio manager is not initialized"}
	}
	return a.studio.BrowseLocalFolder(dirPath)
}

// PickStudioLocalFolder lets the user choose an arbitrary local folder to explore in Studio Left Pane.
func (a *App) PickStudioLocalFolder(defaultDir string) (studio.LocalBrowseResult, error) {
	if a.studio == nil {
		return studio.LocalBrowseResult{}, errors.New("AI Studio manager is not initialized")
	}
	if a.pickDir == nil {
		return studio.LocalBrowseResult{}, errors.New("directory picker unavailable")
	}
	chosen, err := a.pickDir("Select Local Folder to Browse in AI Studio", defaultDir)
	if err != nil {
		return studio.LocalBrowseResult{}, err
	}
	if chosen == "" {
		return studio.LocalBrowseResult{}, nil
	}
	return a.studio.BrowseLocalFolder(chosen), nil
}

// HydrateStudioAsset resolves a merged Asset Explorer item into a cached local path + preview URL.
func (a *App) HydrateStudioAsset(itemKey string) (studio.TurnAttachment, error) {
	return a.hydrateStudioAssetWithCtx(a.baseCtx(), itemKey)
}

func (a *App) hydrateStudioAssetWithCtx(ctx context.Context, itemKey string) (studio.TurnAttachment, error) {
	if a.assets == nil {
		return studio.TurnAttachment{}, errors.New("Assets manager is not initialized")
	}
	cli, _ := a.driveClient(ctx)
	prev, err := a.assets.PreparePreview(ctx, cli, a.currentAssetsConfig(), itemKey)
	if err != nil {
		return studio.TurnAttachment{}, err
	}
	url := prev.URL
	if url == "" && prev.LocalPath != "" && a.studio != nil {
		url = a.studio.ResolvePreviewURL(prev.LocalPath)
	}
	source := "local"
	if prev.DriveURL != "" {
		source = "synced"
	}
	relDir := ""
	if idx := strings.LastIndex(itemKey, "/"); idx > 0 {
		relDir = itemKey[:idx]
	}
	return studio.TurnAttachment{
		Key:         itemKey,
		Name:        prev.FileName,
		LocalPath:   prev.LocalPath,
		RelDir:      relDir,
		Source:      source,
		PreviewKind: prev.PreviewKind,
		PreviewURL:  url,
	}, nil
}

// ResolveStudioLocalFileURL registers a local image on the loopback media server and returns its preview URL.
func (a *App) ResolveStudioLocalFileURL(localPath string) string {
	if a.studio == nil {
		return ""
	}
	return a.studio.ResolvePreviewURL(filepath.Clean(localPath))
}

// ResolveStudioAssetThumbnails batch-registers existing local image paths on the loopback server cleanly.
func (a *App) ResolveStudioAssetThumbnails(paths []string) map[string]string {
	if a.studio == nil {
		return map[string]string{}
	}
	return a.studio.ResolvePreviewURLs(paths)
}

// RenameStudioSession updates a Studio session's display title cleanly on disk.
func (a *App) RenameStudioSession(sessionID, newTitle string) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.RenameSession(sessionID, newTitle)
}

// ListStudioGlobalPermissions returns Studio-wide allow rules applied via agy --settings.
func (a *App) ListStudioGlobalPermissions() []string {
	if a.studio == nil {
		return nil
	}
	return a.studio.ListGlobalPermissions()
}

// RevokeStudioGlobalPermission removes a Studio-wide allow rule.
func (a *App) RevokeStudioGlobalPermission(rule string) ([]string, error) {
	if a.studio == nil {
		return nil, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.RevokeGlobalPermission(rule)
}

// RespondStudioPermission applies session/always/deny to a requested MCP/tool permission and optionally retries.
func (a *App) RespondStudioPermission(sessionID, rule, decision string, retryLastTurn bool) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	if strings.EqualFold(strings.TrimSpace(decision), "deny") {
		return a.studio.DenyPermission(sessionID, rule)
	}
	sess, err := a.studio.GrantPermission(sessionID, rule, decision)
	if err != nil {
		return sess, err
	}
	if retryLastTurn && sess.LastTurnInput != nil {
		return a.RunStudioTurn(*sess.LastTurnInput)
	}
	return sess, nil
}

// RemoveStudioRightPaneItem removes an item from Right Pane (and optionally recycles its local file).
func (a *App) RemoveStudioRightPaneItem(sessionID, kind, itemID string, deleteLocalFile bool) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.RemoveRightPaneItem(sessionID, kind, itemID, deleteLocalFile)
}

// ListStudioBlueprints returns starter composition archetypes for AI Studio's Two-Way Blueprint Builder.
func (a *App) ListStudioBlueprints() []studio.BlueprintArchetype {
	if a.studio == nil {
		return studio.ListStudioBlueprints()
	}
	return a.studio.ListBlueprints()
}

// UpdateStudioBlueprint persists optional BlueprintInput and CreativeBrief edits on a Studio session.
func (a *App) UpdateStudioBlueprint(sessionID string, bp *studio.BlueprintInput, brief *studio.CreativeBrief) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.UpdateBlueprint(sessionID, bp, brief)
}

// ToggleStudioRightPaneItemLock marks a Right Pane asset, blueprint layer, or output as locked/unlocked.
func (a *App) ToggleStudioRightPaneItemLock(sessionID, kind, itemID string, locked bool) (studio.Session, error) {
	if a.studio == nil {
		return studio.Session{}, errors.New("AI Studio manager is not initialized")
	}
	return a.studio.ToggleRightPaneItemLock(sessionID, kind, itemID, locked)
}

// GetStudioPhotopeaStatus returns the current status of the persistent Photopea daemon.
func (a *App) GetStudioPhotopeaStatus() studio.PhotopeaStatus {
	if a.photopea == nil {
		return studio.PhotopeaStatus{Error: "Photopea manager is not initialized"}
	}
	return a.photopea.Status()
}

// StartStudioPhotopea starts or reuses the persistent Photopea daemon.
func (a *App) StartStudioPhotopea() (studio.PhotopeaStatus, error) {
	if a.photopea == nil {
		return studio.PhotopeaStatus{}, errors.New("Photopea manager is not initialized")
	}
	_, _ = a.photopea.EnsureDefaultMCPConfig()
	return a.photopea.Start(a.baseCtx())
}

// StopStudioPhotopea terminates the persistent Photopea daemon.
func (a *App) StopStudioPhotopea() error {
	if a.photopea == nil {
		return nil
	}
	a.photopea.Stop()
	return nil
}

// EnsureStudioPhotopeaMCPConfig safely updates mcp_config.json to use photopea-shim.mjs.
func (a *App) EnsureStudioPhotopeaMCPConfig() (bool, error) {
	if a.photopea == nil {
		return false, errors.New("Photopea manager is not initialized")
	}
	return a.photopea.EnsureDefaultMCPConfig()
}

func isPathWithinAnyRoot(target string, roots []string) bool {
	absTarget, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return false
	}
	lowerTarget := strings.ToLower(absTarget)
	for _, root := range roots {
		r := strings.TrimSpace(root)
		if r == "" {
			continue
		}
		absRoot, err := filepath.Abs(filepath.Clean(r))
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(strings.ToLower(absRoot), lowerTarget)
		if err != nil {
			continue
		}
		if rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..") {
			return true
		}
	}
	return false
}
