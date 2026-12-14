package skillsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/drive"
	"short-flow/internal/store"
	"short-flow/internal/sync2way"
	"short-flow/internal/tasks"
	"strings"
	"time"
)

type analyzeOutputPayload struct {
	Summary    string            `json:"summary"`
	CLIDeps    []CLIDependency   `json:"cliDeps"`
	CustomDeps []CustomDepRecord `json:"customDeps"`
	Warnings   []string          `json:"warnings"`
}

type installOutputPayload struct {
	NeedsAdaptation   bool                     `json:"needsAdaptation"`
	AdaptationSummary string                   `json:"adaptationSummary"`
	StagedFiles       []InstallStagedFile      `json:"stagedFiles"`
	CLIDeps           []CLIDependency          `json:"cliDeps"`
	CustomDeps        []InstallCustomDepChoice `json:"customDepsToDeploy"`
	Warnings          []string                 `json:"warnings"`
}

// UnlinkCustomDep removes a custom dependency association from a skill (or from all skills when skillKey is empty).
func (m *Manager) UnlinkCustomDep(skillKey, depID string) (manifestDoc, error) {
	normSkill := strings.ToLower(strings.TrimSpace(skillKey))
	normDep := strings.ToLower(strings.TrimSpace(depID))
	m.mu.Lock()
	defer m.mu.Unlock()

	if normSkill == "" {
		delete(m.manifest.CustomDeps, normDep)
		for sk, rec := range m.manifest.Skills {
			kept := make([]string, 0, len(rec.CustomDepIDs))
			for _, id := range rec.CustomDepIDs {
				if id != normDep {
					kept = append(kept, id)
				}
			}
			if len(kept) != len(rec.CustomDepIDs) {
				rec.CustomDepIDs = kept
				m.manifest.Skills[sk] = rec
			}
		}
	} else {
		if rec, ok := m.manifest.Skills[normSkill]; ok {
			kept := make([]string, 0, len(rec.CustomDepIDs))
			for _, id := range rec.CustomDepIDs {
				if id != normDep {
					kept = append(kept, id)
				}
			}
			rec.CustomDepIDs = kept
			m.manifest.Skills[normSkill] = rec
		}
		if dep, ok := m.manifest.CustomDeps[normDep]; ok {
			keptSkills := make([]string, 0, len(dep.SkillKeys))
			for _, s := range dep.SkillKeys {
				if strings.ToLower(s) != normSkill {
					keptSkills = append(keptSkills, s)
				}
			}
			dep.SkillKeys = keptSkills
			if len(dep.SkillKeys) == 0 {
				delete(m.manifest.CustomDeps, normDep)
			} else {
				m.manifest.CustomDeps[normDep] = dep
			}
		}
	}
	if err := m.saveManifestLocked(); err != nil {
		return manifestDoc{}, err
	}
	return m.manifest, nil
}

