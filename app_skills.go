package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/drive"
	"short-flow/internal/skillsync"
	"short-flow/internal/store"
	"strings"
	"time"
)

func (a *App) currentSkillsConfig() skillsync.Config {
	cfg := a.settings.Get()
	return skillsync.Config{
		DriveFolderID:   cfg.SkillsDriveFolderID,
		DriveFolderName: cfg.SkillsDriveFolderName,
		PipelineRootID:  cfg.DriveRootFolderID,
		IncludeEnv:      cfg.SkillsIncludeEnv,
		AutoManifest:    cfg.SkillsAutoManifest,
		Sources:         cfg.SkillsSources,
	}
}

func (a *App) emitSkillsScan(state skillsync.ScanState) {
	if state.LastScannedAt == "" && len(state.Sources) == 0 && len(state.Skills) == 0 {
		return
	}
	a.emit("shortflow:skills", state)
}

// GetSkillsScanState performs a fast offline scan across enabled agent skill sources, Brand Brain, and custom deps.
func (a *App) GetSkillsScanState() skillsync.ScanState {
	if a.skillsMgr == nil {
		return skillsync.ScanState{}
	}
	return a.skillsMgr.Scan(a.baseCtx(), nil, a.currentSkillsConfig())
}

// ScanSkillsWithDrive reconciles local skill sources and custom dependencies against Google Drive.
func (a *App) ScanSkillsWithDrive() skillsync.ScanState {
	if a.skillsMgr == nil {
		return skillsync.ScanState{}
	}
	cfg := a.currentSkillsConfig()
	cli, err := a.driveClient(a.baseCtx())
	var state skillsync.ScanState
	if err != nil || cli == nil {
		state = a.skillsMgr.Scan(a.baseCtx(), nil, cfg)
		if err != nil && cfg.DriveFolderID != "" {
			state.ScanError = err.Error()
		}
	} else {
		state = a.skillsMgr.Scan(a.baseCtx(), cli, cfg)
	}
	a.emitSkillsScan(state)
	return state
}

// SaveSkillsConfig updates Skills Sync settings (Drive backup root, exclusions, manifest, enabled sources) and rescans.
func (a *App) SaveSkillsConfig(
	driveFolderID, driveFolderName string,
	includeEnv, autoManifest bool,
	sources []store.SkillSourceConfig,
) (skillsync.ScanState, error) {
	cfg := a.settings.Get()
	cfg.SkillsDriveFolderID = strings.TrimSpace(driveFolderID)
	cfg.SkillsDriveFolderName = strings.TrimSpace(driveFolderName)
	cfg.SkillsIncludeEnv = includeEnv
	cfg.SkillsAutoManifest = autoManifest
	if sources != nil {
		cfg.SkillsSources = sources
	}
	if _, err := a.settings.Save(cfg); err != nil {
		return skillsync.ScanState{}, err
	}
	return a.ScanSkillsWithDrive(), nil
}

// CreatePrivateSkillsDriveFolder creates/ensures a private folder at My Drive root (outside shared ShortFlow root).
func (a *App) CreatePrivateSkillsDriveFolder(folderName string) (drive.Item, error) {
	name := strings.TrimSpace(folderName)
	if name == "" {
		name = "ShortFlow-Skills-Backup"
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return drive.Item{}, err
	}
	return cli.EnsureFolder(a.baseCtx(), "root", name)
}

// PickLocalPath opens a native directory or file picker cleanly for Skill Sync setup/custom deps.
func (a *App) PickLocalPath(mode, title, defaultDir string) (string, error) {
	if strings.EqualFold(mode, "file") {
		if a.pickFile == nil {
			return "", errors.New("file picker unavailable")
		}
		return a.pickFile(title)
	}
	if a.pickDir == nil {
		return "", errors.New("directory picker unavailable")
	}
	return a.pickDir(title, defaultDir)
}

