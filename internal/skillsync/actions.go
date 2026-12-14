package skillsync

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"short-flow/internal/sync2way"
	"short-flow/internal/tasks"
	"sort"
	"strings"
	"time"
)

// PushSkills uploads selected (or all eligible) skill files and mapped custom dependencies to Google Drive.
func (m *Manager) PushSkills(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	skillKeys []string,
	resolutions map[string]ConflictResolution,
	onEmit func(ScanState),
) (ActionResult, error) {
	if cli == nil {
		return ActionResult{}, errors.New("Google Drive is not connected")
	}
	if strings.TrimSpace(cfg.DriveFolderID) == "" {
		return ActionResult{}, errors.New("Skills backup Drive folder is not configured")
	}

	state := m.Scan(ctx, cli, cfg)
	selectedSet := normalizeKeySet(skillKeys)

	var uploadFiles []SkillFileItem
	var skillByKey = map[string]SkillEntry{}
	var depSet = map[string]bool{}
	var conflicts []ConflictItem

	for _, sk := range state.Skills {
		skillByKey[sk.Key] = sk
		if len(selectedSet) > 0 && !selectedSet[sk.Key] {
			continue
		}
		if sk.Pin == PinLocalOnly {
			if len(selectedSet) == 1 && len(state.Skills) > 0 {
				return ActionResult{State: state}, fmt.Errorf("skill %q is pinned Local Only — switch to 2-Way Sync first", sk.SkillName)
			}
			continue
		}
		if len(selectedSet) == 0 && sk.Pin == PinDriveOnly {
			continue
		}
		for _, f := range sk.Files {
			if !f.LocalExists {
				continue
			}
			switch f.Status {
			case StatusLocalOnly, StatusModified:
				uploadFiles = append(uploadFiles, f)
			case StatusConflict:
				mode := ConflictAsk
				if resolutions != nil {
					mode = resolutions[f.Key]
				}
				switch mode {
				case ConflictReplace, ConflictKeepBoth:
					uploadFiles = append(uploadFiles, f)
				case ConflictSkip:
					continue
				default:
					conflicts = append(conflicts, ConflictItem{
						Key:            f.Key,
						SkillKey:       sk.Key,
						RelPath:        f.RelPath,
						FileName:       f.FileName,
						LocalSizeBytes: f.LocalSizeBytes,
						DriveSizeBytes: f.DriveSizeBytes,
						DriveFileID:    f.DriveFileID,
						Reason:         "Modified or already exists on both Local and Drive with different content.",
					})
				}
			}
		}
		for _, depID := range sk.CustomDepIDs {
			depSet[depID] = true
		}
	}

	if len(conflicts) > 0 {
		return ActionResult{
			State:         state,
			NeedsConfirm:  true,
			ConfirmReason: "Resolve conflicting skill files before pushing to Google Drive.",
			Conflicts:     conflicts,
		}, nil
	}

	// Collect custom deps linked to pushed skills (or all local/modified deps when pushing all).
	var pushDeps []CustomDependency
	for _, cd := range state.CustomDeps {
		if len(selectedSet) > 0 && !depSet[cd.ID] {
			continue
		}
		if cd.LocalExists && (cd.Status == StatusLocalOnly || cd.Status == StatusModified || cd.Status == StatusConflict) {
			pushDeps = append(pushDeps, cd)
		}
	}

	if len(uploadFiles) == 0 && len(pushDeps) == 0 {
		if cfg.AutoManifest {
			_ = m.syncDriveCatalog(ctx, cli, cfg, state)
		}
		return ActionResult{State: state, Message: "All selected skills are already up to date on Drive."}, nil
	}

	var taskID string
	var taskCtx context.Context
	if m.tracker != nil {
		taskID, taskCtx = m.tracker.Start(ctx, tasks.KindSync, "Push skills to Drive", fmt.Sprintf("%d file(s)", len(uploadFiles)), "", "skills", 0, true)
	} else {
		taskCtx = ctx
	}
	failTask := func(err error) error {
		if m.tracker != nil && taskID != "" {
			if errors.Is(err, context.Canceled) {
				m.tracker.Cancel(taskID)
			} else {
				m.tracker.Fail(taskID, err)
			}
		}
		return err
	}

	sourceFolders := map[string]string{}
	for _, ss := range state.Sources {
		if ss.DriveFolderID != "" {
			sourceFolders[ss.ID] = ss.DriveFolderID
		}
	}
	skillFolders := map[string]string{}
	for _, sk := range state.Skills {
		if sk.DriveFolderID != "" {
			skillFolders[sk.Key] = sk.DriveFolderID
		}
	}

	totalSteps := len(uploadFiles) + len(pushDeps)
	doneSteps := 0

	saveCheckpoint := func() {
		m.mu.Lock()
		m.ledger.LastSyncedAt = m.now().UTC().Format(time.RFC3339)
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
	}

	for _, f := range uploadFiles {
		if taskCtx.Err() != nil {
			if doneSteps > 0 {
				saveCheckpoint()
			}
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, failTask(taskCtx.Err())
		}
		sk := skillByKey[f.SkillKey]
		srcFolderID, ok := sourceFolders[sk.SourceID]
		if !ok {
			folderItem, err := cli.EnsureFolder(taskCtx, cfg.DriveFolderID, sk.SourceID)
			if err != nil {
				return ActionResult{State: m.Scan(ctx, cli, cfg)}, failTask(err)
			}
			srcFolderID = folderItem.ID
			sourceFolders[sk.SourceID] = srcFolderID
		}

		var skillBaseFolderID string
		if strings.EqualFold(sk.AgentType, "brand") {
			skillBaseFolderID = srcFolderID
		} else {
			if cached, ok := skillFolders[sk.Key]; ok {
				skillBaseFolderID = cached
			} else {
				folderItem, err := cli.EnsureFolder(taskCtx, srcFolderID, sk.SkillName)
				if err != nil {
					return ActionResult{State: m.Scan(ctx, cli, cfg)}, failTask(err)
				}
				skillBaseFolderID = folderItem.ID
				skillFolders[sk.Key] = skillBaseFolderID
			}
		}

		subRelDir := filepath.ToSlash(filepath.Dir(f.RelPath))
		if subRelDir == "." {
			subRelDir = ""
		}
		targetFolderID, err := sync2way.EnsureNestedDriveFolder(taskCtx, cli, skillBaseFolderID, subRelDir)
		if err != nil {
			if doneSteps > 0 {
				saveCheckpoint()
			}
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, failTask(err)
		}

		mode := ConflictReplace
		if resolutions != nil && resolutions[f.Key] != "" {
			mode = resolutions[f.Key]
		}
		uploadName := f.FileName
		if f.Status == StatusConflict && mode == ConflictKeepBoth {
			kids, _ := cli.ListChildren(taskCtx, targetFolderID)
			localParent := filepath.Dir(f.LocalPath)
			uploadName = sync2way.NextAvailableNameBoth(localParent, kids, f.FileName)
		}

		if m.tracker != nil && taskID != "" {
			pct := (doneSteps * 100) / maxInt(1, totalSteps)
			m.tracker.UpdateProgress(taskID, pct, fmt.Sprintf("Uploading %s/%s...", sk.SkillName, f.RelPath))
		}

		replaceExisting := f.DriveExists && ((f.Status == StatusConflict && mode == ConflictReplace) || f.Status == StatusModified)
		uploaded, err := sync2way.UploadOrReplaceLocalFile(taskCtx, cli, targetFolderID, uploadName, f.MimeType, f.LocalPath, f.DriveFileID, replaceExisting, nil)
		if err != nil {
			if doneSteps > 0 {
				saveCheckpoint()
			}
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, failTask(err)
		}

		st, _ := os.Stat(f.LocalPath)
		var lMod, lSize int64
		if st != nil {
			lMod = st.ModTime().Unix()
			lSize = st.Size()
		}
		dMod := parseDriveUnix(uploaded.ModifiedTime, lMod)

		m.mu.Lock()
		m.ledger.Entries[f.Key] = LedgerEntry{
			Key:            f.Key,
			DriveFolderID:  targetFolderID,
			DriveFileID:    uploaded.ID,
			LocalSizeBytes: lSize,
			DriveSizeBytes: uploaded.SizeBytes,
			LocalModUnix:   lMod,
			DriveModUnix:   dMod,
			SyncedAt:       m.now().UTC().Format(time.RFC3339),
		}
		m.mu.Unlock()
		doneSteps++
		if len(uploadFiles) > 0 && doneSteps == len(uploadFiles) {
			saveCheckpoint()
		}
	}

	for i, cd := range pushDeps {
		if taskCtx.Err() != nil {
			if doneSteps > 0 {
				saveCheckpoint()
			}
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, failTask(taskCtx.Err())
		}
		if m.tracker != nil && taskID != "" {
			pct := (doneSteps * 100) / maxInt(1, totalSteps)
			m.tracker.UpdateProgress(taskID, pct, fmt.Sprintf("Backing up custom dep %s (%d/%d)...", cd.Name, i+1, len(pushDeps)))
		}
		if err := m.pushCustomDepFiles(taskCtx, cli, cfg, cd); err != nil {
			saveCheckpoint()
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, failTask(err)
		}
		saveCheckpoint()
		doneSteps++
	}

	saveCheckpoint()

	updated := m.Scan(ctx, cli, cfg)
	if cfg.AutoManifest {
		_ = m.syncDriveCatalog(ctx, cli, cfg, updated)
	}
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Pushed %d skill file(s)", len(uploadFiles)))
	}
	if onEmit != nil {
		onEmit(updated)
	}
	return ActionResult{
		State:   updated,
		Message: fmt.Sprintf("Pushed %d file(s) and %d custom dependency bundle(s).", len(uploadFiles), len(pushDeps)),
	}, nil
}