// AnalyzeDependencies runs the bundled short-flow-skill-maintainer skill via the active agent
// to extract CLI prerequisites and local custom dependencies into skills_manifest.json.
func (m *Manager) AnalyzeDependencies(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	runner ai.Runner,
	skillStore *store.SkillStore,
	ag store.AgentConfig,
	model, effort, targetSkillKey string,
	onProgress func(ai.ProgressEvent),
	onEmit func(ScanState),
) (AnalyzeResult, error) {
	if runner == nil {
		return AnalyzeResult{}, errors.New("agent runner is not configured")
	}
	if skillStore == nil {
		return AnalyzeResult{}, errors.New("skill store is not configured")
	}
	skillSt, err := skillStore.EnsureFiles()
	if err != nil {
		return AnalyzeResult{}, err
	}

	state := m.Scan(ctx, cli, cfg)
	targetNorm := strings.ToLower(strings.TrimSpace(targetSkillKey))
	var targets []SkillEntry
	for _, sk := range state.Skills {
		if !sk.HasSkillMD && strings.EqualFold(sk.AgentType, "brand") {
			continue
		}
		switch targetNorm {
		case "", "unindexed":
			if sk.AnalyzedAt == "" {
				targets = append(targets, sk)
			}
		case "all":
			targets = append(targets, sk)
		default:
			if sk.Key == targetNorm {
				targets = append(targets, sk)
			}
		}
	}
	if len(targets) == 0 {
		return AnalyzeResult{State: state, AnalyzedCount: 0, Summary: "No matching skills require dependency analysis."}, nil
	}

	var taskID string
	var taskCtx context.Context
	if m.tracker != nil {
		title := fmt.Sprintf("Inspect %d skill(s) dependencies", len(targets))
		if len(targets) == 1 {
			title = fmt.Sprintf("Inspect %s dependencies", targets[0].SkillName)
		}
		taskID, taskCtx = m.tracker.Start(ctx, tasks.KindAgent, title, "Running Maintainer skill...", "", "skills", -1, true)
	} else {
		taskCtx = ctx
	}

	maintainerDir := filepath.Dir(skillSt.MaintainerSkillPath)
	stagingRoot := filepath.Join(m.baseDir, "skill-staging", "analyze")
	_ = os.MkdirAll(stagingRoot, 0o755)

	var allWarnings []string
	var lastSummary string
	analyzed := 0

	for i, sk := range targets {
		if taskCtx.Err() != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Cancel(taskID)
			}
			return AnalyzeResult{State: m.Scan(ctx, cli, cfg), AnalyzedCount: analyzed}, taskCtx.Err()
		}
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, -1, fmt.Sprintf("Analyzing %s (%d/%d)...", sk.SkillName, i+1, len(targets)))
		}

		inspectDir := sk.LocalDir
		if !sk.LocalExists {
			inspectDir = filepath.Join(stagingRoot, SanitizeSlug(sk.SourceID+"-"+sk.SkillName))
			if err := m.materializeSkillDir(taskCtx, cli, sk, inspectDir); err != nil {
				allWarnings = append(allWarnings, fmt.Sprintf("%s: %v", sk.SkillName, err))
				continue
			}
		}

		ctxPath := filepath.Join(stagingRoot, fmt.Sprintf("%s-context.json", SanitizeSlug(sk.Key)))
		outPath := filepath.Join(stagingRoot, fmt.Sprintf("%s-output.json", SanitizeSlug(sk.Key)))

		fileNames := make([]string, 0, len(sk.Files))
		for _, f := range sk.Files {
			fileNames = append(fileNames, f.RelPath)
		}
		trackedRoots := collectTrackedSkillRoots(cfg.Sources)
		m.mu.Lock()
		existingDeps := make([]map[string]string, 0, len(m.manifest.CustomDeps))
		for _, d := range m.manifest.CustomDeps {
			existingDeps = append(existingDeps, map[string]string{
				"id":        d.ID,
				"name":      d.Name,
				"localPath": d.LocalPath,
			})
		}
		m.mu.Unlock()
		payload := map[string]any{
			"mode":               "analyze_dependencies",
			"skillKey":           sk.Key,
			"skillName":          sk.SkillName,
			"sourceLabel":        sk.SourceLabel,
			"agentType":          sk.AgentType,
			"skillDir":           inspectDir,
			"files":              fileNames,
			"trackedSkillRoots":  trackedRoots,
			"existingCustomDeps": existingDeps,
			"outputPath":         outPath,
		}
		rawCtx, _ := json.MarshalIndent(payload, "", "  ")
		if err := store.WriteAtomic(ctxPath, append(rawCtx, '\n')); err != nil {
			return AnalyzeResult{State: m.Scan(ctx, cli, cfg), AnalyzedCount: analyzed}, err
		}

		prompt := buildAnalyzePrompt(ctxPath, outPath, inspectDir, sk)
		res, err := runner.RunJSON(taskCtx, ai.RunRequest{
			Agent:       ag,
			Model:       model,
			Effort:      effort,
			BundleDir:   inspectDir,
			SkillDir:    maintainerDir,
			ContextPath: ctxPath,
			OutputPath:  outPath,
			ShortID:     "skill-analyze-" + SanitizeSlug(sk.SkillName),
			Prompt:      prompt,
			OnProgress:  onProgress,
		})
		if err != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Fail(taskID, err)
			}
			return AnalyzeResult{State: m.Scan(ctx, cli, cfg), AnalyzedCount: analyzed}, err
		}

		var out analyzeOutputPayload
		if err := json.Unmarshal(res.JSON, &out); err != nil {
			allWarnings = append(allWarnings, fmt.Sprintf("%s: parse maintainer JSON: %v", sk.SkillName, err))
			continue
		}

		m.applyAnalyzeOutput(sk, out, cfg.Sources)
		analyzed++
		lastSummary = strings.TrimSpace(out.Summary)
		allWarnings = append(allWarnings, out.Warnings...)
	}

	updated := m.Scan(ctx, cli, cfg)
	if cfg.AutoManifest && cli != nil && cfg.DriveFolderID != "" {
		_ = m.syncDriveCatalog(ctx, cli, cfg, updated)
	}
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Analyzed %d skill(s)", analyzed))
	}
	if onEmit != nil {
		onEmit(updated)
	}
	return AnalyzeResult{
		State:         updated,
		AnalyzedCount: analyzed,
		Summary:       lastSummary,
		Warnings:      allWarnings,
	}, nil
}