// PickSkillSourceDir opens a native folder picker for sourceID (or creates a new custom source when sourceID == "__new__").
func (a *App) PickSkillSourceDir(sourceID, customLabel string) (skillsync.ScanState, error) {
	if a.pickDir == nil {
		return skillsync.ScanState{}, errors.New("directory picker unavailable")
	}
	cfg := a.settings.Get()
	defaultDir := ""
	for _, s := range cfg.SkillsSources {
		if s.ID == sourceID {
			defaultDir = s.LocalDir
			break
		}
	}
	title := "Select Local Skills Directory"
	if customLabel != "" {
		title = fmt.Sprintf("Select Skills Directory for %s", customLabel)
	}
	chosen, err := a.pickDir(title, defaultDir)
	if err != nil || chosen == "" {
		return a.GetSkillsScanState(), err
	}

	if sourceID == "__new__" {
		lbl := strings.TrimSpace(customLabel)
		if lbl == "" {
			lbl = filepath.Base(chosen)
		}
		slug := skillsync.SanitizeSlug(lbl)
		baseSlug := slug
		for i := 2; ; i++ {
			taken := false
			for _, s := range cfg.SkillsSources {
				if strings.EqualFold(s.ID, slug) {
					taken = true
					break
				}
			}
			if !taken {
				break
			}
			slug = fmt.Sprintf("%s-%d", baseSlug, i)
		}
		cfg.SkillsSources = append(cfg.SkillsSources, store.SkillSourceConfig{
			ID:        slug,
			Label:     lbl,
			AgentType: "custom",
			LocalDir:  chosen,
			Enabled:   true,
			BuiltIn:   false,
		})
	} else {
		for i := range cfg.SkillsSources {
			if cfg.SkillsSources[i].ID == sourceID {
				cfg.SkillsSources[i].LocalDir = chosen
				cfg.SkillsSources[i].Enabled = true
				break
			}
		}
	}
	if _, err := a.settings.Save(cfg); err != nil {
		return skillsync.ScanState{}, err
	}
	return a.ScanSkillsWithDrive(), nil
}

// RemoveCustomSkillSource removes a user-added custom source entry from Settings (local files stay untouched).
func (a *App) RemoveCustomSkillSource(sourceID string) (skillsync.ScanState, error) {
	cfg := a.settings.Get()
	kept := make([]store.SkillSourceConfig, 0, len(cfg.SkillsSources))
	for _, s := range cfg.SkillsSources {
		if s.ID == sourceID && !s.BuiltIn {
			continue
		}
		kept = append(kept, s)
	}
	cfg.SkillsSources = kept
	if _, err := a.settings.Save(cfg); err != nil {
		return skillsync.ScanState{}, err
	}
	return a.ScanSkillsWithDrive(), nil
}