// PullSkills downloads Drive-only or modified skill files cleanly to mapped local agent directories.
func (m *Manager) PullSkills(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	confirmOverwrite bool,
	skillKeys []string,
	onEmit func(ScanState),
) (ActionResult, error) {
	if cli == nil {
		return ActionResult{}, errors.New("Google Drive is not connected")
	}
	state := m.Scan(ctx, cli, cfg)
	selectedSet := normalizeKeySet(skillKeys)

	var pullFiles []SkillFileItem
	skillByKey := map[string]SkillEntry{}
	overwriteCount := 0

	for _, sk := range state.Skills {
		skillByKey[sk.Key] = sk
		if len(selectedSet) > 0 && !selectedSet[sk.Key] {
			continue
		}
		if len(selectedSet) == 0 && (sk.Pin == PinDriveOnly || sk.Pin == PinLocalOnly) {
			continue
		}
		if strings.TrimSpace(sk.LocalDir) == "" {
			continue
		}
		for _, f := range sk.Files {
			if !f.DriveExists || f.Status == StatusGoogleDoc {
				continue
			}
			if f.Status == StatusDriveOnly || f.Status == StatusModified || f.Status == StatusConflict {
				if f.LocalExists {
					overwriteCount++
				}
				pullFiles = append(pullFiles, f)
			}
		}
	}

	if overwriteCount > 0 && !confirmOverwrite {
		return ActionResult{
			State:         state,
			NeedsConfirm:  true,
			ConfirmReason: fmt.Sprintf("Pulling from Drive will move %d local file(s) to Recycle Bin before replacing with Drive copies.", overwriteCount),
		}, nil
	}

	if len(pullFiles) == 0 {
		return ActionResult{State: state, Message: "All selected skills are already up to date locally."}, nil
	}

	var taskID string
	var taskCtx context.Context
	if m.tracker != nil {
		taskID, taskCtx = m.tracker.Start(ctx, tasks.KindSync, "Pull skills from Drive", fmt.Sprintf("%d file(s)", len(pullFiles)), "", "skills", 0, true)
	} else {
		taskCtx = ctx
	}

	for i, f := range pullFiles {
		if taskCtx.Err() != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Cancel(taskID)
			}
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, taskCtx.Err()
		}
		sk := skillByKey[f.SkillKey]
		targetPath := f.LocalPath
		if targetPath == "" {
			targetPath = filepath.Join(sk.LocalDir, filepath.FromSlash(f.RelPath))
		}
		targetDir := filepath.Dir(targetPath)
		fileName := filepath.Base(targetPath)

		if m.tracker != nil && taskID != "" {
			pct := (i * 100) / maxInt(1, len(pullFiles))
			m.tracker.UpdateProgress(taskID, pct, fmt.Sprintf("Downloading %s/%s...", sk.SkillName, f.RelPath))
		}

		written, err := sync2way.DownloadToDirAtomic(
			taskCtx, cli, f.DriveFileID, targetDir, fileName, f.DriveSizeBytes, f.ModifiedUnix, m.trashLocal,
			func() error {
				if _, stErr := os.Stat(targetPath); stErr == nil {
					if tErr := m.trashLocal(targetPath); tErr != nil {
						return fmt.Errorf("move previous %s to Recycle Bin: %w", targetPath, tErr)
					}
				}
				return nil
			},
		)
		if err != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Fail(taskID, err)
			}
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, err
		}

		st, _ := os.Stat(targetPath)
		var lMod int64 = f.ModifiedUnix
		if st != nil {
			lMod = st.ModTime().Unix()
		}
		m.mu.Lock()
		m.ledger.Entries[f.Key] = LedgerEntry{
			Key:            f.Key,
			DriveFolderID:  f.DriveFolderID,
			DriveFileID:    f.DriveFileID,
			LocalSizeBytes: written,
			DriveSizeBytes: f.DriveSizeBytes,
			LocalModUnix:   lMod,
			DriveModUnix:   f.ModifiedUnix,
			SyncedAt:       m.now().UTC().Format(time.RFC3339),
		}
		m.mu.Unlock()
	}

	m.mu.Lock()
	m.ledger.LastSyncedAt = m.now().UTC().Format(time.RFC3339)
	_ = m.saveLedgerLocked()
	m.mu.Unlock()

	updated := m.Scan(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Pulled %d skill file(s)", len(pullFiles)))
	}
	if onEmit != nil {
		onEmit(updated)
	}
	return ActionResult{
		State:   updated,
		Message: fmt.Sprintf("Pulled %d skill file(s) from Drive.", len(pullFiles)),
	}, nil
}