func collectTrackedSkillRoots(sources []store.SkillSourceConfig) []string {
	var roots []string
	seen := map[string]bool{}
	for _, s := range sources {
		if strings.EqualFold(s.AgentType, "brand") || strings.TrimSpace(s.LocalDir) == "" {
			continue
		}
		clean := filepath.Clean(expandUserPath(s.LocalDir))
		key := canonicalPathKey(clean)
		if key != "" && !seen[key] {
			seen[key] = true
			roots = append(roots, clean)
		}
	}
	return roots
}

func canonicalPathKey(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	return strings.ToLower(filepath.Clean(expandUserPath(trimmed)))
}

func isUnderTrackedSkillRoot(targetPath string, sources []store.SkillSourceConfig) bool {
	targetKey := canonicalPathKey(targetPath)
	if targetKey == "" {
		return false
	}
	for _, s := range sources {
		if strings.EqualFold(s.AgentType, "brand") || strings.TrimSpace(s.LocalDir) == "" {
			continue
		}
		rootKey := canonicalPathKey(s.LocalDir)
		if rootKey == "" {
			continue
		}
		if targetKey == rootKey {
			return true
		}
		rel, err := filepath.Rel(rootKey, targetKey)
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, "..") {
			return true
		}
	}
	return false
}

func (m *Manager) findMatchingDepIDLocked(cleanPath string) string {
	want := canonicalPathKey(cleanPath)
	if want == "" {
		return ""
	}
	for id, dep := range m.manifest.CustomDeps {
		if canonicalPathKey(dep.LocalPath) == want {
			return id
		}
	}
	return ""
}

// reconcileManifestCustomDeps merges duplicate custom-dep paths and drops unbacked sibling-skill entries cleanly.
func (m *Manager) reconcileManifestCustomDeps(sources []store.SkillSourceConfig, driveDeps map[string]*driveCustomDepInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()

	changed := false
	hasDrive := func(id string) bool {
		if driveDeps == nil {
			return false
		}
		info, ok := driveDeps[id]
		return ok && info != nil && len(info.Files) > 0
	}

	// 1. Remove unbacked customDeps pointing inside an already-synced agent skills directory.
	if driveDeps != nil {
		for id, dep := range m.manifest.CustomDeps {
			if !hasDrive(id) && dep.LocalPath != "" && isUnderTrackedSkillRoot(dep.LocalPath, sources) {
				delete(m.manifest.CustomDeps, id)
				changed = true
			}
		}
	}

	// 2. Deduplicate customDeps sharing the exact same canonical LocalPath.
	byPath := map[string][]string{}
	for id, dep := range m.manifest.CustomDeps {
		pk := canonicalPathKey(dep.LocalPath)
		if pk == "" {
			continue
		}
		byPath[pk] = append(byPath[pk], id)
	}
	remap := map[string]string{}
	for _, ids := range byPath {
		if len(ids) < 2 {
			continue
		}
		// Pick canonical ID: prefer one already backed up on Drive, else shortest ID (alphabetical tiebreak).
		keep := ids[0]
		for _, candidate := range ids[1:] {
			candDrive := hasDrive(candidate)
			keepDrive := hasDrive(keep)
			if candDrive != keepDrive {
				if candDrive {
					keep = candidate
				}
				continue
			}
			if len(candidate) < len(keep) || (len(candidate) == len(keep) && candidate < keep) {
				keep = candidate
			}
		}
		merged := m.manifest.CustomDeps[keep]
		skSet := map[string]bool{}
		for _, k := range merged.SkillKeys {
			skSet[k] = true
		}
		for _, id := range ids {
			if id == keep {
				continue
			}
			dup := m.manifest.CustomDeps[id]
			for _, k := range dup.SkillKeys {
				skSet[k] = true
			}
			if !hasDrive(id) {
				remap[id] = keep
				delete(m.manifest.CustomDeps, id)
				changed = true
			}
		}
		merged.SkillKeys = sortedKeys(skSet)
		m.manifest.CustomDeps[keep] = merged
	}

	if changed {
		for skKey, rec := range m.manifest.Skills {
			set := map[string]bool{}
			for _, id := range rec.CustomDepIDs {
				if mapped, ok := remap[id]; ok {
					id = mapped
				}
				if _, exists := m.manifest.CustomDeps[id]; exists {
					set[id] = true
				}
			}
			nextIDs := sortedKeys(set)
			if len(nextIDs) != len(rec.CustomDepIDs) {
				rec.CustomDepIDs = nextIDs
				m.manifest.Skills[skKey] = rec
			}
		}
		_ = m.saveManifestLocked()
	}
}