// PushSkills uploads selected (or all eligible) skill files & custom deps to Google Drive.
func (a *App) PushSkills(skillKeys []string, resolutions map[string]skillsync.ConflictResolution) (skillsync.ActionResult, error) {
	if a.skillsMgr == nil {
		return skillsync.ActionResult{}, errors.New("Skill Sync manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return skillsync.ActionResult{}, err
	}
	res, err := a.skillsMgr.PushSkills(a.baseCtx(), cli, a.currentSkillsConfig(), skillKeys, resolutions, a.emitSkillsScan)
	a.emitSkillsScan(res.State)
	return res, err
}

// PullSkills downloads Drive copies into mapped local skill folders.
func (a *App) PullSkills(confirmOverwrite bool, skillKeys []string) (skillsync.ActionResult, error) {
	if a.skillsMgr == nil {
		return skillsync.ActionResult{}, errors.New("Skill Sync manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return skillsync.ActionResult{}, err
	}
	res, err := a.skillsMgr.PullSkills(a.baseCtx(), cli, a.currentSkillsConfig(), confirmOverwrite, skillKeys, a.emitSkillsScan)
	a.emitSkillsScan(res.State)
	return res, err
}

// SetSkillPin updates a skill's sync policy ("2way", "drive_only", "local_only") cleanly.
func (a *App) SetSkillPin(skillKey string, pin skillsync.FolderPin, confirmCleanup bool) (skillsync.ActionResult, error) {
	if a.skillsMgr == nil {
		return skillsync.ActionResult{}, errors.New("Skill Sync manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.skillsMgr.SetSkillPin(a.baseCtx(), cli, a.currentSkillsConfig(), skillKey, pin, confirmCleanup, a.emitSkillsScan)
	a.emitSkillsScan(res.State)
	return res, err
}

// TrashSkillFiles recoverably moves selected skill files to Local Recycle Bin, Drive Trash, or both.
func (a *App) TrashSkillFiles(fileKeys []string, target skillsync.TrashTarget) (skillsync.ActionResult, error) {
	if a.skillsMgr == nil {
		return skillsync.ActionResult{}, errors.New("Skill Sync manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.skillsMgr.TrashSkillFiles(a.baseCtx(), cli, a.currentSkillsConfig(), fileKeys, target, a.emitSkillsScan)
	a.emitSkillsScan(res.State)
	return res, err
}

// PrepareSkillPreview loads SKILL.md (or any file inside a skill) + dependency inspection metadata.
func (a *App) PrepareSkillPreview(skillKey, relFilePath string) (skillsync.PreviewData, error) {
	if a.skillsMgr == nil {
		return skillsync.PreviewData{}, errors.New("Skill Sync manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	return a.skillsMgr.PreparePreview(a.baseCtx(), cli, a.currentSkillsConfig(), skillKey, relFilePath)
}

// ExportSkillPack exports a portable .zip pack (skill + custom deps + manifest) to a user-chosen folder.
func (a *App) ExportSkillPack(skillKey string) (skillsync.ExportResult, error) {
	if a.skillsMgr == nil {
		return skillsync.ExportResult{}, errors.New("Skill Sync manager is not initialized")
	}
	if a.pickDir == nil {
		return skillsync.ExportResult{}, errors.New("directory picker unavailable")
	}
	home, _ := os.UserHomeDir()
	defaultExport := filepath.Join(home, "Downloads")
	destDir, err := a.pickDir("Export Skill Pack (.zip) Destination", defaultExport)
	if err != nil {
		return skillsync.ExportResult{}, err
	}
	if destDir == "" {
		return skillsync.ExportResult{}, nil
	}
	cli, _ := a.driveClient(a.baseCtx())
	return a.skillsMgr.ExportSkillPack(a.baseCtx(), cli, a.currentSkillsConfig(), skillKey, destDir)
}

// LinkSkillCustomDep associates a user-owned script/folder with a skill for Drive backup & restore.
func (a *App) LinkSkillCustomDep(skillKey, name, localPath, restoreTarget, notes string) (skillsync.ScanState, error) {
	if a.skillsMgr == nil {
		return skillsync.ScanState{}, errors.New("Skill Sync manager is not initialized")
	}
	_, err := a.skillsMgr.LinkCustomDep(skillKey, skillsync.CustomDepRecord{
		Name:          name,
		LocalPath:     localPath,
		RestoreTarget: restoreTarget,
		Notes:         notes,
	})
	if err != nil {
		return a.GetSkillsScanState(), err
	}
	return a.ScanSkillsWithDrive(), nil
}

// UnlinkSkillCustomDep detaches a custom dependency from a skill.
func (a *App) UnlinkSkillCustomDep(skillKey, depID string) (skillsync.ScanState, error) {
	if a.skillsMgr == nil {
		return skillsync.ScanState{}, errors.New("Skill Sync manager is not initialized")
	}
	if _, err := a.skillsMgr.UnlinkCustomDep(skillKey, depID); err != nil {
		return a.GetSkillsScanState(), err
	}
	return a.ScanSkillsWithDrive(), nil
}

// RelocateSkillCustomDep updates an existing custom dependency's local file or folder path.
func (a *App) RelocateSkillCustomDep(depID, newLocalPath string) (skillsync.ScanState, error) {
	if a.skillsMgr == nil {
		return skillsync.ScanState{}, errors.New("Skill Sync manager is not initialized")
	}
	if _, err := a.skillsMgr.RelocateCustomDep(depID, newLocalPath); err != nil {
		return a.GetSkillsScanState(), err
	}
	return a.ScanSkillsWithDrive(), nil
}

// PushCustomDeps backs up selected (or all) mapped custom dependencies to Google Drive _custom-deps/.
func (a *App) PushCustomDeps(depIDs []string) (skillsync.ActionResult, error) {
	if a.skillsMgr == nil {
		return skillsync.ActionResult{}, errors.New("Skill Sync manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return skillsync.ActionResult{}, err
	}
	res, err := a.skillsMgr.PushCustomDeps(a.baseCtx(), cli, a.currentSkillsConfig(), depIDs, a.emitSkillsScan)
	a.emitSkillsScan(res.State)
	return res, err
}

// PullCustomDep restores one backed-up custom dependency bundle from Google Drive to restoreTarget.
func (a *App) PullCustomDep(depID, restoreTarget string, confirmOverwrite bool) (skillsync.ActionResult, error) {
	if a.skillsMgr == nil {
		return skillsync.ActionResult{}, errors.New("Skill Sync manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return skillsync.ActionResult{}, err
	}
	res, err := a.skillsMgr.PullCustomDep(a.baseCtx(), cli, a.currentSkillsConfig(), depID, restoreTarget, confirmOverwrite, a.emitSkillsScan)
	a.emitSkillsScan(res.State)
	return res, err
}

// AnalyzeSkillDependencies invokes the bundled short-flow-skill-maintainer skill via the active AI agent
// to extract CLI dependencies and local custom dependencies into skills_manifest.json.
func (a *App) AnalyzeSkillDependencies(targetSkillKey string) (skillsync.AnalyzeResult, error) {
	if a.skillsMgr == nil {
		return skillsync.AnalyzeResult{}, errors.New("Skill Sync manager is not initialized")
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return skillsync.AnalyzeResult{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.skillsMgr.AnalyzeDependencies(
		a.baseCtx(), cli, a.currentSkillsConfig(),
		a.agentRunner, a.skill, ag, cfg.AgentModels[ag.ID], cfg.AgentEffort,
		targetSkillKey,
		func(ev ai.ProgressEvent) {
			a.emit("shortflow:agent-activity", AgentActivityEvent{
				ShortID:        "__skill_maintainer__",
				StepType:       ev.StepType,
				ToolName:       ev.ToolName,
				Detail:         ev.Detail,
				ConversationID: ev.ConversationID,
				Timestamp:      time.Now().UTC().Format(time.RFC3339),
			})
		},
		a.emitSkillsScan,
	)
	a.emitSkillsScan(res.State)
	return res, err
}

// PrepareSkillInstallPlan downloads/stages a skill pack (+ custom deps), optionally runs AI Smart Port
// via short-flow-skill-maintainer for cross-agent compatibility, and returns a reviewable InstallPlan.
func (a *App) PrepareSkillInstallPlan(req skillsync.InstallPlanRequest) (skillsync.InstallPlan, error) {
	if a.skillsMgr == nil {
		return skillsync.InstallPlan{}, errors.New("Skill Sync manager is not initialized")
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok && strings.EqualFold(req.Mode, "ai_port") {
		return skillsync.InstallPlan{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	cli, _ := a.driveClient(a.baseCtx())
	return a.skillsMgr.PrepareInstallPlan(
		a.baseCtx(), cli, a.currentSkillsConfig(),
		a.agentRunner, a.skill, ag, cfg.AgentModels[ag.ID], cfg.AgentEffort,
		req,
		func(ev ai.ProgressEvent) {
			a.emit("shortflow:agent-activity", AgentActivityEvent{
				ShortID:        "__skill_maintainer__",
				StepType:       ev.StepType,
				ToolName:       ev.ToolName,
				Detail:         ev.Detail,
				ConversationID: ev.ConversationID,
				Timestamp:      time.Now().UTC().Format(time.RFC3339),
			})
		},
	)
}

// ExecuteSkillInstallPlan applies a confirmed InstallPlan to the target agent folder and restores checked custom deps.
func (a *App) ExecuteSkillInstallPlan(req skillsync.ExecuteInstallRequest) (skillsync.ActionResult, error) {
	if a.skillsMgr == nil {
		return skillsync.ActionResult{}, errors.New("Skill Sync manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	res, err := a.skillsMgr.ExecuteInstallPlan(a.baseCtx(), cli, a.currentSkillsConfig(), req, a.emitSkillsScan)
	a.emitSkillsScan(res.State)
	return res, err
}