// SetSkillPin sets a skill's sync pin ("2way", "drive_only", "local_only"), optionally cleaning up synced counterpart files.
func (m *Manager) SetSkillPin(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	skillKey string,
	pin FolderPin,
	confirmCleanup bool,
	onEmit func(ScanState),
) (ActionResult, error) {
	if pin != PinNone && pin != PinTwoWay && pin != PinDriveOnly && pin != PinLocalOnly {
		return ActionResult{}, fmt.Errorf("invalid pin mode %q", pin)
	}
	normKey := strings.ToLower(strings.TrimSpace(skillKey))
	if pin == "" {
		pin = PinTwoWay
	}

	m.mu.Lock()
	hasCached := m.hasLastScan && (m.lastScan.DriveScanned || cli == nil)
	cached := m.lastScan
	m.mu.Unlock()

	var state ScanState
	if hasCached {
		state = cached
	} else {
		state = m.Scan(ctx, cli, cfg)
	}
	var target *SkillEntry
	for i := range state.Skills {
		if state.Skills[i].Key == normKey {
			cp := state.Skills[i]
			target = &cp
			break
		}
	}

	if target != nil && pin == PinDriveOnly && target.FreeableLocalCount > 0 && !confirmCleanup {
		return ActionResult{
			State:         state,
			NeedsConfirm:  true,
			ConfirmReason: fmt.Sprintf("Marking %q as Drive Only will move %d verified-synced local file(s) to Recycle Bin (Drive copies remain intact).", target.SkillName, target.FreeableLocalCount),
		}, nil
	}
	if target != nil && pin == PinLocalOnly && target.FreeableDriveCount > 0 && !confirmCleanup {
		return ActionResult{
			State:         state,
			NeedsConfirm:  true,
			ConfirmReason: fmt.Sprintf("Marking %q as Local Only will move %d verified-synced Drive file(s) to Drive Trash (local files stay untouched).", target.SkillName, target.FreeableDriveCount),
		}, nil
	}
	// If we're about to trash files and only used a cached scan, verify with a fresh scan before trashing.
	if hasCached && target != nil && ((pin == PinDriveOnly && target.FreeableLocalCount > 0) || (pin == PinLocalOnly && target.FreeableDriveCount > 0)) {
		state = m.Scan(ctx, cli, cfg)
		target = nil
		for i := range state.Skills {
			if state.Skills[i].Key == normKey {
				cp := state.Skills[i]
				target = &cp
				break
			}
		}
	}

	m.mu.Lock()
	m.setSkillPinLocked(cfg.DriveFolderID, normKey, pin)
	_ = m.saveLedgerLocked()
	m.mu.Unlock()

	var cleanedLedgerKeys []string
	if target != nil && pin == PinDriveOnly && target.FreeableLocalCount > 0 {
		for _, f := range target.Files {
			if f.Status == StatusSynced && f.LocalExists && f.DriveExists {
				if err := m.trashLocal(f.LocalPath); err == nil {
					cleanedLedgerKeys = append(cleanedLedgerKeys, f.Key)
				}
			}
		}
	} else if target != nil && pin == PinLocalOnly && target.FreeableDriveCount > 0 && cli != nil {
		for _, f := range target.Files {
			if f.Status == StatusSynced && f.LocalExists && f.DriveExists && f.DriveFileID != "" {
				if err := cli.TrashFile(ctx, f.DriveFileID); err == nil {
					cleanedLedgerKeys = append(cleanedLedgerKeys, f.Key)
				}
			}
		}
	}
	if len(cleanedLedgerKeys) > 0 {
		m.mu.Lock()
		for _, k := range cleanedLedgerKeys {
			delete(m.ledger.Entries, k)
		}
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
	}

	updated := m.Scan(ctx, cli, cfg)
	if onEmit != nil {
		onEmit(updated)
	}
	return ActionResult{State: updated, Message: fmt.Sprintf("Updated mode to %s.", pin)}, nil
}