func (m *Manager) applyAnalyzeOutput(sk SkillEntry, out analyzeOutputPayload, sources []store.SkillSourceConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()

	rec := m.manifest.Skills[sk.Key]
	rec.SkillKey = sk.Key
	rec.SourceID = sk.SourceID
	rec.AgentType = sk.AgentType
	rec.SkillName = sk.SkillName
	if rec.Description == "" {
		rec.Description = sk.Description
	}
	rec.Summary = strings.TrimSpace(out.Summary)
	rec.CLIDeps = ResolveCLIStatuses(out.CLIDeps, m.lookPath)
	rec.Warnings = append([]string{}, out.Warnings...)
	rec.AnalyzedAt = m.now().UTC().Format(time.RFC3339)

	depSet := map[string]bool{}
	for _, id := range rec.CustomDepIDs {
		depSet[id] = true
	}
	for _, cd := range out.CustomDeps {
		cleanPath := strings.TrimSpace(cd.LocalPath)
		if cleanPath == "" && strings.TrimSpace(cd.RestoreTarget) == "" {
			continue
		}
		if cleanPath != "" {
			cleanPath = expandUserPath(cleanPath)
		}
		// Never duplicate sibling skills already inside tracked agent skill directories.
		if cleanPath != "" && isUnderTrackedSkillRoot(cleanPath, sources) {
			continue
		}
		id := SanitizeSlug(cd.ID)
		if id == "dep" && cleanPath != "" {
			id = SanitizeSlug(filepath.Base(cleanPath))
		}
		if existingID := m.findMatchingDepIDLocked(cleanPath); existingID != "" {
			id = existingID
		}
		kind := strings.ToLower(strings.TrimSpace(cd.Kind))
		if kind != "dir" {
			kind = "file"
			if cleanPath != "" {
				if st, err := os.Stat(cleanPath); err == nil && st.IsDir() {
					kind = "dir"
				}
			}
		}
		name := strings.TrimSpace(cd.Name)
		if name == "" && cleanPath != "" {
			name = filepath.Base(cleanPath)
		}
		restore := strings.TrimSpace(cd.RestoreTarget)
		if restore != "" {
			restore = expandUserPath(restore)
		} else {
			restore = cleanPath
		}

		existing := m.manifest.CustomDeps[id]
		if existing.Name != "" && strings.EqualFold(canonicalPathKey(existing.LocalPath), canonicalPathKey(cleanPath)) {
			name = existing.Name
		}
		skSet := map[string]bool{}
		for _, k := range existing.SkillKeys {
			skSet[k] = true
		}
		skSet[sk.Key] = true
		m.manifest.CustomDeps[id] = CustomDepRecord{
			ID:            id,
			Name:          name,
			LocalPath:     cleanPath,
			Kind:          kind,
			RestoreTarget: restore,
			Notes:         strings.TrimSpace(cd.Notes),
			SkillKeys:     sortedKeys(skSet),
		}
		depSet[id] = true
	}
	rec.CustomDepIDs = sortedKeys(depSet)
	m.manifest.Skills[sk.Key] = rec
	_ = m.saveManifestLocked()
}

