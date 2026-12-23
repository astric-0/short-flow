package assets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/drive"
	"short-flow/internal/store"
	"short-flow/internal/sync2way"
	"short-flow/internal/tasks"
	"sort"
	"strings"
	"time"
)

const (
	organizeBatchSize       = 4
	organizePerBatchTimeout = 3 * time.Minute
)

type organizerInputItem struct {
	Key         string `json:"key"`
	FileName    string `json:"fileName"`
	RelDir      string `json:"relDir"`
	Status      string `json:"status"`
	LocalPath   string `json:"localPath,omitempty"`
	Ext         string `json:"ext"`
	SizeBytes   int64  `json:"sizeBytes"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	IsDuplicate bool   `json:"isDuplicate"`
	DuplicateOf string `json:"duplicateOf,omitempty"`
}

type organizerLLMResponse struct {
	Summary   string `json:"summary"`
	Proposals []struct {
		ItemKey        string `json:"itemKey"`
		Action         string `json:"action"`
		Description    string `json:"description"`
		TargetCategory string `json:"targetCategory"`
		CreateFolder   bool   `json:"createFolder"`
		NewFileName    string `json:"newFileName"`
		Reason         string `json:"reason"`
	} `json:"proposals"`
}

// AnalyzeDraftsWithAI scans Drafts & unsorted root items, checks exact SHA-256 duplicates against organized folders,
// streams real-time per-item & tool-call progress via onProgress, chunks AI inspection into responsive batches,
// and returns an editable OrganizeDraftPlan for explicit user approval before moving any file.
func (m *Manager) AnalyzeDraftsWithAI(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	userHint string,
	ag store.AgentConfig,
	model, effort string,
	onProgress func(OrganizeProgress),
) (OrganizeDraftPlan, error) {
	m.mu.Lock()
	skills := m.skills
	runner := m.runner
	baseDir := m.baseDir
	m.mu.Unlock()

	if runner == nil {
		return OrganizeDraftPlan{}, errors.New("AI runner is not configured")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	taskID := ""
	taskCtx := ctx
	if m.tracker != nil {
		taskID, taskCtx = m.tracker.Start(ctx, tasks.KindAgent, "Inspecting Drafts (AI)", "Scanning Local & Drive folders...", "", "assets", 0, true)
	}
	runCtx, cancelRun := context.WithCancel(taskCtx)
	m.mu.Lock()
	m.cancelOrg = cancelRun
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.cancelOrg = nil
		m.mu.Unlock()
		cancelRun()
	}()

	startedAt := m.now()
	progressItems := make([]OrganizeProgressItem, 0)
	emit := func(stage, msg, curItem, curTool string, doneCount, totalCount, batchIdx, batchTot int) {
		if m.tracker != nil && taskID != "" && totalCount > 0 {
			pct := (doneCount * 100) / totalCount
			if pct > 99 && stage != "complete" {
				pct = 99
			}
			m.tracker.UpdateProgress(taskID, pct, msg)
		}
		if onProgress == nil {
			return
		}
		copied := append([]OrganizeProgressItem(nil), progressItems...)
		onProgress(OrganizeProgress{
			TaskID:      taskID,
			Stage:       stage,
			Message:     msg,
			CurrentItem: curItem,
			CurrentTool: curTool,
			DoneCount:   doneCount,
			TotalCount:  totalCount,
			BatchIndex:  batchIdx,
			BatchTotal:  batchTot,
			ElapsedSec:  int(m.now().Sub(startedAt).Seconds()),
			Items:       copied,
		})
	}

	emit("scanning", "Scanning Drafts and existing Assets categories...", "", "", 0, 0, 0, 0)

	live := m.ScanWithDrive(runCtx, cli, cfg)
	if runCtx.Err() != nil {
		m.failTask(taskID, runCtx.Err())
		emit("cancelled", "Draft inspection cancelled.", "", "", 0, 0, 0, 0)
		return OrganizeDraftPlan{}, runCtx.Err()
	}
	if !live.DriveScanned && cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" && live.ScanError != "" {
		m.failTask(taskID, errors.New(live.ScanError))
		return OrganizeDraftPlan{}, errors.New(live.ScanError)
	}

	catMap := make(map[string]string)
	for _, cat := range live.Categories {
		clean := strings.TrimSpace(cat)
		if clean != "" {
			catMap[strings.ToLower(clean)] = clean
		}
	}

	// Index SHA-256 hashes of existing organized local assets for deterministic duplicate detection.
	existingHashes := make(map[string]string)
	for _, grp := range live.Folders {
		if grp.IsDrafts || grp.IsRoot {
			continue
		}
		for _, it := range grp.Items {
			if runCtx.Err() != nil {
				m.failTask(taskID, runCtx.Err())
				emit("cancelled", "Draft inspection cancelled.", "", "", 0, 0, 0, 0)
				return OrganizeDraftPlan{}, runCtx.Err()
			}
			if !it.LocalExists || it.LocalPath == "" {
				continue
			}
			if h, err := sha256File(it.LocalPath); err == nil && h != "" {
				if _, exists := existingHashes[h]; !exists {
					relLabel := it.FileName
					if it.RelDir != "" {
						relLabel = it.RelDir + "/" + it.FileName
					}
					existingHashes[h] = relLabel
				}
			}
		}
	}

	var draftItems []AssetItem
	var warnings []string
	for _, grp := range live.Drafts {
		for _, it := range grp.Items {
			if it.IsGoogleDoc {
				warnings = append(warnings, fmt.Sprintf("%s skipped: native Google Docs must be moved in Google Drive", it.FileName))
				continue
			}
			if it.IsActiveWriter {
				warnings = append(warnings, fmt.Sprintf("%s skipped: file is locked by another app", it.FileName))
				continue
			}
			draftItems = append(draftItems, it)
		}
	}

	if len(draftItems) == 0 {
		if m.tracker != nil && taskID != "" {
			m.tracker.Complete(taskID, "Drafts & Root are empty")
		}
		emit("complete", "Drafts & Root are empty — nothing waiting to organize.", "", "", 0, 0, 0, 0)
		return OrganizeDraftPlan{
			Summary:            "Drafts & Root are empty — nothing waiting to organize.",
			ExistingCategories: append([]string(nil), live.Categories...),
			Proposals:          []OrganizeDraftProposal{},
			Warnings:           warnings,
		}, nil
	}

	if len(draftItems) > 25 {
		warnings = append(warnings, fmt.Sprintf("Showing first 25 of %d draft items in this triage batch.", len(draftItems)))
		draftItems = draftItems[:25]
	}

	progressItems = make([]OrganizeProgressItem, len(draftItems))
	itemIdxByKey := make(map[string]int, len(draftItems))
	for i, it := range draftItems {
		progressItems[i] = OrganizeProgressItem{
			ItemKey:  it.Key,
			FileName: it.FileName,
			Status:   "pending",
			Detail:   "Queued for hash & visual check",
		}
		itemIdxByKey[strings.ToLower(it.Key)] = i
	}

	metaByKey := make(map[string]OrganizeDraftProposal, len(draftItems))
	aiQueue := make([]organizerInputItem, 0, len(draftItems))
	cacheExtraDirs := make(map[string]bool)
	doneCount := 0

	// Stage 1: Deterministic local hash, duplicate lookup, dimensions & Drive-only image caching.
	for i, it := range draftItems {
		if runCtx.Err() != nil {
			m.failTask(taskID, runCtx.Err())
			emit("cancelled", "Draft inspection cancelled.", "", "", doneCount, len(draftItems), 0, 0)
			return OrganizeDraftPlan{}, runCtx.Err()
		}

		progressItems[i].Status = "checking"
		progressItems[i].Detail = "Checking hash, dimensions & duplicates..."
		emit("hashing", fmt.Sprintf("Checking %s (%d/%d)...", it.FileName, i+1, len(draftItems)), it.FileName, "sha256", doneCount, len(draftItems), 0, 0)

		inspectPath := it.LocalPath
		previewURL := ""
		if !it.LocalExists {
			inspectPath = ""
		}

		if it.PreviewKind == "image" {
			if prev, pErr := m.PreparePreview(runCtx, cli, cfg, it.Key); pErr == nil {
				previewURL = prev.URL
				if inspectPath == "" && prev.LocalPath != "" {
					inspectPath = prev.LocalPath
					cacheExtraDirs[filepath.Dir(inspectPath)] = true
				}
			}
		}

		w, h := 0, 0
		sha := ""
		isDup := false
		dupOf := ""
		if inspectPath != "" {
			w, h = readImageDimensions(inspectPath)
			if digest, err := sha256File(inspectPath); err == nil {
				sha = digest
				if existing, ok := existingHashes[digest]; ok {
					isDup = true
					dupOf = existing
				}
			}
		}

		baseMeta := OrganizeDraftProposal{
			ItemKey:     it.Key,
			FileName:    it.FileName,
			RelDir:      it.RelDir,
			Status:      string(it.Status),
			LocalPath:   inspectPath,
			PreviewURL:  previewURL,
			Width:       w,
			Height:      h,
			SizeBytes:   it.SizeBytes,
			IsDuplicate: isDup,
			DuplicateOf: dupOf,
			Action:      "move",
		}
		if isDup {
			// Handle exact duplicates immediately in Go without spending AI turns on them.
			baseMeta.Action = "skip"
			baseMeta.TargetCategory = inferCategoryHint(dupOf)
			baseMeta.CreateFolder = false
			baseMeta.NewFileName = it.FileName
			baseMeta.Description = fmt.Sprintf("Exact SHA-256 duplicate of %s", dupOf)
			baseMeta.Reason = fmt.Sprintf("Matches existing asset %s byte-for-byte", dupOf)
			metaByKey[it.Key] = baseMeta
			doneCount++
			progressItems[i].Status = "duplicate"
			progressItems[i].Detail = fmt.Sprintf("Exact duplicate of %s", dupOf)
			emit("hashing", fmt.Sprintf("Duplicate detected: %s matches %s", it.FileName, dupOf), it.FileName, "sha256", doneCount, len(draftItems), 0, 0)
			continue
		}

		metaByKey[it.Key] = baseMeta
		progressItems[i].Status = "pending"
		progressItems[i].Detail = "Ready for AI visual check"
		aiQueue = append(aiQueue, organizerInputItem{
			Key:         it.Key,
			FileName:    it.FileName,
			RelDir:      it.RelDir,
			Status:      string(it.Status),
			LocalPath:   inspectPath,
			Ext:         strings.ToLower(filepath.Ext(it.FileName)),
			SizeBytes:   it.SizeBytes,
			Width:       w,
			Height:      h,
			SHA256:      sha,
			IsDuplicate: false,
		})
	}

	// Stage 2: Chunk remaining items into small fast AI batches with live OnProgress streaming & Cancel support.
	skillPath := ""
	extraDirs := []string{}
	if skills != nil {
		skillPath, _ = skills.EffectiveSkillPath("short-flow-asset-organizer")
		extraDirs = append(extraDirs, skills.BaseDir())
		if cfg.LocalDir != "" {
			extraDirs = append(extraDirs, cfg.LocalDir)
		}
		if r := skills.AgentSkillsRoot(); r != "" {
			extraDirs = append(extraDirs, r)
		}
	}
	for d := range cacheExtraDirs {
		if d != "" {
			extraDirs = append(extraDirs, d)
		}
	}

	var summaries []string
	totalBatches := (len(aiQueue) + organizeBatchSize - 1) / organizeBatchSize
	knownCategories := append([]string(nil), live.Categories...)

	for bIdx := 0; bIdx < len(aiQueue); bIdx += organizeBatchSize {
		if runCtx.Err() != nil {
			m.failTask(taskID, runCtx.Err())
			emit("cancelled", "Draft inspection cancelled.", "", "", doneCount, len(draftItems), (bIdx/organizeBatchSize)+1, totalBatches)
			return OrganizeDraftPlan{}, runCtx.Err()
		}
		end := bIdx + organizeBatchSize
		if end > len(aiQueue) {
			end = len(aiQueue)
		}
		batch := aiQueue[bIdx:end]
		batchNum := (bIdx / organizeBatchSize) + 1

		for _, bi := range batch {
			if idx, ok := itemIdxByKey[strings.ToLower(bi.Key)]; ok {
				progressItems[idx].Status = "checking"
				progressItems[idx].Detail = fmt.Sprintf("Batch %d/%d: waiting on AI inspection...", batchNum, totalBatches)
			}
		}
		emit("analyzing", fmt.Sprintf("AI inspecting batch %d of %d (%d item(s))...", batchNum, totalBatches, len(batch)), batch[0].FileName, "ai", doneCount, len(draftItems), batchNum, totalBatches)

		turnDir := filepath.Join(baseDir, "assets-organizer", fmt.Sprintf("run-%d-b%d", m.now().UnixMilli(), batchNum))
		if err := os.MkdirAll(turnDir, 0o755); err != nil {
			m.failTask(taskID, err)
			return OrganizeDraftPlan{}, fmt.Errorf("create organizer run dir: %w", err)
		}
		inputPath := filepath.Join(turnDir, "input.json")
		outputPath := filepath.Join(turnDir, "output.json")

		envelope := map[string]any{
			"assetsLocalDir":     cfg.LocalDir,
			"existingCategories": knownCategories,
			"userHint":           strings.TrimSpace(userHint),
			"batchInfo":          fmt.Sprintf("%d of %d", batchNum, totalBatches),
			"draftItems":         batch,
			"outputPath":         outputPath,
		}
		rawIn, _ := json.MarshalIndent(envelope, "", "  ")
		if err := store.WriteAtomic(inputPath, append(rawIn, '\n')); err != nil {
			m.failTask(taskID, err)
			return OrganizeDraftPlan{}, err
		}

		prompt := fmt.Sprintf(`Run ShortFlow Draft Asset Organizer on batch %d of %d.
1. Read %q for rules and read %q for draftItems[] and existingCategories[].
2. Inspect each image at draftItems[].localPath with read_file so you describe and classify it accurately (never guess from IMG_xxxx filenames).
3. Reuse existingCategories[] whenever a suitable folder exists; set createFolder=true with a clean new category path ONLY when assets clearly need a new category.
4. Write ONLY one valid JSON object matching %q to %q.`, batchNum, totalBatches, skillPath, inputPath, skillPath, outputPath)

		batchCtx, cancelBatch := context.WithTimeout(runCtx, organizePerBatchTimeout)
		rawRes, err := runner.RunJSON(batchCtx, ai.RunRequest{
			Agent:       ag,
			Model:       model,
			Effort:      effort,
			BundleDir:   turnDir,
			SkillDir:    filepath.Dir(skillPath),
			ExtraDirs:   extraDirs,
			ContextPath: inputPath,
			OutputPath:  outputPath,
			ShortID:     fmt.Sprintf("assets-organizer-b%d", batchNum),
			Prompt:      prompt,
			OnProgress: func(ev ai.ProgressEvent) {
				matchedName := batch[0].FileName
				lowerDet := strings.ToLower(ev.Detail)
				for _, bi := range batch {
					if strings.Contains(lowerDet, strings.ToLower(bi.FileName)) {
						matchedName = bi.FileName
						if idx, ok := itemIdxByKey[strings.ToLower(bi.Key)]; ok {
							progressItems[idx].Status = "checking"
							progressItems[idx].Detail = ev.Detail
						}
						break
					}
				}
				emit("analyzing", fmt.Sprintf("Batch %d/%d · %s", batchNum, totalBatches, nonEmptyStr(ev.Detail, "Analyzing...")), matchedName, ev.ToolName, doneCount, len(draftItems), batchNum, totalBatches)
			},
		})
		cancelBatch()

		if err != nil {
			if runCtx.Err() != nil {
				m.failTask(taskID, runCtx.Err())
				emit("cancelled", "Draft inspection cancelled.", "", "", doneCount, len(draftItems), batchNum, totalBatches)
				return OrganizeDraftPlan{}, runCtx.Err()
			}
			m.failTask(taskID, err)
			emit("error", fmt.Sprintf("Batch %d/%d failed: %v", batchNum, totalBatches, err), batch[0].FileName, "", doneCount, len(draftItems), batchNum, totalBatches)
			return OrganizeDraftPlan{}, fmt.Errorf("draft batch %d/%d failed: %w", batchNum, totalBatches, err)
		}

		var parsed organizerLLMResponse
		if err := json.Unmarshal(rawRes.JSON, &parsed); err != nil {
			m.failTask(taskID, err)
			return OrganizeDraftPlan{}, fmt.Errorf("parse asset organizer JSON (batch %d): %w", batchNum, err)
		}
		if s := strings.TrimSpace(parsed.Summary); s != "" {
			summaries = append(summaries, s)
		}

		batchSeen := make(map[string]bool)
		for _, p := range parsed.Proposals {
			meta, ok := metaByKey[p.ItemKey]
			if !ok {
				for k, v := range metaByKey {
					if strings.EqualFold(k, p.ItemKey) {
						meta = v
						ok = true
						break
					}
				}
			}
			if !ok || batchSeen[meta.ItemKey] {
				continue
			}
			batchSeen[meta.ItemKey] = true

			act := strings.ToLower(strings.TrimSpace(p.Action))
			if act != "move" && act != "skip" && act != "trash_duplicate" {
				act = meta.Action
			}
			cleanCat, cErr := validateMoveTargetPath(p.TargetCategory)
			if cErr != nil {
				cleanCat = "Misc"
			}
			createFlag := true
			if canon, exists := catMap[strings.ToLower(cleanCat)]; exists {
				cleanCat = canon
				createFlag = false
			} else {
				catMap[strings.ToLower(cleanCat)] = cleanCat
				knownCategories = append(knownCategories, cleanCat)
			}

			newName := strings.TrimSpace(p.NewFileName)
			if newName == "" {
				newName = meta.FileName
			}
			if validated, vErr := sync2way.ValidateFilename(meta.FileName, newName, true); vErr == nil {
				newName = validated
			} else {
				newName = meta.FileName
			}

			meta.Action = act
			meta.Description = strings.TrimSpace(p.Description)
			meta.TargetCategory = cleanCat
			meta.CreateFolder = createFlag
			meta.NewFileName = newName
			meta.Reason = strings.TrimSpace(p.Reason)
			metaByKey[meta.ItemKey] = meta

			if idx, ok := itemIdxByKey[strings.ToLower(meta.ItemKey)]; ok && progressItems[idx].Status != "done" {
				progressItems[idx].Status = "done"
				if act == "skip" {
					progressItems[idx].Detail = "Skip (keep in Drafts)"
				} else if createFlag {
					progressItems[idx].Detail = fmt.Sprintf("+ New folder %s/%s", cleanCat, newName)
				} else {
					progressItems[idx].Detail = fmt.Sprintf("-> %s/%s", cleanCat, newName)
				}
				doneCount++
			}
		}

		for _, bi := range batch {
			if batchSeen[bi.Key] {
				continue
			}
			meta := metaByKey[bi.Key]
			if meta.TargetCategory == "" {
				meta.TargetCategory = "Misc"
				if canon, exists := catMap["misc"]; exists {
					meta.TargetCategory = canon
					meta.CreateFolder = false
				} else {
					meta.CreateFolder = true
				}
				meta.NewFileName = meta.FileName
				meta.Description = meta.FileName
				meta.Reason = "Fallback entry — verify destination before applying."
			}
			metaByKey[bi.Key] = meta
			if idx, ok := itemIdxByKey[strings.ToLower(bi.Key)]; ok && progressItems[idx].Status != "done" {
				progressItems[idx].Status = "done"
				progressItems[idx].Detail = fmt.Sprintf("-> %s/%s", meta.TargetCategory, meta.NewFileName)
				doneCount++
			}
		}

		emit("analyzing", fmt.Sprintf("Completed batch %d/%d (%d/%d checked)", batchNum, totalBatches, doneCount, len(draftItems)), "", "", doneCount, len(draftItems), batchNum, totalBatches)
	}

	proposals := make([]OrganizeDraftProposal, 0, len(draftItems))
	for _, it := range draftItems {
		proposals = append(proposals, metaByKey[it.Key])
	}
	sort.Slice(proposals, func(i, j int) bool {
		return strings.ToLower(proposals[i].FileName) < strings.ToLower(proposals[j].FileName)
	})

	finalSummary := strings.Join(summaries, " ")
	if finalSummary == "" {
		finalSummary = fmt.Sprintf("Reviewed %d draft item(s) — verify categories & renames below before applying.", len(proposals))
	}

	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Inspected %d draft(s) — awaiting approval", len(proposals)))
	}
	emit("complete", finalSummary, "", "", len(draftItems), len(draftItems), totalBatches, totalBatches)

	return OrganizeDraftPlan{
		Summary:            finalSummary,
		ExistingCategories: append([]string(nil), live.Categories...),
		Proposals:          proposals,
		Warnings:           warnings,
	}, nil
}

// ApplyOrganizePlan executes approved Draft organization actions: creates missing category folders
// locally & on Google Drive, renames + moves files atomically across both sides, and optionally trashes duplicates recoverably.
func (m *Manager) ApplyOrganizePlan(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	items []OrganizeApplyItem,
	syncAfterMove bool,
	onState func(ScanState),
) (OrganizeApplyResult, error) {
	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned && cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" && live.ScanError != "" {
		return OrganizeApplyResult{State: live}, errors.New(live.ScanError)
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindUpload, fmt.Sprintf("Organizing drafts (%d item(s))", len(items)))
	defer func() {
		if m.tracker != nil && taskID != "" {
			m.tracker.Complete(taskID, "Finished organizing drafts")
		}
	}()

	existingCatSet := make(map[string]string)
	for _, cat := range live.Categories {
		if strings.TrimSpace(cat) != "" {
			existingCatSet[strings.ToLower(cat)] = cat
		}
	}

	var trashKeys []string
	var skipped int
	var moved int
	var warnings []string
	createdSet := make(map[string]string)
	driveFolders := map[string]string{"": cfg.DriveFolderID}
	destChildrenCache := make(map[string][]drive.Item)

	for idx, reqItem := range items {
		if taskCtx.Err() != nil {
			m.failTask(taskID, taskCtx.Err())
			return OrganizeApplyResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, taskCtx.Err()
		}
		act := strings.ToLower(strings.TrimSpace(reqItem.Action))
		if act == "" || act == "skip" {
			skipped++
			continue
		}
		if act == "trash_duplicate" {
			trashKeys = append(trashKeys, reqItem.ItemKey)
			continue
		}
		if act != "move" {
			skipped++
			continue
		}

		cleanTarget, err := validateMoveTargetPath(reqItem.TargetCategory)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s skipped: %v", reqItem.ItemKey, err))
			continue
		}
		if canon, ok := existingCatSet[strings.ToLower(cleanTarget)]; ok {
			cleanTarget = canon
		}

		_, it, ok := findAssetInState(live, reqItem.ItemKey)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("%s skipped: no longer exists", reqItem.ItemKey))
			continue
		}
		if m.tracker != nil && taskID != "" && len(items) > 0 {
			pct := ((idx + 1) * 100) / len(items)
			m.tracker.UpdateProgress(taskID, pct, fmt.Sprintf("Moving %s -> %s", it.FileName, cleanTarget))
		}
		if it.IsGoogleDoc {
			warnings = append(warnings, fmt.Sprintf("%s skipped: Google Docs must be moved in Google Drive", it.FileName))
			continue
		}
		if it.IsActiveWriter {
			warnings = append(warnings, fmt.Sprintf("%s skipped: locked by another app", it.FileName))
			continue
		}

		needDrive := syncAfterMove || it.DriveExists
		if needDrive && (cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "") {
			return OrganizeApplyResult{State: live, Warnings: warnings}, errors.New("connect and map a Google Drive Assets folder first")
		}

		destName := it.FileName
		if strings.TrimSpace(reqItem.NewFileName) != "" {
			if validName, vErr := sync2way.ValidateFilename(it.FileName, reqItem.NewFileName, true); vErr == nil {
				destName = validName
			} else {
				warnings = append(warnings, fmt.Sprintf("%s rename note: %v (kept original name)", it.FileName, vErr))
			}
		}

		if _, exists := existingCatSet[strings.ToLower(cleanTarget)]; !exists {
			createdSet[strings.ToLower(cleanTarget)] = cleanTarget
			existingCatSet[strings.ToLower(cleanTarget)] = cleanTarget
		}

		destLocalDir := ""
		if strings.TrimSpace(cfg.LocalDir) != "" {
			destLocalDir = filepath.Join(filepath.Clean(cfg.LocalDir), filepath.FromSlash(cleanTarget))
			if err := os.MkdirAll(destLocalDir, 0o755); err != nil {
				return OrganizeApplyResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, fmt.Errorf("create folder %s: %w", destLocalDir, err)
			}
		}

		destDriveFolderID := ""
		var destDriveChildren []drive.Item
		if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
			var fErr error
			destDriveFolderID, fErr = ensureDriveFolderPath(ctx, cli, cfg.DriveFolderID, cleanTarget, driveFolders)
			if fErr != nil {
				return OrganizeApplyResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, fErr
			}
			cached, hasCached := destChildrenCache[strings.ToLower(cleanTarget)]
			if !hasCached {
				var cErr error
				cached, cErr = cli.ListChildren(ctx, destDriveFolderID)
				if cErr != nil {
					return OrganizeApplyResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, cErr
				}
			}
			destDriveChildren = cached
		}

		hasCollision := false
		if destLocalDir != "" {
			if _, sErr := os.Stat(filepath.Join(destLocalDir, destName)); sErr == nil {
				hasCollision = true
			}
		}
		if !hasCollision {
			for _, c := range destDriveChildren {
				if c.MimeType != drive.FolderMimeType && strings.EqualFold(c.Name, destName) {
					hasCollision = true
					break
				}
			}
		}
		if hasCollision {
			destName = sync2way.NextAvailableNameBoth(destLocalDir, destDriveChildren, destName)
		}

		oldLocal := it.LocalPath
		newLocal := ""
		movedLocal := false
		if it.LocalExists && destLocalDir != "" {
			newLocal = filepath.Join(destLocalDir, destName)
			if err := os.Rename(oldLocal, newLocal); err != nil {
				return OrganizeApplyResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, fmt.Errorf("move local %s: %w", it.FileName, err)
			}
			movedLocal = true
		}

		movedDriveID := it.DriveFileID
		if it.DriveExists && cli != nil && it.DriveFileID != "" {
			updated, dErr := cli.MoveFile(ctx, it.DriveFileID, it.DriveFolderID, destDriveFolderID, destName)
			if dErr != nil {
				if movedLocal {
					_ = os.Rename(newLocal, oldLocal)
				}
				return OrganizeApplyResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, fmt.Errorf("Drive move %s failed (local rolled back): %w", it.FileName, dErr)
			}
			movedDriveID = updated.ID
			destDriveChildren = appendOrReplaceRemoteChild(destDriveChildren, updated)
		}
		if cli != nil {
			destChildrenCache[strings.ToLower(cleanTarget)] = destDriveChildren
		}

		normDest := strings.ToLower(cleanTarget)
		newKey := normalizeAssetKey(normDest, destName)
		m.mu.Lock()
		if ent, ok := m.ledger.Entries[it.Key]; ok {
			delete(m.ledger.Entries, it.Key)
			ent.Key = newKey
			ent.RelDir = cleanTarget
			ent.FileName = destName
			if destDriveFolderID != "" {
				ent.DriveFolderID = destDriveFolderID
			}
			if movedDriveID != "" {
				ent.DriveFileID = movedDriveID
			}
			m.ledger.Entries[newKey] = ent
			_ = m.saveLedgerLocked()
		}
		m.mu.Unlock()

		if syncAfterMove && cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
			movedItem := it
			movedItem.Key = newKey
			movedItem.RelDir = cleanTarget
			movedItem.FileName = destName
			if newLocal != "" {
				movedItem.LocalPath = newLocal
			}
			movedItem.DriveFolderID = destDriveFolderID
			movedItem.DriveFileID = movedDriveID

			destPin := PinNone
			if grp, ok := findFolderInState(live, cleanTarget); ok {
				destPin = grp.EffectivePin
			}
			if movedItem.LocalExists && !movedItem.DriveExists && destPin != PinLocalOnly {
				remoteMap := map[string][]drive.Item{cleanTarget: destDriveChildren}
				_, _, _ = m.uploadOneAsset(ctx, cli, cfg, movedItem, destPin, ConflictKeepBoth, driveFolders, remoteMap, nil)
				destChildrenCache[strings.ToLower(cleanTarget)] = remoteMap[cleanTarget]
			} else if movedItem.DriveExists && !movedItem.LocalExists && destLocalDir != "" && destPin != PinDriveOnly {
				_ = m.downloadOneAsset(ctx, cli, cfg, movedItem)
			}
		}

		moved++
	}

	trashedCount := 0
	if len(trashKeys) > 0 {
		trRes, trErr := m.TrashItems(ctx, cli, cfg, trashKeys, TrashBoth, onState)
		warnings = append(warnings, trRes.Warnings...)
		if trErr != nil {
			warnings = append(warnings, fmt.Sprintf("Duplicate trash warning: %v", trErr))
		} else {
			trashedCount = len(trashKeys)
		}
	}

	createdList := make([]string, 0, len(createdSet))
	for _, c := range createdSet {
		createdList = append(createdList, c)
	}
	sort.Slice(createdList, func(i, j int) bool {
		return strings.ToLower(createdList[i]) < strings.ToLower(createdList[j])
	})

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(finalState)
	}

	msg := fmt.Sprintf("Organized %d draft(s)", moved)
	if len(createdList) > 0 {
		msg += fmt.Sprintf(" · created %d new folder(s)", len(createdList))
	}
	if trashedCount > 0 {
		msg += fmt.Sprintf(" · trashed %d duplicate(s)", trashedCount)
	}
	if skipped > 0 {
		msg += fmt.Sprintf(" · skipped %d", skipped)
	}

	return OrganizeApplyResult{
		State:          finalState,
		MovedCount:     moved,
		TrashedCount:   trashedCount,
		SkippedCount:   skipped,
		CreatedFolders: createdList,
		Message:        msg + ".",
		Warnings:       warnings,
	}, nil
}

func inferCategoryHint(relLabel string) string {
	idx := strings.LastIndex(relLabel, "/")
	if idx <= 0 {
		return "Misc"
	}
	return relLabel[:idx]
}

func nonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func readImageDimensions(path string) (int, int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