// TrashSkillFiles recoverably trashes selected skill files from Local Recycle Bin, Drive Trash, or both.
func (m *Manager) TrashSkillFiles(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	fileKeys []string,
	target TrashTarget,
	onEmit func(ScanState),
) (ActionResult, error) {
	keySet := normalizeKeySet(fileKeys)
	if len(keySet) == 0 {
		return ActionResult{}, errors.New("no skill files selected")
	}
	if (target == TrashDrive || target == TrashBoth) && cli == nil {
		return ActionResult{}, errors.New("Google Drive connection required to trash remote files")
	}
	state := m.Scan(ctx, cli, cfg)
	trashed := 0
	var cleanedLedgerKeys []string
	for _, sk := range state.Skills {
		for _, f := range sk.Files {
			if !keySet[f.Key] {
				continue
			}
			trashedLocal := false
			trashedDrive := false
			if (target == TrashLocal || target == TrashBoth) && f.LocalExists && f.LocalPath != "" {
				if err := m.trashLocal(f.LocalPath); err == nil {
					trashed++
					trashedLocal = true
				}
			}
			if (target == TrashDrive || target == TrashBoth) && f.DriveExists && f.DriveFileID != "" && cli != nil {
				if err := cli.TrashFile(ctx, f.DriveFileID); err == nil {
					trashed++
					trashedDrive = true
				}
			}
			if trashedDrive || (trashedLocal && !f.DriveExists) {
				cleanedLedgerKeys = append(cleanedLedgerKeys, f.Key)
			}
		}
	}
	if len(cleanedLedgerKeys) > 0 {
		m.mu.Lock()
		for _, k := range cleanedLedgerKeys {
			delete(m.ledger.Entries, k)
		}
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
	}
	updated := m.Scan(ctx, cli, cfg)
	if onEmit != nil {
		onEmit(updated)
	}
	return ActionResult{State: updated, Message: fmt.Sprintf("Moved %d item(s) to Trash.", trashed)}, nil
}

func (m *Manager) findSkillFast(ctx context.Context, cli drive.Client, cfg Config, skillKey string) *SkillEntry {
	normSkill := strings.ToLower(strings.TrimSpace(skillKey))
	findIn := func(st ScanState) *SkillEntry {
		for i := range st.Skills {
			if st.Skills[i].Key == normSkill {
				cp := st.Skills[i]
				return &cp
			}
		}
		return nil
	}

	m.mu.Lock()
	hasCached := m.hasLastScan
	cached := m.lastScan
	m.mu.Unlock()

	if hasCached {
		if found := findIn(cached); found != nil {
			return found
		}
	}
	if found := findIn(m.Scan(ctx, nil, cfg)); found != nil {
		return found
	}
	if cli != nil {
		return findIn(m.Scan(ctx, cli, cfg))
	}
	return nil
}