// PrepareInstallPlan stages a skill (and any backed-up custom deps), optionally runs the bundled
// short-flow-skill-maintainer skill via active agent to port SKILL.md between agents, and returns
// a full preview InstallPlan without modifying system agent folders until confirmed.
func (m *Manager) PrepareInstallPlan(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	runner ai.Runner,
	skillStore *store.SkillStore,
	ag store.AgentConfig,
	model, effort string,
	req InstallPlanRequest,
	onProgress func(ai.ProgressEvent),
) (InstallPlan, error) {
	state := m.Scan(ctx, cli, cfg)
	skKey := strings.ToLower(strings.TrimSpace(req.SourceSkillKey))
	var srcSkill *SkillEntry
	for i := range state.Skills {
		if state.Skills[i].Key == skKey {
			srcSkill = &state.Skills[i]
			break
		}
	}
	if srcSkill == nil {
		return InstallPlan{}, fmt.Errorf("skill %q not found", req.SourceSkillKey)
	}
	if strings.EqualFold(srcSkill.AgentType, "brand") {
		return InstallPlan{}, errors.New("use Pull instead for ShortFlow Brand Brain files")
	}

	targetSrcID := strings.ToLower(strings.TrimSpace(req.TargetSourceID))
	var targetSrc *SkillSourceState
	for i := range state.Sources {
		if strings.EqualFold(state.Sources[i].ID, targetSrcID) {
			targetSrc = &state.Sources[i]
			break
		}
	}
	if targetSrc == nil || strings.TrimSpace(targetSrc.LocalDir) == "" {
		return InstallPlan{}, fmt.Errorf("target agent source %q has no configured local directory", req.TargetSourceID)
	}
	if strings.EqualFold(targetSrc.AgentType, "brand") {
		return InstallPlan{}, errors.New("cannot install an agent skill into Brand Brain folder")
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		if strings.EqualFold(srcSkill.AgentType, targetSrc.AgentType) {
			mode = "direct"
		} else {
			mode = "ai_port"
		}
	}

	planID := fmt.Sprintf("plan-%d-%s", m.now().UnixNano(), SanitizeSlug(srcSkill.SkillName))
	planRoot := filepath.Join(m.baseDir, "skill-staging", planID)
	stagedSourceDir := filepath.Join(planRoot, "source")
	stagedTargetDir := filepath.Join(planRoot, "target")
	stagedDepsRoot := filepath.Join(planRoot, "custom-deps")
	for _, d := range []string{stagedSourceDir, stagedTargetDir, stagedDepsRoot} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return InstallPlan{}, err
		}
	}

	var taskID string
	var taskCtx context.Context
	if m.tracker != nil {
		title := fmt.Sprintf("Prepare install %s → %s", srcSkill.SkillName, targetSrc.Label)
		taskID, taskCtx = m.tracker.Start(ctx, tasks.KindAgent, title, "Staging skill pack...", "", "skills", -1, true)
	} else {
		taskCtx = ctx
	}

	if err := m.materializeSkillDir(taskCtx, cli, *srcSkill, stagedSourceDir); err != nil {
		if m.tracker != nil && taskID != "" {
			m.tracker.Fail(taskID, err)
		}
		return InstallPlan{}, fmt.Errorf("stage source skill: %w", err)
	}

	// Copy baseline files to stagedTargetDir first so scripts/resources are always present.
	if err := copyDirTree(stagedSourceDir, stagedTargetDir, srcSkill.AgentType, cfg.IncludeEnv); err != nil {
		if m.tracker != nil && taskID != "" {
			m.tracker.Fail(taskID, err)
		}
		return InstallPlan{}, err
	}

	// Stage custom dependencies (prefer local if present, else download from Drive backup).
	customChoices := make([]InstallCustomDepChoice, 0, len(srcSkill.CustomDeps))
	for _, cd := range srcSkill.CustomDeps {
		depStage := filepath.Join(stagedDepsRoot, cd.ID)
		avail := false
		if cd.LocalExists && cd.LocalPath != "" {
			if err := stageLocalDep(cd.LocalPath, depStage, cfg.IncludeEnv); err == nil {
				avail = true
			}
		} else if cd.DriveExists && cd.DriveFolderID != "" && cli != nil {
			if err := m.downloadCustomDepToDir(taskCtx, cli, cd.DriveFolderID, depStage); err == nil {
				avail = true
			}
		}
		restore := cd.RestoreTarget
		if restore == "" {
			restore = cd.LocalPath
		}
		targetExists := false
		if restore != "" {
			if _, err := os.Stat(restore); err == nil {
				targetExists = true
			}
		}
		customChoices = append(customChoices, InstallCustomDepChoice{
			ID:            cd.ID,
			Name:          cd.Name,
			Kind:          cd.Kind,
			StagedPath:    depStage,
			RestoreTarget: restore,
			Available:     avail,
			Selected:      avail && restore != "",
			TargetExists:  targetExists,
			Notes:         cd.Notes,
		})
	}

	targetSkillDir := filepath.Join(targetSrc.LocalDir, srcSkill.SkillName)
	_, targetStatErr := os.Stat(targetSkillDir)
	targetExists := targetStatErr == nil

	plan := InstallPlan{
		PlanID:            planID,
		SourceSkillKey:    srcSkill.Key,
		SkillName:         srcSkill.SkillName,
		FromAgentType:     srcSkill.AgentType,
		ToSourceID:        targetSrc.ID,
		ToAgentType:       targetSrc.AgentType,
		Mode:              mode,
		TargetDir:         targetSkillDir,
		TargetExists:      targetExists,
		StagedDir:         stagedTargetDir,
		NeedsAdaptation:   mode == "ai_port" && !strings.EqualFold(srcSkill.AgentType, targetSrc.AgentType),
		AdaptationSummary: "Direct copy of portable skill files into target agent directory.",
		CustomDeps:        customChoices,
		CLIDeps:           ResolveCLIStatuses(srcSkill.CLIDeps, m.lookPath),
		Warnings:          append([]string{}, srcSkill.Warnings...),
		CreatedAt:         m.now().UTC().Format(time.RFC3339),
	}

	if mode == "ai_port" {
		if runner == nil || skillStore == nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Fail(taskID, errors.New("agent runner not configured for AI Smart Port"))
			}
			return InstallPlan{}, errors.New("active AI agent is required for AI Smart Port mode (or switch to Direct Copy)")
		}
		skillSt, err := skillStore.EnsureFiles()
		if err != nil {
			return InstallPlan{}, err
		}
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, -1, fmt.Sprintf("Adapting %s (%s -> %s) with Maintainer skill...", srcSkill.SkillName, srcSkill.AgentType, targetSrc.AgentType))
		}
		ctxPath := filepath.Join(planRoot, "install-context.json")
		outPath := filepath.Join(planRoot, "install-output.json")
		payload := map[string]any{
			"mode":            "install_skill",
			"skillName":       srcSkill.SkillName,
			"fromAgentType":   srcSkill.AgentType,
			"toAgentType":     targetSrc.AgentType,
			"sourceSkillDir":  stagedSourceDir,
			"targetAgentDir":  targetSkillDir,
			"stagedTargetDir": stagedTargetDir,
			"customDeps":      customChoices,
			"cliDeps":         plan.CLIDeps,
			"outputPath":      outPath,
		}
		rawCtx, _ := json.MarshalIndent(payload, "", "  ")
		_ = store.WriteAtomic(ctxPath, append(rawCtx, '\n'))

		prompt := buildInstallPortPrompt(ctxPath, outPath, stagedSourceDir, stagedTargetDir, *srcSkill, *targetSrc)
		res, err := runner.RunJSON(taskCtx, ai.RunRequest{
			Agent:       ag,
			Model:       model,
			Effort:      effort,
			BundleDir:   stagedTargetDir,
			SkillDir:    filepath.Dir(skillSt.MaintainerSkillPath),
			ExtraDirs:   []string{stagedSourceDir},
			ContextPath: ctxPath,
			OutputPath:  outPath,
			ShortID:     "skill-port-" + SanitizeSlug(srcSkill.SkillName),
			Prompt:      prompt,
			OnProgress:  onProgress,
		})
		if err != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Fail(taskID, err)
			}
			return InstallPlan{}, err
		}
		var out installOutputPayload
		if err := json.Unmarshal(res.JSON, &out); err != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Fail(taskID, err)
			}
			return InstallPlan{}, fmt.Errorf("parse install plan JSON: %w", err)
		}
		plan.NeedsAdaptation = out.NeedsAdaptation
		if strings.TrimSpace(out.AdaptationSummary) != "" {
			plan.AdaptationSummary = strings.TrimSpace(out.AdaptationSummary)
		}
		if len(out.CLIDeps) > 0 {
			plan.CLIDeps = ResolveCLIStatuses(out.CLIDeps, m.lookPath)
		}
		if len(out.Warnings) > 0 {
			plan.Warnings = append(plan.Warnings, out.Warnings...)
		}
		// Merge AI custom dependency suggestions onto prepared choices.
		for _, sug := range out.CustomDeps {
			for idx := range plan.CustomDeps {
				if plan.CustomDeps[idx].ID == SanitizeSlug(sug.ID) {
					if strings.TrimSpace(sug.RestoreTarget) != "" {
						plan.CustomDeps[idx].RestoreTarget = expandUserPath(sug.RestoreTarget)
					}
					plan.CustomDeps[idx].Selected = sug.Selected && plan.CustomDeps[idx].Available
				}
			}
		}
	}

	plan.StagedFiles = collectStagedFileSummaries(stagedTargetDir, mode == "ai_port")
	if previewMD, err := sync2way.ReadLocalTextPreview(filepath.Join(stagedTargetDir, "SKILL.md"), 128*1024); err == nil {
		plan.SkillMDPreview = previewMD
	}

	m.mu.Lock()
	m.plans[planID] = &plan
	m.mu.Unlock()

	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Install plan ready for %s", srcSkill.SkillName))
	}
	return plan, nil
}