// PreparePreview loads SKILL.md (or a chosen file inside a skill) plus dependency metadata for inline reading.
func (m *Manager) PreparePreview(ctx context.Context, cli drive.Client, cfg Config, skillKey, relFilePath string) (PreviewData, error) {
	found := m.findSkillFast(ctx, cli, cfg, skillKey)
	if found == nil {
		return PreviewData{}, fmt.Errorf("skill %q not found", skillKey)
	}

	var chosen *SkillFileItem
	wantRel := strings.TrimSpace(strings.ReplaceAll(relFilePath, `\`, `/`))
	for i := range found.Files {
		if wantRel != "" && strings.EqualFold(found.Files[i].RelPath, wantRel) {
			chosen = &found.Files[i]
			break
		}
		if wantRel == "" && strings.EqualFold(found.Files[i].RelPath, "SKILL.md") {
			chosen = &found.Files[i]
			break
		}
	}
	if chosen == nil && len(found.Files) > 0 {
		chosen = &found.Files[0]
	}

	out := PreviewData{
		SkillKey:    found.Key,
		SkillName:   found.SkillName,
		SourceLabel: found.SourceLabel,
		AgentType:   found.AgentType,
		Description: found.Description,
		Summary:     found.Summary,
		CLIDeps:     found.CLIDeps,
		CustomDeps:  found.CustomDeps,
		Warnings:    found.Warnings,
	}
	if chosen == nil {
		return out, nil
	}
	out.FileKey = chosen.Key
	out.FileName = chosen.RelPath
	out.PreviewKind = chosen.PreviewKind
	out.LocalPath = chosen.LocalPath
	out.DriveURL = chosen.DriveURL
	out.SizeBytes = chosen.SizeBytes

	if chosen.PreviewKind == "text" {
		if chosen.LocalExists && chosen.LocalPath != "" {
			if txt, err := sync2way.ReadLocalTextPreview(chosen.LocalPath, 256*1024); err == nil {
				out.Text = txt
			}
		} else if chosen.DriveExists && chosen.DriveFileID != "" && cli != nil {
			if raw, err := cli.ReadFile(ctx, chosen.DriveFileID); err == nil {
				if len(raw) > 256*1024 {
					raw = raw[:256*1024]
				}
				out.Text = string(raw)
			}
		}
	}
	return out, nil
}

// ExportSkillPack packages a skill (from local or Drive), its manifest entry, and any mapped custom dependencies
// into a portable <skillName>-skill-pack.zip inside destDir without altering any agent folder.
func (m *Manager) ExportSkillPack(ctx context.Context, cli drive.Client, cfg Config, skillKey, destDir string) (ExportResult, error) {
	if strings.TrimSpace(destDir) == "" {
		return ExportResult{}, errors.New("destination folder cannot be empty")
	}
	found := m.findSkillFast(ctx, cli, cfg, skillKey)
	if found == nil {
		return ExportResult{}, fmt.Errorf("skill %q not found", skillKey)
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return ExportResult{}, err
	}

	zipName := SanitizeSlug(found.SkillName) + "-skill-pack.zip"
	outPath, _ := sync2way.NextAvailablePath(destDir, zipName)
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return ExportResult{}, fmt.Errorf("create export archive: %w", err)
	}
	zw := zip.NewWriter(f)
	fileCount := 0

	addZipBytes := func(rel string, data []byte) error {
		w, wErr := zw.Create(filepath.ToSlash(rel))
		if wErr != nil {
			return wErr
		}
		_, wErr = w.Write(data)
		if wErr == nil {
			fileCount++
		}
		return wErr
	}

	for _, item := range found.Files {
		var content []byte
		var rErr error
		if item.LocalExists && item.LocalPath != "" {
			content, rErr = os.ReadFile(item.LocalPath)
		} else if item.DriveExists && item.DriveFileID != "" && cli != nil {
			content, rErr = cli.ReadFile(ctx, item.DriveFileID)
		} else {
			continue
		}
		if rErr != nil {
			_ = zw.Close()
			_ = f.Close()
			return ExportResult{}, fmt.Errorf("read %s: %w", item.RelPath, rErr)
		}
		if err := addZipBytes(filepath.Join(found.SkillName, filepath.FromSlash(item.RelPath)), content); err != nil {
			_ = zw.Close()
			_ = f.Close()
			return ExportResult{}, err
		}
	}

	// Include mapped custom dependencies under _custom-deps/<id>/...
	for _, cd := range found.CustomDeps {
		if err := m.addCustomDepToZip(ctx, cli, cfg, cd, func(rel string, data []byte) error {
			return addZipBytes(filepath.Join(customDepsDirName, cd.ID, rel), data)
		}); err != nil {
			_ = zw.Close()
			_ = f.Close()
			return ExportResult{}, err
		}
	}

	packManifest := map[string]any{
		"exportedAt": m.now().UTC().Format(time.RFC3339),
		"skill":      found.SkillName,
		"sourceId":   found.SourceID,
		"agentType":  found.AgentType,
		"cliDeps":    found.CLIDeps,
		"customDeps": found.CustomDeps,
		"warnings":   found.Warnings,
	}
	if rawM, mErr := json.MarshalIndent(packManifest, "", "  "); mErr == nil {
		_ = addZipBytes("skill-pack-manifest.json", append(rawM, '\n'))
	}

	if err := zw.Close(); err != nil {
		_ = f.Close()
		return ExportResult{}, err
	}
	if err := f.Close(); err != nil {
		return ExportResult{}, err
	}
	st, _ := os.Stat(outPath)
	var size int64
	if st != nil {
		size = st.Size()
	}
	return ExportResult{
		SkillKey:   found.Key,
		OutputPath: outPath,
		FileCount:  fileCount,
		SizeBytes:  size,
	}, nil
}

// LinkCustomDep registers or updates a manual custom dependency linked to a skill.
func (m *Manager) LinkCustomDep(skillKey string, dep CustomDepRecord) (manifestDoc, error) {
	normSkill := strings.ToLower(strings.TrimSpace(skillKey))
	cleanPath := strings.TrimSpace(dep.LocalPath)
	if cleanPath == "" {
		return manifestDoc{}, errors.New("custom dependency local path is required")
	}
	cleanPath = filepath.Clean(cleanPath)
	st, err := os.Stat(cleanPath)
	if err != nil {
		return manifestDoc{}, fmt.Errorf("custom dependency path %s: %w", cleanPath, err)
	}
	if strings.TrimSpace(dep.ID) == "" {
		dep.ID = SanitizeSlug(filepath.Base(cleanPath))
	} else {
		dep.ID = SanitizeSlug(dep.ID)
	}
	if strings.TrimSpace(dep.Name) == "" {
		dep.Name = filepath.Base(cleanPath)
	}
	if st.IsDir() {
		dep.Kind = "dir"
	} else {
		dep.Kind = "file"
	}
	dep.LocalPath = cleanPath
	if strings.TrimSpace(dep.RestoreTarget) == "" {
		dep.RestoreTarget = cleanPath
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if existingID := m.findMatchingDepIDLocked(cleanPath); existingID != "" {
		dep.ID = existingID
	}
	existing := m.manifest.CustomDeps[dep.ID]
	skillSet := map[string]bool{}
	for _, s := range existing.SkillKeys {
		skillSet[strings.ToLower(s)] = true
	}
	if normSkill != "" {
		skillSet[normSkill] = true
	}
	dep.SkillKeys = sortedKeys(skillSet)
	m.manifest.CustomDeps[dep.ID] = dep

	if normSkill != "" {
		rec := m.manifest.Skills[normSkill]
		rec.SkillKey = normSkill
		depSet := map[string]bool{}
		for _, id := range rec.CustomDepIDs {
			depSet[id] = true
		}
		depSet[dep.ID] = true
		rec.CustomDepIDs = sortedKeys(depSet)
		m.manifest.Skills[normSkill] = rec
	}
	if err := m.saveManifestLocked(); err != nil {
		return manifestDoc{}, err
	}
	return m.manifest, nil
}

// RelocateCustomDep updates an existing custom dependency's local and restore paths in place
// while preserving its ID, Drive backup association, and linked skill keys.
func (m *Manager) RelocateCustomDep(depID, newLocalPath string) (manifestDoc, error) {
	idTrim := strings.TrimSpace(depID)
	if idTrim == "" {
		return manifestDoc{}, errors.New("custom dependency ID is required")
	}
	cleanPath := strings.TrimSpace(newLocalPath)
	if cleanPath == "" {
		return manifestDoc{}, errors.New("new local path is required")
	}
	cleanPath = filepath.Clean(cleanPath)
	st, err := os.Stat(cleanPath)
	if err != nil {
		return manifestDoc{}, fmt.Errorf("custom dependency path %s: %w", cleanPath, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	key := idTrim
	dep, ok := m.manifest.CustomDeps[key]
	if !ok {
		key = SanitizeSlug(idTrim)
		dep, ok = m.manifest.CustomDeps[key]
	}
	if !ok {
		return manifestDoc{}, fmt.Errorf("custom dependency %q is not registered", depID)
	}

	if st.IsDir() {
		dep.Kind = "dir"
	} else {
		dep.Kind = "file"
	}
	dep.LocalPath = cleanPath
	dep.RestoreTarget = cleanPath
	m.manifest.CustomDeps[key] = dep
	if err := m.saveManifestLocked(); err != nil {
		return manifestDoc{}, err
	}
	return m.manifest, nil
}

// PushCustomDeps uploads selected (or pending) mapped custom dependencies to <DriveSkillsRoot>/_custom-deps/<id>/.
func (m *Manager) PushCustomDeps(ctx context.Context, cli drive.Client, cfg Config, depIDs []string, onEmit func(ScanState)) (ActionResult, error) {
	if cli == nil {
		return ActionResult{}, errors.New("Google Drive is not connected")
	}
	if strings.TrimSpace(cfg.DriveFolderID) == "" {
		return ActionResult{}, errors.New("Skills backup Drive folder is not configured")
	}
	state := m.Scan(ctx, cli, cfg)
	wanted := normalizeKeySet(depIDs)

	var targets []CustomDependency
	for _, cd := range state.CustomDeps {
		if len(wanted) > 0 && !wanted[cd.ID] {
			continue
		}
		if !cd.LocalExists {
			continue
		}
		if len(wanted) == 0 && cd.Status == StatusSynced {
			continue
		}
		targets = append(targets, cd)
	}
	if len(targets) == 0 {
		return ActionResult{State: state, Message: "All eligible custom dependencies are already backed up on Drive."}, nil
	}

	var taskID string
	var taskCtx context.Context
	if m.tracker != nil {
		taskID, taskCtx = m.tracker.Start(ctx, tasks.KindSync, "Backup custom dependencies", fmt.Sprintf("%d bundle(s)", len(targets)), "", "skills", 0, true)
	} else {
		taskCtx = ctx
	}

	count := 0
	for i, cd := range targets {
		if taskCtx.Err() != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Cancel(taskID)
			}
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, taskCtx.Err()
		}
		if m.tracker != nil && taskID != "" {
			pct := (i * 100) / maxInt(1, len(targets))
			m.tracker.UpdateProgress(taskID, pct, fmt.Sprintf("Backing up %s (%d/%d)...", cd.Name, i+1, len(targets)))
		}
		if err := m.pushCustomDepFiles(taskCtx, cli, cfg, cd); err != nil {
			m.mu.Lock()
			_ = m.saveLedgerLocked()
			m.mu.Unlock()
			if m.tracker != nil && taskID != "" {
				m.tracker.Fail(taskID, err)
			}
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, err
		}
		m.mu.Lock()
		m.ledger.LastSyncedAt = m.now().UTC().Format(time.RFC3339)
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
		count++
	}
	updated := m.Scan(ctx, cli, cfg)
	if cfg.AutoManifest {
		_ = m.syncDriveCatalog(ctx, cli, cfg, updated)
	}
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Backed up %d custom dep bundle(s)", count))
	}
	if onEmit != nil {
		onEmit(updated)
	}
	return ActionResult{State: updated, Message: fmt.Sprintf("Backed up %d custom dependency bundle(s).", count)}, nil
}

// PullCustomDep restores one backed-up custom dependency from Drive to restoreTarget (or its mapped local path).
func (m *Manager) PullCustomDep(ctx context.Context, cli drive.Client, cfg Config, depID, restoreTarget string, confirmOverwrite bool, onEmit func(ScanState)) (ActionResult, error) {
	if cli == nil {
		return ActionResult{}, errors.New("Google Drive is not connected")
	}
	state := m.Scan(ctx, cli, cfg)
	id := strings.ToLower(strings.TrimSpace(depID))
	var found *CustomDependency
	for i := range state.CustomDeps {
		if state.CustomDeps[i].ID == id {
			found = &state.CustomDeps[i]
			break
		}
	}
	if found == nil || !found.DriveExists || found.DriveFolderID == "" {
		return ActionResult{State: state}, fmt.Errorf("backed-up custom dependency %q not found on Drive", depID)
	}
	target := strings.TrimSpace(restoreTarget)
	if target == "" {
		target = found.RestoreTarget
	}
	if target == "" {
		target = found.LocalPath
	}
	if target == "" {
		return ActionResult{State: state}, errors.New("no restore target path specified for custom dependency")
	}
	target = filepath.Clean(target)
	if _, err := os.Stat(target); err == nil && !confirmOverwrite {
		return ActionResult{
			State:         state,
			NeedsConfirm:  true,
			ConfirmReason: fmt.Sprintf("Restoring %q will move existing file(s) at %s to Recycle Bin before writing Drive backup.", found.Name, target),
		}, nil
	}

	files := map[string]driveFileRecord{}
	_ = walkDriveDepTree(ctx, cli, found.DriveFolderID, "", files)
	if len(files) == 0 {
		return ActionResult{State: state}, errors.New("Drive custom dependency folder is empty")
	}
	for _, df := range files {
		var destPath string
		if found.Kind == "file" && len(files) == 1 && !strings.Contains(df.RelPath, "/") {
			destPath = target
		} else {
			destPath = filepath.Join(target, filepath.FromSlash(df.RelPath))
		}
		written, err := sync2way.DownloadToDirAtomic(
			ctx, cli, df.DriveFileID, filepath.Dir(destPath), filepath.Base(destPath), df.SizeBytes, df.ModUnix, m.trashLocal,
			func() error {
				if _, stErr := os.Stat(destPath); stErr == nil {
					return m.trashLocal(destPath)
				}
				return nil
			},
		)
		if err != nil {
			return ActionResult{State: m.Scan(ctx, cli, cfg)}, err
		}
		st, _ := os.Stat(destPath)
		var lMod int64 = df.ModUnix
		if st != nil {
			lMod = st.ModTime().Unix()
		}
		m.mu.Lock()
		m.ledger.Entries[customDepLedgerKey(id, strings.ToLower(df.RelPath))] = LedgerEntry{
			Key:            customDepLedgerKey(id, strings.ToLower(df.RelPath)),
			DriveFolderID:  df.DriveFolderID,
			DriveFileID:    df.DriveFileID,
			LocalSizeBytes: written,
			DriveSizeBytes: df.SizeBytes,
			LocalModUnix:   lMod,
			DriveModUnix:   df.ModUnix,
			SyncedAt:       m.now().UTC().Format(time.RFC3339),
		}
		m.mu.Unlock()
	}

	m.mu.Lock()
	rec := m.manifest.CustomDeps[id]
	rec.LocalPath = target
	rec.RestoreTarget = target
	m.manifest.CustomDeps[id] = rec
	_ = m.saveManifestLocked()
	_ = m.saveLedgerLocked()
	m.mu.Unlock()

	updated := m.Scan(ctx, cli, cfg)
	if onEmit != nil {
		onEmit(updated)
	}
	return ActionResult{State: updated, Message: fmt.Sprintf("Restored %q to %s.", found.Name, target)}, nil
}

func (m *Manager) pushCustomDepFiles(ctx context.Context, cli drive.Client, cfg Config, cd CustomDependency) error {
	depsRoot, err := cli.EnsureFolder(ctx, cfg.DriveFolderID, customDepsDirName)
	if err != nil {
		return err
	}
	depFolder, err := cli.EnsureFolder(ctx, depsRoot.ID, cd.ID)
	if err != nil {
		return err
	}
	existing := map[string]driveFileRecord{}
	_ = walkDriveDepTree(ctx, cli, depFolder.ID, "", existing)

	var filesToPush []localFileRecord
	if st, err := os.Stat(cd.LocalPath); err != nil {
		return err
	} else if st.IsDir() {
		_ = filepath.WalkDir(cd.LocalPath, func(p string, d fs.DirEntry, wErr error) error {
			if wErr != nil || d.IsDir() || IsSymlinkOrJunction(p) {
				return nil
			}
			rel, rErr := filepath.Rel(cd.LocalPath, p)
			if rErr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			if ShouldExclude(relSlash, false, "custom", cfg.IncludeEnv) {
				return nil
			}
			info, iErr := d.Info()
			if iErr != nil {
				return nil
			}
			filesToPush = append(filesToPush, localFileRecord{
				RelPath:   relSlash,
				FileName:  d.Name(),
				LocalPath: p,
				SizeBytes: info.Size(),
				ModUnix:   info.ModTime().Unix(),
			})
			return nil
		})
	} else {
		filesToPush = append(filesToPush, localFileRecord{
			RelPath:   filepath.Base(cd.LocalPath),
			FileName:  filepath.Base(cd.LocalPath),
			LocalPath: cd.LocalPath,
			SizeBytes: st.Size(),
			ModUnix:   st.ModTime().Unix(),
		})
	}

	for _, lf := range filesToPush {
		relKey := strings.ToLower(lf.RelPath)
		lKey := customDepLedgerKey(cd.ID, relKey)
		prev, hasPrev := existing[relKey]

		m.mu.Lock()
		led, hasLed := m.ledger.Entries[lKey]
		m.mu.Unlock()
		if hasPrev && hasLed && led.DriveFileID == prev.DriveFileID &&
			lf.SizeBytes == led.LocalSizeBytes && prev.SizeBytes == led.DriveSizeBytes &&
			abs64(lf.ModUnix-led.LocalModUnix) <= 2 {
			continue
		}

		subRel := filepath.ToSlash(filepath.Dir(lf.RelPath))
		if subRel == "." {
			subRel = ""
		}
		targetFolderID, err := sync2way.EnsureNestedDriveFolder(ctx, cli, depFolder.ID, subRel)
		if err != nil {
			return err
		}
		_, mimeType := PreviewKindForPath(lf.FileName)
		uploaded, err := sync2way.UploadOrReplaceLocalFile(ctx, cli, targetFolderID, lf.FileName, mimeType, lf.LocalPath, prev.DriveFileID, hasPrev, nil)
		if err != nil {
			return err
		}
		m.mu.Lock()
		m.ledger.Entries[lKey] = LedgerEntry{
			Key:            lKey,
			DriveFolderID:  targetFolderID,
			DriveFileID:    uploaded.ID,
			LocalSizeBytes: lf.SizeBytes,
			DriveSizeBytes: uploaded.SizeBytes,
			LocalModUnix:   lf.ModUnix,
			DriveModUnix:   parseDriveUnix(uploaded.ModifiedTime, lf.ModUnix),
			SyncedAt:       m.now().UTC().Format(time.RFC3339),
		}
		m.mu.Unlock()
	}
	return nil
}

func (m *Manager) addCustomDepToZip(ctx context.Context, cli drive.Client, cfg Config, cd CustomDependency, write func(rel string, data []byte) error) error {
	if cd.LocalExists && cd.LocalPath != "" {
		st, err := os.Stat(cd.LocalPath)
		if err == nil {
			if !st.IsDir() {
				b, rErr := os.ReadFile(cd.LocalPath)
				if rErr != nil {
					return rErr
				}
				return write(filepath.Base(cd.LocalPath), b)
			}
			return filepath.WalkDir(cd.LocalPath, func(p string, d fs.DirEntry, wErr error) error {
				if wErr != nil || d.IsDir() || IsSymlinkOrJunction(p) {
					return nil
				}
				rel, rErr := filepath.Rel(cd.LocalPath, p)
				if rErr != nil {
					return nil
				}
				relSlash := filepath.ToSlash(rel)
				if ShouldExclude(relSlash, false, "custom", cfg.IncludeEnv) {
					return nil
				}
				b, rErr := os.ReadFile(p)
				if rErr != nil {
					return rErr
				}
				return write(relSlash, b)
			})
		}
	}
	if cd.DriveExists && cd.DriveFolderID != "" && cli != nil {
		files := map[string]driveFileRecord{}
		_ = walkDriveDepTree(ctx, cli, cd.DriveFolderID, "", files)
		for _, df := range files {
			b, err := cli.ReadFile(ctx, df.DriveFileID)
			if err != nil {
				return err
			}
			if err := write(df.RelPath, b); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Manager) syncDriveCatalog(ctx context.Context, cli drive.Client, cfg Config, state ScanState) error {
	if cli == nil || cfg.DriveFolderID == "" {
		return nil
	}
	m.mu.Lock()
	manifestBytes, err := json.MarshalIndent(m.manifest, "", "  ")
	m.mu.Unlock()
	if err == nil {
		_, _ = cli.UpsertTextFile(ctx, cfg.DriveFolderID, manifestFileName, "application/json", append(manifestBytes, '\n'))
	}
	var md strings.Builder
	md.WriteString("# ShortFlow Skills Backup Index\n\n")
	md.WriteString(fmt.Sprintf("_Updated: %s_\n\n", m.now().UTC().Format(time.RFC3339)))
	md.WriteString("| Skill | Source | CLI Deps | Custom Deps | Status |\n")
	md.WriteString("|---|---|---|---|---|\n")
	for _, sk := range state.Skills {
		var cliList []string
		for _, d := range sk.CLIDeps {
			cliList = append(cliList, "`"+d.Command+"`")
		}
		cliStr := strings.Join(cliList, ", ")
		if cliStr == "" {
			cliStr = "—"
		}
		md.WriteString(fmt.Sprintf("| **%s** | %s (`%s`) | %s | %d | %s |\n",
			sk.SkillName, sk.SourceLabel, sk.SourceID, cliStr, len(sk.CustomDeps), sk.FolderStatus))
	}
	_, _ = cli.UpsertTextFile(ctx, cfg.DriveFolderID, catalogAgentsMD, "text/markdown", []byte(md.String()))
	return nil
}

func parseDriveUnix(rfc string, fallback int64) int64 {
	if rfc != "" {
		if t, err := time.Parse(time.RFC3339, rfc); err == nil {
			return t.Unix()
		}
	}
	return fallback
}

func normalizeKeySet(keys []string) map[string]bool {
	out := map[string]bool{}
	for _, k := range keys {
		trimmed := strings.ToLower(strings.TrimSpace(k))
		if trimmed != "" {
			out[trimmed] = true
		}
	}
	return out
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

var _ = io.Discard