// ExecuteInstallPlan applies a reviewed InstallPlan to TargetDir and restores selected custom dependencies cleanly.
func (m *Manager) ExecuteInstallPlan(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	req ExecuteInstallRequest,
	onEmit func(ScanState),
) (ActionResult, error) {
	m.mu.Lock()
	plan, ok := m.plans[req.PlanID]
	m.mu.Unlock()
	if !ok || plan == nil {
		return ActionResult{}, errors.New("install plan expired or not found; prepare install plan again")
	}

	if _, err := os.Stat(plan.TargetDir); err == nil && !req.OverwriteTarget {
		return ActionResult{
			State:         m.Scan(ctx, cli, cfg),
			NeedsConfirm:  true,
			ConfirmReason: fmt.Sprintf("Target skill already exists at %s. Replace it cleanly (moving old version to Recycle Bin)?", plan.TargetDir),
		}, nil
	}
	if _, err := os.Stat(plan.TargetDir); err == nil && req.OverwriteTarget {
		if err := m.trashLocal(plan.TargetDir); err != nil {
			return ActionResult{}, fmt.Errorf("move existing target %s to Recycle Bin: %w", plan.TargetDir, err)
		}
	}

	if err := copyDirTree(plan.StagedDir, plan.TargetDir, plan.ToAgentType, cfg.IncludeEnv); err != nil {
		return ActionResult{}, fmt.Errorf("install staged files to %s: %w", plan.TargetDir, err)
	}

	selectedDeps := normalizeKeySet(req.SelectedCustomDepIDs)
	restoredDeps := 0
	var restoredDepIDs []string
	for _, choice := range plan.CustomDeps {
		if !choice.Available || !selectedDeps[strings.ToLower(choice.ID)] {
			continue
		}
		dest := strings.TrimSpace(choice.RestoreTarget)
		if override, ok := req.CustomDepTargets[choice.ID]; ok && strings.TrimSpace(override) != "" {
			dest = strings.TrimSpace(override)
		}
		if dest == "" {
			continue
		}
		dest = filepath.Clean(expandUserPath(dest))
		if choice.Kind == "file" {
			entries, _ := os.ReadDir(choice.StagedPath)
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				srcFile := filepath.Join(choice.StagedPath, ent.Name())
				if _, stErr := os.Stat(dest); stErr == nil {
					_ = m.trashLocal(dest)
				}
				if err := sync2way.CopyFileAtomic(srcFile, dest); err != nil {
					return ActionResult{}, fmt.Errorf("restore custom dependency %s: %w", dest, err)
				}
				restoredDeps++
				restoredDepIDs = append(restoredDepIDs, choice.ID)
				break
			}
		} else {
			if _, stErr := os.Stat(dest); stErr == nil {
				_ = m.trashLocal(dest)
			}
			if err := copyDirTree(choice.StagedPath, dest, "custom", cfg.IncludeEnv); err != nil {
				return ActionResult{}, fmt.Errorf("restore custom dependency dir %s: %w", dest, err)
			}
			restoredDeps++
			restoredDepIDs = append(restoredDepIDs, choice.ID)
		}
	}

	// Copy/carry manifest metadata onto the newly installed skill entry.
	newSkillKey := skillKeyFor(plan.ToSourceID, plan.SkillName)
	m.mu.Lock()
	srcRec := m.manifest.Skills[strings.ToLower(strings.TrimSpace(plan.SourceSkillKey))]
	targetRec := m.manifest.Skills[newSkillKey]
	targetRec.SkillKey = newSkillKey
	targetRec.SourceID = plan.ToSourceID
	targetRec.AgentType = plan.ToAgentType
	targetRec.SkillName = plan.SkillName
	if targetRec.Description == "" {
		targetRec.Description = srcRec.Description
	}
	if targetRec.Summary == "" {
		if srcRec.Summary != "" {
			targetRec.Summary = srcRec.Summary
		} else if plan.AdaptationSummary != "" {
			targetRec.Summary = plan.AdaptationSummary
		}
	}
	if len(plan.Warnings) > 0 && len(targetRec.Warnings) == 0 {
		targetRec.Warnings = append([]string{}, plan.Warnings...)
	}
	targetRec.CLIDeps = plan.CLIDeps
	if len(restoredDepIDs) > 0 {
		set := map[string]bool{}
		for _, id := range targetRec.CustomDepIDs {
			set[id] = true
		}
		for _, id := range restoredDepIDs {
			set[id] = true
		}
		targetRec.CustomDepIDs = sortedKeys(set)
	}
	targetRec.AnalyzedAt = m.now().UTC().Format(time.RFC3339)
	m.manifest.Skills[newSkillKey] = targetRec
	_ = m.saveManifestLocked()
	m.mu.Unlock()

	updated := m.Scan(ctx, cli, cfg)
	if onEmit != nil {
		onEmit(updated)
	}
	return ActionResult{
		State:   updated,
		Message: fmt.Sprintf("Installed %s into %s (%d custom dep(s) restored).", plan.SkillName, plan.TargetDir, restoredDeps),
	}, nil
}

func (m *Manager) materializeSkillDir(ctx context.Context, cli drive.Client, sk SkillEntry, destDir string) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	for _, f := range sk.Files {
		dst := filepath.Join(destDir, filepath.FromSlash(f.RelPath))
		if f.LocalExists && f.LocalPath != "" {
			if err := sync2way.CopyFileAtomic(f.LocalPath, dst); err != nil {
				return err
			}
			continue
		}
		if f.DriveExists && f.DriveFileID != "" && cli != nil {
			if _, err := sync2way.DownloadToDirAtomic(ctx, cli, f.DriveFileID, filepath.Dir(dst), filepath.Base(dst), f.DriveSizeBytes, f.ModifiedUnix, m.trashLocal, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Manager) downloadCustomDepToDir(ctx context.Context, cli drive.Client, driveFolderID, destDir string) error {
	files := map[string]driveFileRecord{}
	if err := walkDriveDepTree(ctx, cli, driveFolderID, "", files); err != nil {
		return err
	}
	for _, df := range files {
		dst := filepath.Join(destDir, filepath.FromSlash(df.RelPath))
		if _, err := sync2way.DownloadToDirAtomic(ctx, cli, df.DriveFileID, filepath.Dir(dst), filepath.Base(dst), df.SizeBytes, df.ModUnix, m.trashLocal, nil); err != nil {
			return err
		}
	}
	return nil
}

func stageLocalDep(srcPath, destDir string, includeEnv bool) error {
	st, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return sync2way.CopyFileAtomic(srcPath, filepath.Join(destDir, filepath.Base(srcPath)))
	}
	return copyDirTree(srcPath, destDir, "custom", includeEnv)
}

func copyDirTree(srcDir, dstDir, agentType string, includeEnv bool) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || path == srcDir {
			return nil
		}
		if IsSymlinkOrJunction(path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if ShouldExclude(relSlash, true, agentType, includeEnv) {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dstDir, rel), 0o755)
		}
		if ShouldExclude(relSlash, false, agentType, includeEnv) {
			return nil
		}
		return sync2way.CopyFileAtomic(path, filepath.Join(dstDir, rel))
	})
}

func collectStagedFileSummaries(stagedDir string, adapted bool) []InstallStagedFile {
	var out []InstallStagedFile
	_ = filepath.WalkDir(stagedDir, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(stagedDir, p)
		if err != nil {
			return nil
		}
		info, _ := d.Info()
		var sz int64
		if info != nil {
			sz = info.Size()
		}
		action := "copied"
		if adapted && strings.EqualFold(filepath.ToSlash(rel), "SKILL.md") {
			action = "adapted"
		}
		out = append(out, InstallStagedFile{
			RelPath:   filepath.ToSlash(rel),
			Action:    action,
			SizeBytes: sz,
		})
		return nil
	})
	return out
}

func expandUserPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		if strings.HasPrefix(trimmed, `~\`) || strings.HasPrefix(trimmed, `~/`) {
			trimmed = filepath.Join(home, trimmed[2:])
		}
		trimmed = strings.ReplaceAll(trimmed, "%USERPROFILE%", home)
	}
	return filepath.Clean(trimmed)
}

func buildAnalyzePrompt(ctxPath, outPath, skillDir string, sk SkillEntry) string {
	return fmt.Sprintf(`Run in ShortFlow Skill Maintainer analyze_dependencies mode.
Read context JSON at: %s
Inspect the skill folder: %s (skill: %s, source agent: %s).
Follow short-flow-skill-maintainer SKILL.md rules strictly:
1. Extract required/optional system CLI tools into cliDeps (command, required, installHint, notes).
2. Extract external user-owned custom scripts/commands/shared folders referenced outside %s into customDeps (id, name, localPath, kind, restoreTarget, notes).
3. Add concise warnings if any references are broken or hardcoded to another user profile.
Write valid JSON matching the analyze_dependencies schema directly to %s (and nothing extra outside JSON).`,
		ctxPath, skillDir, sk.SkillName, sk.AgentType, skillDir, outPath)
}

func buildInstallPortPrompt(ctxPath, outPath, sourceDir, stagedTargetDir string, src SkillEntry, dst SkillSourceState) string {
	return fmt.Sprintf(`Run in ShortFlow Skill Maintainer install_skill mode.
Read context JSON at: %s
Source skill: %s (from agentType=%s) at %s
Target agentType: %s (final destination after user confirms: %s)
Staged output directory (YOU MUST WRITE ALL ADAPTED FILES HERE): %s
Instructions:
1. Read %s\SKILL.md and helper scripts carefully.
2. Adapt SKILL.md frontmatter, tool names, and agent conventions cleanly for %s and write the adapted SKILL.md into %s\SKILL.md.
3. Preserve scripts/, resources/, and examples/ in %s, only adapting agent-specific references when necessary.
4. Never modify %s directly; only write inside %s and write valid install_skill JSON to %s.`,
		ctxPath, src.SkillName, src.AgentType, sourceDir,
		dst.AgentType, filepath.Join(dst.LocalDir, src.SkillName), stagedTargetDir,
		sourceDir, dst.AgentType, stagedTargetDir, stagedTargetDir,
		dst.LocalDir, stagedTargetDir, outPath)
}
